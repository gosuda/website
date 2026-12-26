---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokálny MCP Hub pre webové AI klienty'
description: Server MCP napísaný v jazyku Go (gosuda.org/webjjonku), ktorý pripája lokálne repozitáre a shellové prostredia ku klientom Gemini Web, ChatGPT Web a HTTP MCP prostredníctvom jedného trvalého koncového bodu.
language: sk
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web a ChatGPT Web vyžadujú jeden stabilný HTTPS koncový bod. Práca s lokálnym softvérom je zriedka statická; inžinieri sa neustále presúvajú medzi repozitármi, vetvami a shellovými prostrediami. Väčšina lokálnych nástrojov Model Context Protocol (MCP) si vynucuje samostatný server pre každú kódovú základňu alebo opakovanú rekonfiguráciu konektora pri každom prepnutí pozornosti. `gosuda.org/webjjonku` odstraňuje toto trenie pomocou jedinej binárky v jazyku Go, ktorá oddeľuje perzistentný server od jednotlivých adresárov projektov. Nevyžaduje žiadnu automatizáciu prehliadača.

Každý profil (`work`, `personal` alebo `default`) spúšťa jeden hlavný proces Hub na pozadí, ktorý sa v MCP klientovi zaregistruje iba raz. V ľubovoľnej karte terminálu `webjjonku up` pripojí aktuálny adresár cez lokálnu IPC komunikáciu a odošle snapshot v pamäti zo svojho okolitého shellového prostredia (`direnv`, `mise`, `AWS_PROFILE` a podobná lokálna konfigurácia). Viacero repozitárov môže zdieľať jeden koncový bod prostredníctvom aliasov adresárov, ako sú `api/` a `web/`. Samostatné konverzácie si zachovávajú nezávislé výbery projektov a voliteľné oddelené Git worktrees. Stlačenie `Ctrl-C` odpojí daný adresár a okamžite zahodí jeho snapshot prostredia, pričom susediace pripojenia zostanú nedotknuté.

```bash
# Terminal 1: pripojenie API repozitára pod profilom work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: pripojenie webového repozitára k tomuto istému Hubu
cd ~/work/web && webjjonku up --profile work --name web
```

## Vzdialený prístup a izolácia

Loopback sokety zostávajú nedostupné pre hostované webové klienty, preto `webjjonku` sprístupňuje Hub cez HTTPS prostredníctvom troch režimov prenosu. S Portal (`--tunnel portal`) dostane každý profil vyhradený HTTPS pôvod zabezpečený autentifikáciou OAuth 2.1 alebo Bearer, pričom pridelený názov hostiteľa pretrváva aj po reštartoch bez akéhokoľvek externého servera. Tímy prevádzkujúce vlastnú doménu môžu hostiť `webjjonku relay` za Caddy, Nginx, Fly.io alebo Cloud Run; režim relay poskytuje štandardné koncové body OAuth alebo Bearer, ako aj URL adresy Magic Link pre vlastné konektory bez autentifikácie. Ak už Caddy, Nginx alebo Tailscale Serve ukončujú TLS pre lokálne služby, postačí presmerovať podcestu priamo na Hub.

Profily oddeľujú porty, poverenia, perzistentné poznámky, auditné záznamy a povolené e-mailové adresy pre Git commity. Umiestnenie súboru `.webjjonku-profile` do nadradeného adresára umožní každému vnorenému repozitáru automaticky zdediť správny profil. Pred spustením akéhokoľvek nástroja Hub presadzuje politiky len na čítanie, shell a Git push, pričom prístup k súborom obmedzuje na pripojené adresáre. Citlivé tokeny sa pred odoslaním odpovedí mimo hostiteľa redigujú a stručné záznamy aktivity sa streamujú priamo do pôvodnej karty terminálu. Redakcia výstupu nikdy nenahrádza kontrolu prístupu, preto pripájajte iba adresáre a prostredia, ktoré máte v úmysle sprístupniť.

## Nástroje a inštalácia

Hub sprístupňuje 32 inžinierskych nástrojov: vyhľadávanie naprieč repozitármi, atomické úpravy označené riadkami, ktoré sa pred zápisom overujú, diagnostiku jazykového servera priamo v riadku, kontrolné body Git diff a odkladanie artefaktov, ktoré zabraňuje tomu, aby rozsiahly výstup príkazov zaplnil kontext modelu. Predkompilované archívy pre Linux, macOS a Windows sú dostupné na [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Na kompiláciu zo zdrojového kódu nainštalujte Go 1.27.5 alebo novší a spustite obmedzenú reláciu len na čítanie:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentácia

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Getting Started**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt Guide**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architecture and Security**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools and Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI and Relay Reference**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
