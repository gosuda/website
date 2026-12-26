---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Principio de funcionamiento de Goroutine en Go: stack dinámico de 2KB y scheduler M:N GMP'
description: Se explica desde la diferencia entre Concurrency y Parallelism hasta el stack dinámico inicial de 2KB de Goroutine, el context switching en User-Level, GOMAXPROCS y el modelo de scheduling en runtime GMP (Goroutine-Machine-Processor).
language: es
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Cuando se solicita a los Gophers que expongan las ventajas de golang, suele aparecer con frecuencia literatura relacionada con la **Concurrency**. El fundamento de dicho contenido radica en la **goroutine**, la cual permite un procesamiento ligero y sencillo. A continuación, se presenta una breve exposición al respecto.

### **Concurrency vs Parallelism**

Antes de comprender la goroutine, conviene aclarar dos conceptos que suelen confundirse con frecuencia.

- Concurrency: La Concurrency consiste en gestionar múltiples tareas a la vez. No significa necesariamente que se ejecuten de manera simultánea en sentido estricto, sino que constituye un concepto estructural y lógico que divide varias tareas en unidades pequeñas y las ejecuta de forma alternada, de modo que para el usuario parezca que múltiples operaciones se procesan simultáneamente. La Concurrency es posible incluso en un único core.
- Parallelism: El Parallelism consiste en "procesar múltiples tareas simultáneamente en múltiples cores". Significa literalmente avanzar las tareas en paralelo, ejecutando operaciones distintas al mismo tiempo.

La goroutine facilita la implementación de la Concurrency mediante el runtime scheduler de Go y aprovecha de manera natural hasta el Parallelism a través de la configuración de `GOMAXPROCS`.

El Multi thread de Java, ampliamente utilizado, constituye un concepto representativo del Parallelism.

# ¿Por qué es ventajosa la goroutine?

### Ligera (lightweight)

Su coste de creación es sumamente bajo en comparación con otros lenguajes. Ante ello surge la interrogante de por qué golang consume tan pocos recursos, y la razón es que su ubicación de creación se gestiona dentro del propio runtime de Go. Al tratarse de un thread lógico ligero, es más pequeño que una unidad de OS thread, requiere un stack inicial de aproximadamente 2KB y se expande dinámicamente añadiendo espacio de stack según la implementación del usuario.

Al gestionarse por unidades de stack, tanto su creación como su eliminación pueden procesarse de forma sumamente rápida y económica, lo cual permite ejecutar millones de goroutines sin imponer una carga excesiva. Gracias a esto y al runtime scheduler, la Goroutine minimiza la intervención del kernel del OS.

### Alto rendimiento (performance)

En primer lugar, como se explicó anteriormente, dado que la Goroutine requiere escasa intervención del kernel del OS, al realizar el context switching en el nivel de usuario (User-Level) su coste resulta inferior al de un OS thread, lo que permite alternar las tareas con rapidez.

Además, emplea el modelo M:N para asignarse y gestionarse sobre OS threads. Al constituir un pool de OS threads, no se necesita una gran cantidad de ellos y es posible procesar las cargas con un número reducido. Por ejemplo, cuando se entra en un estado de espera como en una llamada al sistema (system call), el runtime de Go ejecuta otra goroutine en el OS thread, de manera que este no permanece inactivo y aprovecha la CPU con eficiencia para lograr un procesamiento ágil.

Por consiguiente, Golang alcanza un rendimiento superior al de otros lenguajes, especialmente en operaciones de I/O.

### Concisa (concise)

Otra ventaja considerable es que, cuando se requiere Concurrency, una función puede ejecutarse fácilmente con la sola palabra clave `go`.

En otros enfoques es necesario utilizar mecanismos complejos de Lock como `Mutex` o `Semaphore`, y el uso de Lock obliga inevitablemente a considerar estados de DeadLock, lo cual impone etapas complejas desde la fase de diseño previa al desarrollo.

Siguiendo la filosofía de "no comunicarse compartiendo memoria, sino compartir memoria comunicándose", la Goroutine recomienda la transferencia de datos mediante `Channel`, e incluso ofrece `SELECT`, que en combinación con Channel permite procesar primero aquel canal cuyos datos estén disponibles. Asimismo, mediante `sync.WaitGroup` resulta sencillo esperar hasta que varias goroutines finalicen por completo, facilitando la gestión del flujo de trabajo. Gracias a estas herramientas, se previenen los problemas de data race entre threads y se logra un procesamiento concurrente más seguro.

De igual modo, al utilizar `context`, es posible controlar a nivel de usuario (User-Level) el ciclo de vida, la cancelación, el timeout, el deadline y el alcance de la solicitud, garantizando así un grado determinado de estabilidad.

# Ejecución paralela de Goroutine (GOMAXPROCS)

Aunque se han expuesto las virtudes de la goroutine en materia de Concurrency, podría surgir la duda de si también admite Parallelism. Ello se debe a que, a diferencia del pasado, el número de cores en las CPU actuales supera las dos cifras, e incluso los ordenadores domésticos incorporan una cantidad considerable de cores.

No obstante, la Goroutine también lleva a cabo tareas en paralelo, y ello se gestiona mediante `GOMAXPROCS`.

Si no se configura `GOMAXPROCS`, su valor predeterminado varía según la versión.

1. Antes de 1.5: El valor predeterminado es 1; si se requiere más de 1, es obligatorio configurarlo mediante un método como `runtime.GOMAXPOCS(runtime.NumCPU())`.
2. 1.5 ~ 1.24: Se cambió al número total de cores lógicos disponibles. A partir de entonces, no es necesario que el desarrollador lo configure, salvo que requiera imponer restricciones específicas.
3. 1.25: Como corresponde a un lenguaje ampliamente adoptado en entornos de contenedores, verifica el cGroup en linux para comprobar el `límite de CPU` asignado al contenedor.

   Por consiguiente, si el número de cores lógicos es 10 y el límite de CPU es 5, `GOMAXPROCS` se establece en 5, que es el valor inferior.

La modificación de la versión 1.25 representa un cambio sumamente significativo, ya que incrementa la idoneidad del lenguaje en entornos de contenedores. Gracias a ello, se reducen la creación innecesaria de threads y el context switching, evitando así el throttling de la CPU.

```go
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"time"
)

func exe(name int, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("Goroutine %d: 시작\n", name)
	time.Sleep(10 * time.Millisecond) // Retraso para la simulación de la tarea
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Utilizar únicamente 2 núcleos de CPU
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("모든 goroutine이 끝날 때까지 대기합니다...")
	wg.Wait()
	fmt.Println("모든 작업이 완료되었습니다.")

}

```

# Scheduler de Goroutine (modelo M:N)

Al profundizar un poco más en el apartado anterior sobre la asignación y gestión en OS threads mediante el modelo M:N, se encuentra el modelo GMP de goroutine.

- G (Goroutine): La unidad de trabajo más pequeña que se ejecuta en Go.
- M (Machine): OS thread (la ubicación real donde se ejecuta el trabajo).
- P (Processor): Proceso lógico gestionado por el runtime de Go.

Adicionalmente, P dispone de una Local Run Queue y cumple la función de scheduler al asignar las G correspondientes a M. De forma sencilla, la goroutine funciona así:

El proceso operativo de GMP es el siguiente:

1. Cuando se crea una G (Goroutine), se asigna a la Local Run Queue de P (Processor).
2. P (Processor) asigna a M (Machine) la G (Goroutine) que se encuentra en la Local Run Queue.
3. M (Machine) devuelve el estado de G (Goroutine): block, complete o preempted.
4. Work-Stealing: Si la Local Run Queue de P queda vacía, dicho P verifica la cola global (global queue). Si tampoco allí hay ninguna G (Goroutine), toma tareas de otro P (Processor) local para garantizar que todas las M continúen operando sin permanecer inactivas.
5. Manejo de llamadas al sistema (Blocking): Si se produce un estado de Block durante la ejecución de una G (Goroutine), la M (Machine) entra en estado de espera; en ese momento, P (Processor) se desvincula de la M (Machine) bloqueada y se asocia a otra M (Machine) para ejecutar la siguiente G (Goroutine). De este modo, no se desperdicia CPU durante los tiempos de espera en operaciones de I/O.
6. Si una G (Goroutine) permanece en ejecución durante un tiempo prolongado (preempted), se cede la oportunidad de ejecución a otra G (Goroutine).

En Golang, el GC (Garbage Collector) también se ejecuta sobre Goroutines, lo que permite liberar memoria en paralelo mientras se minimiza la detención de la ejecución de la aplicación (STW), aprovechando así con eficiencia los recursos del sistema.

Por último, esto constituye una de las mayores fortalezas del lenguaje Golang; dado que existen muchas otras, se espera que numerosos desarrolladores disfruten trabajando con Golang.

Gracias.
