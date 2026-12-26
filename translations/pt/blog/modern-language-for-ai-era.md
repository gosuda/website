---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Comparação do design de linguagens em ambientes de geração de código por LLM: custo de abstração e explicitude do Go'
description: Analisa as razões pelas quais o polimorfismo orientado a objetos, o syntactic sugar e as árvores de módulos complexas elevam o custo de inferência de context em LLMs, e aborda os motivos pelos quais o Go, dotado de fluxo de controle explícito e sintaxe simples, é vantajoso para a geração de código por IA.
language: pt
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Linguagens Modernas

Uma linguagem moderna refere-se a uma linguagem que oferece maior produtividade, estabilidade, segurança e manutenibilidade em comparação às linguagens do passado. Tais linguagens incorporam ativamente técnicas e conceitos recentes, proporcionando aos desenvolvedores ferramentas de desenvolvimento mais eficientes e seguras. Entre os exemplos representativos de linguagens modernas encontram-se Java, Rust, Python, TypeScript, entre outras, as quais apresentam as seguintes características.

### 1. Design Orientado a Objetos ( OOP )

A maioria das linguagens modernas foi projetada com base em conceitos orientados a objetos. A orientação a objetos oferece suporte a princípios como encapsulamento, herança e polimorfismo, tornando a estrutura do programa clara e flexível ao dividir sistemas complexos em pequenas unidades de objetos e gerenciá-los. Isso é particularmente eficaz no desenvolvimento de software em larga escala, permitindo controlar os custos e o esforço de desenvolvimento, bem como reduzir problemas que possam surgir durante a manutenção.

### 2. Syntactic Sugar e Expressões

As linguagens modernas fornecem diversos recursos de syntactic sugar e sintaxe baseada em expressões com o intuito de aumentar a legibilidade do código e a produtividade no desenvolvimento. Funcionalidades como operadores ternários, lambda expressions e pattern matching reduzem o código boilerplate, tornam o código previsível e elevam a produtividade do desenvolvedor.

### 3. Sistema de Módulos

As linguagens modernas permitem separar e gerenciar o programa em múltiplas unidades por meio de um sistema de módulos. Isso facilita a reutilização de código e o gerenciamento de dependências, tornando a manutenção mais simples mesmo à medida que a escala do projeto cresce. Entre os exemplos representativos figuram o Maven/Gradle do Java, o Cargo do Rust e o npm/yarn do TypeScript.

### 4. Linguagem Intermediária e Máquina Virtual

As linguagens modernas adotam linguagens intermediárias e máquinas virtuais visando à independência de plataforma, otimização de desempenho e segurança. Exemplos representativos incluem JVM, LLVM, WASM, GraalVM, entre outros.

## Desenvolvimento na Era da IA e Limitações das Linguagens Modernas

As linguagens modernas surgiram sob a premissa de que seres humanos escrevem a maior parte do código. Naturalmente, o propósito das linguagens modernas consiste em reduzir tarefas repetitivas, aumentar a produtividade e implementar efetivamente softwares de grande porte por meio de estruturas que permitam a colaboração entre desenvolvedores. Contudo, na era da IA, essa premissa vem ruindo progressivamente. Ferramentas baseadas em IA, como Copilot e Cody, estão automatizando grande parte da escrita de código, e o volume de código que um único desenvolvedor consegue produzir está aumentando de forma exponencial. Em decorrência disso, características das linguagens modernas que no passado eram percebidas como vantagens estão se transformando gradualmente em desvantagens obsoletas.

### Design Orientado a Objetos

A IA é capaz de analisar de forma rápida e precisa estruturas nas quais todas as informações estão explícitas dentro de uma única função ou módulo. Por outro lado, à medida que o context aumenta, o intervalo a ser inferido expande-se, o que reduz a produtividade e a precisão da IA. Códigos escritos em OOP dispersam a lógica por múltiplos objetos em vez de gerenciá-la em um único local, o que, consequentemente, exige mais context por parte da IA. Observe o código abaixo.

