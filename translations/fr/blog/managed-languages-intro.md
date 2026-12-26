---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Architecture du runtime des langages managed et analyse de l'assembleur AMD64 des binaires Go
description: Comparaison des modèles d'exécution des langages managed et unmanaged, et analyse de la vérification de stack et de la structure des appels de fonctions du runtime dans les binaires Go à travers l'assembleur AMD64 extrait avec go tool objdump.
language: fr
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Qu'est-ce qu'un langage managed ?

Un langage managed, contrairement à un langage unmanaged (c'est-à-dire un langage qui se contente d'exécuter la logique écrite par le programmeur sans s'en écarter sensiblement), exécute le GC, les optimisations de runtime, les green threads et la gestion de la concurrence au sein du runtime, dispensant ainsi l'utilisateur d'une gestion bas niveau potentiellement dangereuse.
Bien que ce type de langage présente l'avantage de permettre au développeur de se consacrer exclusivement à la logique métier, le comportement effectif du programme peut toutefois diverger de l'intuition du programmeur, ce qui nécessite parfois un tuning précis du runtime.
En premier lieu, examinons le langage Go, qui, parmi les langages managed, demeure le plus fidèle à une philosophie minimaliste et produit un assembleur particulièrement transparent.

### Structure binaire du langage Go

| .text                               | .data                 | .gopclntab, .typelink, etc.    |
| ----------------------------------- | --------------------- | ------------------------------ |
| Code machine destiné à être exécuté | Données à sauvegarder | Sections du runtime du langage |

Dans la mesure où le langage Go ne traduit pas le code source saisi par l'utilisateur en code machine selon une correspondance bijective (1:1), la logique de la section .text est étroitement liée aux sections du runtime du langage.
En outre, des fonctions telles que runtime.printnl(), qui n'ont pas été explicitement écrites par l'utilisateur, sont ajoutées à l'assembleur de la section .text.
Par le biais de cette insertion automatique de code, le langage Go aide le développeur à s'affranchir de la gestion manuelle.

### Observation de la seule fonction main en Go

Tout d'abord, écrivons un code source d'exemple simple, main.go, et observons-le à partir de la fonction main **sur une machine AMD64**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Ensuite, nous le compilons comme suit.

```bash
go build main.go

```

Go prend en charge go tool afin de faciliter le debugging bas niveau.
Pour afficher uniquement l'assembleur de la fonction main au sein du package main à l'aide de go tool, saisissez l'instruction suivante.

```bash
go tool objdump -s "main\.main" ./main

```

### Assembleur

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

- L'instruction CMPQ compare le stack pointer actuel (SP) à la valeur de stack guard contenue dans le registre du bloc de contrôle de la goroutine (R14) afin de vérifier si l'espace du stack frame de la goroutine courante est suffisant ; en cas d'insuffisance, un saut (JBE) est effectué vers l'adresse 0x468f95, qui constitue l'entrypoint dédié à l'extension de la stack.
- L'instruction PUSHQ BP place le base pointer précédent sur la stack afin de le sauvegarder.
- Le stack pointer actuel (SP) est copié dans le registre du base pointer (BP) afin de fixer le point de référence de la stack au début de la fonction.
- Ensuite, un espace de stack de 16 octets est alloué pour les variables locales (SUBQ $0x10, SP), puis l'instruction NOPL insère une instruction factice afin d'assurer l'alignement du cache CPU.
- Afin de synchroniser la sortie standard interne des chaînes de caractères dans le runtime Go, la fonction runtime.printlock(SB) est appelée pour acquérir un lock.
- À l'aide de l'instruction LEAQ, l'adresse de départ de la chaîne de caractères allouée en constante ("Hello World") est stockée dans le registre général AX, utilisé comme premier paramètre conformément à la spécification ABI de Go.
- Ensuite, la valeur représentant la longueur de la chaîne est stockée dans BX, le registre du second paramètre (MOVL $0xb, BX, soit 11 en notation décimale).
- La fonction runtime.printstring(SB) est appelée afin d'afficher la chaîne sur la console à partir des informations transmises via AX (adresse des données) et BX (longueur).
- La fonction runtime.printnl(SB) est appelée pour effectuer le retour à la ligne.
- Une fois l'affichage terminé, le lock est libéré par l'appel à runtime.printunlock(SB).
- L'instruction ADDQ $0x10, SP restitue les 16 octets de mémoire de stack qui avaient été alloués.
- L'instruction POPQ BP restaure l'ancien base pointer.
- L'instruction RET rend le contrôle au point d'appel de la fonction.
- Si la vérification initiale de la stack révèle un espace insuffisant, la fonction runtime.morestack_noctxt.abi0(SB) située à l'adresse 0x468f95 est appelée afin d'étendre dynamiquement le runtime de la stack, conformément à la nature d'un langage managed.
- Une fois l'extension de la stack achevée, l'exécution retourne (JMP) au point d'entrée de main.main(SB).
  Comme on peut le constater, l'assembleur de la logique métier demeure relativement explicite et se trouve simplement accompagné d'une fine couche de gestion du runtime.

### En l'absence d'optimisation

La forme présentée ci-dessus résulte de l'optimisation opérée par le compilateur Go, qui applique automatiquement l'inlining à deux fonctions initialement distinctes. Toutefois, à des fins pédagogiques, nous allons dans le cas présent empêcher l'inlining de sayHello.
Pour ce faire, compilez le code source avec le flag suivant.

```bash
go build -gcflags="-l" main.go

```

Lorsque l'on affiche le résultat dans le shell, on observe des instructions assembleur redondantes.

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

Lorsque l'inlining est désactivé, des opérations MOVQ sont insérées afin de recharger les valeurs à des offsets du stack pointer tels que 0x20(SP) dans le but de préserver les paramètres (AX, BX) conformément à la convention d'appel de fonction.
Il est ainsi confirmé que les optimisations effectuées par le compilateur ciblent précisément ces opérations superflues de déplacement mémoire ainsi que l'overhead lié aux appels de fonction.

### Dans le prochain article

Dans le prochain article, nous aborderons les instructions if et switch en langage Go. Ultérieurement, si le temps le permet, nous analyserons également les sections du runtime de Go.