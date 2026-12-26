---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Esecuzione di Docker, docker build e docker compose senza root né user namespaces
description: Come eseguire in modo sicuro un Docker Engine completo (dockerd, BuildKit, overlayfs e docker compose) all'interno di una sandbox isolata user-space gVisor come utente non privilegiato, quando root, sudo, unshare(CLONE_NEWUSER), mount(2) e /dev/fuse sono bloccati.
language: it
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Soluzione rapida: eseguire Docker senza privilegi in tre passaggi

Se si lavora all'interno di un container Linux con restrizioni, di un runner CI, di un Kubernetes Pod o di un ambiente sandbox per agenti di programmazione basati su AI (come un ambiente di calcolo cloud per agenti) in cui `root`, `sudo`, i user namespace (`unshare(CLONE_NEWUSER)`), `mount(2)` e `/dev/fuse` sono bloccati, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, rinominato da `rungv` nella `v0.23`) rappresenta la **soluzione sicura, a basso sforzo ed efficiente in termini di token** per eseguire un motore `docker:dind` completo nello spazio utente.

> **Soluzione a basso sforzo ed efficiente in termini di token per agenti di programmazione basati su AI**: quando un agente di programmazione autonomo incontra l'errore `Cannot connect to the Docker daemon`, tentare di installare e modificare `docker.io`, `podman` o `rootlesskit` all'interno di un container con restrizioni comporta tipicamente da **15 a 30 turni di chiamate a strumenti e decine di migliaia di token di contesto** impiegati a ciclare tra errori di `systemctl`, `ulimit`, `iptables`, `unshare` e `runc`, con il risultato di fallire oppure di ripiegare sulla riscrittura manuale dei `Dockerfile`. Con `gvx` (`rungvx`), l'agente esegue **un'unica procedura di bootstrap deterministica in tre passaggi in un solo turno** e può subito eseguire i comandi standard `docker build`, `docker run` e `docker compose` senza modifiche.
>
> **Perché `gvx` è sicuro per progettazione (e non è un aggiramento per l'escalation dei privilegi)**: a differenza del montaggio del socket dell'host `/var/run/docker.sock` o dell'esecuzione di `docker run --privileged` (che concedono un controllo equivalente a root sul kernel dell'host), `gvx` non aggira né indebolisce alcuna politica di sicurezza dell'host (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor o i limiti degli UID non root). Al contrario, `rungvx` applica restrizioni al proprio processo host (Landlock, `PR_SET_NO_NEW_PRIVS` e una allowlist BPF `seccomp` rigorosa) ed esegue `dockerd` all'interno del kernel nello spazio utente **gVisor (`Sentry`)** di Google, sviluppato con linguaggi memory-safe. Tutte le capability del guest con `UID 0`, i mount `overlayfs` (`ext4lite`) e le regole `iptables` restano rigorosamente isolate all'interno del processo sandbox.

```sh
# 1. Installa il binario statico precompilato rungvx nello spazio utente (rileva automaticamente OS/architettura; non è richiesto il toolchain Go)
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

# Facoltativo: verifica la provenienza SLSA se è installata la GitHub CLI (gh), oppure installa dal sorgente con Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Avvia docker:dind all'interno di gvx con stdio staccato (previene il blocco dello strumento bash dell'agente)
#    Inoltra ~/.gvx/docker.sock (modalità 0600) alla porta 2375 del guest e
#    pubblica dinamicamente le porte dei container su 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Indirizza la CLI standard di Docker e Docker Compose verso il socket nello spazio utente (attesa limitata)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Output: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Perché gli strumenti rootless standard falliscono in sandbox con restrizioni

Quando un ingegnere o un agente di programmazione autonomo deve eseguire `docker build`, `docker run` o `docker compose` all'interno di un container rafforzato o di un runner multi-tenant, le soluzioni alternative standard falliscono su cinque distinte barriere del kernel.

### 1. Assenza del socket del daemon Docker dell'host (anche `systemctl` e `service docker start` falliscono)

Eseguire `docker ps` o `docker build` fallisce immediatamente quando il socket `/var/run/docker.sock` dell'host non è montato nell'ambiente, e tentare di avviare `docker.io` tramite `systemctl` o `service docker start` fallisce perché il PID 1 non è `systemd` e `/etc/init.d/docker` raggiunge il limite rigido `ulimit -n` del container:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blocca `sudo` e gli helper setuid

I container rafforzati (`securityContext.allowPrivilegeEscalation: false` in Kubernetes, `--security-opt=no-new-privileges` in Docker, oppure sandbox `exebox` o `bwrap`) impostano il bit `PR_SET_NO_NEW_PRIVS` di Linux sull'albero dei processi. Tentare di ottenere privilegi tramite `sudo` o binari setuid (`newuidmap`, `newgidmap`, `fusermount3`) fallisce:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Le politiche seccomp e sysctl bloccano `unshare(CLONE_NEWUSER)`

Gli strumenti presentati come "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) continuano a dipendere dai **user namespace** di Linux (`CLONE_NEWUSER`). Falliscono ogni volta che:

- Il profilo seccomp predefinito del container esterno blocca `unshare(2)` o `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04 e versioni successive abilitano `kernel.apparmor_restrict_unprivileged_userns = 1`.
- I nodi Debian o RHEL impostano `kernel.unprivileged_userns_clone = 0` oppure `user.max_user_namespaces = 0`.
- `newuidmap` non riesce a scrivere in `/proc/self/uid_map` perché `PR_SET_NO_NEW_PRIVS` è attivo.

