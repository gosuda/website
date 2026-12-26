---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Docker-in-Docker futtatása gVisor-on belül és Nested Sandboxokban gvx segítségével
description: Miért hiba a docker.io telepítése vagy a runsc beágyazása egy gVisor konténerbe a modprobe, iptables-nft, overlay2, cgroups és seccomp EBUSY hibák miatt, és hogyan futtatja a gvx biztonságosan a beágyazott docker:dind környezetet egy izolált felhasználói térbeli kernelen belül, a --privileged kapcsoló használata nélkül?
language: hu
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Gyors megoldás: a `docker:dind` biztonságos futtatása egy nem privilegizált `gVisor` (`runsc`) sandboxban

A felhőalapú AI-ügynök számítási környezetek (például a Google Agent Compute Engine sandboxai), a Kubernetes `agent-sandbox` telepítések (`RuntimeClass: gvisor`) és a megerősítéses tanulási kiértékelő keretrendszerek kifejezetten **gVisor (`runsc`)** konténerekbe zárják a nem megbízható munkaterheléseket, hogy megvédjék a gazdagép kernelét. Ha egy munkaterhelés egy alapértelmezett, nem privilegizált `runsc` konténeren belül megpróbálja telepíteni a `docker.io` vagy `docker-ce` csomagot `apt-get` segítségével, elindítani a `service docker start` parancsot vagy a `dockerd` démont, illetve futtatni a `docker build` parancsot, akkor a művelet meghiúsul, még akkor is, ha a konténerben `root` (`UID 0`) jogosultsággal rendelkezik.

A **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, a `v0.23` verziótól kezdve korábbi nevéről `rungv`-ről átnevezve) segítségével **biztonságosan** futtathatja a `docker:dind`, a `docker build` és a `docker compose` parancsokat közvetlenül egy nem privilegizált `gVisor` (`runsc`) konténeren belül (vagy egy `gvx`-et egy másik `gvx` belsejébe ágyazhat), **anélkül, hogy gyengítené a külső `RuntimeClass` beállításait, host socketeket tenne elérhetővé, vagy `--privileged` jogosultságot adna**.

> **Alacsony erőfeszítésű, tokenhatékony megoldás AI-ügynökök számára**: Egy gVisor-alapú felhőalapú ügynöki környezetben a `docker.io` telepítésének és a `/etc/init.d/docker` `ulimit` hibáinak, az `iptables-nft` hibáknak, az `iptables-legacy` raw socket tiltásainak, az `overlay2` csatolási hibáknak, valamint a `docker build` `runc` / `pivot_root` összeomlásainak kézi kikerülése jellemzően **20+ eszközhívásos kört és tízezernyi tokent** emészt fel, mielőtt teljesen meghiúsulna. A `gvx` (`rungvx`) egy **alacsony erőfeszítésű, tokenhatékony, közvetlenül behelyettesíthető megoldás**: az ügynök egyetlen körben 3 parancsot futtat, hogy egy működő, felhasználói térben futó Docker démont indítson, majd azonnal végrehajtja a `docker build` és `docker compose` parancsokat anélkül, hogy a projektfájlokat módosítaná.
>
> **A külső sandbox izolációjának megőrzése és erősítése**: A `rungvx` futtatása a `runsc`-en belül nem kerüli meg a külső `gVisor` sandbox egyetlen korlátozását sem. Ehelyett a `gvx` egy második, beágyazott, felhasználói térben működő gVisor `Sentry` kernelt hoz létre, saját `hostlockdown` mechanizmussal (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), saját memórián belüli `netstack` hálózattal és egyfájlos `ext4lite` kötettel. A belső `dockerd` és `runc` konténerek kettős sandboxban futnak: rendszerhívásaik, csatolásaik és nyers csomagjaik soha nem hagyják el a belső `gvx` felhasználói térbeli kernelt.

