---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Verbesserung der Reaktionsfähigkeit durch Redis Client-Side Cache
description: Steigerung der API-Reaktionsfähigkeit mittels Redis Server Assisted Client Side Cache
language: de
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## Was ist Redis?

Es dürfte kaum jemanden geben, dem Redis nicht bekannt ist. Dennoch lassen sich die wesentlichen Eigenschaften kurz in den folgenden Punkten zusammenfassen.

- Die Operationen werden in einem **Single-Thread** ausgeführt, wodurch sämtliche Operationen **Atomizität** aufweisen.
- Die Daten werden **In-Memory** gespeichert und verarbeitet, sodass alle Operationen mit **hoher Geschwindigkeit** ablaufen.
- Redis kann optional ein **WAL** speichern, was ein schnelles **Backup** sowie eine rasche **Wiederherstellung** des aktuellen Zustands ermöglicht.
- Durch die Unterstützung **verschiedener Datentypen** wie Set, Hash, Bit und List wird eine hohe **Produktivität** erzielt.
- Eine **große Community** ermöglicht den **Austausch** vielfältiger Erfahrungen, Problemstellungen und Lösungsansätze.
- Aufgrund einer **langjährigen Entwicklung und eines dauerhaften Betriebs** bietet das System eine verlässliche **Stabilität**.

## Nun zum eigentlichen Thema

### Stellen Sie sich vor:

Wie würde es sich verhalten, wenn der Cache Ihres Dienstes den folgenden zwei Bedingungen entspräche?

1. Häufig abgefragte Daten müssen den Nutzern im aktuellsten Zustand bereitgestellt werden, wobei unregelmäßige Aktualisierungen häufige Cache-Aktualisierungen erfordern.
2. Es erfolgen zwar keine Aktualisierungen, doch dieselben Cache-Daten werden äußerst häufig abgerufen.

Als erstes Fallbeispiel lässt sich eine Echtzeit-Beliebtheitsrangliste eines Online-Shops anführen. Wenn diese Echtzeit-Rangliste als Sorted Set in Redis gespeichert wird, ist es ineffizient, sie bei jedem Aufruf der Hauptseite durch einen Nutzer direkt aus Redis zu lesen.  
Das zweite Fallbeispiel betrifft Wechselkursdaten: Selbst wenn diese etwa im Zehn-Minuten-Takt veröffentlicht werden, erfolgen die tatsächlichen Abfragen extrem häufig. Insbesondere für die Währungspaare Won-Dollar, Won-Yen und Won-Yuan wird der Cache äußerst frequentiert abgefragt.  
In derartigen Fällen ist es effizienter, wenn der API-Server über einen separaten lokalen Cache verfügt und die Daten erst bei einer Änderung erneut aus Redis abruft und aktualisiert.

Wie lässt sich ein solches Verhalten in einer Architektur aus Datenbank - Redis - API-Server realisieren?

### Funktioniert das nicht mit Redis PubSub?

> Abonnieren wir bei der Verwendung des Cache einen Channel, über den Aktualisierungen gemeldet werden!

- In diesem Fall muss eine zusätzliche Logik implementiert werden, die bei jeder Aktualisierung eine Nachricht versendet.
- Da durch PubSub zusätzliche Operationen anfallen, wirkt sich dies nachteilig auf die Performance aus.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Und wenn Redis die Änderungen selbst erkennt?

> Wie wäre es, mithilfe von Keyspace Notification Benachrichtigungen über Befehle für den betreffenden Key zu erhalten?

- Es entsteht der Aufwand, sämtliche für Aktualisierungen verwendeten Keys und Befehle im Voraus zu erfassen und gemeinsam zu verwalten.
- So wird es schnell unübersichtlich, wenn für einen Key ein einfaches `Set` als Aktualisierungsbefehl dient, für einen anderen jedoch `LPush`, `RPush`, `SAdd` oder `SRem`.
- Dadurch steigt das Risiko von Missverständnissen in der Kommunikation sowie von menschlichen Fehlern bei der Implementierung erheblich.

