---
id: 6e0bce9e22a4bf7d9672c59e67bcf5ec
author: Lemon Mint
title: Jak nauczyć program w języku Go komunikować się tak jak Chrome
description: W jaki sposób biblioteka chromenet umożliwia standardowym klientom HTTP w języku Go komunikację z siecią za pośrednictwem rzeczywistego silnika sieciowego Chromium bez użycia cgo ani kompilatora języka C.
language: pl
date: 2026-11-09T00:00:00Z
path: /chromenet
go_package: gosuda.org/chromenet
go_repourl: https://github.com/gosuda/chromenet.git
category: network
---

Jeśli kiedykolwiek podróżowali Państwo za granicę i zamówili kawę przy użyciu podręcznikowo poprawnego zdania, znają Państwo spojrzenie, jakie posyła wówczas barista. Gramatyka jest nienaganna. Każde słowo znajduje się w słowniku. A jednak w ciągu pół sekundy wszyscy w kawiarni orientują się, że są Państwo przyjezdnymi.

Standardowy klient HTTP języka Go wykazuje podobną cechę. Stanowi znakomite rozwiązanie domyślne: niezawodne, przejrzyste i od razu gotowe do wymagających zastosowań. Kiedy jednak program nawiązuje połączenie z serwerem, w sposób niebudzący wątpliwości prezentuje się jako program napisany w języku Go. W większości przypadków nie stanowi to problemu. Niemniej jednak niektóre witryny internetowe, sieci CDN oraz środowiska testowe bacznie analizują tożsamość klienta pukającego do ich drzwi i zachowują się odmiennie w zależności od tego, z jakiego rodzaju klientem, według ich oceny, prowadzą komunikację.

Z tego właśnie względu stworzyliśmy `gosuda.org/chromenet`. Zamiast uczyć standardowego klienta języka Go wiarygodnego naśladowania przeglądarki, `chromenet` pozwala programowi w języku Go komunikować się z siecią przy użyciu tego samego silnika sieciowego, z którego korzysta Google Chrome, czyli oryginalnego kodu sieciowego Chromium. Niezależnie od tego, czy weryfikują Państwo, w jaki sposób Państwa własne środowiska testowe traktują ruch generowany przez przeglądarki, czy też komunikują się z witryną chronioną przez wymagającą sieć CDN, pośrednictwo silnika Chrome eliminuje całą warstwę domysłów.

Wykorzystanie tego rozwiązania nie wymaga przepisywania aplikacji. W kodzie działa ono jako zamiennik typu drop-in replacement dla `http.Transport`. Korzystają Państwo z `http.Client` w dotychczasowy sposób, podczas gdy `chromenet` obsługuje właściwą wymianę danych pod spodem.

Aby wypróbować najnowsze wydanie, należy zainstalować je za pomocą polecenia `go get`:

```sh
go get gosuda.org/chromenet@v0.2.10157081033800
```

Następnie należy przekazać jego transport do klienta:

```go
client := http.Client{
	Transport: chromenet.NewTransport(chromenet.Options{}),
}
```

W tym wydaniu pełne spektrum współczesnego ruchu sieciowego przechodzi przez silnik Chrome. Obejmuje ono obecnie standardowe żądania sieciowe, WebSocket oraz WebTransport. Wcześniejsze wersje realizowały w pełni poprawnie wyłącznie standardowe żądania, podczas gdy obsługa WebSocket i WebTransport opierała się na rozwiązaniach zastępczych. Oznaczało to, że początkowe powitanie na progu połączenia brzmiało jak Chrome, jednak przejście na inny tryb komunikacji mogło zdradzić rzeczywistą tożsamość klienta. Niniejsze wydanie zastępuje te rozwiązania zastępcze pełnoprawną implementacją.

Czy wykorzystanie oryginalnego kodu sieciowego Chromium oznacza, że nieskomplikowany proces kompilacji w języku Go zamieni się w uciążliwy problem z kompilatorem języka C? Na szczęście nie. Kod w języku Go pozostaje czystym kodem Go, bez konieczności stosowania cgo ani kompilatora języka C.

Zamiast trwale integrować kod przeglądarki z Państwa plikiem binarnym, `chromenet` uruchamia silnik jako niewielki, odrębny program towarzyszący aplikacji w języku Go. Można to porównać do zatrudnienia biegłego lokalnego tłumacza kroczącego obok, zamiast podejmowania prób przebudowy własnych strun głosowych. Ponieważ silnik działa w tym osobnym programie, ewentualna awaria wewnątrz niego nie jest w stanie unieruchomić Państwa usługi.

![Jak działa chromenet: program w języku Go wysyła żądania do niewielkiego programu towarzyszącego, który uruchamia silnik sieciowy Chromium i komunikuje się z siecią](/assets/images/chromenet/chromenet-overview.png)

_Państwa program pozostaje czystym kodem Go, podczas gdy niewielki program towarzyszący przesyła ruch przez silnik sieciowy Chromium._

