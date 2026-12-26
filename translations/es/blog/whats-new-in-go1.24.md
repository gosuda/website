---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Resumen de la versión Go 1.24: mapas Swiss Table, ML-KEM, os.Root y testing/synctest'
description: 'Resumen técnico de Go 1.24: mapas integrados Swiss Table, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root y testing/synctest.'
language: es
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 se perfila como una versión significativa, al introducir una serie de mejoras centradas en el rendimiento, la seguridad y la experiencia de desarrollo. Estos cambios tienen como objetivo hacer que Go sea aún más potente y eficiente para el desarrollo de aplicaciones modernas.

## Mejora del rendimiento

Una mejora general del rendimiento con una reducción del 2-3% en el CPU overhead a través de una suite de benchmarks representativos. Estas mejoras incluyen una nueva implementación de map integrada, una asignación de memoria más eficiente para objetos pequeños y una nueva implementación interna de mutex en el runtime. Los resultados pueden variar según la aplicación.

## Criptografía post-quantum

Introducción del paquete `crypto/mlkem`, que implementa ML-KEM-768 y ML-KEM-1024. ML-KEM es un mecanismo de intercambio de claves post-quantum anteriormente conocido como Kyber y especificado en FIPS 203. Esta incorporación prepara a Go para el futuro de la seguridad criptográfica.

## Mejora en TLS

Soporte para Encrypted Client Hello (ECH) en TLS. Esta funcionalidad puede habilitarse rellenando el campo `Config.EncryptedClientHelloKeys`, lo que mejora la privacidad y la seguridad de las conexiones TLS.

## Nuevo map Swiss Table

Una implementación de map mejorada para obtener un mayor rendimiento. Esta nueva implementación se basa en Swiss Tables y puede deshabilitarse mediante el build flag `GOEXPERIMENT=noswissmap`.

## Actualización de Sync Map

Mejora del rendimiento en las modificaciones de maps en `sync.Map`. Las modificaciones de conjuntos disjuntos de claves tienen mucha menos probabilidad de generar contención en maps más grandes, y ya no se requiere ningún tiempo de ramp-up para lograr cargas de low-contention desde el map. Si se presentan problemas, es posible revertir a la implementación anterior utilizando `GOEXPERIMENT=nosynchashtriemap`.

## Mejora en JSON Marshaling

Una nueva opción de tag `omitempty` para una omisión más inteligente de campos de struct durante el JSON marshaling. Al realizar el marshaling, un campo de struct con la opción `omitempty` se omitirá si su valor es cero. Si el tipo del campo dispone de un método `IsZero() bool`, este se utilizará para determinar si el valor es cero.

## Limpieza del runtime

Introducción de la función `AddCleanup` para reemplazar a `SetFinalizer` con el fin de lograr una mejor gestión de recursos. A diferencia de `SetFinalizer`, no resucita el objeto al que está asociada para su finalization, y es posible asociar múltiples cleanups a un mismo objeto. El código nuevo debe preferir `AddCleanup` frente a `SetFinalizer`.

## Directivas de herramientas en go.mod

Mejora en el seguimiento de dependencias ejecutables mediante directivas tool en `go.mod`. Esto elimina la necesidad de la solución alternativa anterior consistente en añadir herramientas como blank imports en un archivo denominado convencionalmente “tools.go”.

## Acceso limitado a directorios

Nuevo tipo `os.Root` para operaciones controladas en el filesystem. El tipo `os.Root` ofrece la capacidad de realizar operaciones en el filesystem dentro de un directorio específico, impidiendo el acceso fuera de la ruta especificada.

## Mejoras en testing

Nuevo paquete `testing/synctest` para el testing de código concurrente. La función `synctest.Run` inicia un grupo de goroutines en una “bubble” aislada, y la función `synctest.Wait` espera a que todas las goroutines de la bubble actual se bloqueen. Este paquete es experimental y debe habilitarse estableciendo `GOEXPERIMENT=synctest` en tiempo de compilación.

## Build Cache

Los ejecutables de `go run` ahora se almacenan en caché para una ejecución más rápida. Esto agiliza las ejecuciones repetidas a costa de incrementar el tamaño de la caché.

## Rendimiento de Cgo

Nuevas anotaciones `#cgo noescape` y `#cgo nocallback` para mejorar el rendimiento de Cgo. `#cgo noescape cFunctionName` indica al compilador que la memoria pasada a la función de C no escapa. `#cgo nocallback cFunctionName` indica al compilador que la función de C no vuelve a invocar ninguna función de Go.

## Weak Pointers

Soporte para weak pointers que permiten referenciar memoria de forma segura sin impedir su recuperación. Los weak pointers son una primitiva de bajo nivel proporcionada para permitir la creación de estructuras eficientes en memoria, como weak maps para asociar valores, maps de canonicalización y diversos tipos de cachés.

## Mejora en benchmarks

Nuevo método `testing.B.Loop` para benchmarks más rápidos y menos propensos a errores. La función de benchmark se ejecutará exactamente una vez por cada `-count`, de modo que los pasos costosos de setup y cleanup se ejecuten una sola vez. Los parámetros y resultados de las llamadas a funciones se mantienen activos, evitando que el compilador optimice y elimine por completo el cuerpo del bucle.

Go 1.24 se perfila como una versión significativa, al ofrecer mejoras sustanciales en diversos aspectos del lenguaje y su ecosistema.

![Resumen de Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)