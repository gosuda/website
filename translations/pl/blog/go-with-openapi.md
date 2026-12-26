---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go oraz ekosystem OpenAPI
description: Prezentacja bibliotek i strategii możliwych do zastosowania podczas tworzenia API opartych na OpenAPI w języku Go.
language: pl
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Wprowadzenie

Podczas tworzenia serwera Production Backend w języku Go jednym z pierwszych wyzwań, przed którymi staje zdecydowana większość programistów, jest następujące pytanie:

> W jaki sposób realizować dokumentację API...?

Po przeprowadzeniu wstępnego rozeznania można szybko dostrzec, że sporządzanie dokumentacji zgodnej ze specyfikacją OpenAPI jest korzystne, co w naturalny sposób skłania do poszukiwania bibliotek integrujących się z OpenAPI. Jednak nawet po podjęciu takiej decyzji pojawia się kolejny problem:

> Istnieje wiele bibliotek związanych z OpenAPI... którą z nich należy wybrać...?

Niniejszy dokument stanowi zwięzłe wprowadzenie do wybranych bibliotek, opracowane z myślą o osobach rozpoczynających pracę z językiem Go, które mierzą się z powyższym dylematem. Tekst został przygotowany według stanu na koniec 2024 roku, a ponieważ ekosystem tego języka podlega nieustannym zmianom, zaleca się traktowanie go jako punktu odniesienia i jednoczesne śledzenie bieżącego stanu rozwoju narzędzi.

### Strategie bibliotek wobec specyfikacji OpenAPI

Jak zapewne wiadomo, OpenAPI stanowi specyfikację służącą do jednoznacznego definiowania i dokumentowania REST API. Określenie takich elementów jak endpoint, żądanie oraz format odpowiedzi API w formacie YAML lub JSON umożliwia nie tylko wsparcie dla programistów, lecz także automatyzację generowania kodu po stronie frontendu i backendu, co istotnie ogranicza zbędne powtórzenia oraz drobne błędy ludzkie.

Aby w sposób naturalny zintegrować OpenAPI z projektem, biblioteki w ekosystemie Go przyjmują zasadniczo trzy główne strategie.

#### 1. Kompilowanie komentarzy Go do dokumentu specyfikacji OpenAPI

Jedną z trudności związanych z tworzeniem API zgodnie ze specyfikacją OpenAPI jest fakt, że właściwa dokumentacja oraz kod realizujący tę dokumentację znajdują się w odrębnych plikach i zupełnie różnych lokalizacjach. W rezultacie zaskakująco często dochodzi do sytuacji, w których kod został zaktualizowany bez aktualizacji dokumentacji lub dokumentacja została zmodyfikowana bez odpowiedniej zmiany w kodzie.

Posłużmy się prostym przykładem:

1. W pliku `./internal/server/user.go` zmodyfikowano logikę dotyczącą API, jednak
2. właściwa dokumentacja znajduje się w pliku `./openapi3.yaml`, przez co przypadkowe pominięcie jej aktualizacji jest bardzo prawdopodobne.
3. Jeżeli zmiany zostaną przesłane jako Pull Request bez świadomości tego problemu i przekazane współpracownikom do review,
4. recenzenci również nie zauważą żadnych modyfikacji w pliku `./openapi3.yaml`,
   co może doprowadzić do niepożądanej sytuacji, w której specyfikacja API pozostaje niezmieniona, podczas gdy faktyczna implementacja API uległa zmianie.

Zapisywanie dokumentacji API w postaci komentarzy Go pozwala w znacznym stopniu zniwelować ten problem. Ponieważ kod i dokumentacja znajdują się w jednym miejscu, podczas modyfikowania kodu można równocześnie aktualizować komentarze. Istnieją narzędzia, które na podstawie takich komentarzy automatycznie generują dokument specyfikacji OpenAPI.

