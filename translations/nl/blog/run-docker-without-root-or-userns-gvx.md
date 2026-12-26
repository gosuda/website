---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Docker, docker build en docker compose uitvoeren zonder root of user namespaces
description: Hoe Docker Engine volledig (dockerd, BuildKit, overlayfs en docker compose) veilig uit te voeren binnen een geïsoleerde gVisor-sandbox in de gebruikersruimte, als onbevoegde gebruiker, wanneer root, sudo, unshare(CLONE_NEWUSER), mount(2) en /dev/fuse zijn geblokkeerd.
language: nl
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Snelle oplossing: Docker veilig en zonder privileges draaien in drie stappen

Als u werkt binnen een vergrendelde Linux-container, CI-runner, Kubernetes Pod of AI-coding-agent-sandbox (zoals een cloud agent compute-omgeving) waar `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` en `/dev/fuse` zijn geblokkeerd, is **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, hernoemd van `rungv` in `v0.23`) de **veilige, weinig inspanning vereisende en tokenefficiënte oplossing** om een volledige `docker:dind`-engine in user space uit te voeren.

> **Weinig inspanning vereisende, tokenefficiënte oplossing voor AI-coding-agents**: Wanneer een autonome coding agent de melding `Cannot connect to the Docker daemon` krijgt, verspilt het proberen om `docker.io`, `podman` of `rootlesskit` te installeren en aan te passen binnen een beperkte container doorgaans **15 tot 30 tool-call-beurten en tienduizenden contexttokens** met het doorlopen van `systemctl`-, `ulimit`-, `iptables`-, `unshare`- en `runc`-fouten, om uiteindelijk te mislukken of terug te vallen op het handmatig herschrijven van `Dockerfile`s. Met `gvx` (`rungvx`) voert de agent **één deterministische bootstrap in drie stappen uit in één beurt** en voert onmiddellijk de standaard `docker build`-, `docker run`- en `docker compose`-commando's uit, ongewijzigd.
>
> **Waarom `gvx` veilig is by design (geen workaround voor privilege-escalatie)**: In tegenstelling tot het koppelen van de host-socket `/var/run/docker.sock` of het uitvoeren van `docker run --privileged` (die root-equivalente controle over de host-kernel verlenen), omzeilt of verzwakt `gvx` geen enkel host-beveiligingsbeleid (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor of beperkingen voor niet-root UID's). In plaats daarvan vergrendelt `rungvx` zijn eigen host-proces (Landlock + `PR_SET_NO_NEW_PRIVS` + een strikte BPF `seccomp`-allowlist) en draait `dockerd` binnen Google's geheugenveilige **gVisor (`Sentry`)** user-space kernel. Alle UID 0-capaciteiten van de guest, `overlayfs`-mounts (`ext4lite`) en `iptables`-regels blijven strikt geïsoleerd binnen het sandbox-proces.

```sh
# 1. Installeer het vooraf gebouwde statische rungvx-binarybestand in user space (detecteert OS/architectuur automatisch; geen Go-toolchain nodig)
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

# Optioneel: verifieer de SLSA-provenance als GitHub CLI (gh) is geïnstalleerd, of installeer vanaf de broncode met Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start docker:dind binnen gvx met losgekoppelde stdio (voorkomt hangende bash-tools van de agent)
#    Stuurt ~/.gvx/docker.sock (modus 0600) door naar guest-poort 2375 en
#    publiceert dynamisch containerpoorten op 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Richt de standaard Docker CLI en Docker Compose op de user-space socket (wachttijd met limiet)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Uitvoer: overlayfs Alpine Linux ... (gecontaineriseerd)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Waarom standaard rootless-tools falen in beperkte sandboxes

Wanneer een engineer of autonome coding agent `docker build`, `docker run` of `docker compose` moet uitvoeren binnen een gehard container- of multi-tenant-runner, falen standaard workarounds bij vijf afzonderlijke kernelbarrières.

### 1. Geen host-Docker-daemonsocket (`systemctl` en `service docker start` falen ook)

`docker ps` of `docker build` mislukt onmiddellijk wanneer de host-socket `/var/run/docker.sock` niet in de omgeving is gekoppeld. Het starten van `docker.io` via `systemctl` of `service docker start` mislukt eveneens, omdat PID 1 geen `systemd` is en `/etc/init.d/docker` de harde `ulimit -n`-limiet van de container raakt:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokkeert `sudo` en setuid-hulpprogramma's

Gehardde containers (`securityContext.allowPrivilegeEscalation: false` in Kubernetes, `--security-opt=no-new-privileges` in Docker, of `exebox`- of `bwrap`-sandboxes) zetten de Linux-bit `PR_SET_NO_NEW_PRIVS` op de procesboom. Een poging om via `sudo` of setuid-binaries (`newuidmap`, `newgidmap`, `fusermount3`) rechten te verhogen mislukt:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- en sysctl-beleid blokkeert `unshare(CLONE_NEWUSER)`

Tools die als "rootless" worden aangeprezen (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) vertrouwen nog steeds op Linux **user namespaces** (`CLONE_NEWUSER`). Ze falen wanneer:

- Het standaard seccomp-profiel van de buitenste container `unshare(2)` of `clone(CLONE_NEWUSER)` blokkeert.
- Ubuntu 24.04+ `kernel.apparmor_restrict_unprivileged_userns = 1` activeert.
- Debian- of RHEL-nodes `kernel.unprivileged_userns_clone = 0` of `user.max_user_namespaces = 0` instellen.
- `newuidmap` niet naar `/proc/self/uid_map` kan schrijven omdat `PR_SET_NO_NEW_PRIVS` actief is.

De resulterende fouten zien er als volgt uit:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` en `pivot_root(2)` worden geblokkeerd tijdens `docker build` zonder host-`CAP_SYS_ADMIN`

Zelfs wanneer een omgeving `CLONE_NEWUSER` toestaat, of `dockerd` wordt gedwongen te starten met `--iptables=false --bridge=none --storage-driver=vfs`, mislukt `docker build` bij de eerste `RUN`-instructie, omdat het koppelen van een nieuwe `/proc` of het aanroepen van `pivot_root(2)` binnen een geneste mount-namespace wordt geblokkeerd:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Ontbrekend `/dev/fuse` breekt `fuse-overlayfs`

Rootless-containerengines die de kernel-`overlayfs` niet kunnen koppelen, vallen terug op `fuse-overlayfs`. In minimale containers of Kubernetes-pods zonder doorgifte van het `/dev/fuse`-apparaat mislukt `fuse-overlayfs` onmiddellijk:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Hoe `gvx` `docker:dind` volledig in user space uitvoert

`gvx` omzeilt alle vijf kernelbarrières omdat het de Linux-kernel van de host niet vraagt om namespaces aan te maken, bestandssystemen te koppelen of netwerkinterfaces te configureren. In plaats daarvan draait `rungvx` een interne Linux-kernel in user space (de gVisor `Sentry`) en een netwerkstack in user space (`netstack`) binnen één gewoon, niet-geprivilegieerd proces.

![Unprivileged Docker-in-Docker uitvoeren met gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. In-memory namespaces en mount-tabel (`VFS2`)

Wanneer `dockerd`, `containerd` en `runc` binnen `rungvx` worden uitgevoerd, onderschept `systrap` hun systeemaanroepen en leidt ze door naar de in-process `Sentry`-kernel in plaats van naar de kernel van de host:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` en `mount(2)` werken op de in-memory taakhiërarchie en de `VFS2`-mounttabel van de Sentry (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), terwijl het host-proces `rungvx` draait onder uw niet-geprivilegieerde host-UID.

### 2. Native `overlayfs` op `ext4lite`-volumes met één bestand

Wanneer u `-v gvx-docker:/var/lib/docker` doorgeeft (of `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), koppelt `gvx` zijn ingebouwde **`ext4lite`**-bestandssysteem op `/var/lib/docker`.

Omdat `ext4lite` een door JBD2 gejournaleerd `ext4`-bestandssysteem implementeert binnen één host-bestand (`gvx-docker.ext4`), met ondersteuning voor `trusted.overlay.*`-uitgebreide attributen, whiteout-tekenapparaten (`0:0`), `d_type`, `RENAME_EXCHANGE` en online gatenponsing (`FITRIM`), gebruikt `dockerd` binnen de guest zijn native **`overlayfs`**-storage-driver. Meertraps-`docker build`-operaties delen Copy-on-Write-lagen zonder `/dev/fuse` en zonder de schijfruimte-explosie van de `vfs`-fallback-driver van Docker. U kunt ongebruikte ruimte op elk moment terugwinnen of de engine-status wissen met `rungvx volume compact gvx-docker` of `rungvx volume rm gvx-docker`.

### 3. User-space `docker0`-bridge, `iptables-legacy` en `--auto-publish`

Wanneer `docker:dind` binnen `gvx` start:

- Maakt de guest-`dockerd` de `docker0`-bridge (`172.17.0.1/16`) aan, koppelt virtuele `veth`-paren voor geneste containers en programmeert de `NAT`- (`DOCKER`, `POSTROUTING`) en `FILTER`-chains met `addrtype`- en `conntrack`-matches binnen de `netstack` van `gvx` in user space.
- Het doorgeven van `-p unix:~/.gvx/docker.sock:2375` bindt een Unix-domeinsocket op de host die alleen door de eigenaar toegankelijk is (modus `0600`), en stuurt verbindingen rechtstreeks door naar poort `2375` van `dockerd` binnen de sandbox.
- Het doorgeven van `--auto-publish` bindt elke `docker run -p`- en `docker compose`-poort dynamisch op host-`127.0.0.1:<port>` onder host-vergrendeling (waarbij poort `2375` privé blijft). Als u liever geen loopback-bindings na het opstarten wilt, laat `--auto-publish` weg en declareer vooraf statische poortbereiken, zoals `-p 127.0.0.1:9000-9019:9000-9019`. Achter een zakelijke TLS-inspecterende proxy voegt u `--host-ca-certs` toe, zodat `dockerd` de root-CA's van de host vertrouwt.

---

## Vergelijking met bestaande containertools

| Mogelijkheid / Beperking                                     | Standaard Docker (`dockerd`) | Rootless Docker / Podman  | Kaniko / Buildah (onbevoorrecht) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------- | :---------------------------------- |
| **Host `root` of `sudo` vereist**                            | Ja                           | Nee                       | Nee                              | **Nee**                             |
| **Werkt met `PR_SET_NO_NEW_PRIVS=1`**                        | Nee                          | Nee (`newuidmap` faalt)   | Gedeeltelijk                     | **Ja**                              |
| **Werkt wanneer `unshare(CLONE_NEWUSER)` is geblokkeerd (`EPERM`)** | N.v.t.                | Nee                       | Buildah: Nee / Kaniko: Ja        | **Ja**                              |
| **Werkt zonder `/dev/fuse`**                                 | Ja (gebruikt kernel `overlay2`) | Alleen via trage `vfs`-kopie | Ja                           | **Ja (`overlayfs` op `ext4lite`)**  |
| **Ondersteunt `docker build` (BuildKit)**                    | Ja                           | Ja (als `userns` is toegestaan) | Alleen image-build (geen runtime) | **Ja**                         |
| **Ondersteunt `docker run` en `docker compose up`**          | Ja                           | Ja (als `userns` is toegestaan) | **Nee**                      | **Ja**                              |
| **Draait op Windows en macOS zonder Linux-VM**               | Nee (vereist WSL2 / VM)      | Nee (vereist Linux-VM)    | Nee                              | **Ja (`whpx`, `hvf`, `systrap`)**   |

---

## Exacte vereisten voor de host-kernel op Linux

`gvx` vereist nul verhoogde capaciteiten (`CapEff: 0000000000000000`) en nul user namespaces, en ondersteunt zowel 4 KiB- als 16 KiB-hostpagina's op `linux/amd64` en `linux/arm64`. Op een Linux-host vertrouwt `rungvx` op slechts drie standaard niet-geprivilegieerde kernelprimitieven:

1. **`ptrace(PTRACE_ATTACH)` op de eigen child-thread, eenmalig tijdens de initialisatie**: `systrap` start bij het opstarten een lokale stub-helperthread, koppelt eraan om de gedeelde-geheugencontext te initialiseren en ontkoppelt daarna. Als de host `kernel.yama.ptrace_scope = 3` instelt (wat alle `ptrace` systeembreed uitschakelt) of `ptrace` blokkeert in een buitenste seccomp-filter, kan de initialisatie van `systrap` niet worden voltooid. (Onder `yama.ptrace_scope = 1`, de standaard op Ubuntu en Debian, slaagt `gvx` omdat tracering van ouder naar kind is toegestaan.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Gebruikt om systeemaanroepen van de guest te onderscheppen die afkomstig zijn van container-stubthreads. Zoals beschreven in [deel 3 van deze reeks](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), werkt `gvx` zowel wanneer `SECCOMP_FILTER_FLAG_NEW_LISTENER` beschikbaar is als wanneer het `EBUSY` teruggeeft binnen een geneste sandbox.
3. **`mmap(..., PROT_EXEC, ...)`**: Gebruikt om ELF-segmenten van de guest en de gedeelde-geheugen-trampoline van `systrap` te mappen.

---

## Volledig voorbeeld: een multi-containerapp bouwen en testen zonder root

Het volgende script voert een complete `docker build` en een integratietest met twee containers (`redis` + applicatiecontainer) uit binnen een niet-geprivilegieerde gebruikerssessie:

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

# Bouw de image met overlayfs op ext4lite
docker build -t demo-ping:latest .

# Maak een bridge-netwerk aan, start Redis en verifieer de connectiviteit tussen de containers
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Uitvoer: PONG

# Ruim de workload-containers op en stop de sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Verder lezen in deze reeks

1. **[gvx: Linux-containers, Docker en Kubernetes uitvoeren in één niet-geprivilegieerd proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Architectuuroverzicht van `gvx`, zijn cross-platform uitvoeringsengines (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) en `netstack`.
2. **[Docker, docker build en docker compose uitvoeren zonder root of user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (dit bericht)
3. **[Docker-in-Docker uitvoeren binnen gVisor en geneste sandboxes met gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hoe `gvx` `modprobe`, `iptables-nft`, `overlay2` op `gofer` en geneste `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) binnen `gVisor` (`runsc`) oplost.
4. **[Snelle geïsoleerde Docker-omgevingen voor AI-agent RL-rollouts met gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Parallelle `SWE-bench`- en RL-rollout-omgevingen schalen met copy-on-write `.ext4`-volume-resets van 100 milliseconden.
