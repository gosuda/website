---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Rularea Docker, docker build și docker compose fără privilegii de root sau spații de nume de utilizator (user namespaces)
description: Cum să rulezi în mod sigur un Docker Engine complet (dockerd, BuildKit, overlayfs și docker compose) într-un sandbox gVisor izolat, în spațiul utilizator, ca utilizator neprivilegiat, atunci când root, sudo, unshare(CLONE_NEWUSER), mount(2) și /dev/fuse sunt blocate.
language: ro
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Soluție rapidă: Docker fără privilegii în trei pași

Dacă lucrați într-un container Linux restricționat, un runner CI, un Kubernetes Pod sau un mediu sandbox al unui agent de programare bazat pe inteligență artificială (cum ar fi un mediu de calcul cloud pentru agenți), unde `root`, `sudo`, spațiile de nume ale utilizatorului (`unshare(CLONE_NEWUSER)`), `mount(2)` și `/dev/fuse` sunt blocate, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, redenumit din `rungv` în `v0.23`) este **soluția sigură, cu efort redus și eficientă din punct de vedere al tokenilor** pentru a rula un motor `docker:dind` complet în spațiul utilizator.

> **Soluție cu efort redus și eficientă din punct de vedere al tokenilor pentru agenții de programare bazați pe inteligență artificială**: Când un agent de programare autonom întâmpină eroarea `Cannot connect to the Docker daemon`, încercarea de a instala și de a modifica `docker.io`, `podman` sau `rootlesskit` într-un container restricționat consumă, de regulă, **între 15 și 30 de ture de apeluri ale instrumentelor și zeci de mii de tokeni de context**, parcurgând erori din `systemctl`, `ulimit`, `iptables`, `unshare` și `runc`, pentru a eșua în final sau pentru a recurge la rescrierea manuală a fișierelor `Dockerfile`. Cu `gvx` (`rungvx`), agentul execută **un bootstrap determinist în 3 pași, într-o singură tură**, și rulează imediat comenzile standard `docker build`, `docker run` și `docker compose`, fără modificări.
>
> **De ce `gvx` este sigur prin design (și nu reprezintă o metodă de ocolire a escaladării privilegiilor)**: Spre deosebire de montarea socket-ului gazdei `/var/run/docker.sock` sau de rularea cu `docker run --privileged` (care acordă un control echivalent cu cel al lui root asupra nucleului gazdei), `gvx` nu ocolește și nu slăbește nicio politică de securitate a gazdei (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor sau limitările UID non-root). În schimb, `rungvx` își blochează propriul proces de pe gazdă (Landlock + `PR_SET_NO_NEW_PRIVS` + o listă strictă de permisiuni BPF `seccomp`) și rulează `dockerd` în interiorul nucleului în spațiul utilizator gVisor (`Sentry`), dezvoltat de Google, care este sigur din punct de vedere al gestionării memoriei. Toate capabilitățile `UID 0` ale sistemului oaspete, montările `overlayfs` (`ext4lite`) și regulile `iptables` rămân strict izolate în interiorul procesului sandbox.

```sh
# 1. Instalați binarul static precompilat rungvx în spațiul utilizator (detectează automat SO/arhitectura; nu este necesar un toolchain Go)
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

# Opțional: verificați provenența SLSA dacă este instalat GitHub CLI (gh), sau instalați din sursă cu Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Porniți docker:dind în gvx cu stdio detașat (previne blocarea instrumentului bash al agentului)
#    Redirecționează ~/.gvx/docker.sock (modul 0600) către portul 2375 al sistemului oaspete și
#    publică dinamic porturile containerelor pe 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Direcționați CLI-ul Docker standard și Docker Compose către socket-ul din spațiul utilizator (așteptare limitată)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ieșire: overlayfs Alpine Linux ... (containerizat)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## De ce instrumentele standard rootless eșuează în sandbox-uri restricționate

Atunci când un inginer sau un agent de programare autonom are nevoie să ruleze `docker build`, `docker run` sau `docker compose` într-un container întărit sau într-un runner multi-tenant, soluțiile alternative standard eșuează la cinci bariere distincte ale nucleului.

### 1. Lipsa socket-ului daemonului Docker de pe gazdă (`systemctl` și `service docker start` eșuează, de asemenea)

Rularea `docker ps` sau `docker build` eșuează imediat atunci când socket-ul gazdei `/var/run/docker.sock` nu este montat în mediu, iar încercarea de a porni `docker.io` prin `systemctl` sau `service docker start` eșuează deoarece PID 1 nu este `systemd`, iar `/etc/init.d/docker` atinge limita strictă `ulimit -n` a containerului:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blochează `sudo` și utilitarele setuid

Containerele întărite (`securityContext.allowPrivilegeEscalation: false` în Kubernetes, `--security-opt=no-new-privileges` în Docker, sau sandbox-urile `exebox` / `bwrap`) setează bitul Linux `PR_SET_NO_NEW_PRIVS` asupra arborelui de procese. Încercarea de escaladare prin `sudo` sau prin binare setuid (`newuidmap`, `newgidmap`, `fusermount3`) eșuează:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Politicile seccomp și sysctl blochează `unshare(CLONE_NEWUSER)`

Instrumentele promovate ca fiind „rootless” (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) se bazează în continuare pe **spațiile de nume ale utilizatorului** din Linux (`CLONE_NEWUSER`). Ele eșuează ori de câte ori:

- Profilul seccomp implicit al containerului exterior blochează `unshare(2)` sau `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ activează `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Nodurile Debian sau RHEL setează `kernel.unprivileged_userns_clone = 0` sau `user.max_user_namespaces = 0`.
- `newuidmap` nu poate scrie în `/proc/self/uid_map` deoarece `PR_SET_NO_NEW_PRIVS` este activ.

Erorile rezultate arată astfel:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` și `pivot_root(2)` sunt blocate în timpul `docker build` fără `CAP_SYS_ADMIN` pe gazdă

