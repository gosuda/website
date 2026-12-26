---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Стартовый набор по concurrency в Go
description: Представлен обзор различных инструментов и методов управления concurrency в Go, включая goroutine, channel и mutex.
language: ru
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Обзор

### Краткое введение

Язык Go предоставляет множество инструментов для управления concurrency. В настоящей статье будут рассмотрены некоторые из них, а также отдельные практические приемы.

### Goroutine?

goroutine представляет собой новую модель concurrency, поддерживаемую языком Go. Как правило, для одновременного выполнения нескольких задач программа запрашивает у OS потоки OS (OS threads) и осуществляет параллельное вычисление в количестве, соответствующем числу ядер. Для реализации более мелкогранулярной concurrency в пространстве пользователя (userland) создаются green threads, благодаря чему в рамках одного потока OS попеременно выполняется множество green threads. Однако в случае goroutine подобная форма green thread была сделана еще более компактной и эффективной. Такие goroutine потребляют меньший объем памяти по сравнению с потоками, а их создание и переключение выполняются значительно быстрее.

Для использования goroutine достаточно применить ключевое слово `go`. Это позволяет в процессе разработки программы интуитивно переводить синхронный код в асинхронный режим выполнения.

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

Данный код переводит простой синхронный фрагмент, ожидающий 1 секунду и выводящий `Hello, World!`, в асинхронный поток выполнения. Приведенный пример прост, однако при преобразовании более сложного синхронного кода в асинхронный читаемость, наглядность и понятность кода оказываются выше по сравнению с традиционными подходами, такими как async await или promise.

Тем не менее во многих случаях при отсутствии понимания простого асинхронного вызова синхронного кода и потоков наподобие `fork & join` (схожих с подходом «разделяй и властвуй») создается некачественный код с использованием goroutine. В данной статье будут представлены несколько подходов и приемов, позволяющих избежать подобных ситуаций.

## Управление concurrency

### context

Появление `context` в качестве первого метода управления может показаться неожиданным. Однако в языке Go `context` выходит за рамки простой функциональности отмены и играет исключительно важную роль в управлении всем деревом задач. Для тех, кто не знаком с данным пакетом, ниже приводится его краткое описание.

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

Приведенный код использует `context` для вывода `Context is done!` спустя 1 секунду. `context` позволяет проверять состояние отмены с помощью метода `Done()`, а также предоставляет различные механизмы отмены посредством методов `WithCancel`, `WithTimeout`, `WithDeadline`, `WithValue` и других.

Рассмотрим простой пример. Предположим, что для получения определенных данных применяется паттерн `aggregator`, в рамках которого запрашиваются `user`, `post` и `comment`. Если все запросы должны быть выполнены в течение 2 секунд, код можно записать следующим образом.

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

Приведенный код выводит `Timeout!`, если все данные не удалось получить в течение 2 секунд, и `All data is fetched!` при успешном получении всех данных. Использование `context` таким образом позволяет без труда управлять отменой и timeout даже в коде с множеством одновременно работающих goroutine.

