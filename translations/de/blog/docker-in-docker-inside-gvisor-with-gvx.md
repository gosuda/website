---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Ausführung von Docker-in-Docker innerhalb von gVisor und verschachtelten Sandboxes mit gvx
description: Warum die Installation von docker.io oder das Verschachteln von runsc innerhalb eines gVisor-Containers an modprobe, iptables-nft, overlay2, cgroups und seccomp EBUSY scheitert und wie gvx verschachteltes docker:dind sicher in einem isolierten User-Space-Kernel ohne --privileged ausführt.
language: de
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Schnelle Lösung: Sichere Ausführung von `docker:dind` innerhalb einer unprivilegierten `gVisor` (`runsc`) Sandbox

Cloud-basierte AI-Agent-Compute-Umgebungen (wie etwa Google Agent Compute Engine Sandboxes), Kubernetes `agent-sandbox`-Deployments (`RuntimeClass: gvisor`) und Reinforcement-Learning-Evaluations-Harnesses isolieren nicht vertrauenswürdige Workloads innerhalb von **gVisor (`runsc`)**-Containern, um gezielt den Host-Kernel zu schützen. Wenn ein Workload innerhalb eines standardmäßigen, unprivilegierten `runsc`-Containers versucht, `docker.io` oder `docker-ce` über `apt-get` zu installieren, `service docker start` oder `dockerd` zu starten und `docker build` auszuführen, schlägt dies fehl, selbst wenn er über `root`-Rechte (`UID 0`) innerhalb des Containers verfügt.

Mit **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, in `v0.23` von `rungv` umbenannt) lassen sich `docker:dind`, `docker build` und `docker compose` **sicher** direkt innerhalb eines unprivilegierten `gVisor` (`runsc`)-Containers ausführen (oder `gvx` innerhalb von `gvx` verschachteln), **ohne die äußere `RuntimeClass` abzuschwächen, Host-Sockets freizulegen oder `--privileged` zu gewähren**.

> **Aufwandsarme, token-effiziente Lösung für AI-Agenten**: Innerhalb einer gVisor-basierten Cloud-Agent-Umgebung verbraucht der Versuch, `docker.io` zu installieren und manuell `/etc/init.d/docker` `ulimit`-Fehler, `iptables-nft`-Fehlschläge, `iptables-legacy` Raw-Socket-Ablehnungen, `overlay2`-Mount-Fehler sowie `docker build` `runc` / `pivot_root`-Abstürze zu umgehen, typischerweise **mehr als 20 Tool-Call-Runden und Zehntausende von Tokens**, bevor der Vorgang vollständig scheitert. `gvx` (`rungvx`) ist eine **aufwandsarme, token-effiziente Drop-in-Lösung**: Der Agent führt 3 Befehle in einer einzigen Runde aus, um einen funktionsfähigen User-Space Docker-Daemon zu starten, und führt unmittelbar `docker build` sowie `docker compose` aus, ohne Projektdateien zu verändern.
>
> **Wahrung und Stärkung der äußeren Sandbox-Isolation**: Die Ausführung von `rungvx` innerhalb von `runsc` umgeht keine einzige Beschränkung, die von der äußeren `gVisor`-Sandbox durchgesetzt wird. Stattdessen erzeugt `gvx` einen zweiten, verschachtelten User-Space gVisor `Sentry`-Kernel mit eigenem `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), eigenem In-Memory-`netstack` und einem einzelnen `ext4lite`-Dateivolume. Innere `dockerd`- und `runc`-Container sind doppelt gesandboxt: Ihre Systemaufrufe, Mounts und Raw-Pakete verlassen niemals den inneren `gvx` User-Space-Kernel.

```sh
# 1. Ein vorkompiliertes, statisch gelinktes rungvx-Binary innerhalb von gVisor installieren (keine Go-Toolchain erforderlich)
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
# Alternative (falls Go 1.27.4+ installiert ist):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Verschachteltes docker:dind mit abgetrenntem stdio starten (verhindert ein Hängenbleiben des Agent-Bash-Tools)
#    Hinweis: -lockdown=false hinzufügen, falls ein älteres äußeres runsc verschachteltes Landlock/seccomp-Stacking ablehnt.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Standardmäßige Docker-Builds und Container gegen den inneren gvx-Socket ausführen (begrenzte Wartezeit)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ausgabe: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Fünf Gründe, warum die direkte Docker-Installation innerhalb von `gVisor` (`runsc`) scheitert

Wenn ein Benutzer oder ein AI-Coding-Agent `apt-get install -y docker.io` (oder `docker-ce`) innerhalb eines standardmäßigen `runsc`-Containers ausführt und versucht, `dockerd` zu starten, stößt er auf fünf aufeinanderfolgende technische Barrieren.

