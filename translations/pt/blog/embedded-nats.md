---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Configuração de Servidor NATS Embutido em Aplicações Go e Arquitetura de Comunicação In-Process
description: Aborda o método de configuração para executar o broker NATS (nats-server/v2) embutido em um processo Go, a comunicação in-memory baseada em InProcessConn e o design de uma consumer defined interface.
language: pt
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Getting started

## About NATS

> Aplicações e serviços de software necessitam trocar dados. O NATS é uma infraestrutura que possibilita tal troca de dados, segmentada na forma de mensagens. Denominamos isto "**message oriented middleware**".
>
> Com o NATS, desenvolvedores de aplicações podem:
>
> - Construir, sem esforço, aplicações cliente-servidor distribuídas e escaláveis.
> - Armazenar e distribuir dados em tempo real de maneira geral. Isto pode ser alcançado com flexibilidade em diversos ambientes, linguagens, provedores de nuvem e sistemas on-premises.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- O NATS é um message broker construído em Go.

## Embedded NATS

> Caso a sua aplicação seja escrita em Go, e caso se adeque ao seu caso de uso e aos seus cenários de implantação, é possível até mesmo embutir um servidor NATS no interior de sua aplicação.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- Ademais, o NATS apresenta uma característica peculiar: para aplicações desenvolvidas em Go, ele oferece suporte ao embedded mode.
- Em outras palavras, em vez da arquitetura convencional de um message broker, na qual se executa um servidor broker separado e a aplicação se comunica com ele por meio de um cliente, o próprio broker pode ser embutido (embed) em uma aplicação construída em Go.

## Benefits and use cases of embedded NATS

- Existe um [vídeo no YouTube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN) que explica adequadamente o tema, razão pela qual se opta por referenciar o link do vídeo.
- Mesmo sem implantar um servidor message broker separado, é possível construir uma modular monolith application para alcançar separation of concerns e, simultaneamente, usufruir das vantagens de embutir o NATS em modo embedded. Além disso, torna-se viável o single binary deployment.
- Tal abordagem revela-se útil não apenas em plataformas sem rede (wasm), mas também em aplicações offline-first.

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

    // Inicializa um novo servidor com as opções fornecidas
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Inicia o servidor por meio de uma goroutine
    go ns.Start()

    // Aguarda até que o servidor esteja pronto para conexões
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Conecta-se ao servidor
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Subscreve ao subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Imprime os dados da mensagem
        data := string(msg.Data)
        fmt.Println(data)

        // Encerra o servidor (opcional)
        ns.Shutdown()
    })

    // Publica dados no subject
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Aguarda o encerramento do servidor
    ns.WaitForShutdown()
}
```

- Embora este seja o [exemplo de Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o) referenciado pela documentação oficial do NATS, ao seguir exatamente o código apresentado, a comunicação não ocorre em embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Ao executar o referido arquivo Go com `go run .` enquanto se monitora a rede que trafega por [localhost](http://localhost)(127.0.0.1) por meio do comando `watch 'netstat -an | grep 127.0.0.1'`, observa-se a adição de novas requisições de rede originadas da porta padrão `4222` do NATS.

# Right configurations for embedding mode

- Para que a comunicação ocorra em embedded mode conforme pretendido, são necessárias as duas opções a seguir.
  - Client: deve-se fornecer a opção `InProcessServer`.
  - Server: deve-se definir explicitamente a flag `DontListen` como `true` em `Server.Options`.
- Tais configurações não se encontravam documentadas oficialmente, sendo possível compreender a origem dessa funcionalidade por meio do referido [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Este PR adiciona três elementos:
  >
  > 1. A função `InProcessConn()` em `Server`, que constrói um `net.Pipe` para obter uma conexão com o servidor NATS sem utilizar sockets TCP
  > 2. A opção `DontListen`, que instrui o servidor NATS a não escutar no listener TCP usual
  > 3. O canal `startupComplete`, que é fechado imediatamente antes de iniciarmos o `AcceptLoop`, e pelo qual `readyForConnections` aguardará
  >
  > A principal motivação reside no fato de possuirmos uma aplicação capaz de ser executada tanto em modo monolith (single-process) quanto em modo polylith (multi-process). Desejamos utilizar o NATS em ambos os modos por questões de simplicidade; contudo, o modo monolith precisa atender a uma variedade de plataformas nas quais a abertura de conexões socket ou não faz sentido (mobile) ou simplesmente não é possível (WASM). Essas alterações nos permitirão utilizar o NATS integralmente in-process.
  >
  > Um PR complementar [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) adiciona suporte ao lado do cliente.
  >
  > Este é o meu primeiro PR neste projeto; portanto, peço desculpas antecipadamente caso eu tenha deixado passar algo óbvio em algum ponto.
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
		// para configurar o servidor NATS embutido
		// defina DontListen como true
		DontListen: true,
	}

	// Inicializa um novo servidor com as opções fornecidas
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Inicia o servidor por meio de uma goroutine
	go ns.Start()

	// Aguarda até que o servidor esteja pronto para conexões
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Conecta-se ao servidor por meio de conexão in-process
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Subscreve ao subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Imprime os dados da mensagem
		data := string(msg.Data)
		fmt.Println(data)

		// Encerra o servidor (opcional)
		ns.Shutdown()
	})

	// Publica dados no subject
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Aguarda o encerramento do servidor
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Agora, conforme pretendido, pode-se verificar que nenhum network hop adicional é gerado.

# Under the hood

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Trata-se de um sequence diagram que ilustra quais funções operam internamente e de que maneira o fazem quando o referido código é executado em `main.go`; sua essência pode ser resumida conforme abaixo.
  - Por meio de `DontListen: true`, o servidor omite a fase de client listening denominada `AcceptLoop`.
  - Caso a opção `InProcessServer` de Connect do cliente esteja ativada, cria-se uma in-memory connection, estabelece-se um pipe mediante `net.Pipe` e retorna-se a extremidade do pipe ao cliente com o tipo `net.Conn`.
  - O cliente e o servidor realizam a comunicação in-process por intermédio dessa conexão.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Aguarda por clientes.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Primeiramente, quando `DontListen` é true, omite-se a fase de client listening denominada `AcceptLoop`.

```go
// nats-server/server/server.go

