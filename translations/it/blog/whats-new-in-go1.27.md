---
id: 1a31e06c0d969b4b6cbbc590259cf089
author: iwanhae
title: Go 1.27, ovvero come ho imparato a smettere di preoccuparmi e ad amare i metodi generici
description: Metodi generici, encoding/json/v2, un pacchetto uuid standard e un rilevatore di goroutine leak che funziona davvero. Un percorso guidato attraverso Go 1.27 con esempi tutti effettivamente eseguiti.
language: it
date: 2026-08-15T02:08:43.129534158Z
path: /blog/posts/go-1-27-or-how-i-learned-to-stop-worrying-and-love-generic-methods-za800e454
category: release
---

![Panoramica di Go 1.27](/assets/images/whats-new-in-go1.27/overview.webp)

Go 1.27 arriva nell'agosto 2026, e questa volta il linguaggio stesso è cambiato. Non il tipo di cambiamento "abbiamo aggiunto una nuova funzione a `slices`": un cambiamento vero. I metodi generici sono finalmente disponibili. Una issue aperta da undici anni è stata chiusa. `encoding/json` è stato sostituito silenziosamente con un nuovo motore mentre l'aereo era in volo.

Ogni esempio riportato di seguito è stato eseguito con `go1.27rc3` (darwin/arm64). Ogni blocco di output è reale, copiato e incollato, inclusi i messaggi di errore. Se qualcosa sembra strano, è perché è esattamente ciò che il compilatore ha effettivamente restituito.

```bash
go install golang.org/dl/go1.27rc3@latest
go1.27rc3 download
```

## 1. Il linguaggio è cambiato (sì, davvero)

### 1.1. Metodi generici

Dalla versione 1.18 disponiamo dei generics e, dalla versione 1.18, disponiamo anche della celebre conversazione. Procede così:

> "Scriviamo semplicemente un metodo `Map` sul mio tipo slice..."
>
> `method must have no type parameters`
>
> "...va bene. Allora sarà una funzione a livello di package."

I metodi potevano usare soltanto i parametri di tipo dichiarati dal _receiver_. Un metodo non poteva introdurne di nuovi. Così ogni trasformazione generica finiva confinata nello scope del package, accanto ad altre diciassette funzioni libere con nomi che erano variazioni di `MapSlice`.

Go 1.27 risolve il problema:

```go
type List[E any] []E

// F è un parametro di tipo dichiarato dal metodo stesso
func (l List[E]) Apply[F any](f func(E) F) List[F] {
	r := make(List[F], len(l))
	for i, x := range l {
		r[i] = f(x)
	}
	return r
}

func main() {
	l := List[int]{1, 2, 3}
	fmt.Println(l.Apply(func(i int) string { return fmt.Sprint(i * 10) }))
	// [10 20 30]
}
```

Il receiver non deve nemmeno essere generico. Una struct semplice può avere un metodo generico:

```go
type Bag struct{ items []any }

func (b *Bag) Add[T any](v T) { b.items = append(b.items, v) }
```

Ora, prima di rifattorizzare l'intera codebase questo pomeriggio, ci sono **due restrizioni**, e contano più di quanto sembri:

1. I metodi di interfaccia non possono dichiarare parametri di tipo.
2. I metodi generici non possono implementare metodi di interfaccia.

È la seconda quella che vi morderà:

```go
type Adder interface{ Add(int) int }

type G struct{}

func (G) Add[T any](v T) T { return v }

var _ Adder = G{}
```

```
cannot use G{} (value of struct type G) as Adder value in variable declaration:
	G does not implement Adder (wrong type for method Add)
		have Add[T any](T) T
		want Add(int) int
```

Quindi metodi generici e dispatch dinamico non si combinano. Non si tratta di avarizia da parte del team Go: un metodo generico ha infinite istanziazioni, mentre una tabella dei metodi di interfaccia deve essere finita e nota a tempo di compilazione. Non si può inserire una cosa infinita in una tabella finita. L'universo ha detto no.

Lettura pratica: i metodi generici servono per tipi concreti con API di tipo utility. Tutto ciò che deve nascondersi dietro un'interfaccia richiede ancora l'approccio tradizionale.

La libreria standard ne ha già approfittato. Il tipo `Rand` di `math/rand/v2` ha ottenuto un metodo generico:

```go
func (r *Rand) N[Int intType](n Int) Int
```

```go
r := rand.New(rand.NewPCG(1, 2))
fmt.Println(r.N(int32(100)))     // 76
fmt.Println(r.N(time.Second))    // 616.436223ms
```

In precedenza solo la funzione a livello di package `rand.N` era generica, il che significava usare la sorgente globale. Ora il proprio `*Rand` con seme esplicito riceve la stessa comodità. Piccola cosa. Cosa bella.

### 1.2. Selettori di campo nei literal di struct, ovvero: la issue #9859 finalmente viene chiusa

L'embedding ti dà `u.ID`. L'embedding **non** ti dà `User{ID: 1}`. Ti dà invece `User{Base: Base{ID: 1}}`, che è il modo in cui Go ti chiede se intendevi davvero farlo.

