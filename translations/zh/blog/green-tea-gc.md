---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: Go runtime 即将夺走的一杯绿茶闲暇：GreenTea GC
description: Go 全新的 GreenTea GC 基于 Memory Span 机制提升小对象的 GC 效率，从而改善性能。本文探讨现有 GC 的局限性及 GreenTea GC 的优势。
language: zh
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## 为何又引入全新的 GC

### 现有 GC 的局限何在

当前 Go 的 GC 可由以下特征加以描述。

- concurrent tri-color mark and sweep
  - 使用三种颜色（白色、灰色、黑色）追踪对象的状态。
    - 白色：尚未访问的对象
    - 灰色：已访问但其子对象尚未全部访问的对象
    - 黑色：所有子对象均已访问的对象
    - 遍历结束后，所有白色对象均会被回收。
  - 使用 Write Barrier 保护 GC 期间新创建的内存。
    - 启用与关闭 Write Barrier 所耗费的时间构成了所谓 Stop-The-World（以下简称 STW）的相当大一部分。
  - 该过程以并发方式执行。
- No Compaction
  - Go 的 GC 不执行 Compaction。
  - 因此可能出现内存碎片化现象。
    - 然而，对于不超过 32KB 的对象，Go 语言内存分配器（Allocator）通过利用 per-P cache 将碎片化降至最低。
- Non-Generational
  - Go 的 GC 不按代管理对象。
  - 所有对象均属于同一代。
- Escape Analysis
  - Go 通过 Escape Analysis 决定对象分配于 heap 还是 stack。
  - 概而言之，若使用 dangling pointer 或 interface，则该对象通常会被分配于 heap。

### 关键所在

Go 的 GC 从根对象出发遍历所有对象并执行三色标记。若以一句话概括该过程，可称之为 `拓扑排序图并发遍历算法`。然而，各个对象极有可能分布在彼此不同的内存区域。简而言之，

1. 假设存在两个彼此相距约 32MB 的内存区域。
2. 这两个内存区域中各分配了 5 个对象。
   1. 对象 A、B、C 位于区域 1；
   2. 对象 D、E 位于区域 2。
3. 对象的引用顺序为 `A -> D -> B -> E -> C`。
4. 当 GC 启动后，将依次访问 A、D、B、E 与 C。
5. 此时，由于 A 与 D 位于不同的内存区域，在访问 A 后继而访问 D 的过程中必须跨越内存区域进行移动。
6. 该过程涉及切换内存区域及填充新的 cache line 等操作，从而产生所谓内存跳转开销。应用程序所消耗的 CPU 时间中，可能有相当大一部分被分配给此类 GC 任务。
7. 此类开销在 GC 执行期间会持续产生。

### 由此引发的问题何在

此类 GC 行为在下列场景中表现尤为不利。

- 核心数量众多且内存容量庞大的场景
  - Go 的 GC 默认以并发方式执行。
  - 然而，若内存空间广阔且对象分布分散，多个核心便会在不同的内存空间中并发遍历对象。
  - 在此过程中，若 CPU 与内存之间的总线带宽不足，内存带宽可能成为性能瓶颈。
  - 此外，由于物理距离的存在，每一次遍历操作均会带来相对显著的延迟。
- 微小对象数量庞大的场景
  - 若在 Go 中维护深度较大或子节点众多的树或图结构，GC 必须遍历所有此类对象。
  - 在此过程中，若对象分散于不同的内存区域，便会因前述第一项原因而产生延迟。
  - 同时，当微小对象数量庞大时，由于 GC 必须逐一遍历所有对象，在 GC 执行期间 CPU 核心将把相当高比例的计算资源投入 GC 工作。

为解决上述问题，Golang 团队发布了 GreenTea GC。

## 已无余暇再饮一杯绿茶

### 是何物夺走了绿茶的闲暇

在现有 GC 中，最有望迅速见效的改进切入点似乎在于内存局部性。即令对象在内存中彼此相邻，从而最大限度减少内存跳转。然而，无法强制约束程序员编写代码的模式，且根据具体工作负载的不同，对象分配行为亦难以预测。

或许正因如此，Golang 团队所选择的方法是 **Memory Span**。

### 何谓 Memory Span

Memory Span 是指预先申请一块相对较大的内存区域，并用于分配小对象的空间。而命名为 GreenTea GC 的全新 GC 则以该 Memory Span 为单位执行垃圾回收。其具体运作机制与现有的 Tri-Color Mark and Sweep 基本一致。

### GreenTea GC 的运作机制

首先，GreenTea GC 会分配一个 Memory Span。如前所述，其大小相对可观，为 8KiB。在此空间内部，最多可分配大小为 512 bytes 的对象。这恰好接近前文所举树或图节点的尺寸，亦是一般逃逸至 heap 的结构体难以超越的大小范围。每当不超过 512 bytes 的对象逃逸至 heap 时，均会依次置入该 Memory Span；当该 Memory Span 填满后，则会分配新的 Memory Span。

随后在触发 GC 时，GreenTea GC 会将该 Memory Span 加入队列并按顺序加以检查。在此过程中，GreenTea GC 采用与现有 GMP 模型极为相似的调度机制，亦实现了诸如 work stealing 等特性。无论如何，从队列中取出 Memory Span 的 worker 会对其所获分配 Memory Span 内部的对象进行检查。该过程同样采用 Tri-Color Mark and Sweep。

### 此举有何优势

在此过程中，与现有 GC 相比，核心差异大体上仅有一项：单次执行 GC 的基本单位由**对象**转变为 **Memory Span**。由此，GC 获得了以下优势。

- 内存局部性：由于对象集中分布于 Memory Span 中，遍历对象时的内存跳转得以最小化。即能够最大限度地利用 CPU cache。
- GC 性能提升：通过以 Memory Span 为单位执行 GC，GC 在多核环境中的运行效率得以提高。
- 内存分配优化：由于 Memory Span 采用固定大小分配，分配小对象时的内存分配开销得以降低，发生碎片化的可能性亦随之减少。这提升了内存分配与释放的效率。

简而言之，此后我们便可以更为频繁且更为从容地分配不超过 512 bytes 的对象。

不过，该机制在以下场景中亦具有尤为突出的优势。

- 树/图结构：fan-out 较高且变更频率较低的场景
  - B+ tree、Trie、AST (Abstract Syntax Tree)
  - cache 友好型数据结构
- 批处理：涉及大量小对象分配的工作负载
  - 通过 JSON 解析生成的大量小对象
  - 数据库结果集中的 DAO 对象

在上述场景中，GreenTea GC 能够展现出优于现有 GC 的性能。然而，该优势并非适用于所有情形；尤其当对象分散于不同的内存区域时，依然难以预期显著的性能提升。

## 结语

Golang 团队似乎计划在长期内持续改进 GC。此次推出的 GreenTea GC 可视为针对局部领域的小幅改良，并非旨在取代现有 GC。然而，GreenTea GC 是一个颇具启发性的案例，使我们得以窥见 Golang 团队所面临或预见的问题。尽管该问题出乎意料地复杂，但其尝试通过引入相对简单的概念加以解决的思路令人印象深刻。就个人而言，我认为这是一个相当有趣的案例。

GreenTea GC 是自 Go 1.25 起引入的实验性功能，可通过设置 `GOEXPERIMENT=greenteagc` 环境变量加以启用。鉴于该功能仍处于实验阶段，在投入生产环境之前，必须进行充分的测试。

## 参考资料

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
