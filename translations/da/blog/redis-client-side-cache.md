---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Forbedring af responsivitet med Redis Client-Side Cache
description: Forbedring af API-responsivitet ved hjælp af Redis Server Assisted Client-Side Cache
language: da
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

De færreste vil være ubekendte med Redis. Ikke desto mindre kan nogle af dets væsentlige egenskaber kort opsummeres som følger:

- Operationer udføres i en **single thread**, hvorfor samtlige operationer besidder **atomicity**.
- Data lagres og behandles **in-memory**, hvilket sikrer **høj hastighed** for alle operationer.
- Redis kan valgfrit lagre en **WAL**, hvilket muliggør hurtig **backup** og **gendannelse** af den seneste tilstand.
- Understøttelse af **forskellige datatyper** såsom Set, Hash, Bit og List giver høj **produktivitet**.
- Et **stort community** gør det muligt at udveksle erfaringer, problemstillinger og løsninger.
- Det er blevet **udviklet og driftet gennem lang tid**, hvilket resulterer i pålidelig **stabilitet**.

## Til selve sagen

### Forestil Dem følgende scenarie

Hvad hvis cachen i Deres tjeneste opfylder følgende to betingelser?

1. Hyppigt forespurgte data skal leveres til brugerne i deres nyeste tilstand, men opdateringerne er uregelmæssige, således at cachen må opdateres ofte.
2. Data opdateres ikke, men de samme cache-data tilgås og forespørges meget hyppigt.

Det første tilfælde kan illustreres ved realtidspopularitetsrangeringer i en webshop. Hvis disse rangeringer lagres i et sorted set i Redis, er det ineffektivt at læse fra Redis, hver gang en bruger tilgår forsiden.  
Det andet tilfælde vedrører valutakursdata: Selv om valutakurserne omtrentligt offentliggøres hvert tiende minut, forekommer de faktiske forespørgsler overordentlig hyppigt. Navnlig forespørges cachen særdeles ofte for KRW-USD, KRW-JPY og KRW-CNY.  
I sådanne tilfælde vil det være mere effektivt, hvis API-serveren opretholder en separat lokal cache og først forespørger Redis på ny for at opdatere den, når data ændres.

Hvordan kan en sådan adfærd da implementeres i en arkitektur bestående af database, Redis og API-server?

### Kan Redis PubSub ikke anvendes?

> Når cachen anvendes, kan man abonnere på en kanal, der giver besked om eventuelle opdateringer.

- I så fald skal der implementeres logik til afsendelse af beskeder ved hver opdatering.
- De ekstra operationer, som PubSub medfører, påvirker ydeevnen negativt.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Hvad hvis Redis selv registrerer ændringer?

> Hvad hvis man anvender Keyspace Notification til at modtage kommandonotifikationer for de pågældende keys?

- Dette indebærer det besværlige krav, at de keys og kommandoer, der anvendes til opdateringer, skal registreres og deles på forhånd.
- Eksempelvis kan en simpel `Set` udgøre opdateringskommandoen for én key, mens `LPush`, `RPush`, `SAdd` eller `SRem` udgør opdateringskommandoerne for en anden, hvilket øger kompleksiteten betydeligt.
- Dette forøger i væsentlig grad risikoen for misforståelser i kommunikationen samt menneskelige fejl i koden under udviklingsprocessen.

> Hvad hvis man anvender Keyevent Notification til at modtage notifikationer på kommandoniveau?

- Det er nødvendigt at abonnere på samtlige kommandoer, der anvendes til opdateringer, og de indkomne keys skal filtreres hensigtsmæssigt.
- Eksempelvis vil klienten sandsynligvis ikke have en lokal cache for en stor del af de keys, der modtages gennem `Del`.
- Dette kan føre til unødvendigt ressourceforbrug.

### Derfor er Invalidation Message nødvendig

#### Hvad er Invalidation Message?

Invalidation Messages er et koncept, der leveres som en del af Server Assisted Client-Side Cache, som blev introduceret fra Redis 6.0. En Invalidation Message formidles gennem følgende forløb:

1. Det antages, at ClientB allerede har læst en given key én gang.
2. ClientA tildeler denne key en ny værdi.
3. Redis registrerer ændringen og udsender en Invalidation Message til ClientB for at underrette den om, at den skal slette sin cache.
4. ClientB modtager denne besked og træffer den nødvendige foranstaltning.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Hvordan anvendes det?

#### Grundlæggende funktionsmåde

En klient, der er forbundet til Redis, udfører `CLIENT TRACKING ON REDIRECT <client-id>` for at modtage invalidation messages. Den klient, som skal modtage beskederne, abonnerer dernæst på `SUBSCRIBE __redis__:invalidate`.

#### default tracking

```shell
# klient 1
> SET a 100
```

```shell
# klient 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# klient 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # tracking
```

```shell
# klient 1
> SET a 200
```

