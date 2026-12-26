---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Kjøre Docker, docker build og docker compose uten root eller brukernavnrom
description: Hvordan kjøre en komplett Docker Engine (dockerd, BuildKit, overlayfs og docker compose) på en sikker måte inne i en isolert gVisor user-space-sandkasse som en uprivilegert bruker, når root, sudo, unshare(CLONE_NEWUSER), mount(2) og /dev/fuse er blokkert.
language: "no"
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Rask løsning: Sikker unprivilegert Docker i tre steg

Hvis du arbeider i en låst Linux-container, CI-runner, Kubernetes Pod eller sandkasse for AI-kodeagenter (for eksempel et compute-miljø for skyagenter) der `root`, `sudo`, brukernavnrom (`unshare(CLONE_NEWUSER)`), `mount(2)` og `/dev/fuse` er blokkert, er **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdøpt fra `rungv` i `v0.23`) den **sikre, lavinnsatsløsningen med lavt tokenforbruk** for å kjøre en fullstendig `docker:dind`-motor i brukerrom.

> **Lavinnsatsløsning med lavt tokenforbruk for AI-kodeagenter**: Når en autonom kodeagent støter på `Cannot connect to the Docker daemon`, vil forsøk på å installere og patche `docker.io`, `podman` eller `rootlesskit` i en begrenset container typisk kaste bort **15 til 30 verktøykall og titusenvis av kontekst-tokens** på å sykle gjennom feil fra `systemctl`, `ulimit`, `iptables`, `unshare` og `runc`, for så å mislykkes eller falle tilbake til manuell omskriving av `Dockerfile`-filer. Med `gvx` (`rungvx`) utfører agenten **én deterministisk 3-stegs oppstart i én enkelt tur** og kjører deretter standard `docker build`, `docker run` og `docker compose` uendret.
>
> **Hvorfor `gvx` er trygt by design (ikke en omgåelse av privilegieeskalering)**: I motsetning til å montere vertens `/var/run/docker.sock` eller kjøre `docker run --privileged` (som gir rotekvivalent kontroll over vertskjernen), omgår eller svekker ikke `gvx` noen sikkerhetspolicy på verten (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor eller begrensninger for ikke-root UID). I stedet låser `rungvx` sin egen vertsprosess (Landlock + `PR_SET_NO_NEW_PRIVS` + en streng BPF `seccomp`-tillatelsesliste) og kjører `dockerd` inne i Googles minnesikre **gVisor (`Sentry`)**-kjerne i brukerrom. Alle `UID 0`-kapabiliteter i gjesten, `overlayfs`-monteringer (`ext4lite`) og `iptables`-regler forblir strengt isolert inne i sandkassprosessen.

```sh
# 1. Installer forhåndsbygd statisk rungvx-binærfil i brukerrom (detekterer OS/arkitektur automatisk; ingen Go-verktøykjede nødvendig)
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

# Valgfritt: verifiser SLSA-proveniens dersom GitHub CLI (gh) er installert, eller installer fra kildekode med Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start docker:dind inne i gvx med frakoblet stdio (forhindrer at agentens bash-verktøy henger)
#    Videresender ~/.gvx/docker.sock (modus 0600) til gjestens port 2375 og
#    publiserer dynamisk containerporter på 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Pek standard Docker CLI og Docker Compose mot brukerrom-socketen (begrenset ventetid)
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

## Hvorfor standard rootless-verktøy feiler i begrensede sandkasser

Når en ingeniør eller autonom kodeagent trenger å kjøre `docker build`, `docker run` eller `docker compose` i en herdet container eller et multi-tenant-runnermiljø, feiler standardløsninger ved fem distinkte kjernebarrierer.

### 1. Ingen vertssocket for Docker-daemon (`systemctl` og `service docker start` feiler også)

Å kjøre `docker ps` eller `docker build` feiler umiddelbart når vertens `/var/run/docker.sock` ikke er montert i miljøet, og forsøk på å starte `docker.io` via `systemctl` eller `service docker start` feiler fordi PID 1 ikke er `systemd`, og `/etc/init.d/docker` treffer containerens harde `ulimit -n`-grense:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokkerer `sudo` og setuid-hjelpeprogrammer

Herdede containere (`securityContext.allowPrivilegeEscalation: false` i Kubernetes, `--security-opt=no-new-privileges` i Docker, eller `exebox`- / `bwrap`-sandkasser) setter Linux-biten `PR_SET_NO_NEW_PRIVS` på prosesstreet. Forsøk på å eskalere via `sudo` eller setuid-binærfiler (`newuidmap`, `newgidmap`, `fusermount3`) feiler:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- og sysctl-policyer blokkerer `unshare(CLONE_NEWUSER)`

Verktøy markedsført som «rootless» (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) er fortsatt avhengige av Linux-**brukernavnrom** (`CLONE_NEWUSER`). De feiler når:

- Den ytre containerens standard seccomp-profil blokkerer `unshare(2)` eller `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ aktiverer `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Debian- eller RHEL-noder setter `kernel.unprivileged_userns_clone = 0` eller `user.max_user_namespaces = 0`.
- `newuidmap` ikke kan skrive til `/proc/self/uid_map` fordi `PR_SET_NO_NEW_PRIVS` er aktiv.

Feilmeldingene ser slik ut:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` og `pivot_root(2)` er blokkert under `docker build` uten vertens `CAP_SYS_ADMIN`

