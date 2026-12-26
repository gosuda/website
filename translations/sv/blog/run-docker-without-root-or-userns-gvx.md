---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Köra Docker, docker build och docker compose utan root eller användarnamnrymder
description: Hur man säkert kör en fullständig Docker Engine (dockerd, BuildKit, overlayfs och docker compose) inuti en isolerad gVisor-sandlåda i användarutrymme som en användare utan privilegier, när root, sudo, unshare(CLONE_NEWUSER), mount(2) och /dev/fuse är blockerade.
language: sv
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Snabb lösning: Kör Docker utan privilegier i tre steg

Om du arbetar i en låst Linux-container, CI-runner, Kubernetes Pod eller sandlåda för en AI-kodagent (till exempel en cloud agent compute-miljö) där `root`, `sudo`, användarnamnrymder (`unshare(CLONE_NEWUSER)`), `mount(2)` och `/dev/fuse` är blockerade, är **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdöpt från `rungv` i `v0.23`) den **säkra, lågansträngande och tokeneffektiva lösningen** för att köra en fullständig `docker:dind`-motor i användarutrymme.

> **Lågansträngd, tokeneffektiv lösning för AI-kodagenter**: När en autonom kodagent stöter på `Cannot connect to the Docker daemon` slösar försök att installera och patcha `docker.io`, `podman` eller `rootlesskit` inuti en begränsad container vanligtvis på **15 till 30 verktygsanrop och tiotusentals kontexttokens** genom fel från `systemctl`, `ulimit`, `iptables`, `unshare` och `runc`, och misslyckas till slut eller faller tillbaka på att manuellt skriva om `Dockerfile`:er. Med `gvx` (`rungvx`) utför agenten **en deterministisk 3-stegs bootstrap i ett enda steg** och kan omedelbart köra vanliga `docker build`-, `docker run`- och `docker compose`-kommandon oförändrade.
>
> **Varför `gvx` är säkert by design (inte en lösning för privilegieeskalering)**: Till skillnad från att montera värdens `/var/run/docker.sock` eller att köra `docker run --privileged` (vilka ger root-motsvarande kontroll över värdens kärna) omgår eller försvagar inte `gvx` några säkerhetspolicyer på värden (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor eller begränsningar för icke-root-UID). Istället låser `rungvx` sin egen värdprocess (Landlock + `PR_SET_NO_NEW_PRIVS` + en strikt BPF-`seccomp`-allowlist) och kör `dockerd` inuti Googles minnessäkra användarutrymmeskärna **gVisor (`Sentry`)**. Alla gäst-capabilities för `UID 0`, `overlayfs`-monteringar (`ext4lite`) och `iptables`-regler förblir strikt isolerade inom sandlådeprocessen.

```sh
# 1. Installera förkompilerad statisk rungvx-binär i användarutrymme (detekterar OS/arkitektur automatiskt; ingen Go-verktygskedja behövs)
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

# Valfritt: verifiera SLSA-proveniens om GitHub CLI (gh) är installerat, eller installera från källkod med Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Starta docker:dind inuti gvx med stdio frikopplat (förhindrar att agentens bash-verktyg hänger sig)
#    Vidarebefordrar ~/.gvx/docker.sock (läge 0600) till gästens port 2375 och
#    publicerar dynamiskt containerportar på 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Peka standard Docker CLI och Docker Compose mot användarutrymmets socket (begränsad väntetid)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Utdata: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Varför standardverktyg för rootless-körning misslyckas i begränsade sandlådor

När en ingenjör eller autonom kodagent behöver köra `docker build`, `docker run` eller `docker compose` inuti en härdad container eller en multi-tenant-runner, misslyckas vanliga lösningar vid fem separata kernelbarriärer.

### 1. Ingen värd-Docker-daemon-socket (`systemctl` och `service docker start` fungerar också inte)

Att köra `docker ps` eller `docker build` misslyckas omedelbart när värdens `/var/run/docker.sock` inte är monterad i miljön, och försök att starta `docker.io` via `systemctl` eller `service docker start` misslyckas eftersom PID 1 inte är `systemd` och `/etc/init.d/docker` når containerns hårda gräns för `ulimit -n`:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blockerar `sudo` och setuid-hjälpare

Härdade containrar (`securityContext.allowPrivilegeEscalation: false` i Kubernetes, `--security-opt=no-new-privileges` i Docker eller `exebox`- / `bwrap`-sandlådor) sätter biten Linux `PR_SET_NO_NEW_PRIVS` på processträdet. Försök att eskalera via `sudo` eller setuid-binärer (`newuidmap`, `newgidmap`, `fusermount3`) misslyckas:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- och sysctl-policyer blockerar `unshare(CLONE_NEWUSER)`

Verktyg som marknadsförs som "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) förlitar sig fortfarande på Linux **användarnamnrymder** (`CLONE_NEWUSER`). De misslyckas när:

- Den yttre containerns standardprofil för seccomp blockerar `unshare(2)` eller `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ aktiverar `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Debian- eller RHEL-noder sätter `kernel.unprivileged_userns_clone = 0` eller `user.max_user_namespaces = 0`.
- `newuidmap` inte kan skriva till `/proc/self/uid_map` eftersom `PR_SET_NO_NEW_PRIVS` är aktivt.

De resulterande felen ser ut så här:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` och `pivot_root(2)` blockeras under `docker build` utan värdens `CAP_SYS_ADMIN`

