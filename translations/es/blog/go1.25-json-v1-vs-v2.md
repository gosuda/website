---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Análisis de los cambios de comportamiento en encoding/json/v2 de Go 1.25 y la capa de compatibilidad con v1
description: Comparación de la coincidencia sensible a mayúsculas y minúsculas, los cambios semánticos de omitempty/omitzero, la serialización de slices/maps nil y las opciones de encoding/json/v2 introducidas como característica experimental en Go 1.25 (goexperiment.jsonv2).
language: es
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

La versión v2 del paquete `encoding/json` de Go constituye una nueva implementación diseñada para corregir diversas deficiencias de la versión v1 existente (falta de consistencia, comportamientos inesperados y problemas de rendimiento). Se trata de una característica experimental que se habilita mediante la etiqueta de compilación `goexperiment.jsonv2`.

El aspecto más relevante es que **cuando v2 está habilitada, v1 opera como una capa de compatibilidad que emula el comportamiento de v1 sobre la implementación de v2**. Esto se lleva a cabo mediante la función `DefaultOptionsV1()` del archivo `v2_v1.go`. En otras palabras, v2 proporciona opciones que permiten reproducir íntegramente el comportamiento de v1 y, al mismo tiempo, introduce un nuevo comportamiento predeterminado más estricto y predecible.

Los objetivos principales de v2 son los siguientes.

1. **Mejora de la exactitud y la previsibilidad**: Se aplican reglas más estrictas de forma predeterminada (por ejemplo, distinción entre mayúsculas y minúsculas y prohibición de claves duplicadas) con el fin de reducir los comportamientos inesperados.
2. **Mejora del rendimiento**: Se han rediseñado los motores de parsing y encoding para incrementar su eficiencia.
3. **Mayor flexibilidad y control**: Se introduce un sistema detallado de opciones que permite a los desarrolladores controlar con precisión la forma en que se procesa JSON.

---

## Principales diferencias semánticas y de comportamiento

Tomando como referencia el archivo `v2_test.go`, se han organizado por apartados las diferencias de comportamiento entre v1 y v2.

### 1. Coincidencia de nombres de campo (distinción entre mayúsculas y minúsculas)

- **Comportamiento en v1**: Al realizar el unmarshaling de miembros de un objeto JSON en campos de un struct de Go, la coincidencia se efectúa **sin distinguir entre mayúsculas y minúsculas (case-insensitive)**. Tanto `"FirstName"` como `"firstname"` se asignan al campo `FirstName`.
- **Comportamiento en v2**: De forma predeterminada, se **distingue entre mayúsculas y minúsculas (case-sensitive)** y únicamente se asignan los campos que coinciden de manera exacta.
- **Motivo del cambio**: La coincidencia case-insensitive puede originar comportamientos inesperados y provocar una degradación del rendimiento al procesar campos no coincidentes. En v2 se ha adoptado como predeterminado un comportamiento más claro y predecible.
- **Opciones relacionadas**: En v2 es posible habilitar explícitamente la coincidencia case-insensitive por campo mediante la opción de etiqueta `json:"...,case:ignore"`, o aplicarla de forma global con la opción `json.MatchCaseInsensitiveNames(true)`.

### 2. Cambio semántico de la opción de etiqueta `omitempty`

- **Comportamiento en v1**: Se omiten los campos según el "estado vacío (empty)" del valor de Go. Aquí, "estado vacío" se refiere a `false`, `0`, un pointer o interface `nil`, o un array, slice, map o string de longitud 0.
- **Comportamiento en v2**: Se omiten los campos según el "estado vacío" del valor JSON codificado. Es decir, se omiten cuando se codifican como `null`, `""`, `{}` o `[]`.
- **Motivo del cambio**: La definición de v1 depende del sistema de tipos de Go. En cambio, v2 toma como referencia el sistema de tipos de JSON, lo que proporciona un comportamiento más consistente. Por ejemplo, en v1 se omite el valor `false` de tipo `bool`, mientras que en v2 no se omite porque `false` es un valor JSON no vacío. En v2 se añade la opción `omitzero` para sustituir el comportamiento de `omitempty` de v1 cuando se aplicaba a `0` o `false`.
- **Opciones relacionadas**: Si en v2 se desea el mismo comportamiento que en v1, se utiliza la opción `json.OmitEmptyWithLegacyDefinition(true)`.

