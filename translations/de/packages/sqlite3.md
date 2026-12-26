---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: CGO_ENABLED=0 database/sql Driver über Shared-Memory IPC'
description: Drop-in database/sql SQLite 3.54.1 Driver für Go mit CGO_ENABLED=0, HQQ Shared-Memory Worker Isolation, 64 KiB Batch Row Prefetching und SLSA-attestierten Binaries.
language: de
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` ist ein `CGO_ENABLED=0` `database/sql` Driver für Go, der die offizielle C-SQLite-`3.54.1`-Amalgamation innerhalb eines isolierten Worker-Prozesses über [HQQ](https://gosuda.org/hqq) Shared-Memory Rings ausführt. Er registriert sich unter dem standardmäßigen Driver-Namen `"sqlite3"`, unterstützt `github.com/mattn/go-sqlite3` DSN-Query-Parameter, bettet SLSA-attestierte vorgefertigte Server-Binaries für sechs OS- und Architektur-Targets ein und nutzt Request Pipelining mit 64 KiB Batch Prefetching, um In-Process-`cgo` bei Multi-Row-Queries zu übertreffen.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## Warum ein weiterer Go SQLite Driver?

SQLite zählt zu den am weitesten verbreiteten Softwarekomponenten der Welt; dennoch hat dessen Einsatz unter Go Entwickler historisch gesehen vor eine schwierige Abwägung zwischen Build-Einfachheit und Engine-Treue gestellt.

Auf der einen Seite steht `github.com/mattn/go-sqlite3`, der langjährige Community-Standard. Er bindet die offizielle C-SQLite-Amalgamation direkt über `cgo` an. Dadurch stehen der echte C Query Planner, die vollständige WAL-Concurrency-Semantik und ein vorhersagbares C Memory Management zur Verfügung. Der Preis dafür ist `CGO_ENABLED=1`: Lokale Builds und CI-Pipelines verlangsamen sich, minimale Scratch- oder Distroless-Container-Images erfordern passende C-Runtime-Bibliotheken, Cross-Compiling für ein anderes OS oder eine andere CPU-Architektur setzt eine vollständige C Cross-Toolchain voraus, und jede Memory Corruption in C teilt sich den Adressraum des Go-Prozesses.

Auf der anderen Seite stehen reine Go-SQLite-Ports, die durch mechanische Übersetzung der C-Amalgamation in Go-Quellcode über eine emulierte C-Runtime (`libc`) erzeugt werden. Sie stellen `CGO_ENABLED=0` wieder her, was die Builds trivial macht. Unter anhaltender Last erhöhen jedoch der übersetzte C Heap und die pro Zeile anfallenden Go-Allokationen den Garbage-Collection-Druck, und subtile Edge Cases bei Locking, Busy Timeouts oder Statement Interruption können von nativen C-Builds abweichen.

Wir haben `gosuda.org/sqlite3` entwickelt, damit Go-Anwendungen sich nicht länger zwischen `CGO_ENABLED=0` und der echten C-SQLite-Engine entscheiden müssen. Durch die Kompilierung der offiziellen SQLite-`3.54.1`-C-Amalgamation in einen dedizierten Shared-Memory Server (`hqq-sqlite-server`) und die Kommunikation über `gosuda.org/hqq` wird Ihr Go-Binary mit `CGO_ENABLED=0` kompiliert, während über eine Prozessgrenze hinweg unmodifiziertes, mit `-O3` optimiertes C-SQLite ausgeführt wird.

## Zero-Config-Ausführung: Von `go get` bis `sql.Open`

Das Ersetzen von `github.com/mattn/go-sqlite3` in einer bestehenden Go-Codebasis erfordert lediglich die Änderung des Blank-Import-Pfades. Der Driver registriert sich als `"sqlite3"` (sowie als `"hqq-sqlite"` zur expliziten Auswahl) und akzeptiert dieselben DSN-Query-Strings:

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

### Eingebettete SLSA-attestierte Worker-Binaries

Eine naheliegende Frage bei einer Bibliothek, die einen C-Worker-Prozess verwendet, lautet: _"Muss ich ein separates C-Binary zusammen mit meinem Go-Programm installieren oder ausliefern?"_

Nein. `gosuda.org/sqlite3` bettet vorgefertigte `hqq-sqlite-server`-Binaries für alle sechs wesentlichen Targets direkt in plattformspezifisch getaggte Go-Dateien ein (`internal/embedded/embed_<goos>_<goarch>.go`). Da die Build Constraints von Go ausschließlich die Datei kompilieren, die Ihrem Ziel-`GOOS` und `GOARCH` entspricht, bettet ein Cross-Compile mit `GOOS=linux GOARCH=arm64 go build` automatisch nur das ca. 1,4 MiB große `linux/arm64`-Server-Binary ein.

| Ziel-OS     | Ziel-Architektur (`GOARCH`) | Eingebettetes Binary                  | Build Toolchain & Provenance                      |
| :---------- | :-------------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`            | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`            | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                     | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                     | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Sobald `sql.Open` seine erste Verbindung herstellt, materialisiert `autolaunch.go` das eingebettete Binary in das Cache-Verzeichnis des Benutzers (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), verifiziert dessen kryptografischen SHA-256-Digest über `gosuda.org/hqq/secureexec` gegen die fest hinterlegte `ReleaseHashes`-Map in `hashes.go` und startet den Worker mit `--parent-stdin`, sodass dessen Lebensdauer strikt an Ihren Go-Prozess gebunden ist.

### Clean-Room `mattn/go-sqlite3` DSN-Kompatibilität

Um als echtes Drop-in Replacement zu fungieren, implementiert der DSN Parser (`dsn.go`) eine Clean-Room-Nachbildung der Verbindungs- und Pragma-Parameter, die in `mattn/go-sqlite3`-Codebasen gebräuchlich sind:

| DSN-Query-Parameter                                                                           | Akzeptierte Werte                                       | SQLite-Effekt                                                                                               |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :---------------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Ganzzahlige Millisekunden (z. B. `5000`)                | Ruft beim Öffnen der Session `sqlite3_busy_timeout(db, ms)` auf.                                            |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Führt `PRAGMA journal_mode = <mode>` aus.                                                                   |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Wählt `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` oder `BEGIN DEFERRED` für `db.BeginTx`.                          |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Führt `PRAGMA foreign_keys = ON/OFF` aus.                                                                   |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Führt `PRAGMA synchronous = <level>` aus.                                                                   |
| `_cache_size`                                                                                 | Ganzzahlige Pages oder `-KiB` (z. B. `-20000`)          | Führt `PRAGMA cache_size = <val>` aus.                                                                      |
| `_loc`                                                                                        | `auto` oder IANA-Zeitzone (z. B. `UTC`, `Asia/Seoul`)   | Parst `DATETIME`/`TIMESTAMP`-Textspalten in `*time.Time` in der Ziel-Location.                              |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Setzt `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` oder `SQLITE_OPEN_MEMORY`.      |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Boolesche Werte oder Modus-Ganzzahlen                   | Wendet das entsprechende Session-`PRAGMA` bei der Verbindungsinitialisierung an.                            |

## Prozessisolation als Throughput-Vorteil nutzen

Auf den ersten Blick klingt die Ausführung von SQLite in einem separaten Prozess so, als müsse sie langsamer sein als der In-Process-Aufruf von `sqlite3_step` über `cgo`. In der Praxis tritt jedoch das Gegenteil ein, sobald eine Query mehr als eine einzige Zeile zurückliefert.

### Die versteckten Kosten zeilenweiser `cgo`-Aufrufe

In einem herkömmlichen `cgo`-SQLite-Driver steuert `database/sql` die Iteration zeilen- und spaltenweise. Das Lesen von 1.000 Zeilen mit 4 Spalten löst Folgendes aus:

- 1.000 `cgo`-Aufrufe von `sqlite3_step`
- 4.000 `cgo`-Aufrufe von `sqlite3_column_type` sowie `sqlite3_column_int64` / `sqlite3_column_text`
- Tausende einzelne Boundary Crossings zwischen dem Go Scheduler und dem C Stack

### Request Pipelining und 64 KiB Batch Prefetching

`gosuda.org/sqlite3` eliminiert Boundary Crossings pro Zeile, indem das Wire Protocol anhand zweier Mechanismen in `stmt.go`, `rows.go` und `sqlite3/server/sqlite3_hooks.c` neu gestaltet wird:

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

1. **Single-Flight Query Pipelining (`stmt.go`)**: Wenn `QueryContext` oder `Stmt.QueryContext` ein lesendes Statement ausführt, übermittelt `s.query()` die Operationen `reset`, `bind_values`, `stmt_info` (bei der ersten Ausführung) und `fetch_rows` asynchron in einem einzigen Shared-Memory Flight. Alle vier Operationen werden auf dem C Worker unmittelbar nacheinander ausgeführt und in einem einzigen Round Trip zurückgegeben.
2. **Enge C-Batch-Schleifen und asynchrones Prefetch (`rows.go`)**: Innerhalb von `fetch_rows` (`sqlite3_hooks.c`) führt der C Worker `sqlite3_step(stmt)` in einer nativen C-Schleife aus und kodiert bis zu `FetchSize` Zeilen (standardmäßig 128) direkt in den 64 KiB großen Shared-Memory-Antwort-Slot, bis das Batch-Limit erreicht ist, der Slot voll ist oder `SQLITE_DONE` eintritt. Sobald `rows.ingest()` Batch 1 dekodiert, löst es `FetchRowsAsync` für Batch 2 aus, noch bevor die erste Zeile an den Aufrufer zurückgegeben wird. Während Ihr Go-Code Batch 1 scannt, verarbeitet der C Worker bereits Batch 2 auf einem anderen CPU-Kern.

Auf einem Apple M4 (`darwin/arm64`) zeigt der Vergleich von `gosuda.org/sqlite3` (`CGO_ENABLED=0`) gegen `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) auf derselben SQLite-Datenbank den Effekt von Batching und Pipelining:

| Workload                            | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Relative Geschwindigkeit                 |
| :---------------------------------- | -------------------------------------: | ------------------------------------: | :--------------------------------------- |
| **Point Select (`QueryRow` by PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1,01x (Parität, 11x weniger Allocs)**  |
| **100-Row Scan (`rows.Next`)**      |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1,78x schneller**                      |
| **1,000-Row Scan (`rows.Next`)**    |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2,77x schneller**                      |
| **Prepared Insert (Autocommit)**    |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1,10x schneller (0 Allocs)**           |
| **100-Row Transaction Batch**       |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1,01x (500x weniger Allocs)**          |

## Cancellation, Path Sandboxing und Connection-Pool-Wiederherstellung

Die Ausführung von SQLite in einem isolierten Worker verbessert zudem den Umgang des Drivers mit Timeouts, nicht vertrauenswürdigem SQL und Dateisystemgrenzen:

- **Deterministische Context Cancellation (`conn.go` und `errors.go`)**: Jeder Driver-Aufruf aktiviert einen leichtgewichtigen `context.AfterFunc`-Guard (`cn.guard`). Wird der `context.Context` des Aufrufers abgebrochen oder läuft dessen Deadline ab, während eine langsame rekursive Query oder ein Lock Wait auf dem Server läuft, markiert der Guard die Verbindung als ungültig, beendet den lokalen Session-Link und sendet ein Out-of-Band-`Cancel()`-Frame. Der C Worker ruft umgehend `sqlite3_interrupt(db)` auf und entsperrt damit `sqlite3_step`, während der Go Driver den resultierenden `SQLITE_INTERRUPT`-Status auf `context.Canceled` oder `context.DeadlineExceeded` abbildet und `database/sql` anweist, die Verbindung im Pool zu ersetzen.
- **Directory Sandboxing (`sqlsrv_pathrules.c`)**: Der C Worker setzt bei jedem `open_v2`-Aufruf `--allow-dir`-Pfadregeln durch, indem er Symlinks auflöst und relatives `..`-Traversal außerhalb des erlaubten Verzeichnisses ablehnt. `sqlite3_load_extension` und `SQLITE_LIMIT_ATTACHED` sind standardmäßig deaktiviert, sodass eine SQL Injection weder aus dem Datenbankverzeichnis ausbrechen noch beliebige Shared Objects laden kann.

## Repository-Struktur

Das Repository ist so aufgebaut, dass das Top-Level-Package den Drop-in `database/sql` Driver bereitstellt, während `launcher/` und `sqlite3/` für fortgeschrittene Custom-Server-Deployments zugänglich bleiben:

```text
gosuda.org/sqlite3
├── driver.go / api.go         # Registrierung des database/sql Drivers ("sqlite3") und Connector API
├── dsn.go                     # Clean-Room mattn/go-sqlite3 DSN Parser und Pragma-Konfiguration
├── conn.go / tx.go            # Session-Lebenszyklus, Context Guard und Transaktions-Zustandsautomat
├── stmt.go / rows.go          # Single-Flight Request Pipelining und 64 KiB Batch Prefetching
├── errors.go                  # Typisierte primäre/erweiterte SQLite-Fehlercodes und Sentinel Matching
├── autolaunch.go / hashes.go  # Zero-Config Materialisierung des eingebetteten Servers und SHA-256-Pinning
├── internal/embedded/         # Plattformspezifisch getaggte //go:embed Binaries (linux, darwin, windows)
├── launcher/                  # Konfigurierbarer Process Supervisor für Custom-Server-Deployments
└── sqlite3/                   # Generierter hqq-bindgen Go Client und C11-SQLite-Server-Quellcode
    └── server/                # C11-Server-Implementierung (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Erste Schritte

Installieren Sie das Modul mit `go get` und öffnen Sie Ihre Datenbank mit `sql.Open("sqlite3", dsn)`:

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **DSN & Pragma Reference**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architecture & Wire Protocol**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)
