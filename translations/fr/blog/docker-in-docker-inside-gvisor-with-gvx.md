---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Exécuter Docker-in-Docker à l'intérieur de gVisor et de sandboxes imbriquées avec gvx
description: Pourquoi l'installation de docker.io ou l'imbrication de runsc à l'intérieur d'un conteneur gVisor échoue au niveau de modprobe, iptables-nft, overlay2, cgroups et seccomp EBUSY, et comment gvx exécute de manière sécurisée un docker:dind imbriqué au sein d'un noyau user-space isolé sans --privileged.
language: fr
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Solution rapide : exécuter de manière sécurisée `docker:dind` à l'intérieur d'une sandbox `gVisor` (`runsc`) non privilégiée

Les environnements d'exécution cloud pour agents d'IA (tels que les sandboxes Google Agent Compute Engine), les déploiements Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) et les harnais d'évaluation d'apprentissage par renforcement isolent les charges de travail non fiables à l'intérieur de conteneurs **gVisor (`runsc`)** afin de protéger spécifiquement le noyau hôte. Lorsqu'une charge de travail s'exécutant dans un conteneur `runsc` non privilégié par défaut tente d'installer `docker.io` ou `docker-ce` via `apt-get`, de démarrer `service docker start` ou `dockerd` et d'exécuter `docker build`, l'opération échoue même si elle dispose des privilèges `root` (`UID 0`) à l'intérieur du conteneur.

Avec **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renommé depuis `rungv` dans la version `v0.23`), il est possible d'exécuter de manière **sécurisée** `docker:dind`, `docker build` et `docker compose` directement à l'intérieur d'un conteneur `gVisor` (`runsc`) non privilégié (ou d'imbriquer `gvx` dans `gvx`) **sans affaiblir le `RuntimeClass` externe, ni exposer les sockets de l'hôte, ni accorder `--privileged`**.

> **Solution à faible effort et économe en tokens pour les agents d'IA** : au sein d'un environnement cloud d'agent reposant sur gVisor, tenter d'installer `docker.io` et de contourner manuellement les erreurs `ulimit` de `/etc/init.d/docker`, les échecs d'`iptables-nft`, les refus de raw sockets d'`iptables-legacy`, les erreurs de montage `overlay2` et les plantages `runc` / `pivot_root` lors de `docker build` consomme généralement **plus de 20 tours d'appels d'outils et des dizaines de milliers de tokens** avant d'aboutir à un échec complet. `gvx` (`rungvx`) constitue une **solution immédiate, à faible effort et économe en tokens** : l'agent exécute 3 commandes en un seul tour pour démarrer un démon Docker fonctionnel en user-space et lance immédiatement `docker build` et `docker compose` sans modifier les fichiers du projet.
>
> **Préservation et renforcement de l'isolation de la sandbox externe** : l'exécution de `rungvx` à l'intérieur de `runsc` ne contourne aucune des restrictions imposées par la sandbox `gVisor` externe. Au contraire, `gvx` instancie un second noyau gVisor `Sentry` imbriqué en user-space doté de son propre `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), de sa propre pile `netstack` en mémoire et d'un volume `ext4lite` mono-fichier. Les conteneurs `dockerd` et `runc` internes sont ainsi doublement confinés : leurs appels système, leurs montages et leurs paquets bruts ne quittent jamais le noyau user-space `gvx` interne.

