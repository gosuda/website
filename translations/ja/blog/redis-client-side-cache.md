---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Redis Client-Side Cache による応答性の向上
description: Redis Server Assisted Client Side Cache を用いた API 応答性の向上
language: ja
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Redis を知らない方はほとんどいらっしゃらないかと思います。しかし、それでもいくつかの特性を簡潔に挙げておくと、次のように整理することができます。

- **Single Thread** で演算が実行されるため、すべての演算が **Atomicity** を有しています。
- **In-Memory** にデータが保存され演算されるため、すべての演算が **高速** です。
- Redis はオプションに応じて **WAL** を保存できるため、最新の状態を迅速に **バックアップ** および **復旧** することができます。
- Set、Hash、Bit、List などの **多様な型** をサポートしており、高い **生産性** を有しています。
- **大規模なコミュニティ** を有しているため、多様な経験や課題、解決策を **共有** してもらうことができます。
- **長期間にわたり開発および運用** されており、信頼に足る **安定性** を備えています。

## 本題へ

### 想像してみましょう

もし皆様のサービスのキャッシュが、次の二つの条件に該当するとしたらどうでしょうか。

1. 頻繁に参照されるデータを最新の状態でユーザーに提供しなければならないが、更新が不規則であるためキャッシュの更新を頻繁に行う必要がある場合
2. 更新は行われないものの、同一のキャッシュデータに頻繁にアクセスして参照する必要がある場合

第一のケースとしては、ショッピングモールのリアルタイム人気ランキングが考えられます。ショッピングモールのリアルタイム人気ランキングを sorted set として保存した際、ユーザーがメインページにアクセスするたびに Redis から読み込むのは非効率です。  
第二のケースは為替レートデータに関して、およそ10分周期で為替レートデータが公示されるとしても、実際の参照は極めて頻繁に発生します。とりわけウォン・ドル、ウォン・円、ウォン・元については、極めて頻繁にキャッシュを参照することになります。  
このようなケースにおいては、API サーバーがローカルに別途キャッシュを保持し、データが変更されたときに Redis を再度参照して更新する方が効率的な動作となるでしょう。

それでは、データベース、Redis、API サーバーの構成において、どうすればこのような動作を実装できるのでしょうか。

### Redis PubSub では不可能なのでしょうか

> キャッシュを使用する際、更新の有無を受け取れるチャネルを購読しましょう。

- その場合、更新時にメッセージを送信するロジックを作成する必要があります。
- PubSub による追加動作が介在するため、性能に影響を及ぼします。

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### それでは Redis が変更を検知するとしたらどうでしょうか

> Keyspace Notification を使用して、当該キーに対するコマンド通知を受け取るのはどうでしょうか。

- 更新に用いられるキーとコマンドをあらかじめ保存し共有しなければならないという煩雑さが存在します。
- 例えば、あるキーに対しては単純な Set が更新コマンドであり、別のキーでは LPush、あるいは RPush や SAdd および SRem が更新コマンドになるなど、複雑化します。
- これは開発過程におけるコミュニケーションの齟齬や、コーディングにおけるヒューマンエラーを発生させる可能性を大幅に増大させます。

> Keyevent Notification を使用して、コマンド単位で通知を受け取るのはどうでしょうか。

- 更新に用いられるすべてのコマンドに対する購読が必要です。そこから流入するキーに対して適切なフィルタリングが必要となります。
- 例えば、Del として流入するすべてのキーの一部について、当該クライアントはローカルキャッシュを保持していない可能性が高いです。
- これは不要なリソースの浪費につながる恐れがあります。

### そこで必要となるのが Invalidation Message です

#### Invalidation Message とは何か

Invalidation Messages は、Redis 6.0 から追加された Server Assisted Client-Side Cache の一環として提供される概念です。Invalidation Message は次の流れで伝達されます。

1. ClientB が既に key を一度読み込んでいると仮定します。
2. ClientA が当該 key を新しく設定します。
3. Redis は変更を検知し、ClientB に対して Invalidation Message を発行して、ClientB にキャッシュを削除するよう通知します。
4. ClientB は当該メッセージを受け取り、適切な処置を講じます。

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### どのように使用するのか

#### 基本的な動作構造

Redis に接続されたクライアントが `CLIENT TRACKING ON REDIRECT <client-id>` を実行することにより、invalidation message を受け取るようにします。そして、メッセージを受け取るべきクライアントは `SUBSCRIBE __redis__:invalidate` を実行して invalidation message を購読します。

#### default tracking

```shell
# クライアント 1
> SET a 100
```

```shell
# クライアント 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# クライアント 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # トラッキング
```

```shell
# クライアント 1
> SET a 200
```

