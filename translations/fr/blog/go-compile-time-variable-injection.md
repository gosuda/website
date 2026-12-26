---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Injection de variables au compile-time en Go : utilisation de go build -ldflags -X'
description: Explique comment injecter des valeurs dans des variables string en Go au moment de la compilation en spécifiant le linker flag go build -ldflags "-X" et le chemin de symbole du package, sans fichier .env externe.
language: fr
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Contexte

Alors que je travaillais récemment sur un projet professionnel, j’ai cherché s’il existait un moyen d’injecter des variables au moment de la compilation sans recourir à un fichier `.env`.
J’ai pensé que cela serait particulièrement pratique, car un seul binaire suffirait alors, sans fichier `.env` ni multiples fichiers de configuration.

Dans un premier temps, j’ai cherché un outil tel qu’une CLI `go:generate` capable de générer un fichier de constantes à partir d’un fichier `.env`, mais je n’en ai trouvé aucun.

Cependant, dans ce cas, il suffirait de modifier directement les constantes sans s’embarrasser d’une étape de génération ; j’ai donc recherché une méthode permettant d’injecter des valeurs au moment de la compilation, à l’instar de la macro `include_bytes!` en Rust.

## Injection de variables au compile-time

Son utilisation est simple.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Avec le code ci-dessus, vous pouvez injecter une valeur lors de la compilation de la manière suivante.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Lorsque l’argument est transmis via ldflags, la valeur `bar` est injectée dans la variable `Foo` au moment de la compilation. C’est tout simple.

Si plusieurs packages ou variables portent le même nom dans un projet, **il suffit de spécifier le chemin complet du package**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

Dans un tel cas, vous pouvez les distinguer et injecter les valeurs comme suit :

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Lorsqu’un même package comporte plusieurs variables, il suffit de transmettre des arguments supplémentaires.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

Les caractéristiques sont les suivantes :

- **La variable n’a pas besoin d’être public** : les variables commençant par une lettre minuscule peuvent également recevoir une injection
- **Seul le type string est pris en charge** : les autres types ne sont pas pris en charge

## Référence

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)