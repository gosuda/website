---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: HTTP-Fehlerbehandlung komfortabler gestalten + RFC7807
description: Empfinden Sie die Fehlerbehandlung in Go-APIs als mühsam? Behandeln Sie diese mit RFC7807 einfacher und präziser.
language: de
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Überblick

Bei der Erstellung einer HTTP-API in der Programmiersprache Go stellt die Fehlerbehandlung den mühsamsten Aspekt dar. Ein typisches Beispiel hierfür ist der folgende Code:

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

Sofern nur wenige APIs vorhanden sind, dürfte diese Vorgehensweise keine besonderen Unannehmlichkeiten bereiten. Mit zunehmender Anzahl an APIs und steigender Komplexität der internen Logik werden jedoch drei Aspekte störend:

1. Rückgabe eines angemessenen Fehlercodes
2. Hoher Aufwand für die Erstellung zahlreicher Ergebnis-Logs
3. Übermittlung einer eindeutigen Fehlermeldung

## Hauptteil

### Rückgabe eines angemessenen Fehlercodes

Selbstverständlich stellt Punkt 1, die Rückgabe eines angemessenen Fehlercodes, eine persönliche Unzufriedenheit meinerseits dar. Erfahrene Entwickler werden stets den passenden Code ermitteln und einfügen; ich selbst sowie weniger erfahrene Entwickler können jedoch bei wachsender Komplexität der Logik und steigender Häufigkeit Schwierigkeiten haben, konsistent geeignete Fehlercodes zu verwenden. Hierfür existieren diverse Ansätze, wobei der gebräuchlichste darin besteht, den Ablauf der API-Logik vorab zu entwerfen und den Code anschließend so zu verfassen, dass er die entsprechenden Fehler zurückgibt. ~~Verfahren Sie so~~

Dies erscheint jedoch für einen menschlichen Entwickler, der durch eine IDE (beziehungsweise einen Language Server) unterstützt wird, nicht als die optimale Methode. Da eine REST API selbst die Semantik der Fehlercodes umfassend nutzt, lässt sich zudem ein alternativer Ansatz vorschlagen. Es wird eine neue Implementierung des Error-Interfaces (`error`) namens `HttpError` erstellt, welche `StatusCode` und `Message` speichert. Darüber hinaus wird die folgende Helper-Funktion bereitgestellt:

```go
err := httperror.BadRequest("wrong format")
```

Die Helper-Funktion `BadRequest` gibt ein `HttpError`-Objekt zurück, bei dem `StatusCode` auf 400 und `Message` auf den übergebenen Argumentwert gesetzt sind. Selbstverständlich lassen sich darüber hinaus weitere Helper-Funktionen wie `NotImplement`, `ServiceUnavailable`, `Unauthorized`, `PaymentRequired` und dergleichen über die Autovervollständigung abfragen und ergänzen. Dieses Vorgehen ist schneller als das jeweilige Nachschlagen in einem vorbereiteten Entwurfsdokument und zuverlässiger als die wiederholte manuelle Eingabe numerischer Fehlercodes. ~~Sämtliche Werte sind bereits in den `http.StatusCode`-Konstanten enthalten? Psst~~

### Hoher Aufwand für die Erstellung zahlreicher Ergebnis-Logs

Tritt ein Fehler auf, wird selbstverständlich ein Log-Eintrag erstellt. Wenn beim Aufruf einer API protokolliert werden soll, ob die Anfrage erfolgreich war oder fehlgeschlagen ist, erhöht das Platzieren von Log-Anweisungen an sämtlichen potenziellen Endpunkten die Menge des zu schreibenden Codes erheblich. Indem der Handler selbst einmal ummantelt wird, lässt sich dies zentral verwalten.

Das folgende Beispiel zeigt die Ummantelung eines `chi`-Routers:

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

