---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Go Concurrency スターターパック
description: GoにおけるConcurrency管理のためのgoroutine、channel、mutexなど、多様なツールと技法を紹介する。
language: ja
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## 概要

### 簡潔な紹介

Go言語にはConcurrency管理のための多くのツールが存在する。本稿では、そのうちの一部と各種テクニックを紹介する。

### goroutine?

goroutineはGo言語がサポートする新しい形式のConcurrencyモデルである。一般に、プログラムは同時に複数の作業を遂行するためにOSからOS threadを取得し、コア数に応じて並列に作業を実行する。そして、より小さな単位のConcurrencyを実現するためには、userlandにおいてgreen threadを生成し、単一のOS thread内で複数のgreen threadが切り替わりながら作業を遂行する方式をとる。しかし、goroutineの場合、このような形態のgreen threadをさらに小さく、かつ効率的に構築している。これらのgoroutineはthreadよりも少ないメモリを消費し、threadよりも高速に生成および切り替えが可能である。

goroutineを使用するためには、単に`go`キーワードを用いるのみでよい。これにより、プログラムを作成する過程において、直感的に同期コードを非同期コードとして実行することが可能となる。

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

このコードは、単純に1秒間待機した後に`Hello, World!`を出力する同期コードを非同期のフローへと変更するものである。現在の例は単純であるが、やや複雑なコードを同期コードから非同期コードへ変更する場合、コードの可読性、可視性、および理解度は、従来のasync awaitやpromiseのような方式よりも一層向上する。

ただし多くの場合、このような同期コードを単に非同期で呼び出すフローや、`fork & join`のようなフロー（分割統治に類似したフロー）を理解していない状態では、望ましくないgoroutineのコードが作成されることもある。そのような事態に備えるためのいくつかの方法と技法を本稿で紹介する。

## Concurrency管理

### context

最初の管理技法として`context`が登場することは意外に思われるかもしれない。しかし、Go言語において`context`は単なるキャンセル機能を超え、作業ツリー全体を管理する上で卓越した役割を果たす。未習者のために、該当packageを簡潔に説明する。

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

上記のコードは、`context`を用いて1秒後に`Context is done!`を出力するコードである。`context`は`Done()`メソッドを通じてキャンセルの有無を確認でき、`WithCancel`、`WithTimeout`、`WithDeadline`、`WithValue`などのメソッドを通じて多様なキャンセル手法を提供する。

簡潔な例を作成する。あるデータを取得するために`aggregator`パターンを用いて、`user`、`post`、`comment`を取得するコードを作成すると仮定する。そして、すべてのリクエストが2秒以内に完了しなければならない場合、次のように記述できる。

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

上記のコードは、2秒以内にすべてのデータを取得できなければ`Timeout!`を出力し、すべてのデータを取得できれば`All data is fetched!`を出力する。このような方式で`context`を使用すれば、複数のgoroutineが動作するコードにおいてもキャンセルとtimeoutを容易に管理できる。

