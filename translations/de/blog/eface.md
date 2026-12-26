---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any ist nicht Any, aber Any ist Any
description: Eine detaillierte Analyse des Typs `any` und der internen `EFace`-Struktur in Go sowie eine Erläuterung der dynamischen Typverarbeitung mithilfe des Pakets `reflect` und von Type Assertions bzw. Type Switches.
language: de
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

In der Programmiersprache Go ist der Typ any ein Alias für das universelle Interface `interface{}`, das Werte sämtlicher Typen aufnehmen kann. Folglich kann jeder beliebige Typ einer Variable des Typs any zugewiesen werden.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

Auf diese Weise vermag der Typ any Werte unterschiedlichster Typen zu speichern und ermöglicht somit das Verfassen flexiblen Codes. Bei der Verwendung des Typs any sind jedoch einige wesentliche Aspekte zu beachten.

### Type Assertion

Um auf den tatsächlichen Wert einer Variable des Typs any zuzugreifen, ist die Verwendung einer Type Assertion erforderlich. Eine Type Assertion teilt dem Compiler mit, dass eine Variable des Typs any einem spezifischen Typ entspricht.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

Im obigen Beispiel stellt `a.(string)` die Annahme auf, dass `a` vom Typ string ist. Sollte `a` nicht vom Typ string sein, nimmt `ok` den Wert false an, wodurch ein Panic des Programms verhindert werden kann.

### Type Switch

Ein Type Switch ermöglicht es, in Abhängigkeit vom tatsächlichen Typ einer Variable des Typs any unterschiedliche Operationen auszuführen. Dies erweist sich insbesondere dann als nützlich, wenn mehrere Typen verarbeitet werden müssen.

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

Im obigen Beispiel überprüft `a.(type)` den tatsächlichen Typ von `a` und führt den dem entsprechenden Typ zugeordneten Fall aus.

### Reflection

Mithilfe des Pakets reflect in Go lassen sich Typ und Wert einer Variable des Typs any zur Runtime dynamisch untersuchen und manipulieren. Dies ist beim Umgang mit komplexen Datenstrukturen von großem Nutzen.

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

Im obigen Beispiel können Typ und Wert von `a` mithilfe des Pakets reflect zur Runtime ermittelt werden.

## EFace

In der Programmiersprache Go gliedern sich Interfaces in zwei Hauptformen: EFace (Empty Interface) und IFace (Interface with Methods). Dabei entspricht EFace demselben Konzept wie dem bisher behandelten Typ any.

### Struktur

Da EFace eine spezielle Struktur darstellt, die ausschließlich innerhalb der Runtime von Go existiert, wird sie an dieser Stelle mithilfe eines Mimics nachgebildet und betrachtet.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // Anzahl der (Präfix-)Bytes im Typ, die Pointer enthalten können
	Hash        uint32  // Hash des Typs; vermeidet erneute Berechnung in Hash-Tabellen
	TFlag       uint8   // Zusätzliche Typinformations-Flags
	Align_      uint8   // Ausrichtung einer Variable mit diesem Typ
	FieldAlign_ uint8   // Ausrichtung eines Struct-Feldes mit diesem Typ
	Kind_       uint8   // Enumeration für C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // Zeichenkettenform
	PtrToThis   int32 // Typ für einen Pointer auf diesen Typ, kann Null sein
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

EFace verfügt über zwei Felder:

- `Type`: Ein Pointer, der Metadaten über den tatsächlichen Typ des Wertes enthält.
- `Data`: Ein Pointer, der den tatsächlichen Wert speichert.

Darüber hinaus verwaltet EFace die Typinformationen intern über die Struktur `runtimeType`. Diese Struktur umfasst diverse Metadaten wie Größe, Alignment und Hash-Wert des Typs.

Innerhalb dieser Struktur gilt das besondere Augenmerk den Feldern `Kind_`, `Hash` und `Equal`. `Kind_` bezeichnet die Art des Typs, während `Hash` und `Equal` in Hash-Tabellen zum Vergleich von Typen und zur Berechnung von Hash-Werten herangezogen werden.

### Kapselung

Nun soll diese EFace-Struktur gekapselt werden, um den Rückgriff auf derartige Low-Level-Techniken komfortabler zu gestalten.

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

Die obige Funktion nimmt eine Variable des Typs any entgegen, extrahiert die zugrunde liegende EFace-Struktur, entnimmt ihr die Typinformationen und gibt diese in Form einer `TypeInfo`-Struktur zurück. Mithilfe dieses `TypeInfo`-Typs lässt sich nun bequem auf den Hash-Wert, die Typart, die Vergleichsfunktion und weitere Eigenschaften des Typs zugreifen.

### Anwendung

Die Anwendung gestaltet sich äußerst unkompliziert. Es genügt, eine Variable des Typs any an die Funktion `GetTypeInfo` zu übergeben.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Die beiden Werte mithilfe der Equal-Funktion aus den Typinformationen vergleichen
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

Im obigen Beispiel werden ein Ganzzahlwert und ein Gleitkommawert an die Funktion `GetTypeInfo` übergeben, um die jeweiligen Typinformationen auszugeben und die Werte mithilfe der Funktion `Equal` zu vergleichen. Dadurch lassen sich Typinformationen schneller ermitteln und Typen effizienter vergleichen.

Zudem ist dieses Verfahren in gleicher Weise auf Structs, Pointer, Interfaces und andere Typen anwendbar und vermag auch das häufig auftretende Problem des typed nil zu beheben. Denn sofern ein Typ vorhanden ist, ist `Hash` zwar belegt, doch `This` besitzt den Wert 0, falls der Wert nil ist.

## Fazit

EFace spielt in der gegenwärtigen Version von Go eine wesentliche Rolle beim Umgang mit dem Typ any. Es ermöglicht eine flexible und schnelle Verarbeitung von Werten verschiedenster Typen sowie die detaillierte Gewinnung und Nutzung von Typinformationen. Da es sich hierbei jedoch um eine innerhalb der Runtime verborgene Funktionalität handelt, die Änderungen der Sprachspezifikation unterliegen kann, ist bei ihrem Einsatz entsprechende Vorsicht geboten.
