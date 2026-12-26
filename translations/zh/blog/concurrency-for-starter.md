---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Go 并发入门工具包
description: 介绍用于 Go 并发管理的 goroutine、channel、mutex 等多种工具与技术。
language: zh
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## 概述

### 简要介绍

Go 语言提供了诸多用于并发管理的工具。本文将介绍其中的一部分工具与技巧。

### goroutine 是什么？

goroutine 是 Go 语言所支持的一种新型并发模型。通常情况下，程序为同时执行多项任务，会向 OS 请求 OS thread，并按核心数量并行执行任务。而为了实现更小粒度的并发，则会在 userland 中创建 green thread，使单个 OS thread 内能够交替执行多个 green thread。然而，在 goroutine 的设计中，这种形式的 green thread 被进一步轻量化并提升了效率。此类 goroutine 相比 thread 占用更少的内存，并且其创建与切换速度也远快于 thread。

若要使用 goroutine，仅需使用 `go` 关键字即可。这使得开发者在编写程序的过程中，能够直观地将同步代码以异步方式执行。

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

该代码将简单地休眠 1 秒后输出 `Hello, World!` 的同步代码转换为异步流程。尽管当前示例较为简单，但在将较为复杂的同步代码转换为异步代码时，其可读性、可视化程度与可理解性均优于传统的 async await 或 promise 等方式。

不过，在许多情况下，若未能理解这种将同步代码简单地异步调用的流程以及类似 `fork & join` 的流程（类似分治法的流程），往往会编写出欠佳的 goroutine 代码。本文将针对此类情形，介绍若干应对方法与技术。

## 并发管理

### context

将 `context` 作为第一种管理技术加以介绍，或许会令人感到意外。然而在 Go 语言中，`context` 不仅具备简单的取消功能，在管理整个任务树方面亦发挥着极为出色的作用。考虑到部分读者可能尚不熟悉，以下将简要说明该 package。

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

上述代码利用 `context`，在 1 秒后输出 `Context is done!`。`context` 可通过 `Done()` method 确认是否已取消，并通过 `WithCancel`、`WithTimeout`、`WithDeadline`、`WithValue` 等 method 提供多种取消方式。

下面构造一个简单示例。假设各位为了获取某些数据，采用 `aggregator` 模式编写获取 `user`、`post`、`comment` 的代码，并且要求所有请求均须在 2 秒内完成，则可编写如下代码。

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

上述代码若未能在 2 秒内获取全部数据，则输出 `Timeout!`；若获取了全部数据，则输出 `All data is fetched!`。通过此种方式使用 `context`，即便在多个 goroutine 并行运行的程序中，亦能便捷地管理取消与超时。

