---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Kjøre Docker-in-Docker inne i gVisor og nøstede sandboxer med gvx
description: Hvorfor installasjon av docker.io eller nesting av runsc inni en gVisor-container feiler på tvers av modprobe, iptables-nft, overlay2, cgroups og seccomp EBUSY, og hvordan gvx sikkert kjører nestet docker:dind inne i en isolert user-space kernel uten --privileged.
language: "no"
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Rask løsning: Sikker kjøring av `docker:dind` inne i en uprivilegert `gVisor` (`runsc`)-sandkasse

Skymiljøer for AI-agenter (som Google Agent Compute Engine-sandkasser), Kubernetes `agent-sandbox`-distribusjoner (`RuntimeClass: gvisor`) og evalueringsrammeverk for forsterkningslæring isolerer upålitelige arbeidslaster inne i **gVisor (`runsc`)**-containere, spesifikt for å beskytte vertskjernen. Når en arbeidslast inne i en standard uprivilegert `runsc`-container forsøker å installere `docker.io` eller `docker-ce` via `apt-get`, starte `service docker start` eller `dockerd`, og kjøre `docker build`, mislykkes den selv om den har `root` (`UID 0`) inne i containeren.

Med **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, omdøpt fra `rungv` i `v0.23`) kan du **sikkert** kjøre `docker:dind`, `docker build` og `docker compose` direkte inne i en uprivilegert `gVisor` (`runsc`)-container (eller neste `gvx` inne i `gvx`) **uten å svekke den ytre `RuntimeClass`, eksponere vertssockets eller gi `--privileged`**.

> **Lavinnsats og tokeneffektiv løsning for AI-agenter**: Inne i et gVisor-basert skymiljø for agenter vil forsøk på å installere `docker.io` og manuelt omgå `ulimit`-feil i `/etc/init.d/docker`, `iptables-nft`-feil, `iptables-legacy`-avvisninger av raw-sockets, `overlay2`-monteringsfeil og `docker build`-krasj i `runc` / `pivot_root` typisk bruke **20+ verktøykall-runder og titusenvis av tokens** før det til slutt mislykkes fullstendig. `gvx` (`rungvx`) er en **lavinnsats, tokeneffektiv løsning som kan settes direkte inn**: agenten kjører 3 kommandoer i én runde for å starte en fungerende Docker-daemon i brukerrom og kjører umiddelbart `docker build` og `docker compose` uten å endre prosjektfiler.
>
> **Bevaring og styrking av ytre sandkasseisolasjon**: Å kjøre `rungvx` inne i `runsc` omgår ikke en eneste begrensning som håndheves av den ytre gVisor-sandkassen. I stedet oppretter `gvx` en andre, nestet gVisor-`Sentry`-kjerne i brukerrom, med egen `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), eget `netstack` i minnet og et enkelt-fil `ext4lite`-volum. Indre `dockerd`- og `runc`-containere er dobbelt sandkassert: deres systemkall, monteringer og rårpakker forlater aldri den indre `gvx`-kjernen i brukerrom.

```sh
# 1. Installer en ferdigbygget, statisk lenket rungvx-binær inne i gVisor (ingen Go-verktøykjede nødvendig)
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
# Alternativ (hvis Go 1.27.4+ er installert):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Start nestet docker:dind med stdio løsrevet (forhindrer at agentens bash-verktøy henger)
#    Tips: legg til -lockdown=false hvis en eldre ytre runsc avviser stabling av nestet Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Kjør standard Docker-bygg og containere mot den indre gvx-socketen (begrenset ventetid)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Utdata: overlayfs Alpine Linux ... (containerisert)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Fem grunner til at direkte Docker-installasjon mislykkes inne i `gVisor` (`runsc`)

Når en bruker eller en AI-kodeagent kjører `apt-get install -y docker.io` (eller `docker-ce`) inne i en standard `runsc`-container og forsøker å starte `dockerd`, møter den fem sekvensielle tekniske hindringer.

