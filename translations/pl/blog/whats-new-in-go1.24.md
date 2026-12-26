---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Przegląd wydania Go 1.24: mapy Swiss Table, ML-KEM, os.Root oraz testing/synctest'
description: 'Przegląd techniczny Go 1.24: wbudowane mapy Swiss Table, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root oraz testing/synctest.'
language: pl
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 zapowiada się jako znaczące wydanie, wprowadzające szereg ulepszeń ukierunkowanych na wydajność, bezpieczeństwo oraz komfort pracy programistów (developer experience). Zmiany te mają na celu uczynienie języka Go jeszcze potężniejszym i bardziej efektywnym narzędziem do tworzenia nowoczesnych aplikacji.

## Wzrost wydajności

Ogólna poprawa wydajności z redukcją narzutu CPU o 2-3% w zestawie reprezentatywnych testów benchmarkowych. Ulepszenia te obejmują nową wbudowaną implementację mapy, bardziej efektywną alokację pamięci dla małych obiektów oraz nową implementację mutex wewnętrzną dla runtime. Wyniki mogą się różnić w zależności od aplikacji.

## Kryptografia postkwantowa

Wprowadzenie pakietu `crypto/mlkem`, implementującego ML-KEM-768 oraz ML-KEM-1024. ML-KEM to postkwantowy mechanizm wymiany kluczy, wcześniej znany jako Kyber i zdefiniowany w standardzie FIPS 203. Ten dodatek przygotowuje Go na przyszłość bezpieczeństwa kryptograficznego.

## Ulepszenia TLS

Wsparcie dla Encrypted Client Hello (ECH) w protokole TLS. Funkcję tę można włączyć, wypełniając pole `Config.EncryptedClientHelloKeys`, co zwiększa prywatność oraz bezpieczeństwo połączeń TLS.

## Nowa mapa Swiss Table

Ulepszona implementacja mapy zapewniająca lepszą wydajność. Ta nowa implementacja opiera się na strukturze Swiss Tables i można ją wyłączyć za pomocą flagi kompilacji `GOEXPERIMENT=noswissmap`.

## Aktualizacja sync.Map

Poprawiona wydajność modyfikacji mapy w `sync.Map`. Modyfikacje rozłącznych zbiorów kluczy w znacznie mniejszym stopniu powodują konkurencję (contention) na większych mapach i nie jest już wymagany czas rozruchu do uzyskania odczytów z mapy o niskiej konkurencji. W przypadku wystąpienia problemów można powrócić do starej implementacji za pomocą `GOEXPERIMENT=nosynchashtriemap`.

## Ulepszony JSON marshaling

Nowa opcja tagu `omitempty` umożliwiająca inteligentniejsze pomijanie pól struktury podczas operacji JSON marshaling. Podczas serializacji (marshaling) pole struktury z opcją `omitempty` zostanie pominięte, jeżeli jego wartość jest zerowa. Jeśli typ pola posiada metodę `IsZero() bool`, zostanie ona użyta do określenia, czy wartość jest zerowa.

## Sprzątanie w runtime

Wprowadzenie funkcji `AddCleanup` zastępującej `SetFinalizer` w celu lepszego zarządzania zasobami. W przeciwieństwie do `SetFinalizer`, nie wskrzesza ona obiektu, do którego jest dołączona na potrzeby finalizacji, a do pojedynczego obiektu można dołączyć wiele funkcji czyszczących. W nowym kodzie należy preferować `AddCleanup` zamiast `SetFinalizer`.

## Dyrektywy narzędziowe w go.mod

Ulepszone śledzenie zależności wykonywalnych za pomocą dyrektyw narzędziowych w pliku `go.mod`. Eliminuje to konieczność stosowania wcześniejszego obejścia polegającego na dodawaniu narzędzi jako pustych importów (blank imports) do pliku nazywanego konwencjonalnie “tools.go”.

## Dostęp ograniczony do katalogu

Nowy typ `os.Root` przeznaczony do kontrolowanych operacji na systemie plików. Typ `os.Root` zapewnia możliwość wykonywania operacji na systemie plików w obrębie określonego katalogu, zapobiegając dostępowi poza wskazaną ścieżkę.

## Ulepszenia w testowaniu

Nowy pakiet `testing/synctest` do testowania kodu współbieżnego. Funkcja `synctest.Run` uruchamia grupę goroutines w odizolowanej “bańce” (bubble), a funkcja `synctest.Wait` oczekuje na zablokowanie wszystkich goroutines w bieżącej bańce. Pakiet ten ma charakter eksperymentalny i musi zostać włączony poprzez ustawienie `GOEXPERIMENT=synctest` podczas kompilacji.

## Pamięć podręczna kompilacji (build cache)

Pliki wykonywalne `go run` są obecnie buforowane w pamięci podręcznej (cache) w celu szybszego uruchamiania. Przyspiesza to wielokrotne wykonywanie kosztem zwiększenia rozmiaru cache.

## Wydajność Cgo

Nowe adnotacje `#cgo noescape` oraz `#cgo nocallback` poprawiające wydajność Cgo. `#cgo noescape cFunctionName` informuje kompilator, że pamięć przekazana do funkcji C nie ucieka (escape). `#cgo nocallback cFunctionName` informuje kompilator, że funkcja C nie wywołuje zwrotnie żadnych funkcji Go.

## Słabe wskaźniki (weak pointers)

Wsparcie dla weak pointers umożliwiające bezpieczne odnoszenie się do pamięci bez uniemożliwiania jej odzyskania. Weak pointers to niskopoziomowy prymityw udostępniany w celu umożliwienia tworzenia struktur oszczędnych pamięciowo, takich jak mapy słabe (weak maps) do powiązywania wartości, mapy kanonizacyjne (canonicalization maps) oraz różnego rodzaju cache.

## Ulepszenia benchmarków

Nowa metoda `testing.B.Loop` zapewniająca szybsze i mniej podatne na błędy testy benchmarkowe. Funkcja benchmarku zostanie wykonana dokładnie raz na każde `-count`, dzięki czemu kosztowne etapy konfiguracji i sprzątania wykonywane są wyłącznie raz. Parametry wywołania funkcji oraz jej wyniki pozostają aktywne, co zapobiega całkowitemu zoptymalizowaniu treści pętli przez kompilator.

Go 1.24 zapowiada się jako znaczące wydanie, oferujące istotne ulepszenia w różnych aspektach języka i jego ekosystemu.

![Przegląd Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)