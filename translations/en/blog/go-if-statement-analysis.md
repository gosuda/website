---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Analysis of AMD64 Assembly Code Generation and Branch Instructions for Go Conditional Statements (if)
description: Compares the process by which the Go compiler translates if-else conditional statements into AMD64 machine code branch instructions such as CMPQ, JGE, and JMP with the branch code generation results of a C compiler (-O2).
language: en
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## The If Statement in Go

First, the reason we selected Go is that, among modern languages, Go produces the most "elegant" assembly, and even when compared with classical languages, the efficiency of its constructs is sometimes overwhelmingly superior.

Now that we have understood how a simple Go program operates in the previous lecture, let us immediately compare Go and Assembly line by line.

### Source Code

First, this is true in Go as well, and modern compilers including GCC automatically optimize away branch statements that serve no meaningful purpose. Even C compilers such as GCC and Clang perform highly aggressive optimizations at the industry-standard -O2 level, so the era in which programmers could fully trust the compiler finally came to completion in the late 20th century.

Accordingly, for the example to have at least some meaning, we must provide a condition that is difficult for the compiler to predict and rewrite into another construct.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // If this were replaced with something predictable such that the branch can be removed, such as x = 10,
    // the compiler would optimize it and eliminate the branch.
    // Therefore, to observe this directly in assembly, C compilers are given flags such as -O0,
    // or external values unpredictable to the compiler are used from the outset;
    // however, since this section covers modern programming, we do not use the approach
    // of disabling Go's binary optimizations.
    if len(os.Args) < 2 {
        return
    }
    x, _ := strconv.Atoi(os.Args[1])

    if x < 10 {
        println("X is smaller than 10")
    } else {
        println("X is larger or same as 10")
    }
}
```

In this case, because the compiler cannot predict the input, the branch statement is translated into machine code as is.

### Assembly Language

```asm
TEXT main.main(SB) /home/yjlee/introduction-to-golang/learn-golang/if-and-switch/golang-if/main.go
  main.go:8             0x47a840                493b6610                CMPQ SP, 0x10(R14)
  main.go:8             0x47a844                7670                    JBE 0x47a8b6
  main.go:8             0x47a846                55                      PUSHQ BP
  main.go:8             0x47a847                4889e5                  MOVQ SP, BP
  main.go:8             0x47a84a                4883ec10                SUBQ $0x10, SP
  main.go:15            0x47a84e                48833d12fb0a0002        CMPQ os.Args+8(SB), $0x2
  main.go:15            0x47a856                7c58                    JL 0x47a8b0
  main.go:15            0x47a858                488b0d01fb0a00          MOVQ os.Args(SB), CX
  main.go:18            0x47a85f                488b4110                MOVQ 0x10(CX), AX
  main.go:18            0x47a863                488b5918                MOVQ 0x18(CX), BX
  main.go:18            0x47a867                e834e8ffff              CALL strconv.Atoi(SB)
  main.go:20            0x47a86c                4883f80a                CMPQ AX, $0xa
  main.go:20            0x47a870                7d1d                    JGE 0x47a88f
  main.go:21            0x47a872                e809befbff              CALL runtime.printlock(SB)
  main.go:21            0x47a877                488d0519f50100          LEAQ 0x1f519(IP), AX
  main.go:21            0x47a87e                bb15000000              MOVL $0x15, BX
  main.go:21            0x47a883                e878c6fbff              CALL runtime.printstring(SB)
  main.go:21            0x47a888                e853befbff              CALL runtime.printunlock(SB)
  main.go:21            0x47a88d                eb1b                    JMP 0x47a8aa
  main.go:23            0x47a88f                e8ecbdfbff              CALL runtime.printlock(SB)
  main.go:23            0x47a894                488d05c8040200          LEAQ 0x204c8(IP), AX
  main.go:23            0x47a89b                bb1a000000              MOVL $0x1a, BX
  main.go:23            0x47a8a0                e85bc6fbff              CALL runtime.printstring(SB)
  main.go:23            0x47a8a5                e836befbff              CALL runtime.printunlock(SB)
  main.go:25            0x47a8aa                4883c410                ADDQ $0x10, SP
  main.go:25            0x47a8ae                5d                      POPQ BP
  main.go:25            0x47a8af                c3                      RET
  main.go:16            0x47a8b0                4883c410                ADDQ $0x10, SP
  main.go:16            0x47a8b4                5d                      POPQ BP
  main.go:16            0x47a8b5                c3                      RET
  main.go:8             0x47a8b6                e845f0feff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:8             0x47a8bb                eb83                    JMP main.main(SB)
