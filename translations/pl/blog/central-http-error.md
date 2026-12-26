---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Bardziej wygodna obsługa błędów HTTP + RFC7807
description: Czy obsługa błędów w API w języku Go sprawia trudności? Zapoznaj się z prostszym i bardziej przejrzystym podejściem z wykorzystaniem RFC7807.
language: pl
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Wprowadzenie

Podczas tworzenia HTTP API w języku Go najbardziej uciążliwym zagadnieniem jest obsługa błędów. Reprezentatywnym przykładem jest następujący kod.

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

Jeżeli liczba punktów końcowych API jest niewielka, taki sposób implementacji nie powinien sprawiać istotnych niedogodności. Jednakże wraz ze wzrostem liczby API oraz złożoności logiki wewnętrznej problematyczne stają się trzy kwestie.

1. Zwracanie odpowiednich kodów błędów
2. Nadmierna liczba zapisywanych logów wyników
3. Przekazywanie jednoznacznych komunikatów o błędach

## Rozwinięcie

### Zwracanie odpowiednich kodów błędów

Oczywiście punkt pierwszy, czyli zwracanie odpowiednich kodów błędów, stanowi moją osobistą uwagę. Doświadczony programista z pewnością odnajdzie i zastosuje właściwy kod za każdym razem, jednak zarówno ja, jak i mniej doświadczeni programiści możemy napotykać trudności w konsekwentnym stosowaniu odpowiednich kodów błędów wraz ze wzrostem złożoności logiki i liczby przypadków. Istnieje wiele metod rozwiązania tego problemu, a najbardziej reprezentatywną jest wcześniejsze zaprojektowanie przepływu logiki API, a następnie implementacja kodu zwracającego właściwe błędy. ~~Proszę tak postępować~~

Nie wydaje się to jednak rozwiązaniem optymalnym dla programisty korzystającego ze wsparcia IDE (lub Language Server). Ponadto, ponieważ sam REST API w maksymalnym stopniu wykorzystuje znaczenie zawarte w kodach błędów, można zaproponować odmienne podejście. Tworzymy nową implementację interfejsu błędu (`error`) o nazwie `HttpError`, która przechowuje pola `StatusCode` oraz `Message`. Następnie udostępniamy następującą funkcję pomocniczą (helper function).

```go
err := httperror.BadRequest("wrong format")
```

Funkcja pomocnicza `BadRequest` zwraca strukturę `HttpError` z polem `StatusCode` ustawionym na 400 oraz polem `Message` ustawionym na wartość przekazanego argumentu. Oprócz tego w sposób naturalny można wyszukiwać i dodawać za pomocą funkcji autouzupełniania inne funkcje pomocnicze, takie jak `NotImplement`, `ServiceUnavailable`, `Unauthorized`, `PaymentRequired` i podobne. Jest to rozwiązanie szybsze niż każdorazowe sprawdzanie przygotowanej dokumentacji projektowej oraz bardziej niezawodne niż ręczne wpisywanie numerycznych kodów błędów. ~~Twierdzisz, że wszystko znajduje się już w stałych `http.StatusCode`? Cicho sza~~

### Nadmierna liczba zapisywanych logów wyników

W przypadku wystąpienia błędu naturalną praktyką jest zapisywanie logu. Jeśli podczas wywołania API rejestruje się w logach, czy żądanie zakończyło się sukcesem, czy niepowodzeniem, dodawanie zapisów logowania we wszystkich przewidywanych punktach zakończenia od samego początku znacznie zwiększa objętość kodu. Problem ten można rozwiązać poprzez jednorazowe opakowanie (wrapping) samego handlera i scentralizowane zarządzanie logowaniem.

Poniżej przedstawiono przykład opakowania routera `chi`.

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

Struktura routera przechowuje wewnątrz instancję `chi.Router`, dzięki czemu została skonstruowana tak, aby bezpośrednio wykorzystywać funkcjonalność `chi.Router`. W metodzie `Get` sprawdzane jest, czy zwrócona została struktura `HttpError` pochodząca z zaproponowanych powyżej funkcji pomocniczych; następnie jest ona odpowiednio zwracana, a w przypadku typu `error` jest jednolicie przekazywana do funkcji zwrotnej (callback) obsługującej błędy. Ten callback jest przekazywany za pośrednictwem konstruktora.

Poniżej znajduje się kod napisany z wykorzystaniem tego pakietu.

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

Jak prezentuje się to rozwiązanie? Wystarczy utworzyć i zwracać obiekt `HttpError` za pomocą funkcji pomocniczej, aby wyższy zakres (scope) mógł zwracać odpowiedź z właściwym kodem błędu i komunikatem, umożliwiając jednocześnie rejestrację funkcji callback w celu zapisywania odpowiednich logów w każdej implementowanej usłudze. W razie potrzeby rozwiązanie to można dodatkowo rozszerzyć, na przykład wykorzystując `RequestID`, aby zapewnić szczegółowe logowanie.

### Przekazywanie jednoznacznych komunikatów o błędach

Dokumentem standardyzującym to zagadnienie jest RFC7807. RFC7807 definiuje i wykorzystuje głównie następujące elementy.

- `type`: URI identyfikujący typ błędu. Zazwyczaj jest to dokument opisujący dany błąd.
- `title`: Jednowierszowy opis określający rodzaj błędu.
- `status`: Wartość tożsama z HTTP Status Code.
- `detail`: Szczegółowy opis danego błędu w formie czytelnej dla człowieka.
- `instance`: URI, pod którym wystąpił błąd. Na przykład, jeżeli błąd wystąpił w `GET /user/info`, jego wartością będzie `/user/info`.
- `extensions`: Dodatkowe elementy służące do opisania błędu, zorganizowane w postaci JSON Object.
  - Na przykład w przypadku `BadRequest` mogą zostać dołączone dane wejściowe użytkownika.
  - Alternatywnie, w przypadku `TooManyRequest` może zostać dołączony znacznik czasu ostatniego żądania.

Aby ułatwić korzystanie z tego standardu, tworzymy nowy plik w pakiecie `httperror` (w tym samym miejscu co `HttpError`), definiujemy strukturę `RFC7807Error` i umożliwiamy jej konstruowanie z zastosowaniem wzorca method chaining.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Domyślny typ zgodnie z RFC7807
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

Wartość `"about:blank"` w polu `Type` jest wartością domyślną. Oznacza ona nieistniejącą stronę. Poniżej przedstawiono przykład tworzenia błędu dla nieprawidłowego żądania.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Za pomocą prostego method chaining można utworzyć ustrukturyzowany komunikat o błędzie dla użytkownika. Ponadto, aby wykorzystać wcześniej utworzony scentralizowany router, można udostępnić następującą metodę.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Jeśli marshaling się nie powiedzie, użyj wyłącznie pola detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Bezpośrednie zastosowanie tego rozwiązania do modyfikacji powyższego przykładu daje następujący efekt.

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

## Podsumowanie

Wykorzystanie w ten sposób scentralizowanego routera do obsługi błędów pozwala ograniczyć obciążenie związane z każdorazowym sprawdzaniem kodów błędów i formułowaniem odpowiednich komunikatów. Ponadto dostarczanie ustrukturyzowanych komunikatów o błędach z wykorzystaniem RFC7807 ułatwia klientom ich zrozumienie i obsługę. Dzięki tym metodom obsługa błędów w HTTP API napisanym w języku Go staje się prostsza i bardziej spójna.

Kod przedstawiony w niniejszym artykule można przejrzeć w repozytorium [gosuda/httpwrap](https://github.com/gosuda/httpwrap).
