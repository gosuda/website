---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Configuration d'un serveur NATS embedded dans une application Go et architecture de communication in-process
description: Présente la méthode de configuration permettant d'intégrer et d'exécuter un broker NATS (nats-server/v2) au sein d'un processus Go, ainsi que la communication in-memory fondée sur InProcessConn et la conception d'interfaces définies par le consommateur.
language: fr
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Premiers pas

## À propos de NATS

> Les applications logicielles et les services doivent échanger des données. NATS est une infrastructure qui permet un tel échange de données, segmentées sous la forme de messages. Nous appelons cela un « **message oriented middleware** ».
>
> Avec NATS, les développeurs d'applications peuvent :
>
> - Construire sans effort des applications client-serveur distribuées et scalables.
> - Stocker et distribuer des données en temps réel de manière générale. Cela peut être réalisé de façon flexible à travers divers environnements, langages, fournisseurs cloud et systèmes on-premises.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS est un message broker écrit en Go.

## Embedded NATS

> Si votre application est écrite en Go, et si cela correspond à votre cas d'usage et à vos scénarios de déploiement, vous pouvez même intégrer un serveur NATS à l'intérieur de votre application.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- De plus, NATS présente une particularité : pour les applications développées en Go, il prend en charge l'embedded mode.
- Autrement dit, plutôt que de recourir à l'approche habituelle d'un message broker consistant à exécuter un serveur broker distinct puis à communiquer avec celui-ci via le client de l'application, il est possible d'intégrer (embed) le broker lui-même dans l'application écrite en Go.

## Avantages et cas d'usage de l'embedded NATS

- Il existe une [vidéo YouTube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN) bien expliquée, à laquelle je renvoie par ce lien.
- Sans déployer de serveur message broker distinct, il est possible de construire une modular monolith application afin d'assurer la separation of concerns tout en bénéficiant de l'intégration de NATS en mode embedded. En outre, un single binary deployment devient également réalisable.
- Cette approche peut être utilisée efficacement non seulement sur une platform with no network(wasm), mais également dans des offline-first applications.

# Exemple issu de la documentation officielle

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

    // Initialiser un nouveau serveur avec les options
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Démarrer le serveur via une goroutine
    go ns.Start()

    // Attendre que le serveur soit prêt pour les connexions
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Se connecter au serveur
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // S'abonner au subject
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Afficher les données du message
        data := string(msg.Data)
        fmt.Println(data)

        // Arrêter le serveur (facultatif)
        ns.Shutdown()
    })

    // Publier des données sur le subject
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Attendre l'arrêt du serveur
    ns.WaitForShutdown()
}
```

- Il s'agit de [l'exemple d'Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o) référencé par la documentation officielle de NATS ; toutefois, si l'on procède conformément à ce code d'exemple, la communication ne s'effectue pas en embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- En exécutant ce fichier Go avec `go run .` tout en observant le trafic réseau transitant par [localhost](http://localhost)(127.0.0.1) à l'aide de la commande `watch 'netstat -an | grep 127.0.0.1'`, on constate l'ajout de nouvelles requêtes réseau émanant du port par défaut de NATS, `4222`.

# Configurations appropriées pour l'embedding mode

- Afin que la communication s'effectue en embedded mode comme souhaité, les deux options suivantes sont nécessaires :
  - Client : il convient de fournir l'option `InProcessServer`.
  - Server : il convient de définir explicitement le flag `DontListen` à `true` dans `Server.Options`.
- Ces éléments n'étaient pas officiellement documentés, et l'origine de cette fonctionnalité peut être comprise à travers cette [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Cette PR ajoute trois éléments :
  >
  > 1. La fonction `InProcessConn()` sur `Server`, qui construit un `net.Pipe` afin d'obtenir une connexion au serveur NATS sans utiliser de sockets TCP
  > 2. L'option `DontListen`, qui indique au serveur NATS de ne pas écouter sur le TCP listener habituel
  > 3. Le channel `startupComplete`, qui est fermé juste avant le démarrage de `AcceptLoop`, et que `readyForConnections` attendra
  >
  > La motivation principale est que nous disposons d'une application pouvant s'exécuter soit en mode monolith (single-process), soit en mode polylith (multi-process). Nous souhaiterions pouvoir utiliser NATS pour les deux modes par souci de simplicité, mais le mode monolith doit prendre en charge diverses plateformes où l'ouverture de connexions socket n'a pas de sens (mobile) ou n'est tout simplement pas possible (WASM). Ces modifications nous permettront d'utiliser NATS entièrement in-process à la place.
  >
  > Une PR associée [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) ajoute la prise en charge côté client.
  >
  > C'est ma première PR sur ce projet, je vous prie donc de m'excuser par avance si j'ai omis quelque chose d'évident.
  >
  > /cc @nats-io/core

# Exemple fonctionnel pour l'embedded mode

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
		// Pour configurer le serveur NATS embedded,
		// définir DontListen à true
		DontListen: true,
	}

	// Initialiser un nouveau serveur avec les options
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Démarrer le serveur via une goroutine
	go ns.Start()

	// Attendre que le serveur soit prêt pour les connexions
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Se connecter au serveur via une connexion in-process
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// S'abonner au subject
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Afficher les données du message
		data := string(msg.Data)
		fmt.Println(data)

		// Arrêter le serveur (facultatif)
		ns.Shutdown()
	})

	// Publier des données sur le subject
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Attendre l'arrêt du serveur
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Désormais, comme prévu, on observe qu'aucun network hop supplémentaire ne se produit.

# Sous le capot

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Il s'agit d'un sequence diagram illustrant quelles fonctions s'exécutent et comment elles opèrent en interne lorsque ce code est lancé dans `main.go`, dont l'essentiel peut être résumé comme suit :
  - Grâce à `DontListen: true`, le serveur ignore la client listening phase appelée `AcceptLoop`.
  - Si l'option de connexion `InProcessServer` du client est activée, une in-memory connection est créée, un pipe est établi via `net.Pipe`, puis l'extrémité du pipe est retournée au client sous le type `net.Conn`.
  - Le client et le serveur effectuent ensuite une in-process communication à travers cette connexion.

## Serveur

### AcceptLoop

```go
// nats-server/server/server.go

