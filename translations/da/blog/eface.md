---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any er ikke Any, men Any er Any
description: En detaljeret analyse af `any`-typen i Go og den interne `EFace`-struktur samt en forklaring af dynamisk typehåndtering ved hjælp af `reflect`-pakken og type assertion/type switch.
language: da
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

I sproget Go er typen any et alias for den magiske interface, `interface{}`, som kan indeholde enhver type. Det betyder, at enhver type kan tildeles en variabel af typen any.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

På denne måde kan typen any indeholde værdier af forskellige typer, hvilket muliggør skrivning af fleksibel kode. Der er dog flere forhold, som man bør være opmærksom på, når man anvender typen any.

### Type Assertion

For at anvende den faktiske værdi i en variabel af typen any skal man benytte en type assertion. En type assertion tjener til at informere compileren om, at variablen af typen any har en bestemt type.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

I ovenstående eksempel erklærer `a.(string)`, at `a` er af typen string. Hvis `a` ikke er af typen string, bliver `ok` false, hvorved man kan forhindre programmet i at gå i panic.

### Type Switch

En type switch gør det muligt at udføre forskellige handlinger afhængigt af den faktiske type af en variabel af typen any. Dette er nyttigt, når flere typer skal håndteres.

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

I ovenstående eksempel inspicerer `a.(type)` den faktiske type af `a` og udfører den case, der svarer til den pågældende type.

### Reflection

Ved hjælp af reflect-pakken i Go kan man dynamisk inspicere og manipulere typen og værdien af en variabel af typen any på runtime. Dette er nyttigt ved håndtering af komplekse datastrukturer.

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

I ovenstående eksempel kan man anvende reflect-pakken til at verificere typen og værdien af `a` på runtime.

## EFace

I Go opdeles interfaces i to hovedformer: EFace (Empty Interface) og IFace (Interface with Methods). Blandt disse er EFace det samme koncept som den any-type, vi hidtil har behandlet.

### Struktur

Da EFace er en særlig struct, der udelukkende eksisterer inden for Go-runtimen, vil vi her oprette en mimic for at behandle den.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // antal (præfiks-)bytes i typen, der kan indeholde pointere
	Hash        uint32  // hash af typen; undgår genberegning i hash tables
	TFlag       uint8   // ekstra typeinformationsflag
	Align_      uint8   // alignment for en variabel med denne type
	FieldAlign_ uint8   // alignment for et struct-felt med denne type
	Kind_       uint8   // enumeration til C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // string-form
	PtrToThis   int32 // type for pointer til denne type, kan være nul
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

EFace har to felter:

- `Type`: En pointer, der indeholder metadata om værdiens faktiske type.
- `Data`: En pointer, der indeholder den faktiske værdi.

Desuden administrerer EFace internt typeinformation via structen `runtimeType`. Denne struct indeholder forskellig metadata såsom typens størrelse, alignment og hash-værdi.

De felter, som vi bør lægge særlig mærke til heri, er `Kind_`, `Hash` og `Equal`. `Kind_` angiver typens kategori, mens `Hash` og `Equal` anvendes til at sammenligne typer og beregne hash-værdier i hash tables.

### Indpakning

Lad os nu indpakke denne EFace, så vi mere bekvemt kan anvende denne form for sort magi.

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

Ovenstående funktion modtager en variabel af typen any, udtrækker den interne EFace-struct, udtager typeinformationen derfra og returnerer den som en `TypeInfo`-struct. Ved hjælp af denne `TypeInfo` kan man nu let tilgå typens hash-værdi, kind og sammenligningsfunktion.

### Anvendelse

Anvendelsen er særdeles enkel. Man videregiver blot en variabel af typen any til funktionen `GetTypeInfo`.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Sammenlign de to værdier ved hjælp af Equal-funktionen fra typeinformationen
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

I ovenstående eksempel videregives en heltalsværdi og en floating-point-værdi til funktionen `GetTypeInfo`, deres respektive typeinformation udskrives, og værdierne sammenlignes ved hjælp af funktionen `Equal`. Derigennem kan man hurtigere indhente typeinformation og sammenligne typer.

Derudover kan denne fremgangsmåde anvendes på tilsvarende vis for structs, pointere, interfaces og lignende, og den kan desuden løse problemet med typed nil, som ikke sjældent opstår. Dette skyldes, at `Hash` vil være tildelt, hvis der findes en type, mens `This` vil være 0, hvis værdien er nil.

## Konklusion

EFace spiller en væsentlig rolle i håndteringen af typen any i det nuværende Go-sprog. Gennem denne mekanisme kan værdier af forskellige typer behandles fleksibelt og hurtigt, og detaljeret typeinformation kan indhentes og udnyttes. Man bør dog udvise forsigtighed, da dette er en skjult funktionalitet i runtimen, som kan blive påvirket af ændringer i sprogspecifikationen.
