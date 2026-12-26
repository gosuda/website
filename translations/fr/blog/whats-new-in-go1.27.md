---
id: 1a31e06c0d969b4b6cbbc590259cf089
author: iwanhae
title: Go 1.27, ou comment j'ai appris à ne plus m'inquiéter et à aimer les generic methods
description: Generic methods, encoding/json/v2, un package uuid standard et un détecteur de goroutine leak réellement fonctionnel. Un panorama de Go 1.27 accompagné d'exemples intégralement exécutés.
language: fr
date: 2026-08-15T02:08:43.129534158Z
path: /blog/posts/go-1-27-or-how-i-learned-to-stop-worrying-and-love-generic-methods-za800e454
category: release
---

![Aperçu de Go 1.27](/assets/images/whats-new-in-go1.27/overview.webp)

Go 1.27 paraît en août 2026 et, pour une fois, le langage lui-même a évolué. Il ne s'agit pas d'un simple ajout de fonction dans `slices`, mais d'une véritable transformation. Les generic methods sont désormais intégrées. Un ticket vieux de onze ans a été clôturé. `encoding/json` a été remplacé discrètement par un nouveau moteur en plein vol.

Chaque exemple ci-dessous a été exécuté sur `go1.27rc3` (darwin/arm64). Chaque bloc de sortie correspond à une sortie réelle, copiée-collée, y compris les messages d'erreur. Si un élément paraît inhabituel, c'est parce qu'il reflète exactement ce que le compiler a produit.

```bash
go install golang.org/dl/go1.27rc3@latest
go1.27rc3 download
```

## 1. Le langage a changé (oui, véritablement)

### 1.1. Generic methods

Depuis Go 1.18, nous disposons des generics, et depuis Go 1.18, la même conversation revient sans cesse. Elle se déroule ainsi :

> « Permettez-moi simplement d'écrire une méthode `Map` sur mon type slice... »
>
> `method must have no type parameters`
>
> « ... très bien. Ce sera donc une fonction au niveau du package. »

Les méthodes ne pouvaient utiliser que les type parameters déclarés par le _receiver_. Une méthode ne pouvait pas en introduire de nouveaux. Par conséquent, toute transformation générique se trouvait exilée dans la portée du package, où elle côtoyait dix-sept autres fonctions utilitaires isolées portant une variante du nom `MapSlice`.

Go 1.27 corrige cette limitation :

```go
type List[E any] []E

// F est un type parameter déclaré par la méthode elle-même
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

Le receiver n'a même pas besoin d'être générique. Une simple struct ordinaire peut posséder une generic method :

```go
type Bag struct{ items []any }

func (b *Bag) Add[T any](v T) { b.items = append(b.items, v) }
```

Toutefois, avant d'entreprendre le refactoring de l'ensemble de votre codebase dès cet après-midi, il convient de noter **deux restrictions**, dont l'importance dépasse les apparences :

1. Les méthodes d'interface ne peuvent pas déclarer de type parameters.
2. Les generic methods ne peuvent pas implémenter de méthodes d'interface.

C'est cette seconde restriction qui risque de vous surprendre :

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

Ainsi, les generic methods et le dynamic dispatch sont incompatibles. Cela ne traduit pas une réticence de l'équipe Go, mais le fait qu'une generic method possède une infinité d'instantiations, alors qu'une table de méthodes d'interface doit être finie et connue à la compilation. Il est impossible d'inscrire un ensemble infini dans une table finie. Les lois de l'informatique s'y opposent.

En pratique, les generic methods sont destinées aux concrete types offrant des API utilitaires. Tout ce qui doit être dissimulé derrière une interface continue de requérir l'ancienne approche.

La bibliothèque standard en a déjà tiré parti. Le type `Rand` de `math/rand/v2` dispose désormais d'une generic method :

```go
func (r *Rand) N[Int intType](n Int) Int
```

```go
r := rand.New(rand.NewPCG(1, 2))
fmt.Println(r.N(int32(100)))     // 76
fmt.Println(r.N(time.Second))    // 616.436223ms
```

Auparavant, seule la fonction `rand.N` au niveau du package était générique, ce qui imposait d'utiliser la source globale. Désormais, votre propre instance `*Rand` initialisée avec une graine bénéficie de la même commodité. C'est un ajout modeste, mais fort appréciable.

### 1.2. Struct Literal Field Selectors, ou : la clôture définitive de l'Issue #9859

L'embedding vous offre `u.ID`. En revanche, l'embedding ne vous offre _pas_ `User{ID: 1}`. Il vous impose `User{Base: Base{ID: 1}}`, ce qui constitue la manière dont Go vérifie que vous mesurez pleinement votre intention.

L'[Issue #9859](https://go.dev/issue/9859) a été ouverte en 2015. Elle est désormais fermée. Quelque part, un développeur Go ayant changé de carrière à deux reprises reçoit probablement une notification GitHub.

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

// Go 1.27 : utilisation directe du promoted field
line := Line{name: "diagonal", q: Point3D{y: -4, z: 12.3}}
```

`name` n'est pas un champ de `Line`. C'est un champ de l'embedded struct `Object`. Auparavant, il fallait écrire `Line{Object: Object{name: "diagonal"}, ...}`.

Examinons à présent les conditions précises, que j'ai vérifiées en tentant réellement de compiler chacun de ces cas.

**(a) La clé demeure un simple identifiant.** Il n'est pas possible d'écrire un chemin de sélecteur arbitraire.

