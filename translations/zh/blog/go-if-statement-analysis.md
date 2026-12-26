---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Go 条件语句（if）的 AMD64 Assembly 代码生成与分支指令分析
description: 本文分析 Go 编译器将 if-else 条件语句翻译为 CMPQ、JGE、JMP 等 AMD64 机器语言分支指令的过程，并与 C 编译器（-O2）的分支代码生成结果进行比较。
language: zh
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## Go 语言中的 If 语句

首先，我们选择 Go 的原因在于，在现代编程语言之中，Go 生成的 Assembly 最为“优美”，且即便与传统语言相比，其语法效率有时亦具有压倒性优势。

既然我们在上一讲中已经理解了简单 Go 程序的运行方式，现在便逐行比较 Go 与 Assembly。

### 源代码

首先，Go 如此，甚至包括 GCC 在内的现代编译器都会自动优化没有使用意义的分支语句。即便如 GCC、Clang 等 C 语言编译器，也会在业界标准的 -O2 级别下执行极为激进的优化，因此，程序员难以完全信赖编译器的时代终于在 20 世纪后期宣告成型。

故而，必须给定编译器难以预测并替换为其他语句的条件，如此方能具备分析意义。

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // 若将其敷衍为诸如 x = 10 这种可预测且可消除分支的值，
    // 编译器便会进行优化并移除分支。
    // 因此，若要在 Assembly 中直接观察此类结构，在 C 语言中通常会设置 -O0 等选项，
    // 或者从一开始便使用编译器无法预测的外部值；
    // 然而本节探讨的是现代编程，故不采用关闭 Go 二进制优化的方式。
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

在此情况下，由于编译器无法预测输入，分支语句将被原封不动地翻译为机器语言。

### Assembly 语言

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

使用 go tool，它会非常体贴地逐一告知哪条语句与哪段 Assembly 相对应。

由于本次学习的内容是比较语句与 if 分支语句，只需关注其中数行即可。

### CMPQ 指令与 JL 指令

`CMPQ` 指令是用于比较 4 字节（4 字）数据类型的指令，其词源为 **C**o**MP**are**Q**uadword，缩写为 **CMPQ**。

观察内存地址 `0x47a84e`，其中包含 `CMPQ os.Args+8(SB), $0x2` 语句。
在此情况下，程序将所接收的参数数量与十六进制数 `0x2`（即十进制的 2）进行比较。

随后，若参数数量小于 2（即仅程序本身作为参数），便通过 `JL` 在比较后执行跳转。也就是说，它是由 **J**ump, **L**ess than 缩写而成的 **JL**。
对于前述比较运算，若参数数量小于 2，则会跳转至 `0x47a8b0` 地址，而此处存在 `JGE`。
然而，由于该语句使用的是 `AX` 寄存器，因此需要弄清该寄存器中所存储之值的真实含义。

### MOVQ 指令

接下来，程序利用实际的 `CX` 寄存器保存数据的起始地址，我们需要了解在读取地址后如何提取实际数据。

观察 `0x47858`-`0x47863` 范围，即可看到该运算分阶段执行的过程。

首先，通过 `MOVQ os.Args(SB), CX` 指令将参数数组的起始地址存入 CX 寄存器。此时需要理解 Go 的 string 类型。

Go 的 `string` 是一种结构体，该结构体由两个 8 字节数据组成，共占 16 字节。

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

若以图示呈现，便如上表所示：前 8 字节存储字符串的起始地址，后 8 字节存储字符串的长度。

因此，程序将字符串的地址存入 AX 寄存器，并将字符串的长度存入 BX 寄存器。

### CALL

在前一篇文章中查看 `runtime` 系列函数时，同样可以看到其前附有 CALL 指令。
该指令位于 Go 所调用的函数之前，字面意思即为**调用**某个函数。随后程序利用 CALL 函数将字符串转换为整数，但此时该整数存储于何处，_已被抽象隐藏于函数内部而不可见。_

### CMPQ 指令与 JGE 指令

再次回到前述地址 `0x47a86c`，该指令正在将**字符串的地址与数字 `0xa`（十进制的 10）进行比较！**

这意味着，由于程序内部不再使用该参数，**编译器通过覆盖字符串所在的位置，为整型变量 `x` 腾出了空间。**

这正是 Go 等语言中执行的激进优化之本质。

随后出现了名为 JGE 的指令，它是 **J**ump, **G**reater or **E**quals 的缩写。因此，该语句询问与比较对象对照后是否大于或等于。

由此可见，它并非原封不动地遵循 `x < 10` 语句，而是将 `x < 10` 的**语句比较方向反转了！**
因为在机器语言中，当条件不满足时先行跳过，比起先执行一次条件满足的比较后再确认是否不满足，**更为直观，且能节省 1 条指令**。

此类优化极为经典，与前文所见的 `strconv.Atoi` 示例不同，即便在优化级别相当低的编译器中也屡见不鲜，因此颇具了解价值。

因此，若灵活运用这一点，即便源代码不同，亦可获得在 Assembly 层面上 100% 一致的源代码。

### 镜像代码示例

利用下方的 Bash 脚本，可以在生成两份 100% 呈镜像关系的源代码后，排除随构建而变的元数据，仅观察 `main` 函数，即可验证两者生成了完全相同的 Assembly。

```bash
#!/usr/bin/env bash

# 1. 完全初始化既有残留文件与目录
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. 编写原始版本源代码 (main.go)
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

# 3. 编写镜像版本源代码 (main_from_asm.go)
# 使运算符结构完全对称同步，以便编译器原样采用优化模板 (JGE)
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

        // 以 10 为基准维持 x < 10 的结构，编译器便会采纳
        // 与 main.go 完全相同的 JGE 机制及代码块布局。
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. 在相同的目录路径及文件名环境下分别执行构建
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. 使用 go tool objdump 提取纯净的 main.main Assembly 函数
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# 去除虚拟地址、偏移量及机器语言字节数据文本，
# 仅筛选供 CPU 执行的纯净指令集 (Opcode & Operands) 字段
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. 通过 diff 验证两段机器语言指令结构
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

实际运行该源代码后，可获得如下信息。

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

### 结论

由此可知，尽管编程语言提供了诸多抽象，但其背后却隐藏着极为有趣且激进的优化机制。此外，亦可反向利用这一点，构造出源代码不同但 Assembly 完全相同的镜像代码。若对底层技术感兴趣，并在日后遇到以 Go 编写的专有软件，通过直接反汇编并分析其 Assembly 以还原源代码，看来亦并非绝无可能。

## 下一讲

在下一讲中，我们将学习与 If 语句同样别有趣味的 `select-case` 语句。
