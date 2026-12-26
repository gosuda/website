---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: Shared-Memory IPC 기반 CGO_ENABLED=0 database/sql Driver'
description: CGO_ENABLED=0, HQQ shared-memory worker isolation, 64 KiB batch row prefetching, 및 SLSA-attested binary를 지원하는 Go용 drop-in database/sql SQLite 3.54.1 driver입니다.
language: ko
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3`는 [HQQ](https://gosuda.org/hqq) shared-memory ring을 통해 격리된 worker process 내부에서 upstream C SQLite `3.54.1` amalgamation을 실행하는 Go용 `CGO_ENABLED=0` `database/sql` driver입니다. 이 라이브러리는 표준 `"sqlite3"` driver 이름으로 등록되며, `github.com/mattn/go-sqlite3` DSN query parameter를 지원하고, 6종의 OS 및 architecture target을 대상으로 하는 SLSA-attested 사전 빌드 server binary를 내장하며, multi-row query에서 in-process `cgo`를 능가하는 성능을 달성하기 위해 64 KiB batch prefetching과 함께 request pipelining을 사용합니다.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## 왜 또 다른 Go SQLite Driver가 필요한가?

SQLite는 전 세계에서 가장 널리 배포된 소프트웨어 중 하나이지만, Go에서 이를 사용하는 작업은 역사적으로 엔지니어들에게 build 단순성과 engine 충실성 사이의 불편한 선택을 강요해 왔습니다.

한쪽에는 오랫동안 커뮤니티 표준으로 자리 잡은 `github.com/mattn/go-sqlite3`가 있습니다. 이는 `cgo`를 통해 공식 C SQLite amalgamation을 직접 래핑합니다. 이를 사용하면 실제 C query planner, 완전한 WAL concurrency semantics, 그리고 예측 가능한 C memory management를 얻을 수 있습니다. 그 대가는 `CGO_ENABLED=1`입니다. 로컬 build 및 CI pipeline이 느려지고, 최소화된 scratch 또는 distroless container image에는 일치하는 C runtime library가 필요하며, 다른 OS나 CPU architecture로 cross-compiling하려면 완전한 C cross-toolchain이 요구되고, C 영역에서 발생하는 모든 memory corruption이 Go process의 address space를 공유하게 됩니다.

다른 한쪽에는 emulated C runtime(`libc`) 위에서 C amalgamation을 Go 소스 코드로 기계적으로 변환하여 생성한 pure-Go SQLite port가 있습니다. 이들은 `CGO_ENABLED=0`을 복원하여 build를 매우 단순하게 만듭니다. 그러나 지속적인 workload 환경에서는 변환된 C heap과 per-row Go allocation이 garbage-collection 부담을 증가시키며, locking, busy timeout 또는 statement interruption과 관련된 미묘한 edge case에서 native C build와 동작이 달라질 수 있습니다.

당사는 Go 애플리케이션이 `CGO_ENABLED=0`과 실제 C SQLite engine 중 하나를 선택할 필요가 없도록 `gosuda.org/sqlite3`를 구축하였습니다. 공식 SQLite `3.54.1` C amalgamation을 전용 shared-memory server(`hqq-sqlite-server`)로 컴파일하고 `gosuda.org/hqq`를 통해 통신함으로써, 귀하의 Go binary는 `CGO_ENABLED=0`으로 컴파일되면서도 process boundary 너머에서 수정되지 않은 `-O3` 최적화 C SQLite를 실행합니다.

## Zero-Config 실행: `go get`에서 `sql.Open`까지

기존 Go codebase에서 `github.com/mattn/go-sqlite3`를 교체하려면 blank import path만 변경하면 됩니다. 이 driver는 `"sqlite3"`(명시적 선택을 위한 `"hqq-sqlite"` 포함)로 등록되며 동일한 DSN query string을 허용합니다.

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

### 내장된 SLSA-Attested Worker Binary

어떤 라이브러리가 C worker process를 사용한다는 설명을 들었을 때 자연스럽게 제기되는 질문은 다음과 같습니다. _"내 Go 프로그램과 함께 별도의 C binary를 설치하거나 배포해야 합니까?"_

그렇지 않습니다. `gosuda.org/sqlite3`는 6개 주요 target 모두에 대한 사전 빌드 `hqq-sqlite-server` binary를 platform-tagged Go 파일(`internal/embedded/embed_<goos>_<goarch>.go`) 내부에 직접 내장합니다. Go의 build constraint는 target `GOOS` 및 `GOARCH`와 일치하는 파일만 컴파일하므로, `GOOS=linux GOARCH=arm64 go build`로 cross-compiling하면 약 1.4 MiB 크기의 `linux/arm64` server binary만 자동으로 내장됩니다.

| Target OS   | Target Arch (`GOARCH`) | Embedded Binary                       | Build Toolchain & Provenance                      |
| :---------- | :--------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

`sql.Open`이 최초 connection을 수립할 때, `autolaunch.go`는 내장된 binary를 사용자 cache directory(`$XDG_CACHE_HOME/hqq/bin/<sha256>/`)에 구체화(materialize)하고, `gosuda.org/hqq/secureexec`를 통해 `hashes.go`의 고정된 `ReleaseHashes` map에 대해 cryptographic SHA-256 digest를 검증한 뒤, worker의 수명이 Go process에 엄격하게 귀속되도록 `--parent-stdin` 옵션과 함께 worker를 생성(spawn)합니다.

### Clean-Room `mattn/go-sqlite3` DSN 호환성

진정한 drop-in replacement로 동작하기 위해 DSN parser(`dsn.go`)는 `mattn/go-sqlite3` codebase 전반에서 사용되는 connection 및 pragma 설정 항목의 clean-room 복제본을 구현합니다.

| DSN Query Parameter                                                                           | 허용 값                                                 | SQLite 효과                                                                                          |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :--------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | 정수 밀리초 (예: `5000`)                                | session open 시 `sqlite3_busy_timeout(db, ms)`를 호출합니다.                                         |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | `PRAGMA journal_mode = <mode>`를 실행합니다.                                                         |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | `db.BeginTx`에 대해 `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE`, 또는 `BEGIN DEFERRED`를 선택합니다.        |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | `PRAGMA foreign_keys = ON/OFF`를 실행합니다.                                                         |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | `PRAGMA synchronous = <level>`를 실행합니다.                                                         |
| `_cache_size`                                                                                 | 정수 page 수 또는 `-KiB` (예: `-20000`)                 | `PRAGMA cache_size = <val>`를 실행합니다.                                                            |
| `_loc`                                                                                        | `auto` 또는 IANA timezone (예: `UTC`, `Asia/Seoul`)     | `DATETIME`/`TIMESTAMP` text column을 target location의 `*time.Time`으로 파싱합니다.                  |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE`, 또는 `SQLITE_OPEN_MEMORY`를 설정합니다. |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | boolean 또는 mode 정수                                  | connection 초기화 시 해당 session `PRAGMA`를 적용합니다.                                             |

