---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Configuración de un servidor NATS embebido en aplicaciones Go y estructura de comunicación in-process
description: Aborda el método de configuración para ejecutar un broker NATS (nats-server/v2) embebido dentro de un proceso Go, la comunicación in-memory basada en InProcessConn y el diseño de una consumer-defined interface.
language: es
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Primeros pasos

## Acerca de NATS

> Las aplicaciones y los servicios de software necesitan intercambiar datos. NATS es una infraestructura que permite dicho intercambio de datos, segmentado en forma de mensajes. A esto lo denominamos un "**message oriented middleware**".
>
> Con NATS, los desarrolladores de aplicaciones pueden:
>
> - Construir sin esfuerzo aplicaciones cliente-servidor distribuidas y escalables.
> - Almacenar y distribuir datos en tiempo real de manera general. Esto puede lograrse de forma flexible a través de diversos entornos, lenguajes, proveedores de nube y sistemas on-premises.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS es un message broker escrito en Go.

## NATS embebido

> Si su aplicación está escrita en Go, y si se ajusta a su caso de uso y escenarios de despliegue, puede incluso embeber un servidor NATS dentro de su aplicación.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- Además, NATS posee una particularidad destacable: en el caso de aplicaciones desarrolladas en Go, admite el embedded mode.
- Es decir, en lugar del esquema habitual de los message brokers, consistente en desplegar un servidor broker independiente y comunicarse con él mediante el cliente de la aplicación, es posible embeber el propio broker directamente dentro de la aplicación construida en Go.

## Beneficios y casos de uso de NATS embebido

- Dado que existe un [vídeo de YouTube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN) que lo explica adecuadamente, se sustituye la explicación por dicho enlace.
- Incluso sin desplegar un servidor message broker independiente, es posible construir una modular monolith application para lograr la separation of concerns y, al mismo tiempo, aprovechar las ventajas de integrar NATS en modo embebido. Asimismo, también resulta viable el single binary deployment.
- Resulta de utilidad no solo en plataformas sin red (wasm), sino también en offline-first applications.

# Ejemplo en la documentación oficial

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

    // Inicializar un nuevo servidor con opciones
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Iniciar el servidor mediante una goroutine
    go ns.Start()

    // Esperar a que el servidor esté listo para conexiones
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Conectarse al servidor
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Suscribirse al subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Imprimir los datos del mensaje
        data := string(msg.Data)
        fmt.Println(data)

        // Apagar el servidor (opcional)
        ns.Shutdown()
    })

    // Publicar datos en el subject
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Esperar al apagado del servidor
    ns.WaitForShutdown()
}
```

- Este es el [ejemplo de Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o) enlazado por la documentación oficial de NATS; sin embargo, al proceder conforme a dicho código de ejemplo, la comunicación no se realiza en embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Si se supervisa la red que transita por [localhost](http://localhost)(127.0.0.1) mediante el comando `watch 'netstat -an | grep 127.0.0.1'` mientras se ejecuta dicho archivo Go con `go run .`, es posible observar que se añaden nuevas solicitudes de red originadas en el puerto predeterminado de NATS, `4222`.

# Configuraciones correctas para el embedding mode

- Para realizar la comunicación en embedded mode tal como se pretende, se requieren las dos opciones siguientes.
  - Client: se debe proporcionar la opción `InProcessServer`.
  - Server: en `Server.Options`, se debe establecer explícitamente en `true` el flag denominado `DontListen`.
- Dichos aspectos no se encontraban documentados oficialmente, y el origen de esta funcionalidad puede comprenderse a través del siguiente [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Este PR añade tres elementos:
  >
  > 1. La función `InProcessConn()` en `Server`, la cual construye un `net.Pipe` para obtener una conexión al servidor NATS sin utilizar TCP sockets
  > 2. La opción `DontListen`, que indica al servidor NATS que no escuche en el TCP listener habitual
  > 3. El canal `startupComplete`, que se cierra justo antes de iniciar `AcceptLoop`, y `readyForConnections` esperará a dicho cierre
  >
  > La motivación principal para esto es que disponemos de una aplicación que puede ejecutarse tanto en modo monolith (single-process) como en modo polylith (multi-process). Deseamos poder utilizar NATS para ambos modos por simplicidad, pero el modo monolith debe poder dar soporte a una variedad de plataformas donde abrir conexiones por socket no tiene sentido (móviles) o simplemente no es posible (WASM). Estos cambios nos permitirán utilizar NATS íntegramente in-process en su lugar.
  >
  > Un PR complementario, [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774), añade soporte en el lado del cliente.
  >
  > Este es mi primer PR en este proyecto, por lo que me disculpo de antemano si he pasado por alto algo evidente en algún lugar.
  >
  > /cc @nats-io/core

# Ejemplo funcional para el embedded mode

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
		// para configurar el servidor NATS embebido
		// establecer DonListen en true
		DontListen: true,
	}

	// Inicializar un nuevo servidor con opciones
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Iniciar el servidor mediante una goroutine
	go ns.Start()

	// Esperar a que el servidor esté listo para conexiones
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Conectarse al servidor mediante una conexión in-process
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Suscribirse al subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Imprimir los datos del mensaje
		data := string(msg.Data)
		fmt.Println(data)

		// Apagar el servidor (opcional)
		ns.Shutdown()
	})

	// Publicar datos en el subject
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Esperar al apagado del servidor
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Ahora se puede comprobar que, tal como se deseaba, no se produce ningún network hop adicional.

# Bajo el capó

## Resumen (TL;DR)

![diagram1](/assets/images/embedded-nats/seq1.svg)

- El diagrama anterior es un sequence diagram que muestra qué funciones operan internamente y cómo lo hacen al ejecutar dicho código desde `main.go`; sus puntos esenciales se describen a continuación.
  - Mediante `DontListen: true`, el servidor omite la fase de escucha de clientes denominada `AcceptLoop`.
  - Si entre las opciones de `Connect` del cliente se activa `InProcessServer`, se genera una in-memory connection, se crea una pipe mediante `net.Pipe` y se devuelve el extremo de la pipe al cliente como tipo `net.Conn`.
  - El cliente y el servidor llevan a cabo la in-process communication a través de dicha conexión.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Esperar a los clientes.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- En primer lugar, cuando `DontListen` es true, se omite la fase de escucha de clientes denominada `AcceptLoop`.

```go
// nats-server/server/server.go

