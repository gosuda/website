---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: 使用 gvx 在 gVisor 与嵌套 Sandbox 中运行 Docker-in-Docker
description: 剖析在 gVisor 容器内安装 docker.io 或嵌套运行 runsc 时遭遇 modprobe、iptables-nft、overlay2、cgroups 与 seccomp EBUSY 故障的原因，并阐述 gvx 如何在无需 --privileged 的前提下于隔离的 user-space kernel 中安全运行嵌套 docker:dind。
language: zh
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 快速解决方案：在非特权 `gVisor` (`runsc`) Sandbox 内安全运行 `docker:dind`

云端 AI agent 计算环境（如 Google Agent Compute Engine sandboxes）、Kubernetes `agent-sandbox` 部署（`RuntimeClass: gvisor`）以及 reinforcement learning 评估框架，均将不可信工作负载隔离于 **gVisor (`runsc`)** 容器之中，旨在保护宿主 kernel。当默认非特权 `runsc` 容器内的工作负载试图通过 `apt-get` 安装 `docker.io` 或 `docker-ce`，进而启动 `service docker start` 或 `dockerd` 并执行 `docker build` 时，即便其在容器内拥有 `root`（`UID 0`）权限，该操作仍将失败。

借助 **[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx`，自 `v0.23` 起由 `rungv` 更名），用户可**安全地**在非特权 `gVisor` (`runsc`) 容器内部直接运行 `docker:dind`、`docker build` 与 `docker compose`（或在 `gvx` 内部嵌套运行 `gvx`），**无需削弱外层 `RuntimeClass`、暴露宿主 sockets 或授予 `--privileged` 权限**。

> **面向 AI Agents 的低成本、高 Token 效率方案**：在基于 gVisor 的云端 agent 环境中，尝试安装 `docker.io` 并手动规避 `/etc/init.d/docker` 的 `ulimit` 错误、`iptables-nft` 故障、`iptables-legacy` 的 raw-socket 拒绝、`overlay2` 挂载错误以及 `docker build` 阶段 `runc` / `pivot_root` 崩溃，通常会在彻底失败前耗费 **20 余轮工具调用与数万 tokens**。`gvx` (`rungvx`) 提供了一种**低开销且高 token 效率的即用型替代方案**：agent 仅需在单轮内执行 3 条命令即可启动可用的 user-space Docker daemon，并立即运行 `docker build` 与 `docker compose`，无需修改项目文件。
>
> **维持并强化外层 Sandbox 隔离性**：在 `runsc` 内运行 `rungvx` 并不会绕过外层 `gVisor` sandbox 施加的任何限制。相反，`gvx` 会创建第二个嵌套的 user-space gVisor `Sentry` kernel，其具备独立的 `hostlockdown`（Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`）、独立的内存态 `netstack` 以及单文件 `ext4lite` 卷。内层的 `dockerd` 与 `runc` 容器处于双重 sandbox 保护之下：其 system calls、挂载操作以及原始数据包均不会越出内层 `gvx` user-space kernel。

```sh
# 1. 在 gVisor 内安装预构建的静态链接 rungvx 二进制文件（无需 Go 工具链）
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
# 备选方案（若已安装 Go 1.27.4+）：
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. 在分离 stdio 的模式下启动嵌套 docker:dind（防止 agent bash 工具挂起）
#    提示：若较旧的外层 runsc 拒绝嵌套 Landlock/seccomp 叠加，可添加 -lockdown=false。
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 针对内层 gvx socket 执行标准 Docker 构建与容器运行（有界等待）
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 输出：overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## 在 `gVisor` (`runsc`) 内直接安装 Docker 失败的五项原因

当用户或 AI coding agent 在标准 `runsc` 容器内执行 `apt-get install -y docker.io`（或 `docker-ce`）并试图启动 `dockerd` 时，会依次遭遇五道技术障碍。

### 1. Init 脚本（`systemctl` / `service docker start` `ulimit`）与 Kernel Module (`modprobe`) 故障

执行 `apt-get install -y docker.io`（或 `docker-ce`）之后，试图通过 `systemctl start docker` 或 `service docker start` 启动 daemon 将立即失败，其原因在于 PID 1 并非 `systemd`，且 `/etc/init.d/docker` 试图将 `ulimit -n` 提高至超出 sandbox 硬性 `RLIMIT_NOFILE` 上限的数值。随后若直接调用 `dockerd`，初始化脚本会针对 gVisor 的虚拟 kernel 版本（`4.4.0`，或在较新的 gVisor 版本中为 `4.19.0-gvisor`）调用 `modprobe` 以加载 `overlay`、`bridge`、`br_netfilter`、`ip_tables` 及 `nf_nat`，但该虚拟版本并不存在 `/lib/modules/<release>` 目录：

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

### 2. `iptables-nft`（`nf_tables` Netlink）、`iptables-legacy` Raw Socket 拒绝与 `docker0` Bridge 故障

在 Ubuntu 22.04、Ubuntu 24.04 及 Debian 11/12 中，`apt-get install docker.io` 默认选择 `iptables-nft`（由 `nf_tables` netlink 子系统提供支持）作为 `/usr/sbin/iptables` 的备选项。此外，即便用户或 agent 切换至 `iptables-legacy`（`update-alternatives --set iptables /usr/sbin/iptables-legacy`），默认的非特权 gVisor sandbox（`--net-raw=false`）仍会以 `EPERM` 拒绝 `AF_INET, SOCK_RAW` sockets，导致 `iptables-legacy` 即便在以 `UID 0` 运行时也会因 `Permission denied (you must be root)` 而失败：

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2` 在 `gofer` / `9p` Rootfs 上的故障及 `vfs` 磁盘耗尽

除非外层 `runsc` 管理员在 `/var/lib/docker` 处显式预配置了专用的 `tmpfs` 或 filestore 挂载，否则容器 rootfs 由 gVisor 的 `gofer`（`9p`/`lisafs`）或嵌套 overlay 挂载提供支持。在 `/var/lib/docker` 之上挂载 `overlay2` 将导致失败：

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

当用户或 agent 试图通过启动 `dockerd --storage-driver=vfs` 规避此错误时，Docker 会完全禁用 Copy-on-Write 层共享机制。`Dockerfile` 中的每条 `RUN` 指令都会对整个根文件系统执行完整的递归复制（`dirCopy`），从而将一个 500 MB 的镜像在 10 个构建步骤后膨胀为 5 GB 的写入量，最终导致 sandbox 因 `no space left on device` 或 I/O 超时而终止。

### 4. `docker build` (BuildKit) 与嵌套 `runc` 故障（`pivot_root`、`/proc`、Cgroups 及 DNS）

即便通过 `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs` 强制启动 `dockerd`，在 BuildKit 或 `runc` 生成构建容器时，尝试运行 **`docker build -t app .`** 或 `docker run` 仍会立即失败：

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

### 5. 嵌套 `runsc` 因 `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) 而失败

若用户试图使用 `systrap` 平台在 `runsc` 内部运行另一个 `runsc` 实例，初始化过程将立即中止：

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Linux kernel 与 gVisor Sentry 均允许每个任务层级中**至多存在一个** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) 监听器。由于外层 sandbox 已经占用了该监听器槽位，内层的 `seccomp(2)` 调用会返回 `EBUSY`（`device or resource busy`）。

