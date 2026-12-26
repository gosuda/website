---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Struktura runtime języków zarządzanych oraz analiza kodu asemblera AMD64 dla pliku binarnego Go
description: Porównanie modeli wykonywania języków zarządzanych i niezarządzanych oraz analiza mechanizmu sprawdzania stosu i struktury wywołań funkcji runtime w pliku binarnym Go na podstawie kodu asemblera AMD64 wyodrębnionego za pomocą go tool objdump.
language: pl
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Czym jest język zarządzany?

Język zarządzany, w przeciwieństwie do języka niezarządzanego, czyli takiego, który zasadniczo jedynie wykonuje logikę napisaną przez programistę bez znacznego odbiegania od niej, realizuje w warstwie runtime takie mechanizmy jak GC, optymalizacja runtime, green threads oraz obsługa współbieżności, dzięki czemu użytkownik nie musi zajmować się ryzykownym zarządzaniem niskopoziomowym.
Zaletą takich języków jest możliwość pełnego skoncentrowania się na logice biznesowej podczas wytwarzania oprogramowania, jednak z drugiej strony rzeczywiste zachowanie programu może odbiegać od intuicji programisty, co niekiedy wymaga precyzyjnego dostrajania warstwy runtime.
W pierwszej kolejności przyjrzyjmy się językowi Go, który spośród języków zarządzanych najwierniej realizuje filozofię minimalistyczną i generuje przejrzysty, wierny intencji kod asemblera.

### Struktura pliku binarnego języka Go

| .text                      | .data              | .gopclntab, .typelink itd. |
| -------------------------- | ------------------ | -------------------------- |
| Kod maszynowy do wykonania | Przechowywane dane | Sekcje runtime języka      |

Ponieważ język Go nie tłumaczy kodu napisanego przez użytkownika w sposób 1:1 na kod maszynowy, logika zawarta w sekcji .text jest ściśle powiązana z sekcjami runtime języka.
Ponadto w kodzie asemblera sekcji .text umieszczane są funkcje takie jak runtime.printnl(), których użytkownik nie napisał bezpośrednio.
Poprzez takie automatyczne wstawianie kodu język Go uwalnia programistę od konieczności ręcznego zarządzania.

### Analiza wyłącznie funkcji main w języku Go

Najpierw utwórzmy prosty przykładowy plik źródłowy main.go i przeanalizujmy funkcję main **na maszynie AMD64**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Następnie kompilujemy go w następujący sposób.

```bash
go build main.go

```

Język Go udostępnia narzędzie go tool w celu ułatwienia debugowania niskopoziomowego.
Aby za pomocą go tool wyświetlić wyłącznie kod asemblera funkcji main z pakietu głównego, należy wprowadzić następujące polecenie.

```bash
go tool objdump -s "main\.main" ./main

```

### Kod asemblera

```go
TEXT main.main(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:7             0x468f60                493b6610                CMPQ SP, 0x10(R14)
  main.go:7             0x468f64                762f                    JBE 0x468f95
  main.go:7             0x468f66                55                      PUSHQ BP
  main.go:7             0x468f67                4889e5                  MOVQ SP, BP
  main.go:7             0x468f6a                4883ec10                SUBQ $0x10, SP
  main.go:8             0x468f6e                90                      NOPL
  main.go:4             0x468f6f                e8cca3fcff              CALL runtime.printlock(SB)
  main.go:4             0x468f74                488d05da290100          LEAQ 0x129da(IP), AX
  main.go:4             0x468f7b                bb0b000000              MOVL $0xb, BX
  main.go:4             0x468f80                e83bacfcff              CALL runtime.printstring(SB)
  main.go:4             0x468f85                e8f6a5fcff              CALL runtime.printnl(SB)
  main.go:4             0x468f8a                e811a4fcff              CALL runtime.printunlock(SB)
  main.go:9             0x468f8f                4883c410                ADDQ $0x10, SP
  main.go:9             0x468f93                5d                      POPQ BP
  main.go:9             0x468f94                c3                      RET
  main.go:7             0x468f95                e8e6afffff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:7             0x468f9a                ebc4                    JMP main.main(SB)

```

