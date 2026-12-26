---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd : compression DataDog/zstd drop-in sans CGO et avec isolation des plantages'
description: Bibliothèque Go Zstandard avec CGO_ENABLED=0 exécutant la bibliothèque C libzstd 1.5.7 en amont au sein d'un processus worker en shared memory, offrant une API compatible DataDog/zstd, des contextes réutilisables et un traitement par lots bulk.
language: fr
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` est une bibliothèque de compression Go compatible `CGO_ENABLED=0` qui exécute le moteur C officiel de Zstandard (`libzstd 1.5.7`) au sein d'un processus worker isolé via la shared memory [HQQ](https://gosuda.org/hqq). Elle fournit une API de remplacement drop-in pour `github.com/DataDog/zstd` (comprenant les opérations one-shot `Compress`/`Decompress`, le streaming `io.Writer`/`io.Reader`, les dictionnaires pré-digérés ainsi que des contextes réutilisables zero-allocation) tout en maintenant l'exécution du code C entièrement hors de l'espace d'adressage du runtime Go.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Pourquoi la décompression doit résider hors du heap Go

Dans les systèmes backend en production, la compression et la décompression se situent directement à la frontière des entrées non fiables. Les collecteurs de journaux, les courtiers de messages, les passerelles RPC et les moteurs de stockage décompressent chaque minute des gigaoctets de trames fournies par des sources externes.

De nombreuses équipes Go optent pour `github.com/DataDog/zstd`, car cette bibliothèque se lie directement à `libzstd` en C en amont : l'implémentation C offre un débit monocœur élevé, des taux de compression rigoureux par dictionnaire sur les petits enregistrements et des arènes C off-heap (`ZSTD_CCtx` et `ZSTD_DCtx`) qui n'alourdissent pas les temps de balayage du garbage collector de Go.

La liaison de `libzstd` à un service Go par le biais de `cgo` entraîne toutefois deux contraintes opérationnelles majeures :

1. **Friction lors de la compilation et du déploiement** : tout comme `go-sqlite3`, `DataDog/zstd` exige `CGO_ENABLED=1` ainsi qu'une chaîne d'outils de compilation C cible. La compilation croisée de services ou la production de binaires statiques pour `linux/arm64` ou `windows/arm64` nécessite des sysroots C externes.
2. **Espace d'adressage partagé pour les entrées non fiables** : la décompression de charges utiles corrompues ou malveillantes au sein du même espace d'adressage virtuel que le serveur Go implique que toute anomalie dans le code C natif ou dans la gestion personnalisée des dictionnaires peut provoquer l'arrêt brutal de l'intégralité du processus Go.

`gosuda.org/zstd` conserve exactement le moteur C `libzstd 1.5.7` en amont ainsi que l'API familière `github.com/DataDog/zstd`, mais déporte l'exécution C dans un processus enfant vérifié (`zstd_server`) relié au programme Go par une shared memory alignée sur les lignes de cache.

## Remplacement drop-in pour `github.com/DataDog/zstd`

La migration depuis `github.com/DataDog/zstd` requiert uniquement de modifier le chemin d'importation vers `"gosuda.org/zstd"`. Aucune installation de binaire externe ni aucun code de configuration n'est nécessaire : dès le premier appel, `gosuda.org/zstd` matérialise un binaire `zstd_server` intégré et attesté SLSA correspondant à la plateforme, vérifie son empreinte SHA-256 via `gosuda.org/hqq/secureexec` et ouvre un pool de sessions en shared memory.

```go
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"gosuda.org/zstd"
)

