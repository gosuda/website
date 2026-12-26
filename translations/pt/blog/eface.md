---
id: 548504c5a0b4857763527603f3e1059e
author: snowmerak
title: Any não é Any, mas Any é Any
description: Analisa detalhadamente o tipo `any` da linguagem Go e a estrutura interna `EFace`, explicando métodos de tratamento dinâmico de tipos mediante o pacote `reflect`, type assertion e type switch.
language: pt
date: 2025-09-30T15:12:53.689280321Z
path: /blog/posts/any-is-not-any-but-any-is-any-z6161856d
category: language
---

## Any

Na linguagem Go, o tipo any constitui um alias para a interface `interface{}`, uma interface notável capaz de armazenar qualquer tipo. Em outras palavras, qualquer tipo pode ser atribuído a uma variável do tipo any.

```go
var a any
a = 42          // int
a = "hello"     // string
a = true        // bool
a = 3.14        // float64
```

Dessa forma, o tipo any permite armazenar valores de diversos tipos, possibilitando a escrita de código flexível. Contudo, existem alguns aspectos aos quais se deve atentar ao utilizar o tipo any.

### Type Assertion

Para utilizar o valor efetivo contido em uma variável do tipo any, deve-se empregar a type assertion. A type assertion desempenha a função de informar ao compilador que uma variável do tipo any pertence a um tipo específico.

```go
var a any = "hello"
str, ok := a.(string)
if ok {
    fmt.Println("String value:", str)
} else {
    fmt.Println("Not a string")
}
```

No exemplo acima, `a.(string)` assevera que `a` é do tipo string. Caso `a` não seja do tipo string, `ok` assume o valor false, prevenindo a ocorrência de panic no programa.

### Type Switch

O type switch permite executar diferentes ações conforme o tipo efetivo de uma variável do tipo any. Isso mostra-se particularmente útil quando é necessário tratar múltiplos tipos.

```go
var a any = 42
switch v := a.(type) {
case int:
    fmt.Println("Integer:", v)
case string:
    fmt.Println("String:", v)
case bool:
    fmt.Println("Boolean:", v)
default:
    fmt.Println("Unknown type")
}
```

No exemplo acima, `a.(type)` inspeciona o tipo efetivo de `a` e executa o caso correspondente a esse tipo.

### Reflection

Ao utilizar o pacote reflect da linguagem Go, é possível inspecionar e manipular dinamicamente, em runtime, o tipo e o valor de uma variável do tipo any. Isso é útil ao lidar com estruturas de dados complexas.

```go
import (
    "fmt"
    "reflect"
)

var a any = 3.14
v := reflect.ValueOf(a)
fmt.Println("Type:", v.Type())
fmt.Println("Value:", v.Float())
```

No exemplo acima, utiliza-se o pacote reflect para verificar em runtime o tipo e o valor de `a`.

## EFace

Na linguagem Go, as interfaces dividem-se em duas formas principais: EFace (Empty Interface) e IFace (Interface with Methods). Dentre elas, EFace corresponde exatamente ao conceito do tipo any abordado até o momento.

### Estrutura

Visto que EFace é uma struct especial existente apenas no interior do runtime da linguagem Go, será criado aqui um mimic para tratá-la.

```go
type runtimeTypeMimic struct {
	Size_       uintptr
	PtrBytes    uintptr // número de bytes (de prefixo) no tipo que podem conter pointers
	Hash        uint32  // hash do tipo; evita computação em hash tables
	TFlag       uint8   // flags de informação adicional do tipo
	Align_      uint8   // alinhamento da variável com este tipo
	FieldAlign_ uint8   // alinhamento do campo de struct com este tipo
	Kind_       uint8   // enumeração para C
	Equal       func(unsafe.Pointer, unsafe.Pointer) bool
	GCData      *byte
	Str         int32 // forma em string
	PtrToThis   int32 // tipo para pointer a este tipo; pode ser zero
}

type eFaceMimic struct {
	Type *runtimeTypeMimic
	Data unsafe.Pointer
}
```

A EFace possui dois campos:

- `Type`: um pointer que contém os metadados referentes ao tipo efetivo do valor.
- `Data`: um pointer que contém o valor efetivo.

Ademais, internamente, a EFace gerencia as informações de tipo por meio da struct `runtimeType`. Essa struct abrange diversos metadados, tais como o tamanho, o alinhamento e o valor de hash do tipo.

Os elementos nos quais se deve concentrar atenção nesse contexto são os campos `Kind_`, `Hash` e `Equal`. O campo `Kind_` indica a categoria do tipo, enquanto `Hash` e `Equal` são empregados em hash tables para comparar tipos e calcular valores de hash.

### Encapsulamento

A seguir, encapsula-se essa EFace de modo a permitir a utilização dessa técnica avançada com maior conveniência.

```go
type TypeInfo struct {
	Hash  uint32
	TFlag uint8
	Kind  uint8
	Equal func(unsafe.Pointer, unsafe.Pointer) bool
	This  unsafe.Pointer
}

func GetTypeInfo(v any) TypeInfo {
	eface := *(*eFaceMimic)(unsafe.Pointer(&v))
	return TypeInfo{
		Hash:  eface.Type.Hash,
		TFlag: eface.Type.TFlag,
		Kind:  eface.Type.Kind_,
		Equal: eface.Type.Equal,
		This:  eface.Data,
	}
}
```

A função acima recebe uma variável do tipo any, extrai a struct EFace interna, obtém dela as informações de tipo e as retorna como uma struct `TypeInfo`. Por meio dessa `TypeInfo`, é possível acessar facilmente o valor de hash, a categoria e a função de comparação do tipo.

### Utilização

A utilização é extremamente simples. Basta passar uma variável do tipo any para a função `GetTypeInfo`.

```go
func main() {
	i := 42
	eface := GetTypeInfo(i)
	fmt.Printf("%+v\n", eface)

	f := 3.14
	eface2 := GetTypeInfo(f)
	fmt.Printf("%+v\n", eface2)

	// Compara os dois valores utilizando a função Equal obtida da informação de tipo
	log.Println(eface.Equal(eface.This, eface.This))
	log.Println(eface2.Equal(eface2.This, eface2.This))
	log.Println(eface2.Equal(eface.This, eface2.This))
	log.Println(eface.Equal(eface2.This, eface.This))
}
```

No exemplo acima, um valor inteiro e um valor de ponto flutuante são passados para a função `GetTypeInfo`, exibindo-se as respectivas informações de tipo e comparando-se os valores por meio da função `Equal`. Dessa maneira, é possível obter informações de tipo e realizar comparações de tipos com maior rapidez.

Adicionalmente, essa abordagem pode ser aplicada de modo idêntico a structs, pointers e interfaces, além de solucionar o problema frequentemente encontrado do typed nil. Isso ocorre porque `Hash` estará atribuído caso haja um tipo presente, ao passo que `This` será 0 se for nil.

## Conclusão

A EFace desempenha atualmente um papel fundamental no tratamento do tipo any na linguagem Go. Por meio dela, é possível processar valores de diversos tipos de maneira flexível e ágil, bem como obter e empregar informações de tipo detalhadas. Contudo, trata-se de um recurso interno oculto no runtime, sujeito a alterações na especificação da linguagem, razão pela qual deve ser utilizado com cautela.
