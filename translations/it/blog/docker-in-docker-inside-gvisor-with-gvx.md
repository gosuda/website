---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Esecuzione di Docker-in-Docker all'interno di gVisor e Nested Sandboxes con gvx
description: Perché l'installazione di docker.io o l'annidamento di runsc all'interno di un container gVisor fallisce a causa di modprobe, iptables-nft, overlay2, cgroups e seccomp EBUSY, e in che modo gvx esegue in modo sicuro docker:dind annidato all'interno di un kernel isolato in user space senza --privileged.
language: it
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Soluzione rapida: esecuzione sicura di `docker:dind` all'interno di una sandbox `gVisor` (`runsc`) non privilegiata

Gli ambienti di calcolo per agenti AI in cloud (come le sandbox di Google Agent Compute Engine), i deployment Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) e gli harness di valutazione per il reinforcement learning isolano i carichi di lavoro non attendibili all'interno di container **gVisor (`runsc`)**, proprio per proteggere il kernel dell'host. Quando un carico di lavoro all'interno di un container `runsc` non privilegiato predefinito tenta di installare `docker.io` o `docker-ce` tramite `apt-get`, avviare `service docker start` o `dockerd` ed eseguire `docker build`, l'operazione fallisce anche se il processo dispone dei privilegi di `root` (`UID 0`) all'interno del container.

Con **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, rinominato da `rungv` nella `v0.23`), è possibile eseguire **in modo sicuro** `docker:dind`, `docker build` e `docker compose` direttamente all'interno di un container `gVisor` (`runsc`) non privilegiato (oppure annidare `gvx` dentro `gvx`), **senza indebolire il `RuntimeClass` esterno, esporre socket dell'host o concedere `--privileged`**.

> **Soluzione a basso sforzo e ottimizzata in termini di token per agenti AI**: all'interno di un ambiente cloud per agenti basato su gVisor, tentare di installare `docker.io` e aggirare manualmente errori di `ulimit` in `/etc/init.d/docker`, guasti di `iptables-nft`, rifiuti sui raw socket di `iptables-legacy`, errori di mount di `overlay2` e crash di `runc` / `pivot_root` durante `docker build` richiede in genere **oltre 20 turni di chiamate agli strumenti e decine di migliaia di token** prima di fallire del tutto. `gvx` (`rungvx`) è una **soluzione drop-in a basso sforzo e ottimizzata in termini di token**: l'agente esegue 3 comandi in un unico turno per avviare un daemon Docker funzionante in user space, e subito dopo esegue `docker build` e `docker compose` senza modificare i file del progetto.
>
> **Preservare e rafforzare l'isolamento della sandbox esterna**: eseguire `rungvx` all'interno di `runsc` non elude nessuna restrizione imposta dalla sandbox `gVisor` esterna. Al contrario, `gvx` crea un secondo kernel `Sentry` di gVisor annidato in user space, con il proprio `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), il proprio `netstack` in memoria e un volume `ext4lite` in un singolo file. I `dockerd` e i container `runc` interni sono sottoposti a doppio sandboxing: le loro system call, i mount e i pacchetti grezzi non escono mai dal kernel user-space di `gvx` interno.

```sh
# 1. Installa un binario rungvx precompilato e staticamente collegato all'interno di gVisor (non serve la toolchain Go)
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
# Alternativa (se Go 1.27.4+ è installato):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Avvia docker:dind annidato con stdio staccato (evita il blocco della bash dell'agente)
#    Suggerimento: aggiungi -lockdown=false se un runsc esterno più vecchio rifiuta la sovrapposizione di Landlock/seccomp annidati.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Esegui build e container Docker standard sul socket gvx interno (attesa limitata)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Output: overlayfs Alpine Linux ... (containerizzato)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Cinque motivi per cui l'installazione diretta di Docker fallisce all'interno di `gVisor` (`runsc`)

