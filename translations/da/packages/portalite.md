---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: Letvægts Portal Go SDK baseret på multi-relay binding og standard net.Listener'
description: En letvægts Portal client og CLI med understøttelse af Go standard net.Listener interface, samtidig binding til flere relays, end-to-end encryption (E2EE) og automatisk session recovery.
language: da
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

I en tidligere præsentation af [Portal](https://github.com/gosuda/portal) belyste vi en central udfordring ved det moderne web. Med fremkomsten af AI-kodningsværktøjer kan enhver nu skabe et website, men selve offentliggørelsen forbliver fortsat monopoliseret af store platforme og cloud-tjenester. Portal er et projekt, der adskiller webhosting fra indholdsproduktion og forbinder individuelle lokale services med resten af verden via end-to-end encrypted relays, hvorved retten til at publicere føres tilbage til den enkelte.

## Annoncering af Portalite

I dag annoncerer jeg [Portalite](https://github.com/gosuda/portalite). Portalite er **en ultralet Portal client og Go SDK bygget med minimale dependencies**.

Hvis Portal udgør filosofien om "hvordan vi forandrer webbet", er Portalite det tyndeste bindemiddel, der fæstner denne filosofi til udviklerens applikation. Uden kompliceret cloud-konfiguration eller deployment pipelines kan udviklere importere SDK'et og tilføje blot få linjer kode for at integrere Portal ingress i deres applikation. I samme øjeblik applikationen startes, bliver en server, der tidligere kun eksisterede lokalt, en offentlig service, som kan tilgås fra ethvert sted på internettet.

## 1. Offentlig ingress på to linjer kode

Portalite understøtter Gos standardinterface [`net.Listener`](https://pkg.go.dev/net#Listener). Det fungerer øjeblikkeligt blot ved at udskifte listeneren i det eksisterende webframework eller serverkode.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config:** Der kræves overhovedet ingen port forwarding, statiske IP-adresser eller firewall inbound rules.
- **Standardkompatibilitet:** 100 % kompatibel med alle Go-biblioteker, der anvender standard `net.Listener`, herunder `http.Server`, `grpc.Server`, Gin, Echo og Chi.

## 2. Kernen: Samtidig binding til flere relays (Multi-Relay Binding)

De fleste tunneling-værktøjer afhænger af et enkelt endpoint, hvilket medfører, at servicen afbrydes, hvis relay-serveren går ned. **Portalite forbinder sig til flere relay-servere samtidigt.**

- **Afbrydelsesfri fejlisolering (Failover):** Selvom nogle af de tilknyttede relays går ned eller oplever netværksforsinkelse, fortsætter de øvrige aktive relays med at modtage trafik gennem den samme virtuelle listener.
- **Eliminering af Single Point of Failure (SPOF):** Så længe ikke alle relay sessions afbrydes på samme tid, stoppes applikationens `Accept()`-loop ikke.
- **End-to-end encryption (E2EE):** Trafikken videresendes i krypteret form, så relay-serveren hverken kan inspicere eller manipulere data.
- **Automatisk genoprettelse og Self-Healing:** Ved midlertidige netværksafbrydelser eller genstart af relays genforhandles sessions og tokens automatisk i baggrunden for at gendanne forbindelsen.

## 3. Øjeblikkelig anvendelse med én CLI-kommando

Hvis der ikke anvendes Go-kode, eller hvis der er behov for en hurtig test, kan man blot angive portnummeret via CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Umiddelbart efter udførelsen af kommandoen udstedes der multi-relay URL'er, og servicen er straks tilgængelig udefra.

## 4. Letvægts, men kraftfulde funktioner

- **Minimale dependencies:** Ved at eliminere tredjeparts-dependencies holdes binæren let, og build-tiden forbliver kort.
- **Understøttelse af TLS & UDP:** Ud over TLS-trafik såsom HTTP/gRPC kan UDP-services som spilservere også nemt eksponeres via QUIC datagram backhaul.

## Kom i gang

- GitHub-repository: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Go-pakke: `go get gosuda.org/portalite`