```

Using `go tool`, it conveniently informs us one by one which construct matches which assembly instruction.

Since what we are studying in this lesson are comparison statements and `if` branch statements, we only need to pay attention to a few lines.

### CMPQ Instruction & JL Instruction

The `CMPQ` instruction is an instruction for comparing 4-byte (4-word) data types, and its etymology is **C**o**MP**are**Q**uadword, abbreviated as **CMPQ**.

Looking at memory address `0x47a84e`, the instruction `CMPQ os.Args+8(SB), $0x2` is present.
In this case, it compares the number of arguments received by the program with the hexadecimal value `0x2` (that is, simply 2).

Thereafter, it compares whether the argument count is less than 2 (that is, if the program itself is the only argument) and performs a jump via `JL`. That is, this abbreviates **J**ump, **L**ess than as **JL**.
If the argument count was less than 2 in the preceding comparison operation, it jumps to address `0x47a8b0`, and there is a `JGE` here.
However, because what this instruction uses is the `AX` register, we must understand the identity of the value stored in the register.

### MOVQ Instruction

Next, it stores the starting address of the data using the `CX` register, and we must understand how it attempts to extract the actual data after reading the address.

Looking at the range `0x47858`-`0x47863`, this operation is performed step by step.

First, the starting address of the argument array is inserted into the `CX` register via the `MOVQ os.Args(SB), CX` instruction. At this point, one must understand Go's string type.

A `string` in Go is a struct, and this struct consists of 16 bytes, made up of two 8-byte fields.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Visually depicted, it is as shown above: the first 8 bytes store the starting address of the string, and the latter 8 bytes store the length of the string.

Accordingly, the address of the string is stored in the `AX` register, and the length of the string is stored in the `BX` register.

### CALL

In the previous post as well, when observing `runtime`-series functions, the `CALL` instruction was prefixed to them.
This precedes functions used in Go and literally means `CALL`, in the sense of **calling** a certain function. Subsequently, the string is converted into an integer using a `CALL` function, at which point where the integer is stored _is abstracted away by the function and is not visible._

### CMPQ Instruction & JGE Instruction

Returning to the earlier address `0x47a86c`, the instruction **is comparing the address of the string with the number `0xa` (10 in decimal)!**

This means that because the argument is no longer used within the program, **the compiler overwrote the location of the string to create space for the integer variable `x`.**

This is the true nature of the aggressive optimizations performed in languages such as Go.

Thereafter, an instruction called `JGE` appears, which is an abbreviation for **J**ump, **G**reater or **E**quals. Therefore, this instruction asks whether the value is greater than or equal to the comparison target.

Accordingly, rather than keeping the `x < 10` statement as is, **the comparison direction of the statement is reversed** as `x < 10`!
This is because in machine code, preemptively skipping when the condition does not match **is more intuitive and saves one instruction** than performing one comparison for when the condition matches and checking again whether it does not match.

Because such optimizations are very classical, unlike the `strconv.Atoi` example seen above, this is a pattern that frequently appears even in compilers with fairly low optimization levels, so it is worth remembering.

Therefore, by applying this point, one can obtain source code that differs as source yet matches 100% at the assembly level.

### Mirror-Image Code Example

Using the script below, the bash script generates two 100% mirror-image sources and verifies that, excluding metadata that varies each time, exactly identical assembly is obtained when viewing only `main`.

```bash
#!/usr/bin/env bash

# 1. Completely initialize existing residual files and directories
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Write the original version source code (main.go)
echo "[2/6] Generating main.go..."
cat << 'EOF' > main.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        if x < 10 {
                println(s1)
        } else {
                println(s2)
        }
}
EOF

# 3. Write the mirror-image version source code (main_from_asm.go)
# Symmetrically synchronize the operator structure completely so the compiler reuses the optimization template (JGE) as is
echo "[3/6] Generating main_from_asm.go..."
cat << 'EOF' > main_from_asm.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        // If 10 is used as the reference and the x < 10 structure is maintained, the compiler
        // adopts the exact same JGE mechanism and block layout as main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Perform each build in an identical directory path and filename environment
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Extract the pure main.main assembly function using go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Remove virtual addresses, offsets, and machine code byte data text, and
# filter only the pure instruction set (Opcode & Operands) fields to be executed by the CPU
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Verify the structural diff of the two machine code instruction sequences
echo "[6/6] Verifying assembly structural integrity via diff..."
echo "------------------------------------------------------------"
if diff orig_pure.asm asm_pure.asm > /dev/null; then
    echo "===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <==="
    echo "컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다."
else
    echo "===> [실패] 어셈블리 명령어 구조에 차이점이 발견되었습니다. <==="
    diff -u orig_pure.asm asm_pure.asm
fi
echo "------------------------------------------------------------"
```

When the source is actually run, the following output can be obtained.

```text
[1/6] Cleaning up old artifacts...
[2/6] Generating main.go...
[3/6] Generating main_from_asm.go...
[4/6] Compiling both sources inside 'test_dir'...
[5/6] Extracting main.main assembly sections...
[6/6] Verifying assembly structural integrity via diff...
------------------------------------------------------------
===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <===
컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다.
------------------------------------------------------------
```

### Conclusion

Although programming languages provide numerous abstractions, we have observed that highly interesting and aggressive optimizations lie hidden beneath those abstractions. Furthermore, by exploiting this fact in reverse, we were able to create mirror-image code whose source differs while its assembly is identical. If one is interested in low-level systems and encounters proprietary software written in Go, it appears that directly disassembling and analyzing the assembly to recover the source code is not entirely impossible.

## Next Lecture

Next time, we will examine the `select-case` statement, which offers a different kind of interest from the `if` statement.
