---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: syscall.Syscall と unsafe.Pointer による Pure Go での直接的な Linux System Call
description: cgo を使用せず、ABI-aligned structs、unsafe.Pointer、および標準の syscall package を用いて、Pure Go から SYS_SYSINFO などの Linux kernel system call を直接呼び出す方法。
language: ja
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## 概要

本稿では、Go における直接的な system call について学ぶ。
Go は厳格な compiler error と堅牢な GC を提供しているため、低レベルの呼び出しを Pure Go で置き換える方がはるかに優れている。
幸いなことに、C の function call の大部分は、適切かつ現代的な方法で Go に完全に再実装されている。
以下でそれを見ていく。

## System Call

System call とは、operating system に対する直接的なリクエストである。
システムは hardware 上で直接動作するため通常は厳格かつ旧式のスタイルで記述されており、その呼び出しでは厳格かつ正確な形式のリクエストを伝達しなければならない点を考慮する必要がある。
そのため、一部の variable が不要であっても、使用の有無にかかわらずそのサイズを埋める必要がある。
完全に動作する例でこれを確認する。

## 完全な例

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

この例はすべての variable を含み、現在のシステム情報に関する広範な情報を出力する。
このコードは、ロッカーと鍵の関係にたとえることができる。
`syscall.SYS_SYSINFO` は、kernel 内部にあるロッカーを開錠するための鍵である。
したがって、ロッカーに対して正しい鍵を使用することが重要である。
この呼び出しに `syscall.SYS_GETPID` を使用すると、何が起こるであろうか。
これは Process ID を格納するロッカーの鍵である。
これにより、システム情報用の領域から PID を取得しようと試みることになる。
その結果、いずれの情報も正しく読み取ることができず、呼び出しは失敗状態として返されることになる。

次に、どの項目が格納されており、それらがどのような順序で並んでいるかを把握する必要がある。
ロッカーの最初のスロットには、サイズ 2^64 の Uptime が格納されている。
これを 2^32 で読み取ろうとすると、bit sequence が完全には読み取られない。
低レベルの技巧的な処理を記述しない限り、このような部分的な binary を利用することはできない。

64 bit の binary data を読み取った後に、ようやく 2 番目のスロットに到達する。
これは、直前の 64-bit サイズの integer を読み取っている場合にのみ正確に読み取ることができる。

システムから適切な情報を取得するためのこれらの厳格かつ論理的な手順を繰り返すことにより、読み取ったデータを適切に扱うことができる。

## 'variable names' を省略する方法

variable そのものを「省略」することはできないが、使用する variable と破棄する variable を区別することは重要である。
プログラムの用途が十分に明確である場合、将来にわたって使用されない各値にラベルを付けるよりも、匿名の variable を placeholder として使用する方が適切である。
これを「Free Memory Checker」の例で確認する。

## 例 - Free Memory Checker

Free Memory/Swap を確認する際、他の resource を示す情報は不要である。
より優れた可読性を確保するために、特定の領域を保持する匿名 variable を定義することができる。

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
	_         uint16  // 匿名であり、未使用のものは _ としてマークされる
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

その結果、variable はラベルなしで読み取られる。
匿名の値は実際に structure に格納されるが、コード上にはラベルや判読可能な目印は存在しない。

## 結論

- Go の `syscall` および `unsafe` を使用することは、依然として C/CGo よりも安全である
- 容易に拡張される大規模なプロジェクトを作成する場合:
  - 匿名 variable を作成せず、各 member に名前を付けること。
- 用途が限定されたプロジェクトを作成する場合:
  - 実際には使用されない領域を保持するために匿名 variable を使用することができる。
- Go の `syscall` は、低レベルの呼び出しを扱う上で強力かつ現代的である

## 参考資料

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)