La [issue #9859](https://go.dev/issue/9859) fu aperta nel 2015. Ora è stata chiusa. Da qualche parte, un gopher che nel frattempo ha cambiato carriera due volte sta ricevendo una notifica su GitHub.

```go
type Object struct{ name, color string }
type Point3D struct {
	Object
	x, y, z float64
}
type Line struct {
	Object
	p, q Point3D
}

// Go 1.27: si usa direttamente il campo promosso
line := Line{name: "diagonal", q: Point3D{y: -4, z: 12.3}}
```

`name` non è un campo di `Line`. È un campo dell'`Object` incorporato. In precedenza si doveva scrivere `Line{Object: Object{name: "diagonal"}, ...}`.

Ora veniamo alle note a piè di pagina, che ho verificato provando effettivamente a compilare tutto.

**(a) La chiave è ancora un identificatore semplice.** Non si può scrivere un percorso di selezione arbitrario.

```go
_ = Line{Object.name: "x"}   // invalid field name Object.name in struct literal
_ = Line{p.x: 1}             // invalid field name p.x in struct literal
```

Quindi la funzionalità non è "le chiavi ora funzionano come l'accesso ai campi". È specificamente "i nomi dei campi promossi implicitamente sono consentiti". Un po' più ristretta di quanto suggerisca il titolo.

**(b) Non si possono specificare contemporaneamente un campo incorporato e un campo promosso da esso.**

```go
obj := Object{"edge", "black"}
_ = Line{Object: obj, name: "diagonal"}
// cannot specify promoted field name and enclosing embedded field Object
```

Ragionevole. Gli si sono fornite due indicazioni contrastanti sulla stessa memoria, e il compilatore ha rifiutato di tirare a indovinare.

**(c) L'embedding di puntatori non è gradito.**

```go
type PtrEmbed struct {
	*Object
	z int
}

_ = PtrEmbed{name: "x"}
// invalid implicit pointer indirection to reach name
```

Per seguire un puntatore serve un puntatore da seguire, e al momento della costruzione del literal non ne esiste ancora uno. Anche questo è corretto.

La buona notizia: `go fix` riscriverà per voi i vecchi literal. Ne parliamo più avanti.

### 1.3. L'inferenza dei tipi di funzione è diventata meno arbitraria

L'inferenza dei tipi per le funzioni generiche funzionava in alcuni contesti e in altri no, senza un principio riconoscibile che spiegasse la differenza. Assegnare a una variabile? Va bene. Inserire esattamente la stessa funzione in un campo di struct? Errore del compilatore: scrivete `double[int]` come nel 2022.

Go 1.27 fa funzionare l'inferenza in **ogni contesto in cui il tipo di destinazione è noto in modo non ambiguo**:

```go
func double[T ~int | ~float64](v T) T { return v * 2 }

type S struct{ f func(int) int }
type A [1]func(int) int

func main() {
	s := S{f: double}          // 1.26: serviva double[int]
	a := A{double}             // 1.26: serviva double[int]

	c := make(chan func(int) int, 1)
	c <- double                // 1.26: serviva double[int]

	var fn func(float64) float64 = double  // questo ha sempre funzionato

	fmt.Println(s.f(21), a[0](5), (<-c)(7), fn(1.5))
	// 42 10 14 3
}
```

Un solo `double`, istanziato come `func(int) int` in tre punti e come `func(float64) float64` in un quarto, interamente dal contesto. Se scrivete struct di opzioni o tabelle di handler piene di valori funzione, una buona quantità di rumore `[T]` sta per scomparire dalla vostra codebase.

## 2. Runtime: prestazioni gratuite e un rilevatore di leak

### 2.1. Allocazione specializzata per dimensione

Il compilatore ora emette chiamate a routine di allocazione specializzate per dimensione, per gli oggetti piccoli. Le note di rilascio dichiarano fino al 30% in meno sulle allocazioni inferiori a 80 byte, e circa l'1% complessivo per i programmi con molte allocazioni.

Non credo alle note di rilascio senza misurare, quindi:

```go
type small struct{ a, b, c, d int }

var sink any

func BenchmarkAlloc(b *testing.B) {
	for b.Loop() {
		sink = &small{}
	}
}

func BenchmarkSlice(b *testing.B) {
	for b.Loop() {
		sink = make([]byte, 48)
	}
}
```

```
# default (size-specialized malloc attivo)
BenchmarkAlloc-12     3000000     5.358 ns/op
BenchmarkSlice-12     3000000    13.58 ns/op

# GOEXPERIMENT=nosizespecializedmalloc
BenchmarkAlloc-12     3000000     8.722 ns/op
BenchmarkSlice-12     3000000    20.81 ns/op

```

Il 30–35% in più di velocità in un microbenchmark che non fa altro che allocare su Apple Silicon. Il che significa: questo è il caso migliore, ottenuto in condizioni di laboratorio da un benchmark progettato per far sembrare buono il numero. In un programma reale, il GC e il lavoro effettivo seppelliranno gran parte di questo guadagno. L'affermazione dell'~1% è quella onesta.

Il costo è nella dimensione del binario. Hello World:

```
2413202 bytes  (default)
2361826 bytes  (nosizespecializedmalloc)
```

Circa 50KB, fissi, indipendentemente dal programma. Si può disattivare con `GOEXPERIMENT=nosizespecializedmalloc`, ma **quella via di fuga è prevista per la rimozione in Go 1.28**, quindi consideratela un workaround per le segnalazioni di bug, non uno stile di vita.

### 2.2. Il profilo dei goroutine leak ora è realtà

Sperimentale in Go 1.26, generalmente disponibile nella 1.27. Il GOEXPERIMENT `goroutineleakprofile` è scomparso: funziona e basta.

```go
func leak() {
	ch := make(chan int) // nessuno invierà mai nulla. mai.
	go func() {
		<-ch
	}()
}

func main() {
	for range 3 {
		leak()
	}
	runtime.GC()
	runtime.GC()
	pprof.Lookup("goroutineleak").WriteTo(os.Stdout, 1)
}
```

```
goroutineleak profile: total 3
3 @ 0x104de3f18 0x104d7f0b0 0x104d7ec34 0x104e374f4 0x104dea024
#	0x104e374f3	main.leak.func1+0x23	/tmp/go127/leak/main.go:12
```

Tre goroutine, bloccate per sempre, con un nome di file e un numero di riga che indicano esattamente dove le avete create.

Il trucco alla base di questo è davvero ingegnoso: **riutilizza l'analisi di raggiungibilità del garbage collector**. Se la goroutine G è bloccata sulla primitiva P, e P non è raggiungibile da nessuna goroutine eseguibile (né da ciò che tali goroutine potrebbero risvegliare), allora nulla potrà mai più toccare P, quindi G non si risveglierà mai. Non è un'euristica: è una dimostrazione.

Lo stesso design comporta gratuitamente il limite: se il channel o il mutex sono raggiungibili tramite una variabile globale, o tramite una variabile locale di una goroutine ancora in esecuzione, il GC può comunque vederli, quindi il runtime non può concludere nulla. Si noti che anche il semplice esempio sopra richiede due chiamate a `runtime.GC()` per essere segnalato. Non catturerà tutto.

Tuttavia catturerà il classico "ho dimenticato di cancellare il context, la goroutine worker vive per sempre", che è il leak più comune nella maggior parte dei casi.

Se importate `net/http/pprof`, il profilo è disponibile anche su `/debug/pprof/goroutineleak`. Collegatelo allo staging, controllatelo ogni settimana e siate silenziosamente inorriditi.

Questo lavoro è stato contribuito da Vlad Saioc di Uber, che merita una bevanda a sua scelta.

### 2.3. I traceback ora dicono quale richiesta è morta

Per i moduli che dichiarano Go 1.27 o successivo, le righe di intestazione dei traceback ora includono le etichette delle goroutine di `runtime/pprof`.

```go
func handle(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() {
		buf := make([]byte, 4<<10)
		os.Stdout.Write(buf[:runtime.Stack(buf, true)])
	})
	wg.Wait()
}

func main() {
	labels := pprof.Labels("request", "GET /orders/42", "tenant", "acme")
	pprof.Do(context.Background(), labels, handle)
}
```

```
goroutine 3 [running] {request: "GET /orders/42", tenant: acme}:
main.handle.func1()
	/tmp/go127/tblabel/main.go:15 +0x40
sync.(*WaitGroup).Go.func1()
	...
goroutine 1 [sync.WaitGroup.Wait] {request: "GET /orders/42", tenant: acme}:
...
```

Il dettaglio importante: **le etichette vengono ereditate dalle goroutine figlie.** La goroutine 3 non ha mai impostato un'etichetta. Ne ha ricevuta una dal proprio genitore.

Quindi la prossima volta che la produzione va in deadlock e qualcuno invia un SIGQUIT al processo, invece di 4.000 goroutine che sembrano tutte identiche, ottenete 4.000 goroutine etichettate con la richiesta e il tenant di appartenenza. Tre righe di `pprof.Do` nel punto di ingresso delle richieste vi fanno ottenere tutto questo.

Poiché le etichette possono contenere cose che preferireste non riversare su stderr, `GODEBUG=tracebacklabels=0` disattiva la funzionalità, e quella possibilità di disattivazione è esplicitamente destinata a restare per sempre.

### 2.4. asynctimerchan è scomparso per sempre

Go 1.23 ha reso i channel dei timer non bufferizzati (sincroni) e ha offerto `asynctimerchan=1` come modo per tornare al vecchio comportamento. Nella 1.27 questa impostazione è **rimossa in modo permanente**. I channel del package `time` sono sincroni, punto e basta, senza negoziazione.

La parte interessante è la politica introdotta insieme a essa. Un GODEBUG rimosso lasciato nel vostro `go.mod` non interrompe automaticamente la build: la interrompe solo se è impostato al **vecchio** valore:

```
# go.mod contiene: godebug asynctimerchan=1
go: error loading go.mod:
go.mod:5: removed GODEBUG "asynctimerchan" set to old value "1" (https://go.dev/doc/godebug#go-127)

# go.mod contiene: godebug asynctimerchan=0
(la build funziona)
```

Il che significa che le uniche persone che vengono rimproverate sono quelle che si affidavano davvero al comportamento rimosso. Tutti coloro che l'avevano impostata al valore predefinito finale e l'avevano dimenticata possono continuare a non pensarci. È un pezzo di archeologia delle API ben ponderato.

## 3. Libreria standard

### 3.1. encoding/json/v2: il motore è stato sostituito in volo

Questo è il grande cambiamento. [Oltre due anni di discussione sulla proposta](https://go.dev/issue/71497) sono finalmente approdati.

Ora ci sono **tre package**, e capire la suddivisione è gran parte del lavoro:

| Package                  | Compito                                                                        |
| ------------------------ | ------------------------------------------------------------------------------ |
| `encoding/json`          | L'API v1 che conoscete. **Comportamento invariato al 100%.** Ora implementata sopra la v2 |
| `encoding/json/v2`       | Elaborazione semantica. Valori Go ↔ JSON                                       |
| `encoding/json/jsontext` | Elaborazione sintattica. JSON come flusso di token                             |

Il punto principale è che `encoding/json` è stato ricostruito su un'implementazione completamente diversa e **si comporta in modo identico**. Ecco come:

```go
// encoding/json.Unmarshal di Go 1.27, abbreviato
func Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, DefaultOptionsV1())
}
```

Ogni peculiarità legacy della v1 è stata codificata come opzione, raggruppata in `DefaultOptionsV1()`, e l'API v1 applica sempre questo pacchetto. Il che significa che questo si comporta allo stesso modo nella 1.26 e nella 1.27:

```go
var m map[string]int
json.Unmarshal([]byte(`{"a":1,"a":2}`), &m)  // <nil>, map[a:2]
```

Sì, la v1 accetta ancora in silenzio le chiavi duplicate e prende l'ultima. L'ha sempre fatto. Lo fa ancora. La compatibilità significa compatibilità anche con le parti sbagliate.

**La v2, invece, ha delle opinioni:**

```go
var m map[string]int
jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &m)
// jsontext: duplicate object member name "a"

var s string
jsonv2.Unmarshal([]byte("\"\xff\""), &s)
// jsontext: invalid UTF-8 after offset 1
```

Chiavi duplicate e UTF-8 non valido vengono rifiutate. Entrambi sono davvero pericolosi, non solo disordinati: quando due parser non concordano su quale chiave duplicata vincere, nascono bug di sicurezza. Il CVE-2017-12635 di CouchDB fu esattamente questo: un corpo JSON con due chiavi `roles`, dove il validatore ne leggeva una e il livello di storage l'altra. Rifiutare è la scelta giusta.

Le opzioni sono variadiche:

```go
type Config struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitzero"`
	Timeout int      `json:"timeout,omitzero"`
}

out, _ := jsonv2.Marshal(Config{Name: "api"})
// {"name":"api"}

// chiavi delle mappe ordinate + indentazione
out, _ = jsonv2.Marshal(map[string]int{"b": 2, "a": 1},
	jsonv2.Deterministic(true), jsontext.WithIndent("  "))
// {
//   "a": 1,
//   "b": 2
// }

// rifiuta i campi sconosciuti: prima richiedeva un Decoder e DisallowUnknownFields()
var c Config
err := jsonv2.Unmarshal([]byte(`{"name":"api","nope":1}`), &c,
	jsonv2.RejectUnknownMembers(true))
// json: cannot unmarshal JSON string into Go main.Config:
//   unknown object member name "nope"
```

`Deterministic`, `MatchCaseInsensitiveNames`, `StringifyNumbers`, `FormatNilSliceAsNull`, `OmitZeroStructFields`: la maggior parte delle cose che in precedenza si risolvevano con una libreria di terze parti o con un `MarshalJSON` scritto a mano sono ora dei flag.

E la storia della migrazione è la parte migliore. **Le opzioni successive hanno la precedenza**, quindi potete adottare la rigidità della v2 un comportamento alla volta:

```go
// mantiene la semantica v1, ma rifiuta le chiavi duplicate come fa la v2
jsonv2.Unmarshal(data, &v,
	json.DefaultOptionsV1(),
	jsontext.AllowDuplicateNames(false))
// duplicate object member name
```

Non dovete portare una codebase da 200k righe sulla v2 per smettere di accettare chiavi duplicate. Cambiate un'opzione. Per qualsiasi progetto di grandi dimensioni, questo è il percorso realistico.

Prestazioni: il marshaling è più o meno alla pari, **l'unmarshaling è significativamente più veloce.** Se qualcosa va storto, `GOEXPERIMENT=nojsonv2` ripristina la vecchia implementazione, e anche quella via di uscita è prima o poi destinata alla rimozione, quindi aprite una issue invece di accomodarvi.

`jsontext` è il livello basso: `Encoder`/`Decoder` che attraversano il JSON come `Token` e `Value`, con una macchina a stati che vi mantiene onesti. Usatelo quando scrivete un trasformatore in streaming o un filtro JSON e non volete materializzare affatto valori Go.

### 3.2. Un package uuid nella libreria standard

Finalmente. RFC 9562, nella libreria standard, senza bisogno di `go get`.

```go
import "uuid"

func main() {
	fmt.Println(uuid.NewV4())
	// b97aa695-da08-472c-af81-ff088129019f

	// v7: i 48 bit più significativi sono un timestamp, quindi questi si ordinano sempre in ordine di creazione
	a, b := uuid.NewV7(), uuid.NewV7()
	fmt.Println(a.Compare(b) < 0) // true

	u, err := uuid.Parse("urn:uuid:0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	fmt.Println(u, err)
	// 0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b <nil>

	fmt.Println(uuid.Nil(), uuid.Max())
	// 00000000-0000-0000-0000-000000000000 ffffffff-ffff-ffff-ffff-ffffffffffff
}
```

L'intera API è `New`, `NewV4`, `NewV7`, `Nil`, `Max`, `Parse`, `MustParse`, e un solo tipo: `type UUID [16]byte`. Tutto qui. Potete leggere l'intera documentazione del package mentre il caffè si raffredda.

Dettagli degni di nota:

- **`UUID` è `[16]byte`**, quindi `==` funziona ed è utilizzabile direttamente come chiave di mappa. Stesso design di `google/uuid`.
- **`Nil` e `Max` sono funzioni, non variabili.** Perché una `var Nil UUID` a livello di package è una pistola carica puntata al vostro piede, e qualcuno, da qualche parte, finirebbe prima o poi per assegnarle un valore.
- I bit casuali provengono da un generatore **crittograficamente sicuro**.
- Implementa `encoding.TextMarshaler`/`TextUnmarshaler`/`TextAppender`, quindi si inserisce direttamente nelle struct JSON.
- **`NewV7` è quello che volete per le chiavi primarie dei database.** L'ordinamento temporale fa sì che il vostro indice B-tree smetta di frammentarsi, cosa in cui gli UUID v4 sono notoriamente pessimi.

Ora potete eliminare una dipendenza. Se vi servono v1/v3/v5 o opzioni di parsing più sofisticate, le librerie di terze parti hanno ancora un ruolo.

### 3.3. crypto/mldsa: firme post-quantistiche, e sono enormi

Go 1.24 ci ha dato `crypto/mlkem` per lo scambio di chiavi post-quantistico. Go 1.27 porta l'altra metà: le firme ML-DSA, standardizzate come FIPS 204.

```go
sk, _ := mldsa.GenerateKey(mldsa.MLDSA65())
pk := sk.PublicKey()

msg := []byte("release the gophers")
opts := &mldsa.Options{Context: "gosuda.org/blog"}

sig, _ := sk.Sign(rand.Reader, msg, opts)

fmt.Println("private key seed:", len(sk.Bytes()), "bytes")  // 32
fmt.Println("public key:", len(pk.Bytes()), "bytes")        // 1952
fmt.Println("signature:", len(sig), "bytes")                // 3309

fmt.Println(mldsa.Verify(pk, msg, sig, opts))
// <nil>
fmt.Println(mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: "other"}))
// mldsa: invalid signature
```

Guardate quei numeri. **Una singola firma occupa 3.309 byte.** Ed25519 ne occupa 64. È un aumento di 50 volte, e la chiave pubblica supera i 2KB in aggiunta. Se inserite alcune di queste firme in una catena di certificati, il vostro handshake TLS inizierà ad avere bisogno di una strategia propria per la MTU.

Questo è il costo reale della resistenza quantistica oggi, ed è il motivo per cui nessuno sta passando tutto subito. Ma ora è nella libreria standard, che è dove la si vuole trovare _prima_ di averne bisogno.

`Options.Context` è la separazione di dominio: firmate con la stessa chiave per scopi diversi, usate un contesto diverso per ciascuno, e una firma prodotta in un contesto non verrà verificata in un altro. L'esempio sopra mostra esattamente questo: stessa chiave, stesso messaggio, contesto diverso, rifiutata.

`PrivateKey` implementa `crypto.Signer`, quindi si inserisce nelle interfacce esistenti. `crypto/x509` gestisce chiavi e firme ML-DSA, e `crypto/tls` supporta gli schemi di firma `MLDSA44`/`MLDSA65`/`MLDSA87` in TLS 1.3.

C'è anche `SignDeterministic`, che salta la casualità, utile per i test e le build riproducibili.

### 3.4. simd: istruzioni vettoriali senza assembly

Go 1.26 ha introdotto come esperimento il package specifico per architettura `simd/archsimd`. Go 1.27 aggiunge `simd`, **portabile e indipendente dalla larghezza del vettore**. Si abilita con `GOEXPERIMENT=simd`.

```go
// dst = a*x + y
func axpy(dst, x, y []float32, a float32) {
	va := simd.BroadcastFloat32s(a)
	w := va.Len()

	i := 0
	for ; i+w <= len(x); i += w {
		vx := simd.LoadFloat32s(x[i:])
		vy := simd.LoadFloat32s(y[i:])
		vx.MulAdd(va, vy).Store(dst[i:])
	}
	// gestisce la coda con un caricamento/salvataggio parziale: nessun ciclo scalare di pulizia
	if i < len(x) {
		vx, _ := simd.LoadFloat32sPart(x[i:])
		vy, _ := simd.LoadFloat32sPart(y[i:])
		vx.MulAdd(va, vy).StorePart(dst[i:])
	}
}
```

```bash
$ GOEXPERIMENT=simd go1.27rc3 run ./simddemo
vector bits: 128 emulated: false
[4 7 10 13 16 19 22 25 28 31]
```

La scelta progettuale che conta: **la larghezza del vettore non è mai fissata nel codice.** Chiedete `va.Len()` a runtime. `VectorBitSize()` indica la larghezza effettiva, `Emulated()` indica se avete ottenuto hardware reale o una cauta imitazione software. Il mio Mac ha riportato NEON a 128 bit; una macchina AVX-512 ne riporta di più; una macchina senza nulla riporta emulazione e il codice funziona comunque.

`LoadFloat32sPart`/`StorePart` meritano una menzione speciale. La parte più fastidiosa del SIMD scritto a mano è sempre la coda irregolare alla fine dell'array, e questo la gestisce senza un ciclo scalare separato.

Ancora sperimentale, API ancora instabile, non mettetelo in produzione. Ma il fatto che si tratti di codice Go e non di assembly o cgo è una novità davvero importante.

### 3.5. hash/maphash.Hasher

Una nuova interfaccia che descrive il contratto tra un tipo valore e i contenitori basati su hash:

```go
type Hasher[T any] interface {
	Hash(*Hash, T)
	Equal(x, y T) bool
}
```

Perché? La mappa integrata di Go accetta solo chiavi `comparable`. Non potete usare una slice come chiave. Non potete definire "uguale ignorando le maiuscole". `Hasher` risolve entrambi i problemi contemporaneamente:

```go
type CaseInsensitive struct{}

