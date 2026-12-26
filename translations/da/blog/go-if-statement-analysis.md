---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Analyse af AMD64 assembly-kodegenerering og branch-instruktioner for Go betingede sætninger (if)
description: En sammenligning af den proces, hvor Go-compileren oversætter if-else betingede sætninger til AMD64 maskinkode-branch-instruktioner såsom CMPQ, JGE og JMP, med resultatet af branch-kodegenereringen i en C-compiler (-O2).
language: da
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## If-sætninger i programmeringssproget Go

Først og fremmest er grunden til, at vi har valgt Go, at Go har den mest 'smukke' assembly blandt moderne sprog, og at effektiviteten af dets syntaks selv i sammenligning med klassiske sprog til tider kan være overvældende.

Nu da vi i den foregående lektion har forstået, hvordan et simpelt Go-program fungerer, lad os straks sammenligne Go og Assembly linje for linje.

### Kildekode

For det første optimerer moderne compilere, herunder GCC, ligesom det også er tilfældet i Go, automatisk branch-sætninger, som det ikke har nogen værdi at anvende. C-sprogcompilere som GCC og Clang udfører også meget aggressive optimeringer ved industristandarden -O2, så den tidsalder, hvor en programmør har svært ved at stole fuldt ud på compileren, blev endeligt fuldendt fra slutningen af det 20. århundrede.

Derfor giver det i det mindste kun mening at angive en betingelse, som er vanskelig for compileren at forudsige og erstatte med et andet udtryk.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Hvis dette erstattes med noget forudsigeligt såsom x = 10, hvor branch kan fjernes,
    // optimerer compileren det og fjerner branch.
    // For at betragte noget sådant direkte i assembly anvender man derfor i C flag såsom -O0,
    // eller man benytter fra starten en ekstern værdi, som compileren ikke kan forudsige.
    // Da denne sektion omhandler moderne programmering, anvendes metoden med at deaktivere
    // Gos binære optimering ikke.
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

I dette tilfælde kan compileren ikke forudsige inputtet, og derfor oversættes branch-sætningen direkte til maskinkode.

### Assembly-sprog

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

Hvis man anvender `go tool`, oplyser det imødekommende linje for linje, hvilket udtryk der svarer til hvilken assembly-instruktion.

Da det, vi skal lære denne gang, er sammenligningsudtryk og if-branch-sætninger, er det tilstrækkeligt at rette opmærksomheden mod nogle få linjer.

### Instruktionerne CMPQ & JL

Instruktionen `CMPQ` er en instruktion til sammenligning af 4-byte (4-word) datatyper, og dens etymologi stammer fra **C**o**MP**are**Q**uadword, som forkortes til **CMPQ**.

Hvis man ser på hukommelsesadressen `0x47a84e`, indeholder den sætningen `CMPQ os.Args+8(SB), $0x2`.
I dette tilfælde sammenligner den antallet af argumenter, som programmet har modtaget, med det hexadecimale tal `0x2` (hvilket blot er 2).

Derefter udføres et jump efter sammenligningen via `JL`, hvis antallet af argumenter er mindre end 2 (det vil sige, hvis kun programmet selv er et argument). Dette er altså en forkortelse af **J**ump, **L**ess than, som bliver til **JL**.
Hvis argumentet i den foregående sammenligningsoperation var mindre end 2, springer den til adressen `0x47a8b0`, hvor `JGE` befinder sig.
Da denne sætning imidlertid anvender registeret `AX`, er det nødvendigt at kende identiteten af den værdi, der er lagret i registeret.

### Instruktionen MOVQ

Dernæst skal man vide, at startadressen for dataene faktisk lagres ved hjælp af registeret 'CX', samt hvordan de faktiske data forsøges udtrukket efter læsning af adressen.

Hvis man ser på området `0x47858`-`0x47863`, udføres denne operation trinvis.

Først indsættes startadressen for argument-arrayet i CX-registeret med instruktionen `MOVQ os.Args(SB), CX`. På dette tidspunkt skal man forstå Gos `string`-type.

Gos `string` er en struct, og denne struct består af 16 bytes fordelt på to 8-byte datafelter.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Visuelt fremstillet ser det ud som ovenfor, hvor de første 8 bytes indeholder startadressen for strengen, og de sidste 8 bytes indeholder strengens længde.

