---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ : isoler les bibliothèques C de Go via une mémoire partagée alignée sur les cache-lines'
description: Runtime IPC sans cgo, compilateur IDL (hqq-bindgen) et superviseur de processus vérifié exécutant des bibliothèques C11 natives dans des processus worker isolés via des anneaux en mémoire partagée.
language: fr
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` est un runtime de communication inter-processus (IPC) sans `cgo` ainsi qu'une chaîne d'outils de génération de code pour Go et C11. Il isole les bibliothèques C natives à l'intérieur de processus `worker` distincts du système d'exploitation et les connecte aux appelants Go par l'intermédiaire d'anneaux en mémoire partagée, projetés en mémoire et alignés sur les `cache-lines`. Le projet réunit deux niveaux de transport (`StandardLink` pour les sessions dédiées producteur unique / consommateur unique et `Advanced` pour la répartition MPMC multi-`worker`), le compilateur IDL `hqq-bindgen` et un superviseur de processus vérifié contre les altérations (`secureexec` et `launch`).

```bash
go get gosuda.org/hqq
```

## Le coût du partage d'un espace d'adressage avec C

Tout ingénieur systèmes Go se trouve tôt ou tard confronté au même dilemme. Vous développez un service Go qui compile en quelques secondes avec `CGO_ENABLED=0`, se déploie sous la forme d'un unique binaire statique, se compile de manière croisée vers des cibles Linux ou Windows sans `sysroot`, et s'exécute au sein d'un tas géré par un ramasse-miettes garantissant la sûreté mémoire. Puis survient le besoin d'utiliser une bibliothèque C éprouvée : SQLite pour le stockage relationnel embarqué, Zstandard (`libzstd`) pour la compression par dictionnaire, ou encore une bibliothèque multimédia ou cryptographique bénéficiant d'une accélération matérielle.

L'activation de `cgo` pour lier cette bibliothèque C au processus Go résout le problème immédiat d'intégration, mais introduit trois inconvénients structurels :

1. **Couplage de la chaîne d'outils et de la compilation croisée** : `CGO_ENABLED=1` requiert un compilateur C, les en-têtes `libc` cibles et un éditeur de liens spécifique à la plateforme pour chaque système d'exploitation et architecture cible. La production d'artefacts `linux/arm64` ou `windows/arm64` depuis un poste `darwin/arm64` transforme une simple commande `go build` en une matrice complexe de compilateurs croisés et de `sysroots`.
2. **Surcharge d'ordonnancement du runtime** : chaque appel `cgo` franchit la frontière du runtime Go, bascule d'une pile de `goroutine` extensible vers une pile système et épingle un thread du système d'exploitation (`M`). Pour les appels à grain fin, le coût de transition (~50 à 150 ns par appel) et la contention de l'ordonnanceur s'accumulent rapidement.
3. **Effondrement du domaine de défaillance** : le code C s'exécute dans le même espace d'adressage virtuel que le runtime Go. Une seule écriture hors bornes (`out-of-bounds`), une utilisation après libération (`use-after-free`), un débordement de pile ou un appel à `abort()` à l'intérieur d'une fonction C corrompt les métadonnées du tas Go ou interrompt immédiatement l'ensemble du processus serveur, contournant `recover()` et entraînant l'échec de toutes les requêtes HTTP ou RPC en cours.

Lorsque les équipes tentent d'éviter `cgo`, les solutions alternatives courantes imposent un compromis différent. Les traductions mécaniques en pur Go de bases de code C préservent `CGO_ENABLED=0`, mais accusent souvent un retard par rapport aux versions amont en C, embarquent une couche de mémoire virtuelle émulée et effectuent d'importantes allocations sous charge. Déplacer la bibliothèque C dans un processus auxiliaire relié par TCP en boucle locale (`loopback TCP`) ou par des `Unix domain sockets` restaure l'isolation des défaillances, mais chaque appel subit deux changements de contexte noyau, des copies de tampons de socket et une sérialisation réseau.

Nous avons conçu HQQ en posant une question directe : et si la bibliothèque C résidait dans un processus OS distinct doté de son propre espace d'adressage virtuel, tandis que Go et C échangeraient des trames directement par l'intermédiaire de `cache-lines` CPU partagées sans solliciter le noyau sur le `fast path` ?

| Modèle d'intégration                 | `CGO_ENABLED=0` | Isolation des pannes | Appels système (`fast path`) | Allocations sur le tas par appel | Fidélité C11 amont   |
| :----------------------------------- | :-------------- | :------------------- | ---------------------------: | -------------------------------: | :------------------- |
| **Liaison in-process `cgo`**         | Non             | Aucune (tas partagé) |                            0 |                           0 à 1+ | Code C amont exact   |
| **RPC par sous-processus socket/pipe**| Oui            | Frontière processus  |                        2 à 4 |  Multiples (`framing` + E/S)     | Code C amont exact   |
| **Traduction mécanique C vers Go**   | Oui             | Go in-process        |                            0 |   Élevées sur appels complexes   | Runtime C émulé      |
| **IPC mémoire partagée HQQ**         | Oui             | Frontière processus  |      0 (attente adaptative)  |             0 (`StandardLink`)   | Code C amont exact   |

## Aperçu architectural : quatre couches à travers les frontières de processus

HQQ décompose l'isolation des processus en quatre couches composables afin que la mécanique des anneaux en mémoire partagée, la génération de code RPC typé, la vérification d'intégrité binaire et la supervision des processus enfants demeurent indépendantes.

```text
+-------------------------------------------------------------------+
| Processus applicatif Go (CGO_ENABLED=0)                           |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Client Go généré      |     | Superviseur de processus      |  |
|  | (gosuda.org/hqq/      |     | (gosuda.org/hqq/launch +      |  |
|  |  bindgen/rt)          |     |  gosuda.org/hqq/secureexec)   |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|  +-----------v-----------+                     | Tube anonyme     |
|  | Couche de transport   |                     | Lifeline         |
|  | (StandardLink /       |                     | (--parent-stdin) |
|  |  Advanced MPMC)       |                     |                  |
+--------------+---------------------------------+------------------+
               |                                 |
