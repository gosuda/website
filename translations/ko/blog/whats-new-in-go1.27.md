---
id: 1a31e06c0d969b4b6cbbc590259cf089
author: iwanhae
title: Go 1.27, 혹은 내가 걱정을 멈추고 Generic Methods를 사랑하게 된 법
description: Generic methods, encoding/json/v2, 표준 uuid package, 그리고 실제로 동작하는 goroutine leak detector. 모든 예제를 직접 실행해 본 Go 1.27 둘러보기.
language: ko
date: 2026-08-15T02:08:43.129534158Z
path: /blog/posts/go-1-27-or-how-i-learned-to-stop-worrying-and-love-generic-methods-za800e454
category: release
---

![Go 1.27 개요](/assets/images/whats-new-in-go1.27/overview.webp)

Go 1.27이 2026년 8월에 출시되며, 모처럼 언어 자체가 변경되었습니다. 단순히 "`slices`에 새로운 function을 추가했다"는 수준의 변화가 아니라 실제로 변경되었습니다. Generic methods가 도입되었습니다. 11년 된 issue가 종료되었습니다. `encoding/json`은 비행 중인 비행기 안에서 엔진을 교체하듯 조용히 새로운 engine으로 대체되었습니다.

아래의 모든 예제는 `go1.27rc3` (darwin/arm64)에서 실행되었습니다. 모든 출력 블록은 error message를 포함하여 복사하여 붙여 넣은 실제 출력입니다. 무언가 이상하게 보인다면, 그것은 compiler가 실제로 그렇게 출력했기 때문입니다.

```bash
go install golang.org/dl/go1.27rc3@latest
go1.27rc3 download
```

## 1. 언어가 변경되었습니다(네, 정말입니다)

### 1.1. Generic Methods

Go 1.18 이후로 우리는 generics를 사용해 왔으며, Go 1.18 이후로 줄곧 동일한 대화를 반복해 왔습니다. 그 대화는 다음과 같습니다.

> "내 slice type에 `Map` method를 하나 작성해 보겠습니다:"
>
> `method must have no type parameters`
>
> "...알겠습니다. package-level function으로 작성하겠습니다."

Method는 _receiver_ 가 선언한 type parameter만 사용할 수 있었습니다. Method 자체는 새로운 type parameter를 도입할 수 없었습니다. 따라서 모든 generic 변환은 package scope로 추방되었고, 그곳에서 `MapSlice`의 온갖 변형으로 이름 지어진 열일곱 개의 독립 helper들과 나란히 자리하게 되었습니다.

Go 1.27은 이 문제를 해결합니다.

```go
type List[E any] []E

// F는 method 자체가 선언한 type parameter입니다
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

Receiver가 generic일 필요조차 없습니다. 평범한 struct도 generic method를 가질 수 있습니다.

```go
type Bag struct{ items []any }

func (b *Bag) Add[T any](v T) { b.items = append(b.items, v) }
```

이제 오늘 오후에 전체 codebase를 refactoring하기 전에, 겉보기보다 훨씬 중요한 **두 가지 제한 사항**이 있습니다.

1. Interface method는 type parameter를 선언할 수 없습니다.
2. Generic method는 interface method를 구현할 수 없습니다.

두 번째 제한 사항이 특히 주의해야 할 부분입니다.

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

따라서 generic method와 dynamic dispatch는 함께 사용할 수 없습니다. 이는 Go 팀이 인색하기 때문이 아닙니다: generic method는 무한히 많은 instantiation을 가지는 반면, interface method table은 유한하며 compile time에 알려져 있어야 하기 때문입니다. 무한한 것을 유한한 table에 넣을 수는 없습니다. 우주의 법칙이 이를 허락하지 않습니다.

실무적인 해석: generic method는 utility 형태의 API를 가진 concrete type을 위한 것입니다. Interface 뒤에 숨겨야 하는 모든 것은 여전히 기존 방식을 사용해야 합니다.

Standard library는 이미 이를 활용하고 있습니다. `math/rand/v2`의 `Rand`에 generic method가 추가되었습니다.

```go
func (r *Rand) N[Int intType](n Int) Int
```

```go
r := rand.New(rand.NewPCG(1, 2))
fmt.Println(r.N(int32(100)))     // 76
fmt.Println(r.N(time.Second))    // 616.436223ms
```

이전에는 package-level의 `rand.N`만 generic이었으며, 이는 global source를 사용해야 함을 의미했습니다. 이제 직접 seed를 설정한 `*Rand`에서도 동일한 편의성을 누릴 수 있습니다. 사소하지만 반가운 변화입니다.

### 1.2. Struct Literal Field Selectors, 또는: Issue #9859가 마침내 안식에 들다

Embedding은 `u.ID`를 제공합니다. Embedding은 `User{ID: 1}`을 제공하지 _않습니다_. 대신 `User{Base: Base{ID: 1}}`을 요구하는데, 이는 정말로 그것이 의도한 바인지 묻는 Go만의 방식입니다.

[Issue #9859](https://go.dev/issue/9859)는 2015년에 등록되었습니다. 이제 종료되었습니다. 어디선가 그사이에 두 번이나 직업을 바꾼 한 gopher가 GitHub 알림을 받고 있을 것입니다.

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

// Go 1.27: promoted field를 직접 사용
line := Line{name: "diagonal", q: Point3D{y: -4, z: 12.3}}
```

`name`은 `Line`의 field가 아닙니다. Embed된 `Object`의 field입니다. 이전에는 `Line{Object: Object{name: "diagonal"}, ...}`와 같이 작성해야 했습니다.

이제 세부 조건들을 살펴보겠습니다. 실제로 모두 compile해 보며 확인한 내용입니다.

**(a) Key는 여전히 단순한 identifier입니다.** 임의의 selector path를 작성할 수 없습니다.

