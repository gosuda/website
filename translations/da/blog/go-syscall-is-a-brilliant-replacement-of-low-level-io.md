---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Direkte Linux system calls i ren Go med syscall.Syscall og unsafe.Pointer
description: Kald af Linux kernel system calls såsom SYS_SYSINFO direkte fra ren Go ved hjælp af ABI-aligned structs, unsafe.Pointer og standardpakken syscall uden cgo.
language: da
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Resumé

Vi vil undersøge direkte system calls i Go.
Da Go tilbyder strenge compiler errors og en rigid GC, er det væsentligt mere fordelagtigt at erstatte low-level calls i Pure Go.
Heldigvis er de fleste C function calls fuldt reimplementeret i Go på en hensigtsmæssig og tidssvarende måde.
Lad os betragte dette nærmere.

## System Call

Et system call er en direkte forespørgsel til operativsystemet.
Da systemet sædvanligvis er udformet i en rigid og traditionel stil, eftersom det afvikles direkte på hardwaren, skal det tages i betragtning, at kaldet skal levere en streng og korrekt udformet forespørgsel.
Selv hvis visse variables ikke er nødvendige, må størrelsen derfor stadig udfyldes uanset anvendelse.
Lad os undersøge dette ved hjælp af et fuldt funktionsdygtigt eksempel.

## Fuldt eksempel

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

Dette eksempel omfatter alle variables og udskriver omfattende information om de aktuelle systemoplysninger.
Vi kan sammenligne denne kode med et skab og en nøgle.
`syscall.SYS_SYSINFO` er en nøgle, der låser et skab op, som befinder sig inde i en kernel.
Derfor er det afgørende at anvende den korrekte nøgle til det pågældende skab.
Hvad sker der, hvis vi anvender `syscall.SYS_GETPID` til dette kald?
Dette er en nøgle til et skab, som indeholder Process ID.
Dette vil forsøge at hente et PID fra et område beregnet til systeminformation.
Som følge heraf kan ingen af oplysningerne læses korrekt; kaldet vil derfor returnere i en fejltilstand.

Dernæst skal vi vide, hvilke elementer der er indeholdt, og hvordan elementerne er ordnet.
På den første plads i skabet findes Uptime med en størrelse på 2^64.
Hvis vi forsøger at læse dette med 2^32, læses bit-sekvensen ikke fuldstændigt.
Vi kan ikke anvende sådanne partielle binary data, medmindre vi agter at skrive low-level tricks.

Efter læsning af 64 bits af binary data når vi omsider til den anden plads.
Den kan kun læses nøjagtigt, når vi først har læst den foregående 64-bit integer.

Ved at gentage disse strenge og logiske forløb for at indhente korrekt information fra et system kan vi håndtere de indlæste data korrekt.

## Sådan udelades 'variable names'

Selvom vi ikke kan 'udelade' selve variables, er det vigtigt at skelne mellem anvendte variables og dem, der kasseres.
Hvis programmets formål er tilstrækkelig klart, er det hensigtsmæssigt at anvende navnløse variables som placeholders frem for at navngive hver enkelt værdi, selvom de aldrig anvendes.
Lad os illustrere dette med et eksempel, "Free Memory Checker"

## Eksempel - Free Memory Checker

Ved kontrol af Free Memory/Swaps har vi ikke behov for øvrige oplysninger, der angiver andre ressourcer.
For at opnå større overskuelighed kan man oprette anonymous variables til at optage specifikke pladser.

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
	_         uint16  // anonyme og ubrugte er markeret med _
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

Følgelig indlæses variables uden navne.
Selvom anonymous værdier faktisk lagres i en structure, findes der ingen labels/læsbare markeringer i koden.

## Konklusion

- Anvendelse af Gos `syscall` og `unsafe` er fortsat sikrere end C/CGo
- Hvis man udvikler et omfattende projekt, der let kan udvides:
  - Opret ikke anonymous variables; tildel i stedet navne til hvert enkelt member.
- Hvis man udvikler et projekt med begrænset anvendelse:
  - Man kan anvende anonymous variables til at optage pladser, der reelt er ubrugte.
- Gos `syscall` er et kraftfuldt og moderne redskab til håndtering af low-level calls

## Videre læsning

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)