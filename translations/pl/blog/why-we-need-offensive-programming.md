---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Dlaczego potrzebujemy programowania ofensywnego
description: Jak przedwczesne programowanie defensywne utrwala wadliwe kształty systemów, dlaczego sztuczna inteligencja obniża koszt budowy defensywnych murów, które hamują postęp, oraz jak oddzielać eksplorację od rzeczywistych niezmienników o znaczeniu krytycznym dla życia lub śmierci.
language: pl
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Programowanie defensywne

Inżynieria oprogramowania rozwijała się w sposób defensywny przez dziesiątki lat. Dodajemy testy, definiujemy interfejsy, rozdzielamy odpowiedzialności, zachowujemy wsteczną kompatybilność i zabezpieczamy się przed awariami. Większość inżynierów traktuje te nawyki jako podstawową profesjonalną dyscyplinę, a znaczna część tej wiedzy wzięła się z prawdziwych awarii. Ostatnio jednak coraz częściej zastanawiam się, czy ten nawyk nadal rozwiązuje nasze problemy, czy też po cichu stał się naszą największą przeszkodą.

## Programowanie defensywne a odpowiedzialność

Dlaczego programowanie defensywne zawsze wygrywa w organizacjach? Uważam, że w dużej mierze odpowiedzią jest obwinianie.

Organizacje nie lubią powierzać ważnych decyzji osądowych jednej osobie. Jeśli pojedynczy pracownik podejmie decyzję i okaże się ona błędna, zarówno ten inżynier, jak i menedżer, który przekazał mu tę decyzję, zostają narażeni. Procedury wydają się bezpieczniejsze niż ludzie. Napisz wystarczająco dużo reguł, dodaj wystarczająco dużo zatwierdzeń i zawęź pole swobodnego działania, a otrzymasz przewidywalny rezultat, niezależnie od tego, kto zasiada na danym stanowisku.

Pominięcie osądu jest racjonalne także dla inżyniera. Powiedz „Ta reguła tutaj nie jest potrzebna”, a każda porażka spadnie wprost na ciebie. Postępuj zgodnie z instrukcją, a nawet zły wynik zostanie wchłonięty przez proces.

Do pewnego stopnia ta reakcja jest zrozumiała. Po awarii spowodowanej złym wyjątkiem skodyfikowanie reguły zapobiega dokładnie tej samej pomyłce. Kłopoty zaczynają się wtedy, gdy zapominamy, że ryzyko leży na szerokim spektrum. Stosowanie jednolitych reguł defensywnych do każdej zmiany po jednym incydencie sprawia, że drobne tarcia traktuje się tak samo jak katastrofalną awarię. Obrona przestaje zarządzać ryzykiem i zaczyna zastępować myślenie. Każda reguła chroni jednostki przed obwinianiem, jednocześnie utrudniając systemowi zmiany.

## Programowanie defensywne a kształt systemu

Przedwczesna obrona ma jeszcze jeden koszt, o którym mówi się rzadziej. Gdy zaczynamy budować system, nie znamy jeszcze jego właściwego kształtu. Każda granica modułu, każdy interfejs i każdy podział odpowiedzialności jest przypuszczeniem. Jeśli budujesz defensywnie od pierwszego dnia, twoje testy, abstrakcje i nawyki operacyjne zastygają wokół tego wstępnego przypuszczenia jak beton. Gdy zorientujesz się, że granica jest błędna, zbyt wiele kodu już na niej polega. Warstwy defensywne chronią złą strukturę równie wiernie, jak chronią dobrą.

## AI a defensywne mury

Obrona kiedyś była kosztowna. Pisanie wyczerpujących zabezpieczeń wymagało realnych godzin pracy inżynierskiej, co zmuszało zespoły do wybierania pola walki i utrzymywało bazy kodu w miarę szczupłe. Ponieważ nie można było zabezpieczyć wszystkiego, zabezpieczano to, co najważniejsze.

