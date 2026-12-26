---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Запуск Docker, docker build и docker compose без прав root и без user namespaces
description: Как безопасно запускать полноценный Docker Engine (dockerd, BuildKit, overlayfs и docker compose) внутри изолированной user-space sandbox-среды gVisor от имени непривилегированного пользователя, когда root, sudo, unshare(CLONE_NEWUSER), mount(2) и /dev/fuse заблокированы.
language: ru
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Быстрое решение: безопасный непривилегированный Docker в три шага

Если вы работаете внутри ограниченного Linux container, CI runner, Kubernetes Pod или sandbox-среды AI coding agent (например, в облачной вычислительной среде агента), где `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` и `/dev/fuse` заблокированы, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, переименованный из `rungv` в версии `v0.23`) представляет собой **безопасное, не требующее значительных усилий и экономичное с точки зрения расхода токенов решение** для запуска полноценного движка `docker:dind` в user space.

> **Решение с минимальными затратами усилий и токенов для AI coding agents**: когда автономный coding agent сталкивается с ошибкой `Cannot connect to the Docker daemon`, попытки установить и пропатчить `docker.io`, `podman` или `rootlesskit` внутри ограниченного container обычно приводят к потере **от 15 до 30 итераций вызовов инструментов и десятков тысяч токенов контекста** на циклическое перебирание ошибок `systemctl`, `ulimit`, `iptables`, `unshare` и `runc`, и в конечном счёте заканчиваются неудачей либо вынужденным переписыванием `Dockerfile` вручную. С помощью `gvx` (`rungvx`) агент выполняет **одну детерминированную трёхшаговую процедуру инициализации за один ход** и немедленно запускает стандартные команды `docker build`, `docker run` и `docker compose` без изменений.
>
> **Почему `gvx` безопасен по своей архитектуре (а не является обходным путём для эскалации привилегий)**: в отличие от монтирования хостового `/var/run/docker.sock` или запуска `docker run --privileged` (которые предоставляют контроль над host kernel, эквивалентный правам root), `gvx` не обходит и не ослабляет ни одну политику безопасности хоста (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor или ограничения non-root UID). Вместо этого `rungvx` изолирует собственный хостовый процесс (Landlock + `PR_SET_NO_NEW_PRIVS` + строгий allowlist BPF `seccomp`) и запускает `dockerd` внутри разработанного компанией Google memory-safe user-space kernel **gVisor (`Sentry`)**. Все гостевые capabilities `UID 0`, точки монтирования `overlayfs` (`ext4lite`) и правила `iptables` остаются строго изолированными внутри процесса sandbox.

```sh
# 1. Установка готового статического бинарного файла rungvx в user space (автоматически определяет OS/arch; Go toolchain не требуется)
mkdir -p ~/.local/bin ~/.gvx
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -))
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ~/.local/bin/rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ~/.local/bin/rungvx 2>/dev/null || true
rm -rf "${TMP}"

# Необязательно: проверка подлинности SLSA provenance при наличии GitHub CLI (gh) или установка из исходного кода с Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Запуск docker:dind внутри gvx с отсоединённым stdio (предотвращает зависание bash-инструмента агента)
#    Перенаправляет ~/.gvx/docker.sock (режим 0600) на гостевой порт 2375 и
#    динамически публикует порты контейнеров на 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Направление стандартных Docker CLI и Docker Compose на сокет в user space (ограниченное по времени ожидание)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Вывод: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Почему стандартные rootless-инструменты не работают в ограниченных sandbox-средах

Когда инженер или автономный coding agent пытается выполнить `docker build`, `docker run` или `docker compose` внутри защищённого container или multi-tenant runner, стандартные обходные решения терпят неудачу на пяти различных барьерах ядра.

### 1. Отсутствие хостового сокета Docker daemon (`systemctl` и `service docker start` также не работают)

Выполнение `docker ps` или `docker build` немедленно завершается ошибкой, когда хостовый `/var/run/docker.sock` не примонтирован в среду, а попытка запустить `docker.io` через `systemctl` или `service docker start` завершается неудачей, поскольку PID 1 не является `systemd`, а `/etc/init.d/docker` упирается в жёсткий лимит `ulimit -n` контейнера:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` блокирует `sudo` и setuid-утилиты

Защищённые контейнеры (`securityContext.allowPrivilegeEscalation: false` в Kubernetes, `--security-opt=no-new-privileges` в Docker или sandbox-среды `exebox` / `bwrap`) устанавливают бит Linux `PR_SET_NO_NEW_PRIVS` на дереве процессов. Попытка повысить привилегии с помощью `sudo` или setuid-бинарных файлов (`newuidmap`, `newgidmap`, `fusermount3`) завершается ошибкой:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Политики seccomp и sysctl блокируют `unshare(CLONE_NEWUSER)`

