---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Cache-Line Shared Memory를 통한 Go와 C Library의 격리'
description: 공유 메모리 ring을 통해 격리된 worker process에서 native C11 library를 실행하는 zero-cgo IPC runtime, IDL compiler(hqq-bindgen), 그리고 검증된 process supervisor.
language: ko
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq`는 Go 및 C11을 위한 zero-cgo inter-process communication runtime이자 code generation toolchain이다. 이 도구는 native C library를 별도의 OS worker process 내부에 격리하고, memory-mapped 및 cache-line-aligned shared-memory ring을 통해 이를 Go caller에 연결한다. 이 프로젝트는 두 가지 transport tier(전용 single-producer single-consumer session을 위한 `StandardLink` 및 multi-worker MPMC dispatch를 위한 `Advanced`), `hqq-bindgen` IDL compiler, 그리고 변조 검증이 적용된 process supervisor(`secureexec` 및 `launch`)를 결합한다.

```bash
go get gosuda.org/hqq
```

## C와 Address Space를 공유하는 비용

모든 Go systems engineer는 결국 동일한 갈림길에 도달한다. 사용자는 `CGO_ENABLED=0`으로 수 초 내에 compile되고, 단일 static binary로 배포되며, sysroot 없이도 laptop에서 Linux나 Windows target으로 cross-compile되고, memory-safe garbage-collected heap 내부에서 실행되는 Go service를 구축하고 있다. 그러다 성숙한 C library가 필요해진다: embedded relational storage를 위한 SQLite, dictionary compression을 위한 Zstandard(`libzstd`), 또는 hardware-accelerated media나 cryptography library 등이다.

해당 C library를 Go process에 link하기 위해 `cgo`를 활성화하면 당장의 binding 문제는 해결되지만, 다음과 같은 세 가지 구조적 부담이 발생한다:

1. **Toolchain 및 Cross-Compilation 결합**: `CGO_ENABLED=1`은 모든 target OS 및 architecture에 대해 C compiler, target libc header, 그리고 platform linker를 요구한다. `darwin/arm64` workstation에서 `linux/arm64` 또는 `windows/arm64` artifact를 빌드하면 단일 `go build` 명령이 수많은 cross-compiler와 sysroot의 행렬로 변모한다.
2. **Runtime Scheduling Overhead**: 모든 `cgo` 호출은 Go runtime boundary를 넘나들며, 가변적인 goroutine stack에서 system stack으로 전환하고, OS thread(`M`)를 pin한다. Fine-grained 호출의 경우, 전환 비용(호출당 약 50~150 ns)과 scheduler contention이 빠르게 누적된다.
3. **Fault Domain 붕괴**: C 코드는 Go runtime과 동일한 virtual address space에서 실행된다. C 함수 내부의 단 한 번의 out-of-bounds write, use-after-free, stack overflow, 또는 `abort()`는 Go heap metadata를 손상시키거나 `recover()`를 우회하여 전체 server process를 즉시 종료시키며, 진행 중인 모든 HTTP 또는 RPC 요청을 함께 중단시킨다.

개발 팀이 `cgo`를 피하고자 할 때, 일반적인 대안들은 또 다른 타협을 강요한다. C codebase를 pure-Go로 기계적으로 변환하는 방식은 `CGO_ENABLED=0`을 유지하지만, 종종 upstream C release를 뒤따라가지 못하고, emulated virtual memory layer를 수반하며, 부하 상황에서 많은 allocation을 발생시킨다. Loopback TCP 또는 Unix domain socket을 통해 C library를 helper process로 옮기면 fault isolation을 복원할 수 있으나, 모든 호출마다 두 번의 kernel context switch, socket buffer copy, 그리고 wire serialization 비용을 지불해야 한다.

우리는 다음과 같은 직접적인 질문을 던진 뒤 HQQ를 구축하였다: 만약 C library가 자신만의 virtual address space를 가진 별도의 OS process에 존재하면서, Go와 C가 fast path에서 kernel로 진입하지 않고 공유 CPU cache line을 통해 직접 frame을 교환한다면 어떨까?

| Integration Model                  | `CGO_ENABLED=0` | Fault Isolation    | Fast-Path Syscalls | Per-Call Heap Allocations | Upstream C11 Fidelity |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ------------------------: | :-------------------- |
| **`cgo` In-Process Linking**       | 아니오          | 없음 (공유 heap)   |                  0 |                   0 to 1+ | 정확한 upstream C     |
| **Socket / Pipe Subprocess RPC**   | 예              | Process boundary   |             2 to 4 |  다수 (framing + I/O)     | 정확한 upstream C     |
| **Mechanical C-to-Go Translation** | 예              | In-process Go      |                  0 |     복잡한 호출에서 높음  | Emulated C runtime    |
| **HQQ Shared-Memory IPC**          | 예              | Process boundary   |  0 (adaptive spin) |        0 (`StandardLink`) | 정확한 upstream C     |

## Architecture 개요: Process Boundary를 가로지르는 네 개의 Layer

HQQ는 shared-memory ring 메커니즘, typed RPC code generation, binary 무결성 검증, 그리고 child process supervision이 상호 독립적으로 유지되도록 process isolation을 네 개의 composable layer로 분리한다.

```text
+-------------------------------------------------------------------+
| Go Application Process (CGO_ENABLED=0)                            |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Generated Go Client   |     | Process Supervisor            |  |
|  | (gosuda.org/hqq/      |     | (gosuda.org/hqq/launch +      |  |
|  |  bindgen/rt)          |     |  gosuda.org/hqq/secureexec)   |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|  +-----------v-----------+                     | Anonymous Pipe   |
|  | Transport Tier        |                     | Lifeline         |
|  | (StandardLink /       |                     | (--parent-stdin) |
|  |  Advanced MPMC)       |                     |                  |
+--------------+---------------------------------+------------------+
               |                                 |
