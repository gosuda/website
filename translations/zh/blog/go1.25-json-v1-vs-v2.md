---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Go 1.25 encoding/json/v2 行为变更与 v1 兼容层分析
description: 对比作为 Go 1.25 实验性功能（goexperiment.jsonv2）引入的 encoding/json/v2 中的大小写敏感匹配、omitempty/omitzero 语义变更、nil slice/map 序列化及相关选项。
language: zh
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

Go 的 `encoding/json` 包 v2 是一项旨在改进既有 v1 诸多缺陷（一致性不足、出人意料的行为、性能问题）的全新实现。该功能是通过 `goexperiment.jsonv2` build tag 启用的实验性特性。

最为关键的一点在于，**当 v2 启用时，v1 将作为兼容层运行于 v2 实现之上，以模拟 v1 的行为**。此机制通过 `v2_v1.go` 文件中的 `DefaultOptionsV1()` 函数实现。换言之，v2 既提供了能够完全重现 v1 行为的选项，同时亦提出了更为严格且更具可预测性的全新默认行为。

v2 的主要目标如下。

1. **提升准确性与可预测性**：默认应用更为严格的规则（例如：大小写敏感、禁止重复键），以减少非预期的行为。
2. **改进性能**：重新设计解析（parsing）与编码（encoding）引擎，以提高执行效率。
3. **增强灵活性与控制权**：引入详尽的选项系统，使开发者能够对 JSON 处理方式进行精细化控制。

---

## 主要语义与行为差异

以下内容以 `v2_test.go` 文件为核心，逐项整理了 v1 与 v2 之间的行为差异。

### 1. 字段名称匹配（大小写敏感）

- **v1 行为**：将 JSON object member unmarshal 至 Go struct 字段时，采用**忽略大小写（case-insensitive）**的方式进行匹配。`"FirstName"` 与 `"firstname"` 均会被映射至 `FirstName` 字段。
- **v2 行为**：默认采用**区分大小写（case-sensitive）**的方式，仅映射完全一致的字段。
- **变更原因**：忽略大小写的匹配方式可能引发非预期的行为，并在处理不匹配的字段时导致性能下降。v2 选择将更加明确且可预测的行为设为默认标准。
- **相关选项**：在 v2 中，可使用 `json:"...,case:ignore"` tag 选项按字段显式启用大小写忽略，亦可全局应用 `json.MatchCaseInsensitiveNames(true)` 选项。

### 2. `omitempty` tag 选项的语义变更

- **v1 行为**：依据 Go 值的“空（empty）状态”省略字段。此处的“空状态”指 `false`、`0`、`nil` 指针/interface，以及长度为 0 的 array/slice/map/string。
- **v2 行为**：依据编码后 JSON 值的“空状态”省略字段。即当其被编码为 `null`、`""`、`{}`、`[]` 时予以省略。
- **变更原因**：v1 的定义依赖于 Go 的类型系统。v2 则以 JSON 类型系统为基准，提供更为一致的行为。例如，在 v1 中 `bool` 类型的 `false` 值会被省略，但在 v2 中 `false` 属于非空 JSON 值，因此不会被省略。v2 新增了 `omitzero` 选项，用于替代 v1 中 `omitempty` 应用于 `0` 或 `false` 时的原有行为。
- **相关选项**：若需在 v2 中获得与 v1 相同的行为，可使用 `json.OmitEmptyWithLegacyDefinition(true)` 选项。

### 3. `string` tag 选项的行为变更

- **v1 行为**：适用于数值、boolean 与 string 类型字段。它会将相应的值再次编码于 JSON string 内部（例如：`int(42)` -> `"42"`）。对于复合类型（slice、map 等）内部的值，不会进行递归应用。
- **v2 行为**：**仅适用于数值类型**，并且会递归应用。也就是说，`[]int` 等 slice 内部的数值亦会被全部编码为 JSON string。
- **变更原因**：`string` 选项的主要用途是将数值表示为 string，以防止 64 位整数发生精度丢失。v1 的行为受限且缺乏一致性。v2 聚焦于这一核心用途，并将该行为扩展至递归处理，从而提升其实用性。
- **相关选项**：可使用 `json.StringifyWithLegacySemantics(true)` 选项来模拟 v1 的行为。

### 4. `nil` slice 与 map 的 marshal

- **v1 行为**：`nil` slice 与 `nil` map 会被 marshal 为 `null`。
- **v2 行为**：默认情况下，`nil` slice 会被 marshal 为 `[]`（空 array），`nil` map 会被 marshal 为 `{}`（空 object）。
- **变更原因**：`nil` 属于 Go 语言的实现细节，将其暴露于与语言无关的 JSON 格式中并不可取。用于表示空集合的 `[]` 或 `{}` 是更为通用的表达形式。
- **相关选项**：在 v2 中，可通过 `json.FormatNilSliceAsNull(true)` 或 `json.FormatNilMapAsNull(true)` 选项，使其像 v1 一样被 marshal 为 `null`。

