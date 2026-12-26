---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Bitmap vibrante
description: Desde el concepto de bitmap index en bases de datos hasta el principio de funcionamiento de Roaring Bitmap y su aplicación en el lenguaje Go. Se examina la optimización de bitmaps para el procesamiento eficiente de conjuntos de datos a gran escala.
language: es
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## ¿Qué es un bitmap?

> En este contexto, un bitmap constituye un tipo de índice. Si ha accedido a este artículo pensando en gráficos, puede retroceder.

### Concepto básico

Un bitmap es una forma de técnica de indexación en bases de datos. Representa el valor de una columna específica como un elemento o forma dentro de un bit array o vector, de modo que cada bit indica la presencia o ausencia de un valor determinado en dicha columna. Por consiguiente, su forma más básica consiste en asignar un índice de bit a cada row y expresar su existencia mediante 0 y 1.

Por ejemplo, supóngase que existe una tabla con una columna de género. Supóngase que dicha tabla contiene 5 rows y que los valores de la columna de género son los siguientes:

1. Masculino
2. Femenino
3. Masculino
4. Femenino
5. Otro

En este caso, el bitmap index para la columna de género puede representarse de la siguiente manera:

- Masculino: 10100
- Femenino: 01010
- Otro: 00001

### ¿Para qué se utiliza realmente?

Ciertamente, se considerará que no se emplea simplemente para representar lo anterior. Para utilizar adecuadamente un bitmap index, considérese el siguiente caso.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Supóngase que esta tabla contiene 1,000,000 de rows y que se ejecuta la siguiente consulta.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Esta consulta busca las rows en las que tanto la columna active como la columna sex tienen el valor TRUE. En tal caso, como método más rápido para encontrar las rows que satisfacen la condición de que ambas columnas sean TRUE, es posible emplear la operación bit and.

- Supóngase que el bitmap index para la columna active está previamente indexado como `1100110011...` (un bit array de 1,000,000 de bits), y
- que el bitmap index para la columna sex está previamente indexado como `1010101010...` (un bit array de 1,000,000 de bits).

Entonces, al ejecutar la operación bit and sobre ambos bitmap indexes, es posible localizar rápidamente las rows en las que ambas columnas son TRUE. Dado que se trata de una simple operación bit a bit, los resultados pueden obtenerse con mucha mayor rapidez que mediante otros index scans.

### Trade-offs

Aunque un bitmap index puede resultar sumamente eficiente, presenta varios trade-offs. Existen diversas desventajas adicionales, pero en este momento se abordará únicamente una.

Precisamente, los bitmap indexes resultan más adecuados para baja cardinality (es decir, cuando el número de valores posibles en una columna es reducido). Si se utiliza un bitmap index en una columna de alta cardinality, el bitmap puede volverse excesivamente grande.

Al emplear un bitmap index en una columna de alta cardinality, es necesario generar un bitmap independiente para cada valor único, lo cual puede requerir una gran cantidad de espacio de almacenamiento. Por ejemplo, si una columna posee 1,000,000 de valores únicos, sería necesario crear 1,000,000 de bitmaps, lo que puede resultar sumamente ineficiente.

## Por lo tanto

En sustitución del bitmap afectado por una alta cardinality, es posible utilizar Roaring Bitmap. Aunque Roaring Bitmap posee diversas características, su filosofía fundamental y rasgo principal consisten en `seleccionar dinámicamente el método de almacenamiento más adecuado según la densidad de los datos, maximizando tanto la tasa de compresión como la velocidad de operación`.

### Concepto básico de Roaring Bitmap

#### Indexación en 2 niveles

Para almacenar un número entero, Roaring Bitmap ejecuta previamente los siguientes 2 pasos. Aunque se denomine indexación en 2 niveles, puede concebirse simplemente como un array bidimensional.

- Extracción de los 16 bits superiores: se extraen los 16 bits superiores del número entero y se utilizan como índice. Este se convierte en el índice del array externo de un array bidimensional con una longitud total de 65536. Dicho array almacena la dirección del container que se describirá posteriormente.
- Extracción de los 16 bits inferiores: se extraen los 16 bits inferiores del número entero y se utilizan como la posición dentro del container.

#### Container

Este container corresponde al array interno del array bidimensional mencionado anteriormente en la analogía. Sin embargo, a diferencia del correspondiente a los 16 bits superiores, la estructura interna de este container varía según la cantidad de datos que contenga. Roaring Bitmap admite los siguientes 3 tipos de containers.

- Array Container: este container se utiliza cuando la cantidad de datos almacenados en su interior es reducida. Específicamente, se emplea para almacenar hasta 4096 elementos. Está implementado simplemente como un array ordenado de enteros. Los elementos pueden buscarse mediante binary search.
- Bitmap Container: este container se utiliza cuando la cantidad de datos almacenados en su interior es elevada. Específicamente, se emplea para almacenar más de 4096 elementos. Está implementado como un bitmap de 65536 bits (8192 bytes). Cada bit indica si el entero correspondiente a dicha posición está presente o no.
- Run Container: este container se utiliza para almacenar rangos de enteros consecutivos. Por ejemplo, resulta eficiente para almacenar enteros consecutivos como 1, 2, 3, 4, 5. Está implementado como una lista de pares (valor inicial, longitud). ¿Y si todos los valores están presentes? Dado que ello significa que existen todos desde el inicio hasta el final, basta con almacenar únicamente (0, 65536).