Selv om et miljø tillater `CLONE_NEWUSER`, eller `dockerd` tvinges til å starte med `--iptables=false --bridge=none --storage-driver=vfs`, vil `docker build` feile ved den første `RUN`-instruksjonen fordi montering av en ny `/proc` eller kall til `pivot_root(2)` inne i et nøstet monteringsnavnerom er blokkert:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Manglende `/dev/fuse` ødelegger `fuse-overlayfs`

Rootless-containermotorer som ikke kan montere kjerne-`overlayfs` faller tilbake til `fuse-overlayfs`. I minimale containere eller Kubernetes-pods uten videresending av enheten `/dev/fuse` feiler `fuse-overlayfs` umiddelbart:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Hvordan `gvx` kjører `docker:dind` fullstendig i brukerrom

`gvx` omgår alle fem kjernebarrierene fordi den ikke ber vertens Linux-kjerne om å opprette navnrom, montere filsystemer eller konfigurere nettverksgrensesnitt. I stedet kjører `rungvx` en intern Linux-kjerne i brukerrom (gVisor-`Sentry`) og en nettverksstakk i brukerrom (`netstack`) inne i én vanlig unprivilegert prosess.

![Kjøring av unprivilegert Docker-in-Docker med gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Navnrom i minnet og monteringstabell (`VFS2`)

Når `dockerd`, `containerd` og `runc` kjøres inne i `rungvx`, avskjærer `systrap` deres systemkall og sender dem til den prosessinterne `Sentry`-kjernen i stedet for vertskjernen:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` og `mount(2)` opererer på Sentry sin hierarkiske oppgavestruktur i minnet og på `VFS2`-monteringstabellen (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), mens vertsprosessen `rungvx` kjører under din unprivilegerte UID på verten.

### 2. Native `overlayfs` på `ext4lite`-volumer med enkeltfil

Når du sender `-v gvx-docker:/var/lib/docker` (eller `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), monterer `gvx` sitt innebygde filsystem **`ext4lite`** på `/var/lib/docker`.

Fordi `ext4lite` implementerer et JBD2-journalført `ext4`-filsystem inne i én enkelt vertsfil (`gvx-docker.ext4`) med støtte for `trusted.overlay.*`-utvidede attributter, tegnbaserte whiteout-enheter (`0:0`), `d_type`, `RENAME_EXCHANGE` og online hull-punching (`FITRIM`), bruker `dockerd` sin native **`overlayfs`**-lagringsdriver inne i gjesten. Flertrinns `docker build`-operasjoner deler Copy-on-Write-lag uten `/dev/fuse` og uten den diskplassekspansjonen som følger av Dockers `vfs`-reservedriver. Du kan frigjøre ubrukt plass eller slette motortilstanden når som helst med `rungvx volume compact gvx-docker` eller `rungvx volume rm gvx-docker`.

### 3. `docker0`-bro i brukerrom, `iptables-legacy` og `--auto-publish`

Når `docker:dind` starter inne i `gvx`:

- `dockerd` i gjesten oppretter broen `docker0` (`172.17.0.1/16`), kobler virtuelle `veth`-par til nøstede containere, og programmerer `NAT`- (`DOCKER`, `POSTROUTING`) og `FILTER`-kjeder med `addrtype`- og `conntrack`-treff inne i `gvx` sin `netstack` i brukerrom.
- Ved å sende `-p unix:~/.gvx/docker.sock:2375` bindes et Unix-domenesocket på verten som kun eieren har tilgang til (modus `0600`), og tilkoblinger videresendes direkte til port `2375` på `dockerd` inne i sandkassen.
- Ved å sende `--auto-publish` bindes hver `docker run -p`- og `docker compose`-port dynamisk til verten `127.0.0.1:<port>` under vertslåsing (porten `2375` holdes privat). Hvis du foretrekker null loopback-bindinger etter oppstart, utelat `--auto-publish` og forhåndsdeklarer statiske portområder, for eksempel `-p 127.0.0.1:9000-9019:9000-9019`. Bak en bedriftsproxy som inspiserer TLS, legg til `--host-ca-certs` slik at `dockerd` stoler på vertens rot-CA-er.

