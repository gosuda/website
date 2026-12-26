---
id: 01933e13f963942e4c9bc8c3c89fbc2b
author: snowmerak
title: Paquete de inicio de concurrency en Go
description: Presenta diversas herramientas y técnicas para la gestión de concurrency en Go, como goroutines, channels y mutexes.
language: es
date: 2024-10-18T05:51:30.010680581Z
path: /blog/posts/go-concurrency-starter-pack-z221a3399
category: concurrency
---

## Descripción general

### Breve introducción

El lenguaje Go dispone de numerosas herramientas para la gestión de la concurrency. En este artículo se presentarán algunas de ellas junto con diversas técnicas útiles.

### ¿Qué es una goroutine?

Una goroutine es un nuevo modelo de concurrency admitido por el lenguaje Go. Por lo general, para ejecutar múltiples tareas de forma simultánea, un programa solicita OS threads al sistema operativo y ejecuta las tareas en paralelo según el número de núcleos disponibles. Asimismo, para gestionar la concurrency en unidades más pequeñas, se crean green threads en userland, de modo que múltiples green threads se alternen para ejecutar tareas dentro de un único OS thread. Sin embargo, en el caso de las goroutines, este tipo de green threads se ha diseñado para ser aún más ligero y eficiente. Estas goroutines consumen menos memoria que los threads y pueden crearse y conmutarse con mayor rapidez.

Para utilizar una goroutine, basta con emplear la palabra clave `go`. Esto permite ejecutar código síncrono como código asíncrono de manera intuitiva durante la redacción del programa.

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

Este código transforma en un flujo asíncrono un código síncrono que simplemente espera 1 segundo e imprime `Hello, World!`. Aunque el ejemplo actual es sencillo, cuando se convierte un código ligeramente más complejo de síncrono a asíncrono, la legibilidad, la visibilidad y la comprensión del código resultan superiores a las de enfoques tradicionales como async await o promise.

No obstante, en muchos casos se produce código deficiente con goroutines cuando no se comprende el flujo que invoca de forma asíncrona código síncrono ni el patrón `fork & join` (un flujo similar al de divide y vencerás). En este artículo se presentarán varios métodos y técnicas para abordar dichos escenarios.

## Gestión de la concurrency

### context

Puede resultar sorprendente que `context` aparezca como la primera técnica de gestión. Sin embargo, en el lenguaje Go, `context` trasciende la simple función de cancelación y desempeña un papel sobresaliente en la administración de todo el árbol de tareas. Para quienes no estén familiarizados con él, se ofrece a continuación una breve explicación de este paquete.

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

El código anterior utiliza `context` para imprimir `Context is done!` transcurrido 1 segundo. `context` permite verificar el estado de cancelación mediante el método `Done()`, y proporciona diversas modalidades de cancelación a través de métodos como `WithCancel`, `WithTimeout`, `WithDeadline` y `WithValue`.

Veamos un ejemplo sencillo. Suponga que se desea escribir código que emplee el patrón `aggregator` para obtener `user`, `post` y `comment`. Si todas las solicitudes deben completarse en un plazo de 2 segundos, puede implementarse de la siguiente manera.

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

El código anterior imprime `Timeout!` si no logra recuperar todos los datos en 2 segundos, y `All data is fetched!` si consigue obtenerlos todos. Al utilizar `context` de este modo, es posible gestionar fácilmente las cancelaciones y los timeouts incluso en código donde se ejecutan múltiples goroutines.

