---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Kørsel af Docker, docker build og docker compose uden root eller user namespaces
description: Hvordan man sikkert kører en komplet Docker Engine (dockerd, BuildKit, overlayfs og docker compose) inde i en isoleret gVisor user-space-sandkasse som en uprivilegeret bruger, når root, sudo, unshare(CLONE_NEWUSER), mount(2) og /dev/fuse er blokeret.
language: da
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Hurtig løsning: Sikker uprivilegeret Docker i tre trin

Hvis du arbejder inde i en låst Linux-container, en CI runner, en Kubernetes Pod eller en AI coding agent-sandkasse (såsom et cloud-agent compute-miljø), hvor `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` og `/dev/fuse` er blokeret, er **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdøbt fra `rungv` i `v0.23`) den **sikre, lavindsats- og tokeneffektive løsning** til at køre en fuld `docker:dind`-engine i user space.

> **Lavindsats- og tokeneffektiv løsning for AI coding agents**: Når en autonom coding agent støder på `Cannot connect to the Docker daemon`, spilder forsøg på at installere og patche `docker.io`, `podman` eller `rootlesskit` inde i en begrænset container typisk **15 til 30 tool-call-runder og titusindvis af context tokens** på at gennemløbe `systemctl`-, `ulimit`-, `iptables`-, `unshare`- og `runc`-fejl, blot for at mislykkes eller falde tilbage til manuel omskrivning af `Dockerfile`-filer. Med `gvx` (`rungvx`) udfører agenten **én deterministisk 3-trins bootstrap i en enkelt runde** og kører øjeblikkeligt standardkommandoer som `docker build`, `docker run` og `docker compose` uændret.
>
> **Hvorfor `gvx` er sikker ved design (ikke en privilege-escalation-omvej)**: I modsætning til at montere værtens `/var/run/docker.sock` eller køre `docker run --privileged` (hvilket giver root-ækvivalent kontrol over værtskernen), omgår eller svækker `gvx` ingen af værtens sikkerhedspolitikker (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor eller non-root UID-begrænsninger). I stedet låser `rungvx` sin egen værtsproces ned (Landlock + `PR_SET_NO_NEW_PRIVS` + streng BPF `seccomp`-allowlist) og kører `dockerd` inde i Googles hukommelsessikre **gVisor (`Sentry`)** user-space-kerne. Alle gæste-`UID 0`-capabilities, `overlayfs`-mounts (`ext4lite`) og `iptables`-regler forbliver strengt isoleret inde i sandkasseprocessen.

```sh
# 1. Installer en forudbygget statisk rungvx-binærfil i user space (registrerer automatisk OS/arch; ingen Go-toolchain påkrævet)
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

# Valgfrit: verificer SLSA provenance, hvis GitHub CLI (gh) er installeret, eller installer fra kildekode med Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start docker:dind inde i gvx med frakoblet stdio (forhindrer agentens bash-værktøj i at hænge)
#    Videresender ~/.gvx/docker.sock (tilstand 0600) til gæsteport 2375 og
#    publicerer dynamisk container-porte på 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Ret standard Docker CLI og Docker Compose mod user-space-socketen (afgrænset ventetid)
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

## Hvorfor standard rootless-værktøjer fejler i begrænsede sandkasser

Når en ingeniør eller en autonom coding agent har brug for at køre `docker build`, `docker run` eller `docker compose` inde i en hærdet container eller en multi-tenant runner, fejler standardløsninger ved fem adskilte kernebarrierer.

### 1. Ingen værts-Docker-daemon-socket (`systemctl` og `service docker start` fejler også)

Kørsel af `docker ps` eller `docker build` fejler øjeblikkeligt, når værtens `/var/run/docker.sock` ikke er monteret i miljøet, og forsøg på at starte `docker.io` via `systemctl` eller `service docker start` fejler, fordi PID 1 ikke er `systemd`, og `/etc/init.d/docker` rammer containerens hårde `ulimit -n`-grænse:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokerer `sudo` og setuid-hjælpeprogrammer

Hærdede containere (`securityContext.allowPrivilegeEscalation: false` i Kubernetes, `--security-opt=no-new-privileges` i Docker eller `exebox`- / `bwrap`-sandkasser) sætter Linux-bitten `PR_SET_NO_NEW_PRIVS` på procestræet. Forsøg på at eskalere via `sudo` eller setuid-binærfiler (`newuidmap`, `newgidmap`, `fusermount3`) fejler:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- og sysctl-politikker blokerer `unshare(CLONE_NEWUSER)`

Værktøjer, der markedsføres som "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`), er fortsat afhængige af Linux **user namespaces** (`CLONE_NEWUSER`). De fejler, når som helst:

- Den ydre containers standard-seccomp-profil blokerer `unshare(2)` eller `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ aktiverer `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Debian- eller RHEL-noder sætter `kernel.unprivileged_userns_clone = 0` eller `user.max_user_namespaces = 0`.
- `newuidmap` ikke kan skrive til `/proc/self/uid_map`, fordi `PR_SET_NO_NEW_PRIVS` er aktiv.

De resulterende fejl ser således ud:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` og `pivot_root(2)` er blokeret under `docker build` uden værts-`CAP_SYS_ADMIN`

Selv hvis et miljø tillader `CLONE_NEWUSER`, eller `dockerd` tvinges til at starte med `--iptables=false --bridge=none --storage-driver=vfs`, fejler `docker build` ved den første `RUN`-instruktion, fordi montering af et nyt `/proc` eller kald af `pivot_root(2)` inde i et indlejret mount namespace er blokeret:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Manglende `/dev/fuse` ødelægger `fuse-overlayfs`

Rootless container-engines, der ikke kan montere kernens `overlayfs`, falder tilbage på `fuse-overlayfs`. I minimale containere eller Kubernetes pods uden `/dev/fuse`-enhedsvideresendelse fejler `fuse-overlayfs` øjeblikkeligt:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Hvordan `gvx` kører `docker:dind` fuldstændigt i user space

`gvx` omgår alle fem kernebarrierer, fordi den ikke beder værts-Linux-kernen om at oprette namespaces, montere filsystemer eller konfigurere netværksgrænseflader. I stedet kører `rungvx` en intern user-space Linux-kerne (gVisors `Sentry`) og en user-space netværksstak (`netstack`) inde i én almindelig uprivilegeret proces.

![Running Unprivileged Docker-in-Docker with gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. In-memory namespaces og mount table (`VFS2`)

Når `dockerd`, `containerd` og `runc` udføres inde i `rungvx`, opfanger `systrap` deres systemkald og ruter dem til den procesinterne `Sentry`-kerne frem for til værtskernen:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` og `mount(2)` opererer på Sentry's in-memory opgavehierarki og `VFS2` mount table (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), mens værtsprocessen `rungvx` kører under dit uprivilegerede værts-UID.

### 2. Nativt `overlayfs` på enkeltfils-`ext4lite`-volumener

