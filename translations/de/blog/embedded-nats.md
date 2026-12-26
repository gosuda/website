---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Konfiguration eines eingebetteten NATS-Servers und In-Process-Kommunikationsarchitektur in Go-Anwendungen
description: Dieser Beitrag behandelt die Konfiguration zur Einbettung und Ausführung eines NATS-Brokers (nats-server/v2) innerhalb eines Go-Prozesses, die auf InProcessConn basierende In-Memory-Kommunikation sowie den Entwurf eines Consumer-Defined-Interface.
language: de
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Getting started

## About NATS

> Softwareanwendungen und Dienste müssen Daten austauschen. NATS ist eine Infrastruktur, die einen solchen Datenaustausch, segmentiert in Form von Nachrichten, ermöglicht. Wir bezeichnen dies als eine „**message oriented middleware**“.
>
> Mit NATS können Anwendungsentwickler:
>
> - mühelos verteilte und skalierbare Client-Server-Anwendungen erstellen.
> - Daten in Echtzeit auf allgemeine Weise speichern und verteilen. Dies lässt sich flexibel über verschiedene Umgebungen, Sprachen, Cloud-Anbieter und On-Premises-Systeme hinweg realisieren.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS ist ein in Go implementierter Message Broker.

## Embedded NATS

> Wenn Ihre Anwendung in Go geschrieben ist und es zu Ihrem Anwendungsfall sowie Ihren Bereitstellungsszenarien passt, können Sie sogar einen NATS-Server in Ihre Anwendung einbetten.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- Zudem weist NATS eine Besonderheit auf: Bei in Go verfassten Anwendungen wird der embedded mode unterstützt.
- Das bedeutet, dass anstelle der bei Message Brokern üblichen Architektur, bei der ein separater Broker-Server gestartet wird und über den Client der Anwendung mit diesem Server kommuniziert wird, der Broker selbst in die in Go entwickelte Anwendung eingebettet (embed) werden kann.

## Benefits and use cases of embedded NATS

