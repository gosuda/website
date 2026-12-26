---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Бързи изолирани Docker среди за RL развъртания на AI агенти с gvx
description: Как да се изпълняват сигурно стотици паралелни, силно изолирани непривилегировани среди на Docker и Kubernetes за SWE-bench и rollouts при обучение с подсилване на агенти за кодиране, с нулиране на томове ext4lite с copy-on-write за 100 милисекунди.
language: bg
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Тясното място в сигурността и инфраструктурата при RL rollouts на кодиращи агенти

Обучението и оценяването на агенти за софтуерно инженерство върху бенчмаркове и frameworks за reinforcement learning (RL), като **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** и **OpenHands**, изисква изпълнение на хиляди едновременни rollouts с **недоверен, генериран от LLM код**. В реални задачи за софтуерно инженерство агентът не само редактира текстови файлове: той изпълнява `docker build`, стартира бази данни и microservices чрез `docker compose`, изпълнява интеграционни тестови набори и проверява логове на контейнери.

При мащаб на rollouts (128 до 1 024 едновременни епизода на клъстер) съществуващата контейнерна инфраструктура се сблъсква с четири системни тесни места по отношение на сигурността и производителността:

1. **Конкуренция за заключвания на хост `dockerd` и изтичане на състояние**: Насочването на стотици едновременни RL workers към един хост `/var/run/docker.sock` дава на всеки агент достъп, еквивалентен на root, до демона на хоста, сериализира извличането на image layers, изчерпва subnet адресите на `docker0`, предизвиква грешки `Another app is currently holding the xtables lock` в хостовия `iptables` и оставя осиротели контейнери между епизодите.
2. **Риск от бягство от контейнер при privileged DinD**: Стандартните контейнери `docker:dind` изискват `--privileged` (`CAP_SYS_ADMIN`), което излага сурови хостови block устройства, cgroup release agents и kernel modules на недоверени RL rollouts.
3. **Ограничения на хардуерната виртуализация (`/dev/kvm`)**: MicroVM runtimes (`Firecracker`, `QEMU`, `Kata Containers`) изолират вътрешните kernels по чист начин, но изискват `/dev/kvm`. Стандартните Kubernetes pods без вложена виртуализация, bare-metal облачни инстанции, където KVM е деактивиран, и съществуващите `gVisor` (`runsc`) sandboxes не могат да стартират KVM microVMs.
4. **Бавно нулиране на епизод (`env.reset()`)**: Стартирането на нова `docker:dind` среда и изтеглянето или разопаковането на базови images за всеки RL епизод отнема от 10 до 60 секунди, като GPU training workers остават в простой, докато чакат нулиране на средата.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, преименуван от `rungv` във `v0.23`, и Go SDK `z.gfire.dev/gvx/pkg/gvx`) предоставя **сигурен, нископрактичен и ефективен по токени rollout runtime**, който решава и четирите тесни места. Всяка среда за rollout работи като **единичен непривилегирован, самозаключващ се процес в потребителското пространство** (изолиран от Google gVisor `Sentry` kernel, `pkg/hostlockdown` и вътрешен `netstack` в паметта), чието цялото състояние на `/var/lib/docker` се намира в **един copy-on-write файл `.ext4` (`ext4lite`)**.

