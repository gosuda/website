---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: 'Chwila wytchnienia przy filiżance zielonej herbaty, którą odbierze środowisko uruchomieniowe Go: GreenTea GC'
description: Nowy GreenTea GC w Go poprawia wydajność, zwiększając efektywność GC dla małych obiektów w oparciu o Memory Span. Przedstawiamy problemy dotychczasowego GC oraz zalety GreenTea GC.
language: pl
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Dlaczego pojawia się kolejny nowy GC

### Dlaczego dotychczasowy GC

Obecny GC w języku Go można scharakteryzować następującymi pojęciami.

- concurrent tri-color mark and sweep
  - Wykorzystuje łącznie trzy kolory (biały, szary, czarny) do śledzenia stanu obiektów.
    - Biały: obiekt, który nie został jeszcze odwiedzony
    - Szary: obiekt, który został odwiedzony, lecz nie wszystkie jego obiekty potomne zostały odwiedzone
    - Czarny: obiekt, którego wszystkie obiekty potomne zostały odwiedzone
    - Po zakończeniu przechodzenia grafu wszystkie białe obiekty podlegają zebraniu.
  - Wykorzystuje Write Barrier w celu ochrony pamięci nowo przydzielanej w trakcie działania GC.
    - Czas włączania i wyłączania Write Barrier stanowi znaczną część zjawiska określanego mianem Stop-The-World (dalej: STW).
  - Proces ten jest wykonywany współbieżnie.
- No Compaction
  - GC w języku Go nie wykonuje compaction.
  - Może dochodzić do fragmentacji pamięci.
    - Jednakże w przypadku obiektów o rozmiarze nieprzekraczającym 32kb, wykorzystanie pamięci podręcznej per-P w Allocatorze języka Go pozwala zminimalizować fragmentację.
- Non-Generational
  - GC w języku Go nie zarządza obiektami w podziale na generacje.
  - Wszystkie obiekty należą do tej samej generacji.
- Escape Analysis
  - Go wykorzystuje Escape Analysis w celu określenia, czy obiekt zostanie zaalokowany na stercie (heap), czy na stosie (stack).
  - W przybliżeniu można przyjąć, że w przypadku użycia dangling pointer lub interfejsów obiekt jest alokowany na stercie.

### Najważniejszy aspekt

Istotnym aspektem jest to, że GC w języku Go przechodzi przez wszystkie obiekty począwszy od korzeni (roots), wykonując trójkolorowe oznaczanie. Proces ten można ująć w jednym zdaniu jako `algorytm współbieżnego przechodzenia grafu z sortowaniem topologicznym`. Jednakże istnieje wysokie prawdopodobieństwo, że poszczególne obiekty znajdują się w różnych obszarach pamięci. Mówiąc wprost:

1. Załóżmy, że istnieją obszary pamięci oddalone od siebie o około 32MB.
2. W tych dwóch obszarach pamięci zaalokowano po 5 obiektów.
   1. obiekty A, B, C w obszarze nr 1
   2. obiekty D, E w obszarze nr 2
3. Kolejność referencji między obiektami to `A -> D -> B -> E -> C`.
4. Po uruchomieniu GC odwiedzane są kolejno obiekty A, D, B, E oraz C.
5. Ponieważ obiekty A i D znajdują się w różnych obszarach pamięci, przejście od A do D wymaga zmiany obszaru pamięci.
6. W tym procesie pojawia się tak zwany koszt skoku pamięci (memory jump), obejmujący przenoszenie się między obszarami pamięci oraz ładowanie nowych linii pamięci podręcznej (cache line). Znaczna część czasu CPU wykorzystywanego przez aplikację może zostać przydzielona do tego rodzaju zadań GC.
7. Koszt ten występuje nieprzerwanie przez cały czas trwania GC.

### Na czym zatem polega problem?

Takie działanie GC jest szczególnie niekorzystne w następujących przypadkach.

- W przypadku dużej liczby rdzeni oraz znacznej ilości pamięci
  - GC w języku Go działa domyślnie w sposób współbieżny.
  - Jeśli jednak obszar pamięci jest rozległy, a obiekty są rozproszone, wiele rdzeni jednocześnie przeszukuje obiekty w różnych przestrzeniach pamięci.
  - W trakcie tego procesu, jeśli szyna między CPU a pamięcią nie ma wystarczającej przepustowości, wąskim gardłem może stać się przepustowość pamięci.
  - Ponadto, ze względu na rzeczywistą odległość fizyczną, każda pojedyncza operacja przejścia będzie wiązała się ze stosunkowo dużym opóźnieniem.
- W przypadku dużej liczby drobnych obiektów
  - Jeżeli w języku Go utrzymywane są drzewa lub grafy o znacznej głębokości albo dużej liczbie potomków, GC musi odwiedzić wszystkie te obiekty.
  - Jeśli w tym procesie obiekty są rozproszone po różnych obszarach pamięci, z pierwszorzędnego powodu dochodzi do powstawania opóźnień.
  - Co więcej, przy dużej liczbie drobnych obiektów GC musi przeszukać je wszystkie, w związku z czym podczas jego działania rdzenie CPU poświęcają znaczną część swoich zasobów na wykonywanie pracy GC.

Aby rozwiązać te problemy, zespół Golang ogłosił GreenTea GC.

## Nie ma już czasu na kolejną filiżankę zielonej herbaty

### Co odbiera czas na zieloną herbatę

Wydaje się, że obszarem, w którym można najszybciej zastosować rozwiązanie dla dotychczasowego GC, jest lokalność pamięci (memory locality). Oznacza to rozmieszczanie obiektów blisko siebie w celu zminimalizowania skoków pamięci. Nie można jednak narzucać programistom określonych wzorców pisania kodu, a alokacja obiektów jest nieprzewidywalna w zależności od przepływu pracy (workflow).

Zapewne z tego powodu metodą wybraną przez zespół Golang jest **Memory Span**.

### Czym jest Memory Span?

Memory Span to stosunkowo duży obszar pamięci, który zostaje zaalokowany w celu przydzielania w nim mniejszych obiektów. Nowy GC, nazwany GreenTea GC, przeprowadza zbieranie śmieci właśnie na poziomie takiego Memory Span. Jego szczegółowe działanie jest niemal identyczne z dotychczasowym Tri-Color Mark and Sweep.

### Działanie GreenTea GC

Na początku GreenTea GC alokuje Memory Span. Jego rozmiar, zgodnie z wcześniejszym opisem, jest stosunkowo duży i wynosi 8KiB. W jego wnętrzu można alokować obiekty o rozmiarze do 512 bytes. Jest to rozmiar odpowiadający przytoczonemu wcześniej przykładowi węzłów drzew lub grafów bądź typowych struktur przenoszonych na stertę, które rzadko przekraczają tę wielkość. Za każdym razem, gdy obiekt o rozmiarze nieprzekraczającym 512 bytes ulega ucieczce na stertę (heap), zostaje umieszczony w tym Memory Span, a po jego zapełnieniu alokowany jest nowy Memory Span.

Następnie, gdy dochodzi do uruchomienia GC, GreenTea GC umieszcza te Memory Span w kolejce i sprawdza je sekwencyjnie. W tym procesie GreenTea GC wykorzystuje planowanie (scheduling) niemal analogiczne do dotychczasowego modelu GMP. Zaimplementowano również mechanizmy takie jak work stealing. Worker, który pobierze Memory Span z kolejki, sprawdza obiekty znajdujące się wewnątrz przydzielonego mu Memory Span. W tym procesie w identyczny sposób wykorzystywany jest algorytm Tri-Color Mark and Sweep.

### Jakie przynosi to korzyści?

W tym procesie główna różnica względem dotychczasowego GC sprowadza się w zasadzie do jednego aspektu. Jednostką, na której jednocześnie wykonywany jest GC, przestał być **obiekt**, a stał się nim **Memory Span**. Dzięki temu GC zyskuje następujące zalety.

- Lokalność pamięci: ponieważ obiekty są zgromadzone w ramach Memory Span, podczas ich przeglądania minimalizowane są skoki pamięci. Oznacza to możliwość maksymalnego wykorzystania pamięci podręcznej CPU.
- Poprawa wydajności GC: dzięki wykonywaniu GC w jednostkach Memory Span, GC działa wydajniej w środowiskach wielordzeniowych.
- Optymalizacja alokacji pamięci: ponieważ Memory Span jest alokowany w stałym rozmiarze, zmniejsza się narzut (overhead) związany z alokacją małych obiektów oraz spada prawdopodobieństwo wystąpienia fragmentacji. Zwiększa to efektywność zwalniania pamięci.

Mówiąc zwięźle, od tej pory można częściej i z mniejszymi obawami alokować obiekty o rozmiarze nieprzekraczającym 512 bytes.

Niemniej jednak również w tym przypadku istnieją określone scenariusze, w których rozwiązanie to jest szczególnie korzystne.

- Struktury drzewiaste i grafowe: gdy współczynnik fan-out jest wysoki, a zmiany zachodzą rzadko
  - drzewa B+, Trie, AST (Abstract Syntax Tree)
  - struktury danych przyjazne dla pamięci podręcznej (cache-friendly)
- Przetwarzanie wsadowe (batch processing): przepływy pracy obejmujące masową alokację małych danych
  - liczne małe obiekty tworzone w wyniku parsowania formatu JSON
  - obiekty DAO pochodzące ze zbiorów wyników bazy danych

W takich przypadkach GreenTea GC może wykazywać wyższą wydajność niż dotychczasowy GC. Nie dotyczy to jednak wszystkich sytuacji; w szczególności, gdy obiekty są rozproszone w różnych obszarach pamięci, nadal trudno oczekiwać radykalnego wzrostu wydajności.

## Podsumowanie

Wydaje się, że zespół Golang zamierza w dłuższej perspektywie kontynuować ulepszanie GC. Omawiany GreenTea GC można uznać za niewielką zmianę (minor change) w ograniczonym obszarze; nie zastępuje on dotychczasowego GC. Niemniej jednak GreenTea GC jawi się jako interesujący przypadek, pozwalający dostrzec problemy, z którymi mierzy się lub które przewiduje zespół Golang. Choć jest to zagadnienie zaskakująco złożone, godna uwagi jest próba rozwiązania go poprzez wprowadzenie stosunkowo prostej koncepcji. W osobistej ocenie jest to bardzo interesujący przypadek.

GreenTea GC jest funkcją eksperymentalną wprowadzaną począwszy od wersji Go 1.25. Można ją aktywować za pomocą zmiennej środowiskowej `GOEXPERIMENT=greenteagc`. Ponieważ funkcja ta ma nadal charakter eksperymentalny, przed zastosowaniem jej w środowisku produkcyjnym wymagane jest przeprowadzenie dokładnych testów.

## Bibliografia

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