- Za pomocą instrukcji CMPQ następuje porównanie wartości stack guard znajdującej się wewnątrz rejestru bloku kontrolnego goroutine (R14) z bieżącym wskaźnikiem stosu (SP) w celu sprawdzenia, czy dostępna przestrzeń ramki stosu bieżącej goroutine jest wystarczająca; w przypadku jej niedoboru wykonywany jest skok (JBE) pod adres 0x468f95 będący entrypointem odpowiedzialnym za rozszerzenie stosu.
- W celu zachowania poprzedniego wskaźnika bazy (BP) jest on odkładany na stos za pomocą instrukcji PUSHQ BP.
- Bieżący wskaźnik stosu (SP) zostaje skopiowany do rejestru wskaźnika bazy (BP), co utrwala punkt odniesienia stosu na początku funkcji.
- Następnie przydzielane jest 16 bajtów przestrzeni na stosie dla zmiennych lokalnych (SUBQ $0x10, SP), a za pomocą instrukcji NOPL wstawiana jest operacja pusta w celu wyrównania do pamięci cache procesora CPU.
- W celu synchronizacji wewnętrznego standardowego wyjścia ciągów znaków w runtime Go wywoływana jest funkcja runtime.printlock(SB), która zakłada blokadę (lock).
- Za pomocą instrukcji LEAQ początkowy adres stałego ciągu znaków ("Hello World") zapisywany jest w rejestrze ogólnego przeznaczenia AX, który zgodnie ze specyfikacją Go ABI pełni funkcję pierwszego parametru.
- Następnie wartość określająca długość ciągu znaków zostaje zapisana w rejestrze drugiego parametru BX. (MOVL $0xb, BX, czyli 11 w systemie dziesiętnym)
- Wywołanie funkcji runtime.printstring(SB) wypisuje ciąg znaków na konsoli na podstawie przekazanych informacji w rejestrach AX (adres danych) oraz BX (długość).
- W celu obsługi znaku nowej linii wywoływana jest funkcja runtime.printnl(SB).
- Ponieważ operacja wypisywania została zakończona, blokada jest zwalniana poprzez wywołanie runtime.printunlock(SB).
- Za pomocą instrukcji ADDQ $0x10, SP przywracane jest przydzielone wcześniej 16 bajtów pamięci stosu.
- Instrukcja POPQ BP odtwarza poprzedni wskaźnik bazy.
- Za pomocą instrukcji RET sterowanie wraca do miejsca wywołania funkcji.
- Jeżeli podczas początkowego sprawdzenia stosu stwierdzono brak wystarczającej przestrzeni, wywoływana jest funkcja runtime.morestack_noctxt.abi0(SB) spod adresu 0x468f95, która zgodnie z naturą języka zarządzanego dynamicznie rozszerza stos w warstwie runtime.
- Po zakończeniu rozszerzania stosu następuje powrót (JMP) do punktu wejścia funkcji main.main(SB).
  Jak widać, kod asemblera logiki biznesowej jest stosunkowo przejrzysty, z dołączoną jedynie cienką warstwą zarządzania runtime.

### Bez optymalizacji

Powyższa postać jest wynikiem optymalizacji dokonanej przez kompilator Go, który automatycznie zastosował inlining dwóch oddzielnych funkcji. Jednak w celach edukacyjnych w tym przypadku wyłączymy inlining funkcji sayHello.
Aby to osiągnąć, należy skompilować kod źródłowy z następującą flagą.

```bash
go build -gcflags="-l" main.go

```

Po wyświetleniu wyniku w powłoce shell można zaobserwować powtarzający się kod asemblera.

```bash
yjlee@elegant:~/compare-assembly/go$ go build -gcflags="-l" main.go

go tool objdump -s "main\.sayHello" ./main
TEXT main.sayHello(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:3             0x468f60                493b6610               CMPQ SP, 0x10(R14)
  main.go:3             0x468f64                7636                   JBE 0x468f9c
  main.go:3             0x468f66                55                     PUSHQ BP
  main.go:3             0x468f67                4889e5                 MOVQ SP, BP
  main.go:3             0x468f6a                4883ec10               SUBQ $0x10, SP
  main.go:5             0x468f6e                4889442420             MOVQ AX, 0x20(SP)
  main.go:5             0x468f73                48895c2428             MOVQ BX, 0x28(SP)
  main.go:4             0x468f78                e8c3a3fcff             CALL runtime.printlock(SB)
  main.go:4             0x468f7d                488b442420             MOVQ 0x20(SP), AX
  main.go:4             0x468f82                488b5c2428             MOVQ 0x28(SP), BX
  main.go:4             0x468f87                e834acfcff             CALL runtime.printstring(SB)
  main.go:4             0x468f8c                e8efa5fcff             CALL runtime.printnl(SB)
  main.go:4             0x468f91                e80aa4fcff             CALL runtime.printunlock(SB)
  main.go:5             0x468f96                4883c410               ADDQ $0x10, SP
  main.go:5             0x468f9a                5d                     POPQ BP
  main.go:5             0x468f9b                c3                     RET
  main.go:3             0x468f9c                4889442408             MOVQ AX, 0x8(SP)
  main.go:3             0x468fa1                48895c2410             MOVQ BX, 0x10(SP)
  main.go:3             0x468fa6                e8d5afffff             CALL runtime.morestack_noctxt.abi0(SB)
  main.go:3             0x468fab                488b442408             MOVQ 0x8(SP), AX
  main.go:3             0x468fb0                488b5c2410             MOVQ 0x10(SP), BX
  main.go:3             0x468fb5                eba9                   JMP main.sayHello(SB)

```

Po wyłączeniu mechanizmu inlining wstawiane są dodatkowe operacje MOVQ, które w celu zachowania parametrów (AX, BX) zgodnie z konwencją wywołań funkcji ponownie ładują wartości pod przesunięcia względem wskaźnika stosu, takie jak 0x20(SP).
Potwierdza to zatem, że przedmiotem optymalizacji kompilatora są właśnie tego rodzaju zbędne operacje przenoszenia w pamięci oraz narzut wynikający z wywołań funkcji.

### W kolejnej części

W kolejnej części omówione zostaną instrukcje if oraz switch w języku Go. Jeśli czas na to pozwoli, w przyszłości planowana jest również analiza sekcji runtime języka Go.