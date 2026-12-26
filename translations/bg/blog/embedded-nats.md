---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Конфигурация на вграден NATS сървър в Go приложение и архитектура за in-process комуникация
description: Разглежда се методът за конфигуриране и стартиране на NATS брокер (nats-server/v2), вграден в Go процес, както и проектирането на комуникация в паметта на базата на InProcessConn и интерфейс за дефиниране на консуматори.
language: bg
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Първи стъпки

## За NATS

> Софтуерните приложения и услуги трябва да обменят данни. NATS е инфраструктура, която позволява такъв обмен на данни, сегментиран под формата на съобщения. Наричаме това "**message oriented middleware**".
>
> С NATS разработчиците на приложения могат да:
>
> - Без усилие да създават разпределени и мащабируеми клиент-сървърни приложения.
> - Съхраняват и разпространяват данни в реално време по общ начин. Това може гъвкаво да бъде постигнато в различни среди, езици, облачни доставчици и локални системи.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS е посредник за съобщения, написан на Go.

## Вграден NATS

> Ако вашето приложение е на Go и ако това отговаря на вашия случай на употреба и сценарии на внедряване, можете дори да вградите NATS сървър във вашето приложение.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- И при NATS има една особеност: за приложения, написани на Go, се поддържа вграден (embedded) режим.
- Тоест, вместо общоприетия при посредниците за съобщения подход, при който се стартира отделен сървър на посредника и приложението комуникира с него чрез клиент, самият посредник може да бъде вграден (embed) в приложението, написано на Go.

## Предимства и случаи на употреба на вграден NATS

- Има добре изготвено [видео в Youtube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN), поради което препращаме към това видео.
- Дори без разгръщане на отделен сървър за посредника може да се създаде modular monolith applictaion и да се постигне separate of concern, като същевременно се използват предимствата на вграждането на NATS. Освен това става възможно разгръщане като single binary deployment.
- Освен за platform with no network (wasm), той е полезен и за offline-first application.

# Пример от официалната документация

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

    // Инициализиране на нов сървър с опции
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Стартиране на сървъра чрез goroutine
    go ns.Start()

    // Изчакване сървърът да е готов за връзки
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Свързване към сървъра
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Абониране за темата
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Извеждане на данните от съобщението
        data := string(msg.Data)
        fmt.Println(data)

        // Спиране на сървъра (по избор)
        ns.Shutdown()
    })

    // Публикуване на данни в темата
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Изчакване на спирането на сървъра
    ns.WaitForShutdown()
}
```

- Това е [примерът за Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o), публикуван от официалната документация на NATS, но ако се следва този пример код, комуникацията не се осъществява в embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Като се използва командата `watch 'netstat -an | grep 127.0.0.1'` за наблюдение на мрежата, движеща се към [localhost](http://localhost) (127.0.0.1), и се изпълни съответният go файл с `go run .`, може да се види как се добавят нови мрежови заявки, започващи от порт `4222`, който е default портът на NATS.

# Правилни конфигурации за embedding mode

- За да се комуникира в embedded mode по желания начин, са необходими следните две опции.
  - Клиент: трябва да се добави опцията `InProcessServer`.
  - Сървър: във `Server.Options` трябва изрично да се зададе флагът `DontListen` със стойност `true`.
- Тези части не са официално документирани, а началото на тази функционалност може да се проследи в следния [PR](https://github.com/nats-io/nats-server/pull/2360).

  > This PR adds three things:
  >
  > 1. `InProcessConn()` function to `Server` which builds a `net.Pipe` to get a connection to the NATS server without using TCP sockets
  > 2. `DontListen` option which tells the NATS server not to listen on the usual TCP listener
  > 3. `startupComplete` channel, which is closed right before we start `AcceptLoop`, and `readyForConnections` will wait for it
  >
  > The main motivation for this is that we have an application that can run either in a monolith (single-process) mode or a polylith (multi-process) mode. We'd like to be able to use NATS for both modes for simplicity, but the monolith mode has to be able to cater for a variety of platforms where opening socket connections either doesn't make sense (mobile) or just isn't possible (WASM). These changes will allow us to use NATS entirely in-process instead.
  >
  > An accompanying PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) adds support to the client side.
  >
  > This is my first PR to this project so apologies in advance if I've missed anything obvious anywhere.
  >
  > /cc @nats-io/core

# Работещ пример за embedded mode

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
		// За конфигуриране на вградения NATS сървър
		// задайте DonListen като true
		DontListen: true,
	}

	// Инициализиране на нов сървър с опции
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Стартиране на сървъра чрез goroutine
	go ns.Start()

	// Изчакване сървърът да е готов за връзки
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Свързване към сървъра чрез in-process връзка
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Абониране за темата
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Извеждане на данните от съобщението
		data := string(msg.Data)
		fmt.Println(data)

		// Спиране на сървъра (по избор)
		ns.Shutdown()
	})

	// Публикуване на данни в темата
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Изчакване на спирането на сървъра
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Сега може да се види, че не се появява допълнителен мрежов hop, както беше предвидено.

# Под капака

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Това е sequence diagram, който показва кои функции и как се изпълняват вътрешно, когато този код се стартира от `main.go`, а основните моменти са следните.
  - Чрез `DontListen: true` сървърът пропуска client listening phase, наречена `AcceptLoop`.
  - Ако опцията `InProcessServer` е активирана в Connect опциите на клиента, се създава in-memory връзка: чрез `net.Pipe` се създава тръба, а край на тръбата се връща на клиента като `net.Conn`.
  - Клиентът и сървърът комуникират in-process през тази връзка.

## Сървър

### AcceptLoop

```go
// nats-server/server/server.go

