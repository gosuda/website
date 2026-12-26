---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Pakiet startowy współbieżności w Go
description: Wprowadzenie do różnorodnych narzędzi i technik zarządzania współbieżnością w języku Go, takich jak goroutine, channel oraz mutex.
language: pl
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Przegląd

### Krótkie wprowadzenie

Język Go dysponuje wieloma narzędziami przeznaczonymi do zarządzania współbieżnością. W niniejszym artykule zostaną przedstawione wybrane z nich oraz towarzyszące im techniki.

### Goroutine?

Goroutine stanowi nową formę modelu współbieżności wspieraną przez język Go. Standardowo program, aby wykonywać wiele zadań jednocześnie, pozyskuje z systemu operacyjnego (OS) wątki OS i realizuje zadania równolegle w liczbie odpowiadającej liczbie rdzeni. Natomiast w celu uzyskania współbieżności o mniejszej ziarnistości w przestrzeni użytkownika (userland) tworzy się zielone wątki (green threads), tak aby w obrębie jednego wątku OS wykonywało się naprzemiennie wiele green threads. W przypadku goroutine ta forma green threads została uczyniona jeszcze mniejszą i bardziej wydajną. Goroutine zużywa mniej pamięci niż wątek, a ponadto może być tworzona i przełączana szybciej od niego.

Aby skorzystać z goroutine, wystarczy użyć słowa kluczowego `go`. Umożliwia to intuicyjne uruchamianie kodu synchronicznego jako kodu asynchronicznego w trakcie pisania programu.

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

Powyższy kod przekształca w prosty sposób synchroniczny fragment, który po sekundowym oczekiwaniu wypisuje `Hello, World!`, w przepływ asynchroniczny. Choć niniejszy przykład jest prosty, w przypadku przekształcania bardziej złożonego kodu synchronicznego w asynchroniczny czytelność, przejrzystość oraz zrozumiałość kodu przewyższają dotychczasowe podejścia, takie jak async await czy promise.

Niemniej jednak w wielu przypadkach brak zrozumienia przepływu polegającego na prostym asynchronicznym wywołaniu kodu synchronicznego oraz przepływu typu `fork & join` (zbliżonego do algorytmu dziel i zwyciężaj) prowadzi do powstawania kodu z goroutine niskiej jakości. W niniejszym artykule zostaną zaprezentowane wybrane metody i techniki pozwalające przygotować się na takie sytuacje.

## Zarządzanie współbieżnością

### context

Obecność pakietu `context` jako pierwszej techniki zarządzania może wydawać się zaskakująca. W języku Go jednak `context` wykracza poza zwykłą funkcję anulowania i odgrywa znakomitą rolę w zarządzaniu całym drzewem zadań. Dla osób niezaznajomionych z tym pakietem poniżej znajduje się jego krótkie omówienie.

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

Powyższy kod wykorzystuje `context`, aby po upływie 1 sekundy wypisać `Context is done!`. Pakiet `context` umożliwia sprawdzanie stanu anulowania za pośrednictwem metody `Done()`, a także udostępnia różnorodne mechanizmy anulowania poprzez metody takie jak `WithCancel`, `WithTimeout`, `WithDeadline` czy `WithValue`.

Utwórzmy prosty przykład. Załóżmy, że w celu pobrania pewnych danych z wykorzystaniem wzorca `aggregator` piszemy kod pobierający obiekty `user`, `post` oraz `comment`. Jeżeli wszystkie żądania muszą zostać zrealizowane w ciągu 2 sekund, można to zapisać w następujący sposób.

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

Powyższy kod wypisuje `Timeout!`, jeżeli nie uda się pobrać wszystkich danych w ciągu 2 sekund, natomiast w przypadku pomyślnego pobrania wszystkich danych wypisuje `All data is fetched!`. Stosowanie `context` w ten sposób pozwala na łatwe zarządzanie anulowaniem i przekroczeniem limitu czasu (timeout) również w kodzie, w którym działa wiele goroutine.

