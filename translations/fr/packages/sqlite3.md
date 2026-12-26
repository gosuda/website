---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3 : Driver database/sql CGO_ENABLED=0 sur shared-memory IPC'
description: Driver database/sql SQLite 3.54.1 prêt à l'emploi pour Go avec CGO_ENABLED=0, isolation par worker process en shared-memory HQQ, batch row prefetching de 64 KiB et binaires attestés SLSA.
language: fr
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` est un `driver` `database/sql` avec `CGO_ENABLED=0` pour Go qui exécute l'`amalgamation` C officielle de SQLite `3.54.1` au sein d'un `worker process` isolé via des `shared-memory rings` [HQQ](https://gosuda.org/hqq). Il s'enregistre sous le nom de `driver` standard `"sqlite3"`, prend en charge les paramètres de requête `DSN` de `github.com/mattn/go-sqlite3`, embarque des binaires serveur précompilés et attestés SLSA pour six cibles de système d'exploitation et d'architecture, et emploie le `request pipelining` accompagné d'un `batch prefetching` de 64 KiB afin de surpasser le `cgo` en processus sur les requêtes multi-lignes.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## Pourquoi un autre `driver` SQLite pour Go ?

SQLite figure parmi les logiciels les plus déployés au monde, et pourtant son utilisation depuis Go a historiquement contraint les ingénieurs à un choix délicat entre simplicité de compilation et fidélité du moteur.

D'un côté se trouve `github.com/mattn/go-sqlite3`, la référence de longue date de la communauté. Il encapsule directement l'`amalgamation` C officielle de SQLite via `cgo`. Vous bénéficiez ainsi du véritable `query planner` C, de la sémantique complète de concurrence WAL et d'une gestion prévisible de la mémoire C. Le coût en est `CGO_ENABLED=1` : les compilations locales et les `pipelines` CI ralentissent, les images de conteneurs minimales `scratch` ou `distroless` exigent des bibliothèques d'exécution C correspondantes, la `cross-compilation` vers un autre système d'exploitation ou une autre architecture CPU nécessite une `cross-toolchain` C complète, et toute corruption mémoire en C partage l'espace d'adressage du processus Go.

De l'autre côté se trouvent les portages SQLite en `pure-Go`, générés par traduction mécanique de l'`amalgamation` C vers du code source Go au-dessus d'un `runtime` C émulé (`libc`). Ils rétablissent `CGO_ENABLED=0`, ce qui rend les compilations triviales. Toutefois, sous des charges de travail soutenues, le `heap` C traduit et les allocations Go par ligne accroissent la pression sur le `garbage-collection`, tandis que des cas limites subtils concernant le `locking`, les `busy timeouts` ou la `statement interruption` peuvent diverger des compilations C natives.

Nous avons conçu `gosuda.org/sqlite3` afin que les applications Go n'aient plus à choisir entre `CGO_ENABLED=0` et le véritable moteur C de SQLite. En compilant l'`amalgamation` C officielle de SQLite `3.54.1` dans un serveur dédié en `shared-memory` (`hqq-sqlite-server`) et en communiquant via `gosuda.org/hqq`, votre binaire Go se compile avec `CGO_ENABLED=0` tout en exécutant un SQLite C non modifié et optimisé avec `-O3` au-delà d'une frontière de processus.

## Exécution sans configuration : de `go get` à `sql.Open`

Le remplacement de `github.com/mattn/go-sqlite3` dans une base de code Go existante exige uniquement de modifier le chemin du `blank import`. Le `driver` s'enregistre sous le nom `"sqlite3"` (ainsi que `"hqq-sqlite"` pour une sélection explicite) et accepte les mêmes chaînes de requête `DSN` :

```go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	_ "gosuda.org/sqlite3"
)

