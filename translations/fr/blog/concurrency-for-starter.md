---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Kit de démarrage pour la concurrency en Go
description: Présentation de divers outils et techniques pour la gestion de la concurrency en Go, tels que goroutine, channel et mutex.
language: fr
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Aperçu

### Brève introduction

Le langage Go dispose de nombreux outils dédiés à la gestion de la concurrency. Dans cet article, nous vous présenterons certains d'entre eux ainsi que diverses astuces.

### Qu'est-ce qu'une goroutine ?

La goroutine constitue une nouvelle forme de modèle de concurrency prise en charge par le langage Go. En règle générale, afin d'exécuter plusieurs tâches simultanément, un programme obtient des OS threads auprès du système d'exploitation et réalise les opérations en parallèle selon le nombre de cœurs disponibles. En outre, pour mettre en œuvre une concurrency à une granularité plus fine, des green threads sont créés dans l'userland afin de permettre à plusieurs green threads de s'exécuter alternativement au sein d'un même OS thread. Toutefois, dans le cas de la goroutine, cette forme de green thread a été rendue encore plus légère et plus efficace. Une telle goroutine consomme moins de mémoire qu'un thread et peut être créée et commutée plus rapidement que ce dernier.

Pour utiliser une goroutine, il suffit simplement d'employer le mot-clé `go`. Cela permet, au cours de la rédaction du programme, d'exécuter de manière intuitive du code synchrone en tant que code asynchrone.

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

Ce code transforme simplement un code synchrone qui attend 1 seconde puis affiche `Hello, World!` en un flux asynchrone. Bien que l'exemple actuel soit élémentaire, lorsque l'on convertit un code quelque peu complexe d'une forme synchrone vers une forme asynchrone, la lisibilité, la visibilité et la compréhension du code s'avèrent supérieures à celles des approches existantes telles que async await ou promise.