```go
_ = Line{Object.name: "x"}   // nom de champ invalide Object.name dans le struct literal
_ = Line{p.x: 1}             // nom de champ invalide p.x dans le struct literal
```

Ainsi, cette fonctionnalité ne signifie pas que les clés se comportent désormais comme des accès aux champs. Elle autorise spécifiquement les noms de promoted fields implicites. La portée est donc légèrement plus restreinte que ne le laisse entendre le titre.

**(b) Il est impossible de spécifier simultanément un embedded field et un champ promu depuis celui-ci.**

```go
obj := Object{"edge", "black"}
_ = Line{Object: obj, name: "diagonal"}
// impossible de spécifier à la fois le promoted field name et le champ intégré englobant Object
```

C'est parfaitement logique. Vous lui avez transmis deux instructions contradictoires concernant la même zone mémoire et il a refusé de deviner votre intention.

**(c) Le pointer embedding n'est pas pris en charge.**

```go
type PtrEmbed struct {
	*Object
	z int
}

_ = PtrEmbed{name: "x"}
// indirection implicite de pointeur invalide pour atteindre name
```

Pour déréférencer un pointeur, encore faut-il disposer d'un pointeur à suivre, et au moment de la construction du literal, celui-ci n'existe pas encore. Cela reste tout aussi cohérent.

Bonne nouvelle : `go fix` réécrira automatiquement vos anciens literals. Nous y reviendrons ultérieurement.

### 1.3. L'inférence de types pour les fonctions devient moins arbitraire

La type inference pour les generic functions fonctionnait auparavant dans certains contextes et pas dans d'autres, sans principe discernable permettant de distinguer les deux cas. Affecter à une variable ? Acceptable. Placer exactement la même fonction dans un champ de struct ? Erreur de compilation, veuillez écrire `double[int]` comme en 2022.

Go 1.27 rend l'inférence opérationnelle dans **tous les contextes où le type cible est connu sans ambiguïté** :

```go
func double[T ~int | ~float64](v T) T { return v * 2 }

type S struct{ f func(int) int }
type A [1]func(int) int

func main() {
	s := S{f: double}          // 1.26 : nécessitait double[int]
	a := A{double}             // 1.26 : nécessitait double[int]

	c := make(chan func(int) int, 1)
	c <- double                // 1.26 : nécessitait double[int]

	var fn func(float64) float64 = double  // cela a toujours fonctionné

	fmt.Println(s.f(21), a[0](5), (<-c)(7), fn(1.5))
	// 42 10 14 3
}
```

Une unique fonction `double`, instanciée en tant que `func(int) int` à trois endroits et en tant que `func(float64) float64` à un quatrième, entièrement à partir du contexte. Si vous écrivez des structures d'options ou des tables de handlers remplies de valeurs de fonction, une quantité notable de bruit syntaxique `[T]` est sur le point de disparaître de votre codebase.

## 2. Runtime : gains de performance gratuits et détecteur de fuites

### 2.1. Allocation spécialisée par taille

Le compiler émet désormais des appels vers des routines d'allocation spécialisées par taille pour les petits objets. Les notes de version annoncent jusqu'à 30 % de réduction sur les allocations de moins de 80 octets, et environ 1 % globalement pour les programmes effectuant de nombreuses allocations.

Ne me fiant pas aux notes de version sans procéder à des mesures, j'ai exécuté ce test :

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
# par défaut (size-specialized malloc activé)
BenchmarkAlloc-12     3000000     5.358 ns/op
BenchmarkSlice-12     3000000    13.58 ns/op

# GOEXPERIMENT=nosizespecializedmalloc
BenchmarkAlloc-12     3000000     8.722 ns/op
BenchmarkSlice-12     3000000    20.81 ns/op

```

On observe un gain de rapidité de 30 à 35 % dans un microbenchmark qui ne fait qu'allouer sur Apple Silicon. Autrement dit, il s'agit du scénario le plus favorable, obtenu en laboratoire au moyen d'un benchmark conçu pour mettre le chiffre en valeur. Dans un programme réel, le garbage collector et le traitement effectif absorberont la majeure partie de ce gain. L'estimation d'environ 1 % est la plus honnête.

Le coût réside dans la taille du binaire. Pour un programme Hello World :

```
2413202 bytes  (default)
2361826 bytes  (nosizespecializedmalloc)
```

Environ 50 Ko, fixes, indépendamment de la taille de votre programme. Il est possible de désactiver cette optimisation avec `GOEXPERIMENT=nosizespecializedmalloc`, mais **cette échappatoire doit être supprimée dans Go 1.28** ; considérez-la donc comme un contournement temporaire pour le signalement d'anomalies plutôt que comme une solution pérenne.

### 2.2. Le goroutine leak profile est désormais opérationnel

Expérimental dans Go 1.26, il est généralement disponible dans la version 1.27. L'option GOEXPERIMENT `goroutineleakprofile` a disparu ; la fonctionnalité opère nativement.

```go
func leak() {
	ch := make(chan int) // personne n'enverra jamais rien. personne.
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

Trois goroutines définitivement bloquées, accompagnées du nom du fichier et du numéro de ligne désignant précisément l'origine du problème.

Le mécanisme sous-jacent est remarquablement ingénieux : il **réutilise l'analyse de reachability du garbage collector**. Si une goroutine G est bloquée sur une primitive P, et que P est inatteignable depuis toute goroutine exécutable (ou depuis tout élément susceptible d'être réveillé par ces goroutines), alors plus rien ne pourra jamais accéder à P, et G ne se réveillera donc jamais. Il ne s'agit pas d'une heuristique, mais d'une démonstration formelle.

