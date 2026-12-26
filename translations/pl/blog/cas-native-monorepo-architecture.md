---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Nowe spojrzenie na monorepo w Git: architektura CAS-native dla ludzi oraz coding agents'
description: Jak zbudować pozbawione daemona monorepo typu CAS-native na standardowym Git, wykorzystując bezrodzicowe snapshoty trunka, izolowane referencje workspace, drzewa scalania w pamięci, hierarchiczne pliki OWNERS oraz synchronizację mirrorów o złożoności O(delta).
language: pl
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Każda rozwijająca się organizacja inżynieryjna staje ostatecznie przed wyborem między wieloma repozytoriami a jednym. Rozpoczęcie pracy od kilkudziesięciu małych repozytoriów wydaje się początkowo proste. Każda biblioteka posiada własny issue tracker, własny pipeline CI oraz polecenie `git clone` kończące się w kilka sekund. Następnie wprowadza się zmianę w strukturze (struct) kluczowego pakietu sieciowego i spędza resztę popołudnia na otwieraniu pull requestów podbijających wersje w sześciu zależnych repozytoriach, oczekując na opróżnienie kolejek CI w porządku topologicznym.

Przeniesienie wszystkiego do tradycyjnego monorepo w Git prowadzi do zamiany koordynacji między repozytoriami na problem rozmiaru repozytorium. W miarę rozrostu historii commitów oraz gromadzenia zasobów binarnych w przeszłych rewizjach, działanie `git fetch` ulega spowolnieniu. Drzewa robocze (working trees) rozrastają się do gigabajtów. Wkrótce ktoś proponuje uruchomienie dedykowanego daemona wirtualnego systemu plików, osobnego serwera do code review lub floty zdalnych build workerów wyłącznie po to, aby codzienna praca programistyczna pozostała znośna.

Kiedy do zespołu dołączają autonomiczne coding agents, oba te tryby awarii ulegają zaostrzeniu. Architektura polyrepo ogranicza widoczność agenta na wywołania międzyprojektowe (cross-project callers) i zmusza go do zarządzania poświadczeniami (credentials) między wieloma repozytoriami. Tradycyjne monorepo przeciążają dysk kontenera oraz przepustowość sieciową agenta przy każdej inicjalizacji zadania, natomiast współbieżne agenty modyfikujące tę samą gałąź wywołują niekończące się wyścigi rebase (rebase races).

Inspirując się architekturą `google3`, zbudowaliśmy atomowe zmiany na pojedynczym trunku, onboarding typu sparse trwający poniżej sekundy, hierarchiczne zarządzanie uprawnieniami za pomocą `OWNERS` oraz niezależne mirrory open-source, opierając się wyłącznie na standardowym Git plumbing oraz ogólnodostępnym object storage.

Rozwiązanie to nie wymaga ani dedykowanego daemona systemu plików, ani zewnętrznego narzędzia do code review, ponieważ traktuje Git jako Merkle-tree Content-Addressable Store (CAS).

## Błędne przekonanie leżące u podstaw powolnych monorepo w Git

Gdy programiści skarżą się, że Git nie skaluje się dla dużych monorepo, rzadko natrafiają na faktyczne ograniczenie bazy obiektów Git. Wewnątrz katalogu `.git/objects` system Git przechowuje trzy niezmienne prymitywy indeksowane za pomocą ich skrótu treści SHA-1 (lub SHA-256):

1. **`blob`**: surowa zawartość bajtowa pojedynczego pliku.
2. **`tree`**: lista zawartości katalogu mapująca nazwy plików oraz uprawnienia na hashe obiektów `blob` lub podrzędnych obiektów `tree`.
3. **`commit`**: niewielki nagłówek tekstowy (zazwyczaj od 200 do 300 bajtów) wskazujący na pojedynczy hash głównego `tree`, zero lub więcej hashy rodzicielskich `commit` oraz metadane autora.

