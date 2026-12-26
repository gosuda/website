---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Compile-Time-Variableninjektion in Go: Verwendung von go build -ldflags -X'
description: Erläutert die Injektion von Go-String-Variablenwerten zur Compile-Time mithilfe des Linker-Flags go build -ldflags "-X" und der Angabe des Package-Symbolpfads ohne externe .env-Dateien.
language: de
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Hintergrund

Im Rahmen der Arbeit an einem Unternehmensprojekt untersuchte ich, ob es eine Möglichkeit gibt, Variablen zur Compile-Time ohne eine `.env`-Datei zu injizieren.
Ich hielt dies für äußerst zweckmäßig, da auf diese Weise eine einzige Datei ausreichen würde, ohne dass eine `.env`-Datei oder mehrere Konfigurationsdateien erforderlich wären.

Zunächst suchte ich nach einer `go:generate`-CLI oder einem vergleichbaren Werkzeug, das auf Grundlage einer `.env`-Datei eine Konstantendatei generiert; ein solches Werkzeug war jedoch nicht verfügbar.

Allerdings erschien es wenig sinnvoll, eigens einen Generierungsprozess einzurichten, wenn man alternativ schlicht die Konstanten anpassen könnte; daher suchte ich nach einer Möglichkeit, Werte zur Compile-Time zu injizieren, ähnlich dem Makro `include_bytes!` in Rust.

## Compile-Time-Variableninjektion

Die Anwendung ist unkompliziert.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Liegt ein Code wie der obige vor, kann die Injektion beim Build wie folgt vorgenommen werden.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Durch die Übergabe des Arguments über das ldflag wird der Variable `Foo` beim Build zur Compile-Time der Wert `bar` zugewiesen. Dies gestaltet sich äußerst einfach.

Existieren in einem Projekt mehrere Packages oder Variablen mit demselben Namen an verschiedenen Stellen, genügt es, **den Package-Pfad explizit anzugeben**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

In einem solchen Fall können die Werte wie folgt eindeutig differenziert injiziert werden:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Befinden sich mehrere Variablen im selben Package, lassen sich ebenfalls einfach zusätzliche Argumente übergeben.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

Die wesentlichen Merkmale sind folgende:

- **Die Variable muss nicht public sein**: Auch Variablen, die mit einem Kleinbuchstaben beginnen, können injiziert werden
- **Ausschließlich Unterstützung des Typs string**: Andere Datentypen werden nicht unterstützt

## Referenzen

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)