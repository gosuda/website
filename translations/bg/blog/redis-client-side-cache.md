---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Подобряване на отзивчивостта чрез клиентски кеш в Redis
description: Подобряване на отзивчивостта на API чрез клиентски кеш с подпомагане от Redis Server
language: bg
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## Какво е Redis?

Предполагам, че малко хора не познават Redis. Въпреки това, за да го обобщя накратко, чрез няколко негови характеристики, може да ги представим по следния начин.

- Операциите се изпълняват в **една нишка**, поради което всички операции притежават **атомарност**.
- Данните се съхраняват и обработват **In-Memory**, поради което всички операции са **бързи**.
- Redis може, в зависимост от опциите, да записва **WAL**, което позволява бързо **архивиране** и **възстановяване** на най-новото състояние.
- Поддържа множество **типове данни**, като Set, Hash, Bit, List и други, което осигурява висока **продуктивност**.
- Разполага с **голяма общност**, в която можете да **споделяте** и получавате различен опит, проблеми и решения.
- Redis се разработва и поддържа **от дълго време**, поради което притежава надеждна **стабилност**.

## Към същинската част

### Представете си?

Какво би станало, ако кешът на вашата услуга отговаря на следните две условия?

1. Често заявяваните данни трябва да се предоставят на потребителя в актуално състояние, но тъй като обновяванията са нередовни, кешът трябва да се обновява често.
2. Данните не се обновяват, но към един и същ кеш често се осъществява достъп и заявки.

Първият случай може да бъде класclassa за събиране на данни за актуалната популярност на продуктите в онлайн магазин. Ако класацията за актуална популярност на магазина се съхранява като sorted set, четенето ѝ от Redis при всяко посещение на потребителя на началната страница е неефективно.  
Вторият случай са данни за валутни курсове. Въпреки че курсовете се публикуват официално приблизително на всеки 10 минути, реалните заявки към тях са много чести. Особено за двойките вон-долар, вон-йена и вон-юан кешът се заявява изключително често.  
В такива случаи е по-ефективно API сървърът да поддържа собствен локален кеш, който при промяна на данните да се обновява чрез повторно четене от Redis.

Как бихме могли да реализираме това поведение в структурата база данни - Redis - API сървър?

### Не може ли през Redis PubSub?

> Когато използваме кеш, нека се абонираме за канал, от който можем да получаваме информация за обновявания!

- Тогава трябва да създадем логика, която изпраща съобщение при всяко обновяване.
- Допълнителните операции, свързани с PubSub, оказват влияние върху производителността.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Какво, ако Redis сам засича промените?

> Ами ако използваме Keyspace Notification и получаваме известия за командите, отнасящи се до съответния ключ?

- Съществува неудобството, че трябва предварително да съхраняваме и споделяме ключовете и командите, използвани за обновяване.
- Например, за някои ключове командата за обновяване е просто Set, за други е LPush, а може да бъдат и RPush, SAdd или SRem, което усложнява картината.
- Това значително увеличава вероятността от комуникационни грешки в процеса на разработка и човешки грешки при писане на код.

> Ами ако използваме Keyevent Notification и получаваме известия по команда?

- Необходимо е абониране за всички команди, използвани за обновяване. Входящите ключове трябва да се филтрират подходящо.
- Например, сред всички ключове, получени чрез Del, за някои клиентът вероятно няма локален кеш.
- Това може да доведе до ненужно разхищение на ресурси.

### Затова ни е необходимо Invalidation Message!

#### Какво е Invalidation Message?

Invalidation Messages е концепция, предоставяна от Redis 6.0 нататък като част от Server Assisted Client-Side Cache. Invalidation Message се предава по следния поток.

1. Приемаме, че ClientB вече е прочел даден key веднъж.
2. ClientA задава наново този key.
3. Redis засича промяната и изпраща Invalidation Message до ClientB, за да му укаже да изчисти кеша.
4. ClientB получава съобщението и предприема подходящи действия.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Как се използва

#### Основна структура на работа

Клиент, свързан към Redis, изпълнява `CLIENT TRACKING ON REDIRECT <client-id>`, за да получава Invalidation Message. Клиентът, който трябва да получава съобщенията, се абонира за `SUBSCRIBE __redis__:invalidate`, за да ги получава.