Jeżeli monorepo zawiera 50 000 plików, a programista zmodyfikuje jedną linię w jednym pliku, nowy commit ponownie wykorzystuje dokładnie te same hashe `blob` i `tree` dla pozostałych 49 999 plików.

Tradycyjne monorepo w Git sprawia wrażenie ociężałego, ponieważ przyjęta konwencja przeciąża pojedynczą referencję `refs/heads/main` trzema sprzecznymi zadaniami:

- Przechowuje ona **całe ujednolicone drzewo katalogów** każdego projektu.
- Pociąga za sobą **cały powiązany przez rodziców łańcuch historycznych commitów** sięgający pierwszego dnia istnienia repozytorium.
- Znajduje się w przestrzeni nazw `refs/heads/*`, którą serwery Git domyślnie ogłaszają i negocjują podczas każdego wykonania `git clone` oraz `git fetch`.

Za każdym razem, gdy programista lub CI runner pobiera `refs/heads/main`, klient i serwer negocjują osiągalność w grafie commitów (commit graph reachability) obejmującym tysiące historycznych rewizji. Jeżeli ktoś trzy lata temu przypadkowo zatwierdził archiwum o rozmiarze 100 MB i usunął je następnego dnia, odpowiadający mu obiekt `blob` nadal pozostaje dowiązany do historycznego `tree` osiągalnego z poziomu `refs/heads/main`.

## Rozdzielenie przestrzeni nazw referencji

Protokół sieciowy Git (wire protocol) podczas standardowego klonowania ogłasza wyłącznie `refs/heads/*` oraz `refs/tags/*`. Referencje w niestandardowych przestrzeniach nazw, takich jak `refs/trunk/*` lub `refs/ws/*`, rezydują w dokładnie tym samym magazynie obiektów na serwerze, korzystają z tej samej kompresji delta w plikach packfile oraz mogą być jawnie pobierane lub wypychane, nie generując jednak żadnego narzutu dla domyślnych operacji clone.

Rozdzielenie tych zadań pomiędzy oddzielne referencje w jednym repozytorium eliminuje to wąskie gardło:

```
refs/heads/main               Tylko control plane (ok. 20 KB: reguły, .gitconfig, konfiguracja sync, skrypty)
refs/trunk/main               Bezrodzicowy snapshot commit wskazujący na najnowsze ujednolicone root tree
refs/trunk/history            Liniowy łańcuch commitów powiązanych z rodzicem, dzielący dokładny SHA-1 root tree
refs/ws/<actor>/<id>          Izolowane snapshoty workspace (changelists) na programistę lub agenta
refs/ws/cl/<change-id>/<tip>  Niezmienne patchsets: każdy tip zmiany przesłanej do review
refs/heads/land/<id>          Efemeryczny wyzwalacz merge queue usuwany natychmiast po wdrożeniu (landing)
```

### 1. Płaszczyzna sterowania (`refs/heads/main`)

Domyślna gałąź nie zawiera żadnego kodu źródłowego aplikacji. Śledzi jedynie reguły operacyjne repozytorium (`AGENTS.md`, `README.md`), współdzielony plik `.gitconfig` z aliasami workflow, konfigurację synchronizacji w języku Starlark (`sync.star`) oraz serwerowe skrypty scalające. Klonowanie domyślnej gałęzi przesyła około 20 KB danych i kończy się w milisekundach.

### 2. Bezrodzicowy snapshot trunka (`refs/trunk/main`)

Referencja `refs/trunk/main` wskazuje na kompletne, ujednolicone drzewo źródeł całej organizacji (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), lecz jej obiekt commit tworzony jest **bez flagi rodzica `-p`**.