===============|========= Shared Memory =========|===================
               |     (mmap / CreateFileMapping)  |
+--------------v---------------------------------v------------------+
| C11 Worker Process (Isolated Address Space)                       |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Generated C11 Server  |---->| Generation-Checked Handle     |  |
|  | & Batch Shims         |     | Table (hqq_rpc.c)             |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|              +----------------+----------------+                  |
|                               |                                   |
|                     +---------v---------+                         |
|                     | Native C Library  |                         |
|                     | (SQLite, Zstd...) |                         |
|                     +-------------------+                         |
+-------------------------------------------------------------------+
```

### 1. Shared-Memory Transport (`gosuda.org/hqq` 및 `c/`)

기본 패키지 `gosuda.org/hqq`와 `c/`에 위치한 C11 대응 구현체는 POSIX `mmap`(Linux 및 macOS) 및 Win32 `CreateFileMappingW`(Windows) 기반의 두 가지 shared-memory transport mode를 구현한다. 모든 공유 segment는 임의의 ring index를 읽기 전에 protocol version, buffer geometry, 그리고 endpoint PID를 고정하는 검증된 `HQQ_STL3` superblock으로 시작한다.

모든 주요 control word와 slot header는 64-byte cache-line boundary에 정렬되어, producer core와 consumer core가 false sharing을 통해 동일한 cache line에서 경합하는 일을 방지한다.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Field     | Offset |         Size | Semantics                                                                                                                  |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | 단조 증가 sequence counter이다. 홀수 값은 진행 중인 write를 나타내며, 짝수 값은 store-release를 통해 commit된 frame을 게시한다. |
| `len`     | `0x08` |          4 B | Slot에 기록된 payload byte 길이(`0 <= len <= BufferSize`)이다.                                                             |
| `flags`   | `0x0C` |          4 B | Frame control bit(continuation, error status, 또는 shutdown notice)이다.                                                   |
| `payload` | `0x40` | `BufferSize` | 중간 copy 없이 제자리에서 읽고 쓰는 연속적인 payload 영역이다.                                                             |

Caller는 concurrency 구조에 따라 두 가지 transport tier 중 하나를 선택한다:

- **`StandardLink` (1:1 SPSC Session)**: Sequence lock(`SeqLock`)으로 보호되는 전용 request 및 response slot을 통해 client와 server session을 쌍으로 연결한다. Fast path에서 writer는 map된 slot에 직접 serialize하고 atomic store-release로 commit하며, reader는 user space에서 잠시 spin한 뒤 OS wake primitive(Linux의 `futex`, macOS의 `__ulock_wait`, Windows의 `WaitOnAddress`)로 전환한다. 단일 frame round trip은 `0 allocs/op`으로 약 200 ns 내에 완료된다.
- **`Advanced` (MPMC Dispatch Ring)**: Lock-free multi-producer multi-consumer submission ring, 공유 slot pool, 그리고 indexed completion table을 사용하여 `M`개의 동시 Go caller를 `N`개의 C worker thread에 multiplex한다. Caller는 slot을 예약하고 해당 slot index를 ring에 게시한 뒤 자신의 completion entry에서 대기하며, worker thread는 요청을 dequeue하여 순서와 무관하게 완료한다.

두 tier 모두 peer liveness를 지속적으로 추적한다. 각 endpoint는 `Heartbeat()`를 통해 atomic monotonic timestamp를 갱신하고 대기하는 동안 `PeerAlive(timeout)`를 검사한다. 만약 worker process가 호출 도중 crash하면 peer는 오래된 heartbeat나 종료된 PID를 즉시 감지하고, block된 대기 상태를 `ErrPeerGone`으로 중단하며, 멈춘 shared-memory file을 남기지 않고 atomic session `Takeover`를 지원한다.

### 2. Zero-Allocation RPC 및 Generation-Checked Handle (`gosuda.org/hqq/bindgen`)

수십 개의 함수를 가진 C library에 대해 shared-memory framing을 수작업으로 작성하는 일은 지루하고 오류가 발생하기 쉽다. `hqq-bindgen`은 Interface Definition Language(`.idl`) 파일을 읽거나(`hqq-bindgen init`을 통해 C `.h` header에서 직접 bootstrap하여) C11 server skeleton과 함께 zero-cgo Go client package를 생성하는 schema compiler이다.

모든 C binding에서 가장 위험한 실수는 raw C pointer(`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`)를 언어 경계 너머로 노출하는 것이다. Caller가 pointer를 해제한 뒤 전달하거나, 다른 session에 속한 pointer를 전달하거나, 정수 주소를 손상시키면 C library는 유효하지 않은 memory를 dereference한다.

`hqq-bindgen`은 wire 상의 raw pointer 사용을 금지한다. 대신 IDL은 stateful C resource를 typed `handle` 선언으로 모델링한다:

```text
service sqlite3 {
    handle Db;
    handle Stmt @owned_by(Db);

    fn open_v2(path: string, flags: i32) -> result<Db, i32>;
    fn prepare_one(db: Db, sql: string) -> result<Stmt, i32>;
    fn finalize(stmt: @consume Stmt) -> result<void, i32>;
    fn close(db: @consume Db) -> result<void, i32>;
}
```

Wire 상에서 모든 handle은 32-bit table index와 32-bit non-zero generation counter를 결합한 64-bit 정수이다: `(uint64_t)generation << 32 | index`. C runtime(`c/src/hqq_rpc.c`)은 다음 세 가지 invariant를 갖춘 per-session handle table을 유지한다:

1. **Generation 검증**: 모든 조회는 해당 slot이 점유되어 있는지, 저장된 generation이 handle의 상위 32 bit와 일치하는지, 그리고 handle type tag가 parameter type(`Db` 대 `Stmt`)과 일치하는지를 검증한다. 닫힌 handle을 재사용하면 C library를 호출하기 전에 즉시 `HQQRPC_E_BAD_HANDLE`로 실패한다.
2. **계층적 소유권 (`@owned_by`)**: `Stmt`가 `@owned_by(Db)`로 주석 처리되어 있으므로, `Db` handle을 닫으면 해당 `Db`가 소유한 모든 활성 자식 `Stmt` handle을 자동으로 순회하며 할당의 역순으로 destructor를 실행한다(`sqlite3_close_v2` 이전의 `sqlite3_finalize`).
3. **Session 종료 Sweep**: Go client가 자신의 handle을 닫지 않고 연결을 끊거나 crash하는 경우, C server의 session destructor가 전체 session handle table을 역순으로 sweep하여 client 재시작 전반에 걸쳐 leak되는 C allocation이 전혀 없음을 보장한다.

Session이 첫 번째 RPC 호출을 처리하기 전에, client와 server는 정규화된 IDL(`HQQ-BINDGEN-IDL-V1\n` 접두사)에 대해 계산된 32-byte SHA-256 interface digest를 교환한다. Go client와 C worker가 호환되지 않는 IDL schema로부터 compile된 경우, handshake는 bootstrap 단계에서 연결을 거부한다.

### 3. 변조 방지 Binary 실행 (`gosuda.org/hqq/secureexec`)

C 코드를 worker binary로 옮기면 다음과 같은 supply-chain 질문이 제기된다: Go process는 디스크 상의 worker binary가 검증과 실행 사이에 수정되거나 교체되지 않았음을 어떻게 알 수 있는가?

파일 경로에 대해 `crypto/sha256`을 호출한 뒤 `os/exec.Command(path).Start()`를 수행하면, kernel이 이를 실행하기 전에 다른 process가 해당 파일을 덮어쓰거나 교체할 수 있는 Time-of-Check to Time-of-Use(TOCTOU) 구간이 남는다. `gosuda.org/hqq/secureexec`은 이 구간을 닫는다:

- Linux에서 `secureexec`은 binary를 열고, SHA-256 hash를 계산하면서 `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)`를 통해 생성된 익명 memory file descriptor로 내용을 stream한다. 그 후 고정된 32-byte digest 또는 Ed25519로 서명된 release manifest(`cmd/hqq-manifest`)와 hash를 대조 검증하고, 시스템의 어떠한 process도 해당 page를 변경할 수 없도록 `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)`를 적용한 뒤 seal된 descriptor로부터 child process를 spawn한다.
- macOS 및 Windows에서 `secureexec`은 검증된 binary를 SHA-256 digest로 구분된 권한 잠금 cache directory에 구체화하고, 실행 전에 파일 크기와 digest 무결성을 검증한다.

### 4. Parent-Lifeline Process Supervision (`gosuda.org/hqq/launch`)

Go application이 백그라운드 C worker process를 spawn할 때, Go parent가 `SIGKILL`(`kill -9`)로 종료되어 `defer` cleanup handler를 실행할 수 없는 상황에서도 해당 worker는 결코 orphan process로 살아남아서는 안 된다.

`gosuda.org/hqq/launch`는 `--parent-stdin` flag와 함께 worker의 standard input으로 전달되는 익명 OS pipe를 통해 생명주기 결합을 강제한다. Go parent는 pipe의 write end를 보유하고 결코 그곳에 쓰지 않으며, C worker는 전용 lifeline thread에서 read end를 감시한다. Go process가 정상적으로 종료되거나, panic이 발생하거나, OS kernel(`SIGKILL` 또는 OOM killer)에 의해 강제 종료되면, kernel은 즉시 write descriptor를 닫는다. C worker는 수 microsecond 내에 pipe에서 `EOF`를 수신하여 진행 중인 모든 호출을 중단하고, session handle destructor를 실행하며, shared-memory file을 unlink한 뒤 깔끔하게 종료한다.

## Quickstart: 생성된 Service 호출하기

`hqq-bindgen` 및 `launch`를 사용하면 `CGO_ENABLED=0`을 유지하면서도 격리된 C worker를 Go에서 일반 typed Go client처럼 호출할 수 있다:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"gosuda.org/hqq/bindgen/rt"
	"gosuda.org/hqq/launch"
	"gosuda.org/hqq/secureexec"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hash, err := secureexec.ParseHash("7649b1b45dacd934cde8149f35f4fcc3937f6486fbac23ce976466719b3752bb")
	if err != nil {
		log.Fatal(err)
	}

	listener, err := launch.NewListenerName("demo")
	if err != nil {
		log.Fatal(err)
	}

	srv, err := launch.Start(ctx, launch.Config{
		Binary:   "/path/to/verified-worker",
		SHA256:   hash,
		Listener: listener,
		Args:     []string{listener},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	fmt.Printf("worker running on shared-memory listener %s (opts=%+v)\n", listener, rt.SessionOptions{})
}
```

