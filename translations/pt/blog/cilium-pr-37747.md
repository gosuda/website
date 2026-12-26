---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'História do Cilium: uma pequena alteração de código que promoveu uma melhoria notável na estabilidade da rede'
description: Examina-se em detalhe como uma pequena alteração de código no projeto Cilium aprimorou significativamente a estabilidade do gerenciamento de conexões NAT baseado em LRU.
language: pt
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Introdução

Há algum tempo, examinei um PR submetido por um antigo colega de trabalho ao projeto Cilium.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

(Excluindo o código de teste), o volume da modificação em si é reduzido, restringindo-se à adição de um único bloco condicional `if`. Contudo, o impacto proporcionado por essa modificação é expressivo, e o fato de uma única ideia simples poder contribuir de maneira tão substancial para a estabilidade de um sistema pareceu-me particularmente interessante; por esse motivo, proponho-me a expor este caso de forma acessível mesmo àqueles que não possuem conhecimento especializado na área de redes.

## Conhecimentos Preliminares

Se existe um item essencial na vida contemporânea tão importante quanto o smartphone, trata-se provavelmente do roteador Wi-Fi. O roteador Wi-Fi estabelece comunicação com os dispositivos por meio do protocolo Wi-Fi e desempenha a função de compartilhar o endereço IP público que possui para que múltiplos dispositivos possam utilizá-lo. A particularidade técnica que surge nesse contexto é: de que maneira ocorre esse "compartilhamento"?

A tecnologia empregada para esse fim é precisamente a Network Address Translation (NAT). Considerando que a comunicação TCP ou UDP é realizada mediante a combinação de endereço IP e informações de port, o NAT é uma técnica que mapeia a comunicação interna composta por `IP privado:Port` para um `IP público:Port` que não esteja em uso no momento, viabilizando a comunicação com o exterior.

### NAT

Quando um dispositivo interno tenta acessar a internet externa, o equipamento NAT converte a combinação de endereço IP privado e número de port desse dispositivo no seu próprio endereço IP público e em um número de port arbitrário não utilizado. Essa informação de conversão é registrada em uma estrutura denominada tabela NAT, localizada no interior do equipamento NAT.

Por exemplo, suponha que um smartphone em uma residência (IP privado: `a.a.a.a`, port: 50000) tente acessar um servidor web (IP público: `c.c.c.c`, port: 80).

```
Smartphone (a.a.a.a:50000) ==> Roteador (b.b.b.b) ==> Servidor web (c.c.c.c:80)
```

Ao receber a requisição do smartphone, o roteador observará o seguinte TCP Packet.

```
# Pacote TCP recebido pelo roteador, Smartphone => Roteador
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Se esse pacote fosse encaminhado diretamente ao servidor web (`c.c.c.c`), a resposta não retornaria ao smartphone (`a.a.a.a`), que possui um endereço IP privado; portanto, o roteador primeiro localiza um port arbitrário que não esteja participando de nenhuma comunicação ativa (por exemplo, 60000) e o registra em sua tabela NAT interna.

```
# Tabela NAT interna do roteador
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Após registrar a nova entrada na tabela NAT, o roteador altera o endereço IP de origem e o número de port do pacote TCP recebido do smartphone para seu próprio endereço IP público (`b.b.b.b`) e o número de port recém-alocado (60000), transmitindo-o ao servidor web.

```
# Pacote TCP enviado pelo roteador, Roteador => Servidor web
# Execução de SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Agora, o servidor web (`c.c.c.c`) reconhece a requisição como proveniente do port 60000 do roteador (`b.b.b.b`) e envia o pacote de resposta ao roteador da seguinte maneira.

```
# Pacote TCP recebido pelo roteador, Servidor web => Roteador
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

Ao receber esse pacote de resposta, o roteador localiza na tabela NAT o endereço IP privado original (`a.a.a.a`) e o número de port (50000) correspondentes ao endereço IP de destino (`b.b.b.b`) e ao número de port (60000), alterando o destino do pacote para o smartphone.

