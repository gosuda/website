---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Запуск Docker-in-Docker внутри gVisor и вложенных sandbox с помощью gvx
description: Почему установка docker.io или вложенный запуск runsc внутри контейнера gVisor завершаются ошибкой на этапах modprobe, iptables-nft, overlay2, cgroups и seccomp EBUSY, и как gvx безопасно запускает вложенный docker:dind внутри изолированного ядра user-space без --privileged.
language: ru
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Быстрое решение: безопасный запуск `docker:dind` внутри непривилегированной песочницы `gVisor` (`runsc`)

Облачные вычислительные среды для ИИ-агентов (такие как Google Agent Compute Engine sandboxes), развёртывания Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) и среды оценки для обучения с подкреплением изолируют недоверенные рабочие нагрузки внутри контейнеров **gVisor (`runsc`)** специально для защиты ядра хоста. Когда рабочая нагрузка внутри стандартного непривилегированного контейнера `runsc` пытается установить `docker.io` или `docker-ce` через `apt-get`, выполнить `service docker start` или запустить `dockerd` и `docker build`, операция завершается неудачей, даже если внутри контейнера имеются права `root` (`UID 0`).

С помощью **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, переименованного из `rungv` в `v0.23`) вы можете **безопасно** запускать `docker:dind`, `docker build` и `docker compose` непосредственно внутри непривилегированного контейнера `gVisor` (`runsc`) (либо вкладывать `gvx` внутрь `gvx`), **не ослабляя внешний `RuntimeClass`, не предоставляя доступ к сокетам хоста и не выдавая флаг `--privileged`**.

> **Нетрудоёмкое и экономичное по токенам решение для ИИ-агентов**: внутри облачной среды агента на базе gVisor попытка установить `docker.io` и вручную обойти ошибки `ulimit` в `/etc/init.d/docker`, сбои `iptables-nft`, отказы при обращении к raw-сокетам в `iptables-legacy`, ошибки монтирования `overlay2` и сбои `runc` / `pivot_root` во время `docker build`, как правило, расходует **более 20 вызовов инструментов и десятки тысяч токенов**, после чего завершается полной неудачей. `gvx` (`rungvx`) представляет собой **нетрудоёмкое и экономичное по токенам готовое решение**: агент выполняет 3 команды за один ход, чтобы запустить работающий демон Docker в user-space, и немедленно выполняет `docker build` и `docker compose` без изменения файлов проекта.
>
> **Сохранение и усиление изоляции внешней песочницы**: запуск `rungvx` внутри `runsc` не обходит ни одного ограничения, налагаемого внешней песочницей `gVisor`. Вместо этого `gvx` создаёт второе, вложенное ядро gVisor `Sentry` в user-space со своим собственным `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), собственным `netstack` в оперативной памяти и однофайловым томом `ext4lite`. Внутренние `dockerd` и контейнеры `runc` оказываются в двойной песочнице: их системные вызовы, точки монтирования и raw-пакеты никогда не покидают внутреннее ядро `gvx` в user-space.

```sh
# 1. Установите предварительно собранный статически скомпонованный бинарный файл rungvx внутри gVisor (инструментарий Go не требуется)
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
# Альтернатива (если установлен Go 1.27.4+):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Запустите вложенный docker:dind с отключённым stdio (предотвращает зависание инструмента bash агента)
#    Совет: добавьте -lockdown=false, если более старая внешняя версия runsc отклоняет вложенное наложение Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Запустите стандартные сборки Docker и контейнеры через внутренний сокет gvx (ограниченное ожидание)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Вывод: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Пять причин, по которым прямая установка Docker завершается ошибкой внутри `gVisor` (`runsc`)

Когда пользователь или ИИ-агент для программирования выполняет `apt-get install -y docker.io` (или `docker-ce`) внутри стандартного контейнера `runsc` и пытается запустить `dockerd`, процесс сталкивается с пятью последовательными техническими барьерами.

### 1. Сбои сценария инициализации (`systemctl` / `service docker start` `ulimit`) и загрузки модулей ядра (`modprobe`)