```sh
# 1. Előre lefordított, statikusan linkelt rungvx bináris telepítése gVisoron belül (nincs szükség Go toolchainre)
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
# Alternatíva (ha a Go 1.27.4+ telepítve van):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. A beágyazott docker:dind indítása leválasztott stdio-val (megakadályozza az ügynök bash eszközének beragadását)
#    Tipp: adja hozzá a -lockdown=false opciót, ha egy régebbi külső runsc elutasítja a beágyazott Landlock/seccomp halmozást.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Standard Docker buildek és konténerek futtatása a belső gvx socketen (korlátos várakozással)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Kimenet: overlayfs Alpine Linux ... (konténerizált)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Öt ok, amiért a közvetlen Docker-telepítés meghiúsul a `gVisor` (`runsc`) belsejében

Amikor egy felhasználó vagy egy AI-kódoló ügynök egy szabványos `runsc` konténerben futtatja az `apt-get install -y docker.io` (vagy `docker-ce`) parancsot, és megpróbálja elindítani a `dockerd` démont, öt egymást követő technikai akadályba ütközik.

### 1. Init szkript (`systemctl` / `service docker start` `ulimit`) és kernelmodul (`modprobe`) hibák

Az `apt-get install -y docker.io` (vagy `docker-ce`) futtatása után a démon `systemctl start docker` vagy `service docker start` paranccsal történő indítása azonnal meghiúsul, mert a PID 1 nem `systemd`, és a `/etc/init.d/docker` a `ulimit -n` értékét a sandbox `RLIMIT_NOFILE` felső korlátja fölé próbálja emelni. Amikor a `dockerd` ezután közvetlenül kerül meghívásra, az inicializáló szkriptek `modprobe` parancsot hívnak az `overlay`, `bridge`, `br_netfilter`, `ip_tables` és `nf_nat` modulok betöltésére, a gVisor virtuális kernelverziójához (`4.4.0`, vagy az újabb gVisor kiadásokon `4.19.0-gvisor`) igazodva, amelynek nincs `/lib/modules/<release>` könyvtára:

```text
A rendszer nem systemd init rendszerrel (PID 1) indult. Nem tud működni.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
level=warning msg="Running modprobe bridge br_netfilter failed with message: modprobe: WARNING: Module bridge not found in directory /lib/modules/4.4.0\nmodprobe: WARNING: Module br_netfilter not found in directory /lib/modules/4.4.0\n, error: exit status 1"
modprobe: FATAL: Module overlay not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module br_netfilter not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module ip_tables not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module nf_nat not found in directory /lib/modules/4.4.0
```

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` nyers socket tiltások és `docker0` híd hibák

Az Ubuntu 22.04, Ubuntu 24.04 és Debian 11/12 rendszereken az `apt-get install docker.io` alapértelmezetten az `iptables-nft` változatot (amelyet az `nf_tables` netlink alrendszer támogat) választja a `/usr/sbin/iptables` alternatívaként. Továbbá, még ha a felhasználó vagy az ügynök át is vált az `iptables-legacy` változatra (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), az alapértelmezett, nem privilegizált gVisor sandboxok (`--net-raw=false`) `EPERM` hibával elutasítják az `AF_INET, SOCK_RAW` socketeket, ami miatt az `iptables-legacy` a `Permission denied (you must be root)` hibaüzenettel hibázik, még `UID 0` felhasználóként futtatva is:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2` hiba `gofer` / `9p` rootfs esetén és `vfs` lemezkimerülés

Hacsak a külső `runsc` rendszergazda kifejezetten nem konfigurált egy dedikált `tmpfs` vagy filestore csatolást a `/var/lib/docker` útvonalon, a konténer rootfs a gVisor `gofer` (`9p`/`lisafs`) rendszerére vagy egy beágyazott overlay csatolásra épül. Az `overlay2` csatolása a `/var/lib/docker` fölé meghiúsul:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Amikor a felhasználók vagy az ügynökök a `dockerd --storage-driver=vfs` indításával próbálják megkerülni ezt a hibát, a Docker teljesen letiltja a Copy-on-Write rétegmegosztást. A `Dockerfile` minden `RUN` utasítása a teljes gyökérfájlrendszer rekurzív másolását (`dirCopy`) végzi el, ami egy 500 MB-os image-et 10 build lépésen át 5 GB írássá sokszoroz, és a sandbox `no space left on device` hibával vagy I/O időtúllépéssel leáll.

### 4. `docker build` (BuildKit) és beágyazott `runc` hibák (`pivot_root`, `/proc`, cgroupok és DNS)

Még ha a `dockerd` kényszerítve is indul a `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs` paranccsal, a **`docker build -t app .`** vagy `docker run` futtatása azonnal meghiúsul, amikor a BuildKit vagy a `runc` elindítja a build konténert:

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

### 5. A beágyazott `runsc` a `SECCOMP_FILTER_FLAG_NEW_LISTENER` hibával (`EBUSY`) meghiúsul

Ha a felhasználó egy másik `runsc` példányt próbál futtatni a `runsc`-en belül a `systrap` platformmal, az inicializálás azonnal megszakad:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Mind a Linux kernel, mind a gVisor Sentry legfeljebb **egy** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) figyelőt enged feladatonként a feladathierarchiában. Mivel a külső sandbox már birtokolja ezt a figyelői helyet, a belső `seccomp(2)` hívás `EBUSY` (`device or resource busy`) hibát ad vissza.

---

## Hogyan oldja meg a `gvx` a beágyazott végrehajtást a `gVisor` belsejében

A `gvx` mind az öt akadályt saját felhasználói térbeli kernelje és platformrétege segítségével kezeli, lehetővé téve, hogy a `rungvx` egy külső `gVisor` (`runsc`) konténeren belül, vagy akár rekurzívan egy másik `gvx` konténeren belül (`gvx` a `gvx`-ben) fusson.

![Beágyazott gvx végrehajtás külső gVisoron belül](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatikus `systrap` visszaesés az `EBUSY` hibától a `_RUN_SYSCALL_LOOP` futex ciklusig

A Linux `systrap` esetén minden stub alfolyamat kétféle szálat futtat:

- **Vendég végrehajtási szálak (`sysmsg`)**: A vendég rendszerhívásokat `SECCOMP_RET_TRAP` (`SIGSYS`) és binárisan patchelt `jmp rel32` trampolinok (`syshandler`) segítségével csapdába ejtik, és a regiszterállapotot megosztott memórián és `SYS_FUTEX` segítségével cserélik ki a Sentryvel.
- **Egy stub `syscallThread` (`syscall_thread.go`)**: A Sentry megbízásából a stub alfolyamaton belül végrehajtja a címtér-rendszerhívásokat (`mmap`, `munmap`, `clone`).

A szabványos gVisorban a `syscallThread` két ébresztési módot támogat a `stub_amd64.s` és `stub_arm64.s` fájlokban:

1. **Seccomp User-Notify ciklus (`_RUN_SECCOMP_LOOP = 6`, ha `t.seccompNotify != nil`)**: A `syscallThread.init()` során a `t.installSeccompNotify()` egy `SECCOMP_RET_USER_NOTIF` figyelőt telepít (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), hogy a Sentry az `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` és `ioctl(SECCOMP_IOCTL_NOTIF_RECV)` hívásokon keresztül küldhesse a kéréseket.
2. **Futex rendszerhívási ciklus (`_RUN_SYSCALL_LOOP = 5`, ha `t.seccompNotify == nil`)**: A `syscallThread` a `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`) függvényt futtatja, és a `SYS_FUTEX` (`FUTEX_WAIT`) hívásán alszik a megosztott, 2 lapos `syscallSentryMessage` (a stubban `PROT_READ`) és `syscallStubMessage` (a stubban `PROT_READ | PROT_WRITE`) területen.

A szabványos gVisor feltétel nélkül meghívja a `t.installSeccompNotify()` függvényt, amint a `seccompNotifyIsSupported` igaz, és leállítja a stub létrehozását, ha a `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` `EBUSY` hibát ad vissza.

A `gvx`-ben (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` és `syscall_thread.go`) a `syscallThread.init()` a `t.installSeccompNotifyIfFree()` függvényt hívja:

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

