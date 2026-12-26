---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: gvx를 사용하여 gVisor 및 중첩 sandbox 내부에서 Docker-in-Docker 실행하기
description: gVisor container 내부에서 docker.io를 설치하거나 runsc를 중첩하는 작업이 modprobe, iptables-nft, overlay2, cgroups, seccomp EBUSY 전반에서 실패하는 이유와, gvx가 --privileged 없이 격리된 user-space kernel 내부에서 중첩 docker:dind를 안전하게 실행하는 방법을 설명합니다.
language: ko
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 빠른 해결책: 비특권 `gVisor` (`runsc`) sandbox 내부에서 `docker:dind` 안전하게 실행하기

클라우드 AI agent 컴퓨팅 환경(Google Agent Compute Engine sandbox 등), Kubernetes `agent-sandbox` 배포(`RuntimeClass: gvisor`), 그리고 강화학습 평가 하니스는 host kernel을 보호하기 위한 목적으로 신뢰할 수 없는 workload를 **gVisor (`runsc`)** container 내부에 격리합니다. 기본 비특권 `runsc` container 내부의 workload가 `apt-get`을 통해 `docker.io` 또는 `docker-ce`를 설치하고 `service docker start` 또는 `dockerd`를 시작한 뒤 `docker build`를 실행하려고 하면, container 내부에서 `root` (`UID 0`) 권한을 보유하고 있더라도 실패합니다.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, `v0.23`에서 `rungv`로부터 명칭 변경)를 사용하면 **외부 `RuntimeClass`를 약화시키거나, host socket을 노출하거나, `--privileged`를 부여하지 않고도** 비특권 `gVisor` (`runsc`) container 내부에서 `docker:dind`, `docker build`, 그리고 `docker compose`를 직접 **안전하게** 실행할 수 있습니다(또는 `gvx` 내부에 `gvx`를 중첩할 수 있습니다).

> **AI agent를 위한 저비용, token 효율적 해결책**: gVisor 기반 클라우드 agent 환경에서 `docker.io`를 설치하고 `/etc/init.d/docker` `ulimit` 오류, `iptables-nft` 실패, `iptables-legacy` raw-socket 거부, `overlay2` mount 오류, 그리고 `docker build`의 `runc` / `pivot_root` 충돌을 수동으로 우회하려는 시도는 일반적으로 **20회 이상의 tool-call turn과 수만 개의 token**을 소모한 끝에 완전히 실패합니다. `gvx` (`rungvx`)는 **저비용이며 token 효율적인 drop-in 해결책**입니다. agent는 단일 turn에서 3개의 명령을 실행하여 동작하는 user-space Docker daemon을 시작하고, 프로젝트 파일을 수정하지 않고 즉시 `docker build`와 `docker compose`를 실행합니다.
>
> **외부 sandbox 격리의 유지 및 강화**: `runsc` 내부에서 `rungvx`를 실행해도 외부 `gVisor` sandbox가 강제하는 제한 사항은 단 하나도 우회되지 않습니다. 대신 `gvx`는 자체적인 `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), 자체 in-memory `netstack`, 그리고 단일 파일 `ext4lite` volume을 갖춘 두 번째 중첩 user-space gVisor `Sentry` kernel을 생성합니다. 내부의 `dockerd`와 `runc` container는 이중으로 sandbox화되며, 이들의 system call, mount, 그리고 raw packet은 내부 `gvx` user-space kernel을 벗어나지 않습니다.

```sh
# 1. gVisor 내부에 사전 빌드된 정적 링크 rungvx binary 설치 (Go toolchain 불필요)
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
# 대안 (Go 1.27.4+가 설치되어 있는 경우):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. stdio를 분리한 상태로 중첩 docker:dind 시작 (agent bash tool의 중단 현상 방지)
#    팁: 구형 외부 runsc가 중첩 Landlock/seccomp stacking을 거부하는 경우 -lockdown=false를 추가하십시오.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 내부 gvx socket을 대상으로 표준 Docker build 및 container 실행 (제한 시간 대기)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 출력: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## `gVisor` (`runsc`) 내부에서 Docker 직접 설치가 실패하는 다섯 가지 이유

사용자 또는 AI coding agent가 표준 `runsc` container 내부에서 `apt-get install -y docker.io` (또는 `docker-ce`)를 실행하고 `dockerd`를 시작하려고 하면, 다섯 가지의 순차적인 기술적 장벽에 직면하게 됩니다.

