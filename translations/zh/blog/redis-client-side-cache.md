---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: 借助 Redis 客户端缓存提升响应速度
description: 利用 Redis Server Assisted Client Side Cache 提升 API 响应性能
language: zh
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## 什么是 Redis？

想必鲜有人不知晓 Redis。尽管如此，若仍以若干特性加以简要概括，可归纳如下：

- 运算在**单线程（single-threaded）**中执行，因此所有运算均具备**原子性（atomicity）**。
- 数据存储于 **In-Memory** 并直接进行运算，因此所有操作均极为**迅速**。
- Redis 可根据配置选项保存 **WAL**，从而能够快速对最新状态进行**备份**与**恢复**。
- 支持 Set、Hash、Bit、List 等**多种数据类型**，具备极高的**生产力**。
- 拥有**庞大的社区**，能够共享丰富的实践经验、问题与解决方案。
- 经过**长期的开发与运维**，具备值得信赖的**稳定性**。

## 切入正题

### 不妨设想一下

倘若您的服务缓存符合以下两项条件，情况将会如何？

1. 需要向用户提供处于最新状态的高频查询数据，但由于更新不规则，必须频繁刷新缓存时；
2. 数据虽不常更新，但需要对相同的缓存数据进行极为频繁的访问与查询时。

第一种情况可考虑电商平台的实时热门榜单。当实时热门榜单以 sorted set 形式存储时，若每当用户访问主页便从 Redis 中读取，将显得颇为低效。  
第二种情况则是汇率数据：即便汇率大致每 10 分钟公布一次，实际查询却发生得极其频繁。尤其是韩元兑美元、韩元兑日元、韩元兑人民币的汇率缓存，更会面临极高频率的查询。  
在上述场景中，由 API 服务器在本地维护一份独立缓存，并在数据发生变更时重新查询 Redis 以完成更新，无疑是更为高效的运行方式。

那么，在 Database - Redis - API Server 架构中，应如何实现这一机制呢？

### 是否可以使用 Redis PubSub？

> 在使用缓存时，订阅一个能够接收更新通知的频道如何？

- 如此一来，必须在更新数据时额外编写发送消息的逻辑。
- 由于引入了 PubSub 带来的附加操作，系统性能将受到影响。

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### 那么如果由 Redis 来检测变更呢？

> 若使用 Keyspace Notification 来接收特定 key 的命令通知，效果如何？

- 需要预先存储并共享用于更新的 key 与命令，徒增繁琐。
- 例如，对于某些 key 而言，简单的 Set 即为更新命令；而对于另一些 key，LPush、RPush、SAdd 或 SRem 均可能成为更新命令，复杂度随之攀升。
- 这将大幅增加开发过程中的沟通失误以及编码时出现人为错误的概率。

> 若使用 Keyevent Notification 按命令粒度接收通知，效果如何？

- 需要订阅所有用于更新的命令，并对传入的 key 执行适当的过滤。
- 例如，对于通过 Del 传入的所有 key 中的相当一部分，相应客户端极有可能并未持有其本地缓存。
- 这可能导致不必要的资源浪费。

### 因此需要 Invalidation Message！

#### 什么是 Invalidation Message？

Invalidation Messages 是自 Redis 6.0 起引入的 Server Assisted Client-Side Cache 机制中的核心概念。Invalidation Message 按以下流程传递：

1. 假设 ClientB 此前已读取过一次该 key。
2. ClientA 对该 key 执行了重新设置。
3. Redis 检测到变更后，向 ClientB 发布 Invalidation Message，通知 ClientB 清除缓存。
4. ClientB 接收该消息后采取相应处理措施。

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### 如何使用

#### 基本运行架构

连接到 Redis 的客户端通过执行 `CLIENT TRACKING ON REDIRECT <client-id>` 来启用对 invalidation message 的接收。而负责接收消息的客户端则通过执行 `SUBSCRIBE __redis__:invalidate` 订阅 invalidation message。

#### default tracking

```shell
# 客户端 1
> SET a 100
```

```shell
# 客户端 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# 客户端 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # 追踪
```

```shell
# 客户端 1
> SET a 200
```

