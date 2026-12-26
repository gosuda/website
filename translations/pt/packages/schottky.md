---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Codificação de Byte-Keys Zero-Allocation e Preservadora de Ordem para Go'
description: Biblioteca Go zero-allocation que codifica tuplos compostos em byte-keys ordenadas por memcmp, com ordenação independente ASC/DESC, tags de posicionamento de NULL e limites de prefix-scan.
language: pt
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Ao implementar key-value stores e índices de bases de dados baseados em LSM-tree ou B-tree, torna-se frequentemente necessário combinar campos compostos numa única byte-key.

Os formatos de serialização padrão, tais como JSON ou Protocol Buffers, não são concebidos para este propósito, uma vez que as suas saídas de bytes serializadas não preservam a ordem natural de ordenação exigida por comparações byte a byte sem sinal (`bytes.Compare` ou `memcmp`).

Schottky é uma biblioteca Go concebida para codificar tuplos compostos multitipo em byte-keys preservadoras de ordem.

```bash
go get gosuda.org/schottky@latest
```

### Serialização vs. Sort Keys

Garantir uma ordenação byte a byte correta exige abordar vários detalhes de baixo nível relativos à representação de dados:

- **Inteiros**: A codificação padrão em two's complement big-endian compromete a ordem natural devido ao bit de sinal mais significativo. A inversão do bit de sinal é necessária para comparações corretas de bytes sem sinal.
- **Números em ponto flutuante**: Requer ajustes no bit de sinal, ordenação invertida para valores negativos e tratamento consistente de `NaN` e `-0`.
- **Strings de comprimento variável e byte slices**: Os limites de campo devem ser preservados sem comprometer as ordens de ordenação de prefixos.
- **Requisitos de chaves compostas**: Suporte para ordenação ASC/DESC independente por campo, regras desacopladas de NULLS FIRST/LAST, precedência lexicográfica estrita (campos anteriores determinam a ordem) e compatibilidade com prefix scanning.

O Schottky converte cada valor num payload canónico antes de aplicar as tags de presença e a orientação direcional. Para campos DESC, cada byte do payload ASC é invertido bit a bit (`^b`). O posicionamento de NULL é tratado através de tags de presença dedicadas e opera de forma independente da direção de ordenação.

### Utilização Básica

O exemplo seguinte constrói uma chave composta constituída por um Account ID (`ASC, NULLS LAST`) e um Name (`DESC, NULLS FIRST`):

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

O Schottky disponibiliza quatro configurações explícitas de ordem de ordenação:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

O posicionamento de NULL nunca é inferido implicitamente. Se for passado um valor inválido de `Order`, o builder regista `ErrInvalidOrder`, que é devolvido ao invocar `Key()` ou `Err()`.

### Prefix Scanning e Limites de Intervalo

As chaves compostas do Schottky não contêm headers globais, metadados de contagem de campos, type tags ou trailers. Assumindo que o schema é conhecido previamente, as codificações dos campos são simplesmente concatenadas.

Devido a este layout, os bytes codificados dos campos iniciais formam um prefixo válido para range scans. No exemplo acima, `accountPrefix` pode ser utilizado diretamente como filtro de prefixo para percorrer todos os registos em que `Account ID == 42`.

Para calcular o limite superior exclusivo para range scans semiabertos `[prefix, upper)`, utilize `PrefixUpperBound`:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Range scan semiaberto [accountPrefix, upper)
} else {
        // Range scan aberto sem limite superior
}
```

_Nota: `Builder.Len()` deve ser medido em limites de campo bem definidos. O fatiamento no interior do fluxo de bytes interno de um campo produz um prefixo inválido._

### Zero-Allocation e Gestão de Buffers

A geração de chaves é frequentemente executada em caminhos críticos de bases de dados. Para eliminar alocações na heap e a sobrecarga de redimensionamento de buffers, o `Builder` opera estritamente dentro da capacidade do slice fornecido pelo invocador e não efetua realocações internamente.

Se o buffer ficar sem capacidade, `ErrShortBuffer` é registado sem que sejam escritos bytes parciais. As escritas de campos são atómicas e o primeiro erro encontrado é preservado até ser verificado através de `Key()` ou `Err()`. Fornecer capacidade suficiente antecipadamente assegura uma codificação zero-allocation.

Os tamanhos dos buffers podem ser calculados com antecedência recorrendo a funções auxiliares tais como `EncodedBytesSize`, `EncodedStringSize` e `EncodedDecimalSize`, ou através de constantes de tamanho fixo. A chave devolvida referencia diretamente o buffer fornecido, deixando a gestão do ciclo de vida da memória a cargo do invocador.

O `Decoder` funciona de forma simétrica: realiza o empréstimo diretamente da chave de entrada, exige buffers de destino fornecidos pelo invocador para campos de comprimento variável e disponibiliza `Remaining() == 0` para detetar bytes residuais ou incompatibilidades de schema.

### Tipos de Dados Suportados

- **Inteiros**: Signed e Unsigned (8-bit a 64-bit), `Int128`
- **Ponto Flutuante e Numéricos**: `Float32`, `Float64`, Decimal Text
- **Tipos Básicos**: Binary String, Byte Slice, Boolean, Enum Rank
- **Data e Hora**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Rede e Identificadores**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Estruturas Compostas**: Nested Tuples, Ranges e codificações estruturais brutas
- **Collation**: Unicode Collation Keys e tokens canónicos externos

O mapeamento de tipos SQL está alinhado com as regras de ordenação B-tree do PostgreSQL 18. Os tipos dependentes de catálogos de bases de dados ou do estado interno do motor são tratados mediante a passagem de tokens canónicos externos.

### String Collation

`Builder.String` adota por predefinição a ordem binária bruta UTF-8. Para ordenação sensível ao locale, o Schottky disponibiliza um `Collator` imutável e seguro para concorrência:

- **Deterministic Collation**: Codifica a collation key juntamente com os bytes UTF-8 brutos para fornecer um critério de desempate quando os pesos de collation são idênticos.
- **Nondeterministic Collation**: Trata strings equivalentes segundo a collation como idênticas, omitindo o critério de desempate em bytes brutos.

As versões de Unicode e do perfil devem ser monitorizadas no schema de metadados. Caso os fornecedores de collation ou as definições do perfil sejam alterados, as chaves existentes têm de ser reconstruídas.

### Gestão de Schema

Uma vez que as chaves do Schottky são sequências de bytes brutas e sem header, a camada de schema deve registar:

1. A sequência de campos e os tipos de dados.
2. As direções de ordenação (`ASC`/`DESC`) e a ordenação de NULL (`NULLS FIRST`/`LAST`).
3. As regras de string collation e de normalização.
4. As versões do Schottky e do perfil de Collation.

Comparar chaves geradas com schemas diferentes ou descodificar perante um schema incompatível compromete as garantias de ordenação.

### Desempenho e Ligações

No Go 1.27+, a aceleração experimental SIMD portável pode ser ativada utilizando `GOEXPERIMENT=simd`. Os caminhos escalar e SIMD produzem chaves idênticas byte a byte.

- **Repositório GitHub**: https://github.com/gosuda/schottky
- **Especificação de Key Layout**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **Guia de Mapeamento de Tipos SQL**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Referência da API Go**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md
