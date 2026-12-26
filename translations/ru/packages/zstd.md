---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: сжатие, совместимое с DataDog/zstd, без использования CGO и с изоляцией сбоев'
description: Библиотека Zstandard для Go с CGO_ENABLED=0, выполняющая официальный движок C libzstd 1.5.7 в рабочем процессе с разделяемой памятью и предоставляющая API, совместимый с DataDog/zstd, повторно используемые контексты и пакетную обработку.
language: ru
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` представляет собой библиотеку сжатия для Go с `CGO_ENABLED=0`, выполняющую официальный C-движок Zstandard (`libzstd 1.5.7`) внутри изолированного рабочего процесса поверх разделяемой памяти [HQQ](https://gosuda.org/hqq). Она предоставляет API, являющийся прямой заменой (drop-in replacement) для `github.com/DataDog/zstd` (включая однократные операции `Compress`/`Decompress`, потоковые интерфейсы `io.Writer`/`io.Reader`, предварительно обработанные словари и повторно используемые контексты без выделения памяти), при этом полностью вынося выполнение кода на C за пределы адресного пространства среды выполнения Go.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Почему декомпрессия должна выполняться за пределами кучи Go

В промышленных серверных системах сжатие и декомпрессия находятся непосредственно на границе обработки недоверенных входных данных. Сборщики журналов, брокеры сообщений, RPC-шлюзы и движки хранения данных ежеминутно распаковывают гигабайты фреймов, поступающих из внешних источников.

Многие команды разработчиков Go выбирают `github.com/DataDog/zstd`, поскольку эта библиотека напрямую связывается с официальной C-реализацией `libzstd`: реализация на C обеспечивает высокую пропускную способность на одном ядре, эффективную степень сжатия со словарями для небольших записей и размещаемые вне кучи C-арены (`ZSTD_CCtx` и `ZSTD_DCtx`), которые не увеличивают время сканирования сборщиком мусора Go.

Однако компоновка `libzstd` в сервис на Go посредством `cgo` порождает две существенные эксплуатационные проблемы:

1. **Сложности сборки и развёртывания**: аналогично `go-sqlite3`, библиотека `DataDog/zstd` требует `CGO_ENABLED=1` и наличия целевого инструментария компилятора C. Кросс-компиляция сервисов или сборка статических бинарных файлов для `linux/arm64` либо `windows/arm64` требует внешних C `sysroot`.
2. **Общее адресное пространство при обработке недоверенных данных**: декомпрессия повреждённых или вредоносных полезных нагрузок в том же виртуальном адресном пространстве, что и сервер на Go, означает, что любая ошибка в нативном коде на C или при обработке пользовательских словарей способна аварийно завершить весь процесс Go.

`gosuda.org/zstd` сохраняет точную официальную C-реализацию `libzstd 1.5.7` и привычный API `github.com/DataDog/zstd`, но переносит выполнение кода на C в верифицированный дочерний процесс (`zstd_server`), связанный с программой на Go через разделяемую память, выровненную по кэш-линиям.

## Прямая замена для `github.com/DataDog/zstd`

Миграция с `github.com/DataDog/zstd` требует изменения исключительно пути импорта на `"gosuda.org/zstd"`. Установка внешних бинарных файлов или написание кода инициализации не требуется: при первом вызове `gosuda.org/zstd` извлекает встроенный бинарный файл `zstd_server` с аттестацией SLSA для вашей платформы, проверяет его контрольную сумму SHA-256 с помощью `gosuda.org/hqq/secureexec` и открывает пул сессий в разделяемой памяти.

```go
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"gosuda.org/zstd"
)