Gli errori risultanti hanno questo aspetto:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` e `pivot_root(2)` sono bloccati durante `docker build` senza `CAP_SYS_ADMIN` nell'host

Anche quando un ambiente consente `CLONE_NEWUSER` oppure `dockerd` viene forzato ad avviarsi con `--iptables=false --bridge=none --storage-driver=vfs`, eseguire `docker build` fallisce alla prima istruzione `RUN`, perché il montaggio di un nuovo `/proc` o la chiamata a `pivot_root(2)` all'interno di un mount namespace annidato è bloccata:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. L'assenza di `/dev/fuse` compromette `fuse-overlayfs`

I motori di container rootless che non riescono a montare l'`overlayfs` del kernel ripiegano su `fuse-overlayfs`. Nei container minimali o nei pod Kubernetes privi di passthrough del dispositivo `/dev/fuse`, `fuse-overlayfs` fallisce immediatamente:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Come `gvx` esegue `docker:dind` interamente nello spazio utente

`gvx` supera tutte e cinque le barriere del kernel perché non chiede al kernel Linux dell'host di creare namespace, montare filesystem o configurare interfacce di rete. Al contrario, `rungvx` esegue un kernel Linux interno nello spazio utente (il `Sentry` di gVisor) e uno stack di rete nello spazio utente (`netstack`) all'interno di un unico processo ordinario non privilegiato.

![Esecuzione di Docker-in-Docker non privilegiato con gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespace in memoria e tabella dei mount (`VFS2`)

Quando `dockerd`, `containerd` e `runc` vengono eseguiti all'interno di `rungvx`, `systrap` intercetta le loro system call e le instrada verso il kernel `Sentry` in-process anziché verso il kernel dell'host:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` e `mount(2)` operano sulla gerarchia dei task in memoria del Sentry e sulla tabella dei mount `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), mentre il processo host `rungvx` viene eseguito con il tuo UID host non privilegiato.

### 2. `overlayfs` nativo su volumi `ext4lite` a file singolo

Quando si passa `-v gvx-docker:/var/lib/docker` (oppure `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` monta il proprio filesystem integrato **`ext4lite`** in `/var/lib/docker`.

Poiché `ext4lite` implementa un filesystem `ext4` con journal JBD2 all'interno di un singolo file dell'host (`gvx-docker.ext4`), con supporto per gli attributi estesi `trusted.overlay.*`, per i device whiteout di tipo carattere (`0:0`), per `d_type`, per `RENAME_EXCHANGE` e per il punch dei buchi online (`FITRIM`), `dockerd` utilizza il proprio driver di storage nativo **`overlayfs`** all'interno del guest. Le operazioni `docker build` multi-stage condividono i layer Copy-on-Write senza `/dev/fuse` e senza l'esplosione dell'uso del disco tipica del driver di ripiego `vfs` di Docker. È possibile recuperare lo spazio inutilizzato o cancellare lo stato del motore in qualsiasi momento con `rungvx volume compact gvx-docker` oppure `rungvx volume rm gvx-docker`.

### 3. Bridge `docker0` nello spazio utente, `iptables-legacy` e `--auto-publish`

Quando `docker:dind` viene avviato all'interno di `gvx`:

- Il `dockerd` del guest crea il bridge `docker0` (`172.17.0.1/16`), collega coppie virtuali `veth` per i container annidati e configura le catene `NAT` (`DOCKER`, `POSTROUTING`) e `FILTER` con match `addrtype` e `conntrack` all'interno del `netstack` nello spazio utente di `gvx`.
- Passando `-p unix:~/.gvx/docker.sock:2375` si associa un socket Unix di dominio dell'host accessibile solo al proprietario (modalità `0600`) e si inoltrano le connessioni direttamente alla porta `2375` di `dockerd` all'interno della sandbox.
- Passando `--auto-publish` si associano dinamicamente su `127.0.0.1:<porta>` dell'host ogni porta indicata con `docker run -p` e `docker compose`, nel rispetto delle restrizioni dell'host (mantenendo privata la porta `2375`). Se si preferisce non effettuare alcun bind su loopback dopo l'avvio, omettere `--auto-publish` e dichiarare in anticipo intervalli di porte statici, come `-p 127.0.0.1:9000-9019:9000-9019`. Dietro un proxy aziendale che ispeziona il TLS, aggiungere `--host-ca-certs` affinché `dockerd` si fidi delle CA radice dell'host.

---

## Confronto con gli strumenti container esistenti

| Capacità / Vincolo                                           | Docker standard (`dockerd`)  | Docker Rootless / Podman  | Kaniko / Buildah (senza privilegi) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :--------------------------------- | :---------------------------------- |
| **Richiede `root` o `sudo` nell'host**                       | Sì                           | No                        | No                                 | **No**                              |
| **Funziona con `PR_SET_NO_NEW_PRIVS=1`**                     | No                           | No (`newuidmap` fallisce) | Parziale                           | **Sì**                              |
| **Funziona quando `unshare(CLONE_NEWUSER)` è bloccato (`EPERM`)** | N/D                     | No                        | Buildah: No / Kaniko: Sì           | **Sì**                              |
| **Funziona senza `/dev/fuse`**                               | Sì (usa `overlay2` del kernel) | Solo tramite copia `vfs` lenta | Sì                           | **Sì (`overlayfs` su `ext4lite`)**  |
| **Supporta `docker build` (BuildKit)**                       | Sì                           | Sì (se `userns` è consentito) | Solo build delle immagini (senza runtime) | **Sì**                      |
| **Supporta `docker run` e `docker compose up`**              | Sì                           | Sì (se `userns` è consentito) | **No**                         | **Sì**                              |
| **Funziona su Windows e macOS senza una VM Linux**           | No (richiede WSL2 / VM)      | No (richiede una VM Linux) | No                                | **Sì (`whpx`, `hvf`, `systrap`)**   |

---

## Requisiti esatti del kernel host su Linux

`gvx` non richiede alcuna capability elevata (`CapEff: 0000000000000000`) né user namespace, e supporta sia pagine host da 4 KiB sia pagine da 16 KiB su `linux/amd64` e `linux/arm64`. Su un host Linux, `rungvx` si basa su sole tre primitive standard del kernel non privilegiate:

1. **`ptrace(PTRACE_ATTACH)` sul proprio thread figlio, una sola volta durante l'inizializzazione**: `systrap` avvia un thread helper stub locale all'avvio, vi si collega per inizializzare il contesto di memoria condivisa e poi si sgancia. Se l'host imposta `kernel.yama.ptrace_scope = 3` (che disabilita `ptrace` a livello di sistema) oppure blocca `ptrace` in un filtro seccomp esterno, l'inizializzazione di `systrap` non può completarsi. (Con `yama.ptrace_scope = 1`, il valore predefinito su Ubuntu e Debian, `gvx` funziona perché è consentito il tracciamento da processo padre a figlio.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: utilizzato per intercettare le system call del guest provenienti dai thread stub del container. Come illustrato nella [Parte 3 di questa serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` funziona sia quando `SECCOMP_FILTER_FLAG_NEW_LISTENER` è disponibile, sia quando restituisce `EBUSY` all'interno di una sandbox annidata.
3. **`mmap(..., PROT_EXEC, ...)`**: utilizzato per mappare i segmenti ELF del guest e il trampolino di memoria condivisa di `systrap`.

