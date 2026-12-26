---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: syscall.Syscall과 unsafe.Pointer를 활용한 Pure Go에서의 직접적인 Linux System Call
description: cgo 없이 ABI에 정렬된 struct, unsafe.Pointer 및 표준 syscall 패키지를 사용하여 Pure Go에서 SYS_SYSINFO와 같은 Linux kernel system call을 직접 호출하는 방법.
language: ko
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## 요약

본 문서에서는 Go에서의 직접적인 system call에 대해 살펴봅니다.
Go는 엄격한 compiler 오류와 견고한 GC를 제공하므로, low-level call을 Pure Go로 대체하는 것이 훨씬 바람직합니다.
다행히 대부분의 C function call은 Go에서 우수하고 현대적인 방식으로 완전히 재구현되어 있습니다.
이를 살펴보겠습니다.

## System Call

System call은 operating system에 대한 직접적인 요청입니다.
System은 hardware 바로 위에서 실행되기 때문에 일반적으로 경직되고 구식인 스타일로 작성되어 있으므로, 해당 호출이 엄격하고 정확한 형식의 요청을 전달해야 한다는 점을 고려해야 합니다.
따라서 일부 variable이 필요하지 않더라도 사용 여부와 관계없이 그 size를 채워 넣어야 합니다.
완전히 동작하는 예제를 통해 확인해 보겠습니다.

## 전체 예제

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

이 예제는 모든 variable을 포함하며, 현재 system information에 대한 광범위한 정보를 출력합니다.
이 코드를 사물함과 열쇠에 비유할 수 있습니다.
`syscall.SYS_SYSINFO`는 kernel 내부에 있는 사물함을 여는 열쇠입니다.
그러므로 사물함에 맞는 올바른 열쇠를 사용하는 것이 중요합니다.
이 호출에 `syscall.SYS_GETPID`를 사용하면 어떻게 될까요?
이것은 Process ID를 담고 있는 사물함의 열쇠입니다.
이는 system information을 위한 공간에서 PID를 가져오려고 시도하게 됩니다.
그 결과 어떠한 정보도 올바르게 읽을 수 없게 되며, 해당 호출은 실패 상태로 반환되어야 합니다.

이제 어떤 항목이 포함되어 있는지, 그리고 항목들이 어떤 순서로 배치되어 있는지 알아야 합니다.
사물함의 첫 번째 slot에는 2^64 크기의 Uptime이 있습니다.
이를 2^32로 읽으려고 하면 bit sequence가 완전히 읽히지 않습니다.
low-level 기법을 작성하지 않는 이상 이러한 종류의 부분적인 binary는 사용할 수 없습니다.

64 bit의 binary data를 읽은 후에야 비로소 두 번째 slot에 도달하게 됩니다.
이는 이전의 64-bit 크기 integer를 읽었을 때에만 정확하게 읽을 수 있습니다.

System으로부터 올바른 정보를 얻기 위해 이러한 엄격하고 논리적인 흐름을 반복함으로써, 읽어 들인 data를 적절히 처리할 수 있습니다.

## 'variable 이름'을 생략하는 방법

비록 variable 자체를 '생략'할 수는 없지만, 사용되는 variable과 폐기되는 variable을 구분하는 것은 중요합니다.
Program의 용도가 충분히 명확하다면, 영원히 사용되지 않는 각 값에 이름을 붙이는 것보다 이름 없는 variable을 placeholder로 사용하는 것이 더 낫습니다.
"Free Memory Checker" 예제를 통해 이를 확인해 보겠습니다.

## 예제 - Free Memory Checker

Free Memory/Swap을 확인할 때는 다른 resource를 나타내는 기타 정보가 필요하지 않습니다.
더 나은 가독성을 확보하기 위해, 특정 공간을 유지하는 anonymous variable을 생성할 수 있습니다.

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
	_         uint16  // 익명이며 사용되지 않는 항목은 _로 표시됩니다.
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

결과적으로 variable은 label 없이 읽힙니다.
Anonymous 값이 실제로는 structure 내부에 저장되지만, code상에는 label이나 식별 가능한 표시가 존재하지 않습니다.

## 결론

- Go의 `syscall`과 `unsafe`를 사용하는 것은 여전히 C/CGo보다 더 안전합니다.
- 쉽게 확장될 수 있는 대규모 project를 작성하고 있다면:
  - Anonymous variable을 만들지 말고, 각 member에 대한 이름을 지정하십시오.
- 제한된 용도의 project를 작성하고 있다면:
  - 실제로 사용되지 않는 공간을 유지하기 위해 anonymous variable을 사용할 수 있습니다.
- Go의 `syscall`은 low-level call을 처리하기에 강력하고 현대적입니다.

## 추가 자료

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)