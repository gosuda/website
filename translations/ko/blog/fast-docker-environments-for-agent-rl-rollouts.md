---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: gvx를 활용한 AI Agent RL Rollout용 고속 격리 Docker 환경
description: 100밀리초 copy-on-write ext4lite volume 리셋을 통해 SWE-bench 및 coding agent 강화학습(RL) rollout을 위한 수백 개의 병렬적이고 강력하게 격리된 unprivileged Docker 및 Kubernetes 환경을 안전하게 실행하는 방법을 소개합니다.
language: ko
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Coding Agent RL Rollout에서의 보안 및 인프라 병목 현상

**SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl**, **OpenHands**와 같은 benchmark 및 강화학습(RL) framework 전반에서 소프트웨어 엔지니어링 agent를 학습하고 평가하려면 **신뢰할 수 없는 LLM 생성 코드**를 수천 건의 동시 rollout으로 실행해야 합니다. 실제 소프트웨어 엔지니어링 작업에서 agent는 단순히 텍스트 파일만 편집하는 것이 아니라 `docker build`를 실행하고, `docker compose`를 통해 데이터베이스와 microservice를 기동하며, 통합 테스트 suite를 수행하고, container 로그를 검사합니다.

Rollout 규모(cluster당 128개에서 1,024개의 동시 episode)에서 기존 container 인프라는 네 가지 구조적인 보안 및 성능 병목 현상에 직면합니다.

1. **Host `dockerd` Lock 경합 및 상태 누수**: 수백 개의 동시 RL worker를 단일 host `/var/run/docker.sock`에 연결하면 모든 agent에 host daemon에 대한 root와 동등한 권한이 부여되며, image layer 추출이 직렬화되고, `docker0` subnet 할당이 고갈되며, host `iptables`에서 `Another app is currently holding the xtables lock` 오류가 발생하고, episode 간에 orphan container가 누수됩니다.
2. **Privileged DinD Container 탈출 위험**: 표준 `docker:dind` container를 실행하려면 `--privileged`(`CAP_SYS_ADMIN`)가 필요하며, 이는 원시 host block device, cgroup release agent, 그리고 kernel module을 신뢰할 수 없는 RL rollout에 노출시킵니다.
3. **하드웨어 가상화(`/dev/kvm`) 제약**: MicroVM runtime(`Firecracker`, `QEMU`, `Kata Containers`)은 내부 kernel을 깔끔하게 격리하지만 `/dev/kvm`을 요구합니다. Nested virtualization이 없는 표준 Kubernetes pod, KVM이 비활성화된 bare-metal 클라우드 인스턴스, 그리고 기존 `gVisor`(`runsc`) sandbox에서는 KVM microVM을 실행할 수 없습니다.
4. **느린 Episode Reset(`env.reset()`) 지연 시간**: 매 RL episode마다 새로운 `docker:dind` 환경을 시작하고 base image를 pull하거나 압축 해제하는 데 10초에서 60초가 소요되어, 환경 리셋을 기다리는 동안 GPU 학습 worker가 유휴 상태로 남게 됩니다.

