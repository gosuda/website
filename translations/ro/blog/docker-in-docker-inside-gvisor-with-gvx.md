---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Rularea Docker-in-Docker în interiorul gVisor și al sandbox-urilor imbricate cu gvx
description: De ce instalarea docker.io sau imbricarea runsc în interiorul unui container gVisor eșuează în cazul modprobe, iptables-nft, overlay2, cgroups și seccomp EBUSY, și modul în care gvx rulează în siguranță docker:dind imbricat într-un nucleu izolat din spațiul utilizatorului, fără --privileged.
language: ro
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Soluție rapidă: rularea securizată a `docker:dind` într-un sandbox `gVisor` (`runsc`) fără privilegii

Mediile de calcul pentru agenți AI din cloud (precum sandboxurile Google Agent Compute Engine), implementările Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) și harnessurile de evaluare pentru învățarea prin întărire izolează sarcinile de lucru neverificate în containere **gVisor (`runsc`)**, în special pentru a proteja kernelul gazdă. Atunci când o sarcină de lucru dintr-un container `runsc` implicit, fără privilegii, încearcă să instaleze `docker.io` sau `docker-ce` prin `apt-get`, să pornească `service docker start` sau `dockerd` și să ruleze `docker build`, operațiunea eșuează, chiar dacă procesul rulează ca `root` (`UID 0`) în interiorul containerului.

Cu **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, redenumit din `rungv` în `v0.23`), puteți rula **în siguranță** `docker:dind`, `docker build` și `docker compose` direct într-un container `gVisor` (`runsc`) fără privilegii (sau puteți imbrica `gvx` în `gvx`), **fără a slăbi `RuntimeClass` extern, fără a expune socketuri ale gazdei și fără a acorda `--privileged`**.

> **Soluție cu efort redus și eficientă din punct de vedere al tokenilor pentru agenții AI**: într-un mediu cloud pentru agenți, bazat pe gVisor, încercarea de a instala `docker.io` și de a ocoli manual erorile `ulimit` din `/etc/init.d/docker`, eșecurile `iptables-nft`, refuzurile socketurilor brute `iptables-legacy`, erorile de montare `overlay2` și blocajele `runc` / `pivot_root` din `docker build` consumă, de regulă, **peste 20 de ture de apeluri de unelte și zeci de mii de tokeni** înainte de un eșec complet. `gvx` (`rungvx`) este o **soluție de tip drop-in, cu efort redus și eficientă din punct de vedere al tokenilor**: agentul rulează 3 comenzi într-o singură tură pentru a porni un daemon Docker funcțional în spațiul utilizator și execută imediat `docker build` și `docker compose`, fără a modifica fișierele proiectului.
>
> **Păstrarea și consolidarea izolării sandboxului extern**: rularea `rungvx` în interiorul `runsc` nu ocolește nicio restricție impusă de sandboxul extern gVisor. Dimpotrivă, `gvx` creează un al doilea kernel gVisor `Sentry` imbricat, în spațiul utilizator, cu propriul `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), propriul `netstack` în memorie și un volum `ext4lite` dintr-un singur fișier. Containerele interne `dockerd` și `runc` sunt izolate dublu: apelurile lor de sistem, montările și pachetele brute nu părăsesc niciodată kernelul intern `gvx` din spațiul utilizator.

```sh
# 1. Instalați un binar rungvx precompilat, linkat static, în interiorul gVisor (nu este necesar un toolchain Go)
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
# Alternativă (dacă este instalat Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Porniți docker:dind imbricat, cu stdio detașat (previne blocajele uneltei bash a agentului)
#    Sfat: adăugați -lockdown=false dacă un runsc extern mai vechi respinge stivuirea Landlock/seccomp imbricată.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Rulați build-uri și containere Docker standard prin socketul gvx intern (așteptare limitată)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ieșire: overlayfs Alpine Linux ... (containerizat)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Cinci motive pentru care instalarea directă a Docker eșuează în `gVisor` (`runsc`)

Atunci când un utilizator sau un agent de programare AI rulează `apt-get install -y docker.io` (sau `docker-ce`) într-un container `runsc` standard și încearcă să pornească `dockerd`, întâlnește cinci bariere tehnice succesive.

