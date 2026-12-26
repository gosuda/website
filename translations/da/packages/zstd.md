---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: Drop-In DataDog/zstd-komprimering uden CGO og med crash isolation'
description: CGO_ENABLED=0 Go Zstandard-bibliotek, der afvikler upstream C libzstd 1.5.7 i en shared-memory worker med et DataDog/zstd-kompatibelt API, genanvendelige contexts og bulk batching.
language: da
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` er et `CGO_ENABLED=0` Go-komprimeringsbibliotek, der afvikler den officielle C Zstandard (`libzstd 1.5.7`)-motor i en isoleret worker-proces over [HQQ](https://gosuda.org/hqq) shared memory. Det tilbyder et drop-in replacement API for `github.com/DataDog/zstd` (herunder one-shot `Compress`/`Decompress`, streaming `io.Writer`/`io.Reader`, pre-digested dictionaries og genanvendelige zero-allocation contexts), mens C-afviklingen holdes fuldstændig uden for Go runtime-adresserummet.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Hvorfor dekomprimering hører til uden for din Go heap

I produktions-backends befinder komprimering og dekomprimering sig direkte på grænsen for upålideligt input. Log collectors, message brokers, RPC gateways og storage engines dekomprimerer gigabytes af eksternt leverede frames hvert eneste minut.

Mange Go-teams vælger `github.com/DataDog/zstd`, fordi det binder direkte til upstream C `libzstd`: C-implementeringen leverer høj single-core throughput, stramme dictionary-komprimeringsforhold på små poster samt off-heap C arenas (`ZSTD_CCtx` og `ZSTD_DCtx`), som ikke forøger Go garbage-collection scan times.

At linke `libzstd` ind i en Go-tjeneste via `cgo` medfører imidlertid to operationelle ulemper:

1. **Friktion ved build og deployment**: Ligesom `go-sqlite3` kræver `DataDog/zstd` `CGO_ENABLED=1` og en target C compiler toolchain. Cross-compiling af tjenester eller bygning af statiske binære filer til `linux/arm64` eller `windows/arm64` forudsætter eksterne C sysroots.
2. **Delt adresserum ved upålideligt input**: Dekomprimering af korrupte eller fjendtlige payloads i det samme virtuelle adresserum som din Go-server indebærer, at enhver fejl i native C-kode eller brugerdefineret dictionary-håndtering kan bringe hele Go-processen til ophør.

`gosuda.org/zstd` bevarer den nøjagtige upstream C `libzstd 1.5.7`-motor samt det velkendte `github.com/DataDog/zstd` API, men flytter C-afviklingen til en verificeret underproces (`zstd_server`), der er forbundet til dit Go-program over cache-line shared memory.

## Drop-in erstatning for `github.com/DataDog/zstd`

Migrering fra `github.com/DataDog/zstd` kræver udelukkende, at import stien ændres til `"gosuda.org/zstd"`. Der er ikke behov for ekstern binær installation eller opsætningskode: ved det første kald materialiserer `gosuda.org/zstd` en indlejret SLSA-attesteret `zstd_server` binær fil til din platform, verificerer dens SHA-256 digest via `gosuda.org/hqq/secureexec` og åbner en shared-memory session pool.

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
	// 1. One-shot Compress / Decompress (afspejler github.com/DataDog/zstd)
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

	// 2. Streaming Writer og Reader med dictionary-understøttelse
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

### Understøttede platforme og indlejrede binære filer

Alle seks target-platforme leveres med præbyggede, SHA-256-fastgjorte worker-binære filer, som er indlejret via platformspecifikke build tags (`internal/embedded/embed_<goos>_<goarch>.go`):

| Target OS   | Target Arch (`GOARCH`) | Indlejret binær fil             | Binær størrelse | Build Toolchain & Provenance                      |
| :---------- | :--------------------- | :------------------------------ | --------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `zstd_server_linux_<arch>`      |  ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `zstd_server_darwin_<arch>`     |  ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `zstd_server_windows_amd64.exe` |        ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `zstd_server_windows_arm64.exe` |        ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Inde i shared-memory datastien

For at opretholde en throughput, der er konkurrencedygtig med in-process `cgo`, undgår `gosuda.org/zstd` socket serialization og heap allocations på den kritiske sti.

### 1. Zero-Allocation Slot Encoding (`zstd_ctx.go` og `c/zstd_hooks.c`)

Når du anvender en genanvendelig `zstd.Ctx` (eller når funktionerne `Compress` og `Decompress` på pakkeniveau låner en `Ctx` fra den interne session pool), flyder data direkte gennem det mappede `StandardLink`-slot:

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  Skriver komprimeret frame direkte
                                                                              ind i delt response slot
```

