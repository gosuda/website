---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Конфигурация встроенного NATS server в Go-приложении и архитектура in-process коммуникации
description: Рассматривается метод настройки для запуска встроенного брокера NATS (nats-server/v2) внутри процесса Go, а также in-memory коммуникация на основе InProcessConn и проектирование consumer defined interface.
language: ru
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Начало работы

## О NATS

> Программные приложения и сервисы нуждаются в обмене данными. NATS представляет собой инфраструктуру, обеспечивающую такой обмен данными, сегментированный в форме сообщений. Мы называем это «**message oriented middleware**».
>
> С помощью NATS разработчики приложений могут:
>
> - Без особых усилий создавать распределённые и масштабируемые client-server приложения.
> - Хранить и распределять данные в realtime универсальным образом. Это может гибко достигаться в различных средах, языках, у cloud providers и в on-premises системах.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS представляет собой message broker, написанный на Go.

## Embedded NATS

> Если ваше приложение написано на Go и это соответствует вашему сценарию использования и сценариям развёртывания, вы можете даже встроить NATS server внутрь вашего приложения.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- Кроме того, у NATS имеется примечательная особенность, заключающаяся в том, что для приложений, созданных на Go, поддерживается embedded mode.
- Иными словами, вместо традиционной для message broker архитектуры, при которой запускается отдельный сервер брокера и взаимодействие с ним осуществляется через client приложения, сам брокер может быть встроен (embed) в приложение, разработанное на Go.

## Преимущества и сценарии использования embedded NATS

- Поскольку существует хорошо разъясняющее [видео на Youtube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN), ниже ограничимся ссылкой на него.
- Даже без развёртывания отдельного сервера message broker можно создать modular monolith application, обеспечив separation of concerns, и при этом воспользоваться преимуществами встраивания NATS в режиме embedded. В дополнение к этому становится возможным single binary deployment.
- Данный подход может быть полезен не только для platform with no network (wasm), но и для offline-first application.

# Пример из официальной документации

```go
package main

import (
    "fmt"
    "time"

    "github.com/nats-io/nats-server/v2/server"
    "github.com/nats-io/nats.go"
)

func main() {
    opts := &server.Options{}

    // Инициализировать новый сервер с заданными параметрами
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Запустить сервер в goroutine
    go ns.Start()

    // Ожидать готовности сервера к приёму соединений
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Подключиться к серверу
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Подписаться на subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Вывести данные сообщения
        data := string(msg.Data)
        fmt.Println(data)

        // Завершить работу сервера (необязательно)
        ns.Shutdown()
    })

    // Опубликовать данные в subject
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Ожидать завершения работы сервера
    ns.WaitForShutdown()
}
```

