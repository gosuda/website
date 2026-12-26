---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Het uitvoeren van Linux Containers, Docker en Kubernetes in één niet-geprivilegieerd proces'
description: Technisch overzicht van gvx (rungvx CLI en Go SDK), een beveiligingsgeharde, platformonafhankelijke containerruntime, gebouwd op de gVisor user-space kernel, die Linux-containers, Docker-in-Docker en multi-node HA Kubernetes veilig uitvoert in één niet-geprivilegieerd proces op Windows, macOS, Linux en Android.
language: nl
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Inleiding: Beveiligde containers zonder root of host-daemons

Het uitvoeren van Linux-containers, `docker build` of Kubernetes op een ontwikkelmachine, CI-runner of multi-tenant cloudnode dwingt doorgaans tot een ongemakkelijke beveiligingsafweging:

- Op **Linux** vereisen standaard OCI-runtimes (`runc`, `crun`, `runsc`) ofwel `root`-privileges, blootstelling van `/var/run/docker.sock` op de host, `--privileged` (`CAP_SYS_ADMIN`), of user namespaces (`unshare(CLONE_NEWUSER)`) die het aanvalsoppervlak van de host-kernel vergroten.
- Op **Windows** en **macOS** starten containerengines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) een volledige Linux-virtuele-machinekernel binnen WSL2, Hyper-V of `Virtualization.framework` en draaien ze een persistente achtergronddaemon binnen die VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (de `rungvx` CLI en de `z.gfire.dev/gvx/pkg/gvx` Go SDK) biedt een **veilig alternatief zonder privileges**. Het is gebouwd als een upstream-traceerbare fork van Google's **gVisor** user-space Linux-kernel (`Sentry`) en user-space netwerkstack (`netstack`), met een `< 5.0%` gecontroleerd verschil ten opzichte van wekelijkse upstream-releases. `gvx` voert ongewijzigde `linux/amd64`- en `linux/arm64`-ELF64-binaries en OCI-containers rechtstreeks uit binnen **één niet-geprivilegieerd, zelfvergrendelend host-proces** op Windows, macOS, Linux en Android.

> **Beveiligingsgarantie (Three-Ring Defense-in-Depth)**: `gvx` verzwakt nooit de beveiligingsgrenzen van het host-besturingssysteem, installeert nooit kernelstuurprogramma's en vereist nooit `root`, `sudo`, `--privileged` op de host of `CLONE_NEWUSER`. Voordat één gastinstructie wordt uitgevoerd, vergrendelt `gvx zijn eigen host-proces met Windows Untrusted/Restricted Tokens en Job Objects, macOS Seatbelt (`deny default`), of Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Alle gastsysteemaanroepen, virtuele `UID 0`-privileges, mounts (`VFS2`) en netwerktabellen (`netstack`) zijn strikt beperkt binnen de geheugenveilige Go `Sentry`-kernel.

| Runtime                    | Host-besturingssysteem                                             |         Koude start | Geheugenvoetafdruk | Admin of `sudo` nodig | Achtergrond-VM-daemon | Directe OCI-imageuitvoering |
| :------------------------- | :----------------------------------------------------------------- | ------------------: | -----------------: | :-------------------- | :-------------------- | :-------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |     `~12 tot 20 ms` |         `~30 MiB` | Nee                   | Nee                   | Ja                          |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (alleen opt-in) |     `~2 tot 50 ms` |         `~31 MiB` | Nee                   | Nee                   | Ja                          |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    |  `800 tot 2500 ms` |       `> 512 MiB` | Ja (initiële setup)   | Ja                    | Vereist daemon              |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 tot 4000 ms` |       `> 256 MiB` | Nee                   | Nee                   | Vereist schijfimage         |

Er wordt geen Linux-VM-kernel opgestart op Windows of macOS. Er draait geen achtergronddaemon op de host. Op het host-besturingssysteem zijn geen `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP`-stuurprogramma's of `CAP_NET_ADMIN`-privileges nodig. Binnen dat niet-geprivilegieerde proces draait `gvx` **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` en **multi-node High-Availability Kubernetes (`k3s` met embedded `etcd` en `Calico` CNI)**.

