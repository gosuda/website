---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Améliorer la réactivité avec le client-side cache de Redis
description: Amélioration de la réactivité des API à l'aide du Redis Server Assisted Client Side Cache
language: fr
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Il est probable que rares soient les personnes qui ignorent ce qu'est Redis. Néanmoins, afin d'en rappeler brièvement quelques caractéristiques essentielles, celles-ci peuvent être résumées comme suit :

- Les opérations s'exécutent dans un **single thread**, de sorte que toute opération jouit de l'**atomicité**.
- Les données sont stockées et traitées **in-memory**, ce qui confère à l'ensemble des opérations une grande **rapidité**.
- Selon sa configuration, Redis peut enregistrer un **WAL**, permettant de **sauvegarder** et de **restaurer** rapidement l'état le plus récent.
- Il prend en charge **divers types** tels que Set, Hash, Bit et List, offrant ainsi une **productivité** élevée.
- Il bénéficie d'une **vaste communauté**, grâce à laquelle il est possible de **partager** des expériences variées, des problématiques ainsi que leurs résolutions.
- Il est **développé et exploité depuis longtemps**, ce qui lui confère une **stabilité** éprouvée et digne de confiance.

## Venons-en à l'essentiel

### Imaginez un instant ?

Que se passerait-il si le cache de votre service répondait aux deux conditions suivantes ?

1. Lorsque des données fréquemment consultées doivent être fournies à l'utilisateur dans leur état le plus récent, mais que leur mise à jour s'effectue de manière irrégulière et impose des rafraîchissements fréquents du cache.
2. Lorsque les données ne sont pas mises à jour, mais que les mêmes entrées de cache doivent être sollicitées et consultées très fréquemment.

Dans le premier cas, on peut envisager le classement en temps réel des articles populaires d'une boutique en ligne. Si ce classement en temps réel est stocké dans un sorted set, le lire depuis Redis à chaque accès d'un utilisateur à la page principale s'avère inefficace.  
Dans le second cas, s'agissant des données de taux de change, bien qu'elles soient publiées approximativement toutes les 10 minutes, leur consultation effective se produit à une fréquence très élevée. En particulier, les taux won-dollar, won-yen et won-yuan font l'objet de consultations extrêmement fréquentes dans le cache.  
Dans de telles situations, il est plus efficace que le serveur API conserve un cache distinct en local et qu'il interroge de nouveau Redis pour le mettre à jour lorsque les données changent.

Dès lors, comment mettre en œuvre ce comportement dans une architecture base de données, Redis et serveur API ?

### Ne peut-on pas utiliser Redis PubSub ?

> Lorsque l'on utilise un cache, abonnons-nous à un channel permettant de recevoir les notifications de mise à jour !

- Il devient alors nécessaire de mettre en place une logique chargée d'émettre un message à chaque mise à jour.
- L'ajout des opérations induites par PubSub exerce un impact sur les performances.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Et si Redis détectait lui-même les modifications ?

> Et si l'on utilisait Keyspace Notification pour recevoir des notifications de commandes portant sur la clé concernée ?

- Cela entraîne la contrainte fastidieuse d'enregistrer et de partager au préalable les clés et les commandes utilisées pour la mise à jour.
- Par exemple, la situation se complexifie lorsqu'une simple commande Set sert à la mise à jour pour une clé donnée, tandis que LPush, RPush, SAdd ou SRem assurent cette fonction pour d'autres clés.
- Cela accroît considérablement le risque de malentendus de communication durant le développement ainsi que d'erreurs humaines lors du codage.

> Et si l'on utilisait Keyevent Notification pour recevoir des notifications par commande ?

- Il est nécessaire de s'abonner à l'ensemble des commandes utilisées pour la mise à jour. Il convient ensuite d'appliquer un filtrage approprié sur les clés reçues.
- Par exemple, pour une partie des clés reçues via Del, il est fort probable que le client concerné ne dispose d'aucun cache local.
- Cela peut conduire à un gaspillage inutile de ressources.

### D'où la nécessité de l'Invalidation Message !

#### Qu'est-ce que l'Invalidation Message ?

Les Invalidation Messages constituent un concept introduit à partir de Redis 6.0 dans le cadre du Server Assisted Client-Side Cache. Un Invalidation Message suit le cheminement suivant :

1. On suppose que ClientB a déjà lu la clé une première fois.
2. ClientA définit une nouvelle valeur pour cette clé.
3. Redis détecte la modification et publie un Invalidation Message à destination de ClientB afin de lui notifier d'effacer son cache.
4. ClientB reçoit ce message et prend les mesures appropriées.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Comment l'utiliser ?

#### Structure de fonctionnement de base

Un client connecté à Redis exécute `CLIENT TRACKING ON REDIRECT <client-id>` afin de recevoir les invalidation messages. Ensuite, le client destiné à recevoir ces messages exécute `SUBSCRIBE __redis__:invalidate` pour s'y abonner.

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

## Implémentation ! Implémentation ! Implémentation !

