---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Génération de code assembly AMD64 et analyse des instructions de branchement pour les instructions conditionnelles (if) en Go
description: Comparaison du processus par lequel le compilateur Go traduit les instructions conditionnelles if-else en instructions de branchement en code machine AMD64 telles que CMPQ, JGE et JMP avec la génération de code de branchement d'un compilateur C (-O2).
language: fr
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## L'instruction If en langage Go

Tout d'abord, nous avons choisi Go parce que, parmi les langages modernes, Go produit le code assembly le plus « esthétique » et, même comparé aux langages classiques, l'efficacité de ses constructions syntaxiques peut parfois s'avérer écrasante.

Maintenant que nous avons compris le fonctionnement d'un programme Go simple lors de la leçon précédente, comparons directement Go et Assembly ligne par ligne.

### Code source

Avant tout, il en va ainsi en Go, mais même les compilateurs modernes, y compris GCC, optimisent automatiquement les instructions de branchement dont l'utilisation est dénuée de sens. Les compilateurs du langage C tels que GCC et Clang effectuent également des optimisations très agressives au niveau -O2, qui constitue le standard de l'industrie, de sorte que l'époque où le programmeur peut difficilement faire une confiance absolue au compilateur s'est finalement achevée dès la fin du XXe siècle.

Par conséquent, pour que l'analyse ait au moins un sens, il convient de fournir une condition qu'il est difficile pour le compilateur de prédire et de remplacer par une autre construction syntaxique.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Si l'on remplace ceci par une valeur prévisible permettant de supprimer le branchement, telle que x = 10,
    // le compilateur effectue une optimisation et élimine le branchement.
    // Par conséquent, pour observer directement ce phénomène en assembly, en langage C on utilise par exemple -O0,
    // ou l'on emploie dès le départ une valeur externe imprévisible pour le compilateur ;
    // toutefois, comme cette section traite de la programmation moderne, la méthode consistant à désactiver
    // l'optimisation du binaire de Go n'est pas utilisée.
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

Dans ce cas, étant donné que le compilateur ne peut pas prédire l'entrée, l'instruction de branchement est traduite telle quelle en code machine.

### Langage assembly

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

En utilisant `go tool`, l'outil indique aimablement, une par une, quelles instructions sources correspondent à quelles instructions assembly.

Puisque ce que nous allons étudier dans cette leçon concerne les instructions de comparaison et de branchement `if`, il suffit de porter notre attention sur quelques lignes.

### L'instruction CMPQ et l'instruction JL

L'instruction `CMPQ` est une instruction destinée à comparer un type de données de 4 bytes (4 words), et son étymologie provient de **C**o**MP**are**Q**uadword, abrégé en **CMPQ**.

Si l'on examine l'adresse mémoire `0x47a84e`, on y trouve l'instruction `CMPQ os.Args+8(SB), $0x2`.
Dans ce cas, elle compare le nombre d'arguments reçus par le programme avec la valeur hexadécimale `0x2` (c'est-à-dire simplement 2).

Ensuite, afin de vérifier si le nombre d'arguments est inférieur à 2 (c'est-à-dire si le programme lui-même constitue le seul argument), un saut après comparaison est exécuté via `JL`. Cela correspond à l'abréviation de **J**ump, **L**ess than, soit **JL**.
Si, lors de l'opération de comparaison précédente, le nombre d'arguments était inférieur à 2, le programme effectue un saut vers l'adresse `0x47a8b0`, où se trouve `JGE`.
Toutefois, étant donné que cette instruction utilise le register `AX`, il convient de déterminer la nature de la valeur stockée dans ce register.

### L'instruction MOVQ

Ensuite, en utilisant le register `CX`, l'adresse de début des données est stockée, et il faut comprendre comment les données réelles sont extraites après la lecture de l'adresse.

En examinant la plage `0x47858`-`0x47863`, cette opération est réalisée de manière séquentielle.

Tout d'abord, l'adresse de début du tableau d'arguments est insérée dans le register `CX` au moyen de l'instruction `MOVQ os.Args(SB), CX`. À ce stade, il est nécessaire de comprendre le type `string` en Go.