```java
public class AnimalHandler {
    public void handle(Animal animal) {
        animal.speak();
    }
}

public class Main {
    public static void main(String[] args) {
        AnimalHandler handler = new AnimalHandler();

        Animal a1 = new Dog();
        Animal a2 = new Cat();
        Animal a3 = new Horse();

        handler.handle(a1);
        handler.handle(a2);
        handler.handle(a3);
    }
}
```

No código acima, a IA precisa repetir as seguintes inferências para saber qual comportamento o método speak() executará de fato

1. De qual classe concreta animal é uma instância?
2. Onde está definido o método speak() sobrescrito nessa classe?
3. Onde estão as definições das classes Dog e Cat, e qual é o comportamento interno delas?
4. Não há possibilidade de as classes Dog e Cat serem sobrescritas por outra classe?

Tais informações não estão reunidas em um único arquivo ou em uma única função, sendo possível compreendê-las apenas seguindo as relações entre os arquivos de classe e a hierarquia de herança. Além disso, elementos determinados em runtime, como reflection ou dynamic loading, assemelham-se a uma caixa-preta sob a perspectiva da IA, tornando a análise praticamente impossível.

### Syntactic Sugar e Expressões

A IA prefere comportamentos explícitos a comportamentos implícitos, e prefere combinar estruturas simples para construir uma única resposta correta em vez de utilizar estruturas complexas. Em contrapartida, o syntactic sugar permite diversas formas de expressão, embora seu comportamento interno seja frequentemente idêntico ou semelhante. A IA precisa aprender individualmente o significado dessas variadas expressões, o que pode dificultar a determinação de prioridades quanto à sintaxe a ser recomendada em determinadas situações.

### Linguagem Intermediária e Máquina Virtual

A IA é treinada majoritariamente com base em código-fonte. Por outro lado, na linguagem intermediária (bytecode), significados como nomes de variáveis são removidos durante o processo de compilação, exigindo que a máquina virtual os reinterprete no momento da execução. Essa é uma tarefa extremamente difícil para a IA compreender ou converter. Por exemplo, é possível solicitar à IA a conversão de TypeScript para Go, porém converter o bytecode da V8 engine em bytecode da JVM ou em código de máquina é praticamente impossível.

## A Verdadeira Linguagem Moderna da Era da IA

Por meio do conteúdo exposto, podemos concluir que as características das linguagens modernas são, na realidade, elementos obsoletos e inadequados para a era da IA. Sendo assim, qual linguagem pode se tornar a linguagem moderna mais adequada para a era da IA? É possível obter pistas a partir dos elementos que as linguagens modernas do passado rejeitaram. A linguagem moderna da era da IA

1. Deve possuir sintaxe explícita e fluxo natural.
2. Deve afastar-se de estruturas OOP excessivas e adotar uma estrutura plana e simples.
3. Deve construir múltiplas funcionalidades utilizando apenas um conjunto limitado de palavras-chave básicas, em vez de syntactic sugar desnecessário ou padrões implícitos.
4. Deve contar com um sistema de build simples e previsível, em vez de um sistema de build complexo.

A linguagem que mais se alinha a esses critérios é Golang. A linguagem Go foi projetada para permitir a implementação da maioria das funcionalidades práticas apenas com um conjunto mínimo de palavras-chave essenciais e combinações sintáticas simples, eliminando rigorosamente abstrações desnecessárias e comportamentos implícitos. Trata-se de uma estrutura vantajosa não apenas para os desenvolvedores, mas também para que a IA interprete e gere código.

Dessa forma, as características do Go, que buscam uma estrutura previsível e plana, fluxo explícito e sintaxe consistente, adequam-se melhor a um ambiente de desenvolvimento com participação ativa da IA, diferentemente das linguagens modernas existentes, projetadas tendo o desenvolvedor humano como referência. A filosofia de design conservadora do Go, que outrora foi considerada obsoleta, torna-se, na verdade, a escolha mais avançada na era da IA.