Инструменты, позиционируемые как «rootless» (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`), по-прежнему зависят от Linux **user namespaces** (`CLONE_NEWUSER`). Они перестают работать всякий раз, когда:

- Профиль seccomp внешнего контейнера по умолчанию блокирует `unshare(2)` или `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ активирует `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Узлы Debian или RHEL устанавливают `kernel.unprivileged_userns_clone = 0` или `user.max_user_namespaces = 0`.
- `newuidmap` не может выполнить запись в `/proc/self/uid_map`, поскольку активен флаг `PR_SET_NO_NEW_PRIVS`.

Возникающие ошибки выглядят следующим образом:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` и `pivot_root(2)` заблокированы во время `docker build` без хостовой привилегии `CAP_SYS_ADMIN`

Даже если среда разрешает `CLONE_NEWUSER` или `dockerd` принудительно запускается с параметрами `--iptables=false --bridge=none --storage-driver=vfs`, выполнение `docker build` завершается сбоем на первой инструкции `RUN`, поскольку монтирование нового `/proc` или вызов `pivot_root(2)` внутри вложенного mount namespace заблокированы:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Отсутствие `/dev/fuse` нарушает работу `fuse-overlayfs`

Rootless container engines, которые не могут смонтировать ядерную `overlayfs`, переходят на резервный вариант `fuse-overlayfs`. В минимальных контейнерах или pod-ах Kubernetes без проброса устройства `/dev/fuse` работа `fuse-overlayfs` немедленно завершается ошибкой:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Как `gvx` запускает `docker:dind` полностью в user space

`gvx` обходит все пять барьеров ядра, поскольку не запрашивает у хостового Linux kernel создание namespaces, монтирование файловых систем или настройку сетевых интерфейсов. Вместо этого `rungvx` запускает внутреннее user-space Linux kernel (gVisor `Sentry`) и user-space network stack (`netstack`) внутри одного обычного непривилегированного процесса.

![Запуск непривилегированного Docker-in-Docker с помощью gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespaces и таблица монтирования в памяти (`VFS2`)

Когда `dockerd`, `containerd` и `runc` выполняются внутри `rungvx`, механизм `systrap` перехватывает их системные вызовы и направляет их во встроенное в процесс ядро `Sentry` вместо ядра хоста:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` и `mount(2)` оперируют иерархией задач в памяти ядра Sentry и таблицей монтирования `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), тогда как хостовый процесс `rungvx` работает под вашим непривилегированным хостовым UID.

### 2. Нативная `overlayfs` на однофайловых томах `ext4lite`

При передаче `-v gvx-docker:/var/lib/docker` (или `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`) `gvx` монтирует встроенную файловую систему **`ext4lite`** в `/var/lib/docker`.

Поскольку `ext4lite` реализует журналируемую (JBD2) файловую систему `ext4` внутри одного файла хоста (`gvx-docker.ext4`) с поддержкой расширенных атрибутов `trusted.overlay.*`, символьных whiteout-устройств (`0:0`), `d_type`, `RENAME_EXCHANGE` и онлайн-освобождения блоков (hole punching, `FITRIM`), `dockerd` использует внутри гостевой системы свой нативный драйвер хранения **`overlayfs`**. Многоэтапные операции `docker build` совместно используют слои Copy-on-Write без `/dev/fuse` и без чрезмерного разрастания дискового пространства, характерного для резервного драйвера `vfs` в Docker. Вы можете в любой момент освободить неиспользуемое пространство или удалить состояние движка с помощью команд `rungvx volume compact gvx-docker` или `rungvx volume rm gvx-docker`.

### 3. Мост `docker0` в user space, `iptables-legacy` и `--auto-publish`

При запуске `docker:dind` внутри `gvx`:

- Гостевой `dockerd` создаёт мост `docker0` (`172.17.0.1/16`), подключает виртуальные пары `veth` для вложенных контейнеров и программирует цепочки `NAT` (`DOCKER`, `POSTROUTING`) и `FILTER` с критериями сопоставления `addrtype` и `conntrack` внутри user-space `netstack` среды `gvx`.
- Передача `-p unix:~/.gvx/docker.sock:2375` привязывает хостовый Unix domain socket, доступный только владельцу (режим `0600`), и перенаправляет соединения напрямую на порт `2375` демона `dockerd` внутри sandbox.
- Передача `--auto-publish` динамически привязывает каждый порт `docker run -p` и `docker compose` к хостовому адресу `127.0.0.1:<port>` в условиях изоляции хоста (сохраняя порт `2375` закрытым). Если вы предпочитаете не выполнять loopback-привязки после загрузки, опустите `--auto-publish` и заранее объявите статические диапазоны портов, например `-p 127.0.0.1:9000-9019:9000-9019`. При работе за корпоративным прокси-сервером с инспекцией TLS добавьте `--host-ca-certs`, чтобы `dockerd` доверял корневым сертификатам CA хоста.

---

## Сравнение с существующими инструментами контейнеризации

| Возможность / Ограничение                                   | Стандартный Docker (`dockerd`)  | Rootless Docker / Podman        | Kaniko / Buildah (непривилегированный) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :------------------------------ | :------------------------------ | :------------------------------------- | :---------------------------------- |
| **Требуется хостовый `root` или `sudo`**                     | Да                              | Нет                             | Нет                                    | **Нет**                             |
| **Работает при `PR_SET_NO_NEW_PRIVS=1`**                     | Нет                             | Нет (`newuidmap` не работает)   | Частично                               | **Да**                              |
| **Работает при блокировке `unshare(CLONE_NEWUSER)` (`EPERM`)** | Н/П                             | Нет                             | Buildah: Нет / Kaniko: Да              | **Да**                              |
| **Работает без `/dev/fuse`**                                 | Да (использует kernel `overlay2`) | Только через медленное копирование `vfs` | Да                                     | **Да (`overlayfs` на `ext4lite`)**  |
| **Поддерживает `docker build` (BuildKit)**                   | Да                              | Да (если разрешён `userns`)     | Только сборка образов (без runtime)    | **Да**                              |
| **Поддерживает `docker run` и `docker compose up`**          | Да                              | Да (если разрешён `userns`)     | **Нет**                                | **Да**                              |
| **Работает на Windows и macOS без Linux VM**                 | Нет (требует WSL2 / VM)         | Нет (требует Linux VM)          | Нет                                    | **Да (`whpx`, `hvf`, `systrap`)**   |

---

## Точные требования к хостовому ядру в Linux

`gvx` требует нулевого количества повышенных capabilities (`CapEff: 0000000000000000`) и нулевого количества user namespaces, а также поддерживает страницы хоста размером как 4 KiB, так и 16 KiB на архитектурах `linux/amd64` и `linux/arm64`. На хосте Linux `rungvx` опирается лишь на три стандартных непривилегированных примитива ядра:

1. **`ptrace(PTRACE_ATTACH)` к собственному дочернему потоку один раз во время инициализации**: `systrap` порождает локальный вспомогательный stub-поток при запуске, подключается к нему для инициализации контекста разделяемой памяти и отключается. Если на хосте установлено значение `kernel.yama.ptrace_scope = 3` (которое отключает `ptrace` на уровне всей системы) или `ptrace` заблокирован внешним фильтром seccomp, инициализация `systrap` не может завершиться. (При `yama.ptrace_scope = 1`, используемом по умолчанию в Ubuntu и Debian, `gvx` работает успешно, поскольку трассировка дочернего процесса родительским разрешена.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: используется для перехвата гостевых системных вызовов от stub-потоков контейнера. Как рассмотрено в [части 3 данной серии](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` функционирует как при доступности `SECCOMP_FILTER_FLAG_NEW_LISTENER`, так и в случае, когда этот флаг возвращает `EBUSY` внутри вложенной sandbox-среды.
3. **`mmap(..., PROT_EXEC, ...)`**: используется для отображения гостевых сегментов ELF и трамплина разделяемой памяти `systrap`.

---

## Сквозной пример: сборка и тестирование многоконтейнерного приложения без прав root

Следующий скрипт выполняет полную сборку `docker build` и интеграционное тестирование двух контейнеров (`redis` + контейнер приложения) внутри непривилегированного пользовательского сеанса:

```sh
mkdir -p ~/.gvx
rungvx run \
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

mkdir -p /tmp/demo-app && cd /tmp/demo-app
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN apk add --no-cache redis
CMD ["redis-cli", "-h", "cache", "ping"]
EOF

# Сборка образа с использованием overlayfs на ext4lite
docker build -t demo-ping:latest .

# Создание bridge-сети, запуск Redis и проверка связности между контейнерами
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Вывод: PONG

# Удаление рабочих контейнеров и остановка sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Дополнительные материалы этой серии

1. **[gvx: запуск Linux-контейнеров, Docker и Kubernetes в одном непривилегированном процессе](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: архитектурный обзор `gvx`, его кроссплатформенных движков выполнения (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) и `netstack`.
2. **[Запуск Docker, docker build и docker compose без прав root и без user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (данная статья)
3. **[Запуск Docker-in-Docker внутри gVisor и вложенных sandbox-сред с помощью gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: как `gvx` решает проблемы с `modprobe`, `iptables-nft`, `overlay2` поверх `gofer` и вложенным `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) внутри `gVisor` (`runsc`).
4. **[Быстрые изолированные Docker-среды для RL-rollout'ов AI-агентов с помощью gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: масштабирование параллельных сред `SWE-bench` и RL-rollout'ов со сбросом copy-on-write томов `.ext4` за 100 миллисекунд.