**[gvx](https://github.com/gfire-sigs/gvx)**(`v0.23`에서 `rungv`로부터 이름이 변경된 `rungvx` CLI 및 `z.gfire.dev/gvx/pkg/gvx` Go SDK)는 이 네 가지 병목 현상을 모두 해결하는 **안전하고 노력이 적게 드는 token 효율적 rollout runtime**을 제공합니다. 각 rollout 환경은 **단일 unprivileged, self-locked user-space process**(Google의 gVisor `Sentry` kernel, `pkg/hostlockdown`, 및 in-memory `netstack`으로 격리됨)로 실행되며, 전체 `/var/lib/docker` 상태는 **단일 copy-on-write `.ext4` 파일(`ext4lite`)** 내부에 저장됩니다.

> **Agent를 위한 저비용, Token 효율적 실행**: 모든 episode 내부에서 `docker build` 또는 `docker compose`가 별도 설정 없이 즉시 동작하거나(또는 `rungvx`를 통해 agent가 단 3개의 명령으로 구성된 단일 turn으로 bootstrap할 수 있는 경우), RL rollout은 `service docker start`의 `ulimit` 실패, `iptables-nft` 오류, 또는 `runc` `pivot_root` 거부를 해결하느라 context window token이나 step 예산을 낭비하지 않습니다. Trajectory 내의 모든 token이 실제 소프트웨어 엔지니어링 과제를 해결하는 데 투입됩니다.
>
> **신뢰할 수 없는 Agent Rollout을 위한 Zero-Privilege 보안**: 모든 `gvx` episode는 guest 코드를 실행하기 전에 자체 host OS process를 lock down합니다(Linux에서는 Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`, macOS에서는 Seatbelt `deny default`, Windows에서는 Untrusted/Restricted Token + Job Object). RL agent가 episode 내부에서 `docker run --privileged` 또는 파괴적인 `rm -rf /` 명령을 실행하더라도, 이러한 작업은 해당 episode의 user-space `Sentry` kernel과 ephemeral `.ext4` volume 파일 내부로 엄격하게 제한됩니다.

---

## Rollout 아키텍처: 병렬 Unprivileged 인스턴스 + Reflink Snapshot

`gvx`에서 모든 rollout worker는 자체 gVisor `Sentry` kernel, 자체 user-space `netstack`(`10.0.2.15/24`), 그리고 자체 `ext4lite` block volume(`ep-N.ext4`)을 갖춘 일반 unprivileged OS process로 동작하는 동시에, host page cache 전반에서 읽기 전용 content-addressable `erofs` OCI image cache를 공유합니다.

![gvx를 활용한 병렬 Agent RL Rollout 아키텍처](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### 단일 파일 `ext4lite` Volume이 RL Reset 경제성을 변화시키는 이유

`gvx`의 `ext4lite` filesystem은 JBD2-journaled `ext4` volume 전체(Docker의 `overlayfs` layer 디렉터리, `trusted.overlay.*` extended attribute, whiteout device node, image metadata 포함)를 하나의 일반 host 파일 내부에 저장하므로, episode 수명 주기 관리가 단일 파일 연산으로 단순화됩니다.

1. **`cp --reflink=always`를 통한 100밀리초 `env.reset()`**:
   - 사전 pull된 base image(`python:3.11`, `postgres:16`, `redis:7`, 또는 작업별 `SWE-bench` base image)가 포함된 `golden-docker.ext4` 파일을 한 번만 빌드합니다.
   - 각 RL episode가 시작될 때 `cp --reflink=always golden-docker.ext4 ep-0042.ext4`(XFS, Btrfs, ZFS, 또는 macOS APFS 환경)를 실행하면, 기반 디스크 block을 복사하지 않고도 100밀리초 미만에 독립적인 Copy-on-Write clone이 생성됩니다.
   - 해당 특정 episode 동안 변경된 4 KiB block만 추가 디스크 공간을 소비하며, `size=` 옵션이 episode별 volume 증가량을 제한하여 폭주하는 빌드가 worker 디스크를 가득 채우지 못하도록 방지합니다.
2. **잔여물 없는 해체(`env.close()`)**:
   - `rungvx` process를 종료(Go에서는 `sb.Close()`)하고 `ep-0042.ext4`의 link를 해제하면 약 10밀리초 만에 해당 episode의 process, network socket, mount, 저장 공간이 100% 회수됩니다. Host kernel의 mount table에 아무것도 mount되지 않으며 host cgroup에도 등록되지 않습니다.

---

## 단계별 워크플로우: Golden `.ext4` Snapshot과 고속 Episode Reset

각 rollout worker node에는 [GitHub Releases](https://github.com/gfire-sigs/gvx/releases)에서 SLSA-attested 사전 빌드 binary를 다운로드하여(`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` 명령 후 `--bundle "rungvx-${VERSION}.sigstore.json"`으로 `rungvx-${VERSION}-linux-amd64.tar.gz` 검증) 설치하거나, `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest`(Go `1.27.4+`)를 실행하여 `rungvx`를 설치할 수 있습니다.

### 1단계: Golden `docker:dind` Volume 최초 생성

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. golden-docker.ext4를 기반으로 하는 seed docker:dind 인스턴스 시작
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. golden-docker.ext4 내부에 base image 및 build cache 사전 채우기
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. ext4lite가 image를 flush하고 압축하도록 seed 인스턴스를 정상 종료
kill -INT $SEED_PID
wait $SEED_PID
```

### 2단계: 100밀리초 만에 병렬 RL Episode 생성

각 병렬 rollout worker는 reflink를 통해 `golden-docker.ext4`를 clone하고, 모든 image가 `/var/lib/docker`에 이미 존재하는 상태로 격리된 `docker:dind` 인스턴스를 부팅합니다.

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# 즉시 수행되는 Copy-on-Write clone (XFS/Btrfs/APFS에서 약 100 ms)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# 4 GiB RAM, 2 CPU, PID/디스크 제한, LAN 격리를 적용하여 격리된 unprivileged episode 실행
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

# rollout worker 내부에서 네트워크 pull 없이 image를 즉시 사용 가능
docker images

# reward 계산 후 episode 해체 (약 10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### 디스크 Clone을 넘어: Warm Checkpoint, CoW Volume Overlay, Egress 제어

최신 `gvx` 릴리스에는 고밀도 평가 fleet을 위한 세 가지 primitive가 추가되었습니다.

- **Warm Process Snapshot (`rungvx checkpoint` / `rungvx restore`)**: `-checkpoint-dir`과 제어 socket(`-S`)을 미리 열어 두면 실행 중인 sandbox의 메모리, process 트리, mount, 네트워크 상태를 bundle로 snapshot하고 새로운 lock-down process에서 재개할 수 있으며, 이를 통해 사전 예열된 평가 환경의 cold startup을 방지할 수 있습니다.
- **Copy-on-Write Volume Overlay (`--mount type=overlay`) 및 Ephemeral Volume**: 공유되는 읽기 전용 benchmark 저장소, 데이터셋, 또는 package cache(reflink를 지원하지 않는 filesystem에서도 가능)의 경우, 수백 개의 worker가 ephemeral `tmpfs` 또는 영구 upper branch 아래에서 하나의 `LOCK_SH` 읽기 전용 base `.ext4` volume을 공유할 수 있습니다(`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Docker의 내부 `overlayfs` driver가 overlay가 아닌 upper filesystem을 갖도록 `/var/lib/docker` 자체는 직접 reflink된 `ext4lite` volume에 유지해야 합니다. 자동 정리되는 제한된 scratch 디스크에는 `--mount type=volume,ephemeral,size=4g,dst=/scratch`를 사용합니다.
- **실시간 제어 (`gvx-ctrl/2`) 및 Host NAT 방화벽**: `-S`를 연결하여 `rungvx exec`, `cp`, `stats`, 및 실시간 `update`를 실행하고, `--nat-policy-file`(및 `-isolate-lan`과 `--net-tx-bps`/`--net-rx-bps` 대역폭 제한)을 통해 guest 외부에서 episode별 allowlist를 강제할 수 있습니다.

---

## `z.gfire.dev/gvx/pkg/gvx` Go SDK를 이용한 프로그래밍 방식의 Rollout Pool

RL 환경 서버 또는 평가 harness가 Go로 작성되어 있거나 gRPC를 통해 Go rollout daemon을 호출하는 경우, `z.gfire.dev/gvx/pkg/gvx`를 통해 병렬 container episode를 직접 관리할 수 있습니다. 다만 host lockdown에 따른 trade-off에 유의해야 합니다. `gvx.New`는 기본적으로 되돌릴 수 없는 process 전체 host lockdown을 적용하므로, **episode별 엄격한 3계층 host 격리를 위해서는 episode마다 하나의 `rungvx` subprocess를 실행해야 합니다.** 단일 장기 실행 Go worker process 내부에서 여러 episode를 실행하는 경우에는 단일 `LayerCache`(`v0.25+` 영구 `.erofs.id` 검증 캐싱)를 공유하고 `DisableHostLockdown: true`로 설정하십시오.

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

	// 1. golden ext4lite volume을 reflink로 clone
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. episode별 wall-clock timeout 적용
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
		// 단일 host process에서 여러 episode를 실행할 때 필요
		// (episode별 완전한 3계층 host lockdown을 위해서는 episode마다 rungvx를 실행).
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
				SizeBytes: 10 << 30, // 10 GiB 증가 제한
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB 제한
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 guest task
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

## Agent RL Sandbox Runtime 비교

| 지표 / 요구 사항                                          | 공유 Host `dockerd`               | Privileged `docker:dind` | Firecracker / KVM MicroVM      | 표준 `gVisor` (`runsc`)            | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------- | :----------------------------- | :--------------------------------- | :---------------------------------------------------------- |
| **Host `root` 또는 `--privileged` 필요 여부**             | 예 (`docker.sock` = root)         | 예 (`--privileged`)      | `/dev/kvm` + `TAP` 설정 필요   | 예 (또는 `userns` + `mount`)       | **아니요 (단일 unprivileged process)**                      |
| **Unprivileged K8s Pod / 기존 `runsc` 내부 동작 여부**    | 아니요                            | 아니요                   | 아니요 (`/dev/kvm` 없음)       | 실패 (중첩 seccomp 시 `EBUSY`)     | **예 (자동 futex loop fallback)**                           |
| **내부 `docker build` 및 `docker compose` 지원 여부**     | Host daemon 공유                  | 예                       | 예                             | Host DinD 튜닝 없이는 실패         | **예 (`ext4lite` 위의 `overlayfs`)**                        |
| **Episode별 네트워크 격리**                               | 공유 `docker0` / `xtables` lock   | 별도 namespace           | 별도 VM NIC                    | 별도 netns                         | **격리된 `netstack` + host NAT 정책**                       |
| **Warm episode reset 지연 시간 (`env.reset()`)**          | 5초 ~ 30초 (container/vol prune)  | 10초 ~ 60초 (cold daemon)| 약 150 ms (VM snapshot)        | 5초 ~ 20초                         | **약 100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**|
| **Cross-platform 로컬 개발 (Windows / macOS / Linux)**    | Linux VM 필요                     | Linux VM 필요            | Linux KVM 전용                 | Linux 전용                         | **Windows, macOS, Linux, Android 네이티브 지원**            |

---

## 본 시리즈의 추가 읽기 자료

1. **[gvx: 단일 Unprivileged Process에서 Linux Container, Docker, Kubernetes 실행하기](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Windows(`whpx`, `systrap`), macOS(`hvf`), Linux(`systrap`) 전반에 걸친 `gvx`의 완전한 아키텍처 해설입니다.
2. **[Root 또는 User Namespace 없이 Docker, docker build, docker compose 실행하기](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)`, 및 `/dev/fuse`가 차단된 환경을 위한 3단계 빠른 bootstrap 및 문제 해결 가이드입니다.
3. **[gvx를 활용하여 gVisor 및 중첩 Sandbox 내부에서 Docker-in-Docker 실행하기](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `gVisor`(`runsc`) 내부에서 `docker.io`와 중첩 `runsc`가 실패하는 이유와 `gvx`가 `EBUSY` 발생 시 `_RUN_SYSCALL_LOOP` futex loop로 fallback하는 방식을 심층적으로 다룹니다.
4. **[gvx를 활용한 AI Agent RL Rollout용 고속 격리 Docker 환경](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (본 글)
