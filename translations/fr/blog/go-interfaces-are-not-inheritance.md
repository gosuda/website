---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Interfaces et struct embedding en Go : différences avec l''héritage de classes et conception par composition'
description: Comparez les différences de structural typing entre l'héritage de classes en Java/C++ et les interfaces en Go, et illustrez par des exemples de code le pattern de Composition utilisant le struct embedding et la délégation de méthodes.
language: fr
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Aperçu

Les interfaces Go permettent à plusieurs structs de disposer aisément de fonctions présentant les mêmes paramètres et valeurs de retour ; toutefois, ce mécanisme diffère du mot-clé `extends` de Java, qui permet d'étendre et de surcharger (`override`) de manière appropriée le comportement interne de ces fonctions. Bien qu'une compréhension rigoureuse de la réutilisation compositionnelle du code en Go soit indispensable pour éviter toute confusion avec l'héritage, il demeure difficile d'en acquérir une maîtrise théorique parfaite dès le début. Examinons ce sujet à travers des scénarios propices aux erreurs.

## Erreurs fréquentes

Les débutants peuvent être amenés à commettre l'erreur suivante.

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

Un tel code peut sembler exempt de problèmes si l'on suppose à tort que Go suit le modèle de l'héritage traditionnel. Toutefois, le résultat de son exécution est le suivant.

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

À ce stade, le comportement de Go devient parfaitement explicite.

```go
watermelon := apple
```

Cette instruction ne convertit nullement `Apple` en une classe `Watermelon`.
`watermelon` n'est rien d'autre qu'un pointer vers `apple`.

Il convient ici de le souligner de nouveau : **Go ne suit pas le concept traditionnel d'héritage.**

Rédiger du code en s'appuyant sur cette conception erronée entraîne des erreurs critiques, telles que la création superflue de pointers ou la copie inattendue de fonctions destinées à d'autres structs.

À quoi ressemblerait dès lors un code exemplaire ?

## Exemple approprié en langage Go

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

Cependant, il est également possible, en Go, de donner l'**apparence** de l'héritage.
Tel est le cas de l'anonymous embedding. Cela s'obtient en déclarant la struct interne sans nom de champ.
Dans une telle configuration, il est possible d'accéder directement **aux champs de la struct interne sans mention explicite**.
Le recours à ce pattern consistant à **promouvoir** les champs de la struct interne vers la struct externe peut, selon les cas, améliorer la lisibilité. Toutefois, il est recommandé de ne pas y recourir lorsqu'il est nécessaire de faire apparaître explicitement la struct interne.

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

Dans cet exemple, la différence réside dans la ligne suivante.

```go
w.PrintAll() // Appel par promotion automatique via une struct anonyme, et non w.Friut.PrintAll()
```

Dans les deux exemples, les principes essentiels sont les suivants.

- Maintenir `main` concis et organiser les fonctions par fonctionnalité
- Utiliser des objets distincts pour des structs différentes
- Recourir à une struct interne lorsqu'un partage est nécessaire

Quels avantages présente une telle philosophie de programmation ?

## Avantages

- Distinction claire entre les méthodes nécessitant un partage et celles qui n'en nécessitent pas
- Séparation des responsabilités entre chaque struct et chaque méthode
- Code structurellement segmenté conformément aux spécifications fonctionnelles requises

Au premier abord, le langage Go peut paraître peu familier en raison de ses différences avec l'OOP traditionnelle ; néanmoins, une fois maîtrisé, il permet une programmation explicite.

## Résumé

- Isoler les responsabilités
- Diviser de manière granulaire à l'échelle de chaque struct
- Ne pas concevoir les méthodes à la manière des abstract classes de Java
- Pratiquer une programmation explicite et concrète
  Le langage Go doit être abordé de manière plus simple, claire et individualisée que le modèle de l'OOP traditionnelle. Plutôt que de programmer par extension, il convient d'écrire un code séparé de façon progressive et structurelle.