func (CaseInsensitive) Hash(h *maphash.Hash, s string) {
	h.WriteString(strings.ToLower(s))
}
func (CaseInsensitive) Equal(x, y string) bool {
	return strings.ToLower(x) == strings.ToLower(y)
}

var seed = maphash.MakeSeed()

func hashOf[T any](hr maphash.Hasher[T], v T) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)   // stesso seme, altrimenti tutto questo non ha senso
	hr.Hash(&h, v)
	return h.Sum64()
}

fmt.Println(hashOf(CaseInsensitive{}, "Go") == hashOf(CaseInsensitive{}, "GO"))
// true
```

Per la semantica ordinaria di `==` esiste `ComparableHasher[T]`:

```go
hashOf(maphash.ComparableHasher[int]{}, 42)
```

Il tranello: **`Hasher` è un'interfaccia, non una struttura dati.** Non esiste ancora una tabella hash standard o un filtro di Bloom che la utilizzi. È una base per un futuro package di contenitori. Oggi lo usereste quando costruite una struttura personalizzata, oppure consumereste un'implementazione esistente come `go/types.Hasher` (che permette di usare `types.Type` come chiave di mappa, rispettando `Identical`).

La gestione del seme è affidata a voi. Se `hashOf` qui sopra generasse un seme nuovo a ogni chiamata, valori identici produrrebbero hash diversi e l'esempio stamperebbe `false`, esattamente il bug che ho scritto nel mio primo tentativo. Un seme per contenitore. (Il seme è randomizzato per neutralizzare gli attacchi DoS basati sul flooding delle hash, ed è per questo che non è semplicemente una costante.)

### 3.6. httptest.NewTestServer + synctest.Sleep: il colpo dello sleeper

Se adottate una sola cosa di questa release, scegliete questa.

`testing/synctest` è passato allo stato stabile in Go 1.25 e ci ha dato un orologio finto per testare il codice concorrente. Ma nel momento in cui il test toccava una rete reale, l'illusione crollava. `httptest.NewTestServer` di Go 1.27 usa una **rete finta in memoria**, quindi la bolla resta intatta. E `synctest.Sleep` (= `time.Sleep` + `synctest.Wait`) completa il quadro.

Ecco un test di retry con backoff esponenziale:

```go
func TestRetryWithBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hits int
		srv := httptest.NewTestServer(t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				hits++
				if hits < 3 {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				io.WriteString(w, "ok")
			}))

		client := srv.Client()
		start := time.Now()
		var body string
		for attempt := range 5 {
			resp, err := client.Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				body = string(b)
				break
			}
			synctest.Sleep(time.Duration(1<<attempt) * time.Second)
		}

		if body != "ok" {
			t.Fatalf("got %q", body)
		}
		// il backoff deve essere esattamente 1s + 2s = 3s
		if elapsed := time.Since(start); elapsed != 3*time.Second {
			t.Fatalf("elapsed = %v, want 3s", elapsed)
		}
		t.Logf("hits=%d elapsed=%v", hits, time.Since(start))
	})
}
```

```
=== RUN   TestRetryWithBackoff
    x_test.go:48: hits=3 elapsed=3s
