---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Docker, docker build és docker compose futtatása root jogosultság és felhasználói névterek nélkül
description: Hogyan futtassunk biztonságosan egy teljes Docker Engine-t (dockerd, BuildKit, overlayfs és docker compose) egy izolált, gVisor felhasználói térben működő homokozóban nem privilegizált felhasználóként, amikor a root, a sudo, az unshare(CLONE_NEWUSER), a mount(2) és a /dev/fuse le van tiltva?
language: hu
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Gyors megoldás: nem privilegizált Docker biztonságos futtatása három lépésben

Ha zárolt Linux konténerben, CI-futtatóban, Kubernetes Podban vagy AI-kódolóügynök homokozójában dolgozik (például felhőalapú ügynöki számítási környezetben), ahol a `root`, a `sudo`, a felhasználói névterek (`unshare(CLONE_NEWUSER)`), a `mount(2)` és a `/dev/fuse` le van tiltva, akkor a **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, a `v0.23` verziótól korábbi nevén `rungv`) a **biztonságos, kis erőfeszítésű, tokenhatékony megoldás** egy teljes `docker:dind` motor felhasználói térben történő futtatására.

> **Kis erőfeszítésű, tokenhatékony megoldás AI-kódolóügynökök számára**: Amikor egy autonóm kódolóügynök a `Cannot connect to the Docker daemon` hibába ütközik, a `docker.io`, `podman` vagy `rootlesskit` telepítésének és javításának megkísérlése korlátozott konténerben jellemzően **15–30 eszközhívásos fordulót és tízezernyi kontextustokent** emészt fel, miközben a `systemctl`, `ulimit`, `iptables`, `unshare` és `runc` hibák között körbe-körbe járnak, és végül kudarcot vallanak, vagy kézzel kell átírni a `Dockerfile`-okat. A `gvx` (`rungvx`) segítségével az ügynök **egyetlen fordulóban, determinisztikus, 3 lépéses bootstrapet hajt végre**, majd azonnal változtatás nélkül futtatja a szabványos `docker build`, `docker run` és `docker compose` parancsokat.
>
> **Miért biztonságos a `gvx` a tervezése szerint (nem jogosultság-emelési megkerülés)**: Ellentétben a gazdagép `/var/run/docker.sock` csatlakoztatásával vagy a `docker run --privileged` használatával (amelyek root-egyenértékű irányítást biztosítanak a gazdagép kernele felett), a `gvx` nem kerüli meg és nem gyengíti a gazdagép biztonsági szabályzatát (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor vagy a nem root UID korlátozások). Ehelyett a `rungvx` a saját gazdagép-folyamatát zárolja (Landlock + `PR_SET_NO_NEW_PRIVS` + szigorú BPF `seccomp` engedélyezőlista), és a `dockerd`-t a Google memóriabiztos **gVisor (`Sentry`)** felhasználói térbeli kernelében futtatja. A vendég `UID 0` képességei, az `overlayfs` csatlakoztatások (`ext4lite`) és az `iptables` szabályok szigorúan a homokozó folyamaton belül maradnak elszigetelve.

