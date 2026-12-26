---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: "A pausa para uma xícara de chá verde que o runtime do Go lhe tomará: GreenTea GC"
description: O novo GreenTea GC do Go aprimora o desempenho ao elevar a eficiência do GC para pequenos objetos com base em memory spans. Examinamos as limitações do GC existente e as vantagens do GreenTea GC.
language: pt
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Por que um novo GC está sendo introduzido novamente?

### Por que o GC existente não basta?

O GC atual do Go pode ser descrito nos seguintes termos:

- concurrent tri-color mark and sweep
  - Utiliza um total de três cores (branco, cinza e preto) para rastrear o estado dos objetos.
    - Branco: objetos ainda não visitados
    - Cinza: objetos visitados, mas cujos objetos filhos ainda não foram todos visitados
    - Preto: objetos cujos objetos filhos foram todos visitados
    - Concluída a travessia, todos os objetos brancos são coletados.
  - Emprega Write Barrier para proteger a memória recém-criada durante a execução do GC.
    - O tempo despendido na ativação e desativação da Write Barrier representa uma parcela considerável do que comumente se denomina Stop-The-World (doravante STW).
  - Executa esse processo de forma concorrente.
- No Compaction
  - O GC do Go não realiza compactação.
  - Pode ocorrer fragmentação de memória.
    - Contudo, para objetos com tamanho igual ou inferior a 32kb, o per-P cache do Allocator de memória da linguagem Go é utilizado para minimizar a fragmentação.
- Non-Generational
  - O GC do Go não gerencia objetos por gerações.
  - Todos os objetos pertencem à mesma geração.
- Escape Analysis
  - O Go determina, por meio de Escape Analysis, se um objeto será alocado no heap ou na stack.
  - De modo geral, caso se utilize um dangling pointer ou uma interface, pode-se considerar que a alocação ocorrerá no heap.

### O ponto essencial

O ponto essencial é que o GC do Go percorre todos os objetos a partir das raízes e executa a marcação tricolor. Se esse processo for resumido em uma única linha, pode-se denominá-lo um `algoritmo concorrente de travessia de grafo por ordenação topológica`. No entanto, é altamente provável que cada objeto resida em uma região de memória distinta. De maneira direta:

1. Suponha que existam duas regiões de memória distantes cerca de 32MB uma da outra.
2. Nessas duas regiões de memória, encontram-se alocados 5 objetos no total:
   1. Os objetos A, B e C na região 1
   2. Os objetos D e E na região 2
3. A ordem de referência dos objetos é `A -> D -> B -> E -> C`.
4. Quando o GC é iniciado, visita-se A, depois D, depois B, depois E e, por fim, C.
5. Nesse momento, como A e D residem em regiões de memória diferentes, é necessário transitar entre regiões de memória ao visitar D após A.
6. Nesse processo, incorre-se no chamado custo de salto de memória, como a migração de regiões de memória e o preenchimento de novas cache lines. Uma parcela significativa do tempo de CPU utilizado pela aplicação pode acabar alocada a essas operações de GC.
7. Esse custo persiste continuamente durante toda a execução do GC.

### Qual é, portanto, o problema?

Esse comportamento do GC revela-se particularmente desfavorável nos seguintes cenários:

- Quando há grande número de núcleos e grande volume de memória
  - O GC do Go é executado, por padrão, de forma concorrente.
  - Todavia, se a área de memória for extensa e os objetos estiverem dispersos, múltiplos núcleos percorrerão objetos simultaneamente em diversos espaços de memória.
  - Nesse processo, caso o barramento entre a CPU e a memória não possua largura suficiente, a largura de banda da memória poderá tornar-se um gargalo.
  - Ademais, devido à distância física efetiva, cada travessia individual acarretará uma latência relativamente elevada.
- Quando há grande quantidade de pequenos objetos
  - Caso se opere, em Go, uma árvore ou um grafo com grande profundidade ou elevado número de filhos, o GC deverá percorrer todos esses objetos.
  - Nesse processo, se os objetos estiverem dispersos em diferentes regiões de memória, ocorrerão atrasos em virtude do primeiro motivo citado.
  - Além disso, quando há muitos objetos diminutos, o GC precisa inspecioná-los integralmente, de modo que os núcleos de CPU dedicarão uma porção substancial de sua capacidade à execução do GC.

Para solucionar esses problemas, a equipe do Golang anunciou o GreenTea GC.

## Não há mais margem para tomar chá verde

### O que lhe retira o chá verde

A área identificada como passível da aplicação mais célere para o GC existente parece ter sido a localidade de memória. Isto é, posicionar os objetos próximos uns dos outros de modo a minimizar os saltos de memória. Entretanto, não é possível impor padrões ao programador que escreve o código, e a alocação de objetos torna-se imprevisível conforme o fluxo de trabalho.

Provavelmente por essa razão, a abordagem escolhida pela equipe do Golang foi o **Memory Span**.

### O que é um Memory Span?

Um Memory Span consiste em uma região de memória relativamente ampla alocada com a finalidade de abrigar objetos pequenos. E o novo GC, denominado GreenTea GC, executa a coleta de lixo sobre esse Memory Span. O funcionamento detalhado permanece quase idêntico ao do Tri-Color Mark and Sweep tradicional.

### Funcionamento do GreenTea GC

Primeiramente, o GreenTea GC aloca um Memory Span. Seu tamanho, conforme indicado anteriormente, é de 8KiB, uma dimensão moderadamente ampla. Em seu interior, podem ser alocados objetos de até 512 bytes. Trata-se de um porte adequado para o tamanho de nós das árvores ou grafos exemplificados, ou para estruturas comuns que escapam para o heap, dificilmente excedendo tal limite. Sempre que um objeto de até 512 bytes escapa para o heap, ele é depositado nesse Memory Span; quando o Memory Span fica preenchido, um novo Memory Span é alocado.

Quando o GC é acionado, o GreenTea GC enfileira esses Memory Spans para inspecioná-los sequencialmente. Nesse processo, o GreenTea GC emprega um escalonamento bastante semelhante ao modelo GMP existente, incluindo a implementação de mecanismos como work stealing. De todo modo, o worker que retira um Memory Span da fila inspeciona os objetos internos contidos no Memory Span que lhe foi atribuído. Nessa etapa, o Tri-Color Mark and Sweep continua sendo utilizado da mesma maneira.

### Quais são as vantagens disso?

De modo amplo, há apenas uma diferença fundamental nesse processo em relação ao GC existente: a unidade sobre a qual o GC opera de uma só vez passou de **objeto** para **Memory Span**. Com isso, o GC obtém as seguintes vantagens:

- Localidade de memória: como os objetos estão reunidos no Memory Span, os saltos de memória durante a travessia são minimizados. Em outras palavras, torna-se possível aproveitar ao máximo o cache da CPU.
- Aprimoramento do desempenho do GC: ao executar o GC na unidade de Memory Span, o GC opera com maior eficiência em ambientes multi-core.
- Otimização da alocação de memória: uma vez que o Memory Span é alocado em tamanho fixo, o overhead da alocação de pequenos objetos diminui e a probabilidade de fragmentação é reduzida, elevando a eficiência da desalocação de memória.

Em suma, a partir de agora é possível alocar objetos de até 512 bytes com maior frequência e menor apreensão.

Todavia, existem cenários específicos nos quais essa vantagem se manifesta de modo mais acentuado:

- Estruturas em árvore ou grafo: casos com alto fan-out e poucas alterações
  - Árvore B+, Trie, AST (Abstract Syntax Tree)
  - Estruturas de dados cache-friendly
- Processamento em lote (batch processing): fluxos de trabalho com alocação em massa de pequenos dados
  - Grande número de pequenos objetos gerados por parsing de JSON
  - Objetos DAO provenientes de resultsets de bancos de dados

Nesses cenários, o GreenTea GC pode apresentar desempenho superior ao do GC existente. Contudo, isso não se aplica a todos os casos; especialmente quando os objetos encontram-se dispersos em diferentes regiões de memória, ainda é difícil esperar ganhos dramáticos de desempenho.

## Conclusão

A equipe do Golang parece ter a intenção de continuar aprimorando o GC a longo prazo. O GreenTea GC pode ser considerado uma mudança pontual em um escopo restrito, não substituindo o GC existente. Ainda assim, constitui um caso interessante que permite vislumbrar os problemas enfrentados ou previstos pela equipe do Golang. Embora seja um problema surpreendentemente complexo, a tentativa de solucioná-lo por meio da adição de um conceito relativamente simples mostra-se bastante notável. Pessoalmente, considero-o um caso interessante.

O GreenTea GC é um recurso experimental introduzido a partir do Go 1.25. Ele pode ser habilitado por meio da variável de ambiente `GOEXPERIMENT=greenteagc`. Por tratar-se de uma funcionalidade ainda experimental, recomenda-se realizar testes rigorosos antes de sua adoção em ambientes de produção.

## Referências

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
