---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Pacote Inicial de Concorrência em Go
description: Apresentamos diversas ferramentas e técnicas para o gerenciamento de concorrência em Go, tais como goroutine, channel e mutex.
language: pt
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Visão Geral

### Breve Introdução

A linguagem Go dispõe de diversas ferramentas voltadas ao gerenciamento de concorrência. Neste artigo, apresentaremos algumas dessas ferramentas e técnicas.

### goroutine?

A goroutine constitui uma nova forma de modelo de concorrência suportada pela linguagem Go. Em geral, para executar múltiplas tarefas simultaneamente, um programa solicita OS threads ao sistema operacional e executa as tarefas em paralelo de acordo com o número de núcleos. Além disso, para realizar concorrência em unidades menores, criam-se green threads no espaço de usuário (userland), permitindo que diversas green threads alternem sua execução dentro de uma única OS thread. Todavia, no caso das goroutines, esse formato de green thread foi tornado ainda menor e mais eficiente. Tais goroutines consomem menos memória do que threads convencionais e podem ser criadas e alternadas com maior rapidez.

Para utilizar uma goroutine, basta empregar a palavra-chave `go`. Isso permite que, durante a escrita do programa, código síncrono seja executado de forma assíncrona de maneira intuitiva.

```go
package main

import (
    "fmt"
    "time"
)

func main() {
    ch := make(chan struct{})
    go func() {
        defer close(ch)
        time.Sleep(1 * time.Second)
        fmt.Println("Hello, World!")
    }()

    fmt.Println("Waiting for goroutine...")
    for range ch {}
}
```

Este código converte um trecho síncrono simples, que aguarda 1 segundo e imprime `Hello, World!`, em um fluxo assíncrono. Embora o exemplo atual seja elementar, ao transformar códigos ligeiramente mais complexos de síncronos para assíncronos, a legibilidade, a visibilidade e a compreensão do código tornam-se superiores às de abordagens tradicionais como async await ou promise.

Contudo, em muitos casos, na ausência de compreensão sobre o fluxo de invocação simplesmente assíncrona desse código síncrono e sobre fluxos como `fork & join` (semelhante à estratégia de divisão e conquista), acabam sendo produzidos códigos com goroutines inadequados. Neste artigo, apresentaremos alguns métodos e técnicas que podem prevenir tais situações.

## Gerenciamento de Concorrência

### context

Pode parecer surpreendente que `context` apareça como a primeira técnica de gerenciamento. No entanto, na linguagem Go, `context` transcende a simples funcionalidade de cancelamento, desempenhando um papel excelente no gerenciamento de toda a árvore de tarefas. Para aqueles que ainda não o conhecem, explicaremos brevemente o referido pacote.

```go
package main

func main() {
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    go func() {
        <-ctx.Done()
        fmt.Println("Context is done!")
    }()

    time.Sleep(1 * time.Second)

    cancel()

    time.Sleep(1 * time.Second)
}
```

O código acima utiliza `context` para imprimir `Context is done!` após 1 segundo. O `context` permite verificar a ocorrência de cancelamento por meio do método `Done()` e oferece diversos mecanismos de cancelamento por meio de métodos como `WithCancel`, `WithTimeout`, `WithDeadline` e `WithValue`.

Construamos um exemplo simples. Suponha que esteja sendo escrito um código que utiliza o padrão `aggregator` para obter dados de `user`, `post` e `comment`. Caso todas as requisições devam ser concluídas em até 2 segundos, é possível escrever o código da seguinte maneira.

```go
package main

func main() {
    ctx, cancel := context.WithTimeout(context.Background(), 2 * time.Second)
    defer cancel()

    ch := make(chan struct{})
    go func() {
        defer close(ch)
        user := getUser(ctx)
        post := getPost(ctx)
        comment := getComment(ctx)

        fmt.Println(user, post, comment)
    }()

    select {
    case <-ctx.Done():
        fmt.Println("Timeout!")
    case <-ch:
        fmt.Println("All data is fetched!")
    }
}
```

O código acima imprime `Timeout!` caso não consiga obter todos os dados em 2 segundos, e imprime `All data is fetched!` quando todos os dados são obtidos. Ao utilizar `context` dessa maneira, torna-se simples gerenciar cancelamentos e timeouts mesmo em códigos nos quais diversas goroutines operam simultaneamente.

