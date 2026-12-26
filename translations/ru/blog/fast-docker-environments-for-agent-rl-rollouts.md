---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Быстрые изолированные среды Docker для RL rollouts ИИ-агентов с помощью gvx
description: Как безопасно запускать сотни параллельных, строго изолированных непривилегированных сред Docker и Kubernetes для SWE-bench и RL rollouts агентов программирования со сбросом томов copy-on-write ext4lite за 100 миллисекунд.
language: ru
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Узкие места безопасности и инфраструктуры в RL rollouts агентов программирования

Обучение и оценка агентов программной инженерии с использованием бенчмарков и фреймворков reinforcement learning (RL), таких как **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** и **OpenHands**, требуют выполнения тысяч одновременных rollouts **недоверенного кода, сгенерированного LLM**. В реальных задачах программной инженерии агент не ограничивается редактированием текстовых файлов: он выполняет `docker build`, запускает базы данных и микросервисы посредством `docker compose`, исполняет наборы интеграционных тестов и анализирует журналы контейнеров.

При масштабировании rollouts (от 128 до 1 024 одновременных эпизодов на кластер) существующая контейнерная инфраструктура сталкивается с четырьмя системными узкими местами безопасности и производительности:

1. **Конкуренция за блокировки хостового `dockerd` и утечка состояния**: Направление сотен одновременных RL workers на единый хостовый сокет `/var/run/docker.sock` предоставляет каждому агенту доступ к хостовому daemon, эквивалентный правам root, сериализует распаковку слоев образов, исчерпывает пул подсетей `docker0`, вызывает ошибки `Another app is currently holding the xtables lock` в хостовом `iptables` и приводит к утечке осиротевших контейнеров между эпизодами.
2. **Риск побега из привилегированного контейнера DinD**: Запуск стандартных контейнеров `docker:dind` требует флага `--privileged` (`CAP_SYS_ADMIN`), что открывает недоверенным RL rollouts доступ к необработанным блочным устройствам хоста, cgroup release agents и модулям ядра.
3. **Ограничения аппаратной виртуализации (`/dev/kvm`)**: Среды выполнения MicroVM (`Firecracker`, `QEMU`, `Kata Containers`) обеспечивают чистую изоляцию внутренних ядер, однако требуют наличия `/dev/kvm`. Стандартные Kubernetes pods без вложенной виртуализации, bare-metal облачные инстансы с отключенным KVM и существующие песочницы `gVisor` (`runsc`) не способны запускать KVM microVMs.
4. **Высокая задержка сброса эпизода (`env.reset()`)**: Запуск чистой среды `docker:dind` с загрузкой или распаковкой базовых образов для каждого RL эпизода занимает от 10 до 60 секунд, вследствие чего GPU training workers простаивают в ожидании сброса среды.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, переименованный из `rungv` в `v0.23`, и Go SDK `z.gfire.dev/gvx/pkg/gvx`) предоставляет **безопасную, не требующую значительных усилий и эффективную по токенам среду выполнения rollouts**, которая устраняет все четыре узких места. Каждая среда rollout выполняется как **единый непривилегированный, самоизолированный процесс в user-space** (изолированный ядром Google gVisor `Sentry`, `pkg/hostlockdown` и in-memory `netstack`), чье полное состояние `/var/lib/docker` размещается внутри **одного файла `.ext4` с поддержкой copy-on-write (`ext4lite`)**.

