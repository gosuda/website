---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: Eksponér localhost-services over decentraliserede offentlige relays'
description: Eksponér lokale HTTP-services på det offentlige internet med en enkelt curl-kommando over multi-relay, permissionless Portal tunnels uden konti eller installation af binære filer.
language: da
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal og Tunnel

Vi kan skabe programmer overalt med AI.
Men uanset hvor fremragende et program er, lever det som regel kun på ens egen computer: på localhost.
![vibecon](/assets/images/portal/vibecon.webp)

For at eksponere det for omverdenen må man normalt gennemgå komplicerede trin såsom routerkonfiguration, firewall rules, opsætning af offentlig IP og tunnel-konfiguration.

Hvad nu hvis alt dette kunne løses med én enkelt kommandolinje?

Med Portals tunnel kan man forvandle sit lokale program til en offentlig service med blot én kommando.

## Gør localhost offentlig

1. Start først programmet lokalt.

2. Derefter er denne ene linje alt, hvad der behøves:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Kontrollér, at applikationen nu er offentligt tilgængelig:
   - {app name}.portal.gosuda.org

## Multi-tenancy

Portal er designet som et åbent netværk og ikke som en enkeltstående service. Enhver kan drive et portal relay, og en enkelt applikation kan forbindes til flere portals samtidigt af hensyn til redundans eller geografisk distribution.

```bash
# Publicér til flere portal relays på én gang
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

En liste over aktive offentlige portals vedligeholdes i Portal List-applikationen (som selv hostes på Portal-netværket):
https://portal-list.portal.gosuda.org/

Dette udgør et reelt permissionless publiceringsmiljø, der ikke er afhængigt af nogen specifik udbyder eller infrastruktur.

## Sammenligning med andre services

Værktøjer som ngrok og cloudflared anvendes i vid udstrækning til at eksponere lokale services på det offentlige internet.  
Portal adskiller sig dog fundamentalt i både designfilosofi og anvendelsesmodel.

ngrok og cloudflared er centraliserede, SaaS-baserede tunneling-services.  
De kræver kontooprettelse, udstedelse af tokens, installation af binære filer og konfiguration før brug, og brugerne er uundgåeligt underlagt servicepolitikker og prismodeller.

I modsætning hertil gælder følgende for Portal Tunnel:

- Kører på én linje uden installation
- Publicerer øjeblikkeligt uden konti eller tokens
- Tillader enhver at drive et relay
- Gør det muligt for en enkelt applikation at forbinde til flere portals samtidigt
- Er en ren netværksarkitektur uden afhængighed af nogen specifik vendor

Disse egenskaber placerer Portal Tunnel i en helt anden kategori end traditionelle tunneling-services.