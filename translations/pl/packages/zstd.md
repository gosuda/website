---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: kompresja zgodna z DataDog/zstd jako drop-in replacement bez CGO i z izolacją awarii'
description: Biblioteka Zstandard dla języka Go z CGO_ENABLED=0, uruchamiająca oryginalną bibliotekę C libzstd 1.5.7 w procesie worker z wykorzystaniem shared memory, z API zgodnym z DataDog/zstd, kontekstami wielokrotnego użytku oraz grupowaniem bulk.
language: pl
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` to biblioteka kompresji dla języka Go z obsługą `CGO_ENABLED=0`, która uruchamia oficjalny silnik C Zstandard (`libzstd 1.5.7`) wewnątrz izolowanego procesu worker za pośrednictwem shared memory [HQQ](https://gosuda.org/hqq). Zapewnia ona API stanowiące bezpośredni zamiennik (drop-in replacement) dla `github.com/DataDog/zstd` (obejmujące jednorazowe operacje `Compress`/`Decompress`, strumieniowe `io.Writer`/`io.Reader`, wstępnie przetworzone słowniki oraz konteksty wielokrotnego użytku o zerowej alokacji), utrzymując jednocześnie wykonywanie kodu C całkowicie poza przestrzenią adresową runtime języka Go.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Dlaczego dekompresja powinna odbywać się poza stertą języka Go

W produkcyjnych systemach backendowych kompresja i dekompresja znajdują się bezpośrednio na granicy niezaufanych danych wejściowych. Kolektory logów, brokery komunikatów, bramy RPC oraz silniki baz danych każdej minuty dekompresują gigabajty ramek dostarczanych z zewnątrz.

Wiele zespołów programujących w języku Go wybiera bibliotekę `github.com/DataDog/zstd`, ponieważ wiąże się ona bezpośrednio z oryginalną biblioteką C `libzstd`: implementacja w języku C zapewnia wysoką przepustowość na pojedynczym rdzeniu, korzystne współczynniki kompresji słownikowej dla niewielkich rekordów oraz pozastertowe areny C (`ZSTD_CCtx` oraz `ZSTD_DCtx`), które nie wydłużają czasu skanowania przez garbage collector języka Go.

Łączenie biblioteki `libzstd` z usługą w języku Go za pośrednictwem `cgo` wiąże się jednak z dwoma istotnymi problemami operacyjnymi:

1. **Utrudnienia podczas kompilacji i wdrażania**: podobnie jak `go-sqlite3`, biblioteka `DataDog/zstd` wymaga ustawienia `CGO_ENABLED=1` oraz docelowego toolchainu kompilatora C. Kompilacja skrośna usług lub budowanie statycznych plików binarnych dla architektur `linux/arm64` albo `windows/arm64` wymaga zewnętrznych katalogów sysroot języka C.
2. **Wspólna przestrzeń adresowa dla niezaufanych danych wejściowych**: dekompresja uszkodzonych lub złośliwie spreparowanych payloadów w tej samej wirtualnej przestrzeni adresowej co serwer Go oznacza, że każdy błąd w natywnym kodzie C lub w obsłudze niestandardowych słowników może doprowadzić do zakończenia działania całego procesu Go.

Biblioteka `gosuda.org/zstd` zachowuje dokładnie ten sam oryginalny silnik C `libzstd 1.5.7` oraz znane API `github.com/DataDog/zstd`, ale przenosi wykonywanie kodu C do zweryfikowanego procesu potomnego (`zstd_server`) połączonego z programem w języku Go za pośrednictwem shared memory wyrównanej do linii cache.

## Bezpośredni zamiennik (drop-in replacement) dla `github.com/DataDog/zstd`

Migracja z biblioteki `github.com/DataDog/zstd` wymaga wyłącznie zmiany ścieżki importu na `"gosuda.org/zstd"`. Nie jest wymagana instalacja żadnego zewnętrznego pliku binarnego ani dodatkowy kod konfiguracyjny: przy pierwszym wywołaniu `gosuda.org/zstd` materializuje osadzony, poświadczony w standardzie SLSA plik binarny `zstd_server` dla danej platformy, weryfikuje jego skrót SHA-256 za pomocą `gosuda.org/hqq/secureexec` oraz otwiera pulę sesji shared memory.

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
	// 1. Jednorazowe Compress / Decompress (odzwierciedla github.com/DataDog/zstd)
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

	// 2. Strumieniowe Writer i Reader z obsługą słowników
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

### Obsługiwane platformy i osadzone pliki binarne

Wszystkie sześć platform docelowych jest dostarczanych z gotowymi, przypiętymi skrótami SHA-256 plikami binarnymi procesu worker, osadzonymi za pomocą tagów kompilacji specyficznych dla platformy (`internal/embedded/embed_<goos>_<goarch>.go`):

| System docelowy | Architektura docelowa (`GOARCH`) | Osadzony plik binarny | Rozmiar pliku binarnego | Toolchain kompilacji i pochodzenie |
| :---------- | :--------------------- | :------------------------------ | -------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`       | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`       | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`                | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`                | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Wewnątrz ścieżki danych w shared memory

Aby utrzymać przepustowość konkurencyjną wobec wewnątrzprocesowego `cgo`, biblioteka `gosuda.org/zstd` unika serializacji przez gniazda sieciowe oraz alokacji na stercie w ścieżce krytycznej.

### 1. Kodowanie slotów o zerowej alokacji (`zstd_ctx.go` i `c/zstd_hooks.c`)

Gdy wykorzystywany jest kontekst wielokrotnego użytku `zstd.Ctx` (lub gdy funkcje pakietowe `Compress` i `Decompress` wypożyczają `Ctx` z wewnętrznej puli sesji), dane przepływają bezpośrednio przez odwzorowany slot `StandardLink`:

```text
Wywołujący Go (zstd.Ctx)                Slot Shared Memory                    Worker C11 (zstd_hooks.c)
------------------------                ------------------                    -------------------------
src []byte  ------------------------->  Payload slotu żądania  ------------>  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Payload slotu odpowiedzi  <---------  Zapisuje skompresowaną ramkę bezpośrednio
                                                                              do współdzielonego slotu odpowiedzi
