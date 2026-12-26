---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: Udostępnianie usług localhost poprzez zdecentralizowane publiczne przekaźniki'
description: Udostępniaj lokalne usługi HTTP w publicznym internecie za pomocą jednego polecenia curl poprzez niewymagające uprawnień tunele Portal typu multi-relay, bez kont i instalacji plików binarnych.
language: pl
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal i Tunnel

Za pomocą AI możemy tworzyć programy w dowolnym miejscu.
Niezależnie jednak od tego, jak znakomity jest dany program, zazwyczaj istnieje on wyłącznie na własnym komputerze: na localhost.
![vibecon](/assets/images/portal/vibecon.webp)

Aby udostępnić go światu zewnętrznemu, trzeba zazwyczaj przejść przez skomplikowane etapy, takie jak konfiguracja routera, reguły zapory sieciowej, ustawienie publicznego adresu IP oraz konfiguracja tunelu.

A gdyby to wszystko dało się rozwiązać za pomocą jednego wiersza polecenia?

Dzięki tunelowi Portal możesz przekształcić swój lokalny program w usługę publiczną za pomocą zaledwie jednego polecenia.

## Udostępnij localhost publicznie

1. Najpierw uruchom swój program lokalnie.

2. Następnie wystarczy ten jeden wiersz:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Sprawdź, czy Twoja aplikacja jest już publicznie dostępna:
   - {app name}.portal.gosuda.org

## Multi-tenancy

Portal został zaprojektowany jako otwarta sieć, a nie pojedyncza usługa. Każdy może prowadzić przekaźnik portal relay, a pojedyncza aplikacja może być połączona z wieloma portalami jednocześnie w celu zapewnienia redundancji lub dystrybucji geograficznej.

```bash
# Publikuj jednocześnie w wielu przekaźnikach portal relay
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

Lista aktywnych publicznych portali jest utrzymywana w aplikacji Portal List (która sama jest hostowana w sieci Portal):
https://portal-list.portal.gosuda.org/

Stanowi to prawdziwie niewymagające zezwoleń środowisko publikowania, które nie jest zależne od żadnego konkretnego dostawcy ani infrastruktury.

## Porównanie z innymi usługami

Narzędzia takie jak ngrok i cloudflared są powszechnie stosowane do udostępniania lokalnych usług w publicznym internecie.  
Jednakże Portal zasadniczo różni się od nich zarówno pod względem filozofii projektu, jak i modelu użytkowania.

ngrok i cloudflared są scentralizowanymi usługami tunelowania opartymi na modelu SaaS.  
Przed użyciem wymagają założenia konta, wygenerowania tokenu, instalacji pliku binarnego oraz konfiguracji, a użytkownicy nieuchronnie podlegają politykom usług oraz modelom cenowym.

W przeciwieństwie do nich Portal Tunnel:

- Działa w jednym wierszu bez instalacji
- Publikuje natychmiast bez kont i tokenów
- Pozwala każdemu prowadzić przekaźnik relay
- Umożliwia pojedynczej aplikacji jednoczesne połączenie z wieloma portalami
- Jest czystą architekturą sieciową bez zależności od jakiegokolwiek konkretnego dostawcy

Cechy te plasują Portal Tunnel w zupełnie innej kategorii niż tradycyjne usługi tunelowania.