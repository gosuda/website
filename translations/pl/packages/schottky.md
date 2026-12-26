---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: kodowanie byte-key z zero-allocation i zachowaniem porządku dla Go'
description: Biblioteka Go typu zero-allocation, która koduje złożone tuple w byte keys sortowane zgodnie z memcmp, z niezależnym sortowaniem ASC/DESC, znacznikami rozmieszczenia NULL oraz granicami prefix-scan.
language: pl
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Podczas implementacji magazynów key-value oraz indeksów bazodanowych opartych na strukturach LSM-tree lub B-tree często zachodzi potrzeba połączenia złożonych pól w pojedynczy byte key.

Standardowe formaty serializacji, takie jak JSON czy Protocol Buffers, nie są projektowane do tego celu, ponieważ ich zserializowane wyjścia bajtowe nie zachowują naturalnego porządku sortowania wymaganego przez porównania bajtowe bez znaku (`bytes.Compare` lub `memcmp`).

Schottky to biblioteka Go zaprojektowana do kodowania wielotypowych złożonych tuple w byte keys zachowujące porządek.

```bash
go get gosuda.org/schottky@latest
```

### Serializacja a sort keys

Zapewnienie poprawnego sortowania bajtowego wymaga uwzględnienia kilku niskopoziomowych aspektów reprezentacji danych:

- **Liczby całkowite**: standardowe kodowanie two's complement big-endian narusza naturalny porządek ze względu na najbardziej znaczący sign bit. Odwrócenie sign bit jest konieczne do poprawnych porównań bajtów bez znaku.
- **Liczby floating-point**: wymagają modyfikacji sign bit, odwróconego porządku dla wartości ujemnych oraz spójnej obsługi wartości `NaN` i `-0`.
- **Ciągi znaków i byte slices o zmiennej długości**: granice pól muszą zostać zachowane bez naruszania porządków sortowania prefiksów.
- **Wymagania dla composite key**: obsługa niezależnego sortowania ASC/DESC dla każdego pola, rozdzielonych reguł NULLS FIRST/LAST, ścisłego pierwszeństwa leksykograficznego (wcześniejsze pola decydują o kolejności) oraz kompatybilności z prefix scanning.

Schottky przekształca każdą wartość w canonical payload przed zastosowaniem presence tags i orientacji kierunkowej. W przypadku pól DESC każdy bajt payloadu ASC jest poddawany operacji bitwise negation (`^b`). Rozmieszczenie wartości NULL jest obsługiwane za pomocą dedykowanych presence tags i działa niezależnie od kierunku sortowania.

### Podstawowe użycie

Poniższy przykład buduje composite key składający się z identyfikatora konta (`ASC, NULLS LAST`) oraz nazwy (`DESC, NULLS FIRST`):

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky udostępnia cztery jawne konfiguracje porządku sortowania:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

Pozycjonowanie wartości NULL nigdy nie jest wnioskowane niejawnie. Jeśli zostanie przekazana nieprawidłowa wartość `Order`, builder rejestruje błąd `ErrInvalidOrder`, który jest zwracany podczas wywołania `Key()` lub `Err()`.

### Prefix scanning i granice zakresów

Composite keys w Schottky nie zawierają globalnych headerów, metadanych liczby pól, type tags ani trailerów. Przy założeniu, że schema jest znana z wyprzedzeniem, zakodowane pola są po prostu konkatenowane.

Dzięki takiemu układowi zakodowane bajty początkowych pól tworzą poprawny prefiks na potrzeby range scans. W powyższym przykładzie `accountPrefix` może zostać bezpośrednio użyty jako filtr prefiksowy do przeskanowania wszystkich rekordów spełniających warunek `Account ID == 42`.