- Данный код представляет собой [пример Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o), на который ссылается официальная документация NATS, однако при его выполнении в точности как указано, communication не осуществляется в embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Если с помощью команды `watch 'netstat -an | grep 127.0.0.1'` отслеживать network-трафик, проходящий через [localhost](http://localhost) (127.0.0.1), и запустить соответствующий Go-файл командой `go run .`, можно наблюдать появление новых сетевых запросов, исходящих с default port NATS `4222`.

# Корректные конфигурации для embedding mode

- Для того чтобы communication выполнялась в embedding mode согласно задумке, необходимы следующие две опции:
  - Client: необходимо передать опцию `InProcessServer`.
  - Server: в `Server.Options` необходимо явно установить флаг `DontListen` в значение `true`.
- Данные детали не были официально задокументированы, и происхождение данной функциональности можно проследить по соответствующему [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Этот PR добавляет три вещи:
  >
  > 1. Функцию `InProcessConn()` для `Server`, которая создаёт `net.Pipe` для получения соединения с NATS server без использования TCP sockets.
  > 2. Опцию `DontListen`, которая указывает NATS server не прослушивать обычный TCP listener.
  > 3. Канал `startupComplete`, который закрывается непосредственно перед запуском `AcceptLoop`, и который будет ожидать `readyForConnections`.
  >
  > Основная мотивация заключается в том, что у нас есть приложение, способное работать либо в режиме monolith (single-process), либо в режиме polylith (multi-process). Для простоты мы хотели бы использовать NATS в обоих режимах, однако режим monolith должен поддерживать различные платформы, на которых открытие socket connections либо не имеет смысла (mobile), либо вообще невозможно (WASM). Эти изменения позволят нам использовать NATS полностью in-process.
  >
  > Сопутствующий PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) добавляет поддержку на стороне client.
  >
  > Это мой первый PR в этом проекте, поэтому заранее приношу извинения, если я упустил что-либо очевидное.
  >
  > /cc @nats-io/core

# Рабочий пример для embedded mode

```go
package main

import (
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

func main() {
	opts := &server.Options{
		// для настройки embedded NATS server
		// установить DontListen в значение true
		DontListen: true,
	}

	// Инициализировать новый сервер с заданными параметрами
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Запустить сервер в goroutine
	go ns.Start()

	// Ожидать готовности сервера к приёму соединений
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Подключиться к серверу через in-process connection
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Подписаться на subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Вывести данные сообщения
		data := string(msg.Data)
		fmt.Println(data)

		// Завершить работу сервера (необязательно)
		ns.Shutdown()
	})

	// Опубликовать данные в subject
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Ожидать завершения работы сервера
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Теперь, как и предполагалось, можно убедиться, что дополнительные network hops не возникают.

# Под капотом

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Представлена sequence diagram, отражающая, какие функции и каким образом выполняются внутри при запуске данного кода в `main.go`; суть процесса сводится к следующему:
  - Благодаря `DontListen: true` сервер пропускает client listening phase, называемую `AcceptLoop`.
  - Если среди Connect options на стороне client активирована опция `InProcessServer`, создаётся in-memory connection, посредством `net.Pipe` формируется pipe, и его конец возвращается клиенту в виде типа `net.Conn`.
  - Client и server осуществляют in-process communication через данное соединение.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Ожидание клиентов.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Прежде всего, если `DontListen` имеет значение true, сервер пропускает client listening phase `AcceptLoop`.

```go
// nats-server/server/server.go

// AcceptLoop экспортируется для упрощения тестирования.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Если выход произойдёт до корректной настройки listener,
	// необходимо гарантировать закрытие канала.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Снимок опций сервера.
	opts := s.getOpts()

	// Настройка состояния, обеспечивающего возможность завершения работы
	s.mu.Lock()
	hp := net.JoinHostPort(opts.Host, strconv.Itoa(opts.Port))
	l, e := natsListen("tcp", hp)
	s.listenerErr = e
	if e != nil {
		s.mu.Unlock()
		s.Fatalf("Error listening on port: %s, %q", hp, e)
		return
	}
	s.Noticef("Listening for client connections on %s",
		net.JoinHostPort(opts.Host, strconv.Itoa(l.Addr().(*net.TCPAddr).Port)))

	// Предупреждение о включённом TLS.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Если сервер был запущен с RANDOM_PORT (-1), opts.Port будет равен
	// 0 в начале этой функции. Поэтому необходимо получить фактический порт
	if opts.Port == 0 {
		// Записать разрешённый порт обратно в опции.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// После того как порт установлен (если он был задан как RANDOM), задать
	// Host/Port в info сервера значениями из Options либо
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Сохранять client connect URLs. Они могут понадобиться позже.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Сигнал о том, что новые клиенты больше не принимаются
				s.ldmCh <- true
				// Ожидание Shutdown...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Уведомить вызывающую сторону о готовности
	close(clr)
	clr = nil
}
```

- Для справки: функция AcceptLoop выполняет описанные выше шаги. Они относятся к network communication, таким как `TLS` или `hostPort`, и при использовании in-process communication не требуются, поэтому их допустимо пропустить.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect попытается установить соединение с системой NATS.
// URL может содержать семантику username/password, например nats://derek:pass@localhost:4222
// Также поддерживаются списки, разделённые запятыми, например urlA, urlB.
// Опции инициализируются значениями по умолчанию, но могут быть переопределены.
// Для подключения к websocket-порту NATS Server используйте схему `ws` или `wss`, например
// `ws://localhost:8080`. Обратите внимание, что схемы websocket нельзя смешивать с другими (nats/tls).
func Connect(url string, options ...Option) (*Conn, error) {
	opts := GetDefaultOptions()
	opts.Servers = processUrlString(url)
	for _, opt := range options {
		if opt != nil {
			if err := opt(&opts); err != nil {
				return nil, err
			}
		}
	}
	return opts.Connect()
}
```

```go
// nats-go/nats.go

// Options может использоваться для создания настраиваемого соединения.
type Options struct {
	// Url представляет единственный URL сервера NATS, к которому client
	// будет подключаться. Если также задана опция Servers, он
	// становится первым сервером в массиве Servers.
	Url string

	// InProcessServer представляет NATS server, работающий в том же
	// процессе. Если это поле задано, будет предпринята попытка подключения
	// к серверу напрямую вместо использования внешних TCP connections.
	InProcessServer InProcessConnProvider

	//...
}
```

```go
// nats-go/nats.go

type InProcessConnProvider interface {
	InProcessConn() (net.Conn, error)
}
```

- Функция `Connect`, выполняющая соединение между NATS server и NATS client, позволяет задавать client URL и connect Option, а в структуре Options, объединяющей эти параметры, имеется поле `InProcessServer` типа interface `InProcessConnProvider`.

```go
// main.go примера кода

// Инициализировать новый сервер с заданными параметрами
ns, err := server.NewServer(opts)

//...

// Подключиться к серверу через in-process connection
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Если при вызове Connect на стороне NATS client передать `nats.InProcessServer(ns)` в качестве значения поля `InProcessServer`,

```go
// nats-go/nats.go

// InProcessServer является Option, которая попытается установить прямое соединение с NATS server,
// работающим внутри того же процесса, вместо подключения по TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- поле InProcessServer в options замещается на embedded NATS server,

```go
// nats-go/nats.go

// createConn подключается к серверу и оборачивает соответствующие
// структуры bufio. Она корректно обрабатывает ситуацию, когда
// соединение уже существует.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Если имеется ссылка на in-process server, установить
	// соединение с его помощью.
	if nc.Opts.InProcessServer != nil {
		conn, err := nc.Opts.InProcessServer.InProcessConn()
		if err != nil {
			return fmt.Errorf("failed to get in-process connection: %w", err)
		}
		nc.conn = conn
		nc.bindToNewConn()
		return nil
	}

	//...
}
```

- после чего в функции `createConn`, отвечающей за создание connection, в случае, когда опция `InProcessServer` не равна nil (является valid), вызывается `InProcessConn` у InProcessServer из options,

```go
// nats-server/server/server.go