```
# Pacote TCP enviado pelo roteador, Roteador => Smartphone
# Execução de DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Por meio desse processo, o smartphone tem a percepção de que se comunica com o servidor web utilizando diretamente um endereço IP público. Graças ao NAT, múltiplos dispositivos internos podem utilizar a internet simultaneamente com um único endereço IP público.

### Kubernetes

O Kubernetes possui uma das arquiteturas de rede mais sofisticadas e complexas dentre as tecnologias surgidas recentemente. E, naturalmente, o NAT mencionado anteriormente também é utilizado em diversos pontos. Os dois casos mais representativos são os seguintes.

#### Quando um Pod se comunica com o exterior do cluster

Os Pods no interior de um cluster Kubernetes geralmente recebem endereços IP privados que permitem a comunicação apenas dentro da rede do cluster. Portanto, para que um Pod se comunique com a internet externa, é necessário aplicar NAT ao tráfego que sai do cluster. Nesse caso, o NAT é geralmente executado no nó Kubernetes (cada servidor do cluster) em que o referido Pod está em execução. Quando o Pod envia um pacote destinado ao exterior, esse pacote é primeiramente encaminhado ao nó ao qual o Pod pertence. O nó substitui o endereço IP de origem desse pacote (o IP privado do Pod) pelo seu próprio endereço IP público, altera adequadamente o port de origem e o encaminha para o exterior. Esse procedimento é semelhante ao processo de NAT descrito anteriormente para o roteador Wi-Fi.

Por exemplo, suponha que um Pod dentro do cluster Kubernetes (`10.0.1.10`, port: 40000) acesse um servidor API externo (`203.0.113.45`, port: 443); nesse caso, o nó Kubernetes recebe do Pod o seguinte pacote

```
# Pacote TCP recebido pelo nó, Pod => Nó
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

e, após registrar o seguinte conteúdo

```
# Tabela NAT interna do nó (exemplo)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

executa SNAT conforme mostrado a seguir e envia o pacote para o exterior.

```
# Pacote TCP enviado pelo nó, Nó => Servidor API
# Execução de SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

As etapas subsequentes seguem o mesmo processo do exemplo anterior envolvendo o smartphone e o roteador.

#### Quando o exterior do cluster se comunica com um Pod por meio de NodePort

Um dos métodos para expor serviços externamente no Kubernetes consiste na utilização do serviço NodePort. O serviço NodePort mantém aberto um port específico (NodePort) em todos os nós do cluster e encaminha o tráfego recebido nesse port para os Pods pertencentes ao serviço. Usuários externos podem acessar o serviço por meio do endereço IP de um nó do cluster e do NodePort.

Nesse contexto, o NAT desempenha um papel fundamental, e especialmente o **DNAT (Destination NAT)** e o **SNAT (Source NAT)** ocorrem **simultaneamente**. Quando o tráfego externo chega ao NodePort de um determinado nó, a rede do Kubernetes deve encaminhar esse tráfego, em última instância, ao Pod que fornece o referido serviço. Durante esse processo, ocorre primeiramente o DNAT, de modo que o endereço IP de destino e o número de port do pacote são alterados para o endereço IP e o número de port do Pod.

Por exemplo, suponha que um usuário externo ao cluster (`203.0.113.10`, port: 30000) acesse um serviço por meio do NodePort (`30001`) de um nó do cluster Kubernetes (`192.168.1.5`). Suponha que esse serviço aponte internamente para um Pod com endereço IP `10.0.2.15` e port `8080`.

```
Usuário externo (203.0.113.10:30000) ==> Nó Kubernetes (externo:192.168.1.5:30001 / interno: 10.0.1.1:42132) ==> Pod Kubernetes (10.0.2.15:8080)
```

Nesse cenário, o nó Kubernetes possui tanto o endereço IP 192.168.1.5, acessível externamente, quanto o endereço IP 10.0.1.1, válido na rede interna do Kubernetes. (As políticas relacionadas variam conforme o tipo de CNI utilizado, mas este artigo adota o Cilium como referência para a explicação.)

Quando a requisição do usuário externo chega ao nó, este deve encaminhá-la ao Pod responsável por processá-la. Para isso, o nó aplica a seguinte regra de DNAT para alterar o endereço IP de destino e o número de port do pacote.

