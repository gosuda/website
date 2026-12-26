---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: 웹 AI 클라이언트를 위한 로컬 MCP 허브'
description: 하나의 영구 endpoint를 통해 로컬 repository와 shell 환경을 Gemini Web, ChatGPT Web 및 HTTP MCP client에 연결하는 Go MCP server(gosuda.org/webjjonku)이다.
language: ko
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web과 ChatGPT Web은 단일하고 안정적인 HTTPS endpoint를 요구한다. 로컬 소프트웨어 작업은 한곳에 고정되는 경우가 드물며, 엔지니어는 repository, branch 및 shell 환경을 끊임없이 오간다. 대부분의 로컬 Model Context Protocol (MCP) 도구는 작업 대상이 바뀔 때마다 codebase별로 별도의 server를 실행하거나 connector를 반복적으로 재구성하도록 강제한다. `gosuda.org/webjjonku`는 영구 server를 개별 프로젝트 directory로부터 분리하는 단일 Go binary를 통해 이러한 마찰을 제거한다. 이는 브라우저 자동화를 전혀 필요로 하지 않는다.

각 profile(`work`, `personal` 또는 `default`)은 MCP client에 한 번만 등록되는 단일 background Hub를 실행한다. 어느 terminal tab에서든 `webjjonku up`을 실행하면 local IPC를 통해 현재 directory가 연결되며, 해당 주변 shell 환경(`direnv`, `mise`, `AWS_PROFILE` 및 유사한 로컬 구성)의 in-memory snapshot이 전송된다. 여러 repository는 `api/` 및 `web/`과 같은 directory alias를 통해 하나의 endpoint를 공유할 수 있다. 개별 채팅은 독립적인 프로젝트 선택 상태와 선택적 detached Git worktree를 유지한다. `Ctrl-C`를 누르면 해당 폴더의 연결이 해제되고 환경 snapshot이 즉시 폐기되며, 인접한 mount들은 영향을 받지 않고 그대로 유지된다.

```bash
# Terminal 1: work profile 아래에 API repository 연결
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: 동일한 Hub에 web repository 연결
cd ~/work/web && webjjonku up --profile work --name web
```

## 원격 접근 및 격리

Loopback socket은 호스팅된 웹 클라이언트에서 접근할 수 없으므로, `webjjonku`는 세 가지 transport mode를 통해 HTTPS로 Hub를 노출한다. Portal(`--tunnel portal`)을 사용하면 각 profile은 OAuth 2.1 또는 Bearer authentication으로 보호되는 전용 HTTPS origin을 할당받으며, 지정된 hostname은 외부 server 없이도 재시작 이후 계속 유지된다. 자체 domain을 운영하는 팀은 Caddy, Nginx, Fly.io 또는 Cloud Run 뒤에 `webjjonku relay`를 호스팅할 수 있으며, relay mode는 표준 OAuth 또는 Bearer endpoint뿐만 아니라 zero-auth custom connector를 위한 Magic Link URL도 제공한다. Caddy, Nginx 또는 Tailscale Serve가 이미 로컬 서비스에 대한 TLS 종료를 수행하고 있는 경우, subpath를 Hub로 직접 전달하는 것만으로 충분하다.

Profile은 port, credential, 영구 노트, audit log 및 허용된 Git commit 이메일을 격리한다. 상위 directory에 `.webjjonku-profile` 파일을 배치하면 모든 하위 중첩 repository가 적절한 profile을 자동으로 상속할 수 있다. 어떠한 tool이 실행되기 전에도 Hub는 read-only, shell 및 Git push 정책을 강제하며, 파일 접근을 연결된 directory 내부로 제한한다. 민감한 token은 응답이 host를 떠나기 전에 redaction 처리되며, 간결한 activity log는 원래의 terminal tab으로 직접 스트리밍된다. 출력 redaction은 결코 access control을 대체할 수 없으므로, 노출하고자 하는 directory와 환경만 연결해야 한다.

## 도구 및 설치

Hub는 cross-repository 검색, 쓰기 전 검증되는 line-tagged atomic edit, inline language-server diagnostics, Git diff checkpoint, 그리고 장황한 명령 출력이 model context를 포화시키는 것을 방지하는 artifact spilling 등 32개의 엔지니어링 tool을 제공한다. Linux, macOS 및 Windows용 사전 빌드 archive는 [GitHub Releases](https://github.com/gosuda/webjjonku/releases)에서 이용할 수 있다. 소스에서 컴파일하려면 Go 1.27.5 이상을 설치한 후 제한된 read-only session을 시작한다:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## 문서

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **시작 가이드**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt 가이드**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **아키텍처 및 보안**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **도구 및 Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI 및 Relay 레퍼런스**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
