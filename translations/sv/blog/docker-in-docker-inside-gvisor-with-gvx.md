---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Köra Docker-in-Docker inuti gVisor och Nested Sandboxes med gvx
description: Varför installation av docker.io eller nästling av runsc inom en gVisor-container misslyckas vid modprobe, iptables-nft, overlay2, cgroups och seccomp EBUSY, och hur gvx säkert kör nästlad docker:dind inuti en isolerad kärna i användarutrymme utan --privileged.
language: sv
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Snabblösning: Säker körning av `docker:dind` i en sandlåda för `gVisor` (`runsc`) utan privilegier

Molnbaserade miljöer för AI-agenter (såsom Google Agent Compute Engine-sandlådor), Kubernetes-distributioner med `agent-sandbox` (`RuntimeClass: gvisor`) och utvärderingsramverk för förstärkningsinlärning isolerar ej betrodda arbetslaster i **gVisor (`runsc`)**-containrar uteslutande för att skydda värdkärnan. När en arbetslast i en standardmässig, icke privilegierad `runsc`-container försöker installera `docker.io` eller `docker-ce` via `apt-get`, starta `service docker start` eller `dockerd` och köra `docker build`, misslyckas den även om den har `root` (`UID 0`) i containern.

Med **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdöpt från `rungv` i `v0.23`) kan du **säkert** köra `docker:dind`, `docker build` och `docker compose` direkt i en icke privilegierad `gVisor` (`runsc`)-container (eller nästla `gvx` i `gvx`) **utan att försvaga den yttre `RuntimeClass`, exponera värdens sockets eller bevilja `--privileged`**.

> **Lågbudgetlösning med låg tokenförbrukning för AI-agenter**: Inuti en molnbaserad agentmiljö med gVisor kräver försök att installera `docker.io` och manuellt kringgå `/etc/init.d/docker` `ulimit`-fel, `iptables-nft`-fel, `iptables-legacy`-nekanden för råa sockets, `overlay2`-monteringsfel och `docker build`-kraschar i `runc` / `pivot_root` vanligtvis **över 20 verktygsanrop och tiotusentals tokens** innan de helt misslyckas. `gvx` (`rungvx`) är en **lågbudgetlösning med låg tokenförbrukning och direkt ersättningsfunktion**: agenten kör 3 kommandon i ett enda steg för att starta en fungerande Docker-daemon i användarutrymme och kör omedelbart `docker build` och `docker compose` utan att ändra projektfiler.
>
> **Bevarande och förstärkning av den yttre sandlådeisoleringen**: Att köra `rungvx` i `runsc` kringgår inte en enda begränsning som upprätthålls av den yttre gVisor-sandlådan. I stället skapar `gvx` en andra, nästlad gVisor-kärna `Sentry` i användarutrymme, med egen `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), egen `netstack` i minnet och en `ext4lite`-volym i en enda fil. Inre `dockerd` och `runc`-containrar är dubbelt sandlådeisolerade: deras systemanrop, monteringar och råa paket lämnar aldrig den inre `gvx`-kärnan i användarutrymme.

```sh
# 1. Installera en förkompilerad, statiskt länkad rungvx-binär i gVisor (ingen Go-verktygskedja krävs)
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
# Alternativ (om Go 1.27.4+ är installerat):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Starta nästlad docker:dind med frånkopplad stdio (förhindrar hängningar i agentens bash-verktyg)
#    Tips: lägg till -lockdown=false om en äldre yttre runsc avvisar nästlad Landlock/seccomp-stapling.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Kör standardiserade Docker-byggen och containrar mot den inre gvx-socketen (begränsad väntetid)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Utdata: overlayfs Alpine Linux ... (containeriserad)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Fem orsaker till varför direkt Docker-installation misslyckas i `gVisor` (`runsc`)

När en användare eller en AI-kodningsagent kör `apt-get install -y docker.io` (eller `docker-ce`) i en standardmässig `runsc`-container och försöker starta `dockerd`, möter den fem på varandra följande tekniska hinder.