// Attendre les clients.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- Tout d'abord, lorsque `DontListen` vaut true, la client listening phase appelée `AcceptLoop` est ignorée.

```go
// nats-server/server/server.go

// AcceptLoop est exportée pour faciliter les tests.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Si nous devions quitter avant que le listener ne soit correctement configuré,
	// s'assurer de fermer le channel.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Prendre un instantané des options du serveur.
	opts := s.getOpts()

	// Configurer l'état permettant l'arrêt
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

	// Avertir si TLS est activé.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Si le serveur a été démarré avec RANDOM_PORT (-1), opts.Port serait égal
	// à 0 au début de cette fonction. Il faut donc récupérer le port réel
	if opts.Port == 0 {
		// Réécrire le port résolu dans les options.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Maintenant que le port a été défini (s'il était réglé sur RANDOM), définir le
	// Host/Port d'information du serveur avec les valeurs de Options ou de
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Conserver les URL de connexion client. Nous pourrions en avoir besoin plus tard.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Signaler que nous n'acceptons plus de nouveaux clients
				s.ldmCh <- true
				// Attendre maintenant le Shutdown...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Informer l'appelant que nous sommes prêts
	close(clr)
	clr = nil
}
```

- À titre informatif, la fonction AcceptLoop exécute les opérations suivantes. Elle concerne des aspects liés à la communication réseau tels que `TLS` ou `hostPort`, lesquels ne sont pas nécessaires dans le cadre d'une in-process communication et peuvent donc être omis sans conséquence.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect tente de se connecter au système NATS.
// L'URL peut contenir des identifiants username/password. Par exemple nats://derek:pass@localhost:4222
// Les tableaux séparés par des virgules sont également pris en charge, par exemple urlA, urlB.
// Les options partent des valeurs par défaut mais peuvent être remplacées.
// Pour se connecter au port websocket d'un serveur NATS, utiliser le schéma `ws` ou `wss`, tel que
// `ws://localhost:8080`. Noter que les schémas websocket ne peuvent pas être mélangés avec d'autres (nats/tls).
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