func main() {
	// 1. Compress / Decompress one-shot (reproduit github.com/DataDog/zstd)
	src := []byte("shared-memory zstd payload without cgo")
	compressed, err := zstd.CompressLevel(nil, src, zstd.BestSpeed)
	if err != nil {
		log.Fatal(err)
	}
	plain, err := zstd.Decompress(nil, compressed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("one-shot: %d bytes -> %d bytes (%s)\n", len(src), len(compressed), plain)

	// 2. Writer et Reader en streaming avec prise en charge des dictionnaires
	var buf bytes.Buffer
	w := zstd.NewWriterLevel(&buf, zstd.DefaultCompression)
	if _, err := w.Write(src); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}

	r := zstd.NewReader(&buf)
	defer r.Close()
	streamed, err := io.ReadAll(r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("streamed: %s\n", streamed)
}
```

### Plateformes prises en charge et binaires intégrés

Les six plateformes cibles sont livrées avec des binaires worker précompilés, épinglés par SHA-256 et intégrés au moyen de build tags spécifiques à chaque plateforme (`internal/embedded/embed_<goos>_<goarch>.go`) :

| OS cible    | Architecture cible (`GOARCH`) | Binaire intégré                 | Taille binaire | Chaîne de compilation et provenance               |
| :---------- | :---------------------------- | :------------------------------ | -------------: | :------------------------------------------------ |
| **Linux**   | `amd64`, `arm64`              | `zstd_server_linux_<arch>`      | ~770 - 880 KiB | GCC `-O3`, Provenance SLSA Build L3               |
| **macOS**   | `arm64`, `amd64`              | `zstd_server_darwin_<arch>`     | ~660 - 795 KiB | AppleClang `-O3`, Provenance SLSA Build L3        |
| **Windows** | `amd64`                       | `zstd_server_windows_amd64.exe` |       ~818 KiB | MSVC `-O2`, Provenance SLSA Build L3              |
| **Windows** | `arm64`                       | `zstd_server_windows_arm64.exe` |       ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Au cœur du chemin de données en shared memory

Afin de maintenir un débit compétitif par rapport au `cgo` en processus, `gosuda.org/zstd` évite la sérialisation par socket ainsi que les allocations sur le heap sur le hot path.

### 1. Encodage par slot zero-allocation (`zstd_ctx.go` et `c/zstd_hooks.c`)

Lorsque vous utilisez un `zstd.Ctx` réutilisable (ou lorsque les fonctions de niveau paquet `Compress` et `Decompress` empruntent un `Ctx` au pool de sessions interne), les données transitent directement par le slot `StandardLink` mappé :

```text
Appelant Go (zstd.Ctx)                  Slot en shared memory                 Worker C11 (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Payload du slot de requête  ------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Payload du slot de réponse  <-------  Écrit la trame compressée directement
                                                                              dans le slot de réponse partagé
```

1. Le client `hqq-bindgen` généré copie `src` directement dans le slot de requête mappé en mémoire et inverse le mot de séquence `SeqLock`.
2. Le worker C lit `src` sur place depuis le slot de requête et transmet directement le pointeur de payload du slot de réponse en tant que tampon de destination à `ZSTD_compressCCtx` ou `ZSTD_decompressDCtx`.
3. Le client Go copie la tranche résultante depuis le slot de réponse vers la tranche `dst` fournie par l'appelant. En régime permanent, `ctx.CompressTo(dst, src, level)` et `ctx.DecompressInto(dst, src)` effectuent `0 allocs/op`.

Les dictionnaires pré-digérés (`CDict` et `DDict`) résident dans le worker C derrière des handles de 64 bits vérifiés par génération (`handle CDict`, `handle DDict` dans `zstd.idl`). La création unique d'un dictionnaire via `ctx.NewCDict(rawDict, level)` analyse les tables du dictionnaire au sein du worker C et retourne un handle léger réutilisable sur des milliers d'appels sans retransmettre les octets du dictionnaire.

### 2. Amortissement de la surcharge IPC par cadrage bulk (`zstd_bulk.go`)

Pour les charges utiles volumineuses (16 KiB et au-delà), l'aller-retour en shared memory d'environ 200 ns est négligeable face au temps CPU consommé à l'intérieur de `libzstd`. Toutefois, pour les charges de travail qui compressent simultanément des milliers de petits messages de 100 octets à 1 KiB, le coût cumulé de 200 ns par élément devient significatif.

`gosuda.org/zstd` met à disposition `CompressBulk` et `DecompressBulk` sur `BulkCtx` (`zstd_bulk.go`) afin d'éliminer les allers-retours par élément :

```go
bctx, err := client.NewBulkCtx(1 << 20)
if err != nil {
	log.Fatal(err)
}
defer bctx.Close()

items := [][]byte{
	[]byte(`{"event":"login","user":101}`),
	[]byte(`{"event":"purchase","user":101,"amount":4200}`),
	[]byte(`{"event":"logout","user":101}`),
}
compressedItems, err := bctx.CompressBulk(nil, items, zstd.DefaultCompression)
```

`CompressBulk` regroupe l'intégralité du lot `[][]byte` dans une unique trame de requête préfixée par la longueur en shared memory. Le worker C parcourt chaque élément en C (`compress_bulk` dans `c/zstd_hooks.c`), écrit l'ensemble des trames compressées de manière contiguë dans le slot de réponse et renvoie le lot complet en un seul aller-retour en shared memory.

### 3. Résilience à la terminaison du worker sans plantage de l'appelant

Puisque `zstd_server` s'exécute dans un processus du système d'exploitation distinct, une défaillance fatale au sein du worker C n'interrompt jamais votre application Go :

- Si `zstd_server` est arrêté de manière externe (par exemple par `SIGKILL` ou par un événement OOM), la couche de transport HQQ détecte immédiatement la rupture du pair et renvoie une erreur typée `*rt.TransportError` depuis l'appel `Compress` ou `Decompress` en cours.
- Les fonctions de niveau paquet (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) détectent automatiquement la disparition du worker par défaut partagé, démarrent une nouvelle instance vérifiée de `zstd_server` lors de l'appel suivant et reprennent le fonctionnement normal.

## Structure du dépôt

Le code source sépare la façade drop-in `DataDog/zstd` des primitives bas niveau de session et de traitement bulk de `hqq-bindgen` :

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # API drop-in Compress/Decompress, pool de récupération automatique et empreintes SHA-256
├── zstd_stream.go             # Writer/Reader en streaming (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Wrappers zero-allocation Ctx, CDict et DDict sur hqq-bindgen
├── zstd_bulk.go               # Cadrage CompressBulk et DecompressBulk en un seul aller-retour
├── zstd.go                    # Client Go hqq-bindgen généré pour le service IDL zstd
├── zstd.idl                   # Schéma IDL HQQ définissant Context, CDict, DDict et les méthodes RPC
├── internal/embedded/         # Binaires zstd_server //go:embed taggés par plateforme (6 cibles OS/Arch)
└── c/                         # Implémentation du serveur C11 (zstd_server.c, zstd_hooks.c, main.c)
```

## Pour commencer

Installez `gosuda.org/zstd` avec `go get` et utilisez-le avec `CGO_ENABLED=0` :

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **Dépôt GitHub** : [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Architecture et benchmarks** : [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **Runtime principal HQQ** : [https://gosuda.org/hqq](https://gosuda.org/hqq)
