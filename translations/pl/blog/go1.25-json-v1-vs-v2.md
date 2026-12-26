---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Analiza zmian zachowania pakietu encoding/json/v2 w Go 1.25 oraz warstwy kompatybilności z v1
description: Porównanie dopasowywania z uwzględnieniem wielkości liter, zmian semantyki omitempty/omitzero, serializacji nil slice oraz nil map oraz opcji pakietu encoding/json/v2 wprowadzonego jako funkcja eksperymentalna (goexperiment.jsonv2) w Go 1.25.
language: pl
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

Wersja v2 pakietu `encoding/json` w języku Go stanowi nową implementację mającą na celu wyeliminowanie szeregu niedoskonałości dotychczasowej wersji v1 (braku spójności, nieoczekiwanych zachowań oraz problemów wydajnościowych). Jest to funkcja eksperymentalna aktywowana za pomocą tagu kompilacji `goexperiment.jsonv2`.

Najistotniejszym faktem jest to, że **po aktywacji wersji v2 wersja v1 funkcjonuje jako warstwa kompatybilności emulująca zachowanie v1 na bazie implementacji v2**. Odbywa się to za pośrednictwem funkcji `DefaultOptionsV1()` w pliku `v2_v1.go`. Oznacza to, że v2 udostępnia opcje pozwalające w pełni odwzorować zachowanie v1, a jednocześnie wprowadza nowe, bardziej rygorystyczne i przewidywalne zachowanie domyślne.

Główne cele wersji v2 są następujące.

1. **Zwiększenie poprawności i przewidywalności**: Zastosowanie bardziej rygorystycznych reguł domyślnych (np. rozróżnianie wielkości liter, zakaz duplikowania kluczy) ogranicza występowanie nieoczekiwanych zachowań.
2. **Poprawa wydajności**: Przeprojektowanie silnika parsowania i kodowania pozwoliło zwiększyć efektywność działania.
3. **Zwiększenie elastyczności i zakresu kontroli**: Wprowadzenie rozbudowanego systemu opcji umożliwia programistom precyzyjne sterowanie sposobem przetwarzania formatu JSON.

---

## Główne różnice semantyczne i behawioralne

W oparciu o plik `v2_test.go` zestawiono różnice w zachowaniu pomiędzy v1 i v2 w podziale na poszczególne zagadnienia.

### 1. Dopasowywanie nazw pól (rozróżnianie wielkości liter)

- **Zachowanie w v1**: Podczas operacji unmarshalingu składowych obiektu JSON do pól struktury Go dopasowywanie odbywa się **bez rozróżniania wielkości liter (case-insensitive)**. Zarówno `"FirstName"`, jak i `"firstname"` są mapowane do pola `FirstName`.
- **Zachowanie w v2**: Domyślnie **wielkość liter jest rozróżniana (case-sensitive)**, w związku z czym mapowane są wyłącznie pola dokładnie zgodne pod względem nazwy.
- **Przyczyna zmiany**: Dopasowywanie bez rozróżniania wielkości liter może stanowić źródło nieoczekiwanych zachowań oraz powodować spadek wydajności podczas obsługi niedopasowanych pól. W wersji v2 jako domyślne przyjęto bardziej jednoznaczne i przewidywalne zachowanie.
- **Powiązane opcje**: W wersji v2 można jawnie włączyć ignorowanie wielkości liter dla poszczególnych pól za pomocą opcji tagu `json:"...,case:ignore"` albo zastosować opcję `json.MatchCaseInsensitiveNames(true)` globalnie.

### 2. Zmiana semantyki opcji tagu `omitempty`

- **Zachowanie w v1**: Pole jest pomijane na podstawie „pustego stanu” wartości Go. Przez „pusty stan” rozumie się tu wartość `false`, `0`, wskaźnik lub interfejs o wartości `nil` oraz array, slice, mapę bądź string o długości 0.
- **Zachowanie w v2**: Pole jest pomijane na podstawie „pustego stanu” zakodowanej wartości JSON. Oznacza to, że jest ono pomijane w przypadku zakodowania do postaci `null`, `""`, `{}` lub `[]`.
- **Przyczyna zmiany**: Definicja stosowana w v1 jest ściśle zależna od systemu typów języka Go. Wersja v2 opiera się na systemie typów JSON, zapewniając bardziej spójne zachowanie. Przykładowo w v1 wartość `false` typu `bool` jest pomijana, natomiast w v2 `false` stanowi niepustą wartość JSON i nie podlega pominięciu. W wersji v2 dodano opcję `omitzero`, która umożliwia zastąpienie zachowania opcji `omitempty` z v1 w odniesieniu do wartości `0` lub `false`.
- **Powiązane opcje**: Aby uzyskać w v2 zachowanie identyczne jak w v1, należy użyć opcji `json.OmitEmptyWithLegacyDefinition(true)`.

