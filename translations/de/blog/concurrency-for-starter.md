---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Go Concurrency Starter Pack
description: Eine Einführung in verschiedene Werkzeuge und Techniken für die Concurrency-Verwaltung in Go, darunter Goroutines, Channels und Mutexes.
language: de
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Überblick

### Kurze Einführung

Die Programmiersprache Go stellt eine Vielzahl von Werkzeugen für die Verwaltung von Concurrency bereit. In diesem Artikel werden einige davon sowie ausgewählte Techniken und Vorgehensweisen vorgestellt.

### Goroutine?

Eine Goroutine ist eine neuartige Form des Concurrency-Modells, das von der Programmiersprache Go unterstützt wird. Im Allgemeinen beziehen Programme für die gleichzeitige Ausführung mehrerer Aufgaben OS Threads vom Betriebssystem und führen diese Aufgaben parallel entsprechend der Anzahl der vorhandenen Cores aus. Um eine feingranularere Concurrency zu realisieren, werden im Userland Green Threads erzeugt, sodass mehrere Green Threads innerhalb eines einzelnen OS Threads abwechselnd Aufgaben bearbeiten. Im Falle von Goroutines wurde diese Form von Green Threads jedoch noch kleiner und effizienter gestaltet. Goroutines verbrauchen weniger Speicher als Threads und können schneller erzeugt sowie gewechselt werden.

Für die Verwendung einer Goroutine genügt es, lediglich das Schlüsselwort `go` einzusetzen. Dies ermöglicht es, im Rahmen der Programmentwicklung synchronen Code auf intuitive Weise als asynchronen Code auszuführen.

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

Dieser Code wandelt einen einfachen synchronen Ablauf, der eine Sekunde pausiert und anschließend `Hello, World!` ausgibt, in einen asynchronen Ausführungsfluss um. Das vorliegende Beispiel ist zwar schlicht gehalten, doch bei der Überführung komplexeren synchronen Codes in asynchronen Code verbessern sich Lesbarkeit, Übersichtlichkeit und Verständlichkeit erheblich gegenüber herkömmlichen Ansätzen wie `async/await` oder `promise`.

In vielen Fällen entsteht jedoch unzulänglicher Goroutine-Code, wenn ein solches bloßes asynchrones Aufrufen synchronen Codes sowie Abläufe wie `fork & join` (einem dem Teile-und-Herrsche-Prinzip ähnlichen Muster) nicht hinreichend verstanden wurden. In diesem Artikel werden einige Methoden und Techniken vorgestellt, um solchen Situationen vorzubeugen.

## Concurrency-Verwaltung

### context

Es mag überraschen, dass `context` als erste Verwaltungstechnik angeführt wird. In der Programmiersprache Go übernimmt `context` jedoch über eine bloße Abbruchfunktion hinaus eine herausragende Rolle bei der Verwaltung des gesamten Aufgabenbaums. Für diejenigen, die mit diesem Package noch nicht vertraut sind, folgt eine kurze Erläuterung.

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

Der obige Code verwendet `context`, um nach einer Sekunde `Context is done!` auszugeben. Über die Methode `Done()` lässt sich prüfen, ob ein Abbruch erfolgt ist; zudem stellt `context` durch Methoden wie `WithCancel`, `WithTimeout`, `WithDeadline` und `WithValue` verschiedene Abbruch- und Steuerungsmechanismen bereit.

Betrachten wir ein einfaches Beispiel. Angenommen, es soll Code unter Verwendung des `aggregator`-Musters geschrieben werden, der Daten für `user`, `post` und `comment` abruft. Wenn sämtliche Anfragen innerhalb von zwei Sekunden abgeschlossen sein müssen, kann dies wie folgt umgesetzt werden:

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

Der obige Code gibt `Timeout!` aus, falls nicht alle Daten innerhalb von zwei Sekunden abgerufen werden können, und `All data is fetched!`, sobald sämtliche Daten erfolgreich bezogen wurden. Durch den Einsatz von `context` auf diese Weise lassen sich Abbrüche und Timeouts auch in Code mit mehreren aktiven Goroutines zuverlässig verwalten.