Cette même conception entraîne naturellement sa limite : si le channel ou le mutex demeure accessible via une variable globale, ou via une variable locale d'une goroutine encore active, le garbage collector le voit toujours et le runtime ne peut rien conclure. On remarque que même l'exemple minimaliste ci-dessus requiert deux appels à `runtime.GC()` pour produire un rapport. Il ne détectera pas tous les cas.

Il identifiera néanmoins le scénario classique de l'oubli d'annulation du context, où une worker goroutine persiste indéfiniment, ce qui représente la majorité des fuites dans la pratique.

Si vous importez `net/http/pprof`, ce profil est également exposé à l'adresse `/debug/pprof/goroutineleak`. Activez-le en environnement de staging, consultez-le chaque semaine et laissez-vous consterner en silence.

Ces travaux ont été contribués par Vlad Saioc chez Uber, qui mérite amplement la boisson de son choix.

### 2.3. Les tracebacks indiquent désormais quelle requête a échoué

Pour les modules déclarant Go 1.27 ou une version ultérieure, les lignes d'en-tête des tracebacks incluent désormais les labels de goroutine de `runtime/pprof`.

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

Le détail essentiel est le suivant : **les labels sont hérités par les goroutines enfants.** La goroutine 3 n'a jamais défini de label. Elle l'a hérité de son parent.

Par conséquent, lors du prochain deadlock en production où quelqu'un enverra un signal SIGQUIT au processus, au lieu d'obtenir 4 000 goroutines strictement identiques, vous disposerez de 4 000 goroutines étiquetées avec la requête et le tenant auxquels elles appartiennent. Trois lignes de `pprof.Do` au point d'entrée de vos requêtes suffisent à obtenir ce résultat.

Dans la mesure où les labels peuvent contenir des informations que vous préférez ne pas exposer sur stderr, `GODEBUG=tracebacklabels=0` désactive cette fonctionnalité, et cette option est explicitement conçue pour rester disponible indéfiniment.

### 2.4. asynctimerchan disparaît définitivement

Go 1.23 avait rendu les timer channels unbuffered (synchrones) et proposait `asynctimerchan=1` pour restaurer l'ancien comportement. Dans la version 1.27, ce paramètre est **définitivement supprimé**. Les channels du package `time` sont synchrones, sans exception ni négociation possible.

L'aspect le plus intéressant réside dans la politique introduite parallèlement. Un paramètre GODEBUG supprimé laissé dans votre `go.mod` ne provoque pas automatiquement l'échec du build : il n'échoue que s'il est fixé à l'**ancienne** valeur :

```
# go.mod contient : godebug asynctimerchan=1
go: error loading go.mod:
go.mod:5: removed GODEBUG "asynctimerchan" set to old value "1" (https://go.dev/doc/godebug#go-127)

# go.mod contient : godebug asynctimerchan=0
(compilation réussie)
```

Cela signifie que seuls les utilisateurs qui s'appuyaient effectivement sur le comportement supprimé reçoivent une erreur. Tous ceux qui l'avaient fixé à la future valeur par défaut puis oublié peuvent continuer sans s'en préoccuper. Il s'agit là d'une démarche réfléchie en matière d'évolution d'API.

## 3. Bibliothèque standard

### 3.1. encoding/json/v2 : le remplacement du moteur en plein vol

C'est l'évolution majeure. [Plus de deux ans de discussions autour de la proposition](https://go.dev/issue/71497) ont enfin abouti.

Il existe désormais **trois packages**, et comprendre cette répartition représente l'essentiel de l'effort d'assimilation :

| Package                  | Rôle                                                                            |
| ------------------------ | ------------------------------------------------------------------------------ |
| `encoding/json`          | L'API v1 que vous connaissez. **Comportement identique à 100 %.** Désormais implémentée au-dessus de la v2 |
| `encoding/json/v2`       | Traitement sémantique. Valeurs Go ↔ JSON                                          |
| `encoding/json/jsontext` | Traitement syntaxique. JSON sous forme de flux de tokens                                   |

Le point principal est que `encoding/json` a été reconstruit sur une implémentation totalement différente **tout en conservant un comportement strictement identique**. Voici comment :

```go
// encoding/json.Unmarshal de Go 1.27, version abrégée
func Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, DefaultOptionsV1())
}
```

Chaque particularité historique de la v1 a été encodée sous forme d'option, regroupée dans `DefaultOptionsV1()`, et l'API v1 applique systématiquement cet ensemble. Ainsi, le comportement suivant demeure inchangé entre 1.26 et 1.27 :

```go
var m map[string]int
json.Unmarshal([]byte(`{"a":1,"a":2}`), &m)  // <nil>, map[a:2]
```

Oui, la v1 accepte toujours silencieusement les clés dupliquées et conserve la dernière. Elle l'a toujours fait et continue de le faire. La compatibilité implique également de préserver les défauts existants.

**La v2, en revanche, adopte des choix tranchés :**

```go
var m map[string]int
jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &m)
// jsontext: duplicate object member name "a"

var s string
jsonv2.Unmarshal([]byte("\"\xff\""), &s)
// jsontext: invalid UTF-8 after offset 1
```

Les clés dupliquées et l'UTF-8 invalide sont rejetés. Ces deux anomalies sont réellement dangereuses, et non simplement négligées : lorsque deux parseurs divergent quant à la clé dupliquée prioritaire, des vulnérabilités de sécurité apparaissent. La faille CVE-2017-12635 de CouchDB relevait exactement de ce mécanisme : un corps JSON contenant deux clés `roles`, où le validateur lisait l'une et la couche de stockage lisait l'autre. Le rejet constitue la décision appropriée.

Les options sont variadiques :

```go
type Config struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitzero"`
	Timeout int      `json:"timeout,omitzero"`
}

