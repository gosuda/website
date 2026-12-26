---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: Sterownik database/sql z CGO_ENABLED=0 oparty na IPC w pamięci współdzielonej'
description: Bezpośredni zamiennik sterownika database/sql SQLite 3.54.1 dla języka Go z CGO_ENABLED=0, izolacją procesu roboczego w pamięci współdzielonej HQQ, wstępnym pobieraniem wierszy w pakietach 64 KiB oraz plikami binarnymi z poświadczeniem SLSA.
language: pl
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` jest sterownikiem `database/sql` dla języka Go działającym z flagą `CGO_ENABLED=0`, który uruchamia oryginalną amalgamację SQLite `3.54.1` w języku C wewnątrz odizolowanego procesu roboczego za pośrednictwem pierścieni pamięci współdzielonej [HQQ](https://gosuda.org/hqq). Rejestruje się on pod standardową nazwą sterownika `"sqlite3"`, obsługuje parametry zapytania DSN z pakietu `github.com/mattn/go-sqlite3`, osadza wstępnie skompilowane pliki binarne serwera z poświadczeniem SLSA dla sześciu docelowych systemów operacyjnych oraz architektur, a także wykorzystuje pipelining żądań z wstępnym pobieraniem (prefetching) pakietów po 64 KiB, aby przewyższać wydajnością wewnątrzprocesowe wywołania `cgo` w zapytaniach wielowierszowych.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## Dlaczego kolejny sterownik SQLite dla języka Go?

SQLite jest jednym z najczęściej wdrażanych programów na świecie, jednak jego wykorzystanie z poziomu języka Go historycznie zmuszało inżynierów do trudnego wyboru między prostotą kompilacji a wiernością działania silnika.

Po jednej stronie znajduje się `github.com/mattn/go-sqlite3`, wieloletni standard społeczności. Opakowuje on oficjalną amalgamację SQLite w języku C bezpośrednio poprzez `cgo`. Uzyskuje się w ten sposób rzeczywisty `query planner` w języku C, pełną semantykę współbieżności WAL oraz przewidywalne zarządzanie pamięcią C. Ceną jest `CGO_ENABLED=1`: lokalne kompilacje oraz potoki CI ulegają spowolnieniu, minimalne obrazy kontenerów typu `scratch` lub `distroless` wymagają dopasowanych bibliotek uruchomieniowych języka C, kompilacja skrośna na inny system operacyjny lub architekturę procesora wymaga pełnego zestawu narzędzi skrośnych (cross-toolchain) C, a jakiekolwiek uszkodzenie pamięci w kodzie C współdzieli przestrzeń adresową procesu Go.

Po drugiej stronie znajdują się czysto go-owe porty SQLite generowane poprzez mechaniczne tłumaczenie amalgamacji C na kod źródłowy Go działający nad emulowanym środowiskiem uruchomieniowym C (`libc`). Przywracają one flagę `CGO_ENABLED=0`, co czyni proces kompilacji trywialnym. Jednakże pod stałym obciążeniem przetłumaczona sterta C oraz alokacje Go dla każdego wiersza zwiększają obciążenie odśmiecania pamięci (garbage collection), a subtelne przypadki brzegowe w blokowaniu, limitach czasu zajętości lub przerywaniu zapytań mogą odbiegać od natywnych kompilacji w języku C.

Stworzyliśmy `gosuda.org/sqlite3`, aby aplikacje Go nie musiały wybierać między `CGO_ENABLED=0` a rzeczywistym silnikiem SQLite w języku C. Dzięki kompilacji oficjalnej amalgamacji SQLite `3.54.1` w języku C do dedykowanego serwera w pamięci współdzielonej (`hqq-sqlite-server`) oraz komunikacji za pośrednictwem `gosuda.org/hqq`, plik binarny Go kompiluje się z `CGO_ENABLED=0`, jednocześnie wykonując niezmodyfikowany, zoptymalizowany flagą `-O3` kod SQLite w języku C poza granicą procesu.

## Bezkonfiguracyjne uruchomienie: od `go get` do `sql.Open`

Zastąpienie `github.com/mattn/go-sqlite3` w istniejącej bazie kodu Go wymaga zmiany wyłącznie ścieżki pustego importu (blank import). Sterownik rejestruje się jako `"sqlite3"` (oraz `"hqq-sqlite"` dla jawnego wyboru) i akceptuje te same ciągi zapytań DSN:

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

### Osadzone pliki binarne procesu roboczego z poświadczeniem SLSA

Naturalnym pytaniem pojawiającym się przy informacji, że biblioteka wykorzystuje proces roboczy w języku C, jest: _„Czy muszę instalować lub dostarczać osobny plik binarny C obok mojego programu Go?”_

Nie. `gosuda.org/sqlite3` osadza wstępnie skompilowane pliki binarne `hqq-sqlite-server` dla wszystkich sześciu głównych platform docelowych bezpośrednio w plikach Go oznaczonych tagami platformowymi (`internal/embedded/embed_<goos>_<goarch>.go`). Ponieważ ograniczenia kompilacji (build constraints) języka Go kompilują wyłącznie plik odpowiadający docelowym wartościom `GOOS` oraz `GOARCH`, kompilacja skrośna `GOOS=linux GOARCH=arm64 go build` automatycznie osadza wyłącznie ważący około 1,4 MiB plik binarny serwera dla `linux/arm64`.

| Docelowy system OS | Docelowa architektura (`GOARCH`) | Osadzony plik binarny                 | Zestaw narzędzi kompilacji i pochodzenie          |
| :----------------- | :------------------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**          | `amd64`, `arm64`                 | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**          | `arm64`, `amd64`                 | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows**        | `amd64`                          | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows**        | `arm64`                          | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Gdy `sql.Open` nawiązuje swoje pierwsze połączenie, `autolaunch.go` materializuje osadzony plik binarny w katalogu pamięci podręcznej użytkownika (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), weryfikuje jego kryptograficzny skrót SHA-256 względem przypiętej mapy `ReleaseHashes` w pliku `hashes.go` za pomocą `gosuda.org/hqq/secureexec` oraz uruchamia proces roboczy z flagą `--parent-stdin`, dzięki czemu jego cykl życia jest ściśle związany z procesem Go.

### Zgodność DSN z `mattn/go-sqlite3` w implementacji clean-room

Aby pełnić rolę prawdziwego bezpośredniego zamiennika, parser DSN (`dsn.go`) implementuje replikę typu clean-room parametrów połączenia i dyrektyw pragma wykorzystywanych w bazach kodu opartych na `mattn/go-sqlite3`:

| Parametr zapytania DSN                                                                        | Akceptowane wartości                                    | Efekt w SQLite                                                                                        |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :---------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Liczba całkowita w milisekundach (np. `5000`)           | Wywołuje `sqlite3_busy_timeout(db, ms)` przy otwarciu sesji.                                          |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Wykonuje `PRAGMA journal_mode = <mode>`.                                                              |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Wybiera `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` lub `BEGIN DEFERRED` dla `db.BeginTx`.                   |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Wykonuje `PRAGMA foreign_keys = ON/OFF`.                                                              |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Wykonuje `PRAGMA synchronous = <level>`.                                                              |
| `_cache_size`                                                                                 | Liczba całkowita stron lub `-KiB` (np. `-20000`)        | Wykonuje `PRAGMA cache_size = <val>`.                                                                 |
| `_loc`                                                                                        | `auto` lub strefa czasowa IANA (np. `UTC`, `Asia/Seoul`) | Parsuje kolumny tekstowe `DATETIME`/`TIMESTAMP` do `*time.Time` w docelowej lokalizacji.              |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Ustawia `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` lub `SQLITE_OPEN_MEMORY`. |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Wartości logiczne lub całkowite kody trybów             | Stosuje odpowiednią sesyjną dyrektywę `PRAGMA` podczas inicjalizacji połączenia.                      |

## Przekształcenie izolacji procesu w przewagę przepustowości

Na pierwszy rzut oka uruchamianie SQLite w osobnym procesie wydaje się skazane na niższą wydajność niż wewnątrzprocesowe wywoływanie `sqlite3_step` za pomocą `cgo`. W praktyce dochodzi jednak do zjawiska odwrotnego, gdy tylko zapytanie zwraca więcej niż jeden wiersz.

### Ukryty koszt wywołań `cgo` wiersz po wierszu

W konwencjonalnym sterowniku SQLite opartym na `cgo` pakiet `database/sql` steruje iteracją po jednym wierszu i jednej kolumnie naraz. Odczytanie 1000 wierszy o 4 kolumnach powoduje:

- 1000 wywołań `cgo` do funkcji `sqlite3_step`
- 4000 wywołań `cgo` do funkcji `sqlite3_column_type` oraz `sqlite3_column_int64` / `sqlite3_column_text`
- Tysiące pojedynczych przekroczeń granicy między planistą (scheduler) języka Go a stosem języka C

### Pipelining żądań oraz wstępne pobieranie w pakietach 64 KiB

`gosuda.org/sqlite3` eliminuje przekroczenia granicy dla każdego wiersza poprzez przeprojektowanie protokołu komunikacyjnego (wire protocol) wokół dwóch mechanizmów w plikach `stmt.go`, `rows.go` oraz `sqlite3/server/sqlite3_hooks.c`:

```text
Klient Go (stmt.go / rows.go)                       Proces roboczy C11 (sqlite3_hooks.c)
-----------------------------                       ------------------------------------
1. Pipelining w 1 obiegu:
   ResetAsync + BindValuesAsync
   + StmtInfoAsync + FetchRowsAsync(128)  =======>  reset -> bind -> stmt_info ->
                                                    pętla sqlite3_step() do 128 wierszy
                                          <=======  Pakiet 1 (wiersze 1..128 spakowane w gnieździe 64 KiB)