### 1. Init-skript (`systemctl` / `service docker start` `ulimit`) og feil ved kjernemodul (`modprobe`)

Etter å ha kjørt `apt-get install -y docker.io` (eller `docker-ce`), mislykkes forsøket på å starte daemonen via `systemctl start docker` eller `service docker start` umiddelbart, fordi PID 1 ikke er `systemd`, og `/etc/init.d/docker` forsøker å heve `ulimit -n` over sandkassens harde `RLIMIT_NOFILE`-tak. Når `dockerd` deretter kalles direkte, kaller initialiseringsskript `modprobe` for å laste `overlay`, `bridge`, `br_netfilter`, `ip_tables` og `nf_nat` mot gVisors virtuelle kjerneversjon (`4.4.0`, eller `4.19.0-gvisor` i nyere gVisor-utgivelser), som ikke har noen `/lib/modules/<release>`-katalog:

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

### 2. `iptables-nft` (`nf_tables` Netlink), avvisninger av raw-socket for `iptables-legacy` og feil ved `docker0`-bro

På Ubuntu 22.04, Ubuntu 24.04 og Debian 11/12 velger `apt-get install docker.io` `iptables-nft` (støttet av `nf_tables`-netlink-subsystemet) som standardalternativ for `/usr/sbin/iptables`. Dessuten, selv om brukeren eller agenten bytter til `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), avviser standard uprivilegerte gVisor-sandkasser (`--net-raw=false`) `AF_INET, SOCK_RAW`-sockets med `EPERM`, noe som får `iptables-legacy` til å mislykkes med `Permission denied (you must be root)` selv når den kjører som `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2`-feil på `gofer`/`9p`-rootfs og utmattelse av disk med `vfs`

Med mindre den ytre `runsc`-administratoren eksplisitt har forhåndskonfigurert en dedikert `tmpfs`- eller filestore-montering på `/var/lib/docker`, er containerens rootfs støttet av gVisors `gofer` (`9p`/`lisafs`) eller en nestet overlay-montering. Montering av `overlay2` oppå `/var/lib/docker` mislykkes:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Når brukere eller agenter forsøker å omgå denne feilen ved å starte `dockerd --storage-driver=vfs`, deaktiverer Docker fullstendig delingen av Copy-on-Write-lag. Hver `RUN`-instruksjon i en `Dockerfile` utfører en fullstendig rekursiv kopiering (`dirCopy`) av hele rotfilsystemet, og multipliserer et 500 MB stort image over 10 byggetrinn til 5 GB skriving, og avslutter sandkassen med `no space left on device` eller en I/O-tidsavbrudd.

### 4. Feil i `docker build` (BuildKit) og nestet `runc` (`pivot_root`, `/proc`, cgroups og DNS)

Selv om `dockerd` tvinges til å starte med `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, mislykkes forsøk på å kjøre **`docker build -t app .`** eller `docker run` umiddelbart når BuildKit eller `runc` starter byggecontaineren:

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

### 5. Nestet `runsc` mislykkes med `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Hvis en bruker prøver å kjøre en annen `runsc`-instans inne i `runsc` ved hjelp av `systrap`-plattformen, avbrytes initialiseringen umiddelbart:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Både Linux-kjernen og gVisor Sentry tillater **høyst én** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`)-lytter per oppgavehierarki. Fordi den ytre sandkassen allerede har den lytterplassen, returnerer det indre `seccomp(2)`-kallet `EBUSY` (`device or resource busy`).

---

## Hvordan `gvx` løser nestet kjøring inne i `gVisor`

`gvx` håndterer alle fem hindringene inne i sin egen kjerne og plattformlag i brukerrom, og gjør det mulig for `rungvx` å kjøre inne i en ytre `gVisor` (`runsc`)-container eller til og med rekursivt inne i en annen `gvx`-container (`gvx` i `gvx`).

