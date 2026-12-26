---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: 탈중앙화 공용 릴레이를 통한 localhost 서비스 외부 공개'
description: 계정이나 바이너리 설치 없이 단일 curl 명령어로 다중 릴레이 기반의 무허가(permissionless) Portal 터널을 통해 로컬 HTTP 서비스를 공용 인터넷에 공개합니다.
language: ko
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal과 터널

우리는 AI를 활용하여 어디서나 프로그램을 제작할 수 있습니다.
그러나 아무리 뛰어난 프로그램이라 할지라도, 대개는 사용자 본인의 컴퓨터, 즉 localhost에만 머물러 있습니다.
![vibecon](/assets/images/portal/vibecon.webp)

이를 외부 세계에 공개하기 위해서는 통상적으로 라우터 설정, 방화벽 규칙, 공인 IP 구성, 터널 설정과 같은 복잡한 절차를 거쳐야 합니다.

만약 이 모든 과정을 단 한 줄의 명령어로 해결할 수 있다면 어떠할까요?

Portal의 터널을 사용하면 단 한 줄의 명령어만으로 로컬 프로그램을 퍼블릭 서비스로 전환할 수 있습니다.

## localhost를 퍼블릭으로 공개하기

1. 먼저, 로컬 환경에서 프로그램을 실행합니다.

2. 그다음, 아래의 단 한 줄만 실행하면 됩니다.

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. 이제 애플리케이션이 외부에서 접근 가능한지 확인합니다.
   - {app name}.portal.gosuda.org

## 멀티 테넌시(Multi-tenancy)

Portal은 단일 서비스가 아닌 개방형 네트워크로 설계되었습니다. 누구나 portal relay를 운영할 수 있으며, 단일 애플리케이션은 이중화 또는 지리적 분산을 위해 여러 포털에 동시에 연결될 수 있습니다.

```bash
# 여러 portal relay에 동시에 공개
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

활성화된 공용 포털 목록은 Portal List 앱(이 앱 자체도 Portal 네트워크에서 호스팅됩니다)에서 관리됩니다.
https://portal-list.portal.gosuda.org/

이는 특정 제공업체나 인프라에 의존하지 않는 진정한 무허가(permissionless) 퍼블리싱 환경을 구현합니다.

## 타 서비스와의 비교

로컬 서비스를 공용 인터넷에 공개하기 위해 ngrok 및 cloudflared와 같은 도구가 널리 사용됩니다.  
그러나 Portal은 설계 철학과 사용 모델 모두에서 근본적인 차이를 보입니다.

ngrok과 cloudflared는 중앙 집중식 SaaS 기반 터널링 서비스입니다.  
이들은 사용 전에 계정 생성, 토큰 발급, 바이너리 설치 및 설정을 요구하며, 사용자는 불가피하게 서비스 정책과 요금 모델의 제약을 받게 됩니다.

이와 대조적으로, Portal Tunnel은 다음과 같은 특징을 지닙니다.

- 설치 없이 단 한 줄로 실행됩니다.
- 계정이나 토큰 없이 즉시 공개할 수 있습니다.
- 누구나 릴레이를 운영할 수 있습니다.
- 단일 애플리케이션을 여러 포털에 동시에 연결할 수 있습니다.
- 특정 벤더에 대한 의존성이 없는 순수 네트워크 아키텍처입니다.

이러한 특성은 Portal Tunnel을 기존의 터널링 서비스와는 완전히 다른 범주에 위치시킵니다.