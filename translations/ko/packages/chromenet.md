---
id: 6e0bce9e22a4bf7d9672c59e67bcf5ec
author: Lemon Mint
title: Go 프로그램이 Chrome처럼 통신하도록 가르치기
description: cgo나 C 컴파일러 없이 실제 Chromium network engine을 통해 표준 Go HTTP client가 웹과 통신하도록 chromenet이 지원하는 방식.
language: ko
date: 2026-11-09T00:00:00Z
path: /chromenet
go_package: gosuda.org/chromenet
go_repourl: https://github.com/gosuda/chromenet.git
category: network
---

해외를 여행하며 교과서적으로 완벽한 문구로 커피를 주문해 본 경험이 있다면, 바리스타가 어떤 표정을 짓는지 알 것이다. 문법은 정확하다. 모든 단어가 사전에 등재되어 있다. 그럼에도 불구하고 0.5초 만에 카페 안의 모든 사람이 외지인임을 알아차린다.

Go의 표준 HTTP client도 이와 다소 유사한 문제를 지닌다. 이는 신뢰할 수 있고 간결하며 별도의 설정 없이 즉시 본격적인 작업에 활용할 수 있는 훌륭한 기본 도구이다. 그러나 프로그램이 서버에 접근할 때, 이는 의심할 여지 없이 Go 프로그램처럼 보인다. 대부분의 경우 아무도 이를 문제 삼지 않는다. 그럼에도 일부 웹사이트, CDN 및 test setup은 요청을 보내는 주체를 면밀히 살피며, 자신이 상대하는 client의 유형에 따라 상당히 다르게 동작한다.

이것이 우리가 `gosuda.org/chromenet`을 구축한 이유이다. Go의 표준 client가 그럴듯하게 브라우저를 모방하도록 훈련하는 대신, `chromenet`은 Go 프로그램이 Google Chrome이 사용하는 것과 동일한 network engine, 즉 Chromium 자체의 network code를 통해 웹과 통신할 수 있도록 한다. 자체 test setup이 브라우저 트래픽을 어떻게 처리하는지 확인하든, 까다로운 CDN 뒤에 위치한 사이트와 통신하든, Chrome의 engine을 통해 요청을 전달함으로써 불필요한 추측의 계층 전체를 제거할 수 있다.

이를 사용하기 위해 애플리케이션을 다시 작성할 필요는 없다. 코드 내에서 이는 `http.Transport`의 drop-in replacement로 동작한다. 기존과 동일한 방식으로 `http.Client`를 계속 사용하면, 하부 통신은 `chromenet`이 처리한다.

최신 릴리스를 사용해 보려면 `go get`으로 설치한다:

```sh
go get gosuda.org/chromenet@v0.2.10157081033800
```

그런 다음 해당 transport를 client에 전달한다:

```go
client := http.Client{
	Transport: chromenet.NewTransport(chromenet.Options{}),
}
```

이번 릴리스를 통해 현대 웹 트래픽의 전 범위가 Chrome의 engine을 거치게 된다. 이제 일반 웹 요청, WebSocket 및 WebTransport를 모두 지원한다. 이전 버전에서는 일반 요청만 정상적으로 처리되었고, WebSocket과 WebTransport는 대체 구현체에 불과하였다. 이는 초기 접속 시의 인사는 Chrome처럼 들리더라도, 다른 방식의 통신으로 전환할 경우 그 정체가 드러날 수 있음을 의미하였다. 이번 릴리스는 이러한 대체 구현체를 실제 구현으로 교체하였다.

잠시만, Chromium 자체의 network code를 사용한다면 평온하던 Go build가 거대한 C 컴파일러의 골칫거리로 변한다는 의미인가? 다행히 그렇지 않다. Go 코드는 cgo도, C 컴파일러도 필요 없는 순수한 Go로 유지된다.

브라우저 코드를 binary에 직접 결합하는 대신, `chromenet`은 Go 프로그램 옆에서 해당 engine을 별도의 소형 프로그램으로 실행한다. 이는 자신의 성대를 재구성하려 애쓰기보다 유창한 현지 통역사를 고용하여 동행하는 것에 비유할 수 있다. engine이 별도의 프로그램에서 실행되므로, 그 내부에서 crash가 발생하더라도 서비스 전체가 중단되지 않는다.

![chromenet의 동작 방식: Go 프로그램이 소형 보조 프로그램에 요청하면, 해당 프로그램이 Chromium의 network engine을 실행하여 웹과 통신한다](/assets/images/chromenet/chromenet-overview.png)

_Go 프로그램은 순수한 Go로 유지되며, 소형 보조 프로그램이 Chromium의 network engine을 통해 트래픽을 전달한다._

