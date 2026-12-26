---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Go를 위한 Zero-Allocation, Order-Preserving Byte-Key Encoding'
description: 독립적인 ASC/DESC 정렬, NULL 배치 태그, 그리고 prefix-scan 경계를 갖추어 복합 튜플을 memcmp 순서의 바이트 키로 인코딩하는 Zero-Allocation Go 라이브러리입니다.
language: ko
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

LSM-tree 또는 B-tree 기반의 key-value store와 데이터베이스 index를 구현할 때, 복합 필드를 단일 바이트 키로 결합해야 하는 경우가 많습니다.

JSON 또는 Protocol Buffers와 같은 표준 serialization 포맷은 직렬화된 바이트 출력이 unsigned bytewise 비교(`bytes.Compare` 또는 `memcmp`)에서 요구하는 자연스러운 정렬 순서를 보존하지 않으므로 이러한 목적에 맞게 설계되지 않았습니다.

Schottky는 다중 타입 복합 tuple을 order-preserving byte key로 인코딩하도록 설계된 Go 라이브러리입니다.

```bash
go get gosuda.org/schottky@latest
```

### Serialization vs. Sort Keys

올바른 bytewise 정렬을 보장하려면 다음과 같은 몇 가지 저수준 데이터 표현 세부 사항을 해결해야 합니다.

- **Integers**: 표준 two's complement big-endian 인코딩은 최상위 부호 비트로 인해 자연스러운 정렬 순서를 훼손합니다. 올바른 unsigned 바이트 비교를 위해서는 부호 비트를 반전해야 합니다.
- **Floating-point numbers**: 부호 비트 조정, 음수 값에 대한 정렬 순서 반전, 그리고 `NaN` 및 `-0`에 대한 일관된 처리가 필요합니다.
- **Variable-length strings and byte slices**: prefix 정렬 순서를 훼손하지 않으면서 필드 경계를 보존해야 합니다.
- **Composite key requirements**: 필드별 독립적인 ASC/DESC 정렬, 분리된 NULLS FIRST/LAST 규칙, 엄격한 lexicographical precedence(선행 필드가 순서를 결정), 그리고 prefix scanning과의 호환성을 지원해야 합니다.

Schottky는 presence tag와 방향성을 적용하기 전에 각 값을 canonical payload로 변환합니다. DESC 필드의 경우 ASC payload의 각 바이트는 비트 단위로 반전(`^b`)됩니다. NULL 배치는 전용 presence tag를 통해 처리되며 정렬 방향과 독립적으로 동작합니다.

### Basic Usage

다음 예제는 Account ID(`ASC, NULLS LAST`)와 Name(`DESC, NULLS FIRST`)으로 구성된 복합 키를 생성합니다:

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky는 다음과 같은 네 가지 명시적 정렬 순서 구성을 제공합니다.

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

NULL 위치는 절대 암시적으로 추론되지 않습니다. 유효하지 않은 `Order` 값이 전달되면 builder는 `ErrInvalidOrder`를 기록하며, 이는 `Key()` 또는 `Err()`를 호출할 때 반환됩니다.

### Prefix Scanning and Range Bounds

Schottky 복합 키에는 global header, field count metadata, type tag 또는 trailer가 포함되지 않습니다. schema가 사전에 알려져 있다고 가정하고, 필드 인코딩이 단순히 연결됩니다.

이러한 레이아웃으로 인해 선행 필드의 인코딩된 바이트는 range scan을 위한 유효한 prefix를 형성합니다. 위 예제에서 `accountPrefix`는 `Account ID == 42`인 모든 레코드를 스캔하는 prefix filter로 직접 사용할 수 있습니다.

