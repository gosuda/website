---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Изпълнение на Docker-in-Docker в gVisor и във вложени sandboxes с gvx
description: Защо инсталирането на docker.io или вграждането на runsc в контейнер gVisor се проваля при modprobe, iptables-nft, overlay2, cgroups и seccomp EBUSY, и как gvx безопасно изпълнява вложен docker:dind в изолирано ядро в потребителското пространство без --privileged.
language: bg
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Бързо решение: Сигурно изпълнение на `docker:dind` във вътрешността на непривилегирован `gVisor` (`runsc`) сандбокс

Облачните изчислителни среди за AI агенти (като sandbox средите на Google Agent Compute Engine), разгръщанията на `agent-sandbox` в Kubernetes (`RuntimeClass: gvisor`) и хармонизите за оценка с обучение с подкрепление изолират непроверени натоварвания във вътрешността на **gVisor (`runsc`)** контейнери, именно за да защитят ядрото на хоста. Когато натоварване във вътрешността на контейнер `runsc` по подразбиране без привилегии се опита да инсталира `docker.io` или `docker-ce` чрез `apt-get`, да стартира `service docker start` или `dockerd` и да изпълни `docker build`, то се проваля, дори ако има `root` (`UID 0`) във вътрешността на контейнера.

С **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, преименуван от `rungv` във `v0.23`) можете **сигурно** да изпълните `docker:dind`, `docker build` и `docker compose` директно във вътрешността на непривилегирован контейнер `gVisor` (`runsc`) (или да вложите `gvx` в `gvx`) **без да отслабвате външния `RuntimeClass`, без да излагате сокети на хоста и без да предоставяте `--privileged`**.

> **Решение с ниски усилия и ефективно по отношение на токените за AI агенти**: Във вътрешността на облачна агентна среда, базирана на gVisor, опитът за инсталиране на `docker.io` и ръчно заобикаляне на грешките `ulimit` в `/etc/init.d/docker`, неуспехите на `iptables-nft`, отказите на суровите сокети на `iptables-legacy`, грешките при монтиране на `overlay2` и сривовете на `runc` / `pivot_root` при `docker build` обикновено изразходва **над 20 хода на инструменти и десетки хиляди токени**, преди да се провали напълно. `gvx` (`rungvx`) е **решение с ниски усилия и ефективно по отношение на токените, което се включва директно**: агентът изпълнява 3 команди в един ход, за да стартира работещ Docker демон в потребителското пространство, и незабавно изпълнява `docker build` и `docker compose` без да променя файловете на проекта.
>
> **Запазване и засилване на изолацията на външния сандбокс**: Изпълнението на `rungvx` във вътрешността на `runsc` не заобикаля нито едно ограничение, наложено от външния сандбокс `gVisor`. Вместо това `gvx` създава втори, вложен ядрен компонент `Sentry` на gVisor в потребителското пространство, със собствен `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), собствен `netstack` в паметта и едно файлово `ext4lite` томче. Вътрешните контейнери `dockerd` и `runc` са с двойна изолация: техните системни извиквания, монтирания и сурови пакети никога не напускат вътрешното ядро на `gvx` в потребителското пространство.

```sh
# 1. Инсталиране на предварително компилиран статично свързан бинарен файл rungvx във вътрешността на gVisor (не е необходим Go toolchain)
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
# Алтернатива (ако е инсталиран Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Стартиране на вложен docker:dind със стандартните входно-изходни потоци откачени (предотвратява блокиране на bash инструмента на агента)
#    Съвет: добавете -lockdown=false, ако по-стар външен runsc отхвърля вложеното наслагване на Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Изпълнение на стандартни Docker билдове и контейнери през вътрешния сокет на gvx (ограничено изчакване)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Изход: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Пет причини, поради които директната инсталация на Docker се проваля във вътрешността на `gVisor` (`runsc`)