### 3. Zmiana zachowania opcji tagu `string`

- **Zachowanie w v1**: Opcja ma zastosowanie do pól typów liczbowych, logicznych oraz łańcuchów znaków. Powoduje ponowne zakodowanie danej wartości wewnątrz łańcucha JSON (np. `int(42)` -> `"42"`). Nie jest stosowana rekurencyjnie do wartości wewnątrz typów złożonych (takich jak slice, map itp.).
- **Zachowanie w v2**: Opcja ma zastosowanie **wyłącznie do typów liczbowych** i działa rekurencyjnie. Oznacza to, że wszystkie liczby znajdujące się wewnątrz struktury takiej jak `[]int` są kodowane jako łańcuchy znaków JSON.
- **Przyczyna zmiany**: Podstawowym zastosowaniem opcji `string` jest reprezentowanie liczb jako łańcuchów znaków w celu uniknięcia utraty precyzji 64-bitowych liczb całkowitych. Zachowanie w v1 było ograniczone i niespójne. Wersja v2 koncentruje się na tym kluczowym zastosowaniu i rozszerza działanie w sposób rekurencyjny, zwiększając jej użyteczność.
- **Powiązane opcje**: Zachowanie z v1 można odwzorować za pomocą opcji `json.StringifyWithLegacySemantics(true)`.

### 4. Marshaling `nil` slice oraz `nil` map

- **Zachowanie w v1**: Zarówno `nil` slice, jak i `nil` map są serializowane do postaci `null`.
- **Zachowanie w v2**: Domyślnie `nil` slice jest serializowany jako `[]` (pusta tablica), natomiast `nil` map jako `{}` (pusty obiekt).
- **Przyczyna zmiany**: Wartość `nil` stanowi szczegół implementacyjny języka Go i jej ujawnianie w niezależnym od języka formacie JSON jest niepożądane. Bardziej uniwersalną reprezentacją pustych kolekcji są `[]` oraz `{}`.
- **Powiązane opcje**: W wersji v2 można wymusić serializację do `null`, tak jak w v1, za pomocą opcji `json.FormatNilSliceAsNull(true)` lub `json.FormatNilMapAsNull(true)`.

### 5. Unmarshaling tablic (`array`)

- **Zachowanie w v1**: Podczas unmarshalingu do tablicy Go (`[N]T`) różnica pomiędzy długością tablicy JSON a długością tablicy Go nie powoduje zgłoszenia błędu. Jeśli tablica JSON jest krótsza, pozostałe elementy są wypełniane wartościami zerowymi; jeśli jest dłuższa, nadmiarowe elementy są odrzucane.
- **Zachowanie w v2**: Długość tablicy JSON musi **dokładnie odpowiadać** długości tablicy Go. W przeciwnym razie zwracany jest błąd.
- **Przyczyna zmiany**: W języku Go długość tablicy o stałym rozmiarze ma często istotne znaczenie semantyczne. Zachowanie w v1 może prowadzić do niezauważalnej utraty danych. Wersja v2 zwiększa poprawność poprzez wprowadzenie bardziej rygorystycznej reguły.
- **Powiązane opcje**: Zachowanie z v1 można odwzorować za pomocą opcji `json.UnmarshalArrayFromAnyLength(true)`.

### 6. Obsługa `time.Duration`

- **Zachowanie w v1**: Wartość `time.Duration` jest traktowana wewnętrznie jako `int64` i kodowana jako liczba JSON wyrażona w nanosekundach.
- **Zachowanie w v2**: Do kodowania wykorzystywana jest metoda `time.Duration.String()`, co skutkuje zapisem w postaci łańcucha znaków JSON, na przykład `"1h2m3s"`.
- **Przyczyna zmiany**: Liczbowy zapis w nanosekundach charakteryzuje się niską czytelnością, podczas gdy standardowa reprezentacja tekstowa typu `time.Duration` jest bardziej użyteczna.
- **Powiązane opcje**: Zachowanie z v1 można przywrócić przy użyciu opcji tagu `json:",format:nano"` lub opcji `json.FormatTimeWithLegacySemantics(true)`.

### 7. Obsługa nieprawidłowego kodowania UTF-8

- **Zachowanie w v1**: Jeżeli podczas operacji marshalingu lub unmarshalingu w łańcuchu znaków wystąpią nieprawidłowe bajty UTF-8, są one **po cichu zastępowane** znakiem zastępczym Unicode (`\uFFFD`).
- **Zachowanie w v2**: Domyślnie napotkanie nieprawidłowej sekwencji UTF-8 powoduje **zwrócenie błędu**.
- **Przyczyna zmiany**: Ma to na celu zapobieganie niezauważalnemu uszkodzeniu danych oraz zapewnienie zgodności z bardziej rygorystycznym standardem JSON (RFC 7493).
- **Powiązane opcje**: Zachowanie z v1 można odwzorować za pomocą opcji `jsontext.AllowInvalidUTF8(true)`.

### 8. Obsługa zduplikowanych nazw składowych obiektu

- **Zachowanie w v1**: Dopuszcza się wielokrotne wystąpienie składowej o tej samej nazwie w obiekcie JSON. Ostatecznie pozostaje wartość ostatniego wystąpienia.
- **Zachowanie w v2**: Domyślnie obecność zduplikowanych nazw składowych skutkuje **zwróceniem błędu**.
- **Przyczyna zmiany**: Standard RFC 8259 nie definiuje sposobu obsługi zduplikowanych nazw, w wyniku czego różne implementacje mogą zachowywać się odmiennie. Może to stanowić źródło podatności bezpieczeństwa. Wersja v2 jawnie odrzuca takie przypadki, podnosząc poziom poprawności oraz bezpieczeństwa.
- **Powiązane opcje**: Zachowanie z v1 można odwzorować za pomocą opcji `jsontext.AllowDuplicateNames(true)`.

---

## Różnice implementacyjne i architektoniczne

- **v1**: W znacznym stopniu opiera się na strukturze `decodeState` z pliku `decode.go` oraz na ręcznie zaimplementowanej maszynie stanów (`state machine`) z pliku `scanner.go`. Jest to struktura monolityczna, w której logika parsowania jest silnie sprzężona z analizą semantyczną.
- **v2**: Architektura została poddana większej modularyzacji.
  - **`encoding/json/jsontext`**: Zapewnia niskopoziomowy, wysokowydajny tokenizer (`Decoder`) oraz enkoder (`Encoder`) JSON. Pakiet ten koncentruje się wyłącznie na warstwie składniowej (`syntax`) formatu JSON.
  - **`encoding/json/v2`**: Wykorzystując `jsontext`, obsługuje konwersję semantyczną (`semantic`) pomiędzy typami Go a wartościami JSON.
  - Podział ten umożliwia separację analizy składniowej od analizy semantycznej, co przekłada się na większą przejrzystość kodu oraz wyższą wydajność.

---

## Nowe API oraz funkcje w wersji v2

Wersja v2 oferuje bardzo elastyczne mechanizmy sterowania dzięki systemowi `json.Options`.

- **`json.Options`**: Zbiór opcji modyfikujących zachowanie podczas operacji marshalingu i unmarshalingu.
- **`json.JoinOptions(...)`**: Łączy wiele opcji w jedną całość.
- **`WithMarshalers` / `WithUnmarshalers`**: Zaawansowana funkcja umożliwiająca wstrzyknięcie logiki serializacji i deserializacji dla określonego typu bez konieczności implementowania interfejsów `Marshaler`/`Unmarshaler`. Jest to szczególnie użyteczne w przypadku typów pochodzących z pakietów zewnętrznych.
- **Nowe opcje**: Takie jak `RejectUnknownMembers`, `Deterministic(false)` czy `FormatNilSliceAsNull`, które umożliwiają kontrolowanie aspektów działania niedostępnych w wersji v1.

---

## Podsumowanie

Wersja v2 pakietu `encoding/json` jest nowoczesną implementacją, która w oparciu o doświadczenia płynące z v1 znacząco podnosi **poprawność, wydajność oraz elastyczność**. Mimo że domyślne zachowanie stało się bardziej rygorystyczne, rozbudowany system `Options` zapewnia pełne wsparcie dla wszystkich zachowań z v1, co pozwala na stopniowe wprowadzanie zalet v2 przy jednoczesnym zachowaniu kompatybilności z istniejącym kodem.

- W przypadku **nowych projektów** zaleca się domyślne korzystanie z wersji v2.
- W przypadku **istniejących projektów** można pozostać przy `jsonv1` albo zastosować strategię migracji do `jsonv2`, wykorzystując `DefaultOptionsV1()` do stopniowego wprowadzania bardziej rygorystycznego zachowania wersji v2.