--- PASS: TestRetryWithBackoff (0.00s)
```

Leggetelo due volte. Ha simulato tre secondi di backoff contro un vero server HTTP e ha terminato in **0,00 secondi**. E l'asserzione è `elapsed == 3*time.Second`: _esattamente_ tre secondi, non "almeno tre secondi, più o meno il jitter dello scheduler". Gli orologi finti non hanno jitter.

`synctest.Sleep` esiste per un motivo preciso: se il vostro test dorme per la stessa durata del codice sotto test, quale dei due si risveglia per primo è una questione di fortuna. `synctest.Sleep` dorme _e poi_ attende che tutte le altre goroutine della bolla siano bloccate in modo durevole, così osservate il sistema dopo che si è assestato.

Timeout, retry, circuit breaker, rate limiter: ogni test di client HTTP dipendente dal tempo che possedete può diventare veloce e deterministico. Se la vostra suite di test è attualmente tenuta insieme da `time.Sleep(100 * time.Millisecond)` e dalla speranza, questa è la vostra via d'uscita.

### 3.7. Modifiche a net/http che influiscono davvero sulla produzione

Silenziose, ma si vedranno nelle vostre metriche.

**I corpi delle risposte HTTP/1 vengono svuotati automaticamente alla chiusura.** Il contenuto non letto viene ora scaricato (fino a un limite prudente) quando chiudete il body, così la connessione può essere riutilizzata. Il che significa che finalmente potete eliminare questa formula che tutti hanno copiato dalla stessa risposta di Stack Overflow fin dal 2016:

```go
// non più necessario
defer func() {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}()
```

Per la maggior parte dei programmi questo è un no-op o un piccolo vantaggio. Se invece peggiora le cose, probabilmente rientrate nel caso che le note di rilascio descrivono con garbo: `Transport.MaxIdleConns` impostato a 0, oppure un nuovo `Client` per ogni richiesta, che aggira del tutto il limite di connessioni inattive. `Transport.DisableKeepAlives = true` nasconderà il problema, ma il consiglio effettivo delle note di rilascio è che "un'analisi più approfondita sarebbe probabilmente utile", che nel gergo del team Go significa _avete problemi più grossi_.

**Priorità HTTP/2 lato client (RFC 9218).** Il server ora rispetta i segnali di priorità del client. Se preferivate la vecchia schedulazione round-robin, impostate `Server.DisableClientPriority = true`.

**`Server.MaxHeaderValueCount`.** Limita quanti valori di header il server accetterà, con valore predefinito `DefaultMaxHeaderValueCount`. Un'altra porta chiusa su "invia diecimila header e guarda cosa succede".

**ALPN su connessioni fornite dall'utente.** Se il vostro `net.Conn` implementa `ConnectionState() tls.ConnectionState`, `Transport` e `Server` eseguiranno la negoziazione TLS ALPN su di essa, quindi i dialer personalizzati che passano per un proxy possono comunque negoziare HTTP/2.

### 3.8. Le piccole novità che fanno piacere

**`strings.CutLast` / `bytes.CutLast`.** `Cut` divide al _primo_ separatore. Non esisteva una variante "last", quindi tutti scrivevano a mano `LastIndex` più slicing, e circa il 30% di noi ha sbagliato di uno al primo tentativo.

```go
name, ext, ok := strings.CutLast("archive.tar.gz", ".")
// archive.tar gz true
```

Ottimo per le estensioni dei file e per il parsing di `host:port`, dove bisogna trovare l'ultimo due punti, perché gli indirizzi IPv6 ne sono pieni.

**`math/big.Int.Divide`.** Divisione con una modalità di arrotondamento esplicita, che sostituisce il lancio della moneta "mi serve `Quo` o `Div`?":

```go
x, y := big.NewInt(-7), big.NewInt(2)

