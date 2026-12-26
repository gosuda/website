---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: O Vibrant Bitmap
description: Desde o conceito de índice bitmap em bancos de dados até os princípios de funcionamento do Roaring Bitmap e sua utilização na linguagem Go. Explora a otimização de bitmap para o processamento eficiente de grandes conjuntos de dados.
language: pt
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## O que é um bitmap?

> Aqui, o bitmap é um tipo de índice. Caso tenha acessado pensando em computação gráfica, pode clicar em voltar.

### Conceito básico

O bitmap é uma forma de técnica de indexação de bancos de dados. Ele representa os valores de uma coluna específica como um elemento ou forma de um array ou vetor de bits, em que cada bit indica se um determinado valor dessa coluna está presente ou não. Portanto, a forma mais básica consiste em atribuir um índice de bit para cada row e representar sua existência por meio de 0 e 1.

Por exemplo, suponhamos que exista uma tabela com uma coluna de gênero. Consideremos que essa tabela possua 5 rows e que os valores da coluna de gênero sejam os seguintes:

1. Masculino
2. Feminino
3. Masculino
4. Feminino
5. Outro

Nesse caso, o índice bitmap para a coluna de gênero pode ser representado da seguinte maneira:

- Masculino: 10100
- Feminino: 01010
- Outro: 00001

### Onde isso é realmente utilizado

Sendo assim, todos devem pensar que isso não serve apenas para representar aquilo. Para utilizar o índice bitmap de maneira adequada, consideremos o seguinte caso.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Suponhamos que esta tabela contenha 1.000.000 de rows. E consideremos que executemos a seguinte query.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Esta query busca as rows em que ambas as colunas active e sex são TRUE. Então, como método mais rápido para encontrar as rows que satisfazem a condição de ambas as colunas serem TRUE, poderá ser utilizada a operação de bit and.

- Suponhamos que o índice bitmap para a coluna active seja `1100110011...` (um array de 1.000.000 de bits) previamente indexado, e
- que o índice bitmap para a coluna sex seja `1010101010...` (um array de 1.000.000 de bits) previamente indexado.

Dessa forma, ao realizar a operação de bit and nos dois índices bitmap, é possível encontrar rapidamente as rows em que ambas as colunas são TRUE. Por se tratar de uma simples operação bit a bit, os resultados poderão ser obtidos de forma muito mais rápida do que em outros scans de índice.

### Trade-off

Embora o índice bitmap possa ser extremamente eficiente, existem alguns trade-offs. Há muitas outras desvantagens, mas por ora abordaremos apenas uma.

O índice bitmap é mais adequado para baixa cardinalidade (isto é, quando o número de valores possíveis em uma coluna é pequeno). A utilização de um índice bitmap em uma coluna de alta cardinalidade pode fazer com que o bitmap se torne excessivamente grande.

Quando um índice bitmap é utilizado em uma coluna de alta cardinalidade, é necessário criar um bitmap separado para cada valor distinto, o que pode demandar muito espaço de armazenamento. Por exemplo, se uma coluna possuir 1.000.000 de valores distintos, será necessário gerar 1.000.000 de bitmaps, o que pode ser extremamente ineficiente.

## Por isso, nós

Em substituição ao bitmap oriundo de alta cardinalidade, podemos utilizar algo denominado Roaring Bitmap. O Roaring Bitmap possui diversas características, mas sua maior filosofia fundamental e característica consiste em `selecionar dinamicamente o método de armazenamento mais adequado conforme a densidade dos dados, maximizando tanto a taxa de compressão quanto a velocidade de operação`.

### Conceitos básicos do Roaring Bitmap

#### Indexação em dois níveis

Para armazenar um único número inteiro, o Roaring Bitmap passa primeiramente pelas duas etapas a seguir. Embora se denomine indexação em dois níveis, pode-se simplesmente considerá-la como um array bidimensional.

- Extração dos 16 bits superiores: extraem-se os 16 bits superiores do número inteiro e utilizam-se como índice. Isso se torna o índice do array externo em um array bidimensional com comprimento total de 65536. Esse array armazena o endereço do container que será descrito adiante.
- Extração dos 16 bits inferiores: extraem-se os 16 bits inferiores do número inteiro e utilizam-se como a posição dentro do container.

#### Container

Este container corresponde ao array interno do array bidimensional recém-analogado. Contudo, diferentemente dos 16 bits superiores, a estrutura interna deste container varia conforme a quantidade de dados nele contidos. O Roaring Bitmap suporta os 3 containers a seguir.

