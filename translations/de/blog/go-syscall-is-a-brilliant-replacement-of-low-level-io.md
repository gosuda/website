---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Direkte Linux-System-Calls in Pure Go mit syscall.Syscall und unsafe.Pointer
description: Direktes Aufrufen von Linux-Kernel-System-Calls wie SYS_SYSINFO aus Pure Go unter Verwendung von ABI-aligned structs, unsafe.Pointer und des Standardpakets syscall ohne cgo.
language: de
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Zusammenfassung

Wir werden uns mit dem direkten System Call in Go befassen.
Da Go strenge Compiler-Fehler und einen rigiden GC bietet, ist es wesentlich vorteilhafter, Low-Level-Calls in Pure Go zu ersetzen.
Erfreulicherweise sind die meisten C-Funktionsaufrufe in Go auf fundierte und zeitgemäße Weise vollständig neu implementiert worden.
Betrachten wir dies näher.

## System Call

Ein System Call ist eine direkte Anfrage an das Betriebssystem.
Da ein System üblicherweise in einem rigiden, althergebrachten Stil verfasst ist, weil es unmittelbar auf der Hardware ausgeführt wird, müssen wir berücksichtigen, dass dessen Aufruf eine strikte und korrekte Form einer Anfrage übermitteln muss.
Daher müssen wir, selbst wenn wir einige Variablen nicht benötigen, die Größe unabhängig von deren Verwendung ausfüllen.
Überprüfen wir dies anhand eines vollständig funktionsfähigen Beispiels.

## Vollständiges Beispiel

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

Dieses Beispiel umfasst sämtliche Variablen und gibt umfangreiche Angaben zu den aktuellen Systeminformationen aus.
Wir können diesen Code mit einem Schließfach und einem Schlüssel vergleichen.
`syscall.SYS_SYSINFO` ist ein Schlüssel, der ein Schließfach öffnet, das sich im Inneren des Kernels befindet.
Folglich ist die Verwendung des korrekten Schlüssels für ein Schließfach von entscheidender Bedeutung.
Was geschieht, wenn wir `syscall.SYS_GETPID` für diesen Aufruf verwenden?
Hierbei handelt es sich um einen Schlüssel für ein Schließfach, das die Process ID enthält.
Dies wird versuchen, eine PID aus einem Speicherbereich für Systeminformationen abzurufen.
Infolgedessen können keine der Informationen korrekt gelesen werden; der Aufruf muss in einem fehlgeschlagenen Zustand zurückgegeben werden.

Nun müssen wir wissen, welche Elemente enthalten sind und in welcher Reihenfolge diese Elemente angeordnet sind.
Im ersten Platz eines Schließfachs befindet sich die Uptime mit einer Größe von 2^64.
Wenn wir versuchen, dies mit 2^32 auszulesen, wird die Bitfolge nicht vollständig erfasst.
Derartige partielle Binärdaten lassen sich nicht verwenden, sofern wir keine Low-Level-Kunstgriffe anwenden.

Nach dem Auslesen von 64 Bit an Binärdaten gelangen wir schließlich zum zweiten Platz.
Dieser kann nur dann präzise gelesen werden, wenn wir den vorhergehenden 64-Bit-Integer vollständig ausgelesen haben.

Durch die Wiederholung dieser strikten und logischen Abläufe zur Gewinnung korrekter Informationen aus einem System können wir die gelesenen Daten sachgerecht verarbeiten.

## Wie man 'Variablennamen' überspringt

Obwohl wir Variablen selbst nicht 'überspringen' können, ist es wichtig, zwischen verwendeten und verworfenen Variablen zu unterscheiden.
Wenn der Verwendungszweck des Programms hinreichend klar ist, empfiehlt es sich eher, namenlose Variablen als Platzhalter zu verwenden, als jeden Wert zu benennen, selbst wenn dieser dauerhaft ungenutzt bleibt.
Überprüfen wir dies anhand eines Beispiels, des "Free Memory Checker".

## Beispiel: Free Memory Checker

Bei der Überprüfung von Free Memory/Swaps benötigen wir keine weiteren Informationen, die andere Ressourcen anzeigen.
Um eine bessere Übersichtlichkeit zu erzielen, können anonyme Variablen angelegt werden, um bestimmte Speicherbereiche zu belegen.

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
	_         uint16  // anonyme und ungenutzte werden als _ markiert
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

Folglich werden die Variablen ohne Bezeichner ausgelesen.
Obwohl anonyme Werte tatsächlich in einer Datenstruktur gespeichert werden, finden sich im Code keine Bezeichner oder lesbaren Markierungen.

## Fazit

- Die Verwendung von Gos `syscall` und `unsafe` ist weiterhin sicherer als C/CGo
- Wenn Sie ein umfangreiches Projekt schreiben, das sich leicht erweitern lässt:
  - Erstellen Sie keine anonymen Variablen; vergeben Sie stattdessen für jedes Element einen eigenen Namen.
- Wenn Sie ein Projekt mit begrenztem Verwendungszweck schreiben:
  - Sie können anonyme Variablen verwenden, um Speicherbereiche zu belegen, die tatsächlich nicht genutzt werden.
- Gos `syscall` ist leistungsstark und modern für die Handhabung von Low-Level-Calls

## Weiterführende Literatur

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)
