---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Environnements Docker rapides et isolés pour les rollouts de RL d'agents IA avec gvx
description: Comment exécuter en toute sécurité des centaines d'environnements Docker et Kubernetes parallèles, fortement isolés et non privilégiés pour SWE-bench et les rollouts de reinforcement learning d'agents de programmation avec des réinitialisations de volumes ext4lite copy-on-write en 100 millisecondes.
language: fr
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Le goulot d'étranglement en matière de sécurité et d'infrastructure dans les rollouts de RL d'agents de programmation

L'entraînement et l'évaluation d'agents d'ingénierie logicielle sur des benchmarks et des frameworks de reinforcement learning (RL) tels que **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** et **OpenHands** nécessitent l'exécution de milliers de rollouts simultanés de **code non fiable généré par des LLM**. Dans les tâches réelles d'ingénierie logicielle, un agent ne se contente pas de modifier des fichiers texte : il exécute `docker build`, déploie des bases de données et des microservices via `docker compose`, lance des suites de tests d'intégration et inspecte les journaux des conteneurs.

À l'échelle des rollouts (de 128 à 1 024 épisodes simultanés par cluster), l'infrastructure de conteneurs existante se heurte à quatre goulots d'étranglement systémiques en matière de sécurité et de performances :

1. **Contention de verrou sur le `dockerd` de l'hôte et fuite d'état** : Diriger des centaines de workers de RL simultanés vers un unique `/var/run/docker.sock` de l'hôte confère à chaque agent un accès équivalent à `root` sur le démon de l'hôte, sérialise l'extraction des couches d'images, épuise les allocations de sous-réseaux `docker0`, déclenche des erreurs `Another app is currently holding the xtables lock` dans l'`iptables` de l'hôte et laisse des conteneurs orphelins entre les épisodes.
2. **Risque d'évasion de conteneur DinD privilégié** : L'exécution de conteneurs `docker:dind` standards requiert `--privileged` (`CAP_SYS_ADMIN`), ce qui expose les périphériques blocs bruts de l'hôte, les release agents des cgroups et les modules du kernel aux rollouts de RL non fiables.
3. **Contraintes de virtualisation matérielle (`/dev/kvm`)** : Les runtimes de microVM (`Firecracker`, `QEMU`, `Kata Containers`) isolent proprement les kernels internes, mais exigent `/dev/kvm`. Les pods Kubernetes standards dépourvus de virtualisation imbriquée, les instances cloud bare-metal sur lesquelles KVM est désactivé ainsi que les sandboxes `gVisor` (`runsc`) existantes ne peuvent pas lancer de microVM KVM.
4. **Latence élevée de réinitialisation d'épisode (`env.reset()`)** : Démarrer un nouvel environnement `docker:dind` et télécharger ou décompresser les images de base pour chaque épisode de RL prend de 10 à 60 secondes, ce qui laisse les workers d'entraînement GPU inactifs dans l'attente de la réinitialisation de l'environnement.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, renommée depuis `rungv` dans `v0.23`, et SDK Go `z.gfire.dev/gvx/pkg/gvx`) fournit un **runtime de rollout sécurisé, exigeant peu d'efforts et économe en tokens** qui résout l'ensemble de ces quatre goulots d'étranglement. Chaque environnement de rollout s'exécute comme **un unique processus en espace utilisateur non privilégié et auto-verrouillé** (isolé par le kernel gVisor `Sentry` de Google, `pkg/hostlockdown` et une `netstack` en mémoire) dont l'intégralité de l'état `/var/lib/docker` réside à l'intérieur d'**un unique fichier `.ext4` copy-on-write (`ext4lite`)**.

> **Exécution exigeant peu d'efforts et économe en tokens pour les agents** : Lorsque `docker build` ou `docker compose` fonctionne immédiatement dans chaque épisode (ou peut être initialisé par l'agent en un seul tour de 3 commandes via `rungvx`), les rollouts de RL ne gaspillent ni tokens de la fenêtre de contexte ni budget d'étapes à diagnostiquer des échecs `ulimit` de `service docker start`, des erreurs `iptables-nft` ou des rejets `pivot_root` de `runc`. Chaque token de la trajectoire est consacré à la résolution de la véritable tâche d'ingénierie logicielle.
>
> **Sécurité sans privilèges pour les rollouts d'agents non fiables** : Chaque épisode `gvx` verrouille son propre processus sur le système d'exploitation hôte avant d'exécuter le code invité (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` sous Linux, Seatbelt `deny default` sous macOS, Untrusted/Restricted Token + Job Object sous Windows). Même si un agent de RL exécute `docker run --privileged` ou des commandes destructrices telles que `rm -rf /` à l'intérieur de son épisode, ces opérations demeurent strictement confinées au kernel `Sentry` en espace utilisateur et au fichier volume `.ext4` éphémère de cet épisode.