![Nestet gvx-kjøring inne i ytre gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatisk `systrap`-reserve fra `EBUSY` til futex-løkken `_RUN_SYSCALL_LOOP`

I Linux `systrap` kjører hver stub-underprosess to typer tråder:

- **Gjesteutførelsestråder (`sysmsg`)**: Fanger gjestens systemkall via `SECCOMP_RET_TRAP` (`SIGSYS`) og binærpatchede `jmp rel32`-trampoliner (`syshandler`), og utveksler registertilstand med Sentry over delt minne og `SYS_FUTEX`.
- **En stub-`syscallThread` (`syscall_thread.go`)**: Utfører adresserommets systemkall (`mmap`, `munmap`, `clone`) inne i stub-underprosessen på vegne av Sentry.

I upstream gVisor støtter `syscallThread` to vekkingsmoduser i `stub_amd64.s` og `stub_arm64.s`:

1. **Seccomp user-notify-løkke (`_RUN_SECCOMP_LOOP = 6`, når `t.seccompNotify != nil`)**: Under `syscallThread.init()` installerer `t.installSeccompNotify()` en `SECCOMP_RET_USER_NOTIF`-lytter (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`) slik at Sentry kan sende forespørsler via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` og `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Futex-systemkallsløkke (`_RUN_SYSCALL_LOOP = 5`, når `t.seccompNotify == nil`)**: `syscallThread` kjører `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), og sover på `SYS_FUTEX` (`FUTEX_WAIT`) over det delte 2-sides området `syscallSentryMessage` (`PROT_READ` i stubben) og `syscallStubMessage` (`PROT_READ | PROT_WRITE` i stubben).

Upstream gVisor kaller ubetinget `t.installSeccompNotify()` når `seccompNotifyIsSupported` er sann, og avbryter opprettelsen av stub hvis `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` returnerer `EBUSY`.

I `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` og `syscall_thread.go`) kaller `syscallThread.init()` `t.installSeccompNotifyIfFree()`:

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

Når `installSeccompNotify()` returnerer `unix.EBUSY` fordi en ytre `gVisor` (`runsc`) eller ytre `gvx`-sandkasse allerede holder den ene lytterplassen i prosessens filterkjede:

- `installSeccompNotifyIfFree()` setter `seccompNotifyBusy` (`atomic.Bool`), logger én advarsel for prosessen, og lar `t.seccompNotify == nil` gjelde for den stubben og alle påfølgende stubber.
- I `syscallThread.detach()` (`syscall_thread_amd64.go` og `syscall_thread_arm64.go`) setter `t.seccompNotify == nil` `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) på `amd64` (eller `regs.Regs[9] = _RUN_SYSCALL_LOOP` på `arm64`) i stedet for `_RUN_SECCOMP_LOOP` (`6`).
- I `syscallThread.syscall()` (`syscall_thread.go`) sender den indre Sentry stub-systemkall kun via delt minne og `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Varsle systemkalltråden om en ny systemkallforespørsel.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Vent på svar.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Fordi `SECCOMP_RET_TRAP`-filtre på gjestetråder kan stables vilkårlig dypt, og `syscallThread` faller tilbake til `_RUN_SYSCALL_LOOP` uten å be om en andre brukervarslingslytter, kjører `gvx` rent inne i `runsc` og støtter rekursiv nesting (`rungvx` inne i `rungvx`). I tillegg tilpasser `gvx`s `systrap`-plattform seg nyanser i ytre `runsc`, inkludert rekkefølge for faste kartlegginger, null feilkoder, `ARCH_SET_GS` som fjerner ytre patcher, og avmapping rundt den ytre Sentrys låste tabell for systemkallpatching (`0x60000` til `0x65000`, slik at `EPERM` ved `munmap`/`mseal` unngås).

