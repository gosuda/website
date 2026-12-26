---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Konfiguration af indlejret NATS server i Go applikationer og in-process kommunikationsstruktur
description: Behandler konfigurationsmetoden til indlejring og afvikling af en NATS broker (nats-server/v2) i en Go proces samt in-memory kommunikation baseret på InProcessConn og design af consumer defined interfaces.
language: da
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Getting started

## Om NATS

> Softwareapplikationer og -tjenester har behov for at udveksle data. NATS er en infrastruktur, der muliggør en sådan dataudveksling, segmenteret i form af meddelelser. Vi kalder dette en "**message oriented middleware**".
>
> Med NATS kan applikationsudviklere:
>
> - Ubesværet opbygge distribuerede og skalerbare client-server applikationer.
> - Lagre og distribuere data i realtid på en generel måde. Dette kan fleksibelt opnås på tværs af forskellige miljøer, sprog, cloud providers og on-premises systemer.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS er en message broker konstrueret i Go.

## Embedded NATS

> Hvis din applikation er skrevet i Go, og hvis det passer til dit anvendelsesområde og dine deployment scenarier, kan du endda indlejre en NATS server i din applikation.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- En bemærkelsesværdig egenskab ved NATS er, at applikationer konstrueret i Go understøtter embedded mode.
- Med andre ord er man ikke begrænset til den konventionelle tilgang for en message broker, hvor en separat broker server startes og kommunikerer med applikationens client; selve brokeren kan indlejres (embed) direkte i en applikation udviklet i Go.

## Fordele og anvendelsesområder for embedded NATS

- Der findes en veludarbejdet [Youtube video](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN), hvortil der henvises i stedet for en yderligere redegørelse.
- Selv uden at udrulle en separat message broker server kan man konstruere en modular monolith applikation for at opnå separation of concerns og samtidig drage fordel af at indlejre NATS i embedded mode. Desuden muliggør dette single binary deployment.
- Det kan anvendes hensigtsmæssigt ikke blot på platforme uden netværk (wasm), men også i offline-first applikationer.

# Eksempel fra den officielle dokumentation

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

    // Initialiser en ny server med options
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Start serveren via en goroutine
    go ns.Start()

    // Afvent, at serveren er klar til forbindelser
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Opret forbindelse til serveren
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Abonner på subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Udskriv meddelelsesdata
        data := string(msg.Data)
        fmt.Println(data)

        // Luk serveren ned (valgfrit)
        ns.Shutdown()
    })

    // Publicer data til subject
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Afvent serverens nedlukning
    ns.WaitForShutdown()
}
```

- Dette er det [eksempel på Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o), som den officielle NATS dokumentation henviser til; følger man imidlertid denne eksempelkode ordret, vil kommunikationen ikke finde sted i embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Hvis man afvikler den pågældende Go fil med `go run .`, mens man overvåger netværkstrafikken til og fra [localhost](http://localhost)(127.0.0.1) via kommandoen `watch 'netstat -an | grep 127.0.0.1'`, kan man konstatere, at der tilføjes nye netværksforespørgsler, der udgår fra NATS' standardport `4222`.

# Korrekte konfigurationer til embedding mode

- For at kommunikationen skal foregå i embedded mode som tilsigtet, er følgende to options påkrævede.
  - Client: Option `InProcessServer` skal angives.
  - Server: Flaget `DontListen` i `Server.Options` skal eksplicit sættes til `true`.
- Disse dele er ikke officielt dokumenterede, og oprindelsen til denne funktionalitet kan spores gennem den pågældende [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Denne PR tilføjer tre ting:
  >
  > 1. Funktionen `InProcessConn()` til `Server`, som opbygger en `net.Pipe` for at etablere en forbindelse til NATS serveren uden brug af TCP sockets
  > 2. Option `DontListen`, som instruerer NATS serveren om ikke at lytte på den sædvanlige TCP listener
  > 3. Kanalen `startupComplete`, som lukkes umiddelbart før `AcceptLoop` startes, og som `readyForConnections` afventer
  >
  > Hovedmotivationen bag dette er, at vi har en applikation, som kan køre enten i monolith (single-process) mode eller polylith (multi-process) mode. Vi ønsker af hensyn til enkelheden at kunne anvende NATS i begge tilstande, men monolith mode skal kunne understøtte en række platforme, hvor åbning af socket connections enten ikke giver mening (mobile) eller simpelthen ikke er muligt (WASM). Disse ændringer gør det muligt for os i stedet at anvende NATS fuldstændigt in-process.
  >
  > En ledsagende PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) tilføjer understøttelse på client siden.
  >
  > Dette er min første PR til dette projekt, så jeg beklager på forhånd, hvis jeg har overset noget åbenlyst nogen steder.
  >
  > /cc @nats-io/core

# Fungerende eksempel til embedded mode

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
		// For at konfigurere den indlejrede NATS server
		// sættes DontListen til true
		DontListen: true,
	}

	// Initialiser en ny server med options
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Start serveren via en goroutine
	go ns.Start()

	// Afvent, at serveren er klar til forbindelser
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Opret forbindelse til serveren via en in-process connection
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Abonner på subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Udskriv meddelelsesdata
		data := string(msg.Data)
		fmt.Println(data)

		// Luk serveren ned (valgfrit)
		ns.Shutdown()
	})

	// Publicer data til subject
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Afvent serverens nedlukning
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Nu kan det konstateres, at der som tilsigtet ikke opstår yderligere network hops.

# Under the hood

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Dette er et sequence diagram, der illustrerer, hvilke funktioner der eksekveres internt og på hvilken måde, når den pågældende kode afvikles i `main.go`. Hovedpunkterne kan sammenfattes som følger:
  - Med `DontListen: true` springer serveren den client listening phase over, som benævnes `AcceptLoop`.
  - Hvis `InProcessServer` er aktiveret blandt clientens Connect options, oprettes en in-memory connection, en pipe etableres via `net.Pipe`, og enden af pipen returneres til clienten som typen `net.Conn`.
  - Client og server udfører in-process communication gennem denne forbindelse.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Vent på clients.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Først springer serveren den client listening phase over, der kaldes `AcceptLoop`, dersom `DontListen` er sat til true.

```go
// nats-server/server/server.go

