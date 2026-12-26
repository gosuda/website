---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Runtime-Struktur von Managed Languages und Analyse des AMD64-Assembly von Go-Binaries
description: Ein Vergleich der Ausführungsmodelle von Managed Languages und Unmanaged Languages sowie eine Analyse des Stack-Checks und der Aufrufstruktur von Runtime-Funktionen in Go-Binaries anhand des mit go tool objdump extrahierten AMD64-Assembly.
language: de
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Was ist eine Managed Language?

Eine Managed Language ist eine Sprache, die im Gegensatz zu einer Unmanaged Language, also einer Sprache, die lediglich ohne wesentliche Abweichung die vom Programmierer verfasste Logik ausführt, GC, Runtime-Optimierungen, Green Threads, Concurrency-Verarbeitung und dergleichen in der Runtime ausführt und den Benutzer somit von der Notwendigkeit einer risikobehafteten Low-Level-Verwaltung befreit.
Solche Sprachen bieten einerseits den Vorteil, dass man sich bei der Entwicklung ausschließlich auf die Business Logic konzentrieren kann; andererseits kann das tatsächliche Programmverhalten von der Intuition des Programmierers abweichen, sodass zuweilen ein präzises Runtime-Tuning erforderlich ist.
Zunächst soll die Sprache Go betrachtet werden, die unter den Managed Languages der minimalistischen Philosophie am konsequentesten folgt und ein transparentes Assembly erzeugt.

### Binary-Struktur der Sprache Go

| .text                        | .data                | .gopclntab, .typelink usw. |
| ---------------------------- | -------------------- | -------------------------- |
| Auszuführender Maschinencode | Zu speichernde Daten | Language-Runtime-Sektionen |

Da die Sprache Go den vom Benutzer eingegebenen Code nicht im Verhältnis 1:1 in Maschinencode übersetzt, ist die Logik der .text-Sektion eng mit den Language-Runtime-Sektionen verknüpft.
Darüber hinaus werden Funktionen wie runtime.printnl(), die der Benutzer nicht explizit verfasst hat, zum Assembly der .text-Sektion hinzugefügt.
Durch diese automatische Code-Einfügung unterstützt die Sprache Go den Entwickler dabei, von einer manuellen Verwaltung befreit zu werden.

### Betrachtung ausschließlich der main-Funktion in Go

Erstellen wir zunächst eine einfache Beispiel-Source-Datei main.go und betrachten wir ausgehend von main das Verhalten **auf einer AMD64-Maschine**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Anschließend wird sie wie folgt kompiliert.

```bash
go build main.go

```

Go unterstützt go tool für ein vereinfachtes Low-Level-Debugging.
Um mittels go tool im main-Package ausschließlich das Assembly der main-Funktion anzuzeigen, wird der folgende Befehl eingegeben.

```bash
go tool objdump -s "main\.main" ./main

```

### Assembly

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

- Mittels CMPQ wird der aktuelle Stack Pointer (SP) mit dem Stack-Guard-Wert im Goroutine-Control-Block-Register (R14) verglichen, um zu prüfen, ob der aktuelle Goroutine-Stack-Frame ausreichend Platz bietet; ist der Platz unzureichend, erfolgt ein Sprung (JBE) zur Adresse 0x468f95, dem Entrypoint für die Stack-Erweiterung.
- Um den vorherigen Base Pointer zu sichern, wird dieser mittels PUSHQ BP auf den Stack gelegt.
- Der aktuelle Stack Pointer (SP) wird in das Base-Pointer-Register (BP) kopiert, um den Stack-Referenzpunkt zu Beginn der Funktion festzulegen.
- Anschließend wird Stack-Speicher im Umfang von 16 Byte für lokale Variablen reserviert (SUBQ $0x10, SP), und mittels NOPL werden Dummy-Instruktionen eingefügt, um das CPU-Cache-Alignment durchzuführen.
- In der Go-Runtime wird runtime.printlock(SB) aufgerufen, um einen Lock zur Synchronisation der internen Standardausgabe von Strings zu setzen.
- Mithilfe der Instruktion LEAQ wird die Startadresse des als Konstante allokierten Strings ("Hello World") in AX gespeichert, einem General-Purpose-Register, das gemäß der Go-ABI-Spezifikation als erster Parameter verwendet wird.
- Anschließend wird der Wert, der die Länge des Strings angibt, in das zweite Parameterregister BX gespeichert (MOVL $0xb, BX, also 11 im Dezimalsystem).
- Es wird runtime.printstring(SB) aufgerufen, um auf Grundlage der übergebenen Informationen in AX (Datenadresse) und BX (Länge) die Ausgabe auf der Konsole vorzunehmen.
- Für die Ausgabe eines Zeilenumbruchs wird runtime.printnl(SB) aufgerufen.
- Da die Ausgabe abgeschlossen ist, wird der Lock über runtime.printunlock(SB) wieder freigegeben.
- Mit ADDQ $0x10, SP wird der zuvor allokierte Stack-Speicher von 16 Byte wieder freigegeben.
- Mit POPQ BP wird der ursprüngliche Base Pointer wiederhergestellt.
- Über RET wird die Kontrolle an die Aufrufstelle der Funktion zurückgegeben.
- Falls bei der anfänglichen Stack-Prüfung nicht genügend Platz vorhanden war, wird runtime.morestack_noctxt.abi0(SB) an der Adresse 0x468f95 aufgerufen, um die Stack-Runtime im Sinne einer Managed Language dynamisch zu erweitern.
- Sobald die Stack-Erweiterung abgeschlossen ist, erfolgt der Rücksprung (JMP) zum Entrypoint von main.main(SB).
  Wie zu sehen ist, gestaltet sich das Assembly der Business Logic recht übersichtlich und wird lediglich durch eine schlanke Runtime-Verwaltung ergänzt.

### Ohne Optimierung

Die obige Form ist das Ergebnis einer automatischen Optimierung des Go-Compilers, bei der zwei voneinander getrennte Funktionen per Inlining zusammengeführt wurden. Zu Lernzwecken werden wir in diesem Fall jedoch verhindern, dass sayHello per Inlining eingebettet wird.
Zu diesem Zweck wird der Source-Code mit dem folgenden Flag kompiliert.

```bash
go build -gcflags="-l" main.go

```

Bei der Ausgabe des Ergebnisses in der Shell lässt sich redundantes Assembly feststellen.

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

Wird das Inlining deaktiviert, so werden zur Bewahrung der Parameter (AX, BX) gemäß der Calling Convention MOVQ-Operationen eingefügt, die die Werte erneut an Stack-Pointer-Offsets wie 0x20(SP) speichern und laden.
Es konnte somit bestätigt werden, dass die Optimierung durch den Compiler genau auf derartige unnötige Speicherverschiebungsoperationen und auf den Call-Overhead abzielt.

### Nächster Beitrag

Im nächsten Beitrag werden die if- und switch-Anweisungen in der Sprache Go behandelt. Sofern es die Zeit zulässt, ist zudem geplant, auch die Go-Runtime-Sektionen zu analysieren.