Reprezentatywnym projektem tego rodzaju jest [Swag](https://github.com/swaggo/swag). Narzędzie Swag parsuje komentarze w kodzie Go i generuje dokument w formacie OpenAPI 2. Sposób użycia jest prosty: nad funkcją handlera należy umieścić komentarze zgodne z formatem określonym przez daną bibliotekę.

```go
// @Summary Tworzenie użytkownika
// @Description Tworzy nowego użytkownika.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "유저 정보"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Po zamieszczeniu takich komentarzy narzędzie CLI o nazwie Swag parsuje je i generuje dokument OpenAPI 2. Operacja ta jest zazwyczaj wykonywana w ramach procesu CI, a wygenerowany dokument specyfikacji OpenAPI jest udostępniany w Git Repository, w końcowych artefaktach kompilacji lub w odrębnym zewnętrznym systemie zarządzania dokumentacją API, gdzie służy do współpracy z innymi projektami.

**Zalety:**

- Ponieważ komentarze współistnieją z kodem, **prawdopodobieństwo rozbieżności między rzeczywistym kodem a dokumentacją ulega zmniejszeniu.**
- Możliwe jest **proste i swobodne dokumentowanie** za pomocą samych komentarzy, bez konieczności stosowania dodatkowych narzędzi lub złożonej konfiguracji.
- Z uwagi na fakt, że komentarze nie wpływają na rzeczywistą logikę API, podejście to **sprzyja dodawaniu tymczasowych funkcji, których publiczne ujawnienie w dokumentacji byłoby kłopotliwe.**

**Wady:**

- Wraz ze wzrostem liczby wierszy komentarzy **czytelność pojedynczego pliku źródłowego może ulec pogorszeniu.**
- **Wyrażenie wszystkich elementów specyfikacji API w formie komentarzy może okazać się trudne.**
- Ponieważ dokumentacja nie wymusza określonej struktury kodu, **nie można zagwarantować pełnej zgodności dokumentacji OpenAPI z rzeczywistą logiką.**

## 2. Generowanie kodu Go z dokumentu specyfikacji OpenAPI

Istnieje również podejście, w którym Single source of Truth (SSOT) nie stanowi kod Go, lecz dokumentacja. Polega ono na uprzednim zdefiniowaniu specyfikacji OpenAPI, a następnie wygenerowaniu kodu Go na podstawie tej definicji. Ponieważ to specyfikacja API generuje kod, z perspektywy kultury wytwarzania oprogramowania podejście to wymusza priorytetowe projektowanie API. Fakt, że definiowanie specyfikacji API stanowi pierwszy etap prac, pozwala wcześnie zapobiec niekorzystnej sytuacji, w której dopiero po zakończeniu implementacji dostrzega się braki wymagające równoczesnej zmiany specyfikacji i modyfikacji całego kodu.

Reprezentatywnymi projektami wykorzystującymi tę metodę są [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) oraz [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Procedura użycia jest następująca:

1. Należy utworzyć dokument yaml lub json zgodny ze specyfikacją OpenAPI, a następnie
2. uruchomić narzędzie CLI,
3. w wyniku czego zostanie wygenerowany odpowiadający mu kod stub w języku Go.
4. Następnie pozostaje jedynie zaimplementować szczegółową logikę dla poszczególnych API, tak aby wygenerowany stub mógł z niej korzystać.

Poniżej przedstawiono przykład kodu generowanego przez narzędzie oapi-codegen:

```go
// StrictServerInterface reprezentuje wszystkie handlery serwera.
type StrictServerInterface interface {
	// ...
	// Zwraca wszystkie zwierzęta
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Za pośrednictwem powyższego interfejsu kod wygenerowany przez oapi-codegen wykonuje logikę parsowania oraz Validation elementów takich jak query parameters, header i body, a następnie wywołuje odpowiednią metodę zadeklarowaną w interfejsie. Programista musi jedynie dostarczyć implementację tego interfejsu, aby zakończyć prace niezbędne do realizacji API.

**Zalety:**

- Ponieważ **specyfikacja powstaje przed rozpoczęciem implementacji**, w przypadku współpracy wielu zespołów **sprzyja to równoległemu prowadzeniu prac**.
- Kod odpowiedzialny za **powtarzalne, żmudne zadania** jest **generowany automatycznie**, co **zwiększa efektywność pracy** przy jednoczesnym zachowaniu **łatwości procesu debugowania**.
- Łatwiej jest zagwarantować, że **stan dokumentacji oraz kodu pozostaje zawsze spójny**.

**Wady:**

- W przypadku braku znajomości samej specyfikacji OpenAPI występuje **pewna początkowa krzywa uczenia się**.
- Ponieważ struktura kodu obsługującego API jest generowana automatycznie przez projekt, **wprowadzanie niestandardowych dostosowań może okazać się trudne.**

> Komentarz autora.
> Według stanu na październik 2024 roku kod Go generowany przez OpenAPI Generator narzuca nie tylko logikę API, lecz także strukturę całego projektu, a sztywność tej architektury sprawia, że generowany kod nie nadaje się do rozbudowy o różnorodne funkcje niezbędne w rzeczywistym środowisku Production. Osobom wybierającym tę strategię zdecydowanie zaleca się korzystanie z narzędzia oapi-codegen. Autor niniejszego tekstu wykorzystuje zestaw oapi-codege + echo + StrictServerInterface.

## 3. Generowanie dokumentu specyfikacji OpenAPI z kodu Go

Gdy kilkudziesięciu lub kilkuset programistów rozwija ten sam serwer, nieuchronnie pojawia się problem utraty spójności pomiędzy poszczególnymi API. Jako intuicyjny przykład można wskazać sytuację, w której specyfikacja ponad 100 endpointów API zostanie zadeklarowana w jednym pliku OpenAPI yaml: taki plik szybko rozrasta się do ponad 10 000 wierszy, a podczas dodawania kolejnych endpointów API nieuchronnie dochodzi do naruszania ogólnej jednolitości API, między innymi poprzez duplikowanie deklaracji tych samych modeli, pomijanie niektórych pól czy tworzenie nazw ścieżek niezgodnych z przyjętymi konwencjami.

Aby rozwiązać ten problem, można wyznaczyć osobę odpowiedzialną (Owner) za utrzymywanie pliku OpenAPI yaml lub opracować narzędzie typu Linter wykrywające błędy automatycznie w procesie CI. Można jednak również zdefiniować Domain-specific language (DSL) w języku Go, aby wymusić jednolitą spójność wszystkich API.

Czołowym projektem stosującym tę technikę jest Kubernetes (zbudowany samodzielnie bez wykorzystania odrębnej biblioteki), natomiast w innych projektach można skorzystać między innymi z [go-restful](https://github.com/emicklei/go-restful) lub [goa](https://goa.design/). Poniżej przedstawiono przykład użycia `goa`:

```go
var _ = Service("user", func() {
    Method("create", func() {
        Payload(UserPayload)
        Result(User)
        HTTP(func() {
            POST("/users")
            Response(StatusOK)
        })
    })
})
```

Zapisanie powyższego, kompilowalnego kodu Go zapewnia istotną korzyść polegającą na jednoczesnym zdefiniowaniu zarówno implementacji API `POST /users`, jak i odpowiadającej mu dokumentacji.

**Zalety:**

- Ponieważ wszystkie elementy wynikają bezpośrednio z kodu, **łatwo jest utrzymać spójność API w skali całego projektu**.
- Wykorzystanie silnego systemu typów języka Go pozwala uzyskać **dokładniejszą i mniej dyskusyjną specyfikację** niż w przypadku posługiwania się pełnym zakresem funkcji OpenAPI 3.

**Wady:**

- Konieczne jest **opanowanie DSL zdefiniowanego przez dany framework**, a **zastosowanie tego rozwiązania w istniejącym kodzie może być trudne.**
- Z uwagi na konieczność ścisłego przestrzegania reguł narzucanych przez framework **swoboda oraz elastyczność mogą ulec ograniczeniu.**

**Podsumowanie**

Każda z przedstawionych metod posiada swoje zalety i wady, dlatego istotne jest dobranie rozwiązania odpowiedniego do wymagań projektu oraz preferencji zespołu. Najważniejsze nie jest jednak samo wskazanie jednej, uniwersalnie najlepszej metody, lecz dokonanie trafnej oceny, które rozwiązanie najlepiej odpowiada aktualnym uwarunkowaniom, aby podnieść produktywność pracy oraz cieszyć się **wcześniejszym zakończeniem pracy** i **satysfakcjonującą równowagą między życiem zawodowym a prywatnym**.

Mimo że niniejszy artykuł został napisany według stanu na październik 2024 roku, ekosystem Go i OpenAPI nieustannie ewoluuje. Z tego względu, uwzględniając upływ czasu od momentu publikacji do chwili lektury, warto regularnie śledzić aktualny stan poszczególnych bibliotek i projektów oraz zmiany w ich zaletach i wadach.

Życzę udanego korzystania z języka Go~ 😘