```go
_ = Line{Object.name: "x"}   // invalid field name Object.name in struct literal
_ = Line{p.x: 1}             // invalid field name p.x in struct literal
```

따라서 이 기능은 "이제 key가 field 접근처럼 동작한다"는 의미가 아닙니다. 정확히는 "암묵적으로 promote된 field 이름이 허용된다"는 것입니다. 헤드라인이 시사하는 바보다 약간 더 좁은 범위입니다.

**(b) Embedded field와 그로부터 promote된 field를 동시에 지정할 수 없습니다.**

```go
obj := Object{"edge", "black"}
_ = Line{Object: obj, name: "diagonal"}
// cannot specify promoted field name and enclosing embedded field Object
```

합리적입니다. 동일한 memory에 대해 서로 충돌하는 두 가지를 지시했고, compiler는 추측하기를 거부했습니다.

**(c) Pointer embedding은 허용되지 않습니다.**

```go
type PtrEmbed struct {
	*Object
	z int
}

_ = PtrEmbed{name: "x"}
// invalid implicit pointer indirection to reach name
```

Pointer를 따라가려면 따라갈 pointer가 필요한데, literal 생성 시점에는 아직 존재하지 않습니다. 이 역시 타당합니다.

좋은 소식: `go fix`가 기존의 literal들을 자동으로 변환해 줍니다. 이에 대해서는 뒤에서 자세히 다루겠습니다.

### 1.3. Function Type Inference의 자의성이 줄어들었습니다

Generic function에 대한 type inference는 뚜렷한 원칙 없이 어떤 곳에서는 동작하고 어떤 곳에서는 동작하지 않았습니다. Variable에 할당하는 것은 괜찮습니다. 똑같은 function을 struct field에 넣으면 어떨까요? Compiler error가 발생하며, 마치 2022년처럼 `double[int]`라고 작성하라고 요구합니다.

Go 1.27은 **target type이 모호하지 않게 알려진 모든 context**에서 inference가 동작하도록 만듭니다.

```go
func double[T ~int | ~float64](v T) T { return v * 2 }

type S struct{ f func(int) int }
type A [1]func(int) int

func main() {
	s := S{f: double}          // 1.26: double[int] 필요
	a := A{double}             // 1.26: double[int] 필요

	c := make(chan func(int) int, 1)
	c <- double                // 1.26: double[int] 필요

	var fn func(float64) float64 = double  // 이것은 항상 동작했음

	fmt.Println(s.f(21), a[0](5), (<-c)(7), fn(1.5))
	// 42 10 14 3
}
```

하나의 `double`이 전적으로 context만으로 세 곳에서는 `func(int) int`로, 네 번째 곳에서는 `func(float64) float64`로 instantiate됩니다. Function 값으로 가득한 option struct나 handler table을 작성한다면, codebase에서 수많은 `[T]` 잡음이 곧 사라질 것입니다.

## 2. Runtime: 공짜 성능 향상과 Leak Detector

### 2.1. Size-Specialized Allocation

Compiler가 이제 작은 object에 대해 크기에 특화된 allocation routine 호출을 생성합니다. Release notes에서는 80 bytes 미만의 allocation에서 최대 30%, allocation이 많은 프로그램에서는 전체적으로 약 1%의 성능 향상을 주장합니다.

측정하지 않고 release notes를 믿지는 않으므로, 직접 확인해 보았습니다.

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
# default (size-specialized malloc on)
BenchmarkAlloc-12     3000000     5.358 ns/op
BenchmarkSlice-12     3000000    13.58 ns/op

# GOEXPERIMENT=nosizespecializedmalloc
BenchmarkAlloc-12     3000000     8.722 ns/op
BenchmarkSlice-12     3000000    20.81 ns/op