Nie jest również wymagana instalacja dodatkowych komponentów na stacjach roboczych ani na serwerach. Pliki binarne silnika dla systemów Linux, macOS oraz Windows, zarówno dla architektury Intel/AMD, jak i ARM, są dostarczane bezpośrednio w ramach modułu Go i podlegają weryfikacji przed uruchomieniem.

Dostarczanie plików binarnych wewnątrz modułu w sposób zrozumiały budzi pytania wśród osób przywiązujących wagę do kwestii zaufania, dlatego zależało nam na udzieleniu jednoznacznej odpowiedzi. Pliki binarne są budowane w sposób powtarzalny z określonego wydania Chromium, obecnie Chromium 157, dzięki czemu każdy może je samodzielnie skompilować i uzyskać identyczną sekwencję bajtów, a ponadto każde wydanie posiada atestację GitHub. Aby nadążać za zmianami w ekosystemie przeglądarek bez konieczności wykonywania żmudnych prac ręcznych, zaplanowane zadanie śledzi stabilny kanał Chromium i automatycznie aktualizuje wersję wraz z publikacją nowego wydania Chrome.

## Co z uTLS?

Jeśli wcześniej podejmowali Państwo próby upodobnienia klienta w języku Go do przeglądarki, zapewne zetknęli się Państwo z biblioteką [uTLS](https://github.com/refraction-networking/utls). Jest to godne uwagi rozwiązanie: biblioteka napisana w języku Go, która pozwala odpowiednio ukształtować sam pierwszy komunikat bezpiecznego połączenia, tak aby przypominał Chrome, Firefox lub inną wybraną przeglądarkę. Jest niewielka, napisana w czystym języku Go i nie wymaga uruchamiania żadnych dodatkowych procesów obok aplikacji.

Ograniczeniem pozostaje jednak zakres tego kamuflażu. Biblioteka uTLS obejmuje handshake, czyli zaledwie kilka pierwszych słów rozpoczynających rozmowę. Cała dalsza komunikacja nadal spoczywa na barkach programisty: warstwę HTTP/2 należy ręcznie połączyć i dostroić, obsługa HTTP/3 stanowi odrębne wyzwanie, a WebSocket lub WebTransport wymagają jeszcze większej ilości kodu integrującego. Co więcej, gotowe profile Chrome są jedynie kopiami, które trzeba systematycznie aktualizować przy każdej zmianie zachowania tej przeglądarki. Przypomina to sytuację, w której naśladuje się czyjś akcent, podczas gdy reszta mowy ciała wciąż zdradza rzeczywistą tożsamość.

Biblioteka `chromenet` przyjmuje przeciwstawne podejście. Nie imituje przeglądarki Chrome, lecz zleca komunikację jej własnemu silnikowi, dzięki czemu handshake, sposób ponownego wykorzystywania połączeń, aktualizacja protokołów oraz warstwy transportowe pochodzą z jednego źródła i rozwijają się równolegle wraz z Chromium.

Kompromis ten jest przejrzysty. Biblioteka uTLS jest lżejsza i pozwala skonstruować dowolne początkowe powitanie, podczas gdy `chromenet` wymaga pomocniczego programu o rozmiarze 25 MB i zapewnia dokładne zachowanie Chrome zamiast konfiguracji niestandardowej. Jeśli priorytetem są minimalne zależności oraz pełna kontrola nad fazą handshake, uTLS nadal pozostaje bardzo dobrym wyborem.

Każdy projekt wiąże się z pewnymi kompromisami i pragniemy otwarcie przedstawić występujące tutaj ograniczenia. Pakowanie rzeczywistego silnika sieciowego przeglądarki wiąże się z istotnym rozmiarem: każdy plik binarny silnika zajmuje około 25 MB. W systemie macOS pliki binarne nie są poddane procedurze notarializacji (notarization). W systemie Linux wymagana jest natomiast biblioteka glibc w wersji 2.31 lub nowszej. Jeśli powyższe założenia odpowiadają wymaganiom Państwa środowiska, uzyskają Państwo autentyczną warstwę sieciową Chrome poprzez podmianę pojedynczego pola transportu.

Projekt jest dostępny pod adresem [github.com/gosuda/chromenet](https://github.com/gosuda/chromenet). Jeśli znają Państwo pokrewne projekty z rodziny open source gosuda, takie jak `gosuda.org/hqq` oraz `gosuda.org/sqlite3`, przyświecająca mu idea wyda się znajoma: polega ona na adaptacji zaawansowanych, rozbudowanych narzędzi z szerszego świata oprogramowania w taki sposób, aby naturalnie funkcjonowały w czystym języku Go.

Jeśli zatem sięgają Państwo po uTLS, ponieważ potrzebują Państwo, aby program w języku Go zachowywał się jak przeglądarka, warto wypróbować `chromenet`. Może on stanowić wartościową alternatywę dla uTLS, zwłaszcza w sytuacjach wykraczających poza zwykłe żądania HTTPS: HTTP/2, HTTP/3, WebSocket oraz WebTransport działają za pośrednictwem tego samego silnika Chrome, bez konieczności pisania dodatkowego kodu integrującego po Państwa stronie.