===============|======= Mémoire partagée ========|===================
               |     (mmap / CreateFileMapping)  |
+--------------v---------------------------------v------------------+
| Processus worker C11 (espace d'adressage isolé)                   |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Serveur C11 généré    |---->| Table de handles vérifiée par |  |
|  | & shims de lot        |     | génération (hqq_rpc.c)        |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|              +----------------+----------------+                  |
|                               |                                   |
|                     +---------v---------+                         |
|                     | Bibliothèque C    |                         |
|                     | native (SQLite..) |                         |
|                     +-------------------+                         |
+-------------------------------------------------------------------+
```

### 1. Transport en mémoire partagée (`gosuda.org/hqq` et `c/`)

Le paquet de base `gosuda.org/hqq` et son homologue C11 dans `c/` implémentent deux modes de transport en mémoire partagée au-dessus de POSIX `mmap` (Linux et macOS) et de Win32 `CreateFileMappingW` (Windows). Chaque segment partagé débute par un `superblock` `HQQ_STL3` vérifié qui fige la version du protocole, la géométrie des tampons et les PID des extrémités avant la lecture du moindre index d'anneau.

Tous les mots de contrôle critiques et en-têtes d'emplacements sont alignés sur des frontières de `cache-lines` de 64 octets afin que les cœurs producteur et consommateur n'entrent jamais en contention sur la même `cache-line` par faux partage (`false sharing`).

```text
Disposition d'emplacement StandardLink (alignée sur cache-line de 64 octets)
Décalage :    0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
En-tête :     | seq (u64 atomic)  | len (u32) | flags | réservé (complété à zéro)   |
              +-------------------+-------------------+-----------------------------+
Charge utile: | octets de charge utile [0 .. BufferSize - 1] (encodage direct)      |
              +---------------------------------------------------------------------+
```

| Champ     | Décalage |       Taille | Sémantique                                                                                                                                      |
| :-------- | -------: | -----------: | :---------------------------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00`   |          8 o | Compteur de séquence monotone. Les valeurs impaires indiquent une écriture en cours ; les valeurs paires publient une trame via `store-release`.|
| `len`     | `0x08`   |          4 o | Longueur en octets de la charge utile écrite dans l'emplacement (`0 <= len <= BufferSize`).                                                     |
| `flags`   | `0x0C`   |          4 o | Bits de contrôle de la trame (continuation, statut d'erreur ou avis d'arrêt).                                                                   |
| `payload` | `0x40`   | `BufferSize` | Région contiguë de charge utile lue et écrite sur place sans copies intermédiaires.                                                              |

Les appelants choisissent entre deux niveaux de transport selon la structure de concurrence :

- **`StandardLink` (session SPSC 1:1)** : associe une session client et une session serveur via des emplacements dédiés aux requêtes et aux réponses, protégés par un verrou de séquence (`SeqLock`). Sur le `fast path`, l'écrivain sérialise directement dans l'emplacement projeté et valide avec un `store-release` atomique ; le lecteur effectue une brève attente active en espace utilisateur avant de se rabattre sur les primitives de réveil du système d'exploitation (`futex` sous Linux, `__ulock_wait` sous macOS, `WaitOnAddress` sous Windows). Un aller-retour (`round trip`) d'une trame unique s'effectue en ~200 ns avec `0 allocs/op`.
- **`Advanced` (anneau de répartition MPMC)** : multiplexe `M` appelants Go concurrents sur `N` threads `worker` C à l'aide d'un anneau de soumission multi-producteurs multi-consommateurs sans verrou (`lock-free`), d'un pool d'emplacements partagé et d'une table de complétion indexée. Les appelants réservent un emplacement, publient son index dans l'anneau et attendent sur leur entrée de complétion pendant que les threads `worker` dépilent et traitent les requêtes dans le désordre.

Les deux niveaux surveillent en permanence la vitalité du pair. Chaque extrémité met à jour un horodatage monotone atomique via `Heartbeat()` et inspecte `PeerAlive(timeout)` pendant l'attente. Si un processus `worker` s'effondre en cours d'appel, le pair détecte immédiatement l'expiration du battement de cœur ou la disparition du PID, interrompt les attentes bloquées avec `ErrPeerGone` et prend en charge la reprise atomique de session (`Takeover`) sans abandonner de fichiers de mémoire partagée bloqués.

### 2. RPC sans allocation et `handles` vérifiés par génération (`gosuda.org/hqq/bindgen`)

Écrire manuellement le `framing` en mémoire partagée pour une bibliothèque C comprenant des dizaines de fonctions est fastidieux et source d'erreurs. `hqq-bindgen` est un compilateur de schémas qui lit un fichier en langage de définition d'interface (`.idl`) (ou en génère un directement depuis un en-tête C `.h` via `hqq-bindgen init`) et produit un paquet client Go sans `cgo` ainsi qu'un squelette de serveur C11.

L'erreur la plus dangereuse dans toute liaison C consiste à exposer des pointeurs C bruts (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) de part et d'autre de la frontière de langage. Si un appelant transmet un pointeur après sa libération, fournit un pointeur appartenant à une autre session ou corrompt une adresse entière, la bibliothèque C déréférence une mémoire invalide.

`hqq-bindgen` interdit les pointeurs bruts sur le canal de communication. À la place, l'IDL modélise les ressources C avec état sous forme de déclarations `handle` typées :

```text
service sqlite3 {
    handle Db;
    handle Stmt @owned_by(Db);

    fn open_v2(path: string, flags: i32) -> result<Db, i32>;
    fn prepare_one(db: Db, sql: string) -> result<Stmt, i32>;
    fn finalize(stmt: @consume Stmt) -> result<void, i32>;
    fn close(db: @consume Db) -> result<void, i32>;
}
```

Sur le canal, chaque `handle` est un entier de 64 bits regroupant un index de table sur 32 bits et un compteur de génération non nul sur 32 bits : `(uint64_t)generation << 32 | index`. Le runtime C (`c/src/hqq_rpc.c`) maintient une table de `handles` par session respectant trois invariants :

1. **Validation de la génération** : chaque recherche vérifie que l'emplacement est occupé, que sa génération enregistrée correspond aux 32 bits de poids fort du `handle` et que son étiquette de type concorde avec le type du paramètre (`Db` contre `Stmt`). La réutilisation d'un `handle` fermé échoue immédiatement avec `HQQRPC_E_BAD_HANDLE` avant même d'appeler la bibliothèque C.
2. **Propriété hiérarchique (`@owned_by`)** : comme `Stmt` est annoté avec `@owned_by(Db)`, la fermeture d'un `handle` `Db` parcourt automatiquement tous les `handles` enfants `Stmt` actifs détenus par ce `Db` et exécute leurs destructeurs dans l'ordre inverse d'allocation (`sqlite3_finalize` avant `sqlite3_close_v2`).
3. **Balayage de fin de session** : si un client Go se déconnecte ou subit une panne sans fermer ses `handles`, le destructeur de session du serveur C balaie l'intégralité de la table de `handles` de la session dans l'ordre inverse, garantissant l'absence totale de fuite mémoire C d'un redémarrage client à l'autre.

Avant qu'une session ne traite son premier appel RPC, le client et le serveur échangent une empreinte d'interface SHA-256 de 32 octets calculée sur l'IDL canonisé (préfixe `HQQ-BINDGEN-IDL-V1\n`). Si le client Go et le `worker` C ont été compilés à partir de schémas IDL incompatibles, le `handshake` rejette la connexion dès l'amorçage (`bootstrap`).

### 3. Exécution binaire infalsifiable (`gosuda.org/hqq/secureexec`)

Le déplacement de code C vers un binaire `worker` soulève une question de chaîne d'approvisionnement : comment le processus Go peut-il s'assurer que le binaire `worker` sur disque n'a pas été modifié ou remplacé entre la vérification et l'exécution ?

Appeler `crypto/sha256` sur un chemin de fichier puis lancer `os/exec.Command(path).Start()` laisse ouverte une fenêtre TOCTOU (*Time-of-Check to Time-of-Use*) durant laquelle un autre processus peut écraser ou substituer le fichier avant que le noyau ne l'exécute. `gosuda.org/hqq/secureexec` ferme cette fenêtre :

- Sous Linux, `secureexec` ouvre le binaire, diffuse son contenu dans un descripteur de fichier mémoire anonyme créé via `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)` tout en calculant son condensat SHA-256, vérifie ce condensat par rapport à une empreinte de 32 octets figée ou à un manifeste de version signé par Ed25519 (`cmd/hqq-manifest`), applique `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)` afin qu'aucun processus du système ne puisse altérer les pages, puis démarre le processus enfant à partir du descripteur scellé.
- Sous macOS et Windows, `secureexec` matérialise les binaires vérifiés dans des répertoires de cache verrouillés par permissions et indexés par empreinte SHA-256, puis vérifie la taille du fichier ainsi que l'intégrité du condensat avant le lancement.

### 4. Supervision de processus par ligne de vie parente (`gosuda.org/hqq/launch`)

Lorsqu'une application Go lance un processus `worker` C en arrière-plan, ce dernier ne doit jamais survivre à son parent en tant que processus orphelin, même si le parent Go est interrompu par `SIGKILL` (`kill -9`) et ne peut exécuter les gestionnaires de nettoyage `defer`.

`gosuda.org/hqq/launch` impose ce couplage de durée de vie au moyen d'un tube OS anonyme transmis à l'entrée standard du `worker` via l'option `--parent-stdin`. Le parent Go conserve l'extrémité en écriture du tube sans jamais y écrire ; le `worker` C surveille l'extrémité en lecture depuis un thread `lifeline` dédié. Si le processus Go se termine normalement, panique ou est tué par le noyau (`SIGKILL` ou `OOM killer`), le noyau ferme immédiatement le descripteur d'écriture. Le `worker` C reçoit alors `EOF` sur le tube en quelques microsecondes, interrompt les appels actifs, exécute les destructeurs de `handles` de session, supprime les fichiers de mémoire partagée et se termine proprement.

## Démarrage rapide : appeler un service généré

Avec `hqq-bindgen` et `launch`, l'appel d'un `worker` C isolé depuis Go se présente comme un client Go typé classique tout en conservant `CGO_ENABLED=0` :

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"gosuda.org/hqq/bindgen/rt"
	"gosuda.org/hqq/launch"
	"gosuda.org/hqq/secureexec"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hash, err := secureexec.ParseHash("7649b1b45dacd934cde8149f35f4fcc3937f6486fbac23ce976466719b3752bb")
	if err != nil {
		log.Fatal(err)
	}

	listener, err := launch.NewListenerName("demo")
	if err != nil {
		log.Fatal(err)
	}

	srv, err := launch.Start(ctx, launch.Config{
		Binary:   "/path/to/verified-worker",
		SHA256:   hash,
		Listener: listener,
		Args:     []string{listener},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	fmt.Printf("worker running on shared-memory listener %s (opts=%+v)\n", listener, rt.SessionOptions{})
}
```

## Structure du dépôt

Chaque sous-système de `gosuda.org/hqq` est organisé en paquets ciblés aux frontières explicites :

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) et primitives d'anneaux en mémoire partagée de bas niveau
├── advanced.go / slotpool.go  # Répartiteur Advanced (MPMC), pool d'emplacements et table de complétion
├── shm_*.go / wait_*.go       # mmap/CreateFileMapping et futex/ulock/WaitOnAddress spécifiques à l'OS
├── c/                         # Bibliothèque de transport C11 (hqq.c) et runtime serveur RPC (hqq_rpc.c)
├── bindgen/                   # Analyseur IDL hqq-bindgen, vérificateur (V1-V41) et générateur de code Go/C11
│   └── rt/                    # Runtime client Go sans allocation pour les services générés
├── secureexec/                # Vérification SHA-256 / manifeste Ed25519 et exécution scellée via memfd
├── launch/                    # Superviseur de processus worker avec gestion de ligne de vie --parent-stdin
├── cmd/hqq-manifest/          # Outil CLI pour générer et signer les manifestes de binaires de version
└── spec/                      # Spécifications binaires exécutables et vecteurs de test de référence (BINDGEN.md)
```

Pour découvrir comment HQQ alimente des remplacements `drop-in` prêts pour la production de deux des bibliothèques `cgo` les plus répandues de l'écosystème Go, consultez les paquets complémentaires construits sur cette pile :

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)** : pilote `database/sql` compatible `drop-in` avec `github.com/mattn/go-sqlite3`, exécutant SQLite C natif `3.54.1` via la mémoire partagée avec préchargement (`prefetching`) par lots pipelinés.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)** : remplacement `drop-in` de `github.com/DataDog/zstd`, exécutant `libzstd 1.5.7` natif en C dans un `worker` isolé en mémoire partagée avec contextes sans allocation et traitement par lots.
- **Dépôt GitHub** : [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