```

1. Wygenerowany klient `hqq-bindgen` kopiuje `src` bezpośrednio do odwzorowanego w pamięci slotu żądania i przełącza słowo sekwencyjne mechanizmu `SeqLock`.
2. Proces worker w języku C odczytuje `src` bezpośrednio na miejscu ze slotu żądania i przekazuje wskaźnik payloadu slotu odpowiedzi jako bufor docelowy funkcji `ZSTD_compressCCtx` lub `ZSTD_decompressDCtx`.
3. Klient w języku Go kopiuje wynikowy wycinek ze slotu odpowiedzi do dostarczonego przez wywołującego wycinka `dst`. W stanie ustalonym metody `ctx.CompressTo(dst, src, level)` oraz `ctx.DecompressInto(dst, src)` wykonują `0 allocs/op`.

Wstępnie przetworzone słowniki (`CDict` i `DDict`) znajdują się w procesie worker w języku C za 64-bitowymi uchwytami z kontrolą generacji (`handle CDict`, `handle DDict` w `zstd.idl`). Jednorazowe utworzenie słownika za pomocą `ctx.NewCDict(rawDict, level)` dokonuje analizy tablic słownika wewnątrz procesu worker C i zwraca lekki uchwyt, który można wielokrotnie wykorzystywać w tysiącach wywołań bez ponownego przesyłania bajtów słownika.

### 2. Amortyzacja narzutu IPC dzięki ramkowaniu bulk (`zstd_bulk.go`)

W przypadku dużych payloadów (16 KiB i większych) czas cyklu tam i z powrotem (round trip) w shared memory wynoszący około 200 ns jest pomijalny w porównaniu z czasem procesora spędzonym wewnątrz `libzstd`. Jednak w przypadku obciążeń kompresujących jednocześnie tysiące małych komunikatów o rozmiarze od 100 bajtów do 1 KiB ponoszenie kosztu nawet 200 ns dla każdego elementu ulega kumulacji.

Biblioteka `gosuda.org/zstd` udostępnia metody `CompressBulk` oraz `DecompressBulk` w typie `BulkCtx` (`zstd_bulk.go`), aby wyeliminować oddzielne cykle komunikacyjne dla pojedynczych elementów:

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

Metoda `CompressBulk` pakuje całą partię `[][]byte` do pojedynczej ramki żądania z prefiksami długości w shared memory. Proces worker w języku C iteruje po wszystkich elementach w C (`compress_bulk` w `c/zstd_hooks.c`), zapisuje wszystkie skompresowane ramki w sposób ciągły do slotu odpowiedzi i zwraca całą partię w pojedynczym cyklu round trip w shared memory.

### 3. Przetrwanie zakończenia procesu worker bez awarii wywołującego

Ponieważ `zstd_server` działa w oddzielnym procesie systemu operacyjnego, krytyczna awaria wewnątrz procesu worker C nigdy nie powoduje zatrzymania aplikacji w języku Go:

- Jeśli proces `zstd_server` zostanie zakończony z zewnątrz (na przykład przez sygnał `SIGKILL` lub zdarzenie OOM), warstwa transportowa HQQ natychmiast wykrywa utratę procesu partnerskiego i zwraca typowany błąd `*rt.TransportError` z trwającego wywołania `Compress` lub `Decompress`.
- Funkcje na poziomie pakietu (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) automatycznie wykrywają, że współdzielony domyślny proces worker przestał działać, przy kolejnym wywołaniu uruchamiają nową zweryfikowaną instancję `zstd_server` i wznawiają normalną pracę.

## Struktura repozytorium

Baza kodu oddziela fasadę drop-in zgodną z `DataDog/zstd` od niskopoziomowych prymitywów sesji i operacji bulk generowanych przez `hqq-bindgen`:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # API drop-in Compress/Decompress, pula z automatycznym odzyskiwaniem i skróty SHA-256
├── zstd_stream.go             # Strumieniowe Writer/Reader (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Opakowania Ctx, CDict i DDict o zerowej alokacji nad hqq-bindgen
├── zstd_bulk.go               # Ramkowanie CompressBulk i DecompressBulk w pojedynczym cyklu round trip
├── zstd.go                    # Wygenerowany klient Go hqq-bindgen dla usługi IDL zstd
├── zstd.idl                   # Schemat HQQ IDL definiujący Context, CDict, DDict oraz metody RPC
├── internal/embedded/         # Osadzone pliki binarne zstd_server z tagami platformy //go:embed (6 celów OS/Arch)
└── c/                         # Implementacja serwera w C11 (zstd_server.c, zstd_hooks.c, main.c)
```

## Pierwsze kroki

Zainstaluj `gosuda.org/zstd` za pomocą `go get` i używaj jej z ustawieniem `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **Repozytorium GitHub**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Architektura i benchmarki**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **Rdzeń runtime HQQ**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
