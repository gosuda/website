---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: 在无 root 或无 user namespaces 环境下运行 Docker、docker build 与 docker compose
description: 阐述如何在 root、sudo、unshare(CLONE_NEWUSER)、mount(2) 及 /dev/fuse 均受限的情况下，以非特权用户身份在隔离的 gVisor user-space sandbox 中安全运行完整的 Docker Engine（包含 dockerd、BuildKit、overlayfs 与 docker compose）。
language: zh
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## 快速方案：三步构建安全的非特权 Docker 环境

若您当前工作于受严格限制的 Linux container、CI runner、Kubernetes Pod 或 AI coding agent sandbox（例如云端 agent 计算环境）之中，且 `root`、`sudo`、user namespaces（`unshare(CLONE_NEWUSER)`）、`mount(2)` 以及 `/dev/fuse` 均遭禁用，那么 **[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx`，自 `v0.23` 版本起由 `rungv` 更名而来）乃是在 user space 中运行完整 `docker:dind` engine 的**安全、低成本且具备高 token 效率的解决方案**。

> **面向 AI Coding Agents 的低成本、高 token 效率方案**：当自主 coding agent 遭遇 `Cannot connect to the Docker daemon` 错误时，试图在受限 container 内安装并修补 `docker.io`、`podman` 或 `rootlesskit`，通常会在 `systemctl`、`ulimit`、`iptables`、`unshare` 及 `runc` 等各类报错之间反复循环，白白耗费 **15 至 30 轮工具调用以及数万个上下文 token**，最终却往往仍以失败告终，或被迫退回到手动改写 `Dockerfile` 的境地。借助 `gvx`（`rungvx`），agent 仅需在**单轮对话中执行一次确定性的三步 bootstrap**，即可立即原封不动地运行标准的 `docker build`、`docker run` 与 `docker compose` 命令。
>
> **为何 `gvx` 在设计上具备原生安全性（并非 privilege-escalation 变通手段）**：与挂载宿主机 `/var/run/docker.sock` 或执行 `docker run --privileged`（此举将授予对宿主机 kernel 的等效 root 控制权）截然不同，`gvx` 不会绕过或削弱任何宿主机安全策略（包括 `PR_SET_NO_NEW_PRIVS`、`seccomp`、AppArmor 或非 root UID 限制）。相反，`rungvx` 会主动收紧其自身宿主机进程的权限（结合 Landlock、`PR_SET_NO_NEW_PRIVS` 与严格的 BPF `seccomp` allowlist），并在 Google 内存安全的 **gVisor（`Sentry`）** user-space kernel 内部运行 `dockerd`。所有 guest `UID 0` capabilities、`overlayfs` mounts（`ext4lite`）及 `iptables` 规则均被严格隔离在 sandbox 进程内部。

```sh
# 1. 在 user space 中安装预编译的静态 rungvx 二进制文件（自动检测 OS/arch，无需 Go toolchain）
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

# 可选：若已安装 GitHub CLI (gh)，可验证 SLSA provenance；或使用 Go 1.27.4+ 从源码安装：
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. 在 gvx 内以 stdio 分离模式启动 docker:dind（防止 agent bash 工具挂起）
#    将 ~/.gvx/docker.sock（权限模式 0600）转发至 guest 端口 2375，并
#    在 127.0.0.1 上动态发布 container 端口（--auto-publish）
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 将标准 Docker CLI 与 Docker Compose 指向该 user-space socket（带超时限制的等待）
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 输出：overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## 为何标准 rootless 工具在受限 sandbox 中均告失效

当工程师或自主 coding agent 需要在加固后的 container 或多租户 runner 中执行 `docker build`、`docker run` 或 `docker compose` 时，常规的替代方案会在五个截然不同的 kernel 屏障处受阻。

### 1. 缺乏宿主机 Docker daemon socket（`systemctl` 与 `service docker start` 亦无法执行）

当宿主机的 `/var/run/docker.sock` 未挂载至当前环境时，执行 `docker ps` 或 `docker build` 会立即失败；而尝试通过 `systemctl` 或 `service docker start` 启动 `docker.io` 同样会宣告失败，其原因在于 PID 1 并非 `systemd`，且 `/etc/init.d/docker` 会触及 container 的硬性 `ulimit -n` 上限：

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` 阻断 `sudo` 与 setuid 辅助程序

经过加固的 container（例如 Kubernetes 中的 `securityContext.allowPrivilegeEscalation: false`、Docker 中的 `--security-opt=no-new-privileges`，或是 `exebox` / `bwrap` sandbox）会在进程树上启用 Linux `PR_SET_NO_NEW_PRIVS` 标志位。此时任何尝试通过 `sudo` 或 setuid 二进制文件（如 `newuidmap`、`newgidmap`、`fusermount3`）进行提权的操作均会失败：

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp 与 sysctl 策略封锁 `unshare(CLONE_NEWUSER)`

标榜为 "rootless" 的各类工具（如 `Rootless Docker`、`Podman`、`Buildah`、`nerdctl`、`bubblewrap`）依然高度依赖 Linux **user namespaces**（`CLONE_NEWUSER`）。一旦出现以下任一情形，这些工具便无法正常工作：

- 外层 container 的默认 seccomp profile 阻止了 `unshare(2)` 或 `clone(CLONE_NEWUSER)` 系统调用。
- Ubuntu 24.04+ 默认启用了 `kernel.apparmor_restrict_unprivileged_userns = 1`。
- Debian 或 RHEL 节点配置了 `kernel.unprivileged_userns_clone = 0` 或 `user.max_user_namespaces = 0`。
- 由于 `PR_SET_NO_NEW_PRIVS` 处于激活状态，`newuidmap` 无法写入 `/proc/self/uid_map`。

由此引发的典型报错信息如下：

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. 在缺乏宿主机 `CAP_SYS_ADMIN` 时，`docker build` 期间的 `mount(2)` 与 `pivot_root(2)` 遭到阻止

即便当前环境允许 `CLONE_NEWUSER`，或者强制使用 `--iptables=false --bridge=none --storage-driver=vfs` 启动了 `dockerd`，在执行 `docker build` 时仍会在首条 `RUN` 指令处失败，其根源在于嵌套的 mount namespace 内无法挂载新的 `/proc` 或调用 `pivot_root(2)`：

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. 缺失 `/dev/fuse` 导致 `fuse-overlayfs` 不可用

无法挂载 kernel `overlayfs` 的 rootless container engine 通常会回退至 `fuse-overlayfs`。然而，在未透传 `/dev/fuse` 设备的精简 container 或 Kubernetes pod 中，`fuse-overlayfs` 会立即报错终止：

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## `gvx` 如何在完全的 user space 中运行 `docker:dind`

`gvx` 之所以能够规避上述全部五道 kernel 屏障，是因为它绝不请求宿主机 Linux kernel 创建 namespace、挂载文件系统或配置网络接口。相反，`rungvx` 在单个普通的非特权进程内部运行一个内置的 user-space Linux kernel（即 gVisor `Sentry`）与 user-space 网络协议栈（`netstack`）。

![Running Unprivileged Docker-in-Docker with gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. 内存态 namespaces 与挂载表（`VFS2`）

当 `dockerd`、`containerd` 与 `runc` 在 `rungvx` 内部执行时，`systrap` 会拦截其系统调用并将其路由至进程内的 `Sentry` kernel，而非宿主机 kernel：

- `unshare(2)`、`clone(2)`、`pivot_root(2)`、`chroot(2)` 与 `mount(2)` 均直接作用于 Sentry 的内存态任务层级及 `VFS2` 挂载表（涵盖 `procfs`、`sysfs`、`tmpfs`、`devpts`、`cgroupfs` v2），与此同时，宿主机上的 `rungvx` 进程则始终以您的非特权宿主机 UID 身份运行。

### 2. 基于单文件 `ext4lite` volume 的原生 `overlayfs`

当您传入 `-v gvx-docker:/var/lib/docker`（或 `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`）时，`gvx` 会在 `/var/lib/docker` 路径下挂载其内置的 **`ext4lite`** 文件系统。

由于 `ext4lite` 在单个宿主机文件（`gvx-docker.ext4`）内部实现了具备 JBD2 日志功能的 `ext4` 文件系统，并完整支持 `trusted.overlay.*` 扩展属性、字符型 whiteout 设备（`0:0`）、`d_type`、`RENAME_EXCHANGE` 以及在线空洞回收（`FITRIM`），`dockerd` 得以在 guest 内部直接启用原生的 **`overlayfs`** storage driver。多阶段 `docker build` 操作由此得以共享 Copy-on-Write 图层，既无需依赖 `/dev/fuse`，亦彻底避免了 Docker `vfs` 回退 driver 所引发的磁盘空间膨胀问题。您随时可以通过 `rungvx volume compact gvx-docker` 回收未使用的空间，或通过 `rungvx volume rm gvx-docker` 清除 engine 状态。

### 3. User-space `docker0` bridge、`iptables-legacy` 与 `--auto-publish`

当 `docker:dind` 在 `gvx` 内部启动时：

- Guest `dockerd` 会创建 `docker0` bridge（`172.17.0.1/16`），为嵌套的 container 挂载虚拟 `veth` 设备对，并在 `gvx` 的 user-space `netstack` 内部配置带有 `addrtype` 与 `conntrack` 匹配条件的 `NAT`（`DOCKER`、`POSTROUTING`）及 `FILTER` 规则链。
- 传入 `-p unix:~/.gvx/docker.sock:2375` 将绑定一个仅限所有者访问的宿主机 Unix domain socket（权限模式 `0600`），并将连接直接转发至 sandbox 内部 `dockerd` 的 `2375` 端口。
- 传入 `--auto-publish` 可在宿主机安全锁定状态下，将每个 `docker run -p` 与 `docker compose` 端口动态绑定至宿主机 `127.0.0.1:<port>`（同时保持 `2375` 端口处于私有状态）。若您倾向于在启动后不新增任何 loopback 绑定，可省略 `--auto-publish`，改为预先声明静态端口范围（例如 `-p 127.0.0.1:9000-9019:9000-9019`）。若身处企业级 TLS 检查 proxy 之后，可追加 `--host-ca-certs` 参数，以便 `dockerd` 信任宿主机 root CA 证书。

---

## 与现有 container 工具的对比

| 能力 / 约束条件                                              | 标准 Docker (`dockerd`)      | Rootless Docker / Podman  | Kaniko / Buildah (非特权模式)   | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------ | :---------------------------------- |
| **需要宿主机 `root` 或 `sudo`**                              | 是                           | 否                        | 否                              | **否**                              |
| **在 `PR_SET_NO_NEW_PRIVS=1` 下可用**                        | 否                           | 否（`newuidmap` 失败）    | 部分支持                        | **是**                              |
| **在 `unshare(CLONE_NEWUSER)` 被阻止（`EPERM`）时可用**      | 不适用                       | 否                        | Buildah: 否 / Kaniko: 是        | **是**                              |
| **无需 `/dev/fuse` 即可运行**                                | 是（使用 kernel `overlay2`） | 仅可通过低效的 `vfs` 复制 | 是                              | **是（基于 `ext4lite` 的 `overlayfs`）** |
| **支持 `docker build` (BuildKit)**                           | 是                           | 是（若允许 `userns`）     | 仅支持镜像构建（无运行时）      | **是**                              |
| **支持 `docker run` 与 `docker compose up`**                 | 是                           | 是（若允许 `userns`）     | **否**                          | **是**                              |
| **无需 Linux VM 即可在 Windows 与 macOS 上运行**             | 否（需 WSL2 / VM）           | 否（需 Linux VM）         | 否                              | **是（`whpx`、`hvf`、`systrap`）**  |

---

## Linux 宿主机上的确切 kernel 需求

`gvx` 不需要任何提升的 capabilities（`CapEff: 0000000000000000`），亦不需要任何 user namespaces，并且在 `linux/amd64` 与 `linux/arm64` 架构上同时支持 4 KiB 与 16 KiB 宿主机内存页。在 Linux 宿主机上，`rungvx` 仅依赖以下三项标准的非特权 kernel 原语：

1. **在初始化期间对自身子线程执行一次 `ptrace(PTRACE_ATTACH)`**：`systrap` 在启动时会创建一个本地 stub 辅助线程，附着至该线程以初始化共享内存上下文，随后立即分离。若宿主机设置了 `kernel.yama.ptrace_scope = 3`（全局禁用所有 `ptrace` 操作），或在外层 seccomp filter 中屏蔽了 `ptrace`，则 `systrap` 将无法完成初始化。（在 Ubuntu 与 Debian 默认采用的 `yama.ptrace_scope = 1` 配置下，由于允许父进程追踪子进程，`gvx` 可正常运行。）
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**：用于捕获来自 container stub 线程的 guest 系统调用。正如[本系列第三篇](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)所述，无论 `SECCOMP_FILTER_FLAG_NEW_LISTENER` 是否可用，抑或在嵌套 sandbox 中返回 `EBUSY`，`gvx` 均能正常运行。
3. **`mmap(..., PROT_EXEC, ...)`**：用于映射 guest ELF segments 及 `systrap` 共享内存 trampoline。

---

## 端到端示例：在无 root 环境下构建并测试多 container 应用

以下脚本演示了如何在非特权用户会话内执行完整的 `docker build` 以及双 container 集成测试（`redis` + 应用 container）：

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

# 使用基于 ext4lite 的 overlayfs 构建镜像
docker build -t demo-ping:latest .

# 创建 bridge 网络，启动 Redis，并验证 container 之间的连通性
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# 输出：PONG

# 清理工作负载 container 并停止 sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## 本系列延伸阅读

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**：全面剖析 `gvx` 的架构概览、跨平台执行引擎（`whpx`、`hvf`、`systrap`）、`VFS2`（`erofs`、`ext4lite`、`hostfs`、`rpcfs`）及 `netstack`。
2. **[在无 root 或无 user namespaces 环境下运行 Docker、docker build 与 docker compose](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**（本文）
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**：阐明 `gvx` 如何在 `gVisor`（`runsc`）内部解决 `modprobe`、`iptables-nft`、`gofer` 上的 `overlay2` 以及嵌套 `SECCOMP_FILTER_FLAG_NEW_LISTENER`（`EBUSY`）难题。
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**：借助 100 毫秒级别的 copy-on-write `.ext4` volume 重置机制，大规模扩展并行的 `SWE-bench` 与 RL rollout 环境。