out, _ := jsonv2.Marshal(Config{Name: "api"})
// {"name":"api"}

// clés de map triées et indentation
out, _ = jsonv2.Marshal(map[string]int{"b": 2, "a": 1},
	jsonv2.Deterministic(true), jsontext.WithIndent("  "))
// {
//   "a": 1,
//   "b": 2
// }

// rejet des champs inconnus : nécessitait auparavant un Decoder et DisallowUnknownFields()
var c Config
err := jsonv2.Unmarshal([]byte(`{"name":"api","nope":1}`), &c,
	jsonv2.RejectUnknownMembers(true))
// json: cannot unmarshal JSON string into Go main.Config:
//   unknown object member name "nope"
```

`Deterministic`, `MatchCaseInsensitiveNames`, `StringifyNumbers`, `FormatNilSliceAsNull`, `OmitZeroStructFields` : la plupart des besoins auparavant résolus par une bibliothèque tierce ou une méthode `MarshalJSON` écrite à la main sont désormais de simples drapeaux.

La stratégie de migration constitue sans doute l'atout majeur. **Les dernières options l'emportent**, ce qui vous permet d'adopter la rigueur de la v2 un comportement à la fois :

```go
// conserver la sémantique v1, mais rejeter les clés dupliquées comme la v2
jsonv2.Unmarshal(data, &v,
	json.DefaultOptionsV1(),
	jsontext.AllowDuplicateNames(false))
// duplicate object member name
```

Vous n'avez pas besoin de migrer une codebase de 200 000 lignes vers la v2 pour cesser d'accepter les clés dupliquées. Il suffit d'inverser une option. Pour tout projet de grande envergure, c'est l'approche la plus réaliste.

En termes de performance : le marshaling reste approximativement à parité, tandis que **l'unmarshaling est nettement plus rapide.** En cas de problème, `GOEXPERIMENT=nojsonv2` rétablit l'ancienne implémentation ; cette option étant elle aussi vouée à disparaître à terme, il convient de signaler toute anomalie plutôt que de s'y installer durablement.

`jsontext` représente la couche de bas niveau : `Encoder`/`Decoder` parcourant le JSON sous forme de `Token` et de `Value` avec une machine à états assurant la cohérence syntaxique. Recourez-y lorsque vous écrivez un transformateur en streaming ou un filtre JSON et que vous ne souhaitez pas matérialiser de valeurs Go.

### 3.2. Un package uuid standard

Enfin. La RFC 9562 intègre la bibliothèque standard, sans nécessiter `go get`.

```go
import "uuid"