```shell
# クライアント 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# クライアント 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# クライアント 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# クライアント 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# クライアント 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## 実装！実装！実装！

### Redigo + Ristretto

上記のような説明だけでは、実際のコード上で使用する際にどのように記述すべきかが曖昧です。したがって、まずは簡潔に `redigo` と `ristretto` を用いて構成してみます。

まず、二つの依存関係をインストールします。

- `github.com/gomodule/redigo`
- `github.com/dgraph-io/ristretto`

```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/dgraph-io/ristretto"
	"github.com/gomodule/redigo/redis"
)

type RedisClient struct {
	conn  redis.Conn
	cache *ristretto.Cache[string, any]
	addr  string
}

func NewRedisClient(addr string) (*RedisClient, error) {
	cache, err := ristretto.NewCache(&ristretto.Config[string, any]{
		NumCounters: 1e7,     // 頻度を追跡するキーの数（10M）。
		MaxCost:     1 << 30, // キャッシュの最大コスト（1GB）。
		BufferItems: 64,      // Get バッファあたりのキーの数。
	})
	if err != nil {
		return nil, fmt.Errorf("failed to generate cache: %w", err)
	}

	conn, err := redis.Dial("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	return &RedisClient{
		conn:  conn,
		cache: cache,
		addr:  addr,
	}, nil
}

func (r *RedisClient) Close() error {
	err := r.conn.Close()
	if err != nil {
		return fmt.Errorf("failed to close redis connection: %w", err)
	}

	return nil
}
```

まず、簡潔に ristretto と redigo を包含する `RedisClient` を生成します。

```go
func (r *RedisClient) Tracking(ctx context.Context) error {
	psc, err := redis.Dial("tcp", r.addr)
	if err != nil {
		return fmt.Errorf("failed to connect to redis: %w", err)
	}

	clientId, err := redis.Int64(psc.Do("CLIENT", "ID"))
	if err != nil {
		return fmt.Errorf("failed to get client id: %w", err)
	}
	slog.Info("client id", "id", clientId)

	subscriptionResult, err := redis.String(r.conn.Do("CLIENT", "TRACKING", "ON", "REDIRECT", clientId))
	if err != nil {
		return fmt.Errorf("failed to enable tracking: %w", err)
	}
	slog.Info("subscription result", "result", subscriptionResult)

	if err := psc.Send("SUBSCRIBE", "__redis__:invalidate"); err != nil {
		return fmt.Errorf("failed to subscribe: %w", err)
	}
	psc.Flush()

	for {
		msg, err := psc.Receive()
		if err != nil {
			return fmt.Errorf("failed to receive message: %w", err)
		}

		switch msg := msg.(type) {
		case redis.Message:
			slog.Info("received message", "channel", msg.Channel, "data", msg.Data)
			key := string(msg.Data)
			r.cache.Del(key)
		case redis.Subscription:
			slog.Info("subscription", "kind", msg.Kind, "channel", msg.Channel, "count", msg.Count)
		case error:
			return fmt.Errorf("error: %w", msg)
		case []interface{}:
			if len(msg) != 3 || string(msg[0].([]byte)) != "message" || string(msg[1].([]byte)) != "__redis__:invalidate" {
				slog.Warn("unexpected message", "message", msg)
				continue
			}

			contents := msg[2].([]interface{})
			keys := make([]string, len(contents))
			for i, key := range contents {
				keys[i] = string(key.([]byte))
				r.cache.Del(keys[i])
			}
			slog.Info("received invalidation message", "keys", keys)
		default:
			slog.Warn("unexpected message", "type", fmt.Sprintf("%T", msg))
		}
	}
}
```

コードがやや複雑です。

- Tracking を行うために、もう一つコネクションを確立します。これは PubSub が他の動作の妨げになることを考慮した措置です。
- 追加されたコネクションの ID を取得し、データを参照するコネクションにおいて Tracking を当該コネクションへ Redirect するようにします。
- そして、invalidation message を購読します。
- 購読を処理するコードがやや複雑です。redigo が無効化メッセージに対するパースに対応していないため、パース前のレスポンスを受け取って処理する必要があります。

```go
func (r *RedisClient) Get(key string) (any, error) {
	val, found := r.cache.Get(key)
	if found {
		switch v := val.(type) {
		case int64:
			slog.Info("cache hit", "key", key)
			return v, nil
		default:
			slog.Warn("unexpected type", "type", fmt.Sprintf("%T", v))
		}
	}
	slog.Info("cache miss", "key", key)

	val, err := redis.Int64(r.conn.Do("GET", key))
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}

	r.cache.SetWithTTL(key, val, 1, 10*time.Second)
	return val, nil
}
```

`Get` メッセージは、次のようにまず ristretto を参照し、存在しない場合は Redis から取得するようにします。

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"time"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	client, err := NewRedisClient("localhost:6379")
	if err != nil {
		panic(err)
	}
	defer client.Close()

	go func() {
		if err := client.Tracking(ctx); err != nil {
			slog.Error("failed to track invalidation message", "error", err)
		}
	}()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	done := ctx.Done()

	for {
		select {
		case <-done:
			slog.Info("shutting down")
			return
		case <-ticker.C:
			v, err := client.Get("key")
			if err != nil {
				slog.Error("failed to get key", "error", err)
				return
			}
			slog.Info("got key", "value", v)
		}
	}
}
```

