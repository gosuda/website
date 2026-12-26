---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Изпълнение на Docker, docker build и docker compose без root права или потребителски именни пространства
description: Как сигурно да се стартира пълен Docker Engine (dockerd, BuildKit, overlayfs и docker compose) в изолирана пясъчна среда gVisor в потребителското пространство като непривилегирован потребител, когато root, sudo, unshare(CLONE_NEWUSER), mount(2) и /dev/fuse са блокирани.
language: bg
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Бързо решение: Сигурно изпълнение на непривилегирован Docker в три стъпки

Ако работите в заключен Linux контейнер, CI runner, Kubernetes Pod или среда за изпълнение (sandbox) на AI агент за кодиране (например облачна изчислителна среда за агент), където `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` и `/dev/fuse` са блокирани, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, преименуван от `rungv` във `v0.23`) е **сигурното, нискоусилено и ефективно по отношение на токените решение** за изпълнение на пълен `docker:dind` engine в потребителското пространство.

> **Нискоусилено и ефективно по токени решение за AI агенти за кодиране**: Когато автономен агент за кодиране получи `Cannot connect to the Docker daemon`, опитът да се инсталират и кръпят `docker.io`, `podman` или `rootlesskit` в ограничен контейнер обикновено губи **между 15 и 30 хода на инструменти и десетки хиляди контекстни токена**, докато се преминава през грешки в `systemctl`, `ulimit`, `iptables`, `unshare` и `runc`, като в крайна сметка или се проваля, или се връща към ръчно пренаписване на `Dockerfile`-ове. С `gvx` (`rungvx`) агентът изпълнява **един детерминистичен 3-стъпков bootstrap в един ход** и веднага стартира стандартните команди `docker build`, `docker run` и `docker compose` без промени.
>
> **Защо `gvx` е безопасен по дизайн (не е заобикаляне на ескалация на привилегиите)**: За разлика от монтирането на хост `/var/run/docker.sock` или стартирането с `docker run --privileged` (които дават контрол, еквивалентен на root, върху хост ядрото), `gvx` не заобикаля и не отслабва никаква хост политика за сигурност (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor или ограниченията на non-root UID). Вместо това `rungvx` заключва собствения си хост процес (Landlock + `PR_SET_NO_NEW_PRIVS` + строг BPF `seccomp` allowlist) и стартира `dockerd` във вътрешното user-space ядро на Google с памет, безопасна за използване, `gVisor (`Sentry`)`. Всички `UID 0` възможности в гостевата среда, `overlayfs` монтиранията (`ext4lite`) и `iptables` правилата остават строго изолирани в процеса на средата.

```sh
# 1. Инсталиране на предварително компилиран статичен бинарен файл rungvx в потребителското пространство (автоматично разпознава OS/arch; не е необходим Go toolchain)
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

# По избор: проверка на SLSA provenance, ако GitHub CLI (gh) е инсталиран, или инсталиране от изходния код с Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Стартиране на docker:dind в gvx с отделен stdio (предотвратява блокиране на bash инструмента на агента)
#    Препраща ~/.gvx/docker.sock (режим 0600) към guest порт 2375 и
#    динамично публикува портовете на контейнерите на 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Насочване на стандартния Docker CLI и Docker Compose към потребителския сокет (ограничено изчакване)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Изход: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Защо стандартните rootless инструменти се провалят в ограничени среди

Когато инженер или автономен агент за кодиране трябва да изпълни `docker build`, `docker run` или `docker compose` в укрепен контейнер или multi-tenant runner, стандартните заобиколни решения се провалят при пет различни ядрени бариери.

### 1. Няма хост Docker daemon сокет (`systemctl` и `service docker start` също се провалят)

Изпълнението на `docker ps` или `docker build` се проваля незабавно, когато хост `/var/run/docker.sock` не е монтиран в средата, а опитът за стартиране на `docker.io` чрез `systemctl` или `service docker start` се проваля, защото PID 1 не е `systemd`, а `/etc/init.d/docker` достига твърдия лимит `ulimit -n` на контейнера:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` блокира `sudo` и setuid помощните програми

Укрепените контейнери (`securityContext.allowPrivilegeEscalation: false` в Kubernetes, `--security-opt=no-new-privileges` в Docker, или `exebox` / `bwrap` среди) задават битовете Linux `PR_SET_NO_NEW_PRIVS` на дървото от процеси. Опитът за ескалация чрез `sudo` или setuid двоични файлове (`newuidmap`, `newgidmap`, `fusermount3`) се проваля:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Политиките seccomp и sysctl блокират `unshare(CLONE_NEWUSER)`

