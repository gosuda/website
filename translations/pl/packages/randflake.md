---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: rozproszone generowanie unikalnych 64-bitowych ID z wykorzystaniem block cipher Sparx64'
description: Rozproszony generator unikalnych 64-bitowych ID łączący 30-bitowy timestamp, 17-bitowy node ID, 17-bitowy local counter oraz ARX block cipher Sparx64 w celu uzyskania nieprzewidywalnych ID.
language: pl
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Rozważmy sytuację, w której zachodzi potrzeba generowania unikalnych 64-bitowych liczb losowych przy założeniu, że podmioty zewnętrzne nie powinny być w stanie przewidzieć kolejnej ani poprzedniej liczby.

W tym przypadku można wygenerować 8-bajtową wartość losową, sprawdzić, czy istnieje ona już w bazie danych, a następnie zapisać ją, jeżeli jest unikalna.

Metoda ta ma jednak kilka wad. Konieczne jest przechowywanie każdej wygenerowanej liczby w bazie danych w celu zapewnienia unikalności. Wymóg co najmniej jednego round trip do bazy danych powoduje problemy z latency, szczególnie w środowisku rozproszonym, w którym kluczowe znaczenie ma skalowalność.

W celu rozwiązania tych problemów wprowadzamy Randflake ID: rozproszony, jednorodny, nieprzewidywalny generator unikalnych losowych ID.

## Jak działa Randflake ID?

Randflake ID czerpie inspirację ze Snowflake ID, szeroko stosowanego mechanizmu generowania k-sorted ID opracowanego przez X (dawniej twitter).

Snowflake ID wykorzystuje bieżący timestamp, node ID oraz local counter do generowania identyfikatora.

Rozszerzyliśmy to podejście pod kątem generowania unikalnych losowych ID i dodaliśmy nowy element w postaci secret key.

Kluczowa idea polega na dodaniu warstwy block cipher do istniejącego generatora unikalnych ID, aby uczynić przewidywanie zależności między liczbami niewykonalnym.

Block cipher to podstawowa funkcja kryptograficzna, która przekształca blok plaintext o stałej długości w blok ciphertext o tej samej długości. Przekształcenie to jest kontrolowane przez cryptographic key. Cechą wyróżniającą block cipher jest jego odwracalność: musi on być funkcją wzajemnie jednoznaczną (bijective), co gwarantuje, że każda unikalna wartość wejściowa odpowiada unikalnej wartości wyjściowej i odwrotnie. Właściwość ta ma kluczowe znaczenie dla deszyfrowania, umożliwiając odzyskanie oryginalnego plaintext z ciphertext po zastosowaniu poprawnego klucza.

Zastosowanie block cipher jako funkcji wzajemnie jednoznacznej pozwala zagwarantować, że każda unikalna wartość wejściowa generuje odpowiadającą jej unikalną wartość wyjściową w zdefiniowanym zakresie.

## Struktura i założenia projektowe

Opierając się na tych podstawowych koncepcjach, przeanalizujmy, w jaki sposób Randflake ID implementuje te założenia w praktyce.

Struktura Randflake ID obejmuje 30-bitowy unix timestamp z dokładnością do jednej sekundy, 17-bitowy node identifier, 17-bitowy local counter oraz 64-bitowy block cipher oparty na algorytmie sparx64.

Poniżej przedstawiono kluczowe decyzje projektowe:

- Niektóre instancje VM w Google Cloud Platform potrafią synchronizować zegar z dokładnością do 0.2ms, jednak taki poziom precyzji nie jest dostępny w publicznym Internecie ani u innych dostawców chmury.

- Wybraliśmy dokładność do jednej sekundy, ponieważ skuteczną synchronizację zegara między węzłami można osiągnąć jedynie w rozdzielczości rzędu kilku milisekund.

- 17-bitowy node identifier umożliwia działanie 131072 niezależnych generatorów w tym samym momencie, które mogą być przydzielane w trybie per-process, per-core lub per-thread.

- W systemach o wysokim throughput 17-bitowy local counter może okazać się niewystarczający. Aby sprostać wymaganemu throughput, można przypisać wiele generatorów, z których każdy posiada odrębny node ID, do pracy w ramach jednego procesu lub wątku.

- Jako 64-bitowy block cipher przyjęliśmy sparx64, nowoczesny, lekki block cipher oparty na konstrukcji ARX.

