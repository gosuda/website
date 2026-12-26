---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Handling HTTP Errors Even More Conveniently + RFC7807
description: Do you find error handling in Go APIs tedious? Handle it more simply and clearly with RFC7807.
language: en
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Overview

When creating an HTTP API in the Go language, the most tedious aspect is error handling. A representative example of such code is as follows.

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

If there are only a few APIs, writing code in this manner will not pose any particular inconvenience. However, as the number of APIs increases and the internal logic grows more complex, three issues become troublesome.

1. Returning appropriate error codes
2. Writing a large number of result logs
3. Transmitting clear error messages

## Main Discussion

### Returning Appropriate Error Codes

Of course, the first item, returning appropriate error codes, is a personal grievance of mine. Experienced developers will consistently identify and insert the appropriate codes each time; however, less experienced developers, myself included, may encounter difficulties in systematically employing suitable error codes as logic becomes more complex and repetitive. There are several approaches to this, the most representative of which is designing the API logic flow in advance and then writing code to return the appropriate errors. ~~Please do that.~~

However, this does not appear to be the optimal method for human developers assisted by an IDE (or Language Server). Furthermore, insofar as REST APIs themselves make maximal use of the semantics embedded in error codes, an alternative approach may be proposed. One creates a new implementation of the `error` interface, named `HttpError`, which stores `StatusCode` and `Message`. Then, one provides helper functions such as the following.

```go
err := httperror.BadRequest("wrong format")
```

The `BadRequest` helper function returns an `HttpError` with `StatusCode` set to 400 and `Message` set to the value passed as an argument. In addition to this, one can naturally inspect and add helper functions such as `NotImplement`, `ServiceUnavailable`, `Unauthorized`, and `PaymentRequired` via auto-completion. This is faster than consulting a prepared design specification each time, and it is more reliable than manually entering numeric error codes on every occasion. ~~You say they are all in the `http.StatusCode` constants? Shh.~~

### Writing a Large Number of Result Logs

When an error occurs, one naturally records a log. When logging whether an API was invoked and whether the request succeeded or failed, writing log statements from the outset at every anticipated termination point increases the volume of code that must be written. By wrapping the handler itself once, this can be managed centrally.

The following is an example of wrapping the `chi` router.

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

The router struct encapsulates `chi.Router` internally and is configured so that the functionality of `chi.Router` can be used as is. Observing the `Get` method, it checks whether the `HttpError` struct returned by the helper function proposed above has been returned, responds appropriately, and in the case of an `error`, uniformly forwards it to the error callback function. This callback is supplied through the constructor.

The following is code written utilizing this package.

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

What do you think? Simply by constructing and returning an `HttpError` via a helper function, the enclosing scope returns a response with the appropriate error code and message, while allowing each implemented service to register a callback so that suitable logs may be recorded. If additionally required, it can be extended to enable detailed logging using attributes such as `RequestID`.

### Transmitting Clear Error Messages

For this purpose, there exists the RFC7807 specification. RFC7807 primarily defines and utilizes the following elements.

- `type`: A URI that identifies the error type. It is typically a document explaining the error.
- `title`: A single-line description indicating what the error is.
- `status`: Identical to the HTTP Status Code.
- `detail`: A detailed, human-readable explanation of the error.
- `instance`: The URI at which the error occurred. For example, if an error occurred at `GET /user/info`, its value would be `/user/info`.
- `extensions`: Supplementary elements structured as a JSON Object to explain the error.
  - For instance, in the case of a `BadRequest`, the user's input may be included.
  - Alternatively, in the case of `TooManyRequest`, the timestamp of the most recent request may be included.

To facilitate ease of use, create a new file in the `httperror` package, the same location as `HttpError`, define an `RFC7807Error` struct, and enable its construction via a method chaining pattern.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Default type as per RFC7807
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

The value `"about:blank"` for `Type` is the default value. It signifies a non-existent page. Below is an example of constructing an error for an invalid request.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

With simple method chaining, one can generate structured error messages for users. Furthermore, in order to utilize the centralized router written earlier above, the following method can be supported.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// If marshaling fails, fall back to just using the detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Using this directly to modify the example above yields the following.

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

By handling errors using a centralized router in this manner, one can reduce the burden of checking error codes and composing appropriate error messages every time. Moreover, by providing structured error messages utilizing RFC7807, one can assist clients in understanding and handling errors. Through these approaches, error handling for HTTP APIs written in the Go language can be rendered simpler and more consistent.

The code from this article can be viewed in the [gosuda/httpwrap](https://github.com/gosuda/httpwrap) repository.