---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Managed Language 的 runtime 结构与 Go binary AMD64 assembly 分析
description: 比较 managed language 与 unmanaged language 的执行模型，并通过 go tool objdump 提取的 AMD64 assembly，分析 Go binary 的 stack check 与 runtime function 调用结构。
language: zh
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## 什么是 managed language？

与 unmanaged language（即基本上仅忠实执行程序员所编写逻辑的语言）不同，managed language 在 runtime 中执行 GC、runtime optimization、green thread 以及 concurrency 处理等机制，使用户无需进行具有风险的 low-level 管理。
此类语言的优势在于开发者可以专注于 business logic 并全身心投入开发；然而，另一方面，程序的实际运行行为可能与程序员的直觉有所差异，因此有时需要进行精细的 runtime tuning。
首先，本文将考察在诸多 managed language 中最忠实于 minimalist 理念且 assembly 表现最为直白的 Go 语言。

### Go 语言的 binary 结构

| .text              | .data         | .gopclntab, .typelink 等 |
| ------------------ | ------------- | ------------------------ |
| 待执行的 machine code | 待存储的数据 | 语言 runtime section     |

由于 Go 语言并非将用户输入按 1:1 的方式直接翻译为 machine code，.text section 中的逻辑与语言 runtime section 亦紧密关联。
此外，诸如 runtime.printnl() 等用户并未显式编写的 function 也会被添加至 .text section 的 assembly 中。
通过这种自动化的代码插入机制，Go 语言帮助开发者摆脱了繁琐的手动管理。

### 在 Go 中仅查看 main function 部分

首先，编写一个简单的示例源码 main.go，并从 main 开始在 **AMD64 机器上** 进行观察。

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

随后按如下方式进行 build。

```bash
go build main.go

```

Go 为便于进行 low-level debugging 而提供了 go tool。
为使用 go tool 仅查看 main package 中 main function 对应的 assembly，需输入以下指令。

```bash
go tool objdump -s "main\.main" ./main

```

### Assembly

```go
TEXT main.main(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:7             0x468f60                493b6610                CMPQ SP, 0x10(R14)
  main.go:7             0x468f64                762f                    JBE 0x468f95
  main.go:7             0x468f66                55                      PUSHQ BP
  main.go:7             0x468f67                4889e5                  MOVQ SP, BP
  main.go:7             0x468f6a                4883ec10                SUBQ $0x10, SP
  main.go:8             0x468f6e                90                      NOPL
  main.go:4             0x468f6f                e8cca3fcff              CALL runtime.printlock(SB)
  main.go:4             0x468f74                488d05da290100          LEAQ 0x129da(IP), AX
  main.go:4             0x468f7b                bb0b000000              MOVL $0xb, BX
  main.go:4             0x468f80                e83bacfcff              CALL runtime.printstring(SB)
  main.go:4             0x468f85                e8f6a5fcff              CALL runtime.printnl(SB)
  main.go:4             0x468f8a                e811a4fcff              CALL runtime.printunlock(SB)
  main.go:9             0x468f8f                4883c410                ADDQ $0x10, SP
  main.go:9             0x468f93                5d                      POPQ BP
  main.go:9             0x468f94                c3                      RET
  main.go:7             0x468f95                e8e6afffff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:7             0x468f9a                ebc4                    JMP main.main(SB)

```

