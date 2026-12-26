---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: 以更简便的方式处理 HTTP 错误 + RFC7807
description: Go API 的错误处理是否令您感到繁琐？尝试通过 RFC7807 实现更简便且明确的处理方式。
language: zh
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## 概述

在 Go 语言中构建 HTTP API 时，最为繁琐的环节莫过于错误处理。典型代码如下所示。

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

若 API 数量有限，采用此种编写方式并不会带来明显的不便。然而，随着 API 数量的增加以及内部逻辑日益复杂，以下三个问题便会逐渐显现：

1. 返回恰当的错误代码
2. 数量庞大的结果日志编写
3. 传输明确的错误消息

## 正文

### 返回恰当的错误代码

当然，第 1 点即返回恰当的错误代码，仅属笔者的个人困扰。经验丰富的开发者或许每次均能准确查找并填入恰当的代码，但对于包括笔者在内的尚不熟练的开发者而言，随着逻辑趋于复杂及次数增多，规律性地使用合适错误代码可能会面临困难。对此存在多种解决方案，其中最具代表性的做法是预先设计 API 逻辑流程，再据此编写返回恰当错误的代码。~~请务必如此实施~~

然而，对于借助 IDE（或 Language Server）进行开发的人类开发者而言，这似乎并非最优方案。此外，鉴于 REST API 本身旨在最大限度地发挥错误代码所蕴含的语义，我们亦可提出另一种方式。创建一个名为 `HttpError` 的错误（`error`）接口新实现体，用于存储 `StatusCode` 与 `Message`。并提供如下所示的辅助函数。

```go
err := httperror.BadRequest("wrong format")
```

`BadRequest` 辅助函数将返回一个将 `StatusCode` 设为 400、将 `Message` 设为传入参数值的 `HttpError`。除此之外，开发者理所当然地亦可通过自动补全功能查阅并添加 `NotImplement`、`ServiceUnavailable`、`Unauthorized`、`PaymentRequired` 等辅助函数。此种方式较之每次查阅预先准备的设计文档更为高效，且较之每次以数字形式手动输入错误代码更为可靠。~~您说 `http.StatusCode` 常量中全都已经定义好了？嘘~~

### 数量庞大的结果日志编写

发生错误时，理应记录日志。在记录 API 被调用以及请求成功或失败的日志时，若从起始处至所有预期终止节点均逐一编写日志代码，将会显著增加代码编写量。通过对处理程序（handler）本身进行一层封装，即可实现集中式管理。

以下为封装 `chi` 路由器的示例。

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

该路由器结构体内部持有 `chi.Router`，其架构设计得以直接复用 `chi.Router` 的全部功能。观察 `Get` 方法可知，其会检查返回值是否为上述辅助函数所返回的 `HttpError` 结构体并据此作出恰当响应；若为 `error`，则会统一传递至错误回调函数中。该回调函数通过构造函数传入。

以下为利用该包编写的代码。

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

感觉如何？仅需将 `HttpError` 封装为辅助函数并返回，即可在上层作用域中以恰当的错误代码与消息返回响应，同时通过注册回调函数，使各实现服务能够记录相应的日志。若有进一步需求，亦可对其进行扩展，借助 `RequestID` 等信息实现更为详尽的日志记录。

### 传输明确的错误消息

针对此需求，业界已有 RFC7807 规范文档。RFC7807 主要定义并使用以下要素：

- `type`: 标识错误类型的 URI。通常为解释该错误的说明文档。
- `title`: 对该错误类型的一句话简要说明。
- `status`: 与 HTTP Status Code 相同。
- `detail`: 关于该错误的可供人类阅读的详细说明。
- `instance`: 发生错误的 URI。例如，若在 `GET /user/info` 中发生错误，则其值为 `/user/info`。
- `extensions`: 由 JSON Object 形式构成的用于解释错误的附加要素。
  - 例如，在 `BadRequest` 的情形下，其中可能包含用户的输入内容。
  - 或者在 `TooManyRequest` 的情形下，其中亦可能包含最近一次请求的时间点。

为便于使用，我们在与 `HttpError` 相同的 `httperror` 包中新建文件，定义 `RFC7807Error` 结构体，并支持以方法链式调用（method chaining）模式进行构建。

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // RFC7807 规定的默认类型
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

`Type` 的 `"about:blank"` 为默认值，表示不存在的页面。以下为针对错误请求创建错误的示例。

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

借助简洁的方法链式调用，即可为调用方生成结构化的错误消息。此外，为兼容前文所编写的集中式路由器，亦可提供如下方法。

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// 若序列化失败，则回退为仅使用 detail
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

直接运用该方法对上述示例进行修改后，代码如下所示。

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

## 结论

通过采用上述集中式路由器处理错误，可以减轻每次核对错误代码以及编写恰当错误消息的负担。同时，借助 RFC7807 提供结构化的错误消息，有助于客户端理解并妥善处理错误。通过上述方法，可以使采用 Go 语言编写的 HTTP API 的错误处理过程更加简便且具有一致性。

本文所涉代码可在 [gosuda/httpwrap](https://github.com/gosuda/httpwrap) 仓库中查阅。
