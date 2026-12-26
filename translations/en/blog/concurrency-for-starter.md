---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Go Concurrency Starter Pack
description: Introduces various tools and techniques for Go concurrency management, including goroutines, channels, and mutexes.
language: en
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Overview

### Brief Introduction

The Go language provides numerous tools for concurrency management. In this article, several of these tools and techniques will be introduced.

### Goroutine?

A goroutine is a new form of concurrency model supported by the Go language. In general, a program obtains OS threads from the OS to perform multiple tasks concurrently, executing tasks in parallel up to the number of cores. To achieve concurrency at a smaller granularity, green threads are created in userland so that multiple green threads take turns executing tasks within a single OS thread. In the case of goroutines, however, this form of green thread has been made even smaller and more efficient. Such goroutines consume less memory than threads and can be created and switched more rapidly than threads.

To use a goroutine, one simply uses the `go` keyword. This allows synchronous code to be intuitively executed as asynchronous code during the process of writing a program.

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

This code simply converts synchronous code that sleeps for 1 second and then prints `Hello, World!` into an asynchronous flow. Although the present example is simple, when slightly more complex code is converted from synchronous code to asynchronous code, the readability, visibility, and comprehensibility of the code become superior to conventional approaches such as async await or promise.

However, in many cases, poor goroutine code is produced when one fails to understand the difference between a flow that simply invokes synchronous code asynchronously and a flow such as `fork & join` (a flow analogous to divide and conquer). Several methods and techniques to prepare for such cases will be introduced in this article.

## Concurrency Management

### context

It may be surprising that `context` appears as the first management technique. However, in the Go language, `context` goes beyond mere cancellation functionality and plays an exemplary role in managing the entire task tree. For those who are unfamiliar with it, this package will be briefly explained.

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

The code above uses `context` to print `Context is done!` after 1 second. `context` enables checking whether cancellation has occurred through the `Done()` method, and provides various cancellation methods through functions such as `WithCancel`, `WithTimeout`, `WithDeadline`, and `WithValue`.

Let us construct a simple example. Suppose you are writing code that uses the `aggregator` pattern to retrieve `user`, `post`, and `comment` in order to fetch certain data. If all requests must be completed within 2 seconds, it can be written as follows.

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

The code above prints `Timeout!` if all data is not fetched within 2 seconds, and prints `All data is fetched!` if all data is retrieved. By using `context` in this manner, cancellation and timeouts can be easily managed even in code where multiple goroutines are operating.