1. Den genererede `hqq-bindgen`-klient kopierer `src` direkte ind i det memory-mapped request slot og ændrer `SeqLock`-sekvensordet.
2. C-workeren læser `src` på stedet fra request-slottet og videregiver response-slottets payload pointer direkte som destinationsbuffer til `ZSTD_compressCCtx` eller `ZSTD_decompressDCtx`.
3. Go-klienten kopierer den resulterende slice fra response-slottet ind i den `dst`-slice, der er angivet af kalderen. I stationær tilstand udfører `ctx.CompressTo(dst, src, level)` og `ctx.DecompressInto(dst, src)` `0 allocs/op`.

Pre-digested dictionaries (`CDict` og `DDict`) befinder sig på C-workeren bag generationskontrollerede 64-bit handles (`handle CDict`, `handle DDict` i `zstd.idl`). Når et dictionary oprettes én gang via `ctx.NewCDict(rawDict, level)`, parses dictionary-tabellerne inde i C-workeren, og der returneres et letvægts-handle, som kan genanvendes på tværs af tusindvis af kald uden at gensende dictionary-bytes.

### 2. Amortisering af IPC overhead med Bulk Framing (`zstd_bulk.go`)

Ved store payloads (16 KiB og derover) er den ~200 ns lange shared-memory round trip ubetydelig sammenlignet med den CPU-tid, der anvendes inde i `libzstd`. For workloads, der komprimerer tusindvis af små beskeder på mellem 100 bytes og 1 KiB ad gangen, løber selv 200 ns per element imidlertid hurtigt op.

`gosuda.org/zstd` stiller `CompressBulk` og `DecompressBulk` til rådighed på `BulkCtx` (`zstd_bulk.go`) for at eliminere round trips per element:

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

`CompressBulk` pakker hele `[][]byte`-batchet ind i en enkelt længdepræfikset request frame i shared memory. C-workeren gennemløber hvert element i C (`compress_bulk` i `c/zstd_hooks.c`), skriver alle komprimerede frames sammenhængende ind i response-slottet og returnerer hele batchet i en enkelt shared-memory round trip.

### 3. Overlevelse af worker-terminering uden crash af kalderen

Eftersom `zstd_server` kører i en separat OS-proces, bringer en fatal fejl inde i C-workeren aldrig din Go-applikation ned:

- Hvis `zstd_server` afsluttes eksternt (for eksempel via `SIGKILL` eller en OOM-hændelse), registrerer HQQ transport laget øjeblikkeligt den afbrudte peer og returnerer en typet `*rt.TransportError` fra det igangværende `Compress`- eller `Decompress`-kald.
- Funktioner på pakkeniveau (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) registrerer automatisk, at den delte standard-worker er bortfaldet, opstarter en ny verificeret `zstd_server`-instans ved det næste kald og genoptager normal drift.

## Repository-struktur

Kodebasen adskiller drop-in `DataDog/zstd`-facaden fra de low-level `hqq-bindgen` session- og bulk-primitiver:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # Drop-in Compress/Decompress API, auto-recovery pool og SHA-256 hashes
├── zstd_stream.go             # Streaming Writer/Reader (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Zero-allocation Ctx-, CDict- og DDict-wrappers over hqq-bindgen
├── zstd_bulk.go               # Single-round-trip CompressBulk- og DecompressBulk-framing
├── zstd.go                    # Genereret hqq-bindgen Go client til zstd IDL-servicen
├── zstd.idl                   # HQQ IDL-skema, der definerer Context, CDict, DDict og RPC-metoder
├── internal/embedded/         # Platform-taggede //go:embed zstd_server-binære filer (6 OS/Arch targets)
└── c/                         # C11 server-implementering (zstd_server.c, zstd_hooks.c, main.c)
```

## Kom godt i gang

Installer `gosuda.org/zstd` med `go get`, og anvend det med `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **GitHub Repository**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Arkitektur og benchmarks**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **HQQ Core Runtime**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