Este enfoque permite que Roaring Bitmap utilice la memoria de manera sumamente eficiente y ofrezca un rendimiento óptimo frente a diversas densidades de datos.

### Funcionalidades de Roaring Bitmap

#### Funcionalidades básicas

Roaring Bitmap proporciona las siguientes funcionalidades básicas.

- Inserción: agrega un nuevo entero al bitmap. Durante este proceso, se selecciona el container adecuado o, según sea necesario, se convierte el container.
- Eliminación: suprime un entero existente del bitmap. Durante este proceso también se efectúa el tratamiento adecuado según el estado del container.
- Búsqueda: verifica si un entero específico está presente en el bitmap. Este proceso se ejecuta con suma rapidez.

#### Operaciones de conjuntos

Roaring Bitmap también admite las siguientes operaciones de conjuntos.

- Unión (Union): genera un nuevo bitmap que contiene todos los elementos de ambos bitmaps.
- Intersección (Intersection): genera un nuevo bitmap que contiene únicamente los elementos presentes en ambos bitmaps.
- Diferencia simétrica (Symmetric Difference): genera un nuevo bitmap que contiene los elementos presentes exclusivamente en uno de los dos bitmaps.

Estas operaciones están optimizadas según el tipo de container del bitmap y se ejecutan con gran rapidez.

### En el lenguaje Go

En el lenguaje Go, es posible utilizar fácilmente Roaring Bitmap mediante el paquete `github.com/RoaringBitmap/roaring`. Este paquete proporciona todas las funcionalidades de Roaring Bitmap y está optimizado conforme a las características del lenguaje Go.

#### Instalación

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Ejemplo de uso

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Inicializar con 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Inicializar con 2, 4, 6, 8, 12

	b1.Add(5)  // Agregar 5
	b2.Add(10) // Agregar 10

	b2.Remove(12) // Eliminar 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Dado que la operación de bitmap modifica el original, se crea y utiliza una copia
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

Entre las funcionalidades principales que no aparecen en el código de ejemplo anterior se encuentran:

- `Contains(x uint32) bool`: verifica si un valor específico existe en el bitmap
- `GetCardinality() uint64`: devuelve la cantidad de elementos contenidos en el bitmap
- `Rank(x uint32) uint64`: devuelve la cantidad de elementos menores o iguales que un valor específico
- `ToBytes() ([]byte, error)`: serializa el bitmap en un byte slice
- `FromBytes(data []byte) error`: restaura un bitmap a partir de un byte slice
- `Clone() *Bitmap`: crea una copia del bitmap
- `Clear()`: inicializa el bitmap
- `NextValue(x uint32) int64`: devuelve el siguiente elemento mayor o igual que x
- `PreviousValue(x uint32) int64`: menor que x o
- `Maximum() uint32`: devuelve el elemento máximo del bitmap
- `Minimum() uint32`: devuelve el elemento mínimo del bitmap

Para obtener información detallada, consúltese la [documentación oficial](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

Cabe señalar que el paquete roaring incluye internamente un paquete que admite no solo uint32 sino también uint64. Dado que ofrece una interfaz prácticamente idéntica, es posible sustituirlo y utilizarlo directamente.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Inicializar con 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Inicializar con 2, 4, 6, 8, 12

	b1.Add(5)  // Agregar 5
	b2.Add(10) // Agregar 10

	b2.Remove(12) // Eliminar 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Dado que la operación de bitmap modifica el original, se crea y utiliza una copia
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Conclusión

Roaring Bitmap es una herramienta potente que permite almacenar y manipular de forma eficiente conjuntos de enteros de alta cardinality. Al utilizar el paquete `github.com/RoaringBitmap/roaring` en el lenguaje Go, es posible aprovechar fácilmente todas las funcionalidades de Roaring Bitmap. Este paquete maximiza el uso de memoria y el rendimiento mediante diversos tipos de containers y operaciones optimizadas. Es posible implementar un procesamiento de datos eficiente empleando Roaring Bitmap en diversos ámbitos, tales como indexación de bases de datos, análisis de logs y cálculos estadísticos.

Roaring Bitmap exhibe un alto rendimiento especialmente con conjuntos de datos a gran escala y puede utilizarse provechosamente en diversas aplicaciones. Combinado con la sintaxis concisa y eficiente del lenguaje Go, Roaring Bitmap ofrece a los desarrolladores una herramienta formidable. Se prevé que, con la evolución continua de Roaring Bitmap, se incorporen aún más funcionalidades y optimizaciones en el futuro.

> ¿Por qué se realizó esto? Para la indexación por cada tag y las operaciones rápidas de unión en una time-series database.