> **Низкозатратное и эффективное по токенам выполнение для агентов**: Когда `docker build` или `docker compose` функционируют без дополнительной настройки внутри каждого эпизода (либо могут быть развернуты агентом за один ход из трех команд посредством `rungvx`), RL rollouts не расходуют токены контекстного окна или бюджет шагов на устранение сбоев `ulimit` при `service docker start`, ошибок `iptables-nft` или отказов `pivot_root` в `runc`. Каждый токен траектории направляется на решение непосредственно задачи программной инженерии.
>
> **Безопасность нулевых привилегий для недоверенных rollouts агентов**: Каждый эпизод `gvx` блокирует собственный процесс в ОС хоста до запуска гостевого кода (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` в Linux, Seatbelt `deny default` в macOS, Untrusted/Restricted Token + Job Object в Windows). Даже если RL-агент выполнит `docker run --privileged` или деструктивные команды `rm -rf /` внутри своего эпизода, данные операции остаются строго ограниченными ядром `Sentry` в user-space и эфемерным файлом тома `.ext4` этого эпизода.

---

## Архитектура rollouts: параллельные непривилегированные инстансы и снимки reflink

В `gvx` каждый worker rollout представляет собой обычный непривилегированный процесс ОС с собственным ядром gVisor `Sentry`, собственным user-space `netstack` (`10.0.2.15/24`) и собственным блочным томом `ext4lite` (`ep-N.ext4`), при этом разделяя доступный только для чтения контентно-адресуемый кэш образов OCI в формате `erofs` через page cache хоста.

![Параллельная архитектура RL rollouts агентов с помощью gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Почему однофайловые тома `ext4lite` меняют экономику сброса RL

Поскольку файловая система `ext4lite` в `gvx` хранит полноценный том `ext4` с журналированием JBD2 (включая каталоги слоев `overlayfs` Docker, расширенные атрибуты `trusted.overlay.*`, узлы устройств whiteout и метаданные образов) внутри одного обычного файла хоста, управление жизненным циклом эпизода сводится к одной файловой операции:

1. **`env.reset()` за 100 миллисекунд посредством `cp --reflink=always`**:
   - Вы однократно формируете файл `golden-docker.ext4`, содержащий предварительно загруженные базовые образы (`python:3.11`, `postgres:16`, `redis:7` или базовые образы `SWE-bench` для конкретной задачи).
   - В начале каждого RL эпизода команда `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (в XFS, Btrfs, ZFS или macOS APFS) создает независимый клон Copy-on-Write менее чем за 100 миллисекунд без копирования базовых дисковых блоков.
   - Дополнительное дисковое пространство потребляют исключительно блоки размером 4 KiB, измененные в ходе данного конкретного эпизода, а параметр `size=` ограничивает рост тома на эпизод, предотвращая заполнение диска worker при неконтролируемой сборке.
2. **Очистка без остаточных артефактов (`env.close()`)**:
   - Завершение процесса `rungvx` (`sb.Close()` в Go) и удаление ссылки `ep-0042.ext4` освобождают 100% процессов, сетевых сокетов, точек монтирования и хранилища эпизода примерно за 10 миллисекунд. Ничего не монтируется в таблице монтирования ядра хоста и не регистрируется в хостовых cgroups.

---

## Пошаговый рабочий процесс: эталонный снимок `.ext4` и быстрый сброс эпизода

Вы можете установить `rungvx` на каждый узел rollout worker либо путем загрузки предварительно собранного бинарного файла с аттестацией SLSA из [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` и проверки `rungvx-${VERSION}-linux-amd64.tar.gz` с помощью `--bundle "rungvx-${VERSION}.sigstore.json"`), либо выполнив `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Шаг 1: Однократное создание эталонного тома `docker:dind`

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Запуск исходного инстанса docker:dind на базе golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Предварительное заполнение базовыми образами и кэшем сборки внутри golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Корректная остановка исходного инстанса для сброса и уплотнения образа ext4lite
kill -INT $SEED_PID
wait $SEED_PID
```

### Шаг 2: Запуск параллельных RL эпизодов за 100 миллисекунд

Каждый параллельный rollout worker клонирует `golden-docker.ext4` посредством reflink и запускает изолированный инстанс `docker:dind`, в котором все образы уже присутствуют в `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Мгновенный клон Copy-on-Write (~100 мс на XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Запуск изолированного непривилегированного эпизода с 4 GiB RAM, 2 CPU, лимитами PID/диска и изоляцией LAN
LOG="/tmp/gvx-${EPISODE_ID}.log"
rungvx run \
  -m 4g --cpus 2 --pids-limit 512 \
  -isolate-lan \
  -p "unix:${SOCK}:2375" \
  --mount "type=volume,src=/srv/rl-episodes/${EPISODE_ID}.ext4,dst=/var/lib/docker,size=10g" \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >"$LOG" 2>&1 </dev/null &
EP_PID=$!

export DOCKER_HOST="unix://${SOCK}"
for i in $(seq 1 100); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$EP_PID" 2>/dev/null || { cat "$LOG" >&2; exit 1; }
  sleep 0.2
done

# Внутри rollout worker образы доступны незамедлительно без загрузки по сети
docker images

# Завершение эпизода после вычисления reward (~10 мс)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### За пределами клонирования дисков: теплые checkpoints, наложения томов CoW и контроль исходящего трафика

Недавние выпуски `gvx` добавляют три примитива, адаптированных для высокоплотных парков оценки:

- **Теплые снимки процессов (`rungvx checkpoint` / `rungvx restore`)**: Предварительно откройте `-checkpoint-dir` и управляющий сокет (`-S`), чтобы сохранить память, дерево процессов, точки монтирования и сетевое состояние работающей песочницы в пакет и возобновить ее в новом заблокированном процессе, избегая холодного запуска для предварительно прогретых сред оценки.
- **Наложения томов Copy-on-Write (`--mount type=overlay`) и эфемерные тома**: Для общих доступных только для чтения репозиториев бенчмарков, наборов данных или кэшей пакетов (даже в файловых системах без поддержки reflink) сотни workers могут совместно использовать один базовый том `.ext4` с блокировкой `LOCK_SH` в режиме только для чтения под эфемерным `tmpfs` или постоянной верхней ветвью (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Храните сам каталог `/var/lib/docker` на прямом томе `ext4lite`, клонированном через reflink, чтобы внутренний драйвер `overlayfs` Docker располагал верхней файловой системой, отличной от overlay. Используйте `--mount type=volume,ephemeral,size=4g,dst=/scratch` для автоматически очищаемых ограниченных временных дисков.
- **Оперативное управление (`gvx-ctrl/2`) и межсетевые экраны хоста NAT**: Подключите `-S` для выполнения команд `rungvx exec`, `cp`, `stats` и оперативного `update`, а также применяйте списки разрешенных адресов для каждого эпизода вне гостевой среды с помощью `--nat-policy-file` (в дополнение к `-isolate-lan` и ограничениям пропускной способности `--net-tx-bps`/`--net-rx-bps`).

---

## Программный пул rollouts с использованием Go SDK `z.gfire.dev/gvx/pkg/gvx`

Если ваш сервер сред RL или тестовая обвязка оценки написаны на Go (или вызывают Go daemon rollouts по gRPC), вы можете управлять параллельными контейнерными эпизодами напрямую через `z.gfire.dev/gvx/pkg/gvx`. Учитывайте компромисс блокировки хоста: `gvx.New` по умолчанию применяет необратимую блокировку хоста на уровне всего процесса, поэтому **для строгой трехкольцевой изоляции хоста на каждый эпизод порождайте один дочерний процесс `rungvx` на эпизод**; при выполнении нескольких эпизодов внутри одного долгоживущего процесса worker на Go совместно используйте единый `LayerCache` (постоянное кэширование верификации `.erofs.id` начиная с `v0.25+`) и задайте `DisableHostLockdown: true`:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"z.gfire.dev/gvx/pkg/gvx"
	"z.gfire.dev/gvx/pkg/oci"
)

func runEpisode(ctx context.Context, cache *oci.LayerCache, goldenExt4, scratchDir string, epID int) error {
	epExt4 := filepath.Join(scratchDir, fmt.Sprintf("ep-%04d.ext4", epID))
	defer os.Remove(epExt4)

	// 1. Клонирование эталонного тома ext4lite посредством reflink
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Применение ограничения астрономического времени на эпизод
	epCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sb, err := gvx.New(epCtx, gvx.Config{
		Platform:               gvx.PlatformAuto,
		NetworkMode:            gvx.NetModeNAT,
		IsolateLAN:             true,
		NetRaw:                 true,
		AllowPacketSocketWrite: true,
		AllowSUID:              true,
		LayerCache:             cache,
		// Требуется при запуске нескольких эпизодов в одном процессе хоста
		// (для полной трехкольцевой блокировки хоста на эпизод запускайте rungvx на каждый эпизод).
		DisableHostLockdown: true,
		OCIImage:            "docker:dind",
		Entrypoint:          []string{"sh", "-c"},
		EntrypointSet:       true,
		Cmd: []string{
			"dockerd-entrypoint.sh --tls=false >/var/log/dockerd.log 2>&1 & " +
				"until docker info >/dev/null 2>&1; do sleep 0.2; done && " +
				"docker run --rm python:3.11-slim python -c 'print(6 * 7)'",
		},
		Envv: []string{"DOCKER_TLS_CERTDIR="},
		Mounts: []gvx.Mount{
			{
				Kind:      gvx.MountVolume,
				ImagePath: epExt4,
				GuestPath: "/var/lib/docker",
				SizeBytes: 10 << 30, // Ограничение роста 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Ограничение 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 гостевых задач
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return fmt.Errorf("init episode %d: %w", epID, err)
	}
	defer sb.Close()

	exitCode, err := sb.Run(epCtx)
	if err != nil {
		return fmt.Errorf("run episode %d: %w", epID, err)
	}

	log.Printf("episode %d finished: exit=%d stdout=%q", epID, exitCode, stdout.String())
	return nil
}

func main() {
	ctx := context.Background()
	cache, err := gvx.NewLayerCache("")
	if err != nil {
		log.Fatal(err)
	}
	if err := runEpisode(ctx, cache, "/srv/rl-snapshots/golden-docker.ext4", "/srv/rl-episodes", 1); err != nil {
		log.Fatal(err)
	}
}
```

---

## Сравнение сред выполнения песочниц для Agent RL

| Метрика / Требование                                               | Общий хостовый `dockerd`              | Привилегированный `docker:dind` | Firecracker / KVM MicroVM          | Стандартный `gVisor` (`runsc`)         | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :----------------------------------------------------------------- | :------------------------------------ | :------------------------------ | :--------------------------------- | :------------------------------------- | :---------------------------------------------------------- |
| **Требуется хостовый `root` или `--privileged`**                   | Да (`docker.sock` = root)             | Да (`--privileged`)             | Нужен `/dev/kvm` + настройка `TAP` | Да (или `userns` + `mount`)            | **Нет (единый непривилегированный процесс)**                |
| **Работает внутри непривилегированных K8s Pods / существующего `runsc`** | Нет                                   | Нет                             | Нет (отсутствует `/dev/kvm`)       | Сбой (`EBUSY` при вложенном seccomp)   | **Да (автоматический откат к циклу futex)**                 |
| **Поддерживает внутренние `docker build` и `docker compose`**      | Разделяет хостовый daemon             | Да                              | Да                                 | Сбой без настройки хостового DinD      | **Да (`overlayfs` поверх `ext4lite`)**                      |
| **Сетевая изоляция на уровне эпизода**                             | Общая блокировка `docker0` / `xtables` | Отдельное пространство имен     | Отдельный NIC виртуальной машины   | Отдельный netns                        | **Изолированный `netstack` + хостовая политика NAT**        |
| **Задержка теплого сброса эпизода (`env.reset()`)**                | от 5 с до 30 с (очистка контейнеров/томов) | от 10 с до 60 с (холодный daemon) | ~150 мс (снимок VM)                | от 5 с до 20 с                         | **~100 мс (`cp --reflink=always` `.ext4`) / `checkpoint`**  |
| **Кроссплатформенная локальная разработка (Windows / macOS / Linux)** | Требуется Linux VM                    | Требуется Linux VM              | Только Linux KVM                   | Только Linux                           | **Нативно в Windows, macOS, Linux и Android**               |

---

## Дополнительное чтение в этой серии

1. **[gvx: Запуск контейнеров Linux, Docker и Kubernetes в одном непривилегированном процессе](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Полный архитектурный обзор `gvx` в Windows (`whpx`, `systrap`), macOS (`hvf`) и Linux (`systrap`).
2. **[Запуск Docker, docker build и docker compose без root и User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Краткое руководство из 3 шагов по начальной настройке и устранению неполадок при блокировке `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse`.
3. **[Запуск Docker-in-Docker внутри gVisor и вложенных песочниц с помощью gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Подробный разбор причин, по которым `docker.io` и вложенный `runsc` завершаются сбоем внутри `gVisor` (`runsc`), и механизма отката `gvx` к циклу futex `_RUN_SYSCALL_LOOP` при `EBUSY`.
4. **[Быстрые изолированные среды Docker для RL rollouts ИИ-агентов с помощью gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (эта публикация)