### 5. array 的 unmarshal

- **v1 行为**：unmarshal 至 Go array（`[N]T`）时，即使 JSON array 的长度与 Go array 的长度不一致，也不会产生错误。若长度较短，剩余空间将以零值填充；若长度较长，超出部分将被丢弃。
- **v2 行为**：JSON array 的长度**必须与 Go array 的长度完全一致**。否则将返回错误。
- **变更原因**：在 Go 中，定长 array 的长度通常具有关键语义。v1 的行为可能导致静默的数据丢失。v2 通过更为严格的规则提升了准确性。
- **相关选项**：可使用 `json.UnmarshalArrayFromAnyLength(true)` 选项来模拟 v1 的行为。

### 6. `time.Duration` 处理

- **v1 行为**：`time.Duration` 在内部被视为 `int64`，并编码为以纳秒为单位的 JSON 数值。
- **v2 行为**：使用 `time.Duration.String()` 方法，将其编码为形如 `"1h2m3s"` 格式的 JSON string。
- **变更原因**：以纳秒为单位的数值可读性较差，而 `time.Duration` 的标准 string 表示形式更具实用价值。
- **相关选项**：可通过 `json:",format:nano"` tag 选项或 `json.FormatTimeWithLegacySemantics(true)` 选项沿用 v1 的行为。

### 7. 无效 UTF-8 处理

- **v1 行为**：在 marshal/unmarshal 时，若 string 中包含无效的 UTF-8 字节，则会将其**静默替换**为 Unicode 替换字符（`\uFFFD`）。
- **v2 行为**：默认情况下，一旦遇到无效的 UTF-8，便会**返回错误**。
- **变更原因**：旨在防止数据出现静默损坏，并遵循更为严格的 JSON 标准（RFC 7493）。
- **相关选项**：可通过 `jsontext.AllowInvalidUTF8(true)` 选项模拟 v1 的行为。

### 8. 重复 object member 名称处理

- **v1 行为**：允许在 JSON object 中出现同名的 member，并以最后出现的值进行覆盖。
- **v2 行为**：默认情况下，若存在重复的 member 名称，则会**返回错误**。
- **变更原因**：RFC 8259 标准并未定义重复名称的处理行为，导致不同实现之间可能存在差异，进而可能引发安全漏洞。v2 显式拒绝此类情况，以提升准确性与安全性。
- **相关选项**：可通过 `jsontext.AllowDuplicateNames(true)` 选项模拟 v1 的行为。

---

## 实现与架构差异

- **v1**：高度依赖 `decode.go` 中的 `decodeState` 以及 `scanner.go` 中手动编写的 state machine。这是一种将解析逻辑与语义分析紧密耦合的 monolithic 架构。
- **v2**：架构更具模块化特征。
  - **`encoding/json/jsontext`**：提供底层的高性能 JSON tokenizer（`Decoder`）与 encoder（`Encoder`）。该包仅专注于 JSON 的语法（syntax）层面。
  - **`encoding/json/v2`**：基于 `jsontext` 处理 Go 类型与 JSON 值之间的语义（semantic）转换。
  - 通过这一解耦设计，语法分析与语义分析得以分离，从而显著提升了代码的清晰度与性能。

---

## v2 的全新 API 与功能

v2 通过 `json.Options` 系统提供了极为灵活的控制能力。

- **`json.Options`**：用于修改 marshal/unmarshal 行为的选项集合。
- **`json.JoinOptions(...)`**：将多个选项合并为单一选项。
- **`WithMarshalers` / `WithUnmarshalers`**：一项强大的功能，允许在不实现 `Marshaler`/`Unmarshaler` interface 的前提下，为特定类型注入序列化/反序列化逻辑。在处理外部包的类型时，这一特性尤为实用。
- **全新选项**：引入了 `RejectUnknownMembers`、`Deterministic(false)`、`FormatNilSliceAsNull` 等在 v1 中无法实现的多种行为控制机制。

---

## 结论

`encoding/json` v2 是在总结 v1 经验的基础上，显著提升了**准确性、性能与灵活性**的现代化实现。尽管默认行为变得更加严格，但凭借精细的 `Options` 系统，它能够完整支持 v1 的全部行为，从而允许用户在保持与现有代码兼容的同时，循序渐进地引入 v2 的各项优势。

- 对于**新项目**，建议默认采用 v2。
- 对于**现有项目**，可继续使用 `jsonv1`，或在迁移至 `jsonv2` 的过程中，采取借助 `DefaultOptionsV1()` 逐步引入 v2 严格行为的策略。