Diversas funções e métodos relacionados a context podem ser consultados em [godoc context](https://pkg.go.dev/context). Recomenda-se o estudo dos elementos básicos para que possam ser utilizados com facilidade.

### channel

#### unbuffered channel

Um `channel` é uma ferramenta destinada à comunicação entre goroutines. Ele pode ser criado mediante `make(chan T)`, em que `T` representa o tipo de dado que o referido `channel` transmitirá. É possível enviar e receber dados por meio de `<-` e encerrar o `channel` com `close`.

```go
package main

func main() {
    ch := make(chan int)
    go func() {
        ch <- 1
        ch <- 2
        close(ch)
    }()

    for i := range ch {
        fmt.Println(i)
    }
}
```

O código acima utiliza um `channel` para imprimir os valores 1 e 2. Neste exemplo, demonstra-se apenas o envio e o recebimento simples de valores em um `channel`. Todavia, o `channel` oferece funcionalidades muito mais amplas. Primeiramente, examinaremos `buffered channel` e `unbuffered channel`. Antes de prosseguir, convém salientar que o exemplo escrito acima emprega um `unbuffered channel`, no qual as operações de envio e de recebimento de dados devem ocorrer simultaneamente. Caso tais operações não ocorram de forma simultânea, poderá ocorrer um deadlock.

#### buffered channel

E se o código acima não representasse uma simples impressão, mas sim dois processos que executam tarefas pesadas? Se o segundo processo realizasse a leitura e o processamento e sofresse um bloqueio prolongado, o primeiro processo também permaneceria interrompido durante todo esse período. Para prevenir tal situação, podemos utilizar um `buffered channel`.

```go
package main

func main() {
    ch := make(chan int, 2)
    go func() {
        ch <- 1
        ch <- 2
        close(ch)
    }()

    for i := range ch {
        fmt.Println(i)
    }
}
```

O código acima utiliza um `buffered channel` para imprimir 1 e 2. Mediante o emprego do `buffered channel`, eliminou-se a exigência de que as operações de envio e de recebimento de dados no `channel` ocorram simultaneamente. Ao dotar o canal de um buffer, cria-se uma margem correspondente ao seu comprimento, o que evita atrasos decorrentes da influência de tarefas subsequentes.

#### select

Ao lidar com múltiplos canais, a utilização da sintaxe `select` permite implementar com facilidade uma estrutura `fan-in`.

```go
package main

import (
    "fmt"
    "time"
)

func main() {
    ch1 := make(chan int, 10)
    ch2 := make(chan int, 10)
    ch3 := make(chan int, 10)

    go func() {
        for {
            ch1 <- 1
            time.Sleep(1 * time.Second)
        }
    }()
    go func() {
        for {
            ch2 <- 2
            time.Sleep(2 * time.Second)
        }
    }()
    go func() {
        for {
            ch3 <- 3
            time.Sleep(3 * time.Second)
        }
    }()

    for i := 0; i < 3; i++ {
        select {
        case v := <-ch1:
            fmt.Println(v)
        case v := <-ch2:
            fmt.Println(v)
        case v := <-ch3:
            fmt.Println(v)
        }
    }
}
```

O código acima cria três canais que transmitem periodicamente os valores 1, 2 e 3, e utiliza `select` para receber e imprimir os valores provenientes desses canais. Ao empregar `select` dessa maneira, é possível receber dados simultaneamente de múltiplos canais e processá-los à medida que chegam.

#### for range

Um `channel` permite o recebimento simplificado de dados mediante a utilização de `for range`. Quando `for range` é aplicado a um canal, o laço é executado toda vez que um novo dado é inserido nesse canal e encerrado quando o canal é fechado.

```go
package main

func main() {
    ch := make(chan int)
    go func() {
        ch <- 1
        ch <- 2
        close(ch)
    }()

    for i := range ch {
        fmt.Println(i)
    }
}
```

O código acima utiliza um `channel` para imprimir 1 e 2. Neste trecho, `for range` recebe e imprime cada dado assim que este é inserido no canal. Em seguida, quando o canal é fechado, o laço é encerrado.

Conforme demonstrado anteriormente, essa sintaxe também pode ser empregada como um meio simples de sincronização.

```go
package main

func main() {
    ch := make(chan struct{})
    go func() {
        defer close(ch)
        time.Sleep(1 * time.Second)
        fmt.Println("Hello, World!")
    }()

    fmt.Println("Waiting for goroutine...")
    for range ch {}
}
```

O código acima aguarda 1 segundo e imprime `Hello, World!`. Neste exemplo, o `channel` foi utilizado para transformar código síncrono em assíncrono. Ao empregar `channel` dessa forma, é possível converter facilmente código síncrono em assíncrono e estabelecer um ponto de `join`.

#### etc

1. Enviar ou receber dados em um nil channel pode resultar em um laço infinito e provocar um deadlock.
2. Enviar dados após o fechamento de um canal provoca um panic.
3. Mesmo que o canal não seja explicitamente fechado, o GC realiza o fechamento ao coletá-lo.

### mutex

#### spinlock

Um `spinlock` é um método de sincronização que tenta continuamente adquirir um lock dentro de um laço de repetição. Na linguagem Go, é possível implementar facilmente um spinlock utilizando ponteiros.

```go
package spinlock

import (
    "runtime"
    "sync/atomic"
)

type SpinLock struct {
    lock uintptr
}

func (s *SpinLock) Lock() {
    for !atomic.CompareAndSwapUintptr(&s.lock, 0, 1) {
        runtime.Gosched()
    }
}

func (s *SpinLock) Unlock() {
    atomic.StoreUintptr(&s.lock, 0)
}

func NewSpinLock() *SpinLock {
    return &SpinLock{}
}
```

O código acima implementa o pacote `spinlock`. Nele, o pacote `sync/atomic` é utilizado para construir `SpinLock`. No método `Lock`, emprega-se `atomic.CompareAndSwapUintptr` para tentar adquirir o lock, enquanto no método `Unlock`, utiliza-se `atomic.StoreUintptr` para liberá-lo. Como essa abordagem tenta obter o lock ininterruptamente, a CPU continua sendo consumida até que o lock seja obtido, podendo levar a um laço infinito. Portanto, recomenda-se utilizar `spinlock` apenas para sincronizações simples ou por curtos períodos de tempo.

#### sync.Mutex

O `mutex` é uma ferramenta destinada à sincronização entre goroutines. Fornecido pelo pacote `sync`, o `mutex` disponibiliza métodos como `Lock`, `Unlock`, `RLock` e `RUnlock`. Um `mutex` pode ser criado com `sync.Mutex`, sendo também possível empregar `sync.RWMutex` para locks de leitura e escrita.

```go
package main

import (
    "sync"
)

func main() {
    var mu sync.Mutex
    var count int

    go func() {
        mu.Lock()
        count++
        mu.Unlock()
    }()

    mu.Lock()
    count++
    mu.Unlock()

    println(count)
}
```

No código acima, duas goroutines acessam quase simultaneamente a mesma variável `count`. Ao utilizar um `mutex` para transformar o trecho de acesso à variável `count` em uma região crítica, impede-se o acesso concorrente à referida variável. Dessa forma, independentemente de quantas vezes o código seja executado, ele imprimirá sempre o valor `2`.

#### sync.RWMutex

`sync.RWMutex` é um `mutex` que permite distinguir entre lock de leitura e lock de escrita. Os métodos `RLock` e `RUnlock` são utilizados para adquirir e liberar o lock de leitura.

```go
package cmap

import (
    "sync"
)

type ConcurrentMap[K comparable, V any] struct {
    sync.RWMutex
    data map[K]V
}

func (m *ConcurrentMap[K, V]) Get(key K) (V, bool) {
    m.RLock()
    defer m.RUnlock()

    value, ok := m.data[key]
    return value, ok
}

func (m *ConcurrentMap[K, V]) Set(key K, value V) {
    m.Lock()
    defer m.Unlock()

    m.data[key] = value
}
```

O código acima implementa `ConcurrentMap` utilizando `sync.RWMutex`. Nele, aplica-se um lock de leitura no método `Get` e um lock de escrita no método `Set`, assegurando acesso e modificação seguros do mapa `data`. A necessidade do lock de leitura reside no fato de que, em cenários com muitas operações simples de leitura, aplicar apenas o lock de leitura, sem bloquear para escrita, permite que múltiplas goroutines executem leituras simultaneamente. Com isso, quando não há alteração de estado que exija um lock de escrita, obtém-se ganho de desempenho ao utilizar apenas o lock de leitura.

#### fakelock

`fakelock` é um artifício simples que implementa `sync.Locker`. Essa estrutura fornece os mesmos métodos de `sync.Mutex`, mas não executa nenhuma operação real.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

O código acima implementa o pacote `fakelock`. Esse pacote implementa `sync.Locker` e disponibiliza os métodos `Lock` e `Unlock`, embora não realize nenhuma ação efetiva. Quando houver oportunidade, explicaremos por que tal código se faz necessário.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` é uma ferramenta que aguarda a conclusão de todas as tarefas executadas por goroutines. Ela disponibiliza os métodos `Add`, `Done` e `Wait`: `Add` incrementa a quantidade de goroutines, `Done` sinaliza o término do trabalho de uma goroutine e `Wait` aguarda até que todas as goroutines tenham finalizado suas tarefas.

```go
package main

import (
    "sync"
    "sync/atomic"
)

func main() {
    wg := sync.WaitGroup{}
    c := atomic.Int64{}

    for i := 0; i < 100 ; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            c.Add(1)
        }()
    }

    wg.Wait()
    println(c.Load())
}
```

O código acima utiliza `sync.WaitGroup` para que 100 goroutines incrementem simultaneamente a variável `c`. Após aguardar o término de todas as goroutines por meio de `sync.WaitGroup`, o programa imprime o valor acumulado em `c`. Quando se realiza o `fork & join` de apenas algumas tarefas simples, o uso exclusivo de canais pode ser suficiente; contudo, para um grande volume de tarefas em `fork & join`, o emprego de `sync.WaitGroup` constitui uma excelente alternativa.

#### with slice

Quando utilizado em conjunto com slices, o `waitgroup` pode tornar-se uma excelente ferramenta sem locks para o gerenciamento de tarefas em execução concorrente.

```go
package main

