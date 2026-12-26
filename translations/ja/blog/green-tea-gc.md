---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: Go runtimeが奪い去る一杯の緑茶の余裕、GreenTea GC
description: Goの新しいGreenTea GCは、Memory Spanに基づき小さなオブジェクトのGC効率を高めて性能を改善する。既存のGCの問題点およびGreenTea GCの利点を検討する。
language: ja
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## なぜ再び新しいGCが登場するのか

### 既存のGCはなぜ

現在のGoのGCは、以下のような特徴によって説明することができる。

- concurrent tri-color mark and sweep
  - 計3種類の色（白、灰、黒）を用いてオブジェクトの状態を追跡する。
    - 白: まだ訪問していないオブジェクト
    - 灰: 訪問済みであるが、子オブジェクトをすべて訪問していないオブジェクト
    - 黒: すべての子オブジェクトを訪問したオブジェクト
    - 走査が終了すると、白いオブジェクトはすべて回収される。
  - Write Barrierを用いて、GCの最中に新たに生成されるメモリを保護する。
    - Write BarrierのOn/Offを切り替える時間は、一般にStop-The-World（以下、STW）と呼ばれる停止時間の大部分を占める。
  - この過程を並行して実行する。
- No Compaction
  - GoのGCはcompactionを行わない。
  - memory fragmentationが発生し得る。
    - ただし、32kb以下のオブジェクトについては、Go言語のmemory Allocatorにおけるper-P cacheを活用することでfragmentationを最小化している。
- Non-Generational
  - GoのGCは世代別にオブジェクトを管理しない。
  - すべてのオブジェクトは同一の世代に属する。
- Escape Analysis
  - GoはEscape Analysisを通じて、オブジェクトをheapに割り当てるかstackに割り当てるかを決定する。
  - おおまかに言えば、dangling pointerやinterfaceを使用する場合、heapに割り当てられるとみなすことができる。

### 重要な点

GoのGCは、すべてのオブジェクトをrootから探索し、tri-color markingを実行するという点にある。この過程を一行で要約すると、`位相ソートグラフ並行探索アルゴリズム`であると言える。しかしながら、各オブジェクトは互いに異なるmemory regionに存在する可能性が高い。端的に言えば、次の通りである。

1. 互いに32MB程度離れた距離に位置するmemory regionがあると仮定する。
2. これら2つのmemory regionに各5個のオブジェクトが割り当てられている。
   1. オブジェクトA、B、Cは領域1に
   2. オブジェクトD、Eは領域2に
3. オブジェクトの参照順序は`A -> D -> B -> E -> C`である。
4. ここでGCが開始されると、Aを訪問し、Dを訪問し、Bを訪問し、Eを訪問し、Cを訪問する。
5. この際、AとDは互いに異なるmemory regionに存在するため、Aを訪問した後にDを訪問する過程においてmemory regionを移動しなければならない。
6. この過程では、memory regionの移動や新しいcache lineの充填など、いわゆるmemory jumpのコストが発生する。アプリケーションが消費するCPU時間のかなりの部分が、こうしたGC処理に割り当てられる可能性がある。
7. このコストは、GCが進行している間、継続的に発生する。

### それでは何が問題なのか

このようなGCの挙動は、以下のような状況において極めて不利に働く。

- コア数が多く、メモリ容量が大きい場合
  - GoのGCは基本的に並行して実行される。
  - しかし、memory regionが広大でオブジェクトが分散している場合、複数のコアが並行して多様なmemory space上でオブジェクトを探索することになる。
  - この過程でCPUとメモリ間のbusが十分に太くない場合、memory bandwidthがbottleneckとなる可能性がある。
  - また、物理的な距離が存在するため、1回ごとの探索が比較的大きなdelayとなる。
- 細かなオブジェクトが多数存在する場合
  - depthが深い、あるいは子要素が多いtreeやgraphをGoで運用する場合、GCはそれらのオブジェクトをすべて探索しなければならない。
  - この過程でオブジェクトが互いに異なるmemory regionに分散していれば、第1の理由によってdelayが発生する。
  - また、細かなオブジェクトが多数存在すると、GCはそれらをすべて探索しなければならないため、GCの実行中にCPUコアのかなりの計算資源がGCに割り当てられて消費されることになる。

このような問題を解決するため、GolangチームはGreenTea GCを発表した。