---

## Architecture de rollout : instances parallèles non privilégiées et snapshots par reflink

Dans `gvx`, chaque worker de rollout est un processus ordinaire non privilégié du système d'exploitation doté de son propre kernel gVisor `Sentry`, de sa propre `netstack` en espace utilisateur (`10.0.2.15/24`) et de son propre volume bloc `ext4lite` (`ep-N.ext4`), tout en partageant un cache d'images OCI `erofs` en lecture seule et adressable par contenu via le page cache de l'hôte.

![Architecture de rollout de RL d'agents parallèles avec gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Pourquoi les volumes `ext4lite` à fichier unique transforment l'économie des réinitialisations de RL

Parce que le système de fichiers `ext4lite` de `gvx` stocke un volume `ext4` complet journalisé par JBD2 (comprenant les répertoires de couches `overlayfs` de Docker, les attributs étendus `trusted.overlay.*`, les nœuds de périphériques whiteout et les métadonnées des images) dans un unique fichier régulier de l'hôte, la gestion du cycle de vie d'un épisode devient une simple opération sur fichier :

1. **`env.reset()` en 100 millisecondes via `cp --reflink=always`** :
   - Vous construisez une seule fois un fichier `golden-docker.ext4` contenant des images de base pré-téléchargées (`python:3.11`, `postgres:16`, `redis:7`, ou des images de base spécifiques aux tâches `SWE-bench`).
   - Au début de chaque épisode de RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (sur XFS, Btrfs, ZFS ou macOS APFS) crée un clone Copy-on-Write indépendant en moins de 100 millisecondes sans copier les blocs disque sous-jacents.
   - Seuls les blocs de 4 KiB modifiés durant cet épisode spécifique consomment de l'espace disque supplémentaire, et `size=` plafonne la croissance du volume par épisode afin qu'une compilation incontrôlée ne puisse pas saturer le disque du worker.
2. **Démantèlement sans résidu (`env.close()`)** :
   - Mettre fin au processus `rungvx` (`sb.Close()` en Go) et supprimer `ep-0042.ext4` libère 100 % des processus, sockets réseau, points de montage et ressources de stockage de l'épisode en ~10 millisecondes. Rien n'est jamais monté dans la table de montage du kernel hôte ni enregistré dans les cgroups de l'hôte.

---

## Flux de travail étape par étape : snapshot `.ext4` de référence et réinitialisation rapide d'épisode

Vous pouvez installer `rungvx` sur chaque nœud worker de rollout soit en téléchargeant le binaire précompilé attesté SLSA depuis [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` et en vérifiant `rungvx-${VERSION}-linux-amd64.tar.gz` avec `--bundle "rungvx-${VERSION}.sigstore.json"`), soit en exécutant `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Étape 1 : Créer une seule fois le volume `docker:dind` de référence

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Démarrer une instance docker:dind source adossée à golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Préremplir les images de base et le cache de compilation dans golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Arrêter proprement l'instance source afin qu'ext4lite vide et compacte l'image
kill -INT $SEED_PID
wait $SEED_PID
```

### Étape 2 : Lancer des épisodes de RL parallèles en 100 millisecondes

Chaque worker de rollout parallèle clone `golden-docker.ext4` par reflink et démarre une instance `docker:dind` isolée dans laquelle toutes les images sont déjà présentes dans `/var/lib/docker` :

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clone Copy-on-Write instantané (~100 ms sur XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Lancer un épisode isolé et non privilégié avec 4 GiB de RAM, 2 CPU, limites PID/disque et isolation LAN
LOG="/tmp/gvx-${EPISODE_ID}.log"
rungvx run \
  -m 4g --cpus 2 --pids-limit 512 \
  -isolate-lan \
  -p "unix:${SOCK}:2375" \
  --mount "type=volume,src=/srv/rl-episodes/${EPISODE_ID}.ext4,dst=/var/lib/docker,size=10g" \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >"$LOG" 2>&1 </dev/null &
EP_PID=$!

export DOCKER_HOST="unix://${SOCK}"
for i in $(seq 1 100); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$EP_PID" 2>/dev/null || { cat "$LOG" >&2; exit 1; }
  sleep 0.2
done

# À l'intérieur du worker de rollout, les images sont immédiatement disponibles sans téléchargement réseau
docker images

# Démantèlement de l'épisode après le calcul de la récompense (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Au-delà des clones disque : checkpoints à chaud, overlays de volumes CoW et contrôle de trafic sortant

Les versions récentes de `gvx` ajoutent trois primitives conçues pour les flottes d'évaluation à haute densité :

- **Snapshots de processus à chaud (`rungvx checkpoint` / `rungvx restore`)** : Préouvrez `-checkpoint-dir` et un socket de contrôle (`-S`) afin de capturer la mémoire, l'arborescence des processus, les points de montage et l'état réseau d'une sandbox active dans un bundle, puis de la reprendre dans un nouveau processus verrouillé, évitant ainsi un démarrage à froid pour les environnements d'évaluation préchauffés.
- **Overlays de volumes Copy-on-Write (`--mount type=overlay`) et volumes éphémères** : Pour les dépôts de benchmarks, jeux de données ou caches de paquets partagés en lecture seule (même sur des systèmes de fichiers dépourvus de prise en charge reflink), des centaines de workers peuvent partager un unique volume `.ext4` de base en lecture seule `LOCK_SH` sous un `tmpfs` éphémère ou une branche supérieure persistante (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Conservez `/var/lib/docker` lui-même sur un volume `ext4lite` directement cloné par reflink afin que le pilote `overlayfs` interne de Docker dispose d'un système de fichiers supérieur non overlay. Utilisez `--mount type=volume,ephemeral,size=4g,dst=/scratch` pour des disques temporaires bornés et nettoyés automatiquement.
- **Contrôle en direct (`gvx-ctrl/2`) et pare-feux NAT sur l'hôte** : Attachez `-S` pour exécuter `rungvx exec`, `cp`, `stats` et `update` en direct, et appliquez des listes d'autorisation par épisode à l'extérieur de l'invité avec `--nat-policy-file` (ainsi que `-isolate-lan` et les plafonds de bande passante `--net-tx-bps`/`--net-rx-bps`).

---

## Pool de rollouts programmatique à l'aide du SDK Go `z.gfire.dev/gvx/pkg/gvx`

Si votre serveur d'environnements de RL ou votre harnais d'évaluation est écrit en Go (ou appelle un démon de rollout Go via gRPC), vous pouvez gérer des épisodes de conteneurs parallèles directement à travers `z.gfire.dev/gvx/pkg/gvx`. Notez le compromis lié au verrouillage de l'hôte : `gvx.New` applique par défaut un verrouillage irréversible à l'échelle de l'ensemble du processus hôte ; par conséquent, **pour un confinement strict de l'hôte en trois anneaux par épisode, lancez un sous-processus `rungvx` par épisode**. Lorsque vous exécutez plusieurs épisodes au sein d'un unique processus worker Go persistant, partagez un seul `LayerCache` (mise en cache persistante de vérification `.erofs.id` depuis `v0.25+`) et définissez `DisableHostLockdown: true` :

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"z.gfire.dev/gvx/pkg/gvx"
	"z.gfire.dev/gvx/pkg/oci"
)

func runEpisode(ctx context.Context, cache *oci.LayerCache, goldenExt4, scratchDir string, epID int) error {
	epExt4 := filepath.Join(scratchDir, fmt.Sprintf("ep-%04d.ext4", epID))
	defer os.Remove(epExt4)

	// 1. Cloner par reflink le volume ext4lite de référence
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Appliquer un délai maximal d'horloge murale par épisode
	epCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sb, err := gvx.New(epCtx, gvx.Config{
		Platform:               gvx.PlatformAuto,
		NetworkMode:            gvx.NetModeNAT,
		IsolateLAN:             true,
		NetRaw:                 true,
		AllowPacketSocketWrite: true,
		AllowSUID:              true,
		LayerCache:             cache,
		// Requis lors de l'exécution de plusieurs épisodes dans un seul processus hôte
		// (pour un verrouillage complet de l'hôte en trois anneaux par épisode, lancer rungvx par épisode).
		DisableHostLockdown: true,
		OCIImage:            "docker:dind",
		Entrypoint:          []string{"sh", "-c"},
		EntrypointSet:       true,
		Cmd: []string{
			"dockerd-entrypoint.sh --tls=false >/var/log/dockerd.log 2>&1 & " +
				"until docker info >/dev/null 2>&1; do sleep 0.2; done && " +
				"docker run --rm python:3.11-slim python -c 'print(6 * 7)'",
		},
		Envv: []string{"DOCKER_TLS_CERTDIR="},
		Mounts: []gvx.Mount{
			{
				Kind:      gvx.MountVolume,
				ImagePath: epExt4,
				GuestPath: "/var/lib/docker",
				SizeBytes: 10 << 30, // Plafond de croissance de 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Plafond de 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 tâches invitées
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return fmt.Errorf("init episode %d: %w", epID, err)
	}
	defer sb.Close()

	exitCode, err := sb.Run(epCtx)
	if err != nil {
		return fmt.Errorf("run episode %d: %w", epID, err)
	}

	log.Printf("episode %d finished: exit=%d stdout=%q", epID, exitCode, stdout.String())
	return nil
}

func main() {
	ctx := context.Background()
	cache, err := gvx.NewLayerCache("")
	if err != nil {
		log.Fatal(err)
	}
	if err := runEpisode(ctx, cache, "/srv/rl-snapshots/golden-docker.ext4", "/srv/rl-episodes", 1); err != nil {
		log.Fatal(err)
	}
}
```

---

## Comparaison des runtimes de sandbox pour le RL d'agents

| Métrique / Exigence                                                      | `dockerd` hôte partagé                | `docker:dind` privilégié  | MicroVM Firecracker / KVM         | `gVisor` standard (`runsc`)            | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :----------------------------------------------------------------------- | :------------------------------------ | :------------------------ | :-------------------------------- | :------------------------------------- | :---------------------------------------------------------- |
| **`root` hôte ou `--privileged` requis**                                 | Oui (`docker.sock` = root)            | Oui (`--privileged`)      | Nécessite `/dev/kvm` + config TAP | Oui (ou `userns` + `mount`)            | **Non (processus unique non privilégié)**                   |
| **Fonctionne dans des Pods K8s non privilégiés / `runsc` existant**      | Non                                   | Non                       | Non (pas de `/dev/kvm`)           | Échoue (`EBUSY` sur seccomp imbriqué)  | **Oui (repli automatique sur boucle futex)**                |
| **Prend en charge `docker build` et `docker compose` internes**          | Partage le démon hôte                 | Oui                       | Oui                               | Échoue sans réglage DinD sur l'hôte    | **Oui (`overlayfs` sur `ext4lite`)**                        |
| **Isolation réseau par épisode**                                         | `docker0` / verrou `xtables` partagés | Namespace séparé          | NIC de VM séparée                 | netns séparé                           | **`netstack` isolée + politique NAT hôte**                  |
| **Latence de réinitialisation d'épisode à chaud (`env.reset()`)**        | 5s à 30s (purge conteneur/vol)        | 10s à 60s (démon à froid) | ~150 ms (snapshot VM)             | 5s à 20s                               | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**  |
| **Développement local multiplateforme (Windows / macOS / Linux)**        | Nécessite une VM Linux                | Nécessite une VM Linux    | Linux KVM uniquement              | Linux uniquement                       | **Natif sous Windows, macOS, Linux et Android**             |

---

## Lectures complémentaires dans cette série

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** : Présentation architecturale complète de `gvx` sur Windows (`whpx`, `systrap`), macOS (`hvf`) et Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** : Guide rapide d'initialisation en 3 étapes et de dépannage lorsque `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` et `/dev/fuse` sont bloqués.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** : Analyse approfondie des raisons pour lesquelles `docker.io` et `runsc` imbriqué échouent à l'intérieur de `gVisor` (`runsc`) et de la manière dont `gvx` bascule vers la boucle futex `_RUN_SYSCALL_LOOP` sur `EBUSY`.
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (cet article)