new(big.Int).Divide(x, y, new(big.Int), big.Trunc)  // q=-3 r=-1
new(big.Int).Divide(x, y, new(big.Int), big.Floor)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Round)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Ceil)   // q=-3 r=-1
```

Se lavorate in un dominio in cui la regola di arrotondamento è scritta in un regolamento, questo fa per voi.

**`url.URL.Clone` e `url.Values.Clone`.** Copie profonde. La vecchia copia superficiale `*u` condivideva il puntatore `Userinfo`, producendo esattamente il tipo di bug che richiede un giorno per essere trovato e cinque secondi per essere corretto.

```go
orig, _ := url.Parse("https://gosuda.org/blog?tag=go&tag=1.27")
clone := orig.Clone()
clone.Host = "example.com"
fmt.Println(orig.Host, clone.Host)  // gosuda.org example.com
```

**I metodi di lettura di `net.UnixConn`** ora restituiscono direttamente `io.EOF` invece di incapsularlo in `net.OpError`. `err == io.EOF` funziona ora, come avrebbe sempre dovuto.

**`database/sql.ConvertAssign` e `driver.RowsColumnScanner`.** Funzionalità per gli autori di driver. La prima espone le conversioni di tipo che `Rows.Scan` esegue; la seconda consente ai driver di scrivere direttamente nelle destinazioni dell'utente, evitando un'allocazione intermedia.

**`unicode` dalla 15 alla 17.** Due versioni in un solo salto. Il comportamento della classificazione e della normalizzazione delle stringhe potrebbe cambiare in modo sottile. Se avete test che dipendono da questo, lo scoprirete.

**`compress/flate` è diventato più veloce**, e **i suoi byte di output potrebbero differire da quelli di Go 1.26.** Questo si propaga a `archive/zip`, `compress/gzip`, `compress/zlib` e `image/png`. Se avete test con file di riferimento che calcolano l'hash dell'output compresso, si romperanno, e non sarà una regressione. Verificatelo _prima_ di aggiornare, non durante la revisione dell'incidente.

## 4. Toolchain

### 4.1. go fix ha ricevuto più modernizzatori

`go fix` si sta silenziosamente trasformando in uno strumento di modernizzazione del codice. Go 1.27 aggiunge `atomictypes`, `embedlit`, `slicesbackward` e `unsafefuncs`. Usate `-diff` per l'anteprima:

```go
package fixdemo