### 3. Cambio de comportamiento de la opción de etiqueta `string`

- **Comportamiento en v1**: Se aplica a campos de tipo numérico, boolean y string. Vuelve a codificar el valor correspondiente dentro de una cadena JSON (por ejemplo: `int(42)` -> `"42"`). No se aplica de forma recursiva a los valores contenidos en tipos compuestos (slices, maps, etc.).
- **Comportamiento en v2**: **Se aplica únicamente a tipos numéricos** y de manera recursiva. Es decir, todos los números contenidos en un slice como `[]int` también se codifican como cadenas JSON.
- **Motivo del cambio**: El propósito principal de la opción `string` es representar números como cadenas para evitar la pérdida de precisión en enteros de 64 bits. El comportamiento de v1 resultaba limitado e inconsistente. En v2 se ha centrado en este uso esencial y se ha extendido de forma recursiva para hacerlo más útil.
- **Opciones relacionadas**: Es posible emular el comportamiento de v1 mediante la opción `json.StringifyWithLegacySemantics(true)`.

### 4. Marshaling de slices y maps `nil`

- **Comportamiento en v1**: Los slices `nil` y los maps `nil` se serializan como `null`.
- **Comportamiento en v2**: De forma predeterminada, un slice `nil` se serializa como `[]` (array vacío) y un map `nil` se serializa como `{}` (objeto vacío).
- **Motivo del cambio**: `nil` es un detalle de implementación del lenguaje Go y no resulta deseable exponerlo en un formato independiente del lenguaje como JSON. Las representaciones `[]` y `{}` resultan más universales para expresar colecciones vacías.
- **Opciones relacionadas**: En v2 es posible serializarlos como `null`, al igual que en v1, mediante las opciones `json.FormatNilSliceAsNull(true)` o `json.FormatNilMapAsNull(true)`.

### 5. Unmarshaling de arrays

- **Comportamiento en v1**: Al realizar el unmarshaling en un array de Go (`[N]T`), no se produce ningún error aunque la longitud del array JSON difiera de la longitud del array de Go. Si es más corto, el espacio restante se rellena con valores zero; si es más largo, el excedente se descarta.
- **Comportamiento en v2**: La longitud del array JSON **debe coincidir exactamente** con la longitud del array de Go. De lo contrario, se produce un error.
- **Motivo del cambio**: En Go, la longitud de un array de tamaño fijo suele tener un significado relevante. El comportamiento de v1 puede ocasionar la pérdida silenciosa de datos. En v2 se incrementa la exactitud mediante una regla más estricta.
- **Opciones relacionadas**: Es posible emular el comportamiento de v1 mediante la opción `json.UnmarshalArrayFromAnyLength(true)`.

### 6. Tratamiento de `time.Duration`

- **Comportamiento en v1**: `time.Duration` se trata internamente como `int64` y se codifica como un número JSON expresado en nanosegundos.
- **Comportamiento en v2**: Se codifica como una cadena JSON con un formato como `"1h2m3s"` utilizando el método `time.Duration.String()`.
- **Motivo del cambio**: Los nanosegundos numéricos dificultan la lectura y la representación estándar en cadena de `time.Duration` resulta más útil.
- **Opciones relacionadas**: Es posible utilizar el comportamiento de v1 mediante la opción de etiqueta `json:",format:nano"` o la opción `json.FormatTimeWithLegacySemantics(true)`.

### 7. Tratamiento de UTF-8 inválido