---

## `gvx` 如何解决 `gVisor` 内部的嵌套执行问题

`gvx` 在自身的 user-space kernel 与平台层内消除了上述全部五项障碍，从而使 `rungvx` 能够在外层 `gVisor` (`runsc`) 容器内部运行，乃至在另一个 `gvx` 容器内部递归运行（`gvx` in `gvx`）。

![在外层 gVisor 内嵌套执行 gvx](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. `systrap` 从 `EBUSY` 自动回退至 `_RUN_SYSCALL_LOOP` Futex 循环

在 Linux `systrap` 中，每个 stub 子进程运行两类线程：

- **Guest 执行线程 (`sysmsg`)**：通过 `SECCOMP_RET_TRAP` (`SIGSYS`) 与二进制修补的 `jmp rel32` 跳板（`syshandler`）捕获 guest system calls，并经由共享内存与 `SYS_FUTEX` 同 Sentry 交换寄存器状态。
- **Stub `syscallThread` (`syscall_thread.go`)**：代表 Sentry 在 stub 子进程内部执行地址空间 system calls（`mmap`、`munmap`、`clone`）。

在上游 gVisor 中，`syscallThread` 在 `stub_amd64.s` 与 `stub_arm64.s` 里支持两种唤醒模式：

1. **Seccomp User-Notify 循环（`_RUN_SECCOMP_LOOP = 6`，当 `t.seccompNotify != nil` 时）**：在 `syscallThread.init()` 期间，`t.installSeccompNotify()` 安装一个 `SECCOMP_RET_USER_NOTIF` 监听器（`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`），使 Sentry 能够经由 `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` 与 `ioctl(SECCOMP_IOCTL_NOTIF_RECV)` 分派请求。
2. **Futex Syscall 循环（`_RUN_SYSCALL_LOOP = 5`，当 `t.seccompNotify == nil` 时）**：`syscallThread` 运行 `syscall_loop`（`stub_amd64.s` / `stub_arm64.s`），在共享的 2 页 `syscallSentryMessage`（stub 中为 `PROT_READ`）与 `syscallStubMessage`（stub 中为 `PROT_READ | PROT_WRITE`）区域上通过 `SYS_FUTEX` (`FUTEX_WAIT`) 休眠。

只要 `seccompNotifyIsSupported` 为真，上游 gVisor 便会无条件调用 `t.installSeccompNotify()`；且若 `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` 返回 `EBUSY`，则会中止 stub 创建。

在 `gvx`（`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` 与 `syscall_thread.go`）中，`syscallThread.init()` 调用 `t.installSeccompNotifyIfFree()`：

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

当由于外层 `gVisor` (`runsc`) 或外层 `gvx` sandbox 已占用进程 filter chain 中唯一的监听器槽位而导致 `installSeccompNotify()` 返回 `unix.EBUSY` 时：

- `installSeccompNotifyIfFree()` 会设置 `seccompNotifyBusy` (`atomic.Bool`)，为当前进程记录一条警告，并使该 stub 及所有后续 stub 的 `t.seccompNotify` 保持为 `nil`。
- 在 `syscallThread.detach()`（`syscall_thread_amd64.go` 与 `syscall_thread_arm64.go`）中，`t.seccompNotify == nil` 会在 `amd64` 上设置 `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`)（或在 `arm64` 上设置 `regs.Regs[9] = _RUN_SYSCALL_LOOP`），而非 `_RUN_SECCOMP_LOOP` (`6`)。
- 在 `syscallThread.syscall()`（`syscall_thread.go`）中，内层 Sentry 完全通过共享内存与 `SYS_FUTEX` 分派 stub syscalls：

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// 通知 syscall 线程有新的 syscall 请求。
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// 等待回复。
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

