---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Enhancing Responsiveness with Redis Client-Side Caching
description: Improving API responsiveness using Redis Server-Assisted Client-Side Caching
language: en
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

It is presumed that few individuals are unfamiliar with Redis. Nevertheless, briefly summarizing several of its defining characteristics yields the following points.

- Operations are executed on a **single thread**, rendering every operation **atomic**.
- Data is stored and processed **in-memory**, ensuring that all operations are **rapid**.
- Redis optionally persists a **WAL**, enabling swift **backup** and **recovery** of the latest state.
- It supports **various data types**, such as Set, Hash, Bit, and List, thereby offering high **productivity**.
- It maintains a **large community**, allowing practitioners to **share** diverse experiences, issues, and solutions.
- Having been **developed and operated over a long period**, it provides reliable **stability**.

## Moving to the Main Topic

### Consider This Scenario

What if the cache in your service satisfies the following two conditions?

1. When frequently queried data must be delivered to users in its most current state, yet updates occur irregularly, necessitating frequent cache refreshes.
2. When updates do not occur, yet identical cache data must be accessed and retrieved with high frequency.

For the first case, one may consider real-time popularity rankings in an e-commerce platform. When such real-time rankings are stored in a sorted set, reading from Redis upon every user visit to the main page is inefficient.  
For the second case, with respect to exchange rate data, even though rates are announced at approximately ten-minute intervals, actual read queries occur with extreme frequency. In particular, cache lookups for KRW-USD, KRW-JPY, and KRW-CNY occur exceedingly often.  
In such scenarios, it is far more efficient for the API server to maintain a separate local cache and query Redis to refresh the entry only when the underlying data changes.

Then, how can this behavior be implemented within a database, Redis, and API server architecture?

### Would Redis Pub/Sub Not Suffice?

> When utilizing the cache, subscribe to a channel capable of notifying whether an update has occurred.

- Consequently, logic must be implemented to transmit messages whenever an update takes place.
- Because additional operations for Pub/Sub are introduced, overall performance is adversely affected.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### What If Redis Detects the Changes Directly?

> What if Keyspace Notifications are used to receive command alerts for a given key?

- There is the inconvenience of having to pre-register and share the specific keys and commands responsible for updates.
- For instance, the configuration grows complex: a simple Set may serve as the update command for certain keys, whereas LPush, RPush, SAdd, or SRem may serve as update commands for others.
- This substantially elevates the likelihood of miscommunication during development and human error in coding.

> What if Keyevent Notifications are used to receive alerts on a per-command basis?

- Subscriptions are required for every command used in updates. Appropriate filtering must then be performed on the incoming keys.
- For example, among all keys emitted by Del, it is highly probable that the client does not possess a local cache entry for a subset of them.
- This can lead to unnecessary resource expenditure.

### Why Invalidation Messages Are Necessary

#### What Is an Invalidation Message?

Invalidation Messages represent a concept introduced as part of Server-Assisted Client-Side Caching, added beginning in Redis 6.0. An Invalidation Message is delivered through the following sequence:

1. Assume that ClientB has previously read a given key.
2. ClientA sets a new value for that key.
3. Redis detects the modification and publishes an Invalidation Message to ClientB, instructing it to purge its cache entry.
4. ClientB receives the message and executes the appropriate action.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### How Is It Used?

#### Basic Operational Structure

A client connected to Redis executes `CLIENT TRACKING ON REDIRECT <client-id>` to opt into receiving invalidation messages. Subsequently, the client designated to receive those messages executes `SUBSCRIBE __redis__:invalidate` to subscribe to the invalidation stream.

#### default tracking

```shell
# client 1
> SET a 100
```

```shell
# client 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# client 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # tracking
```

```shell
# client 1
> SET a 200
```

```shell
# client 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# client 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# client 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# client 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# client 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## Implementation

### Redigo + Ristretto

An explanation alone leaves ambiguity regarding how this pattern should be applied in actual code. Accordingly, we will first construct a concise implementation using `redigo` and `ristretto`.

First, install the two dependencies:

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
		NumCounters: 1e7,     // number of keys to track frequency of (10M).
		MaxCost:     1 << 30, // maximum cost of cache (1GB).
		BufferItems: 64,      // number of keys per Get buffer.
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

First, create a `RedisClient` struct that encapsulates ristretto and redigo.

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

The code is somewhat intricate.

- An additional connection is established specifically for Tracking. This measure accounts for the possibility that Pub/Sub might interfere with other operations.
- The identifier of this additional connection is retrieved, and the connection responsible for querying data is configured to Redirect Tracking notifications to it.
- The client then subscribes to invalidation messages.
- The subscription handling logic is somewhat complex. Because redigo does not natively parse invalidation messages, the raw pre-parsed response must be received and processed manually.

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

The `Get` method first queries ristretto, and upon a miss, retrieves the value from Redis.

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

The code used for testing is shown above. Upon executing a test, one can observe that the value is refreshed whenever the corresponding data is updated in Redis.

However, this approach is overly complex. Above all, to scale across a cluster, it inevitably becomes necessary to enable Tracking on every master or replica node.

### Rueidis

When writing in Go, we have access to the most modern and advanced client library, `rueidis`. Let us write code that utilizes server-assisted client-side caching within a Redis cluster environment using rueidis.

First, install the dependency:

- `github.com/redis/rueidis`

Next, write the code to retrieve data from Redis.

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

With rueidis, employing client-side caching requires merely invoking `DoCache`. It inserts the entry into the local cache along with the specified retention duration, and subsequent identical `DoCache` calls retrieve the data directly from the local cache. Naturally, invalidation messages are handled properly as well.

### Why Not redis-go?

Regrettably, `redis-go` does not officially support server-assisted client-side caching in its public API. Furthermore, when creating a Pub/Sub instance, it establishes a new connection without exposing an API to access that connection directly, rendering it impossible to obtain the client ID. Consequently, it was determined that such a configuration is infeasible with `redis-go`, and it was omitted.

## Remarkable Results

### Through the Client-Side Cache Architecture

- For data that can be prepared in advance, this architecture minimizes queries and network traffic directed to Redis while consistently delivering the most current data.
- In doing so, it establishes a form of CQRS architecture capable of dramatically improving read performance.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Quantifying the Improvement

As this exact architecture is currently deployed in production, latency measurements were examined for two APIs. Please understand that these figures can only be presented at a highly abstract level.

1. First API
   1. Initial query: average 14.63ms
   2. Subsequent queries: average 2.82ms
   3. Average difference: 10.98ms
2. Second API
   1. Initial query: average 14.05ms
   2. Subsequent queries: average 1.60ms
   3. Average difference: 11.57ms

There was an additional latency reduction of up to approximately 82%.

The following improvements are presumed to have contributed to this result:

- Elimination of network communication round-trips and traffic reduction between the client and Redis
- Reduction in the number of read commands executed by Redis itself
  - This also yields the secondary effect of improving write performance.
- Minimization of Redis protocol parsing
  - Parsing the Redis protocol carries non-zero overhead; reducing this burden represents a substantial gain.

Nevertheless, every architectural decision entails trade-offs. To achieve these gains, at least the following two sacrifices were made:

- The necessity to implement, operate, and maintain client-side cache management components
- Increased CPU and memory consumption on the client side as a result

## Conclusion

From a personal standpoint, this proved to be a highly satisfactory architectural component, yielding remarkably low latency and minimal stress on the API servers. Moving forward, adopting this architecture wherever feasible appears highly desirable.