func main() {
	// 1. Однократные операции Compress / Decompress (повторяют github.com/DataDog/zstd)
	src := []byte("shared-memory zstd payload without cgo")
	compressed, err := zstd.CompressLevel(nil, src, zstd.BestSpeed)
	if err != nil {
		log.Fatal(err)
	}
	plain, err := zstd.Decompress(nil, compressed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("one-shot: %d bytes -> %d bytes (%s)\n", len(src), len(compressed), plain)

	// 2. Потоковые Writer и Reader с поддержкой словарей
	var buf bytes.Buffer
	w := zstd.NewWriterLevel(&buf, zstd.DefaultCompression)
	if _, err := w.Write(src); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}

	r := zstd.NewReader(&buf)
	defer r.Close()
	streamed, err := io.ReadAll(r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("streamed: %s\n", streamed)
}
```

### Поддерживаемые платформы и встроенные бинарные файлы

Все шесть целевых платформ поставляются с предварительно собранными рабочими бинарными файлами, зафиксированными по SHA-256 и встроенными посредством платформенно-зависимых тегов сборки (`internal/embedded/embed_<goos>_<goarch>.go`):

| Целевая ОС  | Целевая архитектура (`GOARCH`) | Встроенный бинарный файл        | Размер файла   | Инструментарий сборки и происхождение (Provenance) |
| :---------- | :----------------------------- | :------------------------------ | -------------: | :------------------------------------------------- |
| **Linux**   | `amd64`, `arm64`               | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance                |
| **macOS**   | `arm64`, `amd64`               | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance         |
| **Windows** | `amd64`                        | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance               |
| **Windows** | `arm64`                        | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3  |

## Устройство тракта данных в разделяемой памяти

Чтобы поддерживать пропускную способность на уровне внутрипроцессного `cgo`, `gosuda.org/zstd` избегает сериализации через сокеты и выделений памяти в куче на критическом пути выполнения.

### 1. Кодирование в слоты без выделения памяти (`zstd_ctx.go` и `c/zstd_hooks.c`)

При использовании повторно применяемого контекста `zstd.Ctx` (или когда функции уровня пакета `Compress` и `Decompress` заимствуют `Ctx` из внутреннего пула сессий) данные проходят непосредственно через отображённый слот `StandardLink`:

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  Writes compressed frame directly
                                                                              into shared response slot
```

1. Сгенерированный клиент `hqq-bindgen` копирует `src` непосредственно в отображённый в память слот запроса и изменяет слово последовательности `SeqLock`.
2. Рабочий процесс на C читает `src` на месте из слота запроса и передаёт указатель на полезную нагрузку слота ответа напрямую в качестве целевого буфера для `ZSTD_compressCCtx` или `ZSTD_decompressDCtx`.
3. Клиент на Go копирует результирующий срез из слота ответа в переданный вызывающей стороной срез `dst`. В установившемся режиме методы `ctx.CompressTo(dst, src, level)` и `ctx.DecompressInto(dst, src)` выполняют `0 allocs/op`.

Предварительно обработанные словари (`CDict` и `DDict`) размещаются в рабочем процессе на C за 64-битными дескрипторами с проверкой поколения (`handle CDict`, `handle DDict` в `zstd.idl`). Однократное создание словаря с помощью `ctx.NewCDict(rawDict, level)` выполняет разбор таблиц словаря внутри рабочего процесса на C и возвращает легковесный дескриптор, который можно повторно использовать на протяжении тысяч вызовов без повторной передачи байтов словаря.

### 2. Амортизация накладных расходов IPC с помощью пакетного фрейминга (`zstd_bulk.go`)

Для крупных полезных нагрузок (от 16 KiB и выше) задержка обмена через разделяемую память, составляющая ~200 ns, пренебрежимо мала по сравнению с процессорным временем, затрачиваемым внутри `libzstd`. Однако для рабочих нагрузок, одновременно сжимающих тысячи небольших сообщений размером от 100 байт до 1 KiB, затраты даже 200 ns на каждый элемент накапливаются.

`gosuda.org/zstd` предоставляет методы `CompressBulk` и `DecompressBulk` в типе `BulkCtx` (`zstd_bulk.go`) для устранения накладных расходов на обмен для каждого отдельного элемента:

```go
bctx, err := client.NewBulkCtx(1 << 20)
if err != nil {
	log.Fatal(err)
}
defer bctx.Close()

items := [][]byte{
	[]byte(`{"event":"login","user":101}`),
	[]byte(`{"event":"purchase","user":101,"amount":4200}`),
	[]byte(`{"event":"logout","user":101}`),
}
compressedItems, err := bctx.CompressBulk(nil, items, zstd.DefaultCompression)
```

`CompressBulk` упаковывает весь пакет `[][]byte` в единый фрейм запроса с префиксами длины в разделяемой памяти. Рабочий процесс на C последовательно обрабатывает каждый элемент на языке C (`compress_bulk` в `c/zstd_hooks.c`), записывает все сжатые фреймы непрерывно в слот ответа и возвращает весь пакет за один цикл обращения к разделяемой памяти.

### 3. Устойчивость к завершению рабочего процесса без сбоя вызывающей стороны

Поскольку `zstd_server` выполняется в отдельном процессе ОС, критический сбой внутри рабочего процесса на C никогда не приводит к аварийному завершению приложения на Go:

- Если процесс `zstd_server` завершается извне (например, вследствие сигнала `SIGKILL` или события OOM), транспортный уровень HQQ немедленно обнаруживает разрыв связи и возвращает типизированную ошибку `*rt.TransportError` из выполняемого вызова `Compress` или `Decompress`.
- Функции уровня пакета (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) автоматически определяют, что разделяемый рабочий процесс по умолчанию недоступен, запускают новый верифицированный экземпляр `zstd_server` при следующем вызове и возобновляют штатную работу.

## Структура репозитория

Кодовая база разделяет фасад, совместимый с `DataDog/zstd`, и низкоуровневые примитивы сессий и пакетной обработки `hqq-bindgen`:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # API Compress/Decompress, пул с автовосстановлением и хэши SHA-256
├── zstd_stream.go             # Потоковые Writer/Reader (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Обёртки Ctx, CDict и DDict без выделения памяти поверх hqq-bindgen
├── zstd_bulk.go               # Фрейминг CompressBulk и DecompressBulk за один цикл обмена
├── zstd.go                    # Сгенерированный hqq-bindgen Go-клиент для IDL-сервиса zstd
├── zstd.idl                   # Схема HQQ IDL с определением Context, CDict, DDict и RPC-методов
├── internal/embedded/         # Бинарные файлы //go:embed zstd_server с тегами платформ (6 целей ОС/архитектуры)
└── c/                         # Реализация сервера на C11 (zstd_server.c, zstd_hooks.c, main.c)
```

## Начало работы

Установите `gosuda.org/zstd` с помощью `go get` и используйте библиотеку с `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **Репозиторий GitHub**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Архитектура и бенчмарки**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **Ядро среды выполнения HQQ**: [https://gosuda.org/hqq](https://gosuda.org/hqq)