- Da ein anschauliches [Youtube-Video](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN) existiert, wird an dieser Stelle auf den Link zum Video verwiesen.
- Selbst ohne Bereitstellung eines separaten Message-Broker-Servers lässt sich eine modular monolith application erstellen, um separation of concerns zu erreichen, während zugleich die Vorteile einer embedded Einbettung von NATS genutzt werden können. Darüber hinaus wird auch ein single binary deployment möglich.
- Dies lässt sich nicht nur auf einer platform with no network (wasm), sondern auch in einer offline-first application nutzbringend einsetzen.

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

    // Neuen Server mit Optionen initialisieren
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Den Server über eine goroutine starten
    go ns.Start()

    // Warten, bis der Server für Verbindungen bereit ist
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Mit dem Server verbinden
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Das subject abonnieren
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Nachrichtendaten ausgeben
        data := string(msg.Data)
        fmt.Println(data)

        // Den Server herunterfahren (optional)
        ns.Shutdown()
    })

    // Daten auf dem subject veröffentlichen
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Auf das Herunterfahren des Servers warten
    ns.WaitForShutdown()
}
```

- Dies ist das in der offiziellen NATS-Dokumentation verlinkte [Beispiel für Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o); folgt man jedoch genau diesem Beispielcode, erfolgt die Kommunikation nicht im embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Wenn man mithilfe des Befehls `watch 'netstat -an | grep 127.0.0.1'` den Netzwerkverkehr über [localhost](http://localhost)(127.0.0.1) überwacht und die entsprechende Go-Datei mit `go run .` ausführt, zeigt sich, dass neue Netzwerkanfragen hinzugefügt werden, die vom default port `4222` von NATS ausgehen.

# Right configurations for embedding mode

- Damit die Kommunikation wie beabsichtigt im embedded mode stattfindet, sind die folgenden zwei Optionen erforderlich.
  - Client: Die Option `InProcessServer` muss übergeben werden.
  - Server: In `Server.Options` muss das Flag `DontListen` explizit auf `true` gesetzt werden.
- Diese Aspekte sind nicht offiziell dokumentiert, und der Ursprung dieser Funktionalität lässt sich anhand des entsprechenden [PR](https://github.com/nats-io/nats-server/pull/2360) nachvollziehen.

  > Dieser PR fügt drei Dinge hinzu:
  >
  > 1. Eine Funktion `InProcessConn()` in `Server`, die eine `net.Pipe` erstellt, um eine Verbindung zum NATS-Server ohne Verwendung von TCP sockets aufzubauen
  > 2. Eine Option `DontListen`, die den NATS-Server anweist, nicht auf dem üblichen TCP listener zu lauschen
  > 3. Einen Channel `startupComplete`, der unmittelbar vor dem Start von `AcceptLoop` geschlossen wird und auf den `readyForConnections` wartet
  >
  > Die Hauptmotivation hierfür besteht darin, dass wir über eine Anwendung verfügen, die entweder im Monolith-Modus (single-process) oder im Polylith-Modus (multi-process) ausgeführt werden kann. Aus Gründen der Einfachheit möchten wir NATS in beiden Modi verwenden können; der Monolith-Modus muss jedoch eine Vielzahl von Plattformen unterstützen, auf denen das Öffnen von socket connections entweder nicht sinnvoll ist (mobil) oder schlichtweg nicht möglich ist (WASM). Diese Änderungen ermöglichen es uns, NATS stattdessen vollständig in-process zu nutzen.
  >
  > Ein begleitender PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) fügt die Unterstützung auf der Client-Seite hinzu.
  >
  > Dies ist mein erster PR für dieses Projekt, daher entschuldige ich mich im Voraus, falls ich irgendwo etwas Offensichtliches übersehen habe.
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
		// zur Konfiguration des eingebetteten NATS-Servers
		// DontListen auf true setzen
		DontListen: true,
	}

	// Neuen Server mit Optionen initialisieren
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Den Server über eine goroutine starten
	go ns.Start()

	// Warten, bis der Server für Verbindungen bereit ist
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Über eine in-process connection mit dem Server verbinden
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Das subject abonnieren
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Nachrichtendaten ausgeben
		data := string(msg.Data)
		fmt.Println(data)

		// Den Server herunterfahren (optional)
		ns.Shutdown()
	})

	// Daten auf dem subject veröffentlichen
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Auf das Herunterfahren des Servers warten
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Nun ist ersichtlich, dass wie beabsichtigt kein zusätzlicher network hop stattfindet.

# Under the hood

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Dies ist ein sequence diagram, das veranschaulicht, welche Funktionen intern wie zusammenwirken, wenn der entsprechende Code in `main.go` ausgeführt wird; die wesentlichen Punkte lassen sich wie folgt zusammenfassen.
  - Durch `DontListen: true` überspringt der Server die client listening phase namens `AcceptLoop`.
  - Wird unter den Connect-Optionen des Clients `InProcessServer` aktiviert, wird eine in-memory connection erzeugt, mittels `net.Pipe` eine pipe erstellt und das Ende der pipe dem Client im Typ `net.Conn` zurückgegeben.
  - Client und Server führen über diese Verbindung eine in-process communication durch.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Auf Clients warten.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Zunächst wird in dem Fall, dass `DontListen` den Wert true besitzt, die client listening phase namens `AcceptLoop` übersprungen.

```go
// nats-server/server/server.go