Även om en miljö tillåter `CLONE_NEWUSER` eller `dockerd` tvingas starta med `--iptables=false --bridge=none --storage-driver=vfs`, misslyckas `docker build` vid den första `RUN`-instruktionen eftersom det blockeras att montera en ny `/proc` eller att anropa `pivot_root(2)` inuti en nästlad monteringsnamnrymd:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Avsaknad av `/dev/fuse` bryter `fuse-overlayfs`

Rootless-containermotorer som inte kan montera kernelns `overlayfs` faller tillbaka på `fuse-overlayfs`. I minimala containrar eller Kubernetes-pods utan genomslussning av enheten `/dev/fuse` misslyckas `fuse-overlayfs` omedelbart:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Hur `gvx` kör `docker:dind` helt i användarutrymme

`gvx` kringgår alla fem kernelbarriärerna eftersom det inte ber värdens Linux-kärna att skapa namnrymder, montera filsystem eller konfigurera nätverksgränssnitt. Istället kör `rungvx` en intern Linux-kärna i användarutrymme (gVisor `Sentry`) och en nätverksstack i användarutrymme (`netstack`) inuti en enda vanlig process utan privilegier.

![Kör Docker-in-Docker utan privilegier med gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namnrymder i minnet och monteringstabell (`VFS2`)

När `dockerd`, `containerd` och `runc` körs inuti `rungvx` fångar `systrap` upp deras systemanrop och dirigerar dem till den processinterna `Sentry`-kärnan i stället för till värdens kärna:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` och `mount(2)` opererar på Sentrys uppgiftshierarki i minnet och på monteringstabellen `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) medan värdprocessen `rungvx` körs under ditt UID på värden utan privilegier.

### 2. Native `overlayfs` på `ext4lite`-volymer i en enda fil

När du anger `-v gvx-docker:/var/lib/docker` (eller `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`) monterar `gvx` sitt inbyggda filsystem **`ext4lite`** på `/var/lib/docker`.

Eftersom `ext4lite` implementerar ett `ext4`-filsystem med JBD2-journalföring inuti en enda fil på värden (`gvx-docker.ext4`), med stöd för `trusted.overlay.*`-utökade attribut, teckenbaserade whiteout-enheter (`0:0`), `d_type`, `RENAME_EXCHANGE` och online-hålstansning (`FITRIM`), använder `dockerd` sin inbyggda storage-drivrutin **`overlayfs`** i gästen. Flerstegs-`docker build`-operationer delar Copy-on-Write-lager utan `/dev/fuse` och utan den diskutrymmesexplosion som följer av Dockers reservdrivrutin `vfs`. Du kan frigöra oanvänt utrymme eller rensa motorns tillstånd när som helst med `rungvx volume compact gvx-docker` eller `rungvx volume rm gvx-docker`.

### 3. `docker0`-brygga i användarutrymme, `iptables-legacy` och `--auto-publish`

När `docker:dind` startar inuti `gvx`:

- Gästens `dockerd` skapar bryggan `docker0` (`172.17.0.1/16`), kopplar virtuella `veth`-par för nästlade containrar och programmerar kedjorna `NAT` (`DOCKER`, `POSTROUTING`) och `FILTER` med matchningar för `addrtype` och `conntrack` inuti `gvx`:s `netstack` i användarutrymme.
- Genom att ange `-p unix:~/.gvx/docker.sock:2375` binds ett Unix-domänsocket på värden som endast ägaren har åtkomst till (läge `0600`), och anslutningar vidarebefordras direkt till port `2375` på `dockerd` inuti sandlådan.
- Genom att ange `--auto-publish` binds varje `docker run -p` och `docker compose`-port dynamiskt till värdens `127.0.0.1:<port>` under värdlåsning (port `2375` hålls privat). Om du föredrar noll loopback-bindningar efter start utelämnar du `--auto-publish` och deklarerar i förväg statiska portintervall, till exempel `-p 127.0.0.1:9000-9019:9000-9019`. Bakom en företagsproxy som inspekterar TLS lägger du till `--host-ca-certs` så att `dockerd` litar på värdens rot-CA:er.

