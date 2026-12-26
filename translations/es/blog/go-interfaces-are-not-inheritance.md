---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Interfaces y struct embedding en Go: diferencias respecto a la herencia de clases y diseño mediante composición'
description: Comparación entre la herencia de clases de Java/C++ y el structural typing de las interfaces de Go, explicando mediante ejemplos de código el patrón de composición (Composition) basado en struct embedding y delegación de métodos.
language: es
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Descripción general

Las interfaces de Go permiten que múltiples estructuras posean con facilidad funciones con los mismos parámetros y valores de retorno; sin embargo, difieren del mecanismo de la palabra clave extends de Java, el cual extiende y realiza override de forma adecuada del comportamiento interno de dichas funciones. Aunque únicamente una comprensión rigurosa de la reutilización composicional de código en Go evita confundirla con la herencia, alcanzar un dominio teórico completo desde el principio resulta complejo. Analicemos esta cuestión mediante escenarios propensos a error.

## Errores frecuentes

Quienes se inician en el lenguaje pueden incurrir en el siguiente error.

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

Este código parece correcto si se supone erróneamente que Go sigue un modelo de herencia tradicional. No obstante, su salida es la siguiente.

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

En este punto, el comportamiento de Go resulta sumamente claro.

```go
watermelon := apple
```

Este código no convierte en absoluto a Apple en la clase Watermelon.
Únicamente hace que watermelon sea un pointer hacia apple.

Cabe reiterar aquí que **Go no sigue el concepto tradicional de herencia.**

Escribir código bajo esta concepción errónea produce fallos críticos, tales como la creación de pointers innecesarios o la copia inesperada de funciones destinadas a otras estructuras.

Entonces, ¿cómo sería un código ejemplar?

## Ejemplo adecuado en el lenguaje Go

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

Sin embargo, en Go también es posible lograr que el código **parezca** herencia.
Tal es el caso del embedding anónimo. Esto se consigue declarando la estructura interna como una estructura sin nombre.
En tal situación, es posible acceder directamente a **los campos de la estructura subordinada sin especificarla de manera explícita**.
El empleo de este patrón para **promover** los campos de la estructura subordinada hacia la estructura superior permite mejorar la legibilidad en determinados casos. No obstante, se desaconseja su uso cuando sea necesario mostrar explícitamente la estructura subordinada.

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

En este ejemplo se aprecia la siguiente diferencia.

```go
w.PrintAll() // llamada por promoción automática mediante una estructura sin nombre, en lugar de w.Friut.PrintAll()
```

En ambos ejemplos, los puntos fundamentales son los siguientes:

- Mantener main conciso y organizar las funciones según su funcionalidad
- Utilizar objetos distintos para estructuras distintas
- Emplear una estructura interna cuando sea necesario compartir elementos

¿Qué ventajas ofrece esta filosofía de programación?

## Ventajas

- Distinción clara entre los métodos que deben compartirse y los que no
- Separación de responsabilidades en cada estructura y método individual
- Código estructuralmente separado conforme a las especificaciones funcionales requeridas

Al principio, el lenguaje Go puede resultar poco familiar debido a sus diferencias con la OOP tradicional; sin embargo, una vez asimilado, permite una programación explícita.

## Resumen

- Aislar las responsabilidades
- Dividir de manera granular por unidad de estructura
- No interpretar los métodos como si fueran clases abstractas de Java
- Practicar una programación explícita y concreta
  El lenguaje Go debe abordarse de forma más simple, clara e individual que el modelo tradicional de OOP. En lugar de programar mediante mecanismos extensivos, conviene escribir el código de manera gradual y estructuralmente separada.