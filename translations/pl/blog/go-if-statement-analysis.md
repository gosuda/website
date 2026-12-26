---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Analiza generowania kodu Assembly AMD64 i instrukcji rozgałęzień dla instrukcji warunkowej if w języku Go
description: Porównanie procesu tłumaczenia instrukcji warunkowych if-else przez kompilator języka Go na instrukcje rozgałęzień kodu maszynowego AMD64, takie jak CMPQ, JGE i JMP, z wynikami generowania kodu rozgałęzień przez kompilator języka C (-O2).
language: pl
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## Instrukcja if w języku Go

Przede wszystkim powodem wyboru języka Go jest fakt, że spośród nowoczesnych języków programowania posiada on najbardziej „estetyczny” kod Assembly, a nawet w porównaniu z językami klasycznymi efektywność jego konstrukcji składniowych bywa niekiedy przytłaczająco wyższa.

Skoro w poprzednim wykładzie omówiono sposób działania prostego programu w języku Go, należy teraz bezpośrednio porównać kod źródłowy Go oraz odpowiadający mu kod Assembly linia po linii.

### Kod źródłowy

Na wstępie warto zauważyć, że choć dotyczy to również języka Go, nowoczesne kompilatory, w tym GCC, automatycznie optymalizują instrukcje rozgałęzień, których użycie nie ma praktycznego uzasadnienia. Ponieważ kompilatory języka C, takie jak GCC czy Clang, przeprowadzają bardzo agresywną optymalizację już na poziomie standardowej dla branży opcji -O2, epoka, w której programista nie może w pełni ufać kompilatorowi, ostatecznie ukształtowała się już pod koniec XX wieku.

W związku z tym, aby analiza miała przynajmniej merytoryczne znaczenie, należy zdefiniować warunek trudny do przewidzenia przez kompilator i przekształcenia w inną konstrukcję.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Jeżeli zastąpić to przewidywalną wartością, taką jak x = 10, pozwalającą usunąć rozgałęzienie,
    // kompilator zoptymalizuje kod i wyeliminuje rozgałęzienie.
    // Dlatego też, aby bezpośrednio obejrzeć taki kod w języku Assembly, w języku C stosuje się opcję -O0 lub podobną,
    // bądź od samego początku wykorzystuje wartość zewnętrzną nieprzewidywalną dla kompilatora;
    // ponieważ jednak niniejsza sekcja dotyczy programowania nowoczesnego,
    // nie stosuje się tu wyłączania optymalizacji binarnej w języku Go.
    if len(os.Args) < 2 {
        return
    }
    x, _ := strconv.Atoi(os.Args[1])

    if x < 10 {
        println("X is smaller than 10")
    } else {
        println("X is larger or same as 10")
    }
}
```

W tym przypadku kompilator nie jest w stanie przewidzieć danych wejściowych, dlatego instrukcja rozgałęzienia zostaje przetłumaczona bezpośrednio na kod maszynowy.

### Język Assembly

```asm
TEXT main.main(SB) /home/yjlee/introduction-to-golang/learn-golang/if-and-switch/golang-if/main.go
  main.go:8             0x47a840                493b6610                CMPQ SP, 0x10(R14)
  main.go:8             0x47a844                7670                    JBE 0x47a8b6
  main.go:8             0x47a846                55                      PUSHQ BP
  main.go:8             0x47a847                4889e5                  MOVQ SP, BP
  main.go:8             0x47a84a                4883ec10                SUBQ $0x10, SP
  main.go:15            0x47a84e                48833d12fb0a0002        CMPQ os.Args+8(SB), $0x2
  main.go:15            0x47a856                7c58                    JL 0x47a8b0
  main.go:15            0x47a858                488b0d01fb0a00          MOVQ os.Args(SB), CX
  main.go:18            0x47a85f                488b4110                MOVQ 0x10(CX), AX
  main.go:18            0x47a863                488b5918                MOVQ 0x18(CX), BX
  main.go:18            0x47a867                e834e8ffff              CALL strconv.Atoi(SB)
  main.go:20            0x47a86c                4883f80a                CMPQ AX, $0xa
  main.go:20            0x47a870                7d1d                    JGE 0x47a88f
  main.go:21            0x47a872                e809befbff              CALL runtime.printlock(SB)
  main.go:21            0x47a877                488d0519f50100          LEAQ 0x1f519(IP), AX
  main.go:21            0x47a87e                bb15000000              MOVL $0x15, BX
  main.go:21            0x47a883                e878c6fbff              CALL runtime.printstring(SB)
  main.go:21            0x47a888                e853befbff              CALL runtime.printunlock(SB)
  main.go:21            0x47a88d                eb1b                    JMP 0x47a8aa
  main.go:23            0x47a88f                e8ecbdfbff              CALL runtime.printlock(SB)
  main.go:23            0x47a894                488d05c8040200          LEAQ 0x204c8(IP), AX
  main.go:23            0x47a89b                bb1a000000              MOVL $0x1a, BX
  main.go:23            0x47a8a0                e85bc6fbff              CALL runtime.printstring(SB)
  main.go:23            0x47a8a5                e836befbff              CALL runtime.printunlock(SB)
  main.go:25            0x47a8aa                4883c410                ADDQ $0x10, SP
  main.go:25            0x47a8ae                5d                      POPQ BP
  main.go:25            0x47a8af                c3                      RET
  main.go:16            0x47a8b0                4883c410                ADDQ $0x10, SP
  main.go:16            0x47a8b4                5d                      POPQ BP
  main.go:16            0x47a8b5                c3                      RET
  main.go:8             0x47a8b6                e845f0feff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:8             0x47a8bb                eb83                    JMP main.main(SB)
