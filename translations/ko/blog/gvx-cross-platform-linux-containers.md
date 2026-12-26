---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: 단일 비특권 프로세스에서의 Linux 컨테이너, Docker 및 Kubernetes 실행'
description: gVisor user-space kernel을 기반으로 구축되어 Windows, macOS, Linux 및 Android 전반의 단일 비특권 프로세스에서 Linux 컨테이너, Docker-in-Docker 및 다중 노드 HA Kubernetes를 안전하게 실행하는 보안 강화 크로스 플랫폼 컨테이너 런타임인 gvx(rungvx CLI 및 Go SDK)에 대한 기술적 개요이다.
language: ko
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 서론: Root 및 Host Daemon 없는 보안 강화 컨테이너

개발 머신, CI runner 또는 multi-tenant cloud node 내부에서 Linux 컨테이너, `docker build` 또는 Kubernetes를 실행하는 작업은 통상적으로 불편한 보안상 상충 관계를 수반한다.

- **Linux**에서 표준 OCI 런타임(`runc`, `crun`, `runsc`)은 `root` 권한, host `/var/run/docker.sock` 노출, `--privileged`(`CAP_SYS_ADMIN`), 또는 host kernel 공격 표면을 확장하는 user namespace(`unshare(CLONE_NEWUSER)`) 중 하나를 요구한다.
- **Windows** 및 **macOS**에서 컨테이너 엔진(`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`)은 WSL2, Hyper-V 또는 `Virtualization.framework` 내부에 완전한 Linux virtual machine kernel을 부팅하고 해당 VM 내부에 상주형 background daemon을 실행한다.

