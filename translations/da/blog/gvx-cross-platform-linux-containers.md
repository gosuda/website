---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Kørsel af Linux-containere, Docker og Kubernetes i én uprivilegeret proces'
description: Teknisk oversigt over gvx (rungvx CLI og Go SDK), en sikkerhedshærdet, tværplatform container-runtime bygget på gVisor user-space-kernen, som sikkert afvikler Linux-containere, Docker-in-Docker og multi-node HA Kubernetes i en enkelt uprivilegeret proces på tværs af Windows, macOS, Linux og Android.
language: da
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introduktion: Sikkerhedshærdede containere uden root eller værts-daemons

Afvikling af Linux-containere, `docker build` eller Kubernetes på en udviklingsmaskine, en CI-runner eller en multi-tenant cloud-node indebærer sædvanligvis et ubehageligt sikkerhedsmæssigt kompromis:

- På **Linux** kræver standard OCI-runtimes (`runc`, `crun`, `runsc`) enten `root`-privilegier, eksponering af værtens `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`) eller user namespaces (`unshare(CLONE_NEWUSER)`), hvilket udvider angrebsfladen mod værtskernen.
- På **Windows** og **macOS** booter container-engines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) en fuld Linux virtual machine kernel i WSL2, Hyper-V eller `Virtualization.framework` og afvikler en persistent baggrunds-daemon i denne VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI og Go SDK'et `z.gfire.dev/gvx/pkg/gvx`) udgør et **sikkert alternativ uden privilegier**. Udviklet som en upstream-sporbar fork af Googles **gVisor** user-space Linux-kerne (`Sentry`) og user-space network stack (`netstack`) med en auditeret diff på `< 5.0%` i forhold til ugentlige upstream-udgivelser, afvikler `gvx` umodificerede `linux/amd64`- og `linux/arm64` ELF64-binærfiler samt OCI-containere direkte i **én enkelt uprivilegeret, selvlåsende værtsproces** på Windows, macOS, Linux og Android.

> **Sikkerhedsgaranti (Three-Ring Defense-in-Depth)**: `gvx` svækker aldrig værts-OS'ets sikkerhedsgrænser, installerer aldrig kernedrivere og kræver aldrig `root`, `sudo`, `--privileged` på værten eller `CLONE_NEWUSER`. Inden en eneste gæsteinstruktion udføres, aflåser `gvx` sin egen værtsproces ved hjælp af Windows Untrusted/Restricted Tokens og Job Objects, macOS Seatbelt (`deny default`) eller Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Alle gæste-systemkald, virtuelle `UID 0`-privilegier, mounts (`VFS2`) og netværkstabeller (`netstack`) er strengt indespærret i den hukommelsessikre Go `Sentry`-kerne.

| Runtime                    | Værts-OS                                                           |       Kold start | Hukommelsesforbrug | Admin eller `sudo` påkrævet | Baggrunds-VM-daemon | Direkte kørsel af OCI-image |
| :------------------------- | :----------------------------------------------------------------- | ---------------: | -----------------: | :-------------------------- | :------------------ | :-------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |   `~12 to 20 ms` |          `~30 MiB` | Nej                         | Nej                 | Ja                          |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-in only) |    `~2 to 50 ms` |          `~31 MiB` | Nej                         | Nej                 | Ja                          |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    | `800 to 2500 ms` |        `> 512 MiB` | Ja (indledende opsætning)   | Ja                  | Kræver daemon               |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 to 4000 ms` |        `> 256 MiB` | Nej                         | Nej                 | Kræver disk-image           |

Ingen Linux VM-kerne booter på Windows eller macOS. Ingen baggrunds-daemon kører på værten. Der kræves hverken `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP`-drivere eller `CAP_NET_ADMIN`-privilegier på værts-OS'et. Inde i denne uprivilegerede proces afvikler `gvx` **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` samt **multi-node High-Availability Kubernetes (`k3s` med indlejret `etcd` og `Calico` CNI)**.

---

## Containerens livscyklus og Three-Ring Host Lockdown

Enhver `gvx`-sandbox kører i én enkelt uprivilegeret værtsproces og håndhæver en trefaset livscyklus: forudgående åbning af alle påkrævede værts-file descriptors og sockets, aflåsning af værts-OS-processen via `pkg/hostlockdown` samt indtræden i den interne `Sentry`-eksekveringsløkke.