반열린 구간 `[prefix, upper)` range scan의 exclusive upper bound를 계산하려면 `PrefixUpperBound`를 사용합니다:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // 반열린 구간 [accountPrefix, upper) range scan
} else {
        // 경계가 없는 열린 구간 range scan
}
```

_참고: `Builder.Len()`은 명확한 필드 경계에서 측정해야 합니다. 필드의 내부 바이트 스트림 내부를 슬라이싱하면 유효하지 않은 prefix가 생성됩니다._

### Zero-Allocation and Buffer Management

키 생성은 데이터베이스의 핵심 경로에서 빈번하게 실행됩니다. heap allocation과 버퍼 크기 조정 오버헤드를 제거하기 위해 `Builder`는 호출자가 제공한 slice의 용량 내에서만 엄격하게 동작하며 내부적으로 재할당하지 않습니다.

버퍼 용량이 부족할 경우 부분 바이트를 기록하지 않고 `ErrShortBuffer`를 기록합니다. 필드 쓰기는 atomic하게 수행되며, 처음 발생한 오류는 `Key()` 또는 `Err()`를 통해 확인될 때까지 보존됩니다. 사전에 충분한 용량을 제공하면 zero-allocation 인코딩이 보장됩니다.

버퍼 크기는 `EncodedBytesSize`, `EncodedStringSize`, `EncodedDecimalSize`와 같은 helper function 또는 고정 크기 상수를 사용하여 사전에 계산할 수 있습니다. 반환된 키는 제공된 버퍼를 직접 참조하므로 메모리 생명주기 관리는 호출자의 책임입니다.

`Decoder`는 대칭적으로 동작합니다. 즉, 입력 키에서 직접 참조하고, 가변 길이 필드에 대해 호출자가 제공한 대상 버퍼를 요구하며, 후행 바이트나 schema 불일치를 감지하기 위해 `Remaining() == 0`을 제공합니다.

### Supported Data Types

- **Integers**: Signed 및 Unsigned(8-bit ~ 64-bit), `Int128`
- **Floating-Point & Numerics**: `Float32`, `Float64`, Decimal Text
- **Basic Types**: Binary String, Byte Slice, Boolean, Enum Rank
- **Date & Time**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Network & Identifiers**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Composite Structures**: Nested Tuples, Ranges, 그리고 원시 구조적 인코딩(raw structural encodings)
- **Collation**: Unicode Collation Keys 및 외부 canonical token

SQL 타입 매핑은 PostgreSQL 18 B-tree 정렬 규칙에 맞추어져 있습니다. 데이터베이스 catalog 또는 내부 엔진 상태에 의존하는 타입은 외부 canonical token을 전달하여 처리합니다.

### String Collation

`Builder.String`은 기본적으로 원시 UTF-8 binary 순서를 따릅니다. locale을 인식하는 정렬을 위해 Schottky는 동시성에 안전하고 immutable한 `Collator`를 제공합니다:

- **Deterministic Collation**: collation weight가 동일할 때 tie-breaker를 제공하기 위해 collation key를 원시 UTF-8 바이트와 함께 인코딩합니다.
- **Nondeterministic Collation**: collation상 동등한 문자열을 동일한 것으로 취급하며, 원시 바이트 tie-breaker를 생략합니다.

Unicode 및 profile 버전은 metadata schema에서 추적해야 합니다. collation provider나 profile 설정이 변경되면 기존 키를 다시 생성해야 합니다.

### Schema Management

Schottky 키는 header가 없는 원시 바이트 시퀀스이므로 schema 계층은 다음 사항을 추적해야 합니다:

1. 필드 순서 및 데이터 타입.
2. 정렬 방향(`ASC`/`DESC`) 및 NULL 정렬(`NULLS FIRST`/`LAST`).
3. 문자열 collation 및 normalization 규칙.
4. Schottky 및 Collation profile 버전.

서로 다른 schema로 생성된 키를 비교하거나 일치하지 않는 schema로 디코딩하면 정렬 보장이 깨집니다.

### Performance and Links

Go 1.27 이상에서는 `GOEXPERIMENT=simd`를 사용하여 실험적인 portable SIMD 가속을 활성화할 수 있습니다. scalar 경로와 SIMD 경로는 바이트 단위로 동일한 키를 생성합니다.

- **GitHub Repository**: https://github.com/gosuda/schottky
- **Key Layout Specification**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **SQL Type Mapping Guide**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Go API Reference**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md