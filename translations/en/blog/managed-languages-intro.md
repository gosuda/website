---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Runtime Structure of Managed Languages and Analysis of Go Binary AMD64 Assembly
description: Compares the execution models of managed and unmanaged languages, and analyzes the stack check and runtime function call structures of a Go binary through AMD64 assembly extracted with go tool objdump.
language: en
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## What Is a Managed Language?

Unlike unmanaged languages, which essentially execute the logic written by the programmer without substantial deviation, managed languages execute tasks such as GC, runtime optimization, green threads, and concurrency handling within the runtime, relieving the user from having to perform hazardous low-level management.
Such languages offer the advantage of allowing developers to focus entirely on business logic during development; however, because the actual program behavior may diverge from the programmer's intuition, sophisticated runtime tuning is occasionally required.
First, let us examine Go, which among managed languages adheres most faithfully to a minimalist philosophy and produces straightforward assembly.

### Binary Structure of Go

| .text              | .data         | .gopclntab, .typelink, etc. |
| ------------------ | ------------- | --------------------------- |
| Machine code to be executed | Data to be stored | Language runtime sections |

Because Go does not translate user input 1:1 into machine code, the logic in the .text section is closely coupled with the language runtime sections.
Furthermore, functions that the user did not explicitly write, such as runtime.printnl(), are added to the .text section assembly.
Through such automatic code insertion, Go helps free developers from manual management.

### Inspecting Only the main Function in Go

First, let us write a simple example source file, main.go, and examine it starting from main **on an AMD64 machine**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Then, build it as follows.

```bash
go build main.go

```

Go provides go tool to facilitate low-level debugging.
Enter the following command to view only the assembly corresponding to the main function in the main package using go tool.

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

- Using CMPQ, it compares the current stack pointer (SP) with the stack guard value inside the goroutine control block register (R14) to verify whether the current goroutine stack frame has sufficient space; if insufficient, it jumps (JBE) to address 0x468f95, the entrypoint for stack growth.
- It pushes BP onto the stack with PUSHQ BP to save the previous base pointer.
- It copies the current stack pointer (SP) into the base pointer (BP) register to fix the stack reference point at the start of the function.
- Next, it allocates 16 bytes of stack space for local variables (SUBQ $0x10, SP) and fills in a no-operation instruction with NOPL to perform CPU cache alignment.
- It calls runtime.printlock(SB) to acquire a lock for synchronizing internal string standard output in the Go runtime.
- Using the LEAQ instruction, it stores the starting address of the constant-allocated string ("Hello World") in AX, the general-purpose register used as the first argument under the Go ABI specification.
- Next, it stores the value representing the string length in the second argument register, BX (MOVL $0xb, BX, which is 11 in decimal).
- It calls runtime.printstring(SB) to output to the console based on the passed AX (data address) and BX (length) information.
- It calls runtime.printnl(SB) to handle the newline.
- Since output is complete, it releases the lock via runtime.printunlock(SB).
- It restores the 16 bytes of allocated stack memory with ADDQ $0x10, SP.
- It restores the previous base pointer with POPQ BP.
- It returns control to the caller location via RET.
- If the initial stack check found insufficient space, it calls runtime.morestack_noctxt.abi0(SB) at address 0x468f95 to dynamically grow the stack at runtime, characteristic of a managed language.
- Once stack growth is complete, it jumps (JMP) back to the entrypoint of main.main(SB).
  As shown above, the assembly for the business logic is quite clear, with only a thin layer of runtime management attached.

### Without Optimization

The form above is the result of the Go compiler automatically optimizing two separate functions by inlining them. However, for educational purposes, we will prevent sayHello from being inlined in this case.
To do so, compile the source with the following flag.

```bash
go build -gcflags="-l" main.go

```

Inspecting the output in the shell reveals duplicated assembly instructions.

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

When inlining is disabled, MOVQ operations are inserted to reload values at stack pointer offsets such as 0x20(SP) in order to preserve the arguments (AX, BX) in accordance with the function calling convention.
Thus, it is confirmed that what the compiler optimizes away is precisely this unnecessary memory movement overhead and function call overhead.

### Next Time

Next time, we will cover if statements and switch statements in Go. If time permits later, we also plan to analyze the Go runtime sections.