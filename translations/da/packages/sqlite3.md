---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: CGO_ENABLED=0 database/sql driver over shared-memory IPC'
description: Drop-in database/sql SQLite 3.54.1 driver til Go med CGO_ENABLED=0, HQQ shared-memory worker-isolering, 64 KiB batch row prefetching og SLSA-attesterede binære filer.
language: da
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` er en `CGO_ENABLED=0` `database/sql` driver til Go, der afvikler den oprindelige C SQLite `3.54.1` amalgamation i en isoleret worker-proces over [HQQ](https://gosuda.org/hqq) shared-memory rings. Den registreres under det gængse `"sqlite3"` driver-navn, understøtter `github.com/mattn/go-sqlite3` DSN query parameters, indlejrer SLSA-attesterede forudbyggede server-binære filer til seks OS- og arkitekturmål og anvender request pipelining med 64 KiB batch prefetching for at overgå in-process `cgo` ved multi-row forespørgsler.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## Hvorfor endnu en Go SQLite driver?

SQLite er en af de mest udbredte stykker software i verden, men brugen heraf fra Go har historisk tvunget ingeniører til et ubekvemt valg mellem byggesimplificitet og engine-nøjagtighed.

På den ene side står `github.com/mattn/go-sqlite3`, den mangeårige fællesskabsstandard. Den indkapsler den officielle C SQLite amalgamation direkte via `cgo`. Man opnår den egentlige C query planner, fuld WAL concurrency-semantik samt forudsigelig C memory management. Omkostningen er `CGO_ENABLED=1`: lokale builds og CI-pipelines bliver langsommere, minimale scratch- eller distroless container-images kræver matchende C runtime libraries, cross-compiling til et andet OS eller en anden CPU-arkitektur forudsætter en komplet C cross-toolchain, og enhver memory corruption i C deler Go-processens adresserum.

På den anden side findes pure-Go SQLite-ports, som er genereret ved mekanisk at oversætte C amalgamation til Go-kildekode over en emuleret C runtime (`libc`). De genopretter `CGO_ENABLED=0`, hvilket gør builds trivielle. Under vedvarende belastninger forøger den oversatte C heap og Go-allokeringer pr. række imidlertid garbage-collection-presset, og subtile grænsetilfælde ved locking, busy timeouts eller statement interruption kan afvige fra native C builds.

Vi konstruerede `gosuda.org/sqlite3`, så Go-applikationer ikke behøver at vælge mellem `CGO_ENABLED=0` og den egentlige C SQLite engine. Ved at kompilere den officielle SQLite `3.54.1` C amalgamation til en dedikeret shared-memory server (`hqq-sqlite-server`) og kommunikere over `gosuda.org/hqq`, kompileres ens Go-binære fil med `CGO_ENABLED=0`, alt imens uændret, `-O3`-optimeret C SQLite eksekveres på tværs af en procesgrænse.

## Zero-config eksekvering: Fra `go get` til `sql.Open`

Udskiftning af `github.com/mattn/go-sqlite3` i en eksisterende Go-kodebase kræver udelukkende en ændring af den tomme import-sti. Driveren registreres som `"sqlite3"` (og `"hqq-sqlite"` til eksplicit udvælgelse) og accepterer de samme DSN query strings:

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

### Indlejrede SLSA-attesterede worker-binære filer

Et naturligt spørgsmål, når man erfarer, at et bibliotek benytter en C worker-proces, er: _"Skal jeg installere eller levere en særskilt C-binær fil sammen med mit Go-program?"_

Nej. `gosuda.org/sqlite3` indlejrer forudbyggede `hqq-sqlite-server` binære filer til alle seks hovedmål direkte i platform-taggede Go-filer (`internal/embedded/embed_<goos>_<goarch>.go`). Eftersom Go's build constraints udelukkende kompilerer den fil, der modsvarer ens mål-`GOOS` og -`GOARCH`, indlejrer en cross-compiling `GOOS=linux GOARCH=arm64 go build` automatisk kun `linux/arm64` server-binæren på ca. 1,4 MiB.

| Mål-OS      | Mål-arkitektur (`GOARCH`) | Indlejret binær fil                   | Build toolchain og provenance                     |
| :---------- | :------------------------ | :------------------------------------ | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`          | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`          | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                   | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                   | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Når `sql.Open` etablerer sin første forbindelse, materialiserer `autolaunch.go` den indlejrede binære fil i brugerens cache-bibliotek (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), verificerer dens kryptografiske SHA-256 digest mod den fastgjorte `ReleaseHashes` map i `hashes.go` via `gosuda.org/hqq/secureexec`, og starter workeren med `--parent-stdin`, så dens levetid er strengt bundet til Go-processen.

### Clean-room `mattn/go-sqlite3` DSN-kompatibilitet

For at fungere som en egentlig drop-in-erstatning implementerer DSN parser (`dsn.go`) en clean-room kopi af de forbindelses- og pragma-parametre, som anvendes på tværs af `mattn/go-sqlite3` kodebaser:

| DSN query parameter                                                                           | Accepterede værdier                                     | SQLite-effekt                                                                                               |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :---------------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Heltalsmillisekunder (f.eks. `5000`)                    | Kalder `sqlite3_busy_timeout(db, ms)` ved åbning af session.                                                |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Eksekverer `PRAGMA journal_mode = <mode>`.                                                                  |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Vælger `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` eller `BEGIN DEFERRED` til `db.BeginTx`.                        |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Eksekverer `PRAGMA foreign_keys = ON/OFF`.                                                                  |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Eksekverer `PRAGMA synchronous = <level>`.                                                                  |
| `_cache_size`                                                                                 | Heltalssider eller `-KiB` (f.eks. `-20000`)             | Eksekverer `PRAGMA cache_size = <val>`.                                                                     |
| `_loc`                                                                                        | `auto` eller IANA tidszone (f.eks. `UTC`, `Asia/Seoul`) | Parser `DATETIME`/`TIMESTAMP` tekstkolonner til `*time.Time` i mål-lokationen.                              |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Sætter `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` eller `SQLITE_OPEN_MEMORY`.    |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Booleske værdier eller mode-heltal                      | Anvender den tilsvarende session `PRAGMA` ved forbindelsesinitialisering.                                   |

## Omdannelse af procesisolering til en throughput-fordel

Ved første øjekast kan afvikling af SQLite i en særskilt proces synes at måtte være langsommere end at kalde `sqlite3_step` in-process via `cgo`. I praksis indtræffer det modsatte, så snart en forespørgsel returnerer mere end én enkelt række.

### Den skjulte omkostning ved række-for-række `cgo`-kald

I en konventionel `cgo` SQLite driver styrer `database/sql` iterationen én række og én kolonne ad gangen. Læsning af 1.000 rækker med 4 kolonner udløser:

- 1.000 `cgo`-kald til `sqlite3_step`
- 4.000 `cgo`-kald til `sqlite3_column_type` og `sqlite3_column_int64` / `sqlite3_column_text`
- Tusindvis af individuelle grænseoverskridelser mellem Go scheduler og C stack

### Request pipelining og 64 KiB batch prefetching

`gosuda.org/sqlite3` eliminerer rækkevise grænseoverskridelser ved at redesigne wire protocol omkring to mekanismer i `stmt.go`, `rows.go` og `sqlite3/server/sqlite3_hooks.c`:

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

1. **Single-flight query pipelining (`stmt.go`)**: Når `QueryContext` eller `Stmt.QueryContext` eksekverer et read-only statement, indsender `s.query()` asynkront `reset`, `bind_values`, `stmt_info` (ved første eksekvering) og `fetch_rows` i én samlet shared-memory flight. Alle fire operationer udføres i umiddelbar rækkefølge på C workeren og returnerer i én enkelt round trip.
2. **Stramme C batch loops og asynkron prefetch (`rows.go`)**: Inde i `fetch_rows` (`sqlite3_hooks.c`) kalder C workeren `sqlite3_step(stmt)` i et native C loop og koder op til `FetchSize` rækker (standard 128) direkte ind i det 64 KiB store shared-memory response slot, indtil batch-grænsen nås, slottet er fyldt, eller `SQLITE_DONE` indtræffer. Så snart `rows.ingest()` afkoder Batch 1, afsendes `FetchRowsAsync` for Batch 2, før den første række returneres til kalderen. Mens Go-koden scanner Batch 1, afvikler C workeren allerede Batch 2 på en anden CPU-kerne.

På Apple M4 (`darwin/arm64`) demonstrerer en sammenligning af `gosuda.org/sqlite3` (`CGO_ENABLED=0`) mod `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) på den samme SQLite-database effekten af batching og pipelining:

