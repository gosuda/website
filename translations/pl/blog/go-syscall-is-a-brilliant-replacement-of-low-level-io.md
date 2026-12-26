---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Bezpośrednie system calls w systemie Linux w czystym Go przy użyciu syscall.Syscall i unsafe.Pointer
description: Wywoływanie system calls jądra Linux, takich jak SYS_SYSINFO, bezpośrednio z pure Go przy użyciu ABI-aligned structs, unsafe.Pointer oraz standardowego pakietu syscall bez cgo.
language: pl
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Podsumowanie

Zapoznamy się z tematem bezpośredniego system call w języku Go.
Ponieważ Go zapewnia rygorystyczne błędy kompilatora oraz ścisły mechanizm GC, znacznie korzystniej jest zastępować wywołania low-level rozwiązaniami w pure Go.
Na szczęście większość wywołań funkcji języka C została w pełni zaimplementowana na nowo w Go, w rzetelny i współczesny sposób.
Przyjrzyjmy się temu zagadnieniu.

## System Call

System call stanowi bezpośrednie żądanie skierowane do systemu operacyjnego.
Z uwagi na fakt, że system operacyjny jest zazwyczaj pisany w rygorystycznym, tradycyjnym stylu, jako że działa bezpośrednio na sprzęcie, należy uwzględnić, iż jego wywołanie musi dostarczać ściśle określoną i poprawną postać żądania.
Z tego względu, nawet jeśli niektóre zmienne nie są potrzebne, wciąż konieczne jest wypełnienie odpowiedniego rozmiaru niezależnie od ich wykorzystania.
Sprawdźmy to na w pełni działającym przykładzie.

## Pełny przykład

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

Powyższy przykład uwzględnia wszystkie zmienne i wypisuje obszerne informacje na temat bieżącego stanu systemu.
Kod ten można porównać do skrytki oraz klucza.
`syscall.SYS_SYSINFO` jest kluczem, który otwiera skrytkę znajdującą się wewnątrz jądra systemu.
Z tego powodu kluczowe jest użycie właściwego klucza dla danej skrytki.
Co nastąpi, jeśli w tym wywołaniu użyjemy `syscall.SYS_GETPID`?
Jest to klucz do skrytki zawierającej Process ID.
Spowoduje to próbę odczytania PID z przestrzeni przeznaczonej na informacje o systemie.
W rezultacie żadna z informacji nie będzie mogła zostać odczytana poprawnie; wywołanie musi zakończyć się zwróceniem stanu błędu.

Następnie należy wiedzieć, jakie elementy znajdują się w środku oraz w jakiej kolejności są uporządkowane.
W pierwszym slocie skrytki znajduje się Uptime o rozmiarze 2^64.
Jeśli spróbujemy odczytać go jako wartość o rozmiarze 2^32, sekwencja bitów nie zostanie odczytana w całości.
Nie możemy wykorzystywać tego rodzaju częściowych danych binarnych, chyba że zamierzamy stosować sztuczki typu low-level.

Po odczytaniu 64 bitów danych binarnych przechodzimy wreszcie do drugiego slotu.
Może on zostać odczytany poprawnie wyłącznie wtedy, gdy wcześniej odczytaliśmy poprzednią liczbę typu integer o rozmiarze 64 bitów.

Powtarzając te rygorystyczne i logiczne kroki w celu uzyskania właściwych informacji z systemu, możemy poprawnie obsłużyć odczytane dane.

## Jak pomijać „nazwy zmiennych”

Chociaż nie można „pominąć” samych zmiennych, istotne jest rozróżnienie pomiędzy zmiennymi używanymi a odrzucanymi.
Jeżeli przeznaczenie programu jest wystarczająco jasne, lepiej jest stosować nienazwane zmienne jako wypełniacze miejsca, niż nadawać etykiety każdej wartości, nawet jeśli nigdy nie będzie ona wykorzystywana.
Sprawdźmy to na przykładzie programu „Free Memory Checker”.

## Przykład - Free Memory Checker

Podczas sprawdzania wolnej pamięci i przestrzeni Swap nie potrzebujemy pozostałych informacji wskazujących na inne zasoby.
Aby osiągnąć większą czytelność, można zdefiniować zmienne anonimowe w celu zajęcia określonej przestrzeni.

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
	_         uint16  // anonimowe i nieużywane pola są oznaczane jako _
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

W konsekwencji zmienne są odczytywane bez etykiet.
Chociaż wartości anonimowe są faktycznie przechowywane w strukturze, w kodzie nie ma żadnych etykiet ani czytelnych oznaczeń.

## Wnioski

- Korzystanie z pakietów `syscall` i `unsafe` w Go jest nadal bezpieczniejsze niż C/CGo
- Jeśli tworzysz rozbudowany projekt, który może być łatwo rozwijany:
  - Nie stosuj zmiennych anonimowych; nadawaj nazwy każdemu z pól.
- Jeśli tworzysz projekt o ograniczonym zastosowaniu:
  - Możesz używać zmiennych anonimowych do zajmowania miejsc, które w rzeczywistości nie są wykorzystywane.
- Pakiet `syscall` w Go jest potężnym i nowoczesnym narzędziem do obsługi wywołań low-level

## Dalsza lektura

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)