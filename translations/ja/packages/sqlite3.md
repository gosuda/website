---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: Shared-Memory IPC を介した CGO_ENABLED=0 の database/sql Driver'
description: CGO_ENABLED=0、HQQ shared-memory worker 隔離、64 KiB batch row prefetching、および SLSA-attested binary を備えた Go 向け drop-in database/sql SQLite 3.54.1 driver。
language: ja
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` は、[HQQ](https://gosuda.org/hqq) shared-memory ring を介して隔離された worker process 内で upstream の C SQLite `3.54.1` amalgamation を実行する、Go 向けの `CGO_ENABLED=0` `database/sql` driver である。本 driver は標準の `"sqlite3"` driver 名で登録され、`github.com/mattn/go-sqlite3` の DSN query parameter に対応し、6 つの OS および architecture target 向けの SLSA-attested 済み事前 build 済み server binary を内蔵しており、multi-row query において in-process `cgo` を上回る性能を発揮するために request pipelining と 64 KiB batch prefetching を採用している。

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## なぜ新たな Go SQLite Driver が必要なのか

SQLite は世界で最も広く配備されているソフトウェアの一つであるが、Go からこれを利用することは、歴史的に build の簡潔さと engine の忠実性との間での不本意な選択を技術者に強いてきた。

一方には、長年にわたり community の標準として位置づけられてきた `github.com/mattn/go-sqlite3` が存在する。これは `cgo` を介して公式の C SQLite amalgamation を直接 wrap するものである。これにより、真の C query planner、完全な WAL concurrency semantics、および予測可能な C memory management を享受できる。その代償は `CGO_ENABLED=1` である。すなわち、local build や CI pipeline が低速化し、最小限の scratch や distroless container image では対応する C runtime library が必要となり、別の OS や CPU architecture への cross-compiling には完全な C cross-toolchain が要求され、さらに C におけるいかなる memory corruption も Go process の address space を共有する。

他方には、emulate された C runtime (`libc`) 上で C amalgamation を Go source code へ機械的に変換することで生成された pure-Go の SQLite port が存在する。これらは `CGO_ENABLED=0` を回復し、build を極めて容易にする。しかしながら、持続的な workload 下では、変換された C heap および行ごとの Go allocation が garbage-collection の負荷を増大させ、locking、busy timeout、あるいは statement interruption における微妙な edge case が native C build と乖離する可能性がある。

Go application が `CGO_ENABLED=0` と真の C SQLite engine のいずれかを選択せずに済むよう、我々は `gosuda.org/sqlite3` を構築した。公式の SQLite `3.54.1` C amalgamation を専用の shared-memory server (`hqq-sqlite-server`) として compile し、`gosuda.org/hqq` を介して通信することにより、Go binary は `CGO_ENABLED=0` で compile されつつ、process boundary を越えて未改変かつ `-O3` 最適化済みの C SQLite を実行する。

## Zero-Config 実行: `go get` から `sql.Open` まで

既存の Go codebase において `github.com/mattn/go-sqlite3` を置き換えるには、blank import path を変更するだけで足りる。本 driver は `"sqlite3"` (および明示的選択用の `"hqq-sqlite"`) として登録され、同一の DSN query string を受理する。

```go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	_ "gosuda.org/sqlite3"
)

