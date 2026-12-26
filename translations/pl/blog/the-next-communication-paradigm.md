---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Ograniczenia przepustowości kanału Shannona i struktura komunikacji semantycznej (Semantic Communication) opartej na AI
description: Analiza fizycznych ograniczeń pojemności kanału wynikających z twierdzenia Shannona-Hartleya oraz omówienie komunikacji semantycznej, która kompresuje przesyłane dane w jednostkach znaczenia zamiast bitów przy użyciu współdzielonej bazy wiedzy oraz koderów i dekoderów semantycznych.
language: pl
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## Prawo Shannona

Współczesna komunikacja rozwijała się w oparciu o prawo Shannona (Shannon's Law). Jest to teoria wyznaczająca granice komunikacji sieciowej, a liczne działania koncentrowały się na zwiększaniu maksymalnej wartości pojemności kanału opisanej poniższym wzorem. Przykładem takich technologii jest między innymi MIMO (Multiple Input Multiple Output). Tego rodzaju rozwiązania stanowią część wysiłków zmierzających do osiągnięcia wyższej pojemności kanału w oparciu o teorię Shannona.

Prawo Shannona wyraża się poniższym równaniem służącym do obliczania pojemności kanału.

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Oznaczają one kolejno **pojemność kanału (Channel Capacity)**, **szerokość pasma (Bandwidth)** oraz **stosunek sygnału do szumu (Signal-to-Noise Ratio)**.
Ujmując to w przystępny sposób, **maksymalna szybkość transmisji (C)** to iloczyn całkowitego zasobu fizycznej częstotliwości dostępnego dla systemu (B) oraz **efektywności (log₂(1 + S/N))** określającej, ile bitów informacji można przesłać na każdy 1 Hz tego zasobu w zależności od jakości sygnału (S/N).

Po sformułowaniu tego prawa branża telekomunikacyjna zaczęła intensywnie dążyć do zwiększania pojemności kanału. W ten sposób przez ostatnie około 70 lat większość innowacji w dziedzinie komunikacji koncentrowała się na poprawie pojemności kanału.

Jednakże współcześnie zasoby obliczeniowe osiągnęły niezwykle wysoki poziom rozwoju. Komunikacja przeszła drogę od przesyłania tekstu do przesyłania wektorów przestrzennych. Zaczęły pojawiać się ograniczenia związane z niezawodnym dzieleniem i przesyłaniem tak ogromnych ilości danych. Przykładowo, autonomiczny pojazd może generować nawet kilka terabajtów danych dziennie, a utrzymanie takiego obciążenia przez obecne sieci komunikacyjne jest niemal niemożliwe. Próba rozwiązania tego problemu poprzez zwykłe układanie większej liczby kabli i instalowanie kolejnych anten napotyka granice ekonomiczne i fizyczne.

W konsekwencji zaczęto badać paradygmat odchodzący od dotychczasowego celu wiernego przesyłania wszystkich bitów na rzecz wprowadzenia inteligencji do procesu komunikacji i przesyłania wyłącznie kontekstu (*sama koncepcja istniała już od kilkudziesięciu lat). Zmiana ta wynika z niedawnego dynamicznego rozwoju zaawansowanych modeli inteligencji oraz potrzeby przesyłania coraz większych wolumenów danych.

Tego rodzaju komunikację polegającą na wymianie znaczeń określa się jako Semantic Communication.

## Komunikacja semantyczna (Semantic communication)

Podczas gdy dotychczasowa komunikacja przesyłała całe dane, komunikacja semantyczna dąży do przesyłania wyłącznie zawartego w nich kluczowego znaczenia, czyli **kontekstu**.

Kwestia ta została już sformułowana w modelu komunikacji Shannona i Weavera, którzy podzielili dojrzałość komunikacji na trzy poziomy.

1. Problem techniczny: Jak dokładnie można przesyłać symbole (Symbol)? (Jest to główny obszar mojej teorii.)
2. Problem semantyczny: Jak dokładnie przesyłane symbole przekazują zamierzone „znaczenie”?
3. Problem efektywności: Jak skutecznie przekazane znaczenie wpływa na zachowanie odbiorcy?

Dotychczasowy rozwój komunikacji niemal całkowicie rozwiązał problem techniczny, a obecnie podejmuje się zadanie zmierzenia się z problemem semantycznym oraz problemem efektywności.

Do zilustrowania różnicy między poziomem dojrzałości 1 a poziomami 2 i 3 (komunikacją semantyczną) powszechnie wykorzystuje się przykład płonącego domu.

Jakiś dom płonie.

W obecnym paradygmacie komunikacji scena ta jest szczegółowo przekształcana w dane i przesyłana w postaci fotografii.

W komunikacji semantycznej zamiast przesyłać wszystkie dane w stylu „z okna wydobywa się czarny dym i widać płomienie”, przekazuje się wyłącznie kluczowe „znaczenie”: „wybuchł pożar, wymagana natychmiastowa interwencja”. Polega to na zdecydowanym pominięciu zbędnych informacji i ukierunkowaniu odbiorcy na podjęcie określonego działania (interwencji).

W przypadku komunikacji między końcówkami dysponującymi taką samą bazą wiedzy z kategorii pożarnictwa pozwala to radykalnie zmniejszyć ilość przesyłanych danych potrzebnych do rozpoznania sytuacji.

Chociaż jest to paradygmat komunikacyjny, kluczowa logika kodowania i dekodowania w komunikacji semantycznej działa ponad warstwą aplikacji. Po stronie nadawczej koder semantyczny przekształca otrzymane dane w dane semantyczne, a po stronie odbiorczej dekoder semantyczny przetwarza je do postaci użytecznej dla docelowego odbiorcy danych. Oba elementy będą prawdopodobnie przyjmować formę modeli wnioskowania dzielących wspólną bazę wiedzy, co umożliwi komunikację polegającą na wymianie semantyki bez przesyłania ogromnych wolumenów danych.

Oczywiście jest to gwarantowane w oparciu o dojrzałość dotychczasowego paradygmatu komunikacji. Najpierw musi istnieć techniczna możliwość dokładnego przesyłania symboli, a ten poziom dojrzałości został już osiągnięty. Obecnie głównym wyzwaniem stało się to, jak skutecznie przesyłane symbole przekazują i interpretują semantykę informacji, a badania w tym obszarze dopiero się rozpoczynają.

Jednakże w przeciwieństwie do tradycyjnych syntaktycznych systemów komunikacji, system oparty na kontekście semantycznym uzależnia **niezawodność (reliability)** od narzędzi takich jak AI, co stwarza bardzo duże ryzyko występowania problemów. Nawet przy posiadaniu identycznej bazy wiedzy (Knowledge Base), z obszaru „czarnej skrzynki” modelu mogą wyłaniać się odmienne interpretacje.

## Podsumowanie

Mówi się, że w sieciach komórkowych 6G (szóstej generacji) komunikacja semantyczna zostanie wdrożona jako inteligentny system internetowy, jednak pozostaje pytaniem otwartym, dlaczego paradygmat działający ponad warstwą aplikacji staje się przedmiotem badań operatorów telekomunikacyjnych. W moim odczuciu rolą operatorów jest zapewnienie pierwszego poziomu dojrzałości, czyli technicznie dokładnego przesyłania symboli i bitów, natomiast moment uruchomienia komunikacji semantycznej należy już do sfery oprogramowania użytkowego.

Z drugiej strony pojawia się również wątpliwość, czy rozwiązanie to ma szansę stać się nowym paradygmatem w technologii komunikacyjnej, której fundamentalną wartością musi pozostać niezawodność. Sam podzielam te wątpliwości i osobiście podchodzę do tej kwestii nieco sceptycznie.

Mimo to zdecydowałem się napisać ten tekst, ponieważ kierunek ewolucji kolejnego paradygmatu komunikacji mobilnej wydaje się niezwykle interesujący. Wprowadzenie internetu satelitarnego w celu rozszerzenia pojemności kanału za sprawą takich inicjatyw jak Project Kuiper czy Starlink jest już w zasadzie faktem dokonanym, natomiast próby przełamania ograniczeń narzuconych przez prawo Shannona w zupełnie nowej formie okazały się naprawdę fascynujące.