### 1. Eșecuri ale scriptului de inițializare (`systemctl` / `service docker start`, `ulimit`) și ale modulelor kernel (`modprobe`)

După rularea `apt-get install -y docker.io` (sau `docker-ce`), încercarea de a porni daemonul prin `systemctl start docker` sau `service docker start` eșuează imediat, deoarece PID 1 nu este `systemd`, iar `/etc/init.d/docker` încearcă să ridice `ulimit -n` peste plafonul strict `RLIMIT_NOFILE` al sandboxului. Când `dockerd` este apoi invocat direct, scripturile de inițializare apelează `modprobe` pentru a încărca `overlay`, `bridge`, `br_netfilter`, `ip_tables` și `nf_nat` în raport cu versiunea virtuală a kernelului gVisor (`4.4.0`, sau `4.19.0-gvisor` în versiunile mai noi de gVisor), care nu dispune de un director `/lib/modules/<release>`:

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

### 2. Refuzurile `iptables-nft` (Netlink `nf_tables`), ale socketurilor brute `iptables-legacy` și eșecurile podului `docker0`

Pe Ubuntu 22.04, Ubuntu 24.04 și Debian 11/12, `apt-get install docker.io` selectează `iptables-nft` (bazat pe subsistemul netlink `nf_tables`) ca alternativă implicită pentru `/usr/sbin/iptables`. Mai mult, chiar dacă utilizatorul sau agentul trece la `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), sandboxurile gVisor implicite fără privilegii (`--net-raw=false`) resping socketurile `AF_INET, SOCK_RAW` cu `EPERM`, ceea ce face ca `iptables-legacy` să eșueze cu `Permission denied (you must be root)`, chiar și atunci când rulează ca `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Eșecul `overlay2` pe rootfs-ul `gofer` / `9p` și epuizarea discului în modul `vfs`

Dacă administratorul extern `runsc` nu a configurat explicit un punct de montare `tmpfs` sau filestore dedicat la `/var/lib/docker`, rootfs-ul containerului este susținut de `gofer` (`9p`/`lisafs`) din gVisor sau de o montare overlay imbricată. Montarea `overlay2` peste `/var/lib/docker` eșuează:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Atunci când utilizatorii sau agenții încearcă să ocolească această eroare pornind `dockerd --storage-driver=vfs`, Docker dezactivează complet partajarea straturilor Copy-on-Write. Fiecare instrucțiune `RUN` dintr-un `Dockerfile` efectuează o copiere recursivă completă (`dirCopy`) a întregului sistem de fișiere rădăcină, transformând o imagine de 500 MB, pe 10 pași de build, în 5 GB de scrieri și determinând terminarea sandboxului cu `no space left on device` sau cu un timeout de I/O.

### 4. Eșecurile `docker build` (BuildKit) și ale `runc` imbricat (`pivot_root`, `/proc`, cgroups și DNS)

Chiar dacă `dockerd` este forțat să pornească prin `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, încercarea de a rula **`docker build -t app .`** sau `docker run` eșuează imediat, atunci când BuildKit sau `runc` lansează containerul de build:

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

### 5. `runsc` imbricat eșuează cu `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Dacă un utilizator încearcă să ruleze o altă instanță `runsc` în interiorul unui `runsc`, folosind platforma `systrap`, inițializarea se oprește imediat:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Atât kernelul Linux, cât și Sentry-ul gVisor permit **cel mult un** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) per ierarhie de task-uri. Deoarece sandboxul extern deține deja slotul pentru acest listener, apelul intern `seccomp(2)` returnează `EBUSY` (`device or resource busy`).

---

## Cum rezolvă `gvx` execuția imbricată în `gVisor`

`gvx` abordează toate cele cinci bariere în propriul kernel din spațiul utilizator și în propriul strat de platformă, permițând `rungvx` să ruleze într-un container extern `gVisor` (`runsc`) sau chiar recursiv în alt container `gvx` (`gvx` în `gvx`).