// Options peut être utilisé pour créer une connexion personnalisée.
type Options struct {
	// Url représente une URL unique de serveur NATS à laquelle le client
	// se connectera. Si l'option Servers est également définie, elle
	// devient alors le premier serveur du tableau Servers.
	Url string

	// InProcessServer représente un serveur NATS exécuté au sein du
	// même processus. Si cette option est définie, nous tenterons de nous connecter
	// directement au serveur plutôt que d'utiliser des connexions TCP externes.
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

- La fonction `Connect`, qui établit la liaison entre le serveur NATS et le client NATS, permet de configurer l'URL du client ainsi que les connect Options ; au sein de la struct Options regroupant ces options se trouve un champ `InProcessServer` de type interface `InProcessConnProvider`.

```go
// main.go du code d'exemple

// Initialiser un nouveau serveur avec les options
ns, err := server.NewServer(opts)

//...

// Se connecter au serveur via une connexion in-process
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Lors de l'appel à `Connect` depuis le client NATS, si `nats.InProcessServer(ns)` est transmis au champ `InProcessServer`,

```go
// nats-go/nats.go

// InProcessServer est une Option qui tente d'établir une connexion directe vers un serveur NATS
// exécuté au sein du processus au lieu d'établir une connexion TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- le champ InProcessServer des options est remplacé par le serveur NATS embedded, et

```go
// nats-go/nats.go

// createConn se connecte au serveur et encapsule les structures
// bufio appropriées. Elle agit correctement lorsqu'une connexion
// existante est déjà en place.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Si nous disposons d'une référence vers un serveur in-process, établir une
	// connexion en l'utilisant.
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

- cette interface est utilisée dans la fonction `createConn`, chargée de créer la connexion : lorsque l'option `InProcessServer` n'est pas nil (est valide), elle exécute `InProcessConn` de l'objet `InProcessServer` présent dans les options,

```go
// nats-server/server/server.go

// InProcessConn retourne une connexion in-process vers le serveur,
// évitant d'avoir recours à un TCP listener pour la connectivité locale
// au sein du même processus. Elle peut être utilisée quel que soit
// l'état de l'option DontListen.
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

- appelant et exécutant ainsi `InProcessConn` implémentée sur le serveur.
- Cette fonction est invoquée dans `nats.go`, le client Go de NATS, lorsque le champ `InProcessServer` de nc (nats connection) n'est pas nil ; elle crée une connexion (`net.Conn`) puis la lie (bind) à la connexion du serveur.

# Interface orientée consommateur en Go

> Un type implémente une interface en implémentant ses méthodes. Il n'existe aucune déclaration explicite d'intention, aucun mot-clé « implements ». Les interfaces implicites dissocient la définition d'une interface de son implémentation, laquelle peut dès lors apparaître dans n'importe quel package sans arrangement préalable.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Si un type n'existe que pour implémenter une interface et n'exposera jamais de méthodes exportées au-delà de cette interface, il n'est pas nécessaire d'exporter le type lui-même.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Cette conception d'interface illustre parfaitement la consumer defined interface et le structural typing (duck typing) couramment évoqués en Go ; je vais donc présenter également ce sujet.

```go
// nats-go/nats.go

// Options peut être utilisé pour créer une connexion personnalisée.
type Options struct {
	// Url représente une URL unique de serveur NATS à laquelle le client
	// se connectera. Si l'option Servers est également définie, elle
	// devient alors le premier serveur du tableau Servers.
	Url string

	// InProcessServer représente un serveur NATS exécuté au sein du
	// même processus. Si cette option est définie, nous tenterons de nous connecter
	// directement au serveur plutôt que d'utiliser des connexions TCP externes.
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

- Revenons au code. Dans le client nats.go, le champ de struct d'options `InProcessServer` a été défini sous la forme de l'interface `InProcessConnProvider`, qui n'assure que `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn retourne une connexion in-process vers le serveur,
// évitant d'avoir recours à un TCP listener pour la connectivité locale
// au sein du même processus. Elle peut être utilisée quel que soit
// l'état de l'option DontListen.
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

- Cependant, le type concret qui y est transmis est le `Server` de nats-server, qui accomplit de nombreuses autres fonctionnalités en plus de InProcessConn.
- En effet, dans ce contexte, la seule préoccupation du client est de savoir si l'interface `InProcessConn` est fournie ou non, le reste important peu.
- Par conséquent, le client nats.go se contente de définir et d'utiliser une consumer defined interface nommée `InProcessConnProvider`, qui ne spécifie que la fonctionnalité `InProcessConn() (net.Conn, error)`.

# Conclusion

- Nous avons brièvement abordé l'embedded mode de NATS, son mode de fonctionnement, ainsi que la consumer defined interface en Go telle qu'elle se manifeste dans le code de NATS.
- J'espère que ces informations seront utiles à ceux qui emploient NATS à de telles fins, et je conclus ainsi cet article.