> Wie wäre es, mithilfe von Keyevent Notification Benachrichtigungen auf Befehlsebene zu erhalten?

- Hierfür müssen sämtliche Befehle abonniert werden, die zu einer Aktualisierung führen können. Zudem ist eine geeignete Filterung der eingehenden Keys erforderlich.
- Beispielsweise ist es sehr wahrscheinlich, dass ein Client für einen Teil der per `Del` gemeldeten Keys gar keinen lokalen Cache besitzt.
- Dies kann zu einer unnötigen Verschwendung von Ressourcen führen.

### Deshalb wird die Invalidation Message benötigt!

#### Was ist eine Invalidation Message?

Invalidation Messages sind ein Konzept, das im Rahmen des ab Redis 6.0 eingeführten Server Assisted Client-Side Cache bereitgestellt wird. Eine Invalidation Message wird nach dem folgenden Ablauf übermittelt.

1. Es wird angenommen, dass ClientB einen Key bereits einmal gelesen hat.
2. ClientA setzt diesen Key neu.
3. Redis erkennt die Änderung und veröffentlicht eine Invalidation Message an ClientB, um ClientB anzuweisen, den entsprechenden Eintrag aus dem Cache zu entfernen.
4. ClientB empfängt die Nachricht und ergreift die geeigneten Maßnahmen.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Wie wird sie verwendet?

#### Grundlegende Funktionsstruktur

Ein mit Redis verbundener Client führt `CLIENT TRACKING ON REDIRECT <client-id>` aus, um Invalidation Messages zu empfangen. Der Client, der die Nachrichten entgegennehmen soll, abonniert diese mittels `SUBSCRIBE __redis__:invalidate`.

#### default tracking

```shell
# Client 1
> SET a 100
```

```shell
# Client 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# Client 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # Tracking
```

```shell
# Client 1
> SET a 200
```

