---
id: 1a31e06c0d969b4b6cbbc590259cf089
author: iwanhae
title: Go 1.27, czyli jak przestałem się martwić i pokochałem generic methods
description: Generic methods, encoding/json/v2, standardowy pakiet uuid oraz goroutine leak detector, który rzeczywiście działa. Przegląd Go 1.27 wraz z przykładami, które zostały faktycznie uruchomione.
language: pl
date: 2026-08-15T02:08:43.129534158Z
path: /blog/posts/go-1-27-or-how-i-learned-to-stop-worrying-and-love-generic-methods-za800e454
category: release
---

![Overview of Go 1.27](/assets/images/whats-new-in-go1.27/overview.webp)

Go 1.27 pojawia się w sierpniu 2026 roku i tym razem zmianie uległ sam język. Nie jest to zmiana pokroju „dodaliśmy nową funkcję do `slices`”, lecz zmiana o charakterze fundamentalnym. Wprowadzono generic methods. Zamknięto zgłoszenie sprzed jedenastu lat. Pakiet `encoding/json` został dyskretnie zastąpiony nowym silnikiem w trakcie pełnego funkcjonowania ekosystemu.

Każdy poniższy przykład został uruchomiony na `go1.27rc3` (darwin/arm64). Każdy blok wyjściowy stanowi rzeczywisty wynik, wklejony bezpośrednio bez modyfikacji, włączając w to komunikaty błędów. Jeśli cokolwiek wygląda nietypowo, wynika to wyłącznie z dokładnego brzmienia komunikatów kompilatora.

```bash
go install golang.org/dl/go1.27rc3@latest
go1.27rc3 download
```

## 1. Język uległ zmianie (tak, naprawdę)

### 1.1. Generic Methods

Od wersji Go 1.18 dysponujemy generics i od tej samej wersji prowadzimy niezmienną rozmowę. Przebiega ona następująco:

> „Napiszę po prostu metodę `Map` dla mojego typu slice:”
>
> `method must have no type parameters`
>
> „...dobrze. Niech zatem będzie to funkcja na poziomie pakietu.”

Metody mogły korzystać wyłącznie z type parameters zadeklarowanych przez _receiver_. Sama metoda nie mogła wprowadzać nowych parametrów. W rezultacie każda generyczna transformacja trafiała do zakresu pakietu, gdzie spoczywała obok siedemnastu innych niezależnych funkcji pomocniczych noszących różne warianty nazwy `MapSlice`.

Go 1.27 rozwiązuje ten problem:

```go
type List[E any] []E

// F jest type parameter zadeklarowanym przez samą metodę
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

Receiver nie musi nawet być generyczny. Zwykły struct może posiadać generic method:

```go
type Bag struct{ items []any }

func (b *Bag) Add[T any](v T) { b.items = append(b.items, v) }
```

Zanim jednak przystąpią Państwo jeszcze dziś do refaktoryzacji całej bazy kodu, należy zwrócić uwagę na **dwa ograniczenia**, które mają większe znaczenie, niż mogłoby się wydawać:

1. Metody interfejsu nie mogą deklarować type parameters.
2. Generic methods nie mogą implementować metod interfejsu.

To drugie ograniczenie okaże się najbardziej dotkliwe w praktyce:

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

Zatem generic methods oraz dynamic dispatch nie współgrają ze sobą. Nie wynika to ze skąpstwa zespołu Go, lecz z faktu, że generic method ma nieskończenie wiele konkretyzacji (instantiations), podczas gdy interface method table musi być skończona i znana w czasie kompilacji. Nieskończonego zbioru nie można umieścić w skończonej tablicy. Rzeczywistość wyklucza takie rozwiązanie.

W ujęciu praktycznym: generic methods służą konkretnym typom udostępniającym API o charakterze narzędziowym. Wszystko, co musi pozostawać ukryte za interfejsem, nadal wymaga dotychczasowego podejścia.

Biblioteka standardowa już wykorzystała tę możliwość. Typ `Rand` z pakietu `math/rand/v2` otrzymał generic method:

```go
func (r *Rand) N[Int intType](n Int) Int
```

```go
r := rand.New(rand.NewPCG(1, 2))
fmt.Println(r.N(int32(100)))     // 76
fmt.Println(r.N(time.Second))    // 616.436223ms
```

Wcześniej wyłącznie funkcja pakietowa `rand.N` była generyczna, co wymuszało korzystanie ze źródła globalnego. Teraz własna, zainicjalizowana instancja `*Rand` zapewnia tę samą wygodę. Niewielka zmiana, lecz wysoce użyteczna.

### 1.2. Struct Literal Field Selectors, czyli: Issue #9859 wreszcie przechodzi do historii

Embedding udostępnia składnię `u.ID`. Embedding _nie_ udostępnia jednak składni `User{ID: 1}`. Zamiast tego wymaga `User{Base: Base{ID: 1}}`, co stanowi charakterystyczny dla Go sposób upewnienia się, czy programista rzeczywiście miał to na myśli.

[Issue #9859](https://go.dev/issue/9859) zostało zgłoszone w 2015 roku. Obecnie jest już zamknięte. Gdzieś w świecie pewien programista Go, który zdążył w międzyczasie dwukrotnie zmienić zawód, właśnie otrzymuje powiadomienie z GitHuba.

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

// Go 1.27: bezpośrednie użycie promoted field
line := Line{name: "diagonal", q: Point3D{y: -4, z: 12.3}}
```

`name` nie jest polem typu `Line`. Jest polem osadzonego typu `Object`. Wcześniej należało napisać `Line{Object: Object{name: "diagonal"}, ...}`.

Teraz pora na szczegółowe uwarunkowania, które zostały zweryfikowane poprzez faktyczną próbę kompilacji każdego z poniższych przypadków.

**(a) Klucz nadal pozostaje zwykłym identyfikatorem.** Nie można zapisać dowolnej ścieżki selektora.

