---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Analys av runtimestrukturen för hanterade språk och AMD64-assembler i Go-binärfiler
description: Denna text jämför exekveringsmodellerna för hanterade (managed) och ohanterade (unmanaged) språk och analyserar, med hjälp av AMD64-assembler extraherad via go tool objdump, stackkontrollerna och strukturen för runtime-funktionsanrop i Go-binärer.
language: sv
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Vad är ett hanterat språk?

Ett hanterat språk är ett språk som, till skillnad från ett ohanterat språk, det vill säga ett språk som i huvudsak bara utför den logik som programmeraren har skrivit, kör GC, runtime-optimeringar, gröna trådar, hantering av samtidighet och liknande funktioner i runtime, så att användaren inte behöver utföra farlig lågnivåhantering.
För sådana språk finns fördelen att man kan koncentrera sig på affärslogiken och fullt ut fokusera på utvecklingen, men samtidigt kan programmerarens intuition skilja sig från hur programmet faktiskt beter sig, vilket ibland kräver noggrann runtime-tuning.
Först ska vi titta på Go, det hanterade språk som är mest trogen en minimalistisk filosofi och vars assembler är tydlig.

### Go-språkets binärstruktur

| .text              | .data         | .gopclntab, .typelink m.fl. |
| ------------------ | ------------- | --------------------------- |
| Maskinkod som ska köras | Data som ska lagras | Språkets runtime-sektioner |

Eftersom Go inte översätter användarens kod till maskinkod på ett 1:1-sätt är logiken i .text-sektionen nära kopplad till språkets runtime-sektioner.
Dessutom läggs funktioner som runtime.printnl() i .text-sektionens assembler, även om användaren inte har skrivit dem.
Genom sådan automatisk kodinsättning hjälper Go utvecklaren att befrias från manuell hantering.

### Att endast titta på main-funktionen i Go

Låt oss först skriva ett enkelt exempelprogram main.go och titta på main från **AMD64-maskin**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Bygg sedan med följande kommando.

```bash
go build main.go

```

Go stödjer lågnivåfelsökning via go tool.
För att endast se assemblern för main-funktionen i main-paketet med go tool använder vi följande kommando.

```bash
go tool objdump -s "main\.main" ./main

```

### Assembler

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

- Jämför stackramens tillgängliga utrymme för den aktuella goroutinen genom att använda CMPQ för att jämföra stackvakten i goroutinens kontrollblocksregister (R14) med den aktuella stackpekaren (SP). Om utrymmet är otillräckligt hoppar programmet (JBE) till inträdespunkten 0x468f95 för stackutökning.
- Infoga PUSHQ BP för att spara den föregående basepekaren på stacken.
- Kopiera den aktuella stackpekaren (SP) till basepekarregistret (BP) för att fixera stackens referenspunkt vid funktionens start.
- Allokera därefter 16 byte lokalt variabelutrymme på stacken (SUBQ $0x10, SP) och använd NOPL för att fylla med en verkningslös instruktion, vilket utför CPU-cachejustering.
- Anropa runtime.printlock(SB) för att ta låset och synkronisera Go-runtimes interna standardutmatning för strängar.
- Använd instruktionen LEAQ för att lagra startadressen för den konstanta strängen ("Hello World") i AX, som enligt Go ABI-specifikationen används som första parameter.
- Lagra därefter strängens längd i BX, som är den andra parameterregistret. (MOVL $0xb, BX, det vill säga 11 i decimal form)
- Anropa runtime.printstring(SB) för att skriva ut till konsolen utifrån informationen i AX (dataadress) och BX (längd).
- Anropa runtime.printnl(SB) för att hantera radbrytningen.
- Eftersom utskriften är klar frigörs låset via runtime.printunlock(SB).
- Återställ de 16 byte stackminne som allokerades med ADDQ $0x10, SP.
- Återställ den ursprungliga basepekaren med POPQ BP.
- Returnera kontrollen till anropspunkten med RET.
- Om utrymmet var otillräckligt vid den första stackkontrollen anropas runtime.morestack_noctxt.abi0(SB) vid adressen 0x468f95 för att dynamiskt utöka stacken på det sätt som är typiskt för ett hanterat språk.
- När stackutökningen är klar återvänder programmet (JMP) till ingångspunkten i main.main(SB).
  Som framgår är assemblern för affärslogiken ganska tydlig och har endast en tunn runtime-hantering tillagd.

### När det inte finns några optimeringar

Ovanstående form är resultatet av att Go-kompilatorn automatiskt inlinar de två separata funktionerna och optimerar dem. För studiens skull kommer vi dock i detta fall att förhindra att sayHello inlinas.
För att göra det kompilerar vi källkoden med följande flagga.

```bash
go build -gcflags="-l" main.go

```

Om man skriver ut resultatet i terminalen hittar man överlappande assembler.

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

När inlining inaktiveras infogas MOVQ-instruktioner som laddar om värden på stackpekarens offset, till exempel 0x20(SP), för att bevara parametrarna (AX, BX) enligt funktionsanropskonventionen.
Det innebär att det är just dessa onödiga minnesflyttningar och anropskostnader som kompilatorns optimering riktar in sig på.

### Nästa gång

Nästa gång kommer vi att behandla if- och switch-satser i Go. Om tiden finns kommer vi även att analysera Go:s runtime-sektioner.