```shell
# Client 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# Client 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# Client 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# Client 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# Client 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## Implementierung! Implementierung! Implementierung!

### Redigo + Ristretto

Anhand der bloßen Beschreibung bleibt noch unklar, wie dies tatsächlich im Code einzusetzen ist. Daher soll zunächst eine einfache Umsetzung mit `redigo` und `ristretto` erfolgen.

Zunächst werden die beiden Abhängigkeiten installiert.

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
		NumCounters: 1e7,     // Anzahl der Keys, deren Zugriffshäufigkeit verfolgt wird (10M).
		MaxCost:     1 << 30, // Maximale Kosten des Cache (1GB).
		BufferItems: 64,      // Anzahl der Keys pro Get-Puffer.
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

Zunächst wird ein einfacher `RedisClient` erstellt, der Ristretto und Redigo kapselt.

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

Der Code ist etwas komplex.

- Für das Tracking wird eine zusätzliche Verbindung aufgebaut. Dies geschieht in der Erwägung, dass PubSub andere Operationen beeinträchtigen könnte.
- Die ID der zusätzlichen Verbindung wird abgefragt, sodass die Verbindung für Datenabfragen ihr Tracking an diese Verbindung umleitet (`Redirect`).
- Anschließend wird die Invalidation Message abonniert.
- Die Verarbeitung des Abonnements gestaltet sich etwas aufwendig. Da Redigo Invalidation Messages nicht automatisch parsen kann, muss die Antwort vor dem Parsen entgegengenommen und manuell verarbeitet werden.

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

Die Methode `Get` fragt zunächst Ristretto ab und holt den Wert erst dann aus Redis, wenn er im lokalen Cache nicht vorhanden ist.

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

Der obige Code dient dem Testen der Implementierung. Bei einem Test lässt sich beobachten, dass der Wert jedes Mal neu aktualisiert wird, sobald die Daten in Redis geändert werden.

Allerdings ist dieser Ansatz übermäßig komplex. Vor allem muss für die Skalierung auf ein Cluster zwangsläufig das Tracking auf allen Master- oder Replica-Knoten aktiviert werden.

### Rueidis

Bei der Verwendung der Sprache Go steht uns mit `rueidis` die modernste und am weitesten entwickelte Bibliothek zur Verfügung. Im Folgenden wird Code erstellt, der den Server Assisted Client-Side Cache mit `rueidis` in einer Redis-Cluster-Umgebung nutzt.

Zunächst wird die Abhängigkeit installiert.

- `github.com/redis/rueidis`

Anschließend wird der Code für den Datenabruf aus Redis geschrieben.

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

Um den Client-Side Cache in `rueidis` zu verwenden, genügt der Aufruf von `DoCache`. Dabei wird der Eintrag zusammen mit der gewünschten Verweildauer im lokalen Cache abgelegt; ein erneuter Aufruf von `DoCache` liest die Daten direkt aus dem lokalen Cache. Selbstverständlich werden auch Invalidation Messages ordnungsgemäß verarbeitet.

### Warum nicht redis-go?

`redis-go` unterstützt den Server Assisted Client-Side Cache bedauerlicherweise nicht über seine offizielle API. Darüber hinaus erzeugt die Bibliothek beim Erstellen eines PubSub eine neue Verbindung, ohne eine API für den direkten Zugriff auf diese Verbindung bereitzustellen, sodass auch die Client-ID nicht ermittelt werden kann. Aus diesem Grund wurde `redis-go` als für diese Umsetzung ungeeignet eingestuft und verworfen.

## Äußerst elegant

### Durch die Client-Side-Cache-Architektur

- Sofern es sich um Daten handelt, die im Voraus vorbereitet werden können, lassen sich mithilfe dieser Architektur Anfragen und Datenverkehr gegenüber Redis minimieren, während dennoch stets aktuelle Daten bereitgestellt werden.
- Dadurch lässt sich eine Art CQRS-Architektur etablieren, mit der die Leseperformance drastisch gesteigert werden kann.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Um wie viel eleganter wurde es?

Da diese Architektur bereits produktiv im Einsatz ist, wurden die Latenzwerte für zwei APIs kurz untersucht. Ich bitte um Verständnis dafür, dass diese Angaben hier nur in sehr abstrahierter Form dargestellt werden können.

1. Erste API
   1. Bei der initialen Abfrage: durchschnittlich 14,63 ms
   2. Bei nachfolgenden Abfragen: durchschnittlich 2,82 ms
   3. Durchschnittliche Differenz: 10,98 ms
2. Zweite API
   1. Bei der initialen Abfrage: durchschnittlich 14,05 ms
   2. Bei nachfolgenden Abfragen: durchschnittlich 1,60 ms
   3. Durchschnittliche Differenz: 11,57 ms

Es zeigte sich eine zusätzliche Latenzverbesserung von bis zu rund 82 %!

Es wird angenommen, dass dies unter anderem auf folgende Verbesserungen zurückzuführen ist.

- Wegfall der Netzwerkkommunikation zwischen Client und Redis sowie Einsparung von Datenverkehr
- Reduzierung der Anzahl der Lesebefehle, die Redis selbst ausführen muss
  - Dies wirkt sich zugleich positiv auf die Schreibperformance aus.
- Minimierung des Parsens des Redis-Protokolls
  - Auch das Parsen des Redis-Protokolls verursacht nicht zu vernachlässigende Kosten. Dessen Reduzierung stellt eine erhebliche Chance dar.

Allerdings ist jede architektonische Entscheidung mit einem Trade-off verbunden. Dafür wurden mindestens die folgenden beiden Nachteile in Kauf genommen.

- Erforderliche Implementierung sowie fortlaufender Betrieb und Wartung der Komponenten zur Verwaltung des Client-Side Cache
- Dadurch bedingter erhöhter CPU- und Speicherverbrauch auf Client-Seite

## Fazit

Persönlich erwies sich dies als eine sehr zufriedenstellende Architekturkomponente, bei der sowohl die Latenz als auch die Belastung des API-Servers äußerst gering ausfielen. Sofern die Rahmenbedingungen es zulassen, halte ich es für erstrebenswert, künftige Architekturen ebenfalls in dieser Form zu gestalten.
