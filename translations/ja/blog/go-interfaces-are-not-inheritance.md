---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Go interfaceとstruct embedding: class継承との相違点とcomposition設計'
description: Java/C++のclass継承とGo interfaceのstructural typingの相違点を比較し、struct embeddingとmethod委譲を用いたCompositionパターンをコード例とともに解説します。
language: ja
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# 概要

Goのinterfaceは、同一の引数と戻り値を持つ関数を複数のstructで容易に保持できるようにしますが、Javaのextendsキーワードのように、その内部関数の動作まで適切に拡張してoverrideする方式とは異なります。Goの構成的なコード再利用を正確に理解してこそ継承と混同せずに済みますが、最初から理論的に完全な理解を得ることは困難です。誤りに陥りやすいシナリオとともに確認していきます。

## よくある誤り

初学者の方は、次のような誤りを犯すことがあります。

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type Apple struct {
	Label string
	Name  string
	Brix  float64
}

type Watermelon struct {
	Label string
	Name  string
	Brix  float64
}

func (a *Apple) PrintAll() {
	fmt.Printf("Fruit: %s, Label: %s, Brix: %v\n", a.Name, a.Label, a.Brix)
}

const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Brix 	= 14.5;
	a.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Brix = 10;
	w.Name = "watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
}

func main() {
	fmt.Println("Inheritance test #1")
	apple := new(Apple)
	watermelon := apple
	apple.SetLabel("Apple_1")
	fmt.Println("Apple, before copied to Watermelon")
	apple.PrintAll()
	watermelon.SetLabel("WaterMelon_2")
	fmt.Println("Apple, after copied to Watermelon")
	apple.PrintAll()
	fmt.Println("Watermelon, which inherited Apple's Method")
	watermelon.PrintAll()
}
```

このようなコードは、Goが従来の継承に従っていると誤認すれば問題がないように見えます。しかし、その出力結果は次のとおりです。

```
Inheritance test #1
Succeed: Label was  Apple_1
Apple, before copied to Watermelon
Fruit: apple, Label: Apple_1, Brix: 14.5
Failed: Label was  WaterMelon_2
Apple, after copied to Watermelon
Fruit: apple, Label: EMPTY LABEL, Brix: 14.5
Watermelon, which inherited Apple's Method
Fruit: apple, Label: EMPTY LABEL, Brix: 14.5
```

ここで、Goの動作は極めて明確になります。

```go
watermelon := apple
```

このコードは、AppleをそのままWatermelon classへ変換するものでは一切ありません。
watermelonは単にappleに対するpointerであるに過ぎません。

ここで改めて強調しますが、**Goは従来の継承の概念に従いません。**

このような誤解を抱いたままコードを記述すると、無意味なpointerの生成や、予期しない他struct向けの関数のコピーなど、致命的な誤りが発生します。

では、模範的なコードはどのようなものでしょうか。

## Go言語における適切な例

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type BaseFruit struct {
	Name  string
	Brix  float64
}

type Apple struct {
	Label string
	Fruit BaseFruit
}

type Watermelon struct {
	Label string
	Fruit BaseFruit

}

func (b *BaseFruit) PrintAll() {
	fmt.Printf("Fruit: %s, Brix: %v\n", b.Name, b.Brix)
}


const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Fruit.Brix 	= 14.5;
	a.Fruit.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Fruit.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", a.Fruit.Name, a.Label);
	a.Fruit.PrintAll()
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Fruit.Brix = 10;
	w.Fruit.Name = "Watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Fruit.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", w.Fruit.Name, w.Label);
	w.Fruit.PrintAll()
}

func main() {
	apple := new(Apple)
	watermelon := new(Watermelon)
	apple.SetLabel("Apple_1")
	watermelon.SetLabel("WaterMelon_2")
}
```

しかしながら、Goにおいても継承**のように**見せることは可能です。
匿名embeddingという例です。これは、内部structを名前のないstructとして宣言することで実現できます。
このような場合には、**下位structのfieldを明示せずに使用しても**そのままアクセスが可能です。
このように下位structのfieldを上位structへ**promotion**するパターンを用いれば、場合によっては可読性の向上が可能です。しかし、下位structを明示的に示す必要がある場合には使用しないことを推奨します。

```go
package main
import (
	"fmt"
	"strings"
)

type Fruits interface {
	GetBrix() float64
	GetName() string
	SetLabel()
	GetLabel(string) string
	PrintAll()
}

type BaseFruit struct {
	Name  string
	Brix  float64
}

type Apple struct {
	Label string
	BaseFruit
}

type Watermelon struct {
	Label string
	BaseFruit

}

func (b *BaseFruit) PrintAll() {
	fmt.Printf("Fruit: %s, Brix: %v\n", b.Name, b.Brix)
}


const (
	NO_LABEL = "EMPTY LABEL"
)

func (a *Apple) SetLabel(lbl string) {
	a.Brix 	= 14.5;
	a.Name 	= "apple";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, a.Name) {
		fmt.Println("Succeed: Label was ", lbl)
		a.Label = lbl;
	} else {
		fmt.Println("Failed: Label was ", lbl)
		a.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", a.Name, a.Label);
	a.PrintAll()
}

func (w *Watermelon) SetLabel(lbl string) {
	w.Brix = 10;
	w.Name = "Watermelon";
	lbl_lower := strings.ToLower(lbl)
	if strings.Contains(lbl_lower, w.Name) {
		w.Label = lbl;
	} else {
		w.Label = NO_LABEL;
	}
	fmt.Printf("Fruit %s label set to %s\n", w.Name, w.Label);
	w.PrintAll()
}

func main() {
	apple := new(Apple)
	watermelon := new(Watermelon)
	apple.SetLabel("Apple_1")
	watermelon.SetLabel("WaterMelon_2")
}
```

この例には、次のような相違点があります。

```go
w.PrintAll() // w.Friut.PrintAll()ではなく、名前のないstructを通じた自動promotion呼び出し
```

両方の例において重要な点は次のとおりです。

- mainは簡潔に、関数は機能ごとに
- 異なるstructであれば異なるobjectを
- 共有が必要な場合は内部structを使用

このようなプログラミング哲学には、どのような利点があるでしょうか。

## 利点

- 共有が必要なmethodとそうでないものの区別が明確
- 個別のstruct、methodへの責務の分離
- 必要な機能仕様に応じて構造的に分離されたコード

最初はGo言語が従来のOOPと異なるため不慣れに感じられるかもしれませんが、習熟すれば明示的なプログラミングが可能になります。

## 要約

- 責務の所在を隔離しましょう
- struct単位で細分化しましょう
- methodはJavaのabstract classのように理解してはなりません
- 明示的かつ具体的なプログラミングを行いましょう
  Go言語は従来のOOPモデルよりも簡潔明瞭に、かつ個別に扱われるべきです。拡張的にプログラミングするのではなく、段階的かつ構造的に分離して記述するようにしましょう。
