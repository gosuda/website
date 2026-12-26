---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go og OpenAPI-økosystemet
description: En introduktion til biblioteker og strategier, der kan anvendes ved udvikling af OpenAPI-baserede API'er i sproget Go.
language: da
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Indledning

Når man udvikler en Production Backend-server i sproget Go, er en af de første vanskeligheder, som næsten alle udviklere støder på, følgende:

> API-dokumentation, hvordan griber man det an?

Ved en kort undersøgelse af dette emne indser man, at det er fordelagtigt at udarbejde dokumentation, der overholder OpenAPI-specifikationen, hvorefter man naturligt begynder at lede efter biblioteker, der integrerer med OpenAPI. Selv når denne beslutning er truffet, opstår det næste spørgsmål imidlertid:

> Der findes mange biblioteker relateret til OpenAPI; hvilket bør man vælge?

Dette dokument er en kortfattet introduktion til biblioteker, udarbejdet til nybegyndere i Go, som befinder sig i denne situation. Dokumentet er skrevet med udgangspunkt i status ved udgangen af 2024, og eftersom sprogøkosystemet konstant er i forandring, anbefales det at anvende det som reference og løbende holde sig orienteret om den seneste udvikling.

### Bibliotekernes strategier i håndteringen af OpenAPI

Som det allerede måtte være bekendt, er OpenAPI en specifikation til tydelig definition og dokumentation af REST API'er. Ved at definere API'ets Endpoints, requests, response-formater m.v. i YAML- eller JSON-format bidrager den i væsentlig grad til at automatisere kodegenerering ikke blot for udviklere, men også på frontend- og backendsiden, hvilket reducerer meningsløs gentagelse og mindsker mindre menneskelige fejl.

For at integrere OpenAPI naturligt i et projekt anvender bibliotekerne i Go-økosystemet overordnet set følgende tre strategier.

#### 1. Sammensætning af Go-kommentarer til et OpenAPI-specifikationsdokument

En af de udfordringer, der opstår ved at udvikle et API i overensstemmelse med OpenAPI, er, at den faktiske dokumentation og koden, der implementerer den pågældende dokumentation, findes i separate filer på helt forskellige placeringer; derfor forekommer det oftere, end man skulle tro, at koden opdateres uden at dokumentationen opdateres, eller at dokumentationen opdateres uden at koden opdateres.

Som et enkelt eksempel kan nævnes følgende forløb:

1. Logikken for et API ændres i filen `./internal/server/user.go`,
2. den faktiske dokumentation findes i `./openapi3.yaml`, og ændringen hertil kan ved en fejl blive glemt.
3. Hvis en Pull Request oprettes og sendes til review hos kolleger, uden at dette problem bemærkes,
4. vil reviewerne heller ikke kunne se nogen ændringer i `./openapi3.yaml`,
   hvilket kan føre til den uheldige situation, at API-specifikationen forbliver uændret, mens den faktiske API-implementering er blevet ændret.

Ved at skrive API-dokumentationen i form af Go-kommentarer kan dette problem til en vis grad afhjælpes. Da kode og dokumentation er samlet på ét sted, kan kommentarerne opdateres samtidig med, at koden ændres. Der findes værktøjer, som automatisk genererer et OpenAPI-specifikationsdokument på baggrund af disse kommentarer.

