---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Estrutura de implementação de FIPS 140-2 e FIPS 140-3 na biblioteca criptográfica padrão de Go
description: Analisa as limitações da integração externa com C OpenSSL Provider e aborda desde BoringCrypto (FIPS 140-2) até o modo FIPS 140-3 no pacote crypto padrão nativo de Go, validação Fail-Fast, Hedged ECDSA e estrutura DRBG.
language: pt
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 (Federal Information Processing Standard Publication 140)

O **FIPS 140** é um padrão de certificação de segurança para módulos criptográficos estabelecido pelo NIST nos Estados Unidos. Esse padrão avalia se um determinado módulo ou biblioteca criptográfica satisfaz os requisitos de segurança definidos pelo NIST. Consequentemente, a obtenção da certificação FIPS 140 indica que o módulo possui **segurança oficialmente confiável**, habilitando seu emprego em setores críticos como finanças, saúde e defesa.

Desde sua promulgação original em 1994, o FIPS 140 foi revisado para FIPS 140-2 em 2001 e para FIPS 140-3 em 2019. Até os dias atuais, diversos sistemas e aplicações ainda exigem certificação FIPS 140-2 ou FIPS 140-3.

## FIPS 140 e linguagens de programação

Por essa razão, módulos criptográficos certificados pelo FIPS 140 têm sido adotados como padrões de fato em diversas linguagens de programação e ambientes. Entre os exemplos mais representativos encontram-se OpenSSL, BoringSSL, LibreSSL e NSS, amplamente empregados em aplicações nas quais a segurança é crítica.

A maioria dos módulos certificados pelo FIPS 140 é escrita em C ou C++. Em decorrência disso, linguagens como PHP, Python e JavaScript normalmente configuram ambientes FIPS integrando esses módulos por meio de um Provider externo, em vez de utilizá-los diretamente. Contudo, essa abordagem apresenta determinadas limitações.

- **Problema de incompatibilidade de versões**

  A certificação FIPS 140 é concedida exclusivamente para uma versão específica. Portanto, para utilizar uma versão mais recente do módulo, é necessário submetê-lo novamente ao processo de certificação, o que pode gerar divergências entre a versão utilizada pela aplicação e a versão certificada pelo FIPS. Caso seja empregada uma versão não autorizada, o ambiente deixa de ser considerado conforme ao FIPS.

- **Carregamento dinâmico e degradação de desempenho**

  A maioria das linguagens carrega módulos certificados pelo FIPS 140 na forma de bibliotecas dinâmicas. Essa prática pode ocasionar degradação de desempenho durante a inicialização e a execução; ademais, eventuais falhas em runtime representam risco direto à estabilidade integral da aplicação.

- **Vulnerabilidades de segurança**

  Conforme mencionado anteriormente, em arquiteturas que integram módulos externos como um OpenSSL Provider, há o risco de que vulnerabilidades de segurança desse módulo sejam propagadas diretamente para a aplicação. Adicionalmente, a própria camada de comunicação entre a aplicação e o módulo externo constitui uma superfície de ataque suplementar, exigindo uma camada extra de segurança para sua proteção. Isso eleva a complexidade e pode introduzir vulnerabilidades imprevistas.

## FIPS 140 e Golang

Por esses motivos, Golang adotou uma estratégia distinta. Go optou por oferecer suporte direto à certificação FIPS 140 em sua biblioteca criptográfica oficial, sem depender de ferramentas externas. Desse modo, os desenvolvedores podem continuar utilizando o pacote `crypto` padrão e simplesmente ativar o modo de certificação FIPS (`GOFIPS=1`), sem a necessidade de instalar ou configurar um Provider separado. Esse processo elimina a fronteira de comunicação com módulos externos, reforçando a segurança, e simplifica as operações, uma vez que basta distribuir um único binário compilado estaticamente.

### FIPS 140-2 e Golang

Para esse fim, Golang incorporou o módulo BoringCrypto, derivado do BoringSSL, ao runtime de Go para obter a certificação FIPS 140-2. O BoringCrypto pode ser habilitado em distribuições específicas a partir do Go 1.19, permitindo que aplicações Go componham ambientes certificados FIPS 140-2 sem módulos externos adicionais.

Entretanto, como o BoringCrypto é baseado em OpenSSL, ainda persistia uma dependência em linguagem C. Por conseguinte, as aplicações Go não podiam ser compiladas como binários completamente independentes, impondo a restrição de distribuir em conjunto as bibliotecas C necessárias.

### FIPS 140-3 e Golang

Com o intuito de superar essas limitações, a equipe de Go aprimorou a biblioteca padrão `crypto` para atender à especificação FIPS 140-3. Esse módulo aperfeiçoado passou a ser disponibilizado experimentalmente a partir do Go 1.21 e encontra-se atualmente em processo de avaliação para certificação FIPS 140-3 junto ao NIST.
[Lista de módulos em processo de avaliação NIST FIPS 140-3](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Isso evidencia a maturidade da biblioteca criptográfica de Go e viabiliza a entrega de um ambiente certificado FIPS 140-3 por meio de um único binário inteiramente independente.

Além disso, a equipe de Go não se limitou ao mero cumprimento do padrão FIPS 140-3, implementando aprimoramentos adicionais de segurança.

- **Fail Fast**

  O modo FIPS de Go aplica o modelo de segurança Fail Fast, interrompendo imediatamente a execução com um `panic` caso um algoritmo não certificado seja invocado. Diferentemente de modelos baseados em Provider de outras linguagens, que preservam a possibilidade de fallback, essa abordagem oferece garantias mais rigorosas e inequívocas sob as perspectivas de segurança e conformidade regulatória.

- **Hedged Signature**

  O padrão FIPS 140-3 recomenda o método RFC6979 para assinaturas ECDSA. Contudo, Go introduz adicionalmente a abordagem Hedged, conferindo maior resistência contra ataques de canal lateral (side-channel attacks) durante o processo de assinatura.

- **Gerador de números aleatórios aprimorado**

  O gerador de números aleatórios de Go emprega um DRBG (Deterministic Random Bit Generator) em espaço de usuário, ao mesmo tempo em que injeta entropia adicional proveniente do kernel do sistema operacional, gerando números aleatórios de alta qualidade tanto em espaço de usuário quanto em espaço de kernel. Tal arquitetura fortalece ainda mais a segurança do gerador.