// AcceptLoop wird für einfacheres Testing exportiert.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Falls wir beenden sollten, bevor der Listener ordnungsgemäß eingerichtet ist,
	// muss sichergestellt werden, dass der Channel geschlossen wird.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Momentaufnahme der Server-Optionen erstellen.
	opts := s.getOpts()

	// Zustand einrichten, der das Herunterfahren ermöglicht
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

	// Hinweis auf aktiviertes TLS ausgeben.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Wurde der Server mit RANDOM_PORT (-1) gestartet, wäre opts.Port zu Beginn
	// dieser Funktion gleich 0. Daher muss der tatsächliche Port ermittelt werden
	if opts.Port == 0 {
		// Den aufgelösten Port zurück in die Optionen schreiben.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Nachdem der Port gesetzt wurde (falls er auf RANDOM stand), werden
	// Host/Port der INFO des Servers entweder mit Werten aus Options oder
	// aus ClientAdvertise gesetzt.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Die Client-Connect-URLs nachverfolgen. Sie könnten später benötigt werden.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Signalisieren, dass keine neuen Clients mehr angenommen werden
				s.ldmCh <- true
				// Nun auf den Shutdown warten...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Dem Aufrufer mitteilen, dass wir bereit sind
	close(clr)
	clr = nil
}
```

- Hinweis: Die Funktion `AcceptLoop` führt die folgenden Schritte aus. Es handelt sich um Aspekte im Zusammenhang mit der Netzwerkkommunikation wie `TLS` oder `hostPort`, die bei einer in-process communication nicht benötigt werden und daher bedenkenlos übersprungen werden können.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect versucht, eine Verbindung zum NATS-System herzustellen.
// Die URL kann Benutzername/Passwort-Semantik enthalten, z. B. nats://derek:pass@localhost:4222
// Durch Kommas getrennte Arrays werden ebenfalls unterstützt, z. B. urlA, urlB.
// Optionen beginnen mit den Standardwerten, können aber überschrieben werden.
// Um eine Verbindung zum WebSocket-Port eines NATS-Servers herzustellen, verwenden Sie das Schema `ws` oder `wss`,
// wie etwa `ws://localhost:8080`. Beachten Sie, dass WebSocket-Schemata nicht mit anderen (nats/tls) gemischt werden können.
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