> **Notater om nestet plattform (`docs/cli.md`)**: Bruk alltid en statisk lenket `rungvx`-binær (`CGO_ENABLED=0`) inne i minimale containerimages. `rungvx` i `rungvx` fungerer på både `linux/amd64` og `linux/arm64` (samt macOS `hvf`-verter, tregere). Inne i upstream Docker `runsc` (`--platform=kvm` og `--platform=systrap`) lykkes nestede kjøringer på `linux/amd64` (send `-lockdown=false` hvis din ytre `runsc`-build avviser stabling av indre Landlock/seccomp; isolasjonen i ytre `runsc` håndheves fortsatt fullt ut). På `linux/arm64` utelater upstream `runsc` for øyeblikket `fpsimd_context` fra signalrammer, noe som fører til avslutningskode `137` for indre stub.

### 2. Native `overlayfs` på enkeltfil-`ext4lite`-volumer

For å unngå å montere `overlayfs` oppå den ytre gVisor-containerens `gofer` (`9p`/`lisafs`)-rotfilsystem, støtter `-v gvx-docker:/var/lib/docker` `/var/lib/docker` med `gvx`s interne **`ext4lite`**-filsystem lagret i én vanlig fil (`gvx-docker.ext4`).

For ytre `runsc` er `gvx-docker.ext4` bare én vanlig fil som tilgås via `pread64(2)` og `pwrite64(2)`. Inne i `gvx` gir `ext4lite` et JBD2-journalført `ext4`-filsystem med `trusted.overlay.*`- og `security.capability`-utvidede attributter, whiteout-noder for tegnenheter (`0:0`), `d_type`-katalogoppføringer og `RENAME_EXCHANGE`, slik at den indre `dockerd` kan bruke sin opprinnelige `overlayfs`-lagringsdriver.

### 3. Selvstendig `netstack` med `docker0` og `iptables-legacy`

Inne i `gvx` samhandler ikke `dockerd` med den ytre `runsc`-containerens nettverksgrensesnitt eller netfilter-tabeller. I stedet:

- oppretter `dockerd` sin `docker0`-bro og `veth`-par inne i `gvx`s egen `netstack` i brukerrom.
- kjører alle `iptables-legacy`-regler (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) mot `gvx`s interne netfilter-implementasjon.
- monterer nestede `runc`-containere sine `/proc`-, `/sys`- og `/sys/fs/cgroup`-hierarkier inne i `gvx`s `VFS2`-monteringstabell i minnet, og kaller aldri det ytre `runsc`-systemkallet `mount(2)`.

---

## Verifisere nestet `docker:dind` inne i `gVisor` (eller `gvx` i `gvx`)

Du kan verifisere begge scenarioene (`rungvx` inne i `runsc` på `linux/amd64`, eller `rungvx` inne i `rungvx` på `linux/amd64` og `linux/arm64`) med følgende kommandoer:

```sh
# Inne i en ytre gVisor (runsc)-container eller en ytre rungvx-container:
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

# Verifiser at den indre Docker-daemonen bruker native overlayfs (ikke vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Utdata: Storage Driver: overlayfs

# Kjør et flerlags-bygg og en nestet container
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

## Mer lesestoff i denne serien

1. **[gvx: Kjøring av Linux-containere, Docker og Kubernetes i én uprivilegert prosess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Oversikt over `gvx` på tvers av Windows (`whpx`, `systrap`), macOS (`hvf`) og Linux (`systrap`).
2. **[Kjøre Docker, docker build og docker compose uten root eller brukernavnrom](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hvordan `gvx` kjører `docker:dind` når `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokkert.
3. **[Docker-in-Docker inne i gVisor og nestede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (dette innlegget)
4. **[Raske isolerte Docker-miljøer for RL-utrullinger av AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Hvordan bruke `gvx` og enkeltfil `ext4lite`-øyeblikksbilder med copy-on-write for å kjøre hundrevis av parallelle `SWE-bench`- og RL-utrullingsmiljøer med tilbakestillinger på 100 millisekunder.
