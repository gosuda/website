---
id: 9c37eb84639db83d3a69282adfcbbc84
author: Rabbit Princess
title: Cinco características de design da linguagem Go sob a perspectiva da engenharia de sistemas e backend
description: Apresentamos a filosofia de design do Go com foco na compilação nativa rápida e no desempenho de execução, na biblioteca padrão sem framework (net/http, database/sql), no escalonador M:N de goroutines e na garantia de compatibilidade retroativa.
language: pt
date: 2025-07-17T03:02:30.365542012Z
path: /blog/posts/why-the-go-language-zdb70b280
category: language
---

## Introdução

As linguagens de programação são ferramentas destinadas à construção de produtos. A competência de um desenvolvedor não é determinada simplesmente pela linguagem que utiliza. Contudo, a escolha da linguagem e a maneira como ela é empregada podem exercer influência direta sobre a forma de pensar e a trajetória de evolução do desenvolvedor. Em particular, ir além da linguagem atualmente utilizada e compará-la com outras linguagens contribui significativamente para ampliar a visão técnica e desenvolver uma sensibilidade mais apurada para os fundamentos. Neste artigo, pretendo discorrer, sob cinco aspectos distintos, sobre os motivos que me levaram a escolher Go e sobre de que maneira essa linguagem favorece o crescimento do desenvolvedor.

## 1. Go é uma linguagem que equilibra desempenho e produtividade.

Existem inúmeras linguagens de programação no mundo, e todas apresentam vantagens e desvantagens conforme suas características.

- C oferece excelente desempenho e controle de baixo nível, porém exige que o desenvolvedor gerencie a memória manualmente e carece de recursos de alto nível, o que resulta em baixa produtividade e difícil manutenção.
- C++ e Rust suportam diversos recursos avançados, como orientação a objetos, templates e metaprogramação, porém possuem sintaxe complexa, curva de aprendizado acentuada e velocidade de compilação lenta, tornando-se inadequados para implantações iterativas.
- Java e C# proporcionam independência de plataforma e estabilidade, sendo amplamente adotados em serviços de larga escala; todavia, executam-se sobre máquinas virtuais pesadas, o que torna complexos os ambientes de implantação e execução, além de elevar o consumo de recursos.
- Python e Javascript são adequados ao desenvolvimento rápido graças à sua sintaxe concisa e ao seu vasto ecossistema, mas apresentam desempenho de execução inferior e menor confiabilidade do ecossistema, evidenciando limitações estruturais em sistemas de larga escala.

Por outro lado, Golang é uma linguagem dotada de um notável equilíbrio entre desempenho e produtividade. Por ser uma linguagem compilada como C, Go assegura elevado desempenho de execução e, ao mesmo tempo, oferece flexibilidade de implantação em nível de interpretador devido à sua rápida velocidade de compilação. Em suma, Go é uma linguagem equilibrada, capaz de ser empregada de maneira estável na maioria dos ambientes, sem desvantagens acentuadas.

## 2. Go previne o cargo cult programming.

> Durante a Segunda Guerra Mundial, as forças aliadas construíram bases aéreas em ilhas do Pacífico com o intuito de apoiar o esforço de guerra. O fornecimento em grande escala de suprimentos e equipamentos militares transformou profundamente a vida dos soldados e dos habitantes locais. Os nativos testemunharam pela primeira vez aeronaves trazendo roupas manufaturadas, alimentos enlatados e outros bens. Com o término da guerra, as bases foram abandonadas e as cargas deixaram de chegar. Diante disso, os ilhéus, buscando imitar os militares, passaram a vestir-se como controladores de tráfego aéreo, soldados e marinheiros, construíram estruturas semelhantes a pistas de pouso e utilizaram bastões para emitir sinais de aterrissagem às aeronaves. Prosseguiram com marchas na tentativa de fazer com que as cargas voltassem a ser lançadas de paraquedas a partir dos aviões. Contudo, as aeronaves que aguardavam jamais retornaram.

O cargo cult programming designa o hábito de desenvolvimento caracterizado pela imitação superficial de códigos ou tecnologias sem a devida compreensão de seus princípios subjacentes. Entre os desenvolvedores contemporâneos, sobretudo no âmbito do desenvolvimento web, essa prática de reproduzir padrões sem apreender seu significado ocorre com frequência. Embora frameworks como React, Next, Spring e Django tenham viabilizado o desenvolvimento sem o conhecimento da arquitetura interna, é comum que desenvolvedores não consigam reagir adequadamente sequer a um pequeno erro. Somando-se a isso as recentes ferramentas de geração de código por IA, torna-se ainda mais disseminado um estilo de desenvolvimento baseado na mera cópia e colagem de resultados, em detrimento da escrita autoral do código e da compreensão de seus fundamentos.

