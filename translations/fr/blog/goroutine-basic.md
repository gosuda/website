---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Principe de fonctionnement de la Goroutine Go : stack variable de 2KB et ordonnanceur M:N GMP'
description: Explication de la différence entre Concurrency et Parallelism, du stack initial variable de 2KB de la goroutine, du changement de contexte User-Level, de GOMAXPROCS ainsi que du modèle d'ordonnancement runtime GMP (Goroutine-Machine-Processor).
language: fr
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Lorsqu'il est demandé aux Gophers d'exposer les avantages de Golang, un sujet relatif à la **Concurrency** revient fréquemment. Ce concept repose sur la **goroutine**, qui permet un traitement léger et simple. Le présent document en propose une présentation succincte.

### **Concurrency vs Parallelism**

Avant d'aborder la goroutine, il convient de clarifier deux notions fréquemment confondues.

- Concurrency : la Concurrency concerne la gestion simultanée d'un grand nombre de tâches. Elle ne signifie pas nécessairement une exécution réellement simultanée ; il s'agit d'un concept structurel et logique qui consiste à diviser plusieurs tâches en petites unités et à les exécuter en alternance afin que l'utilisateur perçoive un traitement simultané de plusieurs opérations. La Concurrency est possible même sur un processeur monocœur.
- Parallelism : le Parallelism consiste à « traiter simultanément plusieurs tâches sur plusieurs cœurs ». Il s'agit littéralement d'exécuter des opérations en parallèle, en traitant différentes tâches en même temps.

La goroutine permet d'implémenter aisément la Concurrency grâce à l'ordonnanceur du runtime Go, et exploite naturellement le Parallelism au moyen du paramètre `GOMAXPROCS`.

Le Multi thread de Java, largement utilisé, constitue un exemple représentatif du concept de Parallelism.

# Pourquoi la goroutine est-elle avantageuse ?

### Légère (lightweight)

Son coût de création est extrêmement faible par rapport aux autres langages. Une question se pose alors quant à la raison pour laquelle Golang consomme si peu de ressources : cela s'explique par le fait que le lieu de création est géré à l'intérieur du runtime Go. En effet, s'agissant d'un thread logique léger, sa taille est inférieure à celle d'un thread OS, son stack initial ne requiert qu'environ 2KB, et ce dernier évolue de manière dynamique par ajout de mémoire en fonction de l'implémentation de l'utilisateur.

Grâce à une gestion par unité de stack, la création et la suppression s'effectuent de manière très rapide et économique, ce qui permet d'exécuter des millions de goroutines sans charge excessive. Par conséquent, grâce à son ordonnanceur runtime, la Goroutine permet de minimiser l'intervention du kernel OS.

### Performante (performance)

Tout d'abord, comme expliqué précédemment, la Goroutine sollicite peu le kernel OS ; ainsi, lors d'un changement de contexte (context switching) au niveau User-Level, son coût est inférieur à celui d'un thread OS, ce qui permet une commutation rapide entre les tâches.

En outre, elle utilise un modèle M:N pour gérer l'allocation sur les threads OS. En constituant un pool de threads OS, il devient possible de traiter les tâches avec un nombre réduit de threads, sans qu'il soit nécessaire d'en créer une grande quantité. Par exemple, lorsqu'une goroutine entre en état d'attente, tel que lors d'un appel système (system call), le runtime Go exécute une autre goroutine sur le thread OS ; ainsi, le thread OS ne reste pas inactif et exploite efficacement le CPU pour assurer un traitement rapide.

De ce fait, Golang offre des performances supérieures à celles d'autres langages, en particulier dans le cadre des opérations d'I/O.

### Concise (concise)

Lorsqu'une exécution en Concurrency est nécessaire, la possibilité de traiter aisément une fonction à l'aide du seul mot-clé `go` constitue également un avantage majeur.

D'autres approches imposent le recours à des verrous (Lock) complexes tels que `Mutex` ou `Semaphore`, et l'utilisation de ces verrous contraint inévitablement à prendre en compte les situations de DeadLock, ce qui engendre des étapes complexes dès la phase de conception précédant le développement.

Conformément à la philosophie selon laquelle il ne faut pas « communiquer en partageant la mémoire, mais partager la mémoire en communiquant », la Goroutine recommande le transfert de données via des `Channel`, et `SELECT`, combiné aux `Channel`, permet de traiter en priorité les canaux dont les données sont prêtes. De plus, l'utilisation de `sync.WaitGroup` permet d'attendre simplement la fin de l'exécution de plusieurs goroutines, facilitant ainsi la gestion du flux de travail. Grâce à ces outils, il est possible de prévenir les problèmes de data race entre threads et de gérer la Concurrency de manière plus sûre.