Derfor lagres strengens adresse i AX-registeret og strengens længde i BX-registeret.

### CALL

Også i det foregående indlæg var instruktionen CALL tilknyttet, når man betragtede funktioner af `runtime`-familien.
Denne står foran de funktioner, der anvendes i Go, og betyder bogstaveligt talt CALL i betydningen at **kalde** en given funktion. Derefter konverteres strengen til et heltal ved hjælp af CALL-funktionen, men hvor heltallet lagres på dette tidspunkt, _er abstraheret i funktionen og ikke synligt._

### Instruktionerne CMPQ & JGE

Hvis vi vender tilbage til adressen `0x47a86c` fra før, **sammenligner instruktionen strengens adresse med tallet `0xa` (10 i decimalsystemet)!**

Dette indebærer, at da det pågældende argument ikke længere anvendes i programmet, **har compileren overskrevet strengens placering for at skabe plads til heltalsvariablen `x`.**

Dette er den faktiske natur af den aggressive optimering, der foregår i sprog som Go.

Derefter optræder instruktionen JGE, som er en forkortelse for **J**ump, **G**reater or **E**quals. Denne sætning spørger altså, om værdien er større end eller lig med sammenligningsmålet.

Derfor er det ikke udtrykket `x < 10` uændret, men `x < 10`, hvor **sammenligningsretningen i udtrykket er vendt om!**
Dette skyldes, at det i maskinkode er **mere intuitivt og sparer 1 instruktion** proaktivt at springe over, når betingelsen ikke er opfyldt, i stedet for først at udføre én sammenligning for det tilfælde, hvor betingelsen er opfyldt, og derefter igen kontrollere, om den ikke er opfyldt.

Eftersom denne optimering er meget klassisk, er det et mønster, der hyppigt optræder selv i compilere med et væsentligt lavere optimeringsniveau, i modsætning til eksemplet med `strconv.Atoi` ovenfor, og derfor er det nyttigt at kende til den.

Ved at anvende dette forhold kan man således opnå kildekode, som er forskellig, men som stemmer 100% overens på assembly-niveau.

### Eksempel på spejlvendt kode

Ved hjælp af nedenstående script kan et bash-script oprette to 100% spejlvendte kildekoder og derefter verificere, at når man udelukkende betragter `main` og ser bort fra de metadata, der varierer fra gang til gang, opnås der præcis den samme assembly.

```bash
#!/usr/bin/env bash

# 1. Fuldstændig nulstilling af eksisterende restfiler og kataloger
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Udarbejdelse af den oprindelige version af kildekoden (main.go)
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

# 3. Udarbejdelse af den spejlvendte version af kildekoden (main_from_asm.go)
# Fuldstændig symmetrisk synkronisering af operatorstrukturen, så compileren anvender optimeringsskabelonen (JGE) uændret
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

        // Hvis man tager udgangspunkt i 10 og bibeholder strukturen x < 10, vil compileren
        // anvende nøjagtig den samme JGE-mekanisme og blokplacering som i main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Udførelse af build for hver af dem i et miljø med identisk katalogsti og filnavn
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Udtrækning af den rene main.main assembly-funktion ved hjælp af go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Fjernelse af virtuelle adresser, offsets og maskinkode-bytedatatekst, og filtrering af
# kun det rene instruktionssæt-felt (Opcode & Operands), som CPU'en skal udføre
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Diff-verifikation af de to maskinkode-instruktionsstrukturer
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

Hvis man faktisk kører kildekoden, kan man opnå nedenstående output.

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

### Konklusion

Det fremgår, at selvom programmeringssprog tilbyder omfattende abstraktioner, skjuler der sig yderst interessante og aggressive optimeringer bag abstraktionerne. Desuden kunne man udnytte dette omvendt til at skabe spejlvendt kode, hvor kildekoden er forskellig, men assembly-koden er identisk. Hvis man har interesse for low-level programmering og støder på proprietær software skrevet i Go, synes det heller ikke at være umuligt at adskille og analysere assembly-koden direkte for at gendanne kildekoden.

## Næste lektion

Næste gang vil vi undersøge `select-case`-sætningen, som rummer en anden form for fascination end if-sætningen.