После выполнения `apt-get install -y docker.io` (или `docker-ce`) попытка запустить демон с помощью `systemctl start docker` или `service docker start` немедленно завершается ошибкой, поскольку процессом с PID 1 не является `systemd`, а сценарий `/etc/init.d/docker` пытается повысить `ulimit -n` выше жёсткого ограничения `RLIMIT_NOFILE`, установленного песочницей. При последующем прямом запуске `dockerd` сценарии инициализации вызывают `modprobe` для загрузки модулей `overlay`, `bridge`, `br_netfilter`, `ip_tables` и `nf_nat` применительно к виртуальной версии ядра gVisor (`4.4.0` или `4.19.0-gvisor` в более новых выпусках gVisor), для которой каталог `/lib/modules/<release>` отсутствует:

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

### 2. Сбои `iptables-nft` (netlink `nf_tables`), отказ в доступе к raw-сокетам для `iptables-legacy` и ошибки моста `docker0`

В Ubuntu 22.04, Ubuntu 24.04 и Debian 11/12 команда `apt-get install docker.io` выбирает `iptables-nft` (опирающийся на подсистему netlink `nf_tables`) в качестве альтернативы `/usr/sbin/iptables` по умолчанию. Более того, даже если пользователь или агент переключится на `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), стандартные непривилегированные песочницы gVisor (`--net-raw=false`) отклоняют сокеты `AF_INET, SOCK_RAW` с ошибкой `EPERM`, вследствие чего `iptables-legacy` завершается сообщением `Permission denied (you must be root)` даже при выполнении от имени `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Ошибка `overlay2` на корневой файловой системе `gofer` / `9p` и исчерпание дискового пространства при `vfs`

Если администратор внешнего `runsc` явно не настроил выделенную точку монтирования `tmpfs` или filestore в `/var/lib/docker`, корневая файловая система контейнера поддерживается механизмом `gofer` (`9p`/`lisafs`) gVisor или вложенным монтированием overlay. Монтирование `overlay2` поверх `/var/lib/docker` завершается ошибкой:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Когда пользователи или агенты пытаются обойти эту ошибку, запуская `dockerd --storage-driver=vfs`, Docker полностью отключает совместное использование слоёв по принципу Copy-on-Write. Каждая инструкция `RUN` в `Dockerfile` выполняет полное рекурсивное копирование (`dirCopy`) всей корневой файловой системы, превращая образ размером 500 MB за 10 шагов сборки в 5 GB операций записи и завершая работу песочницы с ошибкой `no space left on device` или тайм-аутом ввода-вывода.

### 4. Сбои `docker build` (BuildKit) и вложенного `runc` (`pivot_root`, `/proc`, cgroups и DNS)

