---
id: 9a41d8c27e354b6fa1902c4d8e71b305
author: gosunuts
title: Dlaczego AI bez osądu zawodzi
description: Dlaczego silniejsze modele do kodowania wzmacniają defensywny nadmiar i zbędną walidację, oraz dlaczego zautomatyzowane procesy pracy nie mogą zastąpić ludzkiego osądu architektonicznego dotyczącego tego, co należy usunąć.
language: pl
date: 2026-04-13T11:25:00Z
path: /blog/posts/why-ai-without-judgment-fails-z9a41d8c2
category: members
---

## Przegląd

Większość programistów, którzy kodują z pomocą AI, przechodzi przez ten sam cykl. Na początku produktywność gwałtownie rośnie. Funkcje powstają szybko, a powtarzalna praca znika. Po kilku tygodniach jednak nastrój się zmienia. Baza kodu zamienia się w labirynt i zauważam, że AI nie pomaga mi już budować. Pracuję na pełen etat, sprzątając po kodzie, który sama wygenerowała.

Dziwne jest to, że AI pisze kod, który jest lokalnie poprawny. Jej walidacja danych wejściowych jest dokładna, każda ścieżka wyjątków jest obsłużona, a przypadki brzegowe są szczegółowo pokryte. Mimo to system złożony z tych wszystkich lokalnie poprawnych elementów nadal dryfuje z kursu.

## Paradoks silniejszych modeli

Warto przyjrzeć się temu, co narasta w bazie kodu tworzonej z pomocą AI. Każda warstwa dodaje własne zabezpieczenia, a identyczna walidacja powtarza się na każdej granicy wywołań. Dane są przekształcane z jednej postaci w drugą bez wyraźnego powodu. Wkrótce większość kodu to po prostu opakowywanie i rozpakowywanie, preprocessing i postprocessing. W tym momencie system przestaje być jedynie złożony, a staje się nie do utrzymania.

Silniejsze modele pogarszają tę sytuację. Bardziej zdolny model przywołuje więcej przypadków brzegowych, wymyśla więcej mało prawdopodobnych scenariuszy awarii i pisze więcej kodu, by zabezpieczyć się przed każdym z nich.

Ludzie zwykle zakładają, że dodatkowa logika obronna czyni oprogramowanie bezpieczniejszym. W praktyce umiejscowienie ma znacznie większe znaczenie niż ilość. Gdy ta sama kontrola znajduje się w czterech różnych warstwach, każda z nich zaczyna przyjmować nieco inne założenia co do tego, co zostało już zwalidowane. Każdy komponent sprawdza swoich sąsiadów, a gdy w produkcji w końcu coś się zepsuje, nikt nie odpowiada za niezmiennik.

## Iluzja kontroli

Wobec tego bałaganu wielu inżynierów próbuje rozwiązać problem przy pomocy ściślejszej automatyzacji: warstw orkiestracji, konfiguracji wieloagentowych, łańcuchów promptów oraz pętli weryfikacji opartych na testach.

Z zewnątrz wygląda to rygorystycznie. Istnieje zdefiniowany przepływ pracy i zautomatyzowana bramka kontrolna. Wewnątrz kodu jednak nic zasadniczego się nie zmienia. Zautomatyzowana procedura zajęła miejsce decyzji projektowej. Nikt nie pyta, czy sama struktura wciąż ma sens; sprawdza się jedynie, czy zmiana przeszła przez potok.

Nie da się naprawić zepsutej struktury, dodając wokół niej więcej procesów. Testy mówią, czy wynik jest zgodny ze specyfikacją, ale nic nie mówią o tym, czy baza kodu jest zdrowa. Agenci wymuszają spójność powierzchniową, nie rozumiejąc, dlaczego dane przepływają w taki, a nie inny sposób.

Co gorsza, zielony potok ukrywa rozkład. Przechodzące testy i schludne interfejsy opakowujące dają wszystkim poczucie, że złożoność jest pod kontrolą, podczas gdy rozrost pod spodem trwa nadal.

## Gdzie leży ocena człowieka

Istotne jest wyraźne wyznaczenie granicy między tym, co należy do narzędzia, a tym, co należy do osądu człowieka. Ocena projektu oznacza prześledzenie, jak dane faktycznie przemieszczają się przez system, i oszacowanie, ile będzie kosztować utrzymanie dzisiejszego skrótu za sześć miesięcy.

Pytanie, które warto zadać, rzadko brzmi: „Dlaczego powinniśmy to dodać?". Brzmi ono raczej: „Dlaczego powinniśmy to usunąć?" oraz „Czy w ogóle tego potrzebujemy?". Na te pytania nie ma gotowej odpowiedzi z listy kontrolnej, a dokonywanie takich cięć jest męczące. Proces i metodologia często stają się sposobem na uniknięcie tego dyskomfortu.

Jakości struktury nie można oddać na zewnątrz. Wychwycenie subtelnego wrażenia, że moduł przybiera niewłaściwy kształt, oraz usuwanie kodu nawet wtedy, gdy testy już przechodzą, nadal pozostaje zadaniem człowieka. Im bardziej automatyzujemy generowanie kodu, tym bardziej przetrwanie bazy kodu zależy od tego, kto wciąż jest gotów podejmować te decyzje.