| Belastning                          | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Relativ hastighed                         |
| :---------------------------------- | -------------------------------------: | ------------------------------------: | :---------------------------------------- |
| **Point Select (`QueryRow` by PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01x (paritet, 11x færre allocs)**     |
| **100-Row Scan (`rows.Next`)**      |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78x hurtigere**                       |
| **1,000-Row Scan (`rows.Next`)**    |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77x hurtigere**                       |
| **Prepared Insert (Autocommit)**    |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10x hurtigere (0 allocs)**            |
| **100-Row Transaction Batch**       |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01x (500x færre allocs)**             |

## Annullering, path sandboxing og genopretning af connection pool

Afvikling af SQLite i en isoleret worker styrker ligeledes den måde, hvorpå driveren håndterer timeouts, ikke-betroet SQL og filsystemgrænser:

- **Deterministisk context cancellation (`conn.go` og `errors.go`)**: Ethvert driver-kald armerer en letvægts `context.AfterFunc` guard (`cn.guard`). Hvis kalderens `context.Context` annulleres, eller dets deadline udløber, mens en langsom rekursiv forespørgsel eller lock wait kører på serveren, markerer guarden forbindelsen som ugyldig, afbryder den lokale sessionsforbindelse og sender en out-of-band `Cancel()` frame. C workeren kalder omgående `sqlite3_interrupt(db)` og frigør `sqlite3_step`, mens Go-driveren mapper den resulterende `SQLITE_INTERRUPT` status til `context.Canceled` eller `context.DeadlineExceeded` og instruerer `database/sql` i at udskifte forbindelsen i poolen.
- **Directory sandboxing (`sqlsrv_pathrules.c`)**: C workeren håndhæver `--allow-dir` path rules ved hvert `open_v2`-kald, opløser symlinks og afviser relativ `..`-traversal uden for det tilladte bibliotek. `sqlite3_load_extension` og `SQLITE_LIMIT_ATTACHED` er deaktiveret som standard, så SQL injection ikke kan bryde ud af databasebiblioteket eller indlæse vilkårlige shared objects.

## Repository-struktur

Repositoriet er struktureret således, at top-level pakken udgør drop-in `database/sql` driveren, mens `launcher/` og `sqlite3/` forbliver tilgængelige til avancerede custom-server implementeringer:

```text
gosuda.org/sqlite3
├── driver.go / api.go         # database/sql driver-registrering ("sqlite3") og Connector API
├── dsn.go                     # Clean-room mattn/go-sqlite3 DSN parser og pragma-konfiguration
├── conn.go / tx.go            # Session-livscyklus, context guard og transaction state machine
├── stmt.go / rows.go          # Single-flight request pipelining og 64 KiB batch prefetching
├── errors.go                  # Typede SQLite primary/extended error codes og sentinel matching
├── autolaunch.go / hashes.go  # Zero-config indlejret server-materialisering og SHA-256 pinning
├── internal/embedded/         # Platform-taggede //go:embed binære filer (linux, darwin, windows)
├── launcher/                  # Konfigurerbar process supervisor til custom server-implementeringer
└── sqlite3/                   # Genereret hqq-bindgen Go client og C11 SQLite server-kildekode
    └── server/                # C11 server-implementering (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Kom i gang

Installer modulet med `go get` og åbn din database med `sql.Open("sqlite3", dsn)`:

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **DSN & Pragma Reference**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architecture & Wire Protocol**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)