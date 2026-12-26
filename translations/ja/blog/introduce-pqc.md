---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Go言語におけるMLDSAおよびMLKEMの使用記
description: Go言語における耐量子暗号であるMLDSAおよびMLKEMの使用方法を確認し、各アルゴリズムの特徴とコード例を提供する。
language: ja
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## 概要

### 背景

かなり以前から、量子コンピュータの高速な演算は既存の暗号体系に対する脅威として認識されてきた。既存のRSAやECCのような方式は、量子コンピュータのこのような演算能力によって解読される可能性があるためである。しかしながら、数年前から量子コンピュータという概念が可視化され始めたことに伴い、それに対する代替案の研究および開発が進められ、NISTにおいてPQC（耐量子暗号）の標準化が進められてきた。

### MLDSAとMLKEM

ついにNISTは2024年8月に、CRYSTALS-KyberおよびCRYSTALS-Dilithiumに基づくMLKEMとMLDSAを標準として採用した。両アルゴリズムはMLWE（Module Learning with Errors）と呼ばれる問題に基づいて動作する。このような形式は格子ベース暗号と呼ばれる。

格子ベース暗号とは、その名の通り格子上の数学的問題の困難さに基づく暗号システムである。筆者自身もこれに関する深い数学的知識を有してはいないが、一言で要約すると「モジュール格子においてノイズを含む線形方程式を解く問題」とされる。どれほど困難であるかは実感しにくいものの、このような問題は量子コンピュータを用いても解くことが不可能なほど困難であるとされている。

## MLDSA

それではまずMLDSAについて解説する。

### 構成

MLDSAは名称からも明らかな通り非対称署名アルゴリズムであり、合計で以下の2段階を経る。

1. 署名生成：秘密鍵を使用してメッセージに対する署名を生成する
2. 署名検証：公開鍵を用いて生成された署名の有効性を確認する

そしてMLDSAには以下の3つの特性が存在する。

1. strong existential unforgeability：ある署名と公開鍵から、別の有効な署名を生成することができない。
2. chosen message attack：いかなるメッセージに対する署名を用いても、公開鍵を用いて新たな有効な署名を生成することができない。
3. side-channel attack：署名時に常に新しいランダム値とメッセージから派生した疑似ランダム値を使用するため、セキュリティが高い。
4. domain separation：異なるパラメータに対して異なるseedを使用するようにし、反復的なセキュリティ問題を予防する。

### コード

それでは簡単なGo言語のサンプルコードを示す。  
この例では[cloudflare/circl](github.com/cloudflare/circl)のmldsaを使用している。

```go
package main

import (
	"crypto"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
)

func main() {
    // mldsa44の仕様で鍵を生成する。
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // 署名を生成する。
    // 注意すべき点として、2024年12月22日現在のバージョンを基準とするとcrypto.Hash(0)でなければエラーが発生する。
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // 公開鍵のschemeを呼び出して検証を行う。
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> 署名値は非常に長いため省略した。全文を確認したい場合は、[playground](https://go.dev/play/p/nqbUnKpFW3j)で実行されたい。

base64でエンコードしたとはいえ、3228バイトになるのはいささか負担に感じられるであろう。  
近い将来、量子コンピュータに対抗する署名としてこのサイズをやり取りしなければならないかもしれないと考えると、少なからず負担を感じるものである。

## MLKEM

### 構成

MLKEMはKey Encapsulation Mechanismである。KEMは公開鍵暗号方式を用いて、二当事者間で共有鍵を生成できるようにするアルゴリズムである。MLKEMの鍵交換メカニズムは以下の過程を経る。

1. 鍵カプセル化：送信者は受信者の公開鍵を使用して、暗号化されたメッセージ（cipher text）と共有鍵（shared key）を生成する。この暗号化されたメッセージを最初に受信者へ伝達し、利用させる。
2. 鍵カプセル解除：受信者は自身の秘密鍵を使用して、暗号化されたメッセージから共有鍵を抽出する。

MLKEMには合計3種類のパラメータが存在する。MLKEM-512、MLKEM-768、MLKEM-1024が存在し、数値が小さいほど短い鍵と暗号文が出力され、数値が大きいほど長い鍵と暗号文が出力され、セキュリティ水準がより高くなる。

### コード

MLKEMはGo 1.24で追加される予定であるため、現時点で使用可能なgo 1.24rc1を使用した。

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // 受信者のPrivateKeyを生成する。
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // MLKEMではPublicKeyではなくEncapsulationKeyという用語を使用する。
	receiverPubKey := receiverKey.EncapsulationKey()

    // EncapsulationKeyのBytes()とNewEncapsulationKeyXで鍵を抽出し再利用できることを簡易に示すために複製した。
    // もちろん実際の運用では、この過程はテキストとして公開されていた受信者のEncapsulationKeyを送信者がオブジェクトに変換する過程と見なせばよい。
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Encapsulateによって送信者が暗号文と共有鍵を生成する。
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // 受信者の秘密鍵を保存して取り出す手順を示すために意図的に複製した。
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // 受信者は秘密鍵を使用して暗号文をDecapsulateし、もう一方の共有鍵を生成する。
	sharedKeyReceiver, err := clonedReceiverKey.Decapsulate(cipherText)
	if err != nil {
		panic(err)
	}

	fmt.Println(base64.StdEncoding.EncodeToString(SenderSharedKey))
	fmt.Println(base64.StdEncoding.EncodeToString(sharedKeyReceiver))
}
```

```sh
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
```

結果として同一サイズの共有鍵が生成されることが確認できる。

このコードは[playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip)でも確認することができる。

## 結論

各アルゴリズムの仕様、セキュリティ水準、ならびに秘密鍵、公開鍵、署名または暗号文のサイズは以下のように整理できる。いずれもPQCの名に恥じない大きなサイズを誇る。

| アルゴリズム | NISTセキュリティ水準 | 秘密鍵サイズ | 公開鍵サイズ | 署名/暗号文サイズ |
| ----------- | -------------- | ------------ | ------------ | ---------------- |
| ML-DSA-44   | 2              | 2,560        | 1,312        | 2,420            |
| ML-DSA-65   | 3              | 4,032        | 1,952        | 3,309            |
| ML-DSA-87   | 5              | 4,896        | 2,592        | 4,627            |
| ML-KEM-512  | 1              | 1,632        | 800          | 768              |
| ML-KEM-768  | 3              | 2,400        | 1,184        | 1,088            |
| ML-KEM-1024 | 5              | 3,168        | 1,568        | 1,568            |

これらのアルゴリズムにより、量子コンピュータ環境下においても十分に安全なインターネットを利用できることが期待されるものの、相対的に増大した鍵および署名・暗号文のサイズに伴う演算量の増加は避けられないと考えられる。

それでもGo言語には各アルゴリズムが効果的に実装されているため、適切な箇所において皆様のセキュリティを保護するために積極的に活用されることを期待する。