これに関連する多様なcontext関連関数およびメソッドは、[godoc context](https://pkg.go.dev/context)において確認可能である。基本的な用法を習得し、自在に活用できることが望ましい。

### channel

#### unbuffered channel

`channel`はgoroutine間の通信のためのツールである。`channel`は`make(chan T)`によって生成できる。このとき、`T`は該当`channel`が伝達するデータの型である。`channel`は`<-`によってデータを送受信でき、`close`によって`channel`を閉じることができる。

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

上記のコードは、`channel`を用いて1と2を出力するコードである。このコードでは、単純に`channel`へ値を送信および受信する操作のみを示している。しかし、`channel`はこれ以上に多くの機能を提供する。まず`buffered channel`と`unbuffered channel`について解説する。本題に入る前に、上記に記述された例は`unbuffered channel`であり、channelにデータを送信する動作とデータを受信する動作が同時に行われなければならない。もしこれらの動作が同時に行われない場合、deadlockが発生する可能性がある。

#### buffered channel

もし上記のコードが単なる出力ではなく、負荷の高い作業を実行する2つのプロセスである場合はどうなるか。第2のプロセスが読み込みを行って処理を実行している間に長時間のhangが発生した場合、第1のプロセスもその時間中停止することになる。このような状況を防止するために、`buffered channel`を使用することができる。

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

上記のコードは、`buffered channel`を用いて1と2を出力するコードである。このコードでは`buffered channel`を用いることで、`channel`にデータを送信する動作とデータを受信する動作が同時に行われなくてもよいようにした。このようにchannelにbufferを設けることで、その長さ分の余裕が生じ、後続作業の影響によって発生する作業遅延を防止できる。

#### select

複数のchannelを扱う際、`select`構文を使用すれば容易に`fan-in`構造を実装できる。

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

上記のコードは、周期的に1、2、3を伝達する3つのchannelを作成し、`select`を用いてchannelから値を受け取って出力するコードである。このような方式で`select`を使用すれば、複数のchannelから同時にデータを受け取りつつ、channelから値が届くたびに処理できる。

#### for range

`channel`は、`for range`を用いることで容易にデータを受信できる。`for range`をchannelに対して使用すると、該当channelにデータが追加されるたびに動作し、channelが閉じられるとloopを終了する。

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

上記のコードは、`channel`を用いて1と2を出力するコードである。このコードでは`for range`を用いて、channelにデータが追加されるたびにデータを受け取って出力する。そして、channelが閉じられるとloopを終了する。

先ほど何度か記述した通り、この構文は単純な同期手段としても使用できる。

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

上記のコードは、1秒間待機した後に`Hello, World!`を出力するコードである。このコードでは、`channel`を用いて同期コードを非同期コードへ変更した。このような方式で`channel`を使用すれば、同期コードを非同期コードへ容易に変更し、`join`地点を設定できる。

#### etc

1. nil channelにデータを送信または受信すると、無限loopに陥りdeadlockが発生する可能性がある。
2. channelを閉じた後にデータを送信すると、panicが発生する。
3. channelを明示的に閉じなくても、GCが回収する際にchannelを閉じる。

### mutex

#### spinlock

`spinlock`は、反復文を実行しながら継続的にlockを試行する同期手法である。Go言語ではpointerを用いることで容易にspinlockを実装できる。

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

上記のコードは、`spinlock`パッケージを実装したコードである。このコードでは`sync/atomic`パッケージを用いて`SpinLock`を実装した。`Lock`メソッドでは`atomic.CompareAndSwapUintptr`を用いてlockを試行し、`Unlock`メソッドでは`atomic.StoreUintptr`を用いてlockを解除する。この方式は絶えずlockを試行するため、lockを取得するまでCPUを消費し続けることとなり、無限loopに陥る可能性がある。したがって、`spinlock`は単純な同期に使用する場合、または短時間のみ使用する場合に採用することが望ましい。

#### sync.Mutex

`mutex`はgoroutine間の同期のためのツールである。`sync`パッケージが提供する`mutex`は、`Lock`、`Unlock`、`RLock`、`RUnlock`などのメソッドを提供する。`mutex`は`sync.Mutex`で生成でき、`sync.RWMutex`でread/write lockを使用することもできる。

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

上記のコードでは、ほぼ同時に2つのgoroutineが同一の`count`変数へアクセスすることになる。このとき、`mutex`を用いて`count`変数にアクセスするコードをcritical sectionとすれば、`count`変数に対する同時アクセスを防止できる。そうすれば、このコードは何回実行しても同様に`2`を出力することになる。

#### sync.RWMutex

`sync.RWMutex`は、read lockとwrite lockを区別して使用できる`mutex`である。`RLock`、`RUnlock`メソッドを用いてread lockの取得および解除を行える。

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

上記のコードは、`sync.RWMutex`を用いて`ConcurrentMap`を実装したコードである。このコードでは、`Get`メソッドでread lockを取得し、`Set`メソッドでwrite lockを取得することで、`data`マップに安全にアクセスおよび変更を行える。read lockが必要とされる理由は、単純な読み込み操作が多い場合に、write lockを取得せずread lockのみを取得することで、複数のgoroutineが同時に読み込み操作を遂行できるようにするためである。これにより、状態の変更がなくwrite lockを取得する必要がない場合には、read lockのみを取得して性能を向上させることができる。

#### fakelock

`fakelock`は、`sync.Locker`を実装する簡潔なトリックである。この構造体は`sync.Mutex`と同一のメソッドを提供するが、実際の動作は行わない。

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

上記のコードは、`fakelock`パッケージを実装したコードである。このパッケージは`sync.Locker`を実装し、`Lock`、`Unlock`メソッドを提供するが、実際には何の動作も行わない。このようなコードがなぜ必要となるのかについては、機会があれば別途記述する。

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup`は、goroutineの作業がすべて終了するまで待機するためのツールである。`Add`、`Done`、`Wait`メソッドを提供し、`Add`メソッドでgoroutineの数を追加し、`Done`メソッドでgoroutineの作業が終了したことを通知する。そして、`Wait`メソッドですべてのgoroutineの作業が終了するまで待機する。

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

上記のコードは、`sync.WaitGroup`を用いて100個のgoroutineが同時に`c`変数に値を加算するコードである。このコードでは、`sync.WaitGroup`を用いてすべてのgoroutineが終了するまで待機した後、`c`変数に加算された値を出力する。単純に数個の作業を`fork & join`する場合にはchannelのみを用いても十分であるが、大量の作業を`fork & join`する場合には`sync.WaitGroup`を使用することも有力な選択肢である。

#### with slice

sliceと組み合わせて使用すれば、`waitgroup`はlockなしで並行実行作業を管理するための優れたツールとなり得る。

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

上記のコードは、`waitgroup`のみを用いて各goroutineが同時に10個の乱数整数を生成し、割り当てられたindexに格納するコードである。このコードでは、`waitgroup`を用いてすべてのgoroutineが終了するまで待機した後、`Done`を出力する。このような方式で`waitgroup`を使用すれば、複数のgoroutineが同時に作業を実行し、すべてのgoroutineが終了するまでlockなしでデータを保存し、作業終了後に一括して後処理を行うことができる。

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup`は、`sync.WaitGroup`を拡張したパッケージである。`errgroup`は`sync.WaitGroup`とは異なり、goroutineの作業のうち一つでもエラーが発生した場合、すべてのgoroutineをキャンセルしてエラーを返す。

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

上記のコードは、`errgroup`を用いて10個のgoroutineを生成し、5番目のgoroutineでエラーを発生させるコードである。意図的に5番目のgoroutineでエラーを発生させ、エラーが発生する挙動を示した。ただし実際に使用する際には、`errgroup`を用いてgoroutineを生成し、各goroutineでエラーが発生した場合に対して多様な後処理を行う方式で利用すればよい。

### once

一度だけ実行されるべきコードを実行するためのツールである。以下のコンストラクタを通じて関連コードを実行できる。

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc`は、単に該当関数が全体を通じて一度のみ実行されることを保証する。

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

上記のコードは、`sync.OnceFunc`を用いて`Hello, World!`を出力するコードである。このコードでは、`sync.OnceFunc`を用いて`once`関数を生成しており、`once`関数を複数回呼び出しても`Hello, World!`は一度のみ出力される。

#### OnceValue

`OnceValue`は、単に該当関数が全体を通じて一度のみ実行されるだけでなく、該当関数の戻り値を保存し、再呼び出し時に保存された値を返す。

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

上記のコードは、`sync.OnceValue`を用いて`c`変数を1ずつ増加させるコードである。このコードでは、`sync.OnceValue`を用いて`once`関数を生成しており、`once`関数を複数回呼び出しても`c`変数が一度のみ増加した値である1を返す。

#### OnceValues

`OnceValues`は`OnceValue`と同様に動作するが、複数の値を返すことができる。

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

上記のコードは、`sync.OnceValues`を用いて`c`変数を1ずつ増加させるコードである。このコードでは、`sync.OnceValues`を用いて`once`関数を生成しており、`once`関数を複数回呼び出しても`c`変数が一度のみ増加した値である1を返す。

### atomic

`atomic`パッケージは、atomic演算を提供するパッケージである。`atomic`パッケージは`Add`、`CompareAndSwap`、`Load`、`Store`、`Swap`などのメソッドを提供するが、近年では`Int64`、`Uint64`、`Pointer`などの型の使用が推奨されている。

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

先ほど用いた例である。`atomic.Int64`型を用いて`c`変数をatomicに増加させるコードである。`Add`メソッドと`Load`メソッドによってatomicに変数を増加させ、変数を読み込むことができる。また、`Store`メソッドで値を保存し、`Swap`メソッドで値を置換し、`CompareAndSwap`メソッドで値を比較した上で条件に適合すれば置換できる。

### cond

#### sync.Cond

`cond`パッケージは、condition variableを提供するパッケージである。`cond`パッケージは`sync.Cond`で生成でき、`Wait`、`Signal`、`Broadcast`メソッドを提供する。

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

上記のコードは、`sync.Cond`を用いて`ready`変数が`true`になるまで待機するコードである。このコードでは、`sync.Cond`を用いて`ready`変数が`true`になるまで待機した後、`Ready!`を出力する。このような方式で`sync.Cond`を使用すれば、複数のgoroutineが同時に特定の条件を満たすまで待機させることができる。

これを活用して、簡潔な`queue`を実装できる。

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

このように`sync.Cond`を活用すれば、`spin-lock`によって多量のCPU使用量を消費する代わりに効率的に待機し、条件が満たされれば再び動作できる。

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

`semaphore`パッケージは、semaphoreを提供するパッケージである。`semaphore`パッケージは`golang.org/x/sync/semaphore.Semaphore`で生成でき、`Acquire`、`Release`、`TryAcquire`メソッドを提供する。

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

上記のコードは、`semaphore`を用いてsemaphoreを生成し、そのsemaphoreを用いて`Acquire`メソッドでsemaphoreを取得し、`Release`メソッドでsemaphoreを解放するコードである。このコードでは、`semaphore`を用いてsemaphoreを取得および解放する方法を示した。

## 結び

基本的な内容はここまでで十分である。本稿の内容に基づき、読者がgoroutineを用いてConcurrencyを管理する方法を理解し、実践において活用できるようになることを期待する。本稿が一助となれば幸いである。謝意を表す。