Various related context functions and methods can be verified at [godoc context](https://pkg.go.dev/context). It is hoped that you will study the simpler ones and become comfortable using them.

### channel

#### unbuffered channel

A `channel` is a tool for communication between goroutines. A `channel` can be created with `make(chan T)`. Here, `T` is the type of data that the given `channel` will transmit. Data can be sent and received through a `channel` using `<-`, and the `channel` can be closed with `close`.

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

The code above uses a `channel` to print 1 and 2. This code merely demonstrates sending values to and receiving values from a `channel`. However, `channel` provides more functionality than this. First, let us examine `buffered channel` and `unbuffered channel`. Before beginning, the example written above is an `unbuffered channel`, in which the action of sending data to the channel and the action of receiving data must occur simultaneously. If these actions do not occur simultaneously, a deadlock may occur.

#### buffered channel

What if the code above were not a simple print operation, but two processes performing heavy tasks? If the second process reads data and hangs for an extended period while processing it, the first process will also be blocked for that duration. To prevent such situations, we can use a `buffered channel`.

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

The code above uses a `buffered channel` to print 1 and 2. In this code, a `buffered channel` is used so that the action of sending data to the `channel` and the action of receiving data do not need to occur simultaneously. Placing a buffer in the channel in this manner provides slack equal to that length, thereby preventing task delays caused by the influence of downstream operations.

#### select

When handling multiple channels, a `fan-in` structure can be easily implemented by using the `select` syntax.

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

The code above creates three channels that periodically transmit 1, 2, and 3, and uses `select` to receive and print values from the channels. By using `select` in this manner, data can be received from multiple channels concurrently and processed as soon as each value is received from a channel.

#### for range

A `channel` can easily receive data using `for range`. When `for range` is applied to a channel, it executes each time data is added to that channel, and it terminates the loop when the channel is closed.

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

The code above uses a `channel` to print 1 and 2. In this code, `for range` is used to receive and print data each time data is added to the channel. Then, when the channel is closed, the loop terminates.

As written several times above, this syntax can also be used as a simple synchronization mechanism.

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

The code above sleeps for 1 second and then prints `Hello, World!`. In this code, a `channel` is used to convert synchronous code into asynchronous code. By using a `channel` in this manner, synchronous code can be easily converted into asynchronous code, and a `join` point can be established.

#### etc

1. If data is sent to or received from a nil channel, it may enter an infinite loop and cause a deadlock.
2. If data is sent to a channel after it has been closed, a panic occurs.
3. Even if a channel is not explicitly closed, the GC closes the channel when collecting it.

### mutex

#### spinlock

A `spinlock` is a synchronization method that continuously attempts to acquire a lock in a loop. In the Go language, a spinlock can be easily implemented using pointers.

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

The code above implements the `spinlock` package. In this code, `SpinLock` is implemented using the `sync/atomic` package. In the `Lock` method, `atomic.CompareAndSwapUintptr` is used to attempt to acquire the lock, and in the `Unlock` method, `atomic.StoreUintptr` is used to release the lock. Because this approach attempts to acquire the lock without pause, it continues to consume CPU until the lock is obtained and may fall into an infinite loop. Therefore, it is advisable to use a `spinlock` only for simple synchronization or when held for a short duration.

#### sync.Mutex

A `mutex` is a tool for synchronization between goroutines. The `mutex` provided by the `sync` package offers methods such as `Lock`, `Unlock`, `RLock`, and `RUnlock`. A `mutex` can be created with `sync.Mutex`, and a read/write lock can also be used with `sync.RWMutex`.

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

In the code above, two goroutines access the same `count` variable almost simultaneously. In this situation, using a `mutex` to turn the code accessing the `count` variable into a critical section prevents concurrent access to the `count` variable. Consequently, this code will consistently print `2` regardless of how many times it is executed.

#### sync.RWMutex

`sync.RWMutex` is a `mutex` that distinguishes between a read lock and a write lock. The `RLock` and `RUnlock` methods can be used to acquire and release a read lock.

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

The code above implements `ConcurrentMap` using `sync.RWMutex`. In this code, a read lock is acquired in the `Get` method and a write lock is acquired in the `Set` method so that the `data` map can be accessed and modified safely. The reason a read lock is necessary is that when there are many simple read operations, multiple goroutines can perform read operations concurrently by acquiring only a read lock rather than a write lock. Through this, when there is no state modification and a write lock is therefore unnecessary, performance can be improved by acquiring only a read lock.

#### fakelock

`fakelock` is a simple trick that implements `sync.Locker`. This struct provides the same methods as `sync.Mutex`, but performs no actual operation.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

The code above implements the `fakelock` package. This package implements `sync.Locker` to provide the `Lock` and `Unlock` methods, but in actuality it performs no action whatsoever. Why such code is necessary will be described if the opportunity arises.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` is a tool that waits until all tasks of goroutines have completed. It provides the `Add`, `Done`, and `Wait` methods; the `Add` method adds to the count of goroutines, and the `Done` method notifies that a goroutine's task has finished. Then, the `Wait` method waits until all goroutines' tasks have finished.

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

The code above uses `sync.WaitGroup` so that 100 goroutines concurrently add values to the `c` variable. In this code, `sync.WaitGroup` is used to wait until all goroutines have finished, after which the accumulated value in the `c` variable is printed. When performing `fork & join` on simply a few tasks, using only a channel is sufficient; however, when performing `fork & join` on a large number of tasks, using `sync.WaitGroup` is also a good option.

#### with slice

When used together with a slice, `waitgroup` can be an excellent tool for managing concurrently executed tasks without locks.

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

The code above uses only `waitgroup` so that each goroutine concurrently generates 10 random integers and stores them at its assigned index. In this code, `waitgroup` is used to wait until all goroutines have finished, and then `Done` is printed. By using `waitgroup` in this manner, multiple goroutines can execute tasks concurrently, store data without locks until all goroutines finish, and perform batch post-processing after the tasks conclude.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` is a package that extends `sync.WaitGroup`. Unlike `sync.WaitGroup`, `errgroup` cancels all goroutines and returns the error if an error occurs in even a single goroutine's task.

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

The code above uses `errgroup` to create 10 goroutines and generate an error in the 5th goroutine. An error was intentionally generated in the fifth goroutine to demonstrate the case in which an error occurs. In actual usage, however, `errgroup` is used to create goroutines and perform various post-processing steps for cases in which an error occurs in each goroutine.

### once

This is a tool for executing code that must be executed only once. The relevant code can be executed through the constructors below.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` simply ensures that the given function can be executed exactly once in total.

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

The code above uses `sync.OnceFunc` to print `Hello, World!`. In this code, `sync.OnceFunc` is used to create the `once` function, and even if the `once` function is called multiple times, `Hello, World!` is printed only once.

#### OnceValue

`OnceValue` does not merely execute the given function exactly once in total; it stores the return value of that function and returns the stored value when called again.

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

The code above uses `sync.OnceValue` to increment the `c` variable by 1. In this code, `sync.OnceValue` is used to create the `once` function, and even if the `once` function is called multiple times, it returns 1, the value of the `c` variable incremented only once.

#### OnceValues

`OnceValues` operates identically to `OnceValue`, but can return multiple values.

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

The code above uses `sync.OnceValues` to increment the `c` variable by 1. In this code, `sync.OnceValues` is used to create the `once` function, and even if the `once` function is called multiple times, it returns 1, the value of the `c` variable incremented only once.

### atomic

The `atomic` package provides atomic operations. The `atomic` package offers methods such as `Add`, `CompareAndSwap`, `Load`, `Store`, and `Swap`, though recently the use of types such as `Int64`, `Uint64`, and `Pointer` is recommended.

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

This is the example used earlier. It is code that uses the `atomic.Int64` type to atomically increment the `c` variable. With the `Add` and `Load` methods, the variable can be atomically incremented and read. In addition, a value can be stored with the `Store` method, replaced with the `Swap` method, and compared and replaced if appropriate with the `CompareAndSwap` method.

### cond

#### sync.Cond

The `cond` package provides condition variables. It can be created with `sync.Cond`, and it provides the `Wait`, `Signal`, and `Broadcast` methods.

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

The code above uses `sync.Cond` to wait until the `ready` variable becomes `true`. In this code, `sync.Cond` is used to wait until the `ready` variable becomes `true`, and then `Ready!` is printed. By using `sync.Cond` in this manner, multiple goroutines can be made to wait concurrently until a specific condition is satisfied.

By utilizing this, a simple `queue` can be implemented.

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

By utilizing `sync.Cond` in this manner, instead of consuming substantial CPU usage with a `spin-lock`, it is possible to wait efficiently and resume execution when the condition is satisfied.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

The `semaphore` package provides semaphores. It can be created with `golang.org/x/sync/semaphore.Semaphore`, and it provides the `Acquire`, `Release`, and `TryAcquire` methods.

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

The code above uses `semaphore` to create a semaphore, acquire the semaphore with the `Acquire` method, and release it with the `Release` method. In this code, the method for acquiring and releasing a semaphore using `semaphore` was demonstrated.

## Conclusion

The fundamental contents should suffice up to this point. Based on the contents of this article, it is hoped that you will come to understand how to manage concurrency using goroutines and be able to apply them in practice. It is hoped that this article has been helpful to you. Thank you.