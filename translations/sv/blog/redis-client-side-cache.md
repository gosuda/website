---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Förbättra responsiviteten med client-side caching i Redis
description: Förbättring av API:ets responsivitet med hjälp av Redis Server Assisted Client Side Cache
language: sv
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## Vad är Redis?

Jag antar att få människor inte känner till Redis. Men för att ändå kort nämna några av dess egenskaper kan de sammanfattas enligt följande.

- Operationer utförs i **en enda tråd**, så alla operationer har **atomicitet**.
- Data lagras och bearbetas **In-Memory**, så alla operationer är **snabba**.
- Redis kan, beroende på alternativ, spara en **WAL**, vilket gör det möjligt att snabbt **säkerhetskopiera** och **återställa** det senaste tillståndet.
- Redis stöder **flera typer** såsom Set, Hash, Bit och List, vilket ger hög **produktivitet**.
- Redis har en **stor community**, vilket gör att man kan **dela** och få tillgång till olika erfarenheter, problem och lösningar.
- Redis har **utvecklats och drivits under lång tid**, vilket ger en pålitlig **stabilitet**.

## Så till huvudämnet

### Föreställ dig

Tänk om cacheminnet i er tjänst uppfyller följande två villkor?

1. Data som ofta efterfrågas måste tillhandahållas till användaren i aktuellt skick, men eftersom uppdateringarna sker oregelbundet måste cacheminnet uppdateras ofta.
2. Data uppdateras inte, men samma cachedata efterfrågas ofta.

Det första fallet kan exemplifieras med en realtidsrankning av populära produkter i en nätbutik. Om den realtidsrankningen lagras som en sorted set blir det ineffektivt att läsa den från Redis varje gång en användare besöker startsidan.  
Det andra fallet gäller valutakursdata. Även om valutakurserna publiceras med ungefär tio minuters intervall, sker själva uppslagningen mycket ofta. Särskilt för won-dollar, won-yen och won-yuan sker cacheuppslagningar mycket frekvent.  
I sådana fall är det troligen mer effektivt att API-servern har en separat lokal cache och, när data ändras, läser om från Redis och uppdaterar den.

Hur kan man då implementera detta beteende i en arkitektur med databas, Redis och API-server??

### Fungerar inte Redis PubSub?

> När vi använder en cache borde vi prenumerera på en kanal där vi kan få besked om uppdateringar!

- Då måste man skapa logik som skickar ett meddelande vid uppdatering.
- Eftersom PubSub medför ytterligare operationer påverkar det prestandan.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Tänk om Redis själv upptäcker ändringar?

> Om vi använder Keyspace Notification och får kommandonotifieringar för respektive nyckel?

- Det krävs besvär med att i förväg lagra och dela vilka nycklar och kommandon som används för uppdateringar.
- Till exempel kan en nyckel uppdateras med ett enkelt Set, medan en annan nyckel uppdateras med LPush, RPush, SAdd eller SRem, vilket gör det komplicerat.
- Detta ökar avsevärt risken för kommunikationsmissar under utvecklingen och för mänskliga fel i kodningen.

> Om vi använder Keyevent Notification och får notifieringar per kommando?

- Det krävs prenumeration på alla kommandon som används för uppdateringar, och inkommande nycklar måste filtreras på lämpligt sätt.
- Till exempel har klienten troligen ingen lokal cache för vissa av de nycklar som kommer via Del.
- Detta kan leda till onödigt resursslöseri.

### Därför behövs Invalidation Message!

#### Vad är Invalidation Message?

Invalidation Messages är ett koncept som tillhandahålls som en del av Server Assisted Client-Side Cache, införd i Redis 6.0. Invalidation Message förmedlas enligt följande flöde.

1. Anta att ClientB redan har läst en key en gång.
2. ClientA sätter den key på nytt.
3. Redis upptäcker ändringen och publicerar ett Invalidation Message till ClientB för att informera ClientB om att rensa cacheminnet.
4. ClientB tar emot meddelandet och vidtar lämpliga åtgärder.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Hur använder man det?

#### Grundläggande struktur

Genom att en klient ansluten till Redis kör `CLIENT TRACKING ON REDIRECT <client-id>` får den ta emot invalidation messages. Den klient som ska ta emot meddelandena prenumererar sedan på dem med `SUBSCRIBE __redis__:invalidate`.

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

## Implementation! Implementation! Implementation!

### Redigo + Ristretto