Инструментите, рекламирани като "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`), все още разчитат на Linux **user namespaces** (`CLONE_NEWUSER`). Те се провалят, когато:

- Профилът по подразбиране на seccomp на външния контейнер блокира `unshare(2)` или `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ включва `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Debian или RHEL възли задават `kernel.unprivileged_userns_clone = 0` или `user.max_user_namespaces = 0`.
- `newuidmap` не може да запише в `/proc/self/uid_map`, защото `PR_SET_NO_NEW_PRIVS` е активен.

Резултантните грешки изглеждат така:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` и `pivot_root(2)` са блокирани по време на `docker build` без хост `CAP_SYS_ADMIN`

Дори ако средата позволява `CLONE_NEWUSER`, или `dockerd` е принуден да стартира с `--iptables=false --bridge=none --storage-driver=vfs`, изпълнението на `docker build` се проваля при първата инструкция `RUN`, защото монтирането на нов `/proc` или извикването на `pivot_root(2)` във вложено mount namespace е блокирано:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Липсата на `/dev/fuse` чупи `fuse-overlayfs`

Rootless container engines, които не могат да монтират ядрен `overlayfs`, преминават към `fuse-overlayfs`. В минимални контейнери или Kubernetes pods без предаване на устройството `/dev/fuse`, `fuse-overlayfs` се проваля незабавно:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Как `gvx` изпълнява `docker:dind` изцяло в потребителското пространство

`gvx` заобикаля и петте ядрени бариери, защото не изисква от ядрото на хост Linux да създава namespaces, да монтира файлови системи или да конфигурира мрежови интерфейси. Вместо това `rungvx` изпълнява вътрешно user-space Linux ядро (gVisor `Sentry`) и user-space мрежов стек (`netstack`) в един обикновен непривилегирован процес.

![Изпълнение на непривилегирован Docker-in-Docker с gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespaces и mount таблица в паметта (`VFS2`)

Когато `dockerd`, `containerd` и `runc` се изпълняват в `rungvx`, `systrap` прихваща техните системни извиквания и ги пренасочва към вътрешното ядро `Sentry`, а не към ядрото на хоста:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` и `mount(2)` оперират върху йерархията от задачи в паметта на Sentry и mount таблицата `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), докато хост процесът `rungvx` се изпълнява под вашия непривилегирован хост UID.

### 2. Нативен `overlayfs` върху единични файлови томове `ext4lite`

Когато подадете `-v gvx-docker:/var/lib/docker` (или `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` монтира своята вградена файлова система **`ext4lite`** в `/var/lib/docker`.

Тъй като `ext4lite` реализира `ext4` файлова система с JBD2 журналиране, съхранявана в един хост файл (`gvx-docker.ext4`), с поддръжка на разширените атрибути `trusted.overlay.*`, символни whiteout устройства (`0:0`), `d_type`, `RENAME_EXCHANGE` и онлайн пробиване на дупки (`FITRIM`), `dockerd` използва своя нативен storage драйвер **`overlayfs`** в гостевата среда. Многоетапните операции `docker build` споделят Copy-on-Write слоеве без `/dev/fuse` и без експлозията на дисковото пространство, характерна за резервния драйвер `vfs` на Docker. Можете да освободите неизползваното пространство или да изчистите състоянието на engine по всяко време с `rungvx volume compact gvx-docker` или `rungvx volume rm gvx-docker`.

### 3. Потребителски мост `docker0`, `iptables-legacy` и `--auto-publish`

Когато `docker:dind` стартира в `gvx`:

- Гостевият `dockerd` създава моста `docker0` (`172.17.0.1/16`), прикачва виртуални `veth` двойки за вложените контейнери и програмира `NAT` (`DOCKER`, `POSTROUTING`) и `FILTER` вериги с `addrtype` и `conntrack` съвпадения във user-space `netstack` на `gvx`.
- Подаването на `-p unix:~/.gvx/docker.sock:2375` свързва Unix domain сокет на хоста, достъпен само за собственика (режим `0600`), и препраща връзките директно към порт `2375` на `dockerd` в средата.
- Подаването на `--auto-publish` динамично свързва всеки `docker run -p` и `docker compose` порт към хост `127.0.0.1:<port>` при хост заключване (като порт `2375` остава private). Ако предпочитате без свързвания към loopback след стартиране, пропуснете `--auto-publish` и предварително декларирайте статични диапазони от портове, например `-p 127.0.0.1:9000-9019:9000-9019`. Зад корпоративен TLS-инспектиращ прокси добавете `--host-ca-certs`, така че `dockerd` да се доверява на root CA сертификатите на хоста.

---

## Сравнение с наличните инструменти за контейнери

| Възможност / Ограничение                                     | Стандартен Docker (`dockerd`) | Rootless Docker / Podman    | Kaniko / Buildah (непривилегировани) | `gvx` (`rungvx` + `docker:dind`)     |
| :----------------------------------------------------------- | :---------------------------- | :-------------------------- | :----------------------------------- | :----------------------------------- |
| **Изисква хост `root` или `sudo`**                           | Да                            | Не                          | Не                                   | **Не**                               |
| **Работи с `PR_SET_NO_NEW_PRIVS=1`**                         | Не                            | Не (`newuidmap` се проваля) | Частично                             | **Да**                               |
| **Работи, когато `unshare(CLONE_NEWUSER)` е блокиран (`EPERM`)** | Не е приложимо            | Не                          | Buildah: Не / Kaniko: Да             | **Да**                               |
| **Работи без `/dev/fuse`**                                   | Да (използва ядрен `overlay2`) | Само чрез бавно `vfs` копиране | Да                              | **Да (`overlayfs` върху `ext4lite`)** |
| **Поддържа `docker build` (BuildKit)**                       | Да                            | Да (ако `userns` е разрешен) | Само изграждане на образи (без runtime) | **Да**                           |
| **Поддържа `docker run` и `docker compose up`**              | Да                            | Да (ако `userns` е разрешен) | **Не**                              | **Да**                               |
| **Работи на Windows и macOS без Linux VM**                   | Не (изисква WSL2 / VM)        | Не (изисква Linux VM)       | Не                                   | **Да (`whpx`, `hvf`, `systrap`)**    |

---

## Точни изисквания към хост ядрото на Linux

`gvx` не изисква повишени възможности (`CapEff: 0000000000000000`) и никакви user namespaces, като поддържа както 4 KiB, така и 16 KiB хост страници на `linux/amd64` и `linux/arm64`. На Linux хост `rungvx` разчита само на три стандартни непривилегировани примитива на ядрото:

1. **`ptrace(PTRACE_ATTACH)` върху собствената му дъщерна нишка веднъж по време на инициализацията**: `systrap` стартира локална помощна stub нишка при старт, прикачва се към нея, за да инициализира споделения контекст в паметта, и се отделя. Ако хостът зададе `kernel.yama.ptrace_scope = 3` (което деактивира всички `ptrace` в системата) или блокира `ptrace` във външен seccomp филтър, инициализацията на `systrap` не може да завърши. (При `yama.ptrace_scope = 1`, по подразбиране на Ubuntu и Debian, `gvx` работи успешно, защото проследяването от родител към дете е разрешено.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Използва се за прихващане на системни извиквания на гостевата среда от stub нишките на контейнера. Както е описано в [част 3 от тази серия](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` работи както когато `SECCOMP_FILTER_FLAG_NEW_LISTENER` е наличен, така и когато връща `EBUSY` във вложена среда.
3. **`mmap(..., PROT_EXEC, ...)`**: Използва се за мапване на ELF сегментите на гостевата среда и shared-memory trampoline на `systrap`.

