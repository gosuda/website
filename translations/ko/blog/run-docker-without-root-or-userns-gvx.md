---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Root 또는 User Namespace 없이 Docker, docker build 및 docker compose 실행하기
description: root, sudo, unshare(CLONE_NEWUSER), mount(2) 및 /dev/fuse가 차단된 환경에서 비특권 사용자로 격리된 gVisor user-space sandbox 내부에서 완전한 Docker Engine(dockerd, BuildKit, overlayfs 및 docker compose)을 안전하게 실행하는 방법을 설명합니다.
language: ko
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## 빠른 해결 방법: 3단계로 구성하는 안전한 비특권 Docker

`root`, `sudo`, user namespace(`unshare(CLONE_NEWUSER)`), `mount(2)` 및 `/dev/fuse`가 차단된 폐쇄적 Linux container, CI runner, Kubernetes Pod 또는 AI coding agent sandbox(예: cloud agent compute 환경)에서 작업하는 경우, **[gvx](https://github.com/gfire-sigs/gvx)**(`v0.23`에서 `rungv`로부터 명칭이 변경된 `rungvx`)는 user space에서 완전한 `docker:dind` engine을 실행하기 위한 **안전하고 수고가 적으며 token 효율적인 해결책**입니다.

> **AI Coding Agent를 위한 저부하, 고효율 Token 해결책**: 자율 coding agent가 `Cannot connect to the Docker daemon` 오류에 직면했을 때 제한된 container 내부에서 `docker.io`, `podman` 또는 `rootlesskit`을 설치하고 patch하려 시도하면, 일반적으로 `systemctl`, `ulimit`, `iptables`, `unshare` 및 `runc` 오류를 반복적으로 순환하며 **15회에서 30회의 tool-call turn과 수만 개의 context token을 낭비**하게 되며, 결국 실패하거나 `Dockerfile`을 수동으로 재작성하는 방식으로 후퇴하게 됩니다. `gvx`(`rungvx`)를 사용하면 agent가 **단일 turn에서 하나의 결정론적 3단계 bootstrap을 실행**하고 즉시 표준 `docker build`, `docker run` 및 `docker compose` 명령을 변경 없이 실행할 수 있습니다.
>
> **`gvx`가 설계상 안전한 이유(권한 상승 우회 수단이 아님)**: host의 `/var/run/docker.sock`을 mount하거나 `docker run --privileged`를 실행하는 것(이는 host kernel에 대해 root와 동등한 제어권을 부여합니다)과 달리, `gvx`는 어떠한 host 보안 정책(`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor 또는 비특권 UID 제한)도 우회하거나 약화시키지 않습니다. 대신 `rungvx`는 자체 host process를 잠그고(Landlock + `PR_SET_NO_NEW_PRIVS` + 엄격한 BPF `seccomp` allowlist), Google의 memory-safe한 **gVisor(`Sentry`)** user-space kernel 내부에서 `dockerd`를 실행합니다. 모든 guest `UID 0` capability, `overlayfs` mount(`ext4lite`) 및 `iptables` 규칙은 sandbox process 내부에 엄격히 격리된 상태로 유지됩니다.

```sh
# 1. user space에 사전 빌드된 정적 rungvx binary 설치(OS/arch 자동 감지, Go toolchain 불필요)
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

# 선택 사항: GitHub CLI(gh)가 설치된 경우 SLSA provenance 검증, 또는 Go 1.27.4+ 환경에서 source로부터 설치:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. stdio를 분리한 상태로 gvx 내부에서 docker:dind 시작(agent bash tool 정지 방지)
#    ~/.gvx/docker.sock(권한 mode 0600)을 guest port 2375로 전달하고
#    container port를 127.0.0.1에 동적으로 게시(--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 표준 Docker CLI와 Docker Compose가 user-space socket을 가리키도록 설정(제한 시간 대기)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 출력: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## 제한된 Sandbox에서 표준 Rootless 도구가 실패하는 이유

엔지니어 또는 자율 coding agent가 강화된 container나 multi-tenant runner 내부에서 `docker build`, `docker run` 또는 `docker compose`를 실행해야 할 때, 표준 우회 방법들은 다섯 가지 서로 다른 kernel 장벽에서 실패합니다.

### 1. Host Docker Daemon Socket 부재(`systemctl` 및 `service docker start` 역시 실패)

host의 `/var/run/docker.sock`이 환경 내부에 mount되어 있지 않으면 `docker ps` 또는 `docker build` 실행은 즉시 실패하며, `systemctl` 또는 `service docker start`를 통해 `docker.io`를 시작하려는 시도 또한 PID 1이 `systemd`가 아니고 `/etc/init.d/docker`가 container의 hard `ulimit -n` 상한에 도달하기 때문에 실패합니다.

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS`로 인한 `sudo` 및 Setuid Helper 차단

강화된 container(Kubernetes의 `securityContext.allowPrivilegeEscalation: false`, Docker의 `--security-opt=no-new-privileges` 또는 `exebox`/`bwrap` sandbox)는 process tree에 Linux `PR_SET_NO_NEW_PRIVS` bit를 설정합니다. 따라서 `sudo`나 setuid binary(`newuidmap`, `newgidmap`, `fusermount3`)를 통한 권한 상승 시도는 실패합니다.

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp 및 Sysctl 정책으로 인한 `unshare(CLONE_NEWUSER)` 차단

"rootless"로 홍보되는 도구들(`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) 역시 여전히 Linux **user namespace**(`CLONE_NEWUSER`)에 의존합니다. 이러한 도구들은 다음과 같은 경우에 실패합니다.

- 외부 container의 기본 seccomp profile이 `unshare(2)` 또는 `clone(CLONE_NEWUSER)`를 차단하는 경우.
- Ubuntu 24.04+에서 `kernel.apparmor_restrict_unprivileged_userns = 1`이 활성화된 경우.
- Debian 또는 RHEL node에서 `kernel.unprivileged_userns_clone = 0` 또는 `user.max_user_namespaces = 0`으로 설정된 경우.
- `PR_SET_NO_NEW_PRIVS`가 활성화되어 있어 `newuidmap`이 `/proc/self/uid_map`에 기록할 수 없는 경우.

그 결과 다음과 같은 오류가 발생합니다.

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. Host `CAP_SYS_ADMIN` 없이 `docker build` 중 `mount(2)` 및 `pivot_root(2)` 차단

설령 환경이 `CLONE_NEWUSER`를 허용하거나 `dockerd`를 `--iptables=false --bridge=none --storage-driver=vfs` 옵션으로 강제 시작하더라도, 중첩된 mount namespace 내부에서 새로운 `/proc`을 mount하거나 `pivot_root(2)`를 호출하는 것이 차단되므로 `docker build` 실행은 첫 번째 `RUN` 명령에서 실패합니다.

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. `/dev/fuse` 누락으로 인한 `fuse-overlayfs` 실패

kernel `overlayfs`를 mount할 수 없는 rootless container engine은 `fuse-overlayfs`로 후퇴합니다. 그러나 `/dev/fuse` 장치 passthrough가 없는 최소형 container 또는 Kubernetes pod에서는 `fuse-overlayfs`가 즉시 실패합니다.

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## `gvx`가 완전한 User Space에서 `docker:dind`를 실행하는 방식

`gvx`는 host Linux kernel에 namespace 생성, filesystem mount 또는 network interface 구성을 요청하지 않기 때문에 다섯 가지 kernel 장벽을 모두 회피합니다. 대신 `rungvx`는 하나의 일반 비특권 process 내부에서 내장 user-space Linux kernel(gVisor `Sentry`)과 user-space network stack(`netstack`)을 실행합니다.

![gvx를 활용한 비특권 Docker-in-Docker 실행](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. In-Memory Namespace 및 Mount Table(`VFS2`)

`dockerd`, `containerd` 및 `runc`가 `rungvx` 내부에서 실행되면, `systrap`은 이들의 system call을 가로채어 host kernel이 아닌 process 내부의 `Sentry` kernel로 전달합니다.

- host의 `rungvx` process가 사용자의 비특권 host UID 하에서 실행되는 동안, `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` 및 `mount(2)`는 Sentry의 in-memory task 계층 구조와 `VFS2` mount table(`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) 상에서 동작합니다.

### 2. 단일 파일 `ext4lite` Volume 상의 기본 `overlayfs`

`-v gvx-docker:/var/lib/docker`(또는 `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`)를 전달하면, `gvx`는 내장 **`ext4lite`** filesystem을 `/var/lib/docker`에 mount합니다.

`ext4lite`는 단일 host 파일(`gvx-docker.ext4`) 내부에 `trusted.overlay.*` extended attribute, character whiteout 장치(`0:0`), `d_type`, `RENAME_EXCHANGE` 및 online hole punching(`FITRIM`)을 지원하는 JBD2-journaled `ext4` filesystem을 구현하므로, `dockerd`는 guest 내부에서 자체 기본 **`overlayfs`** storage driver를 사용합니다. 다단계 `docker build` 작업은 `/dev/fuse` 없이, 그리고 Docker의 `vfs` fallback driver에서 발생하는 disk 공간 급증 없이 Copy-on-Write layer를 공유합니다. 사용자는 언제든지 `rungvx volume compact gvx-docker` 또는 `rungvx volume rm gvx-docker` 명령으로 미사용 공간을 회수하거나 engine 상태를 초기화할 수 있습니다.

### 3. User-Space `docker0` Bridge, `iptables-legacy` 및 `--auto-publish`

`gvx` 내부에서 `docker:dind`가 시작되면 다음과 같이 동작합니다.

- guest `dockerd`는 `docker0` bridge(`172.17.0.1/16`)를 생성하고, 중첩된 container용 가상 `veth` 쌍을 연결하며, `gvx`의 user-space `netstack` 내부에서 `addrtype` 및 `conntrack` match를 포함한 `NAT`(`DOCKER`, `POSTROUTING`) 및 `FILTER` chain을 프로그래밍합니다.
- `-p unix:~/.gvx/docker.sock:2375`를 전달하면 소유자 전용 host Unix domain socket(권한 mode `0600`)을 bind하고 연결을 sandbox 내부 `dockerd`의 port `2375`로 직접 전달합니다.
- `--auto-publish`를 전달하면 host lockdown 상태에서 각 `docker run -p` 및 `docker compose` port를 host의 `127.0.0.1:<port>`에 동적으로 bind합니다(port `2375`는 비공개로 유지됩니다). 부팅 이후 추가 loopback bind를 전혀 원하지 않는 경우, `--auto-publish`를 생략하고 `-p 127.0.0.1:9000-9019:9000-9019`와 같이 정적 port 범위를 사전에 선언할 수 있습니다. 기업용 TLS 검사 proxy 환경에서는 `dockerd`가 host root CA를 신뢰하도록 `--host-ca-certs`를 추가합니다.

---

## 기존 Container 도구와의 비교

| 기능 / 제약 조건 | 표준 Docker(`dockerd`) | Rootless Docker / Podman | Kaniko / Buildah(비특권) | `gvx`(`rungvx` + `docker:dind`) |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------ | :---------------------------------- |
| **Host `root` 또는 `sudo` 필요 여부** | 예 | 아니오 | 아니오 | **아니오** |
| **`PR_SET_NO_NEW_PRIVS=1` 환경 동작 여부** | 아니오 | 아니오(`newuidmap` 실패) | 부분적 | **예** |
| **`unshare(CLONE_NEWUSER)` 차단 시(`EPERM`) 동작 여부** | 해당 없음 | 아니오 | Buildah: 아니오 / Kaniko: 예 | **예** |
| **`/dev/fuse` 없이 동작 여부** | 예(kernel `overlay2` 사용) | 느린 `vfs` 복사를 통해서만 가능 | 예 | **예(`ext4lite` 상의 `overlayfs`)** |
| **`docker build`(BuildKit) 지원** | 예 | 예(`userns` 허용 시) | Image 빌드 전용(runtime 없음) | **예** |
| **`docker run` 및 `docker compose up` 지원** | 예 | 예(`userns` 허용 시) | **아니오** | **예** |
| **Linux VM 없이 Windows 및 macOS에서 실행 가능 여부** | 아니오(WSL2 / VM 필요) | 아니오(Linux VM 필요) | 아니오 | **예(`whpx`, `hvf`, `systrap`)** |

---

## Linux에서의 정확한 Host Kernel 요구 사항

`gvx`는 어떠한 상승된 capability(`CapEff: 0000000000000000`)나 user namespace도 요구하지 않으며, `linux/amd64` 및 `linux/arm64`에서 4 KiB 및 16 KiB host page를 모두 지원합니다. Linux host에서 `rungvx`는 다음 세 가지 표준 비특권 kernel primitive에만 의존합니다.

1. **초기화 중 자체 자식 thread에 대한 1회성 `ptrace(PTRACE_ATTACH)`**: `systrap`은 시작 시 로컬 stub helper thread를 생성하고, 공유 memory context를 초기화하기 위해 해당 thread에 attach한 뒤 detach합니다. 만약 host가 `kernel.yama.ptrace_scope = 3`(시스템 전체의 모든 `ptrace`를 비활성화함)을 설정하거나 외부 seccomp filter에서 `ptrace`를 차단하는 경우, `systrap` 초기화를 완료할 수 없습니다. (Ubuntu 및 Debian의 기본값인 `yama.ptrace_scope = 1` 환경에서는 부모-자식 간 tracing이 허용되므로 `gvx`가 정상적으로 동작합니다.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: container stub thread로부터의 guest system call을 trap하는 데 사용됩니다. [본 시리즈의 3편](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)에서 다루는 바와 같이, `gvx`는 `SECCOMP_FILTER_FLAG_NEW_LISTENER`를 사용할 수 있는 경우와 중첩된 sandbox 내부에서 `EBUSY`를 반환하는 경우 모두에서 동작합니다.
3. **`mmap(..., PROT_EXEC, ...)`**: guest ELF segment와 `systrap` 공유 memory trampoline을 mapping하는 데 사용됩니다.

---

## End-to-End 예제: Root 없이 Multi-Container 앱 빌드 및 테스트하기

다음 script는 비특권 사용자 session 내부에서 완전한 `docker build`와 두 개의 container로 구성된 통합 테스트(`redis` + 애플리케이션 container)를 실행합니다.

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

# ext4lite 상의 overlayfs를 사용하여 image 빌드
docker build -t demo-ping:latest .

# bridge network 생성, Redis 시작 및 container 간 연결성 검증
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# 출력: PONG

# workload container 정리 및 sandbox 중지
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## 본 시리즈의 추가 읽을거리

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: `gvx`의 architecture 개요, cross-platform 실행 engine(`whpx`, `hvf`, `systrap`), `VFS2`(`erofs`, `ext4lite`, `hostfs`, `rpcfs`) 및 `netstack`을 다룹니다.
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (현재 글)
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `gvx`가 `gVisor`(`runsc`) 내부에서 `modprobe`, `iptables-nft`, `gofer` 상의 `overlay2` 및 중첩된 `SECCOMP_FILTER_FLAG_NEW_LISTENER`(`EBUSY`) 문제를 해결하는 방식을 설명합니다.
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: 100밀리초 수준의 copy-on-write `.ext4` volume 초기화를 통해 병렬 `SWE-bench` 및 RL rollout 환경을 확장하는 방법을 다룹니다.
