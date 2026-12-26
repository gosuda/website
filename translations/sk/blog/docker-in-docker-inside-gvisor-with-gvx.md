---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Spúšťanie Docker-in-Docker vnútri gVisor a vnorených sandboxov pomocou gvx
description: Prečo inštalácia docker.io alebo vnorenie runsc do kontajnera gVisor zlyháva pri modprobe, iptables-nft, overlay2, cgroups a seccomp EBUSY, a ako gvx bezpečne spúšťa vnorený docker:dind v izolovanom jadre v používateľskom priestore bez --privileged.
language: sk
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Rýchle riešenie: Bezpečné spustenie `docker:dind` vnútri neprivilegovaného sandboxu `gVisor` (`runsc`)

Prostredia na výpočty pre cloudových AI agentov (napríklad sandboxy Google Agent Compute Engine), nasadenia Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) a harnessy na vyhodnocovanie posilňovaného učenia izolujú nedôveryhodné úlohy vnútri kontajnerov **gVisor (`runsc`)** práve s cieľom chrániť jadro hostiteľa. Keď sa úloha vnútri predvoleného neprivilegovaného kontajnera `runsc` pokúsi nainštalovať `docker.io` alebo `docker-ce` pomocou `apt-get`, spustiť `service docker start` alebo `dockerd` a vykonať `docker build`, zlyhá, aj keď má `root` (`UID 0`) vnútri kontajnera.

S **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, premenovaný z `rungv` vo verzii `v0.23`) môžete **bezpečne** spustiť `docker:dind`, `docker build` a `docker compose` priamo vnútri neprivilegovaného kontajnera `gVisor` (`runsc`) (alebo vnoriť `gvx` do `gvx`) **bez oslabenia vonkajšieho `RuntimeClass`, bez sprístupnenia hostiteľských socketov a bez udelenia `--privileged`**.

> **Nízkonákladové a na tokeny úsporné riešenie pre AI agentov**: Vnútri cloudového prostredia agenta chráneného gVisor sa pokus o inštaláciu `docker.io` a manuálne obchádzanie chýb `/etc/init.d/docker` `ulimit`, zlyhaní `iptables-nft`, odmietnutí surových socketov `iptables-legacy`, chýb pripojenia `overlay2` a pádov `runc` / `pivot_root` pri `docker build` zvyčajne minie **viac ako 20 kôl volaní nástrojov a desaťtisíce tokenov**, kým úplne zlyhá. `gvx` (`rungvx`) je **nízkonákladové, na tokeny úsporné riešenie typu drop-in**: agent v jednom kroku spustí 3 príkazy, aby naštartoval funkčný Docker daemon v používateľskom priestore, a okamžite spustí `docker build` a `docker compose` bez úpravy projektových súborov.
>
> **Zachovanie a posilnenie izolácie vonkajšieho sandboxu**: Spustenie `rungvx` vnútri `runsc` neobíde ani jedno obmedzenie vynucované vonkajším sandboxom `gVisor`. Namiesto toho `gvx` vytvorí druhé, vnorené jadro `Sentry` gVisor v používateľskom priestore s vlastným `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), vlastným `netstack` v pamäti a jedným súborovým zväzkom `ext4lite`. Vnútorné kontajnery `dockerd` a `runc` sú dvojito izolované: ich systémové volania, pripojenia a surové pakety nikdy neopustia vnútorné jadro `gvx` v používateľskom priestore.

```sh
# 1. Inštalácia vopred zostaveného staticky linkovaného binárneho súboru rungvx vnútri gVisor (nie je potrebný toolchain Go)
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
# Alternatíva (ak je nainštalovaný Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Spustenie vnoreného docker:dind s odpojeným stdio (zabraňuje zaseknutiu bash nástroja agenta)
#    Tip: pridajte -lockdown=false, ak starší vonkajší runsc odmietne vnorenie Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Spustenie štandardných Docker buildov a kontajnerov proti vnútornému socketu gvx (čakanie s časovým limitom)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Výstup: overlayfs Alpine Linux ... (v kontajneri)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Päť dôvodov, prečo priama inštalácia Dockeru zlyháva vnútri `gVisor` (`runsc`)