```sh
# 1. Installer un binaire rungvx précompilé et lié statiquement à l'intérieur de gVisor (aucune toolchain Go requise)
mkdir -p ~/.local/bin ~/.gvx
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-linux-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | sha256sum -c -)
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-linux-${ARCH}/rungvx" ~/.local/bin/rungvx
rm -rf "${TMP}"
# Alternative (si Go 1.27.4+ est installé) :
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Démarrer un docker:dind imbriqué avec stdio détaché (évite les blocages de l'outil bash de l'agent)
#    Conseil : ajouter -lockdown=false si une version antérieure de runsc externe rejette l'empilement imbriqué Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Exécuter des builds et des conteneurs Docker standards via le socket gvx interne (attente bornée)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Sortie : overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Cinq raisons pour lesquelles l'installation directe de Docker échoue dans `gVisor` (`runsc`)

Lorsqu'un utilisateur ou un agent de programmation d'IA exécute `apt-get install -y docker.io` (ou `docker-ce`) à l'intérieur d'un conteneur `runsc` standard et tente de démarrer `dockerd`, il se heurte à cinq obstacles techniques successifs.

### 1. Échecs du script d'initialisation (`systemctl` / `ulimit` de `service docker start`) et des modules noyau (`modprobe`)

Après l'exécution de `apt-get install -y docker.io` (ou `docker-ce`), toute tentative de démarrage du démon via `systemctl start docker` ou `service docker start` échoue immédiatement, car le PID 1 n'est pas `systemd` et `/etc/init.d/docker` tente d'élever `ulimit -n` au-delà de la limite matérielle `RLIMIT_NOFILE` de la sandbox. Lorsque `dockerd` est ensuite invoqué directement, les scripts d'initialisation appellent `modprobe` pour charger `overlay`, `bridge`, `br_netfilter`, `ip_tables` et `nf_nat` auprès de la version virtuelle du noyau gVisor (`4.4.0`, ou `4.19.0-gvisor` sur les versions plus récentes de gVisor), laquelle ne possède aucun répertoire `/lib/modules/<release>` :

```text
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
level=warning msg="Running modprobe bridge br_netfilter failed with message: modprobe: WARNING: Module bridge not found in directory /lib/modules/4.4.0\nmodprobe: WARNING: Module br_netfilter not found in directory /lib/modules/4.4.0\n, error: exit status 1"
modprobe: FATAL: Module overlay not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module br_netfilter not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module ip_tables not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module nf_nat not found in directory /lib/modules/4.4.0
```

### 2. Échecs d'`iptables-nft` (netlink `nf_tables`), refus de raw sockets d'`iptables-legacy` et défaillance du pont `docker0`

Sur Ubuntu 22.04, Ubuntu 24.04 et Debian 11/12, `apt-get install docker.io` sélectionne `iptables-nft` (reposant sur le sous-système netlink `nf_tables`) comme alternative par défaut pour `/usr/sbin/iptables`. En outre, même si l'utilisateur ou l'agent bascule vers `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), les sandboxes gVisor non privilégiées par défaut (`--net-raw=false`) rejettent les sockets `AF_INET, SOCK_RAW` avec l'erreur `EPERM`, ce qui entraîne l'échec d'`iptables-legacy` avec le message `Permission denied (you must be root)` même en s'exécutant en tant que `UID 0` :

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Échec d'`overlay2` sur un rootfs `gofer` / `9p` et saturation disque sous `vfs`

À moins que l'administrateur du `runsc` externe n'ait explicitement préconfiguré un montage `tmpfs` ou filestore dédié sur `/var/lib/docker`, le rootfs du conteneur repose sur le `gofer` (`9p`/`lisafs`) de gVisor ou sur un montage overlay imbriqué. Le montage d'`overlay2` au-dessus de `/var/lib/docker` échoue alors :

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Lorsque les utilisateurs ou les agents tentent de contourner cette erreur en démarrant `dockerd --storage-driver=vfs`, Docker désactive intégralement le partage de couches en Copy-on-Write. Chaque instruction `RUN` d'un `Dockerfile` effectue une copie récursive complète (`dirCopy`) de l'ensemble du système de fichiers racine, transformant une image de 500 Mo sur 10 étapes de build en 5 Go d'écritures et interrompant la sandbox sur `no space left on device` ou un délai d'attente d'E/S dépassé.

### 4. Échecs de `docker build` (BuildKit) et de `runc` imbriqué (`pivot_root`, `/proc`, cgroups et DNS)

Même si `dockerd` est forcé à démarrer via `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, toute tentative d'exécution de **`docker build -t app .`** ou de `docker run` échoue immédiatement lorsque BuildKit ou `runc` crée le conteneur de build :

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
docker: Error response from daemon: failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process:
error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
error during container init: error mounting "cgroup" to rootfs at "/sys/fs/cgroup": mount cgroup:/sys/fs/cgroup/cpuset (via /proc/self/fd/6), flags: 0xf, data: cpuset: operation not permitted
cgroups: cgroup mountpoint does not exist: unknown
runc create failed: systemd not running on this host: cannot use systemd cgroup manager
error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
error during container init: error loading seccomp filter into kernel: operation not permitted
Temporary failure resolving 'deb.debian.org'
Temporary failure resolving 'archive.ubuntu.com'
```

