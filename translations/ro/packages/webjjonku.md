---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Local MCP Hub pentru clienții Web AI'
description: Un server MCP în Go (gosuda.org/webjjonku) care atașează depozite locale și medii shell la Gemini Web, ChatGPT Web și clienți HTTP MCP, printr-un singur endpoint persistent.
language: ro
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web și ChatGPT Web necesită un singur endpoint HTTPS, stabil. Lucrul local cu software nu este rareori staționar; inginerii trec constant între depozite, ramuri și medii de shell. Majoritatea instrumentelor locale Model Context Protocol (MCP) impun un server separat pentru fiecare bază de cod sau o reconfigurare repetată a conectorului ori de câte ori se schimbă contextul de lucru. `gosuda.org/webjjonku` elimină această fricțiune printr-un singur binar Go, care desparte serverul persistent de directoarele proiectelor individuale. Nu necesită automatizare de browser.

Fiecare profil (`work`, `personal` sau `default`) rulează un singur Hub în fundal, înregistrat o dată în clientul MCP. În orice tab de terminal, `webjjonku up` atașează directorul curent prin IPC local și transmite un instantaneu în memorie al mediului său de shell ambiental (`direnv`, `mise`, `AWS_PROFILE` și configurații locale similare). Mai multe depozite pot împărți un singur endpoint prin alias-uri de directoare, precum `api/` și `web/`. Conversațiile separate păstrează selecții independente de proiecte și worktree-uri Git detașate, opționale. Apăsarea `Ctrl-C` detașează acel folder și elimină imediat instantaneul său de mediu, în timp ce montările adiacente rămân neatinse.

```bash
# Terminalul 1: atașează depozitul API sub profilul work
cd ~/work/api && webjjonku up --profile work --name api

# Terminalul 2: atașează depozitul web la același Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Acces de la distanță și izolare

Socket-urile loopback rămân inaccesibile clienților web găzduiți, așadar `webjjonku` expune Hub-ul prin HTTPS, prin trei moduri de transport. Cu Portal (`--tunnel portal`), fiecare profil primește o origine HTTPS dedicată, securizată prin OAuth 2.1 sau autentificare Bearer, iar numele de gazdă atribuit persistă după reporniri, fără niciun server extern. Echipele care își operează propriul domeniu pot găzdui `webjjonku relay` în spatele Caddy, Nginx, Fly.io sau Cloud Run; modul relay servește endpoint-uri standard OAuth sau Bearer, precum și URL-uri Magic Link pentru conectori personalizați fără autentificare. Acolo unde Caddy, Nginx sau Tailscale Serve termină deja TLS pentru servicii locale, este suficient să redirecționați direct un subpath către Hub.

Profilurile segregă porturile, acreditivele, notele persistente, jurnalele de audit și adresele de e-mail permise pentru commit-urile Git. Plasarea unui fișier `.webjjonku-profile` într-un director părinte permite fiecărui depozit imbricat să moștenească automat profilul potrivit. Înainte ca vreun instrument să se execute, Hub-ul aplică politici pentru citire-doar, shell și push Git, restricționând accesul la fișiere la directoarele atașate. Tokenurile sensibile sunt redactate înainte ca răspunsurile să părăsească gazda, iar jurnalele compacte de activitate sunt transmise direct către tab-ul de terminal de origine. Redactarea ieșirii nu înlocuiește niciodată controlul accesului, așa că atașați doar directoarele și mediile pe care intenționați să le expuneți.

## Instrumente și instalare

Hub-ul expune 32 de instrumente de inginerie: căutare între depozite, modificări atomice etichetate pe linii, validate înainte de scriere, diagnostice inline de la serverul de limbaj, puncte de control Git diff și „artifact spilling”, care previne ca rezultatele extinse ale comenzilor să saturize contextul modelului. Arhivele precompilate pentru Linux, macOS și Windows sunt disponibile pe [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Pentru a compila din sursă, instalați Go 1.27.5 sau o versiune mai nouă și lansați o sesiune restricționată, doar pentru citire:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentație

- **Repository GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Primii pași**: [engleză](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Ghid pentru promptul de sistem**: [engleză](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arhitectură și securitate**: [engleză](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Instrumente și Hashline v2**: [engleză](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referință CLI și relay**: [engleză](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