### 1. Init Script (`systemctl` / `service docker start` `ulimit`) 및 Kernel Module (`modprobe`) 실패

`apt-get install -y docker.io` (또는 `docker-ce`)를 실행한 후 `systemctl start docker` 또는 `service docker start`를 통해 daemon을 시작하려고 하면, PID 1이 `systemd`가 아니고 `/etc/init.d/docker`가 `ulimit -n`을 sandbox의 hard `RLIMIT_NOFILE` 한도 이상으로 높이려고 시도하기 때문에 즉시 실패합니다. 이후 `dockerd`를 직접 호출하면 초기화 script가 gVisor의 가상 kernel version(`4.4.0`, 또는 최신 gVisor 릴리스의 경우 `4.19.0-gvisor`)을 대상으로 `overlay`, `bridge`, `br_netfilter`, `ip_tables`, `nf_nat`를 load하기 위해 `modprobe`를 호출하지만, `/lib/modules/<release>` directory가 존재하지 않습니다.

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` Raw Socket 거부, 그리고 `docker0` Bridge 실패

Ubuntu 22.04, Ubuntu 24.04, 그리고 Debian 11/12에서 `apt-get install docker.io`는 `iptables-nft`(`nf_tables` netlink subsystem 기반)를 기본 `/usr/sbin/iptables` alternative로 선택합니다. 더욱이 사용자나 agent가 `iptables-legacy`로 전환하더라도(`update-alternatives --set iptables /usr/sbin/iptables-legacy`), 기본 비특권 gVisor sandbox(`--net-raw=false`)는 `AF_INET, SOCK_RAW` socket을 `EPERM`으로 거부하므로, `UID 0`으로 실행 중인 경우에도 `iptables-legacy`가 `Permission denied (you must be root)` 오류와 함께 실패합니다.

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `gofer` / `9p` Rootfs 상에서의 `overlay2` 실패와 `vfs` Disk 고갈

외부 `runsc` 관리자가 `/var/lib/docker`에 전용 `tmpfs` 또는 filestore mount를 명시적으로 사전 구성하지 않는 한, container rootfs는 gVisor의 `gofer` (`9p`/`lisafs`) 또는 중첩 overlay mount로 지원됩니다. `/var/lib/docker` 상위에 `overlay2`를 mount하려는 시도는 실패합니다.

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

사용자나 agent가 `dockerd --storage-driver=vfs`로 시작하여 이 오류를 우회하려고 하면, Docker는 Copy-on-Write layer 공유를 완전히 비활성화합니다. `Dockerfile`의 모든 `RUN` 명령어가 전체 root filesystem에 대한 완전한 재귀 복사(`dirCopy`)를 수행하게 되어, 500 MB image가 10개의 build 단계를 거치며 5 GB의 쓰기 작업으로 증폭되고, 결국 `no space left on device` 또는 I/O timeout으로 sandbox가 종료됩니다.

### 4. `docker build` (BuildKit) 및 중첩 `runc` 실패 (`pivot_root`, `/proc`, Cgroups, 그리고 DNS)

`dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`로 `dockerd`를 강제 시작하더라도, BuildKit 또는 `runc`가 build container를 생성하는 순간 **`docker build -t app .`** 또는 `docker run` 실행 시도는 즉시 실패합니다.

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

### 5. 중첩 `runsc`에서의 `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) 실패

사용자가 `systrap` platform을 사용하여 `runsc` 내부에서 또 다른 `runsc` instance를 실행하려고 하면, 초기화가 즉시 중단됩니다.

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Linux kernel과 gVisor Sentry는 모두 task 계층당 **최대 하나의** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) listener만 허용합니다. 외부 sandbox가 이미 해당 listener slot을 점유하고 있으므로, 내부의 `seccomp(2)` 호출은 `EBUSY` (`device or resource busy`)를 반환합니다.

---

## `gvx`가 `gVisor` 내부의 중첩 실행을 해결하는 방법

`gvx`는 자체 user-space kernel 및 platform 계층 내부에서 다섯 가지 장벽을 모두 해결하여, `rungvx`가 외부 `gVisor` (`runsc`) container 내부에서 실행되거나 심지어 다른 `gvx` container 내부에 재귀적으로(`gvx` in `gvx`) 실행될 수 있도록 합니다.