## もはや緑茶を飲む余裕は残されていない

### 何が緑茶を奪うのか

既存のGCに対して最も迅速な解決策を適用可能な領域と見なされたのは、memory localityであると考えられる。すなわち、オブジェクト同士を近接させて配置することでmemory jumpを最小化することである。しかしながら、コードを書くプログラマのパターンを強制することはできず、またworkflowに応じてオブジェクトの割り当ては予測不可能である。

そのためか、Golangチームが選択した手法は**Memory Span**である。

### Memory Spanとは何か

Memory Spanとは、比較的大きなmemory regionを確保し、そこに小さなオブジェクトを割り当てる領域のことである。そして、GreenTea GCと名付けられた新しいGCは、このMemory Spanを対象としてgarbage collectionを実行する。詳細な動作は、既存のTri-Color Mark and Sweepとほぼ同一である。

### GreenTea GCの動作

まず、GreenTea GCはMemory Spanを割り当てる。サイズは前述の通り、一定の大きさを有する8KiBである。そして、その内部には最大512 bytesのサイズのオブジェクトを割り当てることができる。これはまさに例として挙げたtreeやgraphのnodeのサイズ、あるいは一般的なheapへescapeするstructのサイズとして、これを超えることは稀であると考えられる程度の大きさである。512 bytes以下のオブジェクトはheapへescapeするたびにこのMemory Spanに蓄積され、当該Memory Spanが一杯になると新しいMemory Spanが割り当てられる。

次に、GCが発生した際、GreenTea GCはこのMemory Spanをqueueに積み、順次検査する。この過程において、GreenTea GCは既存のGMPモデルとほぼ類似したschedulingを使用する。work stealingのような機構も同様に実装されている。いずれにせよ、queueからMemory Spanを取り出したworkerは、自身に割り当てられたMemory Spanの内部オブジェクトを検査する。この過程においても、Tri-Color Mark and Sweepが同様に使用される。

### これにはどのような利点があるのか

この過程における既存のGCとの相違点は、大きく見ればただ一つである。一度にGCを実行する単位が**オブジェクト**から**Memory Span**へと変化したという点である。これにより、GCは以下のような利点を得る。

- memory locality: オブジェクトがMemory Span内に集約されているため、オブジェクト探索時のmemory jumpが最小化される。すなわち、CPU cacheを最大限に活用することができる。
- GC性能の向上: Memory Span単位でGCを実行することにより、multi-core環境下においてGCがより効率的に動作する。
- memory allocationの最適化: Memory Spanは固定サイズで割り当てられるため、小さなオブジェクトを割り当てる際のmemory allocationのoverheadが削減され、fragmentationの発生可能性が低下する。これにより、memoryの解放効率が向上する。

簡潔に言えば、今後我々はより頻繁に、かつ気軽に512 bytes以下のオブジェクトを割り当てることができるようになるという点である。

ただし、ここにもある程度の有利な適用範囲が存在する。

- tree/graph構造: fan-outが高く、変更が頻繁に発生しない場合
  - B+ tree、Trie、AST (Abstract Syntax Tree)
  - cache-friendlyなデータ構造
- batch処理: 小さなデータの大量割り当てworkflow
  - JSON parsingによって生成される多数の小さなオブジェクト
  - database result setのDAOオブジェクト群

このようなケースにおいて、GreenTea GCは既存のGCよりも優れた性能を発揮することができる。しかしながら、すべてのケースに適用されるわけではなく、とりわけオブジェクトが互いに異なるmemory regionに分散している場合には、依然として劇的な性能向上を期待することは困難である。

## 結論として

Golangチームは、おそらく長期的にもGCの改善を継続する意向であると考えられる。今回のGreenTea GCは限定的な領域におけるminor changeと見なすことができ、既存のGCを代替するものではない。しかしながら、GreenTea GCはGolangチームが直面している、あるいは予見している課題を窺い知ることができる興味深い事例であると言える。意外にも複雑な問題であるにもかかわらず、比較的単純な概念の追加によって解決を図ろうとする試みも印象的であった。個人的には興味深い事例であると考える。

GreenTea GCは、Go 1.25から導入されるexperimental featureである。`GOEXPERIMENT=greenteagc`環境変数を使用することで有効化できる。この機能はまだ実験的な段階であるため、production環境で使用する前に十分なテストが必要である。

## 参考文献

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
