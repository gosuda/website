---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Sparx64 Block Cipher를 활용한 분산 64비트 고유 ID 생성'
description: 예측 불가능한 ID를 생성하기 위해 30비트 timestamp, 17비트 node ID, 17비트 local counter와 Sparx64 ARX block cipher를 결합한 분산 64비트 고유 ID 생성기이다.
language: ko
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

고유한 64비트 난수를 생성해야 하며, 외부 주체가 다음 또는 이전 숫자를 예측할 수 없어야 하는 상황을 가정해 보자.

이 경우 8바이트 난수 값을 생성하고, 해당 값이 database에 이미 존재하는지 확인한 뒤, 고유한 경우에만 저장하는 방식을 사용할 수 있다.

그러나 이러한 방법에는 여러 가지 단점이 존재한다. 고유성을 보장하기 위해 생성된 모든 숫자를 database에 저장해야 한다. 또한 database로의 최소 한 번의 round trip이 요구된다는 점은, 특히 scalability가 핵심적인 분산 환경에서 latency 문제를 야기한다.

이러한 문제를 해결하기 위해, 분산형이며 균일하고 예측 불가능한 고유 난수 ID 생성기인 Randflake ID를 소개한다.

## Randflake ID는 어떻게 작동하는가?

Randflake ID는 X(구 twitter)에서 개발하여 널리 사용되는 k-sorted ID 생성 메커니즘인 Snowflake ID에서 영감을 받았다.

Snowflake ID는 현재 timestamp, node ID, 그리고 local counter를 사용하여 식별자를 생성한다.

본 접근 방식에서는 난수 기반 고유 ID 생성을 위해 이를 한층 확장하고, 새로운 secret key 요소를 추가하였다.

핵심 아이디어는 숫자 간의 관계를 예측하기 어렵게 만들기 위해 기존의 고유 ID 생성기에 block cipher 계층을 추가하는 것이다.

block cipher는 고정 길이의 plaintext 블록을 동일한 길이의 ciphertext 블록으로 변환하는 기본적인 암호학적 함수이다. 이러한 변환은 cryptographic key에 의해 제어된다. block cipher의 두드러진 특징은 가역성이다. 즉, 각 고유한 입력이 고유한 출력에 대응하고 그 역도 성립하도록 보장하는 일대일(bijective) 함수여야 한다. 이 속성은 복호화에 있어 필수적이며, 올바른 key가 적용되었을 때 ciphertext로부터 원래의 plaintext를 복원할 수 있게 해 준다.

block cipher를 일대일 함수로 활용함으로써, 정의된 범위 내에서 각 고유한 입력이 이에 대응하는 고유한 출력을 생성함을 보장할 수 있다.

## 구조 및 설계 고려 사항

이러한 기본 개념을 바탕으로, Randflake ID가 실제로 이 아이디어들을 어떻게 구현하는지 살펴보자.

Randflake ID 구조는 초 단위 정밀도의 30비트 unix timestamp, 17비트 node 식별자, 17비트 local counter, 그리고 sparx64 알고리즘 기반의 64비트 block cipher로 구성된다.

주요 설계 결정 사항은 다음과 같다.

- Google Cloud Platform의 일부 VM 인스턴스는 0.2ms 정밀도 이내로 clock을 동기화할 수 있으나, 이러한 수준의 정확도는 public internet이나 다른 cloud provider에서는 이용할 수 없다.

- node 간 clock을 수 밀리초 해상도 이내로만 효과적으로 동기화할 수 있기 때문에 초 단위 정밀도를 선택하였다.

- 17비트 node 식별자는 동일한 시점에 131072개의 개별 생성기를 허용하며, 이는 per-process, per-core, per-thread 방식으로 할당할 수 있다.

- 높은 throughput이 요구되는 시스템에서는 17비트 local counter가 불충분할 수 있다. throughput을 맞추기 위해 각기 다른 node ID를 가진 여러 생성기를 단일 process 또는 thread에서 동작하도록 할당할 수 있다.

- 64비트 block cipher로는 현대적인 경량 ARX 기반 block cipher인 sparx64를 채택하였다.

- Randflake ID는 내부 추적 가능성(internal traceability)을 제공하며, secret key를 보유한 주체에게만 해당 ID가 생성된 node ID와 timestamp를 공개한다.