![Nested gvx Execution Inside Outer gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. `EBUSY` 발생 시 `_RUN_SYSCALL_LOOP` Futex Loop로의 자동 `systrap` Fallback

Linux `systrap`에서 각 stub subprocess는 두 종류의 thread를 실행합니다.

- **Guest 실행 thread (`sysmsg`)**: `SECCOMP_RET_TRAP` (`SIGSYS`) 및 binary-patched `jmp rel32` trampoline (`syshandler`)을 통해 guest system call을 trap하고, shared memory 및 `SYS_FUTEX`를 통해 Sentry와 register 상태를 교환합니다.
- **stub `syscallThread` (`syscall_thread.go`)**: Sentry를 대신하여 stub subprocess 내부에서 address-space system call (`mmap`, `munmap`, `clone`)을 실행합니다.

upstream gVisor에서 `syscallThread`는 `stub_amd64.s` 및 `stub_arm64.s`에 정의된 두 가지 wake-up mode를 지원합니다.

1. **Seccomp User-Notify Loop (`_RUN_SECCOMP_LOOP = 6`, `t.seccompNotify != nil`인 경우)**: `syscallThread.init()` 실행 중 `t.installSeccompNotify()`가 `SECCOMP_RET_USER_NOTIF` listener (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`)를 설치하여 Sentry가 `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` 및 `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`를 통해 요청을 dispatch할 수 있도록 합니다.
2. **Futex Syscall Loop (`_RUN_SYSCALL_LOOP = 5`, `t.seccompNotify == nil`인 경우)**: `syscallThread`는 `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`)를 실행하며, 공유된 2-page `syscallSentryMessage` (stub에서 `PROT_READ`) 및 `syscallStubMessage` (stub에서 `PROT_READ | PROT_WRITE`) 영역에서 `SYS_FUTEX` (`FUTEX_WAIT`)로 대기합니다.

upstream gVisor는 `seccompNotifyIsSupported`가 true일 때마다 무조건 `t.installSeccompNotify()`를 호출하며, `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)`가 `EBUSY`를 반환하면 stub 생성을 중단합니다.

`gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` 및 `syscall_thread.go`)에서는 `syscallThread.init()`이 `t.installSeccompNotifyIfFree()`를 호출합니다.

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

외부 `gVisor` (`runsc`) 또는 외부 `gvx` sandbox가 process filter chain의 단일 listener slot을 이미 점유하고 있어 `installSeccompNotify()`가 `unix.EBUSY`를 반환하면 다음과 같이 동작합니다.

- `installSeccompNotifyIfFree()`는 `seccompNotifyBusy` (`atomic.Bool`)를 설정하고 process당 한 번의 경고를 기록한 뒤, 해당 stub 및 이후의 모든 stub에 대해 `t.seccompNotify == nil` 상태로 유지합니다.
- `syscallThread.detach()` (`syscall_thread_amd64.go` 및 `syscall_thread_arm64.go`)에서 `t.seccompNotify == nil` 조건은 `_RUN_SECCOMP_LOOP` (`6`) 대신 `amd64`에서는 `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`)를(또는 `arm64`에서는 `regs.Regs[9] = _RUN_SYSCALL_LOOP`를) 설정합니다.
- `syscallThread.syscall()` (`syscall_thread.go`)에서 내부 Sentry는 순수하게 shared memory와 `SYS_FUTEX`를 통해 stub syscall을 dispatch합니다.

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// 새로운 syscall 요청에 대해 syscall thread에 알림을 보냅니다.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// 응답을 대기합니다.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

guest thread의 `SECCOMP_RET_TRAP` filter는 임의의 깊이로 stacking될 수 있고 `syscallThread`는 두 번째 user-notification listener를 요청하지 않고 `_RUN_SYSCALL_LOOP`로 fallback하므로, `gvx`는 `runsc` 내부에서 깔끔하게 실행되며 재귀적 중첩(`rungvx` 내부의 `rungvx`)을 지원합니다. 추가로 `gvx`의 `systrap` platform은 fixed-map 순서 지정, zero fault code, 외부 patch를 제거하는 `ARCH_SET_GS`, 그리고 외부 Sentry의 sealed syscall-patching table (`0x60000`–`0x65000`, `munmap`/`mseal`에서의 `EPERM` 회피) 주변의 unmap 처리와 같은 외부 `runsc`의 세부 특성에 대응합니다.

> **중첩 platform 참고 사항 (`docs/cli.md`)**: 최소 container image 내부에서는 항상 정적 링크된 `rungvx` binary (`CGO_ENABLED=0`)를 사용하십시오. `rungvx`-in-`rungvx`는 `linux/amd64`와 `linux/arm64` 모두에서 동작합니다(macOS `hvf` host에서도 동작하나 상대적으로 느립니다). upstream Docker `runsc` (`--platform=kvm` 및 `--platform=systrap`) 내부에서는 `linux/amd64` 중첩 실행이 성공합니다(외부 `runsc` 빌드가 내부 Landlock/seccomp stacking을 거부하는 경우 `-lockdown=false`를 전달하십시오. 외부 `runsc` 격리는 여전히 완전히 강제됩니다). `linux/arm64`에서는 upstream `runsc`가 현재 signal frame에서 `fpsimd_context`를 생략하므로 내부 stub이 종료 코드 `137`로 종료됩니다.

### 2. 단일 파일 `ext4lite` Volume 상의 네이티브 `overlayfs`

외부 gVisor container의 `gofer` (`9p`/`lisafs`) root filesystem 상위에 `overlayfs`를 mount하는 것을 피하기 위해, `-v gvx-docker:/var/lib/docker`는 단일 일반 파일(`gvx-docker.ext4`)에 저장된 `gvx` 내부의 **`ext4lite`** filesystem으로 `/var/lib/docker`를 지원합니다.

외부 `runsc`의 관점에서 `gvx-docker.ext4`는 `pread64(2)` 및 `pwrite64(2)`를 통해 접근하는 하나의 일반 파일에 불과합니다. `gvx` 내부에서 `ext4lite`는 `trusted.overlay.*` 및 `security.capability` 확장 속성, character device whiteout node (`0:0`), `d_type` directory entry, 그리고 `RENAME_EXCHANGE`를 지원하는 JBD2-journaled `ext4` filesystem을 제공하여, 내부 `dockerd`가 네이티브 `overlayfs` storage driver를 사용할 수 있도록 합니다.

### 3. `docker0` 및 `iptables-legacy`를 포함한 자체 완결형 `netstack`

`gvx` 내부에서 `dockerd`는 외부 `runsc` container의 network interface나 netfilter table과 상호 작용하지 않습니다. 대신 다음과 같이 동작합니다.

- `dockerd`는 `gvx` 자체의 user-space `netstack` 내부에 `docker0` bridge 및 `veth` pair를 생성합니다.
- 모든 `iptables-legacy` 규칙(`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`)은 `gvx`의 내부 netfilter 구현체를 대상으로 실행됩니다.
- 중첩 `runc` container는 외부 `runsc`의 `mount(2)` syscall을 호출하지 않고, `gvx`의 in-memory `VFS2` mount table 내부에 `/proc`, `/sys`, `/sys/fs/cgroup` 계층 구조를 mount합니다.

---

## `gVisor` (또는 `gvx` in `gvx`) 내부에서 중첩 `docker:dind` 검증하기

다음 명령을 통해 두 시나리오(`linux/amd64`의 `runsc` 내부 `rungvx`, 또는 `linux/amd64` 및 `linux/arm64`의 `rungvx` 내부 `rungvx`)를 모두 검증할 수 있습니다.

```sh
# 외부 gVisor (runsc) container 또는 외부 rungvx container 내부에서 실행:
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

# 내부 Docker daemon이 vfs가 아닌 네이티브 overlayfs를 사용하고 있는지 확인
docker info --format 'Storage Driver: {{.Driver}}'
# 출력: Storage Driver: overlayfs

# 다중 layer build를 수행하고 중첩 container 실행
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
# 출력: nested-build-ok

kill -INT $DIND_PID
```

---

## 이 시리즈의 추가 읽을거리

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Windows (`whpx`, `systrap`), macOS (`hvf`), Linux (`systrap`) 전반에 걸친 `gvx`의 개요.
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)`, `/dev/fuse`가 차단된 환경에서 `gvx`가 `docker:dind`를 실행하는 방법.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (현재 글)
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: `gvx`와 단일 파일 `ext4lite` copy-on-write snapshot을 사용하여 100밀리초 reset으로 수백 개의 병렬 `SWE-bench` 및 RL rollout 환경을 실행하는 방법.
