---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Visão geral do lançamento do Go 1.24: Swiss Table Maps, ML-KEM, os.Root e testing/synctest'
description: 'Visão geral técnica do Go 1.24: built-in maps Swiss Table, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root e testing/synctest.'
language: pt
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

O Go 1.24 apresenta-se como um lançamento significativo, introduzindo um conjunto de aprimoramentos voltados para o desempenho, a segurança e a experiência de desenvolvimento. Essas alterações visam tornar o Go ainda mais poderoso e eficiente para a construção de aplicações modernas.

## Aumento de desempenho

Uma melhoria geral de desempenho com uma redução de 2-3% no overhead de CPU em um conjunto de benchmarks representativos. Esses aprimoramentos incluem uma nova implementação de built-in map, uma alocação de memória mais eficiente para objetos pequenos e uma nova implementação de mutex interno ao runtime. Os resultados podem variar conforme a aplicação.

## Criptografia pós-quântica

Introdução do pacote `crypto/mlkem`, que implementa ML-KEM-768 e ML-KEM-1024. O ML-KEM é um mecanismo de key exchange pós-quântico anteriormente conhecido como Kyber e especificado na FIPS 203. Essa adição prepara o Go para o futuro da segurança criptográfica.

## Aprimoramento do TLS

Suporte ao Encrypted Client Hello (ECH) no TLS. Esse recurso pode ser habilitado mediante o preenchimento do campo `Config.EncryptedClientHelloKeys`, elevando a privacidade e a segurança das conexões TLS.

## Novo Swiss Table Map

Uma implementação aprimorada de map visando a um melhor desempenho. Essa nova implementação baseia-se em Swiss Tables e pode ser desabilitada com a build flag `GOEXPERIMENT=noswissmap`.

## Atualização do Sync Map

Desempenho aprimorado para modificações de map em `sync.Map`. Modificações em conjuntos disjuntos de chaves têm muito menos probabilidade de gerar contenção em maps maiores, e não há mais necessidade de tempo de aquecimento para alcançar leituras de baixa contenção no map. Caso encontre problemas, é possível reverter para a implementação anterior utilizando `GOEXPERIMENT=nosynchashtriemap`.

## JSON Marshaling aprimorado

Uma nova opção de tag `omitempty` para a omissão mais inteligente de campos de struct durante o JSON marshaling. Durante o marshaling, um campo de struct com a opção `omitempty` será omitido caso seu valor seja zero. Se o tipo do campo possuir um método `IsZero() bool`, este será utilizado para determinar se o valor é zero.

## Runtime Cleanup

Introdução da função `AddCleanup` para substituir `SetFinalizer`, proporcionando um melhor gerenciamento de recursos. Diferentemente de `SetFinalizer`, ela não ressuscita o objeto ao qual está associada para finalização, e múltiplos cleanups podem ser anexados a um único objeto. Novos códigos devem preferir `AddCleanup` em vez de `SetFinalizer`.

## Diretivas tool em go.mod

Rastreamento aprimorado de dependências executáveis por meio de diretivas tool em `go.mod`. Isso elimina a necessidade da solução alternativa anterior de adicionar ferramentas como blank imports em um arquivo convencionalmente denominado “tools.go”.

## Acesso limitado a diretório

Novo tipo `os.Root` para operações controladas no sistema de arquivos. O tipo `os.Root` oferece a capacidade de realizar operações de sistema de arquivos dentro de um diretório específico, impedindo o acesso fora do caminho especificado.

## Aprimoramentos de teste

Novo pacote `testing/synctest` para testar código concorrente. A função `synctest.Run` inicia um grupo de goroutines em uma “bubble” isolada, e a função `synctest.Wait` aguarda até que todas as goroutines na bubble atual fiquem bloqueadas. Esse pacote é experimental e deve ser habilitado definindo `GOEXPERIMENT=synctest` em tempo de compilação.

## Build Cache

Executáveis de `go run` agora são armazenados em cache para uma execução mais rápida. Isso torna execuções repetidas mais ágeis ao custo de aumentar o tamanho do cache.

## Desempenho do Cgo

Novas anotações `#cgo noescape` e `#cgo nocallback` para um melhor desempenho do Cgo. `#cgo noescape cFunctionName` informa ao compilador que a memória passada à função C não escapa. `#cgo nocallback cFunctionName` informa ao compilador que a função C não realiza chamadas de retorno para nenhuma função Go.

## Weak Pointers

Suporte a weak pointers para referenciar memória de maneira segura sem impedir sua recuperação. Os weak pointers são uma primitiva de baixo nível fornecida para possibilitar a criação de estruturas eficientes em memória, tais como weak maps para associação de valores, canonicalization maps e diversos tipos de caches.

## Aprimoramento de benchmark

Novo método `testing.B.Loop` para benchmarks mais rápidos e menos propensos a erros. A função de benchmark será executada exatamente uma vez por `-count`, de modo que etapas dispendiosas de setup e cleanup sejam executadas apenas uma vez. Os parâmetros e resultados de chamadas de função são mantidos vivos, impedindo que o compilador otimize completamente o corpo do loop.

O Go 1.24 apresenta-se como um lançamento significativo, oferecendo melhorias substanciais em diversos aspectos da linguagem e de seu ecossistema.

![Visão geral do Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)