// InProcessConn возвращает in-process соединение с сервером,
// избавляя от необходимости использовать TCP listener для локальной связности
// внутри того же процесса. Может использоваться независимо от
// состояния опции DontListen.
func (s *Server) InProcessConn() (net.Conn, error) {
	pl, pr := net.Pipe()
	if !s.startGoRoutine(func() {
		s.createClientInProcess(pl)
		s.grWG.Done()
	}) {
		pl.Close()
		pr.Close()
		return nil, fmt.Errorf("failed to create connection")
	}
	return pr, nil
}
```

- что приводит к вызову и выполнению `InProcessConn`, реализованного на стороне server.
- Данная функция вызывается из Go-клиента NATS `nats.go`, когда поле `InProcessServer` у nc (nats connection) не равно nil; она создаёт connection (`net.Conn`) и привязывает его к соединению server.

# Consumer driven interface в Go

> Тип реализует interface, реализуя его методы. Явного объявления намерения не существует, ключевое слово «implements» отсутствует. Неявные interfaces отделяют определение interface от его реализации, которая может появиться в любом пакете без предварительной договорённости.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Если тип существует только для реализации interface и никогда не будет иметь экспортируемых методов за пределами этого interface, нет необходимости экспортировать сам тип.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Рассмотренный interface design хорошо иллюстрирует широко известные в Go подходы consumer defined interface и structural typing (duck typing), поэтому кратко рассмотрим и эту тему.

```go
// nats-go/nats.go

// Options может использоваться для создания настраиваемого соединения.
type Options struct {
	// Url представляет единственный URL сервера NATS, к которому client
	// будет подключаться. Если также задана опция Servers, он
	// становится первым сервером в массиве Servers.
	Url string

	// InProcessServer представляет NATS server, работающий в том же
	// процессе. Если это поле задано, будет предпринята попытка подключения
	// к серверу напрямую вместо использования внешних TCP connections.
	InProcessServer InProcessConnProvider

	//...
}
```

```go
// nats-go/nats.go

type InProcessConnProvider interface {
	InProcessConn() (net.Conn, error)
}
```

- Вернёмся к коду. В клиенте `nats.go` поле `InProcessServer` структуры option определено как interface `InProcessConnProvider`, выполняющий исключительно `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn возвращает in-process соединение с сервером,
// избавляя от необходимости использовать TCP listener для локальной связности
// внутри того же процесса. Может использоваться независимо от
// состояния опции DontListen.
func (s *Server) InProcessConn() (net.Conn, error) {
	pl, pr := net.Pipe()
	if !s.startGoRoutine(func() {
		s.createClientInProcess(pl)
		s.grWG.Done()
	}) {
		pl.Close()
		pr.Close()
		return nil, fmt.Errorf("failed to create connection")
	}
	return pr, nil
}
```

- Однако передаваемый туда тип является типом `Server` из пакета nats-server, который выполняет множество разнообразных функций помимо InProcessConn.
- Причина заключается в том, что в данной ситуации client интересует лишь факт предоставления interface `InProcessConn`, тогда как остальные возможности не имеют существенного значения.
- Следовательно, клиент `nats.go` определяет и использует исключительно consumer defined interface `InProcessConnProvider`, содержащий только сигнатуру `InProcessConn() (net.Conn, error)`.

# Заключение

- В данной статье были кратко рассмотрены embedded mode NATS, принцип его работы, а также концепция consumer defined interface в Go, проиллюстрированная кодом NATS.
- Завершая данную публикацию, выражаю надежду, что представленная информация окажется полезной тем, кто использует NATS в аналогичных целях.