![Execuție gvx imbricată în gVisor extern](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Trecerea automată la `systrap` de la `EBUSY` la bucla futex `_RUN_SYSCALL_LOOP`

În `systrap` pe Linux, fiecare subproces stub rulează două tipuri de fire de execuție:

- **Firele de execuție ale oaspetelui (`sysmsg`)**: captează apelurile de sistem ale oaspetelui prin `SECCOMP_RET_TRAP` (`SIGSYS`) și prin trampoline `jmp rel32` modificate binar (`syshandler`), schimbând starea registrelor cu Sentry-ul prin memorie partajată și `SYS_FUTEX`.
- **Un `syscallThread` stub (`syscall_thread.go`)**: execută în subprocesul stub apeluri de sistem care țin de spațiul de adrese (`mmap`, `munmap`, `clone`), în numele Sentry-ului.

În gVisor-ul upstream, `syscallThread` acceptă două moduri de trezire în `stub_amd64.s` și `stub_arm64.s`:

1. **Bucla seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, când `t.seccompNotify != nil`)**: în timpul `syscallThread.init()`, `t.installSeccompNotify()` instalează un listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), astfel încât Sentry-ul să poată trimite cereri prin `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` și `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Bucla de apeluri de sistem futex (`_RUN_SYSCALL_LOOP = 5`, când `t.seccompNotify == nil`)**: `syscallThread` rulează `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), așteptând pe `SYS_FUTEX` (`FUTEX_WAIT`) peste regiunea partajată de 2 pagini, `syscallSentryMessage` (`PROT_READ` în stub) și `syscallStubMessage` (`PROT_READ | PROT_WRITE` în stub).

gVisor-ul upstream apelează necondiționat `t.installSeccompNotify()` ori de câte ori `seccompNotifyIsSupported` este adevărat și abandonează crearea stub-ului dacă `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` returnează `EBUSY`.

În `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` și `syscall_thread.go`), `syscallThread.init()` apelează `t.installSeccompNotifyIfFree()`:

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

Atunci când `installSeccompNotify()` returnează `unix.EBUSY` deoarece un sandbox extern `gVisor` (`runsc`) sau extern `gvx` deține deja slotul unic de listener din lanțul de filtre al procesului:

- `installSeccompNotifyIfFree()` setează `seccompNotifyBusy` (`atomic.Bool`), înregistrează un singur avertisment pentru proces și lasă `t.seccompNotify == nil` pentru acest stub și pentru toate stub-urile ulterioare.
- În `syscallThread.detach()` (`syscall_thread_amd64.go` și `syscall_thread_arm64.go`), `t.seccompNotify == nil` setează `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) pe `amd64` (sau `regs.Regs[9] = _RUN_SYSCALL_LOOP` pe `arm64`), în loc de `_RUN_SECCOMP_LOOP` (`6`).
- În `syscallThread.syscall()` (`syscall_thread.go`), Sentry-ul intern trimite apelurile de sistem ale stub-ului exclusiv prin memorie partajată și `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Notifică firul de execuție al syscall-urilor despre o nouă cerere de apel de sistem.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Așteaptă răspunsul.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Deoarece filtrele `SECCOMP_RET_TRAP` ale firelor de execuție ale oaspetelui pot fi stivuite arbitrar de adânc, iar `syscallThread` revine la `_RUN_SYSCALL_LOOP` fără a solicita un al doilea listener de notificare utilizator, `gvx` rulează curat în interiorul `runsc` și suportă imbricarea recursivă (`rungvx` în `rungvx`). În plus, platforma `systrap` a `gvx` se adaptează particularităților sandboxului extern `runsc`, inclusiv ordinii fixe a mapărilor, codurilor de eroare zero, `ARCH_SET_GS`, care șterge patch-urile externe, și demapării în jurul tabelului sigilat de patch-uri pentru apeluri de sistem al Sentry-ului extern (`0x60000`–`0x65000`), evitând astfel `EPERM` la `munmap`/`mseal`.