- Randflake ID zapewniają wewnętrzną traceability, ujawniając pochodzenie w postaci node ID i timestamp wyłącznie podmiotom posiadającym secret key.

- Teoretyczny maksymalny throughput wynosi 17,179,869,184 ID/s, co jest wartością wystarczającą dla większości aplikacji o skali globalnej.

## Pseudokod generowania Randflake ID

Aby dokładniej zilustrować proces generowania Randflake ID, poniższy pseudokod w języku Python przedstawia uproszczoną implementację:

```python
import time
import struct
from .sparx64 import Sparx64

# Stałe
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Niedziela, 27 października 2024 3:33:20 AM UTC

# Alokacja bitów
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bitów na timestamp (okres działania 34 lata)
RANDFLAKE_NODE_BITS = 17  # 17 bitów na node id (maks. 131072 węzłów)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bitów na sequence (maks. 131072 sekwencji)

# Stałe pochodne
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

Gotowa do użycia produkcyjnego implementacja Randflake, wyposażona w mechanizm node ID lease, jest dostępna w serwisie [GitHub](https://github.com/gosuda/randflake).

## Pozostałe zagadnienia

W tej sekcji omówimy dodatkowe zagadnienia związane z implementacją Randflake ID.

### Koordynacja node ID

Zalecamy koordynację node ID opartą na mechanizmie lease.

W tym podejściu centralna usługa koordynacji przydziela każdemu generatorowi unikalny node ID.

Ten node ID nie jest ponownie przydzielany w trakcie trwania okresu lease w celu zapewnienia unikalności, co ogranicza potrzebę częstej komunikacji z usługą koordynacji.

Generator posiadający lease może wystąpić do usługi koordynacji o odnowienie lease, jeżeli spełniony jest warunek odnowienia.

Warunek odnowienia odnosi się do zestawu kryteriów, które muszą zostać spełnione, aby lease mógł zostać odnowiony, takich jak fakt, że generator nadal jest aktywny i wymaga danego node ID.

Leaseholder to bieżący posiadacz zakresu node ID.

Lease uznaje się za aktywny i niewygasły, jeżeli mieści się w swoim okresie ważności.

W ten sposób możemy ograniczyć liczbę round trip do jednego na okres odnowienia lease, minimalizując latency i poprawiając wydajność w systemach rozproszonych.

### Ochrona przed wadliwym zegarem

Usługa lease musi sprawdzać spójność timestamp podczas przydzielania lease. Przydzielony czas rozpoczęcia lease musi być większy lub równy czasowi rozpoczęcia ostatniego lease.

Generator powinien odrzucić żądanie, jeżeli bieżący timestamp jest mniejszy niż czas rozpoczęcia lease lub większy niż czas zakończenia lease.

Procedura ta jest istotna dla ochrony unikalności generowanych ID w przypadku cofnięcia się zegara. Przykładowo, jeśli zegar cofnie się, może zostać przydzielony nowy lease z czasem rozpoczęcia wcześniejszym niż w przypadku wcześniej przydzielonego lease, co potencjalnie prowadziłoby do generowania zduplikowanych ID. Odrzucając żądania z timestamp mieszczącymi się w istniejącym okresie lease, zapobiegamy temu scenariuszowi i zachowujemy unikalność ID.

### Jednorodność rozkładu ID

![Histogram rozkładu ID](/assets/images/randflake/histogram.png)

Na podstawie powyższego histogramu można zauważyć, że rozkład generowanych Randflake ID jest bardzo jednorodny. Sugeruje to, że rozkład ID może być wykorzystywany bezpośrednio jako sharding key.

## Podsumowanie

W niniejszym artykule przedstawiliśmy Randflake, nowatorski algorytm generowania ID, który łączy zalety Snowflake oraz Sparx64.

Mamy nadzieję, że artykuł ten dostarczył wyczerpującego zrozumienia algorytmu Randflake oraz jego implementacji.

Pełny kod źródłowy Randflake można znaleźć w serwisie [GitHub](https://github.com/gosuda/randflake).

W przypadku jakichkolwiek pytań lub sugestii prosimy o kontakt. Poszukujemy również współtwórców chętnych do pomocy w doskonaleniu Randflake oraz jego implementacji w innych językach programowania.

Planujemy wydanie gotowej do użycia produkcyjnego usługi koordynacji dla Randflake i Snowflake, która zostanie udostępniona na zasadach open-source w serwisie GitHub. Zachęcamy do śledzenia aktualizacji!
