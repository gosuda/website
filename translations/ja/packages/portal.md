---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: local service を外部 network へ中継する end-to-end encrypted open relay'
description: public IP や cloud infrastructure の設定を行うことなく、local server を end-to-end encryption (E2EE) された open relay network を通じて外部インターネットに公開する Portal architecture を解説する。
language: ja
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI と website

Codex、Gemini、Claude code などの AI Code assistant の登場は、website 制作の paradigm を根本的に変革している。過去には数名から数十名による分業を必要とした website の service 提供を、今や一人の創作者が単独で完遂できるようになったのである。これは、web がもはや巨大組織の専有物ではなく、創造的な個人の領域へと進化していることを意味する。

AI は programming の障壁を引き下げ、着想さえあれば誰もが自身の service を直接構築できる時代を切り開いた。しかしながら、依然として web を構築することと世界へ公開することの間には大きな隔たりが存在する。これは技術的限界によるものではなく、現代の web 構造が生み出した人為的な障壁に起因する。

## 中央集権化された web 環境

現代の web 環境は、World Wide Web という名称とは裏腹に極めて中央集権化されている。巨大 platform は public IP と domain 体系を独占し、access 性や利便性を口実として個人の自由な hosting を制限している。

このような構造の中で、大半の創作者は domain と infrastructure の障壁の前で立ち止まることを余儀なくされる。website を制作することは可能であっても、それを世界に公開することができないのである。結果として、個人は巨大 platform の枠組みの中で content を消費するに留まり、自らの着想を直接 hosting し運用する権利を保障されていない。

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) は、まさにこの問題意識から出発している。誰もが自身の computer 上で実行している service を世界と接続できるとしたら、社会はどのように変化するであろうか。Portal は local 環境を web に直接接続し、個人が容易に自身の service を deploy できるようにする。そのために、Portal は以下の特性を備えている。

1. Portal は web の hosting と content 制作を分離する。ここで host はもはや platform 事業者ではなく、個人の content を中継する伝達者としてのみ機能する。content の主体は常に個人であり、Portal は end-to-end encryption された接続を中継するのみであって、個人の data を保存したり統制したりしない。これはすなわち、service の所有権と報酬構造が完全に創作者に帰属することを意味する。

2. Portal は誰もが容易に使用できる。application 開発者が Portal に deploy するために、別途複雑な cloud 設定や server infrastructure の知識を必要としない。SDK を import し、数行の code を追加するだけで、自身の local server が即座に世界中どこからでも access 可能な public service へと拡張される。

3. Portal は完全な open source project であり、特定の中央 server や管理者によって統制されない。public IP を保有する者であれば誰でも Portal instance を直接 deploy し、他の創作者の content を中継することを許可できる。創作者は自らが信頼する Portal を自由に選択することも、自身の Portal node を直接運用することも可能である。

## YouTube と web

現代 web の中央集権化を考察する際、YouTube は重要な示唆を与える。かつて放送産業は、content の制作と流通の双方を独占する中央集権 model であった。しかしながら、YouTube は content 制作という領域を個人に開放することにより、数百万人の創作者が参加する前例のない規模の ecosystem を形成した。誰もが camera 一台で放送局となり得る時代が到来し、content の多様性、速度、および規模の面で、既存の放送体系は YouTube に追随できなくなったのである。

Portal は、このような革命を web hosting の領域へと拡張する。巨大 cloud と platform が独占していた「世界へ公開する権限」を個人へと取り戻すことにより、web の創作と deploy を完全に自由なものへと変革する。