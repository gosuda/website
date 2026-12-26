---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any n'est pas Any, mais Any est Any
description: Analyse détaillée du type `any` et de la structure interne `EFace` du langage Go, ainsi qu'une présentation des méthodes de traitement dynamique des types à l'aide du package `reflect`, de la type assertion et du type switch.
language: fr
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

Dans le langage Go, le type any est un alias de l'interface magique capable de contenir tout type, `interface{}`. Autrement dit, n'importe quel type peut être affecté à une variable de type any.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

Ainsi, le type any peut contenir des valeurs de types divers, ce qui permet d'écrire du code flexible. Toutefois, certains points requièrent une attention particulière lors de l'utilisation du type any.

### Type Assertion

Pour utiliser la valeur réelle d'une variable de type any, il convient d'employer une assertion de type (type assertion). La type assertion a pour rôle d'indiquer au compilateur que la variable de type any appartient à un type spécifique.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

Dans l'exemple ci-dessus, `a.(string)` affirme que `a` est de type string. Si `a` n'est pas de type string, `ok` prend la valeur false, ce qui permet d'éviter que le programme n'entre en panic.

### Type Switch

Le type switch permet d'exécuter des comportements différents selon le type réel d'une variable de type any. Cela s'avère utile lorsqu'il faut traiter plusieurs types.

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

Dans l'exemple ci-dessus, `a.(type)` inspecte le type réel de `a` et exécute le cas correspondant à ce type.

### Reflection

L'utilisation du package reflect du langage Go permet d'inspecter et de manipuler dynamiquement, au runtime, le type et la valeur d'une variable de type any. Cela est utile lors de la manipulation de structures de données complexes.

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

Dans l'exemple ci-dessus, le package reflect permet de vérifier au runtime le type et la valeur de `a`.

## EFace

Dans le langage Go, les interfaces se divisent en deux formes principales : EFace (Empty Interface) et IFace (Interface with Methods). Parmi elles, EFace correspond au même concept que le type any que nous avons abordé jusqu'à présent.

### Structure

Étant donné que EFace est une structure spéciale n'existant qu'au sein du runtime du langage Go, nous allons créer ici un mimic afin de l'examiner.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // nombre d'octets (en préfixe) dans le type pouvant contenir des pointeurs
	Hash        uint32  // hash du type ; évite le calcul dans les tables de hashage
	TFlag       uint8   // drapeaux d'informations supplémentaires sur le type
	Align_      uint8   // alignement d'une variable de ce type
	FieldAlign_ uint8   // alignement d'un champ de struct de ce type
	Kind_       uint8   // énumération pour C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // forme en chaîne de caractères
	PtrToThis   int32 // type du pointeur vers ce type, peut être zéro
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

EFace possède deux champs :

- `Type` : pointeur contenant les métadonnées relatives au type réel de la valeur.
- `Data` : pointeur contenant la valeur réelle.

Par ailleurs, EFace gère en interne les informations de type au moyen de la structure `runtimeType`. Cette structure regroupe diverses métadonnées telles que la taille du type, son alignement et sa valeur de hash.

À l'intérieur de celle-ci, les éléments auxquels nous devons prêter attention sont les champs `Kind_`, `Hash` et `Equal`. `Kind_` indique la catégorie du type, tandis que `Hash` et `Equal` sont utilisés dans les tables de hashage pour comparer les types et calculer les valeurs de hash.

### Encapsulation

Encapsulons maintenant cette structure EFace afin de pouvoir recourir plus commodément à cette magie noire.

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

La fonction ci-dessus reçoit une variable de type any, en extrait la structure interne EFace, puis récupère les informations de type qu'elle renvoie sous forme de structure `TypeInfo`. Il est désormais possible d'utiliser ce `TypeInfo` pour accéder aisément à la valeur de hash, au genre et à la fonction de comparaison du type.

### Utilisation

L'utilisation est d'une grande simplicité. Il suffit de transmettre une variable de type any à la fonction `GetTypeInfo`.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Comparer les deux valeurs à l'aide de la fonction Equal issue des informations de type
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

Dans l'exemple ci-dessus, un entier et un nombre à virgule flottante sont transmis à la fonction `GetTypeInfo` afin d'afficher leurs informations de type respectives, puis les valeurs sont comparées à l'aide de la fonction `Equal`. Cela permet d'obtenir les informations de type et de comparer les types plus rapidement.

En outre, cette méthode s'applique de manière identique aux structures, aux pointeurs et aux interfaces, et permet également de résoudre le problème fréquent du nil typé (typed nil). En effet, même si `Hash` est renseigné dès lors qu'un type existe, `This` vaut 0 lorsque la valeur est nil.

## Conclusion

EFace joue actuellement un rôle majeur dans la gestion du type any dans le langage Go. Il permet de traiter des valeurs de types variés avec souplesse et rapidité, ainsi que d'obtenir et d'exploiter des informations de type détaillées. Toutefois, s'agissant d'une fonctionnalité dissimulée au sein du runtime, il convient de faire preuve de prudence, car elle peut être affectée par des modifications de la spécification du langage.