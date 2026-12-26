---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: Multi-Relay Binding と標準 net.Listener に基づく軽量 Portal Go SDK'
description: Go 標準の net.Listener interface と複数 relay への同時 binding、end-to-end encryption (E2EE)、および自動 session 復旧をサポートする軽量 Portal client および CLI です。
language: ja
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

先般 [Portal](https://github.com/gosuda/portal) をご紹介した際、私たちは現代の Web が抱える問題について論じました。AI coding tool の登場によって誰もが Website を構築できるようになった一方で、それを実際に世界へ公開する作業は、依然として巨大 platform や cloud の独占領域に留まっています。Portal は Web の hosting と content 制作を分離し、個人の local service を end-to-end encryption が施された relay を通じて全世界へと接続することで、公開する権限を再び個人へと取り戻すプロジェクトです。

## Portalite を発表します

本日、私は [Portalite](https://github.com/gosuda/portalite) を発表いたします。Portalite は **最小限の依存関係で構築された超軽量 Portal client であり Go SDK** です。

Portal が「Web をどのように変革するか」という哲学であるとすれば、Portalite はその哲学を開発者の application へ結び付ける最も薄い接着剤です。開発者は複雑な cloud 設定や deploy pipeline を必要とせず、SDK を import して数行のコードを追加するだけで、自身の application に Portal の ingress を組み込むことができます。application が実行された瞬間、local 環境でのみ稼働していた server は、インターネット上のどこからでもアクセス可能な public service となります。

## 1. 二行のコードで完結する Public Ingress

Portalite は Go の標準 interface である [`net.Listener`](https://pkg.go.dev/net#Listener) をサポートしています。既存の Web framework や server コードの listener を差し替えるだけで、即座に動作します。

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config:** port forwarding、固定 IP、firewall の inbound rule 設定は一切不要です。
- **標準互換:** `http.Server`、`grpc.Server`、Gin、Echo、Chi など、標準の `net.Listener` を使用するすべての Go library と 100% 互換性があります。

## 2. 核心機能: Multi-Relay Binding

大半の tunneling tool は単一の endpoint に依存しているため、relay server が停止すると service も同時に切断されます。**Portalite は複数の relay server に同時に接続して動作します。**

- **無停止の障害隔離 (Failover):** 複数の relay のうち一部が停止したり network 遅延が発生したりしても、稼働している残りの relay が同一の仮想 listener を通じて traffic を継続的に受け入れます。
- **Single Point of Failure (SPOF) の排除:** すべての relay session が同時に切断されない限り、application の `Accept()` loop が中断されることはありません。
- **End-to-End Encryption (E2EE):** traffic は暗号化された状態で中継されるため、relay server がデータを盗み見たり改ざんしたりすることはできません。
- **自動再接続および Self-Healing**: 一時的な network 切断や relay の再起動が発生した際にも、background で session と token を自動的に再ネゴシエーションし、接続を復旧します。

## 3. CLI command 一行で即座に利用可能

Go コードではない場合や迅速な test が必要な場合は、CLI に port 番号を渡すだけで利用できます。

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

command を実行した直後に複数の relay URL が発行され、即座に外部からアクセス可能な状態となります。

## 4. 軽量でありながら強力な機能

- **最小限の依存関係:** third-party の依存関係を削減しているため、binary が軽量であり build も高速です。
- **TLS および UDP のサポート:** HTTP や gRPC といった TLS traffic はもちろん、QUIC datagram backhaul を通じて game server などの UDP service も容易に公開することができます。

## はじめる

- GitHub repository: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Go package: `go get gosuda.org/portalite`
