---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Struktura implementacji FIPS 140-2 i FIPS 140-3 w standardowej bibliotece kryptograficznej Go
description: Analiza ograniczeń integracji z zewnętrznym OpenSSL Provider w języku C oraz omówienie rozwiązań od BoringCrypto (FIPS 140-2) po tryb FIPS 140-3 w natywnym standardowym pakiecie crypto języka Go, weryfikację Fail-Fast, Hedged ECDSA i architekturę DRBG.
language: pl
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 ( Federal Information Processing Standard Publication 140 )

**FIPS 140** to standard certyfikacji bezpieczeństwa modułów kryptograficznych ustanowiony przez amerykańską agencję NIST. Standard ten ocenia, czy określony moduł lub biblioteka kryptograficzna spełnia wymogi bezpieczeństwa zdefiniowane przez NIST. Uzyskanie certyfikacji FIPS 140 oznacza zatem, że dany moduł zapewnia **oficjalnie zaufany poziom bezpieczeństwa** i może być wykorzystywany w obszarach o kluczowym znaczeniu dla bezpieczeństwa, takich jak finanse, ochrona zdrowia czy obronność.

Od czasu pierwszego ustanowienia w 1994 roku standard FIPS 140 został zrewidowany do wersji FIPS 140-2 w 2001 roku oraz FIPS 140-3 w 2019 roku. Do dziś wiele systemów i aplikacji wymaga certyfikacji FIPS 140-2 lub FIPS 140-3.

## FIPS 140 a języki programowania

Z tego powodu moduły kryptograficzne posiadające certyfikację FIPS 140 stały się faktycznym standardem w wielu językach programowania i środowiskach. Do najbardziej reprezentatywnych należą OpenSSL, BoringSSL, LibreSSL oraz NSS, które są najszerzej wykorzystywanymi modułami w aplikacjach krytycznych pod względem bezpieczeństwa.

Większość certyfikowanych modułów FIPS 140 jest napisana w języku C lub C++. Z tego względu języki takie jak PHP, Python czy JavaScript zamiast używać tych modułów bezpośrednio, konfigurują środowisko FIPS poprzez integrację z zewnętrznym modułem Provider. Podejście to wiąże się jednak z kilkoma ograniczeniami.

- **Problem niezgodności wersji**

  Certyfikacja FIPS 140 jest przyznawana wyłącznie dla określonej wersji. W konsekwencji chęć skorzystania z nowszej wersji modułu wymaga ponownego przejścia procesu certyfikacji, co może prowadzić do rozbieżności między wersją modułu używaną przez aplikację a wersją certyfikowaną pod kątem FIPS. Użycie nieautoryzowanej wersji sprawia, że dane środowisko przestaje być uznawane za certyfikowane środowisko FIPS.

- **Dynamiczne ładowanie i spadek wydajności**

  Większość języków ładuje i wykorzystuje certyfikowane moduły FIPS 140 w postaci bibliotek dynamicznych. Metoda ta może powodować spadek wydajności podczas inicjalizacji i wykonywania, a w przypadku wystąpienia problemów w runtime niesie ryzyko bezpośredniego wpływu na stabilność całej aplikacji.

- **Luki bezpieczeństwa**

  Jak wspomniano powyżej, w architekturze integrującej zewnętrzne moduły, takie jak OpenSSL Provider, istnieje ryzyko bezpośredniego przenikania luk bezpieczeństwa z tych modułów do aplikacji. Ponadto sama warstwa komunikacyjna między aplikacją a modułem zewnętrznym stanowi dodatkową powierzchnię ataku, co wymaga wprowadzenia odrębnej warstwy zabezpieczeń. Zwiększa to złożoność i może prowadzić do nieoczekiwanych podatności.

## FIPS 140 a Golang

Z tych powodów Golang przyjął inną strategię. Go zdecydował się na bezpośrednie wsparcie certyfikacji FIPS 140 w oficjalnej bibliotece kryptograficznej, bez uzależniania się od narzędzi zewnętrznych. Dzięki temu programiści nie muszą instalować ani konfigurować osobnego modułu Provider; wystarczy używać standardowego pakietu crypto i aktywować tryb certyfikowany FIPS (GOFIPS=1). Eliminacja granicy komunikacyjnej z modułami zewnętrznymi wzmacnia bezpieczeństwo, a konieczność wdrażania wyłącznie pojedynczego, statycznie skompilowanego pliku binarnego upraszcza operacje.

### FIPS 140-2 a Golang

W tym celu Golang wbudował w runtime Go moduł BoringCrypto wywodzący się z BoringSSL, uzyskując certyfikację FIPS 140-2. Moduł BoringCrypto można aktywować w określonych dystrybucjach począwszy od wersji Go 1.19, co pozwala aplikacjom Go tworzyć środowiska certyfikowane zgodnie z FIPS 140-2 bez dodatkowych modułów zewnętrznych.

Ponieważ jednak BoringCrypto bazuje na OpenSSL, nadal występowała zależność od języka C. Z tego powodu aplikacje Go nie były kompilowane do całkowicie niezależnych plików binarnych i istniało ograniczenie polegające na konieczności wdrażania wymaganych bibliotek C razem z aplikacją.

### FIPS 140-3 a Golang

Aby przezwyciężyć te ograniczenia, zespół Go dostosował istniejącą standardową bibliotekę crypto języka Go do wymagań specyfikacji FIPS 140-3. Ten ulepszony moduł zaczął być udostępniany eksperymentalnie od wersji Go 1.21, a obecnie przechodzi ocenę certyfikacyjną NIST FIPS 140-3.
[Lista modułów w trakcie procesu certyfikacji NIST FIPS 140-3](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Świadczy to o dojrzałości biblioteki kryptograficznej Go i umożliwia jej dostarczanie środowiska certyfikowanego zgodnie z FIPS 140-3 jako całkowicie niezależnego, pojedynczego pliku binarnego.

Ponadto zespół Go nie poprzestał na samym spełnieniu standardu FIPS 140-3, lecz dodatkowo wzmocnił bezpieczeństwo we własnym zakresie.

- **Fail Fast**

  Tryb FIPS w Go stosuje model bezpieczeństwa Fail Fast, przerywając wykonywanie natychmiast przez panic w przypadku wywołania niecertyfikowanego algorytmu. W przeciwieństwie do modeli opartych na Provider w innych językach, które dopuszczają możliwość fallback, zapewnia to bardziej rygorystyczne i jednoznaczne gwarancje w zakresie bezpieczeństwa oraz zgodności regulacyjnej.

- **Hedged Signature**

  Standard FIPS 140-3 zaleca stosowanie metody RFC6979 przy podpisywaniu ECDSA. Go dodatkowo wprowadza jednak podejście Hedged, aby skuteczniej przeciwdziałać atakom side-channel mogącym wystąpić w trakcie generowania podpisu.

- **Wzmocniony generator liczb losowych**

  Generator liczb losowych w Go wykorzystuje DRBG (Deterministic Random Bit Generator) w przestrzeni użytkownika, jednocześnie wstrzykując dodatkową entropię z jądra systemu operacyjnego, co pozwala generować liczby losowe wysokiej jakości nie tylko w przestrzeni użytkownika, lecz także w przestrzeni jądra. W ten sposób dodatkowo wzmacnia się bezpieczeństwo generatora liczb losowych.