func main() {
	dsn := "file:app.db?_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate&_foreign_keys=on"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (name) VALUES (?)`, "Ada Lovelace"); err != nil {
		log.Fatal(err)
	}

	var id int64
	var name string
	if err := db.QueryRowContext(ctx, `SELECT id, name FROM users WHERE name = ?`, "Ada Lovelace").Scan(&id, &name); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("user #%d: %s\n", id, name)
}
```

### Binaires `worker` embarqués et attestés SLSA

Une question naturelle se pose lorsqu'on apprend qu'une bibliothèque recourt à un `worker process` C : _« Dois-je installer ou distribuer un binaire C séparé aux côtés de mon programme Go ? »_

Non. `gosuda.org/sqlite3` embarque des binaires `hqq-sqlite-server` précompilés pour l'ensemble des six cibles majeures directement dans des fichiers Go munis de `build tags` par plateforme (`internal/embedded/embed_<goos>_<goarch>.go`). Puisque les `build constraints` de Go ne compilent que le fichier correspondant à vos `GOOS` et `GOARCH` cibles, la `cross-compilation` `GOOS=linux GOARCH=arm64 go build` n'embarque automatiquement que le binaire serveur `linux/arm64` d'environ 1,4 MiB.

| OS cible    | Arch cible (`GOARCH`) | Binaire embarqué                      | Toolchain de compilation et provenance            |
| :---------- | :-------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`      | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**   | `arm64`, `amd64`      | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows** | `amd64`               | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows** | `arm64`               | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Lorsque `sql.Open` établit sa première connexion, `autolaunch.go` matérialise le binaire embarqué dans le répertoire de cache de l'utilisateur (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), vérifie son empreinte cryptographique SHA-256 par rapport à la `map` `ReleaseHashes` épinglée dans `hashes.go` via `gosuda.org/hqq/secureexec`, et lance le `worker` avec `--parent-stdin` afin que sa durée de vie soit strictement liée à celle de votre processus Go.

### Compatibilité `DSN` `clean-room` avec `mattn/go-sqlite3`

Afin de fonctionner comme un véritable remplacement direct, l'analyseur `DSN` (`dsn.go`) implémente une réplique `clean-room` des paramètres de connexion et de `pragma` employés dans les bases de code `mattn/go-sqlite3` :

| Paramètre de requête `DSN`                                                                    | Valeurs acceptées                                       | Effet SQLite                                                                                         |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :--------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Entier en millisecondes (par ex. `5000`)                | Appelle `sqlite3_busy_timeout(db, ms)` à l'ouverture de la session.                                  |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Exécute `PRAGMA journal_mode = <mode>`.                                                              |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Sélectionne `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` ou `BEGIN DEFERRED` pour `db.BeginTx`.              |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Exécute `PRAGMA foreign_keys = ON/OFF`.                                                              |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Exécute `PRAGMA synchronous = <level>`.                                                              |
| `_cache_size`                                                                                 | Entier en pages ou `-KiB` (par ex. `-20000`)            | Exécute `PRAGMA cache_size = <val>`.                                                                 |
| `_loc`                                                                                        | `auto` ou fuseau horaire IANA (par ex. `UTC`, `Asia/Seoul`) | Analyse les colonnes texte `DATETIME`/`TIMESTAMP` en `*time.Time` dans le fuseau horaire cible.   |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Définit `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` ou `SQLITE_OPEN_MEMORY`. |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Booléens ou entiers de mode                             | Applique le `PRAGMA` de session correspondant lors de l'initialisation de la connexion.              |

## Transformer l'isolation de processus en avantage de débit

À première vue, exécuter SQLite dans un processus distinct semble nécessairement plus lent que d'appeler `sqlite3_step` en processus via `cgo`. En pratique, l'inverse se produit dès qu'une requête renvoie plus d'une seule ligne.

### Le coût caché des appels `cgo` ligne par ligne

Dans un `driver` SQLite `cgo` conventionnel, `database/sql` pilote l'itération une ligne et une colonne à la fois. La lecture de 1 000 lignes comportant 4 colonnes déclenche :

- 1 000 appels `cgo` vers `sqlite3_step`
- 4 000 appels `cgo` vers `sqlite3_column_type` et `sqlite3_column_int64` / `sqlite3_column_text`
- Des milliers de franchissements de frontière individuels entre le `scheduler` Go et la pile C

### `Request pipelining` et `batch prefetching` de 64 KiB

`gosuda.org/sqlite3` élimine les franchissements de frontière par ligne en repensant le `wire protocol` autour de deux mécanismes dans `stmt.go`, `rows.go` et `sqlite3/server/sqlite3_hooks.c` :

```text
Client Go (stmt.go / rows.go)                       Worker C11 (sqlite3_hooks.c)
-----------------------------                       ----------------------------
1. Pipeline en 1 vol :
   ResetAsync + BindValuesAsync
   + StmtInfoAsync + FetchRowsAsync(128)  =======>  reset -> bind -> stmt_info ->
                                                    boucle sqlite3_step() jusqu'à 128 lignes
                                          <=======  Lot 1 (lignes 1..128 compactées dans un slot de 64 KiB)
2. Déclenchement immédiat du prefetch :
   FetchRowsAsync(128) (Lot 2)            =======>  boucle sqlite3_step() pour les lignes 129..256
   Pendant que C parcourt le Lot 2, l'appelant Go
   lit les lignes 1..128 depuis le Lot 1 ! <=======  Lot 2 prêt en shared-memory
```

1. **`Single-Flight Query Pipelining` (`stmt.go`)** : Lorsque `QueryContext` ou `Stmt.QueryContext` exécute une instruction en lecture seule, `s.query()` soumet `reset`, `bind_values`, `stmt_info` (lors de la première exécution) et `fetch_rows` de manière asynchrone en un seul vol en `shared-memory`. Les quatre opérations s'exécutent consécutivement sur le `worker` C et reviennent en un seul `round trip`.
2. **Boucles de lot C serrées et `prefetch` asynchrone (`rows.go`)** : À l'intérieur de `fetch_rows` (`sqlite3_hooks.c`), le `worker` C appelle `sqlite3_step(stmt)` dans une boucle C native, encodant jusqu'à `FetchSize` lignes (128 par défaut) directement dans le slot de réponse en `shared-memory` de 64 KiB jusqu'à ce que la limite du lot soit atteinte, que le slot soit plein ou que `SQLITE_DONE` survienne. Dès que `rows.ingest()` décode le lot 1, il déclenche `FetchRowsAsync` pour le lot 2 avant même de renvoyer la première ligne à l'appelant. Pendant que votre code Go parcourt le lot 1, le `worker` C exécute déjà le lot 2 sur un autre cœur CPU.

Sur Apple M4 (`darwin/arm64`), la comparaison entre `gosuda.org/sqlite3` (`CGO_ENABLED=0`) et `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) sur la même base de données SQLite met en évidence l'effet du `batching` et du `pipelining` :

