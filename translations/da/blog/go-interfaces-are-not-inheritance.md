---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Go-interfaces og struct-embedding: Forskelle fra klasse-inheritance og design med composition'
description: Sammenligner forskellene i structural typing mellem klasse-inheritance i Java/C++ og Go-interfaces, og forklarer composition-mønsteret ved hjælp af struct-embedding og method-delegering med kodeeksempler.
language: da
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Oversigt

Go-interfaces gør det nemt for flere structs at have funktioner med identiske argumenter og returværdier, men dette adskiller sig fra måden, hvorpå nøgleordet `extends` i Java hensigtsmæssigt udvider og overrider den interne funktions adfærd. Man må forstå Go's composition-baserede kodegenbrug ordentligt for ikke at forveksle det med inheritance, men det er vanskeligt at opnå en fuldstændig teoretisk forståelse fra begyndelsen. Lad os undersøge dette sammen med et scenarie, hvor det er let at begå fejl.

## Hyppige fejl

Begyndere kan begå følgende fejl.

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

Sådan kode ser problemfri ud, hvis man fejlagtigt tror, at Go følger traditionel inheritance. Dens output er imidlertid følgende.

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

Her bliver Go's adfærd blot tydelig.

```go
watermelon := apple
```

Denne kode konverterer på ingen måde `Apple` direkte til en `Watermelon`-klasse.
`watermelon` er blot en pointer til `apple`.

Det skal her igen understreges: **Go følger ikke det traditionelle inheritance-begreb.**

Hvis man skriver kode ud fra denne misforståelse, opstår der kritiske fejl såsom meningsløs pointer-oprettelse og utilsigtet kopiering af funktioner til andre structs.

Hvordan ser eksemplarisk kode så ud?

## Hensigtsmæssigt eksempel i sproget Go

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

Det er dog også i Go muligt at få det til at se ud **som** inheritance.
Dette er et eksempel på anonym embedding. Dette muliggøres ved at erklære den interne struct som en unavngiven struct.
I et sådant tilfælde er det muligt at tilgå **underliggende structs felter uden eksplicit angivelse**.
Ved at anvende dette mønster, hvor den underliggende structs felter **promoveres** til den overordnede struct, kan læsbarheden i visse tilfælde forbedres. Det anbefales imidlertid ikke at anvende dette i tilfælde, hvor den underliggende struct bør vises eksplicit.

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

I dette eksempel er der følgende forskel.

```go
w.PrintAll() // Automatisk promoveret kald gennem en unavngiven struct, i stedet for w.Friut.PrintAll()
```

De væsentlige punkter i begge eksempler er følgende.

- Hold `main` enkel, og opdel funktioner efter funktionalitet
- Brug forskellige objekter til forskellige structs
- Brug en intern struct, når deling er påkrævet

Hvilke fordele har en sådan programmeringsfilosofi?

## Fordele

- Klar adskillelse mellem methods, der kræver deling, og dem, der ikke gør
- Adskillelse af ansvar på tværs af individuelle structs og methods
- Kode, der er strukturelt opdelt i henhold til de påkrævede funktionsspecifikationer

I begyndelsen kan sproget Go virke uvant, fordi det adskiller sig fra traditionel OOP, men når man først er fortrolig med det, bliver eksplicit programmering mulig.

## Sammenfatning

- Lad os isolere ansvarsområder
- Lad os opdele finkornet på struct-niveau
- Methods bør ikke forstås som abstrakte klasser i Java
- Lad os praktisere eksplicit og konkret programmering
  Sproget Go bør håndteres mere enkelt, klart og individuelt end den traditionelle OOP-model. Lad os skrive koden trinvist og strukturelt adskilt frem for på en udvidelsesorienteret måde.