AI szybko obniża koszt kodu defensywnego. Gdy istnieje już podstawowa struktura, generowanie testów jednostkowych, wyliczanie przypadków brzegowych, dodawanie kontroli danych wejściowych, pisanie fuzzerów i podłączanie telemetrii stają się tanie.

Jednocześnie kod generowany przez AI pozostawia wiele subtelnych luk. Patrzysz na wygenerowaną funkcję i zastanawiasz się, czy rzeczywiście obsłużyła każdy przypadek, więc prosisz o więcej walidacji, więcej mechanizmów awaryjnych i więcej zabezpieczeń. Każda nowa linia logiki pojawia się owinięta we własny mur defensywny.

Postęp grzęźnie w tych murach. Blokowanie każdej hipotetycznej awarii z góry spycha kod, który faktycznie posuwa produkt naprzód, coraz dalej w tył. Kończysz z dobrze opancerzonymi fragmentami w programie, który staje się ciężki, kruchy przy edycji i onieśmielający przy zmianach. Inżynierowie zamykają się za własnymi zabezpieczeniami, przestają dostarczać i nazywają ten zastój bezpieczeństwem.

## Programowanie ofensywne

Dlatego mówię o programowaniu ofensywnym. Ofensywa i obrona nie są rywalami; należą do różnych etapów budowania oprogramowania.

Dopóki właściwy projekt pozostaje niejasny, musisz działać ofensywnie. Przerysowuj granice, usuwaj spekulatywne abstrakcje i łam własną strukturę, gdy pojawi się czystszy kształt. Gdy już wybierzesz kształt, który wytrzymuje rzeczywiste użycie, przestań go łamać. Zdecyduj, co naprawdę nie może się nie udać, i umieść tam swoje warstwy defensywne.

Liczy się to, by właściwie wyczuć moment przejścia między tymi dwiema postawami.

## Problemy typu życie lub śmierć

Działanie ofensywne ponownie stawia ciężar na osobistym osądzie, ponieważ żaden podręcznik nie powie ci, kiedy złamać istniejący kontrakt.

Czy mogę zerwać z tym API? Czy ktokolwiek naprawdę potrzebuje tutaj wstecznej kompatybilności? Czy ta struktura danych powinna zostać zastąpiona? Co się stanie z użytkownikiem, jeśli ta ścieżka zawiedzie?

Jeśli zadasz te pytania dostatecznie głęboko, sprowadzą się do jednego: czy to problem typu życie lub śmierć?

Uważam, że inżynierowie powinni zadawać to pytanie znacznie bardziej bezpośrednio. Utrata środków klientów i zmiana sygnatury wewnętrznej funkcji nie powinny znajdować się w tej samej rozmowie. Uszkodzenie trwałego stanu to coś zupełnie innego niż przepisanie zepsutego testu. Naruszenie granicy bezpieczeństwa to coś zupełnie innego niż usunięcie wewnętrznego interfejsu opakowującego.

W dużych, defensywnych organizacjach te różnice się zacierają. Każde zgłoszenie jest pilne, a każdy interfejs jest święty. Gdy wszystko jest krytyczne, nic nie jest. Jeśli alarmujesz o każdej anomalii, ludzie wyciszają kanał. Jeśli owijasz każdą strukturę interfejsem, nikt nie wyodrębnia prawdziwej abstrakcji. Jeśli umacniasz każdy wewnętrzny szew, nikt nie pamięta, która granica faktycznie chroni system.

Musimy zdecydować, co nigdy nie może zawieść, a co może się zepsuć i zostać naprawione. Unikanie tej decyzji po to, by pozostać bez winy, pozostawia nas bezradnymi wobec ochrony tych nielicznych rzeczy, które naprawdę mają znaczenie. Dobra inżynieria sprowadza się do rozróżniania poważnych ryzyk od drobnych oraz do przyjęcia odpowiedzialności za wytyczenie tej granicy.
