---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Go 应用程序嵌入式 NATS 服务器配置与进程内通信架构
description: 本文阐述在 Go 进程内部嵌入并运行 NATS broker (nats-server/v2) 的配置方法，以及基于 InProcessConn 的内存通信机制与 consumer defined interface 设计。
language: zh
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# 入门

## 关于 NATS

> 软件应用程序与服务之间需要交换数据。NATS 是一种基础设施，允许以 message 形式分段进行此类数据交换。我们称之为“**message oriented middleware**”。
>
> 借助 NATS，应用程序开发人员可以：
>
> - 轻松地构建分布式且可扩展的 client-server 应用程序。
> - 以通用的方式实时存储和分发数据。这可以在各种环境、语言、cloud provider 以及 on-premises 系统之间灵活实现。
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS 是由 Go 构建的 message broker。

## 嵌入式 NATS

> 如果您的应用程序使用 Go 编写，并且符合您的用例和部署场景，您甚至可以在应用程序内部嵌入一个 NATS server。

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- 此外，NATS 具有一项显著特性，即对于由 Go 构成的应用程序支持 embedded mode。
- 换言之，它并非采用 message broker 的常规方式（即先启动独立的 broker server，再通过应用程序的 client 与该 server 通信），而是可以将 broker 本身嵌入（embed）到由 Go 构建的应用程序之中。

## 嵌入式 NATS 的优势与用例

- 鉴于已有阐述详尽的 [Youtube 视频](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN)，此处以该视频链接作为替代。
- 即使不部署独立的 message broker server，也可以通过构建 modular monolith application 实现 separation of concerns，同时享有将 NATS 以 embedded 方式植入的优势。此外，single binary deployment 亦得以实现。
- 该模式不仅适用于无网络平台（platform with no network，即 wasm），在 offline-first application 中亦具有极高的实用价值。

# 官方文档示例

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

    // 使用选项初始化新服务器
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // 通过 goroutine 启动服务器
    go ns.Start()

    // 等待服务器就绪以接受连接
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // 连接到服务器
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // 订阅该 subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // 打印消息数据
        data := string(msg.Data)
        fmt.Println(data)

        // 关闭服务器（可选）
        ns.Shutdown()
    })

    // 向该 subject 发布数据
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // 等待服务器关闭
    ns.WaitForShutdown()
}
```

- 上述代码系 NATS 官方文档所链接的 [Embedded NATS 示例](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o)，然而若严格按照该示例代码执行，并不会以 embedded mode 进行 communication。

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- 在通过 `watch 'netstat -an | grep 127.0.0.1'` command 观察进出 [localhost](http://localhost)(127.0.0.1) 的 network 流量的同时，使用 `go run .` 运行该 go file，可以观察到从 NATS 的 default port `4222` 发起的新增网络请求。

# Embedded mode 的正确配置

- 为如期以 embedded mode 进行通信，需要以下两项选项：
  - Client：必须传入 `InProcessServer` option。
  - Server：必须在 `Server.Options` 中将 `DontListen` flag 明确设置为 `true`。
- 此部分尚未在官方文档中予以正式记载，该功能的起源可通过相应的 [PR](https://github.com/nats-io/nats-server/pull/2360) 加以了解。

  > 此 PR 添加了三项内容：
  >
  > 1. 向 `Server` 添加 `InProcessConn()` 函数，该函数构建一个 `net.Pipe`，以在不借助 TCP sockets 的情况下获取与 NATS server 的连接
  > 2. 添加 `DontListen` 选项，用于指示 NATS server 不在常规 TCP listener 上进行监听
  > 3. 添加 `startupComplete` channel，该通道在启动 `AcceptLoop` 之前立即关闭，而 `readyForConnections` 将等待其完成
  >
  > 其主要动机在于，我们拥有一个既可在 monolith（single-process）模式下运行，又可在 polylith（multi-process）模式下运行的应用程序。出于简化架构的考量，我们希望在两种模式下均使用 NATS，但 monolith 模式必须能够适配多种平台，在这些平台上打开 socket connections 要么毫无意义（mobile），要么根本无法实现（WASM）。这些更改将使我们能够完全在进程内（in-process）使用 NATS。
  >
  > 配套的 PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) 为 client 端增添了相应支持。
  >
  > 这是我向该项目提交的首个 PR，如有任何明显疏漏，谨在此提前致歉。
  >
  > /cc @nats-io/core

# Embedded mode 的可用示例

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
		// 用于配置嵌入式 NATS 服务器
		// 将 DontListen 设置为 true
		DontListen: true,
	}

	// 使用选项初始化新服务器
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// 通过 goroutine 启动服务器
	go ns.Start()

	// 等待服务器就绪以接受连接
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// 通过进程内连接连接到服务器
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// 订阅该 subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// 打印消息数据
		data := string(msg.Data)
		fmt.Println(data)

		// 关闭服务器（可选）
		ns.Shutdown()
	})

	// 向该 subject 发布数据
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// 等待服务器关闭
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- 此时可见，正如预期那样，不再产生额外的 network hop。

# 内部机制解析

## 概要

![diagram1](/assets/images/embedded-nats/seq1.svg)

- 上图展示了在 `main.go` 中运行该代码时，内部各函数如何协同工作的 sequence diagram，其核心要点如下：
  - 通过 `DontListen: true`，server 跳过名为 `AcceptLoop` 的 client listening phase。
  - 若 client 的 Connect option 中启用了 `InProcessServer`，则会创建 in-memory connection，通过 `net.Pipe` 建立 pipe，并将 pipe 的一端以 `net.Conn` type 返回给 client。
  - client 与 server 通过该 connection 进行 in-process communication。

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// 等待客户端。
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- 首先，当 `DontListen` 为 true 时，将跳过名为 `AcceptLoop` 的 client listening phase。

```go
// nats-server/server/server.go