Zróżnicowane funkcje i metody związane z pakietem context można znaleźć w dokumentacji [godoc context](https://pkg.go.dev/context). Wskazane jest opanowanie podstawowych elementów, aby móc swobodnie się nimi posługiwać.

### channel

#### unbuffered channel

`channel` jest narzędziem służącym do komunikacji pomiędzy goroutine. `channel` można utworzyć za pomocą wyrażenia `make(chan T)`, gdzie `T` oznacza typ danych przekazywanych przez dany `channel`. Za pomocą operatora `<-` można wysyłać i odbierać dane przez `channel`, natomiast funkcja `close` służy do jego zamykania.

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

Powyższy kod wykorzystuje `channel` do wypisania wartości 1 oraz 2. Przedstawia on jedynie proste wysyłanie i odbieranie wartości przez `channel`. Niemniej jednak `channel` oferuje znacznie szerszą funkcjonalność. W pierwszej kolejności omówione zostaną `buffered channel` oraz `unbuffered channel`. Przed rozpoczęciem należy zaznaczyć, że zaprezentowany powyżej przykład wykorzystuje `unbuffered channel`, w którym operacja wysłania danych do kanału oraz operacja ich odebrania muszą nastąpić jednocześnie. W przeciwnym razie może dojść do zakleszczenia (deadlock).

#### buffered channel

Jak wyglądałaby sytuacja, gdyby powyższy kod nie ograniczał się do prostego wypisywania, lecz realizował dwa obciążające procesy? Gdyby drugi proces podczas odczytu i przetwarzania uległ długotrwałemu zawieszeniu (hang), pierwszy proces również zostałby na ten czas zatrzymany. Aby zapobiec takiej sytuacji, można zastosować `buffered channel`.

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

Powyższy kod wykorzystuje `buffered channel` do wypisania wartości 1 oraz 2. Zastosowanie `buffered channel` sprawia, że operacja wysyłania danych do `channel` i ich odbierania nie muszą zachodzić jednocześnie. Umieszczenie bufora w kanale zapewnia zapas równy jego długości, co zapobiega opóźnieniom w realizacji zadań wynikającym z wpływu operacji wykonywanych na późniejszym etapie.

#### select

W przypadku obsługi wielu kanałów zastosowanie składni `select` pozwala w łatwy sposób zaimplementować strukturę `fan-in`.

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

Powyższy kod tworzy trzy kanały cyklicznie przekazujące wartości 1, 2 i 3, a następnie wykorzystuje `select` do odbierania wartości z kanałów i ich wypisywania. Tego rodzaju użycie konstrukcji `select` umożliwia jednoczesne odbieranie danych z wielu kanałów oraz ich przetwarzanie natychmiast po nadejściu.

#### for range

Dane z `channel` można w prosty sposób odbierać za pomocą pętli `for range`. Zastosowanie `for range` dla kanału powoduje wykonywanie iteracji przy każdym dodaniu danych do danego kanału, a po jego zamknięciu pętla zostaje zakończona.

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

Powyższy kod wykorzystuje `channel` do wypisania wartości 1 oraz 2. Dzięki zastosowaniu `for range` dane są odbierane i wypisywane za każdym razem, gdy zostaną umieszczone w kanale. Po zamknięciu kanału pętla ulega zakończeniu.

Jak już kilkakrotnie pokazano powyżej, składnia ta może służyć również jako prosty środek synchronizacji.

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

Powyższy kod po sekundowym oczekiwaniu wypisuje `Hello, World!`. Zastosowano tu `channel`, aby przekształcić kod synchroniczny w kod asynchroniczny. Wykorzystanie `channel` w ten sposób pozwala w prosty sposób przekształcać kod synchroniczny w asynchroniczny oraz wyznaczać punkty `join`.

#### etc

1. Wysłanie danych do nil channel lub ich odebranie z niego może prowadzić do nieskończonej pętli i wystąpienia deadlock.
2. Wysłanie danych po zamknięciu kanału powoduje wystąpienie panic.
3. Nawet jeśli kanał nie zostanie jawnie zamknięty, GC zamknie go podczas zwalniania pamięci.

### mutex

#### spinlock

`spinlock` jest metodą synchronizacji polegającą na ciągłym podejmowaniu prób uzyskania blokady (lock) w pętli. W języku Go można w prosty sposób zaimplementować spinlock przy użyciu wskaźników.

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

Powyższy kod stanowi implementację pakietu `spinlock`. Wykorzystano w nim pakiet `sync/atomic` do zrealizowania typu `SpinLock`. W metodzie `Lock` próba uzyskania blokady odbywa się za pomocą funkcji `atomic.CompareAndSwapUintptr`, natomiast w metodzie `Unlock` blokada jest zwalniana przy użyciu `atomic.StoreUintptr`. Ponieważ mechanizm ten podejmuje próby uzyskania blokady bez przerwy, aż do momentu jej zdobycia stale obciąża CPU i może wpaść w nieskończoną pętlę. Z tego względu `spinlock` zaleca się stosować wyłącznie do prostej synchronizacji lub przez bardzo krótki czas.

#### sync.Mutex

`mutex` jest narzędziem służącym do synchronizacji pomiędzy goroutine. Udostępniany w pakiecie `sync` typ `mutex` oferuje metody takie jak `Lock`, `Unlock`, `RLock` czy `RUnlock`. `mutex` można utworzyć za pomocą `sync.Mutex`, a ponadto możliwe jest użycie blokady odczytu/zapisu za pośrednictwem `sync.RWMutex`.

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

W powyższym kodzie dwie goroutine uzyskują dostęp do tej samej zmiennej `count` niemal jednocześnie. Użycie `mutex` w celu objęcia sekcją krytyczną fragmentu kodu odwołującego się do zmiennej `count` pozwala zapobiec współbieżnemu dostępowi do niej. W rezultacie kod ten, niezależnie od liczby uruchomień, niezmiennie wypisze wartość `2`.

#### sync.RWMutex

`sync.RWMutex` jest typem `mutex` umożliwiającym rozróżnienie pomiędzy blokadą odczytu (read lock) a blokadą zapisu (write lock). Metody `RLock` oraz `RUnlock` pozwalają odpowiednio założyć i zwolnić blokadę odczytu.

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

Powyższy kod przedstawia implementację `ConcurrentMap` z wykorzystaniem `sync.RWMutex`. W metodzie `Get` zakładana jest blokada odczytu, natomiast w metodzie `Set` blokada zapisu, co gwarantuje bezpieczny dostęp i modyfikację mapy `data`. Blokada odczytu jest niezbędna, aby w sytuacjach z przewagą prostych operacji odczytu nie zakładać blokady zapisu, lecz jedynie blokadę odczytu, umożliwiając tym samym jednoczesne wykonywanie odczytów przez wiele goroutine. Dzięki temu w przypadkach niewymagających zmiany stanu i zakładania blokady zapisu samo użycie blokady odczytu pozwala poprawić wydajność.

#### fakelock

`fakelock` jest prostą techniką implementującą interfejs `sync.Locker`. Struktura ta udostępnia te same metody co `sync.Mutex`, jednak w rzeczywistości nie wykonuje żadnej operacji.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

Powyższy kod stanowi implementację pakietu `fakelock`. Pakiet ten implementuje interfejs `sync.Locker`, udostępniając metody `Lock` oraz `Unlock`, które faktycznie nie podejmują żadnego działania. Przyczyny, dla których taki kod bywa potrzebny, zostaną omówione przy odpowiedniej okazji.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` jest narzędziem służącym do oczekiwania na zakończenie pracy wszystkich goroutine. Udostępnia ono metody `Add`, `Done` i `Wait`: metoda `Add` zwiększa licznik goroutine, metoda `Done` sygnalizuje zakończenie zadania przez goroutine, natomiast metoda `Wait` wstrzymuje wykonanie do czasu ukończenia wszystkich zadań.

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

Powyższy kod wykorzystuje `sync.WaitGroup`, aby 100 goroutine jednocześnie zwiększało wartość zmiennej `c`. Dzięki użyciu `sync.WaitGroup` program oczekuje na zakończenie wszystkich goroutine, a następnie wypisuje zsumowaną wartość zmiennej `c`. W przypadku realizacji `fork & join` dla niewielkiej liczby zadań wystarczające może być samo użycie kanału, jednak dla dużej liczby zadań zastosowanie `sync.WaitGroup` również stanowi trafny wybór.

#### with slice

W połączeniu ze slice narzędzie `waitgroup` może stanowić znakomity mechanizm zarządzania współbieżnie wykonywanymi zadaniami bez użycia blokad (lock-free).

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

Powyższy kod wykorzystuje wyłącznie `waitgroup`, aby poszczególne goroutine współbieżnie wygenerowały 10 losowych liczb całkowitych i zapisały je pod przypisanymi indeksami. Dzięki zastosowaniu `waitgroup` program czeka na zakończenie wszystkich goroutine, po czym wypisuje `Done`. Takie użycie `waitgroup` pozwala wielu goroutine wykonywać pracę równocześnie, zapisywać dane bez użycia blokad aż do zakończenia wszystkich zadań, a następnie przeprowadzić zbiorcze przetwarzanie końcowe.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` jest pakietem rozszerzającym `sync.WaitGroup`. W odróżnieniu od `sync.WaitGroup`, w przypadku wystąpienia błędu w dowolnej goroutine `errgroup` anuluje wszystkie pozostałe goroutine i zwraca ten błąd.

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

Powyższy kod wykorzystuje `errgroup` do utworzenia 10 goroutine i wywołania błędu w piątej z nich. Błąd w piątej goroutine został wywołany celowo, aby zilustrować przypadek jego wystąpienia. W rzeczywistych zastosowaniach `errgroup` służy do uruchamiania goroutine oraz realizacji różnorodnych czynności końcowych w odpowiedzi na błędy pojawiające się w poszczególnych goroutine.

### once

Jest to narzędzie służące do jednokrotnego uruchomienia kodu, który powinien zostać wykonany dokładnie raz. Powiązany kod można wywoływać za pośrednictwem poniższych konstruktorów.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` gwarantuje po prostu, że dana funkcja zostanie wykonana w całym programie dokładnie jeden raz.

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

Powyższy kod wykorzystuje `sync.OnceFunc` do wypisania `Hello, World!`. Funkcja `once` utworzona za pomocą `sync.OnceFunc` pomimo wielokrotnego wywołania spowoduje wypisanie komunikatu `Hello, World!` tylko jeden raz.

#### OnceValue

`OnceValue` nie tylko zapewnia jednokrotne wykonanie danej funkcji w całym cyklu życia programu, lecz także zapisuje jej wartość zwracaną i zwraca ją przy kolejnych wywołaniach.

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

Powyższy kod wykorzystuje `sync.OnceValue` do inkrementacji zmiennej `c` o 1. Pomimo wielokrotnego wywoływania funkcji `once` utworzonej za pomocą `sync.OnceValue`, zmienna `c` zostaje zwiększona tylko raz, w wyniku czego zwracana jest wartość 1.

#### OnceValues

`OnceValues` działa analogicznie do `OnceValue`, jednak umożliwia zwracanie wielu wartości.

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

Powyższy kod wykorzystuje `sync.OnceValues` do inkrementacji zmiennej `c` o 1. Pomimo wielokrotnego wywoływania funkcji `once` utworzonej za pomocą `sync.OnceValues`, zmienna `c` zostaje zwiększona tylko raz, a zwracana jest wartość 1.

### atomic

Pakiet `atomic` udostępnia operacje atomowe. Oferuje on metody takie jak `Add`, `CompareAndSwap`, `Load`, `Store` czy `Swap`, jednak obecnie zaleca się korzystanie z dedykowanych typów, takich jak `Int64`, `Uint64` oraz `Pointer`.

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

Jest to przykład zaprezentowany już wcześniej. Wykorzystuje on typ `atomic.Int64` do atomowej inkrementacji zmiennej `c`. Metody `Add` i `Load` pozwalają odpowiednio na atomowe zwiększanie i odczytywanie wartości zmiennej. Ponadto metoda `Store` służy do zapisu wartości, `Swap` do jej wymiany, a `CompareAndSwap` do warunkowej wymiany wartości po uprzednim porównaniu.

### cond

#### sync.Cond

Pakiet `cond` udostępnia zmienną warunkową (condition variable). Można ją utworzyć za pomocą `sync.Cond`, a oferuje ona metody `Wait`, `Signal` oraz `Broadcast`.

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

Powyższy kod wykorzystuje `sync.Cond` do oczekiwania, aż zmienna `ready` przyjmie wartość `true`. Po spełnieniu tego warunku wypisywany jest komunikat `Ready!`. Zastosowanie `sync.Cond` w ten sposób pozwala wielu goroutine jednocześnie oczekiwać na spełnienie określonego warunku.

Można to wykorzystać do zaimplementowania prostej kolejki (`queue`).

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

Wykorzystanie `sync.Cond` w powyższy sposób pozwala, zamiast generować wysokie obciążenie CPU za pomocą `spin-lock`, oczekiwać w sposób wydajny i wznowić działanie po spełnieniu warunku.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

Pakiet `semaphore` udostępnia semafor. Można go utworzyć przy użyciu typu `golang.org/x/sync/semaphore.Semaphore`, który oferuje metody `Acquire`, `Release` oraz `TryAcquire`.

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

Powyższy kod tworzy semafor za pomocą pakietu `semaphore`, a następnie demonstruje sposób jego zajmowania przy użyciu metody `Acquire` oraz zwalniania za pośrednictwem metody `Release`. Przedstawiono w nim podstawowy mechanizm pozyskiwania i zwalniania semafora.

## Podsumowanie

Przedstawione powyżej zagadnienia obejmują niezbędne podstawy. Na podstawie treści zawartych w niniejszym artykule czytelnicy powinni zyskać zrozumienie zasad zarządzania współbieżnością za pomocą goroutine oraz umiejętność ich praktycznego stosowania. Mamy nadzieję, że artykuł okazał się pomocny. Dziękujemy za lekturę.