```

Narzędzie go tool w przejrzysty sposób wskazuje, która konstrukcja źródłowa odpowiada poszczególnym instrukcjom Assembly.

Ponieważ przedmiotem niniejszej analizy są instrukcje porównania oraz rozgałęzienia warunkowe if, wystarczy zwrócić uwagę na kilka wybranych linii.

### Instrukcja CMPQ i instrukcja JL

Instrukcja `CMPQ` służy do porównywania typów danych o rozmiarze 4 bajtów (4 słów), a jej nazwa wywodzi się ze skrótu wyrażenia **C**o**MP**are**Q**uadword, czyli **CMPQ**.

Pod adresem pamięci `0x47a84e` znajduje się instrukcja `CMPQ os.Args+8(SB), $0x2`.
W tym przypadku porównywana jest liczba argumentów przekazanych programowi z wartością szesnastkową `0x2` (czyli po prostu z liczbą 2).

Następnie za pomocą instrukcji `JL` wykonywany jest skok po porównaniu, sprawdzający, czy liczba argumentów jest mniejsza niż 2 (to znaczy, czy jedynym argumentem jest sam program). Jest to skrót od wyrażenia **J**ump, **L**ess than, zapisywany jako **JL**.
Jeżeli w wyniku wcześniejszej operacji porównania liczba argumentów okazała się mniejsza niż 2, następuje skok pod adres `0x47a8b0`, w którym znajduje się `JGE`.
Ponieważ jednak instrukcja ta wykorzystuje rejestr `AX`, konieczne jest ustalenie charakteru wartości przechowywanej w tym rejestrze.

### Instrukcja MOVQ

W dalszej kolejności należy zrozumieć, w jaki sposób rejestr `CX` służy do przechowywania adresu początkowego danych oraz jak po odczytaniu tego adresu następuje wyodrębnienie właściwej wartości.

Zakres adresów `0x47858`-`0x47863` realizuje tę operację etapowo.

Najpierw adres początkowy tablicy argumentów zostaje załadowany do rejestru CX za pomocą instrukcji `MOVQ os.Args(SB), CX`. Na tym etapie niezbędne jest zrozumienie typu `string` w języku Go.

Typ `string` w języku Go jest strukturą (`struct`) składającą się z dwóch 8-bajtowych pól, co łącznie daje 16 bajtów.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

W ujęciu wizualnym przedstawia się to jak powyżej: pierwsze 8 bajtów przechowuje adres początkowy ciągu znaków, natomiast kolejne 8 bajtów określa jego długość.

W konsekwencji adres ciągu znaków zostaje zapisany w rejestrze AX, a jego długość w rejestrze BX.

### CALL

Również w poprzednim wpisie przy funkcjach z pakietu `runtime` pojawiała się instrukcja CALL.
Występuje ona przed funkcjami wywoływanymi w języku Go i oznacza dosłownie **wywołanie** określonej funkcji, zgodnie ze znaczeniem słowa CALL. Następnie za pomocą funkcji wywołanej przez CALL następuje konwersja ciągu znaków na liczbę całkowitą, przy czym miejsce zapisu tej liczby całkowitej jest _wyabstrahowane wewnątrz funkcji i niewidoczne na tym poziomie_.

### Instrukcja CMPQ i instrukcja JGE

Powracając do wcześniejszego adresu `0x47a86c`, instrukcja ta **porównuje adres ciągu znaków z liczbą `0xa` (dziesiętnie 10)!**

Oznacza to, że ponieważ dany argument nie jest już dalej wykorzystywany w programie, **jego miejsce zostało nadpisane w celu utworzenia przestrzeni dla zmiennej całkowitej `x`.**

Właśnie na tym polega istota agresywnej optymalizacji stosowanej w językach takich jak Go.

Następnie pojawia się instrukcja JGE, będąca skrótem od wyrażenia **J**ump, **G**reater or **E**quals. Konstrukcja ta sprawdza zatem, czy porównywana wartość jest większa lub równa wartości odniesienia.

Z tego powodu nie odpowiada ona bezpośrednio zapisowi `x < 10`, lecz jako `x < 10` **kierunek porównania w instrukcji zostaje odwrócony!**
Wynika to z faktu, że w kodzie maszynowym prewencyjne pominięcie bloku w przypadku niespełnienia warunku jest **bardziej intuicyjne i oszczędza jedną instrukcję** w porównaniu z jednokrotnym sprawdzeniem spełnienia warunku, a następnie ponownym sprawdzeniem, czy nie został on spełniony.

Optymalizacja ta ma charakter klasyczny, dlatego w przeciwieństwie do przedstawionego powyżej przykładu z `strconv.Atoi` jest to wzorzec często spotykany nawet w kompilatorach o stosunkowo niskim poziomie optymalizacji, co czyni go wartym zapamiętania.

Wykorzystując tę właściwość, można uzyskać kod źródłowy różniący się składniowo, lecz w 100% identyczny na poziomie języka Assembly.

### Przykład kodu lustrzanego

Poniższy skrypt Bash tworzy dwa w pełni lustrzane kody źródłowe, a następnie weryfikuje, że po odrzuceniu zmiennych metadanych i ograniczeniu analizy do funkcji `main` uzyskiwany kod Assembly jest dokładnie identyczny.

```bash
#!/usr/bin/env bash

