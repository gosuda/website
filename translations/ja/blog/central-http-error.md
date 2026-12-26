---
id: 982178b2b9c8c091685bdc7fbf942c43
author: snowmerak
title: HTTPエラーをより煩雑さなく処理する + RFC7807
description: Go APIのエラー処理に煩わしさを感じていませんか。RFC7807を用いて、より簡潔かつ明確に処理してみましょう。
language: ja
date: 2025-05-19T20:56:37.945722346Z
path: /blog/posts/handling-http-errors-more-conveniently-+-rfc7807-z862df968
category: api
---

## 概要

Go言語においてhttp apiを構築する際、最も煩雑な作業はエラー処理です。代表的なものとして、以下のようなコードが挙げられます。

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

APIの数が少なければ、このように記述しても特に不便は生じないでしょう。しかしながら、APIの数が増加し内部ロジックが複雑化するにつれて、次の三つの点が課題として顕在化します。

1. 適切なエラーコードの返却
2. 多数の結果ログの記述量
3. 明確なエラーメッセージの送信

## 本論

### 適切なエラーコードの返却

もちろん1点目の適切なエラーコードの返却は、私個人の不満事項に過ぎません。熟練した開発者であれば適切なコードをその都度的確に選択して設定するでしょうが、私自身を含め未熟な開発者は、ロジックが複雑化し実装回数が増えるほど、適切なエラーコードを一貫して用いることに困難を感じることがあります。これに対しては複数のアプローチが考えられますが、最も代表的なものは、あらかじめAPIロジックのフローを設計したうえで適切なエラーを返すようにコードを記述する方法です。~~そのようにしてください~~

しかしながら、この方法はIDE(あるいはLanguage Server)の支援を受ける人間の開発者にとって最適な手法とは言えません。また、REST API自体がエラーコードに含まれる意味を最大限に活用するものである以上、別の方式を提案することができます。`HttpError`というエラー(`error`)インタフェースの実装体を新たに定義し、`StatusCode`と`Message`を保持させます。そして、次のようなヘルパー関数を提供します。

```go
err := httperror.BadRequest("wrong format")
```

`BadRequest`ヘルパー関数は、`StatusCode`に400、`Message`に引数として受け取った値を設定した`HttpError`を返します。このほかにも、当然ながら`NotImplement`、`ServiceUnavailable`、`Unauthorized`、`PaymentRequired`などのヘルパー関数を自動補完機能によって参照および追加することが可能です。これは準備された設計書を毎回確認するよりも迅速であり、数値でエラーコードを都度入力するよりも安定的です。~~`http.StatusCode`定数にすべて定義されているというご指摘ですか。お静かに~~

### 多数の結果ログの記述量

エラーが発生した際には、当然ながらログを記録することになります。APIが呼び出され、リクエストが成功したか失敗したかについてのログを記録する際、最初からすべての想定終了地点にログ出力を記述すると、記述すべきコード量が膨大になります。これはハンドラ自体を一度ラップすることで、中央で一元管理できるようになります。

以下は`chi`ルーターをラップする例です。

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

このRouter構造体は内部に`chi.Router`を保持しており、`chi.Router`の機能をそのまま利用できるよう構成されています。`Get`メソッドを参照すると、先ほど提案したヘルパー関数が返す`HttpError`構造体が返却されたかを確認したうえで適切にレスポンスを返し、通常の`error`である場合には一括してエラーコールバック関数へ渡します。このコールバックはコンストラクタを通じて受け取ります。

以下は、このパッケージを活用して記述したコードです。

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

いかがでしょうか。単純に`HttpError`をヘルパー関数で生成して返すだけで、上位スコープにおいて適切なエラーコードとメッセージによるレスポンスを返しつつ、実装される各サービスに応じて適切なログを記録するためのコールバックを登録して処理できます。さらに必要に応じて拡張すれば、`RequestID`などを活用した詳細なロギングも可能となります。

### 明確なエラーメッセージの送信

この目的のための仕様文書としてRFC7807が存在します。RFC7807では主に次のような要素を定義して使用します。

- `type`: エラー種別を識別するURIです。主としてエラーを説明する文書を指します。
- `title`: どのようなエラーであるかについての一行の説明です。
- `status`: HTTP Status Codeと同一です。
- `detail`: 当該エラーについて人間が読解可能な詳細な説明です。
- `instance`: エラーが発生したURIです。たとえば`GET /user/info`でエラーが発生した場合、`/user/info`がその値となります。
- `extensions`: JSON Object形式で構成される、エラーを説明するための副次的な要素です。
  - たとえば、`BadRequest`の場合にはユーザーの入力値が含まれることがあります。
  - あるいは、`TooManyRequest`の場合には直近のリクエスト時点を含めることもできます。

これを容易に利用するため、`HttpError`と同じ配置である`httperror`パッケージ内に新しいファイルを作成し、`RFC7807Error`構造体を定義したうえで、メソッドチェーンパターンによって生成できるようにします。

```go
func NewRFC7807Error(status int, title, detail string) *RFC7807Error {
	return &RFC7807Error{
		Type:   "about:blank", // RFC7807に準拠したデフォルトのtype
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

`Type`の`"about:blank"`はデフォルト値であり、存在しないページを意味します。以下は不正なリクエストに対するエラー生成の例です。

```go
problem := httperror.BadRequestProblem("invalid user id format", "Bad User Input")

problem = problem.WithType("https://example.com/errors/validation")
         .WithInstance("/api/users/abc")
         .WithExtension("invalid_field", "user_id")
         .WithExtension("expected_format", "numeric")
```

簡潔なメソッドチェーンによって、ユーザーに向けた構造化エラーメッセージを生成できます。また、前述の中央化されたルーターと連携するため、次のメソッドを提供することができます。

```go
func (p *RFC7807Error) ToHttpError() *HttpError {
	jsonBytes, err := json.Marshal(p)
	if err != nil {
		// マーシャリングに失敗した場合は、detailのみを使用するようにフォールバックします
		return New(p.Status, p.Detail)
	}
	return New(p.Status, string(jsonBytes))
}
```

これをそのまま用いて上記の例を修正すると、次のようになります。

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

## 結論

このように中央化されたルーターを用いてエラーを処理することで、その都度エラーコードを確認し、適切なエラーメッセージを記述する負担を軽減できます。さらに、RFC7807を活用して構造化されたエラーメッセージを提供することにより、クライアントがエラーを理解し処理する際の助けとなります。これらの手法を通じて、Go言語で構築されたHTTP APIのエラー処理をより簡潔かつ一貫性のあるものにすることができます。

本記事のコードは[gosuda/httpwrap](https://github.com/gosuda/httpwrap)リポジトリで確認できます。
