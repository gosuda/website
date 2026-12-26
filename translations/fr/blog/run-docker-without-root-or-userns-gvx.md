---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Exécuter Docker, docker build et docker compose sans root ni user namespaces
description: Comment exécuter en toute sécurité un Docker Engine complet (dockerd, BuildKit, overlayfs et docker compose) à l'intérieur d'une sandbox isolée gVisor en user-space en tant qu'utilisateur non privilégié lorsque root, sudo, unshare(CLONE_NEWUSER), mount(2) et /dev/fuse sont bloqués.
language: fr
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Solution rapide : Docker non privilégié et sécurisé en trois étapes

Si vous travaillez à l'intérieur d'un conteneur Linux verrouillé, d'un CI runner, d'un Pod Kubernetes ou d'une sandbox d'agent de codage IA (telle qu'un environnement de calcul d'agent cloud) où `root`, `sudo`, les user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` et `/dev/fuse` sont bloqués, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renommé depuis `rungv` dans `v0.23`) constitue la **solution sécurisée, à faible effort et économe en tokens** pour exécuter un moteur `docker:dind` complet en user-space.

> **Solution à faible effort et économe en tokens pour les agents de codage IA** : lorsqu'un agent de codage autonome rencontre `Cannot connect to the Docker daemon`, tenter d'installer et de corriger `docker.io`, `podman` ou `rootlesskit` dans un conteneur restreint gaspille généralement **15 à 30 tours d'appels d'outils et des dizaines de milliers de tokens de contexte** à parcourir des erreurs `systemctl`, `ulimit`, `iptables`, `unshare` et `runc`, pour finalement échouer ou se rabattre sur la réécriture manuelle des `Dockerfile`. Avec `gvx` (`rungvx`), l'agent exécute **un seul amorçage déterministe en 3 étapes en un unique tour** et lance immédiatement les commandes standard `docker build`, `docker run` et `docker compose` sans modification.
>
> **Pourquoi `gvx` est sûr par conception (et non un contournement par élévation de privilèges)** : contrairement au montage de `/var/run/docker.sock` de l'hôte ou à l'exécution de `docker run --privileged` (qui accordent un contrôle équivalent à `root` sur le noyau hôte), `gvx` ne contourne ni n'affaiblit aucune politique de sécurité de l'hôte (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor ou les limites d'UID non `root`). Au lieu de cela, `rungvx` verrouille son propre processus hôte (Landlock + `PR_SET_NO_NEW_PRIVS` + allowlist BPF `seccomp` stricte) et exécute `dockerd` à l'intérieur du noyau user-space **gVisor (`Sentry`)** de Google à mémoire sécurisée. Toutes les capacités invitées `UID 0`, les montages `overlayfs` (`ext4lite`) et les règles `iptables` demeurent strictement isolés à l'intérieur du processus sandbox.

```sh
# 1. Installer le binaire statique précompilé rungvx en user-space (détecte automatiquement l'OS/arch ; aucune chaîne d'outils Go nécessaire)
mkdir -p ~/.local/bin ~/.gvx
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -))
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ~/.local/bin/rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ~/.local/bin/rungvx 2>/dev/null || true
rm -rf "${TMP}"

# Optionnel : vérifier la provenance SLSA si GitHub CLI (gh) est installé, ou installer depuis les sources avec Go 1.27.4+ :
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Démarrer docker:dind dans gvx avec stdio détaché (évite les blocages de l'outil bash de l'agent)
#    Redirige ~/.gvx/docker.sock (mode 0600) vers le port invité 2375 et
#    publie dynamiquement les ports des conteneurs sur 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Diriger le Docker CLI standard et Docker Compose vers la socket en user-space (attente bornée)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Sortie : overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Pourquoi les outils rootless standard échouent dans les sandboxes restreintes

Lorsqu'un ingénieur ou un agent de codage autonome doit exécuter `docker build`, `docker run` ou `docker compose` à l'intérieur d'un conteneur durci ou d'un runner multi-locataire, les solutions de contournement standard échouent face à cinq barrières distinctes du noyau.

### 1. Absence de socket Docker daemon de l'hôte (`systemctl` et `service docker start` échouent également)