Даже если принудительно запустить `dockerd` с параметрами `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, попытка выполнить **`docker build -t app .`** или `docker run` немедленно завершается ошибкой, как только BuildKit или `runc` создаёт сборочный контейнер:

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

### 5. Вложенный `runsc` завершается ошибкой `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Если пользователь пытается запустить ещё один экземпляр `runsc` внутри `runsc` с использованием платформы `systrap`, инициализация немедленно прерывается:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Как ядро Linux, так и gVisor Sentry допускают **не более одного** слушателя `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) на иерархию задач. Поскольку внешняя песочница уже занимает этот слот слушателя, внутренний системный вызов `seccomp(2)` возвращает `EBUSY` (`device or resource busy`).

---

## Как `gvx` решает проблему вложенного выполнения внутри `gVisor`

`gvx` устраняет все пять барьеров внутри собственного ядра user-space и платформенного уровня, что позволяет запускать `rungvx` внутри внешнего контейнера `gVisor` (`runsc`) или даже рекурсивно внутри другого контейнера `gvx` (`gvx` в `gvx`).

![Вложенное выполнение gvx внутри внешнего gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Автоматический откат `systrap` с `EBUSY` на цикл futex `_RUN_SYSCALL_LOOP`

В реализации `systrap` для Linux каждый дочерний процесс-заглушка (stub subprocess) запускает два типа потоков:

- **Гостевые потоки выполнения (`sysmsg`)**: перехватывают гостевые системные вызовы через `SECCOMP_RET_TRAP` (`SIGSYS`) и бинарно пропатченные трамплины `jmp rel32` (`syshandler`), обмениваясь состоянием регистров с Sentry через разделяемую память и `SYS_FUTEX`.
- **Поток-заглушка `syscallThread` (`syscall_thread.go`)**: выполняет системные вызовы управления адресным пространством (`mmap`, `munmap`, `clone`) внутри процесса-заглушки от имени Sentry.

В upstream-версии gVisor поток `syscallThread` поддерживает два режима пробуждения в `stub_amd64.s` и `stub_arm64.s`:

1. **Цикл пользовательских уведомлений seccomp (`_RUN_SECCOMP_LOOP = 6`, при `t.seccompNotify != nil`)**: во время `syscallThread.init()` вызов `t.installSeccompNotify()` устанавливает слушатель `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), чтобы Sentry мог отправлять запросы через `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` и `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Цикл системных вызовов futex (`_RUN_SYSCALL_LOOP = 5`, при `t.seccompNotify == nil`)**: поток `syscallThread` выполняет `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), переходя в ожидание на `SYS_FUTEX` (`FUTEX_WAIT`) поверх разделяемой 2-страничной области `syscallSentryMessage` (`PROT_READ` в заглушке) и `syscallStubMessage` (`PROT_READ | PROT_WRITE` в заглушке).

Upstream-версия gVisor безусловно вызывает `t.installSeccompNotify()` всякий раз, когда `seccompNotifyIsSupported` истинно, и прерывает создание заглушки, если вызов `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` возвращает `EBUSY`.

В `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` и `syscall_thread.go`) метод `syscallThread.init()` вызывает `t.installSeccompNotifyIfFree()`:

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

Когда `installSeccompNotify()` возвращает `unix.EBUSY`, поскольку внешний `gVisor` (`runsc`) или внешняя песочница `gvx` уже удерживает единственный слот слушателя в цепочке фильтров процесса:

- `installSeccompNotifyIfFree()` устанавливает флаг `seccompNotifyBusy` (`atomic.Bool`), записывает одно предупреждение для процесса и оставляет `t.seccompNotify == nil` для данной заглушки и всех последующих заглушек.
- В `syscallThread.detach()` (`syscall_thread_amd64.go` и `syscall_thread_arm64.go`) условие `t.seccompNotify == nil` задаёт `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) на `amd64` (или `regs.Regs[9] = _RUN_SYSCALL_LOOP` на `arm64`) вместо `_RUN_SECCOMP_LOOP` (`6`).
- В `syscallThread.syscall()` (`syscall_thread.go`) внутренний Sentry направляет системные вызовы заглушки исключительно через разделяемую память и `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Уведомить поток системных вызовов о новом запросе системного вызова.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Ожидание ответа.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Поскольку фильтры `SECCOMP_RET_TRAP` на гостевых потоках могут накладываться на произвольную глубину, а `syscallThread` откатывается к `_RUN_SYSCALL_LOOP` без запроса второго слушателя пользовательских уведомлений, `gvx` корректно работает внутри `runsc` и поддерживает рекурсивную вложенность (`rungvx` внутри `rungvx`). Кроме того, платформа `systrap` в `gvx` адаптируется к особенностям внешнего `runsc`, включая порядок фиксированных отображений памяти, нулевые коды ошибок страниц (zero fault codes), очистку внешних патчей при `ARCH_SET_GS` и корректное снятие отображений в обход защищённой таблицы патчинга системных вызовов внешнего Sentry (`0x60000`–`0x65000`, предотвращая `EPERM` при `munmap`/`mseal`).