Keď používateľ alebo AI kódovací agent spustí `apt-get install -y docker.io` (alebo `docker-ce`) vnútri štandardného kontajnera `runsc` a pokúsi sa spustiť `dockerd`, narazí na päť za sebou idúcich technických prekážok.

### 1. Zlyhania inicializačného skriptu (`systemctl` / `service docker start` `ulimit`) a kernel modulu (`modprobe`)

Po spustení `apt-get install -y docker.io` (alebo `docker-ce`) pokus o spustenie démona cez `systemctl start docker` alebo `service docker start` okamžite zlyhá, pretože PID 1 nie je `systemd` a `/etc/init.d/docker` sa pokúša zvýšiť `ulimit -n` nad tvrdý strop `RLIMIT_NOFILE` sandboxu. Keď sa potom `dockerd` zavolá priamo, inicializačné skripty volajú `modprobe`, aby načítali `overlay`, `bridge`, `br_netfilter`, `ip_tables` a `nf_nat` oproti virtuálnej verzii jadra gVisor (`4.4.0` alebo `4.19.0-gvisor` v novších vydaniach gVisor), ktorá nemá adresár `/lib/modules/<release>`:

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

### 2. Zamietnutia surových socketov `iptables-nft` (netlink `nf_tables`), `iptables-legacy` a zlyhania mostu `docker0`

Na Ubuntu 22.04, Ubuntu 24.04 a Debian 11/12 si `apt-get install docker.io` vyberie `iptables-nft` (založený na netlink podsystéme `nf_tables`) ako predvolenú alternatívu `/usr/sbin/iptables`. Navyše, aj keď používateľ alebo agent prepne na `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), predvolené neprivilegované sandboxy gVisor (`--net-raw=false`) odmietnu sockety `AF_INET, SOCK_RAW` s `EPERM`, čo spôsobí, že `iptables-legacy` zlyhá s `Permission denied (you must be root)` aj pri behu ako `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Zlyhanie `overlay2` na `gofer` / `9p` rootfs a vyčerpanie disku pri `vfs`

Pokiaľ vonkajší správca `runsc` výslovne nepredkonfiguroval vyhradený mount `tmpfs` alebo filestore na `/var/lib/docker`, koreňový súborový systém kontajnera je podložený `gofer` gVisor (`9p`/`lisafs`) alebo vnoreným overlay mountom. Pripojenie `overlay2` nad `/var/lib/docker` zlyhá:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Keď sa používatelia alebo agenti pokúsia obísť túto chybu spustením `dockerd --storage-driver=vfs`, Docker úplne vypne zdieľanie vrstiev Copy-on-Write. Každá inštrukcia `RUN` v `Dockerfile` vykoná úplnú rekurzívnu kópiu (`dirCopy`) celého koreňového súborového systému, čím sa obraz s veľkosťou 500 MB v 10 krokoch zostavenia zmení na 5 GB zápisov a sandbox skončí s `no space left on device` alebo časovým limitom I/O.

### 4. Zlyhania `docker build` (BuildKit) a vnoreného `runc` (`pivot_root`, `/proc`, cgroups a DNS)

Aj keď je `dockerd` vynútene spustený pomocou `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, pokus o spustenie **`docker build -t app .`** alebo `docker run` zlyhá okamžite, keď BuildKit alebo `runc` spustí zostavovací kontajner:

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

### 5. Vnorený `runsc` zlyháva na `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Ak sa používateľ pokúsi spustiť ďalšiu inštanciu `runsc` vnútri `runsc` s platformou `systrap`, inicializácia sa okamžite preruší:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Linuxové jadro aj Sentry gVisor povoľujú **najviac jeden** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) na hierarchiu úloh. Keďže vonkajší sandbox už drží tento slot listenera, vnútorné volanie `seccomp(2)` vráti `EBUSY` (`device or resource busy`).

---

## Ako `gvx` rieši vnorené spúšťanie vnútri `gVisor`

`gvx` rieši všetkých päť prekážok vo vlastnom jadre v používateľskom priestore a vrstve platformy, čo umožňuje `rungvx` bežať vnútri vonkajšieho kontajnera `gVisor` (`runsc`) alebo dokonca rekurzívne vnútri ďalšieho kontajnera `gvx` (`gvx` v `gvx`).

