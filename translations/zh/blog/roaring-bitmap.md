---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: 富有活力的 Bitmap
description: 从数据库 Bitmap Index 概念到 Roaring Bitmap 的工作原理及其在 Go 语言中的应用。本文探讨用于高效处理大规模数据集的 Bitmap 优化方法。
language: zh
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## 什么是 Bitmap？

> 此处的 Bitmap 是一种 Index。若读者因联想至图形学领域而访问本文，请点击返回。

### 基本概念

Bitmap 是数据库 Indexing 技术的一种形式。其将特定 Column 的值表示为 Bit Array 或 Vector 的元素或形式，其中每个 Bit 均指示该 Column 的特定值是否存在。因此，其最基本的形式是为每个 row 分配一个 Bit Index，并以 0 和 1 表示其存在与否。

例如，假设存在一张包含性别 Column 的表。假设该表包含 5 个 row，其性别 Column 的值如下所示：

1. 男性
2. 女性
3. 男性
4. 女性
5. 其他

在此情况下，针对性别 Column 的 Bitmap Index 可表示如下：

- 男性: 10100
- 女性: 01010
- 其他: 00001

### 那么，其实际用途究竟为何

诸位想必均会认为，其用途绝非仅限于此。为妥善运用 Bitmap Index，请考虑以下情形。

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

假设该表包含 1,000,000 个 row，并执行如下 Query。

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

该 Query 用于查找 active 与 sex Column 均为 TRUE 的 row。此时，作为查找满足两个 Column 均为 TRUE 条件的 row 的最快方法，可运用 bit and 运算。

- 假设针对 active Column 的 Bitmap Index `1100110011...`（1,000,000 个 Bit Array）已预先完成 Indexing，且
- 针对 sex Column 的 Bitmap Index `1010101010...`（1,000,000 个 Bit Array）已预先完成 Indexing。

如此一来，通过对两个 Bitmap Index 执行 bit and 运算，即可快速查找到两个 Column 均为 TRUE 的 row。鉴于其属于单纯的 Bit 运算，相较于其他 Index Scan，能够以更为迅捷的速度获取结果。

### Trade-off

Bitmap Index 虽可极为高效，但仍存在若干 Trade-off。其他缺点诚然甚多，然此处暂且仅指出其中一点。

即 Bitmap Index 更适用于较低的 Cardinality（亦即 Column 中可能取值数量较少的情形）。若在高 Cardinality 的 Column 上使用 Bitmap Index，则 Bitmap 的规模可能变得极为庞大。

若在高 Cardinality 的 Column 上使用 Bitmap Index，由于必须为每个唯一值创建独立的 Bitmap，因而可能耗费大量存储空间。例如，倘若某 Column 包含 1,000,000 个唯一值，则须创建 1,000,000 个 Bitmap，此举可能极为低效。

## 因此，我们

可采用名为 Roaring Bitmap 的结构来替代高 Cardinality 场景下的 Bitmap。Roaring Bitmap 虽具多项特性，然其最为核心的基础哲学与特征在于：`依据数据的密度动态选择最为适宜的存储方式，以期同时最大化压缩率与运算速度`。

### Roaring Bitmap 的基本概念

#### 两级 Indexing

为存储单个整数，Roaring Bitmap 首先需经历以下两个步骤。虽称作两级 Indexing，然读者仅需将其视为二维 Array 即可。

- 提取高 16 位：提取整数的高 16 位，并将其用作 Index。该值即成为总长度为 65536 的二维 Array 中外层 Array 的 Index。该 Array 用于存储下文所述 Container 的地址。
- 提取低 16 位：提取整数的低 16 位，并将其用作 Container 内部的位置。

#### Container

正如方才之比喻，该 Container 对应于二维 Array 中的内层 Array。然而，与高 16 位之情形不同，该 Container 的内部结构将依据内部所存数据量之多寡而有所差异。Roaring Bitmap 支持以下 3 种 Container。

- Array Container：该 Container 用于内部所存数据较少的情形。具体而言，适用于存储不超过 4096 个元素之情况。该 Container 仅以已排序的整数 Array 加以实现，并可通过 Binary Search 查找元素。
- Bitmap Container：该 Container 用于内部所存数据较多的情形。具体而言，适用于存储超过 4096 个元素之情况。该 Container 以 65536 Bit（8192 Byte）的 Bitmap 加以实现。每个 Bit 均指示对应位置的整数是否存在。
- Run Container：该 Container 用于存储连续的整数范围。例如，在存储诸如 1, 2, 3, 4, 5 等连续整数时尤为高效。该 Container 以（起始值，长度）对的 List 加以实现。倘若全部元素均存在，则意味着自始至终悉数具备，因而仅需存储 (0, 65536) 一项即可。

