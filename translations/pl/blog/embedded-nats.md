---
id: 8f79af5c6af89b748112aa8b77b348ab
author: prravda
title: Konfiguracja wbudowanego serwera NATS w aplikacji Go oraz architektura komunikacji in-process
description: Niniejszy artykuł omawia sposób konfiguracji i uruchamiania brokera NATS (nats-server/v2) wbudowanego wewnątrz procesu Go, komunikację in-memory opartą na InProcessConn oraz projektowanie interfejsu w podejściu consumer-defined interface.
language: pl
date: 2025-08-04T01:05:22.150350794Z
path: /blog/posts/how-embedded-nats-communicate-with-go-application-z36089af0
category: network
---

# Wprowadzenie

## O NATS

> Aplikacje i usługi programistyczne muszą wymieniać dane. NATS to infrastruktura umożliwiająca taką wymianę danych, podzielonych na segmenty w postaci komunikatów. Określamy to mianem "**message oriented middleware**".
>
> Dzięki NATS twórcy aplikacji mogą:
>
> - Bez wysiłku budować rozproszone i skalowalne aplikacje typu client-server.
> - W ogólny sposób przechowywać i dystrybuować dane w czasie rzeczywistym. Można to elastycznie osiągnąć w różnych środowiskach, językach, u dostawców chmury oraz w systemach on-premises.
>
> [What is NATS, NATS docs](https://docs.nats.io/nats-concepts/what-is-nats)

- NATS jest brokerem komunikatów (message broker) napisanym w języku Go.

## Wbudowany NATS

> Jeśli Twoja aplikacja jest napisana w języku Go i odpowiada to Twojemu przypadkowi użycia oraz scenariuszom wdrożeniowym, możesz nawet wbudować serwer NATS wewnątrz swojej aplikacji.

[Embedding NATS, NATS docs](https://docs.nats.io/running-a-nats-service/clients#embedding-nats)

>

- Ponadto istotną cechą szczególną NATS jest to, że w przypadku aplikacji napisanych w języku Go obsługuje on tryb embedded mode.
- Innymi słowy, nie jest to typowa dla brokerów komunikatów architektura, w której uruchamia się oddzielny serwer brokera i komunikuje z nim za pośrednictwem klienta aplikacji, lecz struktura pozwalająca na wbudowanie (embed) samego brokera bezpośrednio w aplikacji napisanej w języku Go.

## Korzyści i przypadki użycia wbudowanego NATS

- Ponieważ istnieje dobrze wyjaśniający to zagadnienie [film w serwisie YouTube](https://youtu.be/cdTrl8UfcBo?si=KYcXOQpiyLUft6AN), zamiast szczegółowego opisu odsyłam do odnośnika do nagrania.
- Nawet bez wdrażania oddzielnego serwera brokera komunikatów można stworzyć aplikację typu modular monolith, osiągając separation of concerns, a jednocześnie czerpać korzyści z osadzenia NATS w trybie embedded. Dodatkowo możliwe staje się wdrożenie typu single binary deployment.
- Rozwiązanie to można z powodzeniem wykorzystywać nie tylko na platformach pozbawionych sieci (wasm), lecz także w aplikacjach typu offline-first application.

# Przykład z oficjalnej dokumentacji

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

    // Inicjalizacja nowego serwera z opcjami
    ns, err := server.NewServer(opts)

    if err != nil {
        panic(err)
    }

    // Uruchomienie serwera w goroutine
    go ns.Start()

    // Oczekiwanie na gotowość serwera do przyjmowania połączeń
    if !ns.ReadyForConnections(4 * time.Second) {
        panic("not ready for connection")
    }

    // Nawiązanie połączenia z serwerem
    nc, err := nats.Connect(ns.ClientURL())

    if err != nil {
        panic(err)
    }

    subject := "my-subject"

    // Subskrypcja tematu (subject)
    nc.Subscribe(subject, func(msg *nats.Msg) {
        // Wypisanie danych komunikatu
        data := string(msg.Data)
        fmt.Println(data)

        // Zamknięcie serwera (opcjonalne)
        ns.Shutdown()
    })

    // Publikacja danych w temacie (subject)
    nc.Publish(subject, []byte("Hello embedded NATS!"))

    // Oczekiwanie na zamknięcie serwera
    ns.WaitForShutdown()
}
```

- Jest to [przykład Embedded NATS](https://dev.to/karanpratapsingh/embedding-nats-in-go-19o) zamieszczony w oficjalnej dokumentacji NATS, jednak postępowanie zgodnie z tym przykładowym kodem nie powoduje realizacji komunikacji w trybie embedding mode.

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:34:20
                                                                     in 0.017s (0)
...
tcp4       0      0  127.0.0.1.4222         127.0.0.1.63769        TIME_WAIT
```

- Jeśli uruchomi się wskazany plik Go poleceniem `go run .`, jednocześnie obserwując ruch sieciowy przechodzący przez [localhost](http://localhost)(127.0.0.1) za pomocą polecenia `watch 'netstat -an | grep 127.0.0.1'`, można zauważyć pojawienie się nowych żądań sieciowych wychodzących z domyślnego portu NATS `4222`.

# Prawidłowa konfiguracja dla trybu embedding mode

- Aby realizować komunikację w trybie embedded mode zgodnie z zamierzeniem, wymagane są następujące dwie opcje:
  - Client: należy przekazać opcję `InProcessServer`.
  - Server: w `Server.Options` należy jawnie ustawić flagę `DontListen` na wartość `true`.
- Kwestie te nie zostały oficjalnie udokumentowane, a genezę tej funkcjonalności można prześledzić w następującym [PR](https://github.com/nats-io/nats-server/pull/2360).

  > Niniejszy PR dodaje trzy elementy:
  >
  > 1. Funkcję `InProcessConn()` w strukturze `Server`, która tworzy `net.Pipe`, aby uzyskać połączenie z serwerem NATS bez użycia TCP sockets
  > 2. Opcję `DontListen`, która informuje serwer NATS, aby nie nasłuchiwał na standardowym TCP listener
  > 3. Kanał `startupComplete`, który jest zamykany tuż przed uruchomieniem `AcceptLoop`, a `readyForConnections` będzie na niego oczekiwać
  >
  > Główną motywacją dla tego rozwiązania jest posiadanie aplikacji, która może działać w trybie monolith (single-process) lub polylith (multi-process). Dla uproszczenia chcielibyśmy móc używać NATS w obu trybach, jednak tryb monolith musi obsługiwać różnorodne platformy, na których otwieranie połączeń socket albo nie ma sensu (urządzenia mobilne), albo jest po prostu niemożliwe (WASM). Zmiany te pozwolą na korzystanie z NATS całkowicie in-process.
  >
  > Towarzyszący PR [nats-io/nats.go#774](https://github.com/nats-io/nats.go/pull/774) dodaje obsługę po stronie klienta.
  >
  > Jest to mój pierwszy PR w tym projekcie, więc z góry przepraszam, jeśli pominąłem cokolwiek oczywistego.
  >
  > /cc @nats-io/core

# Działający przykład dla trybu embedded mode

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
		// w celu konfiguracji wbudowanego serwera NATS
		// należy ustawić DontListen na true
		DontListen: true,
	}

	// Inicjalizacja nowego serwera z opcjami
	ns, err := server.NewServer(opts)

	if err != nil {
		panic(err)
	}

	// Uruchomienie serwera w goroutine
	go ns.Start()

	// Oczekiwanie na gotowość serwera do przyjmowania połączeń
	if !ns.ReadyForConnections(10 * time.Second) {
		panic("not ready for connection")
	}

	// Nawiązanie połączenia z serwerem za pośrednictwem połączenia in-process
	nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))

	if err != nil {
		panic(err)
	}

	subject := "my-subject"

	// Subskrypcja tematu (subject)
	nc.Subscribe(subject, func(msg *nats.Msg) {
		// Wypisanie danych komunikatu
		data := string(msg.Data)
		fmt.Println(data)

		// Zamknięcie serwera (opcjonalne)
		ns.Shutdown()
	})

	// Publikacja danych w temacie (subject)
	nc.Publish(subject, []byte("Hello embedded NATS!"))

	// Oczekiwanie na zamknięcie serwera
	ns.WaitForShutdown()
}

```

```bash
Every 2.0s: netstat -an | grep 127.0.0.1         pravdalaptop-home.local: 02:37:50
                                                                     in 0.023s (0)
...no additional logs

```

- Obecnie można zaobserwować, że zgodnie z zamierzeniem nie występuje żaden dodatkowy network hop.

# Mechanizm działania od wewnątrz

## TL;DR

![diagram1](/assets/images/embedded-nats/seq1.svg)

- Jest to diagram sekwencji (sequence diagram) przedstawiający, jakie funkcje i w jaki sposób działają wewnętrznie podczas uruchomienia tego kodu z pliku `main.go`, a jego istotę można streścić następująco:
  - Dzięki `DontListen: true` serwer pomija fazę nasłuchiwania klientów (client listening phase) zwaną `AcceptLoop`.
  - Jeśli wśród opcji Connect klienta aktywowano `InProcessServer`, tworzone jest połączenie in-memory connection, a za pośrednictwem `net.Pipe` ustanawiany jest pipe, którego koniec zostaje zwrócony klientowi jako typ `net.Conn`.
  - Klient oraz serwer prowadzą komunikację in-process communication za pośrednictwem tego połączenia.

## Server

### AcceptLoop

```go
// nats-server/server/server.go

// Oczekiwanie na klientów.
if !opts.DontListen {
	s.AcceptLoop(clientListenReady)
}
```

- W pierwszej kolejności, gdy `DontListen` ma wartość true, pomijana jest faza nasłuchiwania klientów (client listening phase) określana jako `AcceptLoop`.

```go
// nats-server/server/server.go

// AcceptLoop jest eksportowana w celu ułatwienia testowania.
func (s *Server) AcceptLoop(clr chan struct{}) {
	// Jeśli wyjście nastąpi przed poprawną konfiguracją listenera,
	// należy upewnić się, że kanał zostanie zamknięty.
	defer func() {
		if clr != nil {
			close(clr)
		}
	}()

	if s.isShuttingDown() {
		return
	}

	// Zrzut opcji serwera.
	opts := s.getOpts()

	// Konfiguracja stanu umożliwiającego zamknięcie (shutdown)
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

	// Powiadomienie o włączeniu TLS.
	if opts.TLSConfig != nil {
		s.Noticef("TLS required for client connections")
		if opts.TLSHandshakeFirst && opts.TLSHandshakeFirstFallback == 0 {
			s.Warnf("Clients that are not using \"TLS Handshake First\" option will fail to connect")
		}
	}

	// Jeśli serwer został uruchomiony z RANDOM_PORT (-1), opts.Port będzie równe
	// 0 na początku tej funkcji. Należy zatem pobrać rzeczywisty port.
	if opts.Port == 0 {
		// Zapisanie rozstrzygniętego portu z powrotem do opcji.
		opts.Port = l.Addr().(*net.TCPAddr).Port
	}

	// Teraz, gdy port został ustawiony (jeśli był ustawiony na RANDOM), należy ustawić
	// wartości Host/Port informacji serwera na podstawie wartości z Options lub
	// ClientAdvertise.
	if err := s.setInfoHostPort(); err != nil {
		s.Fatalf("Error setting server INFO with ClientAdvertise value of %s, err=%v", opts.ClientAdvertise, err)
		l.Close()
		s.mu.Unlock()
		return
	}
	// Śledzenie adresów URL połączeń klientów. Mogą być potrzebne później.
	s.clientConnectURLs = s.getClientConnectURLs()
	s.listener = l

	go s.acceptConnections(l, "Client", func(conn net.Conn) { s.createClient(conn) },
		func(_ error) bool {
			if s.isLameDuckMode() {
				// Sygnalizacja, że nie są przyjmowani nowi klienci
				s.ldmCh <- true
				// Oczekiwanie na zamknięcie (Shutdown)...
				<-s.quitCh
				return true
			}
			return false
		})
	s.mu.Unlock()

	// Poinformowanie wywołującego o gotowości
	close(clr)
	clr = nil
}
```

- Warto zauważyć, że funkcja AcceptLoop wykonuje powyższe operacje. Są to elementy związane z komunikacją sieciową, takie jak `TLS` czy `hostPort`, które w przypadku komunikacji in-process communication stają się zbędne i można je bez przeszkód pominąć.

## Client

### InProcessServer

```go

// nats-go/nats.go

// Connect podejmuje próbę połączenia z systemem NATS.
// Adres URL może zawierać semantykę nazwy użytkownika i hasła, np. nats://derek:pass@localhost:4222.
// Obsługiwane są również tablice rozdzielane przecinkami, np. urlA, urlB.
// Opcje zaczynają się od wartości domyślnych, ale mogą zostać nadpisane.
// Aby połączyć się z portem websocket serwera NATS, należy użyć schematu `ws` lub `wss`, np.
// `ws://localhost:8080`. Należy pamiętać, że schematów websocket nie można mieszać z innymi (nats/tls).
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

// Options może być używane do utworzenia dostosowanego połączenia.
type Options struct {
	// Url reprezentuje pojedynczy adres URL serwera NATS, z którym klient
	// będzie się łączył. Jeśli opcja Servers jest również ustawiona,
	// staje się on wówczas pierwszym serwerem w tablicy Servers.
	Url string

	// InProcessServer reprezentuje serwer NATS działający w ramach
	// tego samego procesu. Jeśli jest ustawiona, podjęta zostanie próba bezpośredniego
	// połączenia z serwerem zamiast używania zewnętrznych połączeń TCP.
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

- Funkcja `Connect`, realizująca połączenie między serwerem NATS a klientem NATS, pozwala na konfigurację client URL oraz opcji Connect, a w strukturze Options gromadzącej te opcje znajduje się pole `InProcessServer` typu interfejsu `InProcesConnProvider`.

```go
// main.go przykładowego kodu

// Inicjalizacja nowego serwera z opcjami
ns, err := server.NewServer(opts)

//...

// Nawiązanie połączenia z serwerem za pośrednictwem połączenia in-process
nc, err := nats.Connect(ns.ClientURL(), nats.InProcessServer(ns))
```

- Gdy podczas wywołania Connect po stronie klienta NATS w polu `InProcessServer` zostanie przekazane `nats.InProcessServer(ns)`,

```go
// nats-go/nats.go

// InProcessServer to Option, która podejmuje próbę nawiązania bezpośredniego połączenia z serwerem NATS
// działającym w ramach tego samego procesu zamiast łączenia przez TCP.
func InProcessServer(server InProcessConnProvider) Option {
	return func(o *Options) error {
		o.InProcessServer = server
		return nil
	}
}
```

- wartość `InProcessServer` w strukturze opcji zostaje zastąpiona wbudowanym serwerem NATS,

```go
// nats-go/nats.go

// createConn łączy się z serwerem i opakowuje odpowiednie struktury bufio.
// Postępuje prawidłowo w przypadku istnienia aktywnego połączenia.
func (nc *Conn) createConn() (err error) {
	if nc.Opts.Timeout < 0 {
		return ErrBadTimeout
	}
	if _, cur := nc.currentServer(); cur == nil {
		return ErrNoServers
	}

	// Jeśli posiadamy referencję do serwera in-process, należy nawiązać
	// połączenie przy jego użyciu.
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

- a wskazany interfejs w funkcji `createConn`, odpowiedzialnej za tworzenie połączenia, w przypadku gdy opcja `InProcessServer` nie jest równa nil (jest prawidłowa), wywołuje metodę `InProcesConn` obiektu `InProcessServer` z opcji,

```go
// nats-server/server/server.go

// InProcessConn zwraca połączenie in-process do serwera,
// eliminując konieczność użycia TCP listener dla lokalnej łączności
// w ramach tego samego procesu. Można jej używać niezależnie od
// stanu opcji DontListen.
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

- wywołując i wykonując zaimplementowaną po stronie serwera metodę `InProcessConn`.
- Funkcja ta jest wywoływana w kliencie Go dla NATS (`nats.go`), gdy pole `InProcessServer` obiektu nc (nats connection) nie jest równe nil, tworząc połączenie (`net.Conn`) i wiążąc je z połączeniem po stronie serwera.

# Consumer driven interface w języku Go

> Typ implementuje interfejs poprzez implementację jego metod. Nie ma jawnej deklaracji intencji, nie istnieje słowo kluczowe "implements". Niejawne interfejsy oddzielają definicję interfejsu od jego implementacji, która może wówczas pojawić się w dowolnym pakiecie bez wcześniejszego uzgodnienia.

[Interfaces are implemented implicitly, A Tour of Go](https://go.dev/tour/methods/10)

> Jeśli typ istnieje wyłącznie w celu implementacji interfejsu i nigdy nie będzie posiadał eksportowanych metod poza tym interfejsem, nie ma potrzeby eksportowania samego typu.

[Generality, Effective Go](https://go.dev/doc/effective_go#generality)

- Ten projekt interfejsu doskonale odzwierciedla często omawiane w kontekście języka Go koncepcje consumer defined interface oraz structural typing (duck typing), dlatego zamierzam przybliżyć również to zagadnienie.

```go
// nats-go/nats.go

// Options może być używane do utworzenia dostosowanego połączenia.
type Options struct {
	// Url reprezentuje pojedynczy adres URL serwera NATS, z którym klient
	// będzie się łączył. Jeśli opcja Servers jest również ustawiona,
	// staje się on wówczas pierwszym serwerem w tablicy Servers.
	Url string

	// InProcessServer reprezentuje serwer NATS działający w ramach
	// tego samego procesu. Jeśli jest ustawiona, podjęta zostanie próba bezpośredniego
	// połączenia z serwerem zamiast używania zewnętrznych połączeń TCP.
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

- Powróćmy do kodu. W kliencie `nats.go` pole `InProcessServer` struktury opcji zostało zdefiniowane jako interfejs `InProcessConnProvider`, realizujący wyłącznie metodę `InProcessConn`.

```go
// nats-server/server/server.go

// InProcessConn zwraca połączenie in-process do serwera,
// eliminując konieczność użycia TCP listener dla lokalnej łączności
// w ramach tego samego procesu. Można jej używać niezależnie od
// stanu opcji DontListen.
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

- Jednak przekazywanym do niego typem jest `Server` z pakietu `nats-server`, który oprócz `InProcessConn` realizuje także wiele innych funkcji.
- Wynika to z faktu, że w rozważanym przypadku klienta interesuje wyłącznie to, czy dostarczono interfejs `InProcessConn`, natomiast pozostałe elementy nie mają większego znaczenia.
- W konsekwencji klient `nats.go` tworzy i wykorzystuje wyłącznie consumer defined interface o nazwie `InProcessConnProvider`, definiujący jedynie funkcjonalność `InProcessConn() (net.Conn, error)`.

# Podsumowanie

- W niniejszym artykule pokrótce omówiono tryb embedded mode w NATS oraz sposób jego działania, a także widoczny w kodzie źródłowym NATS wzorzec consumer defined interface w języku Go.
- Kończąc ten wpis, wyrażam nadzieję, że przedstawione informacje okażą się pomocne osobom wykorzystującym NATS we wskazanych celach.
