---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Docker-in-Docker Uitvoeren binnen gVisor en Geneste Sandboxes met gvx
description: Waarom het installeren van docker.io of het nesten van runsc binnen een gVisor-container mislukt door modprobe, iptables-nft, overlay2, cgroups en seccomp EBUSY, en hoe gvx nested docker:dind veilig binnen een geïsoleerde kernel in user space uitvoert zonder --privileged.
language: nl
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Snelle oplossing: veilig docker:dind uitvoeren binnen een niet-geprivilegieerde gVisor (`runsc`) sandbox

Cloud-AI-agentrekenomgevingen (zoals Google Agent Compute Engine-sandboxes), Kubernetes `agent-sandbox`-implementaties (`RuntimeClass: gvisor`) en evaluatieharnassen voor reinforcement learning isoleren onbetrouwbare workloads binnen **gVisor (`runsc`)**-containers, specifiek om de host-kernel te beschermen. Wanneer een workload binnen een standaard niet-geprivilegieerde `runsc`-container probeert `docker.io` of `docker-ce` te installeren via `apt-get`, `service docker start` of `dockerd` te starten en `docker build` uit te voeren, mislukt dit, zelfs wanneer het proces `root` (`UID 0`) is binnen de container.

Met **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, hernoemd van `rungv` in `v0.23`) kun je `docker:dind`, `docker build` en `docker compose` **veilig** direct uitvoeren binnen een niet-geprivilegieerde `gVisor` (`runsc`)-container (of `gvx` binnen `gvx` nesten) **zonder de outer `RuntimeClass` te verzwakken, host-sockets bloot te stellen of `--privileged` toe te kennen**.

> **Weinig inspanning, tokenefficiënte oplossing voor AI-agents**: Binnen een door gVisor ondersteunde cloud-agentomgeving kost het installeren van `docker.io` en het handmatig omzeilen van `/etc/init.d/docker` `ulimit`-fouten, `iptables-nft`-storingen, `iptables-legacy` raw-socket-weigeringen, `overlay2`-mountfouten en `docker build` `runc` / `pivot_root`-crashes doorgaans **meer dan 20 tool-call-beurten en tienduizenden tokens** voordat het volledig mislukt. `gvx` (`rungvx`) is een **weinig inspanning vergende, tokenefficiënte drop-in oplossing**: de agent voert 3 commando's in één beurt uit om een werkende Docker-daemon in user space te starten en voert onmiddellijk `docker build` en `docker compose` uit zonder projectbestanden te wijzigen.
>
> **Behoud en versterking van de outer sandbox-isolatie**: Het uitvoeren van `rungvx` binnen `runsc` omzeilt geen enkele beperking die door de outer `gVisor`-sandbox wordt afgedwongen. In plaats daarvan creëert `gvx` een tweede, geneste user-space `gVisor` `Sentry`-kernel met zijn eigen `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), zijn eigen in-memory `netstack` en een `ext4lite`-volume van één bestand. Interne `dockerd`- en `runc`-containers zijn dubbel gesandboxed: hun systeemaanroepen, mounts en ruwe pakketten verlaten nooit de interne user-space-kernel van `gvx`.

```sh
# 1. Installeer een vooraf gecompileerde, statisch gelinkte rungvx-binary binnen gVisor (geen Go-toolchain nodig)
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
# Alternatief (als Go 1.27.4+ is geïnstalleerd):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start geneste docker:dind met losgekoppelde stdio (voorkomt hangende bash-tools van de agent)
#    Tip: voeg -lockdown=false toe als een oudere outer runsc het stapelen van geneste Landlock/seccomp weigert.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Voer standaard Docker-builds en -containers uit tegen de interne gvx-socket (begrensde wachttijd)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Uitvoer: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Vijf redenen waarom directe Docker-installatie mislukt binnen `gVisor` (`runsc`)

Wanneer een gebruiker of AI-codeeragent `apt-get install -y docker.io` (of `docker-ce`) uitvoert binnen een standaard `runsc`-container en vervolgens probeert `dockerd` te starten, stuit dit op vijf opeenvolgende technische barrières.