Amikor a `installSeccompNotify()` a `unix.EBUSY` értéket adja vissza, mert egy külső `gVisor` (`runsc`) vagy külső `gvx` sandbox már birtokolja a folyamat szűrőláncának egyetlen figyelői helyét:

- Az `installSeccompNotifyIfFree()` beállítja a `seccompNotifyBusy` (`atomic.Bool`) értéket, egyszer figyelmeztetést naplóz a folyamathoz, és a `t.seccompNotify == nil` állapotot hagyja az adott stubra és az összes későbbi stubra.
- A `syscallThread.detach()` függvényben (`syscall_thread_amd64.go` és `syscall_thread_arm64.go`) a `t.seccompNotify == nil` állapot `amd64` esetén a `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) értéket állítja be (illetve `arm64` esetén a `regs.Regs[9] = _RUN_SYSCALL_LOOP` értéket), a `_RUN_SECCOMP_LOOP` (`6`) helyett.
- A `syscallThread.syscall()` függvényben (`syscall_thread.go`) a belső Sentry a stub rendszerhívásokat kizárólag megosztott memórián és `SYS_FUTEX` segítségével továbbítja:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Értesítse a syscall szálat egy új syscall kérésről.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Várakozás a válaszra.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Mivel a `SECCOMP_RET_TRAP` szűrők a vendégszálakon tetszőlegesen mélyen egymásra halmozódhatnak, a `syscallThread` pedig a `_RUN_SYSCALL_LOOP` módra esik vissza anélkül, hogy egy második felhasználói értesítési figyelőt kérne, a `gvx` tisztán fut a `runsc` belsejében, és támogatja a rekurzív beágyazást (`rungvx` a `rungvx`-en belül). Emellett a `gvx` `systrap` platformja alkalmazkodik a külső `runsc` sajátosságaihoz, beleértve a rögzített leképezési sorrendet, a nulla hibakódokat, az `ARCH_SET_GS` által törölt külső patcheket, valamint a külső Sentry lezárt rendszerhívás-patchelési táblája (`0x60000`–`0x65000`) körüli leképezés-feloldást, elkerülve az `EPERM` hibát a `munmap`/`mseal` hívásoknál.

> **Beágyazott platform megjegyzések (`docs/cli.md`)**: Minimális konténer image-ekben mindig statikusan linkelt `rungvx` binárist használjon (`CGO_ENABLED=0`). A `rungvx` a `rungvx`-en belül mind a `linux/amd64`, mind a `linux/arm64` platformon működik (valamint macOS `hvf` gazdagépeken, lassabban). A szabványos Docker `runsc` belsejében (`--platform=kvm` és `--platform=systrap`) a `linux/amd64` beágyazott futtatások sikeresek (adja meg a `-lockdown=false` opciót, ha a külső `runsc` build elutasítja a belső Landlock/seccomp halmozást; a külső `runsc` izoláció továbbra is teljes mértékben érvényesül). A `linux/arm64` platformon a szabványos `runsc` jelenleg kihagyja az `fpsimd_context` elemet a jelkeretekből, ami a belső stub `137` kilépési kódot eredményezi.

### 2. Natív `overlayfs` egyfájlos `ext4lite` kötetekon

Annak elkerülésére, hogy az `overlayfs` a külső gVisor konténer `gofer` (`9p`/`lisafs`) gyökérfájlrendszerére kerüljön, a `-v gvx-docker:/var/lib/docker` a `/var/lib/docker` könyvtárat a `gvx` belső **`ext4lite`** fájlrendszerével támasztja alá, amelyet egyetlen szabályos fájlban (`gvx-docker.ext4`) tárol.

A külső `runsc` számára a `gvx-docker.ext4` csak egy szabályos fájl, amelyet a `pread64(2)` és `pwrite64(2)` hívásokon keresztül érnek el. A `gvx`-en belül az `ext4lite` JBD2 naplózott `ext4` fájlrendszert biztosít `trusted.overlay.*` és `security.capability` kiterjesztett attribútumokkal, karakteres eszköz whiteout csomópontokkal (`0:0`), `d_type` könyvtárbejegyzésekkel és `RENAME_EXCHANGE` művelettel, lehetővé téve, hogy a belső `dockerd` a saját natív `overlayfs` tárolóillesztőjét használja.

### 3. Önálló `netstack` a `docker0` és `iptables-legacy` támogatásával

A `gvx`-en belül a `dockerd` nem lép kapcsolatba a külső `runsc` konténer hálózati interfészeivel vagy netfilter táblázataival. Ehelyett:

- A `dockerd` a `docker0` hídját és a `veth` párokat a `gvx` saját felhasználói térbeli `netstack` rendszerében hozza létre.
- Minden `iptables-legacy` szabály (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) a `gvx` belső netfilter implementációján fut.
- A beágyazott `runc` konténerek a `/proc`, `/sys` és `/sys/fs/cgroup` hierarchiákat a `gvx` memórián belüli `VFS2` csatolási táblájában csatolják, soha nem hívva meg a külső `runsc` `mount(2)` rendszerhívását.

---

## A beágyazott `docker:dind` ellenőrzése a `gVisor` belsejében (vagy `gvx` a `gvx`-ben)

Mindkét forgatókönyvet (`rungvx` a `runsc`-en belül `linux/amd64` platformon, vagy `rungvx` a `rungvx`-en belül `linux/amd64` és `linux/arm64` platformon) az alábbi parancsokkal ellenőrizheti:

```sh
# Külső gVisor (runsc) konténeren vagy külső rungvx konténeren belül:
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

