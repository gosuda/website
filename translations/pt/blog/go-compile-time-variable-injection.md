---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Injeção de Variáveis em Tempo de Compilação em Go: Utilizando go build -ldflags -X'
description: Aborda como injetar valores em variáveis string em Go em tempo de compilação especificando a flag do linker go build -ldflags "-X" e o caminho do símbolo do pacote, sem arquivos .env externos.
language: pt
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Contexto

Ao trabalhar em um projeto empresarial recentemente, investiguei se havia uma maneira de injetar variáveis em tempo de compilação sem recorrer a um arquivo `.env`.
Considerei que isso seria extremamente conveniente, pois exigiria apenas um único arquivo, dispensando `.env` ou múltiplos arquivos de configuração.

Inicialmente, procurei algo semelhante a uma CLI baseada em `go:generate` que gerasse um arquivo de constantes a partir de um `.env`, mas não encontrei nenhuma solução adequada.

Contudo, se fosse para seguir essa abordagem, seria mais simples editar diretamente as constantes, sem a necessidade trabalhosa de geração de código; por isso, busquei uma maneira de injetar valores em tempo de compilação, de modo análogo à macro `include_bytes!` em Rust.

## Injeção de Variáveis em Tempo de Compilação

O uso é simples.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Dado o código acima, é possível injetar o valor durante o build da seguinte forma.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Ao passar o argumento via ldflag, o valor `bar` é injetado na variável `Foo` em tempo de compilação durante o build. É simples assim.

Caso o projeto possua pacotes ou variáveis com o mesmo nome em múltiplos locais, basta **especificar o caminho completo do pacote**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

Nesse cenário, é possível distingui-los e injetar os valores da seguinte maneira:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Quando há múltiplas variáveis no mesmo pacote, basta fornecer argumentos adicionais.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

As principais características são as seguintes:

- **A variável não precisa ser public**: variáveis iniciadas com letra minúscula também podem receber injeção
- **Suporte restrito ao tipo string**: outros tipos não são suportados

## Referências

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)
