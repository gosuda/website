---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Analyse der AMD64-Assembly-Codegenerierung und Branch-Instruktionen von Go-Bedingungsanweisungen (if)
description: Ein Vergleich des Prozesses, in dem der Go-Compiler if-else-Bedingungsanweisungen in AMD64-Maschinencode-Branch-Instruktionen wie CMPQ, JGE und JMP übersetzt, mit den Ergebnissen der Branch-Codegenerierung eines C-Compilers (-O2).
language: de
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## Die If-Anweisung in der Sprache Go

Zunächst ist der Grund, weshalb wir uns für Go entschieden haben, dass Go unter den modernen Sprachen über den „ästhetischsten“ Assembly-Code verfügt und selbst im Vergleich zu klassischen Sprachen hinsichtlich der Effizienz seiner Konstrukte mitunter überlegen ist.

Nachdem wir in der vorherigen Lektion die Funktionsweise eines einfachen Go-Programms verstanden haben, vergleichen wir nun Go und Assembly unmittelbar Zeile für Zeile.

### Quellcode

Zunächst optimieren moderne Compiler, darunter nicht nur Go, sondern sogar GCC, automatisch Verzweigungsanweisungen weg, deren Verwendung keinen praktischen Nutzen besitzt. Da auch C-Compiler wie GCC und Clang beim Industriestandard -O2 überaus aggressive Optimierungen durchführen, ist seit dem späten 20. Jahrhundert endgültig eine Ära angebrochen, in der sich Programmierer nur schwer vorbehaltlos auf den Compiler verlassen können.

Folglich muss eine Bedingung vorgegeben werden, die der Compiler nur schwer vorhersagen und durch ein anderes Konstrukt ersetzen kann, damit die Betrachtung überhaupt aussagekräftig ist.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Würde man dies durch einen vorhersagbaren Ausdruck wie x = 10 ersetzen,
    // der eine Eliminierung der Verzweigung erlaubt, würde der Compiler
    // dies optimieren und die Verzweigung entfernen.
    // Um derartiges unmittelbar in Assembly zu betrachten, verwendet man daher
    // in C Optionen wie -O0 oder greift von vornherein auf externe Werte zurück,
    // die der Compiler nicht vorhersagen kann.
    // Da dieser Abschnitt jedoch moderne Programmierung behandelt, wird auf eine
    // Deaktivierung der binären Optimierung von Go verzichtet.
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

In diesem Fall wird die Verzweigungsanweisung unverändert in Maschinensprache übersetzt, da der Compiler die Eingabe nicht vorhersagen kann.

### Assembly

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

Mithilfe von go tool wird auf übersichtliche Weise einzeln angegeben, welche Anweisung mit welcher Assembly-Instruktion korrespondiert.

Da unser Schwerpunkt diesmal auf Vergleichs- und if-Verzweigungsanweisungen liegt, genügt es, wenige ausgewählte Zeilen näher zu betrachten.

### Die Instruktionen CMPQ & JL

Die Instruktion `CMPQ` dient dem Vergleich von Datentypen der Größe 4 Byte (4 Word); ihr Name leitet sich von **C**o**MP**are**Q**uadword ab und wird zu **CMPQ** abgekürzt.

Betrachtet man die Speicheradresse `0x47a84e`, so findet sich dort die Anweisung `CMPQ os.Args+8(SB), $0x2`.
In diesem Fall wird die Anzahl der dem Programm übergebenen Argumente mit dem Hexadezimalwert `0x2` (also schlicht 2) verglichen.

Anschließend wird über `JL` geprüft, ob die Anzahl der Argumente kleiner als 2 ist (d. h., ob allein das Programm selbst als Argument vorliegt), und nach dem Vergleich ein Sprung ausgeführt. Dies ergibt sich als Abkürzung von **J**ump, **L**ess than zu **JL**.
War die Anzahl der Argumente bei der vorangegangenen Vergleichsoperation kleiner als 2, erfolgt ein Sprung zur Adresse `0x47a8b0`, wobei sich in diesem Zusammenhang auch `JGE` findet.
Da in jener Anweisung jedoch das Register `AX` verwendet wird, ist es erforderlich, die Identität des darin gespeicherten Wertes zu klären.

### Die Instruktion MOVQ

Im nächsten Schritt wird tatsächlich das Register „CX“ genutzt, um die Startadresse der Daten zu speichern; dabei gilt es zu verstehen, wie nach dem Lesen der Adresse die eigentlichen Daten extrahiert werden sollen.

Im Bereich `0x47858`-`0x47863` wird diese Operation schrittweise vollzogen.

Zunächst wird die Startadresse des Argument-Arrays mittels der Instruktion `MOVQ os.Args(SB), CX` in das Register CX geladen. Hierzu ist das Verständnis des Typs string in Go erforderlich.

Der Typ `string` in Go ist ein `struct`, das sich aus zwei 8-Byte-Datenfeldern zu insgesamt 16 Byte zusammensetzt.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Visuell dargestellt entspricht dies der obigen Tabelle: In den ersten 8 Byte ist die Startadresse des string gespeichert, in den hinteren 8 Byte dessen Länge.

