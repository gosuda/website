---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Go concurrency-startpakke
description: En introduktion til forskellige værktøjer og teknikker til håndtering af concurrency i Go, herunder goroutines, channels og mutexes.
language: da
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Oversigt

### Kort introduktion

Programmeringssproget Go råder over adskillige værktøjer til håndtering af concurrency. I denne artikel vil en række af disse samt tilhørende teknikker blive præsenteret.

### Goroutine?

En goroutine er en ny type concurrency-model, som understøttes af programmeringssproget Go. Normalt rekvirerer et program OS threads fra operativsystemet for at udføre flere opgaver samtidigt og afvikler opgaver parallelt svarende til antallet af CPU-kerner. For at opnå concurrency i mindre enheder oprettes der endvidere green threads i userland, således at flere green threads skiftes til at udføre opgaver inden for en enkelt OS thread. I tilfældet med goroutines er denne form for green thread imidlertid gjort endnu mindre og mere effektiv. Sådanne goroutines anvender mindre hukommelse end threads og kan oprettes samt udskiftes hurtigere end threads.

For at anvende en goroutine behøver man blot at benytte nøgleordet `go`. Dette gør det muligt under udarbejdelsen af et program intuitivt at eksekvere synkron kode som asynkron kode.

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

Denne kode omdanner på enkel vis synkron kode, der venter i 1 sekund og udskriver `Hello, World!`, til et asynkront flow. Det aktuelle eksempel er enkelt, men når mere kompleks kode omdannes fra synkron til asynkron kode, bliver kodens læsbarhed, overskuelighed og forståelighed bedre end ved eksisterende tilgange såsom async await eller promises.

I mange tilfælde kan der dog opstå uhensigtsmæssig goroutine-kode, hvis man ikke forstår det flow, hvor synkron kode blot kaldes asynkront, samt flows som `fork & join` (et flow, der minder om divide and conquer). I denne artikel introduceres flere metoder og teknikker, som kan anvendes til at håndtere sådanne tilfælde.

## Håndtering af concurrency

### context

Det kan forekomme overraskende, at `context` optræder som den første håndteringsteknik. I Go spiller `context` imidlertid en fremragende rolle, som rækker ud over simpel cancellation-funktionalitet, idet den muliggør håndtering af hele opgavetræet. Til læsere, der endnu ikke er bekendte med pakken, gives her en kort forklaring.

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

Ovenstående kode anvender `context` til at udskrive `Context is done!` efter 1 sekund. En `context` kan kontrollere cancellation-status via metoden `Done()` og tilbyder forskellige metoder til cancellation gennem funktioner såsom `WithCancel`, `WithTimeout`, `WithDeadline` og `WithValue`.

Lad os udarbejde et enkelt eksempel. Antag, at man skriver kode, der anvender `aggregator`-mønsteret til at hente data for `user`, `post` og `comment`. Såfremt alle forespørgsler skal gennemføres inden for 2 sekunder, kan dette udformes på følgende måde.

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

Ovenstående kode udskriver `Timeout!`, hvis ikke alle data er hentet inden for 2 sekunder, og `All data is fetched!`, hvis alle data er hentet. Ved at anvende `context` på denne måde kan cancellation og timeout let håndteres, selv i kode hvor flere goroutines afvikles.

Forskellige context-relaterede funktioner og metoder kan ses i [godoc context](https://pkg.go.dev/context). Det anbefales at sætte sig ind i de grundlæggende funktioner, så de let kan anvendes.

### channel

#### unbuffered channel

En `channel` er et værktøj til kommunikation mellem goroutines. En `channel` kan oprettes med `make(chan T)`, hvor `T` angiver typen af de data, som den pågældende `channel` overfører. Data kan sendes og modtages via `<-`, og en `channel` kan lukkes med `close`.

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

Ovenstående kode anvender en `channel` til at udskrive 1 og 2. Denne kode demonstrerer blot afsendelse og modtagelse af værdier i en `channel`. En `channel` tilbyder dog væsentligt mere funktionalitet end dette. Først vil `buffered channel` og `unbuffered channel` blive gennemgået. Indledningsvist bemærkes det, at ovenstående eksempel benytter en `unbuffered channel`, hvor afsendelsen af data til kanalen og modtagelsen af data skal finde sted samtidigt. Hvis disse handlinger ikke sker samtidigt, kan der opstå et deadlock.

#### buffered channel

Hvad hvis ovenstående kode ikke blot udskrev værdier, men bestod af to processer, der udførte tungt arbejde? Hvis den anden proces læser og behandler data og derefter hænger i en længere periode, vil den første proces også blive blokeret i det pågældende tidsrum. For at forhindre en sådan situation kan man anvende en `buffered channel`.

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

Ovenstående kode anvender en `buffered channel` til at udskrive 1 og 2. I denne kode er en `buffered channel` benyttet, således at afsendelsen og modtagelsen af data i en `channel` ikke behøver at finde sted samtidigt. Når en channel på denne måde forsynes med en buffer, opstår der en kapacitet svarende til bufferens længde, hvilket modvirker arbejdsforsinkelser forårsaget af efterfølgende operationer.

#### select

Ved håndtering af flere channels gør `select`-syntaksen det let at implementere en `fan-in`-struktur.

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

Ovenstående kode opretter 3 channels, som periodisk overfører værdierne 1, 2 og 3, og anvender `select` til at modtage og udskrive værdierne fra kanalerne. Ved at anvende `select` på denne måde kan man modtage data fra flere channels samtidigt og behandle værdierne, efterhånden som de modtages.

#### for range

En `channel` kan let modtage data ved hjælp af `for range`. Når `for range` anvendes på en channel, eksekveres løkken, hver gang data tilføjes til den pågældende channel, og løkken afsluttes, når kanalen lukkes.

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

Ovenstående kode anvender en `channel` til at udskrive 1 og 2. Her benyttes `for range` til at modtage og udskrive data, hver gang der tilføjes data til kanalen. Når kanalen lukkes, afsluttes løkken.

Som tidligere nævnt kan denne syntaks også anvendes som et simpelt synkroniseringsmiddel.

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

Ovenstående kode venter i 1 sekund og udskriver derefter `Hello, World!`. I denne kode anvendes en `channel` til at omdanne synkron kode til asynkron kode. Ved at benytte en `channel` på denne måde kan synkron kode let omdannes til asynkron kode, og der kan fastsættes et `join`-punkt.

#### etc

1. Hvis data sendes til eller modtages fra en nil channel, kan programmet ende i en uendelig løkke, hvilket medfører deadlock.
2. Hvis data sendes til en channel, efter at den er blevet lukket, opstår der en panic.
3. Det er ikke strengt nødvendigt at lukke en channel, idet GC lukker den i forbindelse med garbage collection.

### mutex

#### spinlock

En `spinlock` er en synkroniseringsmetode, der gentagne gange forsøger at opnå en lock i en løkke. I Go kan en spinlock let implementeres ved hjælp af pointers.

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

Ovenstående kode er en implementering af pakken `spinlock`. I denne kode benyttes pakken `sync/atomic` til at implementere `SpinLock`. I metoden `Lock` anvendes `atomic.CompareAndSwapUintptr` til at forsøge at opnå en lock, og i metoden `Unlock` anvendes `atomic.StoreUintptr` til at frigive den. Eftersom denne tilgang uophørligt forsøger at opnå en lock, forbruges CPU-ressourcer konstant, indtil låsen opnås, hvilket kan føre til en uendelig løkke. Derfor anbefales det kun at anvende en `spinlock` til simpel synkronisering eller i situationer, hvor låsen kun holdes i kort tid.

#### sync.Mutex

En `mutex` er et værktøj til synkronisering mellem goroutines. En `mutex` fra pakken `sync` tilbyder metoder såsom `Lock`, `Unlock`, `RLock` og `RUnlock`. En `mutex` kan oprettes som `sync.Mutex`, og det er også muligt at anvende en read/write lock ved hjælp af `sync.RWMutex`.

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

I ovenstående kode tilgår to goroutines næsten samtidigt den samme variabel `count`. Ved at anvende en `mutex` til at gøre den kode, der tilgår `count`, til en critical section, kan samtidig adgang til `count` forhindres. Uanset hvor mange gange denne kode eksekveres, vil den derfor konsekvent udskrive `2`.

#### sync.RWMutex

`sync.RWMutex` er en `mutex`, som skelner mellem en read lock og en write lock. Metoderne `RLock` og `RUnlock` anvendes til at låse og frigive en read lock.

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

Ovenstående kode implementerer `ConcurrentMap` ved hjælp af `sync.RWMutex`. Her anvendes en read lock i metoden `Get` og en write lock i metoden `Set`, således at der sikkert kan tilgås og ændres i map'et `data`. Årsagen til, at en read lock er nødvendig, er, at i tilfælde med mange simple læseoperationer kan flere goroutines udføre læsninger samtidigt ved udelukkende at anvende en read lock uden en write lock. Derved kan ydeevnen forbedres i situationer, hvor der ikke sker tilstandsændringer, og en write lock derfor er overflødig.

#### fakelock

`fakelock` er en simpel teknik, der implementerer `sync.Locker`. Denne struct tilbyder de samme metoder som `sync.Mutex`, men udfører reelt ingen operationer.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

Ovenstående kode implementerer pakken `fakelock`. Denne pakke implementerer `sync.Locker` og stiller metoderne `Lock` og `Unlock` til rådighed, men foretager sig i praksis intet. Hvorfor en sådan kode kan være nødvendig, vil blive beskrevet ved en senere lejlighed.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` er et værktøj, der afventer, at alle goroutines har afsluttet deres arbejde. Det tilbyder metoderne `Add`, `Done` og `Wait`, hvor `Add` forøger antallet af goroutines, `Done` signalerer, at en goroutine har afsluttet sin opgave, og `Wait` blokerer, indtil alle goroutines er færdige.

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

Ovenstående kode anvender `sync.WaitGroup`, så 100 goroutines samtidigt kan lægge værdier til variablen `c`. Ved hjælp af `sync.WaitGroup` afventes afslutningen af alle goroutines, hvorefter den akkumulerede værdi i `c` udskrives. Ved simple `fork & join`-operationer med få opgaver er channels tilstrækkelige, men ved et stort antal opgaver er `sync.WaitGroup` et hensigtsmæssigt valg.

#### with slice

Når `waitgroup` anvendes sammen med et slice, kan det fungere som et effektivt lock-free værktøj til håndtering af samtidig eksekvering.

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

Ovenstående kode anvender udelukkende `waitgroup`, så hver goroutine samtidigt genererer et tilfældigt heltal blandt 10 og gemmer det i det tildelte indeks. Her anvendes `waitgroup` til at vente på, at alle goroutines er afsluttet, hvorefter `Done` udskrives. Ved at benytte `waitgroup` på denne måde kan flere goroutines udføre opgaver samtidigt, lagre data uden locks, indtil alle opgaver er fuldført, og derefter foretage en samlet efterbehandling.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` er en pakke, der udvider `sync.WaitGroup`. I modsætning til `sync.WaitGroup` annullerer `errgroup` alle goroutines og returnerer fejlen, såfremt blot en af goroutine-opgaverne resulterer i en fejl.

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

Ovenstående kode anvender `errgroup` til at oprette 10 goroutines og fremkalde en fejl i den 5. goroutine. Fejlen fremkaldes bevidst i den femte goroutine for at demonstrere håndteringen af fejlscenariet. I praksis anvendes `errgroup` til at oprette goroutines og derefter udføre forskelligartet efterbehandling, når fejl opstår i de enkelte goroutines.

### once

Dette er et værktøj til at eksekvere kode, som kun må køres en enkelt gang. Den relevante kode kan eksekveres via nedenstående constructors.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` sikrer blot, at den pågældende funktion kun kan eksekveres nøjagtigt en gang i alt.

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

Ovenstående kode anvender `sync.OnceFunc` til at udskrive `Hello, World!`. Her oprettes funktionen `once` ved hjælp af `sync.OnceFunc`, og selvom `once` kaldes flere gange, udskrives `Hello, World!` kun en enkelt gang.

#### OnceValue

`OnceValue` sørger ikke blot for, at den pågældende funktion kun eksekveres nøjagtigt en gang i alt, men gemmer også funktionens returværdi og returnerer den gemte værdi ved efterfølgende kald.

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

Ovenstående kode anvender `sync.OnceValue` til at øge variablen `c` med 1. Her oprettes funktionen `once` med `sync.OnceValue`, og selvom `once` kaldes flere gange, returneres værdien 1, idet `c` kun er blevet forøget en gang.

#### OnceValues

`OnceValues` fungerer på samme måde som `OnceValue`, men kan returnere flere værdier.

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

Ovenstående kode anvender `sync.OnceValues` til at øge variablen `c` med 1. Her oprettes funktionen `once` med `sync.OnceValues`, og selvom `once` kaldes flere gange, returneres værdien 1, idet `c` kun er blevet forøget en gang.

### atomic

Pakken `atomic` tilbyder atomic operations. Pakken stiller metoder såsom `Add`, `CompareAndSwap`, `Load`, `Store` og `Swap` til rådighed, men på det seneste anbefales anvendelsen af typer såsom `Int64`, `Uint64` og `Pointer`.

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

Dette er det eksempel, der blev anvendt tidligere. Koden benytter typen `atomic.Int64` til at øge variablen `c` atomart. Med metoderne `Add` og `Load` kan variablen øges og læses atomart. Desuden kan en værdi lagres med `Store`, udskiftes med `Swap`, og sammenlignes samt udskiftes ved overensstemmelse med `CompareAndSwap`.

### cond

#### sync.Cond

Pakken `cond` tilbyder condition variables. Den kan oprettes som `sync.Cond` og stiller metoderne `Wait`, `Signal` og `Broadcast` til rådighed.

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

Ovenstående kode anvender `sync.Cond` til at afvente, at variablen `ready` bliver `true`. Her benyttes `sync.Cond` til at vente, indtil `ready` er `true`, hvorefter `Ready!` udskrives. Ved at anvende `sync.Cond` på denne måde kan flere goroutines samtidigt vente på, at en bestemt betingelse bliver opfyldt.

Ved at udnytte dette kan man implementere en simpel `queue`.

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

Ved at anvende `sync.Cond` på denne måde kan programmet vente effektivt i stedet for at forbruge store mængder CPU via en `spin-lock`, og genoptage eksekveringen, når betingelsen er opfyldt.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

Pakken `semaphore` tilbyder semaphores. En semaphore kan oprettes med `golang.org/x/sync/semaphore.Semaphore` og tilbyder metoderne `Acquire`, `Release` og `TryAcquire`.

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

Ovenstående kode anvender `semaphore` til at oprette en semaphore, erhverve den via metoden `Acquire` og frigive den via metoden `Release`. Koden demonstrerer således, hvordan en semaphore erhverves og frigives ved hjælp af `semaphore`.

## Afslutning

Det grundlæggende indhold er hermed dækket. Det er håbet, at læseren på baggrund af indholdet i denne artikel kan forstå og i praksis anvende metoderne til håndtering af concurrency ved hjælp af goroutines. Måtte denne artikel være til gavn. Tak.
