---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Tratamento menos laborioso de erros HTTP + RFC7807
description: Considera o tratamento de erros em APIs Go trabalhoso? Trate-os de forma mais simples e clara com o RFC7807.
language: pt
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Introdução

Ao criar uma HTTP API na linguagem Go, o aspeto mais trabalhoso é o tratamento de erros. Um exemplo representativo é o seguinte código.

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

Se não existirem muitas APIs, escrever dessa maneira não trará grandes inconvenientes. Contudo, à medida que o número de APIs aumenta e a lógica interna se torna mais complexa, três questões passam a incomodar.

1. Retorno de códigos de erro adequados
2. Grande quantidade de logs de resultado
3. Envio de mensagens de erro claras

## Desenvolvimento

### Retorno de códigos de erro adequados

Naturalmente, o ponto 1, o retorno de códigos de erro adequados, constitui uma insatisfação pessoal. Um desenvolvedor experiente encontrará e inserirá o código apropriado em todas as ocasiões; todavia, tanto eu como desenvolvedores menos experientes podemos enfrentar dificuldades em utilizar códigos de erro adequados de forma consistente à medida que a lógica se torna mais complexa e repetitiva. Existem diversas abordagens para lidar com isso, sendo a mais representativa projetar previamente o fluxo lógico da API e escrever o código de modo a retornar os erros apropriados. ~~Proceda dessa forma~~

No entanto, isso não parece ser o método ótimo para um desenvolvedor humano assistido por um IDE (ou Language Server). Além disso, na medida em que a própria REST API aproveita ao máximo o significado contido nos códigos de erro, é possível propor uma abordagem alternativa. Cria-se uma nova implementação da interface de erro (`error`), denominada `HttpError`, que armazena `StatusCode` e `Message`. Em seguida, disponibiliza-se a seguinte função auxiliar.

```go
err := httperror.BadRequest("wrong format")
```

A função auxiliar `BadRequest` retornará um `HttpError` com `StatusCode` definido como 400 e `Message` definido com o valor recebido como argumento. Além disso, naturalmente será possível consultar e adicionar funções auxiliares como `NotImplement`, `ServiceUnavailable`, `Unauthorized` e `PaymentRequired` através do preenchimento automático. Isso é mais rápido do que consultar constantemente um documento de projeto previamente elaborado e mais seguro do que inserir códigos de erro numéricos manualmente a cada vez. ~~Diz que já está tudo nas constantes `http.StatusCode`? Silêncio~~

### Grande quantidade de logs de resultado

Quando ocorre um erro, naturalmente regista-se um log. Ao registar logs sobre a chamada da API e sobre o sucesso ou falha da requisição, escrever logs em todos os pontos de término previstos desde o início aumenta consideravelmente a quantidade de código. Ao envolver o próprio handler numa camada adicional, torna-se possível gerir isso de forma centralizada.

A seguir apresenta-se um exemplo que envolve o router `chi`.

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

A estrutura do router mantém `chi.Router` internamente, sendo concebida para utilizar diretamente as funcionalidades de `chi.Router`. Observando o método `Get`, verifica-se se foi retornada a estrutura `HttpError` produzida pelas funções auxiliares propostas anteriormente, devolvendo-a adequadamente; caso se trate de um `error`, este é encaminhado uniformemente para a função de callback de erro. Esse callback é fornecido através do construtor.

A seguir encontra-se o código escrito com base neste pacote.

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

O que lhe parece? Basta criar e retornar `HttpError` por meio de funções auxiliares para que, no escopo superior, seja enviada uma resposta com o código e a mensagem de erro apropriados, ao mesmo tempo que se regista um callback para efetuar o logging adequado em cada serviço implementado. Se necessário, é ainda possível estender esta abordagem utilizando `RequestID` e outros identificadores para um logging mais detalhado.

### Envio de mensagens de erro claras

Para esse fim, existe a especificação RFC7807. O RFC7807 define e utiliza principalmente os seguintes elementos.

- `type`: URI que identifica o tipo de erro. Trata-se geralmente de um documento que descreve o erro.
- `title`: Descrição de uma linha sobre que erro ocorreu.
- `status`: Equivalente ao HTTP Status Code.
- `detail`: Descrição detalhada e legível por humanos acerca do erro em questão.
- `instance`: URI onde o erro ocorreu. Por exemplo, se o erro tiver ocorrido em `GET /user/info`, o seu valor será `/user/info`.
- `extensions`: Elementos secundários em formato JSON Object destinados a descrever o erro.
  - Por exemplo, no caso de `BadRequest`, pode incluir a entrada fornecida pelo utilizador.
  - Ou, no caso de `TooManyRequest`, pode incluir o instante da requisição mais recente.

Para facilitar a sua utilização, cria-se um novo ficheiro no pacote `httperror`, no mesmo local de `HttpError`, define-se a estrutura `RFC7807Error` e possibilita-se a sua construção através do padrão method chaining.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Tipo padrão conforme RFC7807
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

O valor `"about:blank"` em `Type` é o valor padrão. Indica uma página inexistente. Segue-se um exemplo de criação de erro para uma requisição inválida.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Através de um simples method chaining, é possível gerar uma mensagem de erro estruturada para o utilizador. Adicionalmente, para utilizar o router centralizado escrito anteriormente, pode suportar-se o seguinte método.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// Se o marshaling falhar, recorre-se ao uso exclusivo do detalhe
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Utilizando-o diretamente para modificar o exemplo anterior, obtém-se o seguinte resultado.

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

## Conclusão

Ao tratar os erros utilizando um router centralizado desta forma, é possível reduzir o esforço de verificar constantemente os códigos de erro e redigir mensagens apropriadas. Além disso, ao fornecer mensagens de erro estruturadas com recurso ao RFC7807, auxilia-se o cliente a compreender e tratar os erros. Através destes métodos, o tratamento de erros em HTTP APIs escritas na linguagem Go torna-se mais simples e consistente.

O código deste artigo pode ser consultado no repositório [gosuda/httpwrap](https://github.com/gosuda/httpwrap).