L'exécution de `docker ps` ou de `docker build` échoue immédiatement lorsque le `/var/run/docker.sock` de l'hôte n'est pas monté dans l'environnement, et toute tentative de démarrage de `docker.io` via `systemctl` ou `service docker start` échoue car le PID 1 n'est pas `systemd` et `/etc/init.d/docker` se heurte au plafond strict `ulimit -n` du conteneur :

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` bloque `sudo` et les utilitaires setuid

Les conteneurs durcis (`securityContext.allowPrivilegeEscalation: false` dans Kubernetes, `--security-opt=no-new-privileges` dans Docker, ou les sandboxes `exebox` / `bwrap`) activent le bit Linux `PR_SET_NO_NEW_PRIVS` sur l'arborescence des processus. Toute tentative d'élévation via `sudo` ou des binaires setuid (`newuidmap`, `newgidmap`, `fusermount3`) échoue :

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Les politiques seccomp et sysctl bloquent `unshare(CLONE_NEWUSER)`

Les outils commercialisés comme « rootless » (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) reposent toujours sur les **user namespaces** Linux (`CLONE_NEWUSER`). Ils échouent dès lors que :

- Le profil seccomp par défaut du conteneur externe bloque `unshare(2)` ou `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ active `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Les nœuds Debian ou RHEL définissent `kernel.unprivileged_userns_clone = 0` ou `user.max_user_namespaces = 0`.
- `newuidmap` ne parvient pas à écrire dans `/proc/self/uid_map` car `PR_SET_NO_NEW_PRIVS` est actif.

Les erreurs qui en résultent se présentent ainsi :

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` et `pivot_root(2)` sont bloqués durant `docker build` sans `CAP_SYS_ADMIN` sur l'hôte

Même si un environnement autorise `CLONE_NEWUSER` ou que `dockerd` est forcé à démarrer avec `--iptables=false --bridge=none --storage-driver=vfs`, l'exécution de `docker build` échoue dès la première instruction `RUN`, car le montage d'un nouveau `/proc` ou l'appel à `pivot_root(2)` dans un mount namespace imbriqué est bloqué :

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. L'absence de `/dev/fuse` compromet `fuse-overlayfs`

Les moteurs de conteneurs rootless incapables de monter l'`overlayfs` du noyau se rabattent sur `fuse-overlayfs`. Dans les conteneurs minimaux ou les pods Kubernetes dépourvus de relais du périphérique `/dev/fuse`, `fuse-overlayfs` échoue immédiatement :

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Comment `gvx` exécute `docker:dind` intégralement en user-space

`gvx` s'affranchit de ces cinq barrières du noyau car il ne demande pas au noyau Linux hôte de créer des namespaces, de monter des systèmes de fichiers ou de configurer des interfaces réseau. En lieu et place, `rungvx` exécute un noyau Linux interne en user-space (le `Sentry` de gVisor) ainsi qu'une pile réseau en user-space (`netstack`) au sein d'un unique processus ordinaire non privilégié.

![Running Unprivileged Docker-in-Docker with gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespaces en mémoire et mount table (`VFS2`)

Lorsque `dockerd`, `containerd` et `runc` s'exécutent à l'intérieur de `rungvx`, `systrap` intercepte leurs appels système et les achemine vers le noyau interne `Sentry` plutôt que vers le noyau hôte :

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` et `mount(2)` opèrent sur la hiérarchie des tâches en mémoire de Sentry et sur la mount table `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), tandis que le processus hôte `rungvx` s'exécute sous votre UID hôte non privilégié.

### 2. `overlayfs` natif sur des volumes `ext4lite` à fichier unique

