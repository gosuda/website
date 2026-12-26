---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokale MCP Hub voor Web AI Clients'
description: Een Go MCP-server (gosuda.org/webjjonku) die lokale repositories en shell-omgevingen koppelt aan Gemini Web, ChatGPT Web en HTTP MCP-clients via één persistent endpoint.
language: nl
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web en ChatGPT Web verwachten één stabiel HTTPS-eindpunt. Lokaal softwarewerk is zelden stationair; ontwikkelaars verplaatsen zich voortdurend tussen repositories, branches en shell-omgevingen. De meeste lokale Model Context Protocol (MCP)-tools vereisen een afzonderlijke server per codebase, of herhaalde herconfiguratie van de connector wanneer de focus verschuift. `gosuda.org/webjjonku` elimineert die wrijving met één Go-binary die de persistente server ontkoppelt van afzonderlijke projectmappen. Er is geen browserautomatisering nodig.

Elk profiel (`work`, `personal` of `default`) draait één achtergrond-Hub die eenmaal is geregistreerd in uw MCP-client. In elk terminaltabblad koppelt `webjjonku up` de huidige map via lokale IPC en verzendt een in-memory snapshot van de ambiente shell-omgeving (`direnv`, `mise`, `AWS_PROFILE` en vergelijkbare lokale configuratie). Meerdere repositories kunnen via mapaliassen zoals `api/` en `web/` één eindpunt delen. Afzonderlijke chats behouden onafhankelijke projectselecties en optionele losgekoppelde Git-worktrees. Door `Ctrl-C` in te drukken, wordt die map onmiddellijk losgekoppeld en wordt de omgevingssnapshot verwijderd, terwijl naburige koppelingen onaangetast blijven.

```bash
# Terminal 1: koppel de API-repository onder het work-profiel
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: koppel de web-repository aan dezelfde Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Externe toegang en isolatie

Loopback-sockets blijven onbereikbaar voor gehoste webclients, dus `webjjonku` stelt de Hub via HTTPS beschikbaar in drie transportmodi. Met Portal (`--tunnel portal`) krijgt elk profiel een eigen HTTPS-oorsprong, beveiligd met OAuth 2.1- of Bearer-authenticatie, en blijft de toegewezen hostnaam na herstarts behouden zonder externe server. Teams die hun eigen domein beheren, kunnen `webjjonku relay` hosten achter Caddy, Nginx, Fly.io of Cloud Run; de relaymodus biedt standaard OAuth- of Bearer-eindpunten, evenals Magic Link-URL's voor custom connectors zonder authenticatie. Wanneer Caddy, Nginx of Tailscale Serve al TLS beëindigt voor lokale services, volstaat het om een subpad rechtstreeks door te sturen naar de Hub.

Profielen scheiden poorten, inloggegevens, persistente notities, auditlogs en toegestane Git-commit-e-mailadressen. Door een `.webjjonku-profile`-bestand in een bovenliggende map te plaatsen, erft elke geneste repository automatisch het juiste profiel. Voordat een tool wordt uitgevoerd, handhaaft de Hub beleid voor alleen-lezen, shell- en Git-push-bewerkingen, en beperkt het de bestandstoegang tot gekoppelde mappen. Gevoelige tokens worden geredigeerd voordat antwoorden de host verlaten, en compacte activiteitenlogs worden rechtstreeks naar het terminaltabblad van herkomst gestreamd. Redactie van uitvoer is nooit een vervanging voor toegangscontrole, dus koppel alleen mappen en omgevingen die u daadwerkelijk wilt blootstellen.

## Tools en installatie

De Hub biedt 32 engineeringtools: zoeken over repositories heen, regelgetagde atomische bewerkingen die vóór het wegschrijven worden gevalideerd, inline diagnostiek van language servers, Git-diff-checkpoints en artifact-spilling, waardoor uitgebreide commando-uitvoer de modelcontext niet verzadigt. Kant-en-klare archieven voor Linux, macOS en Windows zijn beschikbaar op [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Om vanuit de broncode te compileren, installeert u Go 1.27.5 of nieuwer en start u een beperkte sessie met alleen-lezen rechten:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentatie

- **GitHub-repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Aan de slag**: [Engels](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Gids voor systeemprompts**: [Engels](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architectuur en beveiliging**: [Engels](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools en Hashline v2**: [Engels](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI- en relay-referentie**: [Engels](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
