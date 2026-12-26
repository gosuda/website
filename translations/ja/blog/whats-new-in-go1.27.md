---
id: 1a31e06c0d969b4b6cbbc590259cf089
author: iwanhae
title: Go 1.27、あるいは私はいかにして心配するのを止めて generic methods を愛するようになったか
description: generic methods、encoding/json/v2、標準の uuid パッケージ、および実際に機能する goroutine leak detector。すべて実際に実行された例を用いた Go 1.27 の概観。
language: ja
date: 2026-08-15T02:08:43.129534158Z
path: /blog/posts/go-1-27-or-how-i-learned-to-stop-worrying-and-love-generic-methods-za800e454
category: release
---

![Overview of Go 1.27](/assets/images/whats-new-in-go1.27/overview.webp)

Go 1.27 は 2026 年 8 月にリリースされ、久々に言語仕様そのものが変更された。「`slices` に新しい関数を追加した」といった類の変更ではなく、実質的な変更である。generic methods が導入された。11 年前の issue がクローズされた。`encoding/json` は、航空機が飛行中であるかのごとく稼働したまま、静かに新しいエンジンへと置き換えられた。

以下のすべての例は `go1.27rc3`（darwin/arm64）上で実行されたものである。すべての出力ブロックは、エラーメッセージを含めてコピーアンドペーストされた実際の出力である。もし奇妙に見える箇所があるとすれば、それは compiler が実際にそう出力したためである。

```bash
go install golang.org/dl/go1.27rc3@latest
go1.27rc3 download
```

## 1. 言語仕様の変更（紛れもなく現実である）

### 1.1. Generic Methods

Go 1.18 以降、我々は generics を手にしており、同時に Go 1.18 以降、定番のやり取りも繰り返してきた。それは次のようなものである。

> 「自分の slice 型に `Map` メソッドを書かせてくれ...」
>
> `method must have no type parameters`
>
> 「...分かった。package-level function で書くことにする。」

method は _receiver_ によって宣言された type parameters しか使用できなかった。method 自身が新しい type parameters を導入することはできなかったのである。そのため、すべての generic な変換処理は package scope へと追いやられ、`MapSlice` のような様々な名前を持つ 17 個もの他の独立した helper 群の隣に置かれていた。

Go 1.27 はこの問題を修正する。

```go
type List[E any] []E

// F はメソッド自体によって宣言された型パラメーターである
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

receiver は generic である必要すらない。ありふれた struct であっても generic method を持つことができる。

```go
type Bag struct{ items []any }

func (b *Bag) Add[T any](v T) { b.items = append(b.items, v) }
```

さて、今日の午後から codebase 全体をリファクタリングする前に、**二つの制約**があることを知っておくべきであり、それらは見た目以上に重要である。

1. interface method は type parameters を宣言できない。
2. generic method は interface method を実装できない。

つまずきやすいのは 2 番目の方である。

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

したがって、generic methods と dynamic dispatch は相容れない。これは Go team が出し惜しみをしているためではなく、generic method は無限のインスタンス化を持ち得るのに対し、interface method table は有限であり compile time に既知でなければならないためである。無限のものを有限の table に格納することはできない。これは原理的な制約である。

実務的な解釈としては、generic methods は utility 的な API を備えた concrete types 向けのものである。interface の背後に隠蔽しなければならないあらゆるものは、依然として従来のアプローチを必要とする。

standard library はすでにこの恩恵を受けている。`math/rand/v2` の `Rand` に generic method が追加された。

```go
func (r *Rand) N[Int intType](n Int) Int
```

```go
r := rand.New(rand.NewPCG(1, 2))
fmt.Println(r.N(int32(100)))     // 76
fmt.Println(r.N(time.Second))    // 616.436223ms
```

以前は package-level の `rand.N` のみが generic であり、それは global source を使用することを意味していた。今や、独自の seed を設定した `*Rand` でも同様の利便性を享受できる。小さな変更であるが、非常に喜ばしいものである。

### 1.2. Struct Literal Field Selectors、あるいは Issue #9859 の終結

embedding によって `u.ID` と記述することはできる。しかし、embedding によって `User{ID: 1}` と記述することはできなかった。代わりに `User{Base: Base{ID: 1}}` と書く必要があり、これは本当にその意図があるのかどうかを Go が問いかけてくるかのような仕様であった。

[Issue #9859](https://go.dev/issue/9859) は 2015 年に起票された。それが今、ようやくクローズされたのである。世界のどこかで、それ以来 2 度転職した gopher が GitHub の通知を受け取っていることだろう。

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

// Go 1.27: 昇格されたフィールドを直接使用する
line := Line{name: "diagonal", q: Point3D{y: -4, z: 12.3}}
```

`name` は `Line` の field ではなく、embed された `Object` の field である。以前は `Line{Object: Object{name: "diagonal"}, ...}` と書く必要があった。

ここで、実際にすべてを compile して検証した細則を述べる。