Quando un utente o un agente di coding AI esegue `apt-get install -y docker.io` (o `docker-ce`) all'interno di un container `runsc` standard e tenta di avviare `dockerd`, incontra cinque barriere tecniche in sequenza.

### 1. Fallimenti dello script di init (`systemctl` / `service docker start` `ulimit`) e del modulo del kernel (`modprobe`)

Dopo aver eseguito `apt-get install -y docker.io` (o `docker-ce`), il tentativo di avviare il daemon tramite `systemctl start docker` o `service docker start` fallisce immediatamente, perché il PID 1 non è `systemd` e `/etc/init.d/docker` tenta di alzare `ulimit -n` oltre il limite hard `RLIMIT_NOFILE` della sandbox. Quando `dockerd` viene invocato direttamente, gli script di inizializzazione chiamano `modprobe` per caricare `overlay`, `bridge`, `br_netfilter`, `ip_tables` e `nf_nat` rispetto alla versione del kernel virtuale di gVisor (`4.4.0`, oppure `4.19.0-gvisor` nelle release più recenti di gVisor), che non dispone di una directory `/lib/modules/<release>`:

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

### 2. `iptables-nft` (netlink `nf_tables`), rifiuti dei raw socket di `iptables-legacy` e fallimenti del bridge `docker0`

Su Ubuntu 22.04, Ubuntu 24.04 e Debian 11/12, `apt-get install docker.io` seleziona `iptables-nft` (basato sul sottosistema netlink `nf_tables`) come alternativa predefinita di `/usr/sbin/iptables`. Inoltre, anche se l'utente o l'agente passa a `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), le sandbox gVisor non privilegiate predefinite (`--net-raw=false`) rifiutano i socket `AF_INET, SOCK_RAW` con `EPERM`, facendo fallire `iptables-legacy` con `Permission denied (you must be root)` anche quando si opera come `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Fallimento di `overlay2` su rootfs `gofer` / `9p` ed esaurimento del disco con `vfs`

A meno che l'amministratore del `runsc` esterno non abbia configurato esplicitamente un mount dedicato `tmpfs` o filestore su `/var/lib/docker`, il rootfs del container è supportato da `gofer` di gVisor (`9p`/`lisafs`) oppure da un mount overlay annidato. Il mount di `overlay2` sopra `/var/lib/docker` fallisce:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Quando utenti o agenti tentano di aggirare questo errore avviando `dockerd --storage-driver=vfs`, Docker disabilita completamente la condivisione dei layer Copy-on-Write. Ogni istruzione `RUN` in un `Dockerfile` esegue una copia ricorsiva completa (`dirCopy`) dell'intero filesystem root, trasformando un'immagine da 500 MB distribuita su 10 passi di build in 5 GB di scritture e terminando la sandbox con `no space left on device` o con un timeout di I/O.

### 4. Fallimenti di `docker build` (BuildKit) e di `runc` annidato (`pivot_root`, `/proc`, cgroup e DNS)

Anche se `dockerd` viene forzato ad avviarsi con `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, il tentativo di eseguire **`docker build -t app .`** o `docker run` fallisce immediatamente quando BuildKit o `runc` avviano il container di build:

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

### 5. `runsc` annidato fallisce con `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Se un utente tenta di eseguire un'altra istanza di `runsc` all'interno di `runsc` usando la piattaforma `systrap`, l'inizializzazione si interrompe immediatamente:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Sia il kernel Linux sia il Sentry di gVisor consentono **al massimo un** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) per gerarchia di task. Poiché la sandbox esterna occupa già lo slot del listener, la chiamata interna `seccomp(2)` restituisce `EBUSY` (`device or resource busy`).

---

## Come `gvx` risolve l'esecuzione annidata all'interno di `gVisor`

`gvx` affronta tutte e cinque le barriere all'interno del proprio kernel user-space e del proprio layer di piattaforma, consentendo a `rungvx` di eseguire all'interno di un container `gVisor` (`runsc`) esterno, o persino ricorsivamente all'interno di un altro container `gvx` (`gvx` in `gvx`).