import (
	"fmt"
	"sync"
    "rand"
)

func main() {
	var wg sync.WaitGroup
	arr := [10]int{}

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			arr[id] = rand.Intn(100)
		}(i)
	}

	wg.Wait()
	fmt.Println("Done")

    for i, v := range arr {
        fmt.Printf("arr[%d] = %d\n", i, v)
    }
}
```

O código acima utiliza exclusivamente `waitgroup` para que cada goroutine gere simultaneamente 10 inteiros aleatórios e os armazene nos índices atribuídos. Após aguardar a conclusão de todas as goroutines por meio de `waitgroup`, o código imprime `Done`. Ao utilizar `waitgroup` dessa maneira, múltiplas goroutines podem executar tarefas simultaneamente e armazenar dados sem locks até o término de todas as execuções, permitindo realizar um pós-processamento em lote após a conclusão do trabalho.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` é um pacote que estende `sync.WaitGroup`. Diferentemente de `sync.WaitGroup`, o `errgroup` cancela todas as goroutines e retorna o erro caso qualquer uma das tarefas falhe.

```go
package main

import (
    "context"
    "fmt"
    "golang.org/x/sync/errgroup"
)

func main() {
    g, ctx := errgroup.WithContext(context.Background())
    _ = ctx

    for i := 0; i < 10; i++ {
        i := i
        g.Go(func() error {
            if i == 5 {
                return fmt.Errorf("error")
            }
            return nil
        })
    }

    if err := g.Wait(); err != nil {
        fmt.Println(err)
    }
}
```

