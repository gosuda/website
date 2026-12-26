---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Повышение отзывчивости с помощью Redis client-side cache
description: Повышение отзывчивости API с использованием Redis Server Assisted Client Side Cache
language: ru
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Полагаю, найдется немного людей, которые не знакомы с Redis. Тем не менее, если кратко перечислить несколько его ключевых характеристик, их можно свести к следующему.

- Операции выполняются в **одном потоке**, благодаря чему все операции обладают **атомарностью**.
- Данные хранятся и обрабатываются в **In-Memory**, поэтому все операции выполняются **быстро**.
- В зависимости от параметров Redis способен сохранять **WAL**, что позволяет оперативно выполнять **резервное копирование** и **восстановление** актуального состояния.
- Поддержка **различных типов данных**, таких как Set, Hash, Bit и List, обеспечивает высокую **продуктивность**.
- Наличие **крупного сообщества** позволяет **обмениваться** разнообразным опытом, проблемами и способами их решения.
- Благодаря **длительной разработке и эксплуатации** система демонстрирует надежную **стабильность**.

## Итак, перейдем к сути

### Представьте себе

Что если cache вашего сервиса соответствует следующим двум условиям?

1. Часто запрашиваемые данные необходимо предоставлять пользователям в актуальном состоянии, однако обновления происходят нерегулярно, что требует частого обновления cache.
2. Обновления не происходят, но к одним и тем же данным cache приходится обращаться очень часто.

В первом случае можно рассмотреть рейтинг популярности товаров в реальном времени в интернет-магазине. Если этот рейтинг хранится в виде sorted set, считывать его из Redis при каждом обращении пользователя к главной странице неэффективно.  
Во втором случае можно рассмотреть данные о валютных курсах: даже если курсы публикуются примерно раз в 10 минут, фактические запросы происходят чрезвычайно часто. При этом обращения к cache для пар воны с долларом, иеной и юанем осуществляются с особенно высокой частотой.  
В подобных сценариях более эффективным решением является наличие у API-сервера отдельного локального cache, который при изменении данных обновляется посредством повторного запроса к Redis.

Каким же образом можно реализовать такое поведение в архитектуре «база данных, Redis, API-сервер»?

### Разве нельзя использовать Redis PubSub?

> При использовании cache следует подписаться на канал, позволяющий получать уведомления об обновлениях!

- Однако в таком случае требуется реализовать логику отправки сообщений при каждом обновлении.
- Дополнительные операции, связанные с PubSub, оказывают негативное влияние на производительность.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### А что если изменения будет отслеживать сам Redis?

> Что если использовать Keyspace Notification для получения уведомлений о командах для конкретного key?

- Возникает неудобство, связанное с необходимостью заранее сохранять и распространять перечень key и команд, применяемых для обновления.
- Например, для одних key командой обновления выступает простая операция Set, тогда как для других ею могут быть LPush, RPush, SAdd или SRem, что существенно усложняет систему.
- Это значительно повышает вероятность ошибок коммуникации в процессе разработки и человеческих ошибок при написании кода.

> Что если использовать Keyevent Notification для получения уведомлений на уровне команд?

- Необходима подписка на все команды, используемые для обновления, с последующей надлежащей фильтрацией поступающих key.
- Например, для значительной части всех key, поступающих через команду Del, соответствующий клиент с высокой вероятностью вообще не имеет локального cache.
- Это способно привести к нецелесообразному расходу ресурсов.

### Именно поэтому необходим Invalidation Message!

#### Что такое Invalidation Message?

Invalidation Messages представляют собой концепцию, предоставляемую в рамках механизма Server Assisted Client-Side Cache, добавленного начиная с Redis 6.0. Передача Invalidation Message осуществляется по следующей схеме.

1. Предполагается, что ClientB уже один раз прочитал определенный key.
2. ClientA устанавливает для данного key новое значение.
3. Redis обнаруживает изменение и публикует Invalidation Message для ClientB, уведомляя его о необходимости удалить запись из cache.
4. ClientB получает это сообщение и предпринимает соответствующие действия.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Как это использовать

#### Базовая структура работы

Клиент, подключенный к Redis, выполняет команду `CLIENT TRACKING ON REDIRECT <client-id>`, чтобы начать получать invalidation message. Клиент, который должен принимать сообщения, подписывается на них с помощью команды `SUBSCRIBE __redis__:invalidate`.

#### default tracking

```shell
# клиент 1
> SET a 100
```

```shell
# клиент 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# клиент 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # tracking
```

```shell
# клиент 1
> SET a 200
```