テスト用のコードは上記の通りです。一度テストしていただければ、Redis においてデータが更新されるたびに値が新しく更新されることを確認できるはずです。

しかしながら、これは過度に複雑です。何より、クラスタに対して拡張するためには、必然的にすべてのマスター、あるいはレプリカに対して Tracking を有効化する必要があります。

### Rueidis

Go 言語を使用する以上、私たちには最もモダンで発展した `rueidis` があります。rueidis を使用し、Redis クラスタ環境において server assisted client side cache を利用するコードを記述してみます。

まず、依存関係をインストールします。

- `github.com/redis/rueidis`

そして、Redis からデータを参照するコードを記述します。

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/redis/rueidis"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	client, err := rueidis.NewClient(rueidis.ClientOption{
		InitAddress: []string{"localhost:6379"},
	})
	if err != nil {
		panic(err)
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	done := ctx.Done()

	for {
		select {
		case <-done:
			slog.Info("shutting down")
			return
		case <-ticker.C:
			const key = "key"
			resp := client.DoCache(ctx, client.B().Get().Key(key).Cache(), 10*time.Second)
			if resp.Error() != nil {
				slog.Error("failed to get key", "error", resp.Error())
				continue
			}
			i, err := resp.AsInt64()
			if err != nil {
				slog.Error("failed to convert response to int64", "error", err)
				continue
			}
			switch resp.IsCacheHit() {
			case true:
				slog.Info("cache hit", "key", key)
			case false:
				slog.Info("missed key", "key", key)
			}
			slog.Info("got key", "value", i)
		}
	}
}
```

rueidis では client side cache を使用するために、単に `DoCache` を呼び出すだけで済みます。そうすれば、ローカルキャッシュでどれだけの期間保持するかという指定とともにローカルキャッシュに追加され、同様に `DoCache` を呼び出すとローカルキャッシュ内からデータを参照して取得します。当然ながら、無効化メッセージも正常に処理されます。

### なぜ redis-go ではないのか

`redis-go` は残念ながら公式 API として server assisted client side cache をサポートしていません。さらには、PubSub を生成する際に新しいコネクションを作成する一方で、当該コネクションに直接アクセスする API が存在しないため、client id を取得することすらできません。そのため、`redis-go` は構成自体が不可能であると判断して見送りました。

## 非常に魅力的です

### client side cache 構造を通じて

- あらかじめ準備可能なデータであれば、この構造を通じて Redis に対するクエリおよびトラフィックを最小限に抑えつつ、常に最新のデータを提供することができるでしょう。
- これにより一種の CQRS 構造を構築し、読み込み性能を飛躍的に向上させることができます。

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### どれほど改善されたのか

実際に現場でちょうどこのような構造を使用しているため、二つの API について簡単なレイテンシを計測してみました。極めて抽象的にしか記述できない点、ご了承いただけますと幸いです。

1. 第一の API
   1. 初回参照時: 平均 14.63ms
   2. 以降の参照時: 平均 2.82ms
   3. 平均差分: 10.98ms
2. 第二の API
   1. 初回参照時: 平均 14.05ms
   2. 以降の参照時: 平均 1.60ms
   3. 平均差分: 11.57ms

多いものでは 82% 程度の追加的なレイテンシ改善が見られました。

おそらく、以下のような改善事項があったものと期待しています。

- クライアントと Redis 間のネットワーク通信過程の省略およびトラフィックの節約
- Redis 自体が実行すべき読み込みコマンド数の減少
  - これは書き込み性能を向上させる効果も有しています。
- Redis プロトコルに対するパースの最小化
  - Redis プロトコルをパースすることもコストはゼロではありません。これを削減できるのは大きな機会です。

しかしながら、すべてはトレードオフです。このために私たちは、少なくとも以下の二つを犠牲にしました。

- クライアントサイドキャッシュ管理要素の実装、ならびに運用と保守の必要性
- これに伴うクライアントの CPU およびメモリ使用量の増加

## 結論

個人的には満足のいくアーキテクチャ構成要素であり、レイテンシおよび API サーバーに対する負荷も極めて小さいものでした。今後も可能であれば、このような構造でアーキテクチャを構成するのが望ましいと考えています。
