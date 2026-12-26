---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Spouštění Docker-in-Docker uvnitř gVisor a Nested Sandboxes pomocí gvx
description: Proč instalace docker.io nebo vnořování runsc uvnitř kontejneru gVisor selhává kvůli modprobe, iptables-nft, overlay2, cgroups a chybě seccomp EBUSY a jak gvx bezpečně spouští vnořený docker:dind uvnitř izolovaného uživatelskoprostorového jádra bez použití --privileged.
language: cs
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Rychlé řešení: Bezpečné spouštění `docker:dind` uvnitř neprivilegovaného sandboxu `gVisor` (`runsc`)

Výpočetní prostředí cloudových AI agentů (například sandboxy Google Agent Compute Engine), nasazení Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) a evaluační prostředí pro posilované učení izolují nedůvěryhodné úlohy uvnitř kontejnerů **gVisor (`runsc`)**, a to konkrétně za účelem ochrany jádra hostitele. Když se úloha uvnitř výchozího neprivilegovaného kontejneru `runsc` pokusí nainstalovat `docker.io` nebo `docker-ce` pomocí `apt-get`, spustit `service docker start` nebo `dockerd` a provést `docker build`, selže, a to i tehdy, pokud má uvnitř kontejneru oprávnění `root` (`UID 0`).

S **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, přejmenovaným z `rungv` ve verzi `v0.23`) můžete **bezpečně** spouštět `docker:dind`, `docker build` a `docker compose` přímo uvnitř neprivilegovaného kontejneru `gVisor` (`runsc`) (nebo vnořit `gvx` do `gvx`) **bez oslabení vnější `RuntimeClass`, bez zpřístupnění hostitelských socketů a bez udělení `--privileged`**.

> **Nenáročné řešení úsporné z hlediska tokenů pro AI agenty**: Uvnitř cloudového agentského prostředí založeného na gVisor pokus o instalaci `docker.io` a ruční obcházení chyb `ulimit` v `/etc/init.d/docker`, selhání `iptables-nft`, odmítnutí surových socketů u `iptables-legacy`, chyby připojení `overlay2` a pády `runc` / `pivot_root` při `docker build` obvykle spotřebuje **více než 20 kroků volání nástrojů a desítky tisíc tokenů**, než zcela selže. `gvx` (`rungvx`) je **nenáročné a úsporné z hlediska tokenů náhradní řešení**: agent spustí 3 příkazy v jediném kroku, čímž nastartuje funkční Docker démon v uživatelském prostoru a ihned provede `docker build` a `docker compose`, aniž by upravoval soubory projektu.
>
> **Zachování a posílení izolace vnějšího sandboxu**: Spuštění `rungvx` uvnitř `runsc` neobejde ani jediné omezení vynucované vnějším sandboxem gVisor. Namísto toho `gvx` vytváří druhé, vnořené jádro `Sentry` gVisor v uživatelském prostoru, se svým vlastním `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), vlastním síťovým zásobníkem `netstack` v paměti a svazkem `ext4lite` tvořeným jediným souborem. Vnitřní kontejnery `dockerd` a `runc` jsou dvojitě izolované: jejich systémová volání, připojení a surové pakety nikdy neopouštějí vnitřní jádro `gvx` v uživatelském prostoru.

```sh
# 1. Instalace předem sestavené staticky linkované binárky rungvx uvnitř gVisor (Go toolchain není potřeba)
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
# Alternativa (pokud je nainstalován Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Spuštění vnořeného docker:dind s odpojeným stdio (zabraňuje zablokování nástroje bash agenta)
#    Tip: přidejte -lockdown=false, pokud starší vnější runsc odmítá vnořené skládání Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Spuštění standardních sestavení Dockeru a kontejnerů proti vnitřnímu socketu gvx (omezené čekání)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Výstup: overlayfs Alpine Linux ... (v kontejneru)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Pět důvodů, proč přímá instalace Dockeru selhává uvnitř `gVisor` (`runsc`)

Když uživatel nebo AI agent pro programování spustí `apt-get install -y docker.io` (nebo `docker-ce`) uvnitř standardního kontejneru `runsc` a pokusí se spustit `dockerd`, narazí postupně na pět technických překážek.