```shell
# клиент 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# клиент 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# клиент 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# клиент 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# клиент 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## Реализация! Реализация! Реализация!

### Redigo + Ristretto

Одного лишь подобного описания недостаточно, чтобы однозначно понять, как применять этот подход в реальном коде. Поэтому сначала реализуем простой пример с использованием `redigo` и `ristretto`.

Прежде всего установим две зависимости.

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
		NumCounters: 1e7,     // количество key для отслеживания частоты (10M).
		MaxCost:     1 << 30, // максимальная стоимость cache (1GB).
		BufferItems: 64,      // количество key на один Get буфер.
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

Сначала создадим структуру `RedisClient`, объединяющую ristretto и redigo.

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

Код получается несколько сложным.

- Для выполнения Tracking устанавливается дополнительное соединение. Эта мера обусловлена тем, что PubSub может препятствовать выполнению других операций.
- Выполняется запрос идентификатора дополнительного соединения, после чего в соединении, предназначенном для чтения данных, включается Redirect для Tracking на это дополнительное соединение.
- Далее оформляется подписка на invalidation message.
- Код обработки подписки несколько усложнен. Поскольку redigo не выполняет автоматический разбор сообщений об инвалидации, необходимо принимать и обрабатывать необработанный ответ до этапа парсинга.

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

Метод `Get` работает следующим образом: сначала осуществляется поиск в ristretto, а при отсутствии значения оно извлекается из Redis.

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

Код для тестирования приведен выше. При его проверке можно убедиться, что при каждом обновлении данных в Redis значение обновляется и на стороне клиента.

Однако данный подход чрезмерно сложен. Прежде всего, для масштабирования в условиях кластера неизбежно потребуется активировать Tracking на всех master-узлах или replica-узлах.

### Rueidis

При использовании языка Go в нашем распоряжении имеется наиболее современная и развитая библиотека `rueidis`. Напишем код, использующий server assisted client side cache в среде кластера Redis с помощью rueidis.

Сначала установим зависимость.

- `github.com/redis/rueidis`

Затем напишем код для запроса данных из Redis.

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

В rueidis для использования client side cache достаточно просто вызвать `DoCache`. При этом данные добавляются в локальный cache с указанием времени их хранения, а при последующем вызове `DoCache` извлекаются непосредственно из локального cache. Разумеется, сообщения об инвалидации также обрабатываются корректно.

### Почему не redis-go?

К сожалению, `redis-go` официально не поддерживает server assisted client side cache через свой API. Более того, при создании PubSub открывается новое соединение, но отсутствует API для прямого доступа к нему, из-за чего невозможно даже получить client id. По этой причине реализация данной схемы с помощью `redis-go` была признана невозможной, и библиотека была исключена из рассмотрения.

## Впечатляющий результат

### Благодаря архитектуре client side cache

- Если данные могут быть подготовлены заранее, данная архитектура позволяет свести к минимуму число запросов и объем трафика к Redis, неизменно предоставляя актуальные данные.
- Это позволяет выстроить своего рода архитектуру CQRS и многократно повысить производительность операций чтения.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Насколько именно улучшились показатели?

Поскольку в производственной среде уже используется именно такая архитектура, были собраны ориентировочные показатели latency для двух API. Прошу отнестись с пониманием к тому, что данные приведены в весьма обобщенном виде.

1. Первый API
   1. При первичном запросе: в среднем 14.63ms
   2. При последующих запросах: в среднем 2.82ms
   3. Средняя разница: 10.98ms
2. Второй API
   1. При первичном запросе: в среднем 14.05ms
   2. При последующих запросах: в среднем 1.60ms
   3. Средняя разница: 11.57ms

Наблюдалось дополнительное снижение latency достигающее 82%!

Предполагается, что были достигнуты следующие улучшения.

- Исключение этапа сетевого взаимодействия между клиентом и Redis и экономия трафика
- Сокращение числа команд чтения, выполняемых непосредственно Redis
  - Это также оказывает положительное влияние на производительность операций записи.
- Минимизация разбора протокола Redis
  - Разбор протокола Redis также не является бесплатной операцией. Возможность его сокращения представляет собой существенное преимущество.

Однако любое решение сопряжено с компромиссами. Ради этого результата пришлось пожертвовать как минимум следующими двумя аспектами.

- Необходимость реализации, эксплуатации и сопровождения компонентов управления client side cache
- Вызванное этим повышение потребления CPU и памяти на стороне клиента

## Заключение

Лично для меня это оказался весьма удачный архитектурный компонент, обеспечивший низкий уровень latency и крайне умеренную нагрузку на API-сервер. Полагаю, что и в дальнейшем при наличии возможности целесообразно выстраивать архитектуру на основе подобного подхода.