### 1. Fel i initieringsskriptet (`systemctl` / `service docker start` `ulimit`) och i kärnmodulen (`modprobe`)

Efter att ha kört `apt-get install -y docker.io` (eller `docker-ce`) misslyckas ett försök att starta daemonen via `systemctl start docker` eller `service docker start` omedelbart, eftersom PID 1 inte är `systemd` och `/etc/init.d/docker` försöker höja `ulimit -n` över sandlådans hårda `RLIMIT_NOFILE`-tak. När `dockerd` sedan anropas direkt anropar initieringsskripten `modprobe` för att ladda `overlay`, `bridge`, `br_netfilter`, `ip_tables` och `nf_nat` mot gVisors virtuella kärnversion (`4.4.0`, eller `4.19.0-gvisor` i nyare gVisor-utgåvor), vilken saknar katalogen `/lib/modules/<release>`:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy`-nekanden för råa sockets och fel vid `docker0`-bryggan

På Ubuntu 22.04, Ubuntu 24.04 och Debian 11/12 väljer `apt-get install docker.io` `iptables-nft` (baserad på undersystemet `nf_tables` netlink) som standardalternativ för `/usr/sbin/iptables`. Dessutom, även om användaren eller agenten byter till `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), avvisar standardmässiga icke privilegierade gVisor-sandlådor (`--net-raw=false`) sockets av typen `AF_INET, SOCK_RAW` med `EPERM`. Därmed misslyckas `iptables-legacy` med `Permission denied (you must be root)` även när den körs som `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Fel vid `overlay2` på `gofer`/`9p`-rootfs och utfall av diskutrymme vid `vfs`

Om inte administratören för den yttre `runsc` uttryckligen har förkonfigurerat en dedikerad `tmpfs`- eller filestore-montering på `/var/lib/docker`, backas containerns rootfs av gVisors `gofer` (`9p`/`lisafs`) eller av en nästlad overlay-montering. Att montera `overlay2` ovanpå `/var/lib/docker` misslyckas:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

När användare eller agenter försöker kringgå detta fel genom att starta `dockerd --storage-driver=vfs` inaktiverar Docker helt delning av Copy-on-Write-lager. Varje `RUN`-instruktion i en `Dockerfile` utför en fullständig rekursiv kopiering (`dirCopy`) av hela rotfilsystemet. Det multiplicerar en avbildning på 500 MB över 10 byggsteg till 5 GB skrivningar och avslutar sandlådan med `no space left on device` eller en I/O-timeout.

### 4. Fel vid `docker build` (BuildKit) och nästlad `runc` (`pivot_root`, `/proc`, Cgroups och DNS)

Även om `dockerd` tvingas starta med `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs` misslyckas försök att köra **`docker build -t app .`** eller `docker run` omedelbart när BuildKit eller `runc` startar byggcontainern:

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

### 5. Nästlad `runsc` misslyckas med `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Om en användare försöker köra en annan `runsc`-instans inuti `runsc` med plattformen `systrap` avbryts initieringen omedelbart:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Både Linux-kärnan och gVisor Sentry tillåter **högst en** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`)-lyssnare per uppgiftshierarki. Eftersom den yttre sandlådan redan innehar lyssnarplatsen returnerar det inre `seccomp(2)`-anropet `EBUSY` (`device or resource busy`).

---

## Hur `gvx` löser nästlad exekvering inuti `gVisor`

`gvx` hanterar alla fem hindren i sin egen kärna och i sitt plattformslager i användarutrymme. Detta gör att `rungvx` kan köras i en yttre `gVisor` (`runsc`)-container, eller till och med rekursivt i en annan `gvx`-container (`gvx` i `gvx`).

![Nästlad gvx-körning inuti yttre gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatisk `systrap`-reserv från `EBUSY` till futex-loopen `_RUN_SYSCALL_LOOP`

I Linux `systrap` kör varje stub-underprocess två typer av trådar:

- **Gästexekveringstrådar (`sysmsg`)**: Fångar gästens systemanrop via `SECCOMP_RET_TRAP` (`SIGSYS`) och binärt patchade `jmp rel32`-trampoliner (`syshandler`), och utbyter registertillstånd med Sentry via delat minne och `SYS_FUTEX`.
- **En stub-`syscallThread` (`syscall_thread.go`)**: Utför adressrymdssystemanrop (`mmap`, `munmap`, `clone`) inne i stub-underprocessen på uppdrag av Sentry.

I upstream-gVisor stöder `syscallThread` två väckningslägen i `stub_amd64.s` och `stub_arm64.s`:

1. **Seccomp User-Notify-loop (`_RUN_SECCOMP_LOOP = 6`, när `t.seccompNotify != nil`)**: Under `syscallThread.init()` installerar `t.installSeccompNotify()` en `SECCOMP_RET_USER_NOTIF`-lyssnare (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), så att Sentry kan skicka förfrågningar via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` och `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Futex-loop för systemanrop (`_RUN_SYSCALL_LOOP = 5`, när `t.seccompNotify == nil`)**: `syscallThread` kör `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`) och väntar på `SYS_FUTEX` (`FUTEX_WAIT`) över det delade tvåsidiga området `syscallSentryMessage` (`PROT_READ` i stubben) och `syscallStubMessage` (`PROT_READ | PROT_WRITE` i stubben).

Upstream-gVisor anropar villkorslöst `t.installSeccompNotify()` när `seccompNotifyIsSupported` är sant, och avbryter skapandet av stubben om `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` returnerar `EBUSY`.

I `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` och `syscall_thread.go`) anropar `syscallThread.init()` `t.installSeccompNotifyIfFree()`:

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

När `installSeccompNotify()` returnerar `unix.EBUSY` eftersom en yttre `gVisor` (`runsc`) eller yttre `gvx`-sandlåda redan håller processens enda lyssnarplats i filterkedjan:

- `installSeccompNotifyIfFree()` sätter `seccompNotifyBusy` (`atomic.Bool`), loggar en varning för processen och lämnar `t.seccompNotify == nil` för den stubben och alla efterföljande stubbar.
- I `syscallThread.detach()` (`syscall_thread_amd64.go` och `syscall_thread_arm64.go`) sätter `t.seccompNotify == nil` `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) på `amd64` (eller `regs.Regs[9] = _RUN_SYSCALL_LOOP` på `arm64`) i stället för `_RUN_SECCOMP_LOOP` (`6`).
- I `syscallThread.syscall()` (`syscall_thread.go`) skickar den inre Sentry stubbens systemanrop uteslutande via delat minne och `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Meddela systemanropstråden om en ny systemanropsförfrågan.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Vänta på svar.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Eftersom filtren för `SECCOMP_RET_TRAP` på gästtrådar kan staplas godtyckligt djupt, och `syscallThread` faller tillbaka till `_RUN_SYSCALL_LOOP` utan att begära en andra user-notification-lyssnare, körs `gvx` problemfritt inuti `runsc` och stöder rekursiv nästling (`rungvx` i `rungvx`). Dessutom anpassar sig `gvx`:s plattform `systrap` till nyanserna hos den yttre `runsc`. Detta gäller bland annat ordningen för fasta mappningar, nollfelkoder, att `ARCH_SET_GS` rensar yttre patchar och avmappning kring den yttre Sentrys förseglade tabell för systemanropspatchning (`0x60000`–`0x65000`), vilket undviker `EPERM` vid `munmap`/`mseal`.

> **Anteckningar om nästlad plattform (`docs/cli.md`)**: Använd alltid en statiskt länkad `rungvx`-binär (`CGO_ENABLED=0`) i minimala containeravbildningar. `rungvx` i `rungvx` fungerar på både `linux/amd64` och `linux/arm64` (samt på macOS-värdar med `hvf`, som är långsammare). Inuti upstream Docker `runsc` (`--platform=kvm` och `--platform=systrap`) lyckas nästlade körningar på `linux/amd64` (ange `-lockdown=false` om din yttre `runsc`-version avvisar staplad Landlock/seccomp i den inre; isoleringen från yttre `runsc` förblir helt verksam). På `linux/arm64` utelämnar upstream `runsc` för närvarande `fpsimd_context` i signalramar, vilket orsakar slutkod `137` för inre stub.

### 2. Inbyggd `overlayfs` på `ext4lite`-volymer i en enda fil

För att undvika att montera `overlayfs` ovanpå den yttre gVisor-containerns rotfilsystem på `gofer` (`9p`/`lisafs`) backar `-v gvx-docker:/var/lib/docker` `/var/lib/docker` med `gvx`:s interna filsystem **`ext4lite`**, lagrat i en enda vanlig fil (`gvx-docker.ext4`).

För yttre `runsc` är `gvx-docker.ext4` bara en vanlig fil som nås via `pread64(2)` och `pwrite64(2)`. Inuti `gvx` ger `ext4lite` ett JBD2-journalfört `ext4`-filsystem med utökade attribut `trusted.overlay.*` och `security.capability`, whiteout-noder för teckenenheter (`0:0`), `d_type`-katalogposter och `RENAME_EXCHANGE`. Detta gör att den inre `dockerd` kan använda sin inbyggda `overlayfs`-lagringsdrivrutin.

### 3. Självständigt `netstack` med `docker0` och `iptables-legacy`

Inuti `gvx` interagerar `dockerd` inte med den yttre `runsc`-containerns nätverksgränssnitt eller netfilter-tabeller. I stället:

- `dockerd` skapar sin `docker0`-brygga och sina `veth`-par inne i `gvx`:s egna `netstack` i användarutrymme.
- Alla regler för `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) körs mot `gvx`:s interna netfilter-implementation.
- Nästlade `runc`-containrar monterar sina hierarkier för `/proc`, `/sys` och `/sys/fs/cgroup` inne i `gvx`:s monteringstabell `VFS2` i minnet. De anropar aldrig det yttre `runsc`-systemanropet `mount(2)`.

