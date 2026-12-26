---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: codificación de claves de bytes con preservación de orden y Zero-Allocation para Go'
description: Biblioteca en Go con Zero-Allocation que codifica tuplas compuestas en claves de bytes ordenadas para memcmp, con ordenamiento ASC/DESC independiente, etiquetas de ubicación de NULL y límites para prefix scanning.
language: es
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Al implementar almacenes clave-valor e índices de bases de datos basados en LSM-tree o B-tree, con frecuencia resulta necesario combinar campos compuestos en una única clave de bytes.

Los formatos de serialización estándar como JSON o Protocol Buffers no están diseñados para este propósito porque sus salidas de bytes serializadas no preservan el orden natural de clasificación requerido por las comparaciones byte a byte sin signo (`bytes.Compare` o `memcmp`).

Schottky es una biblioteca en Go diseñada para codificar tuplas compuestas de múltiples tipos en claves de bytes que preservan el orden.

```bash
go get gosuda.org/schottky@latest
```

### Serialización frente a claves de ordenamiento

Garantizar un ordenamiento byte a byte correcto exige abordar varios detalles de representación de datos de bajo nivel:

- **Enteros**: La codificación estándar big-endian en complemento a dos altera el ordenamiento natural debido al bit de signo más significativo. Invertir el bit de signo resulta necesario para efectuar comparaciones correctas de bytes sin signo.
- **Números de punto flotante**: Requiere ajustes en el bit de signo, ordenamiento invertido para valores negativos y un manejo coherente de `NaN` y `-0`.
- **Cadenas y slices de bytes de longitud variable**: Los límites entre campos deben preservarse sin romper los órdenes de clasificación por prefijo.
- **Requisitos de claves compuestas**: Soporte para ordenamiento independiente ASC/DESC por campo, reglas desacopladas de NULLS FIRST/LAST, precedencia lexicográfica estricta (los campos iniciales determinan el orden) y compatibilidad con prefix scanning.

Schottky convierte cada valor en un payload canónico antes de aplicar las etiquetas de presencia y la orientación direccional. Para los campos DESC, cada byte del payload ASC se invierte bit a bit (`^b`). La ubicación de NULL se gestiona mediante etiquetas de presencia dedicadas y opera de forma independiente a la dirección de ordenamiento.

### Uso básico

El siguiente ejemplo construye una clave compuesta formada por un Account ID (`ASC, NULLS LAST`) y un Name (`DESC, NULLS FIRST`):

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky proporciona cuatro configuraciones explícitas de orden de clasificación:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

La posición de NULL nunca se infiere implícitamente. Si se pasa un valor `Order` no válido, el builder registra `ErrInvalidOrder`, el cual se devuelve al invocar `Key()` o `Err()`.

### Prefix Scanning y límites de rango

Las claves compuestas de Schottky no contienen encabezados globales, metadatos de conteo de campos, etiquetas de tipo ni sufijos finales. Asumiendo que el esquema se conoce de antemano, las codificaciones de los campos simplemente se concatenan.

Debido a esta disposición, los bytes codificados de los campos iniciales conforman un prefijo válido para los escaneos de rango. En el ejemplo anterior, `accountPrefix` puede utilizarse directamente como filtro de prefijo para recorrer todos los registros donde `Account ID == 42`.

Para calcular el límite superior exclusivo en escaneos de rango semiabiertos `[prefix, upper)`, utilice `PrefixUpperBound`:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Escaneo de rango semiabierto [accountPrefix, upper)
} else {
        // Escaneo de rango abierto no acotado
}
```

_Nota: `Builder.Len()` debe medirse en límites de campo precisos. Realizar un corte dentro del flujo interno de bytes de un campo produce un prefijo inválido._

### Zero-Allocation y gestión de búferes

La generación de claves se ejecuta con frecuencia en rutas críticas de las bases de datos. Para eliminar las asignaciones en el heap y la sobrecarga derivada del redimensionamiento de búferes, `Builder` opera estrictamente dentro de la capacidad del slice proporcionado por el invocador y no realiza reasignaciones internas.

Si el búfer agota su capacidad, se registra `ErrShortBuffer` sin escribir bytes parciales. Las escrituras de campo son atómicas y el primer error encontrado se preserva hasta que se verifica mediante `Key()` o `Err()`. Proporcionar capacidad suficiente por adelantado garantiza una codificación con Zero-Allocation.

El tamaño de los búferes puede calcularse con antelación mediante funciones auxiliares como `EncodedBytesSize`, `EncodedStringSize` y `EncodedDecimalSize`, o a través de constantes de tamaño fijo. La clave devuelta hace referencia directamente al búfer suministrado, dejando la gestión del ciclo de vida de la memoria a cargo del invocador.

El `Decoder` opera de forma simétrica: toma prestada la memoria directamente de la clave de entrada, requiere búferes de destino proporcionados por el invocador para los campos de longitud variable y ofrece `Remaining() == 0` para detectar bytes residuales o discrepancias de esquema.

### Tipos de datos admitidos

- **Enteros**: con signo y sin signo (de 8 bits a 64 bits), `Int128`
- **Punto flotante y numéricos**: `Float32`, `Float64`, Decimal Text
- **Tipos básicos**: Binary String, Byte Slice, Boolean, Enum Rank
- **Fecha y hora**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Red e identificadores**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Estructuras compuestas**: tuplas anidadas, rangos y codificaciones estructurales en bruto
- **Collation**: claves Unicode Collation y tokens canónicos externos

El mapeo de tipos SQL está alineado con las reglas de ordenamiento B-tree de PostgreSQL 18. Los tipos dependientes de catálogos de bases de datos o del estado interno del motor se gestionan pasando tokens canónicos externos.

### Collation de cadenas

`Builder.String` emplea de forma predeterminada el orden binario UTF-8 en bruto. Para un ordenamiento sensible a la configuración regional, Schottky proporciona un `Collator` inmutable y seguro para concurrencia:

- **Collation determinista**: Codifica la clave de collation junto con los bytes UTF-8 en bruto para ofrecer un criterio de desempate cuando los pesos de collation son idénticos.
- **Collation no determinista**: Trata las cadenas equivalentes según collation como idénticas, omitiendo el criterio de desempate basado en bytes en bruto.

Las versiones de Unicode y de los perfiles deben registrarse en el esquema de metadatos. Si los proveedores de collation o la configuración de los perfiles cambian, las claves existentes deben reconstruirse.

### Gestión de esquemas

Dado que las claves de Schottky son secuencias de bytes en bruto y sin encabezados, la capa de esquema debe llevar el registro de:

1. La secuencia de campos y sus tipos de datos.
2. Las direcciones de ordenamiento (`ASC`/`DESC`) y el ordenamiento de NULL (`NULLS FIRST`/`LAST`).
3. Las reglas de collation y normalización de cadenas.
4. Las versiones de Schottky y de los perfiles de collation.

Comparar claves generadas con esquemas distintos o decodificar frente a un esquema incompatible invalida las garantías de ordenamiento.

### Rendimiento y enlaces

En Go 1.27+, la aceleración experimental mediante SIMD portátil puede habilitarse utilizando `GOEXPERIMENT=simd`. Las rutas escalares y SIMD producen claves idénticas byte a byte.

- **Repositorio de GitHub**: https://github.com/gosuda/schottky
- **Especificación de diseño de claves**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **Guía de mapeo de tipos SQL**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Referencia de la API de Go**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md