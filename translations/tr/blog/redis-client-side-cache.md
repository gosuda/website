---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Redis İstemci Tarafı Önbelleği ile Tepki Verme Hızını Artırma
description: Redis Server Assisted Client Side Cache Kullanılarak API Yanıt Verimliliğinin Artırılması
language: tr
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## Redis Nedir?

Redis'i tanımayan pek kimse olmadığını düşünüyorum. Yine de birkaç özelliğine kısaca değinip geçmek gerekirse, aşağıdaki şekilde özetlenebilir.

- **Tek iş parçacığı (single thread)** üzerinde işlemler gerçekleştirildiği için, tüm işlemler **atomikliğe** sahiptir.
- Veriler **In-Memory** olarak saklanır ve üzerinde işlem yapılır, bu nedenle tüm işlemler **hızlıdır**.
- Redis, seçeneklere bağlı olarak **WAL** kaydedebilir; bu sayede en güncel durumu hızlıca **yedekleyebilir** ve **geri yükleyebilir**.
- Set, Hash, Bit, List gibi **çeşitli veri tiplerini** desteklediği için yüksek **üretkenlik** sağlar.
- **Geniş bir topluluğa** sahiptir; bu sayede çeşitli deneyimleri, sorunları ve çözümleri **paylaşabilirsiniz**.
- **Uzun süredir geliştirilip işletilmekte** olduğu için güvenilir bir **kararlılığa** sahiptir.

## Şimdi Asıl Konuya Gelelim

### Bir Düşünün?

Hizmetinizdeki önbelleğin (cache) aşağıdaki iki koşula uyduğunu varsayalım.

1. Sık sorgulanan verilerin güncel durumunu kullanıcıya sunmanız gerekiyor, ancak güncellemeler düzensiz olduğu için önbelleği sık sık güncellemeniz gerektiğinde
2. Önbellek güncellenmiyor, ancak aynı önbellek verisine sık sık erişip sorgulamanız gerektiğinde

İlk durumun örneği olarak bir alışveriş sitesinin gerçek zamanlı popülerlik sıralamasını ele alabiliriz. Alışveriş sitesinin gerçek zamanlı popülerlik sıralamasını sorted set olarak sakladığımızda, kullanıcı ana sayfaya her eriştiğinde Redis'ten okumak verimsizdir.
İkinci durumda ise döviz kuru verileri söz konusudur. Kurlar yaklaşık 10 dakikalık periyotlarla ilan edilse de gerçek sorgular çok sık gerçekleşir. Özellikle Won-Dolar, Won-Yen ve Won-Yuan için önbellek çok sık sorgulanır.
Bu tür durumlarda API sunucusunun yerel olarak ayrı bir önbelleğe sahip olması ve veriler değiştiğinde Redis'i yeniden sorgulayarak güncellemesi daha verimli bir işleyiş olacaktır.

Peki, veritabanı - Redis - API sunucusu yapısında bu işleyişi nasıl uygulayabiliriz??

### Redis PubSub ile Olmaz mı?

> Önbelleği kullanırken, güncelleme durumunu alabileceğimiz bir kanala abone olalım!

- Bu durumda, güncelleme anında bir mesaj gönderen bir mantık oluşturmamız gerekir.
- PubSub'ın ek işlemleri eklenmesi performansı etkiler.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Peki Ya Redis Değişikliği Algılarsa?

> Keyspace Notification kullanarak ilgili anahtar için komut bildirimleri alırsak?

- Güncellemede kullanılan anahtarları ve komutları önceden kaydetmek ve paylaşmak zahmetlidir.
- Örneğin, bazı anahtarlar için basit Set güncelleme komutuyken, bazıları için LPush, ya da RPush veya SAdd ve SRem güncelleme komutları olabilir; bu da işleri karmaşıklaştırır.
- Bu durum, geliştirme sürecinde iletişim hatalarına ve kodlamada insan hatalarına yol açma olasılığını önemli ölçüde artırır.

> Keyevent Notification kullanarak komut bazında bildirim alırsak?

- Güncellemede kullanılan tüm komutlara abone olmak gerekir. Gelen anahtarlar için de uygun filtreleme gerekir.
- Örneğin, Del ile gelen tüm anahtarların bir kısmı için ilgili istemcinin yerel önbelleği olmayabilir.
- Bu da gereksiz kaynak israfına yol açabilir.

### O Zaman İhtiyacımız Olan Şey Invalidation Message!

#### Invalidation Message Nedir?

Invalidation Messages, Redis 6.0 ile eklenen Server Assisted Client-Side Cache kapsamında sunulan bir kavramdır. Invalidation Message şu akışla iletilir.

1. ClientB'nin bir key'i daha önce bir kez okuduğunu varsayalım.
2. ClientA ilgili key'i yeniden ayarlar.
3. Redis değişikliği algılar ve ClientB'ye bir Invalidation Message yayınlayarak önbelleği temizlemesini bildirir.
4. ClientB bu mesajı alır ve uygun bir işlem gerçekleştirir.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Nasıl Kullanılır?

#### Temel Çalışma Yapısı

Redis'e bağlı istemci `CLIENT TRACKING ON REDIRECT <client-id>` komutunu çalıştırarak invalidation message almasını sağlar. Ardından mesajları alması gereken istemci `SUBSCRIBE __redis__:invalidate` ile invalidation message'a abone olur.

#### Default Tracking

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

#### Broadcasting Tracking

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

## Uygulama! Uygulama! Uygulama!

### Redigo + Ristretto

Bunu yalnızca bu şekilde anlatmak, kodda gerçekten nasıl kullanılacağı konusunda belirsizlik bırakır. Bu nedenle önce `redigo` ve `ristretto` ile basit bir yapı oluşturalım.

Öncelikle iki bağımlılığı kuruyoruz.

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

Önce ristretto ve redigo'yu içeren bir `RedisClient` oluşturuyoruz.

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

Kod biraz karmaşık.

- Tracking için bir bağlantı daha açıyoruz. Bu, PubSub'ın diğer işlemleri engellemesi ihtimalini dikkate alan bir önlemdir.
- Eklenen bağlantının kimliğini sorgulayıp, verileri sorgulayacak bağlantıda Tracking'i bu bağlantıya yönlendiriyoruz (REDIRECT).
- Ardından invalidation message'a abone oluyoruz.
- Abonelik işlemini yöneten kod biraz karmaşıktır. redigo, geçersiz kılma mesajlarını ayrıştıramadığı için yanıtı ayrıştırmadan önce almak ve işlemek gerekir.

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

`Get` metodu, aşağıdaki gibi önce ristretto'yu sorgular, yoksa Redis'ten alır.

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

Test için kullanılacak kod yukarıdaki gibidir. Bir kez deneyin; Redis'teki veri her güncellendiğinde değerin yeniden alındığını görebilirsiniz.

Ancak bu yaklaşım çok karmaşıktır. Üstelik kümeye (cluster) ölçeklenebilmek için zorunlu olarak tüm master veya replica'larda Tracking'i etkinleştirmek gerekir.

### Rueidis

Go dilini kullandığımız sürece elimizde en modern ve gelişmiş olan `rueidis` bulunuyor. rueidis ile Redis cluster ortamında server assisted client side cache kullanan bir kod yazalım.

Öncelikle bağımlılığı kuruyoruz.

- `github.com/redis/rueidis`

Ardından Redis'ten veri sorgulayan kodu yazıyoruz.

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

rueidis'te client side cache kullanmak için yalnızca `DoCache` çağırmak yeterlidir. Yerel önbellekte verinin ne kadar tutulacağı gibi ayarlar, yerel önbelleğe eklenirken belirtilir; aynı şekilde `DoCache` tekrar çağrıldığında veri yerel önbellekten alınır. Tabii ki invalidation message'ları da düzgün şekilde işler.

### Neden redis-go Değil?

`redis-go`, maalesef resmi API ile server assisted client side cache desteği sunmuyor. Üstelik PubSub oluşturulurken yeni bir bağlantı açılıyor ve bu bağlantıya doğrudan erişen bir API bulunmadığı için client id'yi de öğrenmek mümkün değil. Bu nedenle `redis-go` ile yapılandırmanın mümkün olmadığına karar verdik ve bu seçeneği geçtik.

## Ne Kadar Şık

### Client Side Cache Yapısı Sayesinde

- Önceden hazırlanabilecek veriler için bu yapı sayesinde Redis'e yönelik sorgu ve trafik en aza indirilebilir ve her zaman güncel veri sunulabilir.
- Bu sayede bir tür CQRS yapısı oluşturularak okuma performansı önemli ölçüde artırılabilir.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Ne Kadar Daha Şık Hale Geldi?

Gerçekte sahada tam da bu yapıyla kullanım olduğu için iki API için kısa bir gecikme (latency) süresi incelemesi yaptık. Yalnızca çok soyut bir biçimde paylaşabildiğimiz için anlayışınızı rica ederiz.

1. Birinci API
   1. İlk sorgulamada: ortalama 14.63ms
   2. Sonraki sorgulamalarda: ortalama 2.82ms
   3. Ortalama fark: 10.98ms
2. İkinci API
   1. İlk sorgulamada: ortalama 14.05ms
   2. Sonraki sorgulamalarda: ortalama 1.60ms
   3. Ortalama fark: 11.57ms

En fazla yaklaşık %82 oranında ek gecikme iyileşmesi sağlandı!

Muhtemelen aşağıdaki iyileştirmeler gerçekleşmiştir:

- İstemci ile Redis arasındaki ağ iletişimi sürecinin atlanması ve trafik tasarrufu
- Redis'in kendisinin gerçekleştirmesi gereken okuma komutu sayısının azalması
  - Bu, yazma performansını da artırma etkisine sahiptir.
- Redis protokolünün ayrıştırılmasının (parsing) en aza indirilmesi
  - Redis protokolünü ayrıştırmanın maliyeti de sıfır değildir. Bunu azaltabilmek büyük bir fırsattır.

Ancak her şey bir ödünleşimdir (trade-off). Bunun için en azından aşağıdaki iki noktadan fedakârlık ettik:

- Client side cache yönetim unsurlarının uygulanması, işletilmesi ve bakımına duyulan ihtiyaç
- Bunun sonucunda istemcinin CPU ve bellek kullanımında artış

## Sonuç

Kişisel olarak tatmin edici bir mimari bileşen oldu; gecikme ve API sunucusu üzerindeki yük de oldukça düşük kaldı. Mümkün olduğunda bundan sonra da bu yapıyla mimari tasarlanmasının iyi olacağını düşünüyorum.
