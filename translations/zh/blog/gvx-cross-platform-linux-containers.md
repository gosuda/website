---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx：在单一非特权进程中运行 Linux Containers、Docker 与 Kubernetes'
description: 对 gvx（rungvx CLI 与 Go SDK）的技术综述。该工具是一款经过安全加固的跨平台 container runtime，构建于 gVisor user-space kernel 之上，可在 Windows、macOS、Linux 与 Android 平台上，于单一非特权进程内安全运行 Linux containers、Docker-in-Docker 及多节点 HA Kubernetes。
language: zh
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 引言：无需 Root 或宿主机守护进程的安全加固型容器

在开发机器、CI runner 或多租户云节点中运行 Linux containers、`docker build` 或 Kubernetes，通常迫使人们面临一项令人不安的安全权衡：

- 在 **Linux** 上，标准 OCI runtimes（`runc`、`crun`、`runsc`）要么需要 `root` 权限、暴露宿主机 `/var/run/docker.sock`、使用 `--privileged`（`CAP_SYS_ADMIN`），要么依赖会扩大宿主机 kernel 攻击面的 user namespaces（`unshare(CLONE_NEWUSER)`）。
- 在 **Windows** 和 **macOS** 上，container engines（`Docker Desktop`、`Podman Machine`、`Lima`、`OrbStack`）会在 WSL2、Hyper-V 或 `Virtualization.framework` 内启动完整的 Linux virtual machine kernel，并在该 VM 内运行常驻后台 daemon。

