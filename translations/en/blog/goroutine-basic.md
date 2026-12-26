---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'How Go Goroutines Work: 2KB Dynamic Stack and the M:N GMP Scheduler'
description: Explains the distinction between concurrency and parallelism, the 2KB initial dynamic stack of goroutines, user-level context switching, GOMAXPROCS, and the GMP (Goroutine-Machine-Processor) runtime scheduling model.
language: en
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

When Gophers are asked to state the advantages of Golang, articles concerning **concurrency** frequently appear. At the foundation of that discussion lies the **goroutine**, which enables lightweight and straightforward processing. Accordingly, I have composed a concise overview of this topic.

### **Concurrency vs Parallelism**

Before examining goroutines, I intend to clarify two concepts that are frequently conflated.

- Concurrency: Concurrency concerns the handling of numerous tasks at once. It does not necessarily imply simultaneous execution in actuality; rather, it is a structural and logical concept whereby multiple tasks are divided into small units and executed alternately so that, from the user's perspective, several tasks appear to be processed simultaneously. Concurrency is achievable even on a single core.
- Parallelism: Parallelism denotes “processing multiple tasks simultaneously across multiple cores.” It literally signifies advancing work in parallel, executing distinct tasks concurrently.

Goroutines facilitate the straightforward implementation of concurrency via the Go runtime scheduler, and naturally leverage parallelism through the `GOMAXPROCS` configuration.

Java's widely utilized multi-threading is a representative concept of parallelism.

# Why Are Goroutines Advantageous?

### Lightweight

The creation cost is exceptionally low compared to other languages. At this juncture, one may question why Golang consumes so little; this is because the locus of creation is managed internally within the Go runtime. It is due to their nature as the aforementioned lightweight logical threads, which are smaller than OS thread units, require an initial stack size of approximately 2KB, and dynamically resize by expanding the stack in accordance with the user's implementation.

Because they are managed at the stack level, creation and removal can be processed rapidly and inexpensively, making it feasible to operate millions of goroutines without undue burden. Consequently, owing to the runtime scheduler, goroutines can minimize OS kernel intervention.

### High Performance

First, as explained above, because goroutines entail minimal OS kernel intervention, when performing context switching at the user level, the cost is lower than at the OS thread level, enabling rapid task transitions.

Furthermore, they are managed by assigning them to OS threads using an M:N model. By constructing an OS thread pool, processing can be accomplished with few threads, without requiring a large number of them. For instance, if a goroutine enters a waiting state such as a system call, the Go runtime executes another goroutine on the OS thread, thereby allowing the OS thread to utilize the CPU efficiently without idling and to achieve rapid processing.

As a result, Golang is capable of delivering superior performance compared to other languages, particularly in I/O operations.

### Concise

Another significant advantage is that, when concurrency is required, a function can be handled effortlessly with a single `go` keyword.

Complex locks such as `Mutex` and `Semaphore` must be employed, and utilizing locks inevitably necessitates accounting for `DeadLock` states, thereby requiring intricate steps from the design phase prior to development.

In accordance with the philosophy, "Do not communicate by sharing memory; instead, share memory by communicating," goroutines advocate data transfer through `Channel`, and `SELECT` further supports integration with `Channel` so that whichever channel has data ready can be processed first. Moreover, utilizing `sync.WaitGroup` enables one to wait conveniently until all of multiple goroutines have terminated, thereby facilitating straightforward management of workflow. Thanks to these tools, data race issues among threads can be prevented, and concurrency can be handled more safely.

Additionally, by utilizing `context`, one can control lifecycle, cancellation, timeout, deadline, and request scope at the user level, thereby ensuring a certain degree of stability.

# Parallel Execution of Goroutines (GOMAXPROCS)

Although the advantages of goroutine concurrency have been discussed, one might wonder whether parallelism is also supported. This is because modern CPUs possess core counts exceeding double digits, unlike in the past, and even household PCs incorporate a considerable number of cores.

However, goroutines also perform parallel execution; this is accomplished through `GOMAXPROCS`.

When `GOMAXPROCS` is not explicitly configured, it is set differently depending on the version.

1. Prior to 1.5: The default value was 1; when more than 1 was required, explicit configuration such as `runtime.GOMAXPOCS(runtime.NumCPU())` was mandatory.
2. 1.5 ~ 1.24: It was changed to the number of all available logical cores. From this point onward, developers did not need to configure it unless significant restrictions were required.
3. 1.25: Befitting a language renowned in container environments, it inspects cGroup on Linux to verify the `CPU limit` configured for the container.

   Accordingly, if the number of logical cores is 10 and the CPU limit value is 5, `GOMAXPROCS` is set to the lower value of 5.

The modification in 1.25 represents a remarkably significant change. This is because the language's utility in container environments has increased. Consequently, it has become possible to reduce unnecessary thread creation and context switching, thereby preventing CPU throttling.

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
	time.Sleep(10 * time.Millisecond) // Delay to simulate work
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Use only 2 CPU cores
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

# The Goroutine Scheduler (M:N Model)

Expanding more specifically upon the earlier statement regarding managing goroutines by assigning them to OS threads via the M:N model, there exists the goroutine GMP model.

- G (Goroutine): The smallest unit of execution in Go
- M (Machine): OS thread (the actual locus of execution)
- P (Processor): A logical processor managed by the Go runtime

In addition, P possesses a Local Run Queue and serves as the scheduler that assigns an allocated G to an M. Briefly, goroutines

The operating procedure of GMP is as follows

1. When a G (Goroutine) is created, it is assigned to the Local Run Queue of a P (Processor).
2. The P (Processor) assigns a G (Goroutine) from its Local Run Queue to an M (Machine).
3. The M (Machine) returns the state of the G (Goroutine), namely block, complete, or preempted.
4. Work-Stealing: If the Local Run Queue of a P becomes empty, another P inspects the global queue. If no G (Goroutine) resides there either, it steals tasks from another local P (Processor) so that all Ms remain continuously active.
5. System Call Handling (Blocking): If a block occurs during the execution of a G (Goroutine), the M (Machine) enters a waiting state; at this moment, the P (Processor) detaches from the blocked M (Machine), binds to another M (Machine), and executes the next G (Goroutine). Thus, even during waiting periods amid I/O operations, there is no CPU waste.
6. If a single G (Goroutine) remains preempted for an extended period, an execution opportunity is yielded to another G (Goroutine).

In Golang, the GC (Garbage Collector) also executes on goroutines, enabling memory to be reclaimed in parallel while minimizing application suspension (STW), thereby utilizing system resources efficiently.

Finally, this constitutes one of Golang's formidable strengths, and as there are many others besides, I hope that numerous developers come to enjoy Golang.

Thank you.