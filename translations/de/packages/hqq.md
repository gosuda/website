---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Isolierung von C-Bibliotheken gegenüber Go über Cache-Line-Shared-Memory'
description: Zero-cgo-IPC-Runtime, IDL-Compiler (hqq-bindgen) und verifizierter Process-Supervisor zur Ausführung nativer C11-Bibliotheken in isolierten Worker-Prozessen über Shared-Memory-Rings.
language: de
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` ist eine Zero-cgo-Inter-Process-Communication-Runtime und eine Codegenerierungs-Toolchain für Go und C11. Sie isoliert native C-Bibliotheken in separaten OS-Worker-Prozessen und verbindet sie über per Memory-Mapping eingebundene, Cache-Line-ausgerichtete Shared-Memory-Rings mit Go-Aufrufern. Das Projekt vereint zwei Transportebenen (`StandardLink` für dedizierte Single-Producer-Single-Consumer-Sessions und `Advanced` für Multi-Worker-MPMC-Dispatch), den IDL-Compiler `hqq-bindgen` sowie einen manipulationssicher verifizierten Process-Supervisor (`secureexec` und `launch`).

```bash
go get gosuda.org/hqq
```

## Der Preis eines gemeinsamen Adressraums mit C

Jeder Go-Systementwickler gelangt irgendwann an dieselbe Weggabelung. Man entwickelt einen Go-Service, der sich mit `CGO_ENABLED=0` in Sekunden kompilieren lässt, als einzelne statische Binary ausgeliefert wird, sich ohne Sysroot von einem Laptop für Linux- oder Windows-Ziele cross-kompilieren lässt und innerhalb eines speichersicheren, Garbage-Collection-verwalteten Heaps läuft. Anschließend wird eine ausgereifte C-Bibliothek benötigt: SQLite für eingebettete relationale Speicherung, Zstandard (`libzstd`) für Dictionary-Kompression oder eine hardwarebeschleunigte Medien- oder Kryptographiebibliothek.

Die Aktivierung von `cgo` zur Einbindung dieser C-Bibliothek in den Go-Prozess löst das unmittelbare Bindungsproblem, führt jedoch drei strukturelle Verbindlichkeiten ein:

1. **Kopplung von Toolchain und Cross-Compilation**: `CGO_ENABLED=1` erfordert für jedes Zielbetriebssystem und jede Zielarchitektur einen C-Compiler, die jeweiligen libc-Header und einen Plattform-Linker. Die Erstellung von `linux/arm64`- oder `windows/arm64`-Artefakten auf einer `darwin/arm64`-Workstation verwandelt einen einzelnen `go build`-Befehl in eine Matrix aus Cross-Compilern und Sysroots.
2. **Scheduling-Overhead in der Runtime**: Jeder `cgo`-Aufruf überschreitet die Grenze der Go-Runtime, wechselt von einem wachsenden Goroutine-Stack auf einen System-Stack und bindet einen OS-Thread (`M`). Bei feingranularen Aufrufen summieren sich der Übergangsaufwand (~50 bis 150 ns pro Aufruf) und die Scheduler-Contention rasch.
3. **Kollaps der Fault-Domain**: C-Code läuft in demselben virtuellen Adressraum wie die Go-Runtime. Ein einziger Out-of-Bounds-Schreibzugriff, ein Use-after-Free, ein Stack-Overflow oder ein `abort()` innerhalb einer C-Funktion korrumpiert die Metadaten des Go-Heaps oder beendet den gesamten Serverprozess umgehend, wobei `recover()` umgangen und jede laufende HTTP- oder RPC-Anfrage mit in den Absturz gerissen wird.

Wenn Teams versuchen, `cgo` zu vermeiden, erzwingen die gängigen Alternativen einen anderen Kompromiss. Rein in Go gehaltene mechanische Übersetzungen von C-Codebasen bewahren zwar `CGO_ENABLED=0`, hinken jedoch häufig den Upstream-C-Releases hinterher, bringen eine emulierte Schicht für virtuellen Speicher mit sich und allozieren unter Last stark. Die Auslagerung der C-Bibliothek in einen Hilfsprozess über Loopback-TCP oder Unix-Domain-Sockets stellt die Fault-Isolation wieder her, doch zahlt jeder Aufruf den Preis zweier Kernel-Kontextwechsel, Kopien in Socket-Buffern sowie der Wire-Serialisierung.

Wir haben HQQ auf Grundlage einer direkten Frage entwickelt: Was wäre, wenn die C-Bibliothek in einem separaten OS-Prozess mit eigenem virtuellen Adressraum lebte, während Go und C Frames unmittelbar über geteilte CPU-Cache-Lines austauschten, ohne auf dem Fast Path in den Kernel zu wechseln?

| Integrationsmodell                  | `CGO_ENABLED=0` | Fault-Isolation    | Fast-Path-Syscalls | Heap-Allokationen pro Aufruf | Upstream-C11-Treue |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ------------------------: | :-------------------- |
| **`cgo` In-Process-Linking**       | Nein            | Keine (geteilter Heap) |              0 |                   0 bis 1+ | Exaktes Upstream-C    |
| **Socket- / Pipe-Subprozess-RPC**  | Ja              | Prozessgrenze      |             2 bis 4 |  Mehrere (Framing + I/O) | Exaktes Upstream-C    |
| **Mechanische C-zu-Go-Übersetzung**| Ja              | In-Process-Go      |                  0 |     Hoch bei komplexen Aufrufen | Emulierte C-Runtime |
| **HQQ Shared-Memory-IPC**          | Ja              | Prozessgrenze      |  0 (adaptives Spin) |        0 (`StandardLink`) | Exaktes Upstream-C    |

## Architektonischer Überblick: Vier Schichten über Prozessgrenzen hinweg

HQQ trennt die Prozessisolierung in vier zusammensetzbare Schichten, sodass die Mechanik der Shared-Memory-Rings, die typisierte RPC-Codegenerierung, die Verifikation der Binärintegrität und die Überwachung der Kindprozesse unabhängig voneinander bleiben.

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

### 1. Shared-Memory-Transport (`gosuda.org/hqq` und `c/`)

Das Basispaket `gosuda.org/hqq` und sein C11-Gegenstück in `c/` implementieren zwei Shared-Memory-Transportmodi über POSIX `mmap` (Linux und macOS) sowie Win32 `CreateFileMappingW` (Windows). Jedes geteilte Segment beginnt mit einem verifizierten `HQQ_STL3`-Superblock, der Protokollversion, Buffer-Geometrie und Endpunkt-PIDs festlegt, bevor irgendein Ring-Index gelesen wird.

Sämtliche heißen Steuerwörter und Slot-Header sind an 64-Byte-Cache-Line-Grenzen ausgerichtet, sodass Producer- und Consumer-Cores niemals durch False Sharing um dieselbe Cache-Line konkurrieren.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Feld      | Offset |         Größe | Semantik                                                                                                                  |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | Monotoner Sequenzzähler. Ungerade Werte kennzeichnen einen laufenden Schreibvorgang; gerade Werte veröffentlichen ein abgeschlossenes Frame per Store-Release. |
| `len`     | `0x08` |          4 B | Byte-Länge der in den Slot geschriebenen Payload (`0 <= len <= BufferSize`).                                                      |
| `flags`   | `0x0C` |          4 B | Frame-Steuerbits (Fortsetzung, Fehlerstatus oder Shutdown-Hinweis).                                                       |
| `payload` | `0x40` | `BufferSize` | Zusammenhängender Payload-Bereich, der ohne Zwischenkopien direkt an Ort und Stelle gelesen und beschrieben wird.                                           |

Aufrufer wählen je nach Nebenläufigkeitsstruktur zwischen zwei Transportebenen:

- **`StandardLink` (1:1-SPSC-Session)**: Verbindet eine Client- und eine Server-Session über dedizierte Request- und Response-Slots, die durch einen Sequence-Lock (`SeqLock`) geschützt sind. Auf dem Fast Path serialisiert der Schreiber unmittelbar in den eingebundenen Slot und bestätigt dies mit einem atomaren Store-Release; der Leser führt zunächst ein kurzes Spin-Waiting im User Space aus, bevor er auf OS-Wake-Primitives zurückfällt (`futex` unter Linux, `__ulock_wait` unter macOS, `WaitOnAddress` unter Windows). Ein Single-Frame-Roundtrip wird in ~200 ns bei `0 allocs/op` abgeschlossen.
- **`Advanced` (MPMC-Dispatch-Ring)**: Multiplext `M` nebenläufige Go-Aufrufer über `N` C-Worker-Threads mithilfe eines lock-freien Multi-Producer-Multi-Consumer-Submission-Rings, eines gemeinsamen Slot-Pools und einer indizierten Completion-Table. Aufrufer reservieren einen Slot, veröffentlichen den Slot-Index im Ring und warten auf ihren Completion-Eintrag, während die Worker-Threads Anfragen aus der Reihe (out of order) entnehmen und abschließen.

Beide Ebenen überwachen die Erreichbarkeit der Gegenseite (Peer Liveness) kontinuierlich. Jeder Endpunkt aktualisiert über `Heartbeat()` einen atomaren monotonen Zeitstempel und prüft während des Wartens `PeerAlive(timeout)`. Stürzt ein Worker-Prozess mitten in einem Aufruf ab, erkennt die Gegenseite den veralteten Heartbeat oder die beendete PID sofort, bricht blockierte Wartezeiten mit `ErrPeerGone` ab und unterstützt eine atomare Session-Übernahme (`Takeover`), ohne blockierte Shared-Memory-Dateien zurückzulassen.

### 2. Zero-Allocation-RPC und generationsgeprüfte Handles (`gosuda.org/hqq/bindgen`)

Das manuelle Schreiben von Shared-Memory-Framing für eine C-Bibliothek mit Dutzenden von Funktionen ist mühsam und fehleranfällig. `hqq-bindgen` ist ein Schema-Compiler, der eine Interface-Definition-Language-Datei (`.idl`) einliest (oder über `hqq-bindgen init` unmittelbar aus einem C-Header `.h` generiert) und ein Zero-cgo-Go-Client-Paket zusammen mit einem C11-Server-Skelett erzeugt.

Der gefährlichste Fehler bei jeder C-Bindung besteht darin, rohe C-Pointer (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) über die Sprachgrenze hinweg offenzulegen. Übergibt ein Aufrufer einen Pointer nach dessen Freigabe, einen Pointer aus einer anderen Session oder korrumpiert eine ganzzahlige Adresse, dereferenziert die C-Bibliothek ungültigen Speicher.

`hqq-bindgen` verbietet rohe Pointer auf dem Wire. Stattdessen modelliert die IDL zustandsbehaftete C-Ressourcen als typisierte `handle`-Deklarationen:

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

Auf dem Wire ist jedes Handle eine 64-Bit-Ganzzahl, die einen 32-Bit-Tabellenindex und einen 32-Bit-Generationszähler ungleich null verpackt: `(uint64_t)generation << 32 | index`. Die C-Runtime (`c/src/hqq_rpc.c`) verwaltet eine Session-spezifische Handle-Tabelle mit drei Invarianten:

1. **Generationsvalidierung**: Jeder Lookup prüft, ob der Slot belegt ist, seine gespeicherte Generation mit den oberen 32 Bits des Handles übereinstimmt und sein Handle-Typ-Tag dem Parametertyp entspricht (`Db` vs. `Stmt`). Die Wiederverwendung eines geschlossenen Handles schlägt sofort mit `HQQRPC_E_BAD_HANDLE` fehl, noch bevor die C-Bibliothek aufgerufen wird.
2. **Hierarchische Eigentümerschaft (`@owned_by`)**: Da `Stmt` mit `@owned_by(Db)` annotiert ist, durchläuft das Schließen eines `Db`-Handles automatisch sämtliche aktiven Kind-Handles vom Typ `Stmt`, die zu dieser `Db` gehören, und führt deren Destruktoren in umgekehrter Allokationsreihenfolge aus (`sqlite3_finalize` vor `sqlite3_close_v2`).
3. **Bereinigung beim Session-Abbau**: Trennt ein Go-Client die Verbindung oder stürzt ab, ohne seine Handles zu schließen, bereinigt der Session-Destruktor des C-Servers die gesamte Handle-Tabelle der Session in umgekehrter Reihenfolge, wodurch über Client-Neustarts hinweg garantiert keine C-Allokationen verloren gehen.

Bevor eine Session ihren ersten RPC-Aufruf verarbeitet, tauschen Client und Server einen 32-Byte-SHA-256-Interface-Digest aus, der über die kanonisierte IDL (`HQQ-BINDGEN-IDL-V1\n`-Präfix) berechnet wird. Wurden der Go-Client und der C-Worker aus inkompatiblen IDL-Schemata kompiliert, lehnt der Handshake die Verbindung bereits beim Bootstrap ab.

### 3. Manipulationssichere Binärausführung (`gosuda.org/hqq/secureexec`)

Die Verlagerung von C-Code in eine Worker-Binary wirft eine Supply-Chain-Frage auf: Woher weiß der Go-Prozess, dass die Worker-Binary auf der Festplatte zwischen Verifikation und Ausführung nicht verändert oder ausgetauscht wurde?

Der Aufruf von `crypto/sha256` auf einen Dateipfad, gefolgt von `os/exec.Command(path).Start()`, hinterlässt ein Time-of-Check-to-Time-of-Use-(TOCTOU-)Zeitfenster, in dem ein anderer Prozess die Datei überschreiben oder austauschen kann, bevor der Kernel sie ausführt. `gosuda.org/hqq/secureexec` schließt dieses Fenster:

- Unter Linux öffnet `secureexec` die Binary, streamt ihren Inhalt in einen über `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)` erstellten anonymen Speicher-Dateideskriptor, während parallel der SHA-256-Hash berechnet wird, verifiziert den Hash gegen einen fest vorgegebenen 32-Byte-Digest oder ein Ed25519-signiertes Release-Manifest (`cmd/hqq-manifest`), wendet `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)` an, sodass kein Prozess auf dem System die Pages modifizieren kann, und startet den Kindprozess aus dem versiegelten Deskriptor.
- Unter macOS und Windows materialisiert `secureexec` verifizierte Binaries in zugriffsgeschützten Cache-Verzeichnissen, die nach dem SHA-256-Digest indiziert sind, und überprüft vor dem Start Dateigröße sowie Digest-Integrität.

### 4. Parent-Lifeline-Prozessüberwachung (`gosuda.org/hqq/launch`)

Wenn eine Go-Anwendung einen C-Worker-Prozess im Hintergrund startet, darf der Worker seinen Elternprozess niemals als verwaister Prozess überleben, selbst wenn der Go-Elternprozess mit `SIGKILL` (`kill -9`) beendet wird und keine `defer`-Aufräumroutinen mehr ausführen kann.

`gosuda.org/hqq/launch` erzwingt diese Lebenszeitkopplung über eine anonyme OS-Pipe, die mit dem Flag `--parent-stdin` an die Standardeingabe des Workers übergeben wird. Der Go-Elternprozess hält das Schreibende der Pipe und schreibt niemals hinein; der C-Worker überwacht das Leseende auf einem dedizierten Lifeline-Thread. Wird der Go-Prozess normal beendet, stürzt er mit einer Panic ab oder wird vom OS-Kernel terminiert (`SIGKILL` oder OOM-Killer), schließt der Kernel umgehend den Schreibdeskriptor. Der C-Worker empfängt innerhalb von Mikrosekunden `EOF` auf der Pipe, unterbricht laufende Aufrufe, führt seine Session-Handle-Destruktoren aus, entfernt die Shared-Memory-Dateien und beendet sich sauber.

## Schnellstart: Aufruf eines generierten Services

Mit `hqq-bindgen` und `launch` sieht der Aufruf eines isolierten C-Workers aus Go wie ein regulärer typisierter Go-Client aus, während `CGO_ENABLED=0` erhalten bleibt:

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

## Repository-Struktur

Jedes Subsystem in `gosuda.org/hqq` ist in fokussierte Pakete mit expliziten Grenzen gegliedert:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) und Low-Level-Shared-Memory-Ring-Primitives
├── advanced.go / slotpool.go  # Advanced (MPMC)-Dispatcher, Slot-Pool und Completion-Table
├── shm_*.go / wait_*.go       # OS-spezifisches mmap/CreateFileMapping und futex/ulock/WaitOnAddress
├── c/                         # C11-Transportbibliothek (hqq.c) und RPC-Server-Runtime (hqq_rpc.c)
├── bindgen/                   # hqq-bindgen-IDL-Parser, Verifier (V1-V41) und Go/C11-Codegenerator
│   └── rt/                    # Zero-Allocation-Go-Client-Runtime für generierte Services
├── secureexec/                # SHA-256- / Ed25519-Manifest-Verifikation und memfd-versiegelte Ausführung
├── launch/                    # Worker-Process-Supervisor mit --parent-stdin-Lifeline-Verwaltung
├── cmd/hqq-manifest/          # CLI-Werkzeug zur Erzeugung und Signierung von Release-Binary-Manifesten
└── spec/                      # Ausführbare Wire-Spezifikationen und Golden-Test-Vektoren (BINDGEN.md)
```

Um zu sehen, wie HQQ produktionsreife Drop-in-Alternativen für zwei der am weitesten verbreiteten `cgo`-Bibliotheken im Go-Ökosystem antreibt, empfiehlt sich ein Blick auf die auf diesem Stack aufbauenden Begleitpakete:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: Drop-in-Treiber für `database/sql`, kompatibel mit `github.com/mattn/go-sqlite3`, der natives C-SQLite `3.54.1` über Shared Memory mit gepipelinetem Batch-Prefetching ausführt.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: Drop-in-Ersatz für `github.com/DataDog/zstd`, der natives C-`libzstd 1.5.7` in einem isolierten Shared-Memory-Worker mit Zero-Allocation-Kontexten und Bulk-Batching ausführt.
- **GitHub-Repository**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