```go
_ = Line{Object.name: "x"}   // invalid field name Object.name in struct literal
_ = Line{p.x: 1}             // invalid field name p.x in struct literal
```

Nie jest to zatem funkcja oznaczająca, że „klucze działają teraz jak dostęp do pól”. Oznacza ona konkretnie, że „dozwolone są niejawnie promowane nazwy pól”. Zakres jest więc nieco węższy, niż sugeruje sam nagłówek.

**(b) Nie można jednocześnie określić embedded field oraz pola z niego promowanego.**

```go
obj := Object{"edge", "black"}
_ = Line{Object: obj, name: "diagonal"}
// cannot specify promoted field name and enclosing embedded field Object
```

Jest to w pełni uzasadnione. Przekazano kompilatorowi dwie sprzeczne instrukcje dotyczące tego samego obszaru pamięci, a ten słusznie odmówił zgadywania.

**(c) Pointer embedding nie jest objęty tą funkcjonalnością.**

```go
type PtrEmbed struct {
	*Object
	z int
}

_ = PtrEmbed{name: "x"}
// invalid implicit pointer indirection to reach name
```

Aby podążać za wskaźnikiem, trzeba najpierw posiadać ten wskaźnik, a w momencie konstruowania literału jeszcze on nie istnieje. To ograniczenie również jest zasadne.

Dobra wiadomość: narzędzie `go fix` przepisze dotychczasowe literały automatycznie. Więcej informacji na ten temat w dalszej części tekstu.

### 1.3. Function Type Inference stało się mniej arbitralne

Type inference dla funkcji generycznych działało dotychczas w jednych kontekstach, a w innych nie, bez wyraźnej zasady tłumaczącej to zróżnicowanie. Przypisanie do zmiennej? Bez problemu. Umieszczenie dokładnie tej samej funkcji w polu struktury? Błąd kompilatora z prośbą o zapisanie `double[int]`, jakbyśmy nadal znajdowali się w 2022 roku.

Go 1.27 sprawia, że type inference działa w **każdym kontekście, w którym typ docelowy jest jednoznacznie znany**:

```go
func double[T ~int | ~float64](v T) T { return v * 2 }

type S struct{ f func(int) int }
type A [1]func(int) int

func main() {
	s := S{f: double}          // 1.26: wymagało double[int]
	a := A{double}             // 1.26: wymagało double[int]

	c := make(chan func(int) int, 1)
	c <- double                // 1.26: wymagało double[int]

	var fn func(float64) float64 = double  // to zawsze działało

	fmt.Println(s.f(21), a[0](5), (<-c)(7), fn(1.5))
	// 42 10 14 3
}
```

Jedna funkcja `double`, skonkretyzowana jako `func(int) int` w trzech miejscach oraz jako `func(float64) float64` w czwartym, wyłącznie na podstawie kontekstu. W przypadku stosowania struktur konfiguracyjnych lub tablic handlerów wypełnionych wartościami funkcyjnymi, z bazy kodu zniknie spora liczba zbędnych zapisów `[T]`.

## 2. Runtime: darmowa wydajność i wykrywacz wycieków

### 2.1. Size-Specialized Allocation

Kompilator generuje teraz wywołania procedur alokacji wyspecjalizowanych pod kątem rozmiaru dla małych obiektów. Informacje o wydaniu deklarują przyspieszenie sięgające 30% dla alokacji poniżej 80 bajtów oraz około 1% ogólnego zysku w programach intensywnie alokujących pamięć.

Nie należy bezkrytycznie wierzyć notatkom do wydania bez własnych pomiarów, zatem:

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
# domyślnie (size-specialized malloc włączony)
BenchmarkAlloc-12     3000000     5.358 ns/op
BenchmarkSlice-12     3000000    13.58 ns/op

# GOEXPERIMENT=nosizespecializedmalloc
BenchmarkAlloc-12     3000000     8.722 ns/op
BenchmarkSlice-12     3000000    20.81 ns/op