// AcceptLoop er eksporteret for at lette testning.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Hvis funktionen afsluttes, før listener er opsat korrekt,
	// skal det sikres, at kanalen lukkes.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Tag et snapshot af server options.
	opts := s.getOpts()

	// Opsæt tilstand, der muliggør nedlukning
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

	// Underret hvis TLS er aktiveret.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Hvis serveren blev startet med RANDOM_PORT (-1), vil opts.Port være lig
	// med 0 i begyndelsen af denne funktion. Derfor skal den faktiske port hentes
	if opts.Port == 0 {
		// Skriv den opløste port tilbage til options.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Nu hvor porten er sat (hvis den var sat til RANDOM), sættes
	// serverens info Host/Port med værdier fra enten Options eller
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Hold styr på client connect URLs. De kan blive nødvendige senere.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Signaler at nye clients ikke længere accepteres
				s.ldmCh <- true
				// Afvent nu nedlukning (Shutdown)...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Giv den kaldende part besked om, at serveren er klar
	close(clr)
	clr = nil
}
```

- Til orientering udfører funktionen AcceptLoop følgende processer. Da der er tale om elementer relateret til netværkskommunikation, såsom `TLS` og `hostPort`, som er overflødige ved in-process communication, kan disse uproblematisk udelades.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect forsøger at oprette forbindelse til NATS systemet.
// URL'en kan indeholde brugernavn/adgangskode semantik, f.eks. nats://derek:pass@localhost:4222
// Kommaseparerede arrays understøttes også, f.eks. urlA, urlB.
// Options starter med standardværdierne, men kan tilsidesættes.
// For at oprette forbindelse til en NATS servers websocket port benyttes `ws` eller `wss` skemaet, såsom
// `ws://localhost:8080`. Bemærk, at websocket skemaer ikke kan blandes med andre (nats/tls).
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