func main() {
	fmt.Println(uuid.NewV4())
	// b97aa695-da08-472c-af81-ff088129019f

	// v7 : les 48 bits de poids fort forment un timestamp, ces identifiants sont donc toujours triés par ordre de création
	a, b := uuid.NewV7(), uuid.NewV7()
	fmt.Println(a.Compare(b) < 0) // true

	u, err := uuid.Parse("urn:uuid:0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	fmt.Println(u, err)
	// 0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b <nil>

	fmt.Println(uuid.Nil(), uuid.Max())
	// 00000000-0000-0000-0000-000000000000 ffffffff-ffff-ffff-ffff-ffffffffffff
}
```

L'intégralité de l'API se résume à `New`, `NewV4`, `NewV7`, `Nil`, `Max`, `Parse`, `MustParse`, ainsi qu'un unique type : `type UUID [16]byte`. C'est tout. Vous pouvez parcourir l'ensemble de la documentation du package le temps que votre café refroidisse.

Détails notables :

- **`UUID` est de type `[16]byte`**, de sorte que l'opérateur `==` fonctionne et qu'il est directement utilisable comme clé de map. Il s'agit de la même conception que `google/uuid`.
- **`Nil` et `Max` sont des fonctions, non des variables.** En effet, une variable globale `var Nil UUID` constitue un risque majeur d'erreur, quelqu'un finissant invariablement par lui réaffecter une valeur.
- Les bits aléatoires proviennent d'un générateur **cryptographiquement sûr**.
- Le type implémente `encoding.TextMarshaler`/`TextUnmarshaler`/`TextAppender`, ce qui permet son intégration directe dans les structs JSON.
- **`NewV7` est le choix recommandé pour les clés primaires de bases de données.** L'ordonnancement temporel évite la fragmentation de votre index B-tree, défaut bien connu des UUID v4.

Vous pouvez désormais supprimer une dépendance. Si vous avez besoin des versions v1/v3/v5 ou d'options d'analyse plus avancées, les bibliothèques tierces conservent leur utilité.

### 3.3. crypto/mldsa : des signatures post-quantiques volumineuses

Go 1.24 nous avait apporté `crypto/mlkem` pour l'échange de clés post-quantique. Go 1.27 complète ce dispositif avec les signatures ML-DSA, normalisées sous la référence FIPS 204.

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

Observez ces chiffres. **Une seule signature pèse 3 309 octets.** Ed25519 n'en requiert que 64. Cela représente une multiplication par 50, à laquelle s'ajoute une clé publique de près de 2 Ko. Insérez quelques-unes de ces signatures dans une chaîne de certificats et votre handshake TLS devra disposer de sa propre stratégie MTU.

Tel est le coût réel de la résistance quantique aujourd'hui, ce qui explique pourquoi la migration généralisée n'interviendra pas dès demain. Sa présence dans la bibliothèque standard demeure toutefois souhaitable _avant_ que le besoin ne devienne urgent.

`Options.Context` assure la séparation de domaine : en signant avec la même clé pour différents usages à l'aide de contextes distincts, une signature émise dans un contexte ne sera pas valide dans un autre. L'exemple ci-dessus l'illustre précisément : même clé, même message, contexte différent, rejet immédiat.

`PrivateKey` implémente `crypto.Signer`, s'intégrant ainsi naturellement aux interfaces existantes. `crypto/x509` gère les clés et signatures ML-DSA, et `crypto/tls` prend en charge les schémas de signature `MLDSA44`/`MLDSA65`/`MLDSA87` dans TLS 1.3.

On trouve également `SignDeterministic`, qui omet la composante aléatoire, ce qui s'avère pratique pour les tests et les builds reproductibles.

### 3.4. simd : des instructions vectorielles sans assembleur

Go 1.26 avait introduit le package expérimental `simd/archsimd` spécifique à chaque architecture. Go 1.27 ajoute `simd`, **portable et indépendant de la largeur des vecteurs**. Il s'active via `GOEXPERIMENT=simd`.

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
	// traitement de la queue par chargement/stockage partiel, sans boucle scalaire de nettoyage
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

Le choix de conception déterminant est le suivant : **la largeur du vecteur n'est jamais codée en dur.** Vous interrogez `va.Len()` à l'exécution. `VectorBitSize()` indique la largeur effective, et `Emulated()` précise si vous bénéficiez d'une exécution matérielle réelle ou d'une émulation logicielle. Mon Mac a rapporté du NEON 128 bits ; une machine AVX-512 indiquera davantage ; une machine dépourvue d'instructions dédiées basculera en émulation et le code continuera de s'exécuter.

`LoadFloat32sPart`/`StorePart` méritent une mention particulière. L'aspect le plus fastidieux du SIMD écrit manuellement concerne toujours le traitement des éléments résiduels en fin de tableau, que ces primitives prennent en charge sans boucle scalaire séparée.

Encore expérimental et doté d'une API instable, ce package ne doit pas être déployé en production. Cependant, le fait qu'il s'agisse de code Go pur plutôt que d'assembleur ou de cgo constitue une avancée majeure.

### 3.5. hash/maphash.Hasher

Une nouvelle interface décrit le contrat entre un type de valeur et les conteneurs reposant sur le hachage :

```go
type Hasher[T any] interface {
	Hash(*Hash, T)
	Equal(x, y T) bool
}
```

Pourquoi ? La map intégrée à Go n'accepte que les clés `comparable`. Il est impossible d'indexer sur un slice ou de définir une égalité insensible à la casse. `Hasher` résout ces deux limitations simultanément :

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
	h.SetSeed(seed)   // même graine, sans quoi l'ensemble perd tout son sens
	hr.Hash(&h, v)
	return h.Sum64()
}

fmt.Println(hashOf(CaseInsensitive{}, "Go") == hashOf(CaseInsensitive{}, "GO"))
// true
```

Pour la sémantique habituelle de `==`, le package fournit `ComparableHasher[T]` :

```go
hashOf(maphash.ComparableHasher[int]{}, 42)
```

La réserve est la suivante : **`Hasher` est une interface, et non une structure de données.** Il n'existe encore ni hash table ni Bloom filter standard qui la consomme. Il s'agit d'un socle destiné à un futur package de conteneurs. Aujourd'hui, vous l'utiliserez pour concevoir vos propres structures ou pour exploiter une implémentation existante telle que `go/types.Hasher` (qui permet d'utiliser `types.Type` comme clé de map en respectant `Identical`).

La gestion de la graine vous incombe. Si la fonction `hashOf` ci-dessus générait une nouvelle graine à chaque appel, des valeurs identiques produiraient des empreintes différentes et l'exemple afficherait `false`, ce qui correspond exactement au bug que j'ai commis lors de ma première tentative. Il convient d'utiliser une graine unique par conteneur. (Cette graine est aléatoire afin de contrer les attaques par déni de service par hash-flooding, raison pour laquelle il ne s'agit pas d'une simple constante.)

### 3.6. httptest.NewTestServer + synctest.Sleep : la bonne surprise

Si vous ne devez adopter qu'une seule nouveauté de cette version, choisissez celle-ci.

`testing/synctest` s'est stabilisé dans Go 1.25 en nous fournissant une horloge simulée pour tester le code concurrent. Cependant, dès que votre test interagissait avec un véritable réseau, l'illusion s'effondrait. Dans Go 1.27, `httptest.NewTestServer` s'appuie sur un **réseau simulé en mémoire**, préservant ainsi l'intégrité de la bulle de test. Et `synctest.Sleep` (équivalent à `time.Sleep` + `synctest.Wait`) vient parfaire l'ensemble.

Voici un test de nouvelle tentative avec exponential backoff :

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
		// le backoff doit être exactement de 1s + 2s = 3s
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