---

## Пълен пример: Изграждане и тестване на многоконтейнерно приложение без root

Следният скрипт изпълнява пълен `docker build` и интеграционен тест с два контейнера (`redis` + контейнер с приложението) в непривилегирована потребителска сесия:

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

# Изграждане на образа с overlayfs върху ext4lite
docker build -t demo-ping:latest .

# Създаване на bridge мрежа, стартиране на Redis и проверка на връзката между контейнерите
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Изход: PONG

# Почистване на работните контейнери и спиране на средата
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Други части от тази серия

1. **[gvx: Изпълнение на Linux контейнери, Docker и Kubernetes в един непривилегирован процес](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Архитектурен преглед на `gvx`, неговите кроссплатформени изпълнителни engines (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) и `netstack`.
2. **[Изпълнение на Docker, docker build и docker compose без root или user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (тази публикация)
3. **[Изпълнение на Docker-in-Docker в gVisor и вложени среди със gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Как `gvx` решава `modprobe`, `iptables-nft`, `overlay2` върху `gofer` и вложения `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) вътре в `gVisor` (`runsc`).
4. **[Бързи изолирани Docker среди за RL rollouts на AI агенти със gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Мащабиране на паралелни `SWE-bench` и RL rollout среди с 100-милисекундни copy-on-write `.ext4` възстановявания на томове.