// Options kan anvendes til at oprette en tilpasset forbindelse.
type Options struct {
	// Url repræsenterer en enkelt NATS server URL, som clienten
	// vil oprette forbindelse til. Hvis Servers option også er sat,
	// bliver den den første server i Servers arrayet.
	Url string

	// InProcessServer repræsenterer en NATS server, der kører i den
	// samme proces. Hvis denne er sat, forsøges der at oprette forbindelse
	// direkte til serveren i stedet for at anvende eksterne TCP forbindelser.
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

- Funktionen `Connect`, som etablerer forbindelsen mellem nats server og nats client, gør det muligt at konfigurere client URL og connect Option, og i den `Options` struct, der samler disse options, findes feltet `InProcessServer` af interface typen `InProcessConnProvider`.

```go
// main.go i eksempelkoden

// Initialiser en ny server med options
ns, err := server.NewServer(opts)

//...

// Opret forbindelse til serveren via en in-process connection
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Når man ved kald af Connect fra nats client overfører `nats.InProcessServer(ns)` til feltet `InProcessServer`,

```go
// nats-go/nats.go

// InProcessServer er en Option, der forsøger at etablere en direkte forbindelse til en NATS server,
// som kører i processen, i stedet for at oprette forbindelse via TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- erstattes optionens InProcessServer med den indlejrede nats server,

```go
// nats-go/nats.go

// createConn opretter forbindelse til serveren og indpakker de passende
// bufio strukturer. Den håndterer korrekt situationer, hvor der allerede
// eksisterer en forbindelse.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Hvis vi har en reference til en in-process server, etableres en
	// forbindelse ved hjælp af denne.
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

- og det pågældende interface eksekverer `InProcessConn` på `InProcessServer` i funktionen `createConn`, som opretter forbindelsen, når optionen `InProcessServer` ikke er nil (det vil sige er gyldig),

```go
// nats-server/server/server.go

// InProcessConn returnerer en in-process forbindelse til serveren,
// hvilket eliminerer behovet for en TCP listener til lokal konnektivitet
// i den samme proces. Dette kan anvendes uanset tilstanden
// for DontListen optionen.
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

- hvorved den `InProcessConn`, der er implementeret på serveren, kaldes og eksekveres.
- Denne funktion kaldes fra `nats.go`, som er Go clienten til NATS, når `InProcessServer` på nc (nats connection) ikke er nil; den opretter en forbindelse (`net.Conn`) og binder denne til serverens forbindelse.

# Consumer driven interface i Go

> En type implementerer et interface ved at implementere dets metoder. Der er ingen eksplicit hensigtserklæring og intet "implements" nøgleord. Implicitte interfaces afkobler definitionen af et interface fra dets implementation, som således kan optræde i enhver pakke uden forudgående aftale.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Hvis en type kun eksisterer for at implementere et interface og aldrig vil have eksporterede metoder ud over det pågældende interface, er der intet behov for at eksportere selve typen.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Dette interface design illustrerer på fortræffelig vis det, man i Go typisk betegner som consumer defined interface og structural typing (duck typing), hvorfor dette emne ligeledes vil blive præsenteret her.

```go
// nats-go/nats.go

// Options kan anvendes til at oprette en tilpasset forbindelse.
type Options struct {
	// Url repræsenterer en enkelt NATS server URL, som clienten
	// vil oprette forbindelse til. Hvis Servers option også er sat,
	// bliver den den første server i Servers arrayet.
	Url string

	// InProcessServer repræsenterer en NATS server, der kører i den
	// samme proces. Hvis denne er sat, forsøges der at oprette forbindelse
	// direkte til serveren i stedet for at anvende eksterne TCP forbindelser.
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

- Lad os vende tilbage til koden. I nats.go clienten er option struct feltet `InProcessServer` defineret med interfacet `InProcessConnProvider`, som udelukkende udfører `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn returnerer en in-process forbindelse til serveren,
// hvilket eliminerer behovet for en TCP listener til lokal konnektivitet
// i den samme proces. Dette kan anvendes uanset tilstanden
// for DontListen optionen.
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

- Den type, der faktisk indsættes i dette felt, er imidlertid `Server` fra nats-server, som varetager en lang række funktioner ud over InProcessConn.
- Årsagen hertil er, at clientens eneste interesse i denne sammenhæng er, hvorvidt interfacet `InProcessConn` udstilles eller ej, mens de øvrige egenskaber er af underordnet betydning.
- Derfor definerer og anvender nats.go clienten udelukkende et consumer defined interface ved navn `InProcessConnProvider`, som alene specificerer funktionaliteten `InProcessConn() (net.Conn, error)`.

# Konklusion

- Denne artikel har kortfattet gennemgået NATS' embedded mode, dets virkemåde samt det consumer defined interface princip i Go, som kan iagttages gennem NATS' kildekode.
- Det er håbet, at disse oplysninger må være til gavn for dem, der anvender NATS til ovennævnte formål, og hermed afsluttes denne gennemgang.