Når du angiver `-v gvx-docker:/var/lib/docker` (eller `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), monterer `gvx` sit indbyggede **`ext4lite`**-filsystem ved `/var/lib/docker`.

Da `ext4lite` implementerer et JBD2-journaliseret `ext4`-filsystem inde i en enkelt værtsfil (`gvx-docker.ext4`) med understøttelse af `trusted.overlay.*` extended attributes, character whiteout devices (`0:0`), `d_type`, `RENAME_EXCHANGE` og online hole punching (`FITRIM`), anvender `dockerd` sin native **`overlayfs`** storage driver inde i gæsten. Flertrins `docker build`-operationer deler Copy-on-Write-lag uden `/dev/fuse` og uden den diskpladseksplosion, der kendetegner Dockers `vfs`-fallback-driver. Du kan til enhver tid genindvinde ubrugt plads eller slette engine-tilstand med `rungvx volume compact gvx-docker` eller `rungvx volume rm gvx-docker`.

### 3. User-space `docker0`-bridge, `iptables-legacy` og `--auto-publish`

Når `docker:dind` starter inde i `gvx`:

- Gæste-`dockerd` opretter `docker0`-bridgen (`172.17.0.1/16`), tilknytter virtuelle `veth`-par for indlejrede containere og programmerer `NAT`- (`DOCKER`, `POSTROUTING`) og `FILTER`-kæder med `addrtype`- og `conntrack`-matches inde i `gvx`'s user-space `netstack`.
- Ved at angive `-p unix:~/.gvx/docker.sock:2375` bindes en ejerspecifik værts-Unix domain socket (tilstand `0600`), og forbindelser videresendes direkte til port `2375` på `dockerd` inde i sandkassen.
- Ved at angive `--auto-publish` bindes hver `docker run -p`- og `docker compose`-port dynamisk til værtens `127.0.0.1:<port>` under værtsnedlåsning (hvilket holder port `2375` privat). Hvis du foretrækker nul loopback-bindinger efter opstart, kan du udelade `--auto-publish` og foruddeklarere statiske portområder såsom `-p 127.0.0.1:9000-9019:9000-9019`. Bag en virksomheds TLS-inspicerende proxy kan du tilføje `--host-ca-certs`, så `dockerd` stoler på værtens rod-CA'er.

---

## Sammenligning med eksisterende containerværktøjer

| Kapabilitet / Begrænsning                                        | Standard Docker (`dockerd`)   | Rootless Docker / Podman  | Kaniko / Buildah (Uprivilegeret) | `gvx` (`rungvx` + `docker:dind`)    |
| :--------------------------------------------------------------- | :---------------------------- | :------------------------ | :------------------------------- | :---------------------------------- |
| **Værts-`root` eller `sudo` påkrævet**                           | Ja                            | Nej                       | Nej                              | **Nej**                             |
| **Virker med `PR_SET_NO_NEW_PRIVS=1`**                           | Nej                           | Nej (`newuidmap` fejler)  | Delvist                          | **Ja**                              |
| **Virker når `unshare(CLONE_NEWUSER)` er blokeret (`EPERM`)**    | Ikke relevant                 | Nej                       | Buildah: Nej / Kaniko: Ja        | **Ja**                              |
| **Virker uden `/dev/fuse`**                                      | Ja (bruger kernens `overlay2`)| Kun via langsom `vfs`-kopi| Ja                               | **Ja (`overlayfs` på `ext4lite`)**  |
| **Understøtter `docker build` (BuildKit)**                       | Ja                            | Ja (hvis `userns` tilladt)| Kun image build (ingen runtime)  | **Ja**                              |
| **Understøtter `docker run` og `docker compose up`**             | Ja                            | Ja (hvis `userns` tilladt)| **Nej**                          | **Ja**                              |
| **Kører på Windows og macOS uden en Linux VM**                   | Nej (kræver WSL2 / VM)        | Nej (kræver Linux VM)     | Nej                              | **Ja (`whpx`, `hvf`, `systrap`)**   |

---

## Præcise værtskernekrav på Linux

`gvx` kræver nul forhøjede capabilities (`CapEff: 0000000000000000`) og nul user namespaces og understøtter både 4 KiB og 16 KiB værtssider på `linux/amd64` og `linux/arm64`. På en Linux-vært er `rungvx` kun afhængig af tre standard uprivilegerede kerneprimitiver:

1. **`ptrace(PTRACE_ATTACH)` på sin egen child thread én gang under initialisering**: `systrap` opstarter en lokal stub-hjælpetråd ved opstart, tilknytter sig den for at initialisere shared-memory-konteksten og kobler fra igen. Hvis værten sætter `kernel.yama.ptrace_scope = 3` (som deaktiverer al `ptrace` på systemniveau) eller blokerer `ptrace` i et ydre seccomp-filter, kan `systrap`-initialiseringen ikke fuldføres. (Under `yama.ptrace_scope = 1`, som er standard på Ubuntu og Debian, lykkes `gvx`, fordi sporing fra parent til child er tilladt.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Anvendes til at opfange gæstesystemkald fra containerens stub-tråde. Som gennemgået i [Del 3 af denne serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), fungerer `gvx` både når `SECCOMP_FILTER_FLAG_NEW_LISTENER` er tilgængelig, og når den returnerer `EBUSY` inde i en indlejret sandkasse.
3. **`mmap(..., PROT_EXEC, ...)`**: Anvendes til at mappe gæste-ELF-segmenter og `systrap` shared-memory-trampolinen.

---

## End-to-end-eksempel: Opbygning og test af en multi-container-applikation uden root

Følgende script kører en komplet `docker build` og en integrationstest med to containere (`redis` + applikationscontainer) inde i en uprivilegeret brugersession:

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

# Byg billedet ved hjælp af overlayfs på ext4lite
docker build -t demo-ping:latest .

# Opret et bridge-netværk, start Redis, og verificer forbindelsen mellem containere
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Output: PONG

# Ryd op i workload-containere og stop sandkassen
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Videre læsning i denne serie

1. **[gvx: Kørsel af Linux-containere, Docker og Kubernetes i én uprivilegeret proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Arkitektonisk oversigt over `gvx`, dens platformsoverskridende eksekveringsengines (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) og `netstack`.
2. **[Kørsel af Docker, docker build og docker compose uden root eller user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (dette indlæg)
3. **[Kørsel af Docker-in-Docker inde i gVisor og indlejrede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hvordan `gvx` løser `modprobe`, `iptables-nft`, `overlay2` på `gofer` og indlejret `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) inde i `gVisor` (`runsc`).
4. **[Hurtige isolerede Docker-miljøer til AI Agent RL Rollouts med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalering af parallelle `SWE-bench`- og RL-rollout-miljøer med 100-millisekunders copy-on-write `.ext4`-volumennulstillinger.