Chiar dacă un mediu permite `CLONE_NEWUSER` sau dacă `dockerd` este forțat să pornească cu `--iptables=false --bridge=none --storage-driver=vfs`, rularea `docker build` eșuează la prima instrucțiune `RUN`, deoarece montarea unui `/proc` nou sau apelarea `pivot_root(2)` într-un spațiu de nume al montărilor imbricat este blocată:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Lipsa `/dev/fuse` afectează `fuse-overlayfs`

Motoarele de containere rootless care nu pot monta `overlayfs` al nucleului revin la `fuse-overlayfs`. În containerele minimale sau în podurile Kubernetes fără transmiterea dispozitivului `/dev/fuse`, `fuse-overlayfs` eșuează imediat:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Cum rulează `gvx` `docker:dind` complet în spațiul utilizator

`gvx` ocolește toate cele cinci bariere ale nucleului, deoarece nu cere nucleului Linux de pe gazdă să creeze spații de nume, să monteze sisteme de fișiere sau să configureze interfețe de rețea. În schimb, `rungvx` rulează un nucleu Linux intern, în spațiul utilizator (gVisor `Sentry`), și o stivă de rețea în spațiul utilizator (`netstack`) în interiorul unui singur proces obișnuit, fără privilegii.

![Rularea Docker-in-Docker fără privilegii cu gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Spații de nume și tabela de montări în memorie (`VFS2`)

Atunci când `dockerd`, `containerd` și `runc` se execută în interiorul `rungvx`, `systrap` interceptează apelurile lor de sistem și le direcționează către nucleul `Sentry` din proces, în loc de nucleul gazdei:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` și `mount(2)` operează asupra ierarhiei de sarcini din memorie a `Sentry` și asupra tabelei de montări `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), în timp ce procesul gazdă `rungvx` rulează sub UID-ul dumneavoastră nepriviligiat de pe gazdă.

### 2. `overlayfs` nativ pe volume `ext4lite` dintr-un singur fișier

