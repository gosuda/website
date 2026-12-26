---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Sparx64 block cipher を用いた分散 64-bit unique ID 生成'
description: 予測不可能な ID を実現するため、30-bit timestamp、17-bit node ID、17-bit local counter、および Sparx64 ARX block cipher を組み合わせた分散 64-bit unique ID generator。
language: ja
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

一意な 64-bit 乱数を生成する必要があり、かつ外部の当事者が次または前の数値を予測できてはならない状況を考える。

この場合、8-byte のランダムな値を生成し、それが database に既に存在するかどうかを確認したうえで、一意であれば保存する方法が考えられる。

しかし、この手法にはいくつかの欠点がある。一意性を保証するためには、生成されたすべての数値を database に保存しなければならない。database との少なくとも 1 回の round trip が必要となるため、とりわけ scalability が極めて重要となる分散環境において latency の問題を引き起こす。

これらの問題を解決するため、分散型かつ一様で予測不可能、そして一意なランダム ID generator である Randflake ID を紹介する。

## Randflake ID の仕組み

Randflake ID は、X（旧 Twitter）によって開発され広く利用されている k-sorted ID 生成機構である Snowflake ID から着想を得ている。

Snowflake ID は、現在の timestamp、node ID、および local counter を用いて識別子を生成する。

我々はこのアプローチをランダムな unique ID 生成に向けてさらに拡張し、新たに secret key の要素を追加した。

中核となる着想は、既存の unique ID generator に block cipher 層を追加することで、数値間の関係を予測することを計算量的に困難にすることである。

block cipher とは、固定長の plaintext のブロックを同じ長さの ciphertext のブロックに変換する基本的な暗号関数である。この変換は暗号鍵によって制御される。block cipher の際立った特徴はその可逆性にある。すなわち、1対1（全単射）関数でなければならず、各一意な入力が一意な出力に対応し、その逆も成り立つことが保証される。この性質は decryption にとって不可欠であり、正しい鍵を適用することで ciphertext から元の plaintext を復元することを可能にする。

block cipher を 1対1 関数として採用することにより、定義された範囲内において各一意な入力が対応する一意な出力を生成することを保証できる。

## 構造と設計上の考慮事項

これらの基本概念を踏まえ、Randflake ID がこれらの着想を実際にどのように実装しているかを検討する。

Randflake ID の構造は、秒精度の 30-bit unix timestamp、17-bit の node identifier、17-bit の local counter、および sparx64 algorithm に基づく 64-bit block cipher から構成される。

以下に主な設計上の決定事項を示す。

- Google Cloud Platform の一部の VM instance は 0.2ms 以内の精度で clock を同期できるが、その水準の精度は公衆インターネットや他の cloud provider では利用できない。

- node 間の clock を効果的に同期できるのは数ミリ秒の分解能にとどまるため、秒精度を選択した。

- 17-bit の node identifier により、同一時点で 131072 個の個別 generator を使用でき、process ごと、core ごと、または thread ごとに割り当てることができる。

- 高 throughput システムでは、17-bit の local counter では不十分な場合がある。その throughput に適合させるため、それぞれ異なる node ID を持つ複数の generator を単一の process または thread 内で動作させることができる。

- 64-bit block cipher として、現代的な軽量 ARX-based block cipher である sparx64 を採用した。

- Randflake ID は内部的な traceability を提供し、secret key を保持する者に対してのみ生成元の node ID と timestamp を明らかにする。

- 理論上の最大 throughput は 17,179,869,184 ID/s であり、ほとんどの global scale application にとって十分である。

## Randflake ID 生成の pseudocode

Randflake ID の生成プロセスをさらに具体的に示すため、以下の Python pseudocode に簡略化された実装を提示する。

```python
import time
import struct
from .sparx64 import Sparx64

# 定数
RANDFLAKE_EPOCH_OFFSET = 1730000000  # 2024年10月27日日曜日 3:33:20 AM UTC

# bit 割り当て
RANDFLAKE_TIMESTAMP_BITS = 30  # timestamp 用 30 bit（寿命 34 年）
RANDFLAKE_NODE_BITS = 17  # node id 用 17 bit（最大 131072 node）
RANDFLAKE_SEQUENCE_BITS = 17  # sequence 用 17 bit（最大 131072 sequence）

# 派生定数
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

node ID lease 機構を備えた本番環境向けの Randflake の実装は、[GitHub](https://github.com/gosuda/randflake) で公開されている。

## その他の考慮事項

本節では、Randflake ID を実装する際の追加的な考慮事項について論じる。

### Node ID coordination

我々は lease-based な node ID coordination を提案する。

この手法では、中央の coordination service が各 generator に一意の node ID を割り当てる。

この node ID は一意性を保証するため lease 期間中は再割り当てされず、coordination service との頻繁な通信の必要性を低減する。

lease を保持する generator は、更新条件が満たされている場合に coordination service に対して lease の更新を要求できる。

更新条件とは、generator が引き続き稼働しており node ID を必要としていることなど、lease を更新するために満たされるべき一連の基準を指す。

leaseholder とは、現在 node ID 範囲を保持している主体である。

lease はその有効期間内にある場合、有効かつ未期限切れであるとみなされる。

これにより、round trip を lease 更新期間あたり 1 回に削減でき、分散システムにおける latency を最小化し効率を向上させることができる。

### 異常な clock への対策

lease service は、lease を割り当てる際に timestamp の整合性を検証しなければならない。割り当てられる lease 開始時刻は、直前の lease 開始時刻以上である必要がある。

generator は、現在の timestamp が lease 開始時刻未満であるか、または lease 終了時刻を超えている場合、要求を拒否すべきである。

この手順は、clock が逆行した際に生成される ID の一意性を保護する上で重要である。例えば、clock が逆行すると、過去に割り当てられた lease よりも早い開始時刻を持つ新しい lease が割り当てられる可能性があり、重複した ID が生成される恐れがある。既存の lease 期間内の timestamp を持つ要求を拒否することにより、この事態を防ぎ ID の一意性を維持する。

### ID 分布の一様性

![ID 分布のヒストグラム](/assets/images/randflake/histogram.png)

上記のヒストグラムから、生成された Randflake ID の分布が極めて一様であることが確認できる。このことは、ID 分布をそのまま sharding key として使用できることを示唆している。

## 結論

本稿では、Snowflake と Sparx64 の利点を組み合わせた新しい ID 生成 algorithm である Randflake を紹介した。

本稿が、Randflake およびその実装に関する包括的な理解の一助となれば幸いである。

Randflake の完全な source code は、[GitHub](https://github.com/gosuda/randflake) で確認できる。

ご質問やご提案がある場合は、遠慮なくご連絡いただきたい。また、Randflake の改善や他のプログラミング言語への実装に協力する contributor も募集している。

現在、Randflake および Snowflake 向けの本番環境対応 coordination service を公開する計画であり、GitHub 上で open-source として提供される予定である。今後の更新を注視されたい。