O código acima utiliza `errgroup` para criar 10 goroutines e gerar um erro na quinta goroutine. O erro foi provocado intencionalmente na quinta goroutine para ilustrar o comportamento diante de falhas. No uso prático, entretanto, deve-se empregar `errgroup` para criar as goroutines e realizar diversos tratamentos posteriores caso ocorram erros em qualquer uma delas.

### once

Trata-se de uma ferramenta destinada a executar um trecho de código apenas uma única vez. É possível executar o código correspondente por meio dos construtores abaixo.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` simplesmente garante que a função especificada seja executada uma única vez em todo o programa.

```go
package main

import "sync"

func main() {
    once := sync.OnceFunc(func() {
        println("Hello, World!")
    })

    once()
    once()
    once()
    once()
    once()
}
```

O código acima utiliza `sync.OnceFunc` para imprimir `Hello, World!`. Ao criar a função `once` por meio de `sync.OnceFunc`, mesmo que ela seja invocada diversas vezes, `Hello, World!` será impresso apenas uma vez.

#### OnceValue

`OnceValue` não apenas garante que a função seja executada uma única vez, como também armazena o seu valor de retorno para devolvê-lo em invocações subsequentes.

```go
package main

import "sync"

func main() {
    c := 0
    once := sync.OnceValue(func() int {
        c += 1
        return c
    })

    println(once())
    println(once())
    println(once())
    println(once())
    println(once())
}
```

O código acima utiliza `sync.OnceValue` para incrementar a variável `c` em 1. Ao criar a função `once` com `sync.OnceValue`, mesmo após múltiplas chamadas, a variável `c` é incrementada apenas uma vez e o valor 1 é sempre retornado.

#### OnceValues

`OnceValues` funciona de maneira idêntica a `OnceValue`, mas permite o retorno de múltiplos valores.

```go
package main

import "sync"