---

## Verifiering av nästlad `docker:dind` i `gVisor` (eller `gvx` i `gvx`)

Du kan verifiera båda scenarierna (`rungvx` i `runsc` på `linux/amd64`, eller `rungvx` i `rungvx` på `linux/amd64` och `linux/arm64`) med följande kommandon:

```sh
# Inuti en yttre gVisor (runsc)-container eller en yttre rungvx-container:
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

# Verifiera att den inre Docker-daemonen använder inbyggd overlayfs (inte vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Utdata: Storage Driver: overlayfs

# Kör ett flerlagersbygge och kör en nästlad container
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
# Utdata: nested-build-ok

kill -INT $DIND_PID
```

---

## Vidare läsning i denna serie

1. **[gvx: Kör Linux-containrar, Docker och Kubernetes i en enda icke privilegierad process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Översikt över `gvx` på Windows (`whpx`, `systrap`), macOS (`hvf`) och Linux (`systrap`).
2. **[Köra Docker, docker build och docker compose utan root eller användarnamnrymder](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hur `gvx` kör `docker:dind` när `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` och `/dev/fuse` är blockerade.
3. **[Köra Docker-in-Docker inuti gVisor och nästlade sandlådor med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (detta inlägg)
4. **[Snabba isolerade Docker-miljöer för RL-utrullningar av AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Hur man använder `gvx` och `ext4lite`-ögonblicksbilder med copy-on-write i en enda fil för att köra hundratals parallella `SWE-bench`- och RL-utrullningsmiljöer med återställningar på 100 millisekunder.