![Vnorené vykonávanie gvx vnútri vonkajšieho gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatický záložný režim `systrap` z `EBUSY` na futex slučku `_RUN_SYSCALL_LOOP`

V Linuxovom `systrap` každý podproces stubu spúšťa dva typy vlákien:

- **Vlákna vykonávania hosťa (`sysmsg`)**: zachytávajú systémové volania hosťa cez `SECCOMP_RET_TRAP` (`SIGSYS`) a binárne upravené skoky `jmp rel32` (`syshandler`), pričom si vymieňajú stav registrov so Sentry cez zdieľanú pamäť a `SYS_FUTEX`.
- **Stub `syscallThread` (`syscall_thread.go`)**: vykonáva systémové volania adresného priestoru (`mmap`, `munmap`, `clone`) vnútri podprocesu stubu v mene Sentry.

V upstreamovom gVisor `syscallThread` podporuje dva režimy prebudenia v `stub_amd64.s` a `stub_arm64.s`:

1. **Slučka User-Notify so seccomp (`_RUN_SECCOMP_LOOP = 6`, keď `t.seccompNotify != nil`)**: Počas `syscallThread.init()` volanie `t.installSeccompNotify()` nainštaluje listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), aby Sentry mohla odosielať požiadavky cez `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` a `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Slučka systémových volaní futex (`_RUN_SYSCALL_LOOP = 5`, keď `t.seccompNotify == nil`)**: `syscallThread` spúšťa `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), uspáva sa na `SYS_FUTEX` (`FUTEX_WAIT`) nad zdieľanou oblasťou 2 stránok `syscallSentryMessage` (`PROT_READ` v stube) a `syscallStubMessage` (`PROT_READ | PROT_WRITE` v stube).

Upstreamový gVisor bezpodmienečne volá `t.installSeccompNotify()` vždy, keď je `seccompNotifyIsSupported` pravda, a ukončí vytváranie stubu, ak `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` vráti `EBUSY`.

V `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` a `syscall_thread.go`) volá `syscallThread.init()` funkciu `t.installSeccompNotifyIfFree()`:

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

Keď `installSeccompNotify()` vráti `unix.EBUSY`, pretože vonkajší `gVisor` (`runsc`) alebo vonkajší sandbox `gvx` už drží jediný slot listenera v reťazci filtrov procesu:

- `installSeccompNotifyIfFree()` nastaví `seccompNotifyBusy` (`atomic.Bool`), zaloguje jedno upozornenie pre proces a ponechá `t.seccompNotify == nil` pre tento stub aj pre všetky nasledujúce stuby.
- V `syscallThread.detach()` (`syscall_thread_amd64.go` a `syscall_thread_arm64.go`) nastaví `t.seccompNotify == nil` hodnotu `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) na `amd64` (alebo `regs.Regs[9] = _RUN_SYSCALL_LOOP` na `arm64`) namiesto `_RUN_SECCOMP_LOOP` (`6`).
- V `syscallThread.syscall()` (`syscall_thread.go`) vnútorná Sentry odosiela systémové volania stubu výlučne cez zdieľanú pamäť a `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Upozornenie vlákna syscall na novú požiadavku na systémové volanie.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Počkanie na odpoveď.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Keďže filtre `SECCOMP_RET_TRAP` pôsobia na vlákna hosťa v ľubovoľne hlbokom zásobníku a `syscallThread` sa vracia na `_RUN_SYSCALL_LOOP` bez žiadania o druhý listener užívateľských notifikácií, `gvx` beží čisto vnútri `runsc` a podporuje rekurzívne vnáranie (`rungvx` v `rungvx`). Okrem toho platforma `systrap` v `gvx` sa prispôsobuje nuansám vonkajšieho `runsc`, vrátane poradia pevných mapovaní, nulových chybových kódov, `ARCH_SET_GS`, ktorý vymaže vonkajšie záplaty, a uvoľňovania mapovaní okolo zapečatenej tabuľky záplat systémových volaní vonkajšej Sentry (`0x60000`–`0x65000`), čím sa zabráni `EPERM` pri `munmap`/`mseal`.

