---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Mejora de la capacidad de respuesta mediante client-side cache de Redis
description: Mejora de la capacidad de respuesta de API mediante Redis Server Assisted Client Side Cache
language: es
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Considero que son pocos quienes desconocen Redis. No obstante, si se desea mencionar brevemente algunas de sus características principales, estas pueden resumirse de la siguiente manera:

- Las operaciones se ejecutan en un **single thread**, por lo que todas las operaciones poseen **atomicidad**.
- Los datos se almacenan y procesan en **In-Memory**, por lo que todas las operaciones son **rápidas**.
- Redis puede almacenar el **WAL** según su configuración, lo que permite realizar **copias de seguridad** y **recuperar** rápidamente el estado más reciente.
- Admite **diversos tipos** de datos, tales como Set, Hash, Bit y List, lo que proporciona una elevada **productividad**.
- Cuenta con una **gran comunidad**, gracias a la cual es posible **compartir** diversas experiencias, incidencias y soluciones.
- Ha sido **desarrollado y operado durante mucho tiempo**, lo que garantiza una **estabilidad** confiable.

## Entrando en materia

### ¿Puede imaginarlo?

¿Qué sucedería si la caché de su servicio cumpliera con las dos condiciones siguientes?

1. Cuando es necesario proporcionar a los usuarios datos consultados con frecuencia en su estado más actualizado, pero las actualizaciones ocurren de forma irregular, lo que obliga a renovar la caché con frecuencia.
2. Cuando no se producen actualizaciones, pero se debe acceder y consultar con frecuencia los mismos datos en la caché.

Para el primer caso, puede considerarse la clasificación de popularidad en tiempo real de una tienda en línea. Si dicha clasificación en tiempo real se almacena como un sorted set, resultaría ineficiente leerla desde Redis cada vez que un usuario accede a la página principal.  
Para el segundo caso, en relación con los datos de tipos de cambio, aunque estos se publiquen aproximadamente cada 10 minutos, las consultas reales ocurren con una frecuencia sumamente elevada. Asimismo, las consultas a la caché para los pares won-dólar, won-yen y won-yuan resultan particularmente frecuentes.  
En estos escenarios, sería más eficiente que el servidor de API mantuviera una caché local independiente y que, cuando los datos cambiaran, volviera a consultar Redis para actualizarlos.

Entonces, ¿cómo es posible implementar este comportamiento en una arquitectura de base de datos, Redis y servidor de API?

### ¿No es posible resolverlo con Redis PubSub?

> ¡Al utilizar la caché, suscríbase a un canal que permita recibir notificaciones sobre si se han producido actualizaciones!

- En ese caso, es necesario implementar lógica para enviar un mensaje en el momento de la actualización.
- Dado que se introducen operaciones adicionales debido a PubSub, el rendimiento se ve afectado.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### Entonces, ¿qué tal si Redis detecta los cambios?

> ¿Y si se utiliza Keyspace Notification para recibir notificaciones de comandos sobre la clave en cuestión?

- Existe el inconveniente de tener que almacenar y compartir con antelación las claves y los comandos utilizados para la actualización.
- Por ejemplo, la complejidad aumenta debido a que para ciertas claves un simple Set constituye el comando de actualización, mientras que para otras lo son LPush, RPush, SAdd o SRem.
- Esto incrementa sustancialmente la probabilidad de fallos de comunicación durante el proceso de desarrollo y de errores humanos en la programación.

> ¿Y si se utiliza Keyevent Notification para recibir notificaciones por comando?

- Es necesario suscribirse a todos los comandos utilizados para la actualización. Además, se requiere un filtrado adecuado para las claves que llegan a través de dichas notificaciones.
- Por ejemplo, es muy probable que el cliente en cuestión no posea una caché local para algunas de todas las claves notificadas mediante Del.
- Esto puede derivar en un desperdicio innecesario de recursos.

### ¡Por ello es necesario el Invalidation Message!

#### ¿Qué es el Invalidation Message?

Invalidation Messages es un concepto proporcionado como parte de Server Assisted Client-Side Cache, incorporado a partir de Redis 6.0. El Invalidation Message se transmite siguiendo el flujo que se describe a continuación:

1. Se supone que ClientB ya ha leído la clave en una ocasión.
2. ClientA establece un nuevo valor para dicha clave.
3. Redis detecta el cambio y emite un Invalidation Message hacia ClientB para indicarle que elimine la entrada de su caché.
4. ClientB recibe dicho mensaje y adopta las medidas apropiadas.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Cómo se utiliza

#### Estructura básica de funcionamiento

Un cliente conectado a Redis ejecuta `CLIENT TRACKING ON REDIRECT <client-id>` para recibir los invalidation messages. Por su parte, el cliente encargado de recibir dichos mensajes se suscribe mediante `SUBSCRIBE __redis__:invalidate`.

#### default tracking

```shell
# cliente 1
> SET a 100
```

```shell
# cliente 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# cliente 2
> CLIENT TRACKING ON REDIRECT 12
> GET a # tracking
```

```shell
# cliente 1
> SET a 200
```

```shell
# cliente 3
1) "message"
2) "__redis__:invalidate"
3) 1) "a"
```

#### broadcasting tracking

```shell
# cliente 3
> CLIENT ID
12
> SUBSCRIBE __redis__:invalidate
1) "subscribe"
2) "__redis__:invalidate"
3) (integer) 1
```

