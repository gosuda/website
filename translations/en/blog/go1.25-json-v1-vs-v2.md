---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Analysis of Behavioral Changes in Go 1.25 encoding/json/v2 and the v1 Compatibility Layer
description: Compares case-sensitive field matching, semantic changes to omitempty and omitzero, nil slice/map serialization, and options in encoding/json/v2 introduced as an experimental feature (goexperiment.jsonv2) in Go 1.25.
language: en
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

The v2 version of Go's `encoding/json` package is a new implementation intended to address several shortcomings of the existing v1 (lack of consistency, surprising behavior, and performance issues). It is an experimental feature enabled via the `goexperiment.jsonv2` build tag.

The most important point is that **when v2 is enabled, v1 operates as a compatibility layer that emulates v1 behavior on top of the v2 implementation**. This is accomplished through the `DefaultOptionsV1()` function in the `v2_v1.go` file. In other words, v2 provides options capable of faithfully reproducing v1 behavior, while simultaneously presenting a new default behavior that is stricter and more predictable.

The primary goals of v2 are as follows.

1. **Improved correctness and predictability**: By default, stricter rules (e.g., case sensitivity, prohibition of duplicate keys) are applied to reduce unexpected behavior.
2. **Performance improvements**: The parsing and encoding engines have been redesigned to increase efficiency.
3. **Expanded flexibility and control**: A detailed option system has been introduced to enable developers to control JSON processing finely.

---

## Major Semantic and Behavioral Differences

Focusing on the `v2_test.go` file, the behavioral differences between v1 and v2 are summarized item by item below.

### 1. Field Name Matching (Case Sensitivity)

- **v1 behavior**: When unmarshaling JSON object members into Go struct fields, matching is performed **case-insensitively**. Both `"FirstName"` and `"firstname"` are mapped to the `FirstName` field.
- **v2 behavior**: By default, matching is **case-sensitive**, mapping only fields that match exactly.
- **Reason for change**: Case-insensitive matching can cause unexpected behavior and incurs performance degradation when handling unmatched fields. v2 adopts clearer and more predictable behavior as the default.
- **Related options**: In v2, case-insensitive matching can be explicitly enabled per field using the `json:"...,case:ignore"` tag option, or applied globally via the `json.MatchCaseInsensitiveNames(true)` option.

### 2. Semantic Change to the `omitempty` Tag Option

- **v1 behavior**: Fields are omitted based on the "empty state" of the Go value. Here, "empty state" refers to `false`, `0`, `nil` pointers/interfaces, and arrays/slices/maps/strings of length 0.
- **v2 behavior**: Fields are omitted based on the "empty state" of the encoded JSON value. That is, a field is omitted if it would be encoded as `null`, `""`, `{}`, or `[]`.
- **Reason for change**: The v1 definition is tied to Go's type system. v2 provides more consistent behavior by basing the definition on the JSON type system. For example, whereas a `bool` value of `false` is omitted in v1, `false` is a non-empty JSON value in v2 and is therefore not omitted. In v2, the `omitzero` option has been added to replace the behavior where v1's `omitempty` applied to `0` or `false`.
- **Related options**: If behavior identical to v1 is desired in v2, use the `json.OmitEmptyWithLegacyDefinition(true)` option.

### 3. Behavioral Change to the `string` Tag Option

- **v1 behavior**: Applies to numeric, boolean, and string type fields. It re-encodes the corresponding value inside a JSON string (e.g., `int(42)` -> `"42"`). It is not applied recursively to values inside composite types (slices, maps, etc.).
- **v2 behavior**: **Applies only to numeric types**, and is applied recursively. That is, numbers inside a slice such as `[]int` are all encoded as JSON strings.
- **Reason for change**: The primary purpose of the `string` option is to represent numbers as strings to prevent precision loss in 64-bit integers. The v1 behavior was limited and inconsistent. v2 focuses on this core purpose and extends the behavior recursively to make it more useful.
- **Related options**: The v1 behavior can be emulated with the `json.StringifyWithLegacySemantics(true)` option.

### 4. Marshaling `nil` Slices and Maps

- **v1 behavior**: `nil` slices and `nil` maps are marshaled as `null`.
- **v2 behavior**: By default, `nil` slices are marshaled as `[]` (empty array), and `nil` maps are marshaled as `{}` (empty object).
- **Reason for change**: `nil` is an implementation detail of the Go language, and exposing it in the language-agnostic JSON format is undesirable. `[]` and `{}`, representing empty collections, are more universal representations.
- **Related options**: In v2, `nil` slices and maps can be marshaled as `null` as in v1 through the `json.FormatNilSliceAsNull(true)` or `json.FormatNilMapAsNull(true)` options.