```shell
# klient 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# klient 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# klient 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# klient 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# klient 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## Implementering

### Redigo + Ristretto

Med ovenstående forklaring alene kan det være uklart, hvorledes mekanismen rent faktisk skal anvendes i kode. Derfor vil vi først opsætte et enkelt eksempel ved brug af `redigo` og `ristretto`.

Først installeres de to afhængigheder:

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
		NumCounters: 1e7,     // antal nøgler, hvis frekvens skal spores (10M).
		MaxCost:     1 << 30, // maksimal omkostning for cache (1GB).
		BufferItems: 64,      // antal nøgler pr. Get-buffer.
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

Først oprettes en enkel `RedisClient`, som indeholder `ristretto` og `redigo`.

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

Koden er forholdsvis kompleks:

- Der oprettes en yderligere connection til tracking for at undgå, at PubSub forstyrrer andre operationer.
- ID'et for denne ekstra connection hentes, således at tracking på den connection, der forespørger data, omdirigeres dertil.
- Derefter abonneres der på invalidation messages.
- Koden til håndtering af abonnementet er noget kompleks. Eftersom `redigo` ikke selv parser invalidation messages, må det uparsede svar modtages og behandles manuelt.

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

Metoden `Get` forespørger først `ristretto` og henter kun værdien fra Redis, hvis den ikke forefindes lokalt.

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

Ovenstående kode kan anvendes til afprøvning. Ved testning vil det kunne konstateres, at værdien opdateres på ny, hver gang data ændres i Redis.

Denne fremgangsmåde er imidlertid for kompleks. Frem for alt er det ved skalering til et cluster uundgåeligt nødvendigt at aktivere tracking på samtlige masters eller replicas.

### Rueidis

Når vi anvender Go, råder vi over `rueidis`, som er den mest moderne og avancerede løsning. Vi vil derfor udarbejde kode, der anvender server assisted client-side cache i et Redis cluster-miljø ved hjælp af `rueidis`.

Først installeres afhængigheden:

- `github.com/redis/rueidis`

Derefter skrives koden til at forespørge data i Redis.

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

I `rueidis` er det tilstrækkeligt blot at kalde `DoCache` for at anvende client-side cache. Værdien tilføjes da til den lokale cache med en angivet levetid, og ved efterfølgende kald til `DoCache` hentes dataene fra den lokale cache. Selvsagt håndteres invalidation messages også korrekt.

### Hvorfor ikke redis-go?

`redis-go` understøtter beklageligvis ikke server assisted client-side cache via sit officielle API. Endvidere oprettes der en ny connection ved instantiering af PubSub uden noget API til direkte adgang til denne connection, hvorfor client ID ikke kan fremskaffes. Af denne grund blev det vurderet, at en sådan konfiguration ikke er mulig med `redis-go`, og biblioteket blev derfor fravalgt.

## En bemærkelsesværdig arkitektur

### Gennem client-side cache-strukturen

- Hvis data kan klargøres på forhånd, kan denne struktur minimere forespørgsler og trafik mod Redis og samtidig sikre, at de nyeste data altid stilles til rådighed.
- Dermed kan der etableres en form for CQRS-struktur, som i væsentlig grad forøger læseydelsen.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Hvor meget mere effektiv er løsningen blevet?

Eftersom denne struktur allerede anvendes i produktion, har jeg undersøgt den omtrentlige latency for to API'er. Det bedes forstået, at tallene kun kan gengives i meget abstrakt form.

1. Første API
   1. Ved første forespørgsel: i gennemsnit 14.63ms
   2. Ved efterfølgende forespørgsler: i gennemsnit 2.82ms
   3. Gennemsnitlig forskel: 10.98ms
2. Andet API
   1. Ved første forespørgsel: i gennemsnit 14.05ms
   2. Ved efterfølgende forespørgsler: i gennemsnit 1.60ms
   3. Gennemsnitlig forskel: 11.57ms

Der blev opnået en yderligere forbedring af latency på op til ca. 82 %.

Følgende forbedringer forventes at ligge til grund herfor:

- Udeladelse af netværkskommunikation mellem klienten og Redis samt besparelse af trafik.
- Reduktion i antallet af læsekommandoer, som Redis selv skal udføre.
  - Dette har ligeledes den effekt, at skriveydelsen forbedres.
- Minimering af parsing af Redis-protokollen.
  - Omkostningerne ved at parse Redis-protokollen er ikke ubetydelige; at kunne reducere dem udgør en væsentlig gevinst.

Imidlertid er alting et trade-off. For at opnå dette har vi som minimum måtte acceptere følgende to ulemper:

- Behov for implementering, drift og vedligeholdelse af komponenter til håndtering af client-side cache.
- Deraf følgende forøget CPU- og hukommelsesforbrug på klienten.

## Konklusion

Personligt har dette været en særdeles tilfredsstillende arkitekturkomponent, og både latency og belastningen på API-serveren har været bemærkelsesværdigt lave. Fremover vil det efter min vurdering være fordelagtigt at opbygge arkitekturer efter dette princip, når omstændighederne tillader det.
