---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: gvx を用いた AI Agent RL Rollouts 向けの高速かつ隔離された Docker 環境
description: 100 ミリ秒の copy-on-write ext4lite volume reset を備え、SWE-bench および coding agent の reinforcement learning rollout 向けに数百の並列かつ強固に隔離された unprivileged Docker および Kubernetes 環境を安全に実行する方法。
language: ja
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Coding Agent RL Rollouts におけるセキュリティおよびインフラストラクチャのボトルネック

**SWE-bench**、**SWE-ReX**、**R2E-Gym**、**SWE-Gym**、**Verl**、**OpenHands** などのベンチマークや reinforcement learning (RL) フレームワーク上で software engineering agent を学習および評価するには、**信頼できない LLM 生成コード**の並列 rollout を数千件規模で実行する必要がある。実世界の software engineering タスクにおいて、agent は単にテキストファイルを編集するだけではない。`docker build` を実行し、`docker compose` を介してデータベースや microservices を起動し、integration test suite を実行し、container log を検証する。

rollout スケール（クラスタあたり 128 から 1,024 の同時 episode）においては、既存の container インフラストラクチャは 4 つの構造的なセキュリティおよび性能上のボトルネックに直面する。

1. **ホスト `dockerd` のロック競合と状態漏洩**: 数百の並列 RL worker を単一のホスト `/var/run/docker.sock` に向けると、すべての agent にホスト daemon への root 相当のアクセス権限が付与され、image layer の展開が直列化され、`docker0` の subnet 割り当てが枯渇し、ホストの `iptables` において `Another app is currently holding the xtables lock` エラーが発生し、さらに episode 間で orphan container が漏洩する。
2. **Privileged DinD における container escape リスク**: 標準の `docker:dind` container を実行するには `--privileged` (`CAP_SYS_ADMIN`) が必要であり、ホストの生 block device、cgroup release agent、および kernel module が信頼できない RL rollout に露出する。
3. **ハードウェア仮想化（`/dev/kvm`）の制約**: MicroVM runtime（`Firecracker`、`QEMU`、`Kata Containers`）は内部の kernel をクリーンに隔離するが、`/dev/kvm` を必要とする。nested virtualization を備えていない標準の Kubernetes pod、KVM が無効化された bare-metal cloud instance、および既存の `gVisor` (`runsc`) sandbox は KVM microVM を起動できない。
4. **低速な Episode Reset (`env.reset()`) レイテンシ**: RL episode ごとに新規の `docker:dind` 環境を起動し、base image を pull または展開するには 10 秒から 60 秒を要するため、環境リセットの待機中に GPU 学習 worker がアイドル状態のままとなる。