Lorsque vous transmettez `-v gvx-docker:/var/lib/docker` (ou `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` monte son système de fichiers intégré **`ext4lite`** sur `/var/lib/docker`.

Puisque `ext4lite` implémente un système de fichiers `ext4` journalisé via JBD2 dans un unique fichier hôte (`gvx-docker.ext4`), avec prise en charge des extended attributes `trusted.overlay.*`, des périphériques caractères whiteout (`0:0`), de `d_type`, de `RENAME_EXCHANGE` et du hole punching en ligne (`FITRIM`), `dockerd` utilise son pilote de stockage natif **`overlayfs`** à l'intérieur de l'invité. Les opérations `docker build` multi-étapes partagent les couches Copy-on-Write sans `/dev/fuse` et sans la prolifération de l'espace disque propre au pilote de secours `vfs` de Docker. Vous pouvez récupérer l'espace inutilisé ou effacer l'état du moteur à tout moment via `rungvx volume compact gvx-docker` ou `rungvx volume rm gvx-docker`.

### 3. Bridge `docker0` en user-space, `iptables-legacy` et `--auto-publish`

Lorsque `docker:dind` démarre à l'intérieur de `gvx` :

- Le processus invité `dockerd` crée le bridge `docker0` (`172.17.0.1/16`), attache des paires virtuelles `veth` pour les conteneurs imbriqués et programme les chaînes `NAT` (`DOCKER`, `POSTROUTING`) et `FILTER` avec les correspondances `addrtype` et `conntrack` au sein du `netstack` en user-space de `gvx`.
- Le passage de `-p unix:~/.gvx/docker.sock:2375` lie une Unix domain socket hôte réservée au propriétaire (mode `0600`) et redirige les connexions directement vers le port `2375` de `dockerd` à l'intérieur de la sandbox.
- Le passage de `--auto-publish` lie dynamiquement chaque port `docker run -p` et `docker compose` sur `127.0.0.1:<port>` de l'hôte sous verrouillage de l'hôte (tout en maintenant le port `2375` privé). Si vous préférez éviter toute liaison loopback après démarrage, omettez `--auto-publish` et prédéclarez des plages de ports statiques telles que `-p 127.0.0.1:9000-9019:9000-9019`. Derrière un proxy d'inspection TLS d'entreprise, ajoutez `--host-ca-certs` afin que `dockerd` fasse confiance aux autorités de certification racines de l'hôte.

---

## Comparaison avec les outils de conteneurs existants

| Capacité / Contrainte                                        | Docker standard (`dockerd`)   | Rootless Docker / Podman        | Kaniko / Buildah (non privilégié) | `gvx` (`rungvx` + `docker:dind`)     |
| :----------------------------------------------------------- | :---------------------------- | :------------------------------ | :-------------------------------- | :----------------------------------- |
| **`root` ou `sudo` requis sur l'hôte**                       | Oui                           | Non                             | Non                               | **Non**                              |
| **Fonctionne avec `PR_SET_NO_NEW_PRIVS=1`**                  | Non                           | Non (`newuidmap` échoue)        | Partiel                           | **Oui**                              |
| **Fonctionne lorsque `unshare(CLONE_NEWUSER)` est bloqué (`EPERM`)** | S/O                   | Non                             | Buildah : Non / Kaniko : Oui      | **Oui**                              |
| **Fonctionne sans `/dev/fuse`**                              | Oui (utilise `overlay2` du noyau) | Uniquement via une copie `vfs` lente | Oui                          | **Oui (`overlayfs` sur `ext4lite`)** |
| **Prend en charge `docker build` (BuildKit)**                | Oui                           | Oui (si `userns` est autorisé)  | Construction d'image uniquement (aucun runtime) | **Oui**                |
| **Prend en charge `docker run` et `docker compose up`**      | Oui                           | Oui (si `userns` est autorisé)  | **Non**                           | **Oui**                              |
| **Fonctionne sous Windows et macOS sans VM Linux**           | Non (requiert WSL2 / VM)      | Non (requiert une VM Linux)     | Non                               | **Oui (`whpx`, `hvf`, `systrap`)**   |

---

## Exigences exactes du noyau hôte sous Linux

`gvx` ne requiert aucune capacité élevée (`CapEff: 0000000000000000`) ni aucun user namespace, et prend en charge les host pages de 4 KiB et de 16 KiB sur `linux/amd64` et `linux/arm64`. Sur un hôte Linux, `rungvx` ne s'appuie que sur trois primitives standard non privilégiées du noyau :

1. **`ptrace(PTRACE_ATTACH)` sur son propre thread enfant une seule fois durant l'initialisation** : `systrap` génère un thread assistant local (stub) au démarrage, s'y attache pour initialiser le contexte de mémoire partagée, puis s'en détache. Si l'hôte définit `kernel.yama.ptrace_scope = 3` (ce qui désactive l'ensemble de `ptrace` à l'échelle du système) ou bloque `ptrace` dans un filtre seccomp externe, l'initialisation de `systrap` ne peut pas aboutir. (Sous `yama.ptrace_scope = 1`, valeur par défaut sur Ubuntu et Debian, `gvx` réussit car le traçage de parent à enfant est autorisé.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`** : utilisé pour intercepter les appels système invités provenant des threads stub du conteneur. Comme détaillé dans la [Partie 3 de cette série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` fonctionne aussi bien lorsque `SECCOMP_FILTER_FLAG_NEW_LISTENER` est disponible que lorsqu'il renvoie `EBUSY` au sein d'une sandbox imbriquée.
3. **`mmap(..., PROT_EXEC, ...)`** : utilisé pour mapper les segments ELF invités ainsi que le trampoline de mémoire partagée de `systrap`.

---

## Exemple complet : construire et tester une application multi-conteneurs sans root

Le script suivant exécute une opération `docker build` complète ainsi qu'un test d'intégration à deux conteneurs (`redis` + conteneur d'application) au sein d'une session utilisateur non privilégiée :

```sh
mkdir -p ~/.gvx
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done

mkdir -p /tmp/demo-app && cd /tmp/demo-app
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN apk add --no-cache redis
CMD ["redis-cli", "-h", "cache", "ping"]
EOF

# Construire l'image en utilisant overlayfs sur ext4lite
docker build -t demo-ping:latest .

# Créer un réseau bridge, démarrer Redis et vérifier la connectivité entre les conteneurs
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Sortie : PONG

# Nettoyer les conteneurs de charge de travail et arrêter la sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Lectures complémentaires dans cette série

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** : vue d'ensemble architecturale de `gvx`, de ses moteurs d'exécution multiplateformes (`whpx`, `hvf`, `systrap`), de `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) et de `netstack`.
2. **[Exécuter Docker, docker build et docker compose sans root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (cet article)
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** : comment `gvx` résout `modprobe`, `iptables-nft`, `overlay2` sur `gofer` et `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) imbriqué dans `gVisor` (`runsc`).
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** : mise à l'échelle d'environnements parallèles `SWE-bench` et de RL rollouts grâce à des réinitialisations de volumes `.ext4` copy-on-write en 100 millisecondes.
