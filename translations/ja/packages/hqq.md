---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: cache-line shared memory を介した Go からの C ライブラリの分離'
description: 分離された worker process 内で native C11 ライブラリを shared-memory ring を介して実行する、zero-cgo IPC runtime、IDL compiler (hqq-bindgen)、および検証済み process supervisor。
language: ja
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` は、Go および C11 のための zero-cgo inter-process communication runtime ならびに code generation toolchain である。本プロジェクトは、native C ライブラリを別個の OS worker process 内に分離し、memory-mapped かつ cache-line-aligned な shared-memory ring を介して Go 呼び出し元へ接続する。本プロジェクトは、2 つの transport tier（専用の single-producer single-consumer session 向けの `StandardLink`、および multi-worker MPMC dispatch 向けの `Advanced`）、`hqq-bindgen` IDL compiler、ならびに改ざん検証済み process supervisor（`secureexec` および `launch`）を組み合わせている。

```bash
go get gosuda.org/hqq
```

## C と address space を共有することの代償

Go の systems engineer は誰もが最終的に同じ分岐点に直面する。`CGO_ENABLED=0` で数秒以内に compile され、単一の static binary として配布され、sysroot を要さずに laptop から Linux または Windows target へ cross-compile 可能であり、memory-safe な garbage-collected heap 内で動作する Go サービスを構築しているとする。その際、成熟した C ライブラリが必要となる。たとえば、組み込みリレーショナルストレージのための SQLite、dictionary compression のための Zstandard (`libzstd`)、あるいは hardware-accelerated なメディアまたは暗号ライブラリである。

その C ライブラリを Go プロセスへ link するために `cgo` を有効化すると、当面の binding の問題は解決されるものの、3 つの構造的な負債が導入される。

1. **Toolchain および cross-compilation の結合**: `CGO_ENABLED=1` では、対象となるすべての OS およびアーキテクチャに対して C compiler、target libc header、ならびに platform linker が必要となる。`darwin/arm64` workstation から `linux/arm64` または `windows/arm64` の artifact をビルドしようとすると、単一の `go build` コマンドが cross-compiler と sysroot のマトリクスへと変化する。
2. **Runtime scheduling overhead**: すべての `cgo` 呼び出しは Go runtime 境界を越え、拡張可能な goroutine stack から system stack へ切り替わり、OS thread (`M`) を pin する。きめ細かい呼び出しでは、遷移コスト（1 呼び出しあたり約 50〜150 ns）と scheduler contention が急速に蓄積する。
3. **Fault domain の崩壊**: C コードは Go runtime と同一の virtual address space 内で実行される。C 関数内の単一の out-of-bounds write、use-after-free、stack overflow、または `abort()` が Go heap の metadata を破損させ、あるいは server process 全体を即座に終了させ、`recover()` を迂回して進行中のすべての HTTP または RPC リクエストを巻き込んで停止させる。

チームが `cgo` を回避しようとすると、一般的な代替手法は別の妥協を強いることになる。C codebase の pure-Go による機械的翻訳は `CGO_ENABLED=0` を維持するものの、upstream の C リリースに遅れを取ることが多く、エミュレートされた virtual memory layer を抱え、高負荷下で大量の allocation を発生させる。C ライブラリを loopback TCP または Unix domain socket 越しの helper process へ移行すれば fault isolation は回復するが、すべての呼び出しが 2 回の kernel context switch、socket buffer copy、および wire serialization のコストを支払うことになる。

我々は次の直接的な問いを立てたうえで HQQ を構築した。すなわち、C ライブラリを独自の virtual address space を持つ別個の OS process に配置しつつ、fast path 上で kernel に入ることなく、共有 CPU cache line を通じて Go と C が frame を直接交換するとすればどうなるか、という問いである。

| Integration Model                  | `CGO_ENABLED=0` | Fault Isolation    | Fast-Path Syscalls | Per-Call Heap Allocations | Upstream C11 Fidelity |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ------------------------: | :-------------------- |
| **`cgo` In-Process Linking**       | No              | None (shared heap) |                  0 |                   0 to 1+ | Exact upstream C      |
| **Socket / Pipe Subprocess RPC**   | Yes             | Process boundary   |             2 to 4 |  Multiple (framing + I/O) | Exact upstream C      |
| **Mechanical C-to-Go Translation** | Yes             | In-process Go      |                  0 |     High on complex calls | Emulated C runtime    |
| **HQQ Shared-Memory IPC**          | Yes             | Process boundary   |  0 (adaptive spin) |        0 (`StandardLink`) | Exact upstream C      |

## アーキテクチャ概要: process boundary をまたぐ 4 つの layer

HQQ は、shared-memory ring の機構、型付き RPC の code generation、binary integrity verification、および child process supervision を独立に保つため、process isolation を 4 つの組み合わせ可能な layer に分離している。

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

### 1. Shared-Memory Transport (`gosuda.org/hqq` および `c/`)

基本パッケージ `gosuda.org/hqq` および `c/` にあるその C11 対応実装は、POSIX `mmap`（Linux および macOS）ならびに Win32 `CreateFileMappingW`（Windows）上で 2 つの shared-memory transport mode を実装する。すべての shared segment は、ring index が読み取られる前に protocol version、buffer geometry、および endpoint PID を固定する検証済みの `HQQ_STL3` superblock から開始される。

すべての hot control word および slot header は 64-byte cache-line 境界に align されており、producer core と consumer core が false sharing を通じて同一の cache line 上で競合することを防ぐ。

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Field     | Offset |         Size | Semantics                                                                                                                                   |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------------------------ |
| `seq`     | `0x00` |          8 B | 単調増加 sequence counter。奇数値は書き込み進行中を示し、偶数値は store-release を介して commit された frame を公開する。                  |
| `len`     | `0x08` |          4 B | slot に書き込まれた payload のバイト長（`0 <= len <= BufferSize`）。                                                                       |
| `flags`   | `0x0C` |          4 B | frame 制御ビット（継続、error status、または shutdown 通知）。                                                                              |
| `payload` | `0x40` | `BufferSize` | 中間 copy を介さずにその場で読み書きされる連続 payload 領域。                                                                               |

呼び出し元は concurrency 構造に応じて 2 つの transport tier から選択する。

- **`StandardLink` (1:1 SPSC Session)**: sequence lock (`SeqLock`) で保護された専用の request slot および response slot 上で client session と server session を対にする。fast path では、writer は mapped slot へ直接 serialize し、atomic store-release で commit する。reader は user space で短時間 spin したのち、OS の wake primitive（Linux では `futex`、macOS では `__ulock_wait`、Windows では `WaitOnAddress`）へ fallback する。単一 frame の往復は約 200 ns かつ `0 allocs/op` で完了する。
- **`Advanced` (MPMC Dispatch Ring)**: lock-free の multi-producer multi-consumer submission ring、shared slot pool、および indexed completion table を用いて、`M` 個の並行する Go 呼び出し元を `N` 個の C worker thread に multiplex する。呼び出し元は slot を予約し、その slot index を ring へ公開し、worker thread がリクエストを out of order で dequeue して完了するまで自身の completion entry 上で待機する。

いずれの tier も peer の liveness を継続的に追跡する。各 endpoint は `Heartbeat()` を介して atomic な monotonic timestamp を更新し、待機中に `PeerAlive(timeout)` を検査する。worker process が呼び出し途中で crash した場合、peer は古い heartbeat または終了した PID を即座に検出し、block された待機を `ErrPeerGone` で中断し、取り残された shared-memory file を残すことなく atomic な session `Takeover` をサポートする。

### 2. Zero-Allocation RPC および Generation-Checked Handle (`gosuda.org/hqq/bindgen`)

数十個の関数を持つ C ライブラリのために shared-memory framing を手作業で記述することは煩雑であり、誤りを生みやすい。`hqq-bindgen` は、Interface Definition Language (`.idl`) ファイル（あるいは `hqq-bindgen init` によって C の `.h` header から直接 bootstrap されたファイル）を読み取り、C11 server skeleton とともに zero-cgo の Go client package を出力する schema compiler である。

あらゆる C binding において最も危険な過誤は、生の C pointer（`sqlite3*`、`sqlite3_stmt*`、`ZSTD_CCtx*`）を言語境界越えで露出させることである。呼び出し元が解放後の pointer を渡した場合、別 session に属する pointer を渡した場合、あるいは整数アドレスを破損させた場合、C ライブラリは無効なメモリを dereference する。

`hqq-bindgen` は wire 上での生 pointer を禁止する。その代わり、IDL は状態を持つ C resource を型付き `handle` 宣言としてモデル化する。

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

wire 上では、すべての handle は 32-bit table index と非ゼロの 32-bit generation counter を pack した 64-bit 整数である: `(uint64_t)generation << 32 | index`。C runtime (`c/src/hqq_rpc.c`) は、以下の 3 つの不変条件を備えた session ごとの handle table を維持する。

1. **Generation Validation**: すべての lookup は、slot が使用中であること、保持されている generation が handle の上位 32 bit と一致すること、および handle type tag が parameter 型（`Db` か `Stmt` か）と一致することを検証する。close 済みの handle を再利用すると、C ライブラリを呼び出す前に `HQQRPC_E_BAD_HANDLE` で即座に失敗する。
2. **Hierarchical Ownership (`@owned_by`)**: `Stmt` には `@owned_by(Db)` が付与されているため、`Db` handle を close すると、その `Db` が所有する生存中のすべての子 `Stmt` handle が自動的に走査され、確保の逆順（`sqlite3_close_v2` より前に `sqlite3_finalize`）で destructor が実行される。
3. **Session Teardown Sweep**: Go client が handle を close せずに切断または crash した場合、C server の session destructor が session handle table 全体を逆順に sweep し、client の再起動をまたいで C allocation の漏洩がゼロであることを保証する。

session が最初の RPC 呼び出しを処理する前に、client と server は正規化された IDL（`HQQ-BINDGEN-IDL-V1\n` prefix）上で算出された 32-byte SHA-256 interface digest を交換する。Go client と C worker が互換性のない IDL schema から compile されていた場合、handshake は bootstrap 時に接続を拒否する。

### 3. Tamper-Free Binary Execution (`gosuda.org/hqq/secureexec`)

C コードを worker binary へ移動することは、supply-chain 上の問いを提起する。すなわち、Go process はディスク上の worker binary が検証と実行の間で改変または置換されていないことをいかにして知り得るか。

file path に対して `crypto/sha256` を呼び出した後に `os/exec.Command(path).Start()` を実行すると、kernel がそれを実行する前に別の process がファイルを上書きまたは差し替え可能な Time-of-Check to Time-of-Use (TOCTOU) window が残る。`gosuda.org/hqq/secureexec` はこの window を閉じる。

- Linux では、`secureexec` は binary を open し、SHA-256 hash を算出しながらその内容を `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)` で作成された anonymous memory file descriptor へ stream し、固定された 32-byte digest または Ed25519 署名済み release manifest (`cmd/hqq-manifest`) に対して hash を検証し、システム上のいかなる process も page を変更できないように `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)` を適用したうえで、seal された descriptor から child を spawn する。
- macOS および Windows では、`secureexec` は検証済み binary を SHA-256 digest をキーとする権限保護付き cache directory へ実体化し、起動前にファイルサイズと digest の整合性を検証する。

### 4. Parent-Lifeline Process Supervision (`gosuda.org/hqq/launch`)

Go アプリケーションがバックグラウンドの C worker process を spawn する際、たとえ Go 親プロセスが `SIGKILL` (`kill -9`) で終了させられ、`defer` による後処理 handler を実行できない場合であっても、worker は orphan process として親より長く生存してはならない。

`gosuda.org/hqq/launch` は、`--parent-stdin` flag を用いて worker の標準入力へ渡される anonymous OS pipe によって生存期間の結合を強制する。Go 親プロセスは pipe の書き込み端を保持するが書き込みは一切行わない。C worker は専用の lifeline thread 上で読み取り端を監視する。Go process が正常終了、panic、または OS kernel（`SIGKILL` または OOM killer）によって終了させられると、kernel は即座に書き込み descriptor を close する。C worker は数マイクロ秒以内に pipe 上で `EOF` を受信し、実行中のあらゆる呼び出しを中断し、session handle の destructor を実行し、shared-memory file を unlink して正常に終了する。

## Quickstart: 生成されたサービスの呼び出し

`hqq-bindgen` および `launch` を用いることで、分離された C worker を Go から呼び出す処理は、`CGO_ENABLED=0` を維持したまま通常の型付き Go client と同様の記述になる。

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

## リポジトリ構成

`gosuda.org/hqq` のすべての subsystem は、明確な境界を持つ焦点を絞ったパッケージへと整理されている。

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) および低水準 shared-memory ring primitive
├── advanced.go / slotpool.go  # Advanced (MPMC) dispatcher、slot pool、および completion table
├── shm_*.go / wait_*.go       # OS 固有の mmap/CreateFileMapping および futex/ulock/WaitOnAddress
├── c/                         # C11 transport ライブラリ (hqq.c) および RPC server runtime (hqq_rpc.c)
├── bindgen/                   # hqq-bindgen IDL parser、verifier (V1-V41)、および Go/C11 code generator
│   └── rt/                    # 生成サービス向けの zero-allocation Go client runtime
├── secureexec/                # SHA-256 / Ed25519 manifest verification および memfd-sealed execution
├── launch/                    # --parent-stdin lifeline 管理を備えた worker process supervisor
├── cmd/hqq-manifest/          # release binary manifest の生成および署名を行う CLI tool
└── spec/                      # 実行可能な wire specification および golden test vector (BINDGEN.md)
```

Go エコシステムで最も広く利用されている 2 つの `cgo` ライブラリに対する本番向け drop-in replacement を HQQ がどのように支えているかを確認するには、本スタック上に構築された関連パッケージを参照されたい。

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: `github.com/mattn/go-sqlite3` と互換性のある drop-in `database/sql` driver であり、pipelined batch prefetching を備えた shared memory 上で native C SQLite `3.54.1` を実行する。
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: `github.com/DataDog/zstd` の drop-in replacement であり、zero-allocation context および bulk batching を備え、分離された shared-memory worker 内で native C `libzstd 1.5.7` を実行する。
- **GitHub Repository**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
