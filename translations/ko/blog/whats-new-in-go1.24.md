---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Go 1.24 릴리스 개요: Swiss Table Maps, ML-KEM, os.Root 및 testing/synctest'
description: 'Go 1.24의 기술 개요: Swiss Table built-in maps, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root 및 testing/synctest.'
language: ko
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24는 성능, 보안 및 개발자 경험에 중점을 둔 다양한 향상 기능을 도입하는 중요한 릴리스로 자리매김하고 있습니다. 이러한 변경 사항은 현대적인 애플리케이션을 구축하는 데 있어 Go를 한층 더 강력하고 효율적으로 만드는 것을 목표로 합니다.

## 성능 향상

대표적인 benchmark 모음 전반에서 CPU overhead가 2-3% 감소하는 전반적인 성능 향상이 이루어졌습니다. 이러한 개선 사항에는 새로운 built-in map 구현, 소규모 object의 보다 효율적인 memory allocation, 그리고 새로운 runtime 내부 mutex 구현이 포함됩니다. 결과는 애플리케이션에 따라 달라질 수 있습니다.

## Post-Quantum Crypto

ML-KEM-768 및 ML-KEM-1024를 구현한 `crypto/mlkem` 패키지가 도입되었습니다. ML-KEM은 기존에 Kyber로 알려졌으며 FIPS 203에 명시된 post-quantum key exchange 메커니즘입니다. 이번 추가를 통해 Go는 암호 보안의 미래에 대비할 수 있게 되었습니다.

## TLS 향상

TLS에서 Encrypted Client Hello (ECH)를 지원합니다. 이 기능은 `Config.EncryptedClientHelloKeys` 필드를 설정하여 활성화할 수 있으며, TLS 연결의 프라이버시와 보안을 강화합니다.

## 새로운 Swiss Table Map

보다 우수한 성능을 위한 향상된 map 구현이 도입되었습니다. 이 새로운 구현은 Swiss Tables에 기반하며, `GOEXPERIMENT=noswissmap` build flag를 사용하여 비활성화할 수 있습니다.

## Sync Map 업데이트

`sync.Map`의 map 수정 작업 성능이 개선되었습니다. 대규모 map에서 서로 겹치지 않는 key 집합을 수정할 때 경합이 발생할 가능성이 크게 줄어들었으며, map에서 낮은 경합으로 load를 수행하기 위해 더 이상 ramp-up 시간이 필요하지 않습니다. 문제가 발생하는 경우 `GOEXPERIMENT=nosynchashtriemap`을 사용하여 이전 구현으로 되돌릴 수 있습니다.

## 향상된 JSON Marshaling

JSON marshaling 과정에서 보다 지능적으로 struct field를 생략하기 위한 새로운 `omitempty` tag 옵션이 도입되었습니다. marshaling 시 `omitempty` 옵션이 지정된 struct field는 값이 zero인 경우 생략됩니다. 해당 field 타입에 `IsZero() bool` 메서드가 있는 경우, 값이 zero인지 판단하는 데 해당 메서드가 사용됩니다.

## Runtime Cleanup

더 나은 리소스 관리를 위해 `SetFinalizer`를 대체하는 `AddCleanup` 함수가 도입되었습니다. `SetFinalizer`와 달리 finalization을 위해 연결된 object를 다시 활성화하지 않으며, 단일 object에 여러 cleanup을 연결할 수 있습니다. 새로운 코드에서는 `SetFinalizer`보다 `AddCleanup`을 우선적으로 사용해야 합니다.

## go.mod의 Tool Directive

`go.mod`의 tool directive를 사용하여 실행 파일 의존성 추적이 개선되었습니다. 이로 인해 관례적으로 “tools.go”라는 이름의 파일에 tool을 blank import로 추가하던 기존의 우회 방식이 더 이상 필요하지 않습니다.

## 디렉터리 제한 접근

제어된 filesystem 작업을 위한 새로운 `os.Root` 타입이 도입되었습니다. `os.Root` 타입은 특정 디렉터리 내에서 filesystem 작업을 수행할 수 있는 기능을 제공하여, 지정된 경로 외부로의 접근을 방지합니다.

## 테스트 개선 사항

동시성 코드 테스트를 위한 새로운 `testing/synctest` 패키지가 도입되었습니다. `synctest.Run` 함수는 격리된 “bubble” 내에서 goroutine 그룹을 시작하며, `synctest.Wait` 함수는 현재 bubble 내의 모든 goroutine이 block 상태가 될 때까지 대기합니다. 이 패키지는 실험적 기능이며, build 시 `GOEXPERIMENT=synctest`를 설정하여 활성화해야 합니다.

## Build Cache

보다 빠른 실행을 위해 이제 `go run` 실행 파일이 cache에 저장됩니다. 이로 인해 cache 크기가 커지는 대신 반복 실행 속도가 향상됩니다.

## Cgo 성능

더 나은 Cgo 성능을 위한 새로운 `#cgo noescape` 및 `#cgo nocallback` annotation이 도입되었습니다. `#cgo noescape cFunctionName`은 C 함수에 전달된 메모리가 escape되지 않음을 컴파일러에 알립니다. `#cgo nocallback cFunctionName`은 해당 C 함수가 어떠한 Go 함수도 callback하지 않음을 컴파일러에 알립니다.

## Weak Pointer

메모리 회수를 방해하지 않으면서 메모리를 안전하게 참조할 수 있도록 weak pointer가 지원됩니다. Weak pointer는 값 연결을 위한 weak map, canonicalizations map, 그리고 다양한 종류의 cache와 같이 메모리 효율적인 구조를 생성할 수 있도록 제공되는 저수준 primitive입니다.

## Benchmark 개선 사항

더 빠르고 오류 가능성이 적은 benchmark를 위한 새로운 `testing.B.Loop` 메서드가 도입되었습니다. benchmark 함수는 `-count`당 정확히 한 번 실행되므로, 비용이 큰 setup 및 cleanup 단계가 한 번만 실행됩니다. 함수 호출 파라미터와 결과가 유지되므로 컴파일러가 loop 본문을 완전히 최적화하여 제거하는 것을 방지합니다.

Go 1.24는 언어와 생태계의 다양한 측면에서 실질적인 개선을 제공하는 중요한 릴리스로 자리매김하고 있습니다.

![Overview of Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)