- Array Container: este container é utilizado quando há poucos dados armazenados internamente. Especificamente, é utilizado ao armazenar 4096 elementos ou menos. Este container é implementado simplesmente como um array ordenado de números inteiros. É possível localizar elementos por meio de binary search.
- Bitmap Container: este container é utilizado quando há muitos dados armazenados internamente. Especificamente, é utilizado ao armazenar mais de 4096 elementos. Este container é implementado como um bitmap de 65536 bits (8192 bytes). Cada bit indica se o número inteiro daquela posição está presente ou não.
- Run Container: este container é utilizado ao armazenar intervalos contínuos de números inteiros. Por exemplo, é eficiente para armazenar números inteiros consecutivos como 1, 2, 3, 4, 5. Este container é implementado como uma lista de pares (valor inicial, comprimento). E se todos estiverem presentes? Como isso significa que tudo está presente do início ao fim, basta armazenar apenas um único par (0, 65536).

Essa abordagem permite que o Roaring Bitmap utilize a memória de maneira extremamente eficiente e ofereça desempenho ideal para variadas densidades de dados.

### Funcionalidades do Roaring Bitmap

#### Funcionalidades básicas

O Roaring Bitmap oferece as seguintes funcionalidades básicas.

- Inserção: adiciona um novo número inteiro ao bitmap. Nesse processo, pode-se selecionar o container adequado ou converter o container conforme necessário.
- Remoção: remove um número inteiro existente do bitmap. Nesse processo também é realizado o tratamento adequado de acordo com o estado do container.
- Busca: verifica se um determinado número inteiro está presente no bitmap. Esse processo é executado de forma muito rápida.

#### Operações de conjunto

O Roaring Bitmap também suporta as seguintes operações de conjunto.

- União (Union): gera um novo bitmap contendo todos os elementos de ambos os bitmaps.
- Interseção (Intersection): gera um novo bitmap contendo apenas os elementos presentes em ambos os bitmaps.
- Diferença simétrica (Symmetric Difference): gera um novo bitmap contendo os elementos presentes em apenas um dos dois bitmaps.

Essas operações são otimizadas de acordo com o tipo de container do bitmap e são executadas de forma extremamente rápida.

### Na linguagem Go

Na linguagem Go, é possível utilizar facilmente o Roaring Bitmap por meio do pacote `github.com/RoaringBitmap/roaring`. Este pacote oferece todas as funcionalidades do Roaring Bitmap e é otimizado para as características da linguagem Go.

#### Instalação

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Exemplo de uso

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Inicializa com 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Inicializa com 2, 4, 6, 8, 12

	b1.Add(5)  // Adiciona 5
	b2.Add(10) // Adiciona 10

	b2.Remove(12) // Remove 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Como a operação de bitmap altera o original, cria-se um clone para utilização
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

Como principais funcionalidades que não apareceram no código de exemplo acima:

- `Contains(x uint32) bool`: verifica se um determinado valor está presente no bitmap
- `GetCardinality() uint64`: retorna o número de elementos contidos no bitmap
- `Rank(x uint32) uint64`: retorna o número de elementos menores ou iguais a um determinado valor
- `ToBytes() ([]byte, error)`: serializa o bitmap em um slice de bytes
- `FromBytes(data []byte) error`: restaura o bitmap a partir de um slice de bytes
- `Clone() *Bitmap`: gera um clone do bitmap
- `Clear()`: inicializa o bitmap
- `NextValue(x uint32) int64`: retorna o próximo elemento maior ou igual a x
- `PreviousValue(x uint32) int64`: menor ou
- `Maximum() uint32`: retorna o maior elemento do bitmap
- `Minimum() uint32`: retorna o menor elemento do bitmap

Existem tais funcionalidades. Para mais detalhes, consulte a [documentação oficial](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

A propósito, o pacote roaring inclui internamente um pacote que suporta não apenas uint32, mas também uint64. Como oferece uma interface quase idêntica, pode ser substituído e utilizado imediatamente.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Inicializa com 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Inicializa com 2, 4, 6, 8, 12

	b1.Add(5)  // Adiciona 5
	b2.Add(10) // Adiciona 10

	b2.Remove(12) // Remove 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Como a operação de bitmap altera o original, cria-se um clone para utilização
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Conclusão

O Roaring Bitmap é uma ferramenta poderosa capaz de armazenar e manipular de forma eficiente conjuntos de números inteiros de alta cardinalidade. Na linguagem Go, ao utilizar o pacote `github.com/RoaringBitmap/roaring`, é possível empregar facilmente todas as funcionalidades do Roaring Bitmap. Este pacote maximiza o uso de memória e o desempenho por meio de diversos tipos de container e operações otimizadas. É possível implementar processamento eficiente de dados utilizando o Roaring Bitmap em diversas áreas, como indexação de bancos de dados, análise de logs e cálculos estatísticos.

O Roaring Bitmap apresenta desempenho elevado especialmente em grandes conjuntos de dados e pode ser utilizado de forma útil em diversas aplicações. Combinado à sintaxe concisa e eficiente da linguagem Go, o Roaring Bitmap oferece uma ferramenta poderosa aos desenvolvedores. Espera-se que, no futuro, juntamente com a evolução do Roaring Bitmap, ainda mais funcionalidades e otimizações sejam realizadas.

> Por que fiz isso? Para indexação por tag e operações rápidas de união em bancos de dados de séries temporais.