Die Router-Struktur enthält intern einen `chi.Router` und ist somit derart aufgebaut, dass sie die Funktionalität von `chi.Router` unverändert nutzt. Wie aus der Methode `Get` ersichtlich ist, wird geprüft, ob eine von der oben vorgeschlagenen Helper-Funktion zurückgegebene `HttpError`-Struktur vorliegt; anschließend erfolgt die entsprechende Rückgabe, während im Falle eines `error` dieser einheitlich an die Error-Callback-Funktion übergeben wird. Dieses Callback wird über den Konstruktor entgegengenommen.

Nachfolgend findet sich ein unter Verwendung dieses Pakets verfasstes Codebeispiel:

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

Wie beurteilen Sie diesen Ansatz? Wenn lediglich `HttpError` über Helper-Funktionen erzeugt und zurückgegeben wird, sendet der übergeordnete Scope die Antwort mit dem angemessenen Fehlercode und der entsprechenden Nachricht zurück, während gleichzeitig durch Registrierung eines Callbacks eine service-spezifische Protokollierung ermöglicht wird. Bei Bedarf lässt sich dies zudem erweitern, um mithilfe einer `RequestID` oder ähnlicher Angaben ein detailliertes Logging zu realisieren.

### Übermittlung einer eindeutigen Fehlermeldung

Hierfür steht das Dokument RFC7807 zur Verfügung. RFC7807 definiert und verwendet im Wesentlichen die folgenden Elemente:

- `type`: Eine URI, die den Fehlertyp identifiziert. In der Regel handelt es sich dabei um ein Dokument, das den Fehler beschreibt.
- `title`: Eine einzeilige Beschreibung der Art des Fehlers.
- `status`: Entspricht dem HTTP Status Code.
- `detail`: Eine detaillierte, für Menschen lesbare Erläuterung des betreffenden Fehlers.
- `instance`: Die URI, unter der der Fehler aufgetreten ist. Tritt ein Fehler beispielsweise bei `GET /user/info` auf, so lautet dieser Wert `/user/info`.
- `extensions`: Ein in Form eines JSON Object strukturiertes Zusatzelement zur näheren Erläuterung des Fehlers.
  - Bei einem `BadRequest` kann hierin beispielsweise die Benutzereingabe enthalten sein.
  - Bei einem `TooManyRequest` kann hingegen der Zeitpunkt der letzten Anfrage aufgeführt werden.

Um dies komfortabel zu nutzen, wird im Paket `httperror` am selben Speicherort wie `HttpError` eine neue Datei angelegt und eine Struktur `RFC7807Error` definiert, deren Erstellung über das Method-Chaining-Pattern erfolgt.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Standardtyp gemäß RFC7807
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

Der Wert `"about:blank"` für `Type` stellt den Standardwert dar. Er bezeichnet eine nicht existierende Seite. Nachfolgend ein Beispiel für die Erzeugung eines Fehlers bei einer fehlerhaften Anfrage:

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Mittels einfachem Method Chaining lässt sich eine strukturierte Fehlermeldung für den Benutzer erstellen. Darüber hinaus kann zur Nutzung des zuvor implementierten zentralisierten Routers folgende Methode unterstützt werden:

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Falls das Marshaling fehlschlägt, wird lediglich das Detail verwendet
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Wendet man dies unmittelbar zur Anpassung des obigen Beispiels an, ergibt sich folgendes Bild:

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

## Fazit

Durch den Einsatz eines derart zentralisierten Routers zur Fehlerbehandlung lässt sich der Aufwand für die fortlaufende Überprüfung von Fehlercodes und die Formulierung geeigneter Fehlermeldungen reduzieren. Darüber hinaus unterstützt die Bereitstellung strukturierter Fehlermeldungen unter Verwendung von RFC7807 den Client dabei, Fehler zu verstehen und zu verarbeiten. Mittels dieser Vorgehensweise kann die Fehlerbehandlung in Go-basierten HTTP-APIs einfacher und konsistenter gestaltet werden.

Der Code zu diesem Beitrag ist im Repository [gosuda/httpwrap](https://github.com/gosuda/httpwrap) einsehbar.