> **Нископрактично и ефективно по токени изпълнение за агенти**: Когато `docker build` или `docker compose` работи веднага във всеки епизод (или може да бъде подготвен от агента в един 3-командно ход чрез `rungvx`), RL rollouts не губят токени от контекстния прозорец или бюджета за стъпки в отстраняване на неизправности при `service docker start`, грешки на `ulimit`, грешки на `iptables-nft` или отхвърляния на `runc` `pivot_root`. Всеки токен в траекторията е насочен към решаването на реалната задача по софтуерно инженерство.
>
> **Сигурност без привилегии за недоверени rollouts на агенти**: Всеки епизод в `gvx` заключва собствения си хостови OS процес, преди да изпълни гост код (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` на Linux, Seatbelt `deny default` на macOS, Untrusted/Restricted Token + Job Object на Windows). Дори ако RL агент изпълни `docker run --privileged` или деструктивни команди `rm -rf /` в своя епизод, тези операции остават строго ограничени до user-space `Sentry` kernel на този епизод и до неговия ефимерен файл-том `.ext4`.

---

## Архитектура на rollout: паралелни непривилегировани инстанции + reflink снимки

В `gvx` всеки rollout worker е обикновен непривилегирован OS процес със собствен gVisor `Sentry` kernel, собствен user-space `netstack` (`10.0.2.15/24`) и собствен блоков том `ext4lite` (`ep-N.ext4`), като същевременно споделя read-only content-addressable кеш на OCI images `erofs` през page cache на хоста.

![Паралелна архитектура на RL rollouts за агенти с gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Защо томовете `ext4lite` в един файл променят икономиката на RL нулирането

Тъй като файловата система `ext4lite` на `gvx` съхранява цял том `ext4` с JBD2 журнал (включително директориите на слоевете на `overlayfs` на Docker, extended атрибутите `trusted.overlay.*`, whiteout device nodes и метаданните на images) в един обикновен файл на хоста, управлението на жизнения цикъл на епизода се свежда до една файлова операция:

1. **`env.reset()` за 100 милисекунди чрез `cp --reflink=always`**:
   - Веднъж създавате файла `golden-docker.ext4`, който съдържа предварително изтеглени базови images (`python:3.11`, `postgres:16`, `redis:7` или базови images за конкретни задачи от `SWE-bench`).
   - В началото на всеки RL епизод `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (на XFS, Btrfs, ZFS или macOS APFS) създава независимо Copy-on-Write копие за по-малко от 100 милисекунди, без да копира базовите дискови блокове.
   - Само 4 KiB блоковете, модифицирани по време на конкретния епизод, заемат допълнително дисково пространство, а `size=` ограничава растежа на тома за всеки епизод, така че неконтролиран build не може да запълни диска на worker-а.
2. **Почистване без остатъци (`env.close()`)**:
   - Прекратяването на процеса `rungvx` (`sb.Close()` в Go) и премахването на `ep-0042.ext4` освобождава 100% от процесите, мрежовите сокети, монтиранията и съхранението на епизода за около 10 милисекунди. Нищо never не се монтира в таблицата за монтиране на хостовия kernel и не се регистрира в хостовите cgroups.

---

## Работен процес стъпка по стъпка: златна `.ext4` снимка и бързо нулиране на епизод

`rungvx` можете да инсталирате на всеки възел с rollout worker или чрез изтегляне на подготвения бинарен файл с SLSA атестация от [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` и проверка на `rungvx-${VERSION}-linux-amd64.tar.gz` с `--bundle "rungvx-${VERSION}.sigstore.json"`), или чрез изпълнение на `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Стъпка 1: Създайте златния том `docker:dind` еднократно

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Стартирайте seed инстанция docker:dind, поддържана от golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Предварително заредете базовите images и build cache в golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Спрете seed инстанцията коректно, за да може ext4lite да изпише и компактира образа
kill -INT $SEED_PID
wait $SEED_PID
```

### Стъпка 2: Стартирайте паралелни RL епизоди за 100 милисекунди

Всеки паралелен rollout worker клонира `golden-docker.ext4` чрез reflink и стартира изолирана инстанция `docker:dind`, в която всички images вече присъстват в `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Мигновено Copy-on-Write клониране (~100 ms на XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Стартиране на изолиран непривилегирован епизод с 4 GiB RAM, 2 CPU, ограничения за PID/диск и LAN изолация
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

# Вътре в rollout worker-а images са незабавно налични без мрежово изтегляне
docker images

# Почистване на епизода след изчисляване на наградата (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Отвъд дисковите клонове: топли контролни точки, CoW наслагвания на томове и контрол на изходящия трафик

Последните версии на `gvx` добавят три примитива, пригодени за флотове за оценяване с висока плътност:

- **Топли снимки на процеси (`rungvx checkpoint` / `rungvx restore`)**: Предварително отворете `-checkpoint-dir` и контролен сокет (`-S`), за да запишете паметта, дървото на процесите, монтиранията и мрежовото състояние на работещ sandbox в пакет и да го възобновите в нов заключен процес, избягвайки студеното стартиране при предварително загрети среди за оценяване.
- **Copy-on-Write наслагвания на томове (`--mount type=overlay`) и ефимерни томове**: За споделени read-only бенчмарк репозитории, набори от данни или кешове на пакети (дори на файлови системи без поддръжка на reflink) стотици workers могат да споделят един read-only базов том `.ext4` с `LOCK_SH` под ефимерен `tmpfs` или постоянен горен клон (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Дръжте самия `/var/lib/docker` върху директен reflink том `ext4lite`, за да има вътрешният драйвер `overlayfs` на Docker не-overlay горна файлова система. Използвайте `--mount type=volume,ephemeral,size=4g,dst=/scratch` за автоматично почиствани ограничени scratch дискове.
- **Управление на живо (`gvx-ctrl/2`) и хостови NAT защитни стени**: Прикачете `-S`, за да изпълнявате `rungvx exec`, `cp`, `stats` и `update` на живо, и налагайте allowlists за всеки епизод извън гост системата чрез `--nat-policy-file` (заедно с `-isolate-lan` и ограничения на честотната лента `--net-tx-bps`/`--net-rx-bps`).

---

## Програмен пул за rollouts с Go SDK `z.gfire.dev/gvx/pkg/gvx`

Ако вашият RL сървър за среди или harness за оценяване е написан на Go (или извиква Go rollout daemon през gRPC), можете да управлявате паралелни контейнерни епизоди directly чрез `z.gfire.dev/gvx/pkg/gvx`. Имайте предвид компромиса при хостовото заключване: `gvx.New` прилага необратимо заключване на хоста на ниво процес по подразбиране, затова **за строга тристепенна хостова изолация за всеки епизод стартирайте по един подпроцес `rungvx` за всеки епизод**; когато изпълнявате няколко епизода в един дълготраен Go worker процес, споделете един `LayerCache` (кеширане на проверката на `.erofs.id` в `v0.25+`) и задайте `DisableHostLockdown: true`:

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

	// 1. Reflink клониране на golden ext4lite тома
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Прилагане на времеви лимит (wall-clock) за всеки епизод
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
		// Необходимо при изпълнение на няколко епизода в един хост процес
		// (за пълна тристепенна хост изолация по епизод стартирайте rungvx за всеки епизод).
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
				SizeBytes: 10 << 30, // таван на растеж от 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // таван от 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 гост задачи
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

## Сравнение на runtimes за RL sandbox на агенти

| Метрика / изискване                                       | Споделен хостов `dockerd`         | Privileged `docker:dind` | Firecracker / KVM MicroVM      | Стандартен `gVisor` (`runsc`)     | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Изисква хостов `root` или `--privileged`**              | Да (`docker.sock` = root)         | Да (`--privileged`)      | Изисква `/dev/kvm` + настройка на `TAP` | Да (или `userns` + `mount`)       | **Не (единичен непривилегирован процес)**                  |
| **Работи в непривилегировани K8s Pods / съществуващ `runsc`** | Не                             | Не                       | Не (няма `/dev/kvm`)           | Неуспешно (`EBUSY` при вложен seccomp) | **Да (автоматичен резервен futex loop)**                   |
| **Поддържа вътрешни `docker build` и `docker compose`**   | Споделя хостовия демон            | Да                       | Да                             | Неуспешно без хостово DinD настройване | **Да (`overlayfs` върху `ext4lite`)**                      |
| **Мрежова изолация за всеки епизод**                      | Споделен `docker0` / `xtables` lock | Отделно пространство от имена | Отделен VM NIC           | Отделен netns                     | **Изолиран `netstack` + хостова NAT политика**             |
| **Латентност на топло нулиране на епизод (`env.reset()`)** | От 5 s до 30 s (изчистване на контейнери/томове) | От 10 s до 60 s (студен демон) | ~150 ms (VM снимка)      | От 5 s до 20 s                    | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Локална разработка между платформи (Windows / macOS / Linux)** | Изисква Linux VM            | Изисква Linux VM         | Само Linux KVM                 | Само Linux                        | **Нативно на Windows, macOS, Linux и Android**             |

---

## Още за тази серия

1. **[gvx: Стартиране на Linux контейнери, Docker и Kubernetes в един непривилегирован процес](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Пълен архитектурен преглед на `gvx` за Windows (`whpx`, `systrap`), macOS (`hvf`) и Linux (`systrap`).
2. **[Стартиране на Docker, docker build и docker compose без root или user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Бързо 3-стъпково подготвяне и ръководство за отстраняване на неизправности, когато `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse` са блокирани.
3. **[Docker-in-Docker в gVisor и вложени sandboxes с gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Задълбочен анализ защо `docker.io` и вложеният `runsc` се провалят в `gVisor` (`runsc`) и как `gvx` преминава към futex цикъла `_RUN_SYSCALL_LOOP` при `EBUSY`.
4. **[Бързи изолирани Docker среди за RL rollouts на AI агенти с gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (този пост)