# Ellenőrizze, hogy a belső Docker démon natív overlayfs-t használ-e (nem vfs-t)
docker info --format 'Storage Driver: {{.Driver}}'
# Kimenet: Storage Driver: overlayfs

# Többrétegű build futtatása és beágyazott konténer végrehajtása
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
# Kimenet: nested-build-ok

kill -INT $DIND_PID
```

---

## További olvasnivaló ebben a sorozatban

1. **[gvx: Linux konténerek, Docker és Kubernetes futtatása egyetlen nem privilegizált folyamatban](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Áttekintés a `gvx`-ről Windowson (`whpx`, `systrap`), macOS-en (`hvf`) és Linuxon (`systrap`).
2. **[Docker, docker build és docker compose futtatása root jogosultság vagy felhasználói névterek nélkül](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hogyan futtatja a `gvx` a `docker:dind` szolgáltatást, ha a `root`, a `sudo`, az `unshare(CLONE_NEWUSER)`, a `mount(2)` és a `/dev/fuse` le van tiltva.
3. **[Docker-in-Docker futtatása gVisoron belül és beágyazott sandboxokban a gvx segítségével](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (ez a bejegyzés)
4. **[Gyors, izolált Docker környezetek AI-ügynökök RL rollout feladataihoz a gvx segítségével](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Hogyan használható a `gvx` és az egyfájlos `ext4lite` copy-on-write pillanatképek több százas párhuzamos `SWE-bench` és RL rollout környezetek futtatására 100 milliszekundumos visszaállítással.