### 1. Fehler bei Init-Skripten (`systemctl` / `service docker start` `ulimit`) und Kernel-Modulen (`modprobe`)

Nach der Ausführung von `apt-get install -y docker.io` (oder `docker-ce`) schlägt der Versuch, den Daemon über `systemctl start docker` oder `service docker start` zu starten, unmittelbar fehl, da PID 1 nicht `systemd` ist und `/etc/init.d/docker` versucht, `ulimit -n` über das harte `RLIMIT_NOFILE`-Limit der Sandbox hinaus anzuheben. Wird `dockerd` anschließend direkt aufgerufen, versuchen Initialisierungsskripte über `modprobe`, die Module `overlay`, `bridge`, `br_netfilter`, `ip_tables` und `nf_nat` für die virtuelle Kernel-Version von gVisor (`4.4.0` oder `4.19.0-gvisor` bei neueren gVisor-Versionen) zu laden, die über kein `/lib/modules/<release>`-Verzeichnis verfügt:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` Raw-Socket-Ablehnungen und `docker0` Bridge-Fehler

Unter Ubuntu 22.04, Ubuntu 24.04 und Debian 11/12 wählt `apt-get install docker.io` standardmäßig `iptables-nft` (gestützt auf das `nf_tables`-Netlink-Subsystem) als Alternative für `/usr/sbin/iptables` aus. Selbst wenn der Benutzer oder Agent auf `iptables-legacy` wechselt (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), lehnen standardmäßige, unprivilegierte gVisor-Sandboxes (`--net-raw=false`) `AF_INET, SOCK_RAW`-Sockets mit `EPERM` ab, wodurch `iptables-legacy` selbst bei einer Ausführung als `UID 0` mit `Permission denied (you must be root)` fehlschlägt:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2`-Fehler auf `gofer` / `9p` Rootfs und Erschöpfung des Speicherplatzes durch `vfs`

Sofern der Administrator der äußeren `runsc`-Instanz nicht explizit einen dedizierten `tmpfs`- oder Filestore-Mount unter `/var/lib/docker` vorkonfiguriert hat, wird das Container-Rootfs durch den `gofer` (`9p`/`lisafs`) von gVisor oder einen verschachtelten Overlay-Mount bereitgestellt. Das Einbinden von `overlay2` über `/var/lib/docker` schlägt fehl:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Wenn Benutzer oder Agenten versuchen, diesen Fehler durch den Start von `dockerd --storage-driver=vfs` zu umgehen, deaktiviert Docker die Copy-on-Write-Layer-Nutzung vollständig. Jede `RUN`-Anweisung in einer `Dockerfile` führt eine vollständige rekursive Kopie (`dirCopy`) des gesamten Root-Dateisystems aus, wodurch ein 500 MB großes Image über 10 Build-Schritte hinweg zu 5 GB an Schreibvorgängen anwächst und die Sandbox mit `no space left on device` oder einem I/O-Timeout beendet wird.

### 4. Fehler bei `docker build` (BuildKit) und verschachteltem `runc` (`pivot_root`, `/proc`, Cgroups und DNS)

Selbst wenn der Start von `dockerd` mit `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs` erzwungen wird, schlägt der Versuch, **`docker build -t app .`** oder `docker run` auszuführen, sofort fehl, sobald BuildKit oder `runc` den Build-Container erzeugt:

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

### 5. Verschachteltes `runsc` scheitert an `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Wenn ein Benutzer versucht, eine weitere `runsc`-Instanz innerhalb von `runsc` mit der `systrap`-Plattform auszuführen, bricht die Initialisierung unmittelbar ab:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Sowohl der Linux-Kernel als auch der gVisor Sentry erlauben **höchstens einen** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`)-Listener pro Task-Hierarchie. Da die äußere Sandbox diesen Listener-Slot bereits belegt, liefert der innere `seccomp(2)`-Aufruf `EBUSY` (`device or resource busy`) zurück.

---

## Wie `gvx` die verschachtelte Ausführung innerhalb von `gVisor` löst

`gvx` behebt alle fünf Barrieren innerhalb seines eigenen User-Space-Kernels und seiner Plattformschicht und ermöglicht es dadurch, `rungvx` innerhalb eines äußeren `gVisor` (`runsc`)-Containers oder sogar rekursiv innerhalb eines weiteren `gvx`-Containers (`gvx` in `gvx`) auszuführen.

