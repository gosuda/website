---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: Более удобная обработка HTTP-ошибок + RFC7807
description: Вас утомляет обработка ошибок в Go API? Попробуйте обрабатывать их проще и яснее с помощью RFC7807.
language: ru
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## Обзор

При создании HTTP API на языке Go наиболее обременительным аспектом является обработка ошибок. Типичным примером служит следующий код.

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

Если количество API невелико, подобный стиль написания не вызывает существенных неудобств. Однако по мере роста числа API и усложнения внутренней логики возникают три затруднения.

1. Возврат надлежащего кода ошибки
2. Большое количество записей логирования результатов
3. Передача понятного сообщения об ошибке

## Основная часть

### Возврат надлежащего кода ошибки

Разумеется, первый пункт, возврат надлежащего кода ошибки, является прежде всего моим личным замечанием. Опытный разработчик каждый раз подберет и подставит подходящий код, однако менее опытные разработчики, включая меня, по мере усложнения логики и увеличения числа сценариев могут испытывать трудности с последовательным использованием корректных кодов ошибок. Для решения этой задачи существуют различные подходы; наиболее распространенным является предварительное проектирование потока логики API с последующим написанием кода, возвращающего соответствующие ошибки. ~~Поступайте именно так~~

Тем не менее данный подход не представляется оптимальным для разработчика, пользующегося помощью IDE (или Language Server). Более того, поскольку сам REST API стремится максимально задействовать семантику кодов ошибок, можно предложить альтернативный способ. Создадим новую реализацию интерфейса `error` под названием `HttpError`, хранящую поля `StatusCode` и `Message`. Затем предоставим следующие вспомогательные функции.

```go
err := httperror.BadRequest("wrong format")
```

Вспомогательная функция `BadRequest` возвращает экземпляр `HttpError`, в котором для `StatusCode` установлено значение 400, а для `Message` задан переданный аргумент. Помимо этого, с помощью автодополнения можно аналогичным образом просматривать и добавлять такие вспомогательные функции, как `NotImplement`, `ServiceUnavailable`, `Unauthorized`, `PaymentRequired` и другие. Такой подход оказывается быстрее постоянной сверки с заранее подготовленной спецификацией и надежнее ручного ввода числовых кодов ошибок. ~~Все это уже есть в константах `http.StatusCode`? Тише~~

### Большое количество записей логирования результатов

При возникновении ошибки, естественно, выполняется запись в журнал. Если регистрировать вызов API, а также факт успешного или неуспешного завершения запроса в каждой предполагаемой точке выхода, объем написанного кода существенно возрастает. Обернув сам обработчик, можно централизованно управлять этим процессом.

Ниже приведен пример обертки для маршрутизатора `chi`.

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

Структура маршрутизатора инкапсулирует `chi.Router`, что позволяет использовать функциональность `chi.Router` без изменений. В методе `Get` выполняется проверка того, была ли возвращена структура `HttpError`, создаваемая предложенными выше вспомогательными функциями, после чего формируется соответствующий ответ; при наличии `error` ошибка единообразно передается в функцию обратного вызова. Данная функция обратного вызова передается через конструктор.

Ниже представлен пример кода, написанного с использованием данного пакета.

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

Каково ваше впечатление? Достаточно сформировать и вернуть `HttpError` посредством вспомогательной функции, чтобы на вышестоящем уровне вернуть ответ с надлежащим кодом и сообщением об ошибке, а также зарегистрировать функцию обратного вызова для ведения соответствующего логирования в каждом реализуемом сервисе. При необходимости данное решение можно расширить, например, за счет использования `RequestID` для более детального логирования.

### Передача понятного сообщения об ошибке

Для этой цели существует спецификация RFC7807. RFC7807 преимущественно определяет и использует следующие элементы.

- `type`: URI, идентифицирующий тип ошибки. Как правило, представляет собой документ, описывающий данную ошибку.
- `title`: краткое однострочное описание сути ошибки.
- `status`: соответствует HTTP Status Code.
- `detail`: подробное, понятное человеку описание конкретной ошибки.
- `instance`: URI, по которому произошла ошибка. Например, если ошибка возникла при запросе `GET /user/info`, значением будет `/user/info`.
- `extensions`: вспомогательные элементы в формате JSON Object, предназначенные для дополнительного описания ошибки.
  - Например, в случае `BadRequest` сюда могут включаться входные данные пользователя.
  - В случае `TooManyRequest` здесь может содержаться время последнего запроса.

Для удобства использования создадим новый файл в пакете `httperror` (там же, где находится `HttpError`), объявим структуру `RFC7807Error` и обеспечим возможность ее конструирования с применением паттерна цепочки вызовов методов.

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // Тип по умолчанию согласно RFC7807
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

Значение `"about:blank"` для поля `Type` является значением по умолчанию. Оно обозначает отсутствующую страницу. Ниже приведен пример создания ошибки для некорректного запроса.

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

Посредством простой цепочки вызовов методов можно сформировать структурированное сообщение об ошибке для пользователя. Кроме того, для использования рассмотренного выше централизованного маршрутизатора можно предусмотреть следующий метод.

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// В случае ошибки маршалинга используется только значение detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

Если применить это решение к предыдущему примеру без изменений, получится следующий код.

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

## Заключение

Использование подобного централизованного маршрутизатора для обработки ошибок позволяет снизить нагрузку, связанную с необходимостью каждый раз проверять коды ошибок и составлять соответствующие сообщения. Кроме того, предоставление структурированных сообщений об ошибках с применением RFC7807 помогает клиентам корректно интерпретировать и обрабатывать ошибки. Описанные методы позволяют сделать обработку ошибок в HTTP API, написанных на языке Go, более удобной и единообразной.

Исходный код, представленный в данной статье, доступен в репозитории [gosuda/httpwrap](https://github.com/gosuda/httpwrap).