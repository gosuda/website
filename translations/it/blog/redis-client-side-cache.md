---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Migliorare la reattività con una cache lato client di Redis
description: Miglioramento della reattività delle API tramite Redis Server Assisted Client Side Cache
language: it
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## Che cos'è Redis?

Credo che non ci siano molte persone che non conoscano Redis. Tuttavia, per riassumerne brevemente alcune caratteristiche prima di proseguire, si possono elencare come segue.

- Le operazioni vengono eseguite in un **thread singolo**, quindi tutte le operazioni godono di **atomicità**.
- I dati vengono memorizzati ed elaborati **in memoria (In-Memory)**, quindi tutte le operazioni sono **veloci**.
- Redis può salvare il **WAL** in base alle opzioni configurate, consentendo di eseguire rapidamente il **backup** e il **ripristino** dello stato più recente.
- Supporta **molteplici tipi** di dati come Set, Hash, Bit e List, offrendo un'elevata **produttività**.
- Dispone di una **community ampia**, grazie alla quale è possibile **condividere** e ricevere esperienze, problemi e soluzioni diverse.
- È **sviluppato e gestito da molto tempo**, il che garantisce una **stabilità** affidabile.

## Passiamo al tema principale

### Immaginate?

Che cosa succederebbe se la cache del vostro servizio soddisfacesse le seguenti due condizioni?

1. Quando è necessario fornire agli utenti dati frequentemente consultati nello stato più recente, ma gli aggiornamenti sono irregolari e la cache deve essere aggiornata di frequente
2. Quando i dati della cache non vengono aggiornati, ma vi si accede e li si consulta di frequente

Il primo caso può riguardare la classifica di popolarità in tempo reale di un centro commerciale online. Se la classifica di popolarità in tempo reale viene memorizzata come sorted set, leggerla in Redis ogni volta che un utente accede alla pagina principale risulta inefficiente.  
Il secondo caso riguarda i dati sui tassi di cambio: anche se i tassi vengono pubblicati indicativamente ogni 10 minuti, le consultazioni effettive avvengono con altissima frequenza. In particolare, la cache per won-dollaro, won-yen e won-yuan viene consultata molto spesso.  
In questi casi, sarebbe più efficiente un funzionamento in cui il server API disponga di una propria cache locale separata e, quando i dati cambiano, interroghi nuovamente Redis per aggiornarla.

Come si può realizzare questo comportamento nella struttura database - Redis - server API?

### Non si può fare con Redis PubSub?

> Quando si utilizza una cache, iscriviamoci a un canale che consenta di ricevere notifiche sugli aggiornamenti!

- È quindi necessario creare una logica che invii un messaggio al momento dell'aggiornamento.
- Le operazioni aggiuntive introdotte da PubSub influiscono sulle prestazioni.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### E se Redis rilevasse le modifiche?

> E se ricevessimo notifiche sui comandi relativi a una specifica chiave tramite Keyspace Notification?

- Occorre predefinire e condividere le chiavi e i comandi utilizzati per l'aggiornamento, con un onere non trascurabile.
- Ad esempio, per alcune chiavi il comando di aggiornamento è un semplice Set, mentre per altre lo sono LPush, RPush, SAdd o SRem, e così via, con una complessità crescente.
- Ciò aumenta notevolmente la probabilità di errori di comunicazione durante lo sviluppo e di errori umani nella scrittura del codice.

> E se ricevessimo notifiche per singolo comando tramite Keyevent Notification?

- È necessario sottoscriversi a tutti i comandi utilizzati per l'aggiornamento e occorre un filtraggio adeguato delle chiavi ricevute.
- Ad esempio, tra tutte le chiavi ricevute tramite Del, per alcune il client probabilmente non dispone di una cache locale.
- Ciò può portare a un inutile spreco di risorse.

### Quindi ci serve il messaggio di Invalidation!

#### Che cos'è un Invalidation Message?

Gli Invalidation Message sono un concetto fornito come parte della Server Assisted Client-Side Cache, introdotta a partire da Redis 6.0. Gli Invalidation Message vengono trasmessi secondo il seguente flusso.

1. Supponiamo che ClientB abbia già letto una volta la key.
2. ClientA imposta nuovamente la key.
3. Redis rileva la modifica e pubblica un Invalidation Message su ClientB, avvisandolo di eliminare la cache.
4. ClientB riceve il messaggio e adotta le misure appropriate.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Come si utilizza?

#### Struttura di base del funzionamento

Un client connesso a Redis esegue `CLIENT TRACKING ON REDIRECT <client-id>` per ricevere gli Invalidation Message. Il client che deve ricevere i messaggi si iscrive poi a `SUBSCRIBE __redis__:invalidate` per ricevere gli Invalidation Message.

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

