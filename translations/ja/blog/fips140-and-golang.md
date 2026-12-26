---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Go 標準暗号化ライブラリの FIPS 140-2 および FIPS 140-3 実装構造
description: 外部 C OpenSSL Provider 連携の限界を分析し、BoringCrypto (FIPS 140-2) から native Go 標準 crypto package の FIPS 140-3 mode、Fail-Fast 検証、Hedged ECDSA、DRBG の構造までを解説します。
language: ja
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 ( Federal Information Processing Standard Publication 140 )

**FIPS 140** は、米国 NIST が制定した暗号モジュールセキュリティ認証標準です。この標準は、特定の暗号モジュールや library が NIST の定義したセキュリティ要件を満たしているか否かを評価します。したがって、FIPS 140 認証を通過したということは、該当モジュールが **公式に信頼し得るセキュリティ性能** を備えていることを意味し、金融、医療、国防などのセキュリティが極めて重要な分野で使用可能であることを示します。

FIPS 140 は 1994 年に最初制定された後、2001 年に FIPS 140-2 へ、2019 年には FIPS 140-3 へと改定されました。現在においても、多くの system や application において FIPS 140-2 または FIPS 140-3 認証が要求されています。

## FIPS 140 とプログラミング言語

このような理由から、FIPS 140 認証を取得した暗号モジュールは、様々なプログラミング言語や環境において事実上の標準のように利用されています。代表例として OpenSSL、BoringSSL、LibreSSL、NSS などが挙げられ、これらはセキュリティが重視される application において最も広く活用されているモジュールです。

大半の FIPS 140 認証モジュールは C または C++ で記述されています。そのため、PHP、Python、JavaScript などの言語では、これらのモジュールを直接利用するのではなく、外部 Provider モジュールを通じて連携する方式で FIPS 環境を構成します。しかしながら、この種の approach にはいくつかの限界が存在します。

- **バージョン不一致の問題**

  FIPS 140 認証は特定のバージョンに対してのみ付与されます。したがって、最新バージョンのモジュールを使用するためには再度認証プロセスを経る必要があり、この過程において、application が使用するモジュールと FIPS 認証モジュールとの間にバージョンの不一致が生じる可能性があります。もし認可されていないバージョンを使用した場合、該当環境はもはや FIPS 認証環境とはみなされなくなります。

- **動的 loading と性能低下**

  大半の言語は、FIPS 140 認証モジュールを動的 library の形式でロードして使用します。この方式は初期化および実行過程において性能低下を招く可能性があり、runtime 中に問題が発生した場合には、application 全体の安定性に直接的な影響を及ぼすリスクがあります。

- **セキュリティ脆弱性**

  前述の通り、OpenSSL Provider のように外部モジュールを連携させる構造では、該当モジュールのセキュリティ脆弱性が application へ直接伝播する危険性があります。さらに、application と外部モジュールとの間の通信層自体が追加の attack surface となり、これを保護するための別個のセキュリティ層が必要となります。これは複雑性を増大させ、予期せぬ脆弱性を引き起こす要因となります。

## FIPS 140 と Golang

このような理由から、Golang は異なる戦略を採用しました。Go は FIPS 140 認証を外部 tool に依存することなく、公式の暗号化 library において直接サポートする方式を選択しました。これにより、開発者は別個の Provider をインストールしたり設定したりする必要なく、標準の `crypto` package をそのまま使用しながら FIPS 認証 mode (`GOFIPS=1`) を有効化するだけで済みます。この過程で外部モジュールとの通信境界が排除されることでセキュリティが強化され、静的 compile された単一 binary を deploy するだけで完結するため、運用も単純化されます。

### FIPS 140-2 と Golang

これを実現するため、Golang は BoringSSL から派生した BoringCrypto モジュールを Go runtime に組み込むことで FIPS 140-2 認証を取得しました。BoringCrypto は Go 1.19 以降の特定の distribution において有効化でき、これによって Go application は外部モジュールを別途必要とせずに FIPS 140-2 認証環境を構成することが可能となりました。

ただし、BoringCrypto は OpenSSL ベースであるため、依然として C 言語への依存が存在します。したがって、Go application が完全に独立した binary として build されることはなく、必要な C library を併せて deploy しなければならないという制約が存在していました。

### FIPS 140-3 と Golang

Go team はこれらの限界を克服すべく、既存の Go 標準 `crypto` library を FIPS 140-3 規格に適合するよう改良しました。この改良されたモジュールは Go 1.21 から実験的に提供が開始され、現在 NIST による FIPS 140-3 認証審査が進行中です。
[NIST FIPS 140-3 審査進行中のモジュール一覧](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

これは Go 暗号化 library の成熟度を示すものであり、これによって Go は完全に独立した単一 binary として FIPS 140-3 認証環境を提供できるようになりました。

さらに Go team は、単に FIPS 140-3 標準を満たすことに留まらず、独自にセキュリティを強化しています。

- **Fail Fast**

  Go の FIPS mode は Fail Fast セキュリティモデルを適用しており、非認証の algorithm を呼び出すと panic によって即座に実行を中断します。これは他言語の Provider ベースモデルが fallback の余地を残しているのとは対照的に、セキュリティおよびコンプライアンスの観点からより厳格かつ明確な保証を提供します。

- **Hedged Signature**

  FIPS 140-3 標準では ECDSA 署名において RFC6979 方式を推奨しています。しかしながら Go はこれに加えて Hedged 方式を導入することで、署名過程で発生し得る side-channel attack に対してより強固な耐性を備えています。

- **強化された乱数生成器**

  Go の乱数生成器は、user space の DRBG (Deterministic Random Bit Generator) を使用しつつも、OS kernel に対する entropy を追加で注入することで、user space のみならず kernel space においても高品質な乱数を生成します。これにより、乱数生成器のセキュリティを一層強化しています。
