---
id: c8521a94e7b04d3ca6189f4e2d53c728
author: gosunuts
title: 'Zero Trust: W co powinna wierzyć organizacja pozbawiona domyślnego zaufania?'
description: Dlaczego rozszerzanie modelu Zero Trust na zarządzanie bezpieczeństwem często myli nieufność wobec wiedzy dziedzinowej z bezpieczeństwem, oraz jak oprzeć weryfikację na granicach zaufania, niezmiennikach, wykonywalnych dowodach i ograniczonym promieniu rażenia (blast radius).
language: pl
date: 2026-11-10T06:40:00Z
path: /blog/posts/zero-trust-what-should-an-organization-believe-zc8521a94
category: members
---

## Zero Trust a zarządzanie bezpieczeństwem

W architekturze bezpieczeństwa idea Zero Trust jest prosta: należy porzucić domyślne zaufanie oparte na lokalizacji sieciowej lub własności zasobu i weryfikować każde żądanie dostępu w sposób jawny.

Problemy pojawiają się, gdy organizacje przenoszą tę zasadę sieciową na zarządzanie bezpieczeństwem i procesy wytwarzania oprogramowania (SSDLC). Połączone z presją zgodności z przepisami i unikaniem odpowiedzialności, hasło „ograniczanie domniemanego dostępu" po cichu przekształca się w „nieufność wobec technicznego osądu inżynierów".

Są to dwie bardzo różne koncepcje. Zero Trust eliminuje nieweryfikowane uprawnienia; nigdy nie miał na celu podważania wiedzy eksperckiej w danej dziedzinie. Pomylenie tych dwóch pojęć prowadzi do sytuacji, w której organizacja mnoży gremia przeglądowe i etapy zatwierdzania, jednocześnie tracąc kontrolę nad tym, czy oprogramowanie jest rzeczywiście bezpieczne.

## Asymetria wiedzy eksperckiej

Oprogramowanie produkcyjne jest na tyle wyspecjalizowane, że recenzenci rzadko dysponują pełnym kontekstem autora. W obszarach takich jak blockchain, gdzie protokoły konsensusu, kryptografia i systemy rozproszone nakładają się na siebie, luka dziedzinowa między inżynierem piszącym kod a zespołem go recenzującym jest znaczna.

Każda organizacja technologiczna napotyka w tym miejscu dokładnie ten sam dylemat. Jeśli bezpośrednio zaufa decyzjom autora, pozostawia przestrzeń dla ludzkich błędów lub złośliwych zmian. Jeśli natomiast niezależnie weryfikuje każdą decyzję niskiego poziomu, musi utrzymywać równoległy zespół o dokładnie takiej samej specjalistycznej głębi jak twórcy. Weryfikacja ma realny koszt.

Najgorszy scenariusz pojawia się wtedy, gdy organizacja zaostrza uprawnienia do zatwierdzania, ignorując tę lukę kompetencyjną. Deweloper, który napisał kod, wie, gdzie znajdują się rzeczywiste zagrożenia, podczas gdy uprawnienia do akceptacji należą do podmiotu, który nie jest w stanie bezpośrednio audytować tych mechanizmów.

Z tego punktu przeglądy bezpieczeństwa zwykle zsuwają się w jeden z dwóch nawyków. Recenzenci albo bezrefleksyjnie zatwierdzają wniosek autora, aby odnotować, że kontrola miała miejsce, albo sięgają po ogólne listy kontrolne zgodności i żądają obszernych dokumentów uzasadniających, ponieważ nie mogą bezpośrednio ocenić kodu.

Bezrefleksyjne zatwierdzanie nie daje żadnej niezależnej weryfikacji. Maratony biurokratycznej dokumentacji spowalniają wdrożenia, nie wykrywając przy tym błędów. Tymczasem kierownictwo zakłada, że zaufanie zostało wyeliminowane, podczas gdy w rzeczywistości zostało ono jedynie przeniesione z inżyniera do procesu zatwierdzania. Posiadanie udokumentowanej procedury nic nie mówi o tym, czy ta procedura jest w stanie wykryć wadę. Uprawnienia zatwierdzającego nie mogą zastąpić kompetencji dziedzinowych.

## Zamykanie luki

Nic z powyższego nie przemawia za przyznawaniem inżynierom nieograniczonych uprawnień operacyjnych. Pisanie kodu i posiadanie uprawnień produkcyjnych to odrębne role. Praktyczne pytanie brzmi, jak utrzymać niezależność weryfikacji, jednocześnie kontrolując jej koszt i lukę kompetencyjną.

1. Skoncentruj przegląd na granicach zaufania i niezmiennikach.
   Przegląd każdego modułu z jednakową głębokością marnuje cenny czas wysoko wyspecjalizowanych ekspertów. Inżynierowie powinni projektować jawne, wąskie granice zaufania, a recenzenci bezpieczeństwa powinni sprawdzać, czy niezmienniki obowiązujące na tych granicach są zachowane oraz które modele zagrożeń zostały pominięte. Tam, gdzie sama implementacja stanowi granicę bezpieczeństwa, jak w kodzie kryptograficznym lub konsensusu, audyt specjalistyczny linia po linii jest nieunikniony.

2. Wymagaj wykonywalnych dowodów zamiast uzasadnień opisowych.
   Testy deterministyczne, fuzzery i symulacje dostarczają powtarzalnych dowodów jako element normalnego procesu wytwarzania. Rutynowe zmiany mogą przechodzić przez zautomatyzowane zestawy testów i przegląd koleżeński, podczas gdy zmiany wysokiego ryzyka wymagają niezależnego modelowania zagrożeń w połączeniu z testami różnicowymi i testami adwersarialnymi.

3. Ogranicz zasięg skutków, gdy weryfikacja zawiedzie.
   Przegląd przed wydaniem w końcu coś przeoczy. Limity wycofania, wyłączniki awaryjne (circuit breakers) oraz wąskie uprawnienia w czasie działania systemu nie pozwalają, by przeoczony błąd przerodził się w całkowitą stratę, a doraźne środki zaradcze powinny być wdrażane szybko, z pogłębionym przeglądem wykonywanym zaraz po nich.

4. Audytuj sam proces bezpieczeństwa.
   Mierz, co przeglądy bezpieczeństwa faktycznie wykrywają, co przedostaje się przez nie do produkcji oraz jakie opóźnienia bramki kontrolne wprowadzają do normalnego dostarczania oprogramowania i reagowania na incydenty. Gdy kod deweloperów jest audytowany, a sam proces przeglądu nigdy nie jest mierzony, zarządzanie przeradza się w biurokrację.

## Co pozostaje

Dojrzała organizacja inżynierska nie próbuje całkowicie wyeliminować zaufania. Jawnie rozstrzyga, w których miejscach osądowi człowieka można ufać, a w których wymagany jest niezależny dowód, a następnie dąży do zmniejszenia luki między wiedzą dziedzinową, udokumentowanymi dowodami a bezpieczeństwem w czasie działania systemu.

Inżynierowie są winni swoim współpracownikom projekty i wykonywalne dowody, które czynią ich twierdzenia weryfikowalnymi. Zespoły bezpieczeństwa są winne organizacji granice i narzędzia weryfikacji, które pozostają wiarygodne nawet wtedy, gdy recenzent wie mniej o wewnętrznej budowie danego podsystemu niż jego autor.

Żaden proces zatwierdzania nie myśli za nas. Zero Trust miało na celu usunięcie nieweryfikowanych uprawnień i nieuzasadnionej pewności siebie, pozostawiając miejsce na osąd techniczny, który można rzeczywiście przetestować.