// AcceptLoop é exportada para facilitar os testes.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Caso saiamos antes que o listener esteja configurado adequadamente,
	// assegure-se de fechar o canal.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Obtém um snapshot das opções do servidor.
	opts := s.getOpts()

	// Configura o estado que permite o encerramento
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

	// Alerta caso TLS esteja habilitado.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Caso o servidor tenha sido iniciado com RANDOM_PORT (-1), opts.Port será igual
	// a 0 no início desta função. Portanto, precisamos obter a porta real
	if opts.Port == 0 {
		// Escreve a porta resolvida de volta nas opções.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Agora que a porta foi definida (caso estivesse configurada como RANDOM), define o
	// Host/Port de info do servidor com os valores de Options ou de
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Mantém o registro das URLs de conexão do cliente. Podemos precisar delas posteriormente.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Sinaliza que não estamos aceitando novos clientes
				s.ldmCh <- true
				// Agora aguarda pelo Shutdown...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Informa ao chamador que estamos prontos
	close(clr)
	clr = nil
}
```

- A título de observação, a função `AcceptLoop` executa os procedimentos acima. Por se tratar de aspectos relacionados à comunicação de rede, tais como `TLS` ou `hostPort`, que se tornam desnecessários em uma comunicação in-process, eles podem ser omitidos sem prejuízo.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect tentará conectar-se ao sistema NATS.
// A URL pode conter semântica de username/password. ex.: nats://derek:pass@localhost:4222
// Arrays separados por vírgula também são suportados, ex.: urlA, urlB.
// As opções iniciam com os valores padrão, mas podem ser sobrescritas.
// Para conectar-se à porta websocket de um servidor NATS, utilize o esquema `ws` ou `wss`, tal como
// `ws://localhost:8080`. Note que esquemas websocket não podem ser misturados com outros (nats/tls).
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