// AcceptLoop se exporta para facilitar las pruebas.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Si salimos antes de que el listener esté configurado correctamente,
	// asegurarse de cerrar el channel.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Obtener una instantánea de las opciones del servidor.
	opts := s.getOpts()

	// Configurar el estado que permita el apagado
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

	// Alertar de que TLS está habilitado.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Si el servidor se inició con RANDOM_PORT (-1), opts.Port sería igual
	// a 0 al principio de esta función. Por lo tanto, debemos obtener el puerto real
	if opts.Port == 0 {
		// Escribir el puerto resuelto de vuelta en las opciones.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Ahora que el puerto ha sido establecido (si se configuró como RANDOM), establecer
	// el Host/Port de la información del servidor con los valores de Options o
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Mantener un registro de las URL de conexión de clientes. Podríamos necesitarlas más adelante.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Señalar que no estamos aceptando nuevos clientes
				s.ldmCh <- true
				// Ahora esperar al Shutdown...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Notificar al llamante que estamos listos
	close(clr)
	clr = nil
}
```

- A modo de referencia, la función `AcceptLoop` ejecuta los procedimientos anteriores. Se trata de aspectos relacionados con la comunicación de red, tales como `TLS` o `hostPort`, los cuales no resultan necesarios al realizar in-process communication, por lo que pueden omitirse sin inconveniente.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect intentará conectarse al sistema NATS.
// La url puede contener semántica de usuario/contraseña. p. ej. nats://derek:pass@localhost:4222
// También se admiten arreglos separados por comas, p. ej. urlA, urlB.
// Las opciones comienzan con los valores predeterminados pero pueden sobrescribirse.
// Para conectarse al puerto websocket de un servidor NATS, utilice el esquema `ws` o `wss`, como
// `ws://localhost:8080`. Tenga en cuenta que los esquemas websocket no pueden mezclarse con otros (nats/tls).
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

