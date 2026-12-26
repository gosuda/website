---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Os limites da capacidade de canal de Shannon e a estrutura de Semantic Communication baseada em IA
description: Examina os limites físicos de capacidade de canal do teorema de Shannon-Hartley e aborda a Semantic Communication, que comprime dados transmitidos em unidades de significado em vez de bits por meio de uma base de conhecimento compartilhada e semantic encoder/decoder.
language: pt
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## Lei de Shannon

As comunicações contemporâneas desenvolveram-se com base na Lei de Shannon (Shannon's Law). Trata-se de uma teoria que determina os limites das comunicações em rede, tendo motivado iniciativas destinadas a elevar o valor máximo da capacidade de canal expressa na fórmula a seguir. Tecnologias como MIMO (Multiple Input Multiple Output) ilustram esse esforço. Tais técnicas constituem tentativas fundamentadas na teoria de Shannon para ampliar a capacidade do canal.

A Lei de Shannon é expressa pela seguinte equação para o cálculo da capacidade do canal:

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Os termos representam, respectivamente, a **capacidade de canal (Channel Capacity)**, a **largura de banda (Bandwidth)** e a **razão sinal-ruído (Signal-to-Noise Ratio)**.
Em termos acessíveis, a **taxa máxima de comunicação (C)** corresponde à multiplicação da quantidade total de recursos físicos de frequência disponíveis ao sistema (B) pela **eficiência (log₂(1 + S/N))**, que expressa quantos bits de informação podem ser transportados por 1 Hz desse recurso em função da qualidade do sinal (S/N).

Após a formulação dessa lei para o cálculo da capacidade de canal, a indústria de telecomunicações passou a concentrar esforços em expandi-la. Ao longo de aproximadamente 70 anos, grande parte da inovação em comunicações concentrou-se no aprimoramento da capacidade de canal.

Entretanto, na era atual, os recursos de processamento evoluíram de modo extraordinário. As comunicações deixaram de restringir-se ao envio de texto e passaram a transmitir vetores espaciais. Começaram a surgir limitações para fragmentar e transmitir todos esses dados de maneira confiável. Por exemplo, o volume de dados gerado por um veículo autônomo pode atingir vários terabytes por dia, tornando quase inviável suportá-lo com as redes atuais. Tentar solucionar o problema apenas instalando mais cabos e adicionando mais antenas esbarra em limites econômicos e físicos.

Desse modo, abandonando o paradigma tradicional voltado à transmissão exata de todos os bits, passou-se a pesquisar um paradigma que introduz inteligência na comunicação para almejar apenas a transmissão de contexto. (*O conceito em si existe há várias décadas.) Essa mudança decorre do recente avanço expressivo dos modelos de inteligência e da crescente demanda por transmissão de volumes massivos de dados.

Essa abordagem, dedicada à troca de significados, denomina-se Semantic Communication.

## Semantic Communication

Enquanto a comunicação tradicional transmitia a totalidade dos dados, a Semantic Communication tem por objetivo transmitir apenas o significado central neles contido, isto é, o **contexto**.

Essa questão já havia sido levantada no modelo de comunicação de Shannon e Weaver, que segmentou a maturidade da comunicação em três níveis:

1. Problema técnico: com que precisão os símbolos (Symbol) podem ser transmitidos? (Este constitui o núcleo da teoria clássica.)
2. Problema semântico: com que precisão os símbolos transmitidos expressam o "significado" desejado?
3. Problema de efetividade: com que eficácia o significado transmitido influencia o comportamento do receptor?

Até o momento, a evolução das telecomunicações praticamente solucionou o problema técnico, passando agora a dedicar-se à tarefa de abordar os problemas semântico e de efetividade.

Para ilustrar a diferença entre o nível 1 de maturidade e os níveis 2 e 3 (Semantic Communication), utiliza-se frequentemente o exemplo de uma casa em chamas.

Há uma casa pegando fogo.

No paradigma atual de comunicação, essa cena é digitalizada meticulosamente e transmitida na forma de uma fotografia.

Na Semantic Communication, em vez de transmitir todos os dados, como "há fumaça preta saindo da janela e chamas visíveis", transmite-se exclusivamente o "significado" essencial: "ocorrência de incêndio, deslocamento imediato necessário". Isso omite deliberadamente informações supérfluas e visa induzir uma ação específica (o deslocamento) por parte do receptor.

Quando se trata de uma comunicação ponto a ponto que compartilha a mesma base de conhecimento no domínio de combate a incêndios, o volume de dados transmitido para a compreensão da situação pode ser drasticamente reduzido.

A lógica central de codificação e decodificação da Semantic Communication, embora constitua um paradigma de comunicação, opera sobre a camada de aplicação. No lado transmissor, um semantic encoder converte os dados fornecidos em dados semânticos; no lado receptor, um semantic decoder transforma-os em um formato utilizável pelos sistemas subsequentes. Ambos tendem a assumir a forma de modelos de inferência munidos da mesma base de conhecimento, viabilizando a troca de semântica sem a necessidade de transferir grandes volumes de dados.

Naturalmente, tal estrutura apoia-se na maturidade do paradigma de comunicação existente. Em primeiro lugar, é imprescindível que os símbolos possam ser transmitidos com precisão técnica, nível de maturidade já alcançado. Agora, o principal desafio consiste em determinar quão bem os símbolos transmitidos carregam e interpretam a semântica da informação, campo cuja pesquisa apenas se inicia.

Contudo, diferentemente dos sistemas de comunicação sintática tradicionais, um sistema baseado em contexto semântico depende de IA para sua **confiabilidade (reliability)**, o que eleva substancialmente a probabilidade de ocorrência de falhas. Mesmo com uma base de conhecimento idêntica, o caráter de caixa-preta dos modelos pode produzir interpretações divergentes.

## Considerações finais

Afirma-se que as comunicações móveis 6G (sexta geração) incorporarão a Semantic Communication para compor uma infraestrutura de internet inteligente; entretanto, paira a dúvida sobre por que um paradigma que opera acima da camada de aplicação deveria tornar-se objeto de pesquisa das operadoras móveis. Pela minha intuição, o papel das operadoras reside em garantir o nível 1 de maturidade, assegurando tecnicamente a transmissão fiel de símbolos e bits, ao passo que a atuação da Semantic Communication já pertence ao domínio das aplicações.

Por outro lado, também existe ceticismo quanto à viabilidade de um novo paradigma baseado nisso em uma tecnologia de comunicação que exige confiabilidade como valor fundamental. Compartilho igualmente dessas reservas e, pessoalmente, mantenho uma postura um tanto cética.

Ainda assim, a razão pela qual escrevo este texto é que o próximo paradigma das comunicações móveis tem se desenvolvido de maneira particularmente instigante. A adoção da internet via satélite para expansão da capacidade de canal já se tornou praticamente um fato consumado com o surgimento do Project Kuiper, Starlink e iniciativas correlatas, e as tentativas de transpor os limites impostos pela Lei de Shannon sob novas perspectivas mostram-se bastante notáveis.