En Go, `string` est une `struct`, et cette structure est composée de deux données de 8 bytes, soit 16 bytes au total.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Représentée visuellement, elle correspond au schéma ci-dessus : les 8 premiers bytes contiennent l'adresse de début de la `string`, et les 8 bytes suivants contiennent la longueur de la `string`.

Par conséquent, l'adresse de la `string` est stockée dans le register `AX`, et sa longueur dans le register `BX`.

### CALL

Dans le billet précédent également, lors de l'observation des fonctions de la famille `runtime`, l'instruction `CALL` était présente.
Celle-ci précède les fonctions utilisées en Go et signifie littéralement **appeler** une fonction. Par la suite, la `string` est convertie en entier à l'aide d'une instruction `CALL`, mais l'emplacement où cet entier est stocké _est abstrait dans la fonction et demeure invisible._

### L'instruction CMPQ et l'instruction JGE

En revenant à l'adresse précédente `0x47a86c`, l'instruction **compare l'adresse de la `string` avec le nombre `0xa` (10 en décimal).**

Cela signifie que, comme cet argument n'est plus utilisé dans le reste du programme, **son emplacement a été écrasé afin d'y réserver la place de la variable entière `x`.**

Telle est la réalité de l'optimisation agressive réalisée dans des langages tels que Go.

Par la suite, une instruction nommée `JGE` apparaît, ce qui est l'abréviation de **J**ump, **G**reater or **E**quals. Par conséquent, cette instruction vérifie si la valeur est supérieure ou égale à la cible de comparaison.

Ainsi, il ne s'agit pas de l'expression `x < 10` telle quelle, mais de `x < 10` avec **le sens de comparaison de l'instruction inversé.**
Cela s'explique par le fait qu'en code machine, sauter préventivement lorsque la condition n'est pas satisfaite est **plus intuitif et économise une instruction** par rapport au fait d'effectuer une comparaison lorsque la condition est satisfaite, puis de vérifier à nouveau si elle ne l'est pas.

Comme cette optimisation est tout à fait classique, contrairement à l'exemple `strconv.Atoi` vu précédemment, il s'agit d'un motif qui apparaît fréquemment même dans des compilateurs dotés d'un niveau d'optimisation relativement faible, de sorte qu'il est utile de la connaître.

En exploitant ce principe, il est possible d'obtenir un code source différent qui correspond à 100 % au niveau de l'assembly.

### Exemple de code en miroir

En utilisant le script ci-dessous, le script Bash crée deux sources strictement en miroir, puis vérifie que, lorsqu'on examine uniquement `main` en excluant les métadonnées variables d'une exécution à l'autre, on obtient exactement le même assembly.

```bash
#!/usr/bin/env bash

# 1. Réinitialisation complète des fichiers et répertoires résiduels existants
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Rédaction du code source de la version originale (main.go)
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

# 3. Rédaction du code source de la version en miroir (main_from_asm.go)
# Synchronisation symétrique parfaite de la structure des opérateurs afin que le compilateur réutilise le modèle d'optimisation (JGE) tel quel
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

        // En prenant 10 comme référence et en conservant la structure x < 10, le compilateur
        // adopte exactement le même mécanisme JGE et la même disposition de blocs que main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Compilation de chacune des deux sources dans le même environnement de chemin de répertoire et de nom de fichier
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Extraction des sections assembly pures de la fonction main.main à l'aide de go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Suppression des adresses virtuelles, des offsets et des données textuelles d'octets de code machine,
# et filtrage uniquement des champs du jeu d'instructions pur (Opcode & Operands) exécuté par le CPU
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Vérification par diff de la structure des deux jeux d'instructions en code machine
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

Lors de l'exécution effective du script, on obtient les informations suivantes.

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

### Conclusion

Les langages de programmation offrent de nombreuses abstractions, mais nous avons pu constater que des optimisations très intéressantes et agressives se cachent derrière ces abstractions. En outre, en exploitant ce phénomène en sens inverse, il a été possible de créer un code en miroir dont la source diffère mais dont l'assembly est identique. Si vous vous intéressez aux aspects de bas niveau et que vous êtes confronté à un logiciel propriétaire écrit en Go, il ne semble pas impossible de désassembler et d'analyser directement l'assembly afin de reconstituer le code source.

## Leçon suivante

Lors de la prochaine leçon, nous étudierons l'instruction `select-case`, qui présente un autre intérêt par rapport à l'instruction `if`.
