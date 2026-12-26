---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Dynamiczna bitmapa
description: Od koncepcji indeksu typu bitmap w bazach danych po zasadę działania Roaring Bitmap oraz jej wykorzystanie w języku Go. Niniejszy artykuł analizuje optymalizację struktur bitmap na potrzeby wydajnego przetwarzania dużych zbiorów danych.
language: pl
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## Czym jest bitmap?

> W niniejszym kontekście bitmap oznacza rodzaj indeksu. Jeżeli czytelnik oczekiwał zagadnień z zakresu grafiki komputerowej, może przejść do poprzedniej strony.

### Podstawowa koncepcja

Bitmap jest jedną z technik indeksowania w bazach danych. Wartość konkretnej kolumny jest reprezentowana jako element lub struktura w tablicy bitów bądź wektorze, gdzie każdy bit wskazuje, czy dana wartość tej kolumny występuje. W swojej najbardziej podstawowej postaci technika ta przypisuje indeks bitowy do każdego wiersza (row) i wyraża obecność danej wartości za pomocą cyfr 0 oraz 1.

Przykładowo, rozważmy tabelę zawierającą kolumnę płci. Załóżmy, że tabela ta liczy 5 wierszy (row), a wartości w kolumnie płci przedstawiają się następująco:

1. Mężczyzna
2. Kobieta
3. Mężczyzna
4. Kobieta
5. Inna

W takim przypadku indeks typu bitmap dla kolumny płci może zostać wyrażony w następujący sposób:

- Mężczyzna: 10100
- Kobieta: 01010
- Inna: 00001

### Zastosowanie w praktyce

Prawdopodobnie każdy uzna, że indeks ten nie służy wyłącznie do tak prostego przedstawienia danych. Aby właściwie zilustrować zastosowanie indeksu typu bitmap, rozważmy następujący przypadek.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Załóżmy, że tabela ta zawiera 1 000 000 wierszy (row) i wykonujemy następujące zapytanie.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Zapytanie to wyszukuje wiersze (row), w których zarówno kolumna active, jak i kolumna sex mają wartość TRUE. Najszybszą metodą odnalezienia wierszy spełniających warunek równości obu kolumn z wartością TRUE jest zastosowanie operacji bit and.

- Załóżmy, że indeks typu bitmap dla kolumny active ma postać `1100110011...` (tablica 1 000 000 bitów) i został uprzednio utworzony,
- oraz że indeks typu bitmap dla kolumny sex ma postać `1010101010...` (tablica 1 000 000 bitów) i również został uprzednio utworzony.

Wówczas, wykonując operację bit and na obu indeksach typu bitmap, można szybko odnaleźć wiersze (row), dla których obie kolumny przyjmują wartość TRUE. Ponieważ jest to prosta operacja bitowa, pozwala ona uzyskać wyniki znacznie szybciej niż inne metody skanowania indeksów.

### Kompromisy

Mimo że indeks typu bitmap może być niezwykle wydajny, wiąże się on z pewnymi kompromisami. Choć posiada on liczne inne ograniczenia, w tym miejscu skupimy się wyłącznie na jednym z nich.

Indeks typu bitmap jest bardziej odpowiedni dla niskiej kardynalności (cardinality), czyli sytuacji, w której liczba możliwych wartości w kolumnie jest niewielka. Zastosowanie indeksu typu bitmap w kolumnie o wysokiej kardynalności (cardinality) może prowadzić do nadmiernego rozrostu rozmiaru struktury bitmap.

Jeżeli indeks typu bitmap zostanie zastosowany dla kolumny o wysokiej kardynalności (cardinality), dla każdej unikalnej wartości należy utworzyć oddzielny bitmap, co może wymagać znacznej ilości pamięci. Przykładowo, jeśli kolumna zawiera 1 000 000 unikalnych wartości, konieczne będzie utworzenie 1 000 000 struktur bitmap, co jest rozwiązaniem wysoce nieefektywnym.

## Nasze rozwiązanie

