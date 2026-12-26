---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Root権限やUser NamespaceなしでDocker、docker build、およびdocker composeを実行する方法
description: root、sudo、unshare(CLONE_NEWUSER)、mount(2)、および/dev/fuseが遮断されている環境において、非特権ユーザーとして隔離されたgVisorのuser-space sandbox内で完全なDocker Engine（dockerd、BuildKit、overlayfs、およびdocker compose）を安全に実行する方法。
language: ja
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## 迅速な解決策：3ステップによる安全な非特権Dockerの実行

`root`、`sudo`、user namespace（`unshare(CLONE_NEWUSER)`）、`mount(2)`、および`/dev/fuse`が遮断された、厳格に制限されたLinux container、CI runner、Kubernetes Pod、またはAI coding agent sandbox（cloud agent compute environmentなど）内で作業している場合、**[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx`、`v0.23`で`rungv`から改称）は、完全な`docker:dind` engineをuser spaceで実行するための**安全かつ低労力、さらにtoken効率に優れた解決策**である。

> **AI coding agent向けの低労力かつtoken効率に優れた解決策**：自律型coding agentが`Cannot connect to the Docker daemon`に遭遇した際、制限されたcontainer内で`docker.io`、`podman`、または`rootlesskit`のインストールとパッチ適用を試みると、通常は`systemctl`、`ulimit`、`iptables`、`unshare`、および`runc`のエラーを循環するうちに**15から30回のtool-call turnと数万context tokenを浪費**し、結果として失敗に終わるか、`Dockerfile`を手作業で書き換える手段へ退避せざるを得なくなる。`gvx`（`rungvx`）を用いれば、agentは**単一のturnで決定論的な3ステップのbootstrapを1回実行する**だけで、標準の`docker build`、`docker run`、および`docker compose` commandを一切変更せずに即座に実行できる。
>
> **`gvx`が設計上安全である理由（privilege escalationの回避策ではない）**：hostの`/var/run/docker.sock`をmountすることや`docker run --privileged`を実行すること（これらはhost kernelに対するroot同等の制御権を付与する）とは異なり、`gvx`はhostのsecurity policy（`PR_SET_NO_NEW_PRIVS`、`seccomp`、AppArmor、または非root UID制限）を回避したり弱体化させたりしない。その代わりに、`rungvx`は自身のhost processをロックダウン（Landlock + `PR_SET_NO_NEW_PRIVS` + 厳格なBPF `seccomp` allowlist）し、Googleのmemory-safeな**gVisor（`Sentry`）** user-space kernel内で`dockerd`を実行する。guest内のすべての`UID 0` capability、`overlayfs` mount（`ext4lite`）、および`iptables` ruleは、sandbox process内に厳格に隔離されたまま維持される。

```sh
# 1. user spaceにビルド済みの静的rungvx binaryをインストールする（OS/archを自動検出し、Go toolchainは不要）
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

# オプション：GitHub CLI（gh）がインストールされている場合はSLSA provenanceを検証するか、Go 1.27.4+を用いてソースからインストールする：
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. stdioを切り離した状態でgvx内のdocker:dindを起動する（agentのbash toolのハングを防止する）
#    ~/.gvx/docker.sock（mode 0600）をguest port 2375へ転送し、
#    container portを127.0.0.1上に動的に公開する（--auto-publish）
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 標準のDocker CLIおよびDocker Composeの接続先をuser-space socketに向ける（上限付き待機）
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 出力：overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## 制限されたSandbox内で標準のRootless Toolが失敗する理由

技術者または自律型coding agentが、強化されたcontainerまたはmulti-tenant runner内で`docker build`、`docker run`、あるいは`docker compose`を実行する必要がある場合、標準的な回避策は5つの明確なkernel障壁において失敗する。

### 1. HostのDocker Daemon Socketの不在（`systemctl`および`service docker start`も失敗する）

hostの`/var/run/docker.sock`が環境にmountされていない場合、`docker ps`または`docker build`の実行は即座に失敗する。さらに、`systemctl`または`service docker start`経由で`docker.io`を起動しようとする試みは、PID 1が`systemd`ではなく、かつ`/etc/init.d/docker`がcontainerの`ulimit -n`のhard limitに抵触するため失敗する：

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS`が`sudo`およびSetuid Helperを遮断する

強化されたcontainer（Kubernetesにおける`securityContext.allowPrivilegeEscalation: false`、Dockerにおける`--security-opt=no-new-privileges`、または`exebox` / `bwrap` sandbox）は、process treeに対してLinuxの`PR_SET_NO_NEW_PRIVS` bitを設定する。そのため、`sudo`またはsetuid binary（`newuidmap`、`newgidmap`、`fusermount3`）を介した特権昇格の試みは失敗する：

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. SeccompおよびSysctl Policyが`unshare(CLONE_NEWUSER)`を遮断する

「rootless」として謳われているtool（`Rootless Docker`、`Podman`、`Buildah`、`nerdctl`、`bubblewrap`）であっても、依然としてLinuxの**user namespace**（`CLONE_NEWUSER`）に依存している。これらは次のいずれかの条件において失敗する：

- 外側のcontainerのdefault seccomp profileが`unshare(2)`または`clone(CLONE_NEWUSER)`を遮断している。
- Ubuntu 24.04以降で`kernel.apparmor_restrict_unprivileged_userns = 1`が有効になっている。
- DebianまたはRHELのnodeで`kernel.unprivileged_userns_clone = 0`または`user.max_user_namespaces = 0`が設定されている。
- `PR_SET_NO_NEW_PRIVS`が有効であるため、`newuidmap`が`/proc/self/uid_map`に書き込めない。

結果として生じるエラーは次の通りである：

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. Hostの`CAP_SYS_ADMIN`がない場合、`docker build`中に`mount(2)`および`pivot_root(2)`が遮断される

仮に環境が`CLONE_NEWUSER`を許可しているか、`--iptables=false --bridge=none --storage-driver=vfs`を指定して`dockerd`を強制的に起動できたとしても、入れ子になったmount namespace内で新規の`/proc`をmountすることや`pivot_root(2)`を呼び出すことが遮断されているため、`docker build`の実行は最初の`RUN`命令で失敗する：

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. `/dev/fuse`の欠如により`fuse-overlayfs`が機能しない

kernelの`overlayfs`をmountできないrootless container engineは、`fuse-overlayfs`へfallbackする。`/dev/fuse`のdevice passthroughを持たない最小構成のcontainerまたはKubernetes podでは、`fuse-overlayfs`は即座に失敗する：

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## `gvx`が`docker:dind`を完全にUser Spaceで実行する仕組み

`gvx`は、hostのLinux kernelに対してnamespaceの作成、filesystemのmount、またはnetwork interfaceの構成を要求しないため、前述の5つのkernel障壁をすべて回避する。その代わりに、`rungvx`は単一の通常の非特権process内で、内部のuser-space Linux kernel（gVisorの`Sentry`）およびuser-space network stack（`netstack`）を実行する。

![gvxを用いた非特権Docker-in-Dockerの実行](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. In-Memory NamespaceおよびMount Table（`VFS2`）

`dockerd`、`containerd`、および`runc`が`rungvx`内で実行されると、`systrap`はそれらのsystem callを捕捉し、host kernelではなくin-processの`Sentry` kernelへとroutingする：

- hostの`rungvx` processが非特権のhost UIDの下で動作している間に、`unshare(2)`、`clone(2)`、`pivot_root(2)`、`chroot(2)`、および`mount(2)`は、Sentryのin-memory task階層および`VFS2` mount table（`procfs`、`sysfs`、`tmpfs`、`devpts`、`cgroupfs` v2）上で動作する。

### 2. 単一File `ext4lite` Volume上のNative `overlayfs`

`-v gvx-docker:/var/lib/docker`（または`--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`）を指定すると、`gvx`は組み込みの**`ext4lite`** filesystemを`/var/lib/docker`にmountする。

`ext4lite`は単一のhost file（`gvx-docker.ext4`）内にJBD2 journal付き`ext4` filesystemを実装し、`trusted.overlay.*` extended attribute、character whiteout device（`0:0`）、`d_type`、`RENAME_EXCHANGE`、およびonline hole punching（`FITRIM`）をサポートしているため、`dockerd`はguest内でnativeの**`overlayfs`** storage driverを使用する。Multi-stage `docker build`操作は、`/dev/fuse`を用いることなく、またDockerの`vfs` fallback driverに伴うdisk容量の肥大化も招くことなく、Copy-on-Write layerを共有する。未使用領域の回収やengine状態の消去は、いつでも`rungvx volume compact gvx-docker`または`rungvx volume rm gvx-docker`によって実行できる。

### 3. User-Space `docker0` Bridge、`iptables-legacy`、および`--auto-publish`

`gvx`内で`docker:dind`が起動すると、次の処理が行われる：

- guestの`dockerd`は`docker0` bridge（`172.17.0.1/16`）を作成し、入れ子container用の仮想`veth` pairを接続するとともに、`gvx`のuser-space `netstack`内で`addrtype`および`conntrack` matchを用いた`NAT`（`DOCKER`、`POSTROUTING`）および`FILTER` chainを構成する。
- `-p unix:~/.gvx/docker.sock:2375`を指定すると、owner専用のhost Unix domain socket（mode `0600`）がbindされ、接続がsandbox内の`dockerd`のport `2375`へ直接転送される。
- `--auto-publish`を指定すると、hostのロックダウン下において、各`docker run -p`および`docker compose`のportがhostの`127.0.0.1:<port>`上に動的にbindされる（port `2375`は非公開のまま維持される）。起動後のloopback bindを一切発生させたくない場合は、`--auto-publish`を省略し、`-p 127.0.0.1:9000-9019:9000-9019`のような静的なport範囲を事前に宣言すればよい。企業のTLS検査proxy配下では、`dockerd`がhostのroot CAを信頼できるよう`--host-ca-certs`を追加する。

---

## 既存のContainer Toolとの比較

| 機能 / 制約                                                      | 標準Docker (`dockerd`)        | Rootless Docker / Podman  | Kaniko / Buildah (非特権)          | `gvx` (`rungvx` + `docker:dind`)     |
| :--------------------------------------------------------------- | :---------------------------- | :------------------------ | :--------------------------------- | :----------------------------------- |
| **Hostの`root`または`sudo`が必要**                               | はい                          | いいえ                    | いいえ                             | **いいえ**                           |
| **`PR_SET_NO_NEW_PRIVS=1`で動作する**                            | いいえ                        | いいえ (`newuidmap`失敗)  | 部分的                             | **はい**                             |
| **`unshare(CLONE_NEWUSER)`が遮断 (`EPERM`) された環境で動作する**| 該当なし                      | いいえ                    | Buildah: いいえ / Kaniko: はい     | **はい**                             |
| **`/dev/fuse`なしで動作する**                                    | はい (kernel `overlay2`使用)  | 低速な`vfs`コピーのみ     | はい                               | **はい (`ext4lite`上の`overlayfs`)** |
| **`docker build` (BuildKit) をサポートする**                     | はい                          | はい (`userns`許可時)     | image buildのみ (runtimeなし)      | **はい**                             |
| **`docker run`および`docker compose up`をサポートする**          | はい                          | はい (`userns`許可時)     | **いいえ**                         | **はい**                             |
| **Linux VMなしでWindowsおよびmacOS上で動作する**                 | いいえ (WSL2 / VMが必要)      | いいえ (Linux VMが必要)   | いいえ                             | **はい (`whpx`, `hvf`, `systrap`)**  |

---

## Linuxにおける厳密なHost Kernel要件

`gvx`は昇格されたcapability（`CapEff: 0000000000000000`）やuser namespaceを一切必要とせず、`linux/amd64`および`linux/arm64`上で4 KiBと16 KiBの双方のhost page sizeをサポートする。Linux host上で、`rungvx`は3つの標準的な非特権kernel primitiveのみに依存する：

1. **初期化時に自身の子threadに対して1度だけ行う`ptrace(PTRACE_ATTACH)`**：`systrap`は起動時にlocalのstub helper threadを生成し、shared-memory contextを初期化するためにそれへattachした後、detachする。hostで`kernel.yama.ptrace_scope = 3`（system全体ですべての`ptrace`を無効化する設定）が設定されている場合、または外側のseccomp filterで`ptrace`が遮断されている場合、`systrap`の初期化は完了できない。（UbuntuおよびDebianのdefaultである`yama.ptrace_scope = 1`の下では、親から子へのtracingが許可されているため`gvx`は成功する。）
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**：containerのstub threadからのguest system callを捕捉するために使用される。[本シリーズの第3回](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)で解説している通り、`gvx`は`SECCOMP_FILTER_FLAG_NEW_LISTENER`が利用可能な場合と、入れ子になったsandbox内で`EBUSY`を返す場合の双方で動作する。
3. **`mmap(..., PROT_EXEC, ...)`**：guestのELF segmentおよび`systrap`のshared-memory trampolineをmapするために使用される。

---

## End-to-Endの例：Root権限なしでMulti-Container AppをBuildおよびTestする

次のscriptは、非特権ユーザーsession内で完全な`docker build`および2つのcontainerによる結合test（`redis` + application container）を実行する：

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

# ext4lite上のoverlayfsを使用してimageをbuildする
docker build -t demo-ping:latest .

# bridge networkを作成し、Redisを起動してcontainer間の接続を確認する
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# 出力：PONG

# workload containerを整理し、sandboxを停止する
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## 本シリーズの関連資料

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**：`gvx`、そのcross-platform実行engine（`whpx`、`hvf`、`systrap`）、`VFS2`（`erofs`、`ext4lite`、`hostfs`、`rpcfs`）、および`netstack`のarchitecture概説。
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**（本記事）
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**：`gVisor`（`runsc`）内において、`gvx`が`modprobe`、`iptables-nft`、`gofer`上の`overlay2`、および入れ子になった`SECCOMP_FILTER_FLAG_NEW_LISTENER`（`EBUSY`）の問題を解決する仕組み。
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**：100ミリ秒のcopy-on-write `.ext4` volume resetを用いて、並列な`SWE-bench`およびRL rollout環境を拡張する手法。
