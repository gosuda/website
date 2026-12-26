---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: Zero CGO 및 Crash Isolation을 갖춘 Drop-In DataDog/zstd 압축 라이브러리'
description: DataDog/zstd 호환 API, 재사용 가능한 context 및 bulk batching을 제공하며 shared-memory worker에서 upstream C libzstd 1.5.7을 실행하는 CGO_ENABLED=0 Go Zstandard 라이브러리.
language: ko
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd`는 [HQQ](https://gosuda.org/hqq) shared memory를 통해 격리된 worker process 내부에서 공식 C Zstandard(`libzstd 1.5.7`) 엔진을 실행하는 `CGO_ENABLED=0` Go 압축 라이브러리이다. 이 라이브러리는 `github.com/DataDog/zstd`에 대한 drop-in replacement API(단발성 `Compress`/`Decompress`, 스트리밍 `io.Writer`/`io.Reader`, 사전 처리된 dictionary 및 재사용 가능한 zero-allocation context 포함)를 제공하면서도 C 실행을 Go runtime address space 외부에 완전히 격리한다.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Decompression이 Go Heap 외부에 위치해야 하는 이유

프로덕션 백엔드에서 compression과 decompression은 신뢰할 수 없는 입력 경계에 직접 노출된다. 로그 수집기, 메시지 브로커, RPC 게이트웨이 및 스토리지 엔진은 매분 외부에서 공급되는 기가바이트 단위의 frame을 압축 해제한다.

많은 Go 팀은 upstream C `libzstd`에 직접 바인딩되기 때문에 `github.com/DataDog/zstd`를 선택한다. C 구현체는 높은 single-core throughput, 작은 레코드에 대한 우수한 dictionary 압축률, 그리고 Go garbage-collection 스캔 시간을 증가시키지 않는 off-heap C arena(`ZSTD_CCtx` 및 `ZSTD_DCtx`)를 제공한다.

그러나 `cgo`를 통해 Go 서비스에 `libzstd`를 링크하는 것은 두 가지 운영상의 난점을 수반한다.

1. **빌드 및 배포의 마찰**: `go-sqlite3`와 마찬가지로 `DataDog/zstd`는 `CGO_ENABLED=1`과 대상 C 컴파일러 toolchain을 요구한다. 서비스를 교차 컴파일하거나 `linux/arm64` 또는 `windows/arm64`용 static binary를 빌드하려면 외부 C sysroot가 필요하다.
2. **신뢰할 수 없는 입력에 대한 Shared Address Space**: Go 서버와 동일한 virtual address space 내부에서 손상되거나 악의적인 payload를 압축 해제한다는 것은 native C 코드 또는 사용자 정의 dictionary 처리에서의 모든 버그가 전체 Go process를 종료시킬 수 있음을 의미한다.

`gosuda.org/zstd`는 정확한 upstream C `libzstd 1.5.7` 엔진과 익숙한 `github.com/DataDog/zstd` API를 유지하지만, C 실행을 cache-line shared memory를 통해 Go 프로그램에 연결된 검증된 자식 process(`zstd_server`)로 이동시킨다.

## `github.com/DataDog/zstd`의 Drop-In Replacement

`github.com/DataDog/zstd`에서 마이그레이션하려면 import 경로를 `"gosuda.org/zstd"`로 변경하기만 하면 된다. 외부 binary 설치나 설정 코드는 필요하지 않다. 첫 번째 호출 시 `gosuda.org/zstd`는 해당 플랫폼에 맞는 내장된 SLSA-attested `zstd_server` binary를 생성하고, `gosuda.org/hqq/secureexec`를 통해 SHA-256 digest를 검증한 다음, shared-memory session pool을 연다.

```go
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"gosuda.org/zstd"
)

