---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any nie jest Any, lecz Any jest Any
description: Szczegółowa analiza typu `any` i wewnętrznej struktury `EFace` w języku Go oraz omówienie dynamicznej obsługi typów za pomocą pakietu `reflect`, type assertion i type switch.
language: pl
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

W języku Go typ any jest aliasem dla magicznego interfejsu zdolnego przechowywać dowolny typ, czyli `interface{}`. Oznacza to, że do zmiennej typu any można przypisać wartość dowolnego typu.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

W ten sposób typ any może przechowywać wartości różnych typów, co umożliwia pisanie elastycznego kodu. Niemniej jednak podczas korzystania z typu any należy zwrócić uwagę na kilka istotnych kwestii.

### Type Assertion

Aby użyć rzeczywistej wartości przechowywanej w zmiennej typu any, należy zastosować asercję typu (type assertion). Mechanizm type assertion informuje kompilator, że zmienna typu any przechowuje wartość określonego typu.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

W powyższym przykładzie wyrażenie `a.(string)` potwierdza, że `a` jest typu string. Jeśli `a` nie jest typu string, zmienna `ok` przyjmuje wartość false, co pozwala zapobiec wystąpieniu błędu panic w programie.

### Type Switch

Instrukcja type switch umożliwia wykonywanie różnych operacji w zależności od rzeczywistego typu zmiennej typu any. Jest to szczególnie użyteczne w sytuacjach wymagających obsługi wielu typów.

```go
var a any = 42
switch v := a.(type) {
case int:
    fmt.Println("Integer:", v)
case string:
    fmt.Println("String:", v)
case bool:
    fmt.Println("Boolean:", v)
default:
    fmt.Println("Unknown type")
}
```

W powyższym przykładzie konstrukcja `a.(type)` sprawdza rzeczywisty typ zmiennej `a` i wykonuje gałąź odpowiadającą temu typowi.

### Reflection

Pakiet reflect w języku Go umożliwia dynamiczne sprawdzanie oraz modyfikowanie typu i wartości zmiennej typu any w czasie wykonywania (runtime). Jest to przydatne podczas pracy ze złożonymi strukturami danych.

```go
import (
    "fmt"
    "reflect"
)

var a any = 3.14
v := reflect.ValueOf(a)
fmt.Println("Type:", v.Type())
fmt.Println("Value:", v.Float())
```

W powyższym przykładzie pakiet reflect pozwala zweryfikować typ i wartość zmiennej `a` w czasie wykonywania.

## EFace

W języku Go interfejsy dzielą się na dwie główne formy: EFace (Empty Interface) oraz IFace (Interface with Methods). Spośród nich struktura EFace odpowiada pojęciu typu any omawianemu dotychczas.

### Struktura

Ponieważ EFace jest specjalną strukturą istniejącą wyłącznie wewnątrz środowiska runtime języka Go, na potrzeby niniejszego opracowania utworzymy jej imitację (mimic).

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // liczba (prefiksowych) bajtów w typie, które mogą zawierać wskaźniki
	Hash        uint32  // hash typu; pozwala uniknąć obliczeń w tablicach haszujących
	TFlag       uint8   // dodatkowe flagi informacji o typie
	Align_      uint8   // wyrównanie (alignment) zmiennej tego typu
	FieldAlign_ uint8   // wyrównanie (alignment) pola struktury tego typu
	Kind_       uint8   // wyliczenie dla języka C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // postać tekstowa
	PtrToThis   int32 // typ wskaźnika do tego typu, może mieć wartość zero
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

Struktura EFace składa się z dwóch pól:

- `Type`: wskaźnik zawierający metadane dotyczące rzeczywistego typu wartości.
- `Data`: wskaźnik przechowujący rzeczywistą wartość.

Ponadto struktura EFace zarządza wewnętrznie informacjami o typie za pośrednictwem struktury `runtimeType`. Struktura ta zawiera różnorodne metadane, takie jak rozmiar typu, alignment czy wartość hash.

Szczególną uwagę należy zwrócić na pola `Kind_`, `Hash` oraz `Equal`. Pole `Kind_` określa rodzaj typu, natomiast `Hash` i `Equal` służą do porównywania typów oraz obliczania wartości hash w tablicach hash table.

### Opakowanie

Opakujmy teraz strukturę EFace, aby umożliwić wygodniejsze stosowanie tego rodzaju zaawansowanych technik niskopoziomowych.

```go
type TypeInfo struct {
	Hash  uint32
	TFlag uint8
	Kind  uint8
	Equal func(unsafe.Pointer, unsafe.Pointer) bool
	This  unsafe.Pointer
}

func GetTypeInfo(v any) TypeInfo {
	eface := *(*eFaceMimic)(unsafe.Pointer(&v))
	return TypeInfo{
		Hash:  eface.Type.Hash,
		TFlag: eface.Type.TFlag,
		Kind:  eface.Type.Kind_,
		Equal: eface.Type.Equal,
		This:  eface.Data,
	}
}
```

Powyższa funkcja przyjmuje zmienną typu any, wyodrębnia wewnętrzną strukturę EFace, a następnie pobiera z niej informacje o typie i zwraca je w postaci struktury `TypeInfo`. Dzięki wykorzystaniu `TypeInfo` można w prosty sposób uzyskać dostęp do wartości hash typu, jego rodzaju oraz funkcji porównującej.

### Zastosowanie

Zastosowanie tego rozwiązania jest niezwykle proste. Wystarczy przekazać zmienną typu any do funkcji `GetTypeInfo`.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Porównanie dwóch wartości za pomocą funkcji Equal z informacji o typie
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

W powyższym przykładzie wartości całkowite i zmiennoprzecinkowe są przekazywane do funkcji `GetTypeInfo` w celu wypisania informacji o poszczególnych typach, a następnie porównywane za pomocą funkcji `Equal`. Pozwala to na szybsze pozyskiwanie informacji o typach oraz ich porównywanie.

Podejście to można w identyczny sposób zastosować również do struktur, wskaźników oraz interfejsów, co pozwala także rozwiązać często występujący problem typu typed nil. Dzieje się tak, ponieważ pole `Hash` jest przypisywane zawsze, gdy istnieje typ, natomiast pole `This` przyjmuje wartość 0, gdy wartość wynosi nil.

## Podsumowanie

Struktura EFace odgrywa obecnie istotną rolę w obsłudze typu any w języku Go. Umożliwia ona elastyczne i szybkie przetwarzanie wartości różnych typów, a także szczegółowe pozyskiwanie i wykorzystywanie informacji o typach. Należy jednak zachować ostrożność, ponieważ jest to mechanizm ukryty wewnątrz środowiska runtime i może ulec zmianie wraz z modyfikacjami specyfikacji języka.