---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Go Compile-Time Variable Injection: Utilizing go build -ldflags -X'
description: Covers how to inject values into Go string variables at compile time by specifying the go build -ldflags "-X" linker flag and package symbol path without external .env files.
language: en
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Background

While working on a corporate project, I investigated whether there existed a method to inject variables at compile time without a .env file.
I reasoned that this approach would be considerably convenient, as it would require only a single binary without a `.env` file or multiple configuration files.

Initially, I searched for a tool such as a `go:generate` CLI that generates a constants file based on a `.env` file, but none was available.

However, if code generation were to be used, one might as well modify the constants directly without the inconvenience of running a generator; consequently, I sought a method to inject values at compile time comparable to the `include_bytes!` macro in Rust.

## Compile-Time Variable Injection

The usage is straightforward.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Given the code above, the value can be injected during the build as follows.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

When the argument is passed via ldflags, the value `bar` is injected into the `Foo` variable at compile time during the build. It is straightforward.

If multiple packages or variables share the same name within a project, **specify the package path explicitly**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

In such a case, the variables can be distinguished and injected as follows:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

When multiple variables reside in the same package, one may simply pass additional arguments.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

The notable characteristics are as follows:

- **Variables do not need to be public**: Variables beginning with a lowercase letter can also be injected
- **Only the string type is supported**: Other types are not supported

## References

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)