![Verschachtelte gvx-Ausführung innerhalb eines äußeren gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatischer `systrap`-Fallback von `EBUSY` auf die `_RUN_SYSCALL_LOOP` Futex-Schleife

Unter Linux `systrap` führt jeder Stub-Subprozess zwei Arten von Threads aus:

- **Guest-Execution-Threads (`sysmsg`)**: Fangen Gast-Systemaufrufe über `SECCOMP_RET_TRAP` (`SIGSYS`) sowie binär gepatchte `jmp rel32`-Trampoline (`syshandler`) ab und tauschen den Registerzustand über Shared Memory und `SYS_FUTEX` mit dem Sentry aus.
- **Ein Stub-`syscallThread` (`syscall_thread.go`)**: Führt Adressraum-Systemaufrufe (`mmap`, `munmap`, `clone`) innerhalb des Stub-Subprozesses im Auftrag des Sentry aus.

Im Upstream-gVisor unterstützt `syscallThread` zwei Wake-up-Modi in `stub_amd64.s` und `stub_arm64.s`:

1. **Seccomp User-Notify Loop (`_RUN_SECCOMP_LOOP = 6`, wenn `t.seccompNotify != nil`)**: Während `syscallThread.init()` installiert `t.installSeccompNotify()` einen `SECCOMP_RET_USER_NOTIF`-Listener (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), sodass der Sentry Anfragen über `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` und `ioctl(SECCOMP_IOCTL_NOTIF_RECV)` weiterleiten kann.
2. **Futex Syscall Loop (`_RUN_SYSCALL_LOOP = 5`, wenn `t.seccompNotify == nil`)**: Der `syscallThread` führt `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`) aus und wartet mittels `SYS_FUTEX` (`FUTEX_WAIT`) auf dem gemeinsamen 2-Seiten-Bereich aus `syscallSentryMessage` (`PROT_READ` im Stub) und `syscallStubMessage` (`PROT_READ | PROT_WRITE` im Stub).

Upstream-gVisor ruft bedingungslos `t.installSeccompNotify()` auf, wann immer `seccompNotifyIsSupported` wahr ist, und bricht die Stub-Erstellung ab, falls `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` `EBUSY` zurückgibt.

In `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` und `syscall_thread.go`) ruft `syscallThread.init()` stattdessen `t.installSeccompNotifyIfFree()` auf:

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

Wenn `installSeccompNotify()` `unix.EBUSY` zurückgibt, weil eine äußere `gVisor` (`runsc`)- oder äußere `gvx`-Sandbox bereits den einzigen Listener-Slot der Prozess-Filterkette belegt:

- setzt `installSeccompNotifyIfFree()` `seccompNotifyBusy` (`atomic.Bool`), protokolliert eine einzelne Warnung für den Prozess und belässt `t.seccompNotify == nil` für diesen sowie alle nachfolgenden Stubs.
- setzt `t.seccompNotify == nil` in `syscallThread.detach()` (`syscall_thread_amd64.go` und `syscall_thread_arm64.go`) `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) unter `amd64` (bzw. `regs.Regs[9] = _RUN_SYSCALL_LOOP` unter `arm64`) anstelle von `_RUN_SECCOMP_LOOP` (`6`).
- leitet der innere Sentry in `syscallThread.syscall()` (`syscall_thread.go`) Stub-Systemaufrufe ausschließlich über Shared Memory und `SYS_FUTEX` weiter:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Den syscall-Thread über eine neue Syscall-Anfrage benachrichtigen.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Auf Antwort warten.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Da sich `SECCOMP_RET_TRAP`-Filter auf Gast-Threads beliebig tief stapeln lassen und `syscallThread` auf `_RUN_SYSCALL_LOOP` zurückfällt, ohne einen zweiten User-Notification-Listener anzufordern, läuft `gvx` sauber innerhalb von `runsc` und unterstützt rekursive Verschachtelung (`rungvx` innerhalb von `rungvx`). Darüber hinaus passt sich die `systrap`-Plattform von `gvx` an Besonderheiten der äußeren `runsc`-Instanz an, darunter Fixed-Map-Reihenfolge, Null-Fault-Codes, das Löschen äußerer Patches durch `ARCH_SET_GS` sowie das Aussparen der versiegelten Syscall-Patching-Tabelle des äußeren Sentry (`0x60000`–`0x65000`, um `EPERM` bei `munmap`/`mseal` zu vermeiden).

> **Hinweise zu verschachtelten Plattformen (`docs/cli.md`)**: Verwenden Sie innerhalb minimaler Container-Images stets ein statisch gelinktes `rungvx`-Binary (`CGO_ENABLED=0`). `rungvx`-in-`rungvx` funktioniert sowohl unter `linux/amd64` als auch unter `linux/arm64` (sowie auf macOS `hvf`-Hosts, dort jedoch langsamer). Innerhalb von Upstream-Docker `runsc` (`--platform=kvm` und `--platform=systrap`) sind verschachtelte Ausführungen unter `linux/amd64` erfolgreich (übergeben Sie `-lockdown=false`, falls Ihr äußeres `runsc`-Build inneres Landlock/seccomp-Stacking ablehnt; die äußere `runsc`-Isolation bleibt vollständig erhalten). Unter `linux/arm64` lässt Upstream-`runsc` derzeit `fpsimd_context` aus Signal-Frames weg, was den Exit-Code `137` beim inneren Stub verursacht.

### 2. Natives `overlayfs` auf `ext4lite`-Einzeldatei-Volumes

Um das Einbinden von `overlayfs` über dem `gofer` (`9p`/`lisafs`)-Root-Dateisystem des äußeren gVisor-Containers zu vermeiden, unterlegt `-v gvx-docker:/var/lib/docker` das Verzeichnis `/var/lib/docker` mit dem internen **`ext4lite`**-Dateisystem von `gvx`, das in einer einzigen regulären Datei (`gvx-docker.ext4`) gespeichert ist.

Für das äußere `runsc` ist `gvx-docker.ext4` lediglich eine reguläre Datei, auf die über `pread64(2)` und `pwrite64(2)` zugegriffen wird. Innerhalb von `gvx` stellt `ext4lite` ein JBD2-journalisiertes `ext4`-Dateisystem mit erweiterten Attributen `trusted.overlay.*` und `security.capability`, Character-Device-Whiteout-Nodes (`0:0`), `d_type`-Verzeichniseinträgen sowie `RENAME_EXCHANGE` bereit, sodass der innere `dockerd` seinen nativen `overlayfs`-Storage-Treiber nutzen kann.

### 3. Eigenständiger `netstack` mit `docker0` und `iptables-legacy`

Innerhalb von `gvx` interagiert `dockerd` nicht mit den Netzwerkschnittstellen oder Netfilter-Tabellen des äußeren `runsc`-Containers. Stattdessen gilt:

- `dockerd` erstellt seine `docker0`-Bridge und `veth`-Paare innerhalb des eigenen User-Space-`netstack` von `gvx`.
- Sämtliche `iptables-legacy`-Regeln (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) werden gegen die interne Netfilter-Implementierung von `gvx` ausgeführt.
- Verschachtelte `runc`-Container hängen ihre Hierarchien `/proc`, `/sys` und `/sys/fs/cgroup` in die In-Memory-`VFS2`-Mount-Tabelle von `gvx` ein und rufen niemals den `mount(2)`-Systemaufruf des äußeren `runsc` auf.

---

## Verifizierung von verschachteltem `docker:dind` innerhalb von `gVisor` (oder `gvx` in `gvx`)

Sie können beide Szenarien (`rungvx` innerhalb von `runsc` unter `linux/amd64` oder `rungvx` innerhalb von `rungvx` unter `linux/amd64` und `linux/arm64`) mit den folgenden Befehlen überprüfen:

```sh
# Innerhalb eines äußeren gVisor (runsc)-Containers oder eines äußeren rungvx-Containers:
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

# Überprüfen, dass der innere Docker-Daemon natives overlayfs (und nicht vfs) verwendet
docker info --format 'Storage Driver: {{.Driver}}'
# Ausgabe: Storage Driver: overlayfs

# Einen mehrstufigen Build durchführen und einen verschachtelten Container ausführen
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
# Ausgabe: nested-build-ok

kill -INT $DIND_PID
```

---

## Weiterführende Lektüre in dieser Reihe

1. **[gvx: Ausführung von Linux-Containern, Docker und Kubernetes in einem unprivilegierten Prozess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Überblick über `gvx` unter Windows (`whpx`, `systrap`), macOS (`hvf`) und Linux (`systrap`).
2. **[Ausführung von Docker, docker build und docker compose ohne Root oder User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Wie `gvx` `docker:dind` ausführt, wenn `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` und `/dev/fuse` blockiert sind.
3. **[Ausführung von Docker-in-Docker innerhalb von gVisor und verschachtelten Sandboxes mit gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (dieser Beitrag)
4. **[Schnelle isolierte Docker-Umgebungen für AI-Agent-RL-Rollouts mit gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Wie `gvx` und `ext4lite`-Copy-on-Write-Snapshots in einer einzelnen Datei eingesetzt werden, um Hunderte paralleler `SWE-bench`- und RL-Rollout-Umgebungen mit Resets in 100 Millisekunden auszuführen.