func main() {
	// 1. 단발성 Compress / Decompress (github.com/DataDog/zstd 미러링)
	src := []byte("shared-memory zstd payload without cgo")
	compressed, err := zstd.CompressLevel(nil, src, zstd.BestSpeed)
	if err != nil {
		log.Fatal(err)
	}
	plain, err := zstd.Decompress(nil, compressed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("one-shot: %d bytes -> %d bytes (%s)\n", len(src), len(compressed), plain)

	// 2. dictionary를 지원하는 스트리밍 Writer 및 Reader
	var buf bytes.Buffer
	w := zstd.NewWriterLevel(&buf, zstd.DefaultCompression)
	if _, err := w.Write(src); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}

	r := zstd.NewReader(&buf)
	defer r.Close()
	streamed, err := io.ReadAll(r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("streamed: %s\n", streamed)
}
```

### 지원 플랫폼 및 내장 Binaries

6개의 모든 대상 플랫폼은 플랫폼별 build tag(`internal/embedded/embed_<goos>_<goarch>.go`)를 통해 내장된 사전 빌드 및 SHA-256 고정 worker binary와 함께 제공된다.

| 대상 OS   | 대상 Arch (`GOARCH`) | 내장 Binary                 |    Binary 크기 | 빌드 Toolchain 및 Provenance                      |
| :---------- | :--------------------- | :------------------------------ | -------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Shared-Memory Data Path 내부 구조

in-process `cgo`와 경쟁할 수 있는 throughput을 유지하기 위해, `gosuda.org/zstd`는 hot path에서 socket serialization과 heap allocation을 회피한다.

### 1. Zero-Allocation Slot Encoding (`zstd_ctx.go` 및 `c/zstd_hooks.c`)

재사용 가능한 `zstd.Ctx`를 사용할 때(또는 패키지 수준의 `Compress` 및 `Decompress` 함수가 내부 session pool에서 `Ctx`를 빌려올 때), 데이터는 매핑된 `StandardLink` slot을 통해 직접 흐른다.

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  압축된 frame을 공유 response slot에
                                                                              직접 기록
```

1. 생성된 `hqq-bindgen` 클라이언트는 `src`를 memory-mapped request slot에 직접 복사하고 `SeqLock` sequence word를 전환한다.
2. C worker는 request slot에서 `src`를 제자리에서 읽고, response slot의 payload pointer를 `ZSTD_compressCCtx` 또는 `ZSTD_decompressDCtx`의 destination buffer로 직접 전달한다.
3. Go 클라이언트는 결과 slice를 response slot에서 호출자가 제공한 `dst` slice로 복사한다. 정상 상태에서 `ctx.CompressTo(dst, src, level)`과 `ctx.DecompressInto(dst, src)`는 `0 allocs/op`를 수행한다.

사전 처리된 dictionary(`CDict` 및 `DDict`)는 generation-checked 64비트 handle(`zstd.idl`의 `handle CDict`, `handle DDict`) 뒤의 C worker에 상주한다. `ctx.NewCDict(rawDict, level)`을 통해 dictionary를 한 번 생성하면 C worker 내부에서 dictionary 테이블을 파싱하고, dictionary 바이트를 재전송하지 않고도 수천 번의 호출에 걸쳐 재사용할 수 있는 경량 handle을 반환한다.

### 2. Bulk Framing을 통한 IPC Overhead 상각 (`zstd_bulk.go`)

대규모 payload(16 KiB 이상)의 경우 약 200 ns의 shared-memory round trip은 `libzstd` 내부에서 소비되는 CPU 시간에 비해 무시할 수 있는 수준이다. 그러나 100바이트에서 1 KiB 사이의 작은 메시지 수천 개를 한 번에 압축하는 워크로드에서는 항목당 200 ns의 비용도 누적된다.

`gosuda.org/zstd`는 항목별 round trip을 제거하기 위해 `BulkCtx`(`zstd_bulk.go`)에서 `CompressBulk`와 `DecompressBulk`를 제공한다.

```go
bctx, err := client.NewBulkCtx(1 << 20)
if err != nil {
	log.Fatal(err)
}
defer bctx.Close()

items := [][]byte{
	[]byte(`{"event":"login","user":101}`),
	[]byte(`{"event":"purchase","user":101,"amount":4200}`),
	[]byte(`{"event":"logout","user":101}`),
}
compressedItems, err := bctx.CompressBulk(nil, items, zstd.DefaultCompression)
```

`CompressBulk`는 전체 `[][]byte` batch를 shared memory 내의 단일 length-prefixed request frame으로 패킹한다. C worker는 C에서 모든 항목을 순회하며(`c/zstd_hooks.c`의 `compress_bulk`), 모든 압축된 frame을 response slot에 연속적으로 기록한 뒤 단일 shared-memory round trip으로 전체 batch를 반환한다.

### 3. 호출자 Crash 없이 Worker 종료 견디기

`zstd_server`가 별도의 OS process에서 실행되기 때문에, C worker 내부의 치명적인 장애가 Go 애플리케이션을 중단시키는 일은 결코 없다.

- `zstd_server`가 외부에서 강제 종료되는 경우(예: `SIGKILL` 또는 OOM 이벤트), HQQ transport layer는 끊어진 peer를 즉시 감지하고 진행 중인 `Compress` 또는 `Decompress` 호출에서 타입이 지정된 `*rt.TransportError`를 반환한다.
- 패키지 수준 함수(`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`)는 공유 기본 worker가 사라졌음을 자동으로 감지하고, 다음 호출 시 검증된 새 `zstd_server` 인스턴스를 생성하여 정상 동작을 재개한다.

## 저장소 구조

코드베이스는 drop-in `DataDog/zstd` facade를 저수준 `hqq-bindgen` session 및 bulk primitive로부터 분리한다.

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # Drop-in Compress/Decompress API, 자동 복구 pool 및 SHA-256 hash
├── zstd_stream.go             # 스트리밍 Writer/Reader (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # hqq-bindgen 위의 zero-allocation Ctx, CDict 및 DDict wrapper
├── zstd_bulk.go               # 단일 round-trip CompressBulk 및 DecompressBulk framing
├── zstd.go                    # zstd IDL 서비스를 위한 생성된 hqq-bindgen Go 클라이언트
├── zstd.idl                   # Context, CDict, DDict 및 RPC 메서드를 정의하는 HQQ IDL 스키마
├── internal/embedded/         # 플랫폼 태그가 지정된 //go:embed zstd_server binary (6개 OS/Arch 대상)
└── c/                         # C11 서버 구현체 (zstd_server.c, zstd_hooks.c, main.c)
```

## 시작하기

`go get`으로 `gosuda.org/zstd`를 설치하고 `CGO_ENABLED=0`과 함께 사용한다.

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **GitHub 저장소**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **아키텍처 및 벤치마크**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **HQQ Core Runtime**: [https://gosuda.org/hqq](https://gosuda.org/hqq)