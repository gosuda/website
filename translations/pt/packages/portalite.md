---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: SDK Portal leve em Go baseado em multi-relay binding e net.Listener padrão'
description: Cliente Portal leve e CLI com suporte à interface padrão net.Listener de Go, associação simultânea a múltiplos relays, criptografia ponta a ponta (E2EE) e recuperação automática de sessão.
language: pt
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Anteriormente, ao apresentar o [Portal](https://github.com/gosuda/portal), discutimos os problemas da web moderna. Com o advento das ferramentas de codificação por IA, qualquer pessoa passou a poder criar um site; contudo, torná-lo acessível ao mundo ainda permanece sob o domínio monopolizado de grandes plataformas e provedores de cloud. O Portal é um projeto que dissocia a hospedagem da produção de conteúdo e conecta serviços locais individuais ao mundo inteiro por meio de relays com criptografia ponta a ponta, devolvendo ao indivíduo a autonomia de publicação.

## Apresentando o Portalite

Hoje apresento o [Portalite](https://github.com/gosuda/portalite). O Portalite é um **cliente Portal ultraleve e SDK em Go desenvolvido com dependências mínimas**.

Se o Portal representa a filosofia de "como transformar a web", o Portalite constitui o elo mais enxuto para incorporar essa filosofia às aplicações do desenvolvedor. Sem necessidade de configurações complexas de cloud ou pipelines de deployment, o desenvolvedor pode adicionar um ingress do Portal à sua aplicação simplesmente importando o SDK e escrevendo poucas linhas de código. No instante em que a aplicação é iniciada, o servidor que antes operava apenas localmente torna-se um serviço público acessível de qualquer lugar da internet.

## 1. Ingress público em apenas duas linhas de código

O Portalite oferece suporte à interface padrão de Go [`net.Listener`](https://pkg.go.dev/net#Listener). Basta substituir o listener no framework web ou código de servidor existente para que passe a operar imediatamente.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config:** não há necessidade alguma de port forwarding, IP estático ou regras de entrada no firewall.
- **Compatibilidade padrão:** 100% compatível com qualquer biblioteca Go que utilize `net.Listener` padrão, incluindo `http.Server`, `grpc.Server`, Gin, Echo e Chi.

## 2. Essência: associação simultânea a múltiplos relays (Multi-Relay Binding)

A maioria das ferramentas de tunneling depende de um único endpoint; consequentemente, se o servidor de relay falhar, o serviço também é interrompido. **O Portalite conecta-se e opera simultaneamente com múltiplos servidores de relay.**

- **Failover sem interrupção:** mesmo que parte dos relays fique indisponível ou sofra latência de rede, os demais relays ativos continuam encaminhando o tráfego por meio do mesmo listener virtual.
- **Eliminação de ponto único de falha (SPOF):** desde que nem todas as sessões de relay sejam interrompidas simultaneamente, o loop `Accept()` da aplicação permanece ininterrupto.
- **Criptografia ponta a ponta (E2EE):** o tráfego é transmitido de forma criptografada, impedindo que o servidor de relay inspecione ou adultere os dados.
- **Reconexão automática e autorreparação (Self-Healing):** mesmo diante de interrupções temporárias de rede ou reinicializações de relay, sessões e tokens são renegociados automaticamente em background para restabelecer a conexão.

## 3. Uso imediato com uma única linha de CLI

Caso não esteja utilizando código Go ou precise realizar um teste rápido, basta informar o número da porta por meio da CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Imediatamente após a execução do comando, múltiplas URLs de relay são emitidas e o serviço torna-se acessível externamente.

## 4. Recursos leves, porém robustos

- **Dependências mínimas:** a redução de dependências de terceiros resulta em binários mais enxutos e builds mais rápidos.
- **Suporte a TLS & UDP:** além de tráfego TLS como HTTP/gRPC, serviços UDP, como servidores de jogos, também podem ser facilmente expostos por meio de backhaul com datagramas QUIC.

## Como começar

- Repositório GitHub: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Pacote Go: `go get gosuda.org/portalite`