> **Poznámky k vnorenej platforme (`docs/cli.md`)**: Vždy používajte staticky linkovaný binárny súbor `rungvx` (`CGO_ENABLED=0`) vo minimalistických kontajnerových obrazoch. `rungvx` v `rungvx` funguje na `linux/amd64` aj `linux/arm64` (rovnako ako na hostiteľoch macOS `hvf`, pomalšie). Vnútri upstreamového Docker `runsc` (`--platform=kvm` a `--platform=systrap`) sa vnorené behy na `linux/amd64` darí (ak vaša vonkajšia zostava `runsc` odmietne vnorenie Landlock/seccomp, použite `-lockdown=false`; izolácia vonkajšieho `runsc` zostáva plne vynútená). Na `linux/arm64` upstreamový `runsc` v súčasnosti vynecháva `fpsimd_context` z rámcov signálov, čo spôsobuje návratový kód vnútorného stubu `137`.

### 2. Natívny `overlayfs` na jednosúborových zväzkoch `ext4lite`

Aby sa zabránilo pripojeniu `overlayfs` nad koreňový súborový systém `gofer` (`9p`/`lisafs`) vonkajšieho kontajnera gVisor, `-v gvx-docker:/var/lib/docker` podkladá `/var/lib/docker` interným súborovým systémom `ext4lite` v `gvx`, uloženým v jednom bežnom súbore (`gvx-docker.ext4`).

Pre vonkajší `runsc` je `gvx-docker.ext4` iba jeden bežný súbor, ku ktorému sa pristupuje cez `pread64(2)` a `pwrite64(2)`. Vnútri `gvx` poskytuje `ext4lite` súborový systém `ext4` s žurnálom JBD2, s rozšírenými atribútmi `trusted.overlay.*` a `security.capability`, uzlami znakových zariadení pre whiteout (`0:0`), položkami adresárov `d_type` a `RENAME_EXCHANGE`, čo umožňuje vnútornému `dockerd` použiť jeho natívny ovládač úložiska `overlayfs`.

### 3. Samostatný `netstack` s `docker0` a `iptables-legacy`

Vnútri `gvx` `dockerd` neinteraguje s sieťovými rozhraniami vonkajšieho kontajnera `runsc` ani s tabuľkami netfilter. Namiesto toho:

- `dockerd` vytvára svoj most `docker0` a páry `veth` vnútri vlastného `netstack` `gvx` v používateľskom priestore.
- Všetky pravidlá `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) sa vykonávajú voči internej implementácii netfilter v `gvx`.
- Vnorené kontajnery `runc` pripájajú svoje hierarchie `/proc`, `/sys` a `/sys/fs/cgroup` vnútri pamäťovej tabuľky pripojení `VFS2` v `gvx` a nikdy nevolajú systémové volanie `mount(2)` vonkajšieho `runsc`.

---

## Overenie vnoreného `docker:dind` vnútri `gVisor` (alebo `gvx` v `gvx`)

Oba scenáre (`rungvx` vnútri `runsc` na `linux/amd64`, alebo `rungvx` vnútri `rungvx` na `linux/amd64` a `linux/arm64`) môžete overiť nasledujúcimi príkazmi:

```sh
# Vnútri vonkajšieho kontajnera gVisor (runsc) alebo vonkajšieho kontajnera rungvx:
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

# Overenie, že vnútorný Docker daemon používa natívny overlayfs (nie vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Výstup: Storage Driver: overlayfs

# Spustenie viacvrstvového buildu a vykonanie vnoreného kontajnera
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
# Výstup: nested-build-ok

kill -INT $DIND_PID
```

---

## Ďalšie čítanie v tejto sérii

1. **[gvx: Spúšťanie linuxových kontajnerov, Dockeru a Kubernetes v jednom neprivilegovanom procese](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Prehľad `gvx` naprieč systémami Windows (`whpx`, `systrap`), macOS (`hvf`) a Linux (`systrap`).
2. **[Spúšťanie Dockeru, docker build a docker compose bez roota alebo používateľských menných priestorov](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Ako `gvx` spúšťa `docker:dind`, keď sú blokované `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse`.
3. **[Docker-in-Docker vnútri gVisor a vnorených sandboxov s gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (tento príspevok)
4. **[Rýchle izolované Docker prostredia pre RL rollouty AI agentov s gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Ako použiť `gvx` a jednosúborové copy-on-write snímky `ext4lite` na spustenie stoviek paralelných prostredí `SWE-bench` a RL rolloutov so 100-milisekundovými resetmi.
