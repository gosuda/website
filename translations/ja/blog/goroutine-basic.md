---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Go Goroutineの動作原理：2KB可変スタックとM:N GMPスケジューラ'
description: ConcurrencyとParallelismの差異から、Goroutineの2KB初期可変スタック、User-Levelのコンテキストスイッチング、GOMAXPROCSおよびGMP(Goroutine-Machine-Processor)ランタイムスケジューリングモデルまでを説明します。
language: ja
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

GopherたちにGolangの利点を尋ねた際、頻繁に言及されるのが**Concurrency(並行性)**に関する議論です。その中核をなすのが、軽量かつ簡潔に処理を実現できる**Goroutine**です。本稿では、これについて簡潔に解説します。

### **Concurrency(並行性) vs Parallelism(並列性)**

Goroutineを理解するに先立ち、しばしば混同される二つの概念をまず整理しておきます。

- Concurrency: Concurrencyとは、多数の処理を同時に扱うことに関する概念です。必ずしも実際に同時並行で実行されることを意味するのではなく、複数の作業を小さな単位に分割し、交互に実行することによって、利用者から見て複数の作業が同時に処理されているかのように見せる構造的かつ論理的な概念です。シングルコア環境においてもConcurrencyは実現可能です。
- Parallelism: Parallelismとは、「複数のコア上で複数の処理を同時に実行すること」です。文字通り並列的に処理を進めるものであり、異なる複数の作業を実際に同時実行します。

Goroutineは、Goランタイムスケジューラを通じてConcurrencyの実装を容易にし、さらに`GOMAXPROCS`の設定を通じてParallelismまで自然に活用することができます。

一般的に広く利用されているJavaのMulti threadは、Parallelismの代表的な概念です。

# なぜGoroutineが優れているのか

### 軽量性(lightweight)

生成コストが他の言語と比較して極めて低く抑えられています。ここで、なぜGolangは消費リソースが少ないのかという疑問が生じますが、その理由は生成位置がGoランタイム内部で管理されている点にあります。すなわち、前述のような軽量な論理スレッドであるため、OSスレッド単位よりも小さく、初期スタックは2KB程度の容量を必要とするのみであり、利用者の実装に応じてスタックを追加しながら動的に可変するためです。

スタック単位で管理されることで生成および破棄を極めて高速かつ低コストで処理できるため、数百万個のGoroutineを実行しても過度な負荷が生じません。これにより、GoroutineはランタイムスケジューラのおかげでOSカーネルの介入を最小限に抑えることが可能となっています。

### 高性能(performance)

まず、Goroutineは前述の通りOSカーネルの介入が少ないため、User-Level(ユーザーレベル)でのコンテキストスイッチングにおいてOSスレッド単位よりもコストが低く、高速に作業を切り替えることができます。

さらに、M:Nモデルを利用してOSスレッドに割り当て、管理を行っています。OSスレッドプールを構築することで、大量のスレッドを必要とせず、少数のスレッドでも処理が可能です。例えば、システムコールなどの待機状態に陥った場合、Goランタイムは当該OSスレッド上で別のGoroutineを実行するため、OSスレッドは遊休状態になることなく効率的にCPUを活用し、高速な処理を実現できます。

このような特性により、Golangは特にI/O処理において他の言語と比較して高い性能を発揮することができます。

### 簡潔性(concise)

Concurrencyが必要な場合に、`go`キーワード一つで関数を容易に非同期処理できる点も大きな利点です。

従来の手法では`Mutex`や`Semaphore`などの複雑なLock機構を用いる必要があり、Lockを使用すれば不可避的に考慮すべきDeadLock(デッドロック)状態への対策が求められるため、開発以前の設計段階から煩雑な工程が必要となります。

Goroutineは「メモリを共有して通信するのではなく、通信によってメモリを共有せよ」という哲学に基づき、`Channel`を介したデータ受け渡しを推奨しており、`SELECT`文は`Channel`と組み合わせることで、データの準備が整ったチャネルから順次処理できる機能まで提供しています。さらに、`sync.WaitGroup`を使用すれば、複数のGoroutineがすべて終了するまで簡潔に待機でき、作業フローを容易に管理できます。これらのツールのおかげで、スレッド間のデータ競合問題を防ぎ、より安全にConcurrencyを処理することが可能となっています。