- **Comportamiento en v1**: Durante el marshaling o unmarshaling, si una cadena contiene bytes UTF-8 inválidos, estos se **sustituyen silenciosamente** por el carácter de reemplazo Unicode (`\uFFFD`).
- **Comportamiento en v2**: De forma predeterminada, si se encuentra UTF-8 inválido, se **devuelve un error**.
- **Motivo del cambio**: Evitar la corrupción silenciosa de datos y cumplir con el estándar JSON más estricto (RFC 7493).
- **Opciones relacionadas**: Es posible emular el comportamiento de v1 mediante la opción `jsontext.AllowInvalidUTF8(true)`.

### 8. Tratamiento de nombres de miembro duplicados en objetos

- **Comportamiento en v1**: Se permite que aparezcan miembros duplicados con el mismo nombre dentro de un objeto JSON. El último valor encontrado sobrescribe a los anteriores.
- **Comportamiento en v2**: De forma predeterminada, si existen nombres de miembro duplicados, se **devuelve un error**.
- **Motivo del cambio**: El estándar RFC 8259 no define el comportamiento ante nombres duplicados, por lo que cada implementación puede actuar de forma distinta. Esto puede convertirse en un origen de vulnerabilidades de seguridad. En v2 se rechazan explícitamente para mejorar la exactitud y la seguridad.
- **Opciones relacionadas**: Es posible emular el comportamiento de v1 mediante la opción `jsontext.AllowDuplicateNames(true)`.

---

## Diferencias de implementación y arquitectura

- **v1**: Depende en gran medida de `decodeState` en `decode.go` y de una state machine escrita manualmente en `scanner.go`. Se trata de una estructura monolítica en la que la lógica de parsing y el análisis semántico están fuertemente acoplados.
- **v2**: Presenta una arquitectura más modular.
  - **`encoding/json/jsontext`**: Proporciona un tokenizer (`Decoder`) y un encoder (`Encoder`) de JSON de bajo nivel y alto rendimiento. Este paquete se centra únicamente en los aspectos sintácticos de JSON.
  - **`encoding/json/v2`**: Se apoya en `jsontext` para gestionar la conversión semántica entre tipos de Go y valores JSON.
  - Mediante esta separación se desacoplan el análisis sintáctico y el análisis semántico, lo que mejora la claridad del código y el rendimiento.

---

## Nuevas API y características de v2

v2 proporciona capacidades de control sumamente flexibles a través del sistema `json.Options`.

- **`json.Options`**: Conjunto de opciones que modifican el comportamiento de marshaling y unmarshaling.
- **`json.JoinOptions(...)`**: Combina varias opciones en una sola.
- **`WithMarshalers` / `WithUnmarshalers`**: Funcionalidad potente que permite inyectar lógica de serialización y deserialización para tipos específicos sin necesidad de implementar las interfaces `Marshaler`/`Unmarshaler`. Resulta especialmente útil al trabajar con tipos de paquetes externos.
- **Nuevas opciones**: Se incorporan controles de comportamiento que no eran posibles en v1, tales como `RejectUnknownMembers`, `Deterministic(false)` y `FormatNilSliceAsNull`.

---

## Conclusión

`encoding/json` v2 es una implementación moderna que, partiendo de la experiencia acumulada con v1, mejora notablemente la **exactitud, el rendimiento y la flexibilidad**. Aunque el comportamiento predeterminado es ahora más estricto, el sofisticado sistema `Options` ofrece soporte completo para todo el comportamiento de v1, lo que permite adoptar de manera progresiva las ventajas de v2 manteniendo la compatibilidad con el código existente.

- Si se trata de un **proyecto nuevo**, es recomendable utilizar v2 de forma predeterminada.
- En el caso de **proyectos existentes**, se puede continuar empleando `jsonv1` o adoptar una estrategia de migración a `jsonv2` que introduzca gradualmente el comportamiento estricto de v2 mediante `DefaultOptionsV1()`.
