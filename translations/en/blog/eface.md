---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any is not Any, but Any is Any
description: Provides a detailed analysis of Go's `any` type and its internal `EFace` structure, and explains dynamic type handling using the `reflect` package as well as type assertions and type switches.
language: en
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

In the Go programming language, the `any` type is an alias for `interface{}`, a versatile interface capable of holding values of any type. In other words, a value of any type may be assigned to a variable of type `any`.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

Thus, the `any` type can hold values of diverse types, enabling the composition of flexible code. However, several precautions must be observed when utilizing the `any` type.

### Type Assertion

To use the actual underlying value from a variable of type `any`, a type assertion must be employed. A type assertion serves to inform the compiler that a variable of type `any` holds a value of a specific type.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

In the example above, `a.(string)` asserts that `a` is of type `string`. If `a` is not of type `string`, `ok` evaluates to `false`, thereby preventing the program from entering a panic state.

### Type Switch

A type switch enables different operations to be performed depending on the actual underlying type of a variable of type `any`. This is particularly useful when multiple types must be handled.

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

In the example above, `a.(type)` inspects the actual type of `a` and executes the case corresponding to that type.

### Reflection

Using the `reflect` package in the Go language, one can dynamically inspect and manipulate the type and value of a variable of type `any` at runtime. This is beneficial when handling complex data structures.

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

In the example above, the `reflect` package is utilized to verify the type and value of `a` at runtime.

## EFace

In the Go language, interfaces are divided into two primary forms: EFace (Empty Interface) and IFace (Interface with Methods). Among these, EFace is conceptually identical to the `any` type examined thus far.

### Structure

Because EFace is a special struct that exists solely within the Go runtime, we shall construct a mimic here to examine it.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // number of (prefix) bytes in the type that can contain pointers
	Hash        uint32  // hash of type; avoids computation in hash tables
	TFlag       uint8   // extra type information flags
	Align_      uint8   // alignment of variable with this type
	FieldAlign_ uint8   // alignment of struct field with this type
	Kind_       uint8   // enumeration for C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // string form
	PtrToThis   int32 // type for pointer to this type, may be zero
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

EFace possesses two fields:

- `Type`: A pointer containing metadata regarding the actual type of the value.
- `Data`: A pointer holding the actual value.

Internally, EFace manages type information through the `runtimeType` struct. This struct contains various metadata, including the size, alignment, and hash value of the type.

Within this struct, the fields warranting particular attention are `Kind_`, `Hash`, and `Equal`. `Kind_` denotes the kind of the type, while `Hash` and `Equal` are utilized to compare types and compute hash values in hash tables.

### Wrapping

Now, let us wrap this EFace so that this advanced low-level technique may be applied more conveniently.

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

The function above accepts a variable of type `any`, extracts the internal EFace struct, retrieves the type information from within it, and returns it as a `TypeInfo` struct. Using this `TypeInfo`, one can now readily access the type's hash value, kind, comparison function, and related attributes.

### Usage

Its usage is remarkably straightforward. One simply passes a variable of type `any` to the `GetTypeInfo` function.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Compare the two values using the Equal function from the type info
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

In the example above, an integer and a floating-point value are passed to the `GetTypeInfo` function to print their respective type information, and the values are compared using the `Equal` function. This allows type information to be obtained and types to be compared more rapidly.

Furthermore, this approach can be applied identically to structs, pointers, interfaces, and similar constructs, and it can also resolve the frequently occurring typed nil issue. This is because `Hash` is assigned whenever a type is present, whereas `This` is 0 if the value is nil.

## Conclusion

EFace currently plays a significant role in handling the `any` type in the Go language. Through it, values of diverse types can be processed flexibly and rapidly, and detailed type information can be retrieved and utilized. However, because this is a feature concealed within the runtime, caution must be exercised as it may be affected by changes to the language specification.