![gvx Container Lifecycle and Host Self-Lockdown](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Inden kontrollen overdrages til den første gæsteinstruktion, forudåbner `gvx` sine cachede `.erofs` image layer descriptors, `.ext4` volume file descriptors, `/workspace` `*os.Root`-handle, kontrol-/checkpoint-descriptors (`-S`, `-checkpoint-dir`) og værtsnetværks-sockets, hvorefter `hostlockdown.Apply()` kaldes:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Kalder `AdjustTokenPrivileges` med `SE_PRIVILEGE_REMOVED` for at fjerne privilegier in-place, starter låste `winMountBroker`- og `winNetBroker`-hjælpetråde, binder `NULL_SID`-begrænsede trådtokens via en baggrunds-sweeper, sænker selve **det primære token til Untrusted integrity (`S-1-16-0`)**, tildeler processen til et anonymt Job Object med `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` og `JOB_OBJECT_UILIMIT_ALL` og aktiverer `DisallowWin32kSystemCalls = 1` via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fastsætter `GOMAXPROCS`, sætter `RLIMIT_NPROC = 0` og anvender en Seatbelt-profil, der starter med `(version 1)(deny default)`, hvilket blokerer `process-fork`, `process-exec*`, ubegrænsede `file-*`-åbninger og uautoriserede binds (og kun tillader eksplicitte mount-stier samt `localhost:*`-binds, når `--auto-publish` eller `--dynamic-ports` er aktiveret).
3. **Linux og Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Anvender et **Landlock ruleset (ABI v1–v5)** afgrænset til mountede værtsstier på tværs af alle tråde, sætter `PR_SET_NO_NEW_PRIVS` og installerer Sentry BPF `seccomp`-allowlisten på tværs af alle tråde (`SECCOMP_FILTER_FLAG_TSYNC`) med eksplicitte `EPERM`-regler for `execve`, `execveat`, `clone`, `openat` og `socket`. (På Android detekterer `pkg/hostlockdown` Zygotes `seccomp`-filter, springer Landlock over og forlader sig på per-UID SELinux-domæner.)

---

## Tværplatform syscall interception og 4 KB paging (`pkg/sentry/platform`)

Linux ELF64-binærfiler forudsætter en memory page-granularitet på 4 KB (`0x1000`) for `mmap(MAP_FIXED)` segment mappings. Windows `VirtualAlloc` og `MapViewOfFile3` håndhæver imidlertid 64 KB (`0x10000`) alignment, og Apple Silicon macOS (`darwin/arm64`), 16 KB Linux `arm64`-kerner samt Android 16 anvender 16 KB (`0x4000`) værtssider. Desuden kræver hvert OS en forskellig mekanisme til at opsnappe Linux `SYSCALL`-instruktioner (`amd64`) og `SVC #0`-instruktioner (`arm64`) uden at boote en Linux VM.

`gvx` løser begge problemer på tværs af eksekverings-backends, som implementerer `pkg/sentry/platform.Context` (valgt via `--backend=auto|whpx|hvf|systrap`, mens `--platform linux/ARCH` vælger OCI-image-arkitekturen):

![gvx Platform Syscall Interception and 4KB Paging Mechanics](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows Hardware Engine: `platform/whpx` (`WinHvPlatform.dll`)

På `windows/amd64` og `windows/arm64` opretter `platform/whpx` (der deler `platform/hvcommon` med `hvf`) en letvægts hypervisor-partition via `WHvCreatePartition` uden at boote en gæste-OS-kerne:

- **64 KB-to-4 KB Paging Decoupler**: `whpx` registrerer hver arena i `pgalloc.MemoryFile` én gang i partitionen gennem `WHvMapGpaRange`. Efterfølgende `MapFile`- og `Unmap`-kald modificerer udelukkende gæste-page tables inde i partitionen og håndhæver nøjagtige 4 KB `R/W/X`-rettigheder på trods af Windows' allokeringsgranularitet på 64 KB.
- **Zero-API Register Exchange via `CommPage`**:
  - På `amd64` går gæstens Ring-3 `SYSCALL` ind i en in-partition Ring-0 `MSR_LSTAR`-stub (`stubgen_x86.go`), som skriver fast-path syscall GPR'er (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) til en delt 4 KB `CommPage` og udfører `HLT` for at forlade `WHvRunVirtualProcessor`.
  - På `arm64` går gæstens EL0 `SVC #0` ind i EL1-vektorer (`stubgen_a64.go`), skriver `X0..X8, SP_EL0, ELR_EL1, PSTATE` til `CommPage` og indlæser fra unbacked GPA zero for at udløse en memory exit tilbage til Sentry.

### 2. macOS Hardware Engine: `platform/hvf` (`Hypervisor.framework`)

På Apple Silicon (`darwin/arm64`; Intel Macs understøttes ikke) kører `platform/hvf` container-tråde inde i `Hypervisor.framework` vCPU'er (`hv_vm_create`, `hv_vcpu_run`):

- **To-trins 4 KB over 16 KB MMU-oversættelse**: Stage-2 (`hv_vm_map`) mapper 1 GiB memory-file-chunks ind i Intermediate Physical Address (IPA)-rummet én gang med 16 KB værtssidegranularitet og `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Inde i vCPU'en konfigurerer EL1 `bluepill`-stubben (`bluepill_arm64.go`) `TCR_EL1.TG0 = 0b00` (4 KB granule) i `TTBR0_EL1` og udfylder 4 KB Stage-1 page table entries med nøjagtige `R-X`- eller `RW-`-rettigheder (`UXN=1`). Eftersom ARM64 MMU håndhæver snittet af Stage-1- og Stage-2-rettigheder, fanger hardwaren rettighedsfejl ved præcise 4 KB-grænser.
- **Syscall Trap**: Gæstens EL0 `SVC #0` fanges af EL1 `VBAR_EL1`, skriver registre til den delte 4 KB `CommPage` og udfører `HVC #0` for at returnere fra `hv_vcpu_run` til Go Sentry-tråden.

### 3. Windows Opt-In User-Mode Engine: `platform/systrap` (`winsystrap`)

Når hardware-virtualisering ikke er tilgængelig (eksempelvis inde i nested cloud VMs), afvikler `winsystrap` **betroede** gæste-workloads i user mode på `windows/amd64` og `windows/arm64`. Da Windows ikke tilbyder en kerne-syscall-trap svarende til Linux `seccomp`, fejler `--backend=auto` lukket (fail closed), når WHP ikke er til stede, medmindre man eksplicit tilvælger `--backend=systrap` eller `-allow-unconfined-systrap`:

- **Hardware `CR3` / `TTBR0_EL1`-isolation**: Gæstetråde kører i isolerede stub-underprocesser bootet fra en genereret 1 KB eksekverbar fil (`stubimage_xplat.go`), som er indespærret af et Low-Integrity token og et Job Object.
- **In-Place Binary Patching & `winSysmsg` IPC**: På `amd64` erstatter patcheren (`patcher_amd64_xplat.go`) 2-byte `syscall`-instruktioner (`0f 05`) med 5-byte `jmp rel32`-hop (eller `CC 90` breakpoint traps, når et 5-byte vindue ikke er tilgængeligt) ind i en fast-path island. På `arm64` patches `svc #0` med en `B`-branch til en island-slot. Islanden skriver registre til den delte `winSysmsg`-side og synkroniserer med Sentry via `WaitOnAddress` og `WakeByAddressSingle`, mens upatchede traps og page faults standser på et Windows Debug Object (`WaitForDebugEventEx`).

### 4. Linux og Android User-Mode Engine: `platform/systrap`

På `linux/amd64`, `linux/arm64` (både 4 KiB og 16 KiB værtssider via `subblock_xplat.go`) og `android/arm64` (pakket som `librungvx.so` i `gvx-android.aar`) kører `systrap` gæstetråde (`sysmsg`), der opsnapper gæste-syscalls via `SECCOMP_RET_TRAP` (`SIGSYS`) og binær-patcher `syscall`-sites ind i en shared-memory trampoline (`sysmsg`) synkroniseret via `SYS_FUTEX`, mens en stub `syscallThread` (`syscall_thread.go`) udfører adresserumsoperationer (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Når `gvx` afvikles inde i en ydre `gVisor`- (`runsc`) eller `rungvx`-sandbox, hvor den enkelte `SECCOMP_FILTER_FLAG_NEW_LISTENER`-slot returnerer `EBUSY`, skifter `gvx` automatisk `syscallThread` til en shared-memory futex-løkke (`_RUN_SYSCALL_LOOP`), som beskrevet i [Del 3 af denne serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Hvordan `gvx` mapper gæste-Linux-systemkald til virtuelle delsystemer og værts-handles

Så snart en platform-engine har opsnappet en gæste-`SYSCALL`- (`amd64`) eller `SVC #0`-instruktion (`arm64`) og skrevet gæsteregistrene til den delte 4 KB-side (`CommPage`, `sysmsg` eller `winSysmsg`), returnerer kontrollen til Go `Sentry` task-goroutinen (`pkg/sentry/kernel/task_syscall.go`). I stedet for at videresende Linux-systemkald til den underliggende værts-OS-kerne gemmer `Task.doSyscall()` den oprindelige registertilstand (`SyscallSaveOrig()`), evaluerer eventuelle in-guest BPF `seccomp`-filtre og `ptrace`-stops og videresender systemkaldsnummeret gennem `linux.AMD64` eller `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, der dækker ~370 Linux-systemkald) til fire interne domæner:

![How gvx Maps Guest Linux Syscalls to Subsystems and Host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Syscall-domæne                          | Repræsentative gæste-Linux-syscalls                                                                                         | Internt `gvx`-delsystem (`pkg/sentry`)                                                                                         | Interaktion over værts-OS-grænsen (efter `hostlockdown`)                                                                                                                                    |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Process, Namespace, Mount & Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuelle credentials, futex-tabel og in-memory `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nul værts-syscalls** (100% in-memory Go-tilstand; fuldstændig usynlig for værts-OS'et)                                                                                                    |
| **B. Virtual Memory (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB VMA tree) & `pgalloc.MemoryFile`                                                                      | Tovejs 4 KB page-table-opdateringer via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` eller stub `mmap`/`mprotect`                                                                            |
| **C. File & Storage (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` mount table router (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | Tovejs `pread`/`pwrite` på 1 fastgjort `.erofs` FD eller 1 `.ext4` FD, afgrænsede relative gennemløb på `*os.Root` eller `gvx-ctrl/2` RPC                                                   |
| **D. Networking & Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Intern sandbox-trafik anvender **nul værts-syscalls**; ekstern trafik mappes til `net.Dial`/`net.Listen` (`-net=nat`, valgfri `--nat-policy-file` & båndbreddegrænser) eller 1 UDP-socket (`-net=wg`) |

Når handleren returnerer `(rval, ctrl, err)`, konverterer `Task.doSyscallInvoke()` enhver fejl til en negativ Linux `errno` (`-ExtractErrno(err, sysno)`), skriver returværdien tilbage til den delte registerside (`RAX` på `amd64`, `X0` på `arm64`) og genoptager gæsteeksekveringen.

---

## Lager (`VFS2`), Dual-Track Networking (`netstack`) og live kontrol

Alle gæstens fil- og netværksoperationer betjenes inde i Go `Sentry` gennem `VFS2`-filsystemer og to `pkg/netbackend`-spor:

![gvx VFS2 Storage Engines and Dual-Track Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Storage Engine        | Mount-rolle i `gvx`                                                      | Underliggende værtsressource        | Værts-`openat` / `NtCreateFile`-kald ved kørsel | Windows Defender (`WdFilter.sys`) per-fil-scanninger |
| :-------------------- | :----------------------------------------------------------------------- | :---------------------------------- | ----------------------------------------------: | ---------------------------------------------------: |
| **`fsimpl/erofs`**    | Skrivebeskyttede nedre OCI-image-lag                                    | Enkelt `<sha256>.erofs`-fil pr. lag |                                             `0` |                                                  `0` |
| **`fsimpl/ext4lite`** | Navngivne volumes (`-v name:/path`), `-rootfs-volume`, `type=overlay`-lag | Enkelt `<name>.ext4`-fil pr. volume |                                             `0` |                                                  `0` |
| **`fsimpl/hostfs`**   | Værts-bind mounts (`-workspace`, `-v /host:/guest`, enkeltfil-mounts)    | Fastgjort `*os.Root` værts-handle   |                `O(depth)` pr. ucachet åbning |                                `1` pr. lukket værtsfil |

### Hvorfor `ext4lite` har betydning for Docker, Kubernetes og pakkehåndteringer

Udpakning eller skrivning af titusindvis af containerfiler direkte på Windows NTFS eller macOS APFS udløser antivirus-minifilterscanninger (`WdFilter.sys`), konflikter med forskel på store og små bogstaver samt manglende POSIX extended attributes.

`pkg/sentry/fsimpl/ext4lite` implementerer et rent Go `ext4`-filsystem i én enkelt forudåbnet værtsfil (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` på Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` på macOS eller `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` på Linux og Android; kan tilsidesættes med `-volume-dir` eller `GVX_VOLUME_DIR`) med:

- **4 KiB blokke og 16 MiB dynamiske block groups (`meta_bg`, op til 64 TiB)**: Vokser dynamisk uden forsinkelser ved allokering af sparse files (`fallocate` på Linux, `fcntl(F_PREALLOCATE)` på macOS, `FileAllocationInfo` på Windows), understøtter `size=` vækstgrænser og `ephemeral` scratch volumes, frigiver huller online (`FITRIM`) og komprimerer ubrugte efterfølgende grupper ved ren unmount eller via `rungvx volume compact`.
- **JBD2 ordered-mode journal (inode 8) og delte låse**: Atomiske transaktions-commits med CRC-32-kontrolsummer og revoke blocks, `fsckLite`-gendannelse, `cgroup2` `io.stat` / `/proc/diskstats`-tællere og `LOCK_SH` skrivebeskyttede låse, der muliggør copy-on-write volume branching (`--mount type=overlay,src=base,upper=branch,dst=/path`) samt persistente rodfilsystemer (`-rootfs-volume`).
- **Understøttelse af `overlayfs` upper-layer**: Implementerer `trusted.overlay.*` og `security.capability` extended attributes, character device whiteouts (`0:0`), rapportering af `d_type` directory entries samt `RENAME_EXCHANGE`.

### Live kontrol (`gvx-ctrl/2`), Checkpoint/Restore og udvidelser

Nyere `gvx`-udgivelser udvider enkeltproces-modellen med lockdown-sikkert livscyklusværktøj:

- **Live kontrol (`gvx-ctrl/2`)**: Binding af `-S`/`--control-socket` (eller `--name NAME --control`) inden lockdown aktiverer `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, live `update` (hukommelse, CPU-kvote, PIDs, LAN-isolation, NAT-båndbredde, tunables), `port` / `port-forward`, `unix-forward`, `net-policy` og klientbetjent `mount serve` (`fsimpl/rpcfs`) uden at svække værtsindespærringen.
- **Lockdown-sikker Checkpoint & Restore**: Forudgående åbning af `-checkpoint-dir` og `-S` gør det muligt for `rungvx checkpoint` at tage et snapshot af den fulde gæstehukommelse, task state, mounts og network namespaces i en pakke på 4 filer (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) og genoptage den i en ny aflåst proces via `rungvx restore`.
- **Sandbox Extension SPI (`ext/` submodule)**: Bevarer kernebinærfilen `rungvx` som ren Go (`CGO_ENABLED=0`), samtidig med at der tillades opt-in-udvidelser på kompileringstidspunktet såsom headless macOS GPU-rendering (`ext/cmd/rungvx` bygget med `-tags ext_gpu`, der understøtter `-gpu=venus` og `-gpu=virgl` via `gvx-gpu-renderer`). Kør `rungvx version -V` for at inspicere kompilerede build-indstillinger og udvidelser.
- **SDK Storage, Networking og Slim Release Packaging (`v0.25`–`v0.27`)**: Understøtter eksterne `hostfs`-metadatamapper (`WorkspaceMetaDir`, `Mount.MetaDir`), opt-in indespærrede native værts-symlinks (`--mount ...,symlinks=contained`), embedder-leverede L3-pakkelinks (`NetModeLink` / `Config.LinkConn`), delte `LayerCache`-instanser med persistent `.erofs.id`-verifikationscaching samt dead-method-eliminerede release builds (`tools/slimlink`, som reducerer arkivstørrelsen med 13%–14%).

---

## Praktiske workloads: Docker Engine, Kubernetes (`k3s` + `Calico`) og Go SDK

### Installation af `rungvx`: SLSA-attesterede forudbyggede udgivelser eller `go install`

Man kan hente et forudbygget `rungvx`-arkiv til `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` eller `android/arm64` (`gvx-android.aar`) fra [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (hver enkelt bygget af SLSA release-pipelinen med en Sigstore provenance bundle og `SHA256SUMS`) eller installere direkte fra kildekode med Go `1.27.4+` (`go install`). For en grafisk brugerflade på macOS eller Windows henvises til den community-vedligeholdte applikation [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Bemærkning om omdøbning af CLI**: Den selvstændige CLI-binærfil og Go entrypoint-pakken blev omdøbt fra `rungv` (`z.gfire.dev/gvx/cmd/rungv`) til `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) i `v0.23`.

```sh
# Mulighed A: Hent den seneste forudbyggede udgivelse (auto-detekterer OS/arch; verificerer SHA-256)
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

# Valgfrit: verificer SLSA provenance, hvis GitHub CLI (gh) er installeret
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Mulighed B: Installer direkte via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> På macOS (`darwin/arm64`) er det forudbyggede udgivelsesarkiv allerede signeret med `com.apple.security.hypervisor`-entitlement (`xattr -d com.apple.quarantine ./rungvx` fjerner browserens karantæne). Hvis man bygger lokalt med `go install` eller `go build` på macOS, signeres binærfilen med `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Kørsel af en uprivilegeret Docker Engine (`docker:dind`)

I overensstemmelse med [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) kan man afvikle en umodificeret `docker:dind`-container i `rungvx` på Windows, macOS eller Linux og styre den med værtens `docker` CLI:

```sh
# 1. Opret værtsmappen til den videresendte Unix-socket
mkdir -p ~/.gvx

# 2. Start docker:dind i en gvx-sandbox med et ext4lite-volume
#    --auto-publish binder `docker run -p` / Compose-porte automatisk på 127.0.0.1
#    (eller erstat --auto-publish med statisk `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Ret værtens `docker` CLI mod sandboxens socket i en anden terminal (tilføj `--host-ca-certs` til `rungvx run`, hvis der arbejdes bag en virksomhedsproxy med TLS-inspektion):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Output: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Kørsel af Kubernetes (`k3s` + `Calico`) i uprivilegerede sandboxes

I overensstemmelse med [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md) opnår et umodificeret `rancher/k3s`-image status som `Ready` i én enkelt `rungvx`-proces, fordi `gvx` implementerer `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM killer, `cpu.max` båndbreddebegrænsning, `pids.max` og `io.stat`), `/proc/diskstats`, `wireguard`- og `vxlan`-netlink-enheder, `ipset` samt `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`):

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

Man kan ligeledes sammenkoble flere `gvx`-noder over WireGuard (`flannel-backend=wireguard-native` eller et `wg0`-mesh) med indlejret `etcd` high availability, eller køre **Calico** (`calico-vxlan.yaml` med `FELIX_IPTABLESBACKEND=Legacy`) for at håndhæve Kubernetes `NetworkPolicy` fuldstændig i user space.

### 3. Indlejring af Linux-containere i Go via `z.gfire.dev/gvx/pkg/gvx`

Go-applikationer kan indlejre Linux-containere direkte uden en ekstern container-daemon:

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

## Videre læsning i denne serie

1. **[gvx: Kørsel af Linux-containere, Docker og Kubernetes i én uprivilegeret proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (dette indlæg)
2. **[Kørsel af Docker, docker build og docker compose uden root eller user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hvordan man bootstrapper `docker:dind` i aflåste sandboxes, hvor `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokeret.
3. **[Kørsel af Docker-in-Docker inde i gVisor og nested sandboxes med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hvorfor `apt-get install docker.io` og nested `runsc` fejler inde i `gVisor` på tværs af fem kernebarrierer, og hvordan `gvx` afvikler nested `docker:dind` ved hjælp af en shared-memory futex-løkke.
4. **[Hurtige isolerede Docker-miljøer til AI-agent RL-rollouts med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalering af `SWE-bench` og agent reinforcement learning rollouts med hundredvis af parallelle uprivilegerede `docker:dind`-instanser og 100-millisekunders copy-on-write `.ext4` volume-nulstillinger.
