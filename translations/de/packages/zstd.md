---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: Drop-In-Kompression als Ersatz für DataDog/zstd ohne CGO und mit Crash-Isolation'
description: Go-Zstandard-Bibliothek mit CGO_ENABLED=0, die die offizielle C-Bibliothek libzstd 1.5.7 in einem Shared-Memory-Worker mit einer zu DataDog/zstd kompatiblen API, wiederverwendbaren Contexts und Bulk-Batching ausführt.
language: de
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` ist eine Go-Kompressionsbibliothek für `CGO_ENABLED=0`, welche die offizielle C-Engine von Zstandard (`libzstd 1.5.7`) innerhalb eines isolierten Worker-Prozesses über [HQQ](https://gosuda.org/hqq)-Shared-Memory ausführt. Sie bietet eine Drop-In-Ersatz-API für `github.com/DataDog/zstd` (einschließlich One-Shot-`Compress`/`Decompress`, Streaming-`io.Writer`/`io.Reader`, vorkompilierter Dictionaries sowie wiederverwendbarer Zero-Allocation-Contexts) und hält dabei die C-Ausführung vollständig außerhalb des Adressraums der Go-Runtime.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Warum Dekompression außerhalb des Go-Heaps stattfinden sollte

In produktiven Backends liegen Kompression und Dekompression unmittelbar an der Grenze zu nicht vertrauenswürdigen Eingaben. Log-Collectors, Message-Brokers, RPC-Gateways und Storage-Engines dekomprimieren jede Minute Gigabyte an extern gelieferten Frames.

Zahlreiche Go-Teams entscheiden sich für `github.com/DataDog/zstd`, da sie direkt an die offizielle C-Bibliothek `libzstd` bindet: Die C-Implementierung liefert einen hohen Single-Core-Durchsatz, kompakte Dictionary-Kompressionsraten bei kleinen Datensätzen sowie Off-Heap-C-Arenen (`ZSTD_CCtx` und `ZSTD_DCtx`), welche die Scan-Zeiten der Go-Garbage-Collection nicht verlängern.

Die Verknüpfung von `libzstd` mit einem Go-Dienst über `cgo` bringt jedoch zwei betriebliche Nachteile mit sich:

1. **Reibungsverluste bei Build und Deployment**: Ebenso wie `go-sqlite3` erfordert `DataDog/zstd` die Einstellung `CGO_ENABLED=1` sowie eine Ziel-C-Compiler-Toolchain. Das Cross-Compiling von Diensten oder die Erstellung statischer Binärdateien für `linux/arm64` oder `windows/arm64` setzt externe C-Sysroots voraus.
2. **Gemeinsamer Adressraum bei nicht vertrauenswürdigen Eingaben**: Werden beschädigte oder böswillige Payloads innerhalb desselben virtuellen Adressraums wie der Go-Server dekomprimiert, kann jeder Fehler im nativen C-Code oder in der benutzerdefinierten Dictionary-Verarbeitung den gesamten Go-Prozess beenden.

`gosuda.org/zstd` bewahrt exakt die offizielle C-Engine `libzstd 1.5.7` sowie die vertraute API von `github.com/DataDog/zstd`, verlagert die C-Ausführung jedoch in einen verifizierten Kindprozess (`zstd_server`), der über Cache-Line-basiertes Shared-Memory mit dem Go-Programm verbunden ist.

## Drop-In-Ersatz für `github.com/DataDog/zstd`

Die Migration von `github.com/DataDog/zstd` erfordert lediglich die Änderung des Importpfads auf `"gosuda.org/zstd"`. Es sind weder die Installation externer Binärdateien noch zusätzlicher Einrichtungscode erforderlich: Beim ersten Aufruf materialisiert `gosuda.org/zstd` eine eingebettete, SLSA-attestierte `zstd_server`-Binärdatei für die jeweilige Plattform, verifiziert deren SHA-256-Digest über `gosuda.org/hqq/secureexec` und öffnet einen Shared-Memory-Session-Pool.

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
	// 1. One-Shot Compress / Decompress (spiegelt github.com/DataDog/zstd wider)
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

	// 2. Streaming-Writer und -Reader mit Dictionary-Unterstützung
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

### Unterstützte Plattformen und eingebettete Binärdateien

Alle sechs Zielplattformen werden mit vorkompilierten, per SHA-256 fixierten Worker-Binärdateien ausgeliefert, die über plattformspezifische Build-Tags (`internal/embedded/embed_<goos>_<goarch>.go`) eingebettet sind:

| Ziel-OS     | Ziel-Arch (`GOARCH`)   | Eingebettete Binärdatei         | Dateigröße     | Build-Toolchain & Provenance                      |
| :---------- | :--------------------- | :------------------------------ | -------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Einblick in den Shared-Memory-Datenpfad

Um einen mit In-Process-`cgo` konkurrenzfähigen Durchsatz zu gewährleisten, vermeidet `gosuda.org/zstd` auf dem Hot-Path sowohl Socket-Serialisierung als auch Heap-Allokationen.

### 1. Zero-Allocation-Slot-Encoding (`zstd_ctx.go` und `c/zstd_hooks.c`)

Wenn ein wiederverwendbarer `zstd.Ctx` genutzt wird (oder wenn die paketweiten Funktionen `Compress` und `Decompress` einen `Ctx` aus dem internen Session-Pool entleihen), fließen die Daten direkt durch den abgebildeten `StandardLink`-Slot:

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  Schreibt den komprimierten Frame direkt
                                                                              in den gemeinsamen Response-Slot
```

