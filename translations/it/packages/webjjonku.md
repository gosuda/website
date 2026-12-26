---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Hub MCP locale per client AI web'
description: Un server MCP in Go (gosuda.org/webjjonku) che collega repository locali e ambienti shell a Gemini Web, ChatGPT Web e client MCP HTTP tramite un unico endpoint persistente.
language: it
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web e ChatGPT Web richiedono un unico endpoint HTTPS stabile. Il lavoro di sviluppo locale raramente è statico; gli ingegneri si spostano continuamente tra repository, branch e ambienti di shell. La maggior parte degli strumenti locali basati su Model Context Protocol (MCP) richiede un server separato per ogni codebase oppure una riconfigurazione ripetuta del connettore ogni volta che il focus cambia. `gosuda.org/webjjonku` elimina questo attrito con un unico binario Go che disaccoppia il server persistente dalle singole directory di progetto. Non richiede alcuna automazione del browser.

Ogni profilo (`work`, `personal` o `default`) esegue un singolo Hub in background, registrato una sola volta nel client MCP. In qualsiasi scheda del terminale, `webjjonku up` collega la directory corrente tramite IPC locale e trasmette un'istantanea in memoria del relativo ambiente di shell (`direnv`, `mise`, `AWS_PROFILE` e configurazioni locali analoghe). Più repository possono condividere un unico endpoint tramite alias di directory come `api/` e `web/`. Chat separate mantengono selezioni di progetto indipendenti e worktree Git distaccati facoltativi. Premendo `Ctrl-C` si distacca quella cartella e si scarta immediatamente la sua istantanea dell'ambiente, mentre gli altri mount adiacenti restano invariati.

```bash
# Terminale 1: collega il repository API nel profilo work
cd ~/work/api && webjjonku up --profile work --name api

# Terminale 2: collega il repository web allo stesso Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Accesso remoto e isolamento

I socket di loopback restano irraggiungibili dai client web ospitati, pertanto `webjjonku` espone l'Hub tramite HTTPS attraverso tre modalità di trasporto. Con Portal (`--tunnel portal`), ogni profilo riceve un'origine HTTPS dedicata protetta da autenticazione OAuth 2.1 o Bearer, e il nome host assegnato persiste tra i riavvii senza alcun server esterno. I team che gestiscono un proprio dominio possono ospitare `webjjonku relay` dietro Caddy, Nginx, Fly.io o Cloud Run; la modalità relay serve endpoint OAuth o Bearer standard, nonché URL Magic Link per connettori personalizzati senza autenticazione. Quando Caddy, Nginx o Tailscale Serve terminano già il TLS per servizi locali, è sufficiente inoltrare direttamente un sottopercorso all'Hub.

I profili separano porte, credenziali, note persistenti, log di audit e indirizzi email dei commit Git consentiti. Collocando un file `.webjjonku-profile` in una directory padre, ogni repository annidato eredita automaticamente il profilo corretto. Prima dell'esecuzione di qualsiasi strumento, l'Hub applica le politiche di sola lettura, shell e push Git, limitando l'accesso ai file alle directory collegate. I token sensibili vengono oscurati prima che le risposte lascino l'host, e log di attività compatti vengono trasmessi direttamente alla scheda del terminale di origine. L'oscuramento dell'output non sostituisce mai il controllo degli accessi, quindi collega solo le directory e gli ambienti che intendi esporre.

## Strumenti e installazione

L'Hub espone 32 strumenti di ingegneria: ricerca cross-repository, modifiche atomiche con tag di riga validate prima della scrittura, diagnostiche inline del language server, checkpoint di diff Git e spostamento degli artefatti, che impedisce all'output verboso dei comandi di saturare il contesto del modello. Archivi precompilati per Linux, macOS e Windows sono disponibili su [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Per compilare dal sorgente, installa Go 1.27.5 o successiva e avvia una sessione ristretta in sola lettura:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentazione

- **Repository GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Primi passi**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Guida al System Prompt**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architettura e sicurezza**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Strumenti e Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Riferimento CLI e relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