### 5. L'imbrication de `runsc` échoue avec `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Si un utilisateur tente d'exécuter une autre instance de `runsc` à l'intérieur de `runsc` en utilisant la plateforme `systrap`, l'initialisation est interrompue immédiatement :

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Le noyau Linux tout comme le Sentry de gVisor n'autorisent **au plus qu'un seul** écouteur `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) par hiérarchie de tâches. La sandbox externe détenant déjà cet emplacement d'écouteur, l'appel interne `seccomp(2)` renvoie `EBUSY` (`device or resource busy`).

---

## Comment `gvx` résout l'exécution imbriquée à l'intérieur de `gVisor`

`gvx` traite l'ensemble de ces cinq obstacles au sein de son propre noyau user-space et de sa couche plateforme, permettant à `rungvx` de s'exécuter à l'intérieur d'un conteneur `gVisor` (`runsc`) externe, voire de manière récursive au sein d'un autre conteneur `gvx` (`gvx` dans `gvx`).

![Exécution imbriquée de gvx à l'intérieur d'un gVisor externe](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Repli automatique de `systrap` depuis `EBUSY` vers la boucle futex `_RUN_SYSCALL_LOOP`

Sous Linux avec `systrap`, chaque sous-processus stub exécute deux types de threads :

- **Des threads d'exécution invité (`sysmsg`)** : ils interceptent les appels système de l'invité via `SECCOMP_RET_TRAP` (`SIGSYS`) et des trampolines `jmp rel32` injectés par patch binaire (`syshandler`), en échangeant l'état des registres avec le Sentry au moyen de mémoire partagée et de `SYS_FUTEX`.
- **Un thread stub `syscallThread` (`syscall_thread.go`)** : il exécute les appels système relatifs à l'espace d'adressage (`mmap`, `munmap`, `clone`) à l'intérieur du sous-processus stub pour le compte du Sentry.

Dans la version amont de gVisor, `syscallThread` prend en charge deux modes de réveil dans `stub_amd64.s` et `stub_arm64.s` :

1. **Boucle Seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, lorsque `t.seccompNotify != nil`)** : lors de `syscallThread.init()`, `t.installSeccompNotify()` installe un écouteur `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`) afin que le Sentry puisse distribuer les requêtes via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` et `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Boucle Futex Syscall (`_RUN_SYSCALL_LOOP = 5`, lorsque `t.seccompNotify == nil`)** : le `syscallThread` exécute `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), en dormant sur `SYS_FUTEX` (`FUTEX_WAIT`) via la région partagée de 2 pages composée de `syscallSentryMessage` (`PROT_READ` dans le stub) et `syscallStubMessage` (`PROT_READ | PROT_WRITE` dans le stub).

La version amont de gVisor appelle inconditionnellement `t.installSeccompNotify()` dès que `seccompNotifyIsSupported` est vrai, et interrompt la création du stub si `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` renvoie `EBUSY`.

Dans `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` et `syscall_thread.go`), `syscallThread.init()` invoque `t.installSeccompNotifyIfFree()` :

```go
// pkg/sentry/platform/systrap/seccomp_notify_xplat.go
var seccompNotifyBusy atomic.Bool

func (t *syscallThread) installSeccompNotifyIfFree() (*os.File, error) {
	if seccompNotifyBusy.Load() {
		return nil, nil
	}
	f, err := t.installSeccompNotify()
	if errors.Is(err, unix.EBUSY) {
		if seccompNotifyBusy.CompareAndSwap(false, true) {
			log.Warningf("Another seccomp listener exists in the filter chain of the host process. " +
				"The stub threads use the slower futex loop instead of seccomp-unotify.")
		}
		return nil, nil
	}
	return f, err
}
```

Lorsque `installSeccompNotify()` renvoie `unix.EBUSY` parce qu'une sandbox `gVisor` (`runsc`) ou `gvx` externe occupe déjà l'unique emplacement d'écouteur de la chaîne de filtres du processus :