**[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx` CLI 与 `z.gfire.dev/gvx/pkg/gvx` Go SDK）提供了一种**安全且零特权的替代方案**。作为 Google 的 **gVisor** user-space Linux kernel（`Sentry`）与 user-space network stack（`netstack`）的可上游追踪分支（与每周上游版本相比，经审计的 diff 小于 `5.0%`），`gvx` 可在 Windows、macOS、Linux 和 Android 平台上，于**单一非特权且自我锁定的宿主机进程**内直接执行未经修改的 `linux/amd64` 与 `linux/arm64` ELF64 二进制文件及 OCI containers。

> **安全保证（三环纵深防御）**：`gvx` 绝不削弱宿主机 OS 的安全边界，绝不安装 kernel drivers，且在宿主机上绝不需要 `root`、`sudo`、`--privileged` 或 `CLONE_NEWUSER`。在执行任何一条 guest 指令之前，`gvx` 会使用 Windows Untrusted/Restricted Tokens 与 Job Objects、macOS Seatbelt（`deny default`）或 Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` 锁定其自身的宿主机进程。所有 guest system calls、虚拟 `UID 0` 权限、mounts（`VFS2`）以及网络表（`netstack`）均被严格限制在内存安全的 Go `Sentry` kernel 内部。

| Runtime                    | 宿主机 OS                                                          |        冷启动时间 | 内存占用 | 是否需要管理员或 `sudo` | 后台 VM Daemon | 直接运行 OCI Image |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | -------: | :---------------------- | :------------- | :----------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |    `~12 to 20 ms` | `~30 MiB` | 否                      | 否             | 是                 |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-in only) |     `~2 to 50 ms` | `~31 MiB` | 否                      | 否             | 是                 |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    |  `800 to 2500 ms` | `> 512 MiB` | 是（初始设置）          | 是             | 需要 Daemon        |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 to 4000 ms` | `> 256 MiB` | 否                      | 否             | 需要磁盘镜像       |

在 Windows 或 macOS 上不会启动任何 Linux VM kernel。宿主机上不会运行任何后台 daemon。宿主机 OS 上无需 `root`、`sudo`、user namespaces（`CLONE_NEWUSER`）、`mount(2)`、`TUN`/`TAP` drivers 或 `CAP_NET_ADMIN` 权限。在该非特权进程内部，`gvx` 即可运行 **Docker-in-Docker（`docker:dind`）**、`docker build`、`docker compose` 以及**多节点高可用 Kubernetes（内嵌 `etcd` 与 `Calico` CNI 的 `k3s`）**。

---

## 容器生命周期与三环宿主机自锁

每一个 `gvx` sandbox 均在单一非特权宿主机进程内运行，并强制执行三阶段生命周期：预先打开所有必需的宿主机 file descriptors 与 sockets，通过 `pkg/hostlockdown` 锁定宿主机 OS 进程，随后进入进程内的 `Sentry` 执行循环。

![gvx 容器生命周期与宿主机自锁](/assets/images/gvx/gvx-lifecycle-lockdown.png)

在将控制权移交给第一条 guest 指令之前，`gvx` 会预先打开其缓存的 `.erofs` image layer descriptors、`.ext4` volume file descriptors、`/workspace` `*os.Root` handle、control/checkpoint descriptors（`-S`、`-checkpoint-dir`）以及宿主机 network sockets，随后调用 `hostlockdown.Apply()`：

1. **Windows NT（`lockdown_windows.go`、`broker_windows.go`、`netbroker_windows.go`）**：使用 `SE_PRIVILEGE_REMOVED` 调用 `AdjustTokenPrivileges` 以原地剥离权限；启动处于锁定状态的 `winMountBroker` 与 `winNetBroker` 辅助线程；通过后台 sweeper 绑定 `NULL_SID` restricted thread tokens；将**主 token 本身降至 Untrusted 完整性级别（`S-1-16-0`）**；将该进程分配给一个带有 `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` 与 `JOB_OBJECT_UILIMIT_ALL` 的匿名 Job Object；并通过 `SetProcessMitigationPolicy` 启用 `DisallowWin32kSystemCalls = 1`。
2. **macOS XNU（`lockdown_darwin.go`）**：固定 `GOMAXPROCS`，设置 `RLIMIT_NPROC = 0`，并应用一个以 `(version 1)(deny default)` 开头的 Seatbelt profile，从而拦截 `process-fork`、`process-exec*`、未绑定的 `file-*` 打开操作以及未经授权的 bind 操作（仅允许显式的 mount 路径，以及在启用 `--auto-publish` 或 `--dynamic-ports` 时允许 `localhost:*` 的 bind）。
3. **Linux 与 Android（`landlock_linux.go`、`lockdown_linux.go`、`pkg/gvx/syscallfilter_linux.go`）**：在所有线程上应用一个作用域限定于已挂载宿主机路径的 **Landlock ruleset（ABI v1–v5）**，设置 `PR_SET_NO_NEW_PRIVS`，并在所有线程上安装 Sentry BPF `seccomp` allowlist（`SECCOMP_FILTER_FLAG_TSYNC`），同时为 `execve`、`execveat`、`clone`、`openat` 与 `socket` 配置显式的 `EPERM` 规则。（在 Android 上，`pkg/hostlockdown` 会检测 Zygote 的 `seccomp` filter，跳过 Landlock，并依赖 per-UID SELinux domains。）

---

## 跨平台 Syscall 拦截与 4 KB 分页（`pkg/sentry/platform`）

Linux ELF64 二进制文件假定 `mmap(MAP_FIXED)` segment mappings 使用 4 KB（`0x1000`）内存页粒度。然而，Windows 的 `VirtualAlloc` 与 `MapViewOfFile3` 强制执行 64 KB（`0x10000`）对齐，而 Apple Silicon macOS（`darwin/arm64`）、16 KB Linux `arm64` kernels 以及 Android 16 则使用 16 KB（`0x4000`）宿主机页面。此外，各个 OS 均需要不同的机制来拦截 Linux 的 `SYSCALL`（`amd64`）和 `SVC #0`（`arm64`）指令，同时避免启动 Linux VM。

`gvx` 在实现 `pkg/sentry/platform.Context` 的各个执行 backends 中同时解决了这两个问题（通过 `--backend=auto|whpx|hvf|systrap` 选择，而 `--platform linux/ARCH` 用于选择 OCI image 架构）：

