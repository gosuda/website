---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Análise das alterações de comportamento do encoding/json/v2 no Go 1.25 e da camada de compatibilidade com a v1
description: Compara o case-sensitive matching, as alterações semânticas de omitempty/omitzero, a serialização de slices/maps nil e as opções do encoding/json/v2 introduzido como funcionalidade experimental no Go 1.25 (goexperiment.jsonv2).
language: pt
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

A v2 do package `encoding/json` do Go é uma nova implementação destinada a corrigir diversas deficiências da v1 existente (falta de consistência, comportamentos inesperados e problemas de desempenho). Trata-se de uma funcionalidade experimental ativada por meio da build tag `goexperiment.jsonv2`.

O ponto mais importante é que, **quando a v2 está ativada, a v1 opera como uma camada de compatibilidade que emula o comportamento da v1 sobre a implementação da v2**. Isso é realizado por meio da função `DefaultOptionsV1()` presente no arquivo `v2_v1.go`. Em outras palavras, a v2 oferece opções capazes de reproduzir integralmente o comportamento da v1 e, simultaneamente, apresenta um novo comportamento padrão mais rigoroso e previsível.

Os principais objetivos da v2 são os seguintes.

1. **Aprimoramento da precisão e da previsibilidade**: reduz comportamentos inesperados ao aplicar, por padrão, regras mais rigorosas (por exemplo, diferenciação entre maiúsculas e minúsculas e proibição de chaves duplicadas).
2. **Melhoria de desempenho**: a eficiência foi elevada mediante a reestruturação do motor de parsing e encoding.
3. **Ampliação da flexibilidade e do controle**: introduz um sistema detalhado de opções para permitir que os desenvolvedores controlem minuciosamente o modo de processamento de JSON.

---

## Principais diferenças semânticas e de comportamento

Com foco no arquivo `v2_test.go`, as diferenças de comportamento entre a v1 e a v2 foram organizadas por tópico.

### 1. Correspondência de nomes de campos (diferenciação entre maiúsculas e minúsculas)

- **Comportamento na v1**: ao realizar o unmarshaling de membros de objetos JSON para campos de uma struct em Go, a correspondência **ignora maiúsculas e minúsculas (case-insensitive)**. Tanto `"FirstName"` quanto `"firstname"` são mapeados para o campo `FirstName`.
- **Comportamento na v2**: por padrão, **diferencia maiúsculas e minúsculas (case-sensitive)**, mapeando apenas os campos que correspondem exatamente.
- **Motivo da alteração**: a correspondência case-insensitive pode causar comportamentos inesperados e provocar degradação de desempenho ao processar campos não correspondentes. A v2 adotou como padrão um comportamento mais claro e previsível.
- **Opções relacionadas**: na v2, é possível habilitar explicitamente a opção case-insensitive por campo usando a tag option `json:"...,case:ignore"`, ou aplicar globalmente a opção `json.MatchCaseInsensitiveNames(true)`.

### 2. Alteração no significado da tag option `omitempty`

- **Comportamento na v1**: omite o campo com base no "estado vazio (empty)" do valor em Go. Nesse contexto, "estado vazio" significa `false`, `0`, ponteiros/interfaces `nil` e arrays/slices/maps/strings de comprimento 0.
- **Comportamento na v2**: omite o campo com base no "estado vazio" do valor JSON codificado. Isto é, o campo é omitido caso seja codificado como `null`, `""`, `{}` ou `[]`.
- **Motivo da alteração**: a definição da v1 é dependente do sistema de tipos do Go. A v2 baseia-se no sistema de tipos do JSON, proporcionando um comportamento mais consistente. Por exemplo, na v1, o valor `false` do tipo `bool` é omitido, mas na v2 `false` é um valor JSON não vazio e, portanto, não é omitido. A v2 adicionou a opção `omitzero` para substituir o comportamento pelo qual o `omitempty` da v1 era aplicado a `0` ou `false`.
- **Opções relacionadas**: caso se deseje o mesmo comportamento da v1 na v2, utiliza-se a opção `json.OmitEmptyWithLegacyDefinition(true)`.

### 3. Alteração no comportamento da tag option `string`

- **Comportamento na v1**: aplica-se a campos de tipos numéricos, booleanos e de string. Codifica o respectivo valor novamente dentro de uma string JSON (por exemplo: `int(42)` -> `"42"`). Não se aplica recursivamente a valores internos de tipos compostos (slices, maps etc.).
- **Comportamento na v2**: **aplica-se apenas a tipos numéricos** e de forma recursiva. Ou seja, todos os números no interior de um slice, como `[]int`, também são codificados como strings JSON.
- **Motivo da alteração**: o principal propósito da opção `string` é representar números como strings a fim de evitar perda de precisão em inteiros de 64 bits. O comportamento da v1 era limitado e carecia de consistência. A v2 concentrou-se nessa finalidade essencial e estendeu o comportamento recursivamente, tornando-o mais útil.
- **Opções relacionadas**: é possível emular o comportamento da v1 por meio da opção `json.StringifyWithLegacySemantics(true)`.

### 4. Marshaling de slices e maps `nil`

- **Comportamento na v1**: slices `nil` e maps `nil` são serializados (marshaled) como `null`.
- **Comportamento na v2**: por padrão, slices `nil` são serializados como `[]` (array vazio) e maps `nil` como `{}` (objeto vazio).
- **Motivo da alteração**: `nil` é um detalhe de implementação da linguagem Go, não sendo desejável expô-lo no formato JSON, que é independente de linguagem. As representações `[]` e `{}`, que indicam coleções vazias, são mais universais.
- **Opções relacionadas**: na v2, é possível realizar o marshaling como `null`, assim como na v1, mediante as opções `json.FormatNilSliceAsNull(true)` ou `json.FormatNilMapAsNull(true)`.

