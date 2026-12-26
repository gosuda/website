---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Místní MCP hub pro webové AI klienty'
description: Server MCP napsaný v jazyce Go (gosuda.org/webjjonku), který připojuje lokální repozitáře a shell prostředí ke klientům Gemini Web, ChatGPT Web a HTTP MCP prostřednictvím jediného persistentního endpointu.
language: cs
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web a ChatGPT Web očekávají jediný, stabilní koncový bod HTTPS. Práce s lokálním softwarem je zřídka statická; vývojáři se neustále pohybují mezi repozitáři, větvemi a shellovými prostředími. Většina lokálních nástrojů Model Context Protocol (MCP) vyžaduje samostatný server pro každou kódovou bázi nebo opakovanou rekonfiguraci konektoru pokaždé, když se změní zaměření. `gosuda.org/webjjonku` tuto překážku odstraňuje pomocí jediné binárky v Go, která odděluje trvale běžící server od jednotlivých projektových adresářů. Nevyžaduje žádnou automatizaci prohlížeče.

Každý profil (`work`, `personal` nebo `default`) spouští jeden Hub běžící na pozadí, který je jednou zaregistrován ve vašem MCP klientovi. V libovolné záložce terminálu `webjjonku up` připojí aktuální adresář přes lokální IPC a odešle snapshot v paměti jeho okolního shellového prostředí (`direnv`, `mise`, `AWS_PROFILE` a podobná lokální konfigurace). Několik repozitářů může sdílet jeden koncový bod prostřednictvím aliasů adresářů, například `api/` a `web/`. Samostatné chaty si zachovávají nezávislé výběry projektů a volitelné odpojené Git worktrees. Stisknutí `Ctrl-C` odpojí tuto složku a okamžitě zahodí její snapshot prostředí, zatímco sousední připojení zůstanou nedotčena.

```bash
# Terminál 1: připojí repozitář API pod profilem work
cd ~/work/api && webjjonku up --profile work --name api

# Terminál 2: připojí repozitář web ke stejnému Hubu
cd ~/work/web && webjjonku up --profile work --name web
```

## Vzdálený přístup a izolace

Loopback sockety zůstávají nedostupné z hostovaných webových klientů, proto `webjjonku` vystavuje Hub přes HTTPS prostřednictvím tří transportních režimů. S Portalem (`--tunnel portal`) obdrží každý profil vyhrazený HTTPS původ zabezpečený pomocí OAuth 2.1 nebo Bearer autentizace a přiřazený hostname přetrvá i přes restarty bez jakéhokoli externího serveru. Týmy provozující vlastní doménu mohou hostovat `webjjonku relay` za Caddy, Nginx, Fly.io nebo Cloud Run; režim relay poskytuje standardní OAuth nebo Bearer endpointy i Magic Link URL pro vlastní konektory bez autentizace. Pokud Caddy, Nginx nebo Tailscale Serve již ukončují TLS pro lokální služby, stačí přeposlat podcestu přímo na Hub.

Profily oddělují porty, přihlašovací údaje, trvalé poznámky, auditní logy a povolené e-mailové adresy pro Git commity. Umístění souboru `.webjjonku-profile` do nadřazeného adresáře umožní každému vnořenému repozitáři automaticky zdědit správný profil. Než jakýkoli nástroj spustí, Hub vynucuje zásady pro čtení, shell a Git push a omezuje přístup k souborům na připojené adresáře. Citlivé tokeny se redigují dříve, než odpovědi opustí hostitele, a kompaktní aktivitní logy se streamují přímo do terminálové záložky, odkud připojení vzniklo. Redakce výstupu nikdy nenahrazuje řízení přístupu, proto připojujte pouze adresáře a prostředí, která chcete skutečně zpřístupnit.

## Nástroje a instalace

Hub vystavuje 32 inženýrských nástrojů: vyhledávání napříč repozitáři, atomické editace s označením řádků ověřované před zápisem, diagnostiku z language serveru přímo v řádku, kontrolní body Git diff a odkládání artefaktů, které brání tomu, aby podrobný výstup příkazů zaplnil kontext modelu. Předkompilované archivy pro Linux, macOS a Windows jsou dostupné na [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Pro kompilaci ze zdrojového kódu nainstalujte Go 1.27.5 nebo novější a spusťte omezenou relaci pouze pro čtení:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentace

- **Repozitář na GitHubu**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Začínáme**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Průvodce systémovým promptem**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architektura a bezpečnost**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Nástroje a Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Reference CLI a relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