# 1. Całkowite usunięcie istniejących plików pozostałych i katalogów
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Utworzenie oryginalnej wersji kodu źródłowego (main.go)
echo "[2/6] Generating main.go..."
cat << 'EOF' > main.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        if x < 10 {
                println(s1)
        } else {
                println(s2)
        }
}
EOF

# 3. Utworzenie lustrzanej wersji kodu źródłowego (main_from_asm.go)
# Pełna symetryczna synchronizacja struktury operatorów, aby kompilator użył tego samego szablonu optymalizacji (JGE)
echo "[3/6] Generating main_from_asm.go..."
cat << 'EOF' > main_from_asm.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        // Zachowanie struktury x < 10 względem wartości odniesienia 10 powoduje, że kompilator
        // przyjmuje dokładnie ten sam mechanizm JGE oraz układ bloków co w pliku main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Kompilacja obu źródeł w tym samym środowisku ścieżki katalogu i nazwy pliku
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Wyodrębnienie czystej funkcji main.main w języku Assembly za pomocą go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Usunięcie adresów wirtualnych, przesunięć oraz danych tekstowych bajtów kodu maszynowego
# i filtrowanie wyłącznie czystych pól zestawu instrukcji (Opcode & Operands) wykonywanych przez CPU
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Weryfikacja różnic w strukturze obu zestawów instrukcji maszynowych za pomocą diff
echo "[6/6] Verifying assembly structural integrity via diff..."
echo "------------------------------------------------------------"
if diff orig_pure.asm asm_pure.asm > /dev/null; then
    echo "===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <==="
    echo "컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다."
else
    echo "===> [실패] 어셈블리 명령어 구조에 차이점이 발견되었습니다. <==="
    diff -u orig_pure.asm asm_pure.asm
fi
echo "------------------------------------------------------------"
```

Po rzeczywistym uruchomieniu powyższego kodu można uzyskać następujące informacje:

```text
[1/6] Cleaning up old artifacts...
[2/6] Generating main.go...
[3/6] Generating main_from_asm.go...
[4/6] Compiling both sources inside 'test_dir'...
[5/6] Extracting main.main assembly sections...
[6/6] Verifying assembly structural integrity via diff...
------------------------------------------------------------
===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <===
컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다.
------------------------------------------------------------
```

### Wnioski

Przeprowadzona analiza wykazała, że choć języki programowania oferują liczne warstwy abstrakcji, za nimi kryją się niezwykle interesujące i agresywne optymalizacje. Ponadto poprzez odwrotne wykorzystanie tych mechanizmów możliwe było utworzenie kodu lustrzanego o odmiennej postaci źródłowej, lecz identycznym kodzie Assembly. Dla osób zainteresowanych programowaniem niskopoziomowym, w przypadku napotkania zastrzeżonego oprogramowania napisanego w języku Go, bezpośrednia dezasemblacja i analiza kodu Assembly w celu odtworzenia kodu źródłowego nie wydają się zadaniem niemożliwym.

## Następny wykład

W kolejnym wykładzie omówiona zostanie instrukcja `select-case`, która stanowi odmienne, równie interesujące zagadnienie w porównaniu z instrukcją if.