2. Natychmiastowe uruchomienie prefetch:
   FetchRowsAsync(128) (Pakiet 2)         =======>  pętla sqlite3_step() dla wierszy 129..256
   Podczas gdy C wykonuje Pakiet 2, wywołujący
   Go skanuje wiersze 1..128 z Pakietu 1! <=======  Pakiet 2 gotowy w pamięci współdzielonej
```

1. **Jednobiegowy pipelining zapytań (`stmt.go`)**: Gdy `QueryContext` lub `Stmt.QueryContext` wykonuje zapytanie tylko do odczytu, funkcja `s.query()` przesyła operacje `reset`, `bind_values`, `stmt_info` (przy pierwszym wykonaniu) oraz `fetch_rows` asynchronicznie w jednym obiegu pamięci współdzielonej. Wszystkie cztery operacje są wykonywane kolejno na procesie roboczym w języku C i zwracane w jednym cyklu komunikacji (round trip).
2. **Zwarty kod pętli pakietowych w C i asynchroniczny prefetch (`rows.go`)**: Wewnątrz `fetch_rows` (`sqlite3_hooks.c`) proces roboczy w języku C wykonuje kroki `sqlite3_step(stmt)` w natywnej pętli C, kodując do `FetchSize` wierszy (domyślnie 128) bezpośrednio do gniazda odpowiedzi o rozmiarze 64 KiB w pamięci współdzielonej, aż do osiągnięcia limitu pakietu, zapełnienia gniazda lub wystąpienia statusu `SQLITE_DONE`. Natychmiast po zdekodowaniu Pakietu 1 przez `rows.ingest()` uruchamiane jest żądanie `FetchRowsAsync` dla Pakietu 2 jeszcze przed zwróceniem pierwszego wiersza do wywołującego. Podczas gdy kod Go skanuje Pakiet 1, proces roboczy w C przetwarza już Pakiet 2 na innym rdzeniu procesora.

Na platformie Apple M4 (`darwin/arm64`) porównanie `gosuda.org/sqlite3` (`CGO_ENABLED=0`) z `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) na tej samej bazie danych SQLite pokazuje efekt przetwarzania pakietowego oraz pipeliningu:

| Obciążenie                                | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Względna szybkość                                |
| :---------------------------------------- | -------------------------------------: | ------------------------------------: | :----------------------------------------------- |
| **Zapytanie punktowe (`QueryRow` po PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1,01x (parytet, 11x mniej alokacji)**          |
| **Skan 100 wierszy (`rows.Next`)**        |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1,78x szybciej**                               |
| **Skan 1000 wierszy (`rows.Next`)**       |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2,77x szybciej**                               |
| **Przygotowany INSERT (Autocommit)**      |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1,10x szybciej (0 alokacji)**                  |
| **Pakiet transakcyjny 100 wierszy**       |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1,01x (500x mniej alokacji)**                  |

## Anulowanie, izolacja ścieżek oraz odzyskiwanie puli połączeń

Uruchamianie SQLite w odizolowanym procesie roboczym wzmacnia również sposób, w jaki sterownik obsługuje limity czasu, niezaufany kod SQL oraz granice systemu plików:

- **Deterministyczne anulowanie kontekstu (`conn.go` i `errors.go`)**: Każde wywołanie sterownika uzbraja lekki mechanizm ochronny `context.AfterFunc` (`cn.guard`). Jeśli przekazany `context.Context` wywołującego zostanie anulowany lub upłynie jego termin podczas wykonywania powolnego zapytania rekurencyjnego bądź oczekiwania na blokadę na serwerze, mechanizm ten oznacza połączenie jako uszkodzone, zamyka lokalne łącze sesji i wysyła pozapasmową ramkę `Cancel()`. Proces roboczy w C niezwłocznie wywołuje `sqlite3_interrupt(db)`, odblokowując `sqlite3_step`, podczas gdy sterownik Go mapuje wynikowy status `SQLITE_INTERRUPT` na `context.Canceled` lub `context.DeadlineExceeded` oraz poleca pakietowi `database/sql` zastąpienie połączenia w puli.
- **Izolacja katalogów (`sqlsrv_pathrules.c`)**: Proces roboczy w języku C egzekwuje reguły ścieżek `--allow-dir` przy każdym wywołaniu `open_v2`, rozwiązując dowiązania symboliczne (symlinks) i odrzucając względne przejścia `..` wykraczające poza dozwolony katalog. Funkcja `sqlite3_load_extension` oraz limit `SQLITE_LIMIT_ATTACHED` są domyślnie wyłączone, dzięki czemu podatność SQL injection nie może opuścić katalogu bazy danych ani załadować dowolnych bibliotek współdzielonych.

## Struktura repozytorium

Repozytorium zostało zorganizowane w taki sposób, aby pakiet najwyższego poziomu dostarczał bezpośredni zamiennik sterownika `database/sql`, natomiast katalogi `launcher/` oraz `sqlite3/` pozostawały dostępne dla zaawansowanych wdrożeń z niestandardowym serwerem:

```text
gosuda.org/sqlite3
├── driver.go / api.go         # Rejestracja sterownika database/sql ("sqlite3") oraz interfejs API Connector
├── dsn.go                     # Implementacja clean-room parsera DSN mattn/go-sqlite3 i konfiguracja pragma
├── conn.go / tx.go            # Cykl życia sesji, strażnik kontekstu oraz automat stanów transakcji
├── stmt.go / rows.go          # Jednobiegowy pipelining żądań oraz wstępne pobieranie w pakietach 64 KiB
├── errors.go                  # Typowane podstawowe i rozszerzone kody błędów SQLite oraz dopasowywanie błędów strażniczych
├── autolaunch.go / hashes.go  # Bezkonfiguracyjna materializacja osadzonego serwera i przypinanie SHA-256
├── internal/embedded/         # Pliki binarne //go:embed z tagami platformowymi (linux, darwin, windows)
├── launcher/                  # Konfigurowalny nadzorca procesów dla niestandardowych wdrożeń serwera
└── sqlite3/                   # Wygenerowany klient Go hqq-bindgen oraz kod źródłowy serwera SQLite w C11
    └── server/                # Implementacja serwera w C11 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Rozpoczęcie pracy

Zainstaluj moduł za pomocą polecenia `go get` i otwórz bazę danych za pośrednictwem `sql.Open("sqlite3", dsn)`:

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **Repozytorium GitHub**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **Dokumentacja referencyjna DSN i Pragma**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architektura i protokół komunikacyjny (Wire Protocol)**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)