## Process Isolation을 Throughput 이점으로 전환

얼핏 보기에 별도 process에서 SQLite를 실행하는 것은 `cgo`를 통해 in-process로 `sqlite3_step`을 호출하는 것보다 반드시 느릴 것처럼 들립니다. 그러나 실제로는 query가 단일 행(row) 이상을 반환하는 순간 정반대의 결과가 나타납니다.

### Row-by-Row `cgo` 호출의 숨겨진 비용

전통적인 `cgo` SQLite driver에서 `database/sql`은 한 번에 하나의 row와 하나의 column씩 iteration을 구동합니다. 4개의 column을 가진 1,000개의 row를 읽으면 다음이 발생합니다.

- `sqlite3_step`에 대한 1,000회의 `cgo` 호출
- `sqlite3_column_type` 및 `sqlite3_column_int64` / `sqlite3_column_text`에 대한 4,000회의 `cgo` 호출
- Go scheduler와 C stack 사이의 수천 회에 달하는 개별 boundary crossing

### Request Pipelining 및 64 KiB Batch Prefetching

`gosuda.org/sqlite3`는 `stmt.go`, `rows.go`, 및 `sqlite3/server/sqlite3_hooks.c`의 두 가지 메커니즘을 중심으로 wire protocol을 재설계하여 per-row boundary crossing을 제거합니다.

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

1. **Single-Flight Query Pipelining (`stmt.go`)**: `QueryContext` 또는 `Stmt.QueryContext`가 read-only statement를 실행할 때, `s.query()`는 단일 shared-memory flight로 `reset`, `bind_values`, `stmt_info`(최초 실행 시), 및 `fetch_rows`를 비동기적으로 제출합니다. 이 네 가지 작업은 C worker에서 연속으로 실행되며 한 번의 round trip으로 반환됩니다.
2. **밀집 C Batch Loop 및 비동기 Prefetch (`rows.go`)**: `fetch_rows`(`sqlite3_hooks.c`) 내부에서 C worker는 native C loop로 `sqlite3_step(stmt)`를 진행하며, batch 한도에 도달하거나, slot이 가득 차거나, `SQLITE_DONE`이 발생할 때까지 최대 `FetchSize`개의 row(기본값 128)를 64 KiB shared-memory response slot에 직접 인코딩합니다. `rows.ingest()`가 Batch 1을 디코딩하는 즉시 호출자에게 첫 번째 row를 반환하기 전에 Batch 2에 대한 `FetchRowsAsync`를 발행합니다. 귀하의 Go 코드가 Batch 1을 스캔하는 동안, C worker는 이미 다른 CPU core에서 Batch 2를 진행하고 있습니다.