Go rejeita fundamentalmente essa problemática no próprio nível de sua filosofia de linguagem. Go foi projetado em torno de sua biblioteca padrão, e não de frameworks. O desenvolvedor pode construir servidores web em nível de produção utilizando apenas bibliotecas nativas como net/http e database/sql, cultivando naturalmente intuição e compreensão acerca de estruturas de baixo nível, tais como redes, bancos de dados e I/O. Essa estrutura, que permite consolidar os fundamentos sem depender de frameworks, constitui uma base sólida para que o desenvolvedor evolua continuamente sem perder de vista a essência da tecnologia.

## 3. Go oferece um modelo robusto de concorrência.

As CPUs modernas evoluem no sentido de aprimorar o desempenho mediante o aproveitamento paralelo de múltiplos núcleos, em vez de apenas elevar a velocidade de um único núcleo. Consequentemente, a concorrência, que permite a um único programa processar múltiplas tarefas simultaneamente, tornou-se indispensável, e cresce progressivamente a relevância de linguagens capazes de projetá-la e implementá-la de forma eficiente.
Go é uma linguagem otimizada para esse cenário. A goroutine é uma thread leve disponibilizada pelo Go, que pode ser criada com uma stack de apenas alguns KB e executada simultaneamente em milhares de instâncias com consumo mínimo de recursos do sistema. O runtime do Go distribui eficientemente inúmeras goroutines em threads do OS por meio de seu próprio scheduler M:N, processo que é otimizado automaticamente sem exigir intervenção direta do desenvolvedor. Desse modo, o desenvolvedor pode conceber lógicas concorrentes de forma segura e consistente, sem recorrer a lógicas complexas de sincronização ou a scheduling personalizado.

Ademais, Go oferece amplo suporte ao design moderno de concorrência mediante o emprego de ferramentas de sincronização como mutex e waitGroup, bem como de channel e context. Graças a essa arquitetura, o desenvolvedor consegue assimilar naturalmente uma percepção prática de concorrência e paralelismo sem ficar preso a teorias complexas, alcançando elevado nível de abstração e capacidade de design aplicável a partir do zero.

## 4. Go é uma linguagem concebida e liderada por desenvolvedores extraordinários.

Go nasceu sob a liderança do Google e de desenvolvedores lendários: Robert Griesemer, Rob Pike e Ken Thompson. Em especial, trata-se dos criadores do Unix e da linguagem C, além de referências incontestáveis nas áreas de compiladores e software de sistema, o que, por si só, atesta a credibilidade técnica do Go.
Aliada à experiência prática de inúmeros engenheiros do Google e ao conhecimento acumulado na operação de serviços em larga escala, essa base permitiu que Go evoluísse desde o início voltado à resolução de problemas reais, com filosofia e direcionamento consistentes.

Outras linguagens frequentemente impõem transtornos às suas comunidades e usuários em razão de quebras de compatibilidade, alterações de design, licenciamentos instáveis e ecossistemas não padronizados. A título de exemplo, o Python teve seu ecossistema dividido durante anos devido à quebra de compatibilidade entre as versões 2 e 3, enquanto o Java registrou crescente resistência à adoção corporativa após a aquisição pela Oracle e a consequente instabilidade nas políticas de licenciamento. Adicionalmente, o Node.js ainda mantém a coexistência entre CJS e ESM, sem oferecer um sistema de módulos consistente.

Em contrapartida, Go é uma linguagem que elege a consistência e a estabilidade como valores primordiais.
A equipe do Go mantém rigorosamente a compatibilidade retroativa e, mesmo ao introduzir novos recursos, adota uma abordagem de integração gradual para evitar conflitos com o código preexistente. A sintaxe igualmente evita keywords supérfluas e restringe abstrações excessivas, impedindo que a própria linguagem se torne desnecessariamente complexa.
Além disso, uma toolchain oficial consistente, composta por ferramentas como go fmt, go mod, go build e go test, induz todos os projetos Go a adotarem o mesmo ambiente e estrutura de desenvolvimento, ao passo que a robusta e pragmática biblioteca padrão oferece amplo suporte à maioria das funcionalidades exigidas no desenvolvimento real, tais como servidores web, manipulação de arquivos e integração com bancos de dados, sem a necessidade de frameworks adicionais.

## 5. O Gopher é adorável.

![Gopher1](/assets/images/why-golang/gopher1.png)

![Gopher2](/assets/images/why-golang/gopher2.png)

![Gopher3](/assets/images/why-golang/gopher3.webp)