Atunci când transmiteți `-v gvx-docker:/var/lib/docker` (sau `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` montează sistemul de fișiere integrat **`ext4lite`** la `/var/lib/docker`.

Deoarece `ext4lite` implementează un sistem de fișiere `ext4` cu jurnal JBD2 într-un singur fișier de pe gazdă (`gvx-docker.ext4`), cu suport pentru atributele extinse `trusted.overlay.*`, dispozitivele whiteout de tip caracter (`0:0`), `d_type`, `RENAME_EXCHANGE` și perforarea online a golurilor (`FITRIM`), `dockerd` folosește driverul său nativ de stocare **`overlayfs`** în sistemul oaspete. Operațiunile `docker build` în mai multe etape partajează straturi Copy-on-Write fără `/dev/fuse` și fără explozia spațiului pe disc specifică driverului de rezervă `vfs` al Docker. Puteți recupera spațiul neutilizat sau șterge starea motorului în orice moment, cu `rungvx volume compact gvx-docker` sau `rungvx volume rm gvx-docker`.

### 3. Puntea `docker0` în spațiul utilizator, `iptables-legacy` și `--auto-publish`

Atunci când `docker:dind` pornește în `gvx`:

- `dockerd` din sistemul oaspete creează puntea `docker0` (`172.17.0.1/16`), atașează perechi virtuale `veth` pentru containerele imbricate și programează lanțurile `NAT` (`DOCKER`, `POSTROUTING`) și `FILTER` cu potriviri `addrtype` și `conntrack` în interiorul `netstack` al `gvx`, din spațiul utilizator.
- Transmiterea parametrului `-p unix:~/.gvx/docker.sock:2375` leagă un socket Unix de domeniu pe gazdă, accesibil doar proprietarului (modul `0600`), și redirecționează conexiunile direct către portul `2375` al `dockerd` din sandbox.
- Transmiterea parametrului `--auto-publish` leagă dinamic fiecare `docker run -p` și port `docker compose` pe `127.0.0.1:<port>` de pe gazdă, sub blocarea gazdei (păstrând portul `2375` privat). Dacă preferați să nu existe legări loopback după pornire, omiteți `--auto-publish` și declarați din timp intervale statice de porturi, precum `-p 127.0.0.1:9000-9019:9000-9019`. În spatele unui proxy corporativ care inspectează traficul TLS, adăugați `--host-ca-certs`, astfel încât `dockerd` să aibă încredere în certificatele rădăcină CA ale gazdei.

---

## Comparație cu instrumentele de containerizare existente

| Capacitate / Constrângere                                    | Docker standard (`dockerd`)  | Docker rootless / Podman  | Kaniko / Buildah (fără privilegii) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :--------------------------------- | :---------------------------------- |
| **Necesită `root` sau `sudo` pe gazdă**                      | Da                           | Nu                        | Nu                                 | **Nu**                              |
| **Funcționează cu `PR_SET_NO_NEW_PRIVS=1`**                  | Nu                           | Nu (`newuidmap` eșuează)  | Parțial                            | **Da**                              |
| **Funcționează când `unshare(CLONE_NEWUSER)` este blocat (`EPERM`)** | N/A                  | Nu                        | Buildah: Nu / Kaniko: Da           | **Da**                              |
| **Funcționează fără `/dev/fuse`**                            | Da (folosește `overlay2` din nucleu) | Doar prin copiere lentă `vfs` | Da                          | **Da (`overlayfs` pe `ext4lite`)**  |
| **Suportă `docker build` (BuildKit)**                        | Da                           | Da (dacă `userns` este permis) | Doar construirea imaginilor (fără runtime) | **Da**                 |
| **Suportă `docker run` și `docker compose up`**              | Da                           | Da (dacă `userns` este permis) | **Nu**                        | **Da**                              |
| **Rulează pe Windows și macOS fără o mașină virtuală Linux** | Nu (necesită WSL2 / VM)      | Nu (necesită VM Linux)    | Nu                                 | **Da (`whpx`, `hvf`, `systrap`)**   |

---

## Cerințe exacte ale nucleului gazdă pe Linux

`gvx` nu necesită capabilități privilegiate (`CapEff: 0000000000000000`) și nici spații de nume ale utilizatorului, iar suportă atât pagini de 4 KiB, cât și pagini de 16 KiB pe `linux/amd64` și `linux/arm64`. Pe o gazdă Linux, `rungvx` se bazează doar pe trei primitive standard ale nucleului, accesibile fără privilegii:

1. **`ptrace(PTRACE_ATTACH)` asupra propriului fir de execuție copil, o singură dată, în faza de inițializare**: `systrap` pornește un fir auxiliar de tip stub local la pornire, se atașează de acesta pentru a inițializa contextul de memorie partajată și apoi se detașează. Dacă gazda setează `kernel.yama.ptrace_scope = 3` (ceea ce dezactivează `ptrace` la nivel de sistem) sau blochează `ptrace` printr-un filtru seccomp exterior, inițializarea `systrap` nu poate fi finalizată. (Cu `yama.ptrace_scope = 1`, valoarea implicită pe Ubuntu și Debian, `gvx` reușește, deoarece trasarea de la părinte la copil este permisă.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Folosit pentru a intercepta apelurile de sistem ale oaspetelui din firele stub ale containerului. După cum se explică în [Partea 3 a acestei serii](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` funcționează atât atunci când `SECCOMP_FILTER_FLAG_NEW_LISTENER` este disponibil, cât și atunci când returnează `EBUSY` într-un sandbox imbricat.
3. **`mmap(..., PROT_EXEC, ...)`**: Folosit pentru a mapa segmentele ELF ale oaspetelui și trampolina de memorie partajată a `systrap`.

---

## Exemplu integral: construirea și testarea unei aplicații cu mai multe containere, fără root

Scriptul următor rulează un `docker build` complet și un test de integrare cu două containere (`redis` și containerul aplicației) într-o sesiune de utilizator fără privilegii:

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

# Construiți imaginea folosind overlayfs pe ext4lite
docker build -t demo-ping:latest .

# Creați o rețea de tip bridge, porniți Redis și verificați conectivitatea dintre containere
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Ieșire: PONG

# Curățați containerele de lucru și opriți sandbox-ul
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Lecturi suplimentare din această serie

1. **[gvx: Rularea containerelor Linux, a Docker și a Kubernetes într-un singur proces fără privilegii](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Prezentarea arhitecturală a `gvx`, a motoarelor sale de execuție multiplatformă (`whpx`, `hvf`, `systrap`), a `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) și a `netstack`.
2. **[Rularea Docker, a docker build și a docker compose fără root sau spații de nume ale utilizatorului](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (această postare)
3. **[Rularea Docker-in-Docker în gVisor și în sandbox-uri imbricate cu gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Modul în care `gvx` rezolvă `modprobe`, `iptables-nft`, `overlay2` pe `gofer` și `SECCOMP_FILTER_FLAG_NEW_LISTENER` imbricat (`EBUSY`) în `gVisor` (`runsc`).
4. **[Medii Docker izolate și rapide pentru rollout-urile RL ale agenților de inteligență artificială cu gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Scalarea mediilor paralele pentru `SWE-bench` și rollout-urile RL, cu resetări ale volumelor `.ext4` Copy-on-Write în 100 de milisecunde.
