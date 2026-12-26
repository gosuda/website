---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: szyfrowany end-to-end otwarty przekaźnik przekazujący lokalne usługi do sieci zewnętrznej'
description: Opisuje architekturę Portal, która udostępnia lokalny serwer w zewnętrznym internecie za pośrednictwem otwartej sieci przekaźnikowej szyfrowanej end-to-end (E2EE), bez konieczności posiadania publicznego IP ani konfiguracji infrastruktury chmurowej.
language: pl
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI i strony internetowe

Pojawienie się asystentów kodu AI, takich jak Codex, Gemini czy Claude Code, całkowicie zmienia paradygmat tworzenia stron internetowych. Witryny, których obsługa w przeszłości wymagała podziału pracy pomiędzy kilka, a nawet kilkadziesiąt osób, może obecnie ukończyć samodzielnie jeden twórca. Oznacza to, że sieć przestaje być wyłączną domeną wielkich organizacji i ewoluuje w stronę przestrzeni dla kreatywnych jednostek.

AI obniżyło bariery programistyczne i otworzyło epokę, w której każdy, kto ma pomysł, może własnoręcznie stworzyć swoją usługę. Mimo to między stworzeniem strony internetowej a jej udostępnieniem światu nadal istnieje duża przepaść. Wynika ona nie z ograniczeń technologicznych, lecz ze sztucznych barier ukształtowanych przez współczesną strukturę sieci.

## Scentralizowane środowisko sieciowe

Współczesne środowisko sieciowe, wbrew nazwie World Wide Web, jest skrajnie scentralizowane. Wielkie platformy monopolizują publiczne adresy IP oraz system domen, a pod pretekstem dostępności i wygody ograniczają swobodę indywidualnego hostingu.

W takiej strukturze większość twórców zatrzymuje się przed barierami związanymi z domenami i infrastrukturą. Mogą oni zbudować stronę internetową, ale nie są w stanie pokazać jej światu. W rezultacie jednostka ogranicza się do konsumowania treści w ramach wielkich platform, nie mając zagwarantowanego prawa do samodzielnego hostowania i prowadzenia własnych projektów.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) wyrasta właśnie z tej świadomości problemu. Jak zmieniłby się świat, gdyby każdy mógł połączyć usługę uruchomioną na własnym komputerze z resztą świata? Portal bezpośrednio łączy środowisko lokalne z siecią, umożliwiając jednostkom łatwe wdrażanie własnych usług. W tym celu Portal posiada następujące cechy.

1. Portal oddziela hosting sieciowy od tworzenia treści. Host nie jest już operatorem platformy, lecz pełni wyłącznie funkcję pośrednika przekazującego treści należące do jednostki. Podmiotem treści jest zawsze użytkownik, a Portal wyłącznie przekazuje połączenie szyfrowane end-to-end (E2EE), nie przechowując ani nie kontrolując danych osobowych. Oznacza to, że własność usługi oraz struktura wynagrodzenia w całości przysługują twórcy.

2. Portal jest prosty w użyciu dla każdego. Twórca aplikacji nie potrzebuje żadnej złożonej konfiguracji chmurowej ani wiedzy z zakresu infrastruktury serwerowej, aby wdrożyć projekt w Portal. Wystarczy zaimportować SDK i dodać kilka linii kodu, aby lokalny serwer stał się usługą publiczną dostępną z dowolnego miejsca na świecie.

3. Portal jest w pełni projektem open source i nie podlega kontroli żadnego konkretnego centralnego serwera ani administratora. Każdy, kto dysponuje publicznym adresem IP, może samodzielnie wdrożyć instancję Portal i umożliwić przekazywanie treści innych twórców. Twórca może dowolnie wybrać Portal, któremu ufa, lub samodzielnie prowadzić własny węzeł Portal.

## YouTube a sieć

Analizując centralizację współczesnej sieci, warto zwrócić uwagę na istotną lekcję płynącą z przykładu YouTube. W przeszłości branża nadawcza opierała się na scentralizowanym modelu, w którym monopolizowano zarówno produkcję, jak i dystrybucję treści. Jednak YouTube, otwierając sferę tworzenia treści dla jednostek, stworzył bezprecedensowy ekosystem zrzeszający miliony twórców. Każdy, kto posiadał kamerę, mógł stać się stacją nadawczą, a dotychczasowy system medialny nie był w stanie dorównać YouTube pod względem różnorodności, tempa i skali treści.

Portal rozszerza tę rewolucję na obszar hostingu sieciowego. Zwracając jednostkom prawo do publikowania treści w sieci, zmonopolizowane dotychczas przez wielkie chmury i platformy, uczyni tworzenie oraz dystrybucję w sieci w pełni wolnymi.