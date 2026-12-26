---
id: 1c72ae6efee059c2c727ea53b56bf6c5
author: snowmerak
title: Aprimorando a capacidade de resposta com Redis Client-Side Cache
description: Aprimoramento da capacidade de resposta de APIs utilizando Redis Server Assisted Client Side Cache
language: pt
date: 2024-11-29T00:51:27.525566863Z
path: /blog/posts/improving-responsiveness-with-redis-client-side-caching-zb711e502
category: database
---

## What is Redis?

Acredito que haja poucos profissionais que desconheçam o Redis. Ainda assim, ao mencioná-lo brevemente por meio de algumas de suas características, pode-se resumi-lo da seguinte forma:

- As operações são executadas em **single thread**, conferindo **atomicidade** a todas as operações.
- Os dados são armazenados e processados **In-Memory**, tornando todas as operações **rápidas**.
- O Redis permite, mediante configuração opcional, armazenar o **WAL**, possibilitando o **backup** e a **recuperação** céleres do estado mais recente.
- Oferece suporte a **diversos tipos de dados**, tais como Set, Hash, Bit e List, proporcionando elevada **produtividade**.
- Dispõe de uma **ampla comunidade**, por meio da qual é possível **compartilhar** experiências variadas, problemas e soluções.
- Foi **desenvolvido e operado ao longo de muitos anos**, apresentando uma **estabilidade** confiável.

## Indo ao ponto principal

### Imagine o seguinte cenário

O que aconteceria caso o cache do seu serviço atendesse às duas condições abaixo?

1. Quando é necessário fornecer aos usuários dados frequentemente consultados em seu estado mais recente, porém com atualizações irregulares que exigem renovação frequente do cache.
2. Quando não há atualizações, mas os mesmos dados em cache são acessados e consultados com elevada frequência.

Para o primeiro caso, pode-se considerar o ranking de popularidade em tempo real de uma loja virtual. Quando tal ranking é armazenado em um sorted set, torna-se ineficiente lê-lo no Redis toda vez que um usuário acessa a página principal.  
Para o segundo caso, no que diz respeito a dados de taxas de câmbio, ainda que sejam divulgados em intervalos aproximados de 10 minutos, as consultas reais ocorrem com extrema frequência. Em especial, os pares won-dólar, won-iene e won-yuan têm seu cache consultado ininterruptamente.  
Nesses cenários, seria mais eficiente que o servidor de API mantivesse um cache local distinto e, havendo alteração nos dados, consultasse novamente o Redis para atualizá-lo.

Entretanto, como seria possível implementar esse comportamento em uma arquitetura banco de dados, Redis e servidor de API?

### Não seria possível utilizar Redis PubSub?

> Ao utilizar o cache, inscrevamo-nos em um canal capaz de notificar sobre a ocorrência de atualizações.

- Nesse caso, torna-se necessário implementar uma lógica responsável por enviar mensagens no momento da atualização.
- Como há operações adicionais decorrentes do PubSub, o desempenho sofre impacto.

![pubsub-write](/assets/images/redis-client-side-cache/01-pubsub-write.png)

![pubsub-read](/assets/images/redis-client-side-cache/01-pubsub-read.png)

### E se o próprio Redis detectasse a alteração?

> E se utilizássemos Keyspace Notification para receber notificações de comandos referentes à referida chave?

- Existe o inconveniente de ter de armazenar e compartilhar previamente as chaves e os comandos empregados nas atualizações.
- Por exemplo, a situação torna-se complexa quando, para determinada chave, um simples Set constitui o comando de atualização, ao passo que para outra chave são LPush, RPush, SAdd ou SRem.
- Isso eleva substancialmente a probabilidade de falhas de comunicação durante o desenvolvimento e de erros humanos na codificação.

> E se utilizássemos Keyevent Notification para receber notificações por comando?

- É necessário inscrever-se em todos os comandos empregados nas atualizações, exigindo a filtragem adequada das chaves recebidas.
- Por exemplo, é altamente provável que determinado cliente não possua cache local para uma parcela das chaves recebidas via Del.
- Tal circunstância pode conduzir ao desperdício desnecessário de recursos.

### Por isso torna-se necessária a Invalidation Message

#### O que é Invalidation Message?

Invalidation Messages é um conceito disponibilizado como parte do Server Assisted Client-Side Cache, introduzido a partir do Redis 6.0. A Invalidation Message é transmitida segundo o fluxo abaixo:

1. Suponha-se que o ClientB já tenha lido determinada key uma vez.
2. O ClientA define um novo valor para a referida key.
3. O Redis detecta a alteração e publica uma Invalidation Message para o ClientB, instruindo-o a remover a entrada do cache.
4. O ClientB recebe essa mensagem e adota as providências cabíveis.

![invalidation-message](/assets/images/redis-client-side-cache/02-invalidation-message.png)

### Como utilizá-la

#### Estrutura básica de funcionamento

Um cliente conectado ao Redis executa `CLIENT TRACKING ON REDIRECT <client-id>` para habilitar o recebimento de invalidation message. Em seguida, o cliente destinatário executa `SUBSCRIBE __redis__:invalidate` para inscrever-se no recebimento da invalidation message.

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
> GET a # rastreamento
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