与此相关的各类 context 函数与 method 可在 [godoc context](https://pkg.go.dev/context) 中查阅。希望读者能够掌握其基础用法并灵活运用。

### channel

#### unbuffered channel

`channel` 是用于 goroutine 之间通信的工具。`channel` 可通过 `make(chan T)` 创建，其中 `T` 为该 `channel` 所传递数据的类型。`channel` 可通过 `<-` 收发数据，并通过 `close` 关闭 `channel`。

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

上述代码利用 `channel` 输出 1 与 2。该代码仅展示了向 `channel` 发送与接收值的基础用法。然而 `channel` 所提供的功能远不止于此。首先来了解 `buffered channel` 与 `unbuffered channel`。在开始之前需要说明的是，上述示例为 `unbuffered channel`，向 channel 发送数据的行为与接收数据的行为必须同时发生。若二者未能同时进行，则可能引发 deadlock。

#### buffered channel

倘若上述代码并非简单的输出，而是执行繁重任务的两个进程，情况又将如何？如果第二个进程在读取并执行处理时发生长时间挂起，第一个进程亦将在该时间段内陷入阻塞。为避免此种情况，我们可以使用 `buffered channel`。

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

上述代码使用 `buffered channel` 输出 1 与 2。该代码借助 `buffered channel`，使得向 `channel` 发送数据的行为与接收数据的行为无需同时进行。如此为 channel 设置缓冲区后，便能获得对应长度的余量，从而避免因下游任务的影响而导致的任务延迟。

#### select

在处理多个 channel 时，使用 `select` 语法可以轻松实现 `fan-in` 结构。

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

上述代码创建了 3 个定期传递 1、2、3 的 channel，并使用 `select` 从 channel 接收值并予以输出。通过此种方式使用 `select`，即可在同时从多个 channel 接收数据的同时，按接收顺序即时处理数据。

#### for range

`channel` 可通过 `for range` 便捷地接收数据。将 `for range` 应用于 channel 时，每当该 channel 中有新数据传入即会执行一次循环体，而当 channel 关闭时循环终止。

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

上述代码利用 `channel` 输出 1 与 2。该代码使用 `for range`，每当 channel 有数据传入时便接收并输出数据，并在 channel 关闭时结束循环。

正如前文数次所述，该语法亦可用作简单的同步手段。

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

上述代码休眠 1 秒后输出 `Hello, World!`。该代码利用 `channel` 将同步代码转换为异步代码。通过此种方式使用 `channel`，不仅能够轻松将同步代码转换为异步代码，还可设定 `join` 点。

#### etc

1. 向 nil channel 发送或接收数据，可能导致无限等待并引发 deadlock。
2. 在 channel 关闭后向其发送数据，会触发 panic。
3. 即使不显式关闭 channel，GC 在回收时也会予以关闭。

### mutex

#### spinlock

`spinlock` 是一种通过循环持续尝试获取锁的同步方法。在 Go 语言中，可借助指针轻松实现 spinlock。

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

上述代码实现了 `spinlock` package。该代码使用 `sync/atomic` package 实现了 `SpinLock`。在 `Lock` method 中使用 `atomic.CompareAndSwapUintptr` 尝试加锁，在 `Unlock` method 中使用 `atomic.StoreUintptr` 释放锁。由于该方式不间断地尝试获取锁，在获得锁之前会持续消耗 CPU 资源，甚至可能陷入无限循环。因此，`spinlock` 宜用于简单同步或仅需短暂持锁的场景。

#### sync.Mutex

`mutex` 是用于 goroutine 之间同步的工具。`sync` package 提供的 `mutex` 包含 `Lock`、`Unlock`、`RLock`、`RUnlock` 等 method。`mutex` 可通过 `sync.Mutex` 创建，亦可使用 `sync.RWMutex` 实现读写锁。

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

在上述代码中，两个 goroutine 几乎同时访问同一个 `count` 变量。此时，若使用 `mutex` 将访问 `count` 变量的代码保护为 critical section，即可防止对 `count` 变量的并发访问。如此一来，无论该代码运行多少次，均会稳定地输出 `2`。

#### sync.RWMutex

`sync.RWMutex` 是一种能够区分使用读锁与写锁的 `mutex`。可通过 `RLock` 与 `RUnlock` method 加锁和释放读锁。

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

上述代码使用 `sync.RWMutex` 实现了 `ConcurrentMap`。该代码在 `Get` method 中加读锁，在 `Set` method 中加写锁，以安全地访问和修改 `data` map。之所以需要读锁，是因为在存在大量单纯读取操作的场景下，无需加写锁，仅加读锁即可允许多个 goroutine 同时执行读取操作。借此，在无需修改状态因而不必加写锁的情况下，仅使用读锁便可提升性能。

#### fakelock

`fakelock` 是一种实现 `sync.Locker` 的简易技巧。该结构体提供与 `sync.Mutex` 相同的 method，但实际上不执行任何操作。

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

上述代码实现了 `fakelock` package。该 package 实现了 `sync.Locker` 并提供 `Lock`、`Unlock` method，但实际上并不执行任何操作。至于为何需要此类代码，待有机会时再行阐述。

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` 是用于等待所有 goroutine 任务全部完成的工具。它提供 `Add`、`Done`、`Wait` method：通过 `Add` method 增加 goroutine 计数，通过 `Done` method 通知某 goroutine 任务已完成，并通过 `Wait` method 阻塞等待直至所有 goroutine 任务结束。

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

上述代码利用 `sync.WaitGroup` 让 100 个 goroutine 同时向变量 `c` 执行加法操作。该代码使用 `sync.WaitGroup` 等待所有 goroutine 执行完毕后，输出变量 `c` 累加后的值。若仅对少量任务执行 `fork & join`，单纯使用 channel 便已足够；但在需要对大量任务执行 `fork & join` 的情形下，使用 `sync.WaitGroup` 亦是良好的选择。

#### with slice

若与 slice 配合使用，`waitgroup` 便可成为无需加锁即可管理并发执行任务的优异工具。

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

上述代码仅使用 `waitgroup`，令各 goroutine 并发生成 10 个随机整数并存储至各自被分配的索引位置。该代码利用 `waitgroup` 等待所有 goroutine 结束后输出 `Done`。通过此种方式使用 `waitgroup`，既可使多个 goroutine 并发执行任务并在全部结束前以无锁方式存储数据，又可在任务结束后统一进行后续处理。

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` 是对 `sync.WaitGroup` 进行扩展的 package。与 `sync.WaitGroup` 不同的是，只要任一 goroutine 在执行过程中发生错误，`errgroup` 便会取消所有 goroutine 并返回该错误。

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

上述代码使用 `errgroup` 创建 10 个 goroutine，并在第 5 个 goroutine 中产生错误。此处刻意在第 5 个 goroutine 中触发错误，以演示发生错误时的行为。然而在实际应用中，可利用 `errgroup` 创建 goroutine，并针对各 goroutine 可能发生的错误执行相应的后续处理。

### once

这是用于确保某段代码仅执行一次的工具。可通过以下构造函数执行相关代码。

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` 仅用于保证对应函数在全局范围内恰好执行一次。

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

上述代码使用 `sync.OnceFunc` 输出 `Hello, World!`。该代码通过 `sync.OnceFunc` 创建 `once` 函数，即便多次调用 `once` 函数，`Hello, World!` 也仅会输出一次。

#### OnceValue

`OnceValue` 不仅保证对应函数在全局范围内仅执行一次，还会缓存该函数的返回值，并在后续再次调用时返回已保存的值。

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

上述代码使用 `sync.OnceValue` 将变量 `c` 递增 1。该代码通过 `sync.OnceValue` 创建 `once` 函数，即便多次调用 `once` 函数，变量 `c` 也仅递增一次，并始终返回 1。

#### OnceValues

`OnceValues` 的工作机制与 `OnceValue` 相同，但支持返回多个值。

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

上述代码使用 `sync.OnceValues` 将变量 `c` 递增 1。该代码通过 `sync.OnceValues` 创建 `once` 函数，即便多次调用 `once` 函数，变量 `c` 也仅递增一次，并始终返回 1。

### atomic

`atomic` package 提供原子操作功能。虽然 `atomic` package 提供了 `Add`、`CompareAndSwap`、`Load`、`Store`、`Swap` 等 method，但近年来更推荐使用 `Int64`、`Uint64`、`Pointer` 等类型。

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

这是前文出现过的示例。该代码使用 `atomic.Int64` 类型以原子方式递增变量 `c`。可通过 `Add` method 与 `Load` method 对变量执行原子递增与读取操作。此外，还可通过 `Store` method 存储值，通过 `Swap` method 交换值，以及通过 `CompareAndSwap` method 在比较符合条件后执行替换。

### cond

#### sync.Cond

`cond` package 提供条件变量。可通过 `sync.Cond` 创建条件变量，并提供 `Wait`、`Signal`、`Broadcast` 等 method。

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

上述代码利用 `sync.Cond` 等待变量 `ready` 变为 `true`。该代码通过 `sync.Cond` 等待 `ready` 变量变为 `true` 后，输出 `Ready!`。通过此种方式使用 `sync.Cond`，可令多个 goroutine 同时等待直至满足特定条件。

利用此机制可实现一个简单的 `queue`。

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

如此运用 `sync.Cond`，便可替代消耗大量 CPU 资源的 `spin-lock`，从而实现高效等待并在条件满足时恢复执行。

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

`semaphore` package 提供 semaphore（信号量）功能。可通过 `golang.org/x/sync/semaphore.Semaphore` 创建 semaphore，并提供 `Acquire`、`Release`、`TryAcquire` 等 method。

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

上述代码利用 `semaphore` 创建 semaphore，并通过 `Acquire` method 获取 semaphore，通过 `Release` method 释放 semaphore。该代码演示了如何使用 `semaphore` 执行获取与释放操作。

## 结语

基础内容至此便已足够。希望读者能够以本文内容为基础，理解如何利用 goroutine 管理并发，并能够将其应用于实际开发之中。衷心希望本文能对各位有所帮助。谢谢。