### 5. Array Unmarshaling

- **v1 behavior**: When unmarshaling into a Go array (`[N]T`), no error is raised even if the length of the JSON array differs from the length of the Go array. If it is shorter, the remaining space is filled with zero values; if it is longer, the excess elements are discarded.
- **v2 behavior**: The length of the JSON array **must match the length of the Go array exactly.** Otherwise, an error is returned.
- **Reason for change**: In Go, the length of a fixed-size array often carries important meaning. The v1 behavior can cause silent data loss. v2 improves correctness through stricter rules.
- **Related options**: The v1 behavior can be emulated with the `json.UnmarshalArrayFromAnyLength(true)` option.

### 6. Handling of `time.Duration`

- **v1 behavior**: `time.Duration` is internally treated as `int64` and encoded as a JSON number in nanoseconds.
- **v2 behavior**: It is encoded as a JSON string in a format such as `"1h2m3s"` using the `time.Duration.String()` method.
- **Reason for change**: Numeric nanoseconds have poor readability, and the standard string representation of `time.Duration` is more useful.
- **Related options**: The v1 behavior can be used through the `json:",format:nano"` tag option or the `json.FormatTimeWithLegacySemantics(true)` option.

### 7. Handling of Invalid UTF-8

- **v1 behavior**: When invalid UTF-8 bytes are present in a string during marshaling/unmarshaling, they are **silently replaced** with the Unicode replacement character (`\uFFFD`).
- **v2 behavior**: By default, encountering invalid UTF-8 **returns an error**.
- **Reason for change**: This prevents silent data corruption and adheres to a stricter JSON standard (RFC 7493).
- **Related options**: The v1 behavior can be emulated through the `jsontext.AllowInvalidUTF8(true)` option.

### 8. Handling of Duplicate Object Member Names

- **v1 behavior**: Duplicate member names within a JSON object are permitted. The value that appears last overwrites previous ones.
- **v2 behavior**: By default, the presence of duplicate member names **returns an error**.
- **Reason for change**: The RFC 8259 standard does not define behavior for duplicate names, which can cause implementations to behave differently. This can be a source of security vulnerabilities. v2 explicitly rejects them to improve correctness and security.
- **Related options**: The v1 behavior can be emulated with the `jsontext.AllowDuplicateNames(true)` option.

---

## Implementation and Architectural Differences

- **v1**: Relies heavily on `decodeState` in `decode.go` and a manually written state machine in `scanner.go`. This is a monolithic structure in which parsing logic and semantic analysis are tightly coupled.
- **v2**: The architecture is more modular.
  - **`encoding/json/jsontext`**: Provides a low-level, high-performance JSON tokenizer (`Decoder`) and encoder (`Encoder`). This package focuses solely on the syntactic aspects of JSON.
  - **`encoding/json/v2`**: Builds on top of `jsontext` to handle semantic conversion between Go types and JSON values.
  - Through this separation, syntactic analysis and semantic analysis are decoupled, improving code clarity and performance.

---

## New APIs and Features in v2

v2 provides highly flexible control capabilities through the `json.Options` system.

- **`json.Options`**: A collection of options that modify marshaling/unmarshaling behavior.
- **`json.JoinOptions(...)`**: Merges multiple options into a single option.
- **`WithMarshalers` / `WithUnmarshalers`**: A powerful feature that allows serialization/deserialization logic to be injected for specific types without implementing the `Marshaler`/`Unmarshaler` interfaces. This is particularly useful when handling types from external packages.
- **New options**: Various behavioral controls that were impossible in v1 have become possible, such as `RejectUnknownMembers`, `Deterministic(false)`, and `FormatNilSliceAsNull`.

---

## Conclusion

`encoding/json` v2 is a modern implementation that builds on the experience of v1 to significantly improve **correctness, performance, and flexibility**. Although the default behavior has become stricter, the sophisticated `Options` system fully supports all v1 behaviors, allowing the benefits of v2 to be adopted incrementally while maintaining compatibility with existing code.

- For **new projects**, using v2 by default is recommended.
- For **existing projects**, one may continue using `jsonv1` as is, or migrate to `jsonv2` using a strategy that incrementally introduces v2's stricter behavior via `DefaultOptionsV1()`.
