---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: Lekkie SDK Portal dla Go oparte na wiązaniu multi-relay i standardowym net.Listener'
description: Lekki klient Portal oraz CLI obsługujące standardowy interfejs net.Listener języka Go, jednoczesne wiązanie z wieloma przekaźnikami (multi-relay), szyfrowanie end-to-end (E2EE) oraz automatyczne przywracanie sesji.
language: pl
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Przedstawiając wcześniej projekt [Portal](https://github.com/gosuda/portal), omówiliśmy problemy współczesnej sieci web. Wraz z pojawieniem się narzędzi AI do programowania każdy może stworzyć stronę internetową, jednak jej publiczne udostępnienie światu wciąż pozostaje w domenie monopolistycznych platform i dostawców usług cloud. Portal to projekt, który oddziela hosting od tworzenia treści i łączy lokalne usługi indywidualnych twórców z całym światem za pośrednictwem przekaźników szyfrowanych end-to-end, przywracając jednostce prawo do publikowania.

## Przedstawiamy Portalite

Dzisiaj ogłaszam wydanie [Portalite](https://github.com/gosuda/portalite). Portalite to **ultralekki klient Portal oraz SDK dla Go zbudowany z minimalną liczbą zależności**.

Jeśli Portal stanowi filozofię odpowiadającą na pytanie „jak zmienić sieć web”, to Portalite jest najcieńszą warstwą spajającą, która dołącza tę filozofię do aplikacji programisty. Bez skomplikowanej konfiguracji chmury czy potoków wdrożeniowych wystarczy zaimportować SDK i dodać kilka wierszy kodu, aby wyposażyć swoją aplikację w ingress sieci Portal. W chwili uruchomienia aplikacji serwer działający dotąd wyłącznie lokalnie staje się usługą publiczną dostępną z dowolnego miejsca w internecie.

## 1. Publiczny ingress w dwóch wierszach kodu

Portalite wspiera standardowy interfejs języka Go [`net.Listener`](https://pkg.go.dev/net#Listener). Wystarczy podmienić listener w istniejącym frameworku webowym lub kodzie serwera, aby rozwiązanie natychmiast zaczęło działać.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config:** Nie wymaga konfiguracji przekierowania portów, stałego adresu IP ani reguł przychodzących zapory sieciowej.
- **Standardowa kompatybilność:** Jest w 100% kompatybilny ze wszystkimi bibliotekami Go wykorzystującymi standardowy interfejs `net.Listener`, takimi jak `http.Server`, `grpc.Server`, Gin, Echo czy Chi.

## 2. Istota rozwiązania: jednoczesne wiązanie multi-relay (Multi-Relay Binding)

Większość narzędzi do tunelowania opiera się na pojedynczym punkcie końcowym, przez co awaria serwera relay powoduje przerwanie działania usługi. **Portalite łączy się jednocześnie z wieloma serwerami relay.**

- **Nieprzerwana izolacja awarii (Failover):** Nawet jeśli część przekaźników przestanie odpowiadać lub wystąpią opóźnienia sieciowe, pozostałe aktywne przekaźniki kontynuują kierowanie ruchu przez ten sam wirtualny listener.
- **Eliminacja pojedynczego punktu awarii (SPOF):** Dopóki wszystkie sesje relay nie zostaną jednocześnie zerwane, pętla `Accept()` aplikacji nie ulega przerwaniu.
- **Szyfrowanie end-to-end (E2EE):** Ruch jest przekazywany w postaci zaszyfrowanej, dzięki czemu serwery relay nie mogą go podejrzeć ani zmodyfikować.
- **Automatyczne ponowne łączenie i samonaprawa (Self-Healing):** Nawet w przypadku przejściowej utraty połączenia sieciowego lub ponownego uruchomienia przekaźnika sesje oraz tokeny są automatycznie renegocjowane w tle w celu przywrócenia łączności.

## 3. Natychmiastowe użycie jednym poleceniem CLI

Jeśli nie piszesz kodu w Go lub potrzebujesz szybkiego testu, wystarczy przekazać numer portu poprzez CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Natychmiast po wykonaniu polecenia przydzielane są adresy URL dla wielu przekaźników i usługa staje się bezpośrednio dostępna z zewnątrz.

## 4. Lekkie, lecz zaawansowane możliwości

- **Minimalne zależności:** Ograniczenie zależności firm trzecich sprawia, że plik binarny jest lekki, a proces kompilacji szybki.
- **Wsparcie dla TLS i UDP:** Oprócz ruchu TLS, takiego jak HTTP czy gRPC, możliwe jest również łatwe udostępnianie usług UDP, na przykład serwerów gier, za pośrednictwem kanału zwrotnego opartego na datagramach QUIC.

## Jak zacząć

- Repozytorium GitHub: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Pakiet Go: `go get gosuda.org/portalite`