Apple M4(`darwin/arm64`)에서 동일한 SQLite database에 대해 `gosuda.org/sqlite3`(`CGO_ENABLED=0`)와 `github.com/mattn/go-sqlite3`(`CGO_ENABLED=1`)를 비교하면 batching 및 pipelining의 효과가 명확히 드러납니다.

| Workload                            | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | 상대 속도                            |
| :---------------------------------- | -------------------------------------: | ------------------------------------: | :----------------------------------- |
| **Point Select (`QueryRow` by PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01배 (동등, alloc 11배 감소)**   |
| **100-Row Scan (`rows.Next`)**      |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78배 빠름**                      |
| **1,000-Row Scan (`rows.Next`)**    |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77배 빠름**                      |
| **Prepared Insert (Autocommit)**    |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10배 빠름 (0 alloc)**            |
| **100-Row Transaction Batch**       |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01배 (alloc 500배 감소)**        |

## Cancellation, Path Sandboxing, 및 Connection Pool Recovery

격리된 worker에서 SQLite를 실행하면 driver가 timeout, 신뢰할 수 없는 SQL, 및 filesystem boundary를 처리하는 방식 또한 강화됩니다.

- **결정론적 Context Cancellation (`conn.go` 및 `errors.go`)**: 모든 driver 호출은 경량 `context.AfterFunc` guard(`cn.guard`)를 설정합니다. server에서 느린 recursive query 또는 lock wait가 실행되는 도중 호출자의 `context.Context`가 취소되거나 deadline이 만료되면, guard는 해당 connection을 불량(bad)으로 표시하고, 로컬 session link를 종료하며, out-of-band `Cancel()` frame을 전송합니다. C worker는 즉시 `sqlite3_interrupt(db)`를 호출하여 `sqlite3_step`의 차단을 해제하고, Go driver는 그 결과로 반환된 `SQLITE_INTERRUPT` 상태를 `context.Canceled` 또는 `context.DeadlineExceeded`로 매핑하며 `database/sql`에 pool 내 connection을 교체하도록 지시합니다.
- **Directory Sandboxing (`sqlsrv_pathrules.c`)**: C worker는 모든 `open_v2` 호출에서 `--allow-dir` path rule을 강제하며, symlink를 해석하고 허용된 directory 외부로의 상대 경로 `..` traversal을 거부합니다. SQL injection이 database directory를 벗어나거나 임의의 shared object를 로드할 수 없도록 `sqlite3_load_extension` 및 `SQLITE_LIMIT_ATTACHED`는 기본적으로 비활성화되어 있습니다.

## Repository 구조

이 repository는 최상위 package가 drop-in `database/sql` driver를 제공하는 한편, 고급 custom-server 배포를 위해 `launcher/` 및 `sqlite3/`에 계속 접근할 수 있도록 구성되어 있습니다.

```text
gosuda.org/sqlite3
├── driver.go / api.go         # database/sql driver 등록("sqlite3") 및 Connector API
├── dsn.go                     # Clean-room mattn/go-sqlite3 DSN parser 및 pragma 설정
├── conn.go / tx.go            # Session lifecycle, context guard, 및 transaction state machine
├── stmt.go / rows.go          # Single-flight request pipelining 및 64 KiB batch prefetching
├── errors.go                  # 타입화된 SQLite primary/extended error code 및 sentinel 매칭
├── autolaunch.go / hashes.go  # Zero-config 내장 server 구체화 및 SHA-256 고정(pinning)
├── internal/embedded/         # Platform-tagged //go:embed binary (linux, darwin, windows)
├── launcher/                  # Custom server 배포를 위한 구성 가능한 process supervisor
└── sqlite3/                   # 생성된 hqq-bindgen Go client 및 C11 SQLite server 소스
    └── server/                # C11 server 구현체 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## 시작하기

`go get`으로 module을 설치하고 `sql.Open("sqlite3", dsn)`으로 database를 여십시오.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **DSN 및 Pragma 참조**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architecture 및 Wire Protocol**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)