Relisez ce résultat avec attention. Le test a simulé trois secondes de backoff face à un véritable serveur HTTP et s'est achevé en **0,00 seconde**. Qui plus est, l'assertion vérifie `elapsed == 3*time.Second`, soit _exactement_ trois secondes, et non « au moins trois secondes, à la gigue du scheduler près ». Les horloges simulées ne souffrent pas de gigue.

`synctest.Sleep` répond à un besoin précis : si votre test se met en veille pour la même durée que le code testé, l'ordre de réveil devient imprévisible. `synctest.Sleep` suspend l'exécution _puis_ attend que toutes les autres goroutines de la bulle soient durablement bloquées, ce qui garantit l'observation du système une fois stabilisé.

Timeouts, retries, circuit breakers, rate limiters : chacun de vos tests de client HTTP dépendant du temps peut devenir rapide et déterministe. Si votre suite de tests repose actuellement sur `time.Sleep(100 * time.Millisecond)` et sur la chance, voici votre porte de sortie.

### 3.7. Évolutions de net/http ayant un impact réel en production

Discrètes, elles apparaîtront néanmoins dans vos métriques.

**Les corps de réponse HTTP/1 sont automatiquement purgés lors du Close.** Le contenu non lu est désormais drainé (dans une limite prudente) à la fermeture du corps, permettant la réutilisation de la connexion. Vous pouvez donc enfin supprimer ce code rituel copié-collé depuis la même réponse Stack Overflow depuis 2016 :

```go
// désormais inutile
defer func() {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}()
```

Pour la majorité des programmes, ce changement est neutre ou légèrement bénéfique. S'il _dégrade_ les performances, vous appartenez probablement au cas décrit poliment par les notes de version : `Transport.MaxIdleConns` fixé à 0, ou création d'un nouveau `Client` par requête, contournant intégralement la limite de connexions inactives. `Transport.DisableKeepAlives = true` masquera le symptôme, mais le véritable conseil des notes de version est qu'« un examen plus approfondi serait probablement bénéfique », ce qui, dans le langage de l'équipe Go, signifie que _vous avez des problèmes plus sérieux_.

**Priorité client HTTP/2 (RFC 9218).** Le serveur respecte désormais les signaux de priorité du client. Si vous préfériez l'ancien ordonnancement round-robin, utilisez `Server.DisableClientPriority = true`.

**`Server.MaxHeaderValueCount`.** Plafonne le nombre de valeurs d'en-tête acceptées par le serveur, avec `DefaultMaxHeaderValueCount` comme valeur par défaut. Une barrière supplémentaire contre l'envoi massif de dix mille en-têtes.

**ALPN sur les connexions fournies par l'utilisateur.** Si votre `net.Conn` implémente `ConnectionState() tls.ConnectionState`, `Transport` et `Server` effectueront la négociation TLS ALPN dessus, permettant ainsi aux dialers personnalisés passant par un proxy de négocier HTTP/2.

### 3.8. Les petits ajouts qui apportent de la satisfaction

**`strings.CutLast` / `bytes.CutLast`.** `Cut` découpe au _premier_ séparateur. Aucune variante pour le dernier séparateur n'existait, obligeant chacun à combiner manuellement `LastIndex` et découpage, avec un taux d'erreurs de décalage d'un caractère d'environ 30 % au premier essai.

```go
name, ext, ok := strings.CutLast("archive.tar.gz", ".")
// archive.tar gz true
```

Idéal pour les extensions de fichiers et pour analyser `host:port`, où il faut repérer le _dernier_ deux-points en raison de leur abondance dans les adresses IPv6.

**`math/big.Int.Divide`.** Une division assortie d'un mode d'arrondi explicite, remplaçant le choix incertain entre `Quo` et `Div` :

```go
x, y := big.NewInt(-7), big.NewInt(2)

new(big.Int).Divide(x, y, new(big.Int), big.Trunc)  // q=-3 r=-1
new(big.Int).Divide(x, y, new(big.Int), big.Floor)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Round)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Ceil)   // q=-3 r=-1
```

Si vous travaillez dans un domaine où la règle d'arrondi est inscrite dans une réglementation, cette méthode vous est destinée.

**`url.URL.Clone` et `url.Values.Clone`.** Des copies profondes. L'ancienne copie superficielle `*u` partageait le pointeur `Userinfo`, provoquant exactement le genre d'anomalie qui nécessite une journée d'investigation pour cinq secondes de correction.

```go
orig, _ := url.Parse("https://gosuda.org/blog?tag=go&tag=1.27")
clone := orig.Clone()
clone.Host = "example.com"
fmt.Println(orig.Host, clone.Host)  // gosuda.org example.com
```

**`net.UnixConn`** : les méthodes de lecture retournent désormais directement `io.EOF` au lieu de l'encapsuler dans `net.OpError`. `err == io.EOF` fonctionne enfin, comme cela aurait toujours dû être le cas.

**`database/sql.ConvertAssign` et `driver.RowsColumnScanner`.** Des fonctionnalités destinées aux auteurs de drivers. La première expose les conversions de types effectuées par `Rows.Scan` ; la seconde permet aux drivers d'écrire directement dans les destinations de l'utilisateur, évitant ainsi une allocation intermédiaire.

**`unicode` 15 → 17.** Un saut de deux versions en une seule fois. La classification et la normalisation des chaînes peuvent varier subtilement. Si vos tests en dépendent, vous le constaterez rapidement.

