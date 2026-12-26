---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any no es Any, pero Any es Any
description: Se analiza en detalle el tipo `any` de Go y la estructura interna `EFace`, y se explica el manejo dinámico de tipos mediante el paquete `reflect`, `type assertion` y `type switch`.
language: es
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

En el lenguaje Go, el tipo any es un alias de `interface{}`, una interfaz versátil capaz de almacenar cualquier tipo. Es decir, cualquier tipo puede asignarse a una variable de tipo any.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

De este modo, el tipo any permite almacenar valores de diversos tipos y facilita la redacción de código flexible. No obstante, al emplear el tipo any conviene observar ciertas precauciones.

### Type Assertion

Para utilizar el valor real contenido en una variable de tipo any, es necesario emplear una aserción de tipo (type assertion). La aserción de tipo cumple la función de indicar al compilador que una variable de tipo any corresponde a un tipo específico.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

En el ejemplo anterior, `a.(string)` asevera que `a` es de tipo string. Si `a` no fuese de tipo string, `ok` adquiriría el valor false, lo que permite evitar que el programa entre en panic.

### Type Switch

El conmutador de tipos (type switch) permite ejecutar distintas acciones en función del tipo real de una variable de tipo any. Esto resulta útil cuando es preciso procesar múltiples tipos.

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

En el ejemplo anterior, `a.(type)` inspecciona el tipo real de `a` y ejecuta la rama correspondiente a dicho tipo.

### Reflection

Mediante el paquete reflect del lenguaje Go, es posible inspeccionar y manipular dinámicamente, en tiempo de ejecución, el tipo y el valor de una variable de tipo any. Esto resulta de gran utilidad al tratar con estructuras de datos complejas.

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

En el ejemplo anterior, el paquete reflect permite verificar el tipo y el valor de `a` en tiempo de ejecución.

## EFace

En el lenguaje Go, las interfaces se dividen en dos formas principales: EFace (Empty Interface) e IFace (Interface with Methods). De entre ambas, EFace equivale conceptualmente al tipo any abordado hasta ahora.

### Estructura

Dado que EFace es una estructura especial que existe únicamente dentro del runtime del lenguaje Go, en esta sección se definirá un mimic para su estudio.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // número de bytes (de prefijo) en el tipo que pueden contener punteros
	Hash        uint32  // hash del tipo; evita el cálculo en tablas hash
	TFlag       uint8   // flags de información adicional del tipo
	Align_      uint8   // alineación de una variable con este tipo
	FieldAlign_ uint8   // alineación de un campo de struct con este tipo
	Kind_       uint8   // enumeración para C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // forma de cadena
	PtrToThis   int32 // tipo para el puntero a este tipo, puede ser cero
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

EFace posee dos campos:

- `Type`: es un puntero que almacena los metadatos relativos al tipo real del valor.
- `Data`: es un puntero que almacena el valor real.

Asimismo, EFace gestiona internamente la información de tipo mediante la estructura `runtimeType`. Dicha estructura contiene diversos metadatos, tales como el tamaño, la alineación y el valor hash del tipo.

Dentro de esta estructura, los campos que merecen especial atención son `Kind_`, `Hash` y `Equal`. `Kind_` indica la categoría del tipo, mientras que `Hash` y `Equal` se utilizan para comparar tipos y calcular valores hash en tablas hash.

### Envoltorio

A continuación, se procederá a envolver esta estructura EFace con el fin de emplear estas técnicas avanzadas de manera más cómoda.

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

La función anterior recibe una variable de tipo any, extrae la estructura interna EFace y recupera de ella la información de tipo para devolverla en una estructura `TypeInfo`. A partir de este momento, `TypeInfo` permite acceder con facilidad al valor hash, la categoría y la función de comparación del tipo.

### Aplicación

Su uso resulta sumamente sencillo. Basta con pasar una variable de tipo any a la función `GetTypeInfo`.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Compara los dos valores utilizando la función Equal de la información de tipo
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

En el ejemplo anterior, se pasan un valor entero y un valor de punto flotante a la función `GetTypeInfo` para imprimir la información de tipo respectiva y comparar los valores mediante la función `Equal`. De este modo, es posible obtener información de tipo y realizar comparaciones con mayor rapidez.

Además, este enfoque puede aplicarse de forma idéntica a estructuras, punteros e interfaces, y permite igualmente resolver un inconveniente frecuente: el problema del nil con tipo (typed nil). Ello se debe a que `Hash` se encuentra asignado cuando existe un tipo, mientras que `This` toma el valor 0 cuando es nil.

## Conclusión

EFace desempeña actualmente un papel fundamental en el manejo del tipo any en el lenguaje Go. Permite procesar valores de diversos tipos de manera flexible y eficiente, así como obtener y aprovechar información detallada sobre los tipos. Sin embargo, dado que se trata de una funcionalidad oculta dentro del runtime, debe utilizarse con cautela, pues puede verse afectada por cambios en la especificación del lenguaje.