## Implementazione! Implementazione! Implementazione!

### Redigo + Ristretto

Spiegarlo solo in questo modo rende poco chiaro come utilizzarlo effettivamente nel codice. Quindi, per semplicità, costruiamo prima un esempio con `redigo` e `ristretto`.

Per prima cosa installiamo le due dipendenze.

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
		NumCounters: 1e7,     // numero di chiavi di cui tracciare la frequenza (10M).
		MaxCost:     1 << 30, // costo massimo della cache (1GB).
		BufferItems: 64,      // numero di chiavi per buffer di Get.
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

Innanzitutto creiamo un `RedisClient` semplice che contiene ristretto e redigo.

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

Il codice è un po' complesso.

- Per eseguire il Tracking viene aperta un'ulteriore connessione. Questa scelta tiene conto del fatto che PubSub potrebbe interferire con le altre operazioni.
- Si ottiene l'ID della connessione aggiuntiva e si fa in modo che il Tracking della connessione che legge i dati venga reindirizzato verso di essa.
- Infine ci si iscrive agli Invalidation Message.
- La gestione della sottoscrizione è piuttosto complessa. Poiché redigo non effettua il parsing dei messaggi di invalidazione, occorre ricevere e gestire la risposta prima del parsing.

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

Il metodo `Get` consulta prima ristretto come mostrato sopra e, se non trova il valore, lo recupera da Redis.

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

Il codice di test è quello riportato sopra. Se lo eseguite, potrete verificare che il valore viene aggiornato ogni volta che i dati cambiano in Redis.

Tuttavia, questo approccio è troppo complesso. Soprattutto, per estendere la soluzione a un cluster è inevitabile attivare il Tracking su tutti i master o le repliche.

### Rueidis

Se si utilizza Go, disponiamo di `rueidis`, la libreria più moderna ed evoluta. Scriviamo un codice che utilizza la server assisted client side cache in un ambiente cluster Redis tramite rueidis.

Per prima cosa installiamo la dipendenza.

- `github.com/redis/rueidis`

Quindi scriviamo il codice che interroga i dati da Redis.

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

Per usare la client side cache con rueidis basta chiamare `DoCache`. Si può poi stabilire per quanto tempo mantenere i dati nella cache locale; chiamando nuovamente `DoCache` i dati vengono letti direttamente dalla cache locale. Naturalmente, anche i messaggi di invalidazione vengono gestiti correttamente.

### Perché non redis-go?

Purtroppo `redis-go` non supporta la server assisted client side cache tramite API ufficiali. Inoltre, quando crea una nuova connessione per PubSub, non offre un'API per accedervi direttamente, quindi non è possibile nemmeno conoscere il client ID. Per questo motivo abbiamo ritenuto che la configurazione con `redis-go` non fosse realizzabile e l'abbiamo esclusa.

## Che figata

### Attraverso la struttura della client side cache

- Per i dati che possono essere preparati in anticipo, questa struttura consente di minimizzare le query e il traffico verso Redis, fornendo sempre dati aggiornati.
- In questo modo si può realizzare una sorta di struttura CQRS, aumentando notevolmente le prestazioni di lettura.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Quanto è migliorata?

In realtà, stiamo già utilizzando questa struttura sul campo, quindi abbiamo misurato la latenza di base per due API. Vi chiediamo gentilmente di scusarci per la natura molto astratta di questi dati.

1. Prima API
   1. Alla prima consultazione: media 14,63 ms
   2. Consultazioni successive: media 2,82 ms
   3. Differenza media: 10,98 ms
2. Seconda API
   1. Alla prima consultazione: media 14,05 ms
   2. Consultazioni successive: media 1,60 ms
   3. Differenza media: 11,57 ms

Si è registrato un miglioramento della latenza fino all'82% circa!

Ci aspettiamo che siano stati ottenuti i seguenti miglioramenti.

- Eliminazione della comunicazione di rete tra client e Redis e riduzione del traffico
- Riduzione del numero di comandi di lettura che Redis stesso deve eseguire
  - Ciò ha anche l'effetto di migliorare le prestazioni di scrittura.
- Minimizzazione del parsing del protocollo Redis
  - Anche il parsing del protocollo Redis non ha un costo nullo. Ridurlo è un'opportunità importante.

Tuttavia, ogni scelta comporta dei compromessi. Per questo abbiamo sacrificato almeno i seguenti due aspetti.

- Necessità di implementare, gestire e mantenere gli elementi di gestione della client side cache
- Conseguente aumento dell'utilizzo di CPU e memoria da parte del client

## Conclusione

Personalmente ritengo che sia stato un componente architetturale soddisfacente, con una latenza molto contenuta e un carico molto ridotto sui server API. In futuro, se possibile, mi auguro di continuare a progettare le architetture secondo questa struttura.