**(a) key は依然として単純な identifier である。** 任意の selector path を記述することはできない。

```go
_ = Line{Object.name: "x"}   // invalid field name Object.name in struct literal
_ = Line{p.x: 1}             // invalid field name p.x in struct literal
```

したがって、この機能は「key が field access と同様に機能する」というものではない。正確には「暗黙的に promote された field name が許可される」というものである。見出しが示唆するよりはわずかに範囲が狭い。

**(b) embed された field と、そこから promote された field を同時に指定することはできない。**

```go
obj := Object{"edge", "black"}
_ = Line{Object: obj, name: "diagonal"}
// cannot specify promoted field name and enclosing embedded field Object
```

至極妥当である。同一のメモリ領域に対して二つの矛盾する指定を行っており、compiler は推測することを拒否したのである。

**(c) pointer embedding は対象外である。**

```go
type PtrEmbed struct {
	*Object
	z int
}

_ = PtrEmbed{name: "x"}
// invalid implicit pointer indirection to reach name
```

pointer を辿るには辿るべき pointer が必要であり、literal 構築時点ではまだそれが存在しない。これもまた妥当である。

朗報として、`go fix` が既存の古い literals を書き換えてくれる。これについては後述する。

### 1.3. Function Type Inference の恣意性の軽減

generic functions に対する type inference は、以前は明確な原則を見出し難いまま、ある箇所では機能し、別の箇所では機能しなかった。変数への代入であれば問題ないが、全く同じ関数を struct field に格納しようとすると compiler error となり、まるで 2022 年であるかのように `double[int]` と書かされていた。

Go 1.27 では、**対象となる型が一意に決定されるあらゆる文脈**において推論が機能するようになる。

```go
func double[T ~int | ~float64](v T) T { return v * 2 }

type S struct{ f func(int) int }
type A [1]func(int) int

func main() {
	s := S{f: double}          // 1.26: double[int] が必要であった
	a := A{double}             // 1.26: double[int] が必要であった

	c := make(chan func(int) int, 1)
	c <- double                // 1.26: double[int] が必要であった

	var fn func(float64) float64 = double  // これは以前から機能していた

	fmt.Println(s.f(21), a[0](5), (<-c)(7), fn(1.5))
	// 42 10 14 3
}
```

単一の `double` が、文脈のみに基づいて 3 箇所では `func(int) int` として、4 箇所目では `func(float64) float64` としてインスタンス化されている。option structs や関数値で満たされた handler tables を書く場合、codebase から大量の `[T]` というノイズが消え去ることになる。

## 2. Runtime: 無償の性能向上と Leak Detector

### 2.1. Size-Specialized Allocation

compiler は現在、小さな objects に対して size-specialized allocation routines の呼び出しを生成する。release notes によれば、80 bytes 未満の allocations が最大 30% 削減され、allocation の多い programs 全体では約 1% の向上が見込まれるとのことである。

計測せずに release notes を信じることはないため、以下のように検証した。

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
# デフォルト (size-specialized malloc 有効)
BenchmarkAlloc-12     3000000     5.358 ns/op
BenchmarkSlice-12     3000000    13.58 ns/op

# GOEXPERIMENT=nosizespecializedmalloc
BenchmarkAlloc-12     3000000     8.722 ns/op
BenchmarkSlice-12     3000000    20.81 ns/op

