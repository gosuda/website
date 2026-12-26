---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Analyse av runtime-strukturen i administrerte språk og AMD64-assembly i Go-binærfiler
description: Dette arbeidet sammenligner utførelsesmodellene for administrerte (managed) og ikke-administrerte (unmanaged) språk, og analyserer stabelkontrollene (stack checks) og strukturen for kall til runtime-funksjoner i Go-binærfiler gjennom AMD64-assembly hentet ut med go tool objdump.
language: "no"
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Hva er et administrert språk?

Et administrert språk er et språk som, i motsetning til et uadministrert språk, altså et språk som i hovedsak utfører logikken programmereren har skrevet uten å avvike vesentlig fra den, utfører GC, kjøretidsoptimalisering, grønne tråder, samtidighetshåndtering og lignende i kjøretiden, slik at brukeren ikke trenger å utføre farlig lavnivåhåndtering selv.
For slike språk er fordelen at man kan konsentrere seg om forretningslogikken og fordype seg i utviklingen, men ulempen er at programmererens intuisjon og det faktiske programmets oppførsel kan avvike, slik at presis finjustering av kjøretiden til tider er nødvendig.
Først skal vi se på Go, som av de administrerte språkene er det som best holder seg til en minimalistisk filosofi og hvor assemblerkoden er ærlig.

### Binærstrukturen til Go-språket

| .text              | .data         | .gopclntab, .typelink osv. |
| ------------------ | ------------- | -------------------------- |
| Maskinkode som skal kjøres | Data som skal lagres | Språkets kjøretidsseksjoner |

Go oversetter ikke brukerens kode 1:1 til maskinkode, og derfor er logikken i .text-seksjonen nøye knyttet til kjøretidsseksjonene for språket.
Dessuten legges funksjoner som runtime.printnl() , som brukeren ikke har skrevet selv, inn i assemblerkoden i .text-seksjonen.
Gjennom denne automatiske kodeinnsettingen hjelper Go utvikleren å slippe manuell håndtering.

### Kun main-funksjonen i Go

Først lager vi et enkelt eksempelkildekodefilen main.go og ser på main fra og med **AMD64-maskinen**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Deretter bygger vi slik:

```bash
go build main.go

```

For enkel lavnivåfeilsøking støtter Go verktøyet go tool. For å se bare så mye assemblerkode som hovedfunksjonen i main-pakken utgjør, skriver vi inn denne kommandoen.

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

- Sjekker om den nåværende goroutinens stakkrammeplass er tilstrekkelig ved å sammenligne stakkvakten i goroutinens kontrollblokk-register (R14) med gjeldende stakkpeker (SP) med CMPQ. Hvis plassen er utilstrekkelig, hopper (JBE) programmet til inngangspunktet 0x468f95 for stakkutvidelse.
- Lagrer den forrige basepekeren på stakken med PUSHQ BP.
- Kopierer gjeldende stakkpeker (SP) til basepekerregisteret (BP) for å fastsette stakkens referansepunkt ved funksjonsstart.
- Deretter allokeres 16 byte lokal variabelplass på stakken (SUBQ $0x10, SP), og NOPL brukes til å fylle ut med virtuelle instruksjoner for å utføre justering mot CPU-cachen.
- For å synkronisere den interne strengutskriften til standard output kaller Go-kjøretiden runtime.printlock(SB) og tar låsen.
- Med LEAQ-instruksjonen lagres startadressen til strengen konstanten ("Hello World") i AX, som etter Go ABI-spesifikasjonen brukes som første parameter, i et generelt register.
- Deretter lagres verdien som angir strengens lengde i BX, som er det andre parameterregisteret (MOVL $0xb, BX, altså 11 i desimal).
- Kaller runtime.printstring(SB) og skriver ut til konsollen basert på informasjonen i AX (databaseadresse) og BX (lengde).
- For linjeskift kalles runtime.printnl(SB).
- Siden utskriften er fullført, frigjøres låsen via runtime.printunlock(SB).
- ADDQ $0x10, SP gjenoppretter de 16 byte med stakkminne som ble allokert.
- POPQ BP gjenoppretter den opprinnelige basepekeren.
- RET returnerer kontrollen til stedet der funksjonen ble kalt.
- Hvis stakkontrollen i starten viste at plassen var utilstrekkelig, kalles runtime.morestack_noctxt.abi0(SB) på adressen 0x468f95, slik at stakkjøretiden utvides dynamisk, som man forventer av et administrert språk.
- Når stakkutvidelsen er fullført, hopper (JMP) programmet tilbake til inngangspunktet for main.main(SB).
  Som vist er assemblerkoden for forretningslogikken ganske tydelig, og den er kun supplert med et tynt lag av kjøretidshåndtering.

### Når optimalisering er avslått

Formen over er resultatet av at Go-kompilatoren automatisk inlinet de to separate funksjonene og optimaliserte dem. For læringsformål ønsker vi imidlertid i dette tilfellet å unngå å inline sayHello.
For å oppnå dette kompileres kildekoden med følgende flagg.

```bash
go build -gcflags="-l" main.go

```

Når vi skriver ut resultatet i terminalen, finner vi repeterte assemblerkodeblokker.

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

Når inlining er deaktivert, settes MOVQ-instruksjoner inn som laster verdiene for parametrene (AX, BX) tilbake til stakkforskyvninger som 0x20(SP), for å bevare dem i samsvar med funksjonskallkonvensjonen.
Det vil si at det er bekreftet at det kompilatoren optimaliserer, nettopp er slike unødvendige minneflytt-operasjoner og kalloverhead.

### Neste gang

Neste gang skal vi behandle if- og switch-setninger i Go. Hvis tiden tillater det senere, planlegger jeg også å analysere kjøretidsseksjonene i Go.
