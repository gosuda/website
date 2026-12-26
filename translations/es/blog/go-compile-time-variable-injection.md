---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Inyección de variables en tiempo de compilación en Go: uso de go build -ldflags -X'
description: Se aborda el método para inyectar valores en variables de tipo string de Go en tiempo de compilación mediante la especificación del flag del enlazador go build -ldflags "-X" y la ruta del símbolo del paquete, sin requerir archivos .env externos.
language: es
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Antecedentes

Durante el trabajo en un proyecto corporativo, investigué si existía un método para inyectar variables en tiempo de compilación sin recurrir a un archivo `.env`.
Consideré que esto resultaría sumamente conveniente, ya que permitiría disponer de un único archivo binario sin depender de `.env` ni de múltiples archivos de configuración.

En un principio, busqué una herramienta CLI del tipo `go:generate` capaz de generar un archivo de constantes a partir de `.env`, pero no encontré ninguna.

Sin embargo, de haber sido así, habría bastado con modificar directamente las constantes sin incurrir en la molestia de realizar una generación de código; por ello, busqué un mecanismo que permitiese inyectar valores en tiempo de compilación, de manera análoga a la macro `include_bytes!` de Rust.

## Inyección de variables en tiempo de compilación

El procedimiento de uso es sencillo.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Dado el código anterior, es posible realizar la inyección durante la compilación de la siguiente manera.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Al pasar el argumento mediante un `ldflag`, el valor `bar` se inyecta en la variable `Foo` en tiempo de compilación durante el proceso de build. Es sumamente directo.

Si en un proyecto existen paquetes o variables con el mismo nombre en distintas ubicaciones, **basta con especificar la ruta completa del paquete**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

En un caso semejante, es posible distinguirlos e inyectar los valores de la siguiente forma:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Cuando existen múltiples variables dentro de un mismo paquete, basta simplemente con proporcionar argumentos adicionales.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

Las características principales son las siguientes:

- **No es necesario que la variable sea public**: también es posible inyectar valores en variables cuyo identificador comienza con letra minúscula.
- **Únicamente se admite el tipo string**: no se admiten otros tipos de datos.

## Referencias

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)