また、`context`を利用することで、User-Level(ユーザーレベル)においてライフサイクル、キャンセル、タイムアウト、デッドライン、リクエストスコープを制御できるため、一定の安定性を保証することができます。

# GoroutineのParallelism(GOMAXPROCS)

これまでGoroutineにおけるConcurrencyの利点について述べてきましたが、Parallelismには対応していないのかという疑問を持たれるかもしれません。近年のCPUのコア数は過去とは異なり二桁に達しており、家庭用PCであっても相応のコア数が搭載されているためです。

しかし、GoroutineはParallelismも完全にサポートしています。その役割を担うのが`GOMAXPROCS`です。

`GOMAXPROCS`を明示的に設定しない場合、Goのバージョンによって異なる値が自動的に設定されます。

1. 1.5以前: デフォルト値は1であり、1以上が必要な場合は`runtime.GOMAXPOCS(runtime.NumCPU())`のような方式による設定が必須でした。
2. 1.5 ~ 1.24: 利用可能なすべての論理コア数へと変更されました。この時期以降、開発者は特別な制約を必要としない限り、明示的な設定を行う必要がなくなりました。
3. 1.25: コンテナ環境で広く採用されている言語らしく、Linux上のcGroupを確認し、コンテナに設定された`CPU制限`を検出します。

   したがって、論理コア数が10個であり、CPU制限値が5である場合、`GOMAXPROCS`はより小さい値である5に設定されます。

1.25における修正は極めて大きな意義を有します。コンテナ環境における本言語の活用性が飛躍的に向上したためです。これにより、不要なスレッド生成およびコンテキストスイッチングを削減し、CPU throttling(スロットリング)を防止できるようになりました。

```go
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"time"
)

func exe(name int, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("Goroutine %d: 시작\n", name)
	time.Sleep(10 * time.Millisecond) // 処理シミュレーションのための遅延
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // CPUコア2個のみを使用
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("모든 goroutine이 끝날 때까지 대기합니다...")
	wg.Wait()
	fmt.Println("모든 작업이 완료되었습니다.")

}

```

# Goroutineのスケジューラ(M:Nモデル)

先述の「M:Nモデルを利用してOSスレッドに割り当て、管理を行う」という部分についてさらに具体的に掘り下げると、GoroutineのGMPモデルが存在します。

- G (Goroutine): Goにおいて実行される最小の作業単位
- M (Machine): OSスレッド(実際の実行場所)
- P (Processor): Goランタイムが管理する論理的なプロセッサ

以上の三要素で構成されます。Pはさらにローカル実行キュー(Local Run Queue)を保持しており、割り当てられたGをMへ配置するスケジューラの役割を果たします。簡潔に言うと、Goroutineは

GMPの動作過程は以下の通りです。

1. G(Goroutine)が生成されると、P(Processor)のローカル実行キューへの割り当てが行われます。
2. P(Processor)は、ローカル実行キューにあるG(Goroutine)をM(Machine)へ割り当てます。
3. M(Machine)は、G(Goroutine)の状態であるblock、complete、preemptedを返却します。
4. Work-Stealing: もしPのローカル実行キューが空になった場合、当該Pはグローバルキューを確認します。そこにもG(Goroutine)が存在しない場合は、他のローカルP(Processor)の作業を奪い取ることにより、すべてのMが遊休状態にならずに動作し続けるよう制御します。
5. システムコール処理(Blocking): G(Goroutine)の実行中にBlockが発生すると、M(Machine)は待機状態となりますが、この際にP(Processor)はBlock状態となったM(Machine)から切り離され、別のM(Machine)と結合して次のG(Goroutine)を実行します。これにより、I/O処理の待機時間においてもCPUの浪費が発生しません。
6. 単一のG(Goroutine)が長時間占有(preempted)した場合、他のG(Goroutine)へ実行機会を譲ります。

Golangでは、GC(Garbage Collector)もまたGoroutine上で実行されるため、アプリケーションの実行を最小限しか停止させずに(STW)並列的にメモリを解放することが可能であり、システム資源を効率的に活用することができます。

最後に、本稿で述べた点はGolangが備える強力な利点の一つであり、他にも数多くの魅力が存在します。多くの開発者の皆様がGolangの利便性を享受されることを願っております。

ありがとうございました。
