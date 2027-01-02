---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Por Que Precisamos de Programação Ofensiva
description: Como a programação defensiva prematura consolida formas de sistema defeituosas, por que a IA reduz o custo de construir muros defensivos que paralisam o progresso, e como separar a exploração de invariantes reais de vida ou morte.
language: pt
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Programação defensiva

A engenharia de software evoluiu de forma defensiva ao longo de décadas. Adicionamos testes, definimos interfaces, separamos responsabilidades, preservamos a compatibilidade retroativa e nos protegemos contra falhas. A maioria dos engenheiros trata esses hábitos como disciplina profissional básica, e grande parte dessa sabedoria surgiu de interrupções reais de serviço. Ultimamente, no entanto, continuo me perguntando se esse hábito ainda resolve nossos problemas ou se, silenciosamente, tornou-se o nosso maior obstáculo.

## Programação defensiva e responsabilidade

Por que a programação defensiva sempre prevalece dentro das organizações? Penso que grande parte da resposta está na culpabilização.

As organizações não gostam de depositar decisões de julgamento importantes nas mãos de uma única pessoa. Se um indivíduo toma uma decisão e ela falha, tanto esse engenheiro quanto o gestor que delegou a decisão ficam expostos. Os procedimentos parecem mais seguros do que as pessoas. Escreva regras suficientes, acrescente aprovações suficientes e restrinja o espaço para discricionariedade, e você obterá resultados previsíveis, independentemente de quem ocupe a cadeira.

Evitar o julgamento também é racional para o engenheiro. Diga "não precisamos desta regra aqui" e qualquer falha recairá diretamente sobre você. Siga o manual e, mesmo um resultado ruim, será absorvido pelo processo.

Até certo ponto, essa reação é compreensível. Após uma interrupção causada por uma exceção mal tratada, codificar uma regra evita exatamente o mesmo erro. O problema começa quando esquecemos que o risco se distribui por um amplo espectro. Aplicar regras defensivas uniformes a toda mudança, depois de um único incidente, faz com que pequenos atritos sejam tratados da mesma forma que falhas catastróficas. A defesa deixa de gerenciar riscos e passa a substituir o pensamento. Cada regra torna os indivíduos mais protegidos contra a culpabilização, ao mesmo tempo que torna o sistema mais difícil de modificar.

## Programação defensiva e forma do sistema

A defesa prematura tem outro custo, que é discutido com menos frequência. Quando começamos a construir um sistema, ainda não conhecemos sua forma correta. Cada fronteira de módulo, cada interface e cada divisão de responsabilidades é uma suposição. Se você construir defensivamente desde o primeiro dia, seus testes, abstrações e hábitos operacionais se firmarão em torno dessa suposição inicial, como concreto. Quando perceber que uma fronteira está errada, muito código já dependerá dela. As camadas defensivas protegem uma forma ruim com a mesma fidelidade com que protegem uma forma boa.

## IA e muros defensivos

Antes, a defesa era cara. Escrever proteções exaustivas consumia horas reais de engenharia, o que obrigava as equipes a escolher suas batalhas e mantinha as bases de código relativamente enxutas. Como não era possível defender tudo, defendia-se o que mais importava.

A IA está reduzindo rapidamente o custo do código defensivo. Uma vez que exista uma estrutura básica, gerar testes unitários, enumerar casos extremos, adicionar validações de entrada, escrever fuzzers e configurar telemetria tornam-se tarefas baratas.

Enquanto isso, o código gerado por IA deixa muitas falhas sutis. Você analisa uma função gerada e se pergunta se ela realmente tratou todos os casos, então solicita mais validações, mais alternativas de contingência e mais proteções. Cada nova linha de lógica chega envolta em seu próprio muro defensivo.

O progresso se desgasta dentro desses muros. Bloquear cada falha hipotética antecipadamente empurra para trás, cada vez mais, o código que de fato faz o produto avançar. Você acaba com fragmentos bem blindados dentro de um programa que cresce, torna-se pesado, frágil para editar e intimidador de modificar. Engenheiros se aprisionam atrás das próprias proteções, param de entregar e chamam essa paralisia de segurança.

## Programação ofensiva

É por isso que falo em programação ofensiva. Ofensa e defesa não são rivais; pertencem a etapas diferentes da construção de software.

Enquanto o design correto ainda não estiver claro, é preciso trabalhar de forma ofensiva. Redesenhe fronteiras, elimine abstrações especulativas e quebre a própria estrutura quando surgir uma forma mais limpa. Assim que você chegar a uma forma que se sustente sob uso real, pare de quebrá-la. Decida o que genuinamente não pode falhar e coloque suas camadas defensivas justamente ali.

O que importa é acertar o momento certo para cada uma dessas abordagens.

## Problemas de vida ou morte

Trabalhar de forma ofensiva devolve peso ao julgamento pessoal, pois nenhum manual indica quando é adequado romper um contrato existente.

Posso quebrar esta API? Alguém realmente precisa de compatibilidade retroativa aqui? Esta estrutura de dados deve ser substituída? Se este caminho falhar, o que acontece com o usuário?

Se levarmos essas perguntas até o fim, todas se reduzem a uma só: trata-se de um problema de vida ou morte?

Penso que os engenheiros deveriam fazer essa pergunta com muito mais franqueza. Perder fundos de clientes e alterar a assinatura de uma função interna não pertencem à mesma conversa. Corromper estado durável é algo totalmente diferente de reescrever um teste quebrado. Violar uma fronteira de segurança é algo totalmente diferente de remover uma interface de encapsulamento interna.

Dentro de grandes organizações defensivas, essas distinções se achatam. Todo chamado é urgente e toda interface é sagrada. Quando tudo é crítico, nada é. Emita alertas para cada anomalia e as pessoas silenciam o canal. Envolva cada estrutura em uma interface e ninguém extrai uma abstração real. Fortifique cada costura interna e ninguém se lembra de qual fronteira realmente mantém o sistema seguro.

Precisamos decidir o que nunca pode falhar e o que pode quebrar e ser corrigido. Recusar-se a fazer essa escolha para permanecer isento de culpa nos deixa incapazes de proteger as poucas coisas que realmente importam. A boa engenharia consiste em distinguir riscos maiores de riscos menores e em assumir a responsabilidade por traçar essa linha.