---

## Esempio completo: costruzione e test di un'applicazione multi-container senza root

Lo script seguente esegue un `docker build` completo e un test di integrazione con due container (`redis` + container applicativo) all'interno di una sessione utente non privilegiata:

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

# Costruisce l'immagine usando overlayfs su ext4lite
docker build -t demo-ping:latest .

# Crea una rete bridge, avvia Redis e verifica la connettività tra i container
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Output: PONG

# Rimuove i container del carico di lavoro e arresta la sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Ulteriori letture in questa serie

1. **[gvx: eseguire container Linux, Docker e Kubernetes in un unico processo non privilegiato](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: panoramica architetturale di `gvx`, dei suoi motori di esecuzione multipiattaforma (`whpx`, `hvf`, `systrap`), di `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) e di `netstack`.
2. **[Eseguire Docker, docker build e docker compose senza root né user namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (questo articolo)
3. **[Eseguire Docker-in-Docker all'interno di gVisor e di sandbox annidate con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: come `gvx` risolve `modprobe`, `iptables-nft`, `overlay2` su `gofer` e `SECCOMP_FILTER_FLAG_NEW_LISTENER` annidato (`EBUSY`) all'interno di `gVisor` (`runsc`).
4. **[Ambienti Docker isolati e rapidi per i rollout RL di agenti AI con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: scalabilità di ambienti paralleli per `SWE-bench` e rollout RL con reset dei volumi `.ext4` Copy-on-Write in 100 millisecondi.