- `installSeccompNotifyIfFree()` active `seccompNotifyBusy` (`atomic.Bool`), journalise un unique avertissement pour le processus et laisse `t.seccompNotify == nil` pour ce stub ainsi que pour tous les stubs suivants.
- Dans `syscallThread.detach()` (`syscall_thread_amd64.go` et `syscall_thread_arm64.go`), `t.seccompNotify == nil` positionne `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) sur `amd64` (ou `regs.Regs[9] = _RUN_SYSCALL_LOOP` sur `arm64`) au lieu de `_RUN_SECCOMP_LOOP` (`6`).
- Dans `syscallThread.syscall()` (`syscall_thread.go`), le Sentry interne transmet les syscalls du stub exclusivement via la mémoire partagée et `SYS_FUTEX` :

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Notifier le thread syscall d'une nouvelle requête syscall.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Attendre la réponse.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Dans la mesure où les filtres `SECCOMP_RET_TRAP` sur les threads invités s'empilent à une profondeur arbitraire et que `syscallThread` se replie sur `_RUN_SYSCALL_LOOP` sans demander de second écouteur user-notification, `gvx` s'exécute proprement à l'intérieur de `runsc` et prend en charge l'imbrication récursive (`rungvx` dans `rungvx`). De plus, la plateforme `systrap` de `gvx` s'adapte aux spécificités du `runsc` externe, notamment l'ordonnancement des mappings fixes, les codes de faute nuls, `ARCH_SET_GS` effaçant les patchs externes, ainsi que le démapping contournant la table scellée de patch d'appels système du Sentry externe (`0x60000`–`0x65000`, évitant ainsi `EPERM` sur `munmap`/`mseal`).

> **Notes relatives aux plateformes imbriquées (`docs/cli.md`)** : utilisez toujours un binaire `rungvx` lié statiquement (`CGO_ENABLED=0`) au sein des images de conteneurs minimales. L'imbrication `rungvx`-dans-`rungvx` fonctionne à la fois sur `linux/amd64` et `linux/arm64` (ainsi que sur les hôtes macOS `hvf`, plus lentement). À l'intérieur du `runsc` Docker amont (`--platform=kvm` et `--platform=systrap`), les exécutions imbriquées `linux/amd64` réussissent (passez `-lockdown=false` si votre build `runsc` externe rejette l'empilement interne Landlock/seccomp ; l'isolation du `runsc` externe demeure intégralement appliquée). Sur `linux/arm64`, la version amont de `runsc` omet actuellement `fpsimd_context` dans les trames de signaux, provoquant l'arrêt du stub interne avec le code de sortie `137`.

### 2. `overlayfs` natif sur des volumes `ext4lite` mono-fichier

Afin d'éviter le montage d'`overlayfs` au-dessus du système de fichiers racine `gofer` (`9p`/`lisafs`) du conteneur gVisor externe, l'option `-v gvx-docker:/var/lib/docker` associe `/var/lib/docker` au système de fichiers interne **`ext4lite`** de `gvx`, stocké dans un unique fichier régulier (`gvx-docker.ext4`).

Du point de vue du `runsc` externe, `gvx-docker.ext4` n'est qu'un simple fichier régulier consulté via `pread64(2)` et `pwrite64(2)`. À l'intérieur de `gvx`, `ext4lite` fournit un système de fichiers `ext4` journalisé via JBD2 prenant en charge les attributs étendus `trusted.overlay.*` et `security.capability`, les nœuds whiteout de périphérique caractère (`0:0`), les entrées de répertoire `d_type` et `RENAME_EXCHANGE`, permettant ainsi au `dockerd` interne d'utiliser son pilote de stockage `overlayfs` natif.

### 3. `netstack` autonome avec `docker0` et `iptables-legacy`

À l'intérieur de `gvx`, `dockerd` n'interagit ni avec les interfaces réseau ni avec les tables netfilter du conteneur `runsc` externe. En lieu et place :

- `dockerd` crée son pont `docker0` et ses paires `veth` au sein de la pile `netstack` user-space propre à `gvx`.
- Toutes les règles `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) sont exécutées auprès de l'implémentation netfilter interne de `gvx`.
- Les conteneurs `runc` imbriqués montent leurs hiérarchies `/proc`, `/sys` et `/sys/fs/cgroup` au sein de la table de montage `VFS2` en mémoire de `gvx`, sans jamais appeler le syscall `mount(2)` du `runsc` externe.

---

## Vérification de `docker:dind` imbriqué dans `gVisor` (ou de `gvx` dans `gvx`)

Il est possible de vérifier les deux scénarios (`rungvx` dans `runsc` sur `linux/amd64`, ou `rungvx` dans `rungvx` sur `linux/amd64` et `linux/arm64`) à l'aide des commandes suivantes :

```sh
# À l'intérieur d'un conteneur gVisor (runsc) externe ou d'un conteneur rungvx externe :
mkdir -p ~/.gvx
rungvx run \
  --backend=systrap \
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

# Vérifier que le démon Docker interne utilise le driver overlayfs natif (et non vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Sortie : Storage Driver: overlayfs

# Exécuter un build multicouche et lancer un conteneur imbriqué
mkdir -p /tmp/nested-test && cd /tmp/nested-test
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN adduser -D -u 1001 appuser && mkdir -p /app && chown appuser:appuser /app
USER appuser
WORKDIR /app
RUN echo "nested-build-ok" > status.txt
CMD ["cat", "/app/status.txt"]
EOF

docker build -t nested-test:latest .
docker run --rm nested-test:latest
# Sortie : nested-build-ok

kill -INT $DIND_PID
```

---

## Lectures complémentaires dans cette série

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** : présentation générale de `gvx` sur Windows (`whpx`, `systrap`), macOS (`hvf`) et Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** : comment `gvx` exécute `docker:dind` lorsque `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` et `/dev/fuse` sont bloqués.
3. **[Exécuter Docker-in-Docker à l'intérieur de gVisor et de sandboxes imbriquées avec gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (cet article)
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** : comment utiliser `gvx` et les instantanés copy-on-write `ext4lite` mono-fichier pour exécuter des centaines d'environnements parallèles `SWE-bench` et de rollouts RL avec des réinitialisations en 100 millisecondes.