W miejsce klasycznych struktur bitmap dla danych o wysokiej kardynalności (cardinality) można zastosować Roaring Bitmap. Choć Roaring Bitmap charakteryzuje się wieloma właściwościami, jej nadrzędną filozofią oraz najważniejszą cechą jest `dynamiczny wybór najbardziej odpowiedniego sposobu przechowywania danych w zależności od ich gęstości, co pozwala zmaksymalizować zarówno stopień kompresji, jak i szybkość operacji`.

### Podstawowa koncepcja Roaring Bitmap

#### Indeksowanie dwupoziomowe

Aby zapisać jedną liczbę całkowitą, Roaring Bitmap realizuje w pierwszej kolejności dwa następujące etapy. Choć określa się to mianem indeksowania dwupoziomowego, w istocie można to postrzegać jako tablicę dwuwymiarową.

- Wyodrębnienie starszych 16 bitów: następuje wyodrębnienie starszych 16 bitów liczby całkowitej, które służą jako indeks. Stanowi on indeks zewnętrznej tablicy w ramach tablicy dwuwymiarowej o długości 65536. Tablica ta przechowuje adresy kontenerów opisanych w dalszej części.
- Wyodrębnienie młodszych 16 bitów: następuje wyodrębnienie młodszych 16 bitów liczby całkowitej, które określają położenie elementu wewnątrz kontenera.

#### Kontenery

Zgodnie z przytoczoną wcześniej analogią, kontener odpowiada wewnętrznej tablicy w tablicy dwuwymiarowej. Jednakże w przeciwieństwie do struktury dla starszych 16 bitów, budowa wewnętrzna kontenera różni się w zależności od liczby przechowywanych w nim danych. Roaring Bitmap obsługuje następujące 3 rodzaje kontenerów.

- Array Container: kontener ten jest stosowany, gdy liczba przechowywanych wewnątrz danych jest niewielka. Konkretnie, wykorzystuje się go do przechowywania nie więcej niż 4096 elementów. Kontener ten jest zaimplementowany po prostu jako posortowana tablica liczb całkowitych. Wyszukiwanie elementów odbywa się za pomocą wyszukiwania binarnego.
- Bitmap Container: kontener ten jest stosowany, gdy liczba przechowywanych wewnątrz danych jest duża. Konkretnie, wykorzystuje się go do przechowywania ponad 4096 elementów. Kontener ten jest zaimplementowany jako struktura bitmap o rozmiarze 65536 bitów (8192 bajtów). Każdy bit wskazuje, czy liczba całkowita odpowiadająca danej pozycji istnieje.
- Run Container: kontener ten jest stosowany do przechowywania ciągłych zakresów liczb całkowitych. Jest on na przykład efektywny przy zapisywaniu kolejnych liczb, takich jak 1, 2, 3, 4, 5. Kontener ten jest zaimplementowany jako lista par (wartość początkowa, długość). A co w przypadku, gdy występują wszystkie wartości? Ponieważ oznacza to obecność wszystkich elementów od początku do końca, wystarczy zapisać jedną parę (0, 65536).

Takie podejście umożliwia Roaring Bitmap niezwykle efektywne wykorzystanie pamięci oraz zapewnienie optymalnej wydajności przy zróżnicowanej gęstości danych.

### Funkcjonalności Roaring Bitmap

#### Funkcje podstawowe

Roaring Bitmap udostępnia następujące podstawowe funkcje.

- Wstawianie: dodaje nową liczbę całkowitą do struktury bitmap. W trakcie tego procesu dobierany jest odpowiedni kontener lub, w razie potrzeby, następuje jego konwersja.
- Usuwanie: usuwa istniejącą liczbę całkowitą ze struktury bitmap. W tym procesie również przeprowadzane są stosowne operacje zależne od stanu kontenera.
- Wyszukiwanie: weryfikuje, czy określona liczba całkowita znajduje się w strukturze bitmap. Proces ten wykonywany jest niezwykle szybko.

#### Operacje na zbiorach

Roaring Bitmap obsługuje również następujące operacje na zbiorach.

- Suma zbiorów (Union): tworzy nową strukturę bitmap zawierającą wszystkie elementy z obu struktur wejściowych.
- Część wspólna (Intersection): tworzy nową strukturę bitmap zawierającą wyłącznie elementy występujące jednocześnie w obu strukturach wejściowych.
- Różnica symetryczna (Symmetric Difference): tworzy nową strukturę bitmap zawierającą elementy występujące wyłącznie w jednej z dwóch struktur wejściowych.