Las diversas funciones y métodos relacionados con context pueden consultarse en [godoc context](https://pkg.go.dev/context). Se recomienda familiarizarse con los conceptos básicos para poder utilizarlos con comodidad.

### channel

#### unbuffered channel

Un `channel` es una herramienta para la comunicación entre goroutines. Un `channel` se crea mediante `make(chan T)`, donde `T` representa el tipo de dato que transmitirá dicho `channel`. Los datos pueden enviarse y recibirse a través de un `channel` con el operador `<-`, y el `channel` puede cerrarse con `close`.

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

El código anterior utiliza un `channel` para imprimir 1 y 2. En este ejemplo solo se muestra el envío y la recepción básicos de valores en un `channel`. Sin embargo, un `channel` ofrece muchas más funcionalidades. En primer lugar, se examinarán los `buffered channel` y los `unbuffered channel`. Antes de comenzar, cabe señalar que el ejemplo anterior utiliza un `unbuffered channel`, en el cual la acción de enviar datos al canal y la de recibirlos deben ocurrir de forma simultánea. Si ambas acciones no se producen simultáneamente, puede ocurrir un deadlock.

#### buffered channel

¿Qué sucede si el código anterior no realiza una simple impresión, sino que ejecuta dos procesos con tareas pesadas? Si el segundo proceso lee y procesa los datos pero sufre un bloqueo prolongado, el primer proceso también quedará detenido durante ese tiempo. Para evitar esta situación, es posible utilizar un `buffered channel`.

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

El código anterior utiliza un `buffered channel` para imprimir 1 y 2. Mediante el uso de un `buffered channel`, ya no es necesario que el envío y la recepción de datos en el `channel` ocurran de manera simultánea. Al dotar al canal de un buffer, se dispone de un margen equivalente a su capacidad, lo que evita retrasos en las tareas ocasionados por procesos posteriores.

#### select

Cuando se trabaja con múltiples canales, la sintaxis `select` permite implementar fácilmente una estructura `fan-in`.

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

El código anterior crea tres canales que envían periódicamente los valores 1, 2 y 3, y utiliza `select` para recibir los valores de los canales e imprimirlos. Al emplear `select` de esta manera, es posible recibir datos de forma simultánea desde múltiples canales y procesarlos a medida que llegan.

#### for range

Un `channel` permite recibir datos fácilmente mediante `for range`. Cuando se aplica `for range` a un canal, el bucle se ejecuta cada vez que se agrega un dato al canal y finaliza cuando este se cierra.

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

El código anterior utiliza un `channel` para imprimir 1 y 2. En este caso, se emplea `for range` para recibir e imprimir cada dato añadido al canal, y el bucle concluye cuando el canal se cierra.

Como se ha mencionado anteriormente en varias ocasiones, esta sintaxis también puede emplearse como un mecanismo simple de sincronización.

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

El código anterior espera 1 segundo e imprime `Hello, World!`. En este ejemplo, se ha utilizado un `channel` para convertir código síncrono en código asíncrono. Al usar un `channel` de esta manera, resulta sencillo transformar código síncrono en asíncrono y establecer un punto de `join`.

#### etc

1. Si se envían o reciben datos en un nil channel, el programa quedará en un bucle infinito y puede producirse un deadlock.
2. Si se envían datos después de cerrar un canal, se produce un panic.
3. Aunque no se cierre explícitamente un canal, el GC lo cierra al recolectarlo.

### mutex

#### spinlock

Un `spinlock` es un método de sincronización que intenta repetidamente adquirir un lock dentro de un bucle. En el lenguaje Go es posible implementar un spinlock fácilmente utilizando punteros.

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

El código anterior implementa el paquete `spinlock`. En este código se emplea el paquete `sync/atomic` para implementar `SpinLock`. En el método `Lock` se utiliza `atomic.CompareAndSwapUintptr` para intentar adquirir el lock, y en el método `Unlock` se utiliza `atomic.StoreUintptr` para liberarlo. Dado que este método intenta obtener el lock de manera ininterrumpida, consume CPU continuamente hasta conseguirlo, pudiendo entrar en un bucle infinito. Por consiguiente, es recomendable emplear `spinlock` únicamente para sincronizaciones sencillas o durante intervalos breves.

#### sync.Mutex

Un `mutex` es una herramienta para la sincronización entre goroutines. El `mutex` proporcionado por el paquete `sync` ofrece métodos como `Lock`, `Unlock`, `RLock` y `RUnlock`. Se puede crear un `mutex` mediante `sync.Mutex`, y también es posible utilizar un lock de lectura y escritura con `sync.RWMutex`.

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

En el código anterior, dos goroutines acceden casi simultáneamente a la misma variable `count`. Si se utiliza un `mutex` para convertir el acceso a la variable `count` en una critical section, se impide el acceso concurrente a dicha variable. De este modo, el código imprimirá sistemáticamente `2` sin importar cuántas veces se ejecute.

#### sync.RWMutex

`sync.RWMutex` es un `mutex` que permite diferenciar entre un lock de lectura y un lock de escritura. Los métodos `RLock` y `RUnlock` se utilizan para adquirir y liberar el lock de lectura.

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

El código anterior implementa `ConcurrentMap` utilizando `sync.RWMutex`. En este ejemplo, se aplica un lock de lectura en el método `Get` y un lock de escritura en el método `Set` para acceder y modificar de forma segura el mapa `data`. La utilidad del lock de lectura radica en que, cuando predominan las operaciones simples de lectura, permite que múltiples goroutines lean simultáneamente sin necesidad de imponer un lock de escritura. De este modo, en los casos en que no se modifica el estado y no se requiere un lock de escritura, es posible mejorar el rendimiento aplicando únicamente el lock de lectura.

#### fakelock

`fakelock` es una técnica sencilla para implementar `sync.Locker`. Esta estructura ofrece los mismos métodos que `sync.Mutex`, pero no ejecuta ninguna operación real.

```go
package fakelock

type FakeLock struct{}

func (f *FakeLock) Lock() {}

func (f *FakeLock) Unlock() {}
```

El código anterior implementa el paquete `fakelock`. Este paquete implementa `sync.Locker` y proporciona los métodos `Lock` y `Unlock`, aunque en la práctica no realizan ninguna acción. Los motivos por los cuales este tipo de código resulta necesario se expondrán en otra ocasión.

### waitgroup

#### sync.WaitGroup

`sync.WaitGroup` es una herramienta que permite esperar hasta que concluya el trabajo de todas las goroutines. Proporciona los métodos `Add`, `Done` y `Wait`: `Add` incrementa el contador de goroutines, `Done` notifica que una goroutine ha finalizado su tarea y `Wait` bloquea la ejecución hasta que todas las goroutines hayan terminado.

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

El código anterior utiliza `sync.WaitGroup` para que 100 goroutines sumen valores de manera simultánea a la variable `c`. En este código se emplea `sync.WaitGroup` para esperar a que finalicen todas las goroutines y, posteriormente, imprimir el valor acumulado en `c`. Cuando se aplica `fork & join` a unas pocas tareas, puede bastar con utilizar únicamente canales; sin embargo, cuando se gestiona una gran cantidad de tareas con `fork & join`, el uso de `sync.WaitGroup` constituye una alternativa adecuada.

#### with slice

Cuando se combina con un slice, `waitgroup` puede convertirse en una excelente herramienta para gestionar tareas concurrentes sin necesidad de locks.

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

El código anterior utiliza únicamente `waitgroup` para que cada goroutine genere de forma concurrente uno de los 10 enteros aleatorios y lo almacene en el índice asignado. En este ejemplo se espera mediante `waitgroup` a que todas las goroutines terminen y luego se imprime `Done`. Al utilizar `waitgroup` de esta manera, múltiples goroutines pueden ejecutar tareas en paralelo, almacenar sus resultados sin locks hasta que todas concluyan y, una vez finalizadas, realizar el posprocesamiento en bloque.

#### golang.org/x/sync/errgroup.ErrGroup

`errgroup` es un paquete que extiende `sync.WaitGroup`. A diferencia de `sync.WaitGroup`, si se produce un error en cualquiera de las goroutines, `errgroup` cancela todas las demás y devuelve el error correspondiente.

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

El código anterior utiliza `errgroup` para crear 10 goroutines y provocar un error en la quinta goroutine. Se ha generado deliberadamente un error en la quinta goroutine con el fin de ilustrar el comportamiento ante fallos. En el uso práctico, basta con emplear `errgroup` para crear las goroutines y gestionar el posprocesamiento adecuado en caso de que alguna de ellas devuelva un error.

### once

Es una herramienta para ejecutar código que debe ejecutarse una sola vez. Permite ejecutar dicho código mediante los siguientes constructores.

```go
func OnceFunc(f func()) func()
func OnceValue[T any](f func() T) func() T
func OnceValues[T1, T2 any](f func() (T1, T2)) func() (T1, T2)
```

#### OnceFunc

`OnceFunc` simplemente garantiza que la función indicada se ejecute una única vez en todo el programa.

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

El código anterior utiliza `sync.OnceFunc` para imprimir `Hello, World!`. En este ejemplo se crea la función `once` mediante `sync.OnceFunc` y, aunque `once` se invoque múltiples veces, `Hello, World!` se imprime una sola vez.

#### OnceValue

`OnceValue` no solo garantiza que la función se ejecute una única vez en todo el programa, sino que además almacena el valor de retorno y devuelve ese valor guardado en las llamadas posteriores.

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

El código anterior utiliza `sync.OnceValue` para incrementar la variable `c` en 1. En este ejemplo se crea la función `once` con `sync.OnceValue` y, pese a invocarla varias veces, devuelve 1, puesto que la variable `c` solo se incrementa una vez.

#### OnceValues

`OnceValues` funciona de la misma manera que `OnceValue`, con la diferencia de que puede devolver múltiples valores.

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

El código anterior utiliza `sync.OnceValues` para incrementar la variable `c` en 1. En este ejemplo se crea la función `once` mediante `sync.OnceValues` y, aunque se invoque varias veces, devuelve 1 porque la variable `c` se incrementa una sola vez.

### atomic

El paquete `atomic` proporciona operaciones atómicas. Aunque ofrece métodos como `Add`, `CompareAndSwap`, `Load`, `Store` y `Swap`, en versiones recientes se recomienda el uso de tipos como `Int64`, `Uint64` y `Pointer`.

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

Este es el ejemplo utilizado anteriormente. El código emplea el tipo `atomic.Int64` para incrementar atómicamente la variable `c`. Con los métodos `Add` y `Load` es posible incrementar y leer la variable de forma atómica. Además, se puede almacenar un valor con `Store`, intercambiarlo con `Swap`, y compararlo para reemplazarlo si coincide mediante `CompareAndSwap`.

### cond

#### sync.Cond

El paquete `cond` proporciona variables de condición. Se puede crear mediante `sync.Cond` y ofrece los métodos `Wait`, `Signal` y `Broadcast`.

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

El código anterior utiliza `sync.Cond` para esperar hasta que la variable `ready` sea `true`. En este ejemplo, tras esperar mediante `sync.Cond` a que `ready` pase a `true`, se imprime `Ready!`. Al emplear `sync.Cond` de esta forma, es posible hacer que varias goroutines esperen simultáneamente hasta que se cumpla una condición determinada.

Aprovechando esto, puede implementarse una `queue` sencilla.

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

Al utilizar `sync.Cond` de este modo, en lugar de consumir una gran cantidad de CPU mediante un `spin-lock`, es posible esperar de manera eficiente y reanudar la ejecución cuando se satisface la condición.

### semaphore

#### golang.org/x/sync/semaphore.Semaphore

El paquete `semaphore` proporciona semáforos. Se puede crear mediante `golang.org/x/sync/semaphore.Semaphore` y ofrece los métodos `Acquire`, `Release` y `TryAcquire`.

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

El código anterior utiliza `semaphore` para crear un semáforo, adquirirlo con el método `Acquire` y liberarlo con el método `Release`. En este ejemplo se ha mostrado cómo adquirir y liberar un semáforo mediante el paquete `semaphore`.

## Conclusión

Con lo expuesto se cubren los aspectos fundamentales. Se espera que, a partir del contenido de este artículo, comprenda cómo gestionar la concurrency mediante goroutines y pueda aplicarlo en la práctica. Se confía en que este artículo le haya resultado útil. Muchas gracias.
