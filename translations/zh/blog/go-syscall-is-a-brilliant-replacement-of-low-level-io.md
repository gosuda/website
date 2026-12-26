---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: 使用 syscall.Syscall 与 unsafe.Pointer 在纯 Go 中直接发起 Linux System Call
description: 在不使用 cgo 的前提下，借助 ABI 对齐的 struct、unsafe.Pointer 以及标准 syscall 包，直接从纯 Go 调用诸如 SYS_SYSINFO 等 Linux kernel system call。
language: zh
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## 摘要

本文将探讨如何在 Go 中直接发起 system call。
鉴于 Go 具备严格的 compiler error 机制以及严谨的 GC，使用纯 Go 替代底层调用是更为理想的选择。
值得庆幸的是，绝大多数 C function call 均已以良好且现代的方式在 Go 中得以完整重新实现。
以下让我们对此展开考察。

## System Call

System call 是直接向操作系统发出的请求。
由于系统底层通常直接运行于硬件之上，往往以严谨而传统的风格编写，因此我们必须考虑到其调用必须传递严格且格式正确的请求。
故而，即便我们并不需要某些变量，无论其是否被实际使用，仍须填满相应的字节大小。
下面让我们通过一个可完整运行的示例加以验证。

## 完整示例

```go
package main
import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	Uptime    int64
	Loads     [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	Procs     uint16
	Pad       uint16
	_         [4]byte
	Totalhigh uint64
	Freehigh  uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	scale := float64(1 << 16)
	fmt.Printf("Uptime: %d seconds\n", info.Uptime)
	fmt.Printf("Load Average: %.2f %.2f %.2f\n",
		float64(info.Loads[0])/scale,
		float64(info.Loads[1])/scale,
		float64(info.Loads[2])/scale)
	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Processes: %d\n", info.Procs)
}
```

该示例涵盖了所有变量，并打印出当前系统信息的详尽内容。
我们可以将这段代码比作储物柜与钥匙。
`syscall.SYS_SYSINFO` 是一把用于开启位于 kernel 内部某个储物柜的钥匙。
因此，为储物柜选用正确的钥匙至关重要。
倘若在此调用中使用 `syscall.SYS_GETPID`，将会发生什么？
那是用于开启存放 Process ID 之储物柜的钥匙。
此举将企图从存放系统信息的空间中读取 PID。
其结果是，没有任何信息能够被正确读取；该调用必然以失败状态返回。

接下来，我们需要明确其中包含哪些条目，以及这些条目的排列顺序。
在储物柜的第一个槽位中存放着 Uptime，其大小为 2^64。
如果我们试图以 2^32 的大小读取该数据，bit sequence 将无法被完整读取。
除非编写底层技巧性代码，否则我们无法使用此类不完整的 binary 数据。

在读取 64 bits 的 binary 数据之后，我们最终来到了第二个槽位。
唯有在正确读取了此前 64-bit 大小的 integer 之后，方能准确读取该槽位的数据。

通过重复遵循上述严格且符合逻辑的流程来从系统中获取正确信息，我们便能够妥善处理所读取的数据。

## 如何跳过“变量名”

尽管我们无法“跳过”变量本身，但区分实际使用的变量与被舍弃的变量仍具有重要意义。
倘若程序的用途已然十分明确，使用匿名变量作为占位符，要优于为每一个即便永不使用的值逐一命名。
让我们通过“Free Memory Checker”这一示例加以说明。

## 示例 - Free Memory Checker

在检查 Free Memory/Swaps 时，我们并不需要指示其他资源的信息。
为获得更佳的可读性，可以定义匿名变量以占据特定的内存空间。

```go
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	_          int64
	_         [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	_         uint16  // 匿名且未使用的字段标记为 _
	_         uint16
	_         [4]byte
	_         uint64
	_         uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
}
```

如此一来，变量得以在无标签的情况下被读取。
尽管匿名值实际上仍被存储于 structure 之中，但代码中不再存在冗余的标签或可读标识。

## 结论

- 使用 Go 的 `syscall` 与 `unsafe` 依然较 C/CGo 更为安全
- 若正在编写易于扩展的大型项目：
  - 切勿使用匿名变量；应为每个成员赋予名称。
- 若正在编写用途有限的项目：
  - 可以使用匿名变量来占位那些实际未使用的空间。
- Go 的 `syscall` 是处理底层调用的强大且现代的工具

## 延伸阅读

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)