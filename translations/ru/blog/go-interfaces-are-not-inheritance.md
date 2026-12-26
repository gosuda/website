---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Интерфейсы и встраивание структур в Go: отличия от наследования классов и проектирование на основе композиции'
description: В статье сравнивается наследование классов в Java и C++ со структурной типизацией интерфейсов в Go, а также на примерах кода рассматривается шаблон композиции (Composition) с использованием встраивания структур и делегирования методов.
language: ru
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Обзор

Интерфейсы в Go позволяют легко объявлять в различных структурах функции с одинаковыми параметрами и возвращаемыми значениями, однако этот механизм отличается от ключевого слова `extends` в Java, позволяющего соответствующим образом расширять и переопределять внутреннее поведение таких функций. Чтобы не путать его с наследованием, необходимо в полной мере усвоить композиционное повторное использование кода в Go, однако достичь безупречного теоретического понимания с самого начала затруднительно. Рассмотрим данный вопрос на примере сценариев, в которых наиболее часто допускаются ошибки.

## Распространенные ошибки

Начинающие разработчики могут допустить следующую ошибку.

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

Если ошибочно полагать, что Go следует традиционной модели наследования, подобный код может показаться корректным. Однако результат его выполнения выглядит следующим образом.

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

Здесь поведение Go становится вполне очевидным.

```go
watermelon := apple
```

Данный фрагмент кода никоим образом не преобразует объект `Apple` в класс `Watermelon`.
Переменная `watermelon` является лишь указателем на `apple`.

Подчеркнем еще раз: **Go не следует традиционной концепции наследования.**

Написание кода под влиянием подобного заблуждения приводит к критическим ошибкам, таким как создание бессмысленных указателей и непреднамеренное копирование функций, относящихся к другим структурам.

Каким же в таком случае является образцовый код?

## Надлежащий пример на языке Go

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

Тем не менее в Go возможно создать конструкцию, **внешне напоминающую** наследование.
Речь идет об анонимном встраивании (embedding). Оно достигается путем объявления внутренней структуры без имени поля.
В этом случае к **полям вложенной структуры можно обращаться без их явного указания**.
Использование данного шаблона **продвижения** (promotion) полей вложенной структуры во внешнюю структуру в ряде случаев позволяет повысить читаемость кода. Однако в ситуациях, когда требуется явно демонстрировать вложенную структуру, применять данный прием не рекомендуется.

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

В данном примере присутствует следующее отличие.

```go
w.PrintAll() // Автоматически продвинутый вызов через безымянную структуру вместо w.Friut.PrintAll()
```

В обоих примерах ключевые принципы заключаются в следующем:

- функция `main` должна оставаться лаконичной, а остальные функции следует разделять по их назначению;
- для разных структур необходимо создавать разные объекты;
- при необходимости совместного использования данных и поведения следует применять вложенную структуру.

Какими преимуществами обладает подобная философия программирования?

## Преимущества

- четкое разграничение методов, требующих совместного использования, и методов, которые в нем не нуждаются;
- разделение зон ответственности между отдельными структурами и методами;
- структурное разделение кода в соответствии со спецификацией требуемой функциональности.

Поначалу язык Go может показаться непривычным из-за отличий от традиционного OOP, однако по мере освоения он обеспечивает возможность явного и предсказуемого программирования.

## Резюме

- изолируйте зоны ответственности;
- выполняйте детальную декомпозицию на уровне структур;
- не следует воспринимать методы как аналог абстрактных классов в Java;
- придерживайтесь явного и конкретного программирования.
  Язык Go предполагает более простой, лаконичный и обособленный подход по сравнению с традиционной моделью OOP. Вместо программирования с расчетом на расширение следует писать код поэтапно и разделять его структурно.