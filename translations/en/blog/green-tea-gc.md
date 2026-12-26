---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: 'The Respite of a Cup of Green Tea Reclaimed by the Go Runtime: GreenTea GC'
description: Go's new GreenTea GC improves performance by enhancing garbage collection efficiency for small objects based on memory spans. This article examines the limitations of the existing GC and the advantages of GreenTea GC.
language: en
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Why Is Another New GC Being Introduced

### Limitations of the Existing GC

The current Go GC can be described by the following characteristics.

- concurrent tri-color mark and sweep
  - It tracks the state of objects using three colors (white, gray, and black).
    - White: objects that have not yet been visited
    - Gray: objects that have been visited, but whose child objects have not all been visited
    - Black: objects whose child objects have all been visited
    - Once traversal completes, all white objects are collected.
  - It employs a Write Barrier to protect newly created memory during GC.
    - The duration required to enable and disable the Write Barrier accounts for a substantial portion of what is commonly referred to as Stop-The-World (hereafter STW).
  - It performs this process concurrently.
- No Compaction
  - Go's GC does not perform compaction.
  - Memory fragmentation may occur.
    - However, for objects of 32kb or smaller, fragmentation is minimized by utilizing the per-P cache of the Go language's memory allocator (Allocator).
- Non-Generational
  - Go's GC does not manage objects by generation.
  - All objects belong to the same generation.
- Escape Analysis
  - Go determines whether an object is allocated on the heap or the stack through Escape Analysis.
  - Broadly speaking, an object may be considered allocated on the heap if dangling pointers or interfaces are utilized.

### The Crucial Aspect

Go's GC traverses all objects from the roots and performs tri-color marking. Summarized in a single line, this process can be described as a `concurrent topologically sorted graph traversal algorithm`. However, each object is highly likely to reside in a distinct memory region. To illustrate this starkly,

1. Suppose there are two memory regions located approximately 32MB apart from each other.
2. Suppose five objects are allocated across these two memory regions:
   1. Objects A, B, and C reside in region 1.
   2. Objects D and E reside in region 2.
3. The reference order among the objects is `A -> D -> B -> E -> C`.
4. When GC commences, it visits A, then D, then B, then E, and finally C.
5. At this point, because A and D reside in different memory regions, the GC must transition between memory regions when moving from A to D.
6. During this process, so-called memory jump overhead occurs, involving shifting memory regions and populating new cache lines. A considerable proportion of the CPU time consumed by the application may be allocated to such GC operations.
7. This overhead persists throughout the entire execution of the GC.

### What, Then, Is the Problem?

This GC behavior proves particularly detrimental in the following scenarios.

- When the core count is high and memory capacity is large
  - Go's GC executes concurrently by default.
  - However, when the memory address space is expansive and objects are dispersed, multiple cores concurrently traverse objects across disparate memory regions.
  - During this process, if the bus between the CPU and memory is insufficient in capacity, memory bandwidth can become a bottleneck.
  - Furthermore, because physical distance exists between regions, each individual traversal incurs a relatively substantial delay.
- When numerous small objects exist
  - If an application operates a tree or graph with substantial depth or a large number of children in Go, the GC must traverse all of these objects.
  - During this process, if the objects are dispersed across different memory regions, latency arises due to the first factor mentioned above.
  - Moreover, when numerous small objects are present, because the GC must traverse every one of them, CPU cores end up dedicating a considerable portion of their capacity to GC execution.

To address these issues, the Golang team announced GreenTea GC.

## You No Longer Have the Leisure to Drink Green Tea

### What Reclaims That Cup of Green Tea

The area where the most immediate solution to the existing GC could be applied appears to be memory locality. That is, placing objects in close proximity to one another minimizes memory jumps. However, the coding patterns of programmers cannot be enforced, and object allocation remains unpredictable depending on the workflow.

Perhaps for this reason, the approach selected by the Golang team is the **Memory Span**.

### What Is a Memory Span?

A memory span is a relatively large allocated region of memory designated for the allocation of small objects. The new GC, named GreenTea GC, performs garbage collection over these memory spans. Its detailed operational mechanics remain largely identical to the existing Tri-Color Mark and Sweep.

### Operation of GreenTea GC

First, GreenTea GC allocates a memory span. As noted earlier, its size is a moderately large 8KiB. Within this span, objects of up to 512 bytes can be allocated. This size corresponds closely to the node size of the trees or graphs cited earlier, or to the size of typical structures that escape to the heap, which rarely exceed this threshold. Whenever an object of 512 bytes or smaller escapes to the heap, it is placed into this memory span, and once the memory span becomes full, a new memory span is allocated.

Subsequently, when GC occurs, GreenTea GC places these memory spans into a queue and inspects them sequentially. During this process, GreenTea GC employs scheduling very similar to the existing GMP model. Mechanisms such as work stealing are also implemented. In any event, a worker that retrieves a memory span from the queue inspects the objects contained within the memory span assigned to it. During this process, Tri-Color Mark and Sweep is applied in the same manner.

### What Advantages Does This Provide?

Broadly speaking, there is a single primary difference from the existing GC in this process. The unit on which GC is performed at a time has shifted from the **object** to the **memory span**. As a result, the GC gains the following advantages.

- Memory locality: Because objects are clustered within memory spans, memory jumps are minimized during object traversal. Consequently, the CPU cache can be utilized to its fullest extent.
- Improved GC performance: By executing GC on a per-memory-span basis, the GC operates more efficiently in multi-core environments.
- Memory allocation optimization: Because memory spans are allocated in fixed sizes, the allocation overhead for small objects is reduced, and the likelihood of fragmentation decreases. This enhances the efficiency of memory deallocation.

In brief, from this point forward, developers may allocate objects of 512 bytes or smaller more frequently and with greater ease of mind.

Nevertheless, there are specific regimes where this approach is particularly advantageous.

- Tree and graph structures: cases with high fan-out and infrequent mutation
  - B+ trees, Tries, AST (Abstract Syntax Tree)
  - Cache-friendly data structures
- Batch processing: workflows involving mass allocation of small data items
  - Numerous small objects generated through JSON parsing
  - DAO objects from database result sets

In such cases, GreenTea GC can deliver superior performance compared to the existing GC. However, this does not apply universally, and dramatic performance improvements remain difficult to expect, particularly when objects are dispersed across distinct memory regions.

## Conclusion

The Golang team appears intent on continuing to improve the GC over the long term. The present GreenTea GC may be regarded as a minor refinement within a narrow scope, and it does not replace the existing GC. Nevertheless, GreenTea GC stands as an intriguing case study that offers a glimpse into the challenges the Golang team faces or anticipates. Although the underlying problem is unexpectedly complex, the attempt to resolve it through the introduction of a relatively straightforward concept is noteworthy. Personally, this represents a compelling case study.

GreenTea GC is an experimental feature introduced starting in Go 1.25. It can be enabled by setting the `GOEXPERIMENT=greenteagc` environment variable. Because this feature remains experimental, thorough testing is required prior to deployment in production environments.

## References

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
