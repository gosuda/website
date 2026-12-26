---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Kørsel af Docker-in-Docker inde i gVisor og nestede sandkasser med gvx
description: Hvorfor installation af docker.io eller nesting af runsc inde i en gVisor container fejler på tværs af modprobe, iptables-nft, overlay2, cgroups og seccomp EBUSY, og hvordan gvx sikkert kører nested docker:dind inde i en isoleret user-space kernel uden --privileged.
language: da
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Hurtig løsning: Sikker kørsel af `docker:dind` inde i en uprivilegeret `gVisor` (`runsc`) sandkasse

Cloud AI agent compute environments (såsom Google Agent Compute Engine sandboxes), Kubernetes `agent-sandbox` deployments (`RuntimeClass: gvisor`) og reinforcement learning evaluation harnesses isolerer upålidelige workloads inde i **gVisor (`runsc`)** containers specifikt for at beskytte host kernel. Når en workload inde i en standard uprivilegeret `runsc` container forsøger at installere `docker.io` eller `docker-ce` via `apt-get`, starte `service docker start` eller `dockerd` og køre `docker build`, fejler det, selvom den har `root` (`UID 0`) inde i containeren.

Med **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdøbt fra `rungv` i `v0.23`) kan De **sikkert** køre `docker:dind`, `docker build` og `docker compose` direkte inde i en uprivilegeret `gVisor` (`runsc`) container (eller neste `gvx` inde i `gvx`) **uden at svække den ydre `RuntimeClass`, eksponere host sockets eller tildele `--privileged`**.

> **Løsning med lav indsats og høj token-effektivitet for AI agents**: Inde i et gVisor-baseret cloud agent environment vil forsøg på at installere `docker.io` og manuelt omgå `/etc/init.d/docker` `ulimit`-fejl, `iptables-nft`-fejl, `iptables-legacy` raw-socket-afvisninger, `overlay2` mount-fejl samt `docker build` `runc` / `pivot_root`-nedbrud typisk forbruge **over 20 tool-call turns og titusindvis af tokens**, før processen fejler fuldstændigt. `gvx` (`rungvx`) er en **drop-in-løsning med lav indsats og høj token-effektivitet**: agenten kører 3 kommandoer i et enkelt turn for at starte en fungerende user-space Docker daemon og udfører straks `docker build` og `docker compose` uden at ændre projektfiler.
>
> **Bevarelse og styrkelse af den ydre sandkasses isolation**: Kørsel af `rungvx` inde i `runsc` omgår ikke en eneste begrænsning, som håndhæves af den ydre `gVisor` sandkasse. I stedet opretter `gvx` en anden, nested user-space gVisor `Sentry` kernel med sin egen `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), sin egen in-memory `netstack` og et single-file `ext4lite` volume. Indre `dockerd` og `runc` containers er dobbelt-sandkassede: deres system calls, mounts og raw packets forlader aldrig den indre `gvx` user-space kernel.

```sh
# 1. Installér en præbygget, statisk linket rungvx binary inde i gVisor (ingen Go toolchain påkrævet)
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
# Alternativ (hvis Go 1.27.4+ er installeret):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start nested docker:dind med frakoblet stdio (forhindrer agentens bash tool i at hænge)
#    Tip: tilføj -lockdown=false, hvis en ældre ydre runsc afviser nested Landlock/seccomp stacking.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Kør standard Docker builds og containers mod den indre gvx socket (tidsbegrænset ventetid)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Uddata: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Fem årsager til, at direkte Docker-installation fejler inde i `gVisor` (`runsc`)

Når en bruger eller en AI coding agent kører `apt-get install -y docker.io` (eller `docker-ce`) inde i en standard `runsc` container og forsøger at starte `dockerd`, møder den fem på hinanden følgende tekniske barrierer.

### 1. Fejl i init script (`systemctl` / `service docker start` `ulimit`) og kernel module (`modprobe`)

Efter kørsel af `apt-get install -y docker.io` (eller `docker-ce`) fejler forsøg på at starte daemonen via `systemctl start docker` eller `service docker start` øjeblikkeligt, fordi PID 1 ikke er `systemd`, og `/etc/init.d/docker` forsøger at hæve `ulimit -n` over sandkassens hårde `RLIMIT_NOFILE`-grænse. Når `dockerd` derefter kaldes direkte, kalder initialiseringsscripts `modprobe` for at indlæse `overlay`, `bridge`, `br_netfilter`, `ip_tables` og `nf_nat` mod gVisors virtuelle kernel version (`4.4.0` eller `4.19.0-gvisor` i nyere gVisor-udgivelser), som ikke har et `/lib/modules/<release>`-bibliotek:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` raw socket-afvisninger og `docker0` bridge-fejl

På Ubuntu 22.04, Ubuntu 24.04 og Debian 11/12 vælger `apt-get install docker.io` `iptables-nft` (understøttet af `nf_tables` netlink subsystem) som standardalternativ for `/usr/sbin/iptables`. Desuden afviser uprivilegerede standard gVisor sandkasser (`--net-raw=false`) `AF_INET, SOCK_RAW` sockets med `EPERM`, selv hvis brugeren eller agenten skifter til `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), hvilket får `iptables-legacy` til at fejle med `Permission denied (you must be root)`, selv ved kørsel som `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2`-fejl på `gofer` / `9p` rootfs og `vfs` diskudmattelse