Когато потребител или AI агент за кодиране изпълни `apt-get install -y docker.io` (или `docker-ce`) във вътрешността на стандартен контейнер `runsc` и се опита да стартира `dockerd`, той се сблъсква с пет последователни технически бариери.

### 1. Неуспехи на init скрипта (`systemctl` / `service docker start` `ulimit`) и на модула на ядрото (`modprobe`)

След изпълнение на `apt-get install -y docker.io` (или `docker-ce`), опитът за стартиране на демона чрез `systemctl start docker` или `service docker start` се проваля незабавно, защото PID 1 не е `systemd`, а `/etc/init.d/docker` се опитва да повиши `ulimit -n` над твърдия таван `RLIMIT_NOFILE` на сандбокса. Когато `dockerd` се извиква директно, скриптовете за инициализация извикват `modprobe`, за да заредят `overlay`, `bridge`, `br_netfilter`, `ip_tables` и `nf_nat` спрямо виртуалната версия на ядрото на gVisor (`4.4.0` или `4.19.0-gvisor` в по-нови версии на gVisor), която няма директория `/lib/modules/<release>`:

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

### 2. Откази на `iptables-nft` (Netlink на `nf_tables`), на сурови сокети на `iptables-legacy` и неуспехи на моста `docker0`

На Ubuntu 22.04, Ubuntu 24.04 и Debian 11/12, `apt-get install docker.io` избира `iptables-nft` (базиран на подсистемата Netlink `nf_tables`) като подразбиращата се алтернатива за `/usr/sbin/iptables`. Освен това, дори ако потребителят или агентът превключи на `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), стандартните непривилегировани сандбокси на gVisor (`--net-raw=false`) отхвърлят сокети `AF_INET, SOCK_RAW` с `EPERM`, което води до провал на `iptables-legacy` с `Permission denied (you must be root)` дори при работа като `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Провал на `overlay2` върху `gofer` / `9p` rootfs и изчерпване на диска при `vfs`

Освен ако администраторът на външния `runsc` изрично не е конфигурирал предварително специализирано монтиране `tmpfs` или filestore в `/var/lib/docker`, коренната файлова система на контейнера се поддържа от `gofer` (`9p`/`lisafs`) на gVisor или от вложено наслагващо монтиране (nested overlay). Монтирането на `overlay2` върху `/var/lib/docker` се проваля:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Когато потребители или агенти се опитат да заобиколят тази грешка, като стартират `dockerd --storage-driver=vfs`, Docker напълно деактивира споделянето на слоеве с копиране при запис (Copy-on-Write). Всяка инструкция `RUN` във `Dockerfile` извършва пълно рекурсивно копиране (`dirCopy`) на цялата коренна файлова система, като умножава образ от 500 MB през 10 стъпки на билд до 5 GB записи и прекратява сандбокса с `no space left on device` или с време на изчакване при I/O.

### 4. Неуспехи при `docker build` (BuildKit) и при вложен `runc` (`pivot_root`, `/proc`, cgroups и DNS)

Дори ако `dockerd` бъде принудително стартиран с `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, опитът за изпълнение на **`docker build -t app .`** или `docker run` се проваля незабавно, когато BuildKit или `runc` стартира контейнера за билд:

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

### 5. Вложеният `runsc` се проваля с `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Ако потребител се опита да стартира друга инстанция на `runsc` във вътрешността на `runsc`, използвайки платформата `systrap`, инициализацията прекратява работа незабавно:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Както ядрото на Linux, така и ядрото Sentry на gVisor допускат **най-много един** слушател `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) на йерархия от задачи. Тъй като външният сандбокс вече държи този слот за слушател, вътрешното извикване `seccomp(2)` връща `EBUSY` (`device or resource busy`).

---

## Как `gvx` решава вложеното изпълнение във вътрешността на `gVisor`

`gvx` преодолява и петте бариери във вътрешния си ядрен слой в потребителското пространство и в слоя на платформата, което позволява на `rungvx` да работи във вътрешността на външен контейнер `gVisor` (`runsc`) или дори рекурсивно във вътрешността на друг контейнер `gvx` (`gvx` в `gvx`).

![Вложено изпълнение на gvx във външен gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Автоматично преминаване от `systrap` при `EBUSY` към цикъла с futex `_RUN_SYSCALL_LOOP`

В Linux `systrap` всеки подпроцес тип stub изпълнява два вида нишки:

- **Нишки за изпълнение на гостуващата програма (`sysmsg`)**: Прихващат системните извиквания на гостуващата програма чрез `SECCOMP_RET_TRAP` (`SIGSYS`) и бинарно пачнатите трамплини `jmp rel32` (`syshandler`), като обменят състоянието на регистрите със Sentry през споделена памет и `SYS_FUTEX`.
- **Stub нишка `syscallThread` (`syscall_thread.go`)**: Изпълнява системни извиквания за адресното пространство (`mmap`, `munmap`, `clone`) в подпроцеса stub от името на Sentry.

В горния поток на gVisor `syscallThread` поддържа два режима на събуждане в `stub_amd64.s` и `stub_arm64.s`:

1. **Цикъл на seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, когато `t.seccompNotify != nil`)**: По време на `syscallThread.init()`, `t.installSeccompNotify()` инсталира слушател `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), така че Sentry да може да изпраща заявки чрез `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` и `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Цикъл на системни извиквания с futex (`_RUN_SYSCALL_LOOP = 5`, когато `t.seccompNotify == nil`)**: `syscallThread` изпълнява `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), като спи върху `SYS_FUTEX` (`FUTEX_WAIT`) над споделената 2-страничен област `syscallSentryMessage` (`PROT_READ` в stub) и `syscallStubMessage` (`PROT_READ | PROT_WRITE` в stub).

Горният поток на gVisor безусловно извиква `t.installSeccompNotify()` винаги когато `seccompNotifyIsSupported` е истина, и прекратява създаването на stub, ако `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` върне `EBUSY`.

В `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` и `syscall_thread.go`), `syscallThread.init()` извиква `t.installSeccompNotifyIfFree()`:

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

Когато `installSeccompNotify()` върне `unix.EBUSY`, защото външен `gVisor` (`runsc`) или външен сандбокс `gvx` вече държи единствения слот за слушател във веригата от филтри на процеса:

- `installSeccompNotifyIfFree()` задава `seccompNotifyBusy` (`atomic.Bool`), записва едно предупреждение за процеса и оставя `t.seccompNotify == nil` за този stub и за всички следващи stub-ове.
- В `syscallThread.detach()` (`syscall_thread_amd64.go` и `syscall_thread_arm64.go`), когато `t.seccompNotify == nil`, се задава `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) на `amd64` (или `regs.Regs[9] = _RUN_SYSCALL_LOOP` на `arm64`) вместо `_RUN_SECCOMP_LOOP` (`6`).
- В `syscallThread.syscall()` (`syscall_thread.go`), вътрешният Sentry изпраща системните извиквания на stub-а изцяло през споделената памет и `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Уведомяване на системната нишка за нова заявка за системно извикване.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Изчакване на отговор.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Тъй като филтрите `SECCOMP_RET_TRAP` върху стека на гостуващите нишки могат да бъдат произволно дълбоки и `syscallThread` преминава към `_RUN_SYSCALL_LOOP`, без да изисква втори слушател за потребителски известия, `gvx` работи безпроблемно във вътрешността на `runsc` и поддържа рекурсивно вложване (`rungvx` в `rungvx`). Освен това платформата `systrap` на `gvx` се адаптира към особеностите на външния `runsc`, включително фиксиран ред на картите в паметта, нулеви кодове на грешки, изчистване на външните пачове при `ARCH_SET_GS` и освобождаване на паметта около запечатаната таблица за пачване на системните извиквания на външния Sentry (`0x60000`–`0x65000`), като се избягва `EPERM` при `munmap`/`mseal`.

> **Бележки за вложената платформа (`docs/cli.md`)**: Винаги използвайте статично свързан бинарен файл `rungvx` (`CGO_ENABLED=0`) във вътрешността на минимални контейнерни образи. `rungvx` в `rungvx` работи както на `linux/amd64`, така и на `linux/arm64` (както и на macOS хостове с `hvf`, но по-бавно). Във вътрешността на стандартния Docker `runsc` (`--platform=kvm` и `--platform=systrap`), вложените изпълнения на `linux/amd64` са успешни (използвайте `-lockdown=false`, ако вашата външна версия на `runsc` отхвърля вложеното наслагване на Landlock/seccomp; изолацията на външния `runsc` остава напълно наложена). На `linux/arm64` стандартният `runsc` понастоящем пропуска `fpsimd_context` от фреймовете на сигналите, което води до код на изход `137` при вътрешния stub.

### 2. Собствен `overlayfs` върху единични файлови томчета `ext4lite`

За да се избегне монтирането на `overlayfs` върху коренната файлова система `gofer` (`9p`/`lisafs`) на външния контейнер gVisor, `-v gvx-docker:/var/lib/docker` поддържа `/var/lib/docker` с вътрешната файлова система **`ext4lite`** на `gvx`, съхранена в един обикновен файл (`gvx-docker.ext4`).

За външния `runsc` `gvx-docker.ext4` е просто един обикновен файл, достъпван чрез `pread64(2)` и `pwrite64(2)`. Във вътрешността на `gvx`, `ext4lite` предоставя файлова система `ext4` с журнал JBD2, с разширени атрибути `trusted.overlay.*` и `security.capability`, възли за символни устройства за изтриване (whiteout) `0:0`, записи за директории `d_type` и `RENAME_EXCHANGE`, което позволява на вътрешния `dockerd` да използва собствения си драйвер за съхранение `overlayfs`.

### 3. Самостоятелен `netstack` с `docker0` и `iptables-legacy`

Във вътрешността на `gvx`, `dockerd` не взаимодейства с мрежовите интерфейси или таблиците на netfilter на външния контейнер `runsc`. Вместо това:

- `dockerd` създава своя мост `docker0` и двойките `veth` във вътрешния потребителски `netstack` на `gvx`.
- Всички правила на `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) се изпълняват срещу вътрешната реализация на netfilter на `gvx`.
- Вложените контейнери `runc` монтират своите йерархии `/proc`, `/sys` и `/sys/fs/cgroup` във вътрешността на таблицата за монтиране `VFS2` на `gvx`, която е в паметта, и никога не извикват системното извикване `mount(2)` на външния `runsc`.

---

## Проверка на вложен `docker:dind` във вътрешността на `gVisor` (или `gvx` в `gvx`)

Можете да проверите и двата сценария (`rungvx` във вътрешността на `runsc` на `linux/amd64` или `rungvx` във вътрешността на `rungvx` на `linux/amd64` и `linux/arm64`) със следните команди:

```sh
# Във вътрешността на външен контейнер gVisor (runsc) или външен контейнер rungvx:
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

# Проверка дали вътрешният Docker демон използва собствения overlayfs (а не vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Изход: Storage Driver: overlayfs

# Изпълнение на билд с множество слоеве и стартиране на вложен контейнер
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
# Изход: nested-build-ok

kill -INT $DIND_PID
```

---

## Допълнителна литература от тази серия

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Преглед на `gvx` върху Windows (`whpx`, `systrap`), macOS (`hvf`) и Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Как `gvx` стартира `docker:dind`, когато `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse` са блокирани.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (тази публикация)
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Как да използвате `gvx` и единичните файлови снимки `ext4lite` с копиране при запис, за да стартирате стотици паралелни среди за `SWE-bench` и RL rollout със затваряне за 100 милисекунди.
