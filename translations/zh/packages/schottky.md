---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky：面向 Go 的零分配保序字节键编码库'
description: 零分配 Go 函数库，可将复合元组编码为按 memcmp 排序的字节键，支持独立的 ASC/DESC 排序、NULL 位置标记及前缀扫描边界。
language: zh
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

在实现基于 LSM-tree 或 B-tree 的键值存储与数据库索引时，通常需要将多个复合字段合并为单一字节键。

诸如 JSON 或 Protocol Buffers 等标准序列化格式并非为此目的而设计，因为其序列化后的字节输出无法保留无符号逐字节比较（`bytes.Compare` 或 `memcmp`）所需的自然排序顺序。

Schottky 是一个专为将多类型复合元组编码为保序字节键而设计的 Go 函数库。

```bash
go get gosuda.org/schottky@latest
```

### 序列化与排序键

要保证正确的逐字节排序，必须解决若干底层数据表示细节：

- **整数**：标准的二进制补码大端编码会因最高有效符号位而破坏自然排序。为实现正确的无符号字节比较，必须对符号位进行取反。
- **浮点数**：需要对符号位进行调整，反转负值的排序顺序，并对 `NaN` 和 `-0` 进行一致性处理。
- **变长字符串与字节切片**：必须在保持字段边界的同时不破坏前缀排序顺序。
- **复合键要求**：支持按字段独立设置 ASC/DESC 排序、解耦 NULLS FIRST/LAST 规则、遵循严格的字典序优先级（前导字段决定排序），并兼容前缀扫描。

Schottky 在应用存在性标记和方向性取向之前，会先将每个值转换为规范载荷。对于 DESC 字段，ASC 载荷的每个字节都会进行按位取反（`^b`）。NULL 的位置通过专用的存在性标记进行处理，且独立于排序方向运作。

### 基本用法

以下示例构建了一个由 Account ID（`ASC, NULLS LAST`）和 Name（`DESC, NULLS FIRST`）组成的复合键：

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

Schottky 提供四种显式排序配置：

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

NULL 的位置绝不会被隐式推断。如果传入无效的 `Order` 值，构建器会记录 `ErrInvalidOrder`，并在调用 `Key()` 或 `Err()` 时返回该错误。

### 前缀扫描与范围边界

Schottky 复合键不包含全局头部、字段计数元数据、类型标记或尾部信息。在假定 Schema 预先已知的前提下，各个字段的编码只是简单地拼接在一起。

基于此种布局，前导字段的编码字节可直接构成用于范围扫描的有效前缀。在上述示例中，`accountPrefix` 可直接用作前缀过滤器，以扫描所有满足 `Account ID == 42` 的记录。

如需计算半开区间 `[prefix, upper)` 范围扫描的独占上界，请使用 `PrefixUpperBound`：

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // 半开区间 [accountPrefix, upper) 范围扫描
} else {
        // 无界开区间范围扫描
}
```

_注意：`Builder.Len()` 必须在清晰的字段边界处进行测量。在字段内部字节流中进行切片会产生无效前缀。_

### 零分配与缓冲区管理

键生成操作经常在数据库的关键路径上执行。为消除堆分配与缓冲区扩容开销，`Builder` 严格在调用方提供的切片容量内运作，不会在内部重新分配内存。

若缓冲区容量不足，系统会记录 `ErrShortBuffer`，且不会写入部分字节。字段写入具有原子性，遇到的首个错误会被保留，直至通过 `Key()` 或 `Err()` 进行检查。预先提供充足的容量即可确保零分配编码。

缓冲区大小可提前通过 `EncodedBytesSize`、`EncodedStringSize` 和 `EncodedDecimalSize` 等辅助函数，或通过定长常量进行计算。返回的键直接引用所提供的缓冲区，内存生命周期的管理交由调用方负责。

`Decoder` 采用对称的工作方式：它直接借用输入键，针对变长字段要求调用方提供目标缓冲区，并提供 `Remaining() == 0` 以检测尾部多余字节或 Schema 不匹配情况。

### 支持的数据类型

- **整数**：有符号与无符号整数（8-bit 至 64-bit）、`Int128`
- **浮点数与数值类型**：`Float32`、`Float64`、Decimal Text
- **基本类型**：Binary String、Byte Slice、Boolean、Enum Rank
- **日期与时间**：Date、Time、Zoned Time、Timestamp、Duration、Calendar Interval
- **网络与标识符**：UUID、MAC、IP、IP Prefix、Canonical Network Prefix、LSN
- **复合结构**：Nested Tuples、Ranges 以及原始结构编码
- **Collation**：Unicode Collation Keys 与外部规范令牌

SQL 类型映射与 PostgreSQL 18 B-tree 排序规则保持一致。依赖于数据库目录或内部引擎状态的类型通过传递外部规范令牌加以处理。

### 字符串 Collation

`Builder.String` 默认采用原始 UTF-8 二进制顺序。针对语言环境感知的排序，Schottky 提供了并发安全且不可变的 `Collator`：

- **确定性 Collation**：将 Collation 键与原始 UTF-8 字节一同编码，以便在 Collation 权重相同时提供平局决胜依据。
- **非确定性 Collation**：将 Collation 相等的字符串视为完全相同，省略原始字节的平局决胜依据。

Unicode 与 Profile 版本应当在元数据 Schema 中予以跟踪。如果 Collation 提供方或 Profile 设置发生变更，必须重建既有键。

### Schema 管理

由于 Schottky 键属于原始、无头部的字节序列，Schema 层必须跟踪以下信息：

1. 字段顺序与数据类型。
2. 排序方向（`ASC`/`DESC`）及 NULL 排序方式（`NULLS FIRST`/`LAST`）。
3. 字符串 Collation 与规范化规则。
4. Schottky 及 Collation Profile 的版本。

使用不同 Schema 生成的键进行比较，或依据不匹配的 Schema 进行解码，均会破坏排序保证。

### 性能与链接

在 Go 1.27+ 上，可使用 `GOEXPERIMENT=simd` 启用实验性的可移植 SIMD 加速。标量路径与 SIMD 路径生成的键在字节层面完全一致。

- **GitHub 仓库**：https://github.com/gosuda/schottky
- **键布局规范**：https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **SQL 类型映射指南**：https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Go API 参考**：https://github.com/gosuda/schottky/blob/main/docs/18-api.md
