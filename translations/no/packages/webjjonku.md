---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokal MCP Hub for Web AI Clients'
description: En Go MCP-server (gosuda.org/webjjonku) som kobler lokale repositorier og shell-miljøer til Gemini Web, ChatGPT Web og HTTP MCP-klienter gjennom ett vedvarende endepunkt.
language: "no"
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web og ChatGPT Web forventer ett enkelt, stabilt HTTPS-endepunkt. Lokalt programvarearbeid er sjelden stasjonært: ingeniører beveger seg konstant mellom repositorier, branches og shell-miljøer. De fleste lokale Model Context Protocol (MCP)-verktøy krever en egen server per kodebase, eller gjentatt rekonfigurering av connectoren hver gang fokus endres. `gosuda.org/webjjonku` fjerner denne friksjonen med én Go-binærfil som frikobler den vedvarende serveren fra enkeltstående prosjektmapper. Den krever ingen nettleserautomatisering.

Hver profil (`work`, `personal` eller `default`) kjører én bakgrunnshub som registreres én gang i MCP-klienten din. I hvilken som helst terminalfane kobler `webjjonku up` til gjeldende mappe via lokal IPC og overfører et øyeblikksbilde i minnet av det omkringliggende shell-miljøet (`direnv`, `mise`, `AWS_PROFILE` og lignende lokal konfigurasjon). Flere repositorier kan dele ett endepunkt gjennom mappealiaser som `api/` og `web/`. Separate chatter beholder uavhengige prosjektvalg og valgfrie frakoblede Git-worktrees. Ved å trykke `Ctrl-C` kobles den mappen fra og miljøøyeblikksbildet slettes umiddelbart, mens tilstøtende monteringer forblir urørt.

```bash
# Terminal 1: koble til API-repositoriet under arbeidsprofilen work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: koble web-repositoriet til samme Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Fjerntilgang og isolasjon

Loopback-sockets forblir utilgjengelige for hostede webklienter, så `webjjonku` eksponerer hubben over HTTPS gjennom tre transportmoduser. Med Portal (`--tunnel portal`) får hver profil en dedikert HTTPS-opprinnelse sikret med OAuth 2.1 eller Bearer-autentisering, og det tildelte vertsnavnet består på tvers av omstarter uten noen ekstern server. Team som driver eget domene kan være vert for `webjjonku relay` bak Caddy, Nginx, Fly.io eller Cloud Run; relay-modus tilbyr standard OAuth- eller Bearer-endepunkter, i tillegg til Magic Link-URL-er for egendefinerte connectorer uten autentisering. Der Caddy, Nginx eller Tailscale Serve allerede avslutter TLS for lokale tjenester, er det tilstrekkelig å videresende en underbane direkte til hubben.

Profiler skiller porter, legitimasjon, vedvarende notater, revisjonslogger og tillatte e-postadresser for Git-commits. Ved å plassere en fil `.webjjonku-profile` i en overordnet mappe, arver alle nøstede repositorier riktig profil automatisk. Før noe verktøy kjøres håndhever hubben retningslinjer for skrivebeskyttet tilgang, shell og Git push, og begrenser filtilgang til tilkoblede mapper. Sensitive tokens sladdes før svar forlater verten, og kompakte aktivitetslogger strømmes direkte til terminalfanen som opprinnelig startet dem. Sladding av utdata er aldri en erstatning for tilgangskontroll, så koble bare til mapper og miljøer du har tenkt å eksponere.

## Verktøy og installasjon

Hubben eksponerer 32 ingeniørverktøy: søk på tvers av repositorier, linjemerkede atomiske redigeringer som valideres før skriving, innebygd diagnostikk fra language server, Git diff-sjekkpunkter og artefaktspilling som forhindrer at detaljert kommandoutdata metter modellkonteksten. Ferdigbygde arkiver for Linux, macOS og Windows er tilgjengelige på [GitHub Releases](https://github.com/gosuda/webjjonku/releases). For å kompilere fra kildekode installerer du Go 1.27.5 eller nyere og starter en begrenset skrivebeskyttet økt:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentasjon

- **GitHub-repositorium**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Komme i gang**: [Engelsk](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Veiledning for System Prompt**: [Engelsk](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arkitektur og sikkerhet**: [Engelsk](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Verktøy og Hashline v2**: [Engelsk](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referanse for CLI og relay**: [Engelsk](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