// Options puede utilizarse para crear una conexión personalizada.
type Options struct {
	// Url representa una única url de servidor NATS a la que el cliente
	// se conectará. Si la opción Servers también está establecida,
	// entonces se convierte en el primer servidor del arreglo Servers.
	Url string

	// InProcessServer representa un servidor NATS en ejecución dentro del
	// mismo proceso. Si se establece, intentaremos conectarnos
	// directamente al servidor en lugar de utilizar conexiones TCP externas.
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

- La función `Connect`, que lleva a cabo la conexión entre el servidor NATS y el cliente NATS, permite configurar la URL del cliente y las opciones de conexión; en el struct `Options` que agrupa dichas opciones existe un campo denominado `InProcessServer` de tipo interfaz `InProcesConnProvider`.

```go
// main.go del código de ejemplo

// Inicializar un nuevo servidor con opciones
ns, err := server.NewServer(opts)

//...

// Conectarse al servidor mediante una conexión in-process
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Cuando, al invocar `Connect` desde el cliente NATS, se pasa `nats.InProcessServer(ns)` al campo `InProcessServer`,

```go
// nats-go/nats.go

// InProcessServer es una Option que intentará establecer una conexión directa a un servidor NATS
// en ejecución dentro del proceso en lugar de marcar vía TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- el campo `InProcessServer` de la opción se sustituye por el servidor NATS embebido,

```go
// nats-go/nats.go

// createConn se conectará al servidor y envolverá las estructuras
// bufio apropiadas. Realizará la acción correcta cuando ya exista
// una conexión.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Si disponemos de una referencia a un servidor in-process, establecer una
	// conexión utilizando dicho servidor.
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

- y dicha interfaz, en la función `createConn` encargada de crear la conexión, si la opción `InProcessServer` no es `nil` (es válida), ejecuta `InProcesConn` del `InProcessServer` presente en las opciones,

```go
// nats-server/server/server.go

// InProcessConn devuelve una conexión in-process al servidor,
// evitando la necesidad de utilizar un TCP listener para la conectividad local
// dentro del mismo proceso. Esto puede utilizarse independientemente del
// estado de la opción DontListen.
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

- invocando y ejecutando así `InProcessConn` implementado en el servidor.
- Esta función se invoca desde `nats.go`, el cliente de Go de NATS, cuando el campo `InProcessServer` de `nc` (nats connection) no es `nil`, creando una conexión (`net.Conn`) y vinculándola a la conexión del servidor.

# Consumer driven interface en Go

> Un tipo implementa una interfaz al implementar sus métodos. No existe una declaración explícita de intención, ni una palabra clave "implements". Las interfaces implícitas desacoplan la definición de una interfaz de su implementación, la cual puede entonces aparecer en cualquier paquete sin acuerdo previo.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Si un tipo existe únicamente para implementar una interfaz y nunca tendrá métodos exportados más allá de esa interfaz, no hay necesidad de exportar el tipo en sí.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Dado que dicho diseño de interfaz refleja adecuadamente los conceptos comúnmente denominados consumer defined interface y structural typing (duck typing) en Go, se presenta también dicho tema de manera conjunta.

```go
// nats-go/nats.go

// Options puede utilizarse para crear una conexión personalizada.
type Options struct {
	// Url representa una única url de servidor NATS a la que el cliente
	// se conectará. Si la opción Servers también está establecida,
	// entonces se convierte en el primer servidor del arreglo Servers.
	Url string

	// InProcessServer representa un servidor NATS en ejecución dentro del
	// mismo proceso. Si se establece, intentaremos conectarnos
	// directamente al servidor en lugar de utilizar conexiones TCP externas.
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

- Volvamos nuevamente al código. En el cliente `nats.go`, el campo `InProcessServer` del struct de opciones se ha definido como la interfaz `InProcessConnProvider`, la cual únicamente lleva a cabo `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn devuelve una conexión in-process al servidor,
// evitando la necesidad de utilizar un TCP listener para la conectividad local
// dentro del mismo proceso. Esto puede utilizarse independientemente del
// estado de la opción DontListen.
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

- Sin embargo, el tipo que se suministra a dicho campo es `Server` de `nats-server`, el cual desempeña diversas funciones además de `InProcessConn`.
- Esto se debe a que, en dicho escenario, el único interés del cliente radica en si se provee o no la interfaz `InProcessConn`, no resultando de mayor relevancia el resto de sus capacidades.
- Por consiguiente, el cliente `nats.go` define y utiliza exclusivamente la consumer defined interface denominada `InProcessConnProvider`, que especifica únicamente la funcionalidad `InProcessConn() (net.Conn, error)`.

# Conclusión

- Se han abordado brevemente el embedded mode de NATS, su mecanismo de funcionamiento y la consumer defined interface de Go observable a través del código de NATS.
- Con el deseo de que esta información resulte de utilidad para quienes emplean NATS con los propósitos descritos, se da por concluido el presente artículo.