Et repræsentativt projekt er [Swag](https://github.com/swaggo/swag). Swag parser kommentarerne i Go-koden og genererer et dokument i OpenAPI 2-format. Anvendelsen er enkel: Man skriver blot kommentarer over handler-funktionen i det format, som det pågældende bibliotek foreskriver.

```go
// @Summary Opret bruger
// @Description Opretter en ny bruger.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "Brugeroplysninger"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Når kommentarerne skrives på denne måde, parser et CLI ved navn Swag disse kommentarer og genererer et OpenAPI 2-dokument. Dette udføres typisk som led i CI-processen, og det genererede OpenAPI-specifikationsdokument distribueres til et Git Repository, det endelige build-output eller et eksternt API-dokumentationssystem, så det kan anvendes i samarbejdet med andre projekter.

**Fordele:**

- Da kommentarerne befinder sig sammen med koden, **mindskes risikoen for, at den faktiske kode og dokumentationen afviger fra hinanden.**
- Uden særskilte værktøjer eller kompleks konfiguration kan man **enkelt og frit udarbejde dokumentation** udelukkende ved hjælp af kommentarer.
- Eftersom kommentarer ikke påvirker den faktiske API-logik, er metoden velegnet til at **tilføje midlertidig funktionalitet, som det er uønsket at offentliggøre i dokumentationen.**

**Ulemper:**

- Når antallet af kommentarlinjer vokser, kan **læsbarheden af en enkelt kodefil blive forringet.**
- Det kan være **vanskeligt at udtrykke alle API-specifikationer i form af kommentarer.**
- Da dokumentationen ikke håndhæver koden, **kan man ikke garantere, at OpenAPI-dokumentet og den faktiske logik stemmer overens.**

## 2. Generering af Go-kode ud fra et OpenAPI-specifikationsdokument

Der findes også en metode, hvor Single source of Truth (SSOT) placeres i dokumentationen frem for i Go-koden. Det indebærer, at man først definerer OpenAPI-specifikationen og derefter genererer Go-kode på baggrund af det definerede indhold. Fordi API-specifikationen direkte genererer koden, kan man kulturelt håndhæve en praksis, hvor API-designet udarbejdes først, og da definitionen af API-specifikationen indleder udviklingsrækkefølgen, har metoden den styrke, at den tidligt kan forhindre uheldige situationer, hvor mangler først opdages efter afsluttet udvikling, hvilket ville kræve både ændringer i API-specifikationen og omskrivning af hele koden.

Repræsentative projekter, der anvender denne metode, er [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) og [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Anvendelsen er enkel:

1. Udarbejd et yaml- eller json-dokument i overensstemmelse med OpenAPI-specifikationen,
2. kør et CLI,
3. hvorefter den tilsvarende Go stub-kode genereres.
4. Herefter behøver man blot selv at implementere den detaljerede logik for hvert enkelt API, så denne stub kan anvende den.

Følgende er et eksempel på kode genereret af oapi-codegen:

```go
// StrictServerInterface repræsenterer alle server handlers.
type StrictServerInterface interface {
	// ...
	// Returnerer alle kæledyr
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Med ovenstående interface som mellemled er strukturen således, at den kode, som oapi-codegen genererer, udfører logik såsom parsing og Validation af query parameters, header og body samt kalder den passende method, der er erklæret i interfacet. Brugeren behøver blot at implementere en konkretisering af ovenstående interface for at færdiggøre det nødvendige arbejde med API-implementeringen.

**Fordele:**

- Da **specifikationen udarbejdes først, hvorefter udviklingen påbegyndes**, er det fordelagtigt for **parallel udførelse af opgaver**, når flere teams samarbejder.
- Da koden til de **gentagne, manuelle rutineopgaver** **genereres automatisk**, **øges arbejdseffektiviteten**, samtidig med at **forholdene for debugging fortsat er gunstige.**
- Det er let at garantere, at **dokumentation og kode altid stemmer overens.**

**Ulemper:**

- Hvis man ikke har kendskab til selve OpenAPI-specifikationen, **forekommer der en vis indlæringskurve i begyndelsen.**
- Da koden til håndtering af API'et genereres automatisk af projektet, **kan det være vanskeligt at imødekomme behov for tilpasning.**

> Forfatterens kommentar.
> Pr. oktober 2024 fremtvinger den Go-kode, som OpenAPI Generator genererer, ikke blot API-logikken, men hele projektets struktur, og projektstrukturen er så rigid, at koden er uegnet til at tilføje de mange funktioner, der kræves i et faktisk Production-miljø. Dem, der vælger denne strategi, anbefales kraftigt at anvende oapi-codegen. Forfatteren anvender oapi-codege + echo + StrictServerInterface.

## 3. Generering af et OpenAPI-specifikationsdokument ud fra Go-kode

Når snesevis eller hundredvis af personer udvikler på den samme server, opstår der uundgåeligt det problem, at ensartetheden mellem de enkelte API'er kan gå tabt. Som et intuitivt eksempel vil en erklæring af specifikationerne for mere end 100 API Endpoints i én enkelt OpenAPI yaml-fil medføre, at filen vokser til et monstrum på over 10.000 linjer; når nye API Endpoints deklareres, vil man uundgåeligt komme til at dobbeltdeklarere de samme modeller, udelade visse felter eller indføre Path-navngivning, der afviger fra konventionerne, hvorved den overordnede ensartethed i API'et gradvist brydes ned.

For at løse dette problem kunne man udpege en særskilt Owner til at administrere OpenAPI yaml-filen eller udvikle en Linter, der automatisk opdager afvigelser i CI-processen; man kan imidlertid også definere et Domain-specific language (DSL) i sproget Go for at håndhæve konsistent ensartethed på tværs af alle API'er.

Et repræsentativt projekt, der anvender denne teknik, er Kubernetes (opbygget internt uden eksterne biblioteker), og man kan ligeledes afprøve projekter som [go-restful](https://github.com/emicklei/go-restful) og [goa](https://goa.design/). Følgende er et eksempel på anvendelsen af `goa`:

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

Når man skriver kompilerbar Go-kode som ovenfor, opnår man den fordel, at både implementeringen af `POST /users` API'et og definitionen af dets dokumentation færdiggøres samtidig.

**Fordele:**

- Da alt udspringer af koden, **er det let at opretholde API-konsistens på tværs af hele projektet**.
- Ved at udnytte Go's stærke typesystem kan man opnå en **mere præcis og utvetydig specifikation**, end hvis man udnyttede samtlige funktioner i OpenAPI3.

**Ulemper:**

- **Man skal sætte sig ind i det DSL, som hvert framework definerer**, og **det kan være vanskeligt at anvende metoden på eksisterende kode.**
- Eftersom man er tvunget til at følge de regler, som frameworket foreskriver, **kan frihedsgraden og fleksibiliteten blive reduceret.**

**Afslutning**

Hver metode har sine fordele og ulemper, og det er vigtigt at vælge den egnede fremgangsmåde på baggrund af projektets krav og teamets præferencer. Det vigtigste er altid ikke, hvilken metode der i sig selv er bedst, men at foretage en vurdering af, hvilken løsning der passer bedst til den aktuelle situation, således at man kan opnå høj udviklingsproduktivitet og nyde **tidlig fyraften** og en **tilfredsstillende balance mellem arbejde og fritid**.

Selvom denne artikel er skrevet med udgangspunkt i oktober 2024, er Go- og OpenAPI-økosystemet i fortsat udvikling; det anbefales derfor, under hensyntagen til tidsforskellen til læsningstidspunktet, løbende at følge med i de enkelte bibliotekers og projekters aktuelle status samt deres ændrede fordele og ulemper.

Ønskes et glædeligt liv med Go. 😘