### 1. Selhání init skriptu (`systemctl` / `service docker start`, `ulimit`) a jaderných modulů (`modprobe`)

Po spuštění `apt-get install -y docker.io` (nebo `docker-ce`) se pokus o spuštění démona přes `systemctl start docker` nebo `service docker start` okamžitě nezdaří, protože PID 1 není `systemd` a `/etc/init.d/docker` se pokouší zvýšit `ulimit -n` nad tvrdý limit `RLIMIT_NOFILE` sandboxu. Když je pak `dockerd` spuštěn přímo, inicializační skripty volají `modprobe`, aby načetly `overlay`, `bridge`, `br_netfilter`, `ip_tables` a `nf_nat` proti virtuální verzi jádra gVisor (`4.4.0`, nebo `4.19.0-gvisor` u novějších vydání gVisor), která nemá adresář `/lib/modules/<release>`:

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

### 2. `iptables-nft` (netlink `nf_tables`), odmítnutí surových socketů u `iptables-legacy` a selhání mostu `docker0`

Na Ubuntu 22.04, Ubuntu 24.04 a Debianu 11/12 instalace `apt-get install docker.io` zvolí jako výchozí alternativu `/usr/sbin/iptables` nástroj `iptables-nft` (založený na netlink podsystému `nf_tables`). Navíc i kdyby uživatel nebo agent přepnul na `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), výchozí neprivilegované sandboxy gVisor (`--net-raw=false`) odmítnou sockety `AF_INET, SOCK_RAW` s chybou `EPERM`, což způsobí selhání `iptables-legacy` s hláškou `Permission denied (you must be root)` i tehdy, když běží jako `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Selhání `overlay2` na `gofer` / `9p` rootfs a vyčerpání disku při `vfs`

Pokud vnější správce `runsc` výslovně předem nenakonfiguroval vyhrazený `tmpfs` nebo filestore připojený v `/var/lib/docker`, je rootfs kontejneru podložen `gofer` gVisor (`9p`/`lisafs`) nebo vnořeným připojením overlay. Připojení `overlay2` nad `/var/lib/docker` selže:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Pokusí-li se uživatelé nebo agenti tuto chybu obejít spuštěním `dockerd --storage-driver=vfs`, Docker zcela vypne sdílení vrstev typu Copy-on-Write. Každá instrukce `RUN` v `Dockerfile` pak provede úplnou rekurzivní kopii (`dirCopy`) celého kořenového souborového systému, takže obraz o velikosti 500 MB se při 10 krocích sestavení promítne do 5 GB zápisů a sandbox skončí chybou `no space left on device` nebo časovým limitem I/O.

### 4. Selhání `docker build` (BuildKit) a vnořeného `runc` (`pivot_root`, `/proc`, cgroups a DNS)

I když je `dockerd` vynuceně spuštěn příkazem `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, pokus o spuštění **`docker build -t app .`** nebo `docker run` selže okamžitě, jakmile BuildKit nebo `runc` vytvoří sestavovací kontejner:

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

### 5. Vnořený `runsc` selhává s `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Pokud se uživatel pokusí spustit další instanci `runsc` uvnitř `runsc` s platformou `systrap`, inicializace se okamžitě přeruší:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Jak jádro Linuxu, tak Sentry gVisor povolují **nejvýše jeden** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) na hierarchii úloh. Protože vnější sandbox již drží tento slot listeneru, vnitřní volání `seccomp(2)` vrací `EBUSY` (`device or resource busy`).

---

## Jak `gvx` řeší vnořené spouštění uvnitř `gVisor`

`gvx` řeší všech pět překážek uvnitř svého vlastního jádra v uživatelském prostoru a ve vrstvě platformy, což umožňuje spustit `rungvx` uvnitř vnějšího kontejneru `gVisor` (`runsc`), nebo dokonce rekurzivně uvnitř dalšího kontejneru `gvx` (`gvx` v `gvx`).

![Vnořené spouštění gvx uvnitř vnějšího gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatický přechod systrap z `EBUSY` na futex smyčku `_RUN_SYSCALL_LOOP`

V Linuxu `systrap` každý podproces stubu spouští dva druhy vláken:

- **Vlákna pro vykonávání hostovského kódu (`sysmsg`)**: zachycují systémová volání hosta prostřednictvím `SECCOMP_RET_TRAP` (`SIGSYS`) a binárně patchovaných trampolín `jmp rel32` (`syshandler`), přičemž si se Sentry vyměňují stav registrů přes sdílenou paměť a `SYS_FUTEX`.
- **Stub `syscallThread` (`syscall_thread.go`)**: provádí systémová volání pro správu adresového prostoru (`mmap`, `munmap`, `clone`) uvnitř podprocesu stubu jménem Sentry.

V upstreamu gVisor podporuje `syscallThread` dva režimy probuzení v `stub_amd64.s` a `stub_arm64.s`:

1. **Smyčka seccomp user-notify (`_RUN_SECCOMP_LOOP = 6`, když `t.seccompNotify != nil`)**: Během `syscallThread.init()` nainstaluje `t.installSeccompNotify()` listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), aby mohl Sentry předávat požadavky přes `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` a `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Smyčka systémových volání přes futex (`_RUN_SYSCALL_LOOP = 5`, když `t.seccompNotify == nil`)**: `syscallThread` spouští `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`) a uspává se na `SYS_FUTEX` (`FUTEX_WAIT`) nad sdílenou dvoustránkovou oblastí `syscallSentryMessage` (`PROT_READ` ve stubu) a `syscallStubMessage` (`PROT_READ | PROT_WRITE` ve stubu).

Upstream gVisor bezpodmínečně volá `t.installSeccompNotify()` vždy, když je `seccompNotifyIsSupported` pravdivé, a přeruší vytvoření stubu, pokud `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` vrátí `EBUSY`.

V `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` a `syscall_thread.go`) volá `syscallThread.init()` funkci `t.installSeccompNotifyIfFree()`:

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

Pokud `installSeccompNotify()` vrátí `unix.EBUSY`, protože vnější sandbox `gVisor` (`runsc`) nebo vnější `gvx` již drží jediný slot listeneru v řetězci filtrů procesu:

- `installSeccompNotifyIfFree()` nastaví `seccompNotifyBusy` (`atomic.Bool`), jednou pro proces zaloguje varování a ponechá `t.seccompNotify == nil` pro daný stub i pro všechny následující stuby.
- V `syscallThread.detach()` (`syscall_thread_amd64.go` a `syscall_thread_arm64.go`) nastaví `t.seccompNotify == nil` na `amd64` hodnotu `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`), na `arm64` pak `regs.Regs[9] = _RUN_SYSCALL_LOOP`, namísto `_RUN_SECCOMP_LOOP` (`6`).
- V `syscallThread.syscall()` (`syscall_thread.go`) vnitřní Sentry odesílá systémová volání stubu výhradně přes sdílenou paměť a `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Upozornění vlákna stubu na nový požadavek na systémové volání.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Čekání na odpověď.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Protože filtry `SECCOMP_RET_TRAP` na vláknech hosta mohou být libovolně hluboko zanořené a `syscallThread` se vrací k `_RUN_SYSCALL_LOOP`, aniž by si vyžádal druhý listener user-notification, `gvx` běží čistě uvnitř `runsc` a podporuje rekurzivní vnoření (`rungvx` uvnitř `rungvx`). Kromě toho se platforma `systrap` v `gvx` přizpůsobuje specifikám vnějšího `runsc`, včetně pevného pořadí mapování, nulových chybových kódů, vymazání vnějších patchů při `ARCH_SET_GS` a uvolňování mapování kolem zapečetěné tabulky patchování systémových volání vnějšího Sentry (`0x60000`–`0x65000`), čímž se předchází chybám `EPERM` u `munmap`/`mseal`.

> **Poznámky k vnořené platformě (`docs/cli.md`)**: Uvnitř minimálních kontejnerových obrazů vždy používejte staticky linkovanou binárku `rungvx` (`CGO_ENABLED=0`). `rungvx` v `rungvx` funguje na `linux/amd64` i `linux/arm64` (stejně jako na hostitelích macOS s `hvf`, kde je pomalejší). Uvnitř upstreamového Docker `runsc` (`--platform=kvm` a `--platform=systrap`) jsou vnořená spuštění na `linux/amd64` úspěšná (pokud vaše sestavení vnějšího `runsc` odmítá vnořené skládání Landlock/seccomp, přidejte `-lockdown=false`; izolace vnějšího `runsc` zůstává plně vynucena). Na `linux/arm64` upstreamový `runsc` v současnosti vynechává `fpsimd_context` ze signálních rámců, což způsobuje ukončení vnitřního stubu s návratovým kódem `137`.

### 2. Nativní `overlayfs` na svazcích `ext4lite` tvořených jediným souborem

Aby se předešlo připojování `overlayfs` na kořenový souborový systém `gofer` (`9p`/`lisafs`) vnějšího kontejneru gVisor, zajišťuje `-v gvx-docker:/var/lib/docker`, že `/var/lib/docker` je podložen interním souborovým systémem `gvx` **`ext4lite`** uloženým v jediném běžném souboru (`gvx-docker.ext4`).

Pro vnější `runsc` je `gvx-docker.ext4` pouze jeden běžný soubor, ke kterému se přistupuje přes `pread64(2)` a `pwrite64(2)`. Uvnitř `gvx` poskytuje `ext4lite` souborový systém `ext4` s žurnálem JBD2, s rozšířenými atributy `trusted.overlay.*` a `security.capability`, s whiteout uzly znakových zařízení (`0:0`), položkami adresářů `d_type` a `RENAME_EXCHANGE`, což vnitřnímu `dockerd` umožňuje používat jeho nativní ovladač úložiště `overlayfs`.

### 3. Samostatný `netstack` s `docker0` a `iptables-legacy`

Uvnitř `gvx` neinteraguje `dockerd` se síťovými rozhraními ani s tabulkami netfilteru vnějšího kontejneru `runsc`. Místo toho:

- `dockerd` vytváří most `docker0` a páry `veth` uvnitř vlastního síťového zásobníku `netstack` `gvx` v uživatelském prostoru.
- Všechna pravidla `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) se provádějí proti interní implementaci netfilteru `gvx`.
- Vnořené kontejnery `runc` připojují své hierarchie `/proc`, `/sys` a `/sys/fs/cgroup` uvnitř tabulky připojení `VFS2` v paměti `gvx`, aniž by kdy volaly systémové volání `mount(2)` vnějšího `runsc`.

---

## Ověření vnořeného `docker:dind` uvnitř `gVisor` (nebo `gvx` v `gvx`)

Oba scénáře (`rungvx` uvnitř `runsc` na `linux/amd64`, nebo `rungvx` uvnitř `rungvx` na `linux/amd64` a `linux/arm64`) můžete ověřit následujícími příkazy:

```sh
# Uvnitř vnějšího kontejneru gVisor (runsc) nebo vnějšího kontejneru rungvx:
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

# Ověření, že vnitřní démon Dockeru používá nativní overlayfs (nikoli vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Výstup: Storage Driver: overlayfs

# Spuštění vícevrstvého sestavení a provedení vnořeného kontejneru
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

## Další čtení v této sérii

1. **[gvx: Spouštění linuxových kontejnerů, Dockeru a Kubernetes v jediném neprivilegovaném procesu](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Přehled `gvx` napříč systémy Windows (`whpx`, `systrap`), macOS (`hvf`) a Linux (`systrap`).
2. **[Spouštění Dockeru, docker build a docker compose bez rootu nebo uživatelských jmenných prostorů](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Jak `gvx` spouští `docker:dind`, když jsou blokovány `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse`.
3. **[Docker-in-Docker uvnitř gVisor a vnořených sandboxů s gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (tento příspěvek)
4. **[Rychlá izolovaná Docker prostředí pro rollouty RL AI agentů s gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Jak používat `gvx` a jednosouborové snapshoty copy-on-write `ext4lite` ke spouštění stovek paralelních prostředí `SWE-bench` a RL rolloutů se resetem za 100 milisekund.
