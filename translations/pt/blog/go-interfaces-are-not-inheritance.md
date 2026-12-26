---
id: ebf46089667a6469b258b8e52e57571f
author: Yunjin Lee
title: 'Interfaces e struct embedding em Go: diferenças em relação à herança de classes e design por Composition'
description: Compara as diferenças entre a herança de classes em Java/C++ e a tipagem estrutural das interfaces em Go, explicando o padrão de Composition por meio de struct embedding e delegação de métodos com exemplos de código.
language: pt
date: 2025-07-17T10:40:02.284435348Z
path: /blog/posts/go-interfaces-are-not-inheritance-zd04c1084
category: language
---

# Visão Geral

As interfaces em Go permitem facilmente que múltiplas structs possuam funções com os mesmos parâmetros e valores de retorno, mas diferem do mecanismo pelo qual a palavra-chave extends do Java estende e realiza override adequadamente do comportamento interno dessas funções. Apenas mediante uma compreensão precisa da reutilização composicional de código em Go é possível evitar confundi-la com herança; contudo, alcançar um entendimento teoricamente perfeito desde o início é difícil. Examinemos esse tema por meio de cenários propícios a equívocos.

## Erros Frequentes

Iniciantes podem cometer o seguinte equívoco.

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

Esse código pode parecer isento de problemas caso se presuma erroneamente que Go adota a herança tradicional. Todavia, o resultado de sua execução é o seguinte.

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

Nesse ponto, o comportamento de Go torna-se simplesmente evidente.

```go
watermelon := apple
```

Esse código de modo algum converte Apple diretamente na classe Watermelon.
Na verdade, watermelon é meramente um pointer para apple.

Ressalta-se novamente neste ponto: **Go não segue o conceito tradicional de herança.**

Escrever código sob tal equívoco acarreta erros críticos, como a criação sem sentido de pointers e a cópia inesperada de funções destinadas a outras structs.

Qual seria, então, um exemplo de código adequado?

## Exemplo Adequado na Linguagem Go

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

Entretanto, também é possível fazer com que Go **aparente** adotar herança.
Trata-se do exemplo de anonymous embedding. Isso é viabilizado ao declarar a struct interna como uma struct sem nome.
Nesse caso, **mesmo utilizando os campos da struct inferior sem especificá-la explicitamente**, o acesso direto permanece possível.
A utilização desse padrão de **promotion** dos campos da struct inferior para a struct superior permite, em determinados casos, aprimorar a legibilidade. Contudo, recomenda-se não utilizá-lo quando for necessário exibir a struct inferior de forma explícita.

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

Neste exemplo, observa-se a seguinte diferença.

```go
w.PrintAll() // Chamada por promotion automática por meio de uma struct sem nome, e não w.Friut.PrintAll()
```

Os pontos essenciais em ambos os exemplos são os seguintes.

- Manter main concisa e organizar as funções por funcionalidade
- Utilizar objetos distintos para structs distintas
- Empregar uma struct interna quando o compartilhamento for necessário

Quais vantagens oferece tal filosofia de programação?

## Vantagens

- Distinção clara entre métodos que requerem compartilhamento e aqueles que não o requerem
- Separação de responsabilidades em structs e métodos individuais
- Código estruturalmente segregado de acordo com a especificação funcional necessária

Inicialmente, a linguagem Go pode parecer pouco familiar por diferir da OOP tradicional; contudo, uma vez assimilada, ela viabiliza uma programação explícita.

## Resumo

- Isolar as responsabilidades
- Dividir detalhadamente em unidades de structs
- Não interpretar os métodos como classes abstratas do Java
- Praticar uma programação explícita e concreta
  A linguagem Go deve ser tratada de forma mais simples, clara e individualizada do que o modelo tradicional de OOP. Em vez de programar de maneira extensiva, convém redigir o código de modo gradual e estruturalmente separado.