// Options pode ser utilizada para criar uma conexão personalizada.
type Options struct {
	// Url representa uma única URL de servidor NATS à qual o cliente
	// se conectará. Caso a opção Servers também esteja definida, ela
	// passa a ser o primeiro servidor no array Servers.
	Url string

	// InProcessServer representa um servidor NATS em execução no
	// mesmo processo. Caso esteja definida, tentaremos conectar
	// diretamente ao servidor em vez de utilizar conexões TCP externas.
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

- A função `Connect`, responsável por estabelecer a conexão entre o servidor NATS e o cliente NATS, permite configurar a URL do cliente e as opções de conexão; ademais, a struct `Options`, que agrega tais opções, dispõe do campo `InProcessServer` do tipo de interface `InProcessConnProvider`.

```go
// main.go of example code

// Inicializa um novo servidor com as opções fornecidas
ns, err := server.NewServer(opts)

//...

// Conecta-se ao servidor por meio de conexão in-process
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Quando, ao executar `Connect` no cliente NATS, passa-se `nats.InProcessServer(ns)` para o campo `InProcessServer`,

```go
// nats-go/nats.go

// InProcessServer é uma Option que tentará estabelecer uma conexão direta com um servidor NATS
// em execução no mesmo processo em vez de discar via TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- o campo `InProcessServer` das opções é substituído pelo servidor NATS embutido, e

```go
// nats-go/nats.go

// createConn conectará ao servidor e encapsulará as estruturas
// bufio apropriadas. Ela procederá corretamente quando uma conexão
// existente estiver estabelecida.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Caso tenhamos uma referência a um servidor in-process, estabelece uma
	// conexão utilizando-o.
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

- na função `createConn`, incumbida de criar a conexão, caso a opção `InProcessServer` não seja nil (seja válida), executa-se `InProcessConn` do `InProcessServer` contido na opção,

```go
// nats-server/server/server.go

// InProcessConn retorna uma conexão in-process com o servidor,
// evitando a necessidade de utilizar um listener TCP para conectividade local
// no mesmo processo. Isto pode ser utilizado independentemente do
// estado da opção DontListen.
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

- invocando e executando `InProcessConn` implementado no servidor.
- Essa função é chamada em `nats.go`, o cliente Go do NATS, sempre que `InProcessServer` de `nc` (nats connection) não for nil, criando uma conexão (`net.Conn`) e vinculando-a (bind) à conexão do servidor.

# Consumer driven interface of Go

> Um tipo implementa uma interface ao implementar os seus métodos. Não há declaração explícita de intenção, nem palavra-chave "implements". Interfaces implícitas desacoplam a definição de uma interface da sua implementação, a qual pode então aparecer em qualquer pacote sem arranjo prévio.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Se um tipo existe apenas para implementar uma interface e jamais terá métodos exportados além dessa interface, não há necessidade de exportar o próprio tipo.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Esse design de interface exemplifica de maneira precisa os conceitos comumente conhecidos em Go como consumer defined interface e structural typing (duck typing), motivo pelo qual este tópico também será apresentado.

```go
// nats-go/nats.go

// Options pode ser utilizada para criar uma conexão personalizada.
type Options struct {
	// Url representa uma única URL de servidor NATS à qual o cliente
	// se conectará. Caso a opção Servers também esteja definida, ela
	// passa a ser o primeiro servidor no array Servers.
	Url string

	// InProcessServer representa um servidor NATS em execução no
	// mesmo processo. Caso esteja definida, tentaremos conectar
	// diretamente ao servidor em vez de utilizar conexões TCP externas.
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

- Retornemos ao código. No cliente `nats.go`, o campo `InProcessServer` da struct de opções foi definido pela interface `InProcessConnProvider`, a qual executa exclusivamente `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn retorna uma conexão in-process com o servidor,
// evitando a necessidade de utilizar um listener TCP para conectividade local
// no mesmo processo. Isto pode ser utilizado independentemente do
// estado da opção DontListen.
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

- Todavia, o tipo efetivamente atribuído a esse campo é `Server`, de `nats-server`, que desempenha diversas outras funcionalidades além de `InProcessConn`.
- Isso ocorre porque, nesse contexto, o interesse do cliente restringe-se exclusivamente a verificar se a interface `InProcessConn` é fornecida ou não, sendo irrelevantes os demais recursos.
- Por conseguinte, o cliente `nats.go` define e utiliza exclusivamente a consumer defined interface `InProcessConnProvider`, que especifica apenas a funcionalidade `InProcessConn() (net.Conn, error)`.

# Conclusion

- Neste artigo, abordou-se brevemente o embedded mode do NATS, seu mecanismo de funcionamento e o conceito de consumer defined interface em Go, evidenciado por meio do código-fonte do NATS.
- Encerra-se este texto na expectativa de que as informações apresentadas sejam úteis àqueles que utilizam o NATS para os propósitos aqui discutidos.