Cependant, dans de nombreux cas, faute de maîtriser le flux consistant à appeler simplement un code synchrone de manière asynchrone ainsi que des flux tels que `fork & join` (semblables à l'approche diviser pour régner), il arrive que l'on produise un code de goroutine de médiocre qualité. Nous présenterons dans cet article quelques méthodes et techniques permettant de prévenir de telles situations.

## Gestion de la concurrency

### context

Il peut sembler surprenant que `context` apparaisse comme la première technique de gestion. Néanmoins, dans le langage Go, `context` dépasse largement la simple fonctionnalité d'annulation et joue un rôle remarquable dans la gestion de l'ensemble de l'arbre de tâches. Pour les lecteurs qui ne le connaîtraient pas, nous présenterons brièvement ce package.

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

Le code ci-dessus utilise `context` afin d'afficher `Context is done!` après 1 seconde. `context` permet de vérifier l'état d'annulation au moyen de la méthode `Done()`, et fournit diverses méthodes d'annulation telles que `WithCancel`, `WithTimeout`, `WithDeadline` et `WithValue`.

Élaborons un exemple simple. Supposons que vous rédigiez un code qui utilise le patron `aggregator` pour récupérer `user`, `post` et `comment` afin d'obtenir certaines données. Si toutes les requêtes doivent être effectuées dans un délai de 2 secondes, vous pouvez écrire ce qui suit.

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

Le code ci-dessus affiche `Timeout!` si toutes les données ne peuvent pas être récupérées dans un délai de 2 secondes, et affiche `All data is fetched!` lorsque l'ensemble des données est obtenu. En utilisant `context` de cette manière, il devient aisé de gérer les annulations et les timeouts, même dans un code où plusieurs goroutines s'exécutent simultanément.

Diverses fonctions et méthodes relatives à context sont consultables sur [godoc context](https://pkg.go.dev/context). Nous souhaitons que vous puissiez vous familiariser avec les fonctionnalités élémentaires afin de les employer aisément.

### channel

#### unbuffered channel

Un `channel` est un outil destiné à la communication entre goroutines. Un `channel` peut être créé au moyen de `make(chan T)`. Ici, `T` désigne le type de données que ce `channel` transmettra. Les données peuvent être envoyées et reçues sur un `channel` grâce à `<-`, et le `channel` peut être fermé à l'aide de `close`.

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

Le code ci-dessus utilise un `channel` pour afficher 1 et 2. Cet exemple se contente de montrer l'envoi et la réception de valeurs via un `channel`. Toutefois, un `channel` offre bien davantage de fonctionnalités. Examinons d'abord le `buffered channel` et l'`unbuffered channel`. Avant de commencer, précisons que l'exemple rédigé ci-dessus repose sur un `unbuffered channel`, dans lequel l'envoi et la réception de données sur le channel doivent s'effectuer simultanément. Si ces deux opérations n'ont pas lieu simultanément, un deadlock peut se produire.

#### buffered channel

Qu'en serait-il si le code ci-dessus ne se limitait pas à un simple affichage, mais impliquait deux processus exécutant des tâches lourdes ? Si le second processus se figeait longuement pendant la lecture et le traitement, le premier processus demeurerait également bloqué durant cette période. Pour prévenir une telle situation, nous pouvons recourir à un `buffered channel`.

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

Le code ci-dessus utilise un `buffered channel` pour afficher 1 et 2. Grâce à ce `buffered channel`, l'envoi et la réception de données sur le `channel` ne doivent plus nécessairement avoir lieu simultanément. En dotant ainsi le channel d'un buffer, on dispose d'une marge correspondant à sa longueur, ce qui permet d'éviter les retards de traitement provoqués par les tâches en aval.

#### select

Lors de la manipulation de plusieurs channels, l'utilisation de la syntaxe `select` permet d'implémenter aisément une structure `fan-in`.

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

Le code ci-dessus crée trois channels transmettant périodiquement 1, 2 et 3, puis utilise `select` pour recevoir les valeurs issues de ces channels et les afficher. Employer `select` de cette manière permet de recevoir simultanément des données en provenance de plusieurs channels et de les traiter dès leur réception.

#### for range

Il est aisé de recevoir des données depuis un `channel` en utilisant `for range`. Lorsque `for range` est appliqué à un channel, la boucle s'exécute à chaque ajout de donnée dans ce channel et se termine dès que celui-ci est fermé.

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

Le code ci-dessus utilise un `channel` pour afficher 1 et 2. Dans ce code, `for range` est employé pour recevoir et afficher chaque donnée à mesure qu'elle est ajoutée au channel. La boucle prend fin lorsque le channel est fermé.

Comme illustré à plusieurs reprises précédemment, cette syntaxe peut également servir de simple moyen de synchronisation.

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

Le code ci-dessus attend 1 seconde puis affiche `Hello, World!`. Dans cet exemple, un `channel` est utilisé pour convertir un code synchrone en code asynchrone. En utilisant un `channel` de cette façon, il est facile de transformer un code synchrone en code asynchrone et de définir un point de `join`.

#### etc

1. Si l'on envoie ou reçoit des données sur un nil channel, le programme peut entrer dans une boucle infinie et provoquer un deadlock.
2. Si l'on envoie des données après la fermeture d'un channel, un panic survient.
3. Même si un channel n'est pas explicitement fermé, le GC le ferme lors de sa collecte.

### mutex

#### spinlock

Le `spinlock` est une méthode de synchronisation qui tente continuellement d'acquérir un lock au sein d'une boucle. Dans le langage Go, il est aisé d'implémenter un spinlock à l'aide de pointeurs.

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

Le code ci-dessus implémente le package `spinlock`. Il emploie le package `sync/atomic` pour mettre en œuvre `SpinLock`. La méthode `Lock` tente d'acquérir le lock au moyen de `atomic.CompareAndSwapUintptr`, tandis que la méthode `Unlock` le libère avec `atomic.StoreUintptr`. Comme cette approche tente sans relâche d'obtenir le lock, elle sollicite continuellement le CPU jusqu'à son acquisition et peut conduire à une boucle infinie. Par conséquent, il est recommandé de réserver le `spinlock` à des synchronisations simples ou de très courte durée.

#### sync.Mutex

Un `mutex` est un outil destiné à la synchronisation entre goroutines. Le `mutex` fourni par le package `sync` propose des méthodes telles que `Lock`, `Unlock`, `RLock` et `RUnlock`. Un `mutex` peut être créé via `sync.Mutex`, et il est également possible d'utiliser un lock de lecture/écriture grâce à `sync.RWMutex`.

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

Dans le code ci-dessus, deux goroutines accèdent presque simultanément à la même variable `count`. Dans ce cas, l'utilisation d'un `mutex` pour transformer le code accédant à `count` en section critique permet d'empêcher les accès concurrents à cette variable. Ainsi, quel que soit le nombre d'exécutions, ce code affichera invariablement `2`.

#### sync.RWMutex

`sync.RWMutex` est un `mutex` qui permet de distinguer le lock en lecture du lock en écriture. Les méthodes `RLock` et `RUnlock` permettent d'acquérir et de libérer un lock en lecture.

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

Le code ci-dessus implémente `ConcurrentMap` à l'aide de `sync.RWMutex`. La méthode `Get` acquiert un lock en lecture et la méthode `Set` acquiert un lock en écriture afin d'accéder à la map `data` et de la modifier en toute sécurité. La nécessité d'un lock en lecture réside dans le fait que, lorsque les opérations de lecture simples sont nombreuses, l'acquisition d'un lock en lecture sans lock en écriture autorise plusieurs goroutines à lire simultanément. De cette manière, dans les cas où aucune modification d'état n'exige un lock en écriture, l'usage exclusif d'un lock en lecture permet d'améliorer les performances.

#### fakelock

`fakelock` est une astuce simple qui implémente `sync.Locker`. Cette structure expose les mêmes méthodes que `sync.Mutex`, mais n'effectue aucune opération réelle.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

Le code ci-dessus implémente le package `fakelock`. Ce package implémente `sync.Locker` afin de fournir les méthodes `Lock` et `Unlock`, sans toutefois exécuter la moindre action réelle. Nous exposerons les raisons de l'utilité d'un tel code lorsque l'occasion se présentera.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` est un outil permettant d'attendre que l'ensemble des tâches des goroutines soit terminé. Il propose les méthodes `Add`, `Done` et `Wait` : `Add` ajoute le nombre de goroutines, `Done` signale l'achèvement du travail d'une goroutine, et `Wait` suspend l'exécution jusqu'à la fin de toutes les goroutines.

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

Le code ci-dessus utilise `sync.WaitGroup` afin que 100 goroutines incrémentent simultanément la variable `c`. Dans ce code, `sync.WaitGroup` permet d'attendre la fin de toutes les goroutines avant d'afficher la valeur accumulée dans `c`. Lorsqu'il s'agit de réaliser un `fork & join` sur quelques tâches simples, l'usage exclusif de channels peut suffire ; toutefois, pour un grand nombre de tâches en `fork & join`, recourir à `sync.WaitGroup` constitue également un choix judicieux.

#### with slice

Associé à un slice, un `waitgroup` peut devenir un excellent outil de gestion d'exécutions concurrentes sans lock.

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

Le code ci-dessus emploie uniquement un `waitgroup` afin que chaque goroutine génère simultanément l'un des 10 entiers aléatoires et le stocke à l'indice qui lui est attribué. Dans ce code, `waitgroup` attend la fin de toutes les goroutines avant d'afficher `Done`. En utilisant `waitgroup` de cette manière, plusieurs goroutines peuvent exécuter des tâches en parallèle, stocker les données sans lock jusqu'à l'achèvement global, puis effectuer un post-traitement groupé une fois les opérations terminées.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` est un package qui étend `sync.WaitGroup`. Contrairement à `sync.WaitGroup`, `errgroup` annule toutes les goroutines et retourne l'erreur dès qu'une seule d'entre elles rencontre une erreur.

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

Le code ci-dessus crée 10 goroutines à l'aide d'`errgroup` et provoque une erreur dans la cinquième goroutine. Nous avons volontairement déclenché une erreur dans la cinquième goroutine afin d'illustrer ce cas de figure. En pratique, il suffit d'utiliser `errgroup` pour lancer les goroutines et d'appliquer divers post-traitements lorsqu'une erreur survient dans l'une d'elles.

### once

Il s'agit d'un outil permettant d'exécuter un code qui ne doit être lancé qu'une seule fois. Le code concerné peut être exécuté grâce aux constructeurs ci-dessous.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` garantit simplement que la fonction concernée ne puisse être exécutée qu'une seule fois au total.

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

Le code ci-dessus utilise `sync.OnceFunc` pour afficher `Hello, World!`. Grâce à `sync.OnceFunc`, la fonction `once` est créée et, même si elle est appelée à plusieurs reprises, `Hello, World!` n'est affiché qu'une seule fois.

#### OnceValue

`OnceValue` ne se contente pas d'exécuter la fonction une seule fois au total : elle mémorise également la valeur de retour de cette fonction et renvoie la valeur enregistrée lors des appels ultérieurs.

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

Le code ci-dessus utilise `sync.OnceValue` pour incrémenter la variable `c` de 1. Grâce à `sync.OnceValue`, la fonction `once` est créée et, même lorsqu'elle est appelée plusieurs fois, la valeur `1` correspondant à une unique incrémentation de `c` est retournée.

#### OnceValues

`OnceValues` fonctionne de manière identique à `OnceValue`, mais permet de retourner plusieurs valeurs.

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

Le code ci-dessus utilise `sync.OnceValues` pour incrémenter la variable `c` de 1. Grâce à `sync.OnceValues`, la fonction `once` est créée et, même lorsqu'elle est appelée plusieurs fois, la valeur `1` correspondant à une unique incrémentation de `c` est retournée.

### atomic

Le package `atomic` fournit des opérations atomiques. Bien qu'il propose des méthodes telles que `Add`, `CompareAndSwap`, `Load`, `Store` et `Swap`, l'utilisation de types tels que `Int64`, `Uint64` et `Pointer` est recommandée depuis quelque temps.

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

Il s'agit de l'exemple utilisé précédemment. Ce code emploie le type `atomic.Int64` pour incrémenter de manière atomique la variable `c`. Les méthodes `Add` et `Load` permettent respectivement d'incrémenter et de lire la variable de façon atomique. En outre, la méthode `Store` enregistre une valeur, la méthode `Swap` remplace une valeur, et la méthode `CompareAndSwap` compare la valeur avant de la remplacer si la condition est satisfaite.

### cond

#### sync.Cond

Le package `cond` fournit des variables de condition. Celles-ci peuvent être créées au moyen de `sync.Cond` et offrent les méthodes `Wait`, `Signal` et `Broadcast`.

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

Le code ci-dessus utilise `sync.Cond` pour attendre que la variable `ready` devienne `true`. Après avoir attendu avec `sync.Cond` que `ready` soit égale à `true`, il affiche `Ready!`. En utilisant `sync.Cond` de cette façon, plusieurs goroutines peuvent attendre simultanément qu'une condition spécifique soit satisfaite.

Ce mécanisme permet d'implémenter une `queue` simple.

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

En tirant ainsi parti de `sync.Cond`, au lieu d'entraîner une forte consommation de CPU par un `spin-lock`, il est possible d'attendre efficacement et de reprendre l'exécution dès que la condition est satisfaite.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

Le package `semaphore` fournit des sémaphores. Il peut être instancié via `golang.org/x/sync/semaphore.Semaphore` et propose les méthodes `Acquire`, `Release` et `TryAcquire`.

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

Le code ci-dessus crée un semaphore à l'aide de `semaphore`, puis illustre comment acquérir ce semaphore grâce à la méthode `Acquire` et comment le libérer avec la méthode `Release`. Cet exemple présente ainsi la manière d'acquérir et de libérer un semaphore avec le package `semaphore`.

## Conclusion

Ces notions fondamentales devraient suffire. Nous espérons que, sur la base du contenu de cet article, vous comprendrez comment gérer la concurrency à l'aide de goroutines et pourrez les mettre en pratique concrètement. Nous souhaitons que cet article vous ait été utile. Merci.
