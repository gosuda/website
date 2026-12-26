---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Endnu mere bekvem håndtering af HTTP-fejl + RFC7807
description: Er fejlhåndtering i Go API'er besværlig? Håndter dem enklere og mere klart med RFC7807.
language: da
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Oversigt

Når man opretter et HTTP API i programmeringssproget Go, er den mest besværlige opgave fejlhåndtering. Et repræsentativt eksempel på sådan kode ses nedenfor.

```go
func(w http.ResponseWriter, r *http.Request) {
    err := doSomething()
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        log.Printf("error occurred: %v", err)
        return
    }
    // ...
}
```

Hvis der kun er et begrænset antal API'er, vil denne fremgangsmåde sandsynligvis ikke volde nævneværdige ulemper. Efterhånden som antallet af API'er øges, og den interne logik bliver mere kompleks, bliver tre forhold imidlertid særligt problematiske.

1. Returnering af passende fejlkoder
2. Et stort antal resultatlogs, der skal skrives
3. Formidling af klare fejlmeddelelser

## Hovedafsnit

### Returnering af passende fejlkoder

Naturligvis udgør punkt 1, returnering af passende fejlkoder, et personligt irritationsmoment for mig. En erfaren udvikler vil formodentlig altid være i stand til at finde og indsætte den korrekte kode; for både mig selv og mindre erfarne udviklere kan det imidlertid blive vanskeligt at anvende passende fejlkoder konsekvent, i takt med at logikken bliver mere kompleks og antallet af tilfælde stiger. Der findes flere mulige metoder til at håndtere dette, hvor den mest udbredte er at designe API-logikflowet på forhånd og derefter skrive koden således, at den returnerer de korrekte fejl. ~~Gør endelig dette~~

Dette fremstår imidlertid ikke som den optimale fremgangsmåde for menneskelige udviklere, der understøttes af en IDE (eller Language Server). Eftersom selve REST API'et udnytter betydningen i fejlkoderne i videst muligt omfang, kan man desuden foreslå en alternativ tilgang. Man kan oprette en ny implementation af fejl-interfacet (`error`), benævnt `HttpError`, som lagrer `StatusCode` og `Message`. Dernæst stilles hjælpefunktioner som den følgende til rådighed.

```go
err := httperror.BadRequest("wrong format")
```

Hjælpefunktionen `BadRequest` returnerer en `HttpError`, hvori `StatusCode` er sat til 400, og `Message` er sat til den værdi, der modtages som argument. Herudover kan man naturligvis også slå hjælpefunktioner såsom `NotImplement`, `ServiceUnavailable`, `Unauthorized` og `PaymentRequired` op og tilføje dem via autofuldførelse. Dette er hurtigere end gentagne gange at konsultere et forberedt designdokument og mere pålideligt end hver gang at indtaste fejlkoderne som tal. ~~Siger De, at de alle allerede findes som `http.StatusCode`-konstanter? Stille~~

### Et stort antal resultatlogs, der skal skrives

Når der opstår en fejl, skal der naturligvis registreres en log. Hvis man helt fra begyndelsen skriver kode til at logge ved hvert eneste forventede afslutningspunkt, når et API kaldes og man ønsker at registrere, om forespørgslen lykkedes eller mislykkedes, vil omfanget af kode, der skal skrives, hurtigt vokse. Ved at indpakke selve handleren én gang kan dette i stedet administreres centralt.

Nedenfor vises et eksempel, hvor en `chi`-router indpakkes.

```go
package chiwrap

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/gosuda/httpwrap/httperror"
)

type Router struct {
	router      chi.Router
	errCallback func(err error)
}

func NewRouter(errCallback func(err error)) *Router {
	if errCallback == nil {
		errCallback = func(err error) {}
	}
	return &Router{
		router:      chi.NewRouter(),
		errCallback: errCallback,
	}
}

type HandlerFunc func(writer http.ResponseWriter, request *http.Request) error

func (r *Router) Get(pattern string, handler HandlerFunc) {
	r.router.Get(pattern, func(writer http.ResponseWriter, request *http.Request) {
		if err := handler(writer, request); err != nil {
			he := &httperror.HttpError{}
			switch errors.As(err, &he) {
			case true:
				http.Error(writer, he.Message, he.Code)
			case false:
				http.Error(writer, err.Error(), http.StatusInternalServerError)
			}
			r.errCallback(err)
		}
	})
}
```

Router-strukturen indeholder `chi.Router` internt, således at den er konstrueret til at videreføre funktionaliteten fra `chi.Router` uændret. Betragter man metoden `Get`, kontrollerer den, om den `HttpError`-struktur, der returneres af den ovenfor foreslåede hjælpefunktion, er blevet returneret, håndterer svaret derefter på passende vis og videregiver generelle `error`-tilfælde samlet til fejl-callback-funktionen. Dette callback modtages gennem konstruktøren.

Nedenfor vises et eksempel på kode skrevet ved anvendelse af denne package.