1. Der generierte `hqq-bindgen`-Client kopiert `src` unmittelbar in den per Memory-Mapping angebundenen Request-Slot und schaltet das `SeqLock`-Sequenzwort um.
2. Der C-Worker liest `src` an Ort und Stelle aus dem Request-Slot und übergibt den Payload-Pointer des Response-Slots direkt als Zielpuffer an `ZSTD_compressCCtx` oder `ZSTD_decompressDCtx`.
3. Der Go-Client kopiert das resultierende Slice aus dem Response-Slot in das vom Aufrufer bereitgestellte `dst`-Slice. Im eingeschwungenen Zustand führen `ctx.CompressTo(dst, src, level)` und `ctx.DecompressInto(dst, src)` `0 allocs/op` aus.

Vorkompilierte Dictionaries (`CDict` und `DDict`) liegen auf dem C-Worker hinter generationsgeprüften 64-Bit-Handles (`handle CDict`, `handle DDict` in `zstd.idl`). Das einmalige Erstellen eines Dictionary über `ctx.NewCDict(rawDict, level)` parst die Dictionary-Tabellen innerhalb des C-Workers und gibt ein leichtgewichtiges Handle zurück, das über tausende Aufrufe hinweg wiederverwendet werden kann, ohne die Dictionary-Bytes erneut zu übertragen.

### 2. Amortisierung des IPC-Overheads durch Bulk-Framing (`zstd_bulk.go`)

Bei großen Payloads (ab 16 KiB) ist der Shared-Memory-Roundtrip von ca. 200 ns im Vergleich zur in `libzstd` verbrachten CPU-Zeit vernachlässigbar. Bei Workloads, die gleichzeitig tausende kleine Nachrichten von 100 Byte bis 1 KiB komprimieren, summieren sich jedoch selbst 200 ns pro Element.

`gosuda.org/zstd` stellt auf `BulkCtx` (`zstd_bulk.go`) die Funktionen `CompressBulk` und `DecompressBulk` bereit, um Roundtrips pro Einzelelement zu eliminieren:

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

`CompressBulk` verpackt den gesamten `[][]byte`-Batch in einen einzigen längenpräfigierten Request-Frame im Shared-Memory. Der C-Worker iteriert in C über jedes Element (`compress_bulk` in `c/zstd_hooks.c`), schreibt alle komprimierten Frames zusammenhängend in den Response-Slot und gibt den gesamten Batch in einem einzigen Shared-Memory-Roundtrip zurück.

### 3. Überleben einer Worker-Terminierung ohne Absturz des Aufrufers

Da `zstd_server` in einem separaten OS-Prozess ausgeführt wird, bringt ein schwerwiegender Fehler innerhalb des C-Workers die Go-Anwendung niemals zum Absturz:

- Wird `zstd_server` von außen beendet (beispielsweise durch `SIGKILL` oder ein OOM-Ereignis), erkennt die HQQ-Transportschicht den ausgefallenen Peer unverzüglich und gibt aus dem laufenden `Compress`- oder `Decompress`-Aufruf einen typisierten `*rt.TransportError` zurück.
- Paketweite Funktionen (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) erkennen automatisch, dass der gemeinsame Standard-Worker nicht mehr verfügbar ist, starten beim nächsten Aufruf eine neue, verifizierte `zstd_server`-Instanz und setzen den regulären Betrieb fort.

## Repository-Struktur

Die Codebasis trennt die Drop-In-Fassade für `DataDog/zstd` von den Low-Level-Session- und Bulk-Primitiven von `hqq-bindgen`:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # Drop-In-API für Compress/Decompress, Auto-Recovery-Pool und SHA-256-Hashes
├── zstd_stream.go             # Streaming-Writer/-Reader (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Zero-Allocation-Wrapper für Ctx, CDict und DDict über hqq-bindgen
├── zstd_bulk.go               # CompressBulk- und DecompressBulk-Framing in einem einzigen Roundtrip
├── zstd.go                    # Generierter hqq-bindgen-Go-Client für den zstd-IDL-Dienst
├── zstd.idl                   # HQQ-IDL-Schema zur Definition von Context, CDict, DDict und RPC-Methoden
├── internal/embedded/         # Plattformmarkierte //go:embed-Binärdateien für zstd_server (6 OS/Arch-Ziele)
└── c/                         # C11-Serverimplementierung (zstd_server.c, zstd_hooks.c, main.c)
```

## Erste Schritte

Installieren Sie `gosuda.org/zstd` mittels `go get` und verwenden Sie die Bibliothek mit `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **GitHub-Repository**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Architektur & Benchmarks**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **HQQ-Core-Runtime**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