func main() {
	dsn := "file:app.db?_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate&_foreign_keys=on"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (name) VALUES (?)`, "Ada Lovelace"); err != nil {
		log.Fatal(err)
	}

	var id int64
	var name string
	if err := db.QueryRowContext(ctx, `SELECT id, name FROM users WHERE name = ?`, "Ada Lovelace").Scan(&id, &name); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("user #%d: %s\n", id, name)
}
```

### 内蔵された SLSA-Attested Worker Binary

library が C worker process を使用すると聞いた際に当然生じる疑問は、_「Go program と併せて別個の C binary を install または配布しなければならないのか？」_ というものである。

答えは否である。`gosuda.org/sqlite3` は、主要な全 6 target 向けの事前 build 済み `hqq-sqlite-server` binary を、platform-tagged Go file (`internal/embedded/embed_<goos>_<goarch>.go`) の内部に直接内蔵している。Go の build constraint は target の `GOOS` および `GOARCH` に一致する file のみを compile するため、`GOOS=linux GOARCH=arm64 go build` による cross-compiling では、約 1.4 MiB の `linux/arm64` server binary のみが自動的に内蔵される。

| Target OS   | Target Arch (`GOARCH`) | Embedded Binary                       | Build Toolchain & Provenance                      |
| :---------- | :--------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

`sql.Open` が最初の connection を確立すると、`autolaunch.go` は内蔵 binary を user cache directory (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`) に展開し、`gosuda.org/hqq/secureexec` を介して `hashes.go` 内の固定された `ReleaseHashes` map と照合してその暗号学的 SHA-256 digest を検証した上で、worker の生存期間を Go process に厳密に結合させるため `--parent-stdin` を付与して起動する。

### Clean-Room による `mattn/go-sqlite3` DSN 互換性

真の drop-in replacement として機能させるため、DSN parser (`dsn.go`) は `mattn/go-sqlite3` codebase 全体で使用されている connection および pragma 制御項目の clean-room replica を実装している。

| DSN Query Parameter                                                                           | 受理される値                                            | SQLite における効果                                                                                 |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :--------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | 整数ミリ秒 (例: `5000`)                                 | session open 時に `sqlite3_busy_timeout(db, ms)` を呼び出す。                                        |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | `PRAGMA journal_mode = <mode>` を実行する。                                                          |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | `db.BeginTx` に対して `BEGIN IMMEDIATE`、`BEGIN EXCLUSIVE`、または `BEGIN DEFERRED` を選択する。     |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | `PRAGMA foreign_keys = ON/OFF` を実行する。                                                          |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | `PRAGMA synchronous = <level>` を実行する。                                                          |
| `_cache_size`                                                                                 | 整数 page 数または `-KiB` (例: `-20000`)                | `PRAGMA cache_size = <val>` を実行する。                                                             |
| `_loc`                                                                                        | `auto` または IANA timezone (例: `UTC`, `Asia/Seoul`)   | `DATETIME`/`TIMESTAMP` text column を対象 location の `*time.Time` へと parse する。                 |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | `SQLITE_OPEN_READONLY`、`SQLITE_OPEN_READWRITE`、`SQLITE_OPEN_CREATE`、または `SQLITE_OPEN_MEMORY` を設定する。 |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | boolean 値または mode 整数値                            | connection 初期化時に該当する session `PRAGMA` を適用する。                                          |

## Process 隔離を Throughput 優位性へ転換する

一見すると、別個の process で SQLite を実行することは、`cgo` を介して in-process で `sqlite3_step` を呼び出すよりも低速にならざるを得ないように思われる。しかしながら実際には、query が単一行を超える結果を返すや否や、その逆の現象が生じる。

### 行ごとの `cgo` 呼び出しに潜む Cost

従来の `cgo` SQLite driver においては、`database/sql` は 1 行かつ 1 column ずつ反復処理を駆動する。4 column を有する 1,000 行の読み取りは以下を発生させる。

- `sqlite3_step` への 1,000 回の `cgo` 呼び出し
- `sqlite3_column_type` および `sqlite3_column_int64` / `sqlite3_column_text` への 4,000 回の `cgo` 呼び出し
- Go scheduler と C stack との間における数千回に及ぶ個別の boundary crossing

### Request Pipelining と 64 KiB Batch Prefetching

`gosuda.org/sqlite3` は、`stmt.go`、`rows.go`、および `sqlite3/server/sqlite3_hooks.c` 内の 2 つの機構を中心として wire protocol を再設計することにより、行ごとの boundary crossing を排除する。

```text
Go Client (stmt.go / rows.go)                       C11 Worker (sqlite3_hooks.c)
-----------------------------                       ----------------------------
1. Pipeline in 1 flight:
   ResetAsync + BindValuesAsync
   + StmtInfoAsync + FetchRowsAsync(128)  =======>  reset -> bind -> stmt_info ->
                                                    loop sqlite3_step() up to 128 rows
                                          <=======  Batch 1 (rows 1..128 packed in 64 KiB slot)
2. Immediately fire prefetch:
   FetchRowsAsync(128) (Batch 2)          =======>  loop sqlite3_step() for rows 129..256
   While C steps Batch 2, Go caller
   scans rows 1..128 from Batch 1!        <=======  Batch 2 ready in shared memory
```

1. **Single-Flight Query Pipelining (`stmt.go`)**: `QueryContext` または `Stmt.QueryContext` が読み取り専用の statement を実行する際、`s.query()` は `reset`、`bind_values`、`stmt_info` (初回実行時)、および `fetch_rows` を単一の shared-memory flight 内で非同期に投入する。これら 4 つの操作はすべて C worker 上で連続して実行され、1 回の round trip で返却される。
2. **緊密な C Batch Loop と非同期 Prefetch (`rows.go`)**: `fetch_rows` (`sqlite3_hooks.c`) の内部では、C worker が native C loop 内で `sqlite3_step(stmt)` を進め、batch 上限に達するか、slot が満杯になるか、あるいは `SQLITE_DONE` が発生するまで、最大 `FetchSize` 行 (既定値 128) を 64 KiB の shared-memory response slot に直接 encode する。`rows.ingest()` は Batch 1 を decode すると直ちに、呼び出し元へ最初の行を返す前に Batch 2 の `FetchRowsAsync` を発火する。Go code が Batch 1 を scan している間、C worker は既に別の CPU core 上で Batch 2 の step 処理を実行している。

Apple M4 (`darwin/arm64`) 上において、同一の SQLite database に対する `gosuda.org/sqlite3` (`CGO_ENABLED=0`) と `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) の比較は、batching と pipelining の効果を明確に示している。

| Workload                            | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | 相対速度                               |
| :---------------------------------- | -------------------------------------: | ------------------------------------: | :------------------------------------- |
| **Point Select (`QueryRow` by PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01x (同等、alloc 数 1/11)**        |
| **100-Row Scan (`rows.Next`)**      |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78x 高速**                         |
| **1,000-Row Scan (`rows.Next`)**    |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77x 高速**                         |
| **Prepared Insert (Autocommit)**    |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10x 高速 (0 alloc)**               |
| **100-Row Transaction Batch**       |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01x (alloc 数 1/500)**             |

## Cancellation、Path Sandboxing、および Connection Pool Recovery

隔離された worker 内で SQLite を実行することは、driver が timeout、信頼できない SQL、および filesystem boundary を取り扱う手法をも強化する。

- **決定論的 Context Cancellation (`conn.go` および `errors.go`)**: すべての driver 呼び出しは軽量な `context.AfterFunc` guard (`cn.guard`) を設定する。server 上で低速な再帰 query や lock wait が実行されている最中に呼び出し元の `context.Context` が cancel されるか deadline を超過した場合、この guard は connection を不良として印付け、local session link を切断し、out-of-band の `Cancel()` frame を送信する。C worker は直ちに `sqlite3_interrupt(db)` を呼び出して `sqlite3_step` の block を解除し、一方 Go driver は結果として得られた `SQLITE_INTERRUPT` status を `context.Canceled` または `context.DeadlineExceeded` に写像するとともに、pool 内の connection を置換するよう `database/sql` に指示する。
- **Directory Sandboxing (`sqlsrv_pathrules.c`)**: C worker はすべての `open_v2` 呼び出しに対して `--allow-dir` path rule を強制し、symlink を解決するとともに許可された directory 外への相対的な `..` traversal を拒否する。SQL injection によって database directory から脱出したり任意の shared object が load されたりすることを防ぐため、`sqlite3_load_extension` および `SQLITE_LIMIT_ATTACHED` は既定で無効化されている。

## Repository 構成

本 repository は、top-level package が drop-in `database/sql` driver を提供する一方で、高度な custom-server 配備向けに `launcher/` および `sqlite3/` が引き続きアクセス可能となるよう構成されている。

```text
gosuda.org/sqlite3
├── driver.go / api.go         # database/sql driver 登録 ("sqlite3") および Connector API
├── dsn.go                     # clean-room mattn/go-sqlite3 DSN parser および pragma 設定
├── conn.go / tx.go            # session lifecycle、context guard、および transaction state machine
├── stmt.go / rows.go          # single-flight request pipelining および 64 KiB batch prefetching
├── errors.go                  # 型付き SQLite primary/extended error code および sentinel matching
├── autolaunch.go / hashes.go  # zero-config 内蔵 server 展開および SHA-256 pinning
├── internal/embedded/         # platform-tagged //go:embed binary (linux, darwin, windows)
├── launcher/                  # custom server 配備向けの設定可能な process supervisor
└── sqlite3/                   # 生成済み hqq-bindgen Go client および C11 SQLite server source
    └── server/                # C11 server 実装 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## 導入手順

`go get` により module を install し、`sql.Open("sqlite3", dsn)` を用いて database を開くことができる。

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **DSN および Pragma Reference**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architecture および Wire Protocol**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)