```shell
# 客户端 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# 客户端 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# 客户端 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# 客户端 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# 客户端 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## 实现！实现！实现！

### Redigo + Ristretto

仅凭上述说明，实际在代码中应如何使用仍显模糊。因此，我们先借助 `redigo` 与 `ristretto` 进行简要构建。

首先安装这两个依赖项：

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
		NumCounters: 1e7,     // 用于追踪频率的键数量（10M）。
		MaxCost:     1 << 30, // 缓存的最大成本（1GB）。
		BufferItems: 64,      // 每个 Get 缓冲区的键数量。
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

首先创建一个包含 ristretto 与 redigo 的简易 `RedisClient`。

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

代码略显复杂：

- 为执行 Tracking 额外建立了一个连接，这是为了避免 PubSub 干扰其他操作。
- 查询新增连接的 ID，并将用于查询数据的连接上的 Tracking Redirect 至该连接。
- 随后订阅 invalidation message。
- 处理订阅的代码相对繁琐。由于 redigo 无法直接解析失效消息，因此需要接收解析前的原始响应并自行处理。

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

`Get` 方法如下所述，会先查询 ristretto，若未命中则从 Redis 获取。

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

用于测试的代码如上所示。实际运行测试后，您将观察到每当 Redis 中的数据更新时，本地值也会随之重新获取并更新。

然而，这种方式过于复杂。更为关键的是，为了扩展至 cluster 环境，不可避免地需要在所有 master 或 replica 节点上启用 Tracking。

### Rueidis

只要使用 Go 语言，我们便拥有最为现代且先进的 `rueidis`。下面我们编写在 Redis cluster 环境下使用 rueidis 实现 server assisted client side cache 的代码。

首先，安装依赖项：

- `github.com/redis/rueidis`

然后编写用于从 Redis 查询数据的代码。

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

在 rueidis 中，若要使用 client side cache，仅需调用 `DoCache` 即可。它会连同在本地缓存中的保留时长一并写入本地缓存；此后再次调用相同的 `DoCache` 时，便会直接从本地缓存中读取数据。理所当然，它也能正常处理失效消息。

### 为何不使用 redis-go？

令人遗憾的是，`redis-go` 尚未通过官方 API 提供对 server assisted client side cache 的支持。甚至在创建 PubSub 时，它会建立新连接却未提供直接访问该连接的 API，导致无法获取 client id。因此，我们判断基于 `redis-go` 根本无法完成该架构构建，遂予以放弃。

## 极具吸引力

### 借助 client side cache 架构

- 若是能够预先准备的数据，通过该架构即可在最大程度上减少对 Redis 的查询与网络流量，同时始终提供最新数据。
- 借此可构建一种类似于 CQRS 的架构，从而大幅提升读取性能。

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### 效能提升几何？

由于实际生产环境中恰好正在采用这一架构，我们针对两个 API 简单测算了 latency 数据。囿于保密要求，仅能以颇为抽象的方式呈现，敬请谅解。

1. 第一个 API
   1. 首次查询时：平均 14.63ms
   2. 后续查询时：平均 2.82ms
   3. 平均差值：10.98ms
2. 第二个 API
   1. 首次查询时：平均 14.05ms
   2. 后续查询时：平均 1.60ms
   3. 平均差值：11.57ms

latency 实现了高达约 82% 的额外改善！

推测主要得益于以下方面的改进：

- 省略了客户端与 Redis 之间的网络通信过程并节省了流量；
- 减少了 Redis 自身需要执行的读取命令数量；
  - 这亦具有提升写入性能连带效应。
- 最大限度地减少了对 Redis 协议的解析；
  - 解析 Redis 协议的开销并非为零，能够降低此项开销意义重大。

然而，万事皆有 trade-off。为此，我们至少付出了以下两项代价：

- 需要实现、运维并维护 client side cache 管理组件；
- 由此导致客户端的 CPU 与内存使用量上升。

## 结论

就个人而言，这是一个令人满意的架构组件，它显著降低了 latency 以及 API 服务器所承受的压力。展望未来，若条件允许，笔者认为继续采用此类架构设计将是极为理想的选择。