---

## Jämförelse med befintliga containerverktyg

| Funktion / begränsning                                       | Standard-Docker (`dockerd`)  | Rootless Docker / Podman  | Kaniko / Buildah (utan privilegier) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :---------------------------------- | :---------------------------------- |
| **Kräver `root` eller `sudo` på värden**                     | Ja                           | Nej                       | Nej                                 | **Nej**                             |
| **Fungerar med `PR_SET_NO_NEW_PRIVS=1`**                     | Nej                          | Nej (`newuidmap` misslyckas) | Delvis                           | **Ja**                              |
| **Fungerar när `unshare(CLONE_NEWUSER)` är blockerat (`EPERM`)** | Ej tillämpligt           | Nej                       | Buildah: Nej / Kaniko: Ja           | **Ja**                              |
| **Fungerar utan `/dev/fuse`**                                | Ja (använder kernelns `overlay2`) | Endast via långsam `vfs`-kopiering | Ja                       | **Ja (`overlayfs` på `ext4lite`)**  |
| **Stöder `docker build` (BuildKit)**                         | Ja                           | Ja (om `userns` tillåts)  | Endast image-byggnation (ingen körtid) | **Ja**                          |
| **Stöder `docker run` och `docker compose up`**              | Ja                           | Ja (om `userns` tillåts)  | **Nej**                             | **Ja**                              |
| **Körs på Windows och macOS utan en Linux-VM**               | Nej (kräver WSL2 / VM)       | Nej (kräver Linux-VM)     | Nej                                 | **Ja (`whpx`, `hvf`, `systrap`)**   |

---

## Exakta krav på värdens kärna i Linux

`gvx` kräver noll förhöjda capabilities (`CapEff: 0000000000000000`) och noll användarnamnrymder och stöder både 4 KiB- och 16 KiB-sidor på värden för `linux/amd64` och `linux/arm64`. På en Linux-värd förlitar sig `rungvx` endast på tre standardprimitiver i kärnan som kräver inga privilegier:

1. **`ptrace(PTRACE_ATTACH)` på sin egen barntråd en gång under initieringen**: `systrap` startar en lokal stubbhjälptråd vid start, kopplar sig till den för att initiera det delade minneskontexten och kopplar sedan loss. Om värden sätter `kernel.yama.ptrace_scope = 3` (vilket inaktiverar all `ptrace` systemomfattande) eller blockerar `ptrace` i ett yttre seccomp-filter kan inte `systrap`-initieringen slutföras. (Med `yama.ptrace_scope = 1`, standardinställningen på Ubuntu och Debian, lyckas `gvx` eftersom spårning från förälder till barn är tillåten.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Används för att fånga gästens systemanrop från containerns stubbtrådar. Som beskrivs i [del 3 av denna serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) fungerar `gvx` både när `SECCOMP_FILTER_FLAG_NEW_LISTENER` är tillgänglig och när den returnerar `EBUSY` inuti en nästlad sandlåda.
3. **`mmap(..., PROT_EXEC, ...)`**: Används för att mappa gästens ELF-segment och `systrap`:s trampolin för delat minne.

---

## Exempel från start till slut: Bygga och testa en app med flera containrar utan root

Följande skript kör en komplett `docker build` och ett integrationstest med två containrar (`redis` + applikationscontainern) inuti en användarsession utan privilegier:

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

# Bygg imagen med overlayfs på ext4lite
docker build -t demo-ping:latest .

# Skapa ett bryggnätverk, starta Redis och verifiera anslutningen mellan containrarna
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Utdata: PONG

# Rensa upp arbetscontainrar och stoppa sandlådan
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Vidare läsning i denna serie

1. **[gvx: Kör Linux-containrar, Docker och Kubernetes i en enda process utan privilegier](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Arkitekturöversikt över `gvx`, dess plattformsoberoende exekveringsmotorer (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) och `netstack`.
2. **[Kör Docker, docker build och docker compose utan root eller användarnamnrymder](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (detta inlägg)
3. **[Kör Docker-in-Docker inuti gVisor och nästlade sandlådor med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hur `gvx` löser `modprobe`, `iptables-nft`, `overlay2` på `gofer` och nästlad `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) inuti `gVisor` (`runsc`).
4. **[Snabba isolerade Docker-miljöer för RL-rollouts av AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalning av parallella `SWE-bench`- och RL-rollout-miljöer med copy-on-write-återställningar av `.ext4`-volymer på 100 millisekunder.
