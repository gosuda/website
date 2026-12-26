---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Go 条件文（if）の AMD64 assembly コード生成と分岐命令の分析
description: Go コンパイラが if-else 条件文を CMPQ、JGE、JMP などの AMD64 機械語分岐命令へ翻訳する過程と、C コンパイラ（-O2）の分岐コード生成結果を比較する。
language: ja
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## Go 言語における If 文

まず、我々が Go を選択したのは、Go がモダン言語の中でも最も assembly が「美しく」、古典的な言語と比較してもその構文の効率性がむしろ圧倒的となる場合があるためである。

すでに前回の講義で簡単な Go プログラムの動作方式について理解したので、早速 Go と Assembly を行ごとに比較してみることにしよう。

### ソースコード

まず、Go においても同様であるが、GCC を含むモダンコンパイラは、使用する意義のない分岐文を自動的に最適化する。GCC や Clang のような C 言語コンパイラも、業界標準である -O2 において極めて積極的な最適化を行うため、プログラマがコンパイラを全面的に信頼しがたい時代は、ついに 20 世紀後半から完成してしまったわけである。

したがって、コンパイラの観点から予測して別の構文へ置き換えにくい条件を与えてこそ、少なくとも意味を持つことになる。

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // もしこれを x = 10 のような予測可能かつ分岐を除去できるもので済ませると、
    // コンパイラが最適化によって分岐を除去してしまう。
    // したがってこのようなものを直接 assembly で観察するには、C 言語では -O0 などを指定するか、
    // そもそもコンパイラが予測不可能な外部の値を使用させるのであるが、
    // 本セクションはモダンプログラミングを扱うため、Go のバイナリ最適化を
    // 無効化する方式は使用しない。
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

この場合、入力をコンパイラが予測できないため、分岐文はそのまま機械語へと翻訳される。

### アセンブリ言語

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

go tool を利用すると、親切にもどの構文とどの assembly が対応しているかを一つ一つ示してくれる。

今回学ぶのは比較文と if 分岐文であるため、数行に注目すればよい。

### CMPQ 命令 & JL 命令

`CMPQ` 命令は 4 バイト（4 ワード）のデータ型を比較するための命令であり、語源は **C**o**MP**are**Q**uadword であって、これを **CMPQ** と略したものである。

`0x47a84e` 番地のメモリアドレスを見ると、`CMPQ os.Args+8(SB), $0x2` という構文が入っている。
この場合、プログラムが受け取った引数の数と 16 進数の `0x2`（すなわち単に 2 である）を比較している。

その後、引数が 2 より小さいか（すなわちプログラム自身のみが引数であるか）を `JL` によって比較のうえジャンプする。すなわちこれは **J**ump, **L**ess than を略して **JL** となる。
先の比較演算に対して引数が 2 より小さかったならば、`0x47a8b0` アドレスへジャンプするが、そこには `JGE` がある。
しかしながら、この構文で使用されているのは `AX` レジスタであるため、レジスタに格納されている値の正体を理解する必要がある。

### MOVQ 命令

次に、実際の 'CX' レジスタを用いてデータの開始アドレスを格納し、アドレスを読み取った後に実際のデータをどのように抽出しようとしているかを知る必要がある。

`0x47858`-`0x47863` の範囲を見ると、段階的にこの演算を実行している。

まず、引数配列の開始アドレスを `MOVQ os.Args(SB), CX` 命令によって CX レジスタに挿入する。この際、Go のストリング型を理解しなければならない。

Go の `string` は構造体であり、この構造体は 8 バイトのデータ 2 個から成る 16 バイトで構成されている。

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

視覚的に描くと上記のようになり、前の 8 バイトにはストリングの開始アドレス、後ろの 8 バイトにはストリングの長さが格納されている。

したがって、ストリングのアドレスを AX レジスタに、ストリングの長さを BX レジスタに格納する。

### CALL

前回の記事においても `runtime` 系の関数を見た際、CALL という命令が付されていた。
これは Go で使用する関数の前に付されており、ある関数を**呼び出す**という意味で文字通り CALL である。その後 CALL 関数を利用してストリングを整数に変換するが、このとき整数をどこに格納するかは_関数内に抽象化されており見えない。_

### CMPQ 命令 & JGE 命令

再び先ほどのアドレスである `0x47a86c` に戻ると、命令は**ストリングのアドレスと数値である `0xa`（10 進数で 10）を比較している！**

これが意味するのは、プログラム内でこれ以上該当の引数を使用しないため、**ストリングの位置を上書きして整数型変数 `x` の領域を確保したということである。**

これが Go 言語等で行われる積極的最適化の実体である。

その後、JGE という命令が登場するが、これは **J**ump, **G**reater or **E**quals の略語である。したがってこの構文は、比較対象と対照したときに大きいか等しいかを問う。

したがって `x < 10` の構文そのままではなく、`x < 10` へと**構文の比較方向が反転している！**
これは、機械語においては条件が一致しないときに先んじてスキップする方が、条件が一致したときの比較を 1 回実行してから一致しないか再度確認するよりも**より直感的であり、1 個の命令を節約するため**である。

このような最適化は極めて古典的であるため、上記で見た `strconv.Atoi` の例とは異なり、最適化水準が相当に低いコンパイラにおいても頻繁に登場するパターンであることから、知っておくとよい。

したがってこの点を応用すれば、ソースは異なるものの assembly 単位で 100% 一致するソースを得ることができる。

### 鏡像コードの例

以下のスクリプトを用いれば、Bash スクリプトは 100% 鏡像となる二つのソースを作成したうえで、その都度変化するメタデータを除き `main` のみを見たときに正確に同一の assembly が得られることを検証できる。

```bash
#!/usr/bin/env bash

# 1. 既存の残留ファイルおよびディレクトリの完全な初期化
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. 元のバージョンのソースコード作成 (main.go)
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

# 3. 鏡像バージョンのソースコード作成 (main_from_asm.go)
# コンパイラが最適化テンプレート (JGE) をそのまま使用するように演算子構造を完全に対称同期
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

        // 10 を基準とし、x < 10 の構造を維持すると、コンパイラは
        // main.go と正確に同一の JGE メカニズムおよびブロック配置を採用する。
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. 同一のディレクトリパスおよびファイル名環境でそれぞれビルドを実行
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. go tool objdump を使用して純粋な main.main assembly 関数を抽出
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# 仮想アドレス、オフセット、機械語バイトデータテキストを除去し、
# CPU が実行する純粋な命令セット (Opcode & Operands) フィールドのみをフィルタリング
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. 二つの機械語命令構造の diff 検証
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

実際にソースを実行してみると、以下のような情報を得ることができる。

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

### 結論

プログラミング言語は多くの抽象化を提供するが、その抽象化の裏側には極めて興味深く積極的な最適化が潜んでいることが分かった。また、この点を逆用することで、ソースは異なるが assembly は同一となる鏡像のコードも作成することができた。もし低水準に関心があり、Go で書かれたプロプライエタリなソフトウェアに出会うことがあれば、直接 assembly を逆アセンブルして分析することによりソースを復元することも、決して不可能なことではないように思われる。

## 次回の講義

次回は、If 文とはまた異なる面白さを持つ `select-case` 文について見ていくことにしよう。