### 1. Init-script (`systemctl` / `service docker start` `ulimit`) en kernelmodule (`modprobe`)-storingen

Na het uitvoeren van `apt-get install -y docker.io` (of `docker-ce`) mislukt het starten van de daemon via `systemctl start docker` of `service docker start` direct, omdat PID 1 geen `systemd` is en `/etc/init.d/docker` probeert `ulimit -n` te verhogen boven het harde `RLIMIT_NOFILE`-plafond van de sandbox. Wanneer `dockerd` vervolgens rechtstreeks wordt aangeroepen, roepen initialisatiescripts `modprobe` aan om `overlay`, `bridge`, `br_netfilter`, `ip_tables` en `nf_nat` te laden tegen de virtuele kernelversie van gVisor (`4.4.0`, of `4.19.0-gvisor` op nieuwere gVisor-releases). Die versie heeft geen `/lib/modules/<release>`-directory:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` raw-socket-weigeringen en `docker0`-bridgestoringen

Op Ubuntu 22.04, Ubuntu 24.04 en Debian 11/12 kiest `apt-get install docker.io` `iptables-nft` (ondersteund door het `nf_tables` netlink-subsysteem) als standaard `/usr/sbin/iptables`-alternatief. Zelfs wanneer de gebruiker of agent overschakelt naar `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), weigeren standaard niet-geprivilegieerde gVisor-sandboxes (`--net-raw=false`) `AF_INET, SOCK_RAW`-sockets met `EPERM`. Hierdoor mislukt `iptables-legacy` met `Permission denied (you must be root)`, zelfs wanneer het proces als `UID 0` draait:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2`-fout op `gofer`/`9p`-rootfs en `vfs`-schijfuitputting

Tenzij de beheerder van de outer `runsc` expliciet een dedicated `tmpfs`- of filestore-mount op `/var/lib/docker` heeft geconfigureerd, wordt de container-rootfs ondersteund door de `gofer` (`9p`/`lisafs`) van gVisor of door een geneste overlay-mount. Het mounten van `overlay2` bovenop `/var/lib/docker` mislukt:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Wanneer gebruikers of agents deze fout proberen te omzeilen door `dockerd --storage-driver=vfs` te starten, schakelt Docker het delen van Copy-on-Write-lagen volledig uit. Elke `RUN`-instructie in een `Dockerfile` voert een volledige recursieve kopie (`dirCopy`) uit van het gehele root-bestandssysteem. Hierdoor wordt een image van 500 MB over 10 build-stappen vermenigvuldigd tot 5 GB aan schrijfacties, wat de sandbox laat eindigen met `no space left on device` of een I/O-timeout.

### 4. `docker build` (BuildKit)- en geneste `runc`-fouten (`pivot_root`, `/proc`, cgroups en DNS)

Zelfs wanneer `dockerd` wordt geforceerd gestart met `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, mislukt het uitvoeren van **`docker build -t app .`** of `docker run` direct wanneer BuildKit of `runc` de build-container opstart:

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

### 5. Geneste `runsc` mislukt met `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Wanneer een gebruiker een andere `runsc`-instantie binnen `runsc` probeert uit te voeren met het `systrap`-platform, breekt de initialisatie direct af:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Zowel de Linux-kernel als de gVisor Sentry staan **maximaal één** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`)-listener per taakhiërarchie toe. Omdat de outer sandbox die listener-slot al bezet houdt, geeft de interne `seccomp(2)`-aanroep `EBUSY` terug (`device or resource busy`).

---

## Hoe `gvx` geneste uitvoering binnen `gVisor` oplost

`gvx` pakt alle vijf barrières aan binnen zijn eigen user-space-kernel en platformlaag, waardoor `rungvx` kan draaien binnen een outer `gVisor` (`runsc`)-container of zelfs recursief binnen een andere `gvx`-container (`gvx` in `gvx`).