Различные функции и методы, связанные с context, доступны в документации [godoc context](https://pkg.go.dev/context). Рекомендуется изучить базовые возможности для их удобного применения на практике.

### channel

#### unbuffered channel

`channel` представляет собой инструмент для взаимодействия между goroutine. `channel` создается с помощью выражения `make(chan T)`, где `T` обозначает тип данных, передаваемых через данный `channel`. Передача и получение данных осуществляются оператором `<-`, а закрытие `channel` выполняется функцией `close`.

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

Приведенный код использует `channel` для вывода значений 1 и 2. В данном примере демонстрируется лишь базовая отправка и получение значений через `channel`. Однако `channel` предоставляет значительно более широкие возможности. Сначала рассмотрим `buffered channel` и `unbuffered channel`. Следует отметить, что в приведенном выше примере используется `unbuffered channel`, при работе с которым отправка данных в канал и их получение должны происходить одновременно. В противном случае может возникнуть deadlock.

#### buffered channel

Что произойдет, если вместо простого вывода указанный код будет представлять собой два ресурсоемких процесса? Если второй процесс после считывания данных надолго зависнет при их обработке, первый процесс также окажется заблокированным на все это время. Для предотвращения подобной ситуации можно использовать `buffered channel`.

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

Данный код использует `buffered channel` для вывода значений 1 и 2. Применение `buffered channel` позволяет выполнять отправку данных в `channel` и их получение не обязательно одновременно. Наличие буфера заданной длины создает запас, предотвращающий задержки выполнения, вызванные влиянием последующих операций.

#### select

При работе с несколькими каналами конструкция `select` позволяет без труда реализовать структуру `fan-in`.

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

Приведенный код создает три канала, периодически передающих значения 1, 2 и 3, и использует `select` для получения и вывода значений из этих каналов. Подобное применение `select` позволяет одновременно принимать данные из нескольких каналов и обрабатывать их по мере поступления.

#### for range

Получение данных из `channel` удобно осуществлять с помощью конструкции `for range`. При применении `for range` к каналу тело цикла выполняется каждый раз при добавлении нового элемента в канал, а при закрытии канала цикл завершается.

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

Приведенный код использует `channel` для вывода значений 1 и 2. Конструкция `for range` считывает и выводит данные каждый раз при их поступлении в канал, после чего завершает цикл при закрытии канала.

Как уже несколько раз отмечалось выше, данный синтаксис может также применяться как простое средство синхронизации.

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

Данный код ожидает 1 секунду и выводит `Hello, World!`. В нем используется `channel` для преобразования синхронного кода в асинхронный. Подобное применение `channel` позволяет легко переводить синхронный код в асинхронный и задавать точку `join`.

#### etc

1. Отправка данных в nil channel или получение данных из него приводит к бесконечному ожиданию и может вызвать deadlock.
2. Отправка данных в уже закрытый канал вызывает panic.
3. Закрывать канал не обязательно, поскольку GC автоматически освобождает и закрывает неиспользуемый канал при сборке мусора.

### mutex

#### spinlock

`spinlock` представляет собой метод синхронизации, при котором в цикле непрерывно выполняется попытка захвата блокировки. В языке Go реализовать spinlock можно достаточно просто с использованием указателей.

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

Приведенный код реализует пакет `spinlock`. В нем используется пакет `sync/atomic` для создания структуры `SpinLock`. Метод `Lock` пытается захватить блокировку с помощью `atomic.CompareAndSwapUintptr`, а метод `Unlock` освобождает ее посредством `atomic.StoreUintptr`. Поскольку такой подход предполагает непрерывные попытки получения блокировки, CPU остается загруженным вплоть до ее захвата, что может привести к бесконечному циклу. Следовательно, `spinlock` целесообразно применять для простой синхронизации или в случаях кратковременного удержания блокировки.

#### sync.Mutex

`mutex` является инструментом синхронизации между goroutine. Предоставляемый пакетом `sync` тип `mutex` включает методы `Lock`, `Unlock`, `RLock`, `RUnlock` и другие. Экземпляр создается как `sync.Mutex`, а для раздельных блокировок чтения и записи можно использовать `sync.RWMutex`.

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

В приведенном коде две goroutine практически одновременно обращаются к одной и той же переменной `count`. Использование `mutex` для выделения участка обращения к переменной `count` в качестве критической секции (critical section) предотвращает одновременный доступ к ней. В результате независимо от количества запусков программа стабильно выводит значение `2`.

#### sync.RWMutex

`sync.RWMutex` представляет собой `mutex`, позволяющий разграничивать блокировки чтения и записи. Для установки и снятия блокировки чтения используются методы `RLock` и `RUnlock`.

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

Приведенный код реализует `ConcurrentMap` с использованием `sync.RWMutex`. В методе `Get` устанавливается блокировка чтения, а в методе `Set` устанавливается блокировка записи, что обеспечивает безопасный доступ к карте `data` и ее модификацию. Необходимость блокировки чтения обусловлена тем, что при преобладании операций чтения несколько goroutine могут выполнять их одновременно без захвата блокировки записи. Это позволяет повысить производительность в случаях, когда изменение состояния отсутствует и блокировка записи не требуется.

#### fakelock

`fakelock` представляет собой простой прием реализации интерфейса `sync.Locker`. Данная структура предоставляет те же методы, что и `sync.Mutex`, однако фактически не выполняет никаких действий.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

Приведенный код реализует пакет `fakelock`. Этот пакет реализует интерфейс `sync.Locker` с методами `Lock` и `Unlock`, которые не производят никаких операций. Причины необходимости подобного кода будут рассмотрены при подходящей возможности.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` служит инструментом ожидания завершения работы всех goroutine. Он предоставляет методы `Add`, `Done` и `Wait`: метод `Add` увеличивает счетчик goroutine, метод `Done` уведомляет о завершении отдельной goroutine, а метод `Wait` блокирует выполнение до окончания всех задач.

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

В приведенном коде 100 goroutine с использованием `sync.WaitGroup` одновременно увеличивают значение переменной `c`. После ожидания завершения всех goroutine посредством `sync.WaitGroup` программа выводит итоговое значение переменной `c`. При организации `fork & join` для небольшого числа задач может быть достаточно обычного канала, однако для большого количества параллельных задач разумным выбором является `sync.WaitGroup`.

#### with slice

При совместном использовании со срезами (slice) `waitgroup` становится превосходным инструментом управления параллельными вычислениями без блокировок.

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

Приведенный код использует исключительно `waitgroup`: каждая goroutine одновременно генерирует случайное целое число и записывает его по выделенному индексу. После ожидания завершения всех goroutine выводится сообщение `Done`. Подобный способ применения `waitgroup` позволяет выполнять параллельные операции, сохранять результаты без использования блокировок и проводить пакетную постобработку после завершения всех задач.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` представляет собой пакет, расширяющий возможности `sync.WaitGroup`. В отличие от `sync.WaitGroup`, при возникновении ошибки хотя бы в одной из goroutine `errgroup` отменяет выполнение остальных goroutine и возвращает соответствующую ошибку.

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

Данный код с помощью `errgroup` создает 10 goroutine и намеренно генерирует ошибку в пятой goroutine для демонстрации сценария отказа. На практике `errgroup` применяется для запуска группы goroutine с последующей обработкой ошибок, возникающих при выполнении отдельных задач.

### once

Данный инструмент предназначен для выполнения кода строго один раз. Соответствующие операции доступны через следующие конструкторы.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` гарантирует, что переданная функция будет выполнена ровно один раз на протяжении всего времени работы программы.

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

В приведенном коде используется `sync.OnceFunc` для вывода `Hello, World!`. Несмотря на многократный вызов функции `once`, сообщение `Hello, World!` выводится только один раз.

#### OnceValue

`OnceValue` не только обеспечивает однократное выполнение функции, но и сохраняет возвращенное ею значение, возвращая его при всех последующих вызовах.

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

Данный код использует `sync.OnceValue` для увеличения переменной `c` на 1. Даже при многократном вызове `once` переменная `c` увеличивается лишь однажды, и каждый вызов возвращает 1.

#### OnceValues

`OnceValues` функционирует аналогично `OnceValue`, однако поддерживает возврат нескольких значений.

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

В приведенном коде применяется `sync.OnceValues` для инкремента переменной `c`. При всех повторных вызовах функции `once` возвращается однократно вычисленная пара значений (1, 1).

### atomic

Пакет `atomic` предоставляет атомарные операции. Он включает методы `Add`, `CompareAndSwap`, `Load`, `Store`, `Swap` и другие, однако в настоящее время рекомендуется использовать типизированные обертки `Int64`, `Uint64`, `Pointer` и аналогичные типы.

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

Это рассмотренный ранее пример. В нем используется тип `atomic.Int64` для атомарного увеличения переменной `c`. Методы `Add` и `Load` обеспечивают атомарное изменение и чтение значения. Кроме того, метод `Store` позволяет сохранить значение, метод `Swap` выполняет замену значения, а метод `CompareAndSwap` осуществляет сравнение и замену при совпадении ожидаемого значения.

### cond

#### sync.Cond

Пакет `cond` предоставляет условные переменные (condition variables). Экземпляр создается с помощью `sync.Cond` и предоставляет методы `Wait`, `Signal` и `Broadcast`.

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

Приведенный код использует `sync.Cond` для ожидания момента, когда переменная `ready` примет значение `true`, после чего выводится сообщение `Ready!`. Применение `sync.Cond` таким образом позволяет нескольким goroutine одновременно ожидать выполнения заданного условия.

На этой основе можно реализовать простую очередь (`queue`).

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

Использование `sync.Cond` позволяет эффективно ожидать наступления условия и возобновлять работу сразу после его выполнения, избегая высокой нагрузки на CPU, характерной для `spin-lock`.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

Пакет `semaphore` реализует семафоры. Семафор создается с помощью `golang.org/x/sync/semaphore.Semaphore` и предоставляет методы `Acquire`, `Release` и `TryAcquire`.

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

Приведенный код создает семафор с помощью пакета `semaphore`, демонстрируя механизм захвата ресурса и его последующего освобождения методом `Release`.

## Заключение

Изложенный материал охватывает основные концепции. Надеемся, что на основе данной статьи вы сможете лучше понять способы управления concurrency с помощью goroutine и успешно применять их на практике. Благодарим за внимание.
