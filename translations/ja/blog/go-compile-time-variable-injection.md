---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Go compile-time 変数注入: go build -ldflags -X の活用法'
description: 外部の .env file を用いずに、go build -ldflags "-X" linker flag および package symbol path を指定して compile-time に Go の string 変数値を注入する方法を解説する。
language: ja
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## 背景

今回、社内の project 作業を進めるにあたり、`.env` を用いずに compile-time に変数を注入する方法が存在するかを調査した。
この手法であれば、`.env` や複数の config file を必要とせず単一の file のみで完結するため、極めて利便性が高いと考えたためである。

まず最初に検討したのは、`.env` を基に定数 file を生成する `go:generate` CLI のような仕組みであったが、適切なものは見当たらなかった。

しかし、その程度であれば定数（constants）を直接修正すればよく、煩雑な生成処理まで行う必要はなかったため、Rust における `include_bytes!` macro のように compile-time に値を注入できる方法を模索した。

## Compile-time 変数注入

使用方法は簡潔である。

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

上記のような code がある場合、build 時に以下のように注入することができる。

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

`ldflag` で引数を渡すと、build 時の compile-time に `Foo` 変数へ `bar` の値が注入される。非常に簡明である。

もし project 内で同名の package や変数が複数箇所に存在する場合は、**package path を明示する**必要がある。

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

このような場合、以下のように区別して注入することができる:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

同一の package 内に複数の変数が存在する場合も、同様に追加の引数を渡すだけでよい。

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

主な特徴は以下の通りである:

- **変数が public である必要はない**: 小文字で始まる変数にも注入可能である
- **string 型のみを support**: 他の型は support されない

## 参照

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)