![gvx 平台 Syscall 拦截与 4KB 分页机制](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows 硬件引擎：`platform/whpx`（`WinHvPlatform.dll`）

在 `windows/amd64` 与 `windows/arm64` 上，`platform/whpx`（与 `hvf` 共享 `platform/hvcommon`）通过 `WHvCreatePartition` 创建一个轻量级 hypervisor partition，而不启动 guest OS kernel：

- **64 KB 到 4 KB 分页解耦器**：`whpx` 通过 `WHvMapGpaRange` 将 `pgalloc.MemoryFile` 的每个 arena 一次性注册到 partition 中。后续的 `MapFile` 与 `Unmap` 调用仅修改 partition 内部的 guest page tables，从而在 Windows 的 64 KB 分配粒度下强制执行精确的 4 KB `R/W/X` 权限。
- **通过 `CommPage` 实现零 API 寄存器交换**：
  - 在 `amd64` 上，guest Ring-3 的 `SYSCALL` 进入 partition 内部的 Ring-0 `MSR_LSTAR` stub（`stubgen_x86.go`），该 stub 将 fast-path syscall GPRs（`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`）写入共享的 4 KB `CommPage`，并执行 `HLT` 以退出 `WHvRunVirtualProcessor`。
  - 在 `arm64` 上，guest EL0 的 `SVC #0` 进入 EL1 vectors（`stubgen_a64.go`），将 `X0..X8, SP_EL0, ELR_EL1, PSTATE` 写入 `CommPage`，并通过从未映射的 GPA zero 读取数据来触发内存退出，从而返回 Sentry。

### 2. macOS 硬件引擎：`platform/hvf`（`Hypervisor.framework`）

在 Apple Silicon（`darwin/arm64`；不支持 Intel Macs）上，`platform/hvf` 在 `Hypervisor.framework` vCPUs（`hv_vm_create`、`hv_vcpu_run`）内运行容器线程：

- **基于 16 KB 之上的两阶段 4 KB MMU 转换**：Stage-2（`hv_vm_map`）以 16 KB 宿主机页面粒度和 `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC` 权限，将 1 GiB 的 memory-file chunks 一次性映射到 Intermediate Physical Address（IPA）空间。在 vCPU 内部，EL1 `bluepill` stub（`bluepill_arm64.go`）在 `TTBR0_EL1` 中配置 `TCR_EL1.TG0 = 0b00`（4 KB granule），并填充具有精确 `R-X` 或 `RW-`（`UXN=1`）权限的 4 KB Stage-1 page table entries。由于 ARM64 MMU 强制执行 Stage-1 与 Stage-2 权限的交集，硬件会在精确的 4 KB 边界上捕获权限错误。
- **Syscall 陷阱**：Guest EL0 的 `SVC #0` 陷入 EL1 `VBAR_EL1`，将寄存器写入共享的 4 KB `CommPage`，并执行 `HVC #0` 以从 `hv_vcpu_run` 返回至 Go Sentry 线程。

### 3. Windows 可选用户态引擎：`platform/systrap`（`winsystrap`）

当硬件虚拟化不可用时（例如在嵌套云 VM 内部），`winsystrap` 可在 `windows/amd64` 与 `windows/arm64` 上以用户态运行**受信任的** guest 工作负载。由于 Windows 未提供类似 Linux `seccomp` 的内核级 syscall trap，当 WHP 缺失时，`--backend=auto` 会 fail closed，除非显式使用 `--backend=systrap` 或 `-allow-unconfined-systrap` 选择启用：

- **硬件 `CR3` / `TTBR0_EL1` 隔离**：Guest 线程在隔离的 stub 子进程内运行；这些子进程由一个生成的 1 KB 可执行文件（`stubimage_xplat.go`）启动，并受到 Low-Integrity token 与 Job Object 的约束。
- **原地二进制补丁与 `winSysmsg` IPC**：在 `amd64` 上，patcher（`patcher_amd64_xplat.go`）将 2 字节的 `syscall`（`0f 05`）指令替换为跳转到 fast-path island 的 5 字节 `jmp rel32`（或在没有 5 字节窗口时替换为 `CC 90` 断点陷阱）。在 `arm64` 上，`svc #0` 被修补为指向 island slot 的 `B` 分支指令。该 island 将寄存器写入共享的 `winSysmsg` 页面，并通过 `WaitOnAddress` 和 `WakeByAddressSingle` 与 Sentry 同步，而未修补的陷阱与缺页错误则会停留在 Windows Debug Object（`WaitForDebugEventEx`）上。

### 4. Linux 与 Android 用户态引擎：`platform/systrap`

在 `linux/amd64`、`linux/arm64`（通过 `subblock_xplat.go` 同时支持 4 KiB 与 16 KiB 宿主机页面）以及 `android/arm64`（作为 `librungvx.so` 打包在 `gvx-android.aar` 内）上，`systrap` 运行 guest 线程（`sysmsg`），通过 `SECCOMP_RET_TRAP`（`SIGSYS`）捕获 guest syscalls，并将 `syscall` 位点二进制修补为通过 `SYS_FUTEX` 同步的共享内存 trampoline（`sysmsg`）；与此同时，一个 stub `syscallThread`（`syscall_thread.go`）通过 `SECCOMP_RET_USER_NOTIF`（`_RUN_SECCOMP_LOOP`）执行地址空间操作（`mmap`、`munmap`、`clone`）。当 `gvx` 运行于外层 `gVisor`（`runsc`）或 `rungvx` sandbox 内部且唯一的 `SECCOMP_FILTER_FLAG_NEW_LISTENER` slot 返回 `EBUSY` 时，`gvx` 会自动将 `syscallThread` 切换至共享内存 futex 循环（`_RUN_SYSCALL_LOOP`），具体细节见[本系列第 3 篇](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)。

---

## `gvx` 如何将 Guest Linux System Calls 映射至虚拟子系统与宿主机 Handles

一旦某个平台引擎捕获了 guest 的 `SYSCALL`（`amd64`）或 `SVC #0`（`arm64`）指令，并将 guest 寄存器写入 4 KB 共享页面（`CommPage`、`sysmsg` 或 `winSysmsg`），控制权便会返回给 Go `Sentry` task goroutine（`pkg/sentry/kernel/task_syscall.go`）。`Task.doSyscall()` 不会将 Linux system calls 转发给底层宿主机 OS kernel，而是保存原始寄存器状态（`SyscallSaveOrig()`），评估任何 guest 内部的 BPF `seccomp` filters 与 `ptrace` stops，并通过 `linux.AMD64` 或 `linux.ARM64`（`pkg/sentry/syscalls/linux/linux64.go`，涵盖约 370 个 Linux system calls）将系统调用号分派至四个内部域：

![gvx 如何将 Guest Linux Syscalls 映射至子系统与宿主机 OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Syscall 域                              | 代表性 Guest Linux Syscalls                                                                                                 | 内部 `gvx` 子系统（`pkg/sentry`）                                                                                              | 宿主机 OS 边界交互（在 `hostlockdown` 之后）                                                                                                                                      |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Process, Namespace, Mount & Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`、虚拟凭证、futex 表以及内存中的 `VFS2`（`procfs`、`sysfs`、`cgroupfs` v2、`tmpfs`、`overlayfs`）                | **零次宿主机 syscalls**（100% 内存中的 Go 状态；对宿主机 OS 完全不可见）                                                                                                          |
| **B. Virtual Memory (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager`（4 KB VMA tree）与 `pgalloc.MemoryFile`                                                                     | 通过 `WHvMapGpaRange`、`hv_vm_map` + `TTBR0_EL1` 或 stub `mmap`/`mprotect` 执行双向 4 KB page-table 更新                                                                          |
| **C. File & Storage (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` mount table router（`fsimpl/erofs`、`fsimpl/ext4lite`、`fsimpl/hostfs`、`fsimpl/rpcfs`）              | 对 1 个固定的 `.erofs` FD 或 1 个 `.ext4` FD 执行双向 `pread`/`pwrite`，在 `*os.Root` 上执行受作用域限制的相对路径遍历，或使用 `gvx-ctrl/2` RPC                                  |
| **D. Networking & Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip`（`lo`、`eth0`、`docker0`、`veth`、`vxlan`、`wireguard`、`ipset`、`iptables-legacy`）                    | sandbox 内部流量使用**零次宿主机 syscalls**；外部流量映射至 `net.Dial`/`net.Listen`（`-net=nat`，可选 `--nat-policy-file` 与带宽上限）或 1 个 UDP socket（`-net=wg`）          |

当 handler 返回 `(rval, ctrl, err)` 时，`Task.doSyscallInvoke()` 会将任何错误转换为负的 Linux `errno`（`-ExtractErrno(err, sysno)`），将返回值写回共享寄存器页面（`amd64` 上为 `RAX`，`arm64` 上为 `X0`），并恢复 guest 执行。

---

## 存储（`VFS2`）、双轨网络（`netstack`）与实时控制

所有 guest 文件与网络操作均在 Go `Sentry` 内部通过 `VFS2` 文件系统以及两条 `pkg/netbackend` 轨道提供服务：

![gvx VFS2 存储引擎与双轨 Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| 存储引擎              | 在 `gvx` 中的挂载角色                                                        | 底层宿主机资源                             | 运行时宿主机 `openat` / `NtCreateFile` 调用次数 | Windows Defender（`WdFilter.sys`）逐文件扫描次数 |
| :-------------------- | :--------------------------------------------------------------------------- | :----------------------------------------- | ----------------------------------------------: | -----------------------------------------------: |
| **`fsimpl/erofs`**    | 只读 OCI image lower layers                                                  | 每个 layer 对应单个 `<sha256>.erofs` 文件  |                                             `0` |                                              `0` |
| **`fsimpl/ext4lite`** | 命名 volumes（`-v name:/path`）、`-rootfs-volume`、`type=overlay` layers     | 每个 volume 对应单个 `<name>.ext4` 文件    |                                             `0` |                                              `0` |
| **`fsimpl/hostfs`**   | 宿主机 bind mounts（`-workspace`、`-v /host:/guest`、单文件 mounts）         | 固定的 `*os.Root` 宿主机 handle            |                    每次未缓存打开为 `O(depth)` |                        每次宿主机文件关闭为 `1` |

### 为何 `ext4lite` 对 Docker、Kubernetes 与包管理器至关重要

直接将数万个容器文件解压或写入 Windows NTFS 或 macOS APFS，会触发防病毒 minifilter 扫描（`WdFilter.sys`）、大小写敏感性冲突，以及 POSIX extended attributes 的缺失。

`pkg/sentry/fsimpl/ext4lite` 在单一预先打开的宿主机文件（Windows 上为 `%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4`，macOS 上为 `~/Library/Application Support/gvx/volumes/<name>.ext4`，Linux 与 Android 上为 `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` 或 `~/.local/share/gvx/volumes/<name>.ext4`；可通过 `-volume-dir` 或 `GVX_VOLUME_DIR` 覆盖）内实现了一个纯 Go 的 `ext4` 文件系统，其特性包括：

- **4 KiB blocks 与 16 MiB 动态 block groups（`meta_bg`，最高可达 64 TiB）**：可动态扩容而不会引发 sparse-file 分配停顿（Linux 上使用 `fallocate`，macOS 上使用 `fcntl(F_PREALLOCATE)`，Windows 上使用 `FileAllocationInfo`），支持 `size=` 增长上限与 `ephemeral` 临时 volumes，支持在线回收已释放空洞（`FITRIM`），并可在正常卸载时或通过 `rungvx volume compact` 压缩未使用的尾部 groups。
- **JBD2 ordered-mode journal（inode 8）与共享锁**：带有 CRC-32 checksums 与 revoke blocks 的原子事务提交、`fsckLite` 恢复、`cgroup2` `io.stat` / `/proc/diskstats` 计数器，以及支持 copy-on-write volume 分支（`--mount type=overlay,src=base,upper=branch,dst=/path`）和持久化 root filesystems（`-rootfs-volume`）的 `LOCK_SH` 只读锁。
- **`overlayfs` upper-layer 支持**：实现 `trusted.overlay.*` 与 `security.capability` extended attributes、字符设备 whiteouts（`0:0`）、`d_type` 目录项报告以及 `RENAME_EXCHANGE`。

### 实时控制（`gvx-ctrl/2`）、Checkpoint/Restore 与扩展

近期的 `gvx` 版本借助兼容自锁机制的生命周期工具扩展了单进程模型：

- **实时控制（`gvx-ctrl/2`）**：在锁定前绑定 `-S`/`--control-socket`（或 `--name NAME --control`），即可在不削弱宿主机隔离的前提下启用 `rungvx exec`、`cp`、`export`、`stats`、`top`、`dmesg`、`events`、`pause`/`unpause`、实时 `update`（内存、CPU 配额、PIDs、LAN 隔离、NAT 带宽、可调参数）、`port` / `port-forward`、`unix-forward`、`net-policy` 以及客户端提供的 `mount serve`（`fsimpl/rpcfs`）。
- **锁定安全的 Checkpoint & Restore**：预先打开 `-checkpoint-dir` 与 `-S` 后，`rungvx checkpoint` 可将完整的 guest 内存、任务状态、mounts 及 network namespaces 快照保存为 4 文件 bundle（`manifest.json`、`state.img`、`pages.meta`、`pages.img`），并通过 `rungvx restore` 在一个新的锁定进程中恢复执行。
- **Sandbox Extension SPI（`ext/` submodule）**：使核心 `rungvx` 二进制文件保持为纯 Go（`CGO_ENABLED=0`），同时允许在编译期按需启用扩展，例如无头 macOS GPU 渲染（使用 `-tags ext_gpu` 构建 `ext/cmd/rungvx`，通过 `gvx-gpu-renderer` 支持 `-gpu=venus` 与 `-gpu=virgl`）。运行 `rungvx version -V` 可查看已编译的构建选项与扩展。
- **SDK 存储、网络与精简发布打包（`v0.25`–`v0.27`）**：支持外部 `hostfs` 元数据目录（`WorkspaceMetaDir`、`Mount.MetaDir`）、可选的受控原生宿主机 symlinks（`--mount ...,symlinks=contained`）、由嵌入方提供的 L3 数据包链路（`NetModeLink` / `Config.LinkConn`）、带有持久化 `.erofs.id` 校验缓存的共享 `LayerCache` 实例，以及经过死方法消除的发布构建（`tools/slimlink`，将归档体积缩减 13%–14%）。

---

## 实践工作负载：Docker Engine、Kubernetes（`k3s` + `Calico`）与 Go SDK

### 安装 `rungvx`：经 SLSA 证明的预构建发布版或 `go install`

您可以从 [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) 下载适用于 `linux/amd64`、`linux/arm64`、`linux/arm64v8.2`、`darwin/arm64`、`windows/amd64`、`windows/arm64` 或 `android/arm64`（`gvx-android.aar`）的预构建 `rungvx` 归档包（每个归档包均由 SLSA 发布流水线构建，并附带 Sigstore provenance bundle 与 `SHA256SUMS`），或者使用 Go `1.27.4+`（`go install`）直接从源码安装。如需 macOS 或 Windows 上的图形界面，请参阅社区维护的 [GVX Desktop](https://github.com/ironpark/gvx-desktop) 应用。

> **CLI 更名说明**：在 `v0.23` 中，独立的 CLI 二进制文件及 Go 入口包已从 `rungv`（`z.gfire.dev/gvx/cmd/rungv`）更名为 `rungvx`（`z.gfire.dev/gvx/cmd/rungvx`）。

```sh
# 选项 A：下载最新的预构建发布版（自动检测 OS/架构；校验 SHA-256）
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

curl -fsSLO "${BASE}/${ARCHIVE}" "${BASE}/SHA256SUMS"
grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -)
tar -xzf "${ARCHIVE}"
mv "rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ./rungvx
chmod +x ./rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ./rungvx 2>/dev/null || true

# 可选：如果已安装 GitHub CLI (gh)，校验 SLSA provenance
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# 选项 B：通过 Go 1.27.4+ 直接安装（Linux / Windows / macOS）
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> 在 macOS（`darwin/arm64`）上，预构建的发布归档包已使用 `com.apple.security.hypervisor` entitlement 完成签名（`xattr -d com.apple.quarantine ./rungvx` 用于清除浏览器隔离属性）。如果您在 macOS 上通过 `go install` 或 `go build` 进行本地构建，请使用以下命令为二进制文件签名：`curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`。

### 1. 运行非特权 Docker Engine（`docker:dind`）

参照 [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md)，您可以在 Windows、macOS 或 Linux 上于 `rungvx` 内运行未经修改的 `docker:dind` 容器，并通过宿主机的 `docker` CLI 对其进行控制：

```sh
# 1. 为转发的 Unix socket 创建宿主机目录
mkdir -p ~/.gvx

# 2. 在带有 ext4lite volume 的 gvx sandbox 内启动 docker:dind
#    --auto-publish 会自动在 127.0.0.1 上绑定 `docker run -p` / Compose 端口
#    （或者将 --auto-publish 替换为静态的 `-p 127.0.0.1:9000-9019:9000-9019`）
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

在第二个终端中，将宿主机的 `docker` CLI 指向该 sandbox socket（在企业 TLS 检测代理后运行时，请向 `rungvx run` 添加 `--host-ca-certs`）：

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 输出：overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. 在非特权 Sandboxes 中运行 Kubernetes（`k3s` + `Calico`）

参照 [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md)，由于 `gvx` 实现了 `/dev/kmsg`、`cgroup` v2（`memory.max` OOM killer、`cpu.max` 带宽限流、`pids.max` 以及 `io.stat`）、`/proc/diskstats`、`wireguard` 与 `vxlan` netlink devices、`ipset` 以及 `iptables-legacy`（`addrtype`、`conntrack`、`statistic`、`recent`、`rpfilter`），未经修改的 `rancher/k3s` 镜像即可在单个 `rungvx` 进程内达到 `Ready` 状态：

```sh
mkdir -p ~/.gvx/k3s

rungvx run \
  -e IPTABLES_MODE=legacy \
  -p 127.0.0.1:6443:6443 \
  -p 127.0.0.1:30000-30019:30000-30019 \
  -v k3s:/var/lib/rancher \
  --mount type=bind,src=$HOME/.gvx/k3s,dst=/output \
  rancher/k3s:v1.31.4-k3s1 server \
  --disable=traefik,servicelb \
  --write-kubeconfig=/output/kubeconfig.yaml \
  --write-kubeconfig-mode=644
```

您还可以通过 WireGuard（`flannel-backend=wireguard-native` 或 `wg0` mesh）将多个 `gvx` 节点加入同一集群并启用内嵌 `etcd` 高可用，或者运行 **Calico**（使用 `calico-vxlan.yaml` 并设置 `FELIX_IPTABLESBACKEND=Legacy`），从而完全在用户态中强制执行 Kubernetes `NetworkPolicy`。

### 3. 通过 `z.gfire.dev/gvx/pkg/gvx` 在 Go 中嵌入 Linux Containers

Go 应用程序可以直接嵌入 Linux containers，而无需依赖外部 container daemon：

```go
package main

import (
	"context"
	"fmt"
	"os"

	"z.gfire.dev/gvx/pkg/gvx"
)

func main() {
	ctx := context.Background()
	sb, err := gvx.New(ctx, gvx.Config{
		Platform:      gvx.PlatformAuto,
		NetworkMode:   gvx.NetModeNAT,
		OCIImage:      "alpine/git:latest",
		WorkspacePath: "./repo",
		Argv:          []string{"sh", "-c", "git init /workspace && git -C /workspace status"},
		Stdout:        os.Stdout,
		Stderr:        os.Stderr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init sandbox: %v\n", err)
		os.Exit(1)
	}
	defer sb.Close()

	exitCode, err := sb.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run sandbox: %v\n", err)
		os.Exit(1)
	}
	os.Exit(exitCode)
}
```

---

## 本系列延伸阅读

1. **[gvx：在单一非特权进程中运行 Linux Containers、Docker 与 Kubernetes](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**（本文）
2. **[无需 Root 或 User Namespaces 运行 Docker、docker build 与 docker compose](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**：如何在 `sudo`、`unshare(CLONE_NEWUSER)`、`mount(2)` 与 `/dev/fuse` 均被封禁的锁定 sandboxes 中引导启动 `docker:dind`。
3. **[使用 gvx 在 gVisor 与嵌套 Sandboxes 内运行 Docker-in-Docker](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**：为何 `apt-get install docker.io` 与嵌套 `runsc` 会在 `gVisor` 内受阻于五道内核屏障，以及 `gvx` 如何借助共享内存 futex 循环运行嵌套 `docker:dind`。
4. **[借助 gvx 为 AI Agent RL Rollouts 构建快速且隔离的 Docker 环境](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**：通过数百个并行的非特权 `docker:dind` 实例与 100 毫秒级的 copy-on-write `.ext4` volume 重置，扩展 `SWE-bench` 与 agent 强化学习 rollouts 的规模。
