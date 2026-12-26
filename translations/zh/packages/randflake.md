---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID：基于 Sparx64 Block Cipher 的分布式 64 位唯一 ID 生成'
description: 一种分布式 64-bit unique ID generator，结合 30-bit timestamp、17-bit node ID、17-bit local counter 与 Sparx64 ARX block cipher，以生成不可预测的 ID。
language: zh
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

试想这样一种情形：我们需要生成唯一的 64-bit 随机数，且外部各方不应能够预测下一个或上一个数值。

在此情形下，我们可以生成一个 8-byte 的随机值，检查其是否已存在于 database 中，若其具有唯一性，则将其存储。

然而，此方法存在若干缺陷。我们必须将所生成的每一个数值存储于 database 中，以确保唯一性。至少一次前往 database 的 round trip 需求会引发 latency 问题，在 scalability 至关重要的 distributed 环境中尤为如此。

为解决上述问题，我们提出 Randflake ID：一种分布式、分布均匀、不可预测且唯一的随机 ID generator。

## Randflake ID 如何工作？

Randflake ID 受 Snowflake ID 启发，后者是由 X（原 twitter）开发的广泛使用的 k-sorted id 生成机制。

Snowflake ID 利用当前 timestamp、node ID 及 local counter 来生成 identifier。

我们针对随机唯一 ID 的生成进一步扩展了该方法，并引入了新的 secret key 要素。

其核心思想是在既有唯一 ID generator 之上增加一个 block cipher 层，从而使预测数值之间的关联在计算上不可行。

block cipher 是一种基础的密码学函数，用于将固定长度的 plaintext 块转换为等长的 ciphertext 块。该变换由 cryptographic key 控制。block cipher 的显著特征在于其可逆性：它必须是一个一对一（bijective）函数，确保每一个唯一输入均对应于一个唯一输出，反之亦然。该性质对于 decryption 至关重要，使得在施加正确密钥时能够从 ciphertext 恢复原始 plaintext。

通过将 block cipher 用作一对一函数，我们能够保证在给定范围内，每一个唯一输入均会产生对应的唯一输出。

## 结构与设计考量

基于上述基本概念，让我们考察 Randflake ID 如何在实践中实现这些思想。

Randflake ID 的结构包括一个秒级精度的 30-bit unix timestamp、一个 17-bit node identifier、一个 17-bit local counter，以及一个基于 sparx64 算法的 64-bit block cipher。

以下为若干设计决策：

- Google Cloud Platform 中的部分 VM 实例可将时钟同步至 0.2ms 精度以内，但在公网或其他 cloud provider 环境中无法达到此等精度。

- 我们选择了秒级精度，原因在于我们仅能在数毫秒的分辨率内有效同步各 node 之间的时钟。

- 17-bit node identifier 允许在同一时刻存在 131072 个独立的 generator，并可按 per-process、per-core 或 per-thread 的方式进行分配。

- 在高 throughput 系统中，17-bit local counter 可能不足以满足需求。为匹配相应的 throughput，我们可以为单个 process 或 thread 分配多个各自具有不同 node ID 的 generator 协同工作。

- 我们采用 sparx64 作为 64-bit block cipher，这是一种现代轻量级的基于 ARX 的 block cipher。

- Randflake ID 具备内部可追溯性，仅向持有 secret key 的一方揭示其来源 node ID 与 timestamp。

- 其理论最大 throughput 为 17,179,869,184 ID/s，足以满足大多数全球规模应用的需求。

## Randflake ID 生成的伪代码

为进一步阐明 Randflake ID 的生成过程，以下 Python 伪代码提供了一个简化的实现：

```python
import time
import struct
from .sparx64 import Sparx64

# 常量
RANDFLAKE_EPOCH_OFFSET = 1730000000  # 2024 年 10 月 27 日星期日 3:33:20 AM UTC

# 位分配
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 位用于 timestamp（生命周期为 34 年）
RANDFLAKE_NODE_BITS = 17  # 17 位用于 node id（最多 131072 个 node）
RANDFLAKE_SEQUENCE_BITS = 17  # 17 位用于 sequence（最多 131072 个 sequence）

# 导出常量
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

具备 node ID lease 机制的 Randflake 生产就绪实现已在 [GitHub](https://github.com/gosuda/randflake) 上提供。

## 其他考量

在本节中，我们将讨论实现 Randflake ID 时的若干附加考量。

### Node ID 协调

我们建议采用基于 lease 的 node ID 协调机制。

在该方法中，由中央 coordination service 为每一个 generator 分配一个唯一的 node ID。

在 lease 期间，该 node ID 不会被重新分配以确保唯一性，从而降低与 coordination service 频繁通信的需求。

若满足续约条件，持有该 lease 的 generator 可向 coordination service 请求续约该 lease。

续约条件是指续约 lease 所必须满足的一组准则，例如 generator 仍处于活动状态且仍需使用该 node ID。

leaseholder 是该 node ID 范围的当前持有者。

若该 lease 处于有效时间范围内，则被视为有效且未过期。

藉此，我们可将 round trip 次数降至每个 lease 续约周期一次，从而最大限度降低 latency 并提升 distributed system 中的效率。

### 针对故障时钟的缓解措施

lease service 在分配 lease 时必须检查 timestamp 的一致性。所分配的 lease 起始时间必须大于或等于上一份 lease 的起始时间。

若当前 timestamp 小于 lease 起始时间或大于 lease 结束时间，generator 应当拒绝该请求。

当时钟发生回拨时，该流程对于保护所生成 ID 的唯一性至关重要。例如，若时钟回拨，系统可能会分配一份起始时间早于先前已分配 lease 的新 lease，从而可能导致生成重复的 ID。通过拒绝 timestamp 位于既有 lease 期间内的请求，我们可避免此种情形并维持 ID 的唯一性。

### ID 分布的均匀性

![ID 分布直方图](/assets/images/randflake/histogram.png)

根据上述直方图，我们可以观察到所生成的 Randflake ID 分布非常均匀。这表明该 ID 分布可直接用作 sharding key。

## 结论

在本文中，我们介绍了 Randflake，这是一种结合了 Snowflake 与 Sparx64 优势的新型 ID 生成算法。

我们希望本文能为您理解 Randflake 及其实现提供全面的参考。

您可以在 [GitHub](https://github.com/gosuda/randflake) 上获取 Randflake 的完整源代码。

如您有任何疑问或建议，敬请随时联系。我们亦在招募贡献者，以协助改进 Randflake 并将其实现至其他编程语言中。

我们计划发布面向 Randflake 与 Snowflake 的生产就绪 coordination service，并将在 GitHub 上开源。敬请关注后续更新！
