---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Go Goroutine 的运行原理：2KB 可变栈与 M:N GMP 调度器'
description: 从 Concurrency 与 Parallelism 的差异出发，阐述 Goroutine 的 2KB 初始可变栈、User-Level 上下文切换、GOMAXPROCS 以及 GMP(Goroutine-Machine-Processor) runtime 调度模型。
language: zh
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

每当请 Gopher 阐述 golang 的优势时，有关 **Concurrency** 的论述便会频繁出现。其核心基础在于能够实现轻量级且简洁处理的 **goroutine**。本文谨对此作一简要阐述。

### **Concurrency vs Parallelism**

在理解 Goroutine 之前，首先探讨两个经常被混淆的概念。

- Concurrency：Concurrency 涉及同时处理多项任务。它并不一定意味着在物理上同时执行，而是一种结构性、逻辑性的概念，通过将多个任务拆分为细小单元并交替执行，从而在用户视角下呈现出多项任务同时被处理的表象。在单核处理器上亦可实现 Concurrency。
- Parallelism：Parallelism 是指“在多个核心上同时处理多项任务”。其字面含义即并行地推进工作，同时执行不同的任务。

Goroutine 通过 Go runtime 调度器使 Concurrency 的实现变得极为简便，并借助 `GOMAXPROCS` 配置自然地利用 Parallelism。

通常具有较高使用率的 Java Multi thread 是 Parallelism 的典型代表。

# 为何 Goroutine 如此出色？

### lightweight

相较于其他语言，其创建开销极低。由此会产生为何 golang 资源占用如此之少的疑问，其原因在于其创建位置由 Go runtime 内部进行管理。因为它是上述的轻量级逻辑线程，小于 OS 线程单元，初始栈大小仅需约 2KB，并可根据用户的实现动态扩展栈空间。

由于以栈为单位进行管理，创建与销毁的过程极为迅速且低廉，即使运行数百万个 Goroutine 亦不会造成沉重负担。正因如此，得益于 runtime 调度器，Goroutine 能够将 OS 内核的介入降至最低。

### performance

首先，如前所述，Goroutine 较少涉及 OS 内核介入，因此在 User-Level 进行上下文切换时，其开销低于 OS 线程单元，从而能够实现更为迅速的任务切换。

此外，它采用 M:N 模型将其分配至 OS 线程中进行管理。通过构建 OS 线程池，无需大量线程即可用较少的线程完成处理。例如，当陷入系统调用等等待状态时，Go runtime 会在 OS 线程上执行其他 Goroutine，使 OS 线程持续运转并高效地利用 CPU，从而实现快速处理。

因此，Golang 尤其在 I/O 操作方面能够展现出优于其他语言的性能。

### concise

在需要 Concurrency 时，仅凭一个 `go` 关键字即可便捷地处理函数，这也是其一大优势。

若使用 `Mutex`、`Semaphore` 等复杂的 Lock，则不可避免地需要考虑 DeadLock 状态，从而在开发前的架构设计阶段便需要复杂的规划。

Goroutine 遵循“不要通过共享内存来通信，而应通过通信来共享内存”的理念，倡导通过 `Channel` 传递数据，并且 `SELECT` 结合 Channel 能够优先处理数据已就绪的 Channel。此外，利用 `sync.WaitGroup` 可以简便地等待多个 Goroutine 全部执行完毕，从而易于管理工作流。得益于这些工具，能够防止线程间的数据竞争问题，实现更为安全的 Concurrency 处理。

同时，利用 context 可以在 User-Level 控制生命周期、取消操作、超时、截止时间及请求范围，从而确保一定程度的稳定性。

# Goroutine 的并行任务 (GOMAXPROCS)

前文阐述了 Goroutine 在 Concurrency 方面的优势，读者或许会产生疑问：它是否不支持 Parallelism？毕竟现代 CPU 的核心数量与过去不同，普遍已达两位数以上，即便是家用 PC 亦配备了相当数量的核心。

然而，Goroutine 同样支持并行任务，这正是通过 `GOMAXPROCS` 实现的。

若未显式配置 `GOMAXPROCS`，其默认值将因版本而异。

1. 1.5 之前：默认值为 1；若需大于 1，则必须以 `runtime.GOMAXPOCS(runtime.NumCPU())` 等方式进行设置
2. 1.5 ~ 1.24：变更为所有可用的逻辑核心数。自此，除非存在严格的限制需求，否则开发者无需手动配置
3. 1.25：作为在容器环境中广受青睐的语言，它会检查 Linux 上的 cGroup，以确认容器所配置的 `CPU限制`。

   因此，若逻辑核心数为 10 个而 CPU 限制值为 5，则 `GOMAXPROCS` 会被设置为较低的数值 5。

1.25 的这项变更具有极为重大的意义，因为它进一步提升了该语言在容器环境中的适用性。借此，能够减少不必要的线程创建与上下文切换，从而有效防止 CPU throttling。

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
	time.Sleep(10 * time.Millisecond) // 用于模拟任务的延迟
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // 仅使用 2 个 CPU 核心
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

# Goroutine 的调度器 (M:N 模型)

若对前文提及的“采用 M:N 模型将其分配至 OS 线程中进行管理”作进一步细化，便会涉及 Goroutine 的 GMP 模型。

- G (Goroutine)：在 Go 中执行的最小任务单元
- M (Machine)：OS 线程（实际执行位置）
- P (Processor)：由 Go runtime 管理的逻辑处理器

此外，P 拥有 Local Run Queue，并扮演将已分配的 G 指派给 M 的调度器角色。简而言之，goroutine 的

GMP 运行流程如下所示

1. 当 G(Gorutine) 被创建时，会被分配至 P(Processor) 的 Local Run Queue 中
2. P(Processor) 将 Local Run Queue 中的 G(Goroutine) 分配给 M(Machine)。
3. M(Machine) 会返回 G(Goroutine) 的状态，包括 block、complete、preempted。
4. Work-Stealing：若 P 的 Local Run Queue 为空，该 P 会检查全局队列。若其中亦无 G(Goroutine)，则会从其他本地 P(Processsor) 处窃取任务，从而确保所有 M 均不会闲置。
5. 系统调用处理 (Blocking)：若 G(Goroutine) 在执行过程中发生 Block，M(Machine) 将进入等待状态，此时 P(Processor) 会与处于 Block 状态的 M(Machine) 分离，转而与其他 M(Machine) 绑定以执行下一个 G(Goroutine)。在此期间，即使在 I/O 操作的等待时间内亦不会造成 CPU 浪费。
6. 若某个 G(Goroutine) 长时间占用执行 (preempted)，则会将其执行机会让予其他 G(Goroutine)。

Golang 的 GC(Garbage Collector) 同样运行于 Goroutine 之上，能够在将应用程序执行中断 (STW) 降至最低的同时并行清理内存，从而高效地利用系统资源。

最后，这正是 Golang 的核心优势之一，除此之外尚有诸多特性，期待广大开发者能够充分领略 Go 语言的魅力。

谢谢。