import (
	"sync"
	"sync/atomic"
)

type Base struct{ ID int }
type User struct {
	Base
	Name string
}

func New() User {
	return User{Base: Base{ID: 1}, Name: "gopher"}
}

var counter int64

func Incr() { atomic.AddInt64(&counter, 1) }

func Reverse(s []string) {
	for i := len(s) - 1; i >= 0; i-- {
		_ = s[i]
	}
}

func Spawn(wg *sync.WaitGroup) {
	wg.Add(1)
	go func() {
		defer wg.Done()
	}()
}
```

```bash
$ go1.27rc3 fix -diff ./fixdemo
```

```diff
 import (
+	"slices"
 	"sync"
 	"sync/atomic"
 )

 func New() User {
-	return User{Base: Base{ID: 1}, Name: "gopher"}
+	return User{ID: 1, Name: "gopher"}
 }

-var counter int64
+var counter atomic.Int64

-func Incr() { atomic.AddInt64(&counter, 1) }
+func Incr() { counter.Add(1) }

 func Reverse(s []string) {
-	for i := len(s) - 1; i >= 0; i-- {
-		_ = s[i]
+	for _, v := range slices.Backward(s) {
+		_ = v
 	}
 }

 func Spawn(wg *sync.WaitGroup) {
-	wg.Add(1)
-	go func() {
-		defer wg.Done()
-	}()
+	wg.Go(func() {
+	})
 }
```

Quattro modernizzatori sono intervenuti su un piccolo file:

- `embedlit`: riscrive i literal incorporati usando la nuova sintassi del §1.2
- `atomictypes`: `atomic.AddInt64(&x, 1)` diventa `atomic.Int64.Add(1)`, che rende impossibile l'accesso non atomico e corregge silenziosamente bug di allineamento a 32 bit che non sapevate di avere
- `slicesbackward`: i cicli all'indietro diventano `slices.Backward`
- `waitgroupgo`: il rituale `Add`/`go`/`Done` diventa `wg.Go` (rinominato da `waitgroup` della 1.26 per evitare ambiguità)

`go tool fix help` elenca tutti i 26; `go tool fix help <name>` ne spiega uno. Inoltre, `fmtappendf` è stato rimosso "per motivi stilistici", che è un modo splendidamente diplomatico per descrivere quanto accaduto in quel thread della issue.

Eseguire `go fix ./...` su una vecchia codebase è un pomeriggio davvero soddisfacente. Leggete prima il diff, ovviamente.

### 4.2. go test esegue stdversion per impostazione predefinita

Questo è il cambiamento con più probabilità di interrompere la vostra giornata.

`go test` ora esegue per impostazione predefinita il controllo vet `stdversion`, segnalando i simboli della libreria standard più recenti di quanto consentito dalla direttiva `go` del vostro `go.mod`:

```go
// go.mod dice: go 1.24
package sv

import "strings"

func Ext(name string) string {
	_, ext, _ := strings.CutLast(name, ".")  // CutLast è un simbolo della 1.27
	return ext
}
```

```
$ go1.27rc3 test ./...
# sv
./x.go:6:23: strings.CutLast requires go1.27 or later (module is go1.24)
FAIL	sv [build failed]
```

Questo elimina la classica modalità di fallimento in cui tutto funziona sulla vostra macchina (toolchain più recente) ed esplode in CI o nell'ambiente più vecchio di un utente. Se pubblicate librerie con una direttiva `go` conservativa, questo è un regalo.

### 4.3. go test -json ha ottenuto OutputType

Le righe `"Action":"output"` ora contengono un campo opzionale `"OutputType"`: `"error"`, `"error-continue"` oppure `"frame"`.

```
'frame'  '=== RUN   TestFail\n'
None     '    x_test.go:6: hello\n'
'error'  '    x_test.go:7: boom\n'
'frame'  '--- FAIL: TestFail (0.00s)\n'
'frame'  'FAIL\n'
```

L'output di `t.Log` (senza campo), l'output di `t.Error` (`error`) e le righe generate dal framework (`frame`) ora sono distinguibili. Chiunque abbia scritto una regex per capire quali righe dell'output dei test siano "reali" può ora eliminarla.

### 4.4. Miglioramenti di go doc

**Sintassi `package@version`.** Leggete la documentazione di una versione specifica senza aggiungerla al vostro modulo:

```bash
$ go1.27rc3 doc golang.org/x/sync/errgroup@v0.10.0
package errgroup // import "golang.org/x/sync/errgroup"
...
```

Utile per controllare cosa è cambiato prima di un aggiornamento.

**`-ex` e stampa del sorgente degli esempi:**

```bash
$ go1.27rc3 doc -ex strings | grep Example
    func ExampleClone()
    func ExampleCompare()
    func ExampleContains()
    func ExampleCut()
    func ExampleCutPrefix()
    ...

$ go1.27rc3 doc strings.ExampleCut
package main

import (
	"fmt"
	"strings"
)

func main() {
	show := func(s, sep string) {
		before, after, found := strings.Cut(s, sep)
		fmt.Printf("Cut(%q, %q) = %q, %q, %v\n", s, sep, before, after, found)
	}
	show("Gopher", "Go")
	...
}

Output:
Cut("Gopher", "Go") = "", "pher", true
```

Sorgente dell'esempio _e_ output atteso, nel terminale, senza aprire una scheda del browser che sarà ancora aperta il prossimo giovedì.

### 4.5. go mod tidy ripulisce i vostri blocchi require

Per i moduli con `go 1.27` o successivo, `go mod tidy` unisce i blocchi `require` sparsi in al massimo due (diretti e indiretti), preservando i commenti associati.

```go
// Prima
module tidydemo

go 1.27

require golang.org/x/sync v0.10.0

// networking
require golang.org/x/net v0.33.0

require (
	golang.org/x/sys v0.28.0 // indirect
)

require golang.org/x/text v0.21.0 // indirect
```

```go
// Dopo: go mod tidy
module tidydemo

go 1.27

require (
	// networking
	golang.org/x/net v0.33.0
	golang.org/x/sync v0.10.0
)
```

Notate che il commento `// networking` è sopravvissuto. Questo serve soprattutto a ripulire dopo la **risoluzione dei conflitti di merge di Git**, che è il luogo in cui nascono i blocchi `require` vaganti. Se il vostro team conta più di tre persone che aggiungono dipendenze, i conflitti nel vostro `go.mod` stanno per diventare sensibilmente più silenziosi.

### 4.6. Varie

- **Supporto a `bzr` rimosso.** Se questo vi riguarda, mi piacerebbe davvero sentire la vostra storia.
- **`go tool trace -http` si associa a localhost** quando viene specificata solo una porta. `-http=:6060` non si mette più in ascolto su tutte le interfacce. Usate `-http=0.0.0.0:6060` se lo intendete davvero. Questo ora è allineato a `go tool pprof` e previene il occasionale profiler pubblico accidentale.
- **I file di risposta (`@file`)** sono supportati da `compile`, `link`, `asm`, `cgo`, `cover` e `pack`, in un formato compatibile con GCC. Per i sistemi di build che superano i limiti di lunghezza della riga di comando: salve, Bazel.

## 5. Compilatore, linker, port

**Compilatore.** I nomi di file relativi nelle direttive `//line` ora vengono risolti rispetto alla directory del file che le contiene, in accordo con `go/scanner`. Rilevante se scrivete generatori di codice.

Anche i nomi dei simboli dei letterali di funzione (closure) sono ora più semplici: lo stesso nome indipendentemente dall'inlining, e più istanze dello stesso letterale possono condividere il codice nel binario. Nessuna modifica funzionale, _tranne_ questa: il codice che confronta l'identità delle funzioni tramite `reflect.Value.Pointer` vedrà "uguale" più spesso di prima. Quel confronto non è mai stato valido, ma se lo usate, ora è il momento in cui inizierà a mentirvi più apertamente.

**Linker.** Le nuove opzioni `-macos` e `-macsdk` impostano le versioni di OS e SDK nel comando di caricamento `LC_BUILD_VERSION` di macOS.

**Port.**

- **Darwin ora richiede macOS 13 Ventura o successivo**, come annunciato nella 1.26. Controllate i vostri runner CI.
- **PowerPC (`GOOS=linux GOARCH=ppc64`) è passato all'ABI ELFv2.** Richiede il kernel Linux 3.13+ (RHEL7 ha fatto il backport alla 3.10). Cgo, PIE e il linking esterno sono ora supportati. Se usate cgo ma vi serve un binario statico puro Go, impostate `CGO_ENABLED=0`.

## 6. Checklist per l'aggiornamento

Go 1.27 prende sul serio la compatibilità, ma verificate questi punti prima di cambiare versione:

- [ ] **Test con file di riferimento sull'output compresso.** `compress/flate` ha cambiato gli encoder; i byte di gzip/zip/png potrebbero differire.
- [ ] **Test che confrontano stringhe di messaggi di errore JSON.** Il comportamento è identico; **il testo dell'errore no.**
- [ ] **GODEBUG rimossi in `go.mod`.** `asynctimerchan`, `gotypesalias`, `tlsrsakex`, `tls3des`, `tls10server`, `tlsunsafeekm`, `x509keypairleaf`: questi fanno fallire la build solo se impostati ai loro valori _vecchi_.
- [ ] **Violazioni di `stdversion`.** `go test` le rileva ora. Eseguitelo presto se mantenete una libreria con una direttiva `go` conservativa.
- [ ] **Runner CI macOS 12 o precedenti.** Il supporto è terminato.
- [ ] **Test che fanno asserzioni sui nomi dei simboli dei letterali di funzione** e **confronti di funzioni con `reflect.Value.Pointer`.**
- [ ] **`Transport.MaxIdleConns = 0`** oppure un `Client` per richiesta. Insieme allo svuotamento automatico dei body delle risposte, questo potrebbe rallentare.

## Considerazioni conclusive

Go 1.27 è la release in cui è arrivata insieme una grande quantità di manutenzione rimandata.

I metodi generici erano il pezzo mancante del lavoro sui generics del 1.18. I selettori di campo nei literal di struct hanno chiuso una issue aperta da undici anni. `encoding/json/v2` è stato il frutto di due anni di discussione sulla proposta. E `uuid` ha colmato un vuoto che praticamente ogni progetto Go stava riempiendo con la stessa dipendenza di terze parti da un decennio.

Se volete un ordine di priorità per ottenere davvero valore da tutto questo:

1. **`httptest.NewTestServer` + `synctest.Sleep`**: i test HTTP dipendenti dal tempo diventano veloci e deterministici. Il miglior rapporto sforzo-resa dell'intera release.
2. **Il profilo dei goroutine leak**: esponete un endpoint in staging e preparatevi a sentirvi umiliati.
3. **Etichette delle goroutine nei traceback**: tre righe di `pprof.Do` nel punto di ingresso delle richieste trasformano il vostro prossimo dump dello stack alle 3 di notte in qualcosa di leggibile.
4. **`go fix ./...`**: lasciate che lo strumento faccia la modernizzazione.
5. **`encoding/json/v2`**: senza fretta. Adottatelo un'opzione alla volta.

Prendete `go1.27rc3` ed eseguite ora la vostra suite di test. Tutto ciò che è in quella checklist è molto più piacevole da scoprire di martedì pomeriggio che durante un incidente.

**Riferimenti**

- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [The Go Programming Language Specification](https://go.dev/ref/spec)
- [proposal: encoding/json/v2 (#71497)](https://go.dev/issue/71497)
- [proposal: portable SIMD (#78902)](https://go.dev/issue/78902)
- [proposal: hash/maphash.Hasher (#70471)](https://go.dev/issue/70471)
