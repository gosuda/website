---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokalny MCP Hub dla internetowych klientów AI'
description: Serwer Go MCP (gosuda.org/webjjonku), który dołącza lokalne repozytoria i środowiska powłoki do Gemini Web, ChatGPT Web oraz klientów HTTP MCP poprzez jeden trwały endpoint.
language: pl
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web oraz ChatGPT Web oczekują pojedynczego, stabilnego endpointu HTTPS. Lokalna praca nad oprogramowaniem rzadko ma charakter stacjonarny; inżynierowie nieustannie przemieszczają się pomiędzy repozytoriami, gałęziami i środowiskami powłoki. Większość lokalnych narzędzi Model Context Protocol (MCP) wymusza uruchamianie odrębnego serwera dla każdej bazy kodu lub powtarzalną rekonfigurację konektora przy każdej zmianie kontekstu pracy. `gosuda.org/webjjonku` eliminuje tę niedogodność za pomocą pojedynczego pliku binarnego Go, który oddziela trwały serwer od poszczególnych katalogów projektowych. Nie wymaga żadnej automatyzacji przeglądarki.

Każdy profil (`work`, `personal` lub `default`) uruchamia pojedynczy Hub działający w tle, rejestrowany jednorazowo w kliencie MCP. W dowolnej karcie terminala polecenie `webjjonku up` dołącza bieżący katalog za pośrednictwem lokalnego IPC i przesyła w pamięci migawkę (snapshot) jego otaczającego środowiska powłoki (`direnv`, `mise`, `AWS_PROFILE` oraz podobnej konfiguracji lokalnej). Kilka repozytoriów może współdzielić jeden endpoint dzięki aliasom katalogów, takim jak `api/` oraz `web/`. Odrębne konwersacje zachowują niezależny wybór projektów oraz opcjonalne odłączone drzewa robocze Git (worktrees). Naciśnięcie kombinacji `Ctrl-C` odłącza ten folder i natychmiast usuwa jego migawkę środowiska, podczas gdy sąsiednie montowania pozostają nienaruszone.

```bash
# Terminal 1: dołącz repozytorium API w ramach profilu work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: dołącz repozytorium web do tego samego Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Zdalny dostęp i izolacja

Gniazda pętli zwrotnej (loopback) pozostają nieosiągalne dla hostowanych klientów internetowych, dlatego `webjjonku` udostępnia Hub przez HTTPS w trzech trybach transportu. W trybie Portal (`--tunnel portal`) każdy profil otrzymuje dedykowany origin HTTPS zabezpieczony uwierzytelnianiem OAuth 2.1 lub Bearer, a przypisana nazwa hosta zachowuje trwałość pomiędzy restartami bez udziału jakiegokolwiek serwera zewnętrznego. Zespoły dysponujące własną domeną mogą hostować `webjjonku relay` za serwerem Caddy, Nginx, Fly.io lub Cloud Run; tryb relay obsługuje standardowe endpointy OAuth lub Bearer, a także adresy URL Magic Link dla niestandardowych konektorów niewymagających uwierzytelniania. W środowiskach, w których Caddy, Nginx lub Tailscale Serve obsługują już terminację TLS dla usług lokalnych, wystarczające jest przekierowanie podścieżki bezpośrednio do Hub.

Profile odseparowują porty, poświadczenia, trwałe notatki, logi audytu oraz dozwolone adresy e-mail dla zatwierdzeń Git. Umieszczenie pliku `.webjjonku-profile` w katalogu nadrzędnym pozwala każdemu zagnieżdżonemu repozytorium automatycznie dziedziczyć właściwy profil. Przed wykonaniem jakiegokolwiek narzędzia Hub egzekwuje polityki trybu tylko do odczytu (read-only), powłoki oraz Git push, ograniczając jednocześnie dostęp do plików wyłącznie do dołączonych katalogów. Wrażliwe tokeny podlegają redakcji (maskowaniu), zanim odpowiedzi opuszczą hosta, a zwięzłe logi aktywności są strumieniowane bezpośrednio do źródłowej karty terminala. Maskowanie danych wyjściowych nigdy nie zastępuje kontroli dostępu, dlatego należy dołączać wyłącznie te katalogi i środowiska, które zamierza się udostępnić.

## Narzędzia i instalacja

Hub udostępnia 32 narzędzia inżynierskie: wyszukiwanie w wielu repozytoriach, atomowe edycje z tagowaniem linii walidowane przed zapisem, wbudowaną diagnostykę language-server, punkty kontrolne Git diff oraz mechanizm artifact spilling zapobiegający przepełnieniu kontekstu modelu przez rozwlekłe wyniki poleceń. Gotowe archiwa dla systemów Linux, macOS oraz Windows są dostępne na stronie [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Aby skompilować narzędzie ze źródeł, należy zainstalować Go 1.27.5 lub nowszy i uruchomić sesję z ograniczeniami w trybie tylko do odczytu:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentacja

- **Repozytorium GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Pierwsze kroki**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Przewodnik po system prompt**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architektura i bezpieczeństwo**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Narzędzia i Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Dokumentacja referencyjna CLI i Relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