Folglich werden die Adresse des string im Register AX und die Länge des string im Register BX abgelegt.

### CALL

Bereits im vorherigen Beitrag stand bei den Funktionen der `runtime`-Familie die Instruktion CALL voran.
Sie steht vor Funktionen, die in Go aufgerufen werden, und bedeutet wörtlich CALL im Sinne des **Aufrufens** einer bestimmten Funktion. Anschließend wird über die CALL-Instruktion der string in eine Ganzzahl konvertiert; wobei der genaue Speicherort dieser Ganzzahl _in der Funktion abstrahiert und daher nicht sichtbar ist._

### Die Instruktionen CMPQ & JGE

Kehrt man nun zur früheren Adresse `0x47a86c` zurück, so vergleicht die Instruktion **die Adresse des string mit der Zahl `0xa` (dezimal 10)!**

Dies bedeutet, dass das betreffende Argument im weiteren Programmverlauf nicht mehr benötigt wird und daher **der Speicherplatz des string überschrieben wurde, um Raum für die ganzzahlige Variable `x` zu schaffen.**

Darin manifestiert sich die aggressive Optimierung, wie sie unter anderem in der Sprache Go vorgenommen wird.

Im Anschluss erscheint die Instruktion JGE, die Abkürzung für **J**ump, **G**reater or **E**quals. Folglich prüft diese Anweisung im Abgleich mit dem Vergleichsoperanden, ob der Wert größer oder gleich ist.

Somit liegt nicht die ursprüngliche Anweisung `x < 10` unmittelbar vor, sondern die **Vergleichsrichtung der Anweisung wurde zu `x < 10` umgekehrt!**
Der Grund dafür liegt darin, dass es auf Maschinensprachebene **intuitiver ist und eine Instruktion einspart**, bei Nichterfüllung der Bedingung präventiv zu springen, anstatt zunächst eine Prüfung auf Erfüllung vorzunehmen und anschließend erneut die Nichterfüllung abzufragen.

Da diese Optimierung ausgesprochen klassisch ist, tritt sie im Gegensatz zum obigen Beispiel von `strconv.Atoi` auch bei Compilern mit vergleichsweise niedrigem Optimierungsgrad häufig auf, sodass deren Kenntnis empfehlenswert ist.

Macht man sich diesen Umstand zunutze, lässt sich Quellcode erzeugen, der sich zwar auf Quelltextebene unterscheidet, auf Assembly-Ebene jedoch zu 100 % identisch ist.

### Beispiel für spiegelbildlichen Code

Mithilfe des nachfolgenden Bash-Skripts lassen sich zwei zu 100 % spiegelbildliche Quellcodes erstellen, um anschließend zu verifizieren, dass man, abgesehen von jeweils variierenden Metadaten, bei alleiniger Betrachtung von `main` exakt denselben Assembly-Code erhält.

```bash
#!/usr/bin/env bash

# 1. Vollständiges Zurücksetzen bestehender Rückstände und Verzeichnisse
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Erstellung des Quellcodes der ursprünglichen Version (main.go)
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

# 3. Erstellung des Quellcodes der spiegelbildlichen Version (main_from_asm.go)
# Vollständige symmetrische Synchronisation der Operatorstruktur, damit der Compiler exakt das Optimierungs-Template (JGE) verwendet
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

        // Wird 10 als Referenzwert herangezogen und die Struktur x < 10 beibehalten,
        // wählt der Compiler exakt denselben JGE-Mechanismus und dieselbe Blockanordnung wie bei main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Durchführung des jeweiligen Build-Vorgangs in identischer Verzeichnis- und Dateinamenumgebung
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Extraktion des reinen Assembly-Abschnitts der Funktion main.main mithilfe von go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Entfernung von virtuellen Adressen, Offsets und Maschinencode-Byte-Daten;
# Filterung auf den reinen Befehlssatz (Opcode & Operands), den die CPU ausführt
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Diff-Verifikation der Struktur beider Maschinencode-Befehlssätze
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

Führt man das Skript tatsächlich aus, erhält man die nachfolgende Ausgabe.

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

### Fazit

Es ließ sich feststellen, dass Programmiersprachen zwar zahlreiche Abstraktionen bereitstellen, sich hinter diesen Abstraktionen jedoch äußerst bemerkenswerte und aggressive Optimierungen verbergen. Darüber hinaus war es möglich, diesen Umstand umgekehrt auszunutzen und spiegelbildlichen Code zu verfassen, der sich im Quellcode unterscheidet, im Assembly jedoch identisch ist. Für Interessenten der Low-Level-Programmierung erscheint es daher bei der Konfrontation mit proprietärer Go-Software durchaus nicht unmöglich, den Assembly-Code unmittelbar zu zerlegen, zu analysieren und den Quellcode zu rekonstruieren.

## Nächste Lektion

In der nächsten Lektion wenden wir uns der Anweisung `select-case` zu, die einen weiteren reizvollen Aspekt neben der If-Anweisung bietet.