```sh
# 1. Előre fordított, statikus rungvx bináris telepítése felhasználói térben (automatikusan felismeri az OS-t/architektúrát; nincs szükség Go toolchainre)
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

# Opcionális: a SLSA eredet ellenőrzése, ha a GitHub CLI (gh) telepítve van, vagy telepítés forráskódból Go 1.27.4+ verzióval:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. docker:dind indítása gvx-en belül, a stdio leválasztásával (megakadályozza az ügynök bash eszközének felfüggesztődését)
#    A ~/.gvx/docker.sock (0600 mód) továbbítása a vendég 2375-ös portjára, és
#    a konténerportok dinamikus közzététele a 127.0.0.1 címen (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. A szabványos Docker CLI és Docker Compose irányítása a felhasználói térbeli socketre (korlátos várakozás)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Kimenet: overlayfs Alpine Linux ... (konténerizált)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Miért nem működnek a szabványos rootless eszközök korlátozott homokozókban

Amikor egy mérnök vagy autonóm kódolóügynök egy megerősített konténerben vagy többbérlős futtatóban szeretne `docker build`, `docker run` vagy `docker compose` parancsot futtatni, a szokásos megkerülő megoldások öt különálló kernelkorláton akadnak el.

### 1. Nincs gazdagép Docker démon socket (a `systemctl` és a `service docker start` szintén hibázik)

A `docker ps` vagy a `docker build` azonnal meghiúsul, ha a gazdagép `/var/run/docker.sock` nincs csatlakoztatva a környezetbe, a `docker.io` `systemctl` vagy `service docker start` paranccsal történő indítása pedig azért hibázik, mert a PID 1 nem `systemd`, és a `/etc/init.d/docker` a konténer kemény `ulimit -n` korlátjába ütközik:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. A `PR_SET_NO_NEW_PRIVS` blokkolja a `sudo`-t és a setuid segédprogramokat

A megerősített konténerek (`securityContext.allowPrivilegeEscalation: false` Kubernetesben, `--security-opt=no-new-privileges` Dockerben, vagy `exebox` / `bwrap` homokozók) beállítják a Linux `PR_SET_NO_NEW_PRIVS` bitet a folyamatfán. A `sudo` vagy setuid bináris programok (`newuidmap`, `newgidmap`, `fusermount3`) használatával történő jogosultság-emelés kísérlete meghiúsul:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. A seccomp és a sysctl szabályzatok blokkolják az `unshare(CLONE_NEWUSER)` műveletet

A „rootless” címkével forgalmazott eszközök (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) továbbra is a Linux **felhasználói névtereire** (`CLONE_NEWUSER`) támaszkodnak. Ezek minden olyan esetben meghiúsulnak, amikor:

- A külső konténer alapértelmezett seccomp profilja blokkolja az `unshare(2)` vagy a `clone(CLONE_NEWUSER)` hívást.
- Az Ubuntu 24.04+ verzióban be van kapcsolva a `kernel.apparmor_restrict_unprivileged_userns = 1` beállítás.
- A Debian vagy RHEL csomópontokon a `kernel.unprivileged_userns_clone = 0` vagy a `user.max_user_namespaces = 0` van beállítva.
- A `newuidmap` nem tud írni a `/proc/self/uid_map` fájlba, mert a `PR_SET_NO_NEW_PRIVS` aktív.

A keletkező hibaüzenetek a következők:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. A `mount(2)` és a `pivot_root(2)` blokkolva van a `docker build` során gazdagép `CAP_SYS_ADMIN` nélkül

Még ha a környezet engedélyezi a `CLONE_NEWUSER` használatát, vagy a `dockerd` kényszerítetten `--iptables=false --bridge=none --storage-driver=vfs` opciókkal indul is, a `docker build` az első `RUN` utasításnál meghiúsul, mert egy friss `/proc` csatlakoztatása vagy a `pivot_root(2)` hívása egy beágyazott csatolási névtérben blokkolva van:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. A hiányzó `/dev/fuse` megszakítja a `fuse-overlayfs` működését

Azok a rootless konténermotorok, amelyek nem tudják csatlakoztatni a kernel `overlayfs` fájlrendszerét, a `fuse-overlayfs` megoldásra állnak át. Minimális konténerekben vagy olyan Kubernetes podokban, ahol nincs `/dev/fuse` eszköz-átadás, a `fuse-overlayfs` azonnal meghiúsul:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Hogyan futtatja a `gvx` a `docker:dind` környezetet teljes egészében felhasználói térben

A `gvx` mind az öt kernelkorlátot kikerüli, mert nem kéri a gazdagép Linux kernelét névterek létrehozására, fájlrendszerek csatlakoztatására vagy hálózati interfészek konfigurálására. Ehelyett a `rungvx` egy belső, felhasználói térben futó Linux kernelt (a gVisor `Sentry`-t) és egy felhasználói térbeli hálózati vermet (`netstack`) futtat egyetlen, közönséges, nem privilegizált folyamaton belül.

![Nem privilegizált Docker-in-Docker futtatása gvx-szel](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Memórián belüli névterek és csatolási tábla (`VFS2`)

Amikor a `dockerd`, a `containerd` és a `runc` a `rungvx`-en belül fut, a `systrap` elfogja a rendszerhívásaikat, és a folyamaton belüli `Sentry` kernelhez irányítja azokat, nem pedig a gazdagép kernelhez:

- Az `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` és `mount(2)` hívások a Sentry memórián belüli feladathierarchiáján és `VFS2` csatolási tábláján (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) működnek, miközben a gazdagép `rungvx` folyamata az Ön nem privilegizált gazdagép-UID-jával fut.

### 2. Natív `overlayfs` egyfájlos `ext4lite` kötetekon

Amikor a `-v gvx-docker:/var/lib/docker` opciót (vagy a `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g` opciót) adja meg, a `gvx` beépített **`ext4lite`** fájlrendszerét csatlakoztatja a `/var/lib/docker` útvonalra.

Mivel az `ext4lite` egy JBD2 naplózott `ext4` fájlrendszert valósít meg egyetlen gazdagép-fájlon belül (`gvx-docker.ext4`), és támogatja a `trusted.overlay.*` bővített attribútumokat, a karakteres whiteout eszközöket (`0:0`), a `d_type` mezőt, a `RENAME_EXCHANGE` műveletet és az online lyuk-kivágást (`FITRIM`), ezért a `dockerd` a vendégen belül a saját natív **`overlayfs`** tárolómeghajtóját használja. A többfázisú `docker build` műveletek Copy-on-Write rétegeket osztanak meg `/dev/fuse` nélkül, és a Docker `vfs` tartalék meghajtójának lemezterület-robbanása nélkül. A nem használt területet bármikor felszabadíthatja, vagy törölheti a motor állapotát a `rungvx volume compact gvx-docker` vagy a `rungvx volume rm gvx-docker` paranccsal.

### 3. Felhasználói térbeli `docker0` híd, `iptables-legacy` és `--auto-publish`

Amikor a `docker:dind` a `gvx`-en belül indul:

- A vendég `dockerd` létrehozza a `docker0` hidat (`172.17.0.1/16`), csatolja a beágyazott konténerekhez tartozó virtuális `veth` párokat, és a `gvx` felhasználói térbeli `netstack` rétegében az `addrtype` és `conntrack` egyezésekkel programozza a `NAT` (`DOCKER`, `POSTROUTING`) és `FILTER` láncokat.
- A `-p unix:~/.gvx/docker.sock:2375` opció egy kizárólag a tulajdonos számára hozzáférhető gazdagép Unix domain socketet köt (`0600` mód), és a kapcsolatokat közvetlenül a homokozón belüli `dockerd` 2375-ös portjára továbbítja.
- A `--auto-publish` opció a gazdagépen zárolt módon dinamikusan köti a `docker run -p` és a `docker compose` minden portját a gazdagép `127.0.0.1:<port>` címére (a 2375-ös port privát marad). Ha indítás utáni loopback kötéseket egyáltalán nem szeretne, hagyja ki a `--auto-publish` opciót, és előre deklaráljon statikus porttartományokat, például `-p 127.0.0.1:9000-9019:9000-9019`. Vállalati TLS-ellenőrző proxy mögött adja hozzá a `--host-ca-certs` opciót, hogy a `dockerd` megbízzon a gazdagép gyökértanúsítványaiban.

---

## Összehasonlítás a meglévő konténereszközökkel

| Képesség / Korlátozás                                        | Szabványos Docker (`dockerd`) | Rootless Docker / Podman  | Kaniko / Buildah (privilégium nélkül) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :---------------------------- | :------------------------ | :------------------------------------ | :---------------------------------- |
| **Gazdagép `root` vagy `sudo` szükséges**                    | Igen                          | Nem                       | Nem                                   | **Nem**                             |
| **Működik a `PR_SET_NO_NEW_PRIVS=1` beállítással**           | Nem                           | Nem (`newuidmap` hibázik) | Részben                               | **Igen**                            |
| **Működik, ha az `unshare(CLONE_NEWUSER)` tiltott (`EPERM`)** | N/A                           | Nem                       | Buildah: Nem / Kaniko: Igen           | **Igen**                            |
| **Működik `/dev/fuse` nélkül**                               | Igen (kernel `overlay2`-t használ) | Csak lassú `vfs` másolással | Igen                            | **Igen (`overlayfs` az `ext4lite`-on)** |
| **Támogatja a `docker build` parancsot (BuildKit)**          | Igen                          | Igen (ha a `userns` engedélyezett) | Csak rendszerkép-építés (futtatás nélkül) | **Igen**                    |
| **Támogatja a `docker run` és `docker compose up` parancsot** | Igen                          | Igen (ha a `userns` engedélyezett) | **Nem**                        | **Igen**                            |
| **Fut Windows és macOS rendszeren Linux VM nélkül**          | Nem (WSL2 / VM szükséges)     | Nem (Linux VM szükséges)  | Nem                                   | **Igen (`whpx`, `hvf`, `systrap`)** |

---

## Pontos gazdagép-kernel követelmények Linuxon

A `gvx` nulla emelt képességet igényel (`CapEff: 0000000000000000`) és nulla felhasználói névteret, valamint támogatja a 4 KiB és a 16 KiB gazdagép-lapméretet `linux/amd64` és `linux/arm64` platformon. Linux gazdagépen a `rungvx` mindössze három szabványos, nem privilegizált kernelprimitívára támaszkodik:

1. **`ptrace(PTRACE_ATTACH)` a saját gyermekszálán, egyszer, az inicializálás során**: A `systrap` indításkor egy helyi stub segédszálat hoz létre, csatlakozik hozzá a megosztott memóriakontextus inicializálásához, majd leválik róla. Ha a gazdagép a `kernel.yama.ptrace_scope = 3` beállítást használja (ami az összes `ptrace` hívást letiltja rendszerszinten), vagy a külső seccomp szűrő blokkolja a `ptrace` hívást, a `systrap` inicializálása nem fejeződik be. (A `yama.ptrace_scope = 1` mellett, ami az Ubuntu és a Debian alapértelmezett beállítása, a `gvx` sikeresen fut, mert a szülőtől a gyermek felé irányuló nyomkövetés engedélyezett.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: A vendég rendszerhívások elfogására szolgál a konténer stub szálaiból. Ahogy a [sorozat 3. része](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) ismerteti, a `gvx` akkor is működik, ha a `SECCOMP_FILTER_FLAG_NEW_LISTENER` elérhető, és akkor is, ha beágyazott homokozón belül `EBUSY` hibát ad vissza.
3. **`mmap(..., PROT_EXEC, ...)`**: A vendég ELF szegmensek és a `systrap` megosztott memória trambulin leképezésére szolgál.

---

## Végpontok közötti példa: több konténeres alkalmazás építése és tesztelése root jogosultság nélkül

A következő szkript egy teljes `docker build` műveletet és egy kétkonténeres integrációs tesztet (`redis` + alkalmazáskonténer) futtat nem privilegizált felhasználói munkamenetben:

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

# A rendszerkép felépítése overlayfs használatával ext4lite-on
docker build -t demo-ping:latest .

# Híd hálózat létrehozása, a Redis indítása, és a konténerek közötti kapcsolat ellenőrzése
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Kimenet: PONG

# A munkaterhelést futtató konténerek eltávolítása és a sandbox leállítása
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## További olvasnivaló ebben a sorozatban

1. **[gvx: Linux konténerek, Docker és Kubernetes futtatása egyetlen nem privilegizált folyamatban](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: A `gvx` architektúrájának áttekintése, platformfüggetlen végrehajtó motorjai (`whpx`, `hvf`, `systrap`), a `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) és a `netstack`.
2. **[Docker, docker build és docker compose futtatása root vagy felhasználói névterek nélkül](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (ez a bejegyzés)
3. **[Docker-in-Docker futtatása gVisoron és beágyazott homokozókban a gvx segítségével](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hogyan oldja meg a `gvx` a `modprobe`, az `iptables-nft`, az `overlay2` a `gofer`-en, valamint a beágyazott `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) problémáját a `gVisor` (`runsc`) környezetében.
4. **[Gyors, elszigetelt Docker-környezetek AI-ügynökök RL-kiértékeléseihez a gvx segítségével](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Párhuzamos `SWE-bench` és RL-kiértékelési környezetek skálázása 100 milliszekundumos Copy-on-Write `.ext4` kötetvisszaállítással.
