---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Zwiększanie responsywności za pomocą Redis Client-Side Cache
description: Zwiększanie responsywności API z wykorzystaniem Redis Server Assisted Client Side Cache
language: pl
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Niewiele osób nie zna systemu Redis. Niemniej jednak, aby pokrótce przywołać jego kluczowe właściwości, można je podsumować w następujący sposób:

- Operacje wykonywane są w **pojedynczym wątku (single thread)**, co zapewnia **atomowość** każdej operacji.
- Dane są przechowywane i przetwarzane w pamięci **In-Memory**, dzięki czemu wszystkie operacje są **szybkie**.
- W zależności od konfiguracji Redis może zapisywać **WAL**, co umożliwia szybkie tworzenie **kopii zapasowych** oraz **odtwarzanie** najnowszego stanu.
- Obsługuje **różnorodne typy danych**, takie jak Set, Hash, Bit, List i inne, zapewniając wysoką **produktywność**.
- Dysponuje **rozległą społecznością**, dzięki czemu można korzystać z licznych doświadczeń, analiz problemów oraz **udostępnianych rozwiązań**.
- Jest **rozwijany i eksploatowany od długiego czasu**, co przekłada się na godną zaufania **stabilność**.

## Przejdźmy do sedna

### Proszę sobie wyobrazić

Co się stanie, jeżeli warstwa cache Państwa usługi spełnia następujące dwa warunki?

1. Gdy często odpytywane dane muszą być dostarczane użytkownikom w najnowszym stanie, lecz ich aktualizacje następują nieregularnie, co wymusza częste odświeżanie cache.
2. Gdy dane nie podlegają częstym aktualizacjom, lecz te same wpisy cache są bardzo często odczytywane.

W pierwszym przypadku można rozważyć ranking popularności w czasie rzeczywistym w sklepie internetowym. Jeżeli taki ranking jest przechowywany jako `sorted set`, odczytywanie go z Redis przy każdym wejściu użytkownika na stronę główną jest nieefektywne.  
W drugim przypadku można wskazać dane o kursach walut: nawet jeżeli są one publikowane mniej więcej co 10 minut, rzeczywiste odczyty występują niezwykle często. W szczególności zapytania dotyczące kursów KRW-USD, KRW-JPY oraz KRW-CNY kierowane są do cache z ogromną częstotliwością.  
W takich przypadkach bardziej efektywnym rozwiązaniem jest utrzymywanie przez serwer API odrębnego lokalnego cache i ponowne odpytywanie Redis w celu jego odświeżenia dopiero wtedy, gdy dane ulegną zmianie.

W jaki sposób zatem można zaimplementować takie zachowanie w architekturze database - Redis - serwer API?

### Czy Redis PubSub nie wystarczy?

> Podczas korzystania z cache zasubskrybujmy kanał informujący o aktualizacjach!

- Wymaga to jednak stworzenia dodatkowej logiki odpowiedzialnej za wysyłanie komunikatów podczas aktualizacji.
- Dodatkowe operacje wynikające z mechanizmu PubSub wpływają na wydajność systemu.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### A gdyby to Redis wykrywał zmiany?

> Co jeśli wykorzystamy Keyspace Notification, aby otrzymywać powiadomienia o poleceniach dotyczących danego klucza?

- Istnieje uciążliwa konieczność wcześniejszego przechowywania i współdzielenia kluczy oraz poleceń używanych do ich aktualizacji.
- Przykładowo dla jednych kluczy poleceniem aktualizującym jest zwykłe `Set`, a dla innych `LPush`, `RPush`, `SAdd` bądź `SRem`, co prowadzi do znacznego wzrostu złożoności.
- Znacząco zwiększa to ryzyko nieporozumień komunikacyjnych w procesie wytwórczym oraz błędów ludzkich podczas programowania.

> Co jeśli wykorzystamy Keyevent Notification, aby otrzymywać powiadomienia w ujęciu poszczególnych poleceń?

- Konieczne jest subskrybowanie wszystkich poleceń wykorzystywanych do aktualizacji oraz odpowiednie filtrowanie napływających kluczy.
- Przykładowo w przypadku części kluczy zgłaszanych przez polecenie `Del` dany klient z dużym prawdopodobieństwem w ogóle nie posiada ich w lokalnym cache.
- Może to prowadzić do niepotrzebnego marnowania zasobów.

### Dlatego niezbędny jest Invalidation Message!

#### Czym jest Invalidation Message?

Invalidation Messages to koncepcja wprowadzona jako część mechanizmu Server Assisted Client-Side Cache, dostępnego od wersji Redis 6.0. Przepływ komunikatu Invalidation Message przebiega w następujący sposób:

1. Zakładamy, że ClientB dokonał już uprzednio odczytu danego `key`.
2. ClientA nadaje temu `key` nową wartość.
3. Redis wykrywa zmianę i publikuje Invalidation Message do ClientB, informując go o konieczności usunięcia wpisu z cache.
4. ClientB odbiera ten komunikat i podejmuje odpowiednie działania.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### W jaki sposób się z tego korzysta

#### Podstawowa struktura działania

Klient połączony z Redis wykonuje polecenie `CLIENT TRACKING ON REDIRECT <client-id>`, aby uruchomić przekazywanie komunikatów invalidation message. Następnie klient, który ma odbierać te komunikaty, wykonuje polecenie `SUBSCRIBE __redis__:invalidate`.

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

## Implementacja! Implementacja! Implementacja!

### Redigo + Ristretto

Sam opis teoretyczny może pozostawiać wątpliwości co do sposobu faktycznego użycia tego mechanizmu w kodzie. Dlatego na początek przygotujemy prostą konfigurację z wykorzystaniem bibliotek `redigo` oraz `ristretto`.