**[gvx](https://github.com/gfire-sigs/gvx)**(`rungvx` CLI 및 `z.gfire.dev/gvx/pkg/gvx` Go SDK)는 **안전한 zero-privilege 대안**을 제공한다. 주간 upstream 릴리스 대비 `< 5.0%`의 감사를 거친 diff만을 유지하며 Google의 **gVisor** user-space Linux kernel(`Sentry`) 및 user-space network stack(`netstack`)의 upstream 추적 가능 fork로 구축된 `gvx`는 Windows, macOS, Linux 및 Android에서 수정되지 않은 `linux/amd64` 및 `linux/arm64` ELF64 바이너리와 OCI 컨테이너를 **단일의 비특권 자기 잠금 host 프로세스** 내부에서 직접 실행한다.

> **보안 보장(3중 심층 방어)**: `gvx`는 host OS의 보안 경계를 절대 약화시키지 않으며, kernel driver를 설치하지 않고, host 상에서 `root`, `sudo`, `--privileged` 또는 `CLONE_NEWUSER`를 결코 요구하지 않는다. 단일 guest 명령어를 실행하기 전에 `gvx`는 Windows Untrusted/Restricted Token 및 Job Object, macOS Seatbelt(`deny default`), 또는 Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`를 사용하여 자체 host 프로세스를 잠근다. 모든 guest system call, 가상 `UID 0` 권한, mount(`VFS2`) 및 network table(`netstack`)은 메모리 안전한 Go `Sentry` kernel 내부에 엄격히 격리된다.

| 런타임                    | Host OS                                                            |        Cold Start | 메모리 점유량 | 관리자 또는 `sudo` 필요 여부 | Background VM Daemon | 직접 OCI 이미지 실행 |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :--------------------- | :------------------- | :------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) 및 macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | 아니오                     | 아니오                   | 예                  |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-in 전용) |     `~2 to 50 ms` |        `~31 MiB` | 아니오                     | 아니오                   | 예                  |
| **WSL2 / Docker Desktop**  | Windows 및 macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | 예 (초기 설정)    | 예                  | Daemon 필요      |
| **QEMU (Full System)**     | Windows 및 macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | 아니오                     | 아니오                   | Disk Image 필요  |

Windows 또는 macOS에서는 어떠한 Linux VM kernel도 부팅되지 않는다. host에서 background daemon이 실행되지 않는다. host OS에서 `root`, `sudo`, user namespace(`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP` driver 또는 `CAP_NET_ADMIN` 권한이 요구되지 않는다. 이 비특권 프로세스 내부에서 `gvx`는 **Docker-in-Docker(`docker:dind`)**, `docker build`, `docker compose` 및 **다중 노드 High-Availability Kubernetes(내장 `etcd` 및 `Calico` CNI를 포함한 `k3s`)**를 실행한다.

---

## 컨테이너 생명주기와 3중 Host 잠금

모든 `gvx` sandbox는 단일 비특권 host 프로세스 내부에서 실행되며, 필요한 모든 host file descriptor와 socket을 사전 개방(pre-open)하고, `pkg/hostlockdown`을 통해 host OS 프로세스를 잠그며, in-process `Sentry` 실행 루프에 진입하는 3단계 생명주기를 강제한다.

![gvx 컨테이너 생명주기 및 Host 자기 잠금](/assets/images/gvx/gvx-lifecycle-lockdown.png)

첫 번째 guest 명령어로 제어권을 이전하기 전에 `gvx`는 캐시된 `.erofs` 이미지 layer descriptor, `.ext4` volume file descriptor, `/workspace` `*os.Root` handle, control/checkpoint descriptor(`-S`, `-checkpoint-dir`) 및 host network socket을 사전 개방한 뒤 `hostlockdown.Apply()`를 호출한다.

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: `SE_PRIVILEGE_REMOVED`와 함께 `AdjustTokenPrivileges`를 호출하여 권한을 그 자리에서 제거하고, 잠긴 `winMountBroker` 및 `winNetBroker` 보조 스레드를 시작하며, background sweeper를 통해 `NULL_SID` restricted thread token을 바인딩하고, **primary token 자체를 Untrusted 무결성 수준(`S-1-16-0`)으로 하향**하며, 프로세스를 `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` 및 `JOB_OBJECT_UILIMIT_ALL`이 설정된 익명 Job Object에 할당하고, `SetProcessMitigationPolicy`를 통해 `DisallowWin32kSystemCalls = 1`을 활성화한다.
2. **macOS XNU (`lockdown_darwin.go`)**: `GOMAXPROCS`를 고정하고, `RLIMIT_NPROC = 0`을 설정하며, `process-fork`, `process-exec*`, 바인딩되지 않은 `file-*` 열기 및 비인가 바인딩을 차단하는 `(version 1)(deny default)` 기반의 Seatbelt profile을 적용한다(명시적 mount 경로와 `--auto-publish` 또는 `--dynamic-ports`가 활성화된 경우의 `localhost:*` 바인딩만 허용한다).
3. **Linux 및 Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: 모든 스레드에 걸쳐 mount된 host 경로로 범위가 제한된 **Landlock ruleset(ABI v1–v5)**을 적용하고, `PR_SET_NO_NEW_PRIVS`를 설정하며, `execve`, `execveat`, `clone`, `openat` 및 `socket`에 대한 명시적 `EPERM` 규칙을 포함하는 Sentry BPF `seccomp` allowlist를 모든 스레드에 설치한다(`SECCOMP_FILTER_FLAG_TSYNC`). (Android의 경우 `pkg/hostlockdown`이 Zygote의 `seccomp` filter를 감지하여 Landlock을 생략하고 per-UID SELinux domain에 의존한다.)

---

## 크로스 플랫폼 Syscall 가로채기 및 4 KB Paging (`pkg/sentry/platform`)

Linux ELF64 바이너리는 `mmap(MAP_FIXED)` segment mapping에 대해 4 KB(`0x1000`) 메모리 page 단위를 가정한다. 그러나 Windows의 `VirtualAlloc` 및 `MapViewOfFile3`는 64 KB(`0x10000`) 정렬을 강제하며, Apple Silicon macOS(`darwin/arm64`), 16 KB Linux `arm64` kernel 및 Android 16은 16 KB(`0x4000`) host page를 사용한다. 나아가 각 OS는 Linux VM을 부팅하지 않고 Linux `SYSCALL`(`amd64`) 및 `SVC #0`(`arm64`) 명령어를 가로채기 위해 서로 다른 메커니즘을 요구한다.

`gvx`는 `pkg/sentry/platform.Context`를 구현하는 실행 backend 전반에서 두 문제를 모두 해결한다(`--backend=auto|whpx|hvf|systrap`으로 선택하며, `--platform linux/ARCH`는 OCI 이미지 아키텍처를 선택한다).

![gvx Platform Syscall 가로채기 및 4KB Paging 메커니즘](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows 하드웨어 엔진: `platform/whpx` (`WinHvPlatform.dll`)

`windows/amd64` 및 `windows/arm64`에서 `platform/whpx`(`hvf`와 `platform/hvcommon` 공유)는 guest OS kernel을 부팅하지 않고 `WHvCreatePartition`을 통해 경량 hypervisor partition을 생성한다.

- **64 KB 대 4 KB Paging 분리**: `whpx`는 `WHvMapGpaRange`를 통해 `pgalloc.MemoryFile`의 각 arena를 partition에 한 번만 등록한다. 이후의 `MapFile` 및 `Unmap` 호출은 partition 내부의 guest page table만 수정함으로써, Windows의 64 KB 할당 단위에도 불구하고 정확한 4 KB `R/W/X` 권한을 강제한다.
- **`CommPage`를 통한 Zero-API Register 교환**:
  - `amd64`에서 guest Ring-3 `SYSCALL`은 partition 내부의 Ring-0 `MSR_LSTAR` stub(`stubgen_x86.go`)로 진입하며, 이 stub은 fast-path syscall GPR(`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`)을 공유 4 KB `CommPage`에 기록(spill)하고 `HLT`를 실행하여 `WHvRunVirtualProcessor`에서 벗어난다.
  - `arm64`에서 guest EL0 `SVC #0`은 EL1 vector(`stubgen_a64.go`)로 진입하여 `X0..X8, SP_EL0, ELR_EL1, PSTATE`를 `CommPage`에 기록하고, 할당되지 않은 GPA 0번지에서 load를 수행하여 Sentry로의 memory exit를 유발한다.

### 2. macOS 하드웨어 엔진: `platform/hvf` (`Hypervisor.framework`)

Apple Silicon(`darwin/arm64`; Intel Mac은 지원되지 않음)에서 `platform/hvf`는 `Hypervisor.framework` vCPU(`hv_vm_create`, `hv_vcpu_run`) 내부에서 컨테이너 스레드를 실행한다.

- **16 KB 위에서의 2단계 4 KB MMU 주소 변환**: Stage-2(`hv_vm_map`)는 1 GiB memory-file chunk를 16 KB host page 단위로 `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC` 권한과 함께 Intermediate Physical Address(IPA) 공간에 한 번만 매핑한다. vCPU 내부에서 EL1 `bluepill` stub(`bluepill_arm64.go`)은 `TTBR0_EL1`에 대해 `TCR_EL1.TG0 = 0b00`(4 KB granule)을 구성하고, 정확한 `R-X` 또는 `RW-`(`UXN=1`) 권한을 지닌 4 KB Stage-1 page table entry를 채운다. ARM64 MMU는 Stage-1과 Stage-2 권한의 교집합을 강제하므로, 하드웨어는 정확한 4 KB 경계에서 permission fault를 trap한다.
- **Syscall Trap**: Guest EL0 `SVC #0`은 EL1 `VBAR_EL1`로 trap되어 register를 공유 4 KB `CommPage`에 기록하고 `HVC #0`을 실행하여 `hv_vcpu_run`에서 Go Sentry 스레드로 복귀한다.

### 3. Windows Opt-In User-Mode 엔진: `platform/systrap` (`winsystrap`)

하드웨어 가상화를 사용할 수 없는 경우(예: 중첩 cloud VM 내부), `winsystrap`은 `windows/amd64` 및 `windows/arm64`의 user mode에서 **신뢰할 수 있는** guest workload를 실행한다. Windows는 Linux `seccomp`에 상응하는 kernel syscall trap을 제공하지 않으므로, `--backend=systrap` 또는 `-allow-unconfined-systrap`으로 명시적으로 opt-in하지 않는 한 WHP가 부재할 경우 `--backend=auto`는 fail-closed로 동작한다.

- **하드웨어 `CR3` / `TTBR0_EL1` 격리**: Guest 스레드는 Low-Integrity token 및 Job Object로 격리되며, 생성된 1 KB 실행 파일(`stubimage_xplat.go`)로부터 부팅된 별도의 stub subprocess 내부에서 실행된다.
- **In-Place Binary Patching 및 `winSysmsg` IPC**: `amd64`에서 patcher(`patcher_amd64_xplat.go`)는 2바이트 `syscall`(`0f 05`) 명령어를 fast-path island로 향하는 5바이트 `jmp rel32` 점프(5바이트 공간을 확보할 수 없는 경우 `CC 90` breakpoint trap)로 대체한다. `arm64`에서는 `svc #0`이 island slot으로 향하는 `B` 분기 명령어로 패치된다. 해당 island는 register를 공유 `winSysmsg` page에 기록하고 `WaitOnAddress` 및 `WakeByAddressSingle`을 통해 Sentry와 동기화하며, 패치되지 않은 trap과 page fault는 Windows Debug Object(`WaitForDebugEventEx`)에서 정지한다.

### 4. Linux 및 Android User-Mode 엔진: `platform/systrap`

`linux/amd64`, `linux/arm64`(4 KiB 및 16 KiB host page 모두 지원, `subblock_xplat.go` 경유) 및 `android/arm64`(`gvx-android.aar` 내부에 `librungvx.so`로 패키징됨)에서 `systrap`은 `SECCOMP_RET_TRAP`(`SIGSYS`)을 통해 guest syscall을 trap하고 `syscall` 지점을 `SYS_FUTEX`로 동기화되는 shared-memory trampoline(`sysmsg`)으로 binary-patch하는 guest 스레드(`sysmsg`)를 실행하며, stub `syscallThread`(`syscall_thread.go`)는 `SECCOMP_RET_USER_NOTIF`(`_RUN_SECCOMP_LOOP`)를 통해 주소 공간 연산(`mmap`, `munmap`, `clone`)을 수행한다. 단일 `SECCOMP_FILTER_FLAG_NEW_LISTENER` 슬롯이 `EBUSY`를 반환하는 외부 `gVisor`(`runsc`) 또는 `rungvx` sandbox 내부에서 `gvx`가 실행될 때, `gvx`는 [본 시리즈의 제3부](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)에 상세히 설명된 바와 같이 `syscallThread`를 자동으로 shared-memory futex 루프(`_RUN_SYSCALL_LOOP`)로 전환한다.

---

## `gvx`가 Guest Linux System Call을 가상 하위 시스템 및 Host Handle에 매핑하는 방식

Platform 엔진이 guest `SYSCALL`(`amd64`) 또는 `SVC #0`(`arm64`) 명령어를 trap하여 4 KB 공유 page(`CommPage`, `sysmsg` 또는 `winSysmsg`)에 guest register를 기록하면, 제어권은 Go `Sentry` task goroutine(`pkg/sentry/kernel/task_syscall.go`)으로 복귀한다. `Task.doSyscall()`은 Linux system call을 하위 host OS kernel로 전달하는 대신, 원본 register 상태를 저장(`SyscallSaveOrig()`)하고, guest 내부의 모든 BPF `seccomp` filter 및 `ptrace` stop을 평가한 뒤, `linux.AMD64` 또는 `linux.ARM64`(`pkg/sentry/syscalls/linux/linux64.go`, 약 370개의 Linux system call 포함)를 통해 system call 번호를 네 개의 내부 도메인으로 분배한다.

![gvx가 Guest Linux Syscall을 하위 시스템 및 Host OS에 매핑하는 방식](/assets/images/gvx/gvx-syscall-mapping.png)

| Syscall 도메인                          | 대표적인 Guest Linux Syscall                                                                                         | 내부 `gvx` 하위 시스템 (`pkg/sentry`)                                                                                        | Host OS 경계 상호작용 (`hostlockdown` 이후)                                                                                                                                         |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Process, Namespace, Mount 및 Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, 가상 자격 증명, futex table 및 in-memory `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Zero host syscall** (100% in-memory Go 상태; host OS에서 완전히 비가시적)                                                                                                       |
| **B. Virtual Memory (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB VMA tree) 및 `pgalloc.MemoryFile`                                                                      | `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, 또는 stub `mmap`/`mprotect`를 통한 양방향 4 KB page-table 갱신                                                                            |
| **C. File 및 Storage (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` mount table router (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | 고정된 1개의 `.erofs` FD 또는 1개의 `.ext4` FD에 대한 양방향 `pread`/`pwrite`, `*os.Root` 상의 범위 제한 상대 경로 탐색, 또는 `gvx-ctrl/2` RPC                                                            |
| **D. Networking 및 Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Sandbox 내부 트래픽은 **zero host syscall** 사용; 외부 트래픽은 `net.Dial`/`net.Listen`(`-net=nat`, 선택적 `--nat-policy-file` 및 대역폭 상한) 또는 1개의 UDP socket(`-net=wg`)에 매핑 |

핸들러가 `(rval, ctrl, err)`를 반환하면 `Task.doSyscallInvoke()`는 모든 오류를 음수 Linux `errno`(`-ExtractErrno(err, sysno)`)로 변환하고, 반환 값을 공유 register page(`amd64`의 경우 `RAX`, `arm64`의 경우 `X0`)에 다시 기록한 뒤 guest 실행을 재개한다.

---

## Storage (`VFS2`), 이중 트랙 Networking (`netstack`) 및 Live Control

모든 guest 파일 및 네트워크 작업은 Go `Sentry` 내부에서 `VFS2` 파일 시스템과 두 개의 `pkg/netbackend` 트랙을 통해 처리된다.

![gvx VFS2 Storage 엔진 및 이중 트랙 Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Storage 엔진        | `gvx` 내 Mount 역할                                                      | Backing Host 리소스                  | 런타임 시 Host `openat` / `NtCreateFile` 호출 수 | Windows Defender (`WdFilter.sys`) 파일별 스캔 |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -----------------------------------------------: | -----------------------------------------------: |
| **`fsimpl/erofs`**    | 읽기 전용 OCI 이미지 하위 layer                                         | Layer당 단일 `<sha256>.erofs` 파일 |                                              `0` |                                              `0` |
| **`fsimpl/ext4lite`** | Named volume (`-v name:/path`), `-rootfs-volume`, `type=overlay` layer | Volume당 단일 `<name>.ext4` 파일   |                                              `0` |                                              `0` |
| **`fsimpl/hostfs`**   | Host bind mount (`-workspace`, `-v /host:/guest`, 단일 파일 mount)   | 고정된 `*os.Root` host handle          |                     캐시되지 않은 open당 `O(depth)` |                          Host 파일 close당 `1` |

### Docker, Kubernetes 및 패키지 관리자에게 `ext4lite`가 중요한 이유

수만 개의 컨테이너 파일을 Windows NTFS 또는 macOS APFS에 직접 추출하거나 기록하는 작업은 안티바이러스 minifilter 스캔(`WdFilter.sys`), 대소문자 구분 충돌 및 POSIX extended attribute 누락을 유발한다.

`pkg/sentry/fsimpl/ext4lite`는 사전 개방된 단일 host 파일(Windows의 `%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4`, macOS의 `~/Library/Application Support/gvx/volumes/<name>.ext4`, 또는 Linux 및 Android의 `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4`; `-volume-dir` 또는 `GVX_VOLUME_DIR`로 재정의 가능) 내부에 다음 기능을 갖춘 순수 Go `ext4` 파일 시스템을 구현한다.

- **4 KiB block 및 16 MiB 동적 block group(`meta_bg`, 최대 64 TiB)**: sparse-file 할당 지연 없이 동적으로 확장되며(Linux의 `fallocate`, macOS의 `fcntl(F_PREALLOCATE)`, Windows의 `FileAllocationInfo`), `size=` 증가 상한 및 `ephemeral` 스크래치 volume을 지원하고, 해제된 공간을 온라인으로 반납(`FITRIM`)하며, 정상 unmount 시 또는 `rungvx volume compact`를 통해 미사용 후미 group을 압축한다.
- **JBD2 ordered-mode journal(inode 8) 및 공유 잠금**: CRC-32 checksum 및 revoke block을 포함한 원자적 트랜잭션 커밋, `fsckLite` 복구, `cgroup2` `io.stat` / `/proc/diskstats` 카운터, 그리고 영구 root 파일 시스템(`-rootfs-volume`)뿐만 아니라 copy-on-write volume branching(`--mount type=overlay,src=base,upper=branch,dst=/path`)을 가능하게 하는 `LOCK_SH` 읽기 전용 잠금을 제공한다.
- **`overlayfs` 상위 layer 지원**: `trusted.overlay.*` 및 `security.capability` extended attribute, character device whiteout(`0:0`), `d_type` 디렉터리 엔트리 보고 및 `RENAME_EXCHANGE`를 구현한다.

### Live Control (`gvx-ctrl/2`), Checkpoint/Restore 및 확장 기능

최근의 `gvx` 릴리스는 잠금 안전 생명주기 도구를 통해 단일 프로세스 모델을 확장한다.

- **Live control (`gvx-ctrl/2`)**: 잠금 전에 `-S`/`--control-socket`(또는 `--name NAME --control`)을 바인딩하면 host 격리를 약화시키지 않고 `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, 실시간 `update`(메모리, CPU quota, PID, LAN 격리, NAT 대역폭, tunable 매개변수), `port` / `port-forward`, `unix-forward`, `net-policy` 및 클라이언트 제공 `mount serve`(`fsimpl/rpcfs`)가 가능해진다.
- **잠금 안전 Checkpoint 및 Restore**: `-checkpoint-dir` 및 `-S`를 사전 개방하면 `rungvx checkpoint`가 전체 guest 메모리, task 상태, mount 및 network namespace를 4파일 bundle(`manifest.json`, `state.img`, `pages.meta`, `pages.img`)로 스냅샷하고 `rungvx restore`를 통해 새로운 잠긴 프로세스에서 이를 재개할 수 있다.
- **Sandbox Extension SPI (`ext/` submodule)**: 핵심 `rungvx` 바이너리를 순수 Go(`CGO_ENABLED=0`)로 유지하면서 headless macOS GPU 렌더링(`-tags ext_gpu`로 빌드된 `ext/cmd/rungvx`, `gvx-gpu-renderer`를 통한 `-gpu=venus` 및 `-gpu=virgl` 지원)과 같은 컴파일 시점 opt-in 확장 기능을 허용한다. 컴파일된 빌드 옵션 및 확장 기능을 확인하려면 `rungvx version -V`를 실행한다.
- **SDK Storage, Networking 및 경량 릴리스 패키징 (`v0.25`–`v0.27`)**: 외부 `hostfs` 메타데이터 디렉터리(`WorkspaceMetaDir`, `Mount.MetaDir`), opt-in 방식의 격리된 네이티브 host symlink(`--mount ...,symlinks=contained`), embedder가 제공하는 L3 패킷 링크(`NetModeLink` / `Config.LinkConn`), 영구 `.erofs.id` 검증 캐싱을 갖춘 공유 `LayerCache` 인스턴스 및 미사용 메서드가 제거된 릴리스 빌드(`tools/slimlink`, 아카이브 크기 13%–14% 축소)를 지원한다.

---

## 실용적 Workload: Docker Engine, Kubernetes (`k3s` + `Calico`) 및 Go SDK

### `rungvx` 설치: SLSA 증명 사전 빌드 릴리스 또는 `go install`

[GitHub Releases](https://github.com/gfire-sigs/gvx/releases)에서 `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` 또는 `android/arm64`(`gvx-android.aar`)용 사전 빌드 `rungvx` 아카이브(각각 Sigstore provenance bundle 및 `SHA256SUMS`와 함께 SLSA 릴리스 파이프라인으로 빌드됨)를 다운로드하거나, Go `1.27.4+`(`go install`)로 소스에서 직접 설치할 수 있다. macOS 또는 Windows용 그래픽 인터페이스는 커뮤니티에서 유지보수하는 [GVX Desktop](https://github.com/ironpark/gvx-desktop) 앱을 참조한다.

> **CLI 명칭 변경 안내**: 독립형 CLI 바이너리 및 Go 진입점 패키지는 `v0.23`에서 `rungv`(`z.gfire.dev/gvx/cmd/rungv`)로부터 `rungvx`(`z.gfire.dev/gvx/cmd/rungvx`)로 명칭이 변경되었다.

```sh
# 옵션 A: 최신 사전 빌드 릴리스 다운로드 (OS/아키텍처 자동 감지; SHA-256 검증)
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

# 선택 사항: GitHub CLI(gh)가 설치된 경우 SLSA provenance 검증
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# 옵션 B: Go 1.27.4+를 통한 직접 설치 (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> macOS(`darwin/arm64`)에서 사전 빌드 릴리스 아카이브는 이미 `com.apple.security.hypervisor` entitlement로 서명되어 있다(`xattr -d com.apple.quarantine ./rungvx` 명령으로 브라우저 격리를 해제할 수 있다). macOS에서 `go install` 또는 `go build`로 로컬 빌드하는 경우 `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"` 명령으로 바이너리에 서명한다.

### 1. 비특권 Docker Engine 실행 (`docker:dind`)

[`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md)에 따라 Windows, macOS 또는 Linux에서 `rungvx` 내부에 수정되지 않은 `docker:dind` 컨테이너를 실행하고 host의 `docker` CLI로 제어할 수 있다.

```sh
# 1. 전달된 Unix socket을 위한 host 디렉터리 생성
mkdir -p ~/.gvx

# 2. ext4lite volume을 갖춘 gvx sandbox 내부에서 docker:dind 시작
#    --auto-publish는 `docker run -p` / Compose 포트를 127.0.0.1에 자동으로 바인딩한다
#    (또는 --auto-publish를 정적 `-p 127.0.0.1:9000-9019:9000-9019`로 대체한다)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

두 번째 터미널에서 host `docker` CLI가 sandbox socket을 가리키도록 설정한다(기업용 TLS 검사 proxy 뒤에서 운용하는 경우 `rungvx run`에 `--host-ca-certs`를 추가한다).

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 출력: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. 비특권 Sandbox에서의 Kubernetes (`k3s` + `Calico`) 실행

[`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md)에 따라 `gvx`는 `/dev/kmsg`, `cgroup` v2(`memory.max` OOM killer, `cpu.max` 대역폭 조절, `pids.max` 및 `io.stat`), `/proc/diskstats`, `wireguard` 및 `vxlan` netlink 장치, `ipset`, 그리고 `iptables-legacy`(`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`)를 구현하므로, 수정되지 않은 `rancher/k3s` 이미지가 단일 `rungvx` 프로세스 내부에서 `Ready` 상태에 도달한다.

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

또한 내장 `etcd` 고가용성을 갖춘 WireGuard(`flannel-backend=wireguard-native` 또는 `wg0` mesh)를 통해 여러 `gvx` 노드를 결합하거나, **Calico**(`FELIX_IPTABLESBACKEND=Legacy`가 적용된 `calico-vxlan.yaml`)를 실행하여 Kubernetes `NetworkPolicy`를 완전히 user space 내부에서 강제할 수 있다.

### 3. `z.gfire.dev/gvx/pkg/gvx`를 통한 Go 내부 Linux 컨테이너 임베딩

Go 애플리케이션은 외부 컨테이너 daemon 없이 Linux 컨테이너를 직접 임베딩할 수 있다.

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

## 본 시리즈의 추가 읽기 자료

1. **[gvx: 단일 비특권 프로세스에서의 Linux 컨테이너, Docker 및 Kubernetes 실행](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (본 게시물)
2. **[Root 및 User Namespace 없이 Docker, docker build 및 docker compose 실행하기](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` 및 `/dev/fuse`가 차단된 잠긴 sandbox에서 `docker:dind`를 부트스트랩하는 방법.
3. **[gvx를 활용하여 gVisor 및 중첩 Sandbox 내부에서 Docker-in-Docker 실행하기](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: 다섯 가지 kernel 장벽 전반에서 `apt-get install docker.io` 및 중첩 `runsc`가 `gVisor` 내부에서 실패하는 이유와, `gvx`가 shared-memory futex 루프를 사용하여 중첩 `docker:dind`를 실행하는 방법.
4. **[gvx를 활용한 AI Agent RL Rollout용 고속 격리 Docker 환경](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: 수백 개의 병렬 비특권 `docker:dind` 인스턴스와 100밀리초 copy-on-write `.ext4` volume 초기화로 `SWE-bench` 및 agent 강화학습 rollout을 확장하는 방법.