Ponieważ `refs/trunk/main` nie posiada żadnych rodziców (`parents = []`), jej pobranie nie wymaga żadnej negocjacji grafu commitów. Serwer Git nie przemierza historii; przesyła pojedynczy commit główny (head commit) oraz jego bieżące obiekty katalogowe `tree`. Historyczne pliki binarne ani pliki usunięte w poprzednim miesiącu nie są osiągalne z poziomu `refs/trunk/main` i nigdy nie są przesyłane.

### 3. Liniowa historia audytu (`refs/trunk/history`)

Programiści nadal potrzebują poleceń `git blame` oraz `git log` podczas badania regresji. Za każdym razem, gdy zmiana jest wdrażana, skrypt scalający tworzy dwa obiekty commit wskazujące na **dokładnie ten sam hash SHA-1 drzewa głównego `$NEW_TREE`**:

```bash
# Bezrodzicowy snapshot commit do natychmiastowych checkoutów workspace typu depth-1
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Commit powiązany z rodzicem na potrzeby liniowego git log oraz git blame
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Utrzymywanie zarówno `refs/trunk/main`, jak i `refs/trunk/history` nie podwaja zajmowanego miejsca dyskowego. Ponieważ oba commity odwołują się do identycznego hasha `$NEW_TREE`, Content-Addressable Store systemu Git deduplikuje 100% obiektów `tree` i `blob`. Dodatkowy koszt pamięciowy bezrodzicowego snapshotu to pojedynczy nagłówek commitu o rozmiarze 250 bajtów.

### 4. Izolowane obszary robocze (`refs/ws/<actor>/<id>`)

Gałęzie zawierające prace w toku wypychane są do `refs/ws/<actor>/<id>`, a nie do `refs/heads/*`. Setka coding agents może co minutę zapisywać punkty kontrolne (checkpoints), nie zaśmiecając list rozwijanych gałęzi ani nie spowalniając polecenia `git fetch` dla ludzkich inżynierów.

## Onboarding w czterech krokach: jak działa checkout typu Sparse + Blobless

Przy takim układzie referencji nowy programista lub efemeryczny kontener coding agenta nie musi instalować niestandardowego CLI ani sterownika FUSE. Onboarding wymaga czterech kroków z użyciem standardowego Git oraz aliasów repozytorium:

```bash
# 1. Sklonuj control plane o rozmiarze 20 KB z włączonym filtrowaniem blobów oraz trybem sparse
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Załaduj aliasy repozytorium i podłącz refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Zadeklaruj katalogi domenowe wymagane dla danego zadania
git sparse-checkout set net/relay ipc/codec

# 4. Utwórz izolowany workspace oparty na najnowszym snapshocie trunka
git ws-new alice/optimize-framing
```

Każdy krok pobiera wyłącznie to, co jest niezbędne:

1. `git clone --filter=blob:none --sparse` pobiera control plane o rozmiarze 20 KB z `refs/heads/main`.
2. `git trunk-init` konfiguruje `+refs/trunk/*:refs/remotes/origin/trunk/*` i wykonuje pobranie typu blobless. Git ściąga metadane `tree` dla `refs/trunk/main` (zazwyczaj kilkadziesiąt kilobajtów) oraz **zero plików blob**.
3. `git sparse-checkout set net/relay ipc/codec` instruuje filtr indeksu Git w trybie cone-mode, aby zmaterializował wyłącznie katalog główny oraz wskazane dwa poddrzewa.
4. `git ws-new` przełącza na nową gałąź opartą na `origin/trunk/main`. Git pobiera wówczas na żądanie wyłącznie obiekty `blob` znajdujące się w katalogach `net/relay` oraz `ipc/codec`. Pozostałe 95% monorepo nigdy nie trafia na dysk.

### Perspektywa rozwoju: montowanie `refs/trunk/main` jako Virtual Filesystem (VFS)

Sparse checkout w połączeniu z klonowaniem typu blobless pokrywa codzienne przepływy pracy bez dodatkowego oprogramowania po stronie klienta. Ponieważ `refs/trunk/main` już stanowi czyste drzewo Merkle w Content-Addressable Store, architektura ta zapewnia również bezpośredni fundament dla opcjonalnego Virtual Filesystem (VFS) w przestrzeni użytkownika za pośrednictwem FUSE w systemie Linux, FileProvider w systemie macOS lub ProjFS w systemie Windows:

1. **Natychmiastowe montowanie pełnego drzewa (Instant Full-Tree Mount)**: lekki lokalny daemon montowania odczytuje obiekt głównego `tree` z `refs/trunk/main` i projektuje całą hierarchię katalogów monorepo w katalogu roboczym w ciągu milisekund, eliminując konieczność uruchamiania `git sparse-checkout set`.
2. **Pobieranie obiektów blob na żądanie (On-Demand Blob Faulting)**: zawartość plików pozostaje wirtualna do momentu, gdy kompilator, IDE lub agent wykona wywołanie systemowe `open(2)` lub `read(2)`. Daemon pobiera wówczas odpowiedni obiekt `blob` na podstawie skrótu SHA-1 z punktu końcowego CAS i buforuje go na lokalnym dysku NVMe.
3. **Nakładka Copy-on-Write dla obszarów roboczych**: lokalne modyfikacje zapisywane są do lekkiej górnej warstwy nakładkowej (overlay layer). Uruchomienie `git ws-save` oblicza skróty wyłącznie dla zmodyfikowanych ścieżek (dirty paths) w tej warstwie, zapisuje zaktualizowane obiekty `blob` i `tree`, a następnie wypycha wynikowy commit do `refs/ws/<actor>/<id>` bez skanowania niezmienionych katalogów.

## Model Changelist w czystym Git: serwerowe wdrażanie w pamięci (In-Memory Server-Side Landing)

W tradycyjnym przepływie pracy Git scalanie gałęzi funkcjonalnej (feature branch) tworzy albo dwurodzicowy merge commit, co czyni historię nieliniową, albo wymaga od programistów ręcznego wykonywania rebase i ścigania się ze współbieżnymi wypchnięciami do `main`.

Inspirując się modelem Changelist (CL) z `google3`, każdy workspace w naszej architekturze reprezentuje **pojedynczą atomową zmianę** względem snapshotu trunka. Podczas pracy lokalnej w `ws/alice/optimize-framing` programista lub agent może utworzyć dziesięć przyrostowych commitów (`wip`, `fix tests`, `lint`). Gdy zmiana jest gotowa do wdrożenia, serwer zwija deltę obszaru roboczego do pojedynczej liniowej rewizji trunka bez konieczności wykonywania checkoutu katalogu roboczego na CI runnerze.

Poniżej przedstawiono sposób, w jaki skrypt wdrażający (`land.sh`) wykonuje tę operację w pamięci przy użyciu Git plumbing w wersji 2.40+:

```bash
# 1. Zidentyfikuj bazowy snapshot commit, z którego rozgałęziono workspace
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Oblicz scalone drzewo główne w pamięci bez checkoutu drzewa roboczego
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

W kroku 2:

- Niezależnie od liczby lokalnych commitów utworzonych w gałęzi workspace, skrypt porównuje wyłącznie trzy hashe drzew: pierwotny snapshot bazowy (`$BASE_TREE`), bieżący snapshot trunka (`$MAIN_TREE`) oraz końcowe drzewo obszaru roboczego (`$WORK_TREE`).
- Jeżeli `refs/trunk/main` przesunął się naprzód w katalogu `//web/blog`, podczas gdy Alice edytowała `//net/relay`, polecenie `git merge-tree --write-tree` oblicza połączone drzewo główne `$NEW_TREE` bezpośrednio wewnątrz magazynu obiektów Git w ciągu milisekund, bez zapisywania jakichkolwiek plików w systemie plików runnera.
- Po przejściu opisanych poniżej kontroli polityki pojedyncze polecenie `git push --atomic` z flagą `--force-with-lease` aktualizuje `refs/trunk/main` oraz dołącza jeden liniowy commit do `refs/trunk/history`, natomiast wyzwalacz wdrożenia `refs/heads/land/<id>` zostaje usunięty.

## Egzekwowanie granic architektonicznych: czteropoziomowa widoczność oraz hierarchiczne pliki `OWNERS`

Konsolidacja kodu w jednym repozytorium sprawdza się wyłącznie wtedy, gdy granice między domenami są egzekwowane mechanicznie przed zatwierdzeniem commitu. Natychmiast po wygenerowaniu `$NEW_TREE` przez `git merge-tree --write-tree` (i przed aktualizacją trunka przez `git push --atomic`) nasz silnik polityk uruchamia dwie kontrole o złożoności O(delta) nad wynikiem `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Czteropoziomowa widoczność domen (Four-Tier Domain Visibility)

Drzewo główne podzielone jest na cztery poziomy widoczności:

| Prefiks katalogu                                                                       | Poziom            | Dozwolone importy                                | Zabronione importy             | Bramka `OWNERS`           |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :------------------------ |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | Egzekwowana               |
| `//third_party/*`                                                                      | External Vendor   | Samodzielne lub `//third_party/*`                | Wszystkie domeny spoza `third_party` | Egzekwowana          |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | Egzekwowana               |
| `//experimental/<actor>/*`                                                             | Sandbox           | Dowolny pakiet spoza `corp`                      | `//corp/*`                     | Zwolniona (auto-approved) |

Jeżeli publiczny pakiet w `//web/*` podejmie próbę zaimportowania wewnętrznego pakietu z `//corp/*` lub niepromowanego prototypu z `//experimental/*`, zadanie wdrażające zostaje przerwane przed modyfikacją `refs/trunk/main`.

### 2. Hierarchiczna weryfikacja `OWNERS` bez serwera Gerrit

Weryfikator egzekwuje katalogowe pliki `OWNERS` zgodnie z regułami dziedziczenia:

- Dla każdej ścieżki zmodyfikowanej między `$MAIN_TREE` a `$NEW_TREE` weryfikator przechodzi w górę drzewa od katalogu pliku aż do `//OWNERS`.
- Każdy plik `OWNERS` może zadeklarować `set noparent`, aby zablokować dziedziczenie zatwierdzeń z katalogów nadrzędnych, lub `per-file *.sql=@dba-team`, aby zawęzić uprawnienia zatwierdzania za pomocą wzorca glob dla nazw plików.
- **Niezmiennik ochrony przed manipulacją (Anti-Tampering Invariant)**: istniejące pliki `OWNERS` są zawsze odczytywane z `$MAIN_TREE` (bieżącego drzewa trunka), nigdy z `$NEW_TREE`. Nieuprawniony autor nie może przyznać sobie pozwolenia poprzez edycję pliku `OWNERS` w tym samym commicie obszaru roboczego.
- **Zwolnienie dla środowiska Sandbox**: każda ścieżka znajdująca się pod `//experimental/<actor>/*` omija kontrole `OWNERS`, dzięki czemu inżynierowie i agenty mogą swobodnie prototypować za pomocą polecenia `git ws-exp <actor> <project>`, a następnie przenieść pakiet do domeny produkcyjnej przy użyciu `git ws-graduate`.

## Code review bez tarcia: efemeryczne pull requesty i diffy snapshotów

Ponieważ `refs/heads/main` zawiera wyłącznie control plane, a `refs/trunk/main` jest bezrodzicowym commitem, otwarcie standardowego GitHub Pull Request bezpośrednio z gałęzi workspace do `main` prowadziłoby do próby porównania niepowiązanych historii. Rozwiązaliśmy ten problem za pomocą trzech przepływów review dostosowanych do różnych rodzajów zmian:

1. **Natychmiastowe dwukropkowe diffy workspace (`git ws-save` + Edge Diff Router)**
   Wypchnięcie workspace za pomocą `git ws-save` udostępnia `refs/ws/<actor>/<id>` poprzez lekki edge worker. Worker ten rozwiązuje `refs/trunk/main` oraz referencję obszaru roboczego do ich identyfikatorów SHA commitów i przekierowuje do widoku porównania dwukropkowego w GitHub (`/compare/<trunk-sha>..<ws-sha>`). W przypadku niewielkich poprawek lub zmian wygenerowanych przez agentów recenzenci mogą przejrzeć diff i kliknąć **Land** bezpośrednio w interfejsie webowym.
2. **Efemeryczne pull requesty w GitHub (`git ws-pr`)**
   Na potrzeby przeglądu linia po linii (line-by-line review) w serwisie GitHub polecenie `git ws-pr` wypycha bazowy snapshot commit (`$(git rev-list --max-parents=0 HEAD)`) do `refs/heads/base/<id>` oraz tip obszaru roboczego do `refs/heads/review/<id>`. Następnie otwiera GitHub Pull Request porównujący `review/<id>` z `base/<id>`. Ponieważ gałęzią bazową jest snapshot, z którego rozgałęziono workspace, zakładka **Files changed** w serwisie GitHub prezentuje wyłącznie deltę obszaru roboczego. Gdy recenzent kliknie **Merge pull request**, webhook promuje head commit do `refs/heads/land/<id>`, uruchamia pipeline wdrażający w pamięci oraz automatycznie usuwa zarówno `refs/heads/base/<id>`, jak i `refs/heads/review/<id>`.
3. **Pull requesty w zewnętrznych mirrorach**
   Zewnętrzni kontrybutorzy open-source nigdy nie muszą poznawać przepływu pracy monorepo. Tworzą forki i otwierają pull requesty w niezależnych repozytoriach lustrzanych (mirror repositories) w tradycyjny sposób.

### Zmiany, patchsety oraz przenoszenie zatwierdzeń (Approval Carry-Over)

Nazwa gałęzi nie może jednoznacznie identyfikować zmiany. Agent może wielokrotnie zmieniać nazwę swojej gałęzi, wykonywać amend na jej tipie lub rebase na nowszą wersję trunka przed wdrożeniem. Podobnie jak w systemie Gerrit, nasz workflow identyfikuje zmianę za pomocą stopki (trailer) `Change-Id: I<40 hex>` w treści komunikatu commitu będącego tipem. Polecenia `git ws-save`, `git ws-pr` oraz `git ws-land` dodają ten trailer, gdy tip jeszcze go nie zawiera, i zachowują go w przeciwnym razie, dzięki czemu identyfikator przetrwa operacje amend, rebase oraz zmiany nazw. Wdrożony commit trunka zachowuje ten trailer i zapisuje numer powiązanego z nim pull requestu, co pozwala poleceniu `git trunk-cl <number|Change-Id>` odnaleźć go w `refs/trunk/history`.

Każdy tip wysłany do review staje się patchsetem. Polecenie `git ws-pr` wypycha go do niezmiennej referencji `refs/ws/cl/<change-id>/<tip>` obok gałęzi przeznaczonych do review. Ponowne uruchomienie `git ws-pr` po wykonaniu amend lub `git ws-sync` dodaje kolejny patchset do tego samego pull requestu. Polecenie `git ws-ps` wypisuje listę patchsetów bieżącej zmiany, a `git ws-psdiff <a> <b>` wyświetla interdiff między dwoma wybranymi patchsetami, dzięki czemu recenzent czyta wyłącznie to, co uległo zmianie od poprzedniej rundy.

GitHub wiąże zatwierdzenie (approval) z pojedynczym commitem, wskutek czego każdy rebase wymagałby zazwyczaj nowego review. Nasz pipeline wdrażający akceptuje również zatwierdzenie udzielone innemu patchsetowi tej samej zmiany, gdy oba patchsety wprowadzają identyczną łatkę względem własnego snapshotu bazowego. Porównuje on wynik `git patch-id --verbatim` obliczony na pełnym binarnym diffie. Czysty rebase na nowszą wersję trunka zostaje wdrożony bez ponownego review, podczas gdy jakakolwiek modyfikacja treści, w tym zmiana białych znaków lub uprawnień pliku, wymaga nowego zatwierdzenia.

## Dwukierunkowa synchronizacja O(delta) oraz wydzielone gałęzie produkcyjne

Wiele organizacji publikuje poszczególne pakiety jako niezależne repozytoria GitHub, aby zewnętrzni użytkownicy mogli używać `go get`, `cargo install` lub tworzyć forki pojedynczego projektu bez konieczności dotykania monorepo. Niektóre projekty, takie jak statyczne blogi lub aplikacje webowe chronione bramkami wydań (release-gated web apps), utrzymują dodatkowo wydzieloną gałąź `production` obok `main`.

Nasz silnik synchronizacji w języku Starlark obsługuje zarówno eksport wychodzący, jak i wkład przychodzący w czasie **O(delta)**, proporcjonalnym do liczby plików zmienionych w commicie, a nie do całkowitego rozmiaru monorepo:

- **Łączenie indeksów typu Blobless (Blobless Index Splicing)**: podczas wplatania poddrzewa repozytorium lustrzanego do drzewa głównego monorepo lub wycinania go na zewnątrz, silnik ustawia zmienną `GIT_NO_LAZY_FETCH=1` oraz uruchamia `git update-index --index-info`, a następnie `git write-tree --missing-ok`. Niezmodyfikowane poddrzewa oraz obiekty blob pozostają przywoływane za pośrednictwem SHA-1 i nigdy nie są pobierane na CI runner.
- **Wstępne pobieranie wyłącznie delty blobów (Delta-Only Blob Prefetching)**: przed wypchnięciem eksportowanego commitu do niezależnego mirrora skrypt uruchamia `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` i wstępnie pobiera wyłącznie stare oraz nowe obiekty blob zmodyfikowanych plików za pomocą `git cat-file --batch`. Git może następnie obliczyć niewielki delta pack i wypchnąć zmiany do repozytorium lustrzanego w ciągu sekund.
- **Zachowanie workflow oraz gałęzi wydań (Release Branches)**: podczas eksportu wychodzącego synchronizator zachowuje własny katalog `.github/workflows/` każdego niezależnego repozytorium, dzięki czemu publiczne CI runnery uruchamiają testy projektu bezpośrednio na mirrorze. Każdy workflow w konfiguracji Starlark wskazuje na jawną gałąź, taką jak `main`, co zachowuje bramki wydań dla repozytoriów wdrażanych z oddzielnej gałęzi `production`. Wdrożenia w monorepo synchronizują się z gałęzią `main` mirrora, natomiast zautomatyzowane commity z metadanymi lub tłumaczeniami na gałęzi `main` synchronizują się zwrotnie do `refs/trunk/main` poprzez webhook. Promowanie gałęzi `main` do `production` pozostaje jawnym krokiem wydawniczym.

## Podsumowanie

Przedstawiona architektura traktuje magazyn obiektów Git jako Content-Addressable Store, oddziela `refs/heads/main` od `refs/trunk/main` oraz `refs/trunk/history`, identyfikuje każdą zmianę za pomocą `Change-Id` wraz z niezmiennymi patchsetami oraz scala drzewa w pamięci przy użyciu `git merge-tree --write-tree`. Koszt onboardingu rośnie wyłącznie wraz z liczbą katalogów potrzebnych do wykonania zadania, a koszt wdrażania zmian i synchronizacji mirrorów rośnie wraz z rozmiarem zmiany, nie zaś z rozmiarem całego repozytorium.