Om man bara förklarar det så här är det oklart hur man faktiskt ska använda det i kod. Därför ska vi först bygga upp något enkelt med `redigo` och `ristretto`.

Installera först de två beroendena.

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
		NumCounters: 1e7,     // antal nycklar för att spåra frekvens (10M).
		MaxCost:     1 << 30, // maximal kostnad för cachen (1GB).
		BufferItems: 64,      // antal nycklar per Get-buffert.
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

Först skapar vi enkelt en `RedisClient` som innehåller ristretto och redigo.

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

Koden är något komplicerad.

- För att kunna göra Tracking öppnar vi ytterligare en anslutning. Detta görs för att PubSub inte ska störa annan verksamhet.
- Vi hämtar ID:t för den tillagda anslutningen och låter Tracking omdirigeras till den anslutningen från den anslutning som läser data.
- Därefter prenumererar vi på invalidation messages.
- Koden för att hantera prenumerationen är något komplicerad. Eftersom redigo inte tolkar invalidation messages måste vi ta emot svaret före tolkning och hantera det därefter.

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

Metoden `Get` slår först upp värdet i ristretto och hämtar det från Redis om det inte finns där, enligt koden ovan.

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

Ovanstående är koden för testning. Om du kör den kommer du att se att värdet uppdateras varje gång data ändras i Redis.

Men detta är för komplicerat. Framför allt måste Tracking aktiveras för alla masters eller repliker för att kunna skalas upp i ett kluster.

### Rueidis

Så länge man skriver i Go har vi `rueidis`, den mest moderna och välutvecklade lösningen. Låt oss skriva kod som använder server assisted client side cache i en Redis-klusermiljö med rueidis.

Installera först beroendet.

- `github.com/redis/rueidis`

Skriv sedan kod som läser data från Redis.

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

För att använda client side cache i rueidis behöver man bara anropa `DoCache`. Därefter lägger den till data i den lokala cachen, inklusive hur länge den ska behållas lokalt, och när `DoCache` anropas på nytt hämtas data från den lokala cachen. Givetvis hanteras invalidation messages också korrekt.

### Varför inte redis-go?

`redis-go` stöder tyvärr inte server assisted client side cache via sitt officiella API. Dessutom saknas ett API som direkt kan komma åt anslutningen när en PubSub skapar en ny anslutning, så client id kan inte heller hämtas. Därför bedömde vi att konfigurationen inte var möjlig med `redis-go` och valde att inte använda det.

## Vad snyggt

### Genom client side cache-strukturen

- Om data kan förberedas i förväg kan vi med denna struktur minimera frågor och trafik mot Redis och ändå alltid tillhandahålla det senaste datat.
- På så sätt kan vi skapa en slags CQRS-struktur och kraftigt förbättra läsprestandan.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Hur mycket snyggare blev det?

Vi använder faktiskt denna struktur i produktion just nu, så vi har mätt den enkla latensen för två API:er. Jag ber om överseende med att det endast kan beskrivas mycket översiktligt.

1. Första API:et
   1. Vid första anropet: i genomsnitt 14,63 ms
   2. Vid efterföljande anrop: i genomsnitt 2,82 ms
   3. Genomsnittlig skillnad: 10,98 ms
2. Andra API:et
   1. Vid första anropet: i genomsnitt 14,05 ms
   2. Vid efterföljande anrop: i genomsnitt 1,60 ms
   3. Genomsnittlig skillnad: 11,57 ms

Den extra latensförbättringen var som mest cirka 82 procent!

Vi förväntar oss att följande förbättringar har bidragit:

- Nätverkskommunikation mellan klient och Redis hoppas över, vilket sparar trafik.
- Antalet läskommandon som Redis själv behöver utföra minskar.
  - Detta har också effekten att skrivprestandan ökar.
- Parsning av Redis-protokollet minimeras.
  - Att parsa Redis-protokollet har inte noll kostnad. Att kunna minska detta är en stor möjlighet.

Men all förbättring är en avvägning. För detta har vi åtminstone offrat följande två saker.

- Implementering, drift och underhåll av komponenter för client side cache krävs.
- Detta leder till ökad CPU- och minnesanvändning hos klienten.

## Slutsats

Personligen är detta en tillfredsställande arkitekturkomponent, och både latensen och belastningen på API-servern har varit mycket låg. Jag tycker att vi framöver, om möjligt, bör bygga arkitekturen med en sådan struktur.
