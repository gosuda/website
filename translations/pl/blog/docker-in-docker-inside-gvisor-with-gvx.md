---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Uruchamianie Docker-in-Docker wewnątrz gVisor oraz zagnieżdżonych sandboxes za pomocą gvx
description: Dlaczego instalacja docker.io lub zagnieżdżanie runsc wewnątrz kontenera gVisor kończy się niepowodzeniem w obszarze modprobe, iptables-nft, overlay2, cgroups oraz seccomp EBUSY, a także w jaki sposób gvx bezpiecznie uruchamia zagnieżdżony docker:dind w odizolowanym user-space kernel bez flagi --privileged.
language: pl
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Szybkie rozwiązanie: bezpieczne uruchamianie `docker:dind` wewnątrz nieuprzywilejowanego sandboxa `gVisor` (`runsc`)

Chmurowe środowiska obliczeniowe dla agentów AI (takie jak sandboxes Google Agent Compute Engine), wdrożenia `agent-sandbox` w Kubernetes (`RuntimeClass: gvisor`) oraz środowiska ewaluacyjne dla reinforcement learning izolują niezaufane obciążenia wewnątrz kontenerów **gVisor (`runsc`)** w celu ochrony jądra hosta. Gdy obciążenie działające wewnątrz domyślnego, nieuprzywilejowanego kontenera `runsc` podejmuje próbę instalacji pakietu `docker.io` lub `docker-ce` za pomocą `apt-get`, uruchomienia `service docker start` lub `dockerd` oraz wykonania `docker build`, operacja ta kończy się niepowodzeniem, nawet jeżeli proces dysponuje uprawnieniami `root` (`UID 0`) wewnątrz kontenera.

Za pomocą narzędzia **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, przemianowanego z `rungv` w wersji `v0.23`) można **bezpiecznie** uruchamiać `docker:dind`, `docker build` oraz `docker compose` bezpośrednio wewnątrz nieuprzywilejowanego kontenera `gVisor` (`runsc`) lub zagnieżdżać `gvx` wewnątrz `gvx` **bez osłabiania zewnętrznego `RuntimeClass`, udostępniania gniazd hosta ani przyznawania flagi `--privileged`**.

> **Niskonakładowe, oszczędne pod względem tokenów rozwiązanie dla agentów AI**: W środowisku agenta chmurowego opartym na gVisor próba zainstalowania `docker.io` oraz ręcznego obejścia błędów `ulimit` w `/etc/init.d/docker`, awarii `iptables-nft`, odmów dostępu do raw sockets w `iptables-legacy`, błędów montowania `overlay2` oraz awarii `runc` / `pivot_root` podczas `docker build` zazwyczaj pochłania **ponad 20 tur wywołań narzędzi i dziesiątki tysięcy tokenów**, kończąc się całkowitym niepowodzeniem. `gvx` (`rungvx`) stanowi **niskonakładowe, oszczędne pod względem tokenów rozwiązanie typu drop-in**: agent wykonuje 3 polecenia w jednej turze, aby uruchomić działający user-space daemon Docker, po czym natychmiast realizuje `docker build` oraz `docker compose` bez modyfikowania plików projektu.
>
> **Zachowanie i wzmocnienie izolacji zewnętrznego sandboxa**: Uruchomienie `rungvx` wewnątrz `runsc` nie omija żadnego ograniczenia narzuconego przez zewnętrzny sandbox `gVisor`. Zamiast tego `gvx` tworzy drugie, zagnieżdżone user-space kernel gVisor `Sentry` z własnym mechanizmem `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), własnym działającym w pamięci `netstack` oraz jednplikowym wolumenem `ext4lite`. Wewnętrzny `dockerd` oraz kontenery `runc` podlegają podwójnej izolacji w sandboxie: ich system calls, operacje montowania oraz pakiety surowe nigdy nie opuszczają wewnętrznego user-space kernel `gvx`.

```sh
# 1. Instalacja gotowego, statycznie linkowanego pliku binarnego rungvx wewnątrz gVisor (nie wymaga Go toolchain)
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
# Alternatywa (jeżeli zainstalowano Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Uruchomienie zagnieżdżonego docker:dind z odłączonym stdio (zapobiega zawieszeniu narzędzia bash agenta)
#    Wskazówka: dodaj -lockdown=false, jeżeli starsza zewnętrzna wersja runsc odrzuca zagnieżdżone stackowanie Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Uruchamianie standardowych buildów i kontenerów Docker względem wewnętrznego socketu gvx (ograniczone oczekiwanie)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Wynik: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Pięć przyczyn, dla których bezpośrednia instalacja Dockera kończy się niepowodzeniem wewnątrz `gVisor` (`runsc`)