```
# Pacote TCP em preparação para ser enviado pelo nó ao Pod
# Após a aplicação de DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

O ponto crucial aqui é que, quando o Pod envia a resposta a essa requisição, o endereço IP de origem será seu próprio endereço IP (`10.0.2.15`) e o endereço IP de destino será o endereço IP do usuário externo que enviou a requisição (`203.0.113.10`). Nesse caso, o usuário externo receberá uma resposta proveniente de um endereço IP inexistente ao qual jamais dirigiu requisição alguma e simplesmente descartará (`DROP`) esse pacote. Por essa razão, o nó Kubernetes executa adicionalmente o **SNAT**, alterando o endereço IP de origem do pacote para o endereço IP do nó (192.168.1.5 ou o IP da rede interna 10.0.1.1; neste caso, adota-se 10.0.1.1).

```
# Pacote TCP em preparação para ser enviado pelo nó ao Pod
# Após a aplicação de DNAT e SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Agora, o Pod que recebeu o referido pacote responde ao nó que inicialmente recebeu a requisição via NodePort, e o nó aplica inversamente os mesmos processos de DNAT e SNAT para devolver as informações ao usuário externo. Durante esse processo, cada nó armazenará as seguintes informações.

```
# Tabela DNAT interna do nó
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Tabela SNAT interna do nó
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Desenvolvimento

Em geral, no Linux, esses processos de NAT são gerenciados e executados por meio do iptables pelo subsistema denominado conntrack. De fato, outros projetos de CNI, como flannel e calico, utilizam esse mecanismo para tratar os problemas descritos acima. Todavia, a questão é que o Cilium, ao empregar a tecnologia eBPF, contorna integralmente essa pilha de rede tradicional do Linux. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

Como resultado, dentre as tarefas que a pilha de rede convencional do Linux executava na figura acima, o Cilium optou por implementar diretamente apenas as funcionalidades necessárias no contexto do Kubernetes. Assim, para o processo de SNAT mencionado anteriormente, o Cilium gerencia diretamente a tabela SNAT na forma de um LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Tabela SNAT do Cilium
# !Exemplo para facilitar a explicação. Definição real em: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack e outros metadados
----------------------------------------------
|            |          |         |          |
```

E, tratando-se de uma Hash Table, existe um valor de key para viabilizar consultas rápidas, utilizando-se a [combinação](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) de `src ip`, `src port`, `dst ip` e `dst port` como valor de key.

### Identificação do Problema

#### Fenômeno - 1: Consulta

Por conseguinte, surge um problema: para verificar se um pacote que atravessa o eBPF necessita passar pelo processo de SNAT ou DNAT, é preciso consultar a Hash Table acima; contudo, conforme observado anteriormente, existem dois tipos de pacotes no processo de SNAT: 1. o pacote que sai do interior para o exterior e 2. o pacote que retorna do exterior para o interior como resposta. Ambos os pacotes exigem conversão no processo de NAT, mas apresentam a característica de terem os valores de `src ip`, `port` e `dst ip`, `port` invertidos.