Najpierw instalujemy obie zależności:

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
		NumCounters: 1e7,     // liczba kluczy do śledzenia częstotliwości (10M).
		MaxCost:     1 << 30, // maksymalny koszt cache (1GB).
		BufferItems: 64,      // liczba kluczy na bufor Get.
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

Najpierw tworzymy prostą strukturę `RedisClient`, która zawiera instancje ristretto oraz redigo.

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

Przedstawiony kod jest nieco złożony:

- W celu realizacji mechanizmu Tracking nawiązywane jest dodatkowe połączenie. Jest to zabieg mający zapobiec zakłócaniu innych operacji przez PubSub.
- Pobierany jest identyfikator dodatkowego połączenia, a następnie w połączeniu służącym do odczytu danych włączane jest przekierowanie mechanizmu Tracking do tego połączenia.
- Następnie dokonywana jest subskrypcja komunikatów invalidation message.
- Kod obsługujący subskrypcję jest nieco rozbudowany. Ponieważ biblioteka redigo nie parsuje komunikatów unieważniających, konieczne jest odebranie odpowiedzi przed jej sparsowaniem i jej ręczna obsługa.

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

Metoda `Get` w pierwszej kolejności sprawdza zawartość ristretto, a w przypadku braku wpisu pobiera dane z Redis.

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

Powyżej znajduje się kod testowy. Po jego uruchomieniu można zaobserwować, że za każdym razem, gdy dane w Redis ulegną aktualizacji, pobierana jest ich nowa wartość.

Rozwiązanie to jest jednak nadmiernie złożone. Przede wszystkim w celu skalowania w środowisku klastrowym nieuchronnie wymaga aktywacji mechanizmu Tracking na wszystkich węzłach master bądź replica.

### Rueidis

Korzystając z języka Go, dysponujemy najbardziej nowoczesną i zaawansowaną biblioteką `rueidis`. Poniżej przedstawiamy kod wykorzystujący server assisted client side cache w środowisku klastra Redis przy użyciu rueidis.

Najpierw instalujemy zależność:

- `github.com/redis/rueidis`

Następnie tworzymy kod odczytujący dane z Redis:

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

Aby skorzystać z client side cache w rueidis, wystarczy wywołać metodę `DoCache`. Powoduje ona zapisanie danych w lokalnym cache wraz z określonym czasem ich przechowywania, a kolejne wywołanie `DoCache` pobiera dane bezpośrednio z lokalnego cache. Oczywiście komunikaty unieważniające są również obsługiwane w sposób prawidłowy.

### Dlaczego nie redis-go?

Biblioteka `redis-go` niestety nie obsługuje server assisted client side cache w ramach swojego oficjalnego API. Co więcej, podczas tworzenia PubSub otwiera ona nowe połączenie, nie udostępniając żadnego API umożliwiającego bezpośredni dostęp do tego połączenia, przez co nie można nawet uzyskać client id. Z tego względu uznaliśmy, że konfiguracja tego mechanizmu w `redis-go` jest niemożliwa, i zrezygnowaliśmy z jej użycia.

## Wyjątkowo atrakcyjne rozwiązanie

### Dzięki architekturze client side cache

- W przypadku danych, które można przygotować z wyprzedzeniem, architektura ta pozwala zminimalizować liczbę zapytań oraz ruch kierowany do Redis, zapewniając jednocześnie dostęp do zawsze aktualnych danych.
- Umożliwia to zbudowanie swoistej architektury CQRS i radykalne zwiększenie wydajności odczytu.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### W jakim stopniu stało się jeszcze bardziej atrakcyjne?

Ponieważ rozwiązanie to jest faktycznie wykorzystywane w środowisku produkcyjnym, zmierzyliśmy podstawowe opóźnienia (latency) dla dwóch punktów końcowych API. Prosimy o wyrozumiałość, iż dane te możemy przedstawić wyłącznie w bardzo ogólnej formie.

1. Pierwsze API
   1. Pierwszy odczyt: średnio 14.63ms
   2. Kolejne odczyty: średnio 2.82ms
   3. Średnia różnica: 10.98ms
2. Drugie API
   1. Pierwszy odczyt: średnio 14.05ms
   2. Kolejne odczyty: średnio 1.60ms
   3. Średnia różnica: 11.57ms

Uzyskaliśmy dodatkową poprawę opóźnień (latency) sięgającą nawet 82%!

Oczekujemy, że przełożyło się to na następujące usprawnienia:

- Pominięcie komunikacji sieciowej między klientem a Redis oraz oszczędność ruchu sieciowego
- Zmniejszenie liczby poleceń odczytu wykonywanych przez samego Redis
  - Przekłada się to również na poprawę wydajności zapisu.
- Zminimalizowanie parsowania protokołu Redis
  - Koszt parsowania protokołu Redis nie jest zerowy. Jego ograniczenie stanowi istotną korzyść.

Jednakże wszystko wiąże się z pewnym kompromisem (trade-off). W zamian musieliśmy ponieść co najmniej dwa poniższe koszty:

- Konieczność implementacji, eksploatacji oraz utrzymania komponentów zarządzających client side cache
- Wynikający z tego wzrost zużycia CPU oraz pamięci przez klienta

## Podsumowanie

Z mojego punktu widzenia był to satysfakcjonujący element architektury, a zarówno opóźnienia (latency), jak i obciążenie serwera API okazały się niezwykle niskie. Uważam, że w przyszłości, o ile będzie to możliwe, warto projektować architekturę w oparciu o takie rozwiązanie.
