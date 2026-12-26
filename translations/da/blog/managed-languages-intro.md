---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Runtime-struktur i managed sprog og analyse af AMD64-assembly i Go-binærfiler
description: Sammenligning af eksekveringsmodeller for managed og unmanaged sprog samt analyse af stack-tjek og runtime-funktionskald i en Go-binærfil gennem AMD64-assembly udtrukket med go tool objdump.
language: da
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Hvad er et managed sprog?

Et managed sprog adskiller sig fra et unmanaged sprog, det vil sige et sprog, der blot udfører programmørens logik uden væsentlige afvigelser, ved at håndtere GC, runtime-optimering, green threads, concurrency og lignende i runtime, så brugeren undgår at skulle udføre risikabel lavniveaustyring.
Sådanne sprog har den fordel, at udvikleren kan koncentrere sig udelukkende om forretningslogikken, men omvendt kan programmørens intuition afvige fra programmets faktiske adfærd, hvilket i visse tilfælde nødvendiggør præcis runtime-tuning.
Først betragter vi sproget Go, som blandt managed sprog er mest tro mod en minimalistisk filosofi og frembringer en meget gennemskuelig assembly.

### Binærstruktur i Go-sproget

| .text              | .data         | .gopclntab, .typelink osv. |
| ------------------ | ------------- | ------------------------ |
| Maskinkode, der skal eksekveres | Data, der skal lagres | Sprog-runtime-sektioner         |

Eftersom Go-sproget ikke oversætter brugerens kildekode 1:1 til maskinkode, er logikken i .text-sektionen tæt forbundet med sprog-runtime-sektionerne.
Desuden tilføjes funktioner såsom runtime.printnl(), som brugeren ikke selv har skrevet, til assembly-koden i .text-sektionen.
Gennem denne automatiske kodeindsættelse hjælper Go-sproget udvikleren med at slippe for manuel administration.

### Visning af kun main-funktionen i Go

Lad os først skrive et simpelt eksempel i kildefilen main.go og betragte main **på en AMD64-maskine**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Derefter bygges filen på følgende måde.

```bash
go build main.go

```

Go understøtter go tool for at muliggøre enkel lavniveaudebugging.
For i go tool kun at få vist assembly-koden for main-funktionen i main-pakken indtastes følgende kommando.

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

- Ved hjælp af CMPQ sammenlignes den aktuelle stack pointer (SP) med stack guard-værdien i goroutine-kontrolblokregistret (R14) for at afgøre, om den nuværende goroutine stack frame har tilstrækkelig plads; hvis ikke, udføres der et hop (JBE) til adressen 0x468f95, som er entrypoint for stack-udvidelse.
- For at gemme den foregående base pointer lægges den på stacken med PUSHQ BP.
- Den aktuelle stack pointer (SP) kopieres til base pointer-registret (BP) for at fastlægge stackens referencepunkt ved funktionens begyndelse.
- Derefter allokeres 16 bytes stack-plads til lokale variabler (SUBQ $0x10, SP), og ved hjælp af NOPL indsættes en virtuel instruktion for at udføre CPU-cachejustering.
- For at synkronisere standardudskrivningen af interne strenge i Go-runtime kaldes runtime.printlock(SB), hvorved der sættes en lock.
- Ved hjælp af instruktionen LEAQ lagres startadressen på den konstantallokerede streng ("Hello World") i AX, som er det generelle register, der i henhold til Go ABI-specifikationen anvendes som første parameter.
- Derefter lagres den værdi, der angiver strengens længde, i det andet parameterregister BX (MOVL $0xb, BX, dvs. 11 i decimal).
- runtime.printstring(SB) kaldes for at udskrive til konsollen baseret på de overførte oplysninger i AX (dataadresse) og BX (længde).
- For at håndtere linjeskift kaldes runtime.printnl(SB).
- Da udskrivningen er fuldført, frigives locken via runtime.printunlock(SB).
- De 16 bytes allokeret stack-hukommelse gendannes med ADDQ $0x10, SP.
- Den oprindelige base pointer gendannes med POPQ BP.
- Via RET returneres kontrollen til det sted, hvor funktionen blev kaldt.
- Hvis der ved det indledende stack-tjek ikke var tilstrækkelig plads, kaldes runtime.morestack_noctxt.abi0(SB) på adressen 0x468f95 for, i overensstemmelse med et managed sprogs natur, dynamisk at udvide stack-runtimen.
- Når stack-udvidelsen er fuldført, returneres der (JMP) igen til entrypoint for main.main(SB).
  Som det fremgår, er assembly-koden for forretningslogikken ganske klar og fremstår blot med et tyndt lag af runtime-administration tilføjet.

### Uden optimering

Ovenstående form er resultatet af, at Go-compileren automatisk har udført inlining og dermed optimeret de to adskilte funktioner. Til undervisningsformål vil vi imidlertid i dette tilfælde forhindre inlining af sayHello.
For at opnå dette kompileres kildekoden med følgende flag.

```bash
go build -gcflags="-l" main.go

```

Hvis resultatet udskrives i shell, konstateres der gentagen assembly-kode.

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

Når inlining deaktiveres, indsættes der MOVQ-operationer, som gemmer og genindlæser værdier ved stack pointer-offsets såsom 0x20(SP) for at bevare parametrene (AX, BX) i overensstemmelse med funktionskaldskonventionen.
Det kan således konstateres, at det, compileren optimerer, er netop sådanne unødvendige hukommelsesflytninger og kaldsoverhead.

### Næste gang

Næste gang vil if-sætninger og switch-sætninger i Go-sproget blive behandlet. Hvis tiden tillader det fremover, er det ligeledes planen at analysere Go-runtime-sektionerne.