Aby obliczyć wyłączną górną granicę dla półotwartych `[prefix, upper)` range scans, należy użyć funkcji `PrefixUpperBound`:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Półotwarte skanowanie zakresu [accountPrefix, upper)
} else {
        // Nieograniczone otwarte skanowanie zakresu
}
```

_Uwaga: wartość `Builder.Len()` musi być mierzona na czystych granicach pól. Podział wewnątrz wewnętrznego strumienia bajtów pola skutkuje uzyskaniem nieprawidłowego prefiksu._

### Zero-allocation i zarządzanie buforem

Generowanie kluczy często odbywa się na krytycznych ścieżkach bazodanowych. Aby wyeliminować heap allocations oraz narzut związany ze zmianą rozmiaru bufora, `Builder` działa wyłącznie w ramach pojemności slice dostarczonego przez wywołującego i nie wykonuje wewnętrznej realokacji.

Jeśli w buforze zabraknie pojemności, rejestrowany jest błąd `ErrShortBuffer` bez zapisywania częściowych bajtów. Zapisy pól mają charakter atomic, a pierwszy napotkany błąd jest zachowywany do czasu jego sprawdzenia za pomocą `Key()` lub `Err()`. Zapewnienie odpowiedniej pojemności z wyprzedzeniem gwarantuje kodowanie w trybie zero-allocation.

Rozmiary buforów można obliczyć z wyprzedzeniem za pomocą funkcji pomocniczych, takich jak `EncodedBytesSize`, `EncodedStringSize` oraz `EncodedDecimalSize`, lub poprzez stałe o stałym rozmiarze. Zwrócony klucz odwołuje się bezpośrednio do przekazanego bufora, pozostawiając zarządzanie cyklem życia pamięci po stronie wywołującego.

`Decoder` działa symetrycznie: zapożycza dane bezpośrednio z klucza wejściowego, wymaga buforów docelowych dostarczonych przez wywołującego dla pól o zmiennej długości oraz udostępnia `Remaining() == 0` w celu wykrywania trailing bytes lub niezgodności schema.

### Obsługiwane typy danych

- **Liczby całkowite**: ze znakiem i bez znaku (od 8-bit do 64-bit), `Int128`
- **Floating-point i typy numeryczne**: `Float32`, `Float64`, Decimal Text
- **Typy podstawowe**: Binary String, Byte Slice, Boolean, Enum Rank
- **Data i czas**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Sieć i identyfikatory**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Struktury złożone**: zagnieżdżone tuples, ranges oraz surowe kodowania strukturalne
- **Collation**: Unicode Collation Keys oraz zewnętrzne canonical tokens

Mapowanie typów SQL jest zgodne z regułami sortowania B-tree w PostgreSQL 18. Typy zależne od katalogów bazodanowych lub wewnętrznego stanu silnika są obsługiwane poprzez przekazywanie zewnętrznych canonical tokens.

### String collation

`Builder.String` domyślnie stosuje surowy porządek binarny UTF-8. Na potrzeby sortowania uwzględniającego ustawienia regionalne Schottky udostępnia concurrent-safe, immutable `Collator`:

- **Deterministic collation**: koduje collation key wraz z surowymi bajtami UTF-8, aby zapewnić tie-breaker w przypadku identycznych wag collation.
- **Nondeterministic collation**: traktuje ciągi równe w ramach collation jako identyczne, pomijając surowy bajtowy tie-breaker.

Wersje Unicode oraz profili powinny być śledzone w metadata schema. W przypadku zmiany dostawców collation lub ustawień profilu istniejące klucze muszą zostać przebudowane.

### Zarządzanie schema

Ponieważ klucze Schottky są surowymi sekwencjami bajtów bez headerów, warstwa schema musi śledzić:

1. Kolejność pól oraz typy danych.
2. Kierunki sortowania (`ASC`/`DESC`) oraz porządkowanie wartości NULL (`NULLS FIRST`/`LAST`).
3. Reguły string collation oraz normalizacji.
4. Wersje Schottky oraz profili collation.

Porównywanie kluczy wygenerowanych z różnymi schemami lub dekodowanie przy użyciu niezgodnej schema narusza gwarancje porządku.

### Wydajność i linki

W Go 1.27+ można włączyć eksperymentalną przenośną akcelerację SIMD za pomocą `GOEXPERIMENT=simd`. Ścieżki scalar i SIMD wytwarzają identyczne pod względem bajtów klucze.

- **Repozytorium GitHub**: https://github.com/gosuda/schottky
- **Specyfikacja układu klucza**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **Przewodnik mapowania typów SQL**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Dokumentacja Go API**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md
