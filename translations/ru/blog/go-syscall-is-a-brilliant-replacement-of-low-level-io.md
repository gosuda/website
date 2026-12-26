---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Прямые system call в Linux на Pure Go с использованием syscall.Syscall и unsafe.Pointer
description: Вызов system call ядра Linux, таких как SYS_SYSINFO, напрямую из Pure Go с применением выровненных по ABI структур, unsafe.Pointer и стандартного пакета syscall без cgo.
language: ru
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Краткое содержание

В данном материале рассматриваются прямые system call в Go.
Поскольку Go обеспечивает строгие ошибки компиляции и жесткий GC, значительно предпочтительнее заменять low-level вызовы реализациями на Pure Go.
К счастью, большинство вызовов функций C полностью переработаны в Go в качественном и современном виде.
Рассмотрим этот механизм подробнее.

## System Call

System call представляет собой прямой запрос к операционной системе.
Поскольку система, как правило, написана в строгом, традиционном стиле вследствие непосредственного взаимодействия с аппаратным обеспечением, необходимо учитывать, что такой вызов должен передавать запрос в точной и корректной форме.
Следовательно, даже если некоторые переменные не требуются, соответствующий размер все равно должен быть заполнен независимо от факта использования.
Проверим это на полностью рабочем примере.

## Полный пример

```go
package main
import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	Uptime    int64
	Loads     [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	Procs     uint16
	Pad       uint16
	_         [4]byte
	Totalhigh uint64
	Freehigh  uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	scale := float64(1 << 16)
	fmt.Printf("Uptime: %d seconds\n", info.Uptime)
	fmt.Printf("Load Average: %.2f %.2f %.2f\n",
		float64(info.Loads[0])/scale,
		float64(info.Loads[1])/scale,
		float64(info.Loads[2])/scale)
	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Processes: %d\n", info.Procs)
}
```

Данный пример включает все переменные и выводит подробную информацию о текущем состоянии системы.
Этот код можно сопоставить с ячейкой хранения и ключом.
`syscall.SYS_SYSINFO` является ключом, который открывает ячейку, расположенную внутри ядра.
Поэтому крайне важно использовать правильный ключ для соответствующей ячейки.
Что произойдет при использовании `syscall.SYS_GETPID` для этого вызова?
Это ключ от ячейки, содержащей идентификатор процесса (Process ID).
В таком случае будет предпринята попытка получить PID из области памяти, предназначенной для системной информации.
В результате ни один из фрагментов информации не сможет быть считан корректно; вызов должен завершиться в состоянии ошибки.

Далее необходимо знать, какие именно элементы содержатся в структуре и в каком порядке они расположены.
В первой ячейке располагается Uptime размером 2^64.
При попытке считать это значение с размером 2^32 последовательность битов не будет прочитана полностью.
Использование подобных частичных бинарных данных невозможно без применения low-level приемов.

После считывания 64 бит бинарных данных мы наконец переходим ко второй ячейке.
Она может быть прочитана точно только после того, как было считано предыдущее 64-битное целое число.

Повторяя столь строгие и логичные последовательности действий для получения надлежащей информации от системы, можно корректно обрабатывать считанные данные.

## Как пропускать «имена переменных»

Несмотря на невозможность «пропустить» сами переменные, важно различать используемые и отбрасываемые переменные.
Если назначение программы достаточно очевидно, целесообразнее применять безымянные переменные в качестве заполнителей, нежели присваивать имена каждому значению, даже если оно никогда не будет использоваться.
Рассмотрим это на примере программы «Проверка свободной памяти» (Free Memory Checker).

## Пример: Free Memory Checker

При проверке свободной памяти и раздела подкачки (Free Memory/Swaps) отсутствует необходимость в иной информации, отражающей другие ресурсы.
Для достижения лучшей читаемости можно объявлять анонимные переменные с целью резервирования определенных областей памяти.

```go
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	_          int64
	_         [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	_         uint16  // анонимные и неиспользуемые поля обозначаются как _
	_         uint16
	_         [4]byte
	_         uint64
	_         uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
}
```

Следовательно, переменные считываются без именованных меток.
Хотя анонимные значения фактически сохраняются в структуре, в коде отсутствуют какие-либо метки или читаемые обозначения.

## Заключение

- Использование пакетов `syscall` и `unsafe` в Go по-прежнему безопаснее, чем применение C/CGo
- При разработке крупного проекта, который легко расширяется:
  - Не следует создавать анонимные переменные; необходимо задавать имена для каждого члена структуры.
- При разработке проекта с ограниченной областью применения:
  - Допустимо использовать анонимные переменные для резервирования фактически неиспользуемых областей памяти.
- Пакет `syscall` в Go представляет собой мощный и современный инструмент для обработки low-level вызовов

## Дополнительные материалы

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)