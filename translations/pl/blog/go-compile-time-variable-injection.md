---
id: 1872edeaa3c5fc09a1eba338cf2b01b1
author: wHoIsDReAmer
title: 'Wstrzykiwanie zmiennych w czasie kompilacji w Go: wykorzystanie go build -ldflags -X'
description: Omawia sposób wstrzykiwania wartości zmiennych łańcuchowych w Go w czasie kompilacji bez zewnętrznych plików .env, poprzez określenie flagi linkera go build -ldflags "-X" oraz ścieżki symbolu pakietu.
language: pl
date: 2025-06-01T15:56:46.352281271Z
path: /blog/posts/compile-time-variable-injection-of-go-z5420556c
category: api
---

## Kontekst

Podczas pracy nad firmowym projektem poszukiwałem sposobu na wstrzykiwanie zmiennych w czasie kompilacji bez użycia pliku `.env`.
Uznałem, że takie rozwiązanie byłoby niezwykle wygodne, ponieważ wystarczyłby pojedynczy plik binarny, bez konieczności utrzymywania pliku `.env` ani wielu plików konfiguracyjnych.

Na początku szukałem narzędzia w rodzaju `go:generate` CLI, które generowałoby plik ze stałymi na podstawie `.env`, jednak nie znalazłem takiego rozwiązania.

Doszedłem jednak do wniosku, że w takiej sytuacji równie dobrze można byłoby po prostu modyfikować stałe bez zbędnego generowania kodu; dlatego poszukałem mechanizmu pozwalającego wstrzykiwać wartości w czasie kompilacji, podobnego do makra `include_bytes!` w języku Rust.

## Wstrzykiwanie zmiennych w czasie kompilacji

Sposób użycia jest prosty.

```go
package main

import "fmt"

var Foo string

func main() {
    fmt.Println(Foo)
}
```

Mając powyższy kod, podczas budowania można wstrzyknąć wartość w następujący sposób.

```bash
go build -ldflags="-X 'main.Foo=bar'"
```

Przekazanie argumentu za pomocą flagi `ldflags` powoduje wstrzyknięcie wartości `bar` do zmiennej `Foo` w czasie kompilacji podczas budowania. Jest to niezwykle proste.

Jeżeli w projekcie występuje kilka pakietów lub zmiennych o tej samej nazwie w różnych miejscach, należy **jawnie określić ścieżkę pakietu**.

```go
// github.com/myproject/config/config.go
package config

var Version string

// github.com/myproject/internal/config/config.go
package config

var BuildTime string
```

W takim przypadku zmienne można rozróżnić i wstrzyknąć w następujący sposób:

```bash
go build -ldflags="-X 'github.com/myproject/config.Version=v1.0.0' -X 'github.com/myproject/internal/config.BuildTime=2025-05-27'"
```

Jeżeli w tym samym pakiecie znajduje się wiele zmiennych, wystarczy przekazać dodatkowe argumenty.

```bash
go build -ldflags="-X 'main.Version=v1.0.0' -X 'main.BuildTime=2025-05-27' -X 'main.GitCommit=abc123'"
```

Najważniejsze cechy tego mechanizmu to:

- **Zmienna nie musi być public**: możliwe jest również wstrzykiwanie wartości do zmiennych rozpoczynających się małą literą.
- **Obsługiwany jest wyłącznie typ string**: inne typy danych nie są obsługiwane.

## Bibliografia

- [https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build](https://stackoverflow.com/questions/47509272/how-to-set-package-variable-using-ldflags-x-in-golang-build)