워크스테이션이나 서버에 추가로 설치할 항목도 없다. Intel/AMD 및 ARM 환경 모두의 Linux, macOS 및 Windows용 engine binary가 Go module 내부에 직접 포함되어 있으며, 실행 전에 검증된다.

module 내부에 binary를 포함하는 것은 신뢰성을 중시하는 이들에게 당연히 의문을 제기할 수 있으며, 우리는 이에 대해 명쾌한 해답을 제시하고자 하였다. 해당 binary는 특정 Chromium 릴리스(현재 Chromium 157)로부터 reproducible한 방식으로 빌드되므로 누구나 이를 다시 빌드하여 정확히 동일한 byte를 얻을 수 있으며, 각 릴리스는 GitHub에 의해 attestation된다. 수동 작업 없이 브라우저 생태계의 변화를 따라가기 위해, 예약된 작업이 Chromium의 stable channel을 추적하고 새로운 Chrome이 출시될 때 버전을 자동으로 업데이트한다.

## uTLS는 어떠한가?

이전에 Go client가 브라우저처럼 보이도록 시도해 본 적이 있다면, 아마도 [uTLS](https://github.com/refraction-networking/utls)를 접해 보았을 것이다. 이는 매우 훌륭한 결과물로, 보안 연결의 가장 첫 번째 메시지를 Chrome, Firefox 또는 원하는 대상과 유사하게 꾸밀 수 있도록 해주는 Go 라이브러리이다. 크기가 작고 순수 Go로 작성되어 있으며, 프로그램 옆에서 추가로 실행되는 요소가 없다.

문제는 그 분장이 어디까지 유효한가이다. uTLS는 대화의 첫 몇 마디에 해당하는 handshake를 담당한다. 그 이후의 모든 요소는 여전히 사용자가 직접 구현해야 한다: HTTP/2 계층은 수동으로 연결하고 조정해야 하며, HTTP/3은 별도의 난관이고, WebSocket이나 WebTransport는 훨씬 더 많은 glue code를 요구한다. 또한 Chrome preset은 복제본이므로 Chrome이 동작 방식을 바꿀 때마다 누군가가 이를 최신 상태로 유지해야 한다. 이는 억양은 흉내 내지만 나머지 몸짓에서 여전히 정체가 드러나는 것과 다소 비슷하다.

`chromenet`은 정반대의 경로를 취한다. 이는 Chrome을 모방하지 않고 Chrome 자체의 engine에 통신을 위임하므로, handshake, 연결 재사용 방식, protocol upgrade 및 transport가 모두 한곳에서 비롯되며 Chromium이 변경될 때 함께 갱신된다.

이 절충안은 정직하다. uTLS는 더 가볍고 상상할 수 있는 모든 형태의 초기 인사를 직접 구성할 수 있게 해주는 반면, `chromenet`은 25 MB 크기의 helper를 동반하며 사용자 정의 동작 대신 Chrome의 실제 동작을 제공한다. 극히 작은 dependency와 handshake에 대한 완전한 제어권이 필요하다면 uTLS는 여전히 훌륭한 선택이다.

모든 설계에는 trade-off가 존재하며, 우리는 여기서 그 한계를 솔직하게 밝히고자 한다. 실제 브라우저의 network engine을 탑재하는 일은 결코 가볍지 않다: 각 engine binary의 크기는 약 25 MB이다. macOS에서는 binary가 notarize되어 있지 않다. 그리고 Linux에서는 시스템에 glibc 2.31 이상이 필요하다. 이러한 제약 사항이 사용자의 환경에 부합한다면, 단 하나의 transport 필드를 교체하는 것만으로 실제 Chrome의 네트워킹을 얻을 수 있다.

이 프로젝트는 [github.com/gosuda/chromenet](https://github.com/gosuda/chromenet)에 위치해 있다. gosuda 오픈 소스 제품군의 자매 프로젝트인 `gosuda.org/hqq`와 `gosuda.org/sqlite3`를 알고 있다면 그 철학이 익숙하게 느껴질 것이다: 더 넓은 소프트웨어 생태계에서 검증되고 강력한 거대 도구를 가져와 순수한 Go 환경에서 자연스럽게 사용할 수 있도록 만드는 것이다.

따라서 Go 프로그램이 브라우저처럼 통신하도록 만들기 위해 uTLS를 찾고 있다면, `chromenet`을 시도해 보기를 권한다. 특히 HTTPS 요청 이상의 기능이 필요할 때 이는 uTLS의 좋은 대안이 될 수 있다: HTTP/2, HTTP/3, WebSocket 및 WebTransport가 모두 사용자 측의 glue code 없이 동일한 Chrome engine을 통해 전송된다.