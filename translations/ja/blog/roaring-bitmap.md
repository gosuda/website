---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: 活気あるBitmap
description: データベースにおけるBitmap indexの概念から、Roaring Bitmapの動作原理、Go言語での活用法までを扱います。大規模データセットの効率的な処理に向けたBitmap最適化を探究します。
language: ja
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## Bitmapとは

> ここで述べるBitmapはindexの一種です。グラフィックスを想定して閲覧された方は、前のページにお戻りください。

### 基本概念

Bitmapはデータベースにおけるindexing技術の一形態である。特定のcolumnの値をbit配列またはvectorの要素や形態として表現し、各bitが当該columnにおける特定の値の存在有無を示す。したがって、最も基本的な形態は、各rowに対してbit indexを割り当て、存在有無を0と1で表現するものである。

例えば、性別columnを持つテーブルが存在すると仮定する。このテーブルに5つのrowがあり、性別columnの値が以下の通りであるとする:

1. 男性
2. 女性
3. 男性
4. 女性
5. その他

この場合、性別columnに対するBitmap indexは以下のように表現することができる:

- 男性: 10100
- 女性: 01010
- その他: 00001

### 実際の用途

多くの読者は、これが単に上記の例を表現するためだけのものではないと考えるであろう。Bitmap indexを適切に活用するため、以下のケースを検討する。

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

このテーブルに1,000,000個のrowが存在すると仮定する。そして、以下のようなqueryを実行するものとする。

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

このqueryは、active columnとsex columnの双方がTRUEであるrowを検索する。このとき、二つのcolumnがともにTRUEである条件を満たすrowを最も高速に探索する方法として、bit and演算を活用できる。

- active columnに対するBitmap indexとして`1100110011...`（1,000,000個のbit配列）が事前にindexingされており、
- sex columnに対するBitmap indexとして`1010101010...`（1,000,000個のbit配列）が事前にindexingされているとする。

この場合、二つのBitmap indexに対してbit and演算を実行することにより、双方のcolumnがTRUEであるrowを高速に特定できる。単純なbit演算であるため、他のindex scanと比較して遥かに高速に結果を得ることが可能である。

### トレードオフ

Bitmap indexは非常に効率的であり得るが、いくつかのトレードオフが存在する。他にも多くの欠点があるが、ここでは一点のみを取り上げる。

すなわち、Bitmap indexは低いcardinality（すなわち、columnが取り得る値の数が少ない場合）により適している。高いcardinalityを持つcolumnにBitmap indexを使用すると、Bitmapが極めて大きくなる可能性がある。

高いcardinalityのcolumnにBitmap indexを適用した場合、各固有値に対して個別のBitmapを生成する必要があるため、多大な記憶容量が要求され得る。例えば、あるcolumnに1,000,000個の固有値が存在する場合、1,000,000個のBitmapを生成しなければならず、これは極めて非効率的になり得る。

## 解決策

高いcardinalityに起因する従来のBitmapの代替として、Roaring Bitmapを利用することができる。Roaring Bitmapには多様な特性があるが、その最大の基盤哲学および特徴は、`データの密度に応じて最も適切な格納方式を動的に選択し、圧縮率と演算速度の双方を最大化すること`である。

### Roaring Bitmapの基本概念

#### 2段階indexing

Roaring Bitmapは、一つの整数を格納するために、まず以下の2段階を経る。2段階indexingと称されるが、概念的には2次元配列として理解して差し支えない。

- 上位16 bitの抽出: 整数の上位16 bitを抽出し、これをindexとして使用する。総長65536の2次元配列における外側配列のindexとなる。この配列は、後述するcontainerのアドレスを格納する。
- 下位16 bitの抽出: 整数の下位16 bitを抽出し、これをcontainer内での位置として使用する。

#### container

このcontainerは、先述の比喩における2次元配列の内側配列に該当する。ただし、上位16 bitの配列とは異なり、このcontainerは内部に格納されるデータ量に応じて内部構造が変化する。Roaring Bitmapは以下の3種類のcontainerを支援する。

- Array Container: 内部に格納されたデータが少ない場合に使用される。具体的には、4096個以下の要素を格納する場合に用いられる。このcontainerは、単純に整列された整数配列として実装されており、二分探索によって要素を探索できる。
- Bitmap Container: 内部に格納されたデータが多い場合に使用される。具体的には、4096個を超える要素を格納する場合に用いられる。このcontainerは65536 bit（8192 byte）のBitmapとして実装されており、各bitが当該位置の整数の存在有無を示す。
- Run Container: 連続した整数範囲を格納する場合に使用される。例えば、1、2、3、4、5のような連続整数を格納する際に効率的である。このcontainerは（開始値、長さ）のペアのリストとして実装される。すべての要素が存在する場合は、最初から最後まで含まれていることを意味するため、(0, 65536)の一つを格納すればよい。

