---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Go-Interfaces und Struct Embedding: Unterschiede zur Klassenvererbung und Composition-Design'
description: Vergleicht die Unterschiede zwischen der Klassenvererbung in Java/C++ und dem Structural Typing von Go-Interfaces und erläutert das Composition-Pattern mittels Struct Embedding und Method Delegation anhand von Codebeispielen.
language: de
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Überblick

Go-Interfaces ermöglichen es auf einfache Weise, dass mehrere Structs über Funktionen mit identischen Parametern und Rückgabewerten verfügen; sie unterscheiden sich jedoch von der Vorgehensweise des extends-Schlüsselworts in Java, bei dem das Verhalten der internen Funktionen angemessen erweitert und überschrieben wird. Nur durch ein fundiertes Verständnis der kompositionellen Codewiederverwendung in Go lässt sich eine Verwechslung mit Vererbung vermeiden, doch ein theoretisch vollkommenes Verständnis ist zu Beginn schwierig zu erlangen. Dies soll anhand eines fehleranfälligen Szenarios untersucht werden.

## Häufige Fehler

Anfänger können leicht den folgenden Fehler begehen.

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

Ein solcher Code erscheint unproblematisch, sofern man irrtümlicherweise annimmt, dass Go der traditionellen Vererbung folgt. Das Ausgabeergebnis dieses Codes lautet jedoch wie folgt.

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

An dieser Stelle wird das Verhalten von Go jedoch eindeutig.

```go
watermelon := apple
```

Dieser Code konvertiert Apple keineswegs direkt in die Klasse Watermelon.
Vielmehr ist watermelon lediglich ein Pointer auf apple.

Es sei hier noch einmal betont: **Go folgt nicht dem traditionellen Vererbungskonzept.**

Wird Code unter diesem Missverständnis verfasst, entstehen schwerwiegende Fehler wie die sinnlose Erstellung von Pointern oder das unerwartete Kopieren von Funktionen für andere Structs.

Wie sollte also ein vorbildlicher Code aussehen?

## Angemessenes Beispiel in der Programmiersprache Go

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

Es ist jedoch auch in Go möglich, etwas **wie** Vererbung aussehen zu lassen.
Ein Beispiel hierfür ist das anonyme Embedding. Dies lässt sich erreichen, indem das innere Struct als unbenanntes Struct deklariert wird.
In einem solchen Fall können **die Felder des untergeordneten Structs ohne explizite Angabe** direkt angesprochen werden.
Durch die Nutzung dieses Patterns, bei dem die Felder des untergeordneten Structs auf das übergeordnete Struct **promoted** werden, lässt sich die Lesbarkeit unter Umständen verbessern. Sofern das untergeordnete Struct jedoch explizit sichtbar gemacht werden soll, wird von dessen Verwendung abgeraten.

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

In diesem Beispiel besteht folgender Unterschied.

```go
w.PrintAll() // Automatischer Promotion-Aufruf über ein unbenanntes Struct anstelle von w.Friut.PrintAll()
```

In beiden Beispielen sind die folgenden Punkte von zentraler Bedeutung.

- main schlank halten, Funktionen nach Aufgabenbereichen gliedern
- Für unterschiedliche Structs unterschiedliche Objekte verwenden
- Wenn eine gemeinsame Nutzung erforderlich ist, innere Structs einsetzen

Welche Vorteile bietet eine derartige Programmierphilosophie?

## Vorteile

- Klare Unterscheidung zwischen Methods, die gemeinsam genutzt werden müssen, und solchen, bei denen dies nicht der Fall ist
- Trennung der Verantwortlichkeiten nach einzelnen Structs und Methods
- Strukturell nach den erforderlichen Funktionsspezifikationen getrennter Code

Anfangs mag die Programmiersprache Go ungewohnt erscheinen, da sie sich von der traditionellen OOP unterscheidet; sobald man jedoch damit vertraut ist, ermöglicht sie eine explizite Programmierung.

## Zusammenfassung

- Verantwortlichkeiten isolieren
- Granular auf Ebene von Structs aufteilen
- Methods nicht wie abstrakte Klassen in Java verstehen
- Explizit und konkret programmieren
  Die Programmiersprache Go sollte einfacher, klarer und individueller behandelt werden als traditionelle OOP-Modelle. Anstatt erweiterungsorientiert zu programmieren, sollte der Code schrittweise und strukturell getrennt verfasst werden.
