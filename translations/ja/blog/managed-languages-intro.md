---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: managed language の runtime 構造と Go binary の AMD64 assembly 分析
description: managed language と unmanaged language の実行モデルを比較し、go tool objdump で抽出した AMD64 assembly を通じて Go binary の stack check と runtime 関数呼び出し構造を分析します。
language: ja
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## managed language とは何か?

managed language とは、unmanaged language、すなわちプログラマが記述したロジックから大きく逸脱することなくそのまま実行する言語とは異なり、GC、runtime 最適化、green thread、concurrency 処理等を runtime において実行することにより、利用者が危険な低水準管理を行う必要をなくす言語である。
このような言語の場合、ビジネスロジックのみに集中して開発に没頭できるという利点がある一方で、プログラマの直感と実際のプログラムが異なる動作をする場合があり、精緻な runtime チューニングが必要となることもある。
まず、managed language の中で最もミニマリスト哲学に忠実であり、assembly が素直な Go 言語を確認することとする。

### Go 言語の binary 構造

| .text              | .data         | .gopclntab, .typelink 等 |
| ------------------ | ------------- | ------------------------ |
| 実行される機械語コード | 保存されるデータ | 言語 runtime section     |

Go 言語は利用者が入力した通りに 1:1 で機械語へ翻訳するわけではないため、.text section のロジックは言語 runtime section とも密接に関連している。
また、利用者が明示的に記述していない runtime.printnl() のような関数が .text section の assembly に追加される。
このような自動的なコード挿入を通じて、Go 言語は手動管理から開発者を解放することを支援する。

### Go において main 関数部分のみを確認する

まず、簡単な例示ソース main.go を作成し、main から **AMD64 マシン上で** 確認することとする。

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

その後、次のように build する。

```bash
go build main.go

```

Go は容易な低水準 debugging のために go tool をサポートしている。
go tool において main package 内の main 関数部分の assembly のみを表示するため、この構文を入力する。

```bash
go tool objdump -s "main\.main" ./main

```

### assembly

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

- 現在の goroutine の stack frame 空間が十分であるかを、goroutine 制御ブロック register (R14) 内部の stack guard 値と現在の stack pointer (SP) を CMPQ で比較した後に判定し、不足している場合には stack 拡張のための Entrypoint である 0x468f95 番地へ jump (JBE) する。
- 以前の base pointer を保存するために PUSHQ BP によって stack へ挿入する。
- base pointer (BP) register に現在の stack pointer (SP) を複写し、関数開始時の stack 基準点を固定する。
- その後 16 バイト分のローカル変数 stack 空間を割り当て (SUBQ $0x10, SP)、NOPL を用いて仮想命令を埋めることで CPU cache alignment を実行する。
- Go runtime において内部文字列の標準出力の同期を行うために runtime.printlock(SB) を呼び出し、lock を取得する。
- LEAQ 命令を用いて定数として割り当てられた文字列 ("Hello World") の開始アドレスを、汎用 register のうち Go ABI 規約に従って第 1 引数として使用される AX に格納する。
- その後、文字列の長さを示す値を第 2 引数 register である BX に格納する。(MOVL $0xb, BX、すなわち 10 進数で 11)
- runtime.printstring(SB) を呼び出し、渡された AX (データアドレス) と BX (長さ) の情報に基づいて console に出力する。
- 改行処理のために runtime.printnl(SB) を呼び出す。
- 出力が完了したため、runtime.printunlock(SB) を通じて lock を解放する。
- ADDQ $0x10, SP により、割り当てた 16 バイトの stack memory を復旧する。
- POPQ BP により、既存の base pointer を復元する。
- RET を通じて、関数を呼び出した地点へ制御権を返す。
- もし最初の stack 検査において空間が不足していた場合には、0x468f95 番地の runtime.morestack_noctxt.abi0(SB) を呼び出し、managed language らしく stack runtime を動的に拡張する。
- stack の拡張が完了すると、再び main.main(SB) の Entrypoint へ復帰 (JMP) する。
  ご覧の通り、ビジネスロジックの assembly は非常に明確であり、薄い runtime 管理のみが付加された形態である。

### 最適化がない場合

上記の形態は、Go compiler が別々に分離されている 2 つの関数を自動的に inlining して最適化した結果である。しかし、学習のためにこの場合は sayHello を inlining しないようにする。
これを行うため、次の flag を用いてソースを compile する。

```bash
go build -gcflags="-l" main.go

```

shell で結果を出力すると、重複する assembly が発見される。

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

inlining を解除すると、関数呼び出し規約に合わせて引数 (AX, BX) を保持するため、stack pointer offset である 0x20(SP) 等へ値を再ロードする MOVQ 演算が挿入される。
すなわち、compiler が最適化する対象は、このような不要なメモリ移動演算および呼び出し overhead であることが確認された。

### 次回

次回は Go 言語における if 文、switch 文を扱うこととする。今後時間があれば、Go runtime section についても分析する予定である。