このような方式により、Roaring Bitmapは極めて効率的にメモリを使用し、多様なデータ密度に対して最適な性能を提供することが可能となる。

### Roaring Bitmapの機能

#### 基本機能

Roaring Bitmapは以下の基本機能を提供する。

- 挿入: 新しい整数をBitmapに追加する。この過程で適切なcontainerを選択し、必要に応じてcontainerを変換することができる。
- 削除: 既存の整数をBitmapから除去する。この過程においても、containerの状態に応じた適切な処理が行われる。
- 検索: 特定の整数がBitmap内に存在するかどうかを確認する。この処理は極めて高速に実行される。

#### 集合演算

Roaring Bitmapはさらに、以下のような集合演算を支援する。

- 和集合（Union）: 二つのBitmapのすべての要素を含む新しいBitmapを生成する。
- 積集合（Intersection）: 二つのBitmapの双方に存在する要素のみを含む新しいBitmapを生成する。
- 対称差集合（Symmetric Difference）: 二つのBitmapのうち一方にのみ存在する要素を含む新しいBitmapを生成する。

これらの演算は、Bitmapのcontainerの種別に応じて最適化され、極めて高速に実行される。

### Go言語での活用

Go言語では、`github.com/RoaringBitmap/roaring`パッケージを使用することで、Roaring Bitmapを容易に活用できる。このパッケージはRoaring Bitmapの全機能を提供し、Go言語の特性に合わせて最適化されている。

#### インストール

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### 使用例

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // 1, 2, 3, 4で初期化
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // 2, 4, 6, 8, 12で初期化

	b1.Add(5)  // 5を追加
	b2.Add(10) // 10を追加

	b2.Remove(12) // 12を除去

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// bitmap演算が元のデータを変更するため、複製を作成して使用
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

上記のサンプルコードに現れていない主要機能として、以下のようなものがある:

- `Contains(x uint32) bool`: 特定の値がBitmap内に存在するかどうかを確認する
- `GetCardinality() uint64`: Bitmapに含まれる要素の個数を返す
- `Rank(x uint32) uint64`: 特定の値以下の要素の個数を返す
- `ToBytes() ([]byte, error)`: Bitmapをbyte sliceへ直列化する
- `FromBytes(data []byte) error`: byte sliceからBitmapを復元する
- `Clone() *Bitmap`: Bitmapの複製を生成する
- `Clear()`: Bitmapを初期化する
- `NextValue(x uint32) int64`: x以上の次の要素を返す
- `PreviousValue(x uint32) int64`: xより小さいか
- `Maximum() uint32`: Bitmap内で最大の要素を返す
- `Minimum() uint32`: Bitmap内で最小の要素を返す

これらの機能が提供されている。詳細は[公式ドキュメント](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2)を参照されたい。

なお、roaringパッケージには、uint32だけでなくuint64を支援するパッケージも内部に含まれている。ほぼ同一のinterfaceを提供しているため、直ちに置き換えて使用することができる。

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // 1, 2, 3, 4で初期化
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // 2, 4, 6, 8, 12で初期化

	b1.Add(5)  // 5を追加
	b2.Add(10) // 10を追加

	b2.Remove(12) // 12を除去

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// bitmap演算が元のデータを変更するため、複製を作成して使用
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### 結び

Roaring Bitmapは、高いcardinalityを持つ整数集合を効率的に格納し、操作するための強力な手段である。Go言語において`github.com/RoaringBitmap/roaring`パッケージを使用することにより、Roaring Bitmapのすべての機能を容易に活用できる。このパッケージは、多様なcontainer種別と最適化された演算を通じて、メモリ使用量と性能を最大化する。データベースindexing、ログ分析、統計計算などの多様な分野でRoaring Bitmapを活用し、効率的なデータ処理を実装することが可能である。

Roaring Bitmapは特に大規模データセットにおいて高い性能を発揮し、さまざまなアプリケーションで有用に活用され得る。Go言語の簡潔かつ効率的な文法と組み合わせることで、Roaring Bitmapは開発者に強力なツールを提供する。今後もRoaring Bitmapの発展に伴い、さらなる機能および最適化が実現されることが期待される。

> 筆者がこれに取り組んだ理由は、時系列データベースにおける各タグ別のindexingおよび高速な和集合演算を実現するためである。