---

## Containerlevenscyclus en Three-Ring Host-vergrendeling

Elke `gvx`-sandbox draait binnen één niet-geprivilegieerd host-proces en handhaaft een levenscyclus in drie fasen: vooraf openen van alle vereiste host-bestandsdescriptors en sockets, vergrendelen van het host-besturingssysteemproces via `pkg/hostlockdown`, en het betreden van de in-process `Sentry`-uitvoeringslus.

![gvx Containerlevenscyclus en zelfvergrendeling van de host](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Voordat de besturing wordt overgedragen aan de eerste gastinstructie, opent `gvx` vooraf zijn gecachte `.erofs`-imagelaagdescriptors, `.ext4`-volumebestandsdescriptors, de `/workspace` `*os.Root`-handle, control/checkpoint-descriptors (`-S`, `-checkpoint-dir`) en host-netwerksockets. Vervolgens roept het `hostlockdown.Apply()` aan:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Roept `AdjustTokenPrivileges` aan met `SE_PRIVILEGE_REMOVED` om privileges ter plaatse te verwijderen, start vergrendelde `winMountBroker`- en `winNetBroker`-helperthreads, bindt `NULL_SID`-beperkte threadtokens via een achtergrondsweeper, verlaagt het **primaire token zelf naar Untrusted-integriteit (`S-1-16-0`)**, wijst het proces toe aan een anoniem Job Object met `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` en `JOB_OBJECT_UILIMIT_ALL`, en schakelt `DisallowWin32kSystemCalls = 1` in via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Pint `GOMAXPROCS`, stelt `RLIMIT_NPROC = 0` in en past een Seatbelt-profiel toe dat begint met `(version 1)(deny default)` en `process-fork`, `process-exec*`, ongebonden `file-*`-opens en ongeautoriseerde binds blokkeert (alleen expliciete mountpaden zijn toegestaan, plus `localhost:*`-binds wanneer `--auto-publish` of `--dynamic-ports` actief is).
3. **Linux en Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Past een **Landlock-regelset (ABI v1–v5)** toe, beperkt tot gemounte host-paden over alle threads, stelt `PR_SET_NO_NEW_PRIVS` in en installeert de Sentry BPF `seccomp`-allowlist over alle threads (`SECCOMP_FILTER_FLAG_TSYNC`) met expliciete `EPERM`-regels voor `execve`, `execveat`, `clone`, `openat` en `socket`. (Op Android detecteert `pkg/hostlockdown` het `seccomp`-filter van Zygote, slaat Landlock over en vertrouwt op SELinux-domeinen per UID.)

---

## Systeemaanroeponderschepping voor meerdere platforms en 4 KB-paging (`pkg/sentry/platform`)

Linux ELF64-binaries gaan uit van een geheugenpaginagranulariteit van 4 KB (`0x1000`) voor `mmap(MAP_FIXED)`-segmentmappings. Windows `VirtualAlloc` en `MapViewOfFile3` hanteren echter een uitlijning van 64 KB (`0x10000`), en Apple Silicon macOS (`darwin/arm64`), Linux `arm64`-kernels met 16 KB en Android 16 gebruiken host-pagina's van 16 KB (`0x4000`). Bovendien vereist elk besturingssysteem een ander mechanisme om Linux-`SYSCALL`- (`amd64`) en `SVC #0`- (`arm64`) instructies te onderscheppen zonder een Linux-VM op te starten.

`gvx` lost beide problemen op voor uitvoeringsbackends die `pkg/sentry/platform.Context` implementeren (geselecteerd via `--backend=auto|whpx|hvf|systrap`, terwijl `--platform linux/ARCH` de OCI-imagearchitectuur selecteert):

![gvx Platform-systeemaanroeponderschepping en mechanica van 4 KB-paging](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows-hardware-engine: `platform/whpx` (`WinHvPlatform.dll`)

Op `windows/amd64` en `windows/arm64` creëert `platform/whpx` (dat `platform/hvcommon` deelt met `hvf`) een lichtgewicht hypervisorpartitie via `WHvCreatePartition` zonder een gastbesturingssysteemkernel op te starten:

- **64 KB-naar-4 KB-paging-ontkoppelaar**: `whpx` registreert elk arena van `pgalloc.MemoryFile` eenmalig bij de partitie via `WHvMapGpaRange`. Daaropvolgende `MapFile`- en `Unmap`-aanroepen wijzigen alleen de gastpagina-tabellen binnen de partitie, en handhaven exacte 4 KB-`R/W/X`-rechten ondanks de allocatiegranulariteit van 64 KB van Windows.
- **Nul-API-registeruitwisseling via `CommPage`**:
  - Op `amd64` gaat een `SYSCALL` van gast-Ring-3 naar een in-partitie Ring-0-`MSR_LSTAR`-stub (`stubgen_x86.go`), die de snelle-pad-syscall-GPR's (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) in een gedeelde 4 KB `CommPage` wegschrijft en `HLT` uitvoert om `WHvRunVirtualProcessor` te verlaten.
  - Op `arm64` gaat een `SVC #0` van gast-EL0 naar de EL1-vectoren (`stubgen_a64.go`), schrijft `X0..X8, SP_EL0, ELR_EL1, PSTATE` weg in `CommPage` en laadt vanaf een niet-gekoppeld GPA-nul om een geheugenexit terug naar de Sentry te activeren.

### 2. macOS-hardware-engine: `platform/hvf` (`Hypervisor.framework`)

Op Apple Silicon (`darwin/arm64`; Intel-Macs worden niet ondersteund) draait `platform/hvf` containerthreads binnen `Hypervisor.framework`-vCPU's (`hv_vm_create`, `hv_vcpu_run`):

- **Tweetraps 4 KB-over-16 KB-MMU-vertaling**: Stage-2 (`hv_vm_map`) mapt chunks van 1 GiB geheugenbestand één keer in de Intermediate Physical Address (IPA)-ruimte met een granulariteit van 16 KB per host-pagina, met `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Binnen de vCPU configureert de EL1-`bluepill`-stub (`bluepill_arm64.go`) `TCR_EL1.TG0 = 0b00` (4 KB-granule) in `TTBR0_EL1` en vult 4 KB Stage-1-paginatabelingangen met exacte `R-X`- of `RW-` (`UXN=1`)-rechten. Omdat de ARM64-MMU de doorsnede van Stage-1- en Stage-2-rechten afdwingt, vangt de hardware rechtenfouten op exacte 4 KB-grenzen af.
- **Systeemaanroepval**: Een `SVC #0` van gast-EL0 wordt naar EL1 `VBAR_EL1` onderschept, schrijft registers weg naar de gedeelde 4 KB `CommPage` en voert `HVC #0` uit om vanuit `hv_vcpu_run` terug te keren naar de Go Sentry-thread.

### 3. Windows opt-in user-mode-engine: `platform/systrap` (`winsystrap`)

Wanneer hardwarevirtualisatie niet beschikbaar is (bijvoorbeeld binnen geneste cloud-VM's), draait `winsystrap` **vertrouwde** gastworkloads in user mode op `windows/amd64` en `windows/arm64`. Omdat Windows geen kernel-systeemaanroepval biedt die vergelijkbaar is met Linux `seccomp`, faalt `--backend=auto` gesloten wanneer WHP ontbreekt, tenzij u expliciet kiest voor `--backend=systrap` of `-allow-unconfined-systrap`:

- **Hardware-`CR3`- / `TTBR0_EL1`-isolatie**: Gastthreads draaien binnen geïsoleerde stub-subprocessen die worden opgestart vanuit een gegenereerde uitvoerbare bestand van 1 KB (`stubimage_xplat.go`), beperkt door een Low-Integrity-token en een Job Object.
- **Patchen van binaries ter plaatse & `winSysmsg` IPC**: Op `amd64` vervangt de patcher (`patcher_amd64_xplat.go`) 2-byte-`syscall`-instructies (`0f 05`) door 5-byte-`jmp rel32`-sprongen (of `CC 90`-breakpointvallen wanneer een venster van 5 bytes niet beschikbaar is) naar een eiland met een snel pad. Op `arm64` wordt `svc #0` gepatcht met een `B`-branch naar een eilandslot. Het eiland schrijft registers weg naar de gedeelde `winSysmsg`-pagina en synchroniseert met de Sentry via `WaitOnAddress` en `WakeByAddressSingle`, terwijl niet-gepatchte traps en paginafouten stoppen op een Windows Debug Object (`WaitForDebugEventEx`).

### 4. Linux- en Android-user-mode-engine: `platform/systrap`

Op `linux/amd64`, `linux/arm64` (zowel met 4 KiB- als 16 KiB-host-pagina's, via `subblock_xplat.go`) en `android/arm64` (verpakt als `librungvx.so` in `gvx-android.aar`), draait `systrap` gastthreads (`sysmsg`) die gastsysteemaanroepen onderscheppen via `SECCOMP_RET_TRAP` (`SIGSYS`) en `syscall`-plaatsen binair patchen naar een trampoline in gedeeld geheugen (`sysmsg`), gesynchroniseerd via `SYS_FUTEX`. Tegelijkertijd voert een stub-`syscallThread` (`syscall_thread.go`) adresruimtebewerkingen uit (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Wanneer `gvx` draait binnen een externe `gVisor` (`runsc`) of `rungvx`-sandbox waarin de enkele `SECCOMP_FILTER_FLAG_NEW_LISTENER`-slot `EBUSY` retourneert, schakelt `gvx` `syscallThread` automatisch over naar een futex-lus in gedeeld geheugen (`_RUN_SYSCALL_LOOP`), zoals beschreven in [deel 3 van deze serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Hoe `gvx` gast-Linux-systeemaanroepen koppelt aan virtuele subsystemen en host-handles

Zodra een platformengine een gast-`SYSCALL` (`amd64`) of `SVC #0` (`arm64`)-instructie onderschept en de gastregisters naar de 4 KB-gedeelde pagina schrijft (`CommPage`, `sysmsg` of `winSysmsg`), keert de besturing terug naar de Go `Sentry`-taakgoroutine (`pkg/sentry/kernel/task_syscall.go`). In plaats van Linux-systeemaanroepen door te sturen naar de onderliggende host-besturingssysteemkernel, slaat `Task.doSyscall()` de oorspronkelijke registertoestand op (`SyscallSaveOrig()`), evalueert eventuele in-gast BPF `seccomp`-filters en `ptrace`-stops, en verzendt het systeemaanroepnummer via `linux.AMD64` of `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, die ongeveer 370 Linux-systeemaanroepen dekt) naar vier interne domeinen:

![Hoe gvx Linux-systeemaanroepen van de gast koppelt aan subsystemen en het host-besturingssysteem](/assets/images/gvx/gvx-syscall-mapping.png)

| Systeemaanroepdomein                    | Representatieve Linux-systeemaanroepen van de gast                                                                          | Interne `gvx`-subsysteem (`pkg/sentry`)                                                                                        | Interactie met de host-OS-grens (na `hostlockdown`)                                                                                                                                         |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Proces, namespace, mount & sync**  | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuele credentials, futex-tabel en in-memory `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nul host-systeemaanroepen** (100% in-memory Go-status; volledig onzichtbaar voor het host-besturingssysteem)                                                                              |
| **B. Virtueel geheugen (`MM`)**         | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB VMA-boom) & `pgalloc.MemoryFile`                                                                      | Bidirectionele 4 KB-paginatabelupdates via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, of stub-`mmap`/`mprotect`                                                                            |
| **C. Bestand & opslag (`VFS2`)**        | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem`-mounttabelrouter (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | Bidirectionele `pread`/`pwrite` op 1 vastgezette `.erofs`-FD of 1 `.ext4`-FD, begrensde relatieve paden op `*os.Root`, of `gvx-ctrl/2` RPC                                                  |
| **D. Netwerken & Netfilter**            | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Gebruikersruimte-`pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                | Verkeer binnen de sandbox gebruikt **nul host-systeemaanroepen**; extern verkeer wordt gekoppeld aan `net.Dial`/`net.Listen` (`-net=nat`, optioneel `--nat-policy-file` & bandbreedtelimieten) of 1 UDP-socket (`-net=wg`) |

Wanneer de handler `(rval, ctrl, err)` retourneert, zet `Task.doSyscallInvoke()` elke fout om in een negatieve Linux-`errno` (`-ExtractErrno(err, sysno)`), schrijft de retourwaarde terug naar de gedeelde registerpagina (`RAX` op `amd64`, `X0` op `arm64`) en hervat de gastuitvoering.

---

## Opslag (`VFS2`), tweesporig netwerken (`netstack`) en live-besturing

Alle bestands- en netwerkbewerkingen van de gast worden afgehandeld binnen de Go `Sentry` via `VFS2`-bestandssystemen en twee `pkg/netbackend`-sporen:

![gvx VFS2-opslagengines en tweesporig netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Opslagengine          | Mountrol in `gvx`                                                        | Ondersteunende host-bron               | Host-`openat`- / `NtCreateFile`-aanroepen tijdens uitvoering | Windows Defender (`WdFilter.sys`) scans per bestand |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -----------------------------------------------------------: | --------------------------------------------------: |
| **`fsimpl/erofs`**    | Alleen-lezen OCI-imageonderlagen                                         | Enkel `<sha256>.erofs`-bestand per laag |                                                         `0` |                                                 `0` |
| **`fsimpl/ext4lite`** | Benoemde volumes (`-v name:/path`), `-rootfs-volume`, `type=overlay`-lagen | Enkel `<name>.ext4`-bestand per volume |                                                         `0` |                                                 `0` |
| **`fsimpl/hostfs`**   | Host-bind-mounts (`-workspace`, `-v /host:/guest`, mounts van enkele bestanden) | Vastgezette `*os.Root`-host-handle     |                                         `O(depth)` per ongecachte open |                                  `1` per host-bestand sluiting |

### Waarom `ext4lite` belangrijk is voor Docker, Kubernetes en pakketbeheerders

Het uitpakken of schrijven van tienduizenden containerbestanden rechtstreeks naar Windows NTFS of macOS APFS activeert antivirus-minifilter-scans (`WdFilter.sys`), botsingen in hoofdlettergevoeligheid en ontbrekende uitgebreide POSIX-attributen.

`pkg/sentry/fsimpl/ext4lite` implementeert een zuiver Go-`ext4`-bestandssysteem binnen één vooraf geopend host-bestand (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` op Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` op macOS, of `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` op Linux en Android; overschrijven met `-volume-dir` of `GVX_VOLUME_DIR`) met:

- **4 KiB-blokken en dynamische blokgroepen van 16 MiB (`meta_bg`, tot 64 TiB)**: Groeit dynamisch zonder vertragingen door sparse-bestandsallocatie (`fallocate` op Linux, `fcntl(F_PREALLOCATE)` op macOS, `FileAllocationInfo` op Windows), ondersteunt `size=`-groeilimieten en `ephemeral`-scratchvolumes, ponst vrijgekomen gaten online (`FITRIM`) en comprimeert ongebruikte achterste groepen bij een schone unmount of via `rungvx volume compact`.
- **JBD2-journaal in ordered-mode (inode 8) en gedeelde locks**: Atomaire transactiecommits met CRC-32-checksums en revoke-blokken, `fsckLite`-herstel, `cgroup2` `io.stat`- / `/proc/diskstats`-tellers en `LOCK_SH`-alleen-lezen-locks die copy-on-write-volumebranching mogelijk maken (`--mount type=overlay,src=base,upper=branch,dst=/path`), evenals persistente root-bestandssystemen (`-rootfs-volume`).
- **Ondersteuning voor `overlayfs`-bovenlagen**: Implementeert de uitgebreide attributen `trusted.overlay.*` en `security.capability`, whiteouts van tekenapparaten (`0:0`), rapportage van `d_type`-directoryinvoer en `RENAME_EXCHANGE`.

### Live-besturing (`gvx-ctrl/2`), checkpoint/restore en extensies

Recente `gvx`-releases breiden het model met één proces uit met lifecycle-hulpmiddelen die veilig zijn voor vergrendeling:

- **Live-besturing (`gvx-ctrl/2`)**: Het binden van `-S`/`--control-socket` (of `--name NAME --control`) vóór vergrendeling maakt `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, live `update` (geheugen, CPU-quota, PID's, LAN-isolatie, NAT-bandbreedte, tunables), `port` / `port-forward`, `unix-forward`, `net-policy` en door de client geleverde `mount serve` (`fsimpl/rpcfs`) mogelijk, zonder de host-beperkingen te verzwakken.
- **Checkpoint en restore die veilig zijn voor vergrendeling**: Het vooraf openen van `-checkpoint-dir` en `-S` stelt `rungvx checkpoint` in staat het volledige gastgeheugen, de taakstatus, mounts en netwerk-namespaces vast te leggen in een bundel van 4 bestanden (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) en deze te hervatten in een nieuw vergrendeld proces via `rungvx restore`.
- **Sandbox Extension SPI (`ext/`-submodule)**: Houdt de kern-`rungvx`-binary puur Go (`CGO_ENABLED=0`), terwijl compileertijd-opt-in-extensies mogelijk blijven, zoals headless macOS-GPU-rendering (`ext/cmd/rungvx` gebouwd met `-tags ext_gpu`, met ondersteuning voor `-gpu=venus` en `-gpu=virgl` via `gvx-gpu-renderer`). Voer `rungvx version -V` uit om gecompileerde buildopties en extensies te inspecteren.
- **SDK-opslag, netwerken en slanke releasepackaging (`v0.25`–`v0.27`)**: Ondersteunt externe `hostfs`-metadatamappen (`WorkspaceMetaDir`, `Mount.MetaDir`), opt-in ingesloten native host-symlinks (`--mount ...,symlinks=contained`), door de embedder geleverde L3-pakketlinks (`NetModeLink` / `Config.LinkConn`), gedeelde `LayerCache`-instanties met persistente `.erofs.id`-verificatiecaching, en release-builds zonder dode methoden (`tools/slimlink`, die de archiefgrootte met 13%–14% verkleinen).

---

## Praktische workloads: Docker Engine, Kubernetes (`k3s` + `Calico`) en Go SDK

### `rungvx` installeren: SLSA-geattesteerde vooraf gebouwde releases of `go install`

U kunt een vooraf gebouwd `rungvx`-archief downloaden voor `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` of `android/arm64` (`gvx-android.aar`) via [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (elk gebouwd door de SLSA-releasepipeline met een Sigstore-provenancebundel en `SHA256SUMS`), of direct vanuit de broncode installeren met Go `1.27.4+` (`go install`). Voor een grafische interface op macOS of Windows, zie de door de community onderhouden app [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Opmerking over hernoeming van de CLI**: De zelfstandige CLI-binary en het Go-toegangspunt-pakket zijn in `v0.23` hernoemd van `rungv` (`z.gfire.dev/gvx/cmd/rungv`) naar `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`).

```sh
# Optie A: Download de nieuwste vooraf gebouwde release (detecteert OS/architectuur automatisch; verifieert SHA-256)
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

# Optioneel: verifieer SLSA-provenance als GitHub CLI (gh) is geïnstalleerd
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Optie B: Installeer direct via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Op macOS (`darwin/arm64`) is het vooraf gebouwde releasearchief al ondertekend met de `com.apple.security.hypervisor`-entitlement (`xattr -d com.apple.quarantine ./rungvx` verwijdert de quarantaine van de browser). Als u lokaal bouwt met `go install` of `go build` op macOS, onderteken dan de binary met `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Een niet-geprivilegieerde Docker Engine uitvoeren (`docker:dind`)

Volg [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md). U kunt een ongewijzigde `docker:dind`-container binnen `rungvx` uitvoeren op Windows, macOS of Linux en deze besturen met uw host-`docker`-CLI:

```sh
# 1. Maak de hostmap voor de doorgestuurde Unix-socket aan
mkdir -p ~/.gvx

# 2. Start docker:dind binnen een gvx-sandbox met een ext4lite-volume
#    --auto-publish bindt automatisch `docker run -p` / Compose-poorten op 127.0.0.1
#    (of vervang --auto-publish door statische `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Richt in een tweede terminal uw host-`docker`-CLI op de socket van de sandbox (voeg `--host-ca-certs` toe aan `rungvx run` wanneer u achter een zakelijke TLS-inspecterende proxy werkt):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Uitvoer: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Kubernetes (`k3s` + `Calico`) uitvoeren in niet-geprivilegieerde sandboxes

Volg [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md). Omdat `gvx` `/dev/kmsg`, `cgroup` v2 (`memory.max`-OOM-killer, `cpu.max`-bandbreedtebeperking, `pids.max` en `io.stat`), `/proc/diskstats`, `wireguard`- en `vxlan`-netlink-apparaten, `ipset` en `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`) implementeert, bereikt een ongewijzigde `rancher/k3s`-image de status `Ready` binnen één `rungvx`-proces:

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

U kunt ook meerdere `gvx`-nodes via WireGuard laten samenvoegen (`flannel-backend=wireguard-native` of een `wg0`-mesh) met embedded `etcd` in high availability, of **Calico** draaien (`calico-vxlan.yaml` met `FELIX_IPTABLESBACKEND=Legacy`) om Kubernetes `NetworkPolicy` volledig in user space af te dwingen.

### 3. Linux-containers in Go insluiten via `z.gfire.dev/gvx/pkg/gvx`

Go-applicaties kunnen Linux-containers rechtstreeks insluiten zonder een externe containerdaemon:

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

## Verder lezen in deze serie

1. **[gvx: Linux-containers, Docker en Kubernetes uitvoeren in één niet-geprivilegieerd proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (dit bericht)
2. **[Docker, docker build en docker compose uitvoeren zonder root of user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hoe u `docker:dind` opstart in vergrendelde sandboxes waar `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` en `/dev/fuse` zijn geblokkeerd.
3. **[Docker-in-Docker uitvoeren binnen gVisor en geneste sandboxes met gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Waarom `apt-get install docker.io` en geneste `runsc` binnen `gVisor` falen door vijf kernelbarrières, en hoe `gvx` geneste `docker:dind` uitvoert met een futex-lus in gedeeld geheugen.
4. **[Snelle geïsoleerde Docker-omgevingen voor RL-rollouts van AI-agents met gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Het schalen van `SWE-bench`- en reinforcement-learning-rollouts van agents met honderden parallelle niet-geprivilegieerde `docker:dind`-instanties en copy-on-write `.ext4`-volumereset van 100 milliseconden.