- 使用 CMPQ 将当前 goroutine 的 stack pointer(SP) 与 goroutine control block register(R14) 内部的 stack guard 值进行比较，以判断当前 goroutine stack frame 空间是否充足；若空间不足，则跳转(JBE)至用于 stack 扩展的 entrypoint 地址 0x468f95。
- 为保存先前的 base pointer，通过 PUSHQ BP 将其压入 stack。
- 将当前 stack pointer(SP) 复制至 base pointer(BP) register，以固定 function 开始时的 stack 基准点。
- 随后分配 16 字节的 local variable stack 空间 (SUBQ $0x10, SP)，并利用 NOPL 填充空指令以执行 CPU cache alignment。
- 在 Go runtime 中，为实现内部字符串标准输出的 synchronization，调用 runtime.printlock(SB) 以加 lock。
- 利用 LEAQ 指令，将作为常量分配的字符串("Hello World") 的起始地址存入通用 register 中依据 Go ABI 规范用作第一个 parameter 的 AX。
- 随后将表示字符串长度的值存入第二个 parameter register BX 中。(MOVL $0xb, BX，即十进制的 11)
- 调用 runtime.printstring(SB)，基于传入的 AX(数据地址) 与 BX(长度) 信息输出至 console。
- 为处理换行，调用 runtime.printnl(SB)。
- 输出完成后，通过 runtime.printunlock(SB) 释放 lock。
- 通过 ADDQ $0x10, SP 回收此前分配的 16 字节 stack memory。
- 通过 POPQ BP 恢复原有的 base pointer。
- 通过 RET 将控制权返回至调用该 function 的位置。
- 若在最初的 stack check 中空间不足，则调用位于 0x468f95 地址的 runtime.morestack_noctxt.abi0(SB)，遵循 managed language 的特性动态扩展 stack runtime。
- stack 扩展完成后，重新跳转(JMP)返回至 main.main(SB) 的入口点。
  如上所示，business logic 的 assembly 相当清晰，仅在其上附加了轻量的 runtime 管理逻辑。

### 无 optimization 的情形

上述形式是 Go compiler 对相互独立的两个 function 自动进行 inlining 并优化的结果。然而，出于学习目的，在此情形下本文将禁止对 sayHello 进行 inlining。
为此，使用以下 flag 编译源码。

```bash
go build -gcflags="-l" main.go

```

在 shell 中查看输出结果时，可发现重复的 assembly。

```bash
yjlee@elegant:~/compare-assembly/go$ go build -gcflags="-l" main.go

go tool objdump -s "main\.sayHello" ./main
TEXT main.sayHello(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:3             0x468f60                493b6610               CMPQ SP, 0x10(R14)
  main.go:3             0x468f64                7636                   JBE 0x468f9c
  main.go:3             0x468f66                55                     PUSHQ BP
  main.go:3             0x468f67                4889e5                 MOVQ SP, BP
  main.go:3             0x468f6a                4883ec10               SUBQ $0x10, SP
  main.go:5             0x468f6e                4889442420             MOVQ AX, 0x20(SP)
  main.go:5             0x468f73                48895c2428             MOVQ BX, 0x28(SP)
  main.go:4             0x468f78                e8c3a3fcff             CALL runtime.printlock(SB)
  main.go:4             0x468f7d                488b442420             MOVQ 0x20(SP), AX
  main.go:4             0x468f82                488b5c2428             MOVQ 0x28(SP), BX
  main.go:4             0x468f87                e834acfcff             CALL runtime.printstring(SB)
  main.go:4             0x468f8c                e8efa5fcff             CALL runtime.printnl(SB)
  main.go:4             0x468f91                e80aa4fcff             CALL runtime.printunlock(SB)
  main.go:5             0x468f96                4883c410               ADDQ $0x10, SP
  main.go:5             0x468f9a                5d                     POPQ BP
  main.go:5             0x468f9b                c3                     RET
  main.go:3             0x468f9c                4889442408             MOVQ AX, 0x8(SP)
  main.go:3             0x468fa1                48895c2410             MOVQ BX, 0x10(SP)
  main.go:3             0x468fa6                e8d5afffff             CALL runtime.morestack_noctxt.abi0(SB)
  main.go:3             0x468fab                488b442408             MOVQ 0x8(SP), AX
  main.go:3             0x468fb0                488b5c2410             MOVQ 0x10(SP), BX
  main.go:3             0x468fb5                eba9                   JMP main.sayHello(SB)

```

禁用 inlining 后，为符合 function call convention 以保存 parameter(AX, BX)，编译器会插入将值重新加载至 stack pointer offset 0x20(SP) 等处的 MOVQ 操作。
由此可以确认，compiler 所优化的对象正是此类不必要的 memory move 操作以及调用 overhead。

### 后续预告

下一期将探讨 Go 语言中的 if 语句与 switch 语句。若日后时间充裕，亦计划对 Go runtime section 进行分析。