**`compress/flate` devient plus rapide**, et **ses octets de sortie peuvent différer de Go 1.26.** Cette évolution se répercute sur `archive/zip`, `compress/gzip`, `compress/zlib` et `image/png`. Si vous possédez des golden-file tests calculant l'empreinte de sorties compressées, ils échoueront sans qu'il s'agisse d'une régression. Vérifiez ce point _avant_ de procéder à la mise à niveau, et non lors du post-mortem.

## 4. Toolchain

### 4.1. go fix s'enrichit de nouveaux modernizers

`go fix` se transforme discrètement en outil de modernisation du code. Go 1.27 ajoute `atomictypes`, `embedlit`, `slicesbackward` et `unsafefuncs`. Utilisez `-diff` pour prévisualiser les modifications :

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

Quatre modernizers se sont déclenchés sur un unique petit fichier :

- `embedlit` : réécrit les embedded literals en utilisant la nouvelle syntaxe du §1.2
- `atomictypes` : `atomic.AddInt64(&x, 1)` devient `atomic.Int64.Add(1)`, rendant impossible tout accès non atomique et corrigeant discrètement des bugs d'alignement 32 bits dont vous ignoriez l'existence
- `slicesbackward` : convertit les boucles inversées en `slices.Backward`
- `waitgroupgo` : remplace le rituel `Add`/`go`/`Done` par `wg.Go` (renommé depuis `waitgroup` en 1.26 pour éviter toute ambiguïté)

`go tool fix help` énumère les 26 règles ; `go tool fix help <name>` explique chacune d'elles. Par ailleurs, `fmtappendf` a été supprimé « pour des raisons stylistiques », formulation admirablement diplomatique pour résumer ce qui a pu se dérouler dans ce fil de discussion.

Exécuter `go fix ./...` sur une ancienne codebase constitue un après-midi véritablement gratifiant. Prenez évidemment soin de relire le diff au préalable.

### 4.2. go test exécute stdversion par défaut

Voici la modification la plus susceptible d'interrompre votre journée.

`go test` exécute désormais par défaut la vérification vet `stdversion`, signalant les symboles de la bibliothèque standard plus récents que ne l'autorise la directive `go` de votre `go.mod` :

```go
// go.mod indique : go 1.24
package sv

import "strings"

func Ext(name string) string {
	_, ext, _ := strings.CutLast(name, ".")  // CutLast est un symbole de la version 1.27
	return ext
}
```

```
$ go1.27rc3 test ./...
# sv
./x.go:6:23: strings.CutLast requires go1.27 or later (module is go1.24)
FAIL	sv [build failed]
```

Cela élimine le mode d'échec classique où tout fonctionne sur votre poste (équipé de la dernière toolchain) avant d'échouer en CI ou dans l'environnement plus ancien d'un utilisateur. Si vous publiez des bibliothèques assorties d'une directive `go` conservatrice, c'est un présent précieux.

### 4.3. go test -json acquiert OutputType

Les lignes `"Action":"output"` comportent désormais un champ optionnel `"OutputType"` : `"error"`, `"error-continue"` ou `"frame"`.

```
'frame'  '=== RUN   TestFail\n'
None     '    x_test.go:6: hello\n'
'error'  '    x_test.go:7: boom\n'
'frame'  '--- FAIL: TestFail (0.00s)\n'
'frame'  'FAIL\n'
```

La sortie de `t.Log` (absence de champ), celle de `t.Error` (`error`) et les lignes générées par le framework (`frame`) sont désormais discernables. Quiconque avait écrit une expression régulière pour distinguer les lignes « réelles » d'une sortie de test peut enfin la supprimer.

### 4.4. Améliorations de go doc

**Syntaxe `package@version`.** Consultez la documentation d'une version précise sans l'ajouter à votre module :

```bash
$ go1.27rc3 doc golang.org/x/sync/errgroup@v0.10.0
package errgroup // import "golang.org/x/sync/errgroup"
...
```

Pratique pour vérifier les changements avant une mise à niveau.

**Option `-ex` et affichage du code source des exemples :**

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

Le code source de l'exemple _ainsi que_ sa sortie attendue, directement dans le terminal, sans ouvrir un onglet de navigateur qui restera encore ouvert jeudi prochain.

### 4.5. go mod tidy nettoie vos blocs require

Pour les modules en `go 1.27` ou version ultérieure, `go mod tidy` fusionne les blocs `require` épars en deux blocs au maximum (directs et indirects), tout en préservant les commentaires associés.

```go
// Avant
module tidydemo

go 1.27

require golang.org/x/sync v0.10.0

// réseau
require golang.org/x/net v0.33.0

require (
	golang.org/x/sys v0.28.0 // indirect
)

require golang.org/x/text v0.21.0 // indirect
```

```go
// Après : go mod tidy
module tidydemo

go 1.27

require (
	// réseau
	golang.org/x/net v0.33.0
	golang.org/x/sync v0.10.0
)
```

Remarquez que le commentaire `// réseau` a été conservé. Cela nettoie principalement les résidus de **résolution de conflits de fusion Git**, où naissent généralement les blocs `require` isolés. Si plus de trois personnes ajoutent des dépendances au sein de votre équipe, vos conflits `go.mod` deviendront sensiblement moins bruyants.

### 4.6. Divers

