---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Isolering af C-biblioteker fra Go over cache-line shared memory'
description: Zero-cgo IPC runtime, IDL compiler (hqq-bindgen) og verificeret process supervisor, som udfører native C11-biblioteker i isolerede worker processes over shared-memory rings.
language: da
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` er en zero-cgo inter-process communication runtime og code generation toolchain til Go og C11. Den isolerer native C-biblioteker i separate OS worker processes og forbinder dem til Go-kaldende parter over memory-mapped, cache-line-aligned shared-memory rings. Projektet kombinerer to transport tiers (`StandardLink` til dedikerede single-producer single-consumer sessions og `Advanced` til multi-worker MPMC dispatch), IDL compileren `hqq-bindgen` og en tamper-verificeret process supervisor (`secureexec` og `launch`).

```bash
go get gosuda.org/hqq
```

## Omkostningen ved at dele et address space med C

Enhver Go systems engineer møder før eller siden den samme skillevej. Man opbygger en Go-tjeneste, som kompileres på få sekunder med `CGO_ENABLED=0`, leveres som en enkelt statisk binary, krydskompileres fra en bærbar computer til Linux- eller Windows-mål uden en sysroot og kører i en memory-safe garbage-collected heap. Derefter har man brug for et modent C-bibliotek: SQLite til indlejret relationel lagring, Zstandard (`libzstd`) til dictionary compression eller et hardware-accelerated medie- eller kryptografibibliotek.

Aktivering af `cgo` for at linke dette C-bibliotek ind i Go-processen løser det umiddelbare binding-problem, men introducerer samtidig tre strukturelle belastninger:

1. **Kobling af toolchain og cross-compilation**: `CGO_ENABLED=1` kræver en C compiler, target libc headers og en platform linker for hvert enkelt mål-OS og hver arkitektur. Opbygning af `linux/arm64`- eller `windows/arm64`-artefakter fra en `darwin/arm64`-arbejdsstation forvandler en enkelt `go build`-kommando til en matrix af cross-compilers og sysroots.
2. **Runtime scheduling overhead**: Ethvert `cgo`-kald krydser Go runtime-grænsen, skifter fra en goroutine stack, der kan vokse, til en system stack og fastlåser (pins) en OS thread (`M`). Ved finkornede kald akkumuleres overgangsomkostningen (~50 til 150 ns pr. kald) og scheduler contention hurtigt.
3. **Sammenbrud af fault domain**: C-kode afvikles i det samme virtual address space som Go runtime. En enkelt out-of-bounds write, use-after-free, stack overflow eller `abort()` i en C-funktion korrumperer Go heap metadata eller afslutter øjeblikkeligt hele serverprocessen, hvorved `recover()` omgås, og enhver igangværende HTTP- eller RPC-forespørgsel tages med ned.

Når teams forsøger at undgå `cgo`, tvinger de gængse alternativer et andet kompromis igennem. Pure-Go mekaniske oversættelser af C-kodebaser bevarer `CGO_ENABLED=0`, men halter ofte bagefter upstream C-udgivelser, medfører et emuleret virtual memory layer og allokerer kraftigt under belastning. Flytning af C-biblioteket til en hjælpeproces over loopback TCP eller Unix domain sockets genopretter fault isolation, men hvert kald betaler prisen for to kernel context switches, socket buffer copies og wire serialization.

Vi byggede HQQ efter at have stillet et direkte spørgsmål: hvad nu hvis C-biblioteket befandt sig i en separat OS-proces med sit eget virtual address space, mens Go og C udvekslede frames direkte gennem delte CPU cache lines uden at træde ind i kernen på fast path?

| Integrationsmodel                  | `CGO_ENABLED=0` | Fault isolation    | Fast-path syscalls | Heap allocations pr. kald | Upstream C11-nøjagtighed |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ------------------------: | :----------------------- |
| **`cgo` In-Process Linking**       | Nej             | Ingen (delt heap)  |                  0 |                   0 til 1+ | Eksakt upstream C        |
| **Socket / Pipe Subprocess RPC**   | Ja              | Procesgrænse       |             2 til 4 |   Flere (framing + I/O)   | Eksakt upstream C        |
| **Mekanisk C-til-Go oversættelse** | Ja              | In-process Go      |                  0 |     Høj ved komplekse kald | Emuleret C runtime       |
| **HQQ Shared-Memory IPC**          | Ja              | Procesgrænse       |  0 (adaptive spin) |        0 (`StandardLink`) | Eksakt upstream C        |

## Arkitektonisk overblik: Fire lag på tværs af procesgrænser

HQQ opdeler process isolation i fire sammensættelige lag, således at shared-memory ring-mekanikker, typet RPC code generation, binary integrity verification og child process supervision forbliver uafhængige.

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

### 1. Shared-memory transport (`gosuda.org/hqq` og `c/`)

Basis-pakken `gosuda.org/hqq` og dens C11-modstykke i `c/` implementerer to shared-memory transport modes over POSIX `mmap` (Linux og macOS) samt Win32 `CreateFileMappingW` (Windows). Hvert delt segment indledes med en verificeret `HQQ_STL3` superblock, som fastlåser protocol version, buffer geometry og endpoint PIDs, før noget ring index læses.

Alle hot control words og slot headers er justeret (aligned) til 64-byte cache-line-grænser, således at producer- og consumer cores aldrig kæmper om den samme cache line gennem false sharing.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Felt      | Offset | Størrelse    | Semantik                                                                                                                       |
| :-------- | -----: | -----------: | :----------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | Monoton sequence counter. Ulige værdier markerer en igangværende skrivning; lige værdier publicerer en committed frame via store-release. |
| `len`     | `0x08` |          4 B | Payload-bytelængde skrevet ind i slot (`0 <= len <= BufferSize`).                                                              |
| `flags`   | `0x0C` |          4 B | Frame control bits (fortsættelse, fejlstatus eller nedlukningsmeddelelse).                                                     |
| `payload` | `0x40` | `BufferSize` | Sammenhængende payload-område, som læses og skrives in place uden mellemliggende kopier.                                        |

Kaldende parter vælger mellem to transport tiers afhængigt af concurrency-strukturen:

- **`StandardLink` (1:1 SPSC Session)**: Parrer en klient- og en serversession over dedikerede request- og response slots beskyttet af en sequence lock (`SeqLock`). På fast path serialiserer skribenten direkte ind i det mappede slot og committer med en atomic store-release; læseren spinner kortvarigt i user space, før den falder tilbage på OS wake primitives (`futex` på Linux, `__ulock_wait` på macOS, `WaitOnAddress` på Windows). En single-frame round trip fuldføres på ~200 ns med `0 allocs/op`.
- **`Advanced` (MPMC Dispatch Ring)**: Multiplekser `M` samtidige Go-kaldende parter på tværs af `N` C worker threads ved hjælp af en lock-free multi-producer multi-consumer submission ring, en delt slot pool og en indekseret completion table. Kaldende parter reserverer et slot, publicerer slot index til ringen og venter på deres completion entry, mens worker threads fjerner forespørgsler fra køen og fuldfører dem uden om rækkefølge (out of order).

Begge tiers overvåger løbende modpartens (peer) tilstand. Hvert endpoint opdaterer et atomic monotont tidsstempel via `Heartbeat()` og kontrollerer `PeerAlive(timeout)` under ventetid. Hvis en worker process crasher midt i et kald, opdager modparten øjeblikkeligt den forældede heartbeat eller døde PID, afbryder blokerede ventetilstande med `ErrPeerGone` og understøtter atomic session `Takeover` uden at efterlade fastklemte shared-memory-filer.

### 2. Zero-allocation RPC og generation-checked handles (`gosuda.org/hqq/bindgen`)

Det er både tidskrævende og fejlbehæftet at skrive shared-memory framing i hånden til et C-bibliotek med snesevis af funktioner. `hqq-bindgen` er en schema compiler, der læser en Interface Definition Language-fil (`.idl`) (eller bootstrapper en direkte fra en C `.h` header via `hqq-bindgen init`) og udsender en zero-cgo Go client package sammen med et C11 server skeleton.

Den farligste fejl i enhver C-binding er at eksponere rå C pointers (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) på tværs af sproggrænsen. Hvis en kaldende part overfører en pointer efter at have frigivet den, overfører en pointer tilhørende en anden session eller korrumperer en heltalsadresse, derefererer C-biblioteket ugyldig hukommelse.

`hqq-bindgen` forbyder rå pointers på wire. I stedet modellerer IDL stateful C-ressourcer som typede `handle`-erklæringer:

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

På wire er hvert handle et 64-bit heltal, der pakker et 32-bit table index og en 32-bit non-zero generation counter: `(uint64_t)generation << 32 | index`. C runtime (`c/src/hqq_rpc.c`) vedligeholder en per-session handle table med tre invarianter:

1. **Generation Validation**: Ethvert opslag verificerer, at slot er optaget, at dens lagrede generation matcher de øverste 32 bits af handle, og at dens handle type tag matcher parametertypen (`Db` vs. `Stmt`). Genbrug af et lukket handle fejler øjeblikkeligt med `HQQRPC_E_BAD_HANDLE`, før der kaldes ind i C-biblioteket.
2. **Hierarkisk ejerskab (`@owned_by`)**: Eftersom `Stmt` er annoteret med `@owned_by(Db)`, gennemløber lukningen af et `Db`-handle automatisk alle aktive child `Stmt`-handles ejet af denne `Db` og kører deres destructors i omvendt allokeringsrækkefølge (`sqlite3_finalize` før `sqlite3_close_v2`).
3. **Session teardown sweep**: Hvis en Go-klient afbryder forbindelsen eller crasher uden at lukke sine handles, gennemløber C-serverens session destructor hele session handle table i omvendt rækkefølge, hvilket garanterer nul lækkede C-allokeringer på tværs af klientgenstarter.

Før en session behandler sit første RPC-kald, udveksler klienten og serveren en 32-byte SHA-256 interface digest beregnet over den kanoniserede IDL (`HQQ-BINDGEN-IDL-V1\n`-præfiks). Hvis Go-klienten og C-workeren blev kompileret fra inkompatible IDL schemas, afviser handshake forbindelsen ved bootstrap.

### 3. Manipulationsfri udførelse af binaries (`gosuda.org/hqq/secureexec`)

Flytning af C-kode til en worker binary rejser et supply-chain-spørgsmål: hvordan ved Go-processen, at worker binary på disken ikke blev ændret eller udskiftet mellem verifikation og udførelse?

At kalde `crypto/sha256` på en filsti efterfulgt af `os/exec.Command(path).Start()` efterlader et Time-of-Check to Time-of-Use-vindue (TOCTOU), hvor en anden proces kan overskrive eller udskifte filen, før kernen udfører den. `gosuda.org/hqq/secureexec` lukker dette vindue:

- På Linux åbner `secureexec` binary-filen, streamer dens indhold ind i en anonym memory file descriptor oprettet via `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)`, mens den beregner dens SHA-256 hash, verificerer hashen mod en fastlåst 32-byte digest eller et Ed25519-signeret release manifest (`cmd/hqq-manifest`), anvender `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)`, således at ingen proces på systemet kan mutere siderne (pages), og starter child-processen fra den forseglede descriptor.
- På macOS og Windows materialiserer `secureexec` verificerede binaries i rettighedslåste cache-biblioteker indekseret efter SHA-256 digest og verificerer filstørrelse samt digest-integritet før opstart.

### 4. Parent-lifeline process supervision (`gosuda.org/hqq/launch`)

Når en Go-applikation starter en baggrunds-C worker process, må workeren aldrig overleve sin overordnede proces som en orphan process, selv ikke hvis Go parent-processen afsluttes med `SIGKILL` (`kill -9`) og ikke kan udføre `defer` cleanup handlers.

`gosuda.org/hqq/launch` håndhæver levetidskobling gennem en anonym OS pipe, som overføres til workerens standard input med flaget `--parent-stdin`. Go parent-processen holder skriveenden af pipen og skriver aldrig til den; C-workeren overvåger læseenden på en dedikeret lifeline thread. Hvis Go-processen afsluttes normalt, panikker eller dræbes af OS-kernen (`SIGKILL` eller OOM killer), lukker kernen øjeblikkeligt skrive-descriptoren. C-workeren modtager `EOF` på pipen inden for mikrosekunder, afbryder alle aktive kald, kører sine session handle destructors, fjerner linket til shared-memory-filerne og afslutter rent.

## Hurtigstart: Kald af en genereret tjeneste

Med `hqq-bindgen` og `launch` ser kaldet af en isoleret C worker fra Go ud som en almindelig typet Go-klient, samtidig med at `CGO_ENABLED=0` bevares:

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

## Repository-struktur

Ethvert delsystem i `gosuda.org/hqq` er organiseret i fokuserede pakker med eksplicitte grænser:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) og lavniveau shared-memory ring primitives
├── advanced.go / slotpool.go  # Advanced (MPMC) dispatcher, slot pool og completion table
├── shm_*.go / wait_*.go       # OS-specifik mmap/CreateFileMapping og futex/ulock/WaitOnAddress
├── c/                         # C11 transport library (hqq.c) og RPC server runtime (hqq_rpc.c)
├── bindgen/                   # hqq-bindgen IDL parser, verifier (V1-V41) og Go/C11 code generator
│   └── rt/                    # Zero-allocation Go client runtime til genererede tjenester
├── secureexec/                # SHA-256 / Ed25519 manifest verification og memfd-sealed execution
├── launch/                    # Worker process supervisor med --parent-stdin lifeline management
├── cmd/hqq-manifest/          # CLI-værktøj til generering og signering af release binary manifests
└── spec/                      # Eksekverbare wire specifications og golden test vectors (BINDGEN.md)
```

For at se, hvordan HQQ driver direkte produktionsmæssige erstatninger for to af de mest udbredte `cgo`-biblioteker i Go-økosystemet, kan man undersøge de ledsagende pakker, som er bygget på denne stack:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: Drop-in `database/sql`-driver kompatibel med `github.com/mattn/go-sqlite3`, som kører native C SQLite `3.54.1` over shared memory med pipelined batch prefetching.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: Drop-in-erstatning for `github.com/DataDog/zstd`, som kører native C `libzstd 1.5.7` i en isoleret shared-memory worker med zero-allocation contexts og bulk batching.
- **GitHub Repository**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