// Options kann verwendet werden, um eine benutzerdefinierte Verbindung zu erstellen.
type Options struct {
	// Url repräsentiert eine einzelne NATS-Server-URL, mit der sich der Client
	// verbinden wird. Ist die Option Servers ebenfalls gesetzt, wird sie
	// zum ersten Server im Servers-Array.
	Url string

	// InProcessServer repräsentiert einen NATS-Server, der innerhalb desselben
	// Prozesses läuft. Ist dies gesetzt, wird versucht, sich direkt mit dem Server
	// zu verbinden, anstatt externe TCP-Verbindungen zu verwenden.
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

- Die Funktion `Connect`, die die Verbindung zwischen NATS-Server und NATS-Client herstellt, erlaubt das Konfigurieren der Client-URL sowie der Connect-Optionen, und im `Options`-struct, das diese Optionen bündelt, existiert ein Feld namens `InProcessServer` vom Interface-Typ `InProcessConnProvider`.

```go
// main.go des Beispielcodes

// Neuen Server mit Optionen initialisieren
ns, err := server.NewServer(opts)

//...

// Über eine in-process connection mit dem Server verbinden
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Wenn beim Aufruf von `Connect` im NATS-Client für das Feld `InProcessServer` der Ausdruck `nats.InProcessServer(ns)` übergeben wird,

```go
// nats-go/nats.go

// InProcessServer ist eine Option, die versucht, eine direkte Verbindung zu einem
// innerhalb des Prozesses laufenden NATS-Server herzustellen, anstatt über TCP zu wählen.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- wird `InProcessServer` in den Optionen durch den eingebetteten NATS-Server ersetzt, und

```go
// nats-go/nats.go

// createConn verbindet sich mit dem Server und verpackt die entsprechenden
// bufio-Strukturen. Es verhält sich korrekt, wenn bereits eine bestehende
// Verbindung vorhanden ist.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Falls wir eine Referenz auf einen In-Process-Server haben, wird eine
	// Verbindung über diesen hergestellt.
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

- dieses Interface führt in der Verbindungserstellungsfunktion `createConn`, sofern die Option `InProcessServer` nicht nil (also gültig) ist, die Methode `InProcessConn` des in den Optionen hinterlegten `InProcessServer` aus, wodurch

```go
// nats-server/server/server.go

// InProcessConn gibt eine In-Process-Verbindung zum Server zurück
// und vermeidet so die Notwendigkeit eines TCP-Listeners für lokale Konnektivität
// innerhalb desselben Prozesses. Dies kann unabhängig vom
// Zustand der Option DontListen verwendet werden.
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

- die im Server implementierte Methode `InProcessConn` aufgerufen und ausgeführt wird.
- Diese Funktion wird vom Go-Client für NATS, `nats.go`, aufgerufen, wenn `InProcessServer` der `nc` (nats connection) nicht nil ist, um eine Verbindung (`net.Conn`) zu erstellen und diese an die Verbindung des Servers zu binden.

# Consumer driven interface of Go

> Ein Typ implementiert ein Interface, indem er dessen Methoden implementiert. Es gibt keine explizite Absichtserklärung, kein Schlüsselwort „implements“. Implizite Interfaces entkoppeln die Definition eines Interface von seiner Implementierung, die dann ohne vorherige Absprache in jedem beliebigen Package erscheinen kann.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Wenn ein Typ nur existiert, um ein Interface zu implementieren, und niemals exportierte Methoden über dieses Interface hinaus haben wird, besteht keine Notwendigkeit, den Typ selbst zu exportieren.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Da dieser Interface-Entwurf das in Go häufig erwähnte consumer defined interface sowie structural typing (duck typing) treffend veranschaulicht, soll dieses Thema im Folgenden ebenfalls vorgestellt werden.

```go
// nats-go/nats.go

// Options kann verwendet werden, um eine benutzerdefinierte Verbindung zu erstellen.
type Options struct {
	// Url repräsentiert eine einzelne NATS-Server-URL, mit der sich der Client
	// verbinden wird. Ist die Option Servers ebenfalls gesetzt, wird sie
	// zum ersten Server im Servers-Array.
	Url string

	// InProcessServer repräsentiert einen NATS-Server, der innerhalb desselben
	// Prozesses läuft. Ist dies gesetzt, wird versucht, sich direkt mit dem Server
	// zu verbinden, anstatt externe TCP-Verbindungen zu verwenden.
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

- Kehren wir zum Code zurück. Im `nats.go`-Client wurde das Options-Struct-Feld `InProcessServer` als das Interface `InProcessConnProvider` definiert, das ausschließlich `InProcessConn` ausführt.

```go
// nats-server/server/server.go

// InProcessConn gibt eine In-Process-Verbindung zum Server zurück
// und vermeidet so die Notwendigkeit eines TCP-Listeners für lokale Konnektivität
// innerhalb desselben Prozesses. Dies kann unabhängig vom
// Zustand der Option DontListen verwendet werden.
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

- Der dafür übergebene Typ ist jedoch `Server` aus `nats-server`, der nicht nur `InProcessConn`, sondern auch eine Vielzahl weiterer Funktionen bereitstellt.
- Der Grund dafür liegt darin, dass das Interesse des Clients in diesem Kontext ausschließlich der Frage gilt, ob das Interface `InProcessConn` bereitgestellt wird, während die übrigen Funktionen nicht weiter von Bedeutung sind.
- Folglich definiert und verwendet der `nats.go`-Client lediglich das consumer defined interface `InProcessConnProvider`, das ausschließlich die Funktionalität `InProcessConn() (net.Conn, error)` festlegt.

# Conclusion

- In diesem Beitrag wurden der embedded mode von NATS und seine Funktionsweise sowie das anhand des NATS-Codes erkennbare consumer defined interface in Go kurz behandelt.
- In der Hoffnung, dass diese Informationen für jene, die NATS zu den oben genannten Zwecken einsetzen, von Nutzen sind, schließt dieser Beitrag hier.