- **La prise en charge de `bzr` est supprimée.** Si cela vous concerne, je serais véritablement curieux d'en connaître les raisons.
- **`go tool trace -http` se lie désormais à localhost** lorsque seul un port est fourni. `-http=:6060` n'écoute plus sur toutes les interfaces. Utilisez `-http=0.0.0.0:6060` si tel est bien votre souhait. Ce comportement s'aligne sur `go tool pprof` et prévient l'exposition accidentelle d'un profiler sur le réseau public.
- **Les response files (`@file`)** sont pris en charge par `compile`, `link`, `asm`, `cgo`, `cover` et `pack`, selon un format compatible avec GCC. Utile pour les systèmes de build dépassant les limites de longueur de ligne de commande, tel Bazel.

## 5. Compiler, Linker, Ports

**Compiler.** Les noms de fichiers relatifs dans les directives `//line` sont désormais résolus par rapport au répertoire du fichier contenant la directive, conformément à `go/scanner`. Pertinent si vous développez des générateurs de code.

Les noms de symboles des function literals (closures) sont également simplifiés : ils demeurent identiques indépendamment de l'inlining, et plusieurs instances d'un même literal peuvent partager du code dans le binaire. Aucun changement fonctionnel, _sauf_ un point : le code comparant l'identité des fonctions via `reflect.Value.Pointer` constatera davantage d'égalités qu'auparavant. Cette comparaison n'a jamais été valide, mais si vous l'utilisez, elle vous induira désormais en erreur plus fréquemment.

**Linker.** Les nouvelles options `-macos` et `-macsdk` définissent les versions du système d'exploitation et du SDK dans la load command macOS `LC_BUILD_VERSION`.

**Ports.**

- **Darwin requiert désormais macOS 13 Ventura ou une version ultérieure**, comme annoncé dans la version 1.26. Pensez à vérifier vos runners CI.
- **PowerPC (`GOOS=linux GOARCH=ppc64`) bascule vers l'ABI ELFv2.** Nécessite un noyau Linux 3.13+ (rétroporté vers 3.10 sur RHEL7). Cgo, PIE et l'édition de liens externe sont désormais pris en charge. Si vous utilisez cgo mais avez besoin d'un binaire statique pure-Go, définissez `CGO_ENABLED=0`.

## 6. Liste de contrôle de mise à niveau

Go 1.27 accorde une grande importance à la compatibilité, mais vérifiez les points suivants avant d'incrémenter votre version :

- [ ] **Golden-file tests sur les sorties compressées.** `compress/flate` a changé d'encodeur ; les octets gzip/zip/png peuvent différer.
- [ ] **Tests comparant les messages d'erreur JSON.** Le comportement est identique ; **le texte de l'erreur ne l'est pas.**
- [ ] **GODEBUG supprimés dans `go.mod`.** `asynctimerchan`, `gotypesalias`, `tlsrsakex`, `tls3des`, `tls10server`, `tlsunsafeekm`, `x509keypairleaf` : ces entrées ne font échouer le build que si elles sont fixées à leurs _anciennes_ valeurs.
- [ ] **Violations `stdversion`.** `go test` les détecte désormais. Exécutez-le rapidement si vous maintenez une bibliothèque dotée d'une directive `go` conservatrice.
- [ ] **Runners CI sous macOS 12 ou version antérieure.** La prise en charge a disparu.
- [ ] **Tests effectuant des assertions sur les noms de symboles des function literals**, et **comparaisons de fonctions via `reflect.Value.Pointer`.**
- [ ] **`Transport.MaxIdleConns = 0`** ou création d'un `Client` par requête. Combiné au drainage automatique des corps de réponse, cela peut entraîner un ralentissement.

## Réflexions finales

Go 1.27 est la version dans laquelle une grande quantité de maintenance différée est arrivée à échéance simultanément.

Les generic methods constituaient la pièce manquante des generics introduits en 1.18. Les struct literal field selectors ont clôturé un ticket vieux de onze ans. `encoding/json/v2` est l'aboutissement de deux années de discussions autour de la proposition. Et `uuid` comble une lacune que presque chaque projet Go palliait avec la même dépendance tierce depuis une décennie.

Si vous souhaitez un ordre de priorité pour tirer concrètement parti de cette version :

1. **`httptest.NewTestServer` + `synctest.Sleep`** : les tests HTTP dépendant du temps deviennent rapides et déterministes. Le meilleur rapport effort/bénéfice de l'ensemble de cette version.
2. **Le goroutine leak profile** : exposez un unique endpoint en staging et préparez-vous à faire preuve d'humilité.
3. **Les labels de goroutine dans les tracebacks** : trois lignes de `pprof.Do` au point d'entrée de vos requêtes transformeront votre prochain dump de pile à 3 heures du matin en un document lisible.
4. **`go fix ./...`** : laissez l'outil assurer la modernisation.
5. **`encoding/json/v2`** : aucune urgence. Adoptez-le une option à la fois.

Téléchargez `go1.27rc3` et exécutez dès à présent votre suite de tests. Tout élément figurant sur cette liste de contrôle est nettement plus agréable à découvrir un mardi après-midi qu'au cours d'un incident.

**Références**

- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [The Go Programming Language Specification](https://go.dev/ref/spec)
- [proposal: encoding/json/v2 (#71497)](https://go.dev/issue/71497)
- [proposal: portable SIMD (#78902)](https://go.dev/issue/78902)
- [proposal: hash/maphash.Hasher (#70471)](https://go.dev/issue/70471)