Medmindre den ydre `runsc`-administrator eksplicit har prækonfigureret et dedikeret `tmpfs` eller filestore mount på `/var/lib/docker`, er containerens rootfs understøttet af gVisors `gofer` (`9p`/`lisafs`) eller et nested overlay mount. Montering af `overlay2` oven på `/var/lib/docker` fejler:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Når brugere eller agents forsøger at omgå denne fejl ved at starte `dockerd --storage-driver=vfs`, deaktiverer Docker Copy-on-Write layer sharing fuldstændigt. Hver eneste `RUN`-instruktion i en `Dockerfile` udfører en fuld rekursiv kopi (`dirCopy`) af hele root filesystem, hvilket multiplicerer et 500 MB image over 10 build steps til 5 GB skrivninger og afslutter sandkassen med `no space left on device` eller en I/O timeout.

### 4. `docker build` (BuildKit) og nested `runc`-fejl (`pivot_root`, `/proc`, Cgroups og DNS)

Selv hvis `dockerd` tvinges til at starte med `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, fejler forsøg på at køre **`docker build -t app .`** eller `docker run` øjeblikkeligt, når BuildKit eller `runc` opretter build-containeren:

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

### 5. Nested `runsc` fejler med `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Hvis en bruger forsøger at køre endnu en `runsc`-instans inde i `runsc` ved hjælp af `systrap`-platformen, afbrydes initialiseringen øjeblikkeligt:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Både Linux kernel og gVisor Sentry tillader **højst én** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) listener pr. task hierarchy. Da den ydre sandkasse allerede besidder denne listener-plads, returnerer det indre `seccomp(2)`-kald `EBUSY` (`device or resource busy`).

---

## Hvordan `gvx` løser nested eksekvering inde i `gVisor`

`gvx` løser alle fem barrierer i sin egen user-space kernel og platform layer, hvilket gør det muligt for `rungvx` at køre inde i en ydre `gVisor` (`runsc`) container eller endda rekursivt inde i en anden `gvx` container (`gvx` i `gvx`).