Par ailleurs, l'utilisation du `context` permet de contrôler au niveau User-Level le cycle de vie, l'annulation, le timeout, la deadline et la portée des requêtes, garantissant ainsi un certain degré de stabilité.

# Exécution parallèle de la Goroutine (GOMAXPROCS)

Après avoir exposé les qualités de la goroutine en matière de Concurrency, l'on pourrait s'interroger sur sa prise en charge du Parallelism. En effet, contrairement au passé, le nombre de cœurs des CPU récents dépasse la dizaine, et même les ordinateurs domestiques disposent d'un nombre conséquent de cœurs.

Cependant, la Goroutine assure également l'exécution parallèle, grâce à `GOMAXPROCS`.

Lorsque `GOMAXPROCS` n'est pas configuré explicitement, sa valeur par défaut varie selon les versions.

1. Avant la version 1.5 : valeur par défaut fixée à 1 ; s'il était nécessaire d'utiliser une valeur supérieure à 1, une configuration telle que `runtime.GOMAXPOCS(runtime.NumCPU())` était obligatoire.
2. Versions 1.5 à 1.24 : la valeur par défaut a été modifiée pour correspondre au nombre total de cœurs logiques disponibles. À partir de cette période, les développeurs n'ont plus besoin de configurer ce paramètre, sauf en cas de contrainte particulière.
3. Version 1.25 : fidèle à sa réputation de langage privilégié dans les environnements de conteneurs, Go inspecte le `cGroup` sous Linux afin de vérifier la `limite CPU` définie pour le conteneur.

   Ainsi, si le nombre de cœurs logiques est de 10 et que la limite CPU est fixée à 5, `GOMAXPROCS` prend la valeur la plus basse, soit 5.

La modification introduite dans la version 1.25 revêt une importance considérable, car elle renforce l'adéquation du langage aux environnements de conteneurs. Elle permet en effet de réduire la création inutile de threads ainsi que les changements de contexte, prévenant ainsi le throttling CPU.

```go
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"time"
)

func exe(name int, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("Goroutine %d: 시작\n", name)
	time.Sleep(10 * time.Millisecond) // Délai pour la simulation de la tâche
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Utilisation de 2 cœurs CPU uniquement
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("모든 goroutine이 끝날 때까지 대기합니다...")
	wg.Wait()
	fmt.Println("모든 작업이 완료되었습니다.")

}

```

# Ordonnanceur de la Goroutine (modèle M:N)

En précisant davantage le passage précédent relatif à la gestion de l'allocation sur les threads OS au moyen du modèle M:N, l'on rencontre le modèle GMP des goroutines.

- G (Goroutine) : la plus petite unité de travail exécutée en Go
- M (Machine) : thread OS (emplacement réel d'exécution)
- P (Processor) : processus logique géré par le runtime Go

Tels sont ses trois composants. P dispose en outre d'une Local Run Queue et joue le rôle d'ordonnanceur en assignant les G qui lui sont alloués aux M. De manière succincte, la goroutine

Le processus de fonctionnement de GMP est le suivant :

1. Lorsqu'une G (Goroutine) est créée, elle est assignée à la Local Run Queue d'un P (Processor).
2. Le P (Processor) assigne la G (Goroutine) présente dans sa Local Run Queue à un M (Machine).
3. Le M (Machine) retourne l'état de la G (Goroutine), à savoir `block`, `complete` ou `preempted`.
4. Work-Stealing (vol de travail) : si la Local Run Queue d'un P devient vide, ce P vérifie la file globale (global queue). Si aucune G (Goroutine) ne s'y trouve non plus, il dérobe des tâches dans la file locale d'un autre P (Processor) afin que tous les M continuent de fonctionner sans interruption.
5. Traitement des appels système (Blocking) : si un blocage (Block) survient pendant l'exécution d'une G (Goroutine), le M (Machine) entre en état d'attente ; le P (Processor) se dissocie alors du M (Machine) bloqué et s'associe à un autre M (Machine) pour exécuter la G (Goroutine) suivante. Ainsi, même pendant les temps d'attente liés aux opérations d'I/O, aucun gaspillage de CPU ne se produit.
6. Lorsqu'une G (Goroutine) demeure préemptée (preempted) de manière prolongée, une opportunité d'exécution est accordée à une autre G (Goroutine).

Dans Golang, le GC (Garbage Collector) s'exécute également sur des Goroutines, ce qui permet de libérer la mémoire en parallèle tout en limitant au minimum les interruptions d'exécution de l'application (STW), assurant ainsi une utilisation efficace des ressources système.

Enfin, cette caractéristique constitue l'un des principaux atouts du langage Golang ; comme ce dernier en possède de nombreux autres, nous souhaitons que de nombreux développeurs apprécient l'utilisation de Golang.

Merci.