![Genest gvx-gebruik binnen outer gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatische `systrap`-terugval van `EBUSY` naar de `_RUN_SYSCALL_LOOP` futex-lus

In Linux `systrap` voert elk stub-subproces twee soorten threads uit:

- **Guest-uitvoeringsthreads (`sysmsg`)**: Vangen guest-systeemaanroepen op via `SECCOMP_RET_TRAP` (`SIGSYS`) en binair gepatchte `jmp rel32`-trampolines (`syshandler`), en wisselen registerstatus uit met de Sentry via gedeeld geheugen en `SYS_FUTEX`.
- **Een stub-`syscallThread` (`syscall_thread.go`)**: Voert adresruimte-systeemaanroepen (`mmap`, `munmap`, `clone`) uit binnen het stub-subproces namens de Sentry.

In upstream gVisor ondersteunt `syscallThread` twee wake-up-modi in `stub_amd64.s` en `stub_arm64.s`:

1. **Seccomp User-Notify-lus (`_RUN_SECCOMP_LOOP = 6`, wanneer `t.seccompNotify != nil`)**: Tijdens `syscallThread.init()` installeert `t.installSeccompNotify()` een `SECCOMP_RET_USER_NOTIF`-listener (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), zodat de Sentry verzoeken kan verzenden via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` en `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Futex-systeemaanroeplus (`_RUN_SYSCALL_LOOP = 5`, wanneer `t.seccompNotify == nil`)**: De `syscallThread` voert `syscall_loop` uit (`stub_amd64.s` / `stub_arm64.s`) en slaapt op `SYS_FUTEX` (`FUTEX_WAIT`) over het gedeelde gebied van 2 pagina's met `syscallSentryMessage` (`PROT_READ` in de stub) en `syscallStubMessage` (`PROT_READ | PROT_WRITE` in de stub).

Upstream gVisor roept `t.installSeccompNotify()` onvoorwaardelijk aan wanneer `seccompNotifyIsSupported` waar is, en breekt het aanmaken van de stub af wanneer `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` `EBUSY` teruggeeft.

In `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` en `syscall_thread.go`) roept `syscallThread.init()` `t.installSeccompNotifyIfFree()` aan:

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

Wanneer `installSeccompNotify()` `unix.EBUSY` teruggeeft omdat een outer `gVisor` (`runsc`) of outer `gvx`-sandbox het enige listener-slot van de filterketen van het proces al bezet houdt:

- Stelt `installSeccompNotifyIfFree()` `seccompNotifyBusy` (`atomic.Bool`) in, logt één waarschuwing per proces en laat `t.seccompNotify == nil` voor die stub en alle volgende stubs.
- In `syscallThread.detach()` (`syscall_thread_amd64.go` en `syscall_thread_arm64.go`) zet `t.seccompNotify == nil` `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) op `amd64` (of `regs.Regs[9] = _RUN_SYSCALL_LOOP` op `arm64`) in plaats van `_RUN_SECCOMP_LOOP` (`6`).
- In `syscallThread.syscall()` (`syscall_thread.go`) verzendt de interne Sentry stub-systeemaanroepen uitsluitend via gedeeld geheugen en `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Meld de syscall-thread over een nieuw systeemaanroepverzoek.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Wacht op antwoord.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Omdat `SECCOMP_RET_TRAP`-filters op guest-threadstacks willekeurig diep kunnen zijn en `syscallThread` terugvalt op `_RUN_SYSCALL_LOOP` zonder een tweede user-notification-listener aan te vragen, draait `gvx` zonder problemen binnen `runsc` en ondersteunt het recursief nesten (`rungvx` binnen `rungvx`). Daarnaast past het `systrap`-platform van `gvx` zich aan de specifieke eigenschappen van outer `runsc` aan, waaronder de volgorde van vaste mappings, nulfoutcodes, `ARCH_SET_GS` die outer patches wist, en het unmappen rond de verzegelde systeemaanroep-patchtabel van de outer Sentry (`0x60000`–`0x65000`), waardoor `EPERM` bij `munmap`/`mseal` wordt voorkomen.