Gdy użytkownik lub agent programistyczny AI uruchamia polecenie `apt-get install -y docker.io` (lub `docker-ce`) wewnątrz standardowego kontenera `runsc` i próbuje uruchomić `dockerd`, napotyka pięć kolejnych barier technicznych.

### 1. Niepowodzenia skryptu init (`systemctl` / `service docker start` `ulimit`) oraz modułów jądra (`modprobe`)

Po wykonaniu polecenia `apt-get install -y docker.io` (lub `docker-ce`) próba uruchomienia daemona za pomocą `systemctl start docker` lub `service docker start` kończy się natychmiastowym niepowodzeniem, ponieważ PID 1 nie jest procesem `systemd`, a skrypt `/etc/init.d/docker` usiłuje podnieść limit `ulimit -n` powyżej twardego pułapu `RLIMIT_NOFILE` obowiązującego w sandboxie. Gdy następnie `dockerd` zostaje wywołany bezpośrednio, skrypty inicjalizacyjne wywołują `modprobe` w celu załadowania modułów `overlay`, `bridge`, `br_netfilter`, `ip_tables` oraz `nf_nat` dla wirtualnej wersji jądra gVisor (`4.4.0`, bądź `4.19.0-gvisor` w nowszych wydaniach gVisor), które nie posiada katalogu `/lib/modules/<release>`:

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

### 2. Błędy `iptables-nft` (`nf_tables` Netlink), odmowy raw socket dla `iptables-legacy` oraz niepowodzenia mostka `docker0`

W systemach Ubuntu 22.04, Ubuntu 24.04 oraz Debian 11/12 polecenie `apt-get install docker.io` wybiera `iptables-nft` (oparty na podsystemie `nf_tables` netlink) jako domyślną alternatywę dla `/usr/sbin/iptables`. Ponadto, nawet jeżeli użytkownik lub agent przełączy się na `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), domyślne nieuprzywilejowane sandboxes gVisor (`--net-raw=false`) odrzucają gniazda `AF_INET, SOCK_RAW` z błędem `EPERM`, co powoduje niepowodzenie `iptables-legacy` z komunikatem `Permission denied (you must be root)`, nawet przy uruchomieniu jako `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Niepowodzenie `overlay2` na rootfs `gofer` / `9p` oraz wyczerpanie przestrzeni dyskowej przez `vfs`

Jeżeli administrator zewnętrznego środowiska `runsc` nie skonfigurował jawnie dedykowanego montowania `tmpfs` lub filestore w lokalizacji `/var/lib/docker`, kontenerowy rootfs jest obsługiwany przez `gofer` (`9p`/`lisafs`) z gVisor albo zagnieżdżone montowanie typu overlay. Montowanie `overlay2` na `/var/lib/docker` kończy się niepowodzeniem:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Gdy użytkownicy lub agenci usiłują obejść ten błąd poprzez uruchomienie `dockerd --storage-driver=vfs`, Docker całkowicie wyłącza współdzielenie warstw typu Copy-on-Write. Każda instrukcja `RUN` w pliku `Dockerfile` wykonuje pełną rekurencyjną kopię (`dirCopy`) całego głównego systemu plików, powielając obraz o rozmiarze 500 MB w 10 krokach budowania do 5 GB zapisów i kończąc działanie sandboxa błędem `no space left on device` lub przekroczeniem limitu czasu operacji wejścia/wyjścia.

### 4. Niepowodzenia `docker build` (BuildKit) oraz zagnieżdżonego `runc` (`pivot_root`, `/proc`, Cgroups oraz DNS)

Nawet jeśli `dockerd` zostanie wymuszenie uruchomiony za pomocą `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, próba wykonania **`docker build -t app .`** lub `docker run` kończy się natychmiastowym niepowodzeniem w momencie, gdy BuildKit lub `runc` uruchamia kontener budujący:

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

### 5. Zagnieżdżony `runsc` kończy się błędem `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Jeżeli użytkownik próbuje uruchomić kolejną instancję `runsc` wewnątrz `runsc` z wykorzystaniem platformy `systrap`, inicjalizacja zostaje natychmiast przerwana:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Zarówno jądro Linux, jak i gVisor Sentry zezwalają na **co najwyżej jeden** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) na hierarchię zadań. Ponieważ zewnętrzny sandbox zajmuje już to miejsce dla listenera, wewnętrzne wywołanie `seccomp(2)` zwraca błąd `EBUSY` (`device or resource busy`).

---

## W jaki sposób `gvx` rozwiązuje problem zagnieżdżonego wykonywania wewnątrz `gVisor`

`gvx` eliminuje wszystkie pięć barier w ramach własnego user-space kernel oraz warstwy platformy, umożliwiając uruchamianie `rungvx` wewnątrz zewnętrznego kontenera `gVisor` (`runsc`), a nawet rekurencyjnie wewnątrz innego kontenera `gvx` (`gvx` w `gvx`).

![Zagnieżdżone wykonywanie gvx wewnątrz zewnętrznego gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automatyczne przełączenie `systrap` z błędu `EBUSY` na pętlę futex `_RUN_SYSCALL_LOOP`

W systemie Linux w trybie `systrap` każdy podproces typu stub uruchamia dwa rodzaje wątków:

- **Wątki wykonawcze gościa (`sysmsg`)**: przechwytują system calls gościa za pośrednictwem `SECCOMP_RET_TRAP` (`SIGSYS`) oraz binarnie załatanych trampolin `jmp rel32` (`syshandler`), wymieniając stan rejestrów z Sentry poprzez pamięć współdzieloną oraz `SYS_FUTEX`.
- **Wątek `syscallThread` dla stub (`syscall_thread.go`)**: wykonuje system calls przestrzeni adresowej (`mmap`, `munmap`, `clone`) wewnątrz podprocesu stub w imieniu Sentry.

W oryginalnym projekcie gVisor wątek `syscallThread` obsługuje dwa tryby wybudzania w plikach `stub_amd64.s` oraz `stub_arm64.s`:

1. **Pętla Seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, gdy `t.seccompNotify != nil`)**: podczas `syscallThread.init()` funkcja `t.installSeccompNotify()` instaluje listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), dzięki czemu Sentry może przekazywać żądania poprzez `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` oraz `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Pętla Futex Syscall (`_RUN_SYSCALL_LOOP = 5`, gdy `t.seccompNotify == nil`)**: wątek `syscallThread` wykonuje `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), oczekując w uśpieniu na `SYS_FUTEX` (`FUTEX_WAIT`) w obrębie współdzielonego, 2-stronicowego regionu `syscallSentryMessage` (`PROT_READ` w stub) oraz `syscallStubMessage` (`PROT_READ | PROT_WRITE` w stub).

Oryginalny gVisor bezwarunkowo wywołuje `t.installSeccompNotify()` zawsze wtedy, gdy `seccompNotifyIsSupported` ma wartość true, i przerywa tworzenie stub, jeśli `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` zwróci `EBUSY`.

W `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` oraz `syscall_thread.go`) funkcja `syscallThread.init()` wywołuje `t.installSeccompNotifyIfFree()`:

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

Gdy `installSeccompNotify()` zwraca `unix.EBUSY`, ponieważ zewnętrzny sandbox `gVisor` (`runsc`) lub zewnętrzny `gvx` zajmuje już jedyne miejsce na listener w łańcuchu filtrów procesu:

- Funkcja `installSeccompNotifyIfFree()` ustawia `seccompNotifyBusy` (`atomic.Bool`), zapisuje jedno ostrzeżenie dla procesu i pozostawia `t.seccompNotify == nil` dla tego oraz wszystkich kolejnych stubów.
- W `syscallThread.detach()` (`syscall_thread_amd64.go` oraz `syscall_thread_arm64.go`) warunek `t.seccompNotify == nil` ustawia `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) na architekturze `amd64` (lub `regs.Regs[9] = _RUN_SYSCALL_LOOP` na `arm64`) zamiast `_RUN_SECCOMP_LOOP` (`6`).
- W `syscallThread.syscall()` (`syscall_thread.go`) wewnętrzny Sentry przekazuje syscalle stub wyłącznie za pośrednictwem pamięci współdzielonej oraz `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Powiadomienie wątku syscall o nowym żądaniu syscall.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Oczekiwanie na odpowiedź.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Ponieważ filtry `SECCOMP_RET_TRAP` na wątkach gościa mogą być stackowane na dowolną głębokość, a `syscallThread` powraca do `_RUN_SYSCALL_LOOP` bez żądania drugiego listenera user-notification, `gvx` działa poprawnie wewnątrz `runsc` i obsługuje rekurencyjne zagnieżdżanie (`rungvx` wewnątrz `rungvx`). Dodatkowo platforma `systrap` w `gvx` dostosowuje się do specyficznych cech zewnętrznego `runsc`, w tym kolejności fixed-map, zerowych kodów błędów, czyszczenia zewnętrznych łatek przez `ARCH_SET_GS` oraz odmapowywania wokół zapieczętowanej tabeli syscall-patching zewnętrznego Sentry (`0x60000`–`0x65000`, co zapobiega błędom `EPERM` przy `munmap`/`mseal`).

> **Uwagi dotyczące zagnieżdżonych platform (`docs/cli.md`)**: W minimalnych obrazach kontenerowych należy zawsze używać statycznie linkowanego pliku binarnego `rungvx` (`CGO_ENABLED=0`). Układ `rungvx`-w-`rungvx` działa zarówno na `linux/amd64`, jak i `linux/arm64` (a także na hostach macOS `hvf`, choć wolniej). Wewnątrz oryginalnego `runsc` dla Dockera (`--platform=kvm` oraz `--platform=systrap`) zagnieżdżone uruchomienia na `linux/amd64` kończą się powodzeniem (należy przekazać `-lockdown=false`, jeżeli używana kompilacja zewnętrznego `runsc` odrzuca wewnętrzne stackowanie Landlock/seccomp; izolacja zewnętrznego `runsc` pozostaje w pełni egzekwowana). Na architekturze `linux/arm64` oryginalny `runsc` obecnie pomija `fpsimd_context` w ramkach sygnałów, co powoduje zakończenie wewnętrznego stub z kodem wyjścia `137`.

### 2. Natywny `overlayfs` na jednplikowych wolumenach `ext4lite`

Aby uniknąć montowania `overlayfs` bezpośrednio na głównym systemie plików `gofer` (`9p`/`lisafs`) zewnętrznego kontenera gVisor, flaga `-v gvx-docker:/var/lib/docker` opiera katalog `/var/lib/docker` na wewnętrznym systemie plików **`ext4lite`** z `gvx`, przechowywanym w pojedynczym zwykłym pliku (`gvx-docker.ext4`).

Dla zewnętrznego `runsc` plik `gvx-docker.ext4` jest po prostu pojedynczym zwykłym plikiem, do którego dostęp odbywa się poprzez `pread64(2)` oraz `pwrite64(2)`. Wewnątrz `gvx` system `ext4lite` udostępnia system plików `ext4` z dziennikiem JBD2, obsługujący rozszerzone atrybuty `trusted.overlay.*` oraz `security.capability`, węzły whiteout będące urządzeniami znakowymi (`0:0`), wpisy katalogów `d_type` oraz `RENAME_EXCHANGE`, co pozwala wewnętrznemu `dockerd` korzystać z natywnego sterownika pamięci masowej `overlayfs`.

### 3. Niezależny `netstack` z `docker0` oraz `iptables-legacy`

Wewnątrz `gvx` proces `dockerd` nie wchodzi w interakcję z interfejsami sieciowymi ani tablicami netfilter zewnętrznego kontenera `runsc`. Zamiast tego:

- `dockerd` tworzy swój mostek `docker0` oraz pary `veth` wewnątrz własnego user-space `netstack` należącego do `gvx`.
- Wszystkie reguły `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) są wykonywane względem wewnętrznej implementacji netfilter w `gvx`.
- Zagnieżdżone kontenery `runc` montują swoje hierarchie `/proc`, `/sys` oraz `/sys/fs/cgroup` w wewnętrznej, działającej w pamięci tabeli montowań `VFS2` w `gvx`, nigdy nie wywołując system call `mount(2)` w zewnętrznym `runsc`.

---

## Weryfikacja zagnieżdżonego `docker:dind` wewnątrz `gVisor` (lub `gvx` w `gvx`)

Oba scenariusze (`rungvx` wewnątrz `runsc` na `linux/amd64` lub `rungvx` wewnątrz `rungvx` na `linux/amd64` i `linux/arm64`) można zweryfikować za pomocą następujących poleceń:

```sh
# Wewnątrz zewnętrznego kontenera gVisor (runsc) lub zewnętrznego kontenera rungvx:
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

# Weryfikacja, czy wewnętrzny daemon Docker używa natywnego overlayfs (a nie vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Wynik: Storage Driver: overlayfs

# Wykonanie wielowarstwowego budowania oraz uruchomienie zagnieżdżonego kontenera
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
# Wynik: nested-build-ok

kill -INT $DIND_PID
```

---

## Dalsza lektura w tej serii

1. **[gvx: uruchamianie kontenerów Linux, Dockera oraz Kubernetesa w jednym nieuprzywilejowanym procesie](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: przegląd `gvx` w systemach Windows (`whpx`, `systrap`), macOS (`hvf`) oraz Linux (`systrap`).
2. **[Uruchamianie Dockera, docker build oraz docker compose bez uprawnień root lub User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: w jaki sposób `gvx` uruchamia `docker:dind`, gdy `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` oraz `/dev/fuse` są zablokowane.
3. **[Uruchamianie Docker-in-Docker wewnątrz gVisor oraz zagnieżdżonych sandboxes za pomocą gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (niniejszy wpis)
4. **[Szybkie, odizolowane środowiska Docker dla RL Rollouts agentów AI z wykorzystaniem gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: jak wykorzystać `gvx` oraz jednplikowe migawki copy-on-write `ext4lite` do uruchamiania setek równoległych środowisk `SWE-bench` oraz RL rollout z resetami trwającymi 100 milisekund.
