---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Por que Go escolheu o retorno explícito de erros e panic-recover em vez do lançamento de exceções try-catch
description: Analisa as limitações da estrutura try-catch que delega a responsabilidade pelo tratamento de exceções ao longo da call stack e explica o design de Go baseado no tratamento explícito de error no ponto de chamada e em panic-recover restrito a estados irrecuperáveis.
language: pt
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go deliberadamente não oferece suporte a `try-catch`, disponibilizando apenas a sintaxe `panic-recover`. Tal decisão tem gerado insatisfação entre inúmeros desenvolvedores habituados ao tratamento de erros por meio de `try-catch`. Qual é, portanto, a razão para a ausência do `try-catch`? A resposta reside no fato de que a estrutura `try-catch` apresenta diversos problemas.

## try-catch-finally

A construção `try-catch` destina-se ao tratamento de situações de erro e exceções passíveis de ocorrer durante a execução de um programa (runtime). Ademais, a cláusula `finally` especifica o código que deve ser executado incondicionalmente, independentemente da ocorrência ou não de uma exceção.

## Tratamento de erros e responsabilidade

Nas décadas de 1980 e 1990, o tratamento de erros era consideravelmente simples. As mensagens de erro resumiam-se a casos como "disquete cheio", "disquete ausente na unidade" ou "sem permissão de escrita no disquete"; nesse período, quando ocorria um erro, os desenvolvedores simplesmente realizavam um `throw` até um ponto centralizado de tratamento para processá-lo de maneira uniforme. Em tal contexto, a estrutura `try-catch` operava de forma eficiente.

Contudo, com o passar do tempo, o cenário alterou-se substancialmente. A lógica de negócios tornou-se complexa, surgiram bancos de dados e transações, passou-se a invocar inúmeras APIs pela rede exigindo a interpretação de diversas mensagens de request e, com o advento da programação concorrente, tornou-se necessário tratar erros em threads distintas da thread principal.

Os erros atingiram um grau de complexidade tal que deixaram de poder ser tratados em um único local, e nenhum ponto isolado tornou-se capaz de assumir a responsabilidade por todos eles. É exatamente nesse contexto que emerge um problema grave no uso de `try-catch`.

## A transferência de responsabilidade no try-catch

Em síntese, `try-catch` constitui um mecanismo por meio do qual a entidade que disparou o erro transfere a responsabilidade pela sua resolução (o tratamento subsequente) a outrem. Esse destinatário pode ser a própria cláusula `catch`, o método pai, o pai do pai do pai... ou qualquer outro nível superior. Em outras palavras, em um cenário no qual o tratamento de erros se torna cada vez mais frequente e complexo, a estratégia adotada pelo `try-catch` equivale a presumir que "alguém resolverá". Observe o código abaixo.

```java
try {
    data = readFile("hello.txt");
    structuredData = parseData(data);
    insertDBStatus(structuredData[1]);
    startHTTPServer(structuredData[2]);
} catch (Exception e) {
    e.printStackTrace();
}
```

O problema do código acima reside no fato de não ficar claro qual entidade é responsável por processar `printStackTrace`, tampouco sendo possível identificar em qual trecho do código o erro ocorreu. Quanto mais lógica for inserida dentro do bloco `try`, mais severo se torna o problema. Paradoxalmente, entretanto, à medida que o desenvolvimento se tornou mais complexo, os desenvolvedores tornaram-se dependentes da construção `try-catch` que transfere responsabilidades, deixaram de refletir sobre o tratamento de erros, tiveram seu senso de responsabilidade diluído e, por fim, perderam de vista a essência do tratamento de erros e exceções. Como, então, Golang solucionou esse problema?

## panic, recover

Uma das vantagens de Go é dispor de diversos mecanismos concebidos para evitar que os desenvolvedores sigam maus caminhos, conduzindo-os a melhores práticas de engenharia. O par `panic-recover` constitui um exemplo emblemático dessa abordagem.
​
À primeira vista, `panic` e `recover` podem parecer indistinguíveis de `try-catch`; contudo, diferem no aspecto fundamental de não delegarem a responsabilidade externamente quando ocorre um problema. Em Go, quando um `panic` é desencadeado, em vez de propagar o valor indefinidamente para o exterior, ele deve ser resolvido no próprio escopo em que ocorreu. Isso atribui ao desenvolvedor a responsabilidade pelo tratamento do erro, induzindo-o a refletir com maior profundidade sobre onde, quem e como deve lidar com a falha. Dessa maneira, garante-se autonomia ao usuário, preservando-se o espaço necessário para deliberação técnica.

Ademais, a escolha terminológica de `panic` mostra-se particularmente acertada: diferentemente de `try-recover`, a própria expressão `panic-recover` impõe ao desenvolvedor a consciência de que o mecanismo deve ser empregado exclusivamente em situações de erro inequívoco, e não em exceções rotineiras. Naturalmente, o desenvolvedor evita o uso abusivo de `recover`, recorrendo a ele somente quando estritamente necessário. Tal disciplina contribui significativamente para a elaboração de código conciso em Go.