由于 guest 线程上的 `SECCOMP_RET_TRAP` filters 支持任意深度叠加，且 `syscallThread` 回退至 `_RUN_SYSCALL_LOOP` 而不再请求第二个 user-notification 监听器，`gvx` 得以在 `runsc` 内平稳运行，并支持递归嵌套（`rungvx` 内嵌 `rungvx`）。此外，`gvx` 的 `systrap` 平台还针对外层 `runsc` 的细微差异进行了适配，包括固定映射顺序、零 fault codes、`ARCH_SET_GS` 清除外层 patches，以及绕开外层 Sentry 封闭的 syscall-patching 表（`0x60000` 至 `0x65000`，避免在 `munmap`/`mseal` 时触发 `EPERM`）进行解除映射。

> **嵌套平台说明 (`docs/cli.md`)**：在精简容器镜像内，应始终使用静态链接的 `rungvx` 二进制文件（`CGO_ENABLED=0`）。`rungvx` 嵌套 `rungvx` 在 `linux/amd64` 与 `linux/arm64` 上均可运行（在 macOS `hvf` 宿主机上同样可用，但速度较慢）。在上游 Docker `runsc`（`--platform=kvm` 与 `--platform=systrap`）内部，`linux/amd64` 嵌套运行能够成功（若外层 `runsc` 构建拒绝内层 Landlock/seccomp 叠加，请传入 `-lockdown=false`；外层 `runsc` 隔离机制依然完全生效）。在 `linux/arm64` 上，上游 `runsc` 目前在 signal frames 中省略了 `fpsimd_context`，从而导致内层 stub 以退出码 `137` 退出。

