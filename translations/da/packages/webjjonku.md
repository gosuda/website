---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokal MCP Hub til web-AI-klienter'
description: En Go MCP server (gosuda.org/webjjonku), som tilknytter lokale repositories og shell environments til Gemini Web, ChatGPT Web og HTTP MCP-klienter via ét persistent endpoint.
language: da
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web og ChatGPT Web forventer ét enkelt, stabilt HTTPS-endpoint. Lokalt softwarearbejde er sjældent stationært; ingeniører bevæger sig konstant på tværs af repositories, branches og shell environments. De fleste lokale Model Context Protocol (MCP)-værktøjer gennemtvinger en separat server pr. kodebase eller gentagen rekonfiguration af connectors, hver gang fokus skifter. `gosuda.org/webjjonku` eliminerer denne friktion med én enkelt Go binary, der adskiller den persistente server fra individuelle projektmapper. Det kræver ingen browser automation.

Hver profil (`work`, `personal` eller `default`) kører en enkelt baggrunds-Hub, som registreres én gang i din MCP-klient. I en hvilken som helst terminalfane tilknytter `webjjonku up` den aktuelle mappe via lokal IPC og overfører et in-memory snapshot af det omgivende shell environment (`direnv`, `mise`, `AWS_PROFILE` og tilsvarende lokal konfiguration). Flere repositories kan dele ét endpoint gennem mappealiasser såsom `api/` og `web/`. Separate chats bevarer uafhængige projektvalg og valgfrie detached Git worktrees. Ved tryk på `Ctrl-C` frakobles den pågældende mappe, og dens environment snapshot kasseres øjeblikkeligt, mens tilstødende mounts forbliver uberørte.

```bash
# Terminal 1: tilknyt API-repositoriet under profilen work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: tilknyt web-repositoriet til den samme Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Fjernadgang og isolation

Loopback sockets forbliver utilgængelige fra hostede webklienter, så `webjjonku` eksponerer Hub'en over HTTPS via tre transport modes. Med Portal (`--tunnel portal`) modtager hver profil en dedikeret HTTPS-origin sikret med OAuth 2.1 eller Bearer authentication, og det tildelte hostname bevares på tværs af genstarter uden nogen ekstern server. Teams, der driver deres eget domæne, kan hoste `webjjonku relay` bag Caddy, Nginx, Fly.io eller Cloud Run; relay mode betjener standard OAuth- eller Bearer-endpoints samt Magic Link URLs til zero-auth custom connectors. Hvor Caddy, Nginx eller Tailscale Serve allerede terminerer TLS for lokale tjenester, er det tilstrækkeligt at videresende en subpath direkte til Hub'en.

Profiler adskiller porte, credentials, persistente noter, audit logs og tilladte Git commit emails. Ved at placere en `.webjjonku-profile`-fil i en overordnet mappe kan ethvert indlejret repository automatisk arve den korrekte profil. Før ethvert værktøj udføres, håndhæver Hub'en read-only-, shell- og Git push-politikker, samtidig med at filadgangen begrænses til tilknyttede mapper. Følsomme tokens gennemgår redaction, før svar forlader hosten, og kompakte aktivitetslogs streames direkte til den oprindelige terminalfane. Output redaction er aldrig en erstatning for adgangskontrol, så tilknyt udelukkende mapper og environments, som du har til hensigt at eksponere.

## Værktøjer og installation

Hub'en eksponerer 32 ingeniørværktøjer: søgning på tværs af repositories, linjetaggede atomic edits valideret før skrivning, inline language-server diagnostics, Git diff checkpoints samt artifact spilling, der forhindrer udførligt kommandooutput i at mætte modellens context. Forudbyggede arkiver til Linux, macOS og Windows er tilgængelige på [GitHub Releases](https://github.com/gosuda/webjjonku/releases). For at kompilere fra kildekode skal du installere Go 1.27.5 eller nyere og starte en begrænset read-only session:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentation

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Kom i gang**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Vejledning til systemprompter**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arkitektur og sikkerhed**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Værktøjer og Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI- og Relay-reference**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
