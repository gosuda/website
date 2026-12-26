---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Goアプリケーションにおけるembedded NATS serverの構成とin-process通信構造
description: Goプロセス内部にNATS broker(nats-server/v2)をembedして起動する設定方法と、InProcessConnに基づくin-memory通信およびconsumer defined interfaceの設計について論じる。
language: ja
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Getting started

## About NATS

> ソフトウェアアプリケーションおよびサービスはデータを交換する必要がある。NATSとは、messageの形式で分割されたそのようなデータ交換を可能にするインフラストラクチャである。これを「**message oriented middleware**」と呼ぶ。
>
> NATSを使用することで、アプリケーション開発者は以下を実現できる。
>
> - 分散型でスケーラブルなclient-serverアプリケーションを容易に構築する。
> - 一般的な方法でデータをリアルタイムに保存および配信する。これは多様な環境、言語、クラウドプロバイダ、およびオンプレミスシステム全体にわたって柔軟に実現できる。
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATSはGoで構成されたmessage brokerである。

## Embedded NATS

> アプリケーションがGoで記述されており、かつそれがユースケースおよびデプロイメントシナリオに適合する場合、NATS serverをアプリケーション内部にembedすることすら可能である。

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- そしてNATSには特異な点があり、Goで構成されたアプリケーションの場合、embedded modeをサポートしているということである。
- すなわち、message brokerの一般的な方式である別個のbroker serverを起動した後に当該serverとアプリケーションのclientを通じて通信する構造ではなく、broker自体をGoで作成されたアプリケーションにembedできるということである。

## Benefits and use cases of embedded NATS

- 詳細に説明された[Youtube動画](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN)が存在するため、動画へのリンクをもって代替する。
- 別個のmessage broker serverをデプロイしなくとも、modular monolith applicationを構築してseparate of concernを達成しつつ、NATSをembeddedとして組み込める利点を享受することができる。さらに、single binary deploymentも可能となる。
- platform with no network(wasm)のみならず、offline-first applicationにおいても有用に活用することができる。

# Example on official docs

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

    // optionsを用いて新しいserverを初期化する
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // goroutine経由でserverを起動する
    go ns.Start()

    // serverが接続を受け入れる準備ができるまで待機する
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // serverに接続する
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // subjectをsubscribeする
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // messageのデータを出力する
        data := string(msg.Data)
        fmt.Println(data)

        // serverをshutdownする(任意)
        ns.Shutdown()
    })

    // subjectへデータをpublishする
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // serverのshutdownを待機する
    ns.WaitForShutdown()
}
```

- NATS公式ドキュメントが提示している[Embedded NATSの例](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o)であるが、当該サンプルコードの通りに実行した場合、embedding modeによるcommunicationは行われない。

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- `watch 'netstat -an | grep 127.0.0.1'` commandを通じて[localhost](http://localhost)(127.0.0.1)を行き来するnetworkを確認しながら`go run .`によって当該go fileを実行すると、NATSのdefault portである`4222`から発信される新たなネットワーク要求が追加されることが観察できる。

# Right configurations for embedding mode

- 意図した通りにembedded modeで通信を行うためには、以下の二つのoptionが必要である。
  - Client: `InProcessServer` optionを指定しなければならない。
  - Server: `Server.Options`において`DontListen`というflagを`true`として明示しなければならない。
- 当該部分は公式にドキュメント化されていないが、この機能の起源は該当の[PR](https://github.com/nats-io/nats-server/pull/2360)を通じて把握することができる。

  > このPRは以下の三点を追加する。
  >
  > 1. TCP socketを使用せずにNATS serverへの接続を得るために`net.Pipe`を構築する、`Server`に対する`InProcessConn()` 関数
  > 2. 通常のTCP listenerでlistenしないようNATS serverに指示する`DontListen` option
  > 3. `AcceptLoop`の開始直前にcloseされ、`readyForConnections`が待機する対象となる`startupComplete` channel
  >
  > これを行う主たる動機は、monolith(single-process) modeまたはpolylith(multi-process) modeのいずれでも実行可能なアプリケーションを有している点にある。簡潔さのために両modeでNATSを使用したいが、monolith modeはsocket接続を開くことが合理的ではない(mobile)か、あるいは単に不可能である(WASM)多様なプラットフォームに対応できなければならない。これらの変更により、代わりにNATSを完全にin-processで使用することが可能になる。
  >
  > 付随するPR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) によってclient側のサポートが追加される。
  >
  > これは本プロジェクトに対する私にとって最初のPRであるため、どこか明白な見落としがあればあらかじめ謝罪する。
  >
  > /cc @nats-io/core

# Working Example for embedded mode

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
		// embedded NATS serverを構成するため
		// DonListenをtrueに設定する
		DontListen: true,
	}

	// optionsを用いて新しいserverを初期化する
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// goroutine経由でserverを起動する
	go ns.Start()

	// serverが接続を受け入れる準備ができるまで待機する
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// in-process connection経由でserverに接続する
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// subjectをsubscribeする
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// messageのデータを出力する
		data := string(msg.Data)
		fmt.Println(data)

		// serverをshutdownする(任意)
		ns.Shutdown()
	})

	// subjectへデータをpublishする
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// serverのshutdownを待機する
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- これにより、意図した通りに追加のnetwork hopが発生しないことが確認できる。

# Under the hood

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- 当該コードを`main.go`で実行した際に、内部的にいかなる関数がどのように作動するかを示したsequence diagramであり、その骨子を説明すると以下の通りである。
  - `DontListen: true`を通じて、serverは`AcceptLoop`というclient listening phaseを省略する。
  - clientのConnect optionのうち`InProcessServer`が有効化された場合、in-memory connectionを生成し、`net.Pipe`を通じてpipeを作成した後、end of pipeをclientに`net.Conn` typeとして返却する。
  - clientとserverが当該connectionを通じてin-process communicationを実行する。

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// clientを待機する。
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- まず`DontListen`がtrueである場合、`AcceptLoop`というclient listening phaseを省略する。

```go
// nats-server/server/server.go