```

Apple Silicon에서 오직 allocation만 수행하는 microbenchmark에서 30–35% 더 빨랐습니다. 즉, 이는 수치가 좋게 나오도록 설계된 benchmark로 실험실 조건에서 달성된 최상의 시나리오입니다. 실제 프로그램에서는 GC와 실제 작업이 그 대부분을 상쇄할 것입니다. 약 1%라는 주장이 정직한 수치입니다.

대가는 binary 크기입니다. Hello World의 경우 다음과 같습니다.

```
2413202 bytes  (default)
2361826 bytes  (nosizespecializedmalloc)
```

프로그램과 무관하게 고정적으로 약 50KB입니다. `GOEXPERIMENT=nosizespecializedmalloc`으로 opt-out할 수 있지만, **이 비상구는 Go 1.28에서 제거될 예정이므로** 영구적인 선택이 아니라 bug report를 위한 임시 우회책으로 취급해야 합니다.

### 2.2. Goroutine Leak Profile이 이제 정식 기능이 되었습니다

Go 1.26에서는 experimental이었고, 1.27에서는 정식으로 제공됩니다. `goroutineleakprofile` GOEXPERIMENT는 사라졌으며, 이제 기본으로 동작합니다.

```go
func leak() {
	ch := make(chan int) // 아무도 send하지 않을 것입니다. 결코.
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

세 개의 goroutine이 영구적으로 멈춰 있으며, 문제가 발생한 정확한 file과 line number를 가리키고 있습니다.

이 기능 이면의 기법은 진정 영리합니다: **garbage collector의 reachability analysis를 재사용**합니다. 만약 goroutine G가 primitive P에서 block되어 있고, P가 실행 가능한 어떤 goroutine(또는 그 goroutine들이 깨울 수 있는 어떤 것)으로부터도 도달할 수 없다면, 아무것도 P에 다시 접근할 수 없으므로 G는 결코 깨어나지 않습니다. 이는 heuristic이 아닙니다: 증명입니다.

동일한 설계는 한계 또한 자연스럽게 동반합니다: 만약 channel이나 mutex가 global 변수나 여전히 실행 중인 어떤 goroutine의 local 변수를 통해 도달 가능하다면, GC는 여전히 이를 볼 수 있으므로 runtime은 아무런 결론도 내릴 수 없습니다. 위의 간단한 예제조차 결과를 보고하기 위해 두 번의 `runtime.GC()` 호출이 필요하다는 점에 주목하십시오. 모든 leak을 잡아내지는 못합니다.

그러나 이 기능은 고전적인 "context cancel을 잊어버려 worker goroutine이 영원히 살아남는" 사례를 잡아낼 것이며, 대부분의 leak은 바로 이런 유형입니다.

`net/http/pprof`를 import하면 `/debug/pprof/goroutineleak`에서도 확인할 수 있습니다. Staging 환경에 연결하고, 매주 확인하며, 조용히 경악해 보십시오.

이 작업은 Uber의 Vlad Saioc이 기여했으며, 그가 원하는 어떤 음료라도 대접받을 자격이 있습니다.

### 2.3. Traceback이 이제 어떤 요청이 죽었는지 알려줍니다

Go 1.27 이상을 선언하는 module의 경우, traceback header line에 이제 `runtime/pprof` goroutine label이 포함됩니다.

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

중요한 세부 사항: **label은 child goroutine으로 상속됩니다.** Goroutine 3은 label을 설정한 적이 없습니다. Parent로부터 물려받았습니다.

따라서 다음에 production 환경에서 deadlock이 발생하여 누군가 process에 SIGQUIT을 보낼 때, 똑같이 생긴 4,000개의 goroutine 대신 각 goroutine이 어떤 request와 어떤 tenant에 속하는지 tag가 붙은 4,000개의 goroutine을 보게 됩니다. Request 진입점에 `pprof.Do` 세 줄만 추가하면 이 이점을 얻을 수 있습니다.

Label에는 stderr에 출력하고 싶지 않은 정보가 포함될 수 있으므로, `GODEBUG=tracebacklabels=0`으로 이 기능을 끌 수 있으며, 이 opt-out은 영구적으로 유지될 예정입니다.

### 2.4. asynctimerchan이 영구적으로 사라졌습니다

Go 1.23은 timer channel을 unbuffered (synchronous)로 만들고, 이전 동작으로 돌아가는 방법으로 `asynctimerchan=1`을 제공했습니다. 1.27에서 이 설정은 **영구적으로 제거**되었습니다. `time` package의 channel은 예외나 타협 없이 synchronous입니다.

흥미로운 부분은 이와 함께 도입된 정책입니다. `go.mod`에 남아 있는 제거된 GODEBUG가 자동으로 build를 깨뜨리지는 않으며, **이전** 값으로 설정된 경우에만 실패합니다.

```
# go.mod contains: godebug asynctimerchan=1
go: error loading go.mod:
go.mod:5: removed GODEBUG "asynctimerchan" set to old value "1" (https://go.dev/doc/godebug#go-127)

# go.mod contains: godebug asynctimerchan=0
(builds fine)
```

즉, 경고를 받는 유일한 사람들은 실제로 제거된 동작에 의존하고 있던 사람들입니다. 이를 결국 기본값이 된 값으로 설정하고 잊어버린 모든 사람들은 계속해서 신경 쓰지 않아도 됩니다. 이는 사려 깊은 API 고고학의 일면입니다.

## 3. Standard Library

### 3.1. encoding/json/v2: 비행 도중 엔진을 교체하다

이것이 이번 release의 핵심입니다. [2년 넘는 proposal 논의](https://go.dev/issue/71497)가 마침내 마무리되었습니다.

이제 **세 개의 package**가 존재하며, 그 역할 분담을 이해하는 것이 핵심입니다.

| Package                  | 역할                                                                            |
| ------------------------ | ------------------------------------------------------------------------------ |
| `encoding/json`          | 익숙한 v1 API입니다. **동작은 100% 동일합니다.** 이제 v2 위에서 구현됩니다     |
| `encoding/json/v2`       | Semantic 처리. Go 값 ↔ JSON                                                    |
| `encoding/json/jsontext` | Syntactic 처리. Token stream으로서의 JSON                                       |

주요 소식은 `encoding/json`이 완전히 다른 구현체 위에 재구축되었으면서도 **동일하게 동작한다**는 것입니다. 그 방식은 다음과 같습니다.

```go
// Go 1.27의 encoding/json.Unmarshal (축약본)
func Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, DefaultOptionsV1())
}
```

모든 legacy v1 특성은 option으로 encoding되어 `DefaultOptionsV1()`에 묶였으며, v1 API는 항상 이 묶음을 적용합니다. 이는 다음 코드가 1.26과 1.27에서 동일하게 동작함을 의미합니다.

```go
var m map[string]int
json.Unmarshal([]byte(`{"a":1,"a":2}`), &m)  // <nil>, map[a:2]
```

네, v1은 여전히 조용히 중복 key를 허용하고 마지막 값을 취합니다. 항상 그래왔고, 여전히 그렇습니다. 호환성은 나쁜 부분까지도 호환됨을 의미합니다.

**반면 v2는 뚜렷한 원칙을 가지고 있습니다.**

```go
var m map[string]int
jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &m)
// jsontext: duplicate object member name "a"

var s string
jsonv2.Unmarshal([]byte("\"\xff\""), &s)
// jsontext: invalid UTF-8 after offset 1
```

중복 key와 유효하지 않은 UTF-8은 거부됩니다. 두 가지 모두 단순히 지저분한 수준이 아니라 진정으로 위험합니다: 두 parser가 어떤 중복 key가 우선하는지에 대해 서로 다르게 판단하면 보안 bug가 발생합니다. CouchDB의 CVE-2017-12635가 정확히 이 사례였습니다. 두 개의 `roles` key가 있는 JSON 본문에서 validator는 하나를 읽고 storage 계층은 다른 하나를 읽었습니다. 이를 거부하는 것이 올바른 결정입니다.

Option들은 variadic입니다.

```go
type Config struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitzero"`
	Timeout int      `json:"timeout,omitzero"`
}

out, _ := jsonv2.Marshal(Config{Name: "api"})
// {"name":"api"}

// 정렬된 map key + 들여쓰기
out, _ = jsonv2.Marshal(map[string]int{"b": 2, "a": 1},
	jsonv2.Deterministic(true), jsontext.WithIndent("  "))
// {
//   "a": 1,
//   "b": 2
// }

// 알 수 없는 필드를 거부(이전에는 Decoder와 DisallowUnknownFields()가 필요했음)
var c Config
err := jsonv2.Unmarshal([]byte(`{"name":"api","nope":1}`), &c,
	jsonv2.RejectUnknownMembers(true))
// json: cannot unmarshal JSON string into Go main.Config:
//   unknown object member name "nope"
```

`Deterministic`, `MatchCaseInsensitiveNames`, `StringifyNumbers`, `FormatNilSliceAsNull`, `OmitZeroStructFields` 등, 이전에 third-party library나 직접 작성한 `MarshalJSON`으로 해결하던 대부분의 기능들이 이제 flag로 제공됩니다.

그리고 migration 방식이 가장 뛰어난 부분입니다. **나중에 지정된 option이 우선**하므로, v2의 엄격함을 한 번에 하나씩 점진적으로 도입할 수 있습니다.

```go
// v1 semantic을 유지하되, v2처럼 중복 key를 거부
jsonv2.Unmarshal(data, &v,
	json.DefaultOptionsV1(),
	jsontext.AllowDuplicateNames(false))
// duplicate object member name
```

중복 key 허용을 중단하기 위해 20만 줄짜리 codebase를 v2로 port할 필요가 없습니다. Option 하나만 바꾸면 됩니다. 대규모 시스템에서는 이것이 현실적인 경로입니다.

성능: marshaling은 대략 동등한 수준이며, **unmarshaling은 상당히 더 빠릅니다.** 문제가 발생하면 `GOEXPERIMENT=nojsonv2`가 이전 구현을 복원해 주지만, 이 opt-out 역시 결국 제거될 예정이므로 안주하기보다는 issue를 등록하는 것이 바람직합니다.

`jsontext`는 low-level 계층입니다: state machine이 상태를 검증하는 가운데 `Encoder`/`Decoder`가 JSON을 `Token`과 `Value`로 순회합니다. Go 값을 전혀 materialize하지 않고 streaming transformer나 JSON filter를 작성할 때 활용하십시오.

### 3.2. 표준 uuid Package

마침내 RFC 9562가 `go get` 없이 standard library에 들어왔습니다.

```go
import "uuid"

func main() {
	fmt.Println(uuid.NewV4())
	// b97aa695-da08-472c-af81-ff088129019f

	// v7: 상위 48 bits가 timestamp이므로 항상 생성 순서대로 정렬됩니다
	a, b := uuid.NewV7(), uuid.NewV7()
	fmt.Println(a.Compare(b) < 0) // true

	u, err := uuid.Parse("urn:uuid:0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	fmt.Println(u, err)
	// 0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b <nil>

	fmt.Println(uuid.Nil(), uuid.Max())
	// 00000000-0000-0000-0000-000000000000 ffffffff-ffff-ffff-ffff-ffffffffffff
}
```

전체 API는 `New`, `NewV4`, `NewV7`, `Nil`, `Max`, `Parse`, `MustParse`, 그리고 하나의 type인 `type UUID [16]byte`뿐입니다. 이것이 전부입니다. 커피가 식는 동안 전체 package 문서를 다 읽을 수 있습니다.

알아 둘 만한 세부 사항은 다음과 같습니다.

- **`UUID`는 `[16]byte`**이므로 `==` 연산이 동작하며 map key로 직접 사용할 수 있습니다. `google/uuid`와 동일한 설계입니다.
- **`Nil`과 `Max`는 변수가 아니라 function입니다.** Package-level의 `var Nil UUID`는 발등을 겨눈 장전된 총과 같아서, 언젠가 어디선가 누군가가 반드시 그 변수에 값을 덮어쓸 것이기 때문입니다.
- Random bit는 **cryptographically secure** generator에서 가져옵니다.
- `encoding.TextMarshaler`/`TextUnmarshaler`/`TextAppender`를 구현하므로 JSON struct에 바로 사용할 수 있습니다.
- **Database primary key에는 `NewV7`을 선택해야 합니다.** 시간순으로 정렬되므로 v4 UUID의 악명 높은 단점인 B-tree index의 fragmentation이 발생하지 않습니다.

이제 dependency 하나를 제거할 수 있습니다. v1/v3/v5나 더 복잡한 parsing option이 필요하다면 third-party library는 여전히 쓸모가 있습니다.

### 3.3. crypto/mldsa: Post-Quantum Signature, 그리고 그 엄청난 크기

Go 1.24는 post-quantum key exchange를 위한 `crypto/mlkem`을 제공했습니다. Go 1.27은 나머지 절반인 FIPS 204로 표준화된 ML-DSA signature를 가져왔습니다.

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

이 수치들을 보십시오. **단일 signature가 3,309 bytes입니다.** Ed25519는 64 bytes입니다. 50배 증가했으며, public key도 여기에 거의 2KB가 더해집니다. 이 중 몇 개를 certificate chain에 넣으면 TLS handshake는 자체 MTU 전략을 필요로 하게 됩니다.

이것이 오늘날 quantum resistance의 실제 비용이며, 아무도 당장 내일 모든 시스템을 전환하지 않는 이유입니다. 하지만 이제 standard library에 들어와 있으며, 필요해지기 _전에_ 준비되어 있는 것이 바람직합니다.

`Options.Context`는 domain separation입니다: 동일한 key로 다른 목적의 서명을 할 때 각각 다른 context를 사용하면, 한 context의 signature는 다른 context에서 검증되지 않습니다. 위의 예제가 정확히 그것을 보여줍니다: 동일한 key, 동일한 message, 다른 context로 인해 거부되었습니다.

`PrivateKey`는 `crypto.Signer`를 구현하므로 기존 interface에 자연스럽게 맞습니다. `crypto/x509`는 ML-DSA key와 signature를 처리하며, `crypto/tls`는 TLS 1.3에서 `MLDSA44`/`MLDSA65`/`MLDSA87` signature scheme을 지원합니다.

Randomness를 건너뛰는 `SignDeterministic`도 있으며, 이는 test와 reproducible build에 유용합니다.

### 3.4. simd: Assembly 없는 Vector 명령어

Go 1.26은 실험적으로 architecture 특화 `simd/archsimd`를 도입했습니다. Go 1.27은 **portable하고 vector-width에 독립적인** `simd`를 추가합니다. `GOEXPERIMENT=simd`로 활성화합니다.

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
	// scalar 정리 loop 없이 partial load/store로 잔여 요소를 처리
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

중요한 설계 결정: **vector width가 결코 hardcode되지 않습니다.** Runtime에 `va.Len()`으로 확인합니다. `VectorBitSize()`는 실제 width를 알려주며, `Emulated()`는 실제 hardware를 사용하는지 아니면 정중한 software emulation을 사용하는지 알려줍니다. 필자의 Mac은 128-bit NEON으로 보고되었고, AVX-512 머신은 더 큰 값을 보고하며, 아무런 지원이 없는 머신은 emulation으로 보고되면서도 코드는 여전히 동작합니다.

`LoadFloat32sPart`/`StorePart`는 특별히 언급할 가치가 있습니다. 직접 작성하는 SIMD에서 가장 성가신 부분은 항상 배열 끝의 들쭉날쭉한 잔여 요소 처리인데, 이 기능은 별도의 scalar loop 없이 이를 해결합니다.

아직 experimental이며 API가 불안정하므로 production에 적용해서는 안 됩니다. 그러나 이것이 assembly나 cgo가 아니라 순수 Go 코드라는 사실은 진정 큰 의미가 있습니다.

### 3.5. hash/maphash.Hasher

Value type과 hash 기반 container 사이의 계약을 설명하는 새로운 interface입니다.

```go
type Hasher[T any] interface {
	Hash(*Hash, T)
	Equal(x, y T) bool
}
```

왜 필요할까요? Go의 내장 map은 `comparable` key만 허용합니다. Slice를 key로 사용할 수 없습니다. "대소문자를 무시하고 동일함"을 정의할 수 없습니다. `Hasher`는 이 두 가지를 한 번에 해결합니다.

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
	h.SetSeed(seed)   // 동일한 seed를 사용해야 하며, 그렇지 않으면 아무 의미가 없습니다
	hr.Hash(&h, v)
	return h.Sum64()
}

fmt.Println(hashOf(CaseInsensitive{}, "Go") == hashOf(CaseInsensitive{}, "GO"))
// true
```

일반적인 `==` semantic을 위해서는 `ComparableHasher[T]`가 제공됩니다.

```go
hashOf(maphash.ComparableHasher[int]{}, 42)
```

주의할 점: **`Hasher`는 data structure가 아니라 interface입니다.** 아직 이를 소비하는 표준 hash table이나 Bloom filter는 없습니다. 이는 향후 container package를 위한 기반 작업입니다. 현재로서는 자체 자료구조를 구현할 때 사용하거나, `go/types.Hasher` (`Identical`을 준수하여 `types.Type`을 map key로 사용할 수 있게 해 줌) 같은 기존 구현을 소비하는 데 활용하게 됩니다.

Seed 관리는 사용자의 몫입니다. 만약 위의 `hashOf`가 호출될 때마다 새로운 seed를 생성한다면, 동일한 값이라도 서로 다른 hash를 가지게 되어 예제는 `false`를 출력할 것이며, 이는 정확히 필자가 첫 번째 시도에서 저지른 bug입니다. Container당 하나의 seed를 사용해야 합니다. (Seed는 hash-flooding DoS 공격을 방어하기 위해 무작위화되므로 단순한 상수가 아닙니다.)

### 3.6. httptest.NewTestServer + synctest.Sleep: 숨은 걸작

이번 release에서 단 하나만 도입해야 한다면, 바로 이것을 선택하십시오.

`testing/synctest`는 Go 1.25에서 정식화되었으며, concurrent 코드를 test하기 위한 가짜 clock을 제공했습니다. 다만 test가 실제 network에 접근하는 순간 그 환상은 깨졌습니다. Go 1.27의 `httptest.NewTestServer`는 **in-memory 가짜 network**를 사용하므로 bubble이 온전히 유지됩니다. 그리고 `synctest.Sleep` (= `time.Sleep` + `synctest.Wait`)이 이를 완성합니다.

다음은 exponential backoff가 포함된 retry test입니다.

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
		// backoff는 정확히 1s + 2s = 3s여야 합니다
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

이 결과를 다시 읽어 보십시오. 실제 HTTP server를 상대로 3초의 backoff를 simulate하고서 **0.00초** 만에 완료되었습니다. 그리고 assertion은 `elapsed == 3*time.Second`, 즉 "scheduler jitter를 감안해 최소 3초 이상"이 아니라 _정확히_ 3초입니다. 가짜 clock에는 jitter가 없습니다.

`synctest.Sleep`이 존재하는 데에는 명확한 이유가 있습니다: test가 test 대상 코드와 동일한 시간 동안 sleep하면 어느 쪽이 먼저 깨어날지 알 수 없습니다. `synctest.Sleep`은 sleep한 _다음_ bubble 내의 다른 모든 goroutine이 durably block될 때까지 기다리므로, 시스템이 안정화된 이후의 상태를 관찰할 수 있습니다.

Timeout, retry, circuit breaker, rate limiter 등 여러분이 보유한 모든 시간 의존적 HTTP client test가 빠르고 deterministic해질 수 있습니다. 현재 test suite가 `time.Sleep(100 * time.Millisecond)`와 막연한 희망으로 겨우 지탱되고 있다면, 이것이 탈출구입니다.

### 3.7. Production에 실제로 영향을 미치는 net/http 변경 사항

조용하지만 metric에 분명히 나타날 변화들입니다.

**HTTP/1 response body가 Close 시 자동으로 drain됩니다.** Connection을 재사용할 수 있도록 body를 close할 때 읽지 않은 내용이 (보수적인 한도까지) 자동으로 drain됩니다. 즉, 2016년부터 모두가 똑같은 Stack Overflow 답변에서 복사해 붙여 넣었던 다음 주문을 마침내 삭제할 수 있습니다.

```go
// 더 이상 필요하지 않음
defer func() {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}()
```

대부분의 프로그램에서는 아무 영향이 없거나 약간의 이득이 됩니다. 만약 이로 인해 상황이 _악화된다면_, release notes가 정중하게 묘사한 부류에 해당할 가능성이 높습니다: `Transport.MaxIdleConns`를 0으로 설정했거나, request마다 새 `Client`를 생성하여 idle connection 한도를 완전히 우회하고 있는 경우입니다. `Transport.DisableKeepAlives = true`로 당장 덮을 수는 있지만, release notes의 실제 조언은 "더 깊은 점검이 유익할 가능성이 높다"이며, 이는 Go 팀의 화법으로 _더 큰 문제가 있다_는 뜻입니다.

**HTTP/2 client priority (RFC 9218).** Server가 이제 client priority 신호를 존중합니다. 기존의 round-robin scheduling을 선호한다면 `Server.DisableClientPriority = true`를 설정하십시오.

**`Server.MaxHeaderValueCount`.** Server가 허용할 header 값의 개수를 제한하며, 기본값은 `DefaultMaxHeaderValueCount`입니다. "header 만 개를 보내고 무슨 일이 일어나는지 지켜보기" 공격에 대한 또 하나의 문이 닫혔습니다.

**사용자 제공 conn에서의 ALPN.** 여러분의 `net.Conn`이 `ConnectionState() tls.ConnectionState`를 구현한다면, `Transport`와 `Server`가 그 위에서 TLS ALPN negotiation을 수행합니다. 따라서 proxy를 통과하는 custom dialer도 여전히 HTTP/2를 negotiate할 수 있습니다.

### 3.8. 소소한 기쁨을 주는 기능들

**`strings.CutLast` / `bytes.CutLast`.** `Cut`은 _첫 번째_ 구분자에서 분할합니다. "마지막" 변형이 없었기 때문에 모두가 직접 `LastIndex`와 slicing을 조합했고, 그중 약 30%는 첫 시도에서 off-by-one 오류를 겪었습니다.

```go
name, ext, ok := strings.CutLast("archive.tar.gz", ".")
// archive.tar gz true
```

File extension이나 `host:port` parsing에 유용합니다(IPv6 주소는 colon을 다수 포함하므로 반드시 _마지막_ colon을 찾아야 합니다).

**`math/big.Int.Divide`.** 명시적인 rounding mode를 받는 나눗셈으로, "내가 원하는 것이 `Quo`인가 `Div`인가?" 하는 동전 던지기를 대체합니다.

```go
x, y := big.NewInt(-7), big.NewInt(2)

new(big.Int).Divide(x, y, new(big.Int), big.Trunc)  // q=-3 r=-1
new(big.Int).Divide(x, y, new(big.Int), big.Floor)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Round)  // q=-4 r=1
new(big.Int).Divide(x, y, new(big.Int), big.Ceil)   // q=-3 r=-1
```

반올림 규칙이 규정에 명시된 domain에서 일한다면, 이 기능이 바로 여러분을 위한 것입니다.

**`url.URL.Clone`과 `url.Values.Clone`.** Deep copy입니다. 기존의 `*u` shallow copy는 `Userinfo` pointer를 공유했으며, 이는 찾는 데 하루가 걸리고 고치는 데 5초가 걸리는 전형적인 bug를 만들어 냈습니다.

```go
orig, _ := url.Parse("https://gosuda.org/blog?tag=go&tag=1.27")
clone := orig.Clone()
clone.Host = "example.com"
fmt.Println(orig.Host, clone.Host)  // gosuda.org example.com
```

**`net.UnixConn`** read method가 이제 `io.EOF`를 `net.OpError`로 감싸지 않고 직접 반환합니다. 원래 그래야 했듯이 이제 `err == io.EOF`가 정상 동작합니다.

**`database/sql.ConvertAssign`과 `driver.RowsColumnScanner`.** Driver 작성자를 위한 기능입니다. 첫 번째는 `Rows.Scan`이 수행하는 type 변환을 공개하며, 두 번째는 driver가 중간 allocation을 건너뛰고 사용자 목적지로 직접 scan할 수 있게 합니다.

**`unicode` 15 → 17.** 한 번에 두 버전을 건너뛰었습니다. 문자열 분류와 정규화 동작이 미세하게 달라질 수 있습니다. 이에 의존하는 test가 있다면 곧 알게 될 것입니다.

**`compress/flate`가 더 빨라졌으며**, **출력 byte가 Go 1.26과 다를 수 있습니다.** 이는 `archive/zip`, `compress/gzip`, `compress/zlib`, `image/png`로 연쇄적으로 이어집니다. 압축된 출력의 hash를 비교하는 golden-file test가 있다면 깨질 것이며, 이는 regression이 아닙니다. 장애 회고 중이 아니라 업그레이드 _전에_ 이를 확인하십시오.

## 4. Toolchain

### 4.1. go fix에 더 많은 Modernizer가 추가되었습니다

`go fix`는 조용히 코드 현대화 도구로 변모하고 있습니다. Go 1.27은 `atomictypes`, `embedlit`, `slicesbackward`, `unsafefuncs`를 추가합니다. 미리 보려면 `-diff`를 사용하십시오.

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

작은 file 하나에서 네 개의 modernizer가 동작했습니다.

- `embedlit`: §1.2의 새로운 문법을 사용하여 embedded literal을 다시 작성합니다.
- `atomictypes`: `atomic.AddInt64(&x, 1)`이 `atomic.Int64.Add(1)`로 변경되어 non-atomic 접근을 불가능하게 만들고, 모르고 있던 32-bit alignment bug를 조용히 수정합니다.
- `slicesbackward`: 역순 loop가 `slices.Backward`로 변경됩니다.
- `waitgroupgo`: `Add`/`go`/`Done` 의식이 `wg.Go`로 변경됩니다 (모호함을 피하기 위해 1.26의 `waitgroup`에서 이름이 변경됨).

`go tool fix help`는 전체 26개를 나열하며, `go tool fix help <name>`은 특정 하나를 설명합니다. 또한 `fmtappendf`는 "문체적 우려(stylistic concerns)"로 인해 제거되었는데, 이는 해당 issue thread에서 일어난 일을 매우 외교적으로 표현한 문장입니다.

오래된 codebase에 `go fix ./...`를 실행해 보는 것은 진정 만족스러운 오후를 선사합니다. 물론 diff를 먼저 읽어 보십시오.

### 4.2. go test가 기본으로 stdversion을 실행합니다

이것이 여러분의 일과를 중단시킬 가능성이 가장 높은 변경 사항입니다.

`go test`는 이제 기본으로 `stdversion` vet check를 실행하여, `go.mod`의 `go` directive가 허용하는 것보다 더 최신의 standard library symbol을 지적합니다.

```go
// go.mod 내용: go 1.24
package sv

import "strings"

func Ext(name string) string {
	_, ext, _ := strings.CutLast(name, ".")  // CutLast는 1.27 symbol입니다
	return ext
}
```

```
$ go1.27rc3 test ./...
# sv
./x.go:6:23: strings.CutLast requires go1.27 or later (module is go1.24)
FAIL	sv [build failed]
```

이는 내 머신(최신 toolchain)에서는 모든 것이 동작하다가 CI나 사용자의 구버전 환경에서 터지는 고전적인 실패 양상을 없애 줍니다. 보수적인 `go` directive를 가진 library를 배포한다면 이는 큰 선물입니다.

### 4.3. go test -json에 OutputType이 추가되었습니다

`"Action":"output"` line에 이제 선택적 `"OutputType"` field가 포함됩니다: `"error"`, `"error-continue"`, 또는 `"frame"`.

```
'frame'  '=== RUN   TestFail\n'
None     '    x_test.go:6: hello\n'
'error'  '    x_test.go:7: boom\n'
'frame'  '--- FAIL: TestFail (0.00s)\n'
'frame'  'FAIL\n'
```

`t.Log` 출력(field 없음), `t.Error` 출력(`error`), 그리고 framework가 생성한 line(`frame`)을 이제 구분할 수 있습니다. Test 출력 중 어떤 line이 "진짜"인지 알아내기 위해 regex를 작성해 본 적이 있다면 이제 그것을 삭제할 수 있습니다.

### 4.4. go doc 개선 사항

**`package@version` 문법.** Module에 추가하지 않고 특정 버전의 문서를 읽을 수 있습니다.

```bash
$ go1.27rc3 doc golang.org/x/sync/errgroup@v0.10.0
package errgroup // import "golang.org/x/sync/errgroup"
...
```

업그레이드 전에 무엇이 바뀌었는지 확인하는 데 유용합니다.

**`-ex`와 example source 출력:**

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

다음 주 목요일까지도 열려 있을 browser tab을 열지 않고도, terminal에서 example source와 예상 출력을 _모두_ 볼 수 있습니다.

### 4.5. go mod tidy가 require 블록을 정리합니다

`go 1.27` 이상의 module에서 `go mod tidy`는 흩어진 `require` 블록을 (direct와 indirect로) 최대 두 개로 병합하며, 붙어 있는 주석을 보존합니다.

```go
// 이전
module tidydemo

go 1.27

require golang.org/x/sync v0.10.0

// 네트워킹
require golang.org/x/net v0.33.0

require (
	golang.org/x/sys v0.28.0 // indirect
)

require golang.org/x/text v0.21.0 // indirect
```

```go
// 이후: go mod tidy
module tidydemo

go 1.27

require (
	// 네트워킹
	golang.org/x/net v0.33.0
	golang.org/x/sync v0.10.0
)
```

`// 네트워킹` 주석이 그대로 살아남았음에 주목하십시오. 이 기능은 주로 흩어진 `require` 블록이 탄생하는 지점인 **Git merge conflict 해결** 이후를 정리합니다. 세 명 이상이 dependency를 추가하는 팀이라면 `go.mod` 충돌이 눈에 띄게 조용해질 것입니다.

### 4.6. 기타 사항

- **`bzr` 지원이 제거되었습니다.** 이로 인해 영향을 받는다면 그 사연을 정말 들어 보고 싶습니다.
- **`go tool trace -http`가 port만 지정될 경우 localhost에 bind됩니다.** `-http=:6060`은 더 이상 모든 interface에서 수신 대기하지 않습니다. 의도적으로 그렇게 하려면 `-http=0.0.0.0:6060`을 사용하십시오. 이제 `go tool pprof`와 일치하며, 실수로 profiler를 외부에 공개하는 사고를 방지합니다.
- **Response file (`@file`)**이 `compile`, `link`, `asm`, `cgo`, `cover`, `pack`에서 GCC 호환 형식으로 지원됩니다. Command-line 길이 제한을 초과하는 build system(예: Bazel)을 위한 기능입니다.

## 5. Compiler, Linker, Ports

**Compiler.** `//line` directive의 상대 file 이름이 이제 `go/scanner`와 일치하도록 해당 file을 포함하는 directory 기준으로 해석됩니다. Code generator를 작성하는 경우 관련이 있습니다.

Function literal (closure) symbol 이름 또한 더 단순해졌습니다: inline 여부와 관계없이 동일한 이름을 가지며, 동일한 literal의 여러 instance가 binary 내에서 코드를 공유할 수 있습니다. 기능적 변화는 없지만 _예외적으로_, `reflect.Value.Pointer`를 통해 function의 동일성을 비교하는 코드는 이전보다 더 자주 "동일함"을 보게 될 것입니다. 그 비교는 애초에 유효하지 않았지만, 그런 코드가 있다면 이제 더 크게 거짓말을 하기 시작할 시점입니다.

**Linker.** 새로운 `-macos` 및 `-macsdk` option이 macOS `LC_BUILD_VERSION` load command에 OS 및 SDK 버전을 설정합니다.

**Ports.**

- 1.26에서 예고된 대로 **Darwin은 이제 macOS 13 Ventura 이상을 요구합니다.** CI runner를 확인하십시오.
- **PowerPC (`GOOS=linux GOARCH=ppc64`)가 ELFv2 ABI로 전환되었습니다.** Linux kernel 3.13+ (RHEL7은 3.10으로 backport됨)가 필요합니다. 이제 cgo, PIE, external linking이 지원됩니다. Cgo를 사용하지만 static 순수 Go binary가 필요하다면 `CGO_ENABLED=0`을 설정하십시오.

## 6. 업그레이드 Checklist

Go 1.27은 호환성을 진지하게 다루지만, 버전을 올리기 전에 다음 항목들을 확인하십시오.

- [ ] **압축 출력에 대한 golden-file test.** `compress/flate`가 encoder를 변경했습니다. gzip/zip/png byte가 달라질 수 있습니다.
- [ ] **JSON error message 문자열을 비교하는 test.** 동작은 동일하지만 **error text는 동일하지 않습니다.**
- [ ] **`go.mod`의 제거된 GODEBUG들.** `asynctimerchan`, `gotypesalias`, `tlsrsakex`, `tls3des`, `tls10server`, `tlsunsafeekm`, `x509keypairleaf`: 이들은 _이전_ 값으로 설정된 경우에만 build를 실패시킵니다.
- [ ] **`stdversion` 위반.** 이제 `go test`가 이를 잡아냅니다. 보수적인 `go` directive를 가진 library를 유지보수한다면 미리 실행해 보십시오.
- [ ] **macOS 12 이하의 CI runner.** 지원이 종료되었습니다.
- [ ] **Function literal symbol 이름을 단언하는 test**, 그리고 **`reflect.Value.Pointer` function 비교.**
- [ ] **`Transport.MaxIdleConns = 0`** 또는 request당 하나의 `Client`. 자동 drain되는 response body와 결합되어 더 느려질 수 있습니다.

## 맺음말

Go 1.27은 미뤄 두었던 많은 유지보수 과제들이 한꺼번에 결실을 맺은 release입니다.

Generic methods는 1.18 generics 작업에서 빠져 있던 퍼즐 조각이었습니다. Struct literal field selectors는 11년 된 issue를 닫았습니다. `encoding/json/v2`는 2년에 걸친 proposal 논의의 결과물입니다. 그리고 `uuid`는 지난 10년간 사실상 모든 Go 프로젝트가 똑같은 third-party dependency로 메꿔 오던 빈틈을 채웠습니다.

실제로 이 release에서 가치를 얻기 위한 우선순위를 정한다면 다음과 같습니다.

1. **`httptest.NewTestServer` + `synctest.Sleep`**: 시간 의존적 HTTP test가 빠르고 deterministic해집니다. 전체 release에서 노력 대비 효용이 가장 뛰어납니다.
2. **Goroutine leak profile**: Staging에 endpoint 하나를 노출하고 겸손해질 준비를 하십시오.
3. **Traceback goroutine label**: Request 진입점에 `pprof.Do` 세 줄을 추가하면 다음 새벽 3시의 stack dump를 읽을 수 있는 형태로 바꿔 줍니다.
4. **`go fix ./...`**: 도구가 현대화를 수행하도록 맡기십시오.
5. **`encoding/json/v2`**: 서두를 필요는 없습니다. 한 번에 option 하나씩 도입하십시오.

지금 `go1.27rc3`를 내려받아 test suite를 실행해 보십시오. Checklist에 있는 모든 항목은 장애 대응 중보다는 화요일 오후에 발견하는 편이 훨씬 더 쾌적합니다.

**참고 자료**

- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [The Go Programming Language Specification](https://go.dev/ref/spec)
- [proposal: encoding/json/v2 (#71497)](https://go.dev/issue/71497)
- [proposal: portable SIMD (#78902)](https://go.dev/issue/78902)
- [proposal: hash/maphash.Hasher (#70471)](https://go.dev/issue/70471)