#### Default tracking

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

#### Broadcasting tracking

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

## Реализация! Реализация! Реализация!

### Redigo + Ristretto

Ако обясним само така, е неясно как всъщност да го използваме в код. Затова първо ще изградим прост пример с `redigo` и `ristretto`.

Първо инсталирайте двете зависимости.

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
		NumCounters: 1e7,     // брой ключове, за които се следи честотата (10M).
		MaxCost:     1 << 30, // максимална цена на кеша (1GB).
		BufferItems: 64,      // брой ключове на всеки буфер за Get.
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

Първо създаваме `RedisClient`, който съдържа ristretto и redigo.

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

Кодът е малко сложен.

- За да се извърши Tracking, се създава още една връзка. Това е мярка, предприета с оглед на възможността PubSub да пречи на други операции.
- Идентификаторът на добавената връзка се получава, за да се пренасочи Tracking на връзката, която чете данните, към нея.
- След това се абонираме за Invalidation Message.
- Обработката на абонаментите е малко сложна. Тъй като redigo не парсва Invalidation Message, трябва да получим отговора преди парсване и да го обработим.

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

Методът `Get` първо търси стойността в ristretto, а ако я няма, я взема от Redis, както е показано по-горе.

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

Кодът за тестване е показан по-горе. Ако го изпробвате, ще видите, че стойността се обновява при всяка промяна на данните в Redis.

Въпреки това този подход е твърде сложен. Освен това, за да се мащабира в клъстер, е неизбежно да се активира Tracking за всички master и replica възли.

### Rueidis

Щом работим на Go, разполагаме с най-модерната и развита библиотека `rueidis`. Ще напишем код, който използва server assisted client side cache в клъстерна среда на Redis чрез rueidis.

Първо инсталирайте зависимостта.

- `github.com/redis/rueidis`

След това напишете код, който чете данни от Redis.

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

За да използвате client side cache в rueidis, е достатъчно просто да извикате `DoCache`. След това, като зададете например колко дълго да се пази данните в локалния кеш, при повторно извикване на `DoCache` данните се извличат от локалния кеш. Разбира се, Invalidation Message също се обработва коректно.

### Защо не redis-go?

За съжаление `redis-go` не поддържа server assisted client side cache чрез официалния API. Освен това при създаване на PubSub се открива нова връзка, до която няма директен API достъп, поради което не можем да получим client id. Затова приехме, че конфигурацията с `redis-go` е невъзможна, и я пропуснахме.

## Вълнуващо

### Чрез структурата на client side cache

- Ако данните могат да бъдат подготвени предварително, чрез тази структура можем да минимизираме заявките и трафика към Redis, като същевременно винаги предоставяме актуални данни.
- По този начин можем да създадем вид CQRS структура и значително да повишим производителността на четене.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Колко по-добре стана?

Към момента в реална среда използваме точно такава структура, затова измерихме сравнително латентността на два API. Моля, имайте предвид, че мога да ги опиша само доста абстрактно.

1. Първи API
   1. При първоначално извикване: средно 14.63ms
   2. При последващи извиквания: средно 2.82ms
   3. Средна разлика: 10.98ms
2. Втори API
   1. При първоначално извикване: средно 14.05ms
   2. При последващи извиквания: средно 1.60ms
   3. Средна разлика: 11.57ms

Подобрението на латентността достигна до около 82% допълнително!

Очакваме да са настъпили следните подобрения:

- Пропускане на мрежовата комуникация между клиента и Redis и спестяване на трафик
- Намаляване на броя команди за четене, които самият Redis трябва да изпълни
  - Това има и ефект на повишаване на производителността при запис.
- Минимизиране на парсването на Redis протокола
  - Парсването на Redis протокола също не е без разход. Намаляването му е голяма възможност.

Но всяко решение е компромис. За да постигнем това, пожертвахме поне следните две неща:

- Необходимост от реализиране, поддръжка и текуща експлоатация на компонентите за управление на client side cache
- Увеличено използване на CPU и памет от клиента в резултат на това

## Заключение

Лично за мен това беше задоволителен архитектурен компонент, а натоварването на API сървъра и латентността бяха много ниски. Занапред бих искал, когато е възможно, да изграждаме архитектурата именно по този начин.