![Esecuzione annidata di gvx all'interno di gVisor esterno](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Fallback automatico di `systrap` dall'errore `EBUSY` al loop a futex `_RUN_SYSCALL_LOOP`

In `systrap` di Linux, ogni sottoprocesso stub esegue due tipi di thread:

- **Thread di esecuzione del guest (`sysmsg`)**: intercettano le system call del guest tramite `SECCOMP_RET_TRAP` (`SIGSYS`) e trampolini `jmp rel32` modificati nel binario (`syshandler`), scambiando lo stato dei registri con il Sentry tramite memoria condivisa e `SYS_FUTEX`.
- **Un `syscallThread` stub (`syscall_thread.go`)**: esegue le system call dello spazio di indirizzi (`mmap`, `munmap`, `clone`) all'interno del sottoprocesso stub per conto del Sentry.

In gVisor upstream, `syscallThread` supporta due modalità di risveglio in `stub_amd64.s` e `stub_arm64.s`:

1. **Loop seccomp user-notify (`_RUN_SECCOMP_LOOP = 6`, quando `t.seccompNotify != nil`)**: durante `syscallThread.init()`, `t.installSeccompNotify()` installa un listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), così il Sentry può inviare le richieste tramite `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` e `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Loop di system call a futex (`_RUN_SYSCALL_LOOP = 5`, quando `t.seccompNotify == nil`)**: il `syscallThread` esegue `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), mettendosi in attesa su `SYS_FUTEX` (`FUTEX_WAIT`) sulla regione condivisa di 2 pagine composta da `syscallSentryMessage` (`PROT_READ` nello stub) e `syscallStubMessage` (`PROT_READ | PROT_WRITE` nello stub).

gVisor upstream chiama incondizionatamente `t.installSeccompNotify()` ogni volta che `seccompNotifyIsSupported` è vero, e interrompe la creazione dello stub se `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` restituisce `EBUSY`.

In `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` e `syscall_thread.go`), `syscallThread.init()` chiama `t.installSeccompNotifyIfFree()`:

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

Quando `installSeccompNotify()` restituisce `unix.EBUSY` perché una sandbox `gVisor` (`runsc`) o `gvx` esterna occupa già l'unico slot listener della catena di filtri del processo:

- `installSeccompNotifyIfFree()` imposta `seccompNotifyBusy` (`atomic.Bool`), registra un solo avviso per processo e lascia `t.seccompNotify == nil` per quello stub e per tutti gli stub successivi.
- In `syscallThread.detach()` (`syscall_thread_amd64.go` e `syscall_thread_arm64.go`), con `t.seccompNotify == nil` viene impostato `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) su `amd64` (oppure `regs.Regs[9] = _RUN_SYSCALL_LOOP` su `arm64`) al posto di `_RUN_SECCOMP_LOOP` (`6`).
- In `syscallThread.syscall()` (`syscall_thread.go`), il Sentry interno invia le system call dello stub esclusivamente tramite memoria condivisa e `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Notify the syscall thread about a new syscall request.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Wait for reply.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Poiché i filtri `SECCOMP_RET_TRAP` sui thread del guest possono stratificarsi a piacere e `syscallThread` ricade su `_RUN_SYSCALL_LOOP` senza richiedere un secondo listener di user-notification, `gvx` funziona correttamente all'interno di `runsc` e supporta l'annidamento ricorsivo (`rungvx` dentro `rungvx`). Inoltre, la piattaforma `systrap` di `gvx` si adatta alle particolarità di `runsc` esterno, tra cui l'ordine delle mappature fisse, i codici di errore di fault pari a zero, la cancellazione delle patch esterne tramite `ARCH_SET_GS` e lo smappaggio intorno alla tabella sigillata di patch delle system call del Sentry esterno (`0x60000`–`0x65000`), evitando così `EPERM` su `munmap`/`mseal`.