**[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx` CLI：`v0.23` にて `rungv` から改称、および `z.gfire.dev/gvx/pkg/gvx` Go SDK）は、これら 4 つのボトルネックをすべて解消する、**安全で低負荷かつ token 効率に優れた rollout runtime** を提供する。各 rollout 環境は**単一の unprivileged かつ自己制限された user-space process**（Google の gVisor `Sentry` kernel、`pkg/hostlockdown`、および in-memory `netstack` によって隔離）として動作し、その `/var/lib/docker` の状態全体は**単一の copy-on-write `.ext4` ファイル（`ext4lite`）**内に格納される。

> **Agent における低負荷かつ token 効率の高い実行**: `docker build` または `docker compose` が各 episode 内でそのまま動作する（あるいは `rungvx` を用いた 3 コマンドの 1 ターンで agent が bootstrap できる）場合、RL rollout は `service docker start` の `ulimit` 失敗、`iptables-nft` エラー、または `runc` の `pivot_root` 拒否といった障害対応に context window token やステップ予算を浪費しない。trajectory 内のすべての token が、本来の software engineering タスクの解決へと充てられる。
>
> **信頼できない Agent Rollout に対するゼロ特権セキュリティ**: 各 `gvx` episode は、guest コードを実行する前に自身のホスト OS process をロックダウンする（Linux では Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`、macOS では Seatbelt `deny default`、Windows では Untrusted/Restricted Token + Job Object）。たとえ RL agent が episode 内で `docker run --privileged` や破壊的な `rm -rf /` コマンドを実行したとしても、それらの操作は当該 episode の user-space `Sentry` kernel および一時的な `.ext4` volume ファイル内に厳格に閉じ込められる。

---

## Rollout アーキテクチャ: 並列 Unprivileged Instance と Reflink Snapshot

`gvx` では、各 rollout worker は独自の gVisor `Sentry` kernel、独自の user-space `netstack` (`10.0.2.15/24`)、および独自の `ext4lite` block volume (`ep-N.ext4`) を備えた通常の unprivileged OS process であり、一方で読み取り専用の content-addressable `erofs` OCI image cache をホストの page cache を介して共有する。

![Parallel Agent RL Rollout Architecture with gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### 単一ファイル `ext4lite` Volume が RL Reset の経済性を変革する理由

`gvx` の `ext4lite` filesystem は、JBD2 ジャーナル付き `ext4` volume 全体（Docker の `overlayfs` layer ディレクトリ、`trusted.overlay.*` extended attributes、whiteout device node、および image metadata を含む）を単一の通常ホストファイル内に保存するため、episode のライフサイクル管理は単一のファイル操作へと還元される。

1. **`cp --reflink=always` による 100 ミリ秒の `env.reset()`**:
   - 事前に pull された base image（`python:3.11`、`postgres:16`、`redis:7`、またはタスク固有の `SWE-bench` base image）を含む `golden-docker.ext4` ファイルを一度だけ構築する。
   - 各 RL episode の開始時に、XFS、Btrfs、ZFS、または macOS APFS 上で `cp --reflink=always golden-docker.ext4 ep-0042.ext4` を実行することにより、下層のディスクブロックを複製することなく、100 ミリ秒未満で独立した Copy-on-Write クローンを作成する。
   - その特定の episode 中に更新された 4 KiB ブロックのみが追加のディスク容量を消費し、`size=` によって episode ごとの volume 増加量が制限されるため、暴走したビルドが worker ディスクを満杯にすることを防ぐ。
2. **残留ゼロの Teardown (`env.close()`)**:
   - `rungvx` process を終了し（Go の場合は `sb.Close()`）、`ep-0042.ext4` を unlink することで、episode の process、network socket、mount、および storage の 100% が約 10 ミリ秒で回収される。ホスト kernel の mount table にマウントされたり、ホスト cgroup に登録されたりすることは一切ない。

---

## ステップバイステップのワークフロー: Golden `.ext4` Snapshot と高速 Episode Reset

各 rollout worker ノードへの `rungvx` のインストールは、[GitHub Releases](https://github.com/gfire-sigs/gvx/releases) から SLSA attestation 済みのビルド済みバイナリをダウンロードして検証する方法（`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` を実行し、`rungvx-${VERSION}-linux-amd64.tar.gz` を `--bundle "rungvx-${VERSION}.sigstore.json"` で検証する）、または `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest`（Go `1.27.4+`）を実行する方法のいずれかで行うことができる。

### Step 1: Golden `docker:dind` Volume を一度だけ作成する

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. golden-docker.ext4 をバックエンドとする seed 用 docker:dind instance を起動する
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. golden-docker.ext4 内に base image および build cache を事前配置する
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. ext4lite がイメージをフラッシュおよび圧縮できるよう、seed instance を正常に停止する
kill -INT $SEED_PID
wait $SEED_PID
```

### Step 2: 並列 RL Episode を 100 ミリ秒で起動する

各並列 rollout worker は reflink によって `golden-docker.ext4` をクローンし、すべての image が `/var/lib/docker` に既に存在する状態で隔離された `docker:dind` instance を起動する。

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# 高速な Copy-on-Write クローン（XFS/Btrfs/APFS 上で約 100 ms）
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# 4 GiB RAM、2 CPU、PID/ディスク上限、および LAN 隔離を設定して unprivileged episode を起動する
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

# rollout worker 内では、ネットワークからの pull なしに image を即座に利用できる
docker images

# reward 計算後の episode teardown（約 10 ms）
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### ディスククローンを超えて: Warm Checkpoint、CoW Volume Overlay、および Egress 制御

近年の `gvx` リリースでは、高密度な評価フリート向けに設計された 3 つのプリミティブが追加されている。

- **Warm Process Snapshots (`rungvx checkpoint` / `rungvx restore`)**: `-checkpoint-dir` と制御用ソケット（`-S`）を事前に開いておくことで、稼働中の sandbox のメモリ、process tree、mount、およびネットワーク状態をバンドルにスナップショット化し、新たなロックダウン済み process 上で再開でき、事前起動済み評価環境におけるコールドスタートアップを回避する。
- **Copy-on-Write Volume Overlays (`--mount type=overlay`) と Ephemeral Volumes**: 共有の読み取り専用ベンチマークリポジトリ、データセット、またはパッケージキャッシュについては（reflink をサポートしない filesystem 上であっても）、数百の worker が単一の `LOCK_SH` 読み取り専用 base `.ext4` volume を一時的な `tmpfs` または永続的な upper branch の下で共有できる（`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`）。Docker 内部の `overlayfs` driver が非 overlay の upper filesystem を必要とするため、`/var/lib/docker` 自体は直接 reflink された `ext4lite` volume 上に配置する。自動クリーンアップされる容量制限付き scratch ディスクには、`--mount type=volume,ephemeral,size=4g,dst=/scratch` を使用する。
- **Live Control (`gvx-ctrl/2`) と Host NAT Firewall**: `-S` をアタッチして `rungvx exec`、`cp`、`stats`、およびライブ `update` を実行し、`--nat-policy-file`（さらに `-isolate-lan` および `--net-tx-bps`/`--net-rx-bps` の帯域幅上限）によって guest 外部から episode ごとの allowlist を強制する。

---

## `z.gfire.dev/gvx/pkg/gvx` Go SDK を用いたプログラム的 Rollout Pool

RL 環境サーバや評価ハーネスが Go で記述されている場合（あるいは gRPC 経由で Go の rollout daemon を呼び出す場合）、`z.gfire.dev/gvx/pkg/gvx` を通じて並列 container episode を直接管理できる。ホストロックダウンのトレードオフに留意する必要がある。`gvx.New` はデフォルトでプロセス全体に対する不可逆なホストロックダウンを適用するため、**episode ごとに厳格な 3 層ホスト隔離を行うには、episode ごとに 1 つの `rungvx` subprocess を起動する**。一方、単一の長時間稼働する Go worker process 内で複数の episode を実行する場合は、単一の `LayerCache`（`v0.25+` の永続的 `.erofs.id` 検証キャッシュ）を共有し、`DisableHostLockdown: true` を設定する。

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

	// 1. golden ext4lite volume を reflink クローンする
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. episode ごとの wall-clock timeout を適用する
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
		// 単一のホストプロセス内で複数の episode を実行する際に必要
		// （episode ごとに完全な 3 層ホストロックダウンを行う場合は、episode ごとに rungvx を起動する）。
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
				SizeBytes: 10 << 30, // 10 GiB の増加上限
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB 上限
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

## Agent RL Sandbox Runtime の比較

| 指標 / 要件 | 共有ホスト `dockerd` | Privileged `docker:dind` | Firecracker / KVM MicroVM | 標準 `gVisor` (`runsc`) | `gvx` (`rungvx` / `pkg/gvx`) |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **ホストの `root` または `--privileged` が必要** | はい（`docker.sock` = root） | はい（`--privileged`） | `/dev/kvm` + `TAP` 設定が必要 | はい（または `userns` + `mount`） | **いいえ（単一の unprivileged process）** |
| **unprivileged K8s Pod / 既存の `runsc` 内で動作** | いいえ | いいえ | いいえ（`/dev/kvm` なし） | 失敗（nested seccomp で `EBUSY`） | **はい（自動 futex loop フォールバック）** |
| **内部での `docker build` および `docker compose` に対応** | ホスト daemon を共有 | はい | はい | ホスト DinD の調整なしでは失敗 | **はい（`ext4lite` 上の `overlayfs`）** |
| **episode ごとのネットワーク隔離** | 共有 `docker0` / `xtables` ロック | 分離された namespace | 分離された VM NIC | 分離された netns | **隔離された `netstack` + ホスト NAT ポリシー** |
| **Warm episode reset レイテンシ（`env.reset()`）** | 5 秒から 30 秒（container/vol の prune） | 10 秒から 60 秒（コールド daemon） | 約 150 ms（VM snapshot） | 5 秒から 20 秒 | **約 100 ms（`cp --reflink=always` `.ext4`） / `checkpoint`** |
| **クロスプラットフォームのローカル開発（Windows / macOS / Linux）** | Linux VM が必要 | Linux VM が必要 | Linux KVM のみ | Linux のみ | **Windows、macOS、Linux、Android でネイティブ動作** |

---

## 本シリーズの関連記事

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Windows（`whpx`、`systrap`）、macOS（`hvf`）、および Linux（`systrap`）にわたる `gvx` の完全なアーキテクチャ解説。
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`、`unshare(CLONE_NEWUSER)`、`mount(2)`、および `/dev/fuse` がブロックされている環境における迅速な 3 ステップの bootstrap およびトラブルシューティングガイド。
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `gVisor` (`runsc`) 内で `docker.io` や nested `runsc` が失敗する理由と、`EBUSY` 時に `gvx` が `_RUN_SYSCALL_LOOP` futex loop へフォールバックする仕組みに関する詳細解説。
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**（本稿）