> **Opmerkingen over het geneste platform (`docs/cli.md`)**: Gebruik binnen minimale containerimages altijd een statisch gelinkte `rungvx`-binary (`CGO_ENABLED=0`). `rungvx` binnen `rungvx` werkt op zowel `linux/amd64` als `linux/arm64` (en op macOS-hosts met `hvf`, wat trager is). Binnen upstream Docker `runsc` (`--platform=kvm` en `--platform=systrap`) slagen geneste uitvoeringen op `linux/amd64` (geef `-lockdown=false` mee als je outer `runsc`-build het stapelen van interne Landlock/seccomp weigert; de isolatie van de outer `runsc` blijft volledig afgedwongen). Op `linux/arm64` laat upstream `runsc` momenteel `fpsimd_context` weg uit signaalframes, wat leidt tot exitcode `137` van de interne stub.

### 2. Native `overlayfs` op `ext4lite`-volumes van één bestand

Om te voorkomen dat `overlayfs` wordt gemount bovenop de `gofer` (`9p`/`lisafs`)-rootfilesystem van de outer gVisor-container, ondersteunt `-v gvx-docker:/var/lib/docker` `/var/lib/docker` met het interne bestandssysteem **`ext4lite`** van `gvx`, opgeslagen in één regulier bestand (`gvx-docker.ext4`).

Voor de outer `runsc` is `gvx-docker.ext4` slechts één regulier bestand, benaderd via `pread64(2)` en `pwrite64(2)`. Binnen `gvx` biedt `ext4lite` een `ext4`-bestandssysteem met JBD2-journaling, met `trusted.overlay.*`- en `security.capability`-uitgebreide attributen, whiteout-knooppunten van het tekenapparaattype (`0:0`), `d_type`-directoryvermeldingen en `RENAME_EXCHANGE`. Hierdoor kan de interne `dockerd` zijn native `overlayfs`-storage-driver gebruiken.

### 3. Zelfstandige `netstack` met `docker0` en `iptables-legacy`

Binnen `gvx` communiceert `dockerd` niet met de netwerkinterfaces of netfilter-tabellen van de outer `runsc`-container. In plaats daarvan:

- Creëert `dockerd` zijn `docker0`-bridge en `veth`-paren binnen de eigen user-space `netstack` van `gvx`.
- Worden alle `iptables-legacy`-regels (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) uitgevoerd tegen de interne netfilter-implementatie van `gvx`.
- Mounten geneste `runc`-containers hun `/proc`-, `/sys`- en `/sys/fs/cgroup`-hiërarchieën binnen de in-memory `VFS2`-mounttabel van `gvx`, zonder ooit de `mount(2)`-systeemaanroep van de outer `runsc` aan te roepen.

---

## Verifiëren van geneste `docker:dind` binnen `gVisor` (of `gvx` in `gvx`)

Je kunt beide scenario's verifiëren (`rungvx` binnen `runsc` op `linux/amd64`, of `rungvx` binnen `rungvx` op `linux/amd64` en `linux/arm64`) met de volgende commando's:

```sh
# Binnen een outer gVisor (runsc)-container of een outer rungvx-container:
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

# Controleer of de interne Docker-daemon native overlayfs gebruikt (niet vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Uitvoer: Storage Driver: overlayfs

# Voer een build met meerdere lagen uit en start een geneste container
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
# Uitvoer: nested-build-ok

kill -INT $DIND_PID
```

---

## Verder lezen in deze reeks

1. **[gvx: Linux-containers, Docker en Kubernetes uitvoeren in één niet-geprivilegieerd proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Overzicht van `gvx` op Windows (`whpx`, `systrap`), macOS (`hvf`) en Linux (`systrap`).
2. **[Docker, docker build en docker compose uitvoeren zonder root of user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hoe `gvx` `docker:dind` uitvoert wanneer `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` en `/dev/fuse` geblokkeerd zijn.
3. **[Docker-in-Docker binnen gVisor en geneste sandboxes uitvoeren met gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (dit bericht)
4. **[Snelle geïsoleerde Docker-omgevingen voor RL-rollouts van AI-agents met gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Hoe je `gvx` en `ext4lite`-copy-on-write-snapshots van één bestand gebruikt om honderden parallelle `SWE-bench`- en RL-rolloutomgevingen uit te voeren met resets van 100 milliseconden.
