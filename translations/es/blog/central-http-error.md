---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Manejo de errores HTTP de forma aún menos tediosa + RFC7807
description: ¿Le resulta tedioso el manejo de errores en APIs de Go? Gestiónelo de manera más sencilla y clara con RFC7807.
language: es
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Introducción

Al crear una HTTP API en el lenguaje Go, el aspecto más tedioso es el manejo de errores. Un ejemplo representativo de ello es el siguiente código.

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

Si el número de APIs es reducido, escribir el código de esta manera no debería presentar mayores inconvenientes. Sin embargo, a medida que aumenta la cantidad de APIs y la lógica interna se vuelve más compleja, tres aspectos comienzan a resultar problemáticos.

1. Devolución del código de error apropiado
2. Elevado número de registros (logs) de resultados que deben escribirse
3. Transmisión de mensajes de error claros

## Desarrollo

### Devolución del código de error apropiado

Por supuesto, el primer punto, la devolución del código de error apropiado, constituye una inquietud personal. Un desarrollador experimentado identificará e insertará correctamente el código adecuado en cada ocasión; no obstante, tanto yo como otros desarrolladores con menor experiencia podemos enfrentar dificultades para emplear códigos de error adecuados de manera consistente a medida que la lógica se vuelve más compleja y el número de casos aumenta. Existen diversos enfoques para abordar este problema, siendo el más representativo diseñar previamente el flujo lógico de la API y redactar el código de modo que devuelva el error apropiado. ~~Hágalo así~~

Sin embargo, este enfoque no parece ser el óptimo para un desarrollador humano que cuenta con la asistencia de un IDE (o de un Language Server). Asimismo, dado que una REST API aprovecha al máximo el significado contenido en los códigos de error, es posible proponer una alternativa. Se puede crear una nueva implementación de la interfaz de error (`error`) denominada `HttpError`, encargada de almacenar `StatusCode` y `Message`. A continuación, se proporcionan funciones auxiliares (helper functions) como la siguiente.

```go
err := httperror.BadRequest("wrong format")
```

La función auxiliar `BadRequest` devolverá un `HttpError` con `StatusCode` establecido en 400 y `Message` configurado con el valor recibido como argumento. Además, naturalmente será posible consultar y añadir funciones auxiliares como `NotImplement`, `ServiceUnavailable`, `Unauthorized`, `PaymentRequired`, entre otras, mediante el autocompletado. Este método resulta más rápido que consultar un documento de diseño previamente preparado en cada ocasión y más fiable que introducir manualmente códigos numéricos de error. ~~¿Que ya están todos en las constantes `http.StatusCode`? Silencio~~

### Elevado número de registros (logs) de resultados que deben escribirse

Cuando ocurre un error, es natural registrar un log. Al dejar constancia de si una solicitud a la API fue exitosa o fallida, insertar registros en todos los puntos de finalización previstos desde el inicio incrementa considerablemente la cantidad de código que debe escribirse. Envolviendo el propio handler, es posible gestionar esta tarea de forma centralizada.

A continuación, se presenta un ejemplo que envuelve el router `chi`.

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

La estructura del router contiene internamente un `chi.Router`, de modo que está diseñada para utilizar directamente las funcionalidades de `chi.Router`. Al observar el método `Get`, se comprueba si se ha devuelto la estructura `HttpError` generada por las funciones auxiliares propuestas anteriormente para responder de forma adecuada, y en el caso de tratarse de un `error`, se transfiere de manera uniforme a la función de callback de errores. Este callback se recibe a través del constructor.

A continuación, se muestra el código elaborado mediante el uso de este paquete.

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

¿Qué le parece? Con tan solo crear y devolver `HttpError` mediante funciones auxiliares, el ámbito superior (scope) puede responder con el código de error y el mensaje adecuados, mientras se registra un callback para dejar logs apropiados en cada servicio implementado. Además, si resulta necesario, es posible extenderlo utilizando `RequestID` u otros identificadores para lograr un logging más detallado.

### Transmisión de mensajes de error claros

Para este propósito existe la especificación RFC7807. RFC7807 define y utiliza principalmente los siguientes elementos:

- `type`: URI que identifica el tipo de error. Generalmente corresponde a un documento que describe dicho error.
- `title`: Descripción en una sola línea que indica de qué error se trata.
- `status`: Es equivalente al HTTP Status Code.
- `detail`: Explicación detallada y legible por humanos acerca del error en cuestión.
- `instance`: URI en el que se produjo el error. Por ejemplo, si el error ocurrió en `GET /user/info`, su valor será `/user/info`.
- `extensions`: Elementos secundarios estructurados como un JSON Object para describir el error.
  - Por ejemplo, en el caso de `BadRequest`, puede incluir la entrada proporcionada por el usuario.
  - O bien, en el caso de `TooManyRequest`, puede incluir la marca temporal de la solicitud más reciente.

Para facilitar su uso, se crea un nuevo archivo en el mismo paquete `httperror` donde reside `HttpError`, se define la estructura `RFC7807Error` y se permite su construcción mediante el patrón de method chaining.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Tipo predeterminado según RFC7807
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

El valor `"about:blank"` en `Type` es el valor predeterminado e indica una página inexistente. A continuación, se presenta un ejemplo de creación de un error para una solicitud incorrecta.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Mediante un sencillo method chaining es posible generar mensajes de error estructurados para el usuario. Asimismo, para utilizar el router centralizado definido previamente, se puede incorporar el siguiente método.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Si el marshaling falla, se recurre a utilizar únicamente el detalle
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Si se utiliza tal cual para modificar el ejemplo anterior, el resultado es el siguiente.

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

## Conclusión

Al gestionar los errores mediante un router centralizado de esta manera, se reduce la carga de verificar el código de error y redactar un mensaje apropiado en cada ocasión. Además, al proporcionar mensajes de error estructurados mediante RFC7807, se facilita que el cliente comprenda y gestione dichos errores. A través de estos métodos, el manejo de errores en las HTTP APIs escritas en el lenguaje Go puede volverse más sencillo y coherente.

El código correspondiente a este artículo puede consultarse en el repositorio [gosuda/httpwrap](https://github.com/gosuda/httpwrap).