> **Note sulla piattaforma annidata (`docs/cli.md`)**: usa sempre un binario `rungvx` staticamente collegato (`CGO_ENABLED=0`) all'interno di immagini container minimali. L'esecuzione di `rungvx` dentro `rungvx` funziona sia su `linux/amd64` sia su `linux/arm64` (così come su host macOS con `hvf`, più lenta). All'interno di `runsc` Docker upstream (`--platform=kvm` e `--platform=systrap`), le esecuzioni annidate su `linux/amd64` riescono (passa `-lockdown=false` se la tua build di `runsc` esterna rifiuta la sovrapposizione di Landlock/seccomp interna; l'isolamento di `runsc` esterno resta comunque completamente applicato). Su `linux/arm64`, `runsc` upstream omette attualmente `fpsimd_context` dai frame dei segnali, causando il codice di uscita `137` dello stub interno.

### 2. `overlayfs` nativo su volumi `ext4lite` a file singolo

Per evitare di montare `overlayfs` sopra il root filesystem `gofer` (`9p`/`lisafs`) del container `gVisor` esterno, `-v gvx-docker:/var/lib/docker` supporta `/var/lib/docker` con il filesystem interno **`ext4lite`** di `gvx`, memorizzato in un unico file regolare (`gvx-docker.ext4`).

Per `runsc` esterno, `gvx-docker.ext4` è semplicemente un file regolare a cui si accede tramite `pread64(2)` e `pwrite64(2)`. All'interno di `gvx`, `ext4lite` fornisce un filesystem `ext4` con journal JBD2, attributi estesi `trusted.overlay.*` e `security.capability`, nodi whiteout di dispositivi a caratteri (`0:0`), voci di directory `d_type` e `RENAME_EXCHANGE`, consentendo al `dockerd` interno di usare il proprio driver di storage nativo `overlayfs`.

### 3. `netstack` autonomo con `docker0` e `iptables-legacy`

All'interno di `gvx`, `dockerd` non interagisce con le interfacce di rete né con le tabelle netfilter del container `runsc` esterno. Invece:

- `dockerd` crea il proprio bridge `docker0` e le coppie `veth` all'interno del `netstack` user-space di `gvx`.
- Tutte le regole di `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) vengono eseguite sull'implementazione netfilter interna di `gvx`.
- I container `runc` annidati montano le proprie gerarchie `/proc`, `/sys` e `/sys/fs/cgroup` all'interno della tabella di mount `VFS2` in memoria di `gvx`, senza mai invocare la system call `mount(2)` di `runsc` esterno.

---

## Verifica di `docker:dind` annidato all'interno di `gVisor` (o di `gvx` in `gvx`)

È possibile verificare entrambi gli scenari (`rungvx` dentro `runsc` su `linux/amd64`, oppure `rungvx` dentro `rungvx` su `linux/amd64` e `linux/arm64`) con i seguenti comandi:

```sh
# All'interno di un container gVisor (runsc) esterno oppure di un container rungvx esterno:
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

# Verifica che il daemon Docker interno utilizzi overlayfs nativo (non vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Output: Storage Driver: overlayfs

# Esegui una build multi-layer ed avvia un container annidato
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
# Output: nested-build-ok

kill -INT $DIND_PID
```

---

## Ulteriori letture in questa serie

1. **[gvx: esecuzione di container Linux, Docker e Kubernetes in un unico processo non privilegiato](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: panoramica di `gvx` su Windows (`whpx`, `systrap`), macOS (`hvf`) e Linux (`systrap`).
2. **[Esecuzione di Docker, docker build e docker compose senza root o user namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: come `gvx` esegue `docker:dind` quando `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` sono bloccati.
3. **[Docker-in-Docker all'interno di gVisor e sandbox annidate con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (questo articolo)
4. **[Ambienti Docker isolati e veloci per i rollout RL di agenti AI con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: come usare `gvx` e snapshot copy-on-write `ext4lite` in file singolo per eseguire centinaia di ambienti paralleli SWE-bench e di rollout RL con reset da 100 millisecondi.