func main() {
    c := 0
    once := sync.OnceValues(func() (int, int) {
        c += 1
        return c, c
    })

    a, b := once()
    println(a, b)
    a, b = once()
    println(a, b)
    a, b = once()
    println(a, b)
    a, b = once()
    println(a, b)
    a, b = once()
    println(a, b)
}
```

O código acima utiliza `sync.OnceValues` para incrementar a variável `c` em 1. Ao criar a função `once` com `sync.OnceValues`, mesmo após múltiplas chamadas, a variável `c` é incrementada apenas uma vez e o valor 1 é retornado.

### atomic

O pacote `atomic` disponibiliza operações atômicas. Embora ofereça métodos como `Add`, `CompareAndSwap`, `Load`, `Store` e `Swap`, recomenda-se recentemente a utilização de tipos como `Int64`, `Uint64` e `Pointer`.

```go
package main

import (
    "sync"
    "sync/atomic"
)

func main() {
    wg := sync.WaitGroup{}
    c := atomic.Int64{}

    for i := 0; i < 100 ; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            c.Add(1)
        }()
    }

    wg.Wait()
    println(c.Load())
}
```

Trata-se do mesmo exemplo apresentado anteriormente. O código utiliza o tipo `atomic.Int64` para incrementar de maneira atômica a variável `c`. Os métodos `Add` e `Load` permitem incrementar e ler a variável atomicamente. Além disso, o método `Store` permite armazenar valores, `Swap` realiza a substituição de valores e `CompareAndSwap` compara o valor atual e efetua a substituição caso a condição seja satisfeita.

### cond

#### sync.Cond

O pacote `cond` fornece variáveis de condição. Ele pode ser criado mediante `sync.Cond` e disponibiliza os métodos `Wait`, `Signal` e `Broadcast`.

```go
package main

import (
    "sync"
)

func main() {
    c := sync.NewCond(&sync.Mutex{})
    ready := false

    go func() {
        c.L.Lock()
        ready = true
        c.Signal()
        c.L.Unlock()
    }()

    c.L.Lock()
    for !ready {
        c.Wait()
    }
    c.L.Unlock()

    println("Ready!")
}
```

O código acima utiliza `sync.Cond` para aguardar até que a variável `ready` assuma o valor `true`. Somente após a condição ser satisfeita, o programa imprime `Ready!`. Dessa maneira, `sync.Cond` permite que múltiplas goroutines aguardem simultaneamente até que uma determinada condição seja atendida.

Aproveitando esse recurso, é possível implementar uma `queue` simples.

```go
package queue

import (
    "sync"
    "sync/atomic"
)

type Node[T any] struct {
    Value T
    Next  *Node[T]
}

type Queue[T any] struct {
    sync.Mutex
    Cond *sync.Cond
    Head *Node[T]
    Tail *Node[T]
    Len  int
}

func New[T any]() *Queue[T] {
    q := &Queue[T]{}
    q.Cond = sync.NewCond(&q.Mutex)
    return q
}

func (q *Queue[T]) Push(value T) {
    q.Lock()
    defer q.Unlock()

    node := &Node[T]{Value: value}
    if q.Len == 0 {
        q.Head = node
        q.Tail = node
    } else {
        q.Tail.Next = node
        q.Tail = node
    }
    q.Len++
    q.Cond.Signal()
}

func (q *Queue[T]) Pop() T {
    q.Lock()
    defer q.Unlock()

    for q.Len == 0 {
        q.Cond.Wait()
    }

    node := q.Head
    q.Head = q.Head.Next
    q.Len--
    return node.Value
}
```

Desse modo, ao empregar `sync.Cond`, em vez de consumir elevada capacidade da CPU com um `spin-lock`, é possível aguardar de forma eficiente e retomar a execução assim que a condição for satisfeita.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

O pacote `semaphore` fornece semáforos. Ele pode ser criado por meio de `golang.org/x/sync/semaphore.Semaphore` e disponibiliza os métodos `Acquire`, `Release` e `TryAcquire`.

```go
package main

import (
    "context"
    "fmt"
    "golang.org/x/sync/semaphore"
)

func main() {
    s := semaphore.NewWeighted(1)

    if s.TryAcquire(1) {
        fmt.Println("Acquired!")
    } else {
        fmt.Println("Not Acquired!")
    }

    s.Release(1)
}
```

O código acima cria um semáforo utilizando `semaphore`, adquire o semáforo por meio do método `Acquire` e o libera mediante o método `Release`. Este trecho demonstra como adquirir e liberar um semáforo utilizando `semaphore`.

## Conclusão

O conteúdo básico apresentado até aqui deve ser suficiente. Esperamos que, com base neste artigo, seja possível compreender e aplicar na prática o gerenciamento de concorrência por meio de goroutines. Esperamos que este artigo tenha sido útil. Obrigado.