// AcceptLoopはテストを容易にするためにexportされている。
func (s *Server) AcceptLoop(clr chan struct{}) {
	// listenerが適切に設定される前に終了する場合、
	// channelを確実にcloseする。
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// server optionsのsnapshotを取得する。
	opts := s.getOpts()

	// shutdownを可能にする状態を設定する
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

	// TLSが有効化されていることを通知する。
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// serverがRANDOM_PORT (-1)で起動された場合、この関数の開始時点で
	// opts.Portは0に等しくなる。そのため、実際のportを取得する必要がある
	if opts.Port == 0 {
		// 解決されたportをoptionsへ書き戻す。
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// portが設定されたので(RANDOMに設定されていた場合)、
	// serverのinfo Host/PortをOptionsまたは
	// ClientAdvertiseのいずれかの値で設定する。
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// client connect URLsを追跡する。後で必要になる可能性がある。
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// 新規clientを受け入れていないことを通知する
				s.ldmCh <- true
				// ここでShutdownを待機する...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// 呼び出し元に準備完了を通知する
	close(clr)
	clr = nil
}
```

- 参考までに、AcceptLoop関数は以下のような過程を実行する。`TLS`や`hostPort`といったnetwork通信に関連する部分であり、in-process communicationを行う場合には不要となる部分であるため、省略しても差し支えない部分である。

## Client

### InProcessServer

```go

// nats-go/nats.go

// ConnectはNATSシステムへの接続を試みる。
// urlにはusername/passwordセマンティクスを含めることができる。例: nats://derek:pass@localhost:4222
// カンマ区切りの配列もサポートされる。例: urlA, urlB。
// Optionsはdefault値から始まるが、上書きすることが可能である。
// NATS Serverのwebsocket portへ接続するには、`ws://localhost:8080`のように
// `ws`または`wss`スキームを使用する。websocketスキームは他のスキーム(nats/tls)と混在できない点に注意されたい。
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

// Optionsはカスタマイズされたconnectionを作成するために使用できる。
type Options struct {
	// Urlはclientが接続する単一のNATS server urlを表す。
	// Servers optionも設定されている場合、
	// Servers配列における最初のserverとなる。
	Url string

	// InProcessServerは同一プロセス内で実行されているNATS serverを表す。
	// これが設定されている場合、外部TCP connsを使用する代わりに
	// serverへ直接接続することを試みる。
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

- nats serverとnats clientの接続を行う`Connect`関数はclient URLとconnect Optionを設定することができ、当該Option群を集約したOptions structには`InProcesConnProvider` interface typeの`InProcessServer`というfieldが存在する。

```go
// サンプルコードのmain.go

// optionsを用いて新しいserverを初期化する
ns, err := server.NewServer(opts)

//...

// in-process connection経由でserverに接続する
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- nats clientにおいてConnectを行う際、`InProcessServer` fieldとして`nats.InProcessServer(ns)`を渡すと

```go
// nats-go/nats.go

// InProcessServerはTCP経由でdialする代わりに、
// プロセス内で実行されているNATS serverへの直接接続を確立しようとするOptionである。
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- optionのInProcessServerがembedded nats serverへと置き換えられ、

```go
// nats-go/nats.go

// createConnはserverへ接続し、適切な
// bufio構造体をラップする。既存のconnectionが存在する
// 場合にも適切に処理を行う。
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// in-process serverへの参照を有している場合、
	// それを用いてconnectionを確立する。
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

- 当該interfaceはconnectionを作成する`createConn`関数において、`InProcessServer` optionがnilではない(validな)場合に、optionに保持されているInProcessServerの`InProcesConn`を実行しながら

```go
// nats-server/server/server.go

// InProcessConnはserverへのin-process connectionを返却し、
// 同一プロセス内のローカル接続のためにTCP listenerを使用する
// 必要性を回避する。これはDontListen optionの状態に
// かかわらず使用することができる。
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

- serverに実装された`InProcessConn`を呼び出して実行する。
- 当該functionは、natsのgo clientである`nats.go`においてnc(nats connection)の`InProcessServer`がnilでない場合に呼び出されてconnection(`net.Conn`)を生成し、それをserverのconnectionにbindさせる。

# Consumer driven interface of Go

> 型は、そのメソッドを実装することによってインターフェースを実装する。意図の明示的な宣言はなく、「implements」キーワードも存在しない。暗黙的インターフェースは、インターフェースの定義をその実装から分離し、その結果、実装は事前の取り決めなしにあらゆるパッケージに現れることが可能となる。

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> ある型がインターフェースを実装するためだけに存在し、そのインターフェースを超えるexportされたメソッドを決して持たないのであれば、型自体をexportする必要はない。

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- 当該interface designはGoにおいて一般に言及されるconsumer defined interfaceおよびstructural typing(duck typing)を的確に体現しているため、当該主題についても併せて紹介したい。

```go
// nats-go/nats.go

// Optionsはカスタマイズされたconnectionを作成するために使用できる。
type Options struct {
	// Urlはclientが接続する単一のNATS server urlを表す。
	// Servers optionも設定されている場合、
	// Servers配列における最初のserverとなる。
	Url string

	// InProcessServerは同一プロセス内で実行されているNATS serverを表す。
	// これが設定されている場合、外部TCP connsを使用する代わりに
	// serverへ直接接続することを試みる。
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

- 再びコードへ戻ろう。nats.go clientにおいて、`InProcessServer` option struct fieldは`InProcessConn`のみを実行する`InProcessConnProvider` interfaceとして定義されている。

```go
// nats-server/server/server.go

// InProcessConnはserverへのin-process connectionを返却し、
// 同一プロセス内のローカル接続のためにTCP listenerを使用する
// 必要性を回避する。これはDontListen optionの状態に
// かかわらず使用することができる。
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

- しかしながら、そこに渡されるtypeはnats-serverの`Server`であり、InProcessConnのみならず多様な機能を実行している。
- なぜなら、当該状況におけるclientの関心事は`InProcessConn`というinterfaceが提供されているか否かのみであり、それ以外の要素はさほど重要ではないためである。
- したがって、nats.go clientは`InProcessConn() (net.Conn, error)`という機能のみを定義した`InProcessConnProvider`というconsumer defined interfaceのみを作成して使用している。

# Conclusion

- NATSのembedded modeとその作動方式、およびNATSのcodeを通じて確認することができるGoのconsumer defined interfaceについて簡潔に論じた。
- 当該情報が上記と同様の目的でNATSを使用する人々の一助となることを願い、本稿を結びたい。