### Redigo + Ristretto

Une explication purement théorique rend difficile de saisir précisément la manière d'employer ce mécanisme dans du code réel. Nous allons donc commencer par une configuration simple reposant sur `redigo` et `ristretto`.

Commençons par installer les deux dépendances suivantes :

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
		NumCounters: 1e7,     // nombre de clés dont la fréquence est suivie (10M).
		MaxCost:     1 << 30, // coût maximal du cache (1GB).
		BufferItems: 64,      // nombre de clés par buffer Get.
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

Créons tout d'abord simplement un `RedisClient` intégrant ristretto et redigo.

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

Ce code présente une certaine complexité :

- Une connexion supplémentaire est établie pour assurer le tracking. Cette mesure vise à éviter que PubSub n'interfère avec les autres opérations.
- L'identifiant de cette connexion additionnelle est récupéré afin de rediriger le tracking de la connexion chargée de lire les données vers cette dernière.
- Ensuite, un abonnement est souscrit pour recevoir les invalidation messages.
- Le code traitant l'abonnement est relativement complexe. Étant donné que redigo ne prend pas en charge le parsing des messages d'invalidation, il convient de récupérer la réponse brute avant parsing afin de la traiter.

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

La méthode `Get` procède comme suit : elle interroge d'abord ristretto et, en cas d'absence, récupère la donnée depuis Redis.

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

Le code de test correspond à l'exemple ci-dessus. Si vous l'exécutez, vous pourrez constater que la valeur est actualisée à chaque modification des données dans Redis.

Toutefois, cette approche demeure excessivement complexe. Par-dessus tout, afin d'assurer l'extension à un cluster, il devient inévitable d'activer le tracking sur l'ensemble des nœuds master ou replica.

### Rueidis

Dès lors que l'on utilise le langage Go, nous disposons de `rueidis`, la bibliothèque la plus moderne et la plus avancée. Rédigeons un code mettant en œuvre le server assisted client side cache dans un environnement de cluster Redis à l'aide de rueidis.

Commençons par installer la dépendance :

- `github.com/redis/rueidis`

Écrivons ensuite le code permettant de consulter les données dans Redis.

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

Avec rueidis, il suffit d'appeler `DoCache` pour exploiter le client side cache. La donnée est ainsi ajoutée au cache local avec la durée de conservation spécifiée, puis tout appel ultérieur identique à `DoCache` la récupère directement depuis ce cache local. Naturellement, les messages d'invalidation sont également traités correctement.

### Pourquoi pas redis-go ?

Malheureusement, `redis-go` ne prend pas en charge le server assisted client side cache dans son API officielle. De plus, lorsqu'un objet PubSub est créé, il établit une nouvelle connexion sans exposer d'API permettant d'y accéder directement, ce qui empêche même de connaître le client id. Par conséquent, il a été jugé impossible de mettre en place cette configuration avec `redis-go`, et cette option a été écartée.

## Remarquable !

### Grâce à l'architecture de client side cache

- S'il s'agit de données pouvant être préparées à l'avance, cette architecture permet de minimiser les requêtes et le trafic vers Redis tout en fournissant en permanence les données les plus récentes.
- Elle permet ainsi de constituer une forme d'architecture CQRS capable d'améliorer considérablement les performances en lecture.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### À quel point est-ce plus performant ?

Étant donné que cette architecture est effectivement utilisée en production, nous avons relevé la latence de deux API. Je vous remercie de bien vouloir comprendre que ces données ne peuvent être présentées que de manière très abstraite.

1. Première API
   1. Lors de la première consultation : moyenne de 14,63 ms
   2. Lors des consultations ultérieures : moyenne de 2,82 ms
   3. Écart moyen : 10,98 ms
2. Seconde API
   1. Lors de la première consultation : moyenne de 14,05 ms
   2. Lors des consultations ultérieures : moyenne de 1,60 ms
   3. Écart moyen : 11,57 ms

On observe une amélioration supplémentaire de la latence atteignant jusqu'à 82 % !

Les améliorations suivantes sont notamment attendues :

- Suppression de la communication réseau entre le client et Redis et économie de trafic
- Réduction du nombre de commandes de lecture que Redis doit exécuter
  - Cela a également pour effet d'améliorer les performances en écriture.
- Minimisation du parsing du protocole Redis
  - Le parsing du protocole Redis n'a pas un coût nul. Pouvoir le réduire constitue un avantage considérable.

Cependant, toute solution implique des compromis. Pour parvenir à ce résultat, nous avons au moins dû accepter les deux contreparties suivantes :

- Nécessité d'implémenter, d'exploiter et de maintenir les composants de gestion du client side cache
- Augmentation de l'utilisation du CPU et de la mémoire côté client qui en découle

## Conclusion

À titre personnel, ce composant architectural s'est révélé très satisfaisant, réduisant sensiblement tant la latence que la charge exercée sur le serveur API. À l'avenir, j'envisage volontiers de concevoir des architectures reposant sur cette structure chaque fois que cela sera possible.
