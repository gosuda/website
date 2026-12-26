---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Zero-Allocation, сохраняющее порядок кодирование byte-key для Go'
description: Библиотека для Go без выделений памяти (zero-allocation), кодирующая составные кортежи (composite tuples) в байтовые ключи с порядком memcmp, независимой сортировкой ASC/DESC, тегами размещения NULL и границами prefix-scan.
language: ru
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

При реализации хранилищ key-value и индексов баз данных на основе LSM-tree или B-tree зачастую возникает необходимость объединения составных полей в единый byte key.

Стандартные форматы сериализации, такие как JSON или Protocol Buffers, не предназначены для этой задачи, поскольку их сериализованные байтовые представления не сохраняют естественный порядок сортировки, необходимый для беззнакового побайтового сравнения (`bytes.Compare` или `memcmp`).

Schottky представляет собой библиотеку для Go, предназначенную для кодирования разнотипных составных кортежей (composite tuples) в сохраняющие порядок byte keys.

```bash
go get gosuda.org/schottky@latest
```

### Сериализация и Sort Keys

Обеспечение корректной побайтовой сортировки требует учета ряда низкоуровневых особенностей представления данных:

- **Целочисленные типы (Integers)**: стандартное представление в дополнительном коде (two's complement) с порядком байтов big-endian нарушает естественную упорядоченность из-за старшего знакового бита. Для корректного беззнакового побайтового сравнения необходима инверсия знакового бита.
- **Числа с плавающей запятой (Floating-point numbers)**: требуется корректировка знакового бита, инверсия порядка для отрицательных значений, а также единообразная обработка `NaN` и `-0`.
- **Строки и срезы байтов переменной длины (Variable-length strings and byte slices)**: границы полей должны сохраняться без нарушения порядка префиксной сортировки (prefix sort orders).
- **Требования к составным ключам (Composite key requirements)**: поддержка независимого порядка ASC/DESC для каждого поля, обособленные правила NULLS FIRST/LAST, строгий лексикографический приоритет (предшествующие поля определяют порядок) и совместимость с prefix scanning.

Schottky преобразует каждое значение в канонический payload до применения тегов присутствия (presence tags) и ориентации направления сортировки. Для полей с порядком DESC каждый байт ASC payload побитово инвертируется (`^b`). Размещение NULL обеспечивается посредством выделенных тегов присутствия (presence tags) и функционирует независимо от направления сортировки.

### Базовое использование

Следующий пример формирует составной ключ, состоящий из идентификатора учетной записи Account ID (`ASC, NULLS LAST`) и имени Name (`DESC, NULLS FIRST`):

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

Schottky предоставляет четыре явные конфигурации порядка сортировки:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

Позиционирование NULL никогда не выводится неявно. При передаче недопустимого значения `Order` объект builder фиксирует ошибку `ErrInvalidOrder`, которая возвращается при вызове `Key()` или `Err()`.

### Prefix Scanning и границы диапазона

Составные ключи Schottky не содержат глобальных заголовков (global headers), метаданных количества полей, тегов типов (type tags) или завершающих меток (trailers). При условии, что схема известна заранее, закодированные представления полей просто конкатенируются.

Благодаря такой компоновке закодированные байты ведущих полей образуют корректный prefix для range scans. В приведенном выше примере `accountPrefix` может напрямую использоваться в качестве префиксного фильтра (prefix filter) для сканирования всех записей, удовлетворяющих условию `Account ID == 42`.

Для вычисления исключающей верхней границы (exclusive upper bound) полуоткрытого диапазона `[prefix, upper)` при range scans используйте `PrefixUpperBound`:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Сканирование полуоткрытого диапазона [accountPrefix, upper)
} else {
        // Сканирование неограниченного открытого диапазона
}
```

_Примечание: значение `Builder.Len()` должно измеряться строго на границах полей. Создание среза внутри внутреннего байтового потока поля приводит к формированию некорректного prefix._

### Zero-Allocation и управление буферами

Генерация ключей часто выполняется на критических путях обработки запросов баз данных. Для исключения heap allocations и накладных расходов на изменение размера буфера `Builder` работает строго в пределах емкости среза, предоставленного вызывающей стороной, и не выполняет внутреннее перевыделение памяти.

Если емкость буфера исчерпана, фиксируется ошибка `ErrShortBuffer` без записи частичных байтов. Запись полей является атомарной, и первая возникшая ошибка сохраняется до проверки посредством `Key()` или `Err()`. Заблаговременное выделение достаточной емкости гарантирует кодирование в режиме zero-allocation.

Размеры буферов можно рассчитать заранее с помощью вспомогательных функций, таких как `EncodedBytesSize`, `EncodedStringSize` и `EncodedDecimalSize`, либо посредством констант фиксированного размера. Возвращаемый ключ напрямую ссылается на переданный буфер, возлагая управление жизненным циклом памяти на вызывающую сторону.

`Decoder` функционирует симметрично: он заимствует данные напрямую из входного ключа, требует предоставления целевых буферов вызывающей стороной для полей переменной длины и предоставляет проверку `Remaining() == 0` для обнаружения лишних завершающих байтов или несоответствия схеме.

### Поддерживаемые типы данных

- **Integers**: знаковые (Signed) и беззнаковые (Unsigned) от 8 до 64 бит, `Int128`
- **Floating-Point & Numerics**: `Float32`, `Float64`, Decimal Text
- **Basic Types**: Binary String, Byte Slice, Boolean, Enum Rank
- **Date & Time**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Network & Identifiers**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Composite Structures**: Nested Tuples, Ranges и raw structural encodings
- **Collation**: Unicode Collation Keys и внешние канонические токены (external canonical tokens)

Сопоставление типов SQL согласовано с правилами сортировки B-tree в PostgreSQL 18. Типы, зависящие от каталогов базы данных или внутреннего состояния движка, обрабатываются посредством передачи внешних канонических токенов (external canonical tokens).

### Collation строк

`Builder.String` по умолчанию использует необработанный бинарный порядок UTF-8. Для сортировки с учетом локали Schottky предоставляет потокобезопасный (concurrent-safe) неизменяемый объект `Collator`:

- **Deterministic Collation**: кодирует ключ collation наряду с исходными байтами UTF-8 для разрешения совпадений (tie-breaker) при идентичных весах collation.
- **Nondeterministic Collation**: рассматривает строки, эквивалентные по правилам collation, как идентичные, опуская tie-breaker на основе исходных байтов.

Версии Unicode и профилей должны отслеживаться в схеме метаданных. При изменении провайдеров collation или параметров профиля существующие ключи подлежат перестроению.

### Управление схемой

Поскольку ключи Schottky представляют собой необработанные байтовые последовательности без заголовков, уровень схемы обязан отслеживать:

1. Последовательность полей и типы данных.
2. Направления сортировки (`ASC`/`DESC`) и порядок NULL (`NULLS FIRST`/`LAST`).
3. Правила collation и нормализации строк.
4. Версии Schottky и профиля Collation.

Сравнение ключей, сгенерированных с использованием различных схем, либо декодирование по несоответствующей схеме нарушает гарантии упорядоченности.

### Производительность и ссылки

В Go 1.27+ можно включить экспериментальное переносимое SIMD-ускорение с помощью `GOEXPERIMENT=simd`. Скалярный и SIMD-пути исполнения формируют побайтово идентичные ключи.

- **Репозиторий GitHub**: https://github.com/gosuda/schottky
- **Спецификация компоновки ключей (Key Layout Specification)**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **Руководство по сопоставлению типов SQL (SQL Type Mapping Guide)**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Справочник по Go API (Go API Reference)**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md