| Charge de travail                        | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Vitesse relative                     |
| :--------------------------------------- | -------------------------------------: | ------------------------------------: | :----------------------------------- |
| **Sélection ponctuelle (`QueryRow` par PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01x (parité, 11x moins d'allocs)** |
| **Lecture de 100 lignes (`rows.Next`)**  |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78x plus rapide**                |
| **Lecture de 1 000 lignes (`rows.Next`)**|  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77x plus rapide**                |
| **Insertion préparée (`Autocommit`)**    |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10x plus rapide (0 alloc)**      |
| **Lot transactionnel de 100 lignes**     |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01x (500x moins d'allocs)**      |

## Annulation, `path sandboxing` et récupération du `connection pool`

L'exécution de SQLite dans un `worker` isolé renforce également la manière dont le `driver` gère les délais d'expiration, le SQL non fiable et les frontières du système de fichiers :

- **Annulation déterministe du contexte (`conn.go` et `errors.go`)** : Chaque appel du `driver` arme une garde légère `context.AfterFunc` (`cn.guard`). Si le `context.Context` de l'appelant est annulé ou si son échéance expire pendant qu'une requête récursive lente ou une attente de verrou est en cours sur le serveur, la garde marque la connexion comme défectueuse, interrompt le lien de session local et envoie une trame `Cancel()` hors bande. Le `worker` C invoque immédiatement `sqlite3_interrupt(db)`, débloquant ainsi `sqlite3_step`, tandis que le `driver` Go associe le statut `SQLITE_INTERRUPT` résultant à `context.Canceled` ou `context.DeadlineExceeded` et demande à `database/sql` de remplacer la connexion dans le `pool`.
- **`Directory sandboxing` (`sqlsrv_pathrules.c`)** : Le `worker` C applique les règles de chemin `--allow-dir` lors de chaque appel `open_v2`, en résolvant les `symlinks` et en rejetant toute traversée relative `..` hors du répertoire autorisé. `sqlite3_load_extension` et `SQLITE_LIMIT_ATTACHED` sont désactivés par défaut afin qu'une injection SQL ne puisse pas s'échapper du répertoire de la base de données ni charger de bibliothèques partagées arbitraires.

## Organisation du dépôt

Le dépôt est structuré de telle sorte que le paquet de premier niveau fournisse le `driver` `database/sql` prêt à l'emploi, tandis que `launcher/` et `sqlite3/` demeurent accessibles pour des déploiements avancés avec serveur personnalisé :

```text
gosuda.org/sqlite3
├── driver.go / api.go         # Enregistrement du driver database/sql ("sqlite3") et API Connector
├── dsn.go                     # Analyseur DSN clean-room mattn/go-sqlite3 et configuration des pragmas
├── conn.go / tx.go            # Cycle de vie de session, garde de contexte et machine à états transactionnelle
├── stmt.go / rows.go          # Request pipelining en un seul vol et batch prefetching de 64 KiB
├── errors.go                  # Codes d'erreur SQLite primaires/étendus typés et correspondance de sentinels
├── autolaunch.go / hashes.go  # Matérialisation sans configuration du serveur embarqué et épinglage SHA-256
├── internal/embedded/         # Binaires //go:embed étiquetés par plateforme (linux, darwin, windows)
├── launcher/                  # Superviseur de processus configurable pour déploiements de serveurs personnalisés
└── sqlite3/                   # Client Go hqq-bindgen généré et source du serveur SQLite C11
    └── server/                # Implémentation du serveur C11 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Prise en main

Installez le module avec `go get` et ouvrez votre base de données avec `sql.Open("sqlite3", dsn)` :

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **Dépôt GitHub** : [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **Référence `DSN` et `pragma`** : [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Architecture et `wire protocol`** : [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)