![Nested gvx-eksekvering inde i ydre gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatisk `systrap` fallback fra `EBUSY` til `_RUN_SYSCALL_LOOP` futex loop

I Linux `systrap` kører hver stub subprocess to typer threads:

- **Guest execution threads (`sysmsg`)**: Opfanger guest system calls via `SECCOMP_RET_TRAP` (`SIGSYS`) og binært patchede `jmp rel32` trampolines (`syshandler`), og udveksler registertilstand med Sentry over shared memory og `SYS_FUTEX`.
- **En stub `syscallThread` (`syscall_thread.go`)**: Udfører address-space system calls (`mmap`, `munmap`, `clone`) inde i stub subprocess på vegne af Sentry.

I upstream gVisor understøtter `syscallThread` to wake-up modes i `stub_amd64.s` og `stub_arm64.s`:

1. **Seccomp User-Notify Loop (`_RUN_SECCOMP_LOOP = 6`, når `t.seccompNotify != nil`)**: Under `syscallThread.init()` installerer `t.installSeccompNotify()` en `SECCOMP_RET_USER_NOTIF` listener (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), så Sentry kan afsende forespørgsler via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` og `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Futex Syscall Loop (`_RUN_SYSCALL_LOOP = 5`, når `t.seccompNotify == nil`)**: `syscallThread` kører `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), hvor den sover på `SYS_FUTEX` (`FUTEX_WAIT`) over den delte 2-siders `syscallSentryMessage` (`PROT_READ` i stub) og `syscallStubMessage` (`PROT_READ | PROT_WRITE` i stub) region.

Upstream gVisor kalder ubetinget `t.installSeccompNotify()`, når `seccompNotifyIsSupported` er sand, og afbryder stub-oprettelsen, hvis `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` returnerer `EBUSY`.

I `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` og `syscall_thread.go`) kalder `syscallThread.init()` i stedet `t.installSeccompNotifyIfFree()`:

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

Når `installSeccompNotify()` returnerer `unix.EBUSY`, fordi en ydre `gVisor` (`runsc`) eller en ydre `gvx` sandkasse allerede besidder process filter chains eneste listener-plads:

- `installSeccompNotifyIfFree()` sætter `seccompNotifyBusy` (`atomic.Bool`), logger én advarsel for processen og efterlader `t.seccompNotify == nil` for denne stub samt alle efterfølgende stubs.
- I `syscallThread.detach()` (`syscall_thread_amd64.go` og `syscall_thread_arm64.go`) sætter `t.seccompNotify == nil` `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) på `amd64` (eller `regs.Regs[9] = _RUN_SYSCALL_LOOP` på `arm64`) i stedet for `_RUN_SECCOMP_LOOP` (`6`).
- I `syscallThread.syscall()` (`syscall_thread.go`) afsender den indre Sentry stub syscalls udelukkende gennem shared memory og `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Underret syscall thread om en ny syscall-forespørgsel.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Vent på svar.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Eftersom `SECCOMP_RET_TRAP`-filtre på guest threads stacker vilkårligt dybt, og `syscallThread` falder tilbage til `_RUN_SYSCALL_LOOP` uden at anmode om en anden user-notification listener, kører `gvx` rent inde i `runsc` og understøtter rekursiv nesting (`rungvx` inde i `rungvx`). Derudover tilpasser `gvx`s `systrap`-platform sig til ydre `runsc`-nuancer, herunder fixed-map ordering, zero fault codes, `ARCH_SET_GS`, som rydder ydre patches, samt unmapping omkring den ydre Sentrys forseglede syscall-patching-tabel (`0x60000`–`0x65000`, hvilket undgår `EPERM` ved `munmap`/`mseal`).

> **Bemærkninger om nestede platforme (`docs/cli.md`)**: Brug altid en statisk linket `rungvx` binary (`CGO_ENABLED=0`) inde i minimale container images. `rungvx`-i-`rungvx` virker på både `linux/amd64` og `linux/arm64` (samt på macOS `hvf` hosts, langsommere). Inde i upstream Docker `runsc` (`--platform=kvm` og `--platform=systrap`) lykkes `linux/amd64` nestede kørsler (angiv `-lockdown=false`, hvis Deres ydre `runsc`-build afviser indre Landlock/seccomp stacking; den ydre `runsc`-isolation forbliver fuldt håndhævet). På `linux/arm64` udelader upstream `runsc` i øjeblikket `fpsimd_context` fra signal frames, hvilket forårsager indre stub exit code `137`.

### 2. Native `overlayfs` på single-file `ext4lite` volumes

For at undgå at montere `overlayfs` oven på den ydre gVisor containers `gofer` (`9p`/`lisafs`) root filesystem understøtter `-v gvx-docker:/var/lib/docker` `/var/lib/docker` med `gvx`s interne **`ext4lite`** filesystem lagret i en enkelt almindelig fil (`gvx-docker.ext4`).

For den ydre `runsc` er `gvx-docker.ext4` blot én almindelig fil, der tilgås via `pread64(2)` og `pwrite64(2)`. Inde i `gvx` leverer `ext4lite` et JBD2-journaled `ext4` filesystem med `trusted.overlay.*` og `security.capability` extended attributes, character device whiteout nodes (`0:0`), `d_type` directory entries og `RENAME_EXCHANGE`, hvilket gør det muligt for den indre `dockerd` at anvende sin native `overlayfs` storage driver.

### 3. Selvforsynende `netstack` med `docker0` og `iptables-legacy`

Inde i `gvx` interagerer `dockerd` ikke med den ydre `runsc` containers network interfaces eller netfilter tables. I stedet gælder følgende:

- `dockerd` opretter sin `docker0` bridge og sine `veth` pairs inde i `gvx`s egen user-space `netstack`.
- Alle `iptables-legacy`-regler (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) eksekveres mod `gvx`s interne netfilter-implementering.
- Nestede `runc` containers monterer deres `/proc`, `/sys` og `/sys/fs/cgroup` hierarkier inde i `gvx`s in-memory `VFS2` mount table og kalder aldrig den ydre `runsc`s `mount(2)` syscall.

---

## Verificering af nested `docker:dind` inde i `gVisor` (eller `gvx` i `gvx`)

De kan verificere begge scenarier (`rungvx` inde i `runsc` på `linux/amd64`, eller `rungvx` inde i `rungvx` på `linux/amd64` og `linux/arm64`) med følgende kommandoer:

```sh
# Inde i en ydre gVisor (runsc) container eller en ydre rungvx container:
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

# Verificér, at den indre Docker daemon anvender native overlayfs (ikke vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Uddata: Storage Driver: overlayfs

# Kør et multi-layer build og eksekvér en nested container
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
# Uddata: nested-build-ok

kill -INT $DIND_PID
```

---

## Yderligere læsning i denne serie

1. **[gvx: Kørsel af Linux Containers, Docker og Kubernetes i én uprivilegeret proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Oversigt over `gvx` på tværs af Windows (`whpx`, `systrap`), macOS (`hvf`) og Linux (`systrap`).
2. **[Kørsel af Docker, docker build og docker compose uden root eller user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hvordan `gvx` kører `docker:dind`, når `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokeret.
3. **[Kørsel af Docker-in-Docker inde i gVisor og nestede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (dette indlæg)
4. **[Hurtige isolerede Docker-miljøer til AI Agent RL Rollouts med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Hvordan man anvender `gvx` og single-file `ext4lite` copy-on-write snapshots til at køre hundredvis af parallelle `SWE-bench` og RL rollout-miljøer med nulstilling på 100 millisekunder.
