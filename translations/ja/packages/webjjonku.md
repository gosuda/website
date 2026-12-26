---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Web AI Client 向けローカル MCP Hub'
description: 単一の永続的な endpoint を介してローカル repository および shell environment を Gemini Web、ChatGPT Web、および HTTP MCP client に接続する Go MCP server (gosuda.org/webjjonku)。
language: ja
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web および ChatGPT Web は、単一かつ安定した HTTPS endpoint を想定している。ローカル環境におけるソフトウェア開発作業が単一の場所に留まることは稀であり、エンジニアは repository、branch、および shell environment を絶えず行き来する。大半のローカル Model Context Protocol (MCP) tool では、作業対象が移るたびに codebase ごとに個別の server を立ち上げるか、connector の再設定を繰り返すことが強いられる。`gosuda.org/webjjonku` は、永続的な server を個々のプロジェクト directory から分離する単一の Go binary によって、この摩擦を解消する。browser automation は一切不要である。

各 profile（`work`、`personal`、または `default`）は、MCP client に一度だけ登録される単一の background Hub を実行する。任意の terminal tab において、`webjjonku up` はローカル IPC を介してカレント directory を接続し、その周辺 shell environment（`direnv`、`mise`、`AWS_PROFILE`、および同様のローカル設定）の in-memory snapshot を送信する。複数の repository は、`api/` や `web/` のような directory alias を通じて単一の endpoint を共有できる。別個の chat は、独立したプロジェクト選択とオプションの detached Git worktree を保持する。`Ctrl-C` を押下すると、隣接する mount には一切影響を与えることなく、当該フォルダが切断され、その environment snapshot は直ちに破棄される。

```bash
# Terminal 1: work profile 配下に API repository を接続する
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: 同一の Hub に web repository を接続する
cd ~/work/web && webjjonku up --profile work --name web
```

## リモートアクセスと分離

loopback socket はホストされた Web client から到達不能であるため、`webjjonku` は 3 つの transport mode を通じて HTTPS 経由で Hub を公開する。Portal（`--tunnel portal`）では、各 profile は OAuth 2.1 または Bearer authentication によって保護された専用の HTTPS origin を受け取り、割り当てられた hostname は外部 server を必要とせず再起動後も維持される。独自ドメインを運用するチームは、Caddy、Nginx、Fly.io、または Cloud Run の背後で `webjjonku relay` をホストできる。relay mode は、標準の OAuth または Bearer endpoint に加えて、zero-auth custom connector 向けの Magic Link URL も提供する。Caddy、Nginx、または Tailscale Serve がすでにローカルサービスの TLS を終端している環境では、subpath を Hub に直接転送するだけで十分である。

profile は、port、credential、永続的な note、audit log、および許可された Git commit email を分離する。親 directory に `.webjjonku-profile` ファイルを配置することで、ネストされたすべての repository が適切な profile を自動的に継承する。いかなる tool が実行される前にも、Hub はファイルアクセスを接続された directory に制限しつつ、read-only、shell、および Git push の policy を強制する。機密 token は response がホストを離れる前に redaction され、簡潔な activity log は送信元の terminal tab へ直接ストリーミングされる。出力の redaction は access control の代替とはなり得ないため、公開を意図する directory および environment のみを接続すること。

## Tools とインストール

Hub は 32 個のエンジニアリング tool を公開する。具体的には、cross-repository search、書き込み前に検証される line-tagged atomic edit、インライン language-server diagnostics、Git diff checkpoint、および冗長なコマンド出力による model context の飽和を防ぐ artifact spilling である。Linux、macOS、および Windows 向けの事前ビルド済みアーカイブは、[GitHub Releases](https://github.com/gosuda/webjjonku/releases) で入手できる。ソースからコンパイルする場合は、Go 1.27.5 以降をインストールし、制限された read-only session を起動する。

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## ドキュメント

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Getting Started**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt Guide**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architecture and Security**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools and Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI and Relay Reference**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