```

30-35% szybciej w microbenchmarku, który nie robi niczego poza alokacją na architekturze Apple Silicon. Innymi słowy: jest to scenariusz optymistyczny, uzyskany w warunkach laboratoryjnych przez test zaprojektowany tak, by wyeksponować samą zmianę. W rzeczywistym programie GC oraz właściwa logika obliczeniowa zniwelują większość tego zysku. Deklaracja ~1% jest w pełni uczciwa.

Kosztem jest rozmiar pliku binarnego. Hello World:

```
2413202 bytes  (default)
2361826 bytes  (nosizespecializedmalloc)
```

Około 50 KB, wartość stała, niezależna od rozmiaru programu. Funkcję można wyłączyć za pomocą `GOEXPERIMENT=nosizespecializedmalloc`, jednak **ta możliwość ma zostać usunięta w Go 1.28**, dlatego należy ją traktować wyłącznie jako obejście przy zgłaszaniu błędów, a nie stałe rozwiązanie.

### 2.2. Goroutine Leak Profile jest już gotowy do użycia

Eksperymentalny w Go 1.26, ogólnie dostępny w 1.27. Flaga `goroutineleakprofile` w GOEXPERIMENT zniknęła; mechanizm działa domyślnie.

```go
func leak() {
	ch := make(chan int) // nikt nigdy nie wyśle tu wartości. nikt.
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

Trzy goroutines, trwale zablokowane, wraz z nazwą pliku i numerem linii wskazującymi dokładnie miejsce popełnienia błędu.

Mechanizm stojący za tym rozwiązaniem jest wyjątkowo pomysłowy: **ponownie wykorzystuje analizę osiągalności (reachability analysis) wykonywaną przez garbage collector**. Jeśli goroutine G jest zablokowana na prymitywie P, a P jest nieosiągalny z poziomu jakiejkolwiek uruchamialnej goroutine (lub czegokolwiek, co te goroutines mogłyby wybudzić), wówczas nic już nigdy nie uzyska dostępu do P, więc G nigdy się nie wybudzi. Nie jest to heurystyka, lecz formalny dowód.

Ten sam projekt niesie ze sobą oczywiste ograniczenie: jeśli channel lub mutex jest osiągalny poprzez zmienną globalną albo zmienną lokalną jakiejś wciąż działającej goroutine, GC nadal go widzi, zatem runtime nie może niczego rozstrzygnąć. Warto zauważyć, że nawet powyższy prosty przykład wymaga dwóch wywołań `runtime.GC()`, aby zgłosić wyciek. Nie wykryje on każdego przypadku.

Wykryje jednak klasyczny scenariusz „zapomnieliśmy anulować context, przez co worker goroutine żyje w nieskończoność”, który stanowi zdecydowaną większość rzeczywistych wycieków.

Po zaimportowaniu `net/http/pprof` profil ten jest również dostępny pod adresem `/debug/pprof/goroutineleak`. Warto udostępnić go w środowisku staging, sprawdzać co tydzień i z pokorą przyjąć wyniki.

Autorem tego wkładu jest Vlad Saioc z firmy Uber, który z całą pewnością zasługuje na wyrazy uznania.

### 2.3. Tracebacks wskazują teraz, które żądanie uległo awarii

Dla modułów deklarujących wersję Go 1.27 lub nowszą nagłówki traceback zawierają teraz etykiety goroutine z pakietu `runtime/pprof`.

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

Istotny szczegół: **etykiety są dziedziczone przez potomne goroutines.** Goroutine 3 nigdy nie ustawiła etykiety; otrzymała ją od swojego rodzica.

Zatem następnym razem, gdy na produkcji wystąpi deadlock i ktoś wyśle sygnał SIGQUIT do procesu, zamiast 4 000 identycznie wyglądających goroutines otrzymają Państwo 4 000 goroutines oznaczonych informacją o tym, do jakiego żądania i jakiego tenanta należą. Wystarczą trzy linie kodu z `pprof.Do` w punkcie wejścia żądania.

Ponieważ etykiety mogą zawierać dane, których nie chcieliby Państwo wypisywać na stderr, opcja `GODEBUG=tracebacklabels=0` wyłącza tę funkcję i według oficjalnej deklaracji ma pozostać dostępna na stałe.

### 2.4. asynctimerchan znika bezpowrotnie

Go 1.23 uczynił timer channels niebuforowanymi (synchronicznymi) i udostępnił ustawienie `asynctimerchan=1` jako powrót do poprzedniego zachowania. W wersji 1.27 opcja ta zostaje **trwale usunięta**. Kanały z pakietu `time` są synchroniczne, definitywnie i bez wyjątków.

Ciekawa jest polityka wprowadzona wraz z tą zmianą. Usunięta dyrektywa GODEBUG pozostawiona w `go.mod` nie przerywa automatycznie kompilacji; błąd występuje wyłącznie wtedy, gdy jest ustawiona na **starą** wartość:

```
# go.mod zawiera: godebug asynctimerchan=1
go: error loading go.mod:
go.mod:5: removed GODEBUG "asynctimerchan" set to old value "1" (https://go.dev/doc/godebug#go-127)

# go.mod zawiera: godebug asynctimerchan=0
(kompiluje się bez błędów)
```

Oznacza to, że jedynymi osobami otrzymującymi błąd są te, które faktycznie polegały na usuniętym zachowaniu. Wszyscy, którzy ustawili wartość docelową i o tym zapomnieli, nie muszą podejmować żadnych działań. To bardzo przemyślany przykład ewolucji API.

## 3. Biblioteka standardowa

### 3.1. encoding/json/v2: wymiana silnika w trakcie lotu

To największa zmiana w tym wydaniu. [Ponad dwa lata dyskusji nad propozycją](https://go.dev/issue/71497) doczekały się finału.

Istnieją obecnie **trzy pakiety**, a zrozumienie tego podziału stanowi klucz do ich prawidłowego wykorzystania:

| Package                  | Zadanie                                                                               |
| ------------------------ | ------------------------------------------------------------------------------------- |
| `encoding/json`          | Znane API v1. **Zachowanie w 100% niezmienione.** Obecnie zaimplementowane na bazie v2 |
| `encoding/json/v2`       | Przetwarzanie semantyczne. Wartości Go ↔ JSON                                         |
| `encoding/json/jsontext` | Przetwarzanie syntaktyczne. JSON jako strumień tokenów                                |

Najważniejsza informacja brzmi: pakiet `encoding/json` został odbudowany na całkowicie nowej implementacji **i zachowuje się identycznie**. Dzieje się to w następujący sposób:

```go
// encoding/json.Unmarshal w Go 1.27, w skrócie
func Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, DefaultOptionsV1())
}
```

Każda historyczna osobliwość wersji v1 została zakodowana jako opcja, zebrana w pakiecie `DefaultOptionsV1()`, a API v1 zawsze ten zestaw stosuje. Oznacza to, że poniższy kod działa identycznie w Go 1.26 i 1.27:

```go
var m map[string]int
json.Unmarshal([]byte(`{"a":1,"a":2}`), &m)  // <nil>, map[a:2]
```

Tak, v1 nadal bez ostrzeżenia akceptuje zduplikowane klucze i przyjmuje ostatni z nich. Tak było zawsze i tak pozostaje. Zgodność wsteczna oznacza zgodność również z wadliwymi elementami.

**Tymczasem v2 ma własne zasady:**

```go
var m map[string]int
jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &m)
// jsontext: duplicate object member name "a"

var s string
jsonv2.Unmarshal([]byte("\"\xff\""), &s)
// jsontext: invalid UTF-8 after offset 1
```

Zduplikowane klucze oraz nieprawidłowe kodowanie UTF-8 są odrzucane. Oba przypadki są realnie niebezpieczne, nie tylko niechlujne: gdy dwa parsery nie zgadzają się co do tego, który zduplikowany klucz wygrywa, powstają podatności bezpieczeństwa. Luka CVE-2017-12635 w CouchDB dotyczyła właśnie tego problemu: dokument JSON zawierał dwa klucze `roles`, przy czym warstwa walidacji odczytywała jeden, a warstwa składowania drugi. Odrzucanie takich danych jest właściwą decyzją.

Opcje są przekazywane jako argumenty wariadyczne:

```go
type Config struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitzero"`
	Timeout int      `json:"timeout,omitzero"`
}

out, _ := jsonv2.Marshal(Config{Name: "api"})
// {"name":"api"}

// posortowane klucze mapy + wcięcia
out, _ = jsonv2.Marshal(map[string]int{"b": 2, "a": 1},
	jsonv2.Deterministic(true), jsontext.WithIndent("  "))
// {
//   "a": 1,
//   "b": 2
// }

// odrzucanie nieznanych pól; wcześniej wymagało Decoder i DisallowUnknownFields()
var c Config
err := jsonv2.Unmarshal([]byte(`{"name":"api","nope":1}`), &c,
	jsonv2.RejectUnknownMembers(true))
// json: cannot unmarshal JSON string into Go main.Config:
//   unknown object member name "nope"
```

`Deterministic`, `MatchCaseInsensitiveNames`, `StringifyNumbers`, `FormatNilSliceAsNull`, `OmitZeroStructFields`: większość problemów, które wcześniej wymagały biblioteki zewnętrznej lub ręcznej implementacji `MarshalJSON`, jest teraz dostępna w postaci flag.

Najlepszym aspektem jest jednak ścieżka migracji. **Późniejsze opcje mają pierwszeństwo**, dzięki czemu rygor v2 można wprowadzać po jednym zachowaniu naraz:

```go
// zachowanie semantyki v1, lecz odrzucanie zduplikowanych kluczy jak w v2
jsonv2.Unmarshal(data, &v,
	json.DefaultOptionsV1(),
	jsontext.AllowDuplicateNames(false))
// duplicate object member name
```

Nie ma konieczności przepisywania 200-tysięcznej bazy kodu na v2, aby przestać akceptować zduplikowane klucze. Wystarczy zmienić jedną opcję. W przypadku dużych projektów jest to najbardziej realistyczna droga.

Wydajność: marshaling pozostaje na zbliżonym poziomie, natomiast **unmarshaling jest znacząco szybszy**. W razie problemów `GOEXPERIMENT=nojsonv2` przywraca dawną implementację; również ta opcja docelowo zniknie, dlatego lepiej zgłosić błąd niż na stałe przy niej pozostać.

`jsontext` to warstwa niskopoziomowa: `Encoder`/`Decoder` przetwarzające JSON jako ciągi `Token` i `Value` przy wsparciu maszyny stanów pilnującej poprawności. Warto po nią sięgnąć podczas pisania strumieniowego transformera lub filtra JSON, gdy nie chcemy w ogóle materializować wartości Go.

### 3.2. Standardowy pakiet uuid

Wreszcie. Standard RFC 9562 w bibliotece standardowej, bez konieczności używania `go get`.

```go
import "uuid"

func main() {
	fmt.Println(uuid.NewV4())
	// b97aa695-da08-472c-af81-ff088129019f

	// v7: górne 48 bitów to znacznik czasu, więc wartości zawsze sortują się w kolejności utworzenia
	a, b := uuid.NewV7(), uuid.NewV7()
	fmt.Println(a.Compare(b) < 0) // true

	u, err := uuid.Parse("urn:uuid:0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	fmt.Println(u, err)
	// 0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b <nil>

	fmt.Println(uuid.Nil(), uuid.Max())
	// 00000000-0000-0000-0000-000000000000 ffffffff-ffff-ffff-ffff-ffffffffffff
}
```

Całe API obejmuje `New`, `NewV4`, `NewV7`, `Nil`, `Max`, `Parse`, `MustParse` oraz jeden typ: `type UUID [16]byte`. To wszystko. Dokumentację całego pakietu można przeczytać, zanim ostygnie kawa.

Szczegóły warte zapamiętania:

- **`UUID` to `[16]byte`**, dzięki czemu działa operator `==` i typ może bezpośrednio pełnić rolę klucza mapy. Jest to ten sam projekt co w `google/uuid`.
- **`Nil` oraz `Max` są funkcjami, a nie zmiennymi.** Pakietowa zmienna `var Nil UUID` stanowiłaby potencjalne źródło poważnych błędów, ponieważ ktoś mógłby przypadkowo przypisać do niej nową wartość.
- Losowe bity pochodzą z generatora **kryptograficznie bezpiecznego**.
- Typ implementuje `encoding.TextMarshaler`/`TextUnmarshaler`/`TextAppender`, dlatego bezpośrednio współpracuje ze strukturami JSON.
- **`NewV7` jest właściwym wyborem dla kluczy głównych w bazach danych.** Uporządkowanie czasowe zapobiega fragmentacji indeksu B-tree, co stanowi dobrze znaną wadę UUID v4.

Można teraz usunąć jedną zależność. W przypadku potrzeby użycia v1/v3/v5 lub bardziej rozbudowanych opcji parsowania biblioteki zewnętrzne nadal zachowują swoją użyteczność.

### 3.3. crypto/mldsa: podpisy postkwantowe i ich ogromny rozmiar

Go 1.24 wprowadził `crypto/mlkem` do postkwantowej wymiany kluczy. Go 1.27 dostarcza drugą połowę rozwiązania: podpisy ML-DSA, ustandaryzowane jako FIPS 204.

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

Warto zwrócić uwagę na te liczby. **Pojedynczy podpis zajmuje 3 309 bajtów.** Ed25519 zajmuje 64 bajty. To ponad pięćdziesięciokrotny wzrost, a sam klucz publiczny dokłada do tego prawie 2 KB. Umieszczenie kilku takich podpisów w łańcuchu certyfikatów sprawi, że TLS handshake zacznie wymagać odrębnej strategii dotyczącej MTU.

Taki jest rzeczywisty współczesny koszt odporności na komputery kwantowe i z tego właśnie powodu nikt nie przechodzi na to rozwiązanie z dnia na dzień. Jednak obecnie znajduje się ono już w bibliotece standardowej, czyli dokładnie tam, gdzie powinno być, _zanim_ stanie się niezbędne.

`Options.Context` zapewnia domain separation: można podpisywać tym samym kluczem dla różnych celów, stosując odmienny kontekst dla każdego z nich, dzięki czemu podpis z jednego kontekstu nie przejdzie weryfikacji w innym. Powyższy przykład ilustruje dokładnie to zachowanie: ten sam klucz, ta sama wiadomość, inny kontekst, odrzucenie.

`PrivateKey` implementuje interfejs `crypto.Signer`, więc bez trudu integruje się z istniejącymi interfejsami. Pakiet `crypto/x509` obsługuje klucze i podpisy ML-DSA, a `crypto/tls` wspiera schematy podpisów `MLDSA44`/`MLDSA65`/`MLDSA87` w protokole TLS 1.3.

Dostępna jest również metoda `SignDeterministic`, która pomija losowość, co okazuje się przydatne w testach oraz powtarzalnych kompilacjach.

### 3.4. simd: instrukcje wektorowe bez asemblera

Go 1.26 wprowadził zależny od architektury eksperymentalny pakiet `simd/archsimd`. Go 1.27 dodaje `simd`: **przenośny i niezależny od szerokości wektora**. Należy go włączyć za pomocą `GOEXPERIMENT=simd`.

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
	// obsługa końcówki tablicy za pomocą częściowego load/store bez pętli skalarnej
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

Najistotniejsza decyzja projektowa: **szerokość wektora nigdy nie jest wpisywana na stałe.** Sprawdza się `va.Len()` w czasie wykonania. `VectorBitSize()` zwraca rzeczywistą szerokość, a `Emulated()` informuje, czy korzystamy ze sprzętu, czy z emulacji programowej. Na komputerze Mac zwrócono 128-bitowe NEON; maszyna z AVX-512 zwróci większą wartość; urządzenie bez wsparcia sprzętowego zgłosi emulację, a kod i tak zadziała.

Na szczególne wyróżnienie zasługują metody `LoadFloat32sPart`/`StorePart`. Najbardziej uciążliwą częścią ręcznie pisanego kodu SIMD jest zawsze niepełna końcówka tablicy, a te funkcje rozwiązują ten problem bez osobnej pętli skalarnej.

Rozwiązanie nadal pozostaje eksperymentalne, API jest niestabilne i nie powinno trafiać na produkcję. Niemniej sam fakt, że jest to czysty kod Go, a nie asembler czy cgo, stanowi znaczące osiągnięcie.

### 3.5. hash/maphash.Hasher

Nowy interfejs opisujący kontrakt pomiędzy typem wartości a kontenerami opartymi na haszowaniu:

```go
type Hasher[T any] interface {
	Hash(*Hash, T)
	Equal(x, y T) bool
}
```

Dlaczego powstał? Wbudowana mapa w Go akceptuje wyłącznie klucze spełniające ograniczenie `comparable`. Nie można użyć typu slice jako klucza ani zdefiniować równości z pominięciem wielkości liter. `Hasher` rozwiązuje oba problemy naraz:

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
	h.SetSeed(seed)   // ten sam seed, w przeciwnym razie całe haszowanie traci sens
	hr.Hash(&h, v)
	return h.Sum64()
}

fmt.Println(hashOf(CaseInsensitive{}, "Go") == hashOf(CaseInsensitive{}, "GO"))
// true
```

Dla zwykłej semantyki operatora `==` dostępny jest `ComparableHasher[T]`:

```go
hashOf(maphash.ComparableHasher[int]{}, 42)
```

Zastrzeżenie: **`Hasher` jest interfejsem, a nie strukturą danych.** W bibliotece standardowej nie ma jeszcze tablicy haszującej ani filtru Blooma, które by z niego korzystały. Jest to fundament pod przyszły pakiet kontenerów. Obecnie można go wykorzystać przy budowie własnej struktury albo użyć istniejącej implementacji, takiej jak `go/types.Hasher` (pozwalającej używać `types.Type` jako klucza mapy z uwzględnieniem `Identical`).

Zarządzanie seed spoczywa po stronie programisty. Gdyby powyższa funkcja `hashOf` tworzyła nowy seed przy każdym wywołaniu, identyczne wartości otrzymywałyby różne skróty i przykład wypisałby `false`, co stanowiło dokładnie ten błąd, który powstał podczas pierwszej próby jego napisania. Jeden seed na kontener. (Seed jest losowany, aby przeciwdziałać atakom typu hash-flooding DoS, dlatego nie jest stałą.)

### 3.6. httptest.NewTestServer + synctest.Sleep: cichy hit tego wydania

Gdyby mieli Państwo wdrożyć tylko jedną nowość z tego wydania, niech będzie to właśnie ta.

Pakiet `testing/synctest` osiągnął dojrzałość w Go 1.25 i dostarczył sztuczny zegar do testowania kodu współbieżnego. Jednak w momencie, gdy test dotykał prawdziwej sieci, iluzja ulegała załamaniu. W Go 1.27 `httptest.NewTestServer` korzysta z **sztucznej sieci w pamięci (in-memory fake network)**, dzięki czemu izolowana bańka pozostaje nienaruszona. Całość dopełnia funkcja `synctest.Sleep` (= `time.Sleep` + `synctest.Wait`).

Oto test mechanizmu retry z wykładniczym backoff:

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
		// backoff powinien wynosić dokładnie 1s + 2s = 3s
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

Warto przeczytać ten wynik dwukrotnie. Test zasymulował trzy sekundy backoff wobec rzeczywistego serwera HTTP i zakończył się w **0.00 sekundy**. Co więcej, asercja sprawdza `elapsed == 3*time.Second`, czyli _dokładnie_ trzy sekundy, a nie „co najmniej trzy sekundy z uwzględnieniem opóźnień planisty”. Sztuczne zegary nie podlegają jitterowi.

`synctest.Sleep` istnieje z konkretnego powodu: jeśli test usypia na taki sam czas jak testowany kod, kolejność ich wybudzenia jest nieprzewidywalna. `synctest.Sleep` usypia, _a następnie_ czeka, aż każda inna goroutine w bańce zostanie trwale zablokowana, dzięki czemu obserwują Państwo system dopiero po jego ustabilizowaniu.

Timeouty, retries, circuit breakers, rate limiters: każdy test klienta HTTP zależny od czasu może stać się szybki i deterministyczny. Jeśli zestaw testów opiera się obecnie na `time.Sleep(100 * time.Millisecond)` i nadziei, jest to właściwy moment na zmianę.

### 3.7. Zmiany w net/http realnie wpływające na produkcję

Dyskretne, ale widoczne na wykresach metryk.

**Automatyczne opróżnianie ciał odpowiedzi HTTP/1 przy Close.** Nieodczytana zawartość jest teraz odczytywana (do zachowawczego limitu) w momencie zamykania ciała odpowiedzi, co umożliwia ponowne użycie połączenia. Można więc wreszcie usunąć ten fragment kodu kopiowany z tej samej odpowiedzi ze Stack Overflow od 2016 roku:

```go
// nie jest już konieczne
defer func() {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}()
```

Dla większości programów jest to zmiana neutralna lub niewielka poprawa. Jeśli jednak spowoduje pogorszenie wydajności, prawdopodobnie znajdują się Państwo w grupie uprzejmie opisanej w informacjach o wydaniu: ustawione `Transport.MaxIdleConns` na 0 lub tworzenie nowego `Client` dla każdego żądania, co całkowicie omija limit bezczynnych połączeń. Opcja `Transport.DisableKeepAlives = true` zamaskuje problem, ale oficjalna rada brzmi: „głębsza analiza byłaby prawdopodobnie wskazana”, co w języku zespołu Go oznacza _poważniejsze problemy architektoniczne_.

**Priorytet klienta HTTP/2 (RFC 9218).** Serwer respektuje teraz sygnały priorytetów przesyłane przez klienta. Jeśli preferują Państwo wcześniejsze planowanie round-robin, należy ustawić `Server.DisableClientPriority = true`.

**`Server.MaxHeaderValueCount`.** Ogranicza liczbę wartości nagłówków akceptowanych przez serwer, z wartością domyślną `DefaultMaxHeaderValueCount`. Kolejne zabezpieczenie przed atakiem polegającym na wysłaniu dziesięciu tysięcy nagłówków.

**ALPN na połączeniach dostarczonych przez użytkownika.** Jeśli własny `net.Conn` implementuje metodę `ConnectionState() tls.ConnectionState`, `Transport` oraz `Server` przeprowadzą na nim negocjację TLS ALPN, dzięki czemu niestandardowe dialery działające przez proxy mogą nadal negocjować HTTP/2.

### 3.8. Drobiazgi poprawiające komfort pracy

**`strings.CutLast` / `bytes.CutLast`.** Funkcja `Cut` dzieli ciąg na _pierwszym_ separatorze. Brakowało wariantu dla ostatniego wystąpienia, dlatego wszyscy pisali ręcznie `LastIndex` wraz z wycinaniem podciągu, a około 30% popełniało przy pierwszej próbie błąd o jeden znak (off-by-one).

```go
name, ext, ok := strings.CutLast("archive.tar.gz", ".")
// archive.tar gz true
```

Doskonałe rozwiązanie dla rozszerzeń plików oraz parsowania `host:port`, gdzie należy odnaleźć _ostatni_ dwukropek, ponieważ adresy IPv6 zawierają ich wiele.

**`math/big.Int.Divide`.** Dzielenie z jawnym trybem zaokrąglania, zastępujące dylemat wyboru pomiędzy `Quo` i `Div`:

```go
x, y := big.NewInt(-7), big.NewInt(2)

new(big.Int).Divide(x, y, new(big.Int), big.Trunc)  // q=-3 r=-1
new(big.Int).Divide(x, y, new(big.Int), big.Floor)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Round)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Ceil)   // q=-3 r=-1
```

Szczególnie użyteczne w dziedzinach, w których reguła zaokrąglania jest zapisana wprost w przepisach lub regulacjach.

**`url.URL.Clone` oraz `url.Values.Clone`.** Kopie głębokie. Poprzednie płytkie kopiowanie `*u` współdzieliło wskaźnik `Userinfo`, co prowadziło do błędów wymagających całego dnia szukania i pięciu sekund poprawy.

```go
orig, _ := url.Parse("https://gosuda.org/blog?tag=go&tag=1.27")
clone := orig.Clone()
clone.Host = "example.com"
fmt.Println(orig.Host, clone.Host)  // gosuda.org example.com
```

**`net.UnixConn`:** metody odczytu zwracają teraz bezpośrednio `io.EOF` zamiast opakowywać go w `net.OpError`. Porównanie `err == io.EOF` działa tak, jak powinno od samego początku.

**`database/sql.ConvertAssign` oraz `driver.RowsColumnScanner`.** Funkcje dla autorów sterowników baz danych. Pierwsza udostępnia konwersje typów wykonywane przez `Rows.Scan`; druga pozwala sterownikom zapisywać dane bezpośrednio do docelowych zmiennych użytkownika z pominięciem alokacji pośredniej.

**`unicode` 15 → 17.** Przeskok o dwie wersje naraz. Klasyfikacja i normalizacja znaków mogą ulec subtelnym zmianom. Jeśli istnieją testy zależne od tego zachowania, ujawnią to natychmiast.

**`compress/flate` stał się szybszy**, lecz **jego wyjściowe bajty mogą różnić się od generowanych w Go 1.26.** Przekłada się to na `archive/zip`, `compress/gzip`, `compress/zlib` oraz `image/png`. Jeśli posiadają Państwo testy typu golden-file wyliczające skróty skompresowanych danych, przestaną one przechodzić i nie będzie to regresja. Warto to sprawdzić _przed_ aktualizacją, a nie w trakcie analizy incydentu.

## 4. Narzędzia (Toolchain)

### 4.1. go fix zyskał kolejne modernizatory

Narzędzie `go fix` systematycznie przekształca się w system modernizacji kodu. Go 1.27 dodaje `atomictypes`, `embedlit`, `slicesbackward` oraz `unsafefuncs`. Flaga `-diff` pozwala wyświetlić podgląd zmian:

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

W jednym niewielkim pliku zadziałały cztery modernizatory:

- `embedlit`: przepisuje osadzone literały na nową składnię z §1.2
- `atomictypes`: `atomic.AddInt64(&x, 1)` zmienia się na `atomic.Int64.Add(1)`, co uniemożliwia nieatomowy dostęp i eliminuje ukryte błędy wyrównania pamięci na architekturach 32-bitowych
- `slicesbackward`: pętle iterujące wstecz zostają zamienione na `slices.Backward`
- `waitgroupgo`: schemat `Add`/`go`/`Done` zostaje przekształcony w `wg.Go` (przemianowany z `waitgroup` z wersji 1.26 dla uniknięcia niejednoznaczności)

Polecenie `go tool fix help` wypisuje wszystkie 26 dostępnych modernizatorów; `go tool fix help <name>` opisuje wskazany. Ponadto usunięto `fmtappendf` „ze względów stylistycznych”, co stanowi niezwykle dyplomatyczne podsumowanie przebiegu tamtej dyskusji.

Uruchomienie `go fix ./...` na starszej bazie kodu bywa naprawdę satysfakcjonującym zajęciem. Oczywiście należy uprzednio przejrzeć wygenerowany diff.

### 4.2. go test uruchamia domyślnie stdversion

To zmiana, która z największym prawdopodobieństwem przerwie codzienną pracę.

`go test` uruchamia teraz domyślnie sprawdzenie vet `stdversion`, oznaczając symbole biblioteki standardowej nowsze, niż dopuszcza dyrektywa `go` w pliku `go.mod`:

```go
// go.mod deklaruje: go 1.24
package sv

import "strings"

func Ext(name string) string {
	_, ext, _ := strings.CutLast(name, ".")  // CutLast jest symbolem z wersji 1.27
	return ext
}
```

```
$ go1.27rc3 test ./...
# sv
./x.go:6:23: strings.CutLast requires go1.27 or later (module is go1.24)
FAIL	sv [build failed]
```

Eliminuje to klasyczny scenariusz awarii, w którym wszystko działa lokalnie (najnowszy toolchain), a ulega błędowi w CI lub w starszym środowisku użytkownika. Dla twórców bibliotek utrzymujących konserwatywną dyrektywę `go` jest to nieocenione wsparcie.

### 4.3. go test -json zyskało pole OutputType

Wiersze `"Action":"output"` mogą teraz zawierać opcjonalne pole `"OutputType"`: `"error"`, `"error-continue"` lub `"frame"`.

```
'frame'  '=== RUN   TestFail\n'
None     '    x_test.go:6: hello\n'
'error'  '    x_test.go:7: boom\n'
'frame'  '--- FAIL: TestFail (0.00s)\n'
'frame'  'FAIL\n'
```

Wyjście z `t.Log` (brak pola), wyjście z `t.Error` (`error`) oraz linie generowane przez framework (`frame`) są teraz wyraźnie rozróżnialne. Każdy, kto kiedykolwiek pisał wyrażenia regularne, aby oddzielić istotne linie wyniku testu od komunikatów pomocniczych, może je teraz usunąć.

### 4.4. Usprawnienia w go doc

**Składnia `package@version`.** Umożliwia przeglądanie dokumentacji konkretnej wersji pakietu bez dodawania go do modułu:

```bash
$ go1.27rc3 doc golang.org/x/sync/errgroup@v0.10.0
package errgroup // import "golang.org/x/sync/errgroup"
...
```

Bardzo przydatne do weryfikacji zmian przed aktualizacją zależności.

**Flaga `-ex` oraz wypisywanie kodu źródłowego przykładów:**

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

Kod źródłowy przykładu _oraz_ oczekiwane wyjście wprost w terminalu, bez konieczności otwierania kolejnej karty przeglądarki.

### 4.5. go mod tidy porządkuje bloki require

Dla modułów z dyrektywą `go 1.27` lub nowszą narzędzie `go mod tidy` łączy rozproszone bloki `require` w maksymalnie dwa (zależności bezpośrednie i pośrednie), zachowując powiązane komentarze.

```go
// Przed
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
// Po: go mod tidy
module tidydemo

go 1.27

require (
	// networking
	golang.org/x/net v0.33.0
	golang.org/x/sync v0.10.0
)
```

Proszę zwrócić uwagę, że komentarz `// networking` został zachowany. Mechanizm ten porządkuje przede wszystkim pozostałości po **rozwiązywaniu konfliktów scalania w Git**, gdzie zazwyczaj powstają zbędne bloki `require`. W zespołach, w których więcej niż trzy osoby dodają zależności, konflikty w pliku `go.mod` staną się wyraźnie rzadsze.

### 4.6. Różne drobne zmiany

- **Usunięto obsługę `bzr`.** Jeśli ta zmiana kogokolwiek dotyczy, jego historia byłaby z pewnością niezwykle interesująca.
- **`go tool trace -http` nasłuchuje na localhost**, gdy podano sam numer portu. `-http=:6060` nie nasłuchuje już na wszystkich interfejsach sieciowych. W razie takiej potrzeby należy jawnie użyć `-http=0.0.0.0:6060`. Zachowanie to odpowiada teraz `go tool pprof` i zapobiega przypadkowemu wystawieniu profilera w sieci publicznej.
- **Response files (`@file`)** są obsługiwane przez `compile`, `link`, `asm`, `cgo`, `cover` oraz `pack` w formacie zgodnym z GCC. Udogodnienie dla systemów budowania przekraczających limity długości wiersza poleceń, takich jak Bazel.

## 5. Kompilator, linker, porty

**Kompilator.** Względne nazwy plików w dyrektywach `//line` są teraz rozwiązywane względem katalogu zawierającego dany plik, zgodnie z zachowaniem `go/scanner`. Ma to znaczenie dla twórców generatorów kodu.

Nazwy symboli dla literałów funkcyjnych (closures) stały się prostsze: nazwa pozostaje taka sama niezależnie od inlining, a wiele instancji tego samego literału może współdzielić kod w pliku binarnym. Nie zmienia to funkcjonalności, _z wyjątkiem_ kodu porównującego tożsamość funkcji za pomocą `reflect.Value.Pointer`, który będzie częściej zwracał równość niż dotychczas. Takie porównanie nigdy nie było poprawne, lecz od teraz ujawni swoją wadliwość znacznie wyraźniej.

**Linker.** Nowe opcje `-macos` oraz `-macsdk` ustawiają wersję systemu operacyjnego i SDK w nagłówku `LC_BUILD_VERSION` dla systemu macOS.

**Porty.**

- **Darwin wymaga teraz systemu macOS 13 Ventura lub nowszego**, zgodnie z zapowiedzią w wersji 1.26. Należy zweryfikować konfigurację środowisk CI.
- **PowerPC (`GOOS=linux GOARCH=ppc64`) przeszedł na ABI ELFv2.** Wymaga jądra Linux 3.13+ (w RHEL7 przeniesiono poprawki do 3.10). Obsługiwane są teraz cgo, PIE oraz linkowanie zewnętrzne. Jeśli korzystają Państwo z cgo, lecz potrzebują statycznego pliku binarnego pure-Go, należy ustawić `CGO_ENABLED=0`.

## 6. Lista kontrolna aktualizacji

Go 1.27 traktuje zgodność wsteczną bardzo poważnie, jednak przed podniesieniem wersji warto sprawdzić następujące kwestie:

- [ ] **Testy golden-file dla skompresowanych danych.** `compress/flate` zmienił enkoder; bajty wyjściowe gzip/zip/png mogą się różnić.
- [ ] **Testy porównujące treści komunikatów błędów JSON.** Zachowanie jest identyczne, lecz **sama treść błędów uległa zmianie**.
- [ ] **Usunięte dyrektywy GODEBUG w `go.mod`.** `asynctimerchan`, `gotypesalias`, `tlsrsakex`, `tls3des`, `tls10server`, `tlsunsafeekm`, `x509keypairleaf`: przerywają kompilację wyłącznie w przypadku ustawienia ich na _stare_ wartości.
- [ ] **Naruszenia `stdversion`.** `go test` wykrywa je już domyślnie. Warto uruchomić go odpowiednio wcześnie w bibliotekach z konserwatywną dyrektywą `go`.
- [ ] **Środowiska CI z macOS 12 lub starszym.** Wsparcie zostało zakończone.
- [ ] **Testy weryfikujące nazwy symboli literałów funkcyjnych** oraz **porównania funkcji przez `reflect.Value.Pointer`.**
- [ ] **`Transport.MaxIdleConns = 0`** lub nowy `Client` dla każdego żądania. W połączeniu z automatycznym opróżnianiem ciał odpowiedzi może to obniżyć wydajność.

## Podsumowanie

Go 1.27 to wydanie, w którym sfinalizowano wiele długo odkładanych prac konserwacyjnych.

Generic methods stanowiły brakujący element prac nad generics zapoczątkowanych w wersji 1.18. Struct literal field selectors zamknęły jedenastoletnie zgłoszenie. `encoding/json/v2` to efekt ponad dwóch lat dyskusji nad propozycją. Z kolei `uuid` wypełnił lukę, którą niemal każdy projekt w Go uzupełniał przez dekadę tą samą zależnością zewnętrzną.

Sugerowana kolejność wdrażania nowości pod kątem największej praktycznej wartości:

1. **`httptest.NewTestServer` + `synctest.Sleep`**: zależne od czasu testy HTTP stają się szybkie i deterministyczne. Najlepszy stosunek nakładu pracy do korzyści w całym wydaniu.
2. **Goroutine leak profile**: wystarczy wystawić jeden punkt końcowy na środowisku staging i przygotować się na konstruktywną refleksję.
3. **Etykiety goroutine w traceback**: trzy linie `pprof.Do` w punkcie wejścia żądania zamienią kolejny nocny zrzut stosu w czytelny materiał diagnostyczny.
4. **`go fix ./...`**: warto pozwolić narzędziu przeprowadzić modernizację.
5. **`encoding/json/v2`**: bez pośpiechu. Można wdrażać po jednej opcji naraz.

Zachęcam do pobrania `go1.27rc3` i uruchomienia na nim zestawu testów już teraz. Znacznie przyjemniej odkryć wszystkie punkty z powyższej listy kontrolnej we wtorkowe popołudnie niż podczas rozwiązywania incydentu produkcyjnego.

**Źródła**

- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [The Go Programming Language Specification](https://go.dev/ref/spec)
- [proposal: encoding/json/v2 (#71497)](https://go.dev/issue/71497)
- [proposal: portable SIMD (#78902)](https://go.dev/issue/78902)
- [proposal: hash/maphash.Hasher (#70471)](https://go.dev/issue/70471)