// 导出 AcceptLoop 以便于测试。
func (s *Server) AcceptLoop(clr chan struct{}) {
	// 如果在 listener 正确设置之前退出，
	// 确保关闭该 channel。
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// 获取服务器选项的快照。
	opts := s.getOpts()

	// 设置可用于启用关闭操作的状态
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

	// 提示已启用 TLS。
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// 如果服务器以 RANDOM_PORT (-1) 启动，则在函数开始时
	// opts.Port 等于 0。因此我们需要获取实际端口
	if opts.Port == 0 {
		// 将解析后的端口写回选项。
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// 既然端口已设置（若此前设为 RANDOM），则使用 Options 或
	// ClientAdvertise 中的值设置服务器的 info Host/Port。
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// 跟踪记录客户端连接 URL。稍后可能会用到。
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// 发出信号表示不再接受新客户端
				s.ldmCh <- true
				// 现在等待关闭...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// 通知调用方我们已就绪
	close(clr)
	clr = nil
}
```

- 顺带一提，AcceptLoop 函数执行上述流程。这些步骤均涉及 `TLS` 或 `hostPort` 等与 network 通信相关的部分；在进行 in-process communication 时，它们并非必需，故可予以省略。

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect 将尝试连接到 NATS 系统。
// url 可以包含 username/password 语义，例如 nats://derek:pass@localhost:4222。
// 也支持逗号分隔的数组，例如 urlA, urlB。
// Options 以默认值启动，但可以被覆盖。
// 要连接到 NATS Server 的 websocket 端口，请使用 `ws` 或 `wss` scheme，例如
// `ws://localhost:8080`。请注意，websocket schemes 不能与其他方案（nats/tls）混用。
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

// Options 可用于创建自定义连接。
type Options struct {
	// Url 表示客户端将要连接的单个 NATS server url。
	// 如果同时设置了 Servers 选项，则它会成为
	// Servers 数组中的第一个服务器。
	Url string

	// InProcessServer 表示在同一进程内运行的 NATS server。
	// 如果设置了此项，我们将尝试直接连接到该服务器，
	// 而不是使用外部 TCP conns。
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

- 负责建立 nats server 与 nats client 连接的 `Connect` 函数可以配置 client URL 与 connect Option，而在汇总了这些 Option 的 Options struct 中，存在一个类型为 `InProcessConnProvider` interface 的 `InProcessServer` field。

```go
// 示例代码中的 main.go

// 使用选项初始化新服务器
ns, err := server.NewServer(opts)

//...

// 通过进程内连接连接到服务器
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- 当在 nats client 中调用 Connect 时，若将 `nats.InProcessServer(ns)` 传入 `InProcessServer` field，

```go
// nats-go/nats.go

// InProcessServer 是一个 Option，它将尝试直接连接到在同一进程内运行的
// NATS server，而不是通过 TCP 进行拨号连接。
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- 则 option 中的 InProcessServer 会被替换为该 embedded nats server。

```go
// nats-go/nats.go

// createConn 将连接到服务器并包装相应的 bufio 结构。
// 当已存在连接时，它会采取正确的处理方式。
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// 如果我们持有对进程内服务器的引用，则使用它来建立连接。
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

- 该 interface 在负责创建 connection 的 `createConn` 函数中，于 `InProcessServer` option 非 nil（即有效）的情况下，调用 option 中 InProcessServer 的 `InProcessConn`，

```go
// nats-server/server/server.go

// InProcessConn 返回到服务器的进程内连接，从而避免在同一进程内
// 实现本地连接时需要使用 TCP listener。无论 DontListen 选项的
// 状态如何，都可以使用此方法。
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

- 从而调用并执行在 server 上实现的 `InProcessConn`。
- 当 nats 的 go client `nats.go` 中 nc（nats connection）的 `InProcessServer` 不为 nil 时，该函数即被调用以创建 connection（`net.Conn`），并将其 bind 到 server 的 connection 上。

# Go 的 consumer driven interface

> 类型通过实现其方法来满足接口。这里没有显式的意图声明，也没有“implements”关键字。隐式接口将接口的定义与其实现解耦，因此该实现可以无需预先约定而出现在任何包中。

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> 如果某个类型仅用于实现某个接口，且在该接口之外绝不会拥有导出的其他方法，则无需导出该类型本身。

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- 上述 interface design 充分体现了 Go 中常提及的 consumer defined interface 与 structural typing（duck typing），因此在此一并介绍该主题。

```go
// nats-go/nats.go

// Options 可用于创建自定义连接。
type Options struct {
	// Url 表示客户端将要连接的单个 NATS server url。
	// 如果同时设置了 Servers 选项，则它会成为
	// Servers 数组中的第一个服务器。
	Url string

	// InProcessServer 表示在同一进程内运行的 NATS server。
	// 如果设置了此项，我们将尝试直接连接到该服务器，
	// 而不是使用外部 TCP conns。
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

- 让我们再次回到代码。在 nats.go client 中，`InProcessServer` option struct field 被定义为仅执行 `InProcessConn` 的 `InProcessConnProvider` interface。

```go
// nats-server/server/server.go

// InProcessConn 返回到服务器的进程内连接，从而避免在同一进程内
// 实现本地连接时需要使用 TCP listener。无论 DontListen 选项的
// 状态如何，都可以使用此方法。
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

- 然而，实际传入该字段的 type 是 nats-server 的 `Server`，它不仅实现了 InProcessConn，还承担着诸多其他功能。
- 其原因在于，在该情境下 client 所关注的仅仅是对方是否提供了 `InProcessConn` 这一 interface，而其余功能并无实质重要性。
- 因此，nats.go client 仅定义并使用了名为 `InProcessConnProvider` 的 consumer defined interface，该接口只规定了 `InProcessConn() (net.Conn, error)` 这一单一功能。

# 结论

- 本文简要阐述了 NATS 的 embedded mode 及其工作原理，并探讨了可通过 NATS 源码得以印证的 Go 语言 consumer defined interface。
- 谨希望上述信息能为出于类似目的使用 NATS 的开发者提供助益，本文至此告一段落。