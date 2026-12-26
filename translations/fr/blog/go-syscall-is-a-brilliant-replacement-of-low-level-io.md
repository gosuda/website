---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Appels système Linux directs en Pure Go avec syscall.Syscall et unsafe.Pointer
description: Invocation directe des appels système du kernel Linux tels que SYS_SYSINFO depuis du pure Go à l'aide de structs alignées sur l'ABI, de unsafe.Pointer et du package standard syscall sans cgo.
language: fr
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Résumé

Nous allons étudier les appels système directs en Go.
Étant donné que Go impose des erreurs de compilation strictes et un GC rigide, il est nettement préférable de remplacer les appels de bas niveau en Pure Go.
Heureusement, la plupart des appels de fonctions C sont intégralement réimplémentés en Go, d'une manière rigoureuse et contemporaine.
Examinons cela de plus près.

## System Call

Un appel système constitue une requête directe adressée au système d'exploitation.
Dans la mesure où le système est généralement écrit dans un style rigide et ancien, puisqu'il s'exécute directement sur le hardware, il convient de tenir compte du fait que son appel doit transmettre une requête sous une forme stricte et exacte.
Par conséquent, même si certaines variables ne nous sont pas nécessaires, il demeure impératif d'occuper l'espace mémoire correspondant à leur taille, indépendamment de leur utilisation.
Vérifions cela à l'aide d'un exemple entièrement fonctionnel.

## Exemple complet

```go
package main
import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	Uptime    int64
	Loads     [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	Procs     uint16
	Pad       uint16
	_         [4]byte
	Totalhigh uint64
	Freehigh  uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	scale := float64(1 << 16)
	fmt.Printf("Uptime: %d seconds\n", info.Uptime)
	fmt.Printf("Load Average: %.2f %.2f %.2f\n",
		float64(info.Loads[0])/scale,
		float64(info.Loads[1])/scale,
		float64(info.Loads[2])/scale)
	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Processes: %d\n", info.Procs)
}
```

Cet exemple inclut l'ensemble des variables et affiche des informations détaillées sur l'état actuel du système.
Il est possible de comparer ce code à un casier et à une clé.
`syscall.SYS_SYSINFO` est une clé qui déverrouille un casier situé à l'intérieur du kernel.
Par conséquent, il est essentiel d'utiliser la clé correspondant au casier visé.
Que se produirait-il si nous utilisions `syscall.SYS_GETPID` pour cet appel ?
Il s'agit d'une clé destinée à un casier contenant le Process ID.
Cela tenterait d'extraire un PID depuis un espace réservé aux informations système.
En conséquence, aucune des informations ne peut être lue correctement ; l'appel doit alors retourner un état d'échec.

À présent, il convient de déterminer quels éléments sont contenus et selon quel ordre ils sont disposés.
Dans le premier emplacement du casier se trouve Uptime, d'une taille de 2^64.
Si nous tentons de le lire sur 2^32, la séquence de bits n'est pas lue dans son intégralité.
Nous ne pouvons pas exploiter ce type de données binaires partielles, à moins de recourir à des artifices de bas niveau.

Après avoir lu 64 bits de données binaires, nous parvenons enfin au deuxième emplacement.
Celui-ci ne peut être lu avec exactitude qu'après la lecture de l'entier de 64 bits qui le précède.

En répétant ces séquences strictes et logiques afin d'obtenir des informations valides depuis le système, nous sommes en mesure de traiter correctement les données lues.

## Comment omettre les « noms de variables »

Bien qu'il ne soit pas possible d'« omettre » les variables elles-mêmes, il est important de distinguer les variables utilisées de celles qui sont écartées.
Si l'usage du programme est suffisamment clair, il est préférable d'employer des variables anonymes comme placeholders plutôt que de nommer chaque valeur alors même qu'elle ne sera jamais utilisée.
Illustrons cela par un exemple, « Vérificateur de mémoire libre ».

## Exemple : Vérificateur de mémoire libre

Lors de la vérification de la mémoire libre et du Swap, les autres informations relatives à des ressources distinctes ne sont pas nécessaires.
Afin d'obtenir une meilleure lisibilité, vous pouvez déclarer des variables anonymes pour réserver les emplacements spécifiques.

```go
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	_          int64
	_         [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	_         uint16  // les variables anonymes et inutilisées sont marquées par _
	_         uint16
	_         [4]byte
	_         uint64
	_         uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
}
```

Par conséquent, les variables sont lues sans étiquettes.
Bien que les valeurs anonymes soient effectivement stockées dans une structure, aucune étiquette ni marque lisible n'apparaît dans le code.

## Conclusion

- L'utilisation de `syscall` et `unsafe` en Go demeure plus sûre que le C/CGo.
- Si vous développez un projet de grande envergure susceptible d'être étendu aisément :
  - Ne créez pas de variables anonymes ; attribuez un nom à chacun des membres.
- Si vous développez un projet à usage restreint :
  - Vous pouvez utiliser des variables anonymes pour réserver les emplacements qui restent inutilisés.
- Le package `syscall` de Go est puissant et moderne pour gérer les appels de bas niveau.

## Pour aller plus loin

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)