```go
package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/gosuda/httpwrap/httperror"
	"github.com/gosuda/httpwrap/wrapper/chiwrap"
)

func main() {
    ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer cancel()

	r := chiwrap.NewRouter(func(err error) {
		log.Printf("Router log test: Error occured: %v", err)
	})
	r.Get("/echo", func(writer http.ResponseWriter, request *http.Request) error {
		name := request.URL.Query().Get("name")
		if name == "" {
			return httperror.BadRequest("name is required")
		}

		writer.Write([]byte("Hello " + name))
		return nil
	})

	svr := http.Server{
		Addr:    ":8080",
		Handler: r,
	}
	go func() {
		if err := svr.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

    <-ctx.Done()
    svr.Shutdown(context.Background())
}
```

Hvordan ser det ud? Ved blot at oprette og returnere `HttpError` via hjælpefunktioner kan man lade det overordnede scope svare med den passende fejlkode og fejlmeddelelse, samtidig med at man registrerer et callback, der muliggør passende logning for hver enkelt implementeret service. Såfremt der er behov for yderligere funktionalitet, kan løsningen udvides til at anvende eksempelvis `RequestID` for at opnå detaljeret logning.

### Formidling af klare fejlmeddelelser

Til dette formål findes specifikationen RFC7807. RFC7807 definerer og anvender hovedsageligt følgende elementer.

- `type`: En URI, der identificerer fejltypen. Dette er sædvanligvis et dokument, der beskriver fejlen.
- `title`: En kortfattet beskrivelse på én linje af, hvilken fejl der er tale om.
- `status`: Svarer til HTTP Status Code.
- `detail`: En menneskeligt læsbar, detaljeret forklaring af den pågældende fejl.
- `instance`: Den URI, hvor fejlen opstod. Hvis fejlen eksempelvis opstod ved `GET /user/info`, vil værdien være `/user/info`.
- `extensions`: Supplerende elementer til beskrivelse af fejlen, udformet som et JSON Object.
  - I tilfælde af `BadRequest` kan dette eksempelvis indeholde brugerens input.
  - Alternativt kan det ved `TooManyRequest` indeholde tidspunktet for den seneste forespørgsel.

For at gøre dette let at anvende oprettes en ny fil i `httperror`-packagen på samme placering som `HttpError`, hvori strukturen `RFC7807Error` defineres, således at den kan konstrueres ved hjælp af method chaining-mønsteret.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Standardtype i henhold til RFC7807
		Title:  title,
		Status: status,
		Detail: detail,
	}
}

func BadRequestProblem(detail string, title ...string) *RFC7807Error {
	t := "Bad Request"
	if len(title) > 0 && title[0] != "" {
		t = title[0]
	}
	return NewRFC7807Error(http.StatusBadRequest, t, detail)
}

func (p *RFC7807Error) WithType(typeURI string) *RFC7807Error { ... }
func (p *RFC7807Error) WithInstance(instance string) *RFC7807Error { ... }
func (p *RFC7807Error) WithExtension(key string, value interface{}) *RFC7807Error { ... }
```

`"about:blank"` for `Type` er standardværdien. Den angiver en ikke-eksisterende side. Nedenfor ses et eksempel på oprettelse af en fejl for en ugyldig forespørgsel.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Med enkel method chaining kan der genereres en struktureret fejlmeddelelse til brugeren. For desuden at kunne udnytte den ovenfor beskrevne centraliserede router kan følgende metode understøttes.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Hvis marshaling mislykkes, faldes der tilbage på udelukkende at anvende detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Anvendes dette uændret til at modificere det foregående eksempel, får man følgende kode.

```go
package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/gosuda/httpwrap/httperror"
	"github.com/gosuda/httpwrap/wrapper/chiwrap"
)

func main() {
    ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer cancel()

	r := chiwrap.NewRouter(func(err error) {
		log.Printf("Router log test: Error occured: %v", err)
	})
	r.Get("/echo", func(writer http.ResponseWriter, request *http.Request) error {
		name := request.URL.Query().Get("name")
		if name == "" {
			return httperror.BadRequestProblem("name is required", "Bad User Input").
                WithType("https://example.com/errors/validation").
                WithInstance("/api/echo").
                WithExtension("invalid_field", "name").
                WithExtension("expected_format", "string").
                WithExtension("actual_value", name).
                ToHttpError()
		}

		writer.Write([]byte("Hello " + name))
		return nil
	})

	svr := http.Server{
		Addr:    ":8080",
		Handler: r,
	}
	go func() {
		if err := svr.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

    <-ctx.Done()
    svr.Shutdown(context.Background())
}
```

## Konklusion

Ved at håndtere fejl ved hjælp af en centraliseret router som denne kan man reducere byrden ved hver gang at kontrollere fejlkoder og formulere passende fejlmeddelelser. Ved endvidere at anvende RFC7807 til at levere strukturerede fejlmeddelelser hjælpes klienten med at forstå og håndtere fejlene. Gennem denne metode kan fejlhåndtering i HTTP API'er skrevet i Go gøres endnu enklere og mere konsistent.

Koden fra denne artikel kan findes i repository'et [gosuda/httpwrap](https://github.com/gosuda/httpwrap).