### 5. Unmarshaling de arrays

- **Comportamento na v1**: ao realizar o unmarshaling para um array do Go (`[N]T`), nenhum erro é gerado mesmo que o comprimento do array JSON difira do comprimento do array Go. Se for menor, o espaço restante é preenchido com zero values; se for maior, os elementos excedentes são descartados.
- **Comportamento na v2**: o comprimento do array JSON deve **corresponder exatamente** ao comprimento do array Go. Caso contrário, ocorre um erro.
- **Motivo da alteração**: no Go, o comprimento de um array de tamanho fixo frequentemente possui significado relevante. O comportamento da v1 pode provocar perda silenciosa de dados. A v2 elevou a precisão por meio de uma regra mais rigorosa.
- **Opções relacionadas**: é possível emular o comportamento da v1 utilizando a opção `json.UnmarshalArrayFromAnyLength(true)`.

### 6. Tratamento de `time.Duration`

- **Comportamento na v1**: `time.Duration` é tratado internamente como `int64` e codificado como um número JSON em nanossegundos.
- **Comportamento na v2**: utiliza o método `time.Duration.String()` para codificá-lo como uma string JSON em formatos como `"1h2m3s"`.
- **Motivo da alteração**: nanossegundos numéricos apresentam baixa legibilidade, sendo mais útil a representação padrão em string de `time.Duration`.
- **Opções relacionadas**: pode-se utilizar o comportamento da v1 por meio da tag option `json:",format:nano"` ou da opção `json.FormatTimeWithLegacySemantics(true)`.

### 7. Tratamento de UTF-8 inválido

- **Comportamento na v1**: se houver bytes UTF-8 inválidos em uma string durante o marshaling/unmarshaling, eles são **silenciosamente substituídos** pelo caractere de substituição Unicode (`\uFFFD`).
- **Comportamento na v2**: por padrão, ao encontrar UTF-8 inválido, **retorna um erro**.
- **Motivo da alteração**: prevenir a corrupção silenciosa de dados e seguir um padrão JSON mais rigoroso (RFC 7493).
- **Opções relacionadas**: é possível emular o comportamento da v1 mediante a opção `jsontext.AllowInvalidUTF8(true)`.

### 8. Tratamento de nomes de membros duplicados em objetos

- **Comportamento na v1**: permite a ocorrência duplicada de membros com o mesmo nome dentro de um objeto JSON. O último valor encontrado sobrescreve os anteriores.
- **Comportamento na v2**: por padrão, se houver nomes de membros duplicados, **retorna um erro**.
- **Motivo da alteração**: o padrão RFC 8259 não define o comportamento para nomes duplicados, o que pode resultar em comportamentos distintos entre implementações e originar vulnerabilidades de segurança. A v2 os rejeita explicitamente, elevando a precisão e a segurança.
- **Opções relacionadas**: é possível emular o comportamento da v1 por meio da opção `jsontext.AllowDuplicateNames(true)`.

---

## Diferenças de implementação e arquitetura

- **v1**: depende fortemente do `decodeState` em `decode.go` e de uma state machine escrita manualmente em `scanner.go`. Trata-se de uma estrutura monolítica na qual a lógica de parsing e a análise semântica estão fortemente acopladas.
- **v2**: possui uma arquitetura mais modular.
  - **`encoding/json/jsontext`**: fornece um tokenizador (`Decoder`) e um codificador (`Encoder`) JSON de baixo nível e alto desempenho. Esse package concentra-se exclusivamente nos aspectos sintáticos (syntax) do JSON.
  - **`encoding/json/v2`**: com base em `jsontext`, processa a conversão semântica (semantic) entre tipos Go e valores JSON.
  - Por meio dessa separação, a análise sintática e a análise semântica foram desacopladas, aprimorando a clareza do código e o desempenho.

---

## Novas APIs e funcionalidades da v2

A v2 oferece recursos de controle altamente flexíveis por meio do sistema `json.Options`.

- **`json.Options`**: conjunto de opções que modificam o comportamento de marshaling/unmarshaling.
- **`json.JoinOptions(...)`**: combina múltiplas opções em uma única.
- **`WithMarshalers` / `WithUnmarshalers`**: funcionalidade robusta que permite injetar lógica de serialização/desserialização para tipos específicos sem a necessidade de implementar as interfaces `Marshaler`/`Unmarshaler`. Isso é especialmente útil ao lidar com tipos de packages externos.
- **Novas opções**: tornou-se possível controlar diversos comportamentos que não eram viáveis na v1, como `RejectUnknownMembers`, `Deterministic(false)` e `FormatNilSliceAsNull`.

---

## Conclusão

O `encoding/json` v2 é uma implementação moderna que, com base na experiência da v1, aprimora significativamente a **precisão, o desempenho e a flexibilidade**. Embora o comportamento padrão tenha se tornado mais rigoroso, o sofisticado sistema de `Options` oferece suporte integral a todos os comportamentos da v1, permitindo adotar gradualmente as vantagens da v2 enquanto se mantém a compatibilidade com o código existente.

- Para **novos projetos**, recomenda-se utilizar a v2 como padrão.
- Em **projetos existentes**, pode-se manter o uso de `jsonv1` ou adotar a estratégia de migrar para `jsonv2` e introduzir progressivamente o comportamento mais rigoroso da v2 por meio de `DefaultOptionsV1()`.