Eine Übersicht über die zugehörigen Funktionen und Methoden von `context` findet sich in der Dokumentation unter [godoc context](https://pkg.go.dev/context). Es ist empfehlenswert, sich die grundlegenden Funktionen anzueignen, um sie routiniert einsetzen zu können.

### channel

#### unbuffered channel

Ein `channel` ist ein Werkzeug zur Kommunikation zwischen Goroutines. Ein `channel` lässt sich mittels `make(chan T)` erzeugen. Dabei bezeichnet `T` den Datentyp, den der jeweilige `channel` überträgt. Über den Operator `<-` können Daten gesendet und empfangen werden, und mithilfe von `close` wird der `channel` geschlossen.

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

Der obige Code verwendet einen `channel`, um die Werte 1 und 2 auszugeben. Dieses Beispiel zeigt lediglich das Senden und Empfangen von Werten über einen `channel`. Ein `channel` bietet jedoch weitaus mehr Funktionalität. Zunächst sollen `buffered channel` und `unbuffered channel` näher betrachtet werden. Vorab ist festzuhalten, dass das obige Beispiel einen `unbuffered channel` verwendet, bei dem das Senden und das Empfangen von Daten gleichzeitig stattfinden müssen. Finden diese beiden Vorgänge nicht gleichzeitig statt, kann ein Deadlock auftreten.

#### buffered channel

Wie verhält es sich jedoch, wenn es sich bei dem obigen Code nicht um eine einfache Ausgabe, sondern um zwei Prozesse mit rechenintensiven Aufgaben handelt? Kommt es im zweiten Prozess beim Lesen und Verarbeiten zu einer lang anhaltenden Blockade, wird auch der erste Prozess für diese Dauer angehalten. Um einer solchen Situation vorzubeugen, kann ein `buffered channel` eingesetzt werden.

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

Der obige Code nutzt einen `buffered channel`, um 1 und 2 auszugeben. Durch die Verwendung eines `buffered channel` wird sichergestellt, dass das Senden und das Empfangen von Daten über den `channel` nicht zwingend gleichzeitig erfolgen müssen. Ein derartiger Puffer im Channel schafft einen entsprechenden Spielraum und verhindert Verzögerungen, die durch nachgelagerte Verarbeitungsschritte verursacht werden könnten.

#### select

Bei der Arbeit mit mehreren Channels lässt sich mithilfe der `select`-Syntax auf einfache Weise eine `fan-in`-Struktur realisieren.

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

Der obige Code erzeugt drei Channels, die periodisch die Werte 1, 2 und 3 senden, und nutzt `select`, um diese Werte zu empfangen und auszugeben. Auf diese Weise ermöglicht `select` den gleichzeitigen Datenempfang aus mehreren Channels sowie die unmittelbare Verarbeitung der jeweils eintreffenden Werte.

#### for range

Daten aus einem `channel` lassen sich mithilfe von `for range` bequem empfangen. Wird `for range` auf einen Channel angewendet, wird der Schleifenkörper bei jedem neu hinzukommenden Element ausgeführt; sobald der Channel geschlossen wird, endet die Schleife.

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

Der obige Code verwendet einen `channel`, um 1 und 2 auszugeben. Dabei sorgt `for range` dafür, dass jeder neu in den Channel gesendete Wert empfangen und ausgegeben wird. Nach dem Schließen des Channels wird die Schleife beendet.

Wie bereits mehrfach gezeigt wurde, kann diese Syntax auch als einfaches Mittel zur Synchronisation dienen.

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

Der obige Code pausiert eine Sekunde und gibt anschließend `Hello, World!` aus. Hier wird ein `channel` eingesetzt, um synchronen Code in asynchronen Code zu überführen. Auf diese Weise lässt sich synchroner Code problemlos asynchron ausführen und ein definierter `join`-Punkt festlegen.

#### etc

1. Das Senden an einen oder das Empfangen von einem `nil`-Channel führt zu einer dauerhaften Blockierung und kann einen Deadlock verursachen.
2. Das Senden von Daten an einen bereits geschlossenen Channel löst eine `panic` aus.
3. Auch wenn ein Channel nicht explizit geschlossen wird, gibt ihn der GC bei der Speicherbereinigung frei.

### mutex

#### spinlock

Ein `spinlock` ist eine Synchronisationsmethode, bei der innerhalb einer Schleife fortlaufend versucht wird, ein Lock zu erwerben. In Go lässt sich ein Spinlock mithilfe von Pointern auf einfache Weise implementieren.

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

Der obige Code implementiert das Package `spinlock`. Dabei wird `sync/atomic` verwendet, um `SpinLock` umzusetzen. Die Methode `Lock` versucht mittels `atomic.CompareAndSwapUintptr`, das Lock zu erwerben, während die Methode `Unlock` es mithilfe von `atomic.StoreUintptr` wieder freigibt. Da dieser Ansatz ununterbrochen auf das Lock prüft, beansprucht er bis zum Erwerb kontinuierlich CPU-Zeit und kann eine Endlosschleife verursachen. Folglich sollte ein `spinlock` lediglich für einfache Synchronisationsaufgaben oder für sehr kurze Sperrzeiten eingesetzt werden.

#### sync.Mutex

Ein `mutex` ist ein Werkzeug zur Synchronisation zwischen Goroutines. Der im Package `sync` bereitgestellte `mutex` bietet Methoden wie `Lock`, `Unlock`, `RLock` und `RUnlock`. Ein Mutex kann mit `sync.Mutex` erzeugt werden; alternativ steht `sync.RWMutex` für Lese- und Schreib-Locks zur Verfügung.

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

Im obigen Code greifen zwei Goroutines nahezu zeitgleich auf dieselbe Variable `count` zu. Indem der Zugriff auf `count` mithilfe eines `mutex` als Critical Section abgesichert wird, lässt sich ein gleichzeitiger Zugriff auf diese Variable verhindern. Dadurch gibt das Programm unabhängig von der Anzahl der Ausführungen konsistent `2` aus.

#### sync.RWMutex

`sync.RWMutex` ist ein `mutex`, der zwischen Lese-Locks und Schreib-Locks unterscheidet. Mit den Methoden `RLock` und `RUnlock` lässt sich ein Lese-Lock setzen und wieder freigeben.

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

Der obige Code implementiert eine `ConcurrentMap` unter Verwendung von `sync.RWMutex`. Dabei wird in der Methode `Get` ein Lese-Lock und in der Methode `Set` ein Schreib-Lock erworben, sodass sicher auf die Map `data` zugegriffen und diese modifiziert werden kann. Die Notwendigkeit eines Lese-Locks besteht darin, bei zahlreichen reinen Leseoperationen kein Schreib-Lock zu erzwingen, sondern mehreren Goroutines gleichzeitige Lesezugriffe zu ermöglichen. So lässt sich die Leistungsfähigkeit steigern, sofern keine Zustandsänderung stattfindet und daher kein Schreib-Lock erforderlich ist.

#### fakelock

`fakelock` ist ein einfacher Kniff zur Implementierung von `sync.Locker`. Dieses Struct stellt dieselben Methoden wie `sync.Mutex` bereit, führt jedoch keinerlei tatsächliche Synchronisation aus.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

Der obige Code implementiert das Package `fakelock`. Dieses Package implementiert `sync.Locker` und stellt die Methoden `Lock` und `Unlock` bereit, ohne tatsächlich eine Operation auszuführen. Weshalb ein solcher Code sinnvoll ist, wird bei geeigneter Gelegenheit erläutert.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` ist ein Werkzeug, um auf den Abschluss sämtlicher Aufgaben mehrerer Goroutines zu warten. Es stellt die Methoden `Add`, `Done` und `Wait` bereit: Mit `Add` wird die Anzahl der zu erwartenden Goroutines erhöht, mit `Done` signalisiert eine Goroutine das Ende ihrer Arbeit, und `Wait` blockiert, bis alle Goroutines abgeschlossen sind.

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

Der obige Code verwendet `sync.WaitGroup`, um 100 Goroutines gleichzeitig einen Wert zur Variable `c` addieren zu lassen. Mithilfe von `sync.WaitGroup` wird auf die Beendigung sämtlicher Goroutines gewartet, bevor der in `c` akkumulierte Wert ausgegeben wird. Für ein einfaches `fork & join` einiger weniger Aufgaben mag ein Channel ausreichen; bei einer großen Anzahl von Aufgaben stellt `sync.WaitGroup` jedoch ebenfalls eine sehr geeignete Wahl dar.

#### with slice

In Kombination mit einem Slice kann eine `waitgroup` ein hervorragendes Werkzeug sein, um nebenläufige Aufgaben ganz ohne Locks zu verwalten.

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

Der obige Code nutzt ausschließlich eine `waitgroup`, damit jede Goroutine gleichzeitig eine Zufallszahl erzeugt und diese an dem ihr zugewiesenen Index speichert. Nach dem Warten auf alle Goroutines mittels `waitgroup` wird `Done` ausgegeben. Auf diese Weise können mehrere Goroutines parallel arbeiten, Ergebnisse ohne Lock ablegen und nach Abschluss aller Aufgaben gesammelt weiterverarbeiten.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` ist ein Package, das `sync.WaitGroup` erweitert. Im Gegensatz zu `sync.WaitGroup` bricht `errgroup` bei einem Fehler in auch nur einer der Goroutines sämtliche übrigen Goroutines ab und gibt diesen Fehler zurück.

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

Der obige Code verwendet `errgroup`, um zehn Goroutines zu erzeugen und in der fünften Goroutine absichtlich einen Fehler auszulösen. Dieses Vorgehen dient dazu, den Fehlerfall anschaulich zu demonstrieren. In der praktischen Anwendung werden die Goroutines über `errgroup` gestartet, und auftretende Fehler werden im Anschluss entsprechend nachbearbeitet.

### once

Dies ist ein Werkzeug zur Ausführung von Code, der genau einmal ausgeführt werden darf. Mithilfe der folgenden Konstruktoren kann entsprechender Code ausgeführt werden:

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` stellt schlicht sicher, dass die übergebene Funktion insgesamt genau einmal ausgeführt wird.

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

Der obige Code nutzt `sync.OnceFunc`, um `Hello, World!` auszugeben. Obwohl die über `sync.OnceFunc` erzeugte Funktion `once` mehrfach aufgerufen wird, erfolgt die Ausgabe von `Hello, World!` genau einmal.

#### OnceValue

`OnceValue` stellt nicht nur sicher, dass die Funktion insgesamt genau einmal ausgeführt wird, sondern speichert auch deren Rückgabewert, um ihn bei späteren Aufrufen erneut zurückzugeben.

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

Der obige Code verwendet `sync.OnceValue`, um die Variable `c` um 1 zu erhöhen. Selbst bei mehrfachem Aufruf der mittels `sync.OnceValue` erzeugten Funktion `once` wird die Variable `c` lediglich einmal inkrementiert, sodass stets 1 zurückgegeben wird.

#### OnceValues

`OnceValues` funktioniert analog zu `OnceValue`, kann jedoch mehrere Werte zurückgeben.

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

Der obige Code nutzt `sync.OnceValues`, um die Variable `c` um 1 zu erhöhen. Auch hier bewirken wiederholte Aufrufe der über `sync.OnceValues` erstellten Funktion `once`, dass die Variable `c` nur einmal erhöht wird und jeweils der Wert 1 zurückgegeben wird.

### atomic

Das Package `atomic` stellt atomare Operationen bereit. Zwar bietet es Methoden wie `Add`, `CompareAndSwap`, `Load`, `Store` und `Swap`, jedoch wird in neuerem Go-Code die Verwendung der Typen wie `Int64`, `Uint64` und `Pointer` empfohlen.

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

Hierbei handelt es sich um das bereits zuvor verwendete Beispiel. Es nutzt den Typ `atomic.Int64`, um die Variable `c` atomar zu inkrementieren. Mit den Methoden `Add` und `Load` lässt sich die Variable atomar erhöhen beziehungsweise auslesen. Darüber hinaus kann ein Wert mit `Store` gespeichert, mit `Swap` ausgetauscht und mit `CompareAndSwap` nach einem erfolgreichen Vergleich ersetzt werden.

### cond

#### sync.Cond

Das Package `cond` stellt Condition Variables bereit. Eine entsprechende Instanz wird mittels `sync.Cond` erzeugt und bietet die Methoden `Wait`, `Signal` und `Broadcast`.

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

Der obige Code verwendet `sync.Cond`, um zu warten, bis die Variable `ready` den Wert `true` annimmt. Sobald dies der Fall ist, wird `Ready!` ausgegeben. Auf diese Weise können mehrere Goroutines mithilfe von `sync.Cond` gleichzeitig auf das Eintreten einer bestimmten Bedingung warten.

Unter Nutzung dieses Mechanismus lässt sich eine einfache `queue` implementieren.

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

Durch den Einsatz von `sync.Cond` lässt sich anstelle einer CPU-intensiven `spin-lock`-Schleife effizient warten und die Ausführung wieder aufnehmen, sobald die erforderliche Bedingung erfüllt ist.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

Das Package `semaphore` stellt Semaphores bereit. Diese können über `golang.org/x/sync/semaphore.Semaphore` erzeugt werden und bieten die Methoden `Acquire`, `Release` und `TryAcquire`.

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

Der obige Code erstellt mithilfe von `semaphore` ein Semaphore und veranschaulicht, wie es über entsprechende Methoden erworben und mit `Release` wieder freigegeben wird.

## Fazit

Damit sollten die wesentlichen Grundlagen abgedeckt sein. Es ist zu hoffen, dass die Inhalte dieses Artikels dazu beitragen, die Verwaltung von Concurrency mithilfe von Goroutines zu verstehen und in der Praxis sicher anzuwenden. Vielen Dank für Ihre Aufmerksamkeit.
