---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Go interface 与 struct embedding：与 class inheritance 的差异及 composition 设计'
description: 比较 Java/C++ 的 class inheritance 与 Go interface 的 structural typing 差异，并通过代码示例阐述利用 struct embedding 与 method delegation 的 Composition 模式。
language: zh
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# 概述

Go 的 interface 虽能使多个 struct 便捷地拥有具有相同参数与返回值的函数，但与 java 的 extends 关键字那种将内部函数的行为一并适当扩展并 override 的方式存在本质差异。唯有充分理解 Go 的组合式代码复用机制，方能避免将其与 inheritance 相混淆，然则从一开始便在理论上达到透彻理解并非易事。下面将结合容易出错的场景加以阐述。

## 常见错误

初学者往往容易犯下如下错误。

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

若误以为 Go 遵循传统的 inheritance，此类代码乍看之下似乎并无问题。然而，其输出结果如下。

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

至此，Go 的行为便已十分明晰。

```go
watermelon := apple
```

该代码完全不会将 Apple 直接转换为 Watermelon class。
watermelon 仅仅是指向 apple 的一个 pointer 而已。

在此再次强调，**Go 并不遵循传统的 inheritance 概念。**

若在这种误解之下编写代码，将会引发无意义的 pointer 创建、意外地为其他 struct 复制函数等严重错误。

那么，典范式的代码应当如何编写？

## Go 语言中的恰当示例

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

然而，在 Go 中同样可以使代码在形式上呈现**类似** inheritance 的效果。
此即 anonymous embedding 的示例。只需将内部 struct 声明为匿名 struct 即可实现。
在此情形下，**即便不显式指定子 struct 的 field**，亦可直接对其进行访问。
采用此类将子 struct 的 field **promotion** 至父 struct 的模式，在特定情况下能够提升可读性。但若需要显式呈现子 struct，则建议避免使用该方式。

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

此示例存在如下差异。

```go
w.PrintAll() // 并非 w.Friut.PrintAll()，而是通过匿名 struct 实现的自动 promotion 调用
```

上述两个示例的核心要点均在于以下几点。

- 保持 main 函数精简，函数按功能划分
- 若属不同 struct，则应使用不同对象
- 若需共享，则使用内部 struct

此类编程哲学具备何种优势？

## 优势

- 清晰区分需要共享的 method 与无需共享的 method
- 将职责归属分离至各个独立的 struct 与 method
- 依据所需功能规范在结构上分离代码

初接触时，由于 Go 语言有别于传统的 OOP，可能令人略感陌生，然一旦熟悉，便可实现高度显式的编程。

## 总结

- 隔离职责归属
- 以 struct 为单位进行精细化拆分
- 切勿将 method 理解为 Java 中的 abstract class
- 坚持显式且具体的编程方式
  与传统的 OOP 模型相比，Go 语言应当以更为简明扼要且彼此独立的方式加以处理。与其采用扩展式的编程思维，不如循序渐进并在结构上加以分离编写。