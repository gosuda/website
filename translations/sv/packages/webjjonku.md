---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokal MCP-hubb för webb-AI-klienter'
description: En Go MCP-server (gosuda.org/webjjonku) som kopplar lokala repositorier och skalmiljöer till Gemini Web, ChatGPT Web och HTTP MCP-klienter genom en enda persistent endpoint.
language: sv
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web och ChatGPT Web förväntar sig en enda, stabil HTTPS-slutpunkt. Lokalt programvaruarbete är sällan statiskt; ingenjörer rör sig ständigt mellan repositorier, grenar och skalmiljöer. De flesta lokala verktyg för Model Context Protocol (MCP) kräver antingen en separat server per kodbas eller upprepad omkonfiguration av kopplingen varje gång fokus flyttas. `gosuda.org/webjjonku` eliminerar denna friktion med en enda Go-binär som frikopplar den beständiga servern från enskilda projektkataloger. Den kräver ingen webbläsarautomation.

Varje profil (`work`, `personal` eller `default`) kör en enda Hub i bakgrunden som registreras en gång i din MCP-klient. I valfri terminalflik kopplar `webjjonku up` den aktuella katalogen via lokal IPC och överför en ögonblicksbild i minnet av dess omgivande skalmiljö (`direnv`, `mise`, `AWS_PROFILE` och liknande lokal konfiguration). Flera repositorier kan dela en och samma endpoint via katalogalias såsom `api/` och `web/`. Separata chattar behåller oberoende projektval och valfria fristående Git-worktrees. Genom att trycka på `Ctrl-C` kopplas den mappen bort och dess miljöögonblicksbild kasseras omedelbart, medan intilliggande anslutna kataloger förblir orörda.

```bash
# Terminal 1: bifoga API-repositoriet under profilen work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: bifoga webbrepositoriet till samma Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Fjärråtkomst och isolering

Loopback-sockets förblir onåbara för webbklienter i molnet, så `webjjonku` exponerar Hub över HTTPS via tre transportlägen. Med Portal (`--tunnel portal`) får varje profil en dedikerad HTTPS-origin som säkras med OAuth 2.1 eller Bearer-autentisering, och det tilldelade värdnamnet består över omstarter utan någon extern server. Team som driver sin egen domän kan köra `webjjonku relay` bakom Caddy, Nginx, Fly.io eller Cloud Run; relaläget tillhandahåller standardmässiga OAuth- eller Bearer-endpoints samt Magic Link-URL:er för anpassade anslutningar utan autentisering. Där Caddy, Nginx eller Tailscale Serve redan avslutar TLS för lokala tjänster räcker det att vidarebefordra en undersökväg direkt till Hub.

Profiler separerar portar, autentiseringsuppgifter, beständiga anteckningar, granskningsloggar och tillåtna e-postadresser för Git-commits. Genom att placera en fil `.webjjonku-profile` i en överordnad katalog ärver varje inbäddat repositorium automatiskt rätt profil. Innan något verktyg körs tillämpar Hub principer för skrivskyddad åtkomst, skal och Git push samt begränsar filåtkomsten till anslutna kataloger. Känsliga tokens maskeras innan svar lämnar värddatorn, och kompakta aktivitetsloggar strömmas direkt till den terminalflik där de startades. Maskering av utdata är aldrig en ersättning för åtkomstkontroll, så koppla endast de kataloger och miljöer du avser att exponera.

## Verktyg och installation

Hub exponerar 32 tekniska verktyg: sökning över flera repositorier, radmärkta atomära redigeringar som valideras innan de skrivs, diagnostik från språkservern inline, Git-diff-kontrollpunkter och artefaktutlagring som förhindrar att utförliga kommandoutdata mättar modellens kontext. Förkompilerade arkiv för Linux, macOS och Windows finns tillgängliga på [GitHub Releases](https://github.com/gosuda/webjjonku/releases). För att kompilera från källkod, installera Go 1.27.5 eller nyare och starta en begränsad skrivskyddad session:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentation

- **GitHub-förvar**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Komma igång**: [Engelska](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Guide för systemprompt**: [Engelska](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arkitektur och säkerhet**: [Engelska](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Verktyg och Hashline v2**: [Engelska](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referens för CLI och relay**: [Engelska](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