// Wait for clients.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Първо, когато `DontListen` е true, се пропуска client listening phase, наречена `AcceptLoop`.

```go
// nats-server/server/server.go

// AcceptLoop is exported for easier testing.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// If we were to exit before the listener is setup properly,
	// make sure we close the channel.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Snapshot server options.
	opts := s.getOpts()

	// Setup state that can enable shutdown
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

	// Alert of TLS enabled.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// If server was started with RANDOM_PORT (-1), opts.Port would be equal
	// to 0 at the beginning this function. So we need to get the actual port
	if opts.Port == 0 {
		// Write resolved port back to options.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Now that port has been set (if it was set to RANDOM), set the
	// server's info Host/Port with either values from Options or
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Keep track of client connect URLs. We may need them later.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Signal that we are not accepting new clients
				s.ldmCh <- true
				// Now wait for the Shutdown...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Let the caller know that we are ready
	close(clr)
	clr = nil
}
```

- Между другото, функцията AcceptLoop извършва следните стъпки. Частите, свързани с мрежовата комуникация, като `TLS` или `hostPort`, не са необходими при in-process комуникация, така че могат да бъдат пропуснати.

## Клиент

### InProcessServer

```go

// nats-go/nats.go

// Connect will attempt to connect to the NATS system.
// The url can contain username/password semantics. e.g. nats://derek:pass@localhost:4222
// Comma separated arrays are also supported, e.g. urlA, urlB.
// Options start with the defaults but can be overridden.
// To connect to a NATS Server's websocket port, use the `ws` or `wss` scheme, such as
// `ws://localhost:8080`. Note that websocket schemes cannot be mixed with others (nats/tls).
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

// Options can be used to create a customized connection.
type Options struct {
	// Url represents a single NATS server url to which the client
	// will be connecting. If the Servers option is also set, it
	// then becomes the first server in the Servers array.
	Url string

	// InProcessServer represents a NATS server running within the
	// same process. If this is set then we will attempt to connect
	// to the server directly rather than using external TCP conns.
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

- Функцията `Connect`, която осъществява връзката между NATS сървъра и NATS клиента, приема client URL и connect опции, а structure Options, в която са събрани тези опции, съдържа поле `InProcessServer` от тип interface `InProcessConnProvider`.

```go
// main.go of example code

// Initialize new server with options
ns, err := server.NewServer(opts)

//...

// Connect to server via in-process connection
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Когато NATS клиентът извършва Connect и на полето `InProcessServer` се подава `nats.InProcessServer(ns)`,

```go
// nats-go/nats.go

// InProcessServer is an Option that will try to establish a direction to a NATS server
// running within the process instead of dialing via TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- полето InProcessServer в опциите се заменя с вградения NATS сървър,

```go
// nats-go/nats.go

// createConn will connect to the server and wrap the appropriate
// bufio structures. It will do the right thing when an existing
// connection is in place.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// If we have a reference to an in-process server then establish a
	// connection using that.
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

- Този interface се използва във функцията `createConn`, която създава връзката: ако опцията `InProcessServer` не е nil (т.е. е валидна), се извиква `InProcessConn` на InProcessServer от опциите,

```go
// nats-server/server/server.go

// InProcessConn returns an in-process connection to the server,
// avoiding the need to use a TCP listener for local connectivity
// within the same process. This can be used regardless of the
// state of the DontListen option.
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

- Извиква се имплементираният в сървъра `InProcessConn`.
- Тази функция се извиква от `nats.go`, Go клиента на NATS, когато `InProcessServer` в nc (NATS connection) не е nil; тя създава connection (`net.Conn`) и го свързва (bind) със connection на сървъра.

# Interface, дефиниран от потребителя, в Go

> A type implements an interface by implementing its methods. There is no explicit declaration of intent, no "implements" keyword. Implicit interfaces decouple the definition of an interface from its implementation, which could then appear in any package without prearrangement.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> If a type exists only to implement an interface and will never have exported methods beyond that interface, there is no need to export the type itself.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Този дизайн на interface добре илюстрира онова, което в Go обикновено се нарича consumer defined interface и structural typing (duck typing), затова реших да разгледам и тази тема.

```go
// nats-go/nats.go

// Options can be used to create a customized connection.
type Options struct {
	// Url represents a single NATS server url to which the client
	// will be connecting. If the Servers option is also set, it
	// then becomes the first server in the Servers array.
	Url string

	// InProcessServer represents a NATS server running within the
	// same process. If this is set then we will attempt to connect
	// to the server directly rather than using external TCP conns.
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

- Да се върнем към кода. В nats.go клиента полето на структурата с опции `InProcessServer` е дефинирано като interface `InProcessConnProvider`, който изисква единствено `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn returns an in-process connection to the server,
// avoiding the need to use a TCP listener for local connectivity
// within the same process. This can be used regardless of the
// state of the DontListen option.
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

- Въпреки това типът, който се подава, е `Server` от nats-server, който извършва и много други функции освен `InProcessConn`.
- Причината е, че в този случай клиентът се интересува единствено дали е предоставен interface `InProcessConn`, а останалото няма голямо значение за него.
- Затова nats.go клиентът дефинира и използва само interface `InProcessConnProvider`, consumer defined interface, който описва единствено функционалността `InProcessConn() (net.Conn, error)`.

# Заключение

- Разгледахме накратко embedded режима на NATS, начина му на работа, както и consumer defined interface в Go, който може да се види в кода на NATS.
- Надявам се тази информация да бъде полезна за хората, които използват NATS с подобни цели, и с това завършвам статията.