Operacje te są zoptymalizowane pod kątem typów kontenerów w strukturach bitmap i wykonywane są niezwykle szybko.

### W języku Go

W języku Go można łatwo wykorzystać Roaring Bitmap za pomocą pakietu `github.com/RoaringBitmap/roaring`. Pakiet ten udostępnia wszystkie funkcje Roaring Bitmap i jest zoptymalizowany pod kątem specyfiki języka Go.

#### Instalacja

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Przykład użycia

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Inicjalizacja wartościami 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Inicjalizacja wartościami 2, 4, 6, 8, 12

	b1.Add(5)  // Dodanie 5
	b2.Add(10) // Dodanie 10

	b2.Remove(12) // Usunięcie 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Ponieważ operacja na bitmap modyfikuje oryginał, należy utworzyć kopię
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

Do najważniejszych funkcji, które nie pojawiły się w powyższym przykładzie kodu, należą:

- `Contains(x uint32) bool`: sprawdza, czy określona wartość istnieje w strukturze bitmap
- `GetCardinality() uint64`: zwraca liczbę elementów zawartych w strukturze bitmap
- `Rank(x uint32) uint64`: zwraca liczbę elementów mniejszych od podanej wartości lub jej równych
- `ToBytes() ([]byte, error)`: serializuje strukturę bitmap do wycinka bajtów (byte slice)
- `FromBytes(data []byte) error`: odtwarza strukturę bitmap z wycinka bajtów (byte slice)
- `Clone() *Bitmap`: tworzy kopię struktury bitmap
- `Clear()`: czyści strukturę bitmap
- `NextValue(x uint32) int64`: zwraca następny element większy od x lub jemu równy
- `PreviousValue(x uint32) int64`: mniejszy od x lub
- `Maximum() uint32`: zwraca największy element ze struktury bitmap
- `Minimum() uint32`: zwraca najmniejszy element ze struktury bitmap

Szczegółowe informacje na temat tych funkcji znajdują się w [oficjalnej dokumentacji](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

Na marginesie warto zauważyć, że pakiet roaring zawiera wewnętrzny pakiet obsługujący nie tylko typ uint32, lecz również uint64. Zapewnia on niemal identyczny interfejs, dzięki czemu można go bezpośrednio zastąpić w istniejącym kodzie.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Inicjalizacja wartościami 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Inicjalizacja wartościami 2, 4, 6, 8, 12

	b1.Add(5)  // Dodanie 5
	b2.Add(10) // Dodanie 10

	b2.Remove(12) // Usunięcie 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Ponieważ operacja na bitmap modyfikuje oryginał, należy utworzyć kopię
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Podsumowanie

Roaring Bitmap jest potężnym narzędziem umożliwiającym wydajne przechowywanie i przetwarzanie zbiorów liczb całkowitych o wysokiej kardynalności (cardinality). W języku Go pakiet `github.com/RoaringBitmap/roaring` pozwala w łatwy sposób wykorzystać pełnię możliwości Roaring Bitmap. Dzięki różnorodnym typom kontenerów oraz zoptymalizowanym operacjom pakiet ten maksymalizuje zarówno efektywność wykorzystania pamięci, jak i wydajność obliczeniową. Roaring Bitmap znajduje zastosowanie w wielu dziedzinach, takich jak indeksowanie baz danych, analiza logów czy obliczenia statystyczne, umożliwiając wydajne przetwarzanie danych.

Roaring Bitmap osiąga szczególnie wysoką wydajność w przypadku dużych zbiorów danych i może być z powodzeniem stosowana w różnorodnych aplikacjach. W połączeniu ze zwięzłą i wydajną składnią języka Go, Roaring Bitmap stanowi dla programistów niezwykle skuteczne narzędzie. Oczekuje się, że wraz z dalszym rozwojem Roaring Bitmap pojawią się kolejne funkcjonalności oraz optymalizacje.

> Zastanawiają się Państwo, dlaczego się tym zająłem? Ze względu na potrzebę indeksowania poszczególnych tagów oraz wykonywania szybkich operacji sumy zbiorów (Union) w bazie danych szeregów czasowych (time-series database).
