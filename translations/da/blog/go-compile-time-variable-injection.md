---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Go compile-time variabelinjektion: anvendelse af go build -ldflags -X'
description: Behandler, hvordan værdier kan injiceres i Go string-variabler på compile-time uden eksterne .env-filer ved at angive go build -ldflags "-X" linker-flaget og pakkens symbolsti.
language: da
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Baggrund

I forbindelse med arbejdet på et virksomhedsprojekt undersøgte jeg, om der findes en metode til at injicere variabler på compile-time uden brug af en .env-fil.
Jeg vurderede, at dette ville være særdeles praktisk, idet man således kun behøver én enkelt fil uden `.env` eller flere konfigurationsfiler.

I første omgang ledte jeg efter et værktøj svarende til et `go:generate` CLI, der kunne generere en konstantfil baseret på `.env`, men et sådant fandtes ikke.

Dog ville man i så fald lige så godt blot kunne redigere sine constants direkte uden besværet med generering, så jeg søgte i stedet efter en måde at injicere værdier på compile-time svarende til `include_bytes!`-makroen i Rust.

## Compile-time variabelinjektion

Anvendelsen er enkel.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Hvis man har ovenstående kode, kan værdien injiceres på følgende måde under build:

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Når argumentet overføres via ldflag, injiceres værdien `bar` i variablen `Foo` på compile-time under build. Det er enkelt.

Hvis der i et projekt findes pakker eller variabler med samme navn flere steder, er det tilstrækkeligt **at angive pakkestien eksplicit**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

I et sådant tilfælde kan værdierne adskilles og injiceres således:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Hvis der findes flere variabler i samme pakke, overføres yderligere argumenter blot på samme vis.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

Kendetegnene er som følger:

- **Variablen behøver ikke at være public**: Variabler, der begynder med et lille bogstav, kan også injiceres
- **Kun string-typen understøttes**: Andre typer understøttes ikke

## Referencer

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)