Assim, para uma consulta rápida, é necessário ou inserir um valor adicional na Hash Table utilizando como key os valores de `src` e `dst` invertidos, ou consultar a mesma Hash Table duas vezes para todos os pacotes, mesmo para aqueles sem relação com SNAT. Naturalmente, em busca de melhor desempenho, o Cilium adotou a abordagem de inserir os mesmos dados duas vezes, utilizando o nome [RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Fenômeno - 2: LRU

Independentemente do problema acima, nenhum hardware dispõe de recursos infinitos e, especialmente em uma lógica no nível de hardware que exige alto desempenho, na qual também não é possível utilizar estruturas de dados dinâmicas, torna-se necessário executar o evict dos dados existentes quando os recursos se tornam escassos. O Cilium resolveu essa questão empregando o LRU Hash Map, uma estrutura de dados básica fornecida nativamente pelo Linux.

#### Fenômeno 1 + Fenômeno 2 = Perda de Conexão

https://github.com/cilium/cilium/issues/31643

Isto é, para uma única conexão TCP (ou UDP) submetida a SNAT:

1. os mesmos dados são registrados duas vezes em uma única Hash Table, para o pacote de saída e para o pacote de entrada; e
2. de acordo com a lógica LRU, qualquer um dos dois registros pode ser perdido a qualquer momento.

Sob essas circunstâncias, se qualquer uma das informações de NAT (doravante denominada entry) referentes ao pacote de saída ou ao pacote de entrada for removida pelo LRU, o NAT não poderá ser executado corretamente, o que pode levar à perda completa da conexão.

### Solução

É nesse ponto que entram os seguintes PRs, mencionados anteriormente.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Anteriormente, quando um pacote atravessava o eBPF, tentava-se consultar a tabela SNAT construindo uma key a partir da combinação de `src ip`, `src port`, `dst ip` e `dst port`. Caso a key não existisse, novas informações de NAT eram geradas segundo as regras de SNAT e gravadas na tabela. Em se tratando de uma nova conexão, isso resultava em uma comunicação normal; porém, caso a key tivesse sido removida involuntariamente pelo LRU, um novo NAT era executado com um port distinto daquele utilizado na comunicação existente, fazendo com que o destinatário recusasse o pacote e encerrasse a conexão com um pacote RST.

A abordagem adotada pelo PR acima é simples.

> Sempre que um pacote for observado em qualquer direção, renove-se também a entry correspondente à direção inversa.

Sempre que a comunicação é observada em qualquer direção, ambas as entries são renovadas e afastadas do topo da fila de prioridade de eviction da lógica LRU, reduzindo-se assim a probabilidade de ocorrer o cenário em que apenas uma das entries é removida e toda a comunicação colapsa.

Embora possa parecer uma abordagem muito simples e uma ideia elementar, por meio dela tornou-se possível solucionar eficazmente o problema de interrupção de conexões causado pela expiração antecipada das informações de NAT referentes ao pacote de resposta, elevando significativamente a estabilidade do sistema. Ademais, trata-se de uma melhoria importante que alcançou os seguintes resultados em termos de estabilidade de rede.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Conclusão

Considero que este PR constitui um excelente exemplo de como, partindo de conhecimentos fundamentais de ciência da computação acerca do funcionamento do NAT, uma única ideia simples pode promover uma grande transformação mesmo no interior de um sistema complexo.

Ah, naturalmente, não apresentei diretamente neste artigo os pormenores do sistema complexo. Contudo, para compreender adequadamente este PR, supliquei ao `DeepSeek V3 0324` durante quase 3 horas, chegando até a acrescentar a palavra `Please`, e como resultado obtive +1 em conhecimento sobre Cilium e a figura abaixo. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

E, ao ler as issues e os PRs, redijo este texto como uma espécie de compensação diante do pressentimento sombrio de que o problema talvez tenha ocorrido por causa de algo que eu mesmo construí no passado.

## Posfácio - 1

A propósito, existe uma forma extremamente eficaz de contornar esse problema. Como a causa raiz da ocorrência do problema é a insuficiência de espaço na tabela NAT, basta aumentar o tamanho da tabela NAT. :-D

Em uma situação na qual outra pessoa, ao se deparar com o mesmo problema, poderia simplesmente aumentar o tamanho da tabela NAT e ir embora sem sequer registrar uma issue, admirei e respeito profundamente a dedicação de [gyutaeb](https://github.com/gyutaeb), que, mesmo não se tratando de um problema diretamente ligado a si, analisou-o e compreendeu-o de forma minuciosa e ainda contribuiu para o ecossistema Cilium com dados objetivos de comprovação.

Foi isso que me motivou a decidir escrever este artigo.

## Posfácio - 2

A rigor, esta história não é um tema diretamente alinhado ao Gosuda, que trata especificamente da linguagem Go. Entretanto, como a linguagem Go e o ecossistema de nuvem estão estreitamente relacionados, e os contribuidores do Cilium possuem considerável domínio de Go, trouxe ao Gosuda um conteúdo que poderia ser publicado em um blog pessoal.

Como houve permissão de um dos administradores (eu mesmo), creio que provavelmente não haverá problema.

Caso considere que há problema, recomendo salvar rapidamente em PDF, pois não se sabe quando poderá ser excluído. ;)

## Posfácio - 3

Na redação deste artigo, contei com grande auxílio do Cline e do Llama 4 Maveric. Embora eu tenha iniciado a análise com o Gemini e suplicado ao DeepSeek, a ajuda efetiva veio do Llama 4. O Llama 4 é excelente. Recomendo experimentá-lo.