上述机制使 Roaring Bitmap 能够极为高效地利用内存，并针对多样化的数据密度提供最优性能。

### Roaring Bitmap 的功能

#### 基本功能

Roaring Bitmap 提供以下基本功能。

- 插入：向 Bitmap 中添加新整数。在此过程中，可选择适宜的 Container，或视需要转换 Container。
- 删除：从 Bitmap 中移除既有整数。在此过程中，亦将依据 Container 的状态执行相应处理。
- 检索：确认特定整数是否存在于 Bitmap 之中。该过程之执行极为迅捷。

#### 集合运算

Roaring Bitmap 亦支持以下集合运算。

- Union (并集)：创建一个包含两个 Bitmap 全部元素的新 Bitmap。
- Intersection (交集)：创建一个仅包含同时存在于两个 Bitmap 中之元素的新 Bitmap。
- Symmetric Difference (对称差集)：创建一个包含仅存在于两个 Bitmap 其中之一的元素的新 Bitmap。

上述运算均依据 Bitmap 的 Container 类型进行了优化，因而执行极为迅速。

### 在 Go 语言中

在 Go 语言中，可使用 `github.com/RoaringBitmap/roaring` Package 轻松运用 Roaring Bitmap。该 Package 提供了 Roaring Bitmap 的全部功能，并针对 Go 语言的特性进行了优化。

#### 安装

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### 使用示例

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // 初始化为 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // 初始化为 2, 4, 6, 8, 12

	b1.Add(5)  // 添加 5
	b2.Add(10) // 添加 10

	b2.Remove(12) // 移除 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// 由于 bitmap 运算会修改原对象，故创建副本后使用
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

上述示例代码中未呈现的主要功能包括：

- `Contains(x uint32) bool`: 确认特定值是否存在于 Bitmap 中
- `GetCardinality() uint64`: 返回 Bitmap 所包含的元素数量
- `Rank(x uint32) uint64`: 返回小于或等于特定值的元素数量
- `ToBytes() ([]byte, error)`: 将 Bitmap 序列化为 Byte Slice
- `FromBytes(data []byte) error`: 从 Byte Slice 恢复 Bitmap
- `Clone() *Bitmap`: 创建 Bitmap 的副本
- `Clear()`: 初始化 Bitmap
- `NextValue(x uint32) int64`: 返回大于或等于 x 的下一个元素
- `PreviousValue(x uint32) int64`: 小于或
- `Maximum() uint32`: 返回 Bitmap 中最大的元素
- `Minimum() uint32`: 返回 Bitmap 中最小的元素

诸如此类的功能。详细信息请参阅[官方文档](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2)。

顺带一提，roaring Package 内部不仅支持 uint32，亦包含支持 uint64 的 Package。由于二者提供的 Interface 几乎完全相同，故可直接替换使用。

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // 初始化为 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // 初始化为 2, 4, 6, 8, 12

	b1.Add(5)  // 添加 5
	b2.Add(10) // 添加 10

	b2.Remove(12) // 移除 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// 由于 bitmap 运算会修改原对象，故创建副本后使用
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### 结语

Roaring Bitmap 是一种能够高效存储并操作高 Cardinality 整数集合的强大工具。在 Go 语言中，使用 `github.com/RoaringBitmap/roaring` Package 即可轻松运用 Roaring Bitmap 的全部功能。该 Package 借助多样化的 Container 类型与经优化的运算，最大限度地提升了内存利用率与性能。在数据库 Indexing、日志分析、统计计算等诸多领域，均可运用 Roaring Bitmap 实现高效的数据处理。

Roaring Bitmap 尤在大规模数据集中展现出卓越的性能，可在各类应用程序中发挥重要作用。与 Go 语言简洁高效的语法相结合，Roaring Bitmap 为开发者提供了强有力的工具。展望未来，随着 Roaring Bitmap 的不断演进，预期将涌现更多功能与优化。

> 若问笔者为何从事此事？那是为了在时间序列数据库中实现针对各 Tag 的 Indexing 与快速的 Union 运算。