```shell
# cliente 2
CLIENT TRACKING ON BCAST PREFIX cache: REDIRECT 12
```

```shell
# cliente 1
> SET cache:name "Alice"
> SET cache:age 26
```

```shell
# cliente 3
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:name"
1) "message"
2) "__redis__:invalidate"
3) 1) "cache:age"
```

## Implementación

### Redigo + Ristretto

Si se explica únicamente de esa manera, resulta ambiguo determinar cómo utilizarlo en código real. Por consiguiente, se realizará en primer lugar una configuración sencilla utilizando `redigo` y `ristretto`.

Primero, se instalan ambas dependencias:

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
		NumCounters: 1e7,     // número de claves cuya frecuencia se rastrea (10M).
		MaxCost:     1 << 30, // costo máximo de la caché (1GB).
		BufferItems: 64,      // número de claves por buffer de Get.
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

En primer lugar, se crea un `RedisClient` sencillo que contiene ristretto y redigo.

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

El código resulta algo complejo.

- Se establece una conexión adicional para realizar el Tracking. Esta medida tiene en consideración que PubSub podría interferir con otras operaciones.
- Se consulta el identificador de la conexión adicional y se configura el Tracking en la conexión utilizada para consultar datos para que redirija hacia dicha conexión.
- Posteriormente, se realiza la suscripción a los invalidation messages.
- El código encargado de procesar la suscripción es algo complejo. Dado que redigo no realiza el análisis (parsing) de los mensajes de invalidación, es necesario recibir y procesar la respuesta sin analizar.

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

El método `Get` se implementa de la siguiente manera: primero consulta ristretto y, en caso de no encontrar el dato, lo obtiene de Redis.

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

El código para realizar las pruebas es el mostrado anteriormente. Al probarlo, podrá comprobar que el valor se actualiza nuevamente cada vez que los datos se modifican en Redis.

No obstante, este enfoque resulta excesivamente complejo. Sobre todo, para escalar en un clúster, es inevitable activar Tracking en todos los nodos master o replica.

### Rueidis

En tanto se utilice el lenguaje Go, se dispone de `rueidis`, la biblioteca más moderna y avanzada. A continuación, se escribirá el código para utilizar server assisted client side cache en un entorno de clúster de Redis mediante rueidis.

Primero, se instala la dependencia:

- `github.com/redis/rueidis`

Luego, se escribe el código para consultar los datos en Redis.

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

En rueidis, para utilizar la client side cache basta simplemente con invocar `DoCache`. De ese modo, el valor se añade a la caché local junto con el tiempo durante el cual se mantendrá en ella, y al volver a invocar `DoCache` de la misma manera, los datos se consultan y recuperan directamente de la caché local. Naturalmente, los mensajes de invalidación también se procesan correctamente.

### ¿Por qué no redis-go?

Lamentablemente, `redis-go` no admite server assisted client side cache a través de su API oficial. Es más, al crear una instancia de PubSub se establece una nueva conexión sin proporcionar una API para acceder directamente a ella, por lo que ni siquiera es posible conocer el client id. Por consiguiente, se determinó que la implementación con `redis-go` resulta inviable y fue descartada.

## Resultados destacados

### Mediante la arquitectura de client side cache

- Si se trata de datos que pueden prepararse con antelación, esta arquitectura permite minimizar las consultas y el tráfico hacia Redis, proporcionando siempre los datos más recientes.
- Mediante este enfoque, es posible construir una especie de arquitectura CQRS que incrementa drásticamente el rendimiento de lectura.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### ¿Cuál fue el grado de mejora?

Dado que esta arquitectura se encuentra actualmente en uso en un entorno de producción, se midió la latencia básica de dos API. Se ruega comprender que estos datos solo pueden presentarse de forma muy abstracta.

1. Primera API
   1. En la primera consulta: promedio de 14.63ms
   2. En consultas posteriores: promedio de 2.82ms
   3. Diferencia promedio: 10.98ms
2. Segunda API
   1. En la primera consulta: promedio de 14.05ms
   2. En consultas posteriores: promedio de 1.60ms
   3. Diferencia promedio: 11.57ms

Se obtuvo una mejora adicional de la latencia de hasta aproximadamente un 82%.

Se estima que se produjeron las siguientes mejoras:

- Omisión del proceso de comunicación de red entre el cliente y Redis, así como ahorro de tráfico.
- Reducción del número de comandos de lectura que Redis debe ejecutar por sí mismo.
  - Esto también produce el efecto de mejorar el rendimiento de escritura.
- Minimización del análisis (parsing) del protocolo de Redis.
  - El costo de analizar el protocolo de Redis no es nulo. Poder reducirlo representa una gran oportunidad.

No obstante, toda decisión conlleva una compensación (trade-off). Para lograr estos beneficios, se sacrificaron al menos los dos aspectos siguientes:

- La necesidad de implementar, operar y mantener los componentes de gestión de la client side cache.
- El incremento resultante en el uso de CPU y memoria del cliente.

## Conclusión

En lo personal, constituyó un componente arquitectónico satisfactorio, con una latencia y una carga sobre el servidor de API notablemente reducidas. Considero que sería beneficioso estructurar la arquitectura de esta manera en el futuro siempre que resulte posible.