> **Note privind platforma imbricată (`docs/cli.md`)**: utilizați întotdeauna un binar `rungvx` linkat static (`CGO_ENABLED=0`) în imaginile de container minimale. `rungvx` în `rungvx` funcționează atât pe `linux/amd64`, cât și pe `linux/arm64` (precum și pe gazde macOS cu `hvf`, mai lent). În interiorul `runsc` Docker upstream (`--platform=kvm` și `--platform=systrap`), rulările imbricate `linux/amd64` reușesc (transmiteți `-lockdown=false` dacă build-ul dumneavoastră extern `runsc` respinge stivuirea Landlock/seccomp interioară; izolarea externă `runsc` rămâne integral aplicată). Pe `linux/arm64`, `runsc` upstream omite în prezent `fpsimd_context` din cadrele de semnal, ceea ce determină ieșirea stub-ului intern cu codul `137`.

### 2. `overlayfs` nativ pe volume `ext4lite` dintr-un singur fișier

Pentru a evita montarea `overlayfs` peste rootfs-ul `gofer` (`9p`/`lisafs`) al containerului gVisor extern, `-v gvx-docker:/var/lib/docker` susține `/var/lib/docker` cu sistemul de fișiere intern `ext4lite` al `gvx`, stocat într-un singur fișier obișnuit (`gvx-docker.ext4`).

Pentru `runsc` extern, `gvx-docker.ext4` este doar un fișier obișnuit, accesat prin `pread64(2)` și `pwrite64(2)`. În interiorul `gvx`, `ext4lite` oferă un sistem de fișiere `ext4` cu jurnal JBD2, cu atribute extinse `trusted.overlay.*` și `security.capability`, noduri whiteout de tip dispozitiv caracter (`0:0`), intrări de director `d_type` și `RENAME_EXCHANGE`, permițând `dockerd` intern să își utilizeze driverul de stocare nativ `overlayfs`.

### 3. `netstack` autonom cu `docker0` și `iptables-legacy`

În interiorul `gvx`, `dockerd` nu interacționează cu interfețele de rețea sau cu tabelele netfilter ale containerului `runsc` extern. În schimb:

- `dockerd` creează puntea `docker0` și perechile `veth` în interiorul propriului `netstack` din spațiul utilizator al `gvx`.
- Toate regulile `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) se execută împotriva implementării netfilter interne a `gvx`.
- Containerele `runc` imbricate își montează ierarhiile `/proc`, `/sys` și `/sys/fs/cgroup` în tabela de montări `VFS2` din memoria `gvx`, fără a apela niciodată apelul de sistem `mount(2)` al `runsc` extern.

---

## Verificarea `docker:dind` imbricat în `gVisor` (sau `gvx` în `gvx`)

Puteți verifica ambele scenarii (`rungvx` în `runsc` pe `linux/amd64`, sau `rungvx` în `rungvx` pe `linux/amd64` și `linux/arm64`) cu următoarele comenzi:

```sh
# Într-un container gVisor extern (runsc) sau într-un container rungvx extern:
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

# Verificați că daemonul Docker intern utilizează overlayfs nativ (nu vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Ieșire: Storage Driver: overlayfs

# Rulați un build cu mai multe straturi și executați un container imbricat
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
# Ieșire: nested-build-ok

kill -INT $DIND_PID
```

---

## Lecturi suplimentare din această serie

1. **[gvx: Rularea containerelor Linux, Docker și Kubernetes într-un singur proces fără privilegii](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: prezentare generală a `gvx` pe Windows (`whpx`, `systrap`), macOS (`hvf`) și Linux (`systrap`).
2. **[Rularea Docker, docker build și docker compose fără root sau user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: modul în care `gvx` rulează `docker:dind` atunci când `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` și `/dev/fuse` sunt blocate.
3. **[Docker-in-Docker în gVisor și în sandboxuri imbricate cu gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (acest articol)
4. **[Medii Docker izolate și rapide pentru rollouturile de învățare prin întărire a agenților AI cu gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: cum se utilizează `gvx` și instantaneele copy-on-write `ext4lite` dintr-un singur fișier pentru a rula sute de medii paralele `SWE-bench` și rollouturi RL, cu resetări de 100 de milisecunde.
