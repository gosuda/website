---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Go 向けのゼロアロケーションかつ順序保存型バイトキーエンコーディング'
description: 独立した ASC/DESC ソート、NULL 配置タグ、および prefix-scan 境界を備え、複合 tuple を memcmp 順序のバイトキーへエンコードするゼロアロケーションの Go ライブラリ。
language: ja
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

LSM-tree または B-tree に基づく key-value store およびデータベースインデックスを実装する際、複合フィールドを単一のバイトキーへと結合する必要がしばしば生じる。

JSON や Protocol Buffers のような標準的な serialization 形式は、この目的を想定して設計されていない。なぜなら、それらによってシリアライズされたバイト出力は、符号なしバイト単位の比較 (`bytes.Compare` または `memcmp`) において要求される自然なソート順序を保存しないためである。

Schottky は、複数型の複合 tuple を順序保存型のバイトキーへとエンコードするために設計された Go ライブラリである。

```bash
go get gosuda.org/schottky@latest
```

### Serialization と Sort Key の比較

正確なバイト単位のソートを保証するためには、いくつかの低レベルなデータ表現上の詳細に対処する必要がある:

- **整数**: 標準的な 2 の補数表現による big-endian エンコーディングは、最上位の符号ビットに起因して自然な順序を損なう。符号なしバイト比較を正確に行うためには、符号ビットの反転が不可欠である。
- **浮動小数点数**: 符号ビットの調整、負の値に対する順序の反転、および `NaN` と `-0` の一貫した取り扱いが求められる。
- **可変長文字列およびバイトスライス**: prefix のソート順序を破壊することなく、フィールド境界を保存しなければならない。
- **複合キーの要件**: フィールドごとの独立した ASC/DESC 順序付け、切り離された NULLS FIRST/LAST 規則、厳密な辞書式優先順位 (先行するフィールドが順序を決定する)、および prefix scanning との互換性に対するサポート。

Schottky は、存在タグ (presence tag) および方向の向きを適用する前に、各値を正規化された payload へと変換する。DESC フィールドの場合、ASC payload の各バイトがビット単位で反転 (`^b`) される。NULL の配置は専用の存在タグを介して処理され、ソート方向とは独立して動作する。

### 基本的な使用方法

以下の例は、Account ID (`ASC, NULLS LAST`) および Name (`DESC, NULLS FIRST`) から構成される複合キーを構築するものである:

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky は、明示的な 4 種類のソート順序構成を提供する:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

NULL の配置が暗黙的に推論されることはない。無効な `Order` 値が渡された場合、builder は `ErrInvalidOrder` を記録し、それは `Key()` または `Err()` の呼び出し時に返却される。

### Prefix Scanning と範囲境界

Schottky の複合キーには、グローバルヘッダー、フィールド数メタデータ、型タグ、またはトレーラーが含まれない。schema が事前に既知であることを前提として、フィールドのエンコーディングは単純に連結される。

このようなレイアウトにより、先頭フィールドのエンコード済みバイト列は、範囲スキャンにおける有効な prefix を形成する。上述の例において、`accountPrefix` は `Account ID == 42` であるすべてのレコードをスキャンするための prefix フィルタとして直接使用することができる。

半開区間 `[prefix, upper)` の範囲スキャンに対する排他的上限を計算するには、`PrefixUpperBound` を使用する:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // 半開区間 [accountPrefix, upper) の範囲スキャン
} else {
        // 非有界な開区間の範囲スキャン
}
```

_注記: `Builder.Len()` は明確なフィールド境界において計測されなければならない。フィールド内部のバイトストリーム内でスライスを行うと、無効な prefix が生成される。_

### ゼロアロケーションとバッファ管理

キー生成はデータベースのクリティカルパス上で頻繁に実行される。heap allocation およびバッファのリサイズに伴うオーバーヘッドを排除するため、`Builder` は呼び出し元から提供されたスライスの容量内で厳密に動作し、内部での再割り当ては行わない。

バッファの容量が不足した場合、部分的なバイト列の書き込みを行うことなく `ErrShortBuffer` が記録される。フィールドの書き込みは atomic であり、最初に発生したエラーは `Key()` または `Err()` によって確認されるまで保持される。事前に十分な容量を提供することにより、ゼロアロケーションでのエンコーディングが保証される。

バッファサイズは、`EncodedBytesSize`、`EncodedStringSize`、および `EncodedDecimalSize` のようなヘルパー関数、あるいは固定サイズの定数を用いて事前に算出することが可能である。返却されるキーは提供されたバッファを直接参照するため、メモリのライフサイクル管理は呼び出し元に委ねられる。

`Decoder` も対称的に動作する。すなわち、入力キーから直接借用を行い、可変長フィールドに対しては呼び出し元が提供する出力先バッファを要求し、末尾の余剰バイトや schema の不一致を検出するための `Remaining() == 0` を提供する。

### サポートされるデータ型

- **整数**: 符号付きおよび符号なし (8 ビットから 64 ビット)、`Int128`
- **浮動小数点数および数値**: `Float32`、`Float64`、Decimal Text
- **基本型**: Binary String、Byte Slice、Boolean、Enum Rank
- **日付および時刻**: Date、Time、Zoned Time、Timestamp、Duration、Calendar Interval
- **ネットワークおよび識別子**: UUID、MAC、IP、IP Prefix、Canonical Network Prefix、LSN
- **複合構造**: ネストされた Tuple、Range、および生の構造的エンコーディング
- **Collation**: Unicode Collation Keys および外部正規トークン

SQL の型マッピングは PostgreSQL 18 の B-tree ソート規則に準拠している。データベースカタログや内部エンジン状態に依存する型は、外部の正規トークンを渡すことによって処理される。

### 文字列 Collation

`Builder.String` のデフォルトは生の UTF-8 バイナリ順序である。locale を考慮したソートのため、Schottky は並行処理安全かつ不変 (immutable) な `Collator` を提供する:

- **Deterministic Collation**: collation の重みが同一である場合の tie-breaker を提供するため、生の UTF-8 バイト列とともに collation key をエンコードする。
- **Nondeterministic Collation**: collation 上等価な文字列を同一のものとして扱い、生バイトによる tie-breaker を省略する。

Unicode およびプロファイルのバージョンは、メタデータ schema 内で追跡されるべきである。collation provider またはプロファイル設定が変更された場合、既存のキーは再構築されなければならない。

### Schema 管理

Schottky のキーはヘッダーを持たない生のバイト列であるため、schema レイヤーは以下の事項を追跡する必要がある:

1. フィールドの順序およびデータ型。
2. ソート方向 (`ASC`/`DESC`) および NULL 順序 (`NULLS FIRST`/`LAST`)。
3. 文字列の collation および正規化規則。
4. Schottky および Collation プロファイルのバージョン。

異なる schema を用いて生成されたキーを比較したり、不一致の schema に対してデコードを行ったりすると、順序保証が損なわれる。

### パフォーマンスとリンク

Go 1.27 以降では、`GOEXPERIMENT=simd` を用いることで実験的な portable SIMD アクセラレーションを有効化できる。scalar 経路および SIMD 経路は、バイト単位で完全に同一のキーを生成する。

- **GitHub リポジトリ**: https://github.com/gosuda/schottky
- **Key Layout 仕様**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **SQL 型マッピングガイド**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Go API リファレンス**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md