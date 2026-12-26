---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Izolacja bibliotek C od Go z wykorzystaniem cache-line shared memory'
description: Środowisko uruchomieniowe zero-cgo IPC, kompilator IDL (hqq-bindgen) oraz zweryfikowany supervisor procesów wykonujące natywne biblioteki C11 w izolowanych procesach typu worker poprzez pierścienie shared-memory.
language: pl
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` jest środowiskiem uruchomieniowym komunikacji międzyprocesowej (IPC) typu zero-cgo oraz zestawem narzędzi do generowania kodu dla języków Go i C11. Izoluje ono natywne biblioteki C w odrębnych procesach roboczych systemu operacyjnego (worker processes) i łączy je z wywołującym kodem Go za pośrednictwem mapowanych w pamięci (memory-mapped), wyrównanych do linii pamięci podręcznej (cache-line-aligned) pierścieni shared-memory. Projekt łączy dwie warstwy transportowe (`StandardLink` dla dedykowanych sesji single-producer single-consumer oraz `Advanced` dla wielowątkowego przydzielania MPMC), kompilator IDL `hqq-bindgen` oraz weryfikowany pod kątem integralności supervisor procesów (`secureexec` i `launch`).

```bash
go get gosuda.org/hqq
```

## Koszt współdzielenia przestrzeni adresowej z językiem C

Każdy inżynier systemowy Go prędzej czy później staje przed tym samym rozwidleniem dróg. Tworzy się usługę Go, która kompiluje się w kilka sekund z ustawieniem `CGO_ENABLED=0`, jest dostarczana jako pojedynczy statyczny plik binarny, podlega cross-kompilacji z komputera przenośnego na cele Linux lub Windows bez konieczności posiadania katalogu sysroot i działa wewnątrz bezpiecznej pamięciowo sterty zarządzanej przez garbage collector. Następnie pojawia się potrzeba użycia dojrzałej biblioteki C: SQLite jako wbudowanej relacyjnej bazy danych, Zstandard (`libzstd`) do kompresji słownikowej bądź akcelerowanej sprzętowo biblioteki multimedialnej lub kryptograficznej.

Włączenie `cgo` w celu zlinkowania takiej biblioteki C z procesem Go rozwiązuje bezpośredni problem powiązania (binding), jednak wprowadza trzy strukturalne obciążenia:

1. **Sprzężenie toolchainu i cross-kompilacji**: `CGO_ENABLED=1` wymaga kompilatora C, plików nagłówkowych docelowego libc oraz linkera platformowego dla każdego docelowego systemu operacyjnego i architektury. Budowanie artefaktów `linux/arm64` lub `windows/arm64` ze stacji roboczej `darwin/arm64` przekształca pojedyncze polecenie `go build` w matrycę cross-kompilatorów i katalogów sysroot.
2. **Narzut planowania w runtime**: Każde wywołanie `cgo` przekracza granicę runtime języka Go, przełącza się z rozszerzalnego stosu goroutine na stos systemowy i przypina wątek systemu operacyjnego (`M`). W przypadku wywołań drobnoziarnistych koszt przejścia (~50 do 150 ns na wywołanie) oraz rywalizacja w schedulerze szybko się kumulują.
3. **Załamanie domeny awarii (fault domain)**: Kod C wykonuje się w tej samej wirtualnej przestrzeni adresowej co runtime Go. Pojedynczy zapis poza granicami bufora (out-of-bounds write), użycie po zwolnieniu (use-after-free), przepełnienie stosu (stack overflow) lub wywołanie `abort()` wewnątrz funkcji C uszkadza metadane sterty Go albo natychmiast kończy działanie całego procesu serwera, omijając `recover()` i przerywając wszystkie aktualnie obsługiwane żądania HTTP lub RPC.

Gdy zespoły próbują unikać `cgo`, powszechne alternatywy wymuszają inny kompromis. Mechaniczne translacje baz kodu C na czyste Go zachowują `CGO_ENABLED=0`, jednak często pozostają w tyle za nadrzędnymi (upstream) wydaniami C, obciążają system emulowaną warstwą pamięci wirtualnej i generują znaczne alokacje pod obciążeniem. Przeniesienie biblioteki C do procesu pomocniczego komunikującego się przez loopback TCP lub gniazda Unix domain sockets przywraca izolację awarii, lecz każde wywołanie wiąże się z kosztem dwóch przełączeń kontekstu jądra (kernel context switches), kopiowania buforów gniazd oraz serializacji przewodowej (wire serialization).

Stworzyliśmy HQQ po zadaniu bezpośredniego pytania: co by się stało, gdyby biblioteka C znajdowała się w osobnym procesie systemu operacyjnego z własną wirtualną przestrzenią adresową, podczas gdy Go i C wymieniałyby ramki bezpośrednio przez współdzielone linie pamięci podręcznej CPU (cache lines) bez wchodzenia do jądra systemu na ścieżce szybkiej (fast path)?

| Model integracji                   | `CGO_ENABLED=0` | Izolacja awarii       | Wywołania systemowe (fast path) | Alokacje na stercie na wywołanie | Wierność wobec upstream C11 |
| :--------------------------------- | :-------------- | :-------------------- | ------------------------------: | -------------------------------: | :-------------------------- |
| **Linkowanie w procesie `cgo`**    | Nie             | Brak (wspólna sterta) |                               0 |                           0 do 1+ | Dokładny upstream C         |
| **Socket / Pipe Subprocess RPC**   | Tak             | Granica procesu       |                          2 do 4 |            Wiele (framing + I/O) | Dokładny upstream C         |
| **Mechaniczna translacja C na Go** | Tak             | Wewnątrz procesu Go   |                               0 | Wysokie dla złożonych wywołań    | Emulowany runtime C         |
| **HQQ Shared-Memory IPC**          | Tak             | Granica procesu       |               0 (adaptive spin) |              0 (`StandardLink`) | Dokładny upstream C         |

## Przegląd architektury: cztery warstwy ponad granicami procesów

HQQ dzieli izolację procesów na cztery kompozycyjne warstwy, dzięki czemu mechanika pierścieni shared-memory, generowanie typowanego kodu RPC, weryfikacja integralności plików binarnych oraz nadzór nad procesami potomnymi pozostają niezależne.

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

### 1. Transport shared-memory (`gosuda.org/hqq` oraz `c/`)

Pakiet bazowy `gosuda.org/hqq` oraz jego odpowiednik C11 w katalogu `c/` implementują dwa tryby transportu shared-memory w oparciu o POSIX `mmap` (Linux i macOS) oraz Win32 `CreateFileMappingW` (Windows). Każdy segment współdzielony rozpoczyna się od zweryfikowanego superbloku `HQQ_STL3`, który przed odczytem jakiegokolwiek indeksu pierścienia ustala wersję protokołu, geometrię bufora oraz identyfikatory PID punktów końcowych.

Wszystkie gorące słowa kontrolne (hot control words) i nagłówki slotów są wyrównane do 64-bajtowych granic cache-line, dzięki czemu rdzenie producenta i konsumenta nigdy nie rywalizują o tę samą linię pamięci podręcznej w wyniku zjawiska false sharing.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Pole      | Offset |      Rozmiar | Semantyka                                                                                                                                    |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | Monotoniczny licznik sekwencji. Wartości nieparzyste oznaczają zapis w toku; wartości parzyste publikują zatwierdzoną ramkę przez store-release. |
| `len`     | `0x08` |          4 B | Długość bajtowa ładunku (payload) zapisanego w slocie (`0 <= len <= BufferSize`).                                                            |
| `flags`   | `0x0C` |          4 B | Bity kontrolne ramki (kontynuacja, status błędu lub powiadomienie o zamknięciu).                                                             |
| `payload` | `0x40` | `BufferSize` | Ciągły obszar ładunku odczytywany i zapisywany w miejscu (in place) bez pośredniego kopiowania.                                              |

Strony wywołujące wybierają jedną z dwóch warstw transportowych w zależności od struktury współbieżności:

- **`StandardLink` (sesja 1:1 SPSC)**: Łączy w parę sesję klienta i serwera za pośrednictwem dedykowanych slotów żądań i odpowiedzi chronionych blokadą sekwencyjną (`SeqLock`). Na ścieżce szybkiej piszący serializuje dane bezpośrednio do zmapowanego slotu i zatwierdza je atomowym zapisem store-release; czytający wykonuje krótki spin w przestrzeni użytkownika (user space), zanim przejdzie do prymitywów wybudzania systemu operacyjnego (`futex` na Linuksie, `__ulock_wait` na macOS, `WaitOnAddress` na Windows). Pojedyncza wymiana ramki (round trip) kończy się w czasie ~200 ns przy `0 allocs/op`.
- **`Advanced` (pierścień dyspozytorski MPMC)**: Multipleksuje `M` współbieżnych wywołujących z Go na `N` wątkach roboczych C za pomocą nieblokującego (lock-free) pierścienia zgłoszeń typu multi-producer multi-consumer, współdzielonej puli slotów (slot pool) oraz indeksowanej tabeli zakończeń (completion table). Wywołujący rezerwują slot, publikują indeks slotu w pierścieniu i oczekują na wpis w tabeli zakończeń, podczas gdy wątki robocze pobierają z kolejki i realizują żądania poza kolejnością (out of order).

Obie warstwy nieprzerwanie monitorują aktywność (liveness) partnera. Każdy punkt końcowy aktualizuje atomowy, monotoniczny znacznik czasu poprzez `Heartbeat()` i podczas oczekiwania sprawdza `PeerAlive(timeout)`. Jeśli proces worker ulegnie awarii w trakcie wywołania, partner natychmiast wykrywa przestarzały heartbeat lub nieistniejący PID, przerywa zablokowane operacje oczekiwania błędem `ErrPeerGone` i obsługuje atomowe przejęcie sesji (`Takeover`), nie pozostawiając zablokowanych plików shared-memory.

### 2. Zero-allocation RPC i uchwyty weryfikowane generacją (`gosuda.org/hqq/bindgen`)

Ręczne pisanie kodu ramkowania (framing) w shared memory dla biblioteki C zawierającej dziesiątki funkcji jest żmudne i podatne na błędy. `hqq-bindgen` jest kompilatorem schematów, który odczytuje plik Interface Definition Language (`.idl`) (lub generuje jego wstępną wersję bezpośrednio z pliku nagłówkowego C `.h` poprzez `hqq-bindgen init`) i tworzy pakiet klienta Go typu zero-cgo wraz ze szkieletem serwera C11.

Najgroźniejszym błędem w każdym powiązaniu (binding) z językiem C jest ujawnianie surowych wskaźników C (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) ponad granicą języków. Jeśli wywołujący przekaże wskaźnik po jego zwolnieniu, przekaże wskaźnik należący do innej sesji lub uszkodzi adres całkowitoliczbowy, biblioteka C dokona dereferencji nieprawidłowej pamięci.

`hqq-bindgen` zabrania przesyłania surowych wskaźników po łączu (on the wire). Zamiast tego IDL modeluje stanowe zasoby C jako typowane deklaracje `handle`:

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

W transmisji każdy uchwyt (handle) jest 64-bitową liczbą całkowitą przechowującą 32-bitowy indeks w tabeli oraz 32-bitowy niezerowy licznik generacji: `(uint64_t)generation << 32 | index`. Runtime C (`c/src/hqq_rpc.c`) utrzymuje przypisaną do sesji tabelę uchwytów (handle table) z trzema niezmiennikami:

1. **Walidacja generacji**: Każde wyszukanie weryfikuje, czy slot jest zajęty, czy przechowywana w nim generacja odpowiada górnym 32 bitom uchwytu oraz czy znacznik typu uchwytu odpowiada typowi parametru (`Db` vs. `Stmt`). Ponowne użycie zamkniętego uchwytu natychmiast kończy się błędem `HQQRPC_E_BAD_HANDLE`, zanim dojdzie do wywołania funkcji biblioteki C.
2. **Hierarchiczna własność (`@owned_by`)**: Ponieważ `Stmt` posiada adnotację `@owned_by(Db)`, zamknięcie uchwytu `Db` automatycznie przechodzi przez wszystkie aktywne potomne uchwyty `Stmt` należące do tego `Db` i uruchamia ich destruktory w odwrotnej kolejności alokacji (`sqlite3_finalize` przed `sqlite3_close_v2`).
3. **Czyszczenie przy zamykaniu sesji (session teardown sweep)**: Jeśli klient Go rozłączy się lub ulegnie awarii bez zamknięcia swoich uchwytów, destruktor sesji po stronie serwera C przegląda całą tabelę uchwytów sesji w odwrotnej kolejności, gwarantując brak wycieków alokacji C pomiędzy restartami klienta.

Zanim sesja przetworzy pierwsze wywołanie RPC, klient i serwer wymieniają 32-bajtowy skrót interfejsu SHA-256 obliczony na podstawie kanonizowanego pliku IDL (z prefiksem `HQQ-BINDGEN-IDL-V1\n`). Jeśli klient Go i worker C zostały skompilowane na podstawie niezgodnych schematów IDL, handshake odrzuca połączenie już na etapie inicjalizacji (bootstrap).

### 3. Wykonywanie plików binarnych odporne na manipulację (`gosuda.org/hqq/secureexec`)

Przeniesienie kodu C do pliku binarnego typu worker rodzi pytanie z zakresu łańcucha dostaw (supply chain): skąd proces Go wie, że plik binarny na dysku nie został zmodyfikowany ani podmieniony pomiędzy weryfikacją a uruchomieniem?

Wywołanie `crypto/sha256` dla ścieżki pliku, a następnie `os/exec.Command(path).Start()`, pozostawia okno Time-of-Check to Time-of-Use (TOCTOU), w którym inny proces może nadpisać lub podmienić plik przed jego uruchomieniem przez jądro. Pakiet `gosuda.org/hqq/secureexec` zamyka to okno:

- W systemie Linux `secureexec` otwiera plik binarny, przesyła jego zawartość strumieniowo do anonimowego deskryptora pliku w pamięci utworzonego poprzez `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)`, jednocześnie obliczając jego skrót SHA-256, weryfikuje ten skrót względem przypiętego 32-bajtowego digestu lub podpisanego kluczem Ed25519 manifestu wydania (`cmd/hqq-manifest`), nakłada pieczęcie `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)`, aby żaden proces w systemie nie mógł modyfikować stron pamięci, i uruchamia proces potomny z zapieczętowanego deskryptora.
- W systemach macOS i Windows `secureexec` materializuje zweryfikowane pliki binarne w katalogach pamięci podręcznej (cache) z zablokowanymi uprawnieniami, indeksowanych skrótem SHA-256, oraz weryfikuje rozmiar pliku i integralność skrótu przed uruchomieniem.

### 4. Nadzór nad procesem oparty na linii życia rodzica (`gosuda.org/hqq/launch`)

Gdy aplikacja Go uruchamia w tle proces roboczy C (worker), proces ten nigdy nie powinien przeżyć swojego rodzica jako proces osierocony (orphan process), nawet jeśli proces nadrzędny Go zostanie zakończony sygnałem `SIGKILL` (`kill -9`) i nie zdąży wykonać procedur czyszczących `defer`.

`gosuda.org/hqq/launch` wymusza powiązanie czasu życia za pomocą anonimowego potoku systemu operacyjnego (anonymous OS pipe) przekazanego na standardowe wejście procesu worker wraz z flagą `--parent-stdin`. Proces nadrzędny Go utrzymuje końcówkę zapisu potoku i nigdy do niej nie zapisuje; worker C monitoruje końcówkę odczytu w dedykowanym wątku lifeline. Jeżeli proces Go zakończy się normalnie, wywoła panic lub zostanie zabity przez jądro systemu operacyjnego (`SIGKILL` lub OOM killer), jądro natychmiast zamyka deskryptor zapisu. Worker C otrzymuje `EOF` z potoku w ciągu mikrosekund, przerywa wszelkie aktywne wywołania, uruchamia destruktory uchwytów sesji, usuwa dowiązania (unlink) plików shared-memory i kończy działanie w sposób uporządkowany.

## Szybki start: wywoływanie wygenerowanej usługi

Dzięki `hqq-bindgen` i `launch` wywoływanie izolowanego procesu worker C z poziomu Go wygląda jak korzystanie ze zwykłego, typowanego klienta Go przy jednoczesnym zachowaniu `CGO_ENABLED=0`:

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

## Struktura repozytorium

Każdy podsystem w `gosuda.org/hqq` jest zorganizowany w wyspecjalizowane pakiety o wyraźnych granicach:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) oraz niskopoziomowe prymitywy pierścieni shared-memory
├── advanced.go / slotpool.go  # Dyspozytor Advanced (MPMC), pula slotów (slot pool) i tabela zakończeń (completion table)
├── shm_*.go / wait_*.go       # Zależne od systemu operacyjnego implementacje mmap/CreateFileMapping i futex/ulock/WaitOnAddress
├── c/                         # Biblioteka transportowa C11 (hqq.c) oraz runtime serwera RPC (hqq_rpc.c)
├── bindgen/                   # Parser IDL hqq-bindgen, weryfikator (V1-V41) i generator kodu Go/C11
│   └── rt/                    # Zero-allocation runtime klienta Go dla wygenerowanych usług
├── secureexec/                # Weryfikacja manifestów SHA-256 / Ed25519 oraz wykonywanie zapieczętowane przez memfd
├── launch/                    # Supervisor procesów worker z zarządzaniem linią życia --parent-stdin
├── cmd/hqq-manifest/          # Narzędzie CLI do generowania i podpisywania manifestów binarnych wydań
└── spec/                      # Wykonywalne specyfikacje protokołu i złote wektory testowe (BINDGEN.md)
```

Aby zobaczyć, w jaki sposób HQQ napędza produkcyjne zamienniki typu drop-in dla dwóch z najpopularniejszych bibliotek `cgo` w ekosystemie Go, warto zapoznać się z pakietami towarzyszącymi zbudowanymi na tym stosie:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: Sterownik `database/sql` typu drop-in kompatybilny z `github.com/mattn/go-sqlite3`, uruchamiający natywną bibliotekę C SQLite `3.54.1` w shared memory z potokowym wstępnym pobieraniem wsadowym (pipelined batch prefetching).
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: Zamiennik typu drop-in dla `github.com/DataDog/zstd`, uruchamiający natywną bibliotekę C `libzstd 1.5.7` w izolowanym procesie worker w shared memory z kontekstami zero-allocation i przetwarzaniem wsadowym (bulk batching).
- **Repozytorium GitHub**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
