---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: 分散型 Public Relay を介して Localhost Service を公開する'
description: account や binary のインストールを必要とせず、multi-relay で permissionless な Portal tunnel を通じて、単一の curl command で local の HTTP service を public internet に公開します。
language: ja
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal と Tunnel

私たちは AI を用いてどこででもプログラムを作成することができます。
しかしながら、どれほど優れたプログラムであっても、通常は自身のコンピュータ上、すなわち localhost の内部にのみ存在します。
![vibecon](/assets/images/portal/vibecon.webp)

それを外部の世界へ公開するためには、通常、router の設定、firewall rule、public IP の設定、tunnel の構成といった煩雑な手順を経なければなりません。

もしこれらすべてが、たった一行の command で解決できるとしたらどうでしょうか。

Portal の tunnel を使用すれば、わずか一つの command で local のプログラムを public service へと変えることができます。

## localhost を公開する

1. まず、local でプログラムを実行します。

2. 次に、必要なのはこの一行のみです:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. application が外部からアクセス可能になったことを確認します:
   - {app name}.portal.gosuda.org

## Multi-tenancy

Portal は単一の service ではなく、開かれた network として設計されています。誰もが portal relay を運用することができ、冗長性や地理的分散を目的として、単一の application を複数の portal に同時に接続することができます。

```bash
# 複数の portal relay に同時に公開する
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

現在稼働中の public portal の一覧は、Portal List application(これ自体も Portal network 上でホストされています)で管理されています:
https://portal-list.portal.gosuda.org/

これは、特定の provider や infrastructure に依存しない、真に permissionless な公開環境を体現するものです。

## 他の Service との比較

ngrok や cloudflared のような tool は、local service を public internet に公開するために広く利用されています。  
しかしながら、Portal は設計哲学および利用モデルの両面において、これらとは根本的に異なります。

ngrok および cloudflared は、中央集権型の SaaS ベース tunneling service です。  
これらは利用を開始する前に account 作成、token 発行、binary のインストールおよび設定を必要とし、利用者は不可避的に service policy や料金モデルに従うことになります。

これに対して、Portal Tunnel は次のような特徴を備えています:

- インストール不要で一行の command により実行可能
- account や token 不要で即座に公開可能
- 誰もが relay を運用可能
- 単一の application を複数の portal へ同時に接続可能
- 特定の vendor に依存しない純粋な network architecture

これらの特性により、Portal Tunnel は従来の tunneling service とはまったく異なるカテゴリに位置付けられます。