- 이론상 최대 throughput은 초당 17,179,869,184 ID이며, 이는 대부분의 글로벌 규모 애플리케이션에 충분한 수준이다.

## Randflake ID 생성의 Pseudocode

Randflake ID 생성 과정을 보다 명확히 설명하기 위해, 다음의 Python pseudocode로 단순화된 구현을 제시한다.

```python
import time
import struct
from .sparx64 import Sparx64

# 상수
RANDFLAKE_EPOCH_OFFSET = 1730000000  # 2024년 10월 27일 일요일 오전 3:33:20 UTC

# 비트 할당
RANDFLAKE_TIMESTAMP_BITS = 30  # timestamp용 30비트 (34년의 수명)
RANDFLAKE_NODE_BITS = 17  # node id용 17비트 (최대 131072개 node)
RANDFLAKE_SEQUENCE_BITS = 17  # sequence용 17비트 (최대 131072개 sequence)

# 파생 상수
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

node ID lease 메커니즘을 갖춘 프로덕션 수준의 Randflake 구현체는 [GitHub](https://github.com/gosuda/randflake)에서 확인할 수 있다.

## 기타 고려 사항

이 섹션에서는 Randflake ID 구현 시 추가로 고려해야 할 사항들을 논의한다.

### Node ID coordination

lease 기반의 node ID coordination을 권장한다.

이 접근 방식에서는 중앙 coordination service가 각 생성기에 고유한 node ID를 할당한다.

해당 node ID는 고유성을 보장하기 위해 lease 기간 동안 재할당되지 않으며, 이를 통해 coordination service와의 빈번한 통신 필요성을 줄인다.

lease를 보유한 생성기는 갱신 조건이 충족될 경우 coordination service에 lease 갱신을 요청할 수 있다.

갱신 조건이란 생성기가 여전히 활성 상태이고 해당 node ID를 필요로 하는 등 lease 갱신을 위해 충족되어야 하는 일련의 기준을 의미한다.

leaseholder는 node ID 범위의 현재 보유자이다.

lease는 유효 기간 내에 있는 경우 활성 상태이며 만료되지 않은 것으로 간주된다.

이러한 방식을 통해 round trip을 lease 갱신 기간당 한 번으로 줄일 수 있으며, 분산 시스템에서 latency를 최소화하고 효율성을 향상시킬 수 있다.

### 오류 clock에 대한 완화 방안

lease service는 lease를 할당할 때 timestamp의 일관성을 반드시 확인해야 한다. 할당되는 lease 시작 시간은 마지막 lease 시작 시간보다 크거나 같아야 한다.

생성기는 현재 timestamp가 lease 시작 시간보다 작거나 lease 종료 시간보다 큰 경우 요청을 거부해야 한다.

이 절차는 clock이 과거로 점프할 때 생성되는 ID의 고유성을 보호하는 데 중요하다. 예를 들어, clock이 과거로 점프하면 이전에 할당된 lease보다 더 이른 시작 시간으로 새로운 lease가 할당될 수 있으며, 이는 잠재적으로 중복 ID 생성을 초래할 수 있다. 기존 lease 기간 내의 timestamp를 가진 요청을 거부함으로써 이러한 시나리오를 방지하고 ID의 고유성을 유지할 수 있다.

### ID 분포의 균일성

![ID 분포 히스토그램](/assets/images/randflake/histogram.png)

위의 히스토그램에 기반하면, 생성된 Randflake ID의 분포가 매우 균일함을 확인할 수 있다. 이는 해당 ID 분포를 sharding key로 직접 사용할 수 있음을 시사한다.

## 결론

본 글에서는 Snowflake와 Sparx64의 장점을 결합한 새로운 ID 생성 알고리즘인 Randflake를 소개하였다.

본 글이 Randflake와 그 구현에 대한 포괄적인 이해를 제공하였기를 바란다.

Randflake의 전체 source code는 [GitHub](https://github.com/gosuda/randflake)에서 확인할 수 있다.

질문이나 제안 사항이 있는 경우 언제든지 연락하기를 바란다. 또한 Randflake를 개선하고 다른 프로그래밍 언어로 구현하는 데 도움을 줄 기여자도 찾고 있다.

Randflake 및 Snowflake를 위한 프로덕션 수준의 coordination service를 공개할 예정이며, 이는 GitHub에 오픈 소스로 공개될 것이다. 향후 업데이트에 많은 관심을 바란다.
