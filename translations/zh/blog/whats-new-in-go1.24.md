---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Go 1.24 发布概览：Swiss Table Maps、ML-KEM、os.Root 与 testing/synctest'
description: 'Go 1.24 技术概览：Swiss Table 内置 map、crypto/mlkem（FIPS 203）、TLS Encrypted Client Hello、runtime.AddCleanup、os.Root 以及 testing/synctest。'
language: zh
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 正逐步成为一个具有重要意义的版本，引入了一系列聚焦于性能、安全性与开发者体验的增强特性。这些变更旨在使 Go 在构建现代应用程序时更为强大且高效。

## 性能提升

在一组具有代表性的 benchmark 中，整体性能有所改善，CPU 开销降低了 2-3%。这些改进包括全新的内置 map 实现、更为高效的小对象内存分配机制，以及全新的 runtime 内部 mutex 实现。具体效果可能因应用程序而异。

## Post-Quantum Crypto

引入了 `crypto/mlkem` 包，实现了 ML-KEM-768 与 ML-KEM-1024。ML-KEM 是一种后量子密钥交换机制，此前称为 Kyber，并在 FIPS 203 中予以规范。这一新增特性使 Go 为未来的密码学安全做好了准备。

## TLS 增强

在 TLS 中新增了对 Encrypted Client Hello (ECH) 的支持。该特性可通过填充 `Config.EncryptedClientHelloKeys` 字段加以启用，从而提升 TLS 连接的隐私性与安全性。

## 全新 Swiss Table Map

为获得更优性能而增强的 map 实现。该新实现基于 Swiss Tables，可通过 `GOEXPERIMENT=noswissmap` 构建标志予以禁用。

## Sync Map 更新

提升了 `sync.Map` 中 map 修改操作的性能。在规模较大的 map 上，对互不相交键集合的修改发生竞争的可能性大幅降低，且不再需要任何预热时间即可实现低竞争的 map 读取。如遇到问题，可使用 `GOEXPERIMENT=nosynchashtriemap` 回退至旧实现。

## 增强的 JSON Marshaling

新增 `omitempty` tag 选项，以便在 JSON marshaling 过程中更智能地省略 struct 字段。在执行 marshaling 时，若带有 `omitempty` 选项的 struct 字段的值为零值，则该字段将被省略。如果该字段类型实现了 `IsZero() bool` 方法，则将调用该方法以判定其值是否为零值。

## Runtime 清理机制

引入 `AddCleanup` 函数以替代 `SetFinalizer`，从而实现更优的资源管理。与 `SetFinalizer` 不同，它不会在执行终结操作时复活其所附加的对象，且单个对象上可附加多个清理函数。新代码应优先使用 `AddCleanup` 而非 `SetFinalizer`。

## go.mod 中的 Tool 指令

通过在 `go.mod` 中使用 tool 指令，改进了可执行文件依赖的追踪机制。这使得此前将工具作为 blank import 添加到约定名为“tools.go”的文件中的变通做法不再必要。

## 目录受限访问

新增 `os.Root` 类型，用于受控的文件系统操作。`os.Root` 类型提供了在特定目录内执行文件系统操作的能力，从而防止对指定路径之外内容的访问。

## 测试改进

新增 `testing/synctest` 包，用于测试并发代码。`synctest.Run` 函数会在一个隔离的“bubble”中启动一组 goroutine，而 `synctest.Wait` 函数会等待当前 bubble 中的所有 goroutine 进入阻塞状态。该包目前处于实验阶段，必须在构建时通过设置 `GOEXPERIMENT=synctest` 加以启用。

## 构建缓存

`go run` 生成的可执行文件现已纳入缓存，以加快执行速度。此举以增大缓存体积为代价，提升了重复执行的速度。

## Cgo 性能

新增 `#cgo noescape` 与 `#cgo nocallback` 注解，以提升 Cgo 性能。`#cgo noescape cFunctionName` 告知编译器传递至该 C 函数的内存不会发生逃逸。`#cgo nocallback cFunctionName` 告知编译器该 C 函数不会回调任何 Go 函数。

## Weak Pointers

新增对 weak pointers 的支持，以便在不阻止内存回收的前提下安全地引用内存。weak pointers 是一种底层原语，旨在支持构建内存高效的数据结构，例如用于关联值的 weak map、规范化 map 以及各类缓存。

## Benchmark 改进

新增 `testing.B.Loop` 方法，以实现更快且更不易出错的 benchmark。对于每个 `-count`，benchmark 函数将恰好执行一次，因此昂贵的初始化与清理步骤仅执行一次。函数调用的参数与返回值会被保持存活状态，从而防止编译器将循环体完全优化掉。

Go 1.24 正逐步成为一个具有重要意义的版本，在语言及其生态系统的多个方面均提供了实质性改进。

![Go 1.24 概览](/assets/images/whats-new-in-go1.24/overview.webp)