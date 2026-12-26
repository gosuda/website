---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Go interface i struct embedding: różnice względem dziedziczenia klas oraz projektowanie kompozycji'
description: Porównanie różnic w zakresie structural typing między dziedziczeniem klas w Java/C++ a Go interface oraz wyjaśnienie wzorca Composition z wykorzystaniem struct embedding i delegowania method na przykładach kodu.
language: pl
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Przegląd

Go interface ułatwia posiadanie funkcji o identycznych argumentach i wartościach zwracanych w wielu strukturach (struct), jednak różni się to od podejścia znanego ze słowa kluczowego extends w języku Java, które pozwala odpowiednio rozszerzać i nadpisywać (override) samo wewnętrzne działanie funkcji. Dopiero właściwe zrozumienie kompozycyjnego ponownego wykorzystania kodu w Go pozwala uniknąć mylenia go z dziedziczeniem, niemniej osiągnięcie pełnego zrozumienia teoretycznego od samego początku jest trudne. Przyjrzyjmy się temu zagadnieniu na przykładzie scenariuszy sprzyjających popełnianiu błędów.

## Często popełniane błędy

Osoby początkujące mogą popełnić następujący błąd.

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type Apple struct {
	Label string
	Name  string
	Brix  float64
}

type Watermelon struct {
	Label string
	Name  string
	Brix  float64
}

func (a *Apple) PrintAll() {
	fmt.Printf("Fruit: %s, Label: %s, Brix: %v\n", a.Name, a.Label, a.Brix)
}

const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Brix 	= 14.5;
	a.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Brix = 10;
	w.Name = "watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
}

func main() {
	fmt.Println("Inheritance test #1")
	apple := new(Apple)
	watermelon := apple
	apple.SetLabel("Apple_1")
	fmt.Println("Apple, before copied to Watermelon")
	apple.PrintAll()
	watermelon.SetLabel("WaterMelon_2")
	fmt.Println("Apple, after copied to Watermelon")
	apple.PrintAll()
	fmt.Println("Watermelon, which inherited Apple's Method")
	watermelon.PrintAll()
}
```

Taki kod wydaje się poprawny, jeśli błędnie założyć, że Go podąża za tradycyjnym modelem dziedziczenia. Jednak wynik jego wykonania jest następujący.

```
Inheritance test #1
Succeed: Label was  Apple_1
Apple, before copied to Watermelon
Fruit: apple, Label: Apple_1, Brix: 14.5
Failed: Label was  WaterMelon_2
Apple, after copied to Watermelon
Fruit: apple, Label: EMPTY LABEL, Brix: 14.5
Watermelon, which inherited Apple's Method
Fruit: apple, Label: EMPTY LABEL, Brix: 14.5
```

W tym miejscu zachowanie języka Go staje się całkowicie jasne.

```go
watermelon := apple
```

Ten kod w żadnym stopniu nie konwertuje Apple w klasę Watermelon.
Zmienna watermelon jest jedynie wskaźnikiem (pointer) wskazującym na apple.

Warto w tym miejscu ponownie podkreślić: **Go nie podąża za tradycyjną koncepcją dziedziczenia.**

Pisanie kodu przy takim błędnym założeniu prowadzi do poważnych błędów, takich jak tworzenie bezużytecznych wskaźników (pointer) czy niezamierzone kopiowanie funkcji przeznaczonych dla innych struktur (struct).

Jak zatem powinien wyglądać wzorcowy kod?

## Odpowiedni przykład w języku Go

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type BaseFruit struct {
	Name  string
	Brix  float64
}

type Apple struct {
	Label string
	Fruit BaseFruit
}

type Watermelon struct {
	Label string
	Fruit BaseFruit

}

func (b *BaseFruit) PrintAll() {
	fmt.Printf("Fruit: %s, Brix: %v\n", b.Name, b.Brix)
}


const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Fruit.Brix 	= 14.5;
	a.Fruit.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Fruit.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", a.Fruit.Name, a.Label);
	a.Fruit.PrintAll()
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Fruit.Brix = 10;
	w.Fruit.Name = "Watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Fruit.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", w.Fruit.Name, w.Label);
	w.Fruit.PrintAll()
}

func main() {
	apple := new(Apple)
	watermelon := new(Watermelon)
	apple.SetLabel("Apple_1")
	watermelon.SetLabel("WaterMelon_2")
}
```

Mimo to w języku Go możliwe jest uzyskanie efektu wyglądającego **jak** dziedziczenie.
Przykładem tego jest anonymous embedding. Jest ono możliwe poprzez zadeklarowanie wewnętrznej struktury (struct) jako struktury nienazwanej.
W takim przypadku **do pól struktury podrzędnej można uzyskiwać dostęp bezpośrednio, bez ich jawnego wskazywania**.
Wykorzystanie takiego wzorca **promocji** (promotion) pól struktury podrzędnej do struktury nadrzędnej pozwala w niektórych przypadkach poprawić czytelność kodu. Zaleca się jednak rezygnację z jego stosowania w sytuacjach, gdy struktura podrzędna musi być przedstawiona jawnie.

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type BaseFruit struct {
	Name  string
	Brix  float64
}

type Apple struct {
	Label string
	BaseFruit
}

type Watermelon struct {
	Label string
	BaseFruit

}

func (b *BaseFruit) PrintAll() {
	fmt.Printf("Fruit: %s, Brix: %v\n", b.Name, b.Brix)
}


const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Brix 	= 14.5;
	a.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", a.Name, a.Label);
	a.PrintAll()
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Brix = 10;
	w.Name = "Watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", w.Name, w.Label);
	w.PrintAll()
}

func main() {
	apple := new(Apple)
	watermelon := new(Watermelon)
	apple.SetLabel("Apple_1")
	watermelon.SetLabel("WaterMelon_2")
}
```

W tym przykładzie występuje następująca różnica.

```go
w.PrintAll() // Wywołanie przez automatyczną promocję (promotion) za pośrednictwem nienazwanej struktury (struct), a nie w.Friut.PrintAll()
```

Kluczowe założenia wspólne dla obu przykładów są następujące.

- Funkcja main powinna pozostać zwięzła, a funkcje powinny być podzielone według realizowanej funkcjonalności
- Różnym strukturom (struct) powinny odpowiadać różne obiekty
- Gdy wymagane jest współdzielenie, należy stosować wewnętrzną strukturę (struct)

Jakie korzyści przynosi taka filozofia programowania?

## Korzyści

- Wyraźne rozróżnienie między method wymagającymi współdzielenia a tymi, które go nie wymagają
- Oddzielenie odpowiedzialności pomiędzy poszczególne struktury (struct) i method
- Kod podzielony strukturalnie zgodnie ze specyfikacją wymaganej funkcjonalności

Początkowo język Go może wydawać się nieznajomy ze względu na odmienność względem tradycyjnego OOP, jednak po jego opanowaniu umożliwia on jawne i precyzyjne programowanie.

## Podsumowanie

- Należy izolować zakres odpowiedzialności
- Należy dokonywać szczegółowego podziału w jednostkach struktur (struct)
- Method nie należy interpretować na wzór klas abstrakcyjnych z języka Java
- Należy stosować programowanie jawne i konkretne
  Język Go powinien być traktowany w sposób prostszy, bardziej przejrzysty i indywidualny niż tradycyjny model OOP. Zamiast programować w sposób rozszerzalny, należy tworzyć kod etapowo i dzielić go strukturalnie.
