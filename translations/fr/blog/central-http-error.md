---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Gérer les erreurs HTTP de manière encore moins fastidieuse + RFC7807
description: La gestion des erreurs dans vos API Go vous semble fastidieuse ? Traitez-les plus simplement et plus clairement grâce à la RFC7807.
language: fr
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Introduction

Lors de la création d'une HTTP API en langage Go, l'aspect le plus fastidieux réside dans la gestion des erreurs. Un exemple représentatif est le code suivant.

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

Lorsque le nombre d'API demeure restreint, cette façon d'écrire ne présente guère d'inconvénient. Toutefois, à mesure que le nombre d'API augmente et que la logique interne se complexifie, trois problèmes deviennent gênants.

1. Le renvoi d'un code d'erreur approprié
2. Le nombre élevé d'instructions de journalisation des résultats
3. La transmission de messages d'erreur clairs

## Développement

### Le renvoi d'un code d'erreur approprié

Certes, le premier point, le renvoi d'un code d'erreur approprié, relève d'une préoccupation personnelle. Un développeur expérimenté saura rechercher et insérer systématiquement le code adéquat, mais les développeurs moins aguerris, moi compris, peuvent éprouver des difficultés à utiliser de manière cohérente les codes d'erreur appropriés à mesure que la logique gagne en complexité et en répétition. Plusieurs approches existent à cet égard, la plus classique consistant à concevoir au préalable le flux logique de l'API puis à rédiger le code de manière à renvoyer les erreurs correspondantes. ~~Veuillez procéder ainsi.~~

Cependant, cette approche ne semble pas optimale pour un développeur humain assisté par un IDE (ou un Language Server). De plus, dans la mesure où la REST API exploite pleinement la sémantique portée par les codes d'erreur, une autre méthode peut être proposée. Il s'agit de créer une nouvelle implémentation de l'interface `error`, nommée `HttpError`, destinée à stocker `StatusCode` et `Message`. On fournit ensuite des helper functions telles que la suivante.

```go
err := httperror.BadRequest("wrong format")
```

La helper function `BadRequest` renvoie une instance de `HttpError` dont le champ `StatusCode` est fixé à 400 et le champ `Message` à la valeur transmise en argument. Par ailleurs, il est naturellement possible de consulter et d'ajouter, par autocomplétion, des helper functions telles que `NotImplement`, `ServiceUnavailable`, `Unauthorized` ou `PaymentRequired`. Cette démarche s'avère plus rapide que la consultation systématique d'un document de conception préparé à l'avance, et plus fiable que la saisie manuelle de codes d'erreur numériques. ~~Vous affirmez que tout se trouve déjà dans les constantes `http.StatusCode` ? Chut.~~

### Le nombre élevé d'instructions de journalisation des résultats

Lorsqu'une erreur survient, il convient naturellement de la journaliser. Or, lorsque l'on souhaite enregistrer l'appel d'une API ainsi que le succès ou l'échec d'une requête, insérer des instructions de journalisation à chaque point de sortie prévu dès le départ accroît considérablement le volume de code à rédiger. En enveloppant le handler lui-même, il devient possible d'assurer une gestion centralisée.

Voici un exemple d'enveloppement du routeur `chi`.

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

La structure `Router` encapsule un `chi.Router` en interne, de sorte à conserver intactes les fonctionnalités de `chi.Router`. Dans la méthode `Get`, on vérifie si la valeur retournée correspond à une structure `HttpError` produite par les helper functions proposées précédemment afin de renvoyer une réponse appropriée, puis, lorsqu'il s'agit d'une `error`, on la transmet systématiquement à la fonction callback d'erreur. Ce callback est fourni par l'intermédiaire du constructeur.

Voici un exemple de code tirant parti de ce package.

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

Qu'en pensez-vous ? En se contentant de créer et de renvoyer une `HttpError` à l'aide d'une helper function, la portée supérieure retourne la réponse munie du code d'erreur et du message appropriés, tout en permettant l'enregistrement d'un callback adapté à chaque service implémenté pour assurer la journalisation. En cas de besoin supplémentaire, ce mécanisme peut être étendu afin d'effectuer une journalisation détaillée à l'aide d'éléments tels que `RequestID`.

### La transmission de messages d'erreur clairs

À cette fin existe la spécification RFC7807. La RFC7807 définit et utilise principalement les éléments suivants.

- `type` : URI identifiant le type d'erreur. Il s'agit généralement d'un document décrivant l'erreur.
- `title` : brève description sur une ligne précisant la nature de l'erreur.
- `status` : identique au HTTP Status Code.
- `detail` : explication détaillée et lisible par l'être humain au sujet de l'erreur considérée.
- `instance` : URI sur laquelle l'erreur s'est produite. Par exemple, si une erreur survient sur `GET /user/info`, sa valeur sera `/user/info`.
- `extensions` : éléments complémentaires structurés sous forme de JSON Object destinés à expliciter l'erreur.
  - Par exemple, dans le cas d'un `BadRequest`, la saisie de l'utilisateur peut y être incluse.
  - Ou encore, dans le cas d'un `TooManyRequest`, l'horodatage de la requête la plus récente peut y figurer.

Pour faciliter son utilisation, on crée un nouveau fichier dans le package `httperror` (au même emplacement que `HttpError`), on définit la structure `RFC7807Error`, et l'on permet sa construction selon le patron de chaînage de méthodes.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Type par défaut conformément à la RFC7807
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

La valeur `"about:blank"` de `Type` constitue la valeur par défaut et désigne une page inexistante. Voici un exemple de création d'erreur relative à une requête incorrecte.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Un simple chaînage de méthodes permet ainsi de générer un message d'erreur structuré à l'intention de l'utilisateur. En outre, afin d'exploiter le routeur centralisé élaboré ci-dessus, la méthode suivante peut être proposée.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Si le marshaling échoue, recourir uniquement au champ detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

En appliquant directement cette méthode pour adapter l'exemple précédent, on obtient le code suivant.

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

## Conclusion

Le traitement des erreurs au moyen d'un tel routeur centralisé permet d'alléger la charge consistant à vérifier systématiquement les codes d'erreur et à rédiger des messages d'erreur adaptés. De plus, la fourniture de messages d'erreur structurés grâce à la RFC7807 aide les clients à comprendre et à traiter les erreurs. Ces approches rendent ainsi la gestion des erreurs des HTTP API écrites en langage Go à la fois plus simple et plus cohérente.

Le code présenté dans cet article est disponible dans le repository [gosuda/httpwrap](https://github.com/gosuda/httpwrap).