> **Примечания о вложенных платформах (`docs/cli.md`)**: всегда используйте статически скомпонованный бинарный файл `rungvx` (`CGO_ENABLED=0`) внутри минимальных образов контейнеров. Режим `rungvx`-в-`rungvx` работает как на `linux/amd64`, так и на `linux/arm64` (а также на хостах macOS с `hvf`, медленнее). Внутри upstream Docker `runsc` (`--platform=kvm` и `--platform=systrap`) вложенные запуски на `linux/amd64` выполняются успешно (передайте `-lockdown=false`, если ваша внешняя сборка `runsc` отклоняет внутреннее наложение Landlock/seccomp; при этом изоляция внешнего `runsc` остаётся полностью действующей). На `linux/arm64` upstream-версия `runsc` в настоящее время опускает `fpsimd_context` из фреймов сигналов, что приводит к выходу внутренней заглушки с кодом `137`.

### 2. Нативный `overlayfs` на однофайловых томах `ext4lite`

Чтобы избежать монтирования `overlayfs` поверх корневой файловой системы `gofer` (`9p`/`lisafs`) внешнего контейнера gVisor, параметр `-v gvx-docker:/var/lib/docker` связывает `/var/lib/docker` с внутренней файловой системой **`ext4lite`** в `gvx`, хранимой в одном обычном файле (`gvx-docker.ext4`).

Для внешнего `runsc` файл `gvx-docker.ext4` представляет собой всего лишь один обычный файл, доступ к которому осуществляется посредством `pread64(2)` и `pwrite64(2)`. Внутри `gvx` подсистема `ext4lite` предоставляет журналируемую (JBD2) файловую систему `ext4` с расширенными атрибутами `trusted.overlay.*` и `security.capability`, символьными устройствами whiteout (`0:0`), записями каталогов `d_type` и операцией `RENAME_EXCHANGE`, что позволяет внутреннему `dockerd` использовать свой нативный драйвер хранения `overlayfs`.

### 3. Автономный `netstack` с `docker0` и `iptables-legacy`

Внутри `gvx` демон `dockerd` не взаимодействует с сетевыми интерфейсами или таблицами netfilter внешнего контейнера `runsc`. Вместо этого:

- `dockerd` создаёт свой мост `docker0` и пары `veth` внутри собственного `netstack` user-space в `gvx`.
- Все правила `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) выполняются во внутренней реализации netfilter в `gvx`.
- Вложенные контейнеры `runc` монтируют свои иерархии `/proc`, `/sys` и `/sys/fs/cgroup` внутри таблицы монтирования `VFS2` в оперативной памяти `gvx`, никогда не вызывая системный вызов `mount(2)` внешнего `runsc`.

---

## Проверка вложенного `docker:dind` внутри `gVisor` (или `gvx` в `gvx`)

Вы можете проверить оба сценария (`rungvx` внутри `runsc` на `linux/amd64`, либо `rungvx` внутри `rungvx` на `linux/amd64` и `linux/arm64`) с помощью следующих команд:

```sh
# Внутри внешнего контейнера gVisor (runsc) или внешнего контейнера rungvx:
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

# Проверьте, что внутренний демон Docker использует нативный драйвер overlayfs (а не vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Вывод: Storage Driver: overlayfs

# Выполните многослойную сборку и запустите вложенный контейнер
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
# Вывод: nested-build-ok

kill -INT $DIND_PID
```

---

## Дополнительные материалы в этой серии

1. **[gvx: запуск контейнеров Linux, Docker и Kubernetes в одном непривилегированном процессе](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: обзор `gvx` на платформах Windows (`whpx`, `systrap`), macOS (`hvf`) и Linux (`systrap`).
2. **[Запуск Docker, docker build и docker compose без root и пользовательских пространств имён](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: как `gvx` запускает `docker:dind`, когда `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse` заблокированы.
3. **[Запуск Docker-in-Docker внутри gVisor и вложенных sandbox с помощью gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (эта статья)
4. **[Быстрые изолированные среды Docker для RL-развёртываний ИИ-агентов с помощью gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: как использовать `gvx` и однофайловые снимки Copy-on-Write на базе `ext4lite` для запуска сотен параллельных сред `SWE-bench` и RL-развёртываний со сбросом состояния за 100 миллисекунд.