```

Apple Silicon 上で allocation しか行わない microbenchmark において 30–35% 高速化された。すなわち、これは数値を良く見せるように設計された benchmark による実験室環境下での最良のケースである。実際のプログラムでは、GC や本来の処理が大部分の差を覆い隠すことになる。全体で約 1% という主張こそが率直な数値である。

代償は binary size である。Hello World の場合は次のようになる。

```
2413202 bytes  (default)
2361826 bytes  (nosizespecializedmalloc)
```

プログラムの規模にかかわらず、固定で約 50KB 増加する。`GOEXPERIMENT=nosizespecializedmalloc` で opt out できるが、**この回避策は Go 1.28 で削除される予定**であるため、恒久的な運用方針ではなく bug report 時の暫定対応として扱うべきである。

### 2.2. Goroutine Leak Profile の正式提供

Go 1.26 で実験的機能であったものが、1.27 で一般提供された。`goroutineleakprofile` という GOEXPERIMENT は廃止され、そのまま機能する。

```go
func leak() {
	ch := make(chan int) // 誰も送信することはない。決して誰も。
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

3 つの goroutines が永久に停止しており、それを引き起こした正確なファイル名と行番号が示されている。

この背後にある仕組みは実に巧妙であり、**garbage collector の reachability analysis を再利用している**。もし goroutine G が primitive P で block されており、かつ P がいずれの runnable goroutine（またはそれらの goroutines が起床させ得るあらゆるもの）からも到達不能であるならば、今後 P に触れられる可能性は一切ないため、G は二度と起床しない。これは経験則（heuristic）ではなく、証明である。

この設計は、制約をも同時に生み出す。もし channel や mutex が global 変数や、まだ実行中のいずれかの goroutine の local 変数を介して到達可能であれば、GC は依然としてそれを参照できるため、runtime は結論を下すことができない。上記の単純な例ですら、報告のために `runtime.GC()` を 2 回呼び出す必要がある点に留意されたい。あらゆる leak を捕捉できるわけではない。

しかしながら、最も一般的な leak の大半を占める「context を cancel し忘れたため worker goroutine が永遠に生存し続ける」という典型的なケースは確実に捕捉する。

`net/http/pprof` を import していれば、`/debug/pprof/goroutineleak` でも参照できる。staging 環境に組み込み、週次で確認すれば、静かに戦慄することになるだろう。

この機能は Uber の Vlad Saioc 氏によって貢献されたものであり、氏には望む限りの謝意が示されるべきである。

### 2.3. Traceback による障害リクエストの特定

Go 1.27 以降を宣言する modules において、traceback の header lines に `runtime/pprof` の goroutine labels が含まれるようになった。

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

重要な詳細は、**labels が child goroutines に継承される**という点である。goroutine 3 自身は一度も label を設定していないが、親からそれを受け継いでいる。

そのため、次に本番環境で deadlock が発生し、誰かがプロセスに SIGQUIT を送信した際、すべて同じに見える 4,000 個の goroutines の代わりに、どの request およびどの tenant に属しているかがタグ付けされた 4,000 個の goroutines が得られることになる。request の entry point に 3 行の `pprof.Do` を追加するだけでこの恩恵が得られる。

labels には stderr に出力したくない情報が含まれる可能性があるため、`GODEBUG=tracebacklabels=0` によってこれを無効化できる。そしてこの opt-out は、明示的に恒久的に維持される予定となっている。

### 2.4. asynctimerchan の完全廃止

Go 1.23 は timer channels を unbuffered（synchronous）に変更し、従来の挙動へ戻す手段として `asynctimerchan=1` を提供していた。1.27 において、その設定は**恒久的に削除された**。`time` package の channels は完全に synchronous であり、交渉の余地はない。

興味深いのは、それと同時に導入された方針である。`go.mod` に残された削除済みの GODEBUG が自動的に build を失敗させるわけではなく、**古い値**が設定されている場合にのみ失敗する。

```
# go.mod の内容: godebug asynctimerchan=1
go: error loading go.mod:
go.mod:5: removed GODEBUG "asynctimerchan" set to old value "1" (https://go.dev/doc/godebug#go-127)

# go.mod の内容: godebug asynctimerchan=0
(正常にビルドされる)
```

つまり、エラーが通知されるのは、削除された挙動に実際に依存していたユーザーだけである。最終的に default となる値に設定してそのまま忘れていたユーザーは、今後も意識する必要がない。これは極めて配慮の行き届いた API 整理の手法である。

## 3. Standard Library

### 3.1. encoding/json/v2: 飛行中のエンジン換装

これこそが最大の変更点である。[2 年以上にわたる proposal の議論](https://go.dev/issue/71497)がついに着地した。

現在では**三つの packages** が存在し、この役割分担を理解することが攻略の大部分を占める。

| Package                  | Role                                                                                    |
| ------------------------ | --------------------------------------------------------------------------------------- |
| `encoding/json`          | 既知の v1 API。**挙動は 100% 不変。**現在は v2 の上に実装されている                    |
| `encoding/json/v2`       | semantic processing。Go の値 ↔ JSON                                                    |
| `encoding/json/jsontext` | syntactic processing。token stream としての JSON                                        |

最大の要点として、`encoding/json` は全く異なる実装の上に再構築され、**しかも完全に同一の挙動を示す**。その仕組みは次の通りである。

```go
// Go 1.27 の encoding/json.Unmarshal（抜粋）
func Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, DefaultOptionsV1())
}
```

従来の v1 のあらゆる癖は option として符号化され、`DefaultOptionsV1()` にまとめられており、v1 API は常にその一式を適用する。これにより、以下のコードは 1.26 と 1.27 で全く同じ挙動となる。

```go
var m map[string]int
json.Unmarshal([]byte(`{"a":1,"a":2}`), &m)  // <nil>, map[a:2]
```

そう、v1 は依然として重複 keys を黙って受け入れ、最後の値を採用する。これまでもそうであったし、今もそうである。互換性とは、悪い部分に対する互換性をも意味するのである。

**一方で、v2 には明確な立場がある。**

```go
var m map[string]int
jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &m)
// jsontext: duplicate object member name "a"

var s string
jsonv2.Unmarshal([]byte("\"\xff\""), &s)
// jsontext: invalid UTF-8 after offset 1
```

重複 keys および不正な UTF-8 は拒否される。これらは単に行儀が悪いだけでなく、真に危険なものである。2 つの parsers がどの重複 key を優先するかについて見解を異にしたとき、security bugs が発生する。CouchDB の CVE-2017-12635 はまさにこれであり、2 つの `roles` keys を持つ JSON body に対して、validator が一方を読み取り、storage layer がもう一方を読み取ったことが原因であった。拒否するという判断は正当である。

Options は可変長引数で渡される。

```go
type Config struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitzero"`
	Timeout int      `json:"timeout,omitzero"`
}

out, _ := jsonv2.Marshal(Config{Name: "api"})
// {"name":"api"}

// ソートされた map keys とインデント
out, _ = jsonv2.Marshal(map[string]int{"b": 2, "a": 1},
	jsonv2.Deterministic(true), jsontext.WithIndent("  "))
// {
//   "a": 1,
//   "b": 2
// }

// 未知のフィールドを拒否する（以前は Decoder と DisallowUnknownFields() が必要であった）
var c Config
err := jsonv2.Unmarshal([]byte(`{"name":"api","nope":1}`), &c,
	jsonv2.RejectUnknownMembers(true))
// json: cannot unmarshal JSON string into Go main.Config:
//   unknown object member name "nope"
```

`Deterministic`、`MatchCaseInsensitiveNames`、`StringifyNumbers`、`FormatNilSliceAsNull`、`OmitZeroStructFields` など、これまで third-party library や手書きの `MarshalJSON` で解決していた機能の大部分が、今では単なる flags となっている。

そして、移行方針こそが最も優れた点である。**後に指定された options が優先される**ため、v2 の厳格さを一つの挙動ずつ段階的に採用できる。

```go
// v1 のセマンティクスを維持しつつ、v2 と同様に重複 keys を拒否する
jsonv2.Unmarshal(data, &v,
	json.DefaultOptionsV1(),
	jsontext.AllowDuplicateNames(false))
// duplicate object member name
```

重複 keys の受け入れを停止するためだけに、20 万行の codebase を v2 へ移植する必要はない。単一の option を切り替えるだけで済む。大規模なプロジェクトにとって、これは現実的な移行経路である。

性能面では、marshaling は概ね同等であり、**unmarshaling は著しく高速化されている。** もし問題が生じた場合は `GOEXPERIMENT=nojsonv2` で従来の実装に戻すことができるが、この opt-out もいずれは削除対象となるため、それに依存して落ち着くのではなく issue を起票すべきである。

`jsontext` は低レベルの layer であり、`Encoder`/`Decoder` が JSON を `Token` や `Value` として走査し、state machine が正当性を担保する。Go の値を一切実体化せずに streaming transformer や JSON filter を実装したい場合に適している。

### 3.2. 標準の uuid パッケージ

長年の待望であった。RFC 9562 準拠のパッケージが standard library に含まれ、`go get` は不要となった。

```go
import "uuid"

func main() {
	fmt.Println(uuid.NewV4())
	// b97aa695-da08-472c-af81-ff088129019f

	// v7: 上位 48 bits が timestamp であるため、常に作成順にソートされる
	a, b := uuid.NewV7(), uuid.NewV7()
	fmt.Println(a.Compare(b) < 0) // true

	u, err := uuid.Parse("urn:uuid:0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	fmt.Println(u, err)
	// 0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b <nil>

	fmt.Println(uuid.Nil(), uuid.Max())
	// 00000000-0000-0000-0000-000000000000 ffffffff-ffff-ffff-ffff-ffffffffffff
}
```

API の全体は `New`、`NewV4`、`NewV7`、`Nil`、`Max`、`Parse`、`MustParse` と、単一の型 `type UUID [16]byte` のみである。それだけである。コーヒーが冷める前に package documentation 全体を読み終えることができる。

知っておくべき詳細は以下の通りである。

- **`UUID` は `[16]byte` である**ため、`==` による比較が機能し、そのまま map の key として使用できる。`google/uuid` と同じ設計である。
- **`Nil` と `Max` は変数ではなく関数である。** package-level の `var Nil UUID` は誤って上書きされ得る危険な設計であり、いずれ世界のどこかで誰かがそれに代入してしまうためである。
- random bits は **cryptographically secure** な生成器から得られる。
- `encoding.TextMarshaler`/`TextUnmarshaler`/`TextAppender` を実装しているため、JSON structs にそのまま組み込める。
- **database の primary keys には `NewV7` を選択すべきである。** 時系列順であるため、v4 UUID が悪名高く苦手としていた B-tree index の断片化を防ぐことができる。

これにより依存関係を一つ削除できる。v1/v3/v5 やより高度な parsing options が必要な場合には、引き続き third-party libraries の出番がある。

### 3.3. crypto/mldsa: 巨大さを伴う Post-Quantum Signatures

Go 1.24 では post-quantum key exchange のための `crypto/mlkem` が提供された。Go 1.27 は残りの半分、すなわち FIPS 204 として標準化された ML-DSA signatures をもたらす。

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

これらの数値に注目されたい。**単一の signature が 3,309 bytes である。** Ed25519 は 64 bytes である。これは 50 倍の増加であり、さらに public key も約 2KB ある。certificate chain にこれらをいくつか詰め込めば、TLS handshake は独自の MTU 戦略を必要とし始めるだろう。

これが今日における quantum resistance の実際のコストであり、明日すぐにすべてを切り替える組織が存在しない理由である。しかし、それは今や standard library に収まっており、必要になる_前に_そこにあるべきものである。

`Options.Context` は domain separation である。異なる目的で同一の鍵を用いて署名する際にそれぞれ異なる context を指定すれば、ある context の署名は別の context では検証を通過しない。上記の例はまさにその挙動を示しており、同一の鍵、同一の message であっても context が異なれば拒否される。

`PrivateKey` は `crypto.Signer` を実装しているため、既存の interfaces にそのまま適合する。`crypto/x509` は ML-DSA の鍵と署名を扱い、`crypto/tls` は TLS 1.3 における `MLDSA44`/`MLDSA65`/`MLDSA87` の signature schemes をサポートしている。

また、乱数を省略する `SignDeterministic` も用意されており、tests や reproducible builds に有用である。

### 3.4. simd: Assembly を用いない Vector Instructions

Go 1.26 は architecture-specific な `simd/archsimd` を実験的機能として導入した。Go 1.27 では、**portable かつ vector-width-agnostic** な `simd` が追加された。`GOEXPERIMENT=simd` で有効化できる。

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
	// 末尾の要素を部分的な load/store で処理する（scalar の後処理ループは不要）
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

重要な設計判断は、**vector width を決して hardcode しない**という点である。実行時に `va.Len()` へ問い合わせる。`VectorBitSize()` は実際の幅を返し、`Emulated()` は実ハードウェアで実行されているのか、あるいはソフトウェアによるエミュレーションであるのかを伝える。筆者の環境では 128-bit NEON と報告され、AVX-512 マシンではさらに大きな値が報告される。対応機能のない環境では emulation と報告され、それでもコードは問題なく動作する。

`LoadFloat32sPart`/`StorePart` は特筆に値する。手書きの SIMD において最も煩雑な部分は常に配列末尾の端数処理であるが、これは個別の scalar ループを記述することなくそれを処理する。

依然として実験的機能であり、API も不安定であるため、本番環境に投入すべきではない。しかし、これが assembly や cgo ではなく Go のコードとして記述できるという事実は、極めて大きな意義を持つ。

### 3.5. hash/maphash.Hasher

値型と hash ベースの containers との間の規約を記述する新しい interface が追加された。

```go
type Hasher[T any] interface {
	Hash(*Hash, T)
	Equal(x, y T) bool
}
```

なぜ必要なのか。Go の組み込み map は `comparable` な keys しか受け入れない。slice を key にすることはできず、「大文字と小文字を区別せずに等価である」といった定義もできない。`Hasher` はこの二つを同時に解決する。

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
	h.SetSeed(seed)   // 同一の seed を用いる必要がある。さもなくば無意味である
	hr.Hash(&h, v)
	return h.Sum64()
}

fmt.Println(hashOf(CaseInsensitive{}, "Go") == hashOf(CaseInsensitive{}, "GO"))
// true
```

通常の `==` セマンティクス向けには `ComparableHasher[T]` が用意されている。

```go
hashOf(maphash.ComparableHasher[int]{}, 42)
```

留意点として、**`Hasher` はデータ構造ではなく interface である。** 現時点ではこれを消費する標準の hash table や Bloom filter は存在しない。これは将来の container package のための基盤である。現時点では、独自のデータ構造を構築する際や、`go/types.Hasher` のような既存の実装（`Identical` を尊重しつつ `types.Type` を map key として使用可能にするもの）を利用する際に使用することになる。

seed の管理は利用者側の責任である。上記の `hashOf` が呼び出しごとに新しい seed を生成していれば、等価な値であっても異なる hash 値となり、例の出力は `false` となってしまう。これは筆者が最初の試行で実際に犯した bug である。container ごとに 1 つの seed を保持すること。（seed は hash-flooding DoS attacks を防ぐためにランダム化されており、単なる定数ではない。）

### 3.6. httptest.NewTestServer + synctest.Sleep: 隠れた名機能

もしこのリリースからたった一つだけを採用するとすれば、これを選ぶべきである。

`testing/synctest` は Go 1.25 で正式化され、並行処理コードをテストするための fake clock をもたらした。しかし、テストが実際のネットワークに触れた瞬間、その仮想環境は崩壊していた。Go 1.27 の `httptest.NewTestServer` は **in-memory の fake network** を使用するため、bubble が維持される。そして `synctest.Sleep`（= `time.Sleep` + `synctest.Wait`）がそれを補完する。

以下に exponential backoff を伴う retry のテストを示す。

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
		// backoff は正確に 1s + 2s = 3s であるべきである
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

この結果を二度読み返してほしい。実際の HTTP server に対して 3 秒間の backoff をシミュレートし、**0.00 秒**で完了している。さらに、assertion は `elapsed == 3*time.Second`、すなわち「scheduler の jitter を考慮して少なくとも 3 秒」ではなく、_正確に_ 3 秒である。fake clock に jitter は存在しない。

`synctest.Sleep` には明確な存在理由がある。もしテスト側がテスト対象コードと同じ時間だけ sleep した場合、どちらが先に起床するかは予測不能である。`synctest.Sleep` は sleep _した後に_、bubble 内の他のすべての goroutines が durably blocked 状態になるまで待機するため、システムが静止した状態を観測できる。

timeouts、retries、circuit breakers、rate limiters など、保有するすべての時間に依存する HTTP client tests を高速かつ決定論的にできる。もし現在の test suite が `time.Sleep(100 * time.Millisecond)` と祈りによって辛うじて成り立っているのであれば、今がその脱却の好機である。

### 3.7. 本番環境に影響を与える net/http の変更

目立たないものの、metrics に確実に現れる変更群である。

**HTTP/1 response bodies が Close 時に自動的に drain されるようになった。** body を close する際に、未読のコンテンツが（保守的な上限まで）自動的に drain されるため、connection を再利用できる。これにより、2016 年頃から誰もが同じ Stack Overflow の回答からコピーアンドペーストしてきた以下の呪文をついに削除できる。

```go
// もはや不要である
defer func() {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}()
```

大部分のプログラムにとっては影響がないか、わずかな改善となる。もしこれによって状況が_悪化_した場合、release notes が丁寧に記述している状況に該当している可能性が高い。すなわち、`Transport.MaxIdleConns` が 0 に設定されているか、あるいは request ごとに新しい `Client` を生成して idle connection の制限を完全に回避している場合である。`Transport.DisableKeepAlives = true` で一時的に覆い隠すことはできるが、release notes の本来の助言は「より詳細な調査が有益である可能性が高い」であり、これは Go team 流の「より大きな問題を抱えている」という表現である。

**HTTP/2 client priority（RFC 9218）。** server が現在 client の priority signals を尊重する。従来の round-robin scheduling を好む場合は、`Server.DisableClientPriority = true` を設定する。

**`Server.MaxHeaderValueCount`。** server が受け入れる header values の上限を制限し、default は `DefaultMaxHeaderValueCount` である。「1 万個の headers を送信して何が起こるか試す」という攻撃に対する扉がまた一つ閉じられた。

**ユーザー提供の conns における ALPN。** `net.Conn` が `ConnectionState() tls.ConnectionState` を実装している場合、`Transport` および `Server` はその上で TLS ALPN negotiation を行う。これにより、proxy を経由する custom dialers でも HTTP/2 をネゴシエートできるようになる。

### 3.8. 実用的な小さな改善群

**`strings.CutLast` / `bytes.CutLast`。** `Cut` は_最初_の区切り文字で分割する。これまで「最後」の変種が存在しなかったため、誰もが `LastIndex` と slicing を自作し、およそ 30% の人が初回で off-by-one の誤りを犯していた。

```go
name, ext, ok := strings.CutLast("archive.tar.gz", ".")
// archive.tar gz true
```

ファイル拡張子の抽出や、IPv6 アドレスにコロンが多数含まれるため_最後_のコロンを探す必要がある `host:port` の parsing に最適である。

**`math/big.Int.Divide`。** 丸めモード（rounding mode）を明示的に指定する除算であり、「欲しいのは `Quo` か `Div` か」という二者択一を置き換える。

```go
x, y := big.NewInt(-7), big.NewInt(2)

new(big.Int).Divide(x, y, new(big.Int), big.Trunc)  // q=-3 r=-1
new(big.Int).Divide(x, y, new(big.Int), big.Floor)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Round)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Ceil)   // q=-3 r=-1
```

丸め規則が法規や規約で明文化されている領域で作業している場合、これはまさに望んでいたものである。

**`url.URL.Clone` と `url.Values.Clone`。** deep copies を行う。従来の `*u` による shallow copy は `Userinfo` pointer を共有してしまい、発見に 1 日かかり修正に 5 秒かかるという典型的な bug を引き起こしていた。

```go
orig, _ := url.Parse("https://gosuda.org/blog?tag=go&tag=1.27")
clone := orig.Clone()
clone.Host = "example.com"
fmt.Println(orig.Host, clone.Host)  // gosuda.org example.com
```

**`net.UnixConn`** の read methods は現在、`io.EOF` を `net.OpError` で wrap する代わりに直接返すようになった。本来の姿通り、`err == io.EOF` が機能する。

**`database/sql.ConvertAssign` と `driver.RowsColumnScanner`。** driver 開発者向けの機能である。前者は `Rows.Scan` が実行する型変換を公開し、後者は中間の allocation を省略してユーザーが指定した代入先へ driver が直接 scan できるようにする。

**`unicode` 15 → 17。** 一度に 2 バージョン引き上げられた。文字列の分類および正規化の挙動が微妙に変化する可能性がある。それに依存する tests がある場合は、すぐに判明するだろう。

**`compress/flate` が高速化された** が、**その出力 bytes は Go 1.26 と異なる可能性がある。** これは `archive/zip`、`compress/gzip`、`compress/zlib`、および `image/png` にも波及する。圧縮された出力の hash を取る golden-file tests がある場合、それらは失敗するだろうが、それは regression ではない。障害対応の最中ではなく、upgrade _する前_に確認しておくこと。

## 4. Toolchain

### 4.1. go fix における Modernizers の拡充

`go fix` は着実にコード近代化ツールへと進化している。Go 1.27 では `atomictypes`、`embedlit`、`slicesbackward`、および `unsafefuncs` が追加された。`-diff` で変更内容をプレビューできる。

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

この 1 つの小さなファイルに対して 4 つの modernizers が適用された。

- `embedlit`: §1.2 の新構文を用いて embedded literals を書き換える
- `atomictypes`: `atomic.AddInt64(&x, 1)` を `atomic.Int64.Add(1)` に変換し、non-atomic なアクセスを不可能にすると同時に、気付いていなかった 32-bit alignment bugs を静かに修正する
- `slicesbackward`: 逆順ループを `slices.Backward` に変換する
- `waitgroupgo`: `Add`/`go`/`Done` の定型句を `wg.Go` に変換する（曖昧さを避けるため、1.26 の `waitgroup` から改名された）

`go tool fix help` は全 26 個を一覧表示し、`go tool fix help <name>` は個別の説明を表示する。また、`fmtappendf` は「文体上の懸念により」削除されたが、これは当該 issue thread で起きた出来事に対する極めて外交的な表現である。

古い codebase に対して `go fix ./...` を実行するのは実に満足感のある午後になる。もっとも、事前に diff を確認することは当然である。

### 4.2. go test がデフォルトで stdversion を実行

これは日常の開発作業を最も中断させやすい変更である。

`go test` は現在、`stdversion` の vet check をデフォルトで実行し、`go.mod` の `go` directive が許可するバージョンよりも新しい standard library symbols を指摘する。

```go
// go.mod の宣言: go 1.24
package sv

import "strings"

func Ext(name string) string {
	_, ext, _ := strings.CutLast(name, ".")  // CutLast は 1.27 のシンボルである
	return ext
}
```

```
$ go1.27rc3 test ./...
# sv
./x.go:6:23: strings.CutLast requires go1.27 or later (module is go1.24)
FAIL	sv [build failed]
```

これにより、「手元の環境（最新の toolchain）ではすべて動作するが、CI やユーザーの古い環境で破綻する」という典型的な障害パターンが排除される。保守的な `go` directive を持つライブラリを公開している場合、これは大きな恩恵である。

### 4.3. go test -json への OutputType の追加

`"Action":"output"` の行に、オプションの `"OutputType"` フィールド（`"error"`、`"error-continue"`、または `"frame"`）が付与されるようになった。

```
'frame'  '=== RUN   TestFail\n'
None     '    x_test.go:6: hello\n'
'error'  '    x_test.go:7: boom\n'
'frame'  '--- FAIL: TestFail (0.00s)\n'
'frame'  'FAIL\n'
```

`t.Log` の出力（フィールドなし）、`t.Error` の出力（`error`）、およびフレームワークが生成する行（`frame`）が区別可能となった。テスト出力のどの行が「本物」かを判定するために正規表現を書いていた人は、それを削除できる。

### 4.4. go doc の改善

**`package@version` 構文。** module に追加することなく、特定バージョンのドキュメントを閲覧できる。

```bash
$ go1.27rc3 doc golang.org/x/sync/errgroup@v0.10.0
package errgroup // import "golang.org/x/sync/errgroup"
...
```

upgrade 前に変更内容を確認するのに便利である。

**`-ex` とサンプルソースの表示:**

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

次の木曜日まで開いたままになるブラウザのタブを開くことなく、ターミナル上でサンプルソース_と_期待出力の両方を確認できる。

### 4.5. go mod tidy による require ブロックの整理

`go 1.27` 以降を対象とする modules では、`go mod tidy` が散在する `require` ブロックを最大 2 つ（direct と indirect）に統合し、付与されたコメントを保持する。

```go
// 変更前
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
// 変更後: go mod tidy
module tidydemo

go 1.27

require (
	// networking
	golang.org/x/net v0.33.0
	golang.org/x/sync v0.10.0
)
```

`// networking` というコメントが保持されていることに注目されたい。これは主に、散乱した `require` ブロックの発生源である **Git の merge conflict 解消後**を整理するものである。3 人以上のチームメンバーが依存関係を追加している場合、`go.mod` の conflict は目に見えて静かになるだろう。

### 4.6. その他の細かな変更

- **`bzr` サポートが削除された。** もしこれに影響を受ける人がいるとすれば、その経緯をぜひ聞いてみたいものである。
- **`go tool trace -http` はポートのみが指定された場合に localhost に bind するようになった。** `-http=:6060` はもはや全インターフェースで listen しない。意図的に全公開する場合は `-http=0.0.0.0:6060` を使用する。これにより `go tool pprof` と挙動が一致し、意図しない profiler の外部公開が防がれる。
- **Response files（`@file`）** が、`compile`、`link`、`asm`、`cgo`、`cover`、および `pack` によって GCC 互換形式でサポートされる。コマンドライン長の上限を突破するビルドシステム（Bazel など）向けである。

## 5. Compiler, Linker, Ports

**Compiler.** `//line` directives 内の相対ファイル名は現在、`go/scanner` と一致する形で、その記述を含むファイルのディレクトリを基準に解決される。code generators を作成している場合に関係する。

function literal（closure）の symbol names も単純化され、inlining の有無にかかわらず同一の名前となるほか、同じ literal の複数のインスタンスが binary 内でコードを共有する場合がある。機能的な変更はないが、_例外として_ `reflect.Value.Pointer` を介して関数の同一性を比較するコードは、以前よりも高い頻度で「等価」と判定するようになる。そのような比較は元々妥当なものではなかったが、もし存在するのであれば、今こそより顕著に誤った結果を返し始める時期である。

**Linker.** 新しい `-macos` および `-macsdk` options により、macOS の `LC_BUILD_VERSION` load command における OS および SDK バージョンを設定できる。

**Ports.**

- 1.26 で予告されていた通り、**Darwin は macOS 13 Ventura 以降を必要とする**。CI runners を確認しておくこと。
- **PowerPC（`GOOS=linux GOARCH=ppc64`）は ELFv2 ABI へ移行した。** Linux kernel 3.13 以上が必要である（RHEL7 は 3.10 へバックポート済み）。cgo、PIE、および external linking がサポートされるようになった。cgo を利用しつつ静的な pure-Go binary が必要な場合は、`CGO_ENABLED=0` を設定する。

## 6. Upgrade Checklist

Go 1.27 は互換性を極めて重視しているが、バージョンを上げる前に以下の点を確認すること。

- [ ] **圧縮出力に対する golden-file tests。** `compress/flate` のエンコーダが変更されたため、gzip/zip/png の bytes が異なる可能性がある。
- [ ] **JSON エラーメッセージ文字列に一致させる tests。** 挙動は同一であるが、**エラーテキストは同一ではない。**
- [ ] **`go.mod` 内の削除された GODEBUGs。** `asynctimerchan`、`gotypesalias`、`tlsrsakex`、`tls3des`、`tls10server`、`tlsunsafeekm`、`x509keypairleaf`: これらは_古い_値が設定されている場合にのみビルドを失敗させる。
- [ ] **`stdversion` 違反。** `go test` が現在これらを検出する。保守的な `go` directive を持つライブラリを保守している場合は早期に実行すること。
- [ ] **macOS 12 以前の CI runners。** サポートは終了した。
- [ ] **function literal の symbol names を検証する tests**、および **`reflect.Value.Pointer` による関数比較。**
- [ ] **`Transport.MaxIdleConns = 0`** または request ごとの `Client` 生成。response body の自動 drain と相まって、性能が低下する可能性がある。

## 結語

Go 1.27 は、先送りにされていた多くの保守項目が一挙に結実したリリースである。

generic methods は 1.18 における generics の取り組みで欠けていた最後のピースであった。struct literal field selectors は 11 年前の issue をクローズさせた。`encoding/json/v2` は 2 年間の proposal の議論の成果である。そして `uuid` は、実質的にすべての Go プロジェクトが 10 年間にわたり同じ third-party dependency で補ってきた空白を埋めた。

実際に価値を引き出すための優先順位を挙げるならば、次の通りである。

1. **`httptest.NewTestServer` + `synctest.Sleep`**: 時間に依存する HTTP tests が高速かつ決定論的になる。このリリース全体で最も費用対効果が高い。
2. **goroutine leak profile**: staging 環境にエンドポイントを一つ公開し、謙虚な気持ちで結果に向き合うべきである。
3. **traceback goroutine labels**: request の entry point にある 3 行の `pprof.Do` が、次の午前 3 時の stack dump を読み解ける情報へと変える。
4. **`go fix ./...`**: 近代化作業をツールに委ねる。
5. **`encoding/json/v2`**: 急ぐ必要はない。一つの option ずつ段階的に採用すればよい。

今すぐ `go1.27rc3` を取得し、手元の test suite を実行されたい。上記のチェックリストにあるすべての項目は、障害対応の最中よりも火曜日の午後に発見する方がはるかに快適である。

**References**

- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [The Go Programming Language Specification](https://go.dev/ref/spec)
- [proposal: encoding/json/v2 (#71497)](https://go.dev/issue/71497)
- [proposal: portable SIMD (#78902)](https://go.dev/issue/78902)
- [proposal: hash/maphash.Hasher (#70471)](https://go.dev/issue/70471)