---

## Sammenligning med eksisterende containerverktøy

| Egenskap / begrensning                                       | Standard Docker (`dockerd`)  | Rootless Docker / Podman  | Kaniko / Buildah (unprivilegert) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------- | :---------------------------------- |
| **Krever vert-`root` eller `sudo`**                          | Ja                           | Nei                       | Nei                              | **Nei**                             |
| **Fungerer med `PR_SET_NO_NEW_PRIVS=1`**                     | Nei                          | Nei (`newuidmap` feiler)  | Delvis                           | **Ja**                              |
| **Fungerer når `unshare(CLONE_NEWUSER)` er blokkert (`EPERM`)** | Ikke aktuelt              | Nei                       | Buildah: Nei / Kaniko: Ja        | **Ja**                              |
| **Fungerer uten `/dev/fuse`**                                | Ja (bruker kjerne-`overlay2`) | Kun via treg `vfs`-kopiering | Ja                           | **Ja (`overlayfs` på `ext4lite`)**  |
| **Støtter `docker build` (BuildKit)**                        | Ja                           | Ja (hvis `userns` er tillatt) | Kun bygging av images (ingen kjøretid) | **Ja**                  |
| **Støtter `docker run` og `docker compose up`**              | Ja                           | Ja (hvis `userns` er tillatt) | **Nei**                      | **Ja**                              |
| **Kjører på Windows og macOS uten Linux-VM**                 | Nei (krever WSL2 / VM)       | Nei (krever Linux-VM)     | Nei                              | **Ja (`whpx`, `hvf`, `systrap`)**   |

---

## Eksakte krav til vertskjernen på Linux

`gvx` krever null forhøyede kapabiliteter (`CapEff: 0000000000000000`) og null brukernavnrom, og støtter både 4 KiB- og 16 KiB-vertssider på `linux/amd64` og `linux/arm64`. På en Linux-vert er `rungvx` avhengig av kun tre standard unprivilegerte kjerneprimitiver:

1. **`ptrace(PTRACE_ATTACH)` på sin egen barnetråd én gang under initialisering**: `systrap` starter en lokal stubb-hjelpertråd ved oppstart, kobler seg til den for å initialisere den delte minnekonteksten, og kobler seg fra. Hvis verten setter `kernel.yama.ptrace_scope = 3` (som deaktiverer all `ptrace` systemomfattende) eller blokkerer `ptrace` i et ytre seccomp-filter, kan ikke `systrap`-initialiseringen fullføres. (Med `yama.ptrace_scope = 1`, standard på Ubuntu og Debian, fungerer `gvx` fordi sporing fra forelder til barn er tillatt.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Brukes til å fange gjestens systemkall fra stubb-tråder i containeren. Som beskrevet i [del 3 av denne serien](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), fungerer `gvx` både når `SECCOMP_FILTER_FLAG_NEW_LISTENER` er tilgjengelig og når den returnerer `EBUSY` inne i en nøstet sandkasse.
3. **`mmap(..., PROT_EXEC, ...)`**: Brukes til å mappe ELF-segmenter for gjesten og `systrap`-trampolinen for delt minne.

---

## Ende-til-ende-eksempel: Bygge og teste en multicontainer-app uten root

Følgende skript kjører et fullstendig `docker build` og en integrasjonstest med to containere (`redis` + applikasjonscontainer) i en unprivilegert brukerøkt:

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

# Bygg image med overlayfs på ext4lite
docker build -t demo-ping:latest .

# Opprett et bro-nettverk, start Redis og verifiser tilkobling mellom containere
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Utdata: PONG

# Rydd opp i arbeidscontainere og stopp sandkassen
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Videre lesning i denne serien

1. **[gvx: Kjøring av Linux-containere, Docker og Kubernetes i én unprivilegert prosess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Arkitekturoversikt over `gvx`, dens plattformuavhengige kjøremotorer (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) og `netstack`.
2. **[Kjøre Docker, docker build og docker compose uten root eller brukernavnrom](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (dette innlegget)
3. **[Kjøre Docker-in-Docker inne i gVisor og nøstede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hvordan `gvx` løser `modprobe`, `iptables-nft`, `overlay2` på `gofer` og nøstet `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) inne i `gVisor` (`runsc`).
4. **[Raske isolerte Docker-miljøer for RL-rollouts av AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalering av parallelle `SWE-bench`- og RL-rollout-miljøer med tilbakestilling av copy-on-write-`.ext4`-volumer på 100 millisekunder.
