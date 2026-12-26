---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'Historia Cilium: Zaskakująca poprawa stabilności sieci dzięki drobnej zmianie w kodzie'
description: Szczegółowa analiza tego, w jaki sposób jedna drobna zmiana w kodzie projektu Cilium radykalnie poprawiła stabilność zarządzania połączeniami NAT opartego na LRU.
language: pl
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Wprowadzenie

Jakiś czas temu miałem okazję zapoznać się z PR mojego byłego współpracownika skierowanym do projektu Cilium.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Zakres samej modyfikacji (z wyłączeniem kodu testowego) jest niewielki i ogranicza się w istocie do dodania jednego bloku instrukcji `if`. Jednakże wpływ tej zmiany okazał się ogromny, a sam fakt, iż jeden prosty pomysł może w tak znaczącym stopniu przyczynić się do stabilności systemu, wydał mi się niezwykle interesujący; dlatego postanowiłem przedstawić tę sprawę w sposób przystępny również dla osób nieposiadających specjalistycznej wiedzy z zakresu sieci komputerowych.

## Podstawy teoretyczne

Gdyby wskazać niezbędny element codzienności współczesnego człowieka, porównywalny pod względem znaczenia ze smartfonem, prawdopodobnie byłby to router Wi-Fi. Router Wi-Fi komunikuje się z urządzeniami za pośrednictwem standardu komunikacyjnego Wi-Fi i pełni funkcję współdzielenia posiadanego publicznego adresu IP pomiędzy wieloma urządzeniami. Pojawia się w tym miejscu istotna kwestia techniczna: w jaki dokładnie sposób owo „współdzielenie” jest realizowane?

Stosowaną w tym celu technologią jest Network Address Translation (NAT). NAT, wykorzystując fakt, iż komunikacja TCP lub UDP opiera się na kombinacji adresu IP oraz informacji o porcie, umożliwia komunikację ze światem zewnętrznym poprzez mapowanie ruchu wewnętrznego realizowanego na parze `prywatny IP:Port` na nieużywaną aktualnie parę `publiczny IP:Port`.

### NAT

Gdy urządzenie w sieci wewnętrznej podejmuje próbę połączenia z zewnętrznym internetem, urządzenie NAT przekształca kombinację jego prywatnego adresu IP oraz numeru portu w własny publiczny adres IP oraz losowy, nieużywany numer portu. Informacja o tym przekształceniu jest zapisywana w strukturze wewnątrz urządzenia NAT zwanej tablicą NAT.

Załóżmy na przykład, że smartfon w sieci domowej (prywatny adres IP: `a.a.a.a`, port: 50000) próbuje nawiązać połączenie z serwerem WWW (publiczny adres IP: `c.c.c.c`, port: 80).

```
Smartfon (a.a.a.a:50000) ==> Router (b.b.b.b) ==> Serwer WWW (c.c.c.c:80)
```

Po otrzymaniu żądania ze smartfona router zobaczy następujący pakiet TCP.

```
# Pakiet TCP otrzymany przez router, Smartfon => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Gdyby ten pakiet został przesłany bezpośrednio do serwera WWW (`c.c.c.c`), odpowiedź nie mogłaby powrócić do smartfona posiadającego prywatny adres IP (`a.a.a.a`), dlatego router najpierw wyszukuje losowy port niebiorący obecnie udziału w komunikacji (np. 60000) i zapisuje tę informację w wewnętrznej tablicy NAT.

```
# Wewnętrzna tablica NAT routera
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Po zapisaniu nowego wpisu w tablicy NAT router zmienia źródłowy adres IP oraz numer portu otrzymanego ze smartfona pakietu TCP na swój własny publiczny adres IP (`b.b.b.b`) oraz nowo przydzielony numer portu (60000), a następnie przesyła pakiet do serwera WWW.

