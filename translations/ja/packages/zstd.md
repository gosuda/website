---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: Zero CGOおよびCrash Isolationを備えたDataDog/zstdのDrop-In圧縮ライブラリ'
description: DataDog/zstd互換API、再利用可能なContext、およびBulk Batchingを備え、共有メモリWorker上で上流のC libzstd 1.5.7を実行するCGO_ENABLED=0のGo Zstandardライブラリ。
language: ja
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd`は、[HQQ](https://gosuda.org/hqq)共有メモリ上の隔離されたWorker Process内部で公式のC Zstandard（`libzstd 1.5.7`）エンジンを実行する、`CGO_ENABLED=0`のGo圧縮ライブラリである。Cの実行をGo RuntimeのAddress Space外に完全に維持したまま、`github.com/DataDog/zstd`のDrop-In置換API（One-shotの`Compress`/`Decompress`、Streamingの`io.Writer`/`io.Reader`、事前解析済みDictionary、および再利用可能なZero-Allocation Contextを含む）を提供する。

```bash
go get gosuda.org/zstd@v0.3.10507
```

## DecompressionをGo Heapの外に配置すべき理由

本番環境のBackendにおいて、CompressionおよびDecompressionは信頼できない入力の境界上に直接位置する。Log Collector、Message Broker、RPC Gateway、およびStorage Engineは、毎分ギガバイト規模の外部供給Frameを解凍する。

多くのGoチームが`github.com/DataDog/zstd`を選択する理由は、それが上流のC `libzstd`に直接Bindするためである。C実装は、高いSingle-Core Throughput、小規模レコードに対する高いDictionary Compression Ratio、およびGoのGarbage-Collection Scan時間を膨張させないOff-Heap C Arena（`ZSTD_CCtx`および`ZSTD_DCtx`）を実現する。

しかしながら、`cgo`を介して`libzstd`をGo ServiceにLinkすることは、運用上の2つの課題をもたらす。

1. **BuildおよびDeploymentの摩擦**: `go-sqlite3`と同様に、`DataDog/zstd`は`CGO_ENABLED=1`とターゲット用のC Compiler Toolchainを必要とする。ServiceのCross-Compileや、`linux/arm64`または`windows/arm64`向けのStatic BinaryのBuildには、外部のC sysrootが要求される。
2. **信頼できない入力に対する共有Address Space**: Go Serverと同一のVirtual Address Space内で破損した、あるいは敵対的なPayloadを解凍することは、Native C CodeやCustom Dictionary処理におけるいかなるBugであってもGo Process全体を終了させ得ることを意味する。

`gosuda.org/zstd`は、上流のC `libzstd 1.5.7`エンジンそのものと馴染み深い`github.com/DataDog/zstd` APIを維持しつつ、Cの実行をCache-Line共有メモリを介してGoプログラムに接続された検証済みの子Process（`zstd_server`）へと移行する。

## `github.com/DataDog/zstd`のDrop-In置換

`github.com/DataDog/zstd`からの移行に必要なのは、Import Pathを`"gosuda.org/zstd"`に変更することのみである。外部BinaryのInstallationやSetup Codeは不要である。初回呼び出し時に、`gosuda.org/zstd`は対象Platform向けの埋め込み済みSLSA-Attested `zstd_server` Binaryを展開し、`gosuda.org/hqq/secureexec`を介してそのSHA-256 Digestを検証したうえで、共有メモリSession Poolを開く。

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
	// 1. One-shot Compress / Decompress（github.com/DataDog/zstdを再現）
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

	// 2. Dictionary Supportを備えたStreaming WriterおよびReader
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

### 対応Platformと埋め込みBinary

全6つの対象Platformは、Platform固有のBuild Tag（`internal/embedded/embed_<goos>_<goarch>.go`）を介して埋め込まれた、事前Build済みかつSHA-256で固定されたWorker Binaryを同梱する。

| 対象OS | 対象Arch (`GOARCH`) | 埋め込みBinary | Binary Size | Build Toolchain & Provenance |
| :---------- | :--------------------- | :------------------------------ | -------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## 共有メモリData Pathの内部構造

In-Processの`cgo`と競合し得るThroughputを維持するため、`gosuda.org/zstd`はHot Path上でのSocket SerializationおよびHeap Allocationを回避する。

### 1. Zero-Allocation Slot Encoding（`zstd_ctx.go`および`c/zstd_hooks.c`）

再利用可能な`zstd.Ctx`を使用する場合（あるいはPackage-Levelの`Compress`関数および`Decompress`関数が内部Session Poolから`Ctx`を借用する場合）、データはMapされた`StandardLink` Slotを直接通過する。

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  圧縮済みFrameを共有Response Slotへ
                                                                              直接書き込む
```

1. 生成された`hqq-bindgen` Clientは、`src`をMemory-Mapped Request Slotへ直接Copyし、`SeqLock` Sequence Wordを切り替える。
2. C WorkerはRequest Slotから`src`をIn-Placeで読み取り、Response SlotのPayload Pointerを出力先Bufferとして`ZSTD_compressCCtx`または`ZSTD_decompressDCtx`へ直接渡す。
3. Go Clientは、得られたSliceをResponse Slotから呼び出し元が提供した`dst` SliceへとCopyする。定常状態において、`ctx.CompressTo(dst, src, level)`および`ctx.DecompressInto(dst, src)`は`0 allocs/op`で実行される。

事前解析済みDictionary（`CDict`および`DDict`）は、Generation検証済みの64-bit Handle（`zstd.idl`における`handle CDict`、`handle DDict`）の背後でC Worker上に配置される。`ctx.NewCDict(rawDict, level)`を介してDictionaryを一度作成すると、C Worker内部でDictionary Tableが解析され、Dictionary Byte列を再送信することなく数千回の呼び出しにわたって再利用可能な軽量Handleが返却される。

### 2. Bulk FramingによるIPC Overheadの償却（`zstd_bulk.go`）

大規模なPayload（16 KiB以上）においては、約200 nsの共有メモリRound Tripは`libzstd`内部で消費されるCPU時間に比べて無視できる。しかしながら、100 Byteから1 KiB程度の小規模なMessageを一度に数千件圧縮するWorkloadでは、1件あたりわずか200 nsであってもその累積は無視し得ない。

`gosuda.org/zstd`は、1件ごとのRound Tripを排除するため、`BulkCtx`（`zstd_bulk.go`）上に`CompressBulk`および`DecompressBulk`を提供する。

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

`CompressBulk`は、`[][]byte`のBatch全体を共有メモリ内の単一のLength-Prefixed Request FrameにPackする。C WorkerはC言語上で全要素をLoop処理し（`c/zstd_hooks.c`内の`compress_bulk`）、すべての圧縮済みFrameをResponse Slotに連続して書き込み、単一の共有メモリRound TripでBatch全体を返却する。

### 3. 呼び出し元をCrashさせることなくWorker終了を生存する仕組み

`zstd_server`は別個のOS Process内で実行されるため、C Worker内部における致命的な障害がGo Applicationを停止させることは決してない。

- `zstd_server`が外部から終了させられた場合（例えば`SIGKILL`やOOM Eventによる場合）、HQQ Transport LayerはPeerの切断を即座に検出し、実行中の`Compress`または`Decompress`呼び出しから型付きの`*rt.TransportError`を返す。
- Package-Level関数（`zstd.Compress`、`zstd.Decompress`、`zstd.NewWriter`、`zstd.NewReader`）は、共有のDefault Workerが消失したことを自動的に検出し、次回の呼び出し時に新たに検証済みの`zstd_server` Instanceを起動して通常運用を再開する。

## Repository構成

Codebaseは、Drop-Inの`DataDog/zstd` Facadeを、低水準の`hqq-bindgen` SessionおよびBulk Primitiveから分離している。

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # Drop-in Compress/Decompress API、自動復旧Pool、およびSHA-256 Hash
├── zstd_stream.go             # Streaming Writer/Reader（NewWriterLevelDict, NewReaderDict）
├── zstd_ctx.go                # hqq-bindgen上のZero-Allocation Ctx、CDict、およびDDict Wrapper
├── zstd_bulk.go               # 単一Round-TripのCompressBulkおよびDecompressBulk Framing
├── zstd.go                    # zstd IDL Service向けに生成されたhqq-bindgen Go Client
├── zstd.idl                   # Context、CDict、DDict、およびRPC Methodを定義するHQQ IDL Schema
├── internal/embedded/         # Platform Tag付き//go:embed zstd_server Binary（6 OS/Arch Target）
└── c/                         # C11 Server実装（zstd_server.c, zstd_hooks.c, main.c）
```

## はじめに

`go get`で`gosuda.org/zstd`をInstallし、`CGO_ENABLED=0`で使用する。

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Architecture & Benchmarks**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **HQQ Core Runtime**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