## Repository 구조

`gosuda.org/hqq`의 모든 subsystem은 명확한 경계를 가진 집중화된 package들로 구성된다:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) 및 저수준 shared-memory ring primitive
├── advanced.go / slotpool.go  # Advanced (MPMC) dispatcher, slot pool 및 completion table
├── shm_*.go / wait_*.go       # OS별 mmap/CreateFileMapping 및 futex/ulock/WaitOnAddress
├── c/                         # C11 transport library (hqq.c) 및 RPC server runtime (hqq_rpc.c)
├── bindgen/                   # hqq-bindgen IDL parser, verifier (V1-V41) 및 Go/C11 code generator
│   └── rt/                    # 생성된 service를 위한 zero-allocation Go client runtime
├── secureexec/                # SHA-256 / Ed25519 manifest 검증 및 memfd-sealed 실행
├── launch/                    # --parent-stdin lifeline 관리가 적용된 worker process supervisor
├── cmd/hqq-manifest/          # Release binary manifest 생성 및 서명을 위한 CLI 도구
└── spec/                      # 실행 가능한 wire 명세 및 golden test vector (BINDGEN.md)
```

HQQ가 Go 생태계에서 가장 널리 사용되는 두 가지 `cgo` library의 drop-in production 대체재를 어떻게 구동하는지 확인하려면, 이 stack 위에 구축된 동반 package들을 살펴보라:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: Pipelined batch prefetching과 함께 shared memory 상에서 native C SQLite `3.54.1`을 실행하는 `github.com/mattn/go-sqlite3` 호환 drop-in `database/sql` driver이다.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: Zero-allocation context와 bulk batching을 갖추고 격리된 shared-memory worker에서 native C `libzstd 1.5.7`을 실행하는 `github.com/DataDog/zstd`의 drop-in 대체재이다.
- **GitHub Repository**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