## Implementação

### Redigo + Ristretto

Com uma explicação meramente conceitual, permanece pouco claro como utilizá-la na prática em código. Portanto, vamos inicialmente estruturar uma implementação simples com `redigo` e `ristretto`.

Primeiramente, instalam-se as duas dependências:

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
		NumCounters: 1e7,     // número de chaves cuja frequência será rastreada (10M).
		MaxCost:     1 << 30, // custo máximo do cache (1GB).
		BufferItems: 64,      // número de chaves por buffer de Get.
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

Primeiramente, cria-se de forma simples o `RedisClient` contendo ristretto e redigo.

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

O código apresenta certa complexidade:

- Estabelece-se uma conexão adicional para realizar o Tracking. Essa medida visa evitar que o PubSub interfira em outras operações.
- Consulta-se o identificador da conexão adicional, configurando a conexão de leitura de dados para redirecionar (Redirect) o Tracking a essa conexão.
- Em seguida, inscreve-se na invalidation message.
- O código responsável por processar a inscrição mostra-se um tanto complexo. Como o redigo não efetua o parsing da mensagem de invalidação, é necessário receber e tratar a resposta bruta antes do parsing.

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

O método `Get` é implementado de modo a consultar primeiramente o ristretto e, caso não encontre o valor, obtê-lo junto ao Redis.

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

O código destinado ao teste encontra-se acima. Ao executá-lo, será possível constatar que o valor é renovado toda vez que os dados são atualizados no Redis.

No entanto, essa abordagem é excessivamente complexa. Acima de tudo, para escalá-la em um cluster, torna-se inevitavelmente necessário habilitar o Tracking em todos os nós master ou replica.

### Rueidis

Ao utilizar a linguagem Go, dispomos do `rueidis`, a biblioteca mais moderna e avançada. Escrevamos o código que emprega o server assisted client side cache em um ambiente de cluster Redis por meio do rueidis.

Primeiramente, instala-se a dependência:

- `github.com/redis/rueidis`

Em seguida, escreve-se o código para consultar dados no Redis:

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

No rueidis, para utilizar o client side cache basta invocar `DoCache`. Dessa forma, o dado é adicionado ao cache local juntamente com o tempo de retenção especificado; ao invocar novamente `DoCache`, o valor é recuperado diretamente do cache local. Naturalmente, as mensagens de invalidação também são tratadas adequadamente.

### Por que não utilizar redis-go?

Infelizmente, o `redis-go` não oferece suporte ao server assisted client side cache em sua API oficial. Além disso, ao criar um PubSub, uma nova conexão é aberta sem que exista uma API para acessá-la diretamente, impossibilitando a obtenção do client id. Por conseguinte, avaliou-se que a própria configuração é inviável com `redis-go`, optando-se por descartá-lo.

## Um resultado notavelmente elegante

### Por meio da arquitetura client side cache

- Caso os dados possam ser previamente preparados, essa arquitetura permite minimizar as consultas e o tráfego direcionados ao Redis, fornecendo continuamente os dados mais recentes.
- Desse modo, é possível estabelecer uma espécie de arquitetura CQRS, elevando substancialmente o desempenho de leitura.

![cqrs](/assets/images/redis-client-side-cache/003-cqrs.jpg)

### Quão mais eficiente se tornou?

Como essa arquitetura já se encontra efetivamente em uso em ambiente produtivo, levantou-se uma breve medição de latência para duas APIs. Solicita-se compreensão quanto ao fato de as informações serem apresentadas de maneira bastante abstrata.

1. Primeira API
   1. Na consulta inicial: média de 14.63ms
   2. Nas consultas subsequentes: média de 2.82ms
   3. Diferença média: 10.98ms
2. Segunda API
   1. Na consulta inicial: média de 14.05ms
   2. Nas consultas subsequentes: média de 1.60ms
   3. Diferença média: 11.57ms

Observou-se uma melhoria adicional de latência de até aproximadamente 82%.

Presume-se que tenham ocorrido as seguintes melhorias:

- Eliminação da etapa de comunicação de rede entre o cliente e o Redis e economia de tráfego.
- Redução do número de comandos de leitura que o próprio Redis precisa executar.
  - Isso também produz o efeito de elevar o desempenho de escrita.
- Minimização do parsing do protocolo Redis.
  - O parsing do protocolo Redis não possui custo nulo; reduzi-lo representa uma oportunidade relevante.

Todavia, toda decisão técnica envolve compensações (trade-offs). Para tanto, sacrificaram-se, no mínimo, os dois aspectos abaixo:

- Necessidade de implementação, operação e manutenção dos componentes de gerenciamento do client side cache.
- Consequente aumento do consumo de CPU e de memória no lado do cliente.

## Conclusão

Sob a perspectiva pessoal, tratou-se de um componente arquitetural satisfatório, com latência e sobrecarga sobre o servidor de API consideravelmente reduzidas. Considera-se desejável continuar adotando arquiteturas estruturadas dessa maneira sempre que possível no futuro.