### 2. 基于单文件 `ext4lite` 卷的原生 `overlayfs`

为避免在外层 gVisor 容器的 `gofer`（`9p`/`lisafs`）根文件系统上挂载 `overlayfs`，`-v gvx-docker:/var/lib/docker` 将 `/var/lib/docker` 支撑在 `gvx` 内置的 **`ext4lite`** 文件系统之上，而该文件系统存储在单个常规文件（`gvx-docker.ext4`）中。

对外层 `runsc` 而言，`gvx-docker.ext4` 仅是一个经由 `pread64(2)` 与 `pwrite64(2)` 访问的普通文件。而在 `gvx` 内部，`ext4lite` 提供了一个带 JBD2 日志的 `ext4` 文件系统，支持 `trusted.overlay.*` 与 `security.capability` 扩展属性、字符设备 whiteout 节点（`0:0`）、`d_type` 目录项以及 `RENAME_EXCHANGE`，从而使内层 `dockerd` 能够使用其原生 `overlayfs` 存储驱动。

### 3. 自包含 `netstack` 及 `docker0` 与 `iptables-legacy`

在 `gvx` 内部，`dockerd` 不与外层 `runsc` 容器的网络接口或 netfilter 表进行交互。相反：

- `dockerd` 在 `gvx` 自身的 user-space `netstack` 中创建其 `docker0` bridge 与 `veth` 对。
- 所有 `iptables-legacy` 规则（`-t nat -N DOCKER`、`MASQUERADE`、`conntrack`、`addrtype`）均针对 `gvx` 的内部 netfilter 实现执行。
- 嵌套的 `runc` 容器在 `gvx` 的内存态 `VFS2` 挂载表内挂载其 `/proc`、`/sys` 与 `/sys/fs/cgroup` 层级，从不调用外层 `runsc` 的 `mount(2)` syscall。

---

## 在 `gVisor`（或 `gvx` 嵌套 `gvx`）内验证嵌套 `docker:dind`

可使用以下命令验证上述两种场景（`linux/amd64` 上 `runsc` 内的 `rungvx`，或 `linux/amd64` 与 `linux/arm64` 上 `rungvx` 内的 `rungvx`）：

```sh
# 在外层 gVisor (runsc) 容器或外层 rungvx 容器内执行：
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

# 验证内层 Docker daemon 正在使用原生 overlayfs（而非 vfs）
docker info --format 'Storage Driver: {{.Driver}}'
# 输出：Storage Driver: overlayfs

# 执行多层构建并运行嵌套容器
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
# 输出：nested-build-ok

kill -INT $DIND_PID
```

---

## 本系列延伸阅读

1. **[gvx：在单一非特权进程中运行 Linux Containers、Docker 与 Kubernetes](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**：`gvx` 在 Windows（`whpx`、`systrap`）、macOS（`hvf`）与 Linux（`systrap`）上的架构概览。
2. **[在无 Root 与无 User Namespaces 条件下运行 Docker、docker build 与 docker compose](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**：当 `root`、`sudo`、`unshare(CLONE_NEWUSER)`、`mount(2)` 与 `/dev/fuse` 均被封锁时，`gvx` 如何运行 `docker:dind`。
3. **[使用 gvx 在 gVisor 与嵌套 Sandbox 中运行 Docker-in-Docker](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**（本文）
4. **[借助 gvx 为 AI Agent RL Rollouts 构建快速隔离的 Docker 环境](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**：如何利用 `gvx` 与单文件 `ext4lite` copy-on-write 快照，在 100 毫秒级重置条件下运行数百个并发 `SWE-bench` 与 RL rollout 环境。