```
# Pakiet TCP wysłany przez router, Router => Serwer WWW
# Wykonanie SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Wówczas serwer WWW (`c.c.c.c`) rozpoznaje żądanie jako pochodzące z portu 60000 routera (`b.b.b.b`) i odsyła pakiet odpowiedzi do routera w następującej postaci.

```
# Pakiet TCP otrzymany przez router, Serwer WWW => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

Po otrzymaniu tego pakietu odpowiedzi router wyszukuje w tablicy NAT pierwotny prywatny adres IP (`a.a.a.a`) oraz numer portu (50000) odpowiadające docelowemu adresowi IP (`b.b.b.b`) i numerowi portu (60000), po czym zmienia miejsce przeznaczenia pakietu na smartfon.

```
# Pakiet TCP wysłany przez router, Router => Smartfon
# Wykonanie DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Dzięki temu procesowi smartfon działa w taki sposób, jakby sam bezpośrednio posiadał publiczny adres IP i komunikował się z serwerem WWW. To właśnie za sprawą NAT wiele urządzeń wewnętrznych może jednocześnie korzystać z internetu przy użyciu jednego publicznego adresu IP.

### Kubernetes

Kubernetes charakteryzuje się jedną z najbardziej wyrafinowanych i jednocześnie złożonych architektur sieciowych spośród technologii powstałych w ostatnich latach. Oczywiście wspomniany wcześniej mechanizm NAT jest w nim również wykorzystywany w wielu miejscach. Dwoma najbardziej reprezentatywnymi przypadkami są poniższe scenariusze.

#### Komunikacja z wnętrza Pod na zewnątrz klastra

Pod wewnątrz klastra Kubernetes otrzymują zazwyczaj prywatne adresy IP, które umożliwiają komunikację wyłącznie w obrębie sieci klastra. W związku z tym, aby Pod mógł komunikować się z zewnętrznym internetem, konieczne jest zastosowanie mechanizmu NAT dla ruchu opuszczającego klaster. W takim przypadku NAT jest najczęściej realizowany na węźle Kubernetes (poszczególnym serwerze klastra), na którym dany Pod jest uruchomiony. Gdy Pod wysyła pakiet skierowany na zewnątrz, trafia on najpierw do węzła, do którego Pod należy. Węzeł zamienia źródłowy adres IP tego pakietu (prywatny adres IP Pod) na swój własny publiczny adres IP oraz odpowiednio modyfikuje port źródłowy, po czym przekazuje pakiet na zewnątrz. Proces ten jest analogiczny do opisanego wcześniej działania NAT w routerze Wi-Fi.

Na przykład, jeżeli Pod wewnątrz klastra Kubernetes (`10.0.1.10`, port: 40000) łączy się z zewnętrznym serwerem API (`203.0.113.45`, port: 443), węzeł Kubernetes otrzymuje od Pod następujący pakiet:

```
# Pakiet TCP otrzymany przez węzeł, Pod => Węzeł
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

Następnie węzeł zapisuje poniższe dane:

```
# Wewnętrzna tablica NAT węzła (przykład)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

A później wysyła pakiet na zewnątrz po wykonaniu SNAT w następujący sposób:

```
# Pakiet TCP wysłany przez węzeł, Węzeł => Serwer API
# Wykonanie SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

Dalszy przebieg tego procesu jest identyczny jak w przypadku przedstawionego wcześniej przykładu ze smartfonem i routerem.

#### Komunikacja spoza klastra z Pod za pośrednictwem NodePort

Jednym ze sposobów udostępniania usług w Kubernetes na zewnątrz jest wykorzystanie usługi typu NodePort. Usługa NodePort otwiera określony port (NodePort) na wszystkich węzłach w klastrze i przekazuje ruch przychodzący na ten port do Pod należących do danej usługi. Użytkownik zewnętrzny może uzyskać dostęp do usługi poprzez adres IP węzła klastra oraz numer NodePort.

W tym scenariuszu NAT odgrywa kluczową rolę, przy czym **DNAT (Destination NAT)** oraz **SNAT (Source NAT)** występują **jednocześnie**. Gdy ruch z zewnątrz trafia na NodePort określonego węzła, sieć Kubernetes musi ostatecznie przekazać go do Pod świadczącego daną usługę. W trakcie tego procesu najpierw wykonywany jest DNAT, który zmienia docelowy adres IP oraz numer portu pakietu na adres IP i numer portu Pod.

Załóżmy na przykład, że użytkownik spoza klastra (`203.0.113.10`, port: 30000) uzyskuje dostęp do usługi przez NodePort (`30001`) jednego z węzłów klastra Kubernetes (`192.168.1.5`). Przyjmijmy, że usługa ta wskazuje wewnętrznie na Pod o adresie IP `10.0.2.15` i porcie `8080`.

```
Użytkownik zewnętrzny (203.0.113.10:30000) ==> Węzeł Kubernetes (zewnętrzny:192.168.1.5:30001 / wewnętrzny: 10.0.1.1:42132) ==> Pod Kubernetes (10.0.2.15:8080)
```

W tym przypadku węzeł Kubernetes posiada zarówno dostępny z zewnątrz adres IP 192.168.1.5, jak i adres IP 10.0.1.1 obowiązujący w wewnętrznej sieci Kubernetes. (Polityki z tym związane różnią się w zależności od używanego CNI, jednak w niniejszym artykule wyjaśnienie opiera się na rozwiązaniu Cilium.)

Kiedy żądanie użytkownika zewnętrznego dociera do węzła, węzeł musi przekazać je do Pod obsługującego to żądanie. W tym celu stosuje poniższą regułę DNAT, zmieniając docelowy adres IP oraz numer portu pakietu.

```
# Pakiet TCP przygotowywany przez węzeł do wysłania do Pod
# Po zastosowaniu DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

Istotną kwestią w tym miejscu jest fakt, że gdy Pod wysyła odpowiedź na to żądanie, źródłowym adresem IP jest jego własny adres (`10.0.2.15`), a docelowym adresem IP jest adres użytkownika zewnętrznego wysyłającego żądanie (`203.0.113.10`). W takiej sytuacji użytkownik zewnętrzny otrzymuje odpowiedź z nieistniejącego dla niego adresu IP, do którego nigdy nie kierował żądania, w wyniku czego po prostu odrzuca (DROP) dany pakiet. Dlatego węzeł Kubernetes dodatkowo wykonuje **SNAT** dla pakietu, zmieniając jego źródłowy adres IP na adres IP węzła (192.168.1.5 lub wewnętrzny adres sieciowy 10.0.1.1; w tym przypadku używany jest adres 10.0.1.1).

```
# Pakiet TCP przygotowywany przez węzeł do wysłania do Pod
# Po zastosowaniu DNAT i SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Po otrzymaniu takiego pakietu Pod odsyła odpowiedź do węzła, który pierwotnie odebrał żądanie na porcie NodePort, a węzeł odwraca dokładnie te same operacje DNAT i SNAT, przekazując dane z powrotem do użytkownika zewnętrznego. W trakcie tego procesu każdy węzeł przechowuje następujące informacje.

```
# Wewnętrzna tablica DNAT węzła
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Wewnętrzna tablica SNAT węzła
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Część właściwa

Standardowo w systemie Linux tego typu operacje NAT są zarządzane i realizowane poprzez `iptables` przez podsystem zwany `conntrack`. W praktyce inne projekty CNI, takie jak `flannel` czy `calico`, wykorzystują ten mechanizm do rozwiązywania opisanych powyżej problemów. Problem polega jednak na tym, że Cilium, wykorzystując technologię eBPF, całkowicie omija ten tradycyjny stos sieciowy systemu Linux. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

W konsekwencji Cilium obrało drogę samodzielnej implementacji wyłącznie tych funkcji spośród zadań realizowanych na powyższym schemacie przez tradycyjny stos sieciowy Linux, które są niezbędne w środowisku Kubernetes. Dlatego w odniesieniu do opisanego wcześniej procesu SNAT Cilium zarządza tablicą SNAT bezpośrednio w postaci struktury LRU Hash Map (`BPF_MAP_TYPE_LRU_HASH`).

```
# Tablica SNAT w Cilium
# !Przykład ułatwiający wyjaśnienie. Rzeczywista definicja: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack i inne metadane
----------------------------------------------
|            |          |         |          |
```

A ponieważ jest to Hash Table, w celu szybkiego wyszukiwania istnieje klucz, którym jest [kombinacja](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) wartości `src ip`, `src port`, `dst ip` oraz `dst port`.

### Identyfikacja problemu

#### Zjawisko 1: Wyszukiwanie

W związku z powyższym pojawia się pewien problem: aby zweryfikować, czy pakiet przechodzący przez eBPF wymaga wykonania operacji SNAT lub DNAT w ramach procesu NAT, należy przeprowadzić wyszukiwanie we wspomnianej Hash Table. Jednakże, jak pokazano wcześniej, w procesie SNAT występują dwa rodzaje pakietów: 1. pakiet wychodzący z wnętrza na zewnątrz oraz 2. pakiet przychodzący z zewnątrz do wnętrza jako odpowiedź. Oba te pakiety wymagają translacji NAT, przy czym charakteryzują się tym, że wartości `src ip`, `port` oraz `dst ip`, `port` są w nich zamienione miejscami.

Dlatego też, w celu przyspieszenia wyszukiwania, należałoby albo dodać do Hash Table dodatkowy wpis z kluczem o zamienionych wartościach `src` i `dst`, albo dwukrotnie przeszukiwać tę samą Hash Table dla każdego pakietu, nawet jeśli nie ma on nic wspólnego z SNAT. Naturalnie, aby uzyskać wyższą wydajność, Cilium przyjęło podejście polegające na dwukrotnym umieszczeniu tych samych danych pod nazwą [RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Zjawisko 2: LRU

Niezależnie od powyższego problemu żaden sprzęt nie dysponuje nieskończonymi zasobami; szczególnie w przypadku logiki działającej na niskim poziomie, gdzie wymagana jest wysoka wydajność i nie można stosować dynamicznych struktur danych, konieczne staje się usuwanie (evict) istniejących danych w momencie wyczerpania zasobów. W Cilium problem ten rozwiązano poprzez wykorzystanie podstawowej struktury danych dostarczanej standardowo przez jądro Linux, mianowicie LRU Hash Map.

#### Zjawisko 1 + Zjawisko 2 = Utrata połączenia

https://github.com/cilium/cilium/issues/31643

Innymi słowy, dla jednego połączenia TCP (lub UDP) poddanego SNAT zachodzi sytuacja, w której:

1. w jednej Hash Table zapisano dwukrotnie te same dane dla pakietu wychodzącego oraz pakietu przychodzącego,
2. zgodnie z logiką LRU dowolny z tych dwóch wpisów może w każdej chwili zostać utracony.

Jeżeli wskutek działania algorytmu LRU zniknie choćby jeden z wpisów NAT (dalej: entry) dotyczących pakietu wychodzącego lub przychodzącego, prawidłowe wykonanie NAT staje się niemożliwe, co może prowadzić do utraty całego połączenia.

### Rozwiązanie

W tym miejscu pojawiają się wspomniane wcześniej PR:

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Wcześniej, gdy pakiet przechodził przez eBPF, podejmowano próbę wyszukania w tablicy SNAT klucza utworzonego z kombinacji `src ip`, `src port`, `dst ip` oraz `dst port`. Jeżeli klucz nie istniał, zgodnie z regułami SNAT tworzono nową informację NAT i zapisywano ją w tablicy. W przypadku nowego połączenia prowadziło to do prawidłowej komunikacji; jednakże gdy klucz został nieumyślnie usunięty przez LRU, SNAT był wykonywany na nowo z użyciem portu innego niż dotychczasowy, wskutek czego strona odbierająca odrzucała pakiet i połączenie było zamykane za pomocą pakietu RST.

Podejście zastosowane w powyższych PR jest wyjątkowo proste:

> Jeżeli pakiet zostanie zaobserwowany w dowolnym kierunku, należy również na nowo odświeżyć wpis (entry) dla kierunku przeciwnego.

Gdy komunikacja zostanie wykryta w którymkolwiek kierunku, oba wpisy zostają odświeżone i oddalają się od priorytetu usunięcia (eviction) w logice LRU, co pozwala zmniejszyć prawdopodobieństwo wystąpienia scenariusza, w którym usunięcie wyłącznie jednego z wpisów prowadzi do zerwania całej komunikacji.

Choć podejście to może wydawać się niezwykle proste i oparte na nieskomplikowanym pomyśle, skutecznie rozwiązało ono problem zrywania połączeń spowodowanego wcześniejszym wygaśnięciem informacji NAT dla pakietów odpowiedzi i znacznie poprawiło stabilność systemu. Stanowi ono również istotne ulepszenie z punktu widzenia stabilności sieci, które przyniosło następujące rezultaty.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Podsumowanie

Uważam, że ten PR stanowi doskonały przykład ukazujący, jak począwszy od podstawowej wiedzy z zakresu informatyki na temat działania mechanizmu NAT, jeden prosty pomysł potrafi wprowadzić ogromną zmianę nawet wewnątrz złożonego systemu.

Oczywiście w niniejszym artykule nie przedstawiłem bezpośrednio wszystkich zawiłości tego złożonego systemu. Aby jednak właściwie zrozumieć ten PR, przez niemal trzy godziny usilnie prosiłem model `DeepSeek V3 0324`, dodając nawet słowo `Please`, w wyniku czego zdobyłem dodatkową wiedzę na temat Cilium oraz poniższy schemat. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

Niniejszy artykuł piszę również z pewnego poczucia zadośćuczynienia wobec niepokojącego przeczucia, które pojawiło się podczas lektury zgłoszeń oraz PR, iż problem ten mógł wyniknąć z czegoś, co sam niegdyś stworzyłem.

## Posłowie - 1

Na marginesie warto wspomnieć, że istnieje bardzo skuteczny sposób obejścia tego problemu. Ponieważ pierwotną przyczyną jego występowania jest brak miejsca w tablicy NAT, wystarczy zwiększyć rozmiar tablicy NAT. :-D

W sytuacji, w której ktoś inny, napotkawszy ten sam problem, prawdopodobnie ograniczyłby się do zwiększenia rozmiaru tablicy NAT bez pozostawienia nawet zgłoszenia, podziwiam i szanuję pasję użytkownika [gyutaeb](https://github.com/gyutaeb), który pomimo że problem nie dotyczył go bezpośrednio, dokładnie go przeanalizował, zrozumiał i wniósł wkład w ekosystem Cilium poparty obiektywnymi danymi.

To właśnie było bodźcem, który skłonił mnie do napisania tego artykułu.

## Posłowie - 2

Historia ta nie jest w istocie bezpośrednio powiązana z tematyką serwisu Gosuda, który specjalizuje się w języku Go. Ponieważ jednak język Go oraz ekosystem chmurowy są ze sobą ściśle powiązane, a współtwórcy Cilium dysponują pewną znajomością języka Go, postanowiłem przenieść na łamy Gosuda treść, którą równie dobrze mógłbym opublikować na prywatnym blogu.

Uzyskałem zgodę jednego z administratorów (samego siebie), więc sądzę, że nie powinno to stanowić problemu.

Jeżeli uważacie jednak inaczej, radzę czym prędzej zapisać ten tekst jako plik PDF, ponieważ nie wiadomo, kiedy może zostać usunięty. ;)

## Posłowie - 3

Przy tworzeniu niniejszego artykułu nieocenioną pomocą okazały się narzędzia Cline oraz Llama 4 Maveric. Chociaż analizę rozpocząłem przy użyciu modelu Gemini i zwracałem się o pomoc do DeepSeek, faktyczne wsparcie otrzymałem od Llama 4. Llama 4 jest świetny. Gorąco polecam go wypróbować.
