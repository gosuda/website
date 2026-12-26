---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Att köra Linux Containers, Docker och Kubernetes i en enda Unprivileged Process'
description: Teknisk översikt över gvx (rungvx CLI och Go SDK), en säkerhetshärdad, plattformsoberoende container runtime byggd på gVisor user-space kernel som säkert kör Linux-containrar, Docker-in-Docker och multi-node HA Kubernetes i en enda oprivilegierad process över Windows, macOS, Linux och Android.
language: sv
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Inledning: Säkerhetshärdade containrar utan root eller värddaemoner

Att köra Linux-containrar, `docker build` eller Kubernetes på en utvecklingsmaskin, en CI-runner eller en multitenant molnnod innebär vanligtvis en obekväm säkerhetsavvägning:

- På **Linux** kräver standardmässiga OCI-runtimes (`runc`, `crun`, `runsc`) antingen `root`-behörighet, exponering av värdens `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`) eller användarnamnrymder (`unshare(CLONE_NEWUSER)`), vilka utökar värdkärnans attackyta.
- På **Windows** och **macOS** startar containermotorer (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) en fullständig Linux-kärna i en virtuell maskin via WSL2, Hyper-V eller `Virtualization.framework` och kör en persistent bakgrundsdaemon inne i den virtuella maskinen.

**[gvx](https://github.com/gfire-sigs/gvx)** (kommandoradsverktyget `rungvx` och Go-SDK:t `z.gfire.dev/gvx/pkg/gvx`) erbjuder ett **säkert alternativ utan privilegier**. Det är byggt som en uppströmsspårbar fork av Googles **gVisor**, en Linux-kärna i användarutrymme (`Sentry`) och en nätverksstack i användarutrymme (`netstack`), med en granskad skillnad på `< 5.0%` mot veckovisa uppströmsutgåvor. `gvx` kör oförändrade `linux/amd64`- och `linux/arm64`-ELF64-binärer samt OCI-containrar direkt inne i **en enda, icke-privilegierad och självlåst värdprocess** på Windows, macOS, Linux och Android.

> **Säkerhetsgaranti (försvar på djupet i tre ringar)**: `gvx` försvagar aldrig värdoperativsystemets säkerhetsgränser, installerar aldrig kärndrivrutiner och kräver aldrig `root`, `sudo`, `--privileged` på värden eller `CLONE_NEWUSER`. Innan en enda gäst-instruktion körs låser `gvx` ner sin egen värdprocess med hjälp av Windows Untrusted/Restricted Tokens och Job Objects, macOS Seatbelt (`deny default`) eller Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Alla systemanrop från gästen, virtuella `UID 0`-privilegier, monteringar (`VFS2`) och nätverkstabeller (`netstack`) är strikt begränsade inom den minnessäkra Go-kärnan `Sentry`.

| Runtime                    | Värdoperativsystem                                                 |        Kallstart | Minnesavtryck    | Admin eller `sudo` krävs | Bakgrunds-VM-daemon | Direkt körning av OCI-avbildning |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :----------------------- | :------------------ | :------------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) och macOS (`arm64`)                     |    `~12 till 20 ms` |        `~30 MiB` | Nej                      | Nej                 | Ja                               |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (endast opt-in) |     `~2 till 50 ms` |        `~31 MiB` | Nej                      | Nej                 | Ja                               |
| **WSL2 / Docker Desktop**  | Windows och macOS                                                  |  `800 till 2500 ms` |      `> 512 MiB` | Ja (initial konfiguration) | Ja                | Kräver daemon                    |
| **QEMU (fullt systemläge)** | Windows och macOS                                                 | `1500 till 4000 ms` |      `> 256 MiB` | Nej                      | Nej                 | Kräver diskavbildning            |

Ingen Linux-kärna i en virtuell maskin startar på Windows eller macOS. Ingen bakgrundsdaemon körs på värden. Inga `root`, `sudo`, användarnamnrymder (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP`-drivrutiner eller `CAP_NET_ADMIN`-privilegier krävs på värdoperativsystemet. Inne i den icke-privilegierade processen kör `gvx` **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` och **högtillgänglig Kubernetes med flera noder (`k3s` med inbäddad `etcd` och `Calico` CNI)**.

---

## Containerlivscykel och låsning av värd med tre ringar

Varje `gvx`-sandlåda körs inom en enda icke-privilegierad värdprocess och genomdriver en livscykel i tre faser: föröppning av alla nödvändiga värdfildeskriptorer och sockets, låsning av värdprocessen via `pkg/hostlockdown` och inträde i den interna exekveringsloopen i `Sentry`.

![gvx containerlivscykel och självlåsning av värd](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Innan kontrollen överförs till den första gästinstruktionen föröppnar `gvx` sina cachade `.erofs`-avbildningslagerdeskriptorer, `.ext4`-volymfildeskriptorer, `/workspace`-handtaget `*os.Root`, kontroll- och checkpointdeskriptorer (`-S`, `-checkpoint-dir`) samt värdens nätverkssockets, och anropar därefter `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Anropar `AdjustTokenPrivileges` med `SE_PRIVILEGE_REMOVED` för att ta bort privilegier på plats, startar låsta hjälptrådar `winMountBroker` och `winNetBroker`, binder restriktiva trådtokens med `NULL_SID` via en bakgrundssvepare, sänker den **primära token själv till Untrusted-integritet (`S-1-16-0`)**, tilldelar processen till ett anonymt Job Object med `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` och `JOB_OBJECT_UILIMIT_ALL` samt aktiverar `DisallowWin32kSystemCalls = 1` via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fäster `GOMAXPROCS`, sätter `RLIMIT_NPROC = 0` och tillämpar en Seatbelt-profil som börjar med `(version 1)(deny default)` och blockerar `process-fork`, `process-exec*`, obundna `file-*`-öppningar och obehöriga bindningar (tillåter endast explicita monteringssökvägar samt `localhost:*`-bindningar när `--auto-publish` eller `--dynamic-ports` är aktiva).
3. **Linux och Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Tillämpar en **Landlock-regeluppsättning (ABI v1–v5)** avgränsad till monterade värdsökvägar över alla trådar, sätter `PR_SET_NO_NEW_PRIVS` och installerar Sentrys BPF-`seccomp`-tillåtelselista över alla trådar (`SECCOMP_FILTER_FLAG_TSYNC`) med explicita `EPERM`-regler för `execve`, `execveat`, `clone`, `openat` och `socket`. (På Android upptäcker `pkg/hostlockdown` Zygotes `seccomp`-filter, hoppar över Landlock och förlitar sig på SELinux-domäner per UID.)

---

## Plattformsoberoende avlyssning av systemanrop och 4 KB-paging (`pkg/sentry/platform`)

Linux ELF64-binärer förutsätter en minnessidgranularitet på 4 KB (`0x1000`) för segmentmappningar med `mmap(MAP_FIXED)`. Windows `VirtualAlloc` och `MapViewOfFile3` kräver dock 64 KB (`0x10000`) justering, och Apple Silicon-macOS (`darwin/arm64`), Linux `arm64`-kärnor med 16 KB samt Android 16 använder 16 KB (`0x4000`) värdsidor. Dessutom kräver varje operativsystem en annan mekanism för att avlyssna Linux-instruktionerna `SYSCALL` (`amd64`) och `SVC #0` (`arm64`) utan att starta en virtuell Linux-maskin.

`gvx` löser båda problemen över exekveringsbackends som implementerar `pkg/sentry/platform.Context` (väljs via `--backend=auto|whpx|hvf|systrap`, medan `--platform linux/ARCH` väljer OCI-avbildningens arkitektur):

![gvx plattformens avlyssning av systemanrop och 4 KB-paging](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows hårdvarumotor: `platform/whpx` (`WinHvPlatform.dll`)

På `windows/amd64` och `windows/arm64` skapar `platform/whpx` (som delar `platform/hvcommon` med `hvf`) en lättviktig hypervisor-partition via `WHvCreatePartition` utan att starta en gäst-OS-kärna:

- **Avkopplare för 64 KB-till-4 KB-paging**: `whpx` registrerar varje arena i `pgalloc.MemoryFile` hos partitionen en gång via `WHvMapGpaRange`. Efterföljande anrop till `MapFile` och `Unmap` ändrar endast gästsidtabellerna inne i partitionen och upprätthåller exakta 4 KB-behörigheter `R/W/X` trots Windows allokeringsgranularitet på 64 KB.
- **Registerutbyte utan API-anrop via `CommPage`**:
  - På `amd64` går gästens Ring-3 `SYSCALL` in i en Ring-0-stub `MSR_LSTAR` inne i partitionen (`stubgen_x86.go`), som sparar de snabba systemanropens GPR:er (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) i en delad 4 KB `CommPage` och kör `HLT` för att avsluta `WHvRunVirtualProcessor`.
  - På `arm64` går gästens EL0 `SVC #0` in i EL1-vektorerna (`stubgen_a64.go`), sparar `X0..X8, SP_EL0, ELR_EL1, PSTATE` i `CommPage` och läser från en obackad GPA-nolla för att utlösa ett minnesavbrott tillbaka till Sentry.

### 2. macOS hårdvarumotor: `platform/hvf` (`Hypervisor.framework`)

På Apple Silicon (`darwin/arm64`; Intel-Mac-datorer stöds inte) kör `platform/hvf` containertrådar inom `Hypervisor.framework`-vCPU:er (`hv_vm_create`, `hv_vcpu_run`):

- **Tvåstegs MMU-översättning från 4 KB över 16 KB**: Steg 2 (`hv_vm_map`) mappar minnesfilsdelar om 1 GiB till adressrymden för mellanliggande fysiska adresser (IPA) en gång med 16 KB granularitet för värdsidor och med `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Inne i vCPU:n konfigurerar EL1-stubben `bluepill` (`bluepill_arm64.go`) `TCR_EL1.TG0 = 0b00` (4 KB-granulat) i `TTBR0_EL1` och fyller i 4 KB-sidtabellposter för steg 1 med exakta behörigheter `R-X` eller `RW-` (`UXN=1`). Eftersom ARM64-MMU:n upprätthåller snittet av behörigheterna i steg 1 och steg 2 fångar hårdvaran behörighetsfel vid exakta 4 KB-gränser.
- **Avlyssning av systemanrop**: Gästens EL0 `SVC #0` fångas av EL1 `VBAR_EL1`, sparar register i den delade 4 KB `CommPage` och kör `HVC #0` för att återvända från `hv_vcpu_run` till Go-tråden för Sentry.

### 3. Windows användarlägesmotor med opt-in: `platform/systrap` (`winsystrap`)

När hårdvarukonfigurerad virtualisering inte är tillgänglig (till exempel inne i kapslade molnvirtuella maskiner) kör `winsystrap` **betrodda** gästarbetsbelastningar i användarläge på `windows/amd64` och `windows/arm64`. Eftersom Windows inte erbjuder någon kärnfälla för systemanrop som är jämförbar med Linux `seccomp` misslyckas `--backend=auto` stängt när WHP saknas, om du inte uttryckligen väljer att aktivera `--backend=systrap` eller `-allow-unconfined-systrap`:

- **Hårdvaruisolering av `CR3` / `TTBR0_EL1`**: Gästtrådar körs inne i isolerade stubbunderprocesser som startas från en genererad körbar fil på 1 KB (`stubimage_xplat.go`), begränsade av en token med Low Integrity och ett Job Object.
- **Binärpatchning på plats och IPC via `winSysmsg`**: På `amd64` ersätter patcharen (`patcher_amd64_xplat.go`) 2-byte-instruktionerna `syscall` (`0f 05`) med 5-byte-hopp `jmp rel32` (eller `CC 90`-brytpunktsfällor när ett 5-byte-fönster inte finns tillgängligt) till en snabbvägsö. På `arm64` patchas `svc #0` med en `B`-gren till en öplats. Ön sparar register i den delade `winSysmsg`-sidan och synkroniseras med Sentry via `WaitOnAddress` och `WakeByAddressSingle`, medan opatchade fällor och sidfel stoppas på ett Windows Debug Object (`WaitForDebugEventEx`).

### 4. Användarlägesmotor för Linux och Android: `platform/systrap`

På `linux/amd64`, `linux/arm64` (både 4 KiB- och 16 KiB-värdsidor, via `subblock_xplat.go`) och `android/arm64` (paketerad som `librungvx.so` i `gvx-android.aar`) kör `systrap` gästtrådar (`sysmsg`) som fångar gästens systemanrop via `SECCOMP_RET_TRAP` (`SIGSYS`) och binärpatchar platser för `syscall` till en trampolin i delat minne (`sysmsg`), synkroniserad via `SYS_FUTEX`. Samtidigt utför en stubbad `syscallThread` (`syscall_thread.go`) operationer på adressrymden (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). När `gvx` körs inuti en yttre `gVisor` (`runsc`) eller `rungvx`-sandlåda där den enda platsen `SECCOMP_FILTER_FLAG_NEW_LISTENER` returnerar `EBUSY`, växlar `gvx` automatiskt `syscallThread` till en futex-loop i delat minne (`_RUN_SYSCALL_LOOP`), vilket beskrivs i [del 3 av denna serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Hur `gvx` mappar gästens Linux-systemanrop till virtuella delsystem och värdhandtag

När en plattformsmotor har fångat en gästinstruktion `SYSCALL` (`amd64`) eller `SVC #0` (`arm64`) och skrivit gästregistren till den delade 4 KB-sidan (`CommPage`, `sysmsg` eller `winSysmsg`), återgår kontrollen till Go-goroutinen för uppgiften i `Sentry` (`pkg/sentry/kernel/task_syscall.go`). I stället för att vidarebefordra Linux-systemanrop till värdoperativsystemets underliggande kärna sparar `Task.doSyscall()` det ursprungliga registertillståndet (`SyscallSaveOrig()`), utvärderar eventuella BPF-`seccomp`-filter och `ptrace`-stopp i gästen och skickar systemanropsnumret via `linux.AMD64` eller `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, som täcker cirka 370 Linux-systemanrop) till fyra interna domäner:

![Hur gvx mappar gästens Linux-systemanrop till delsystem och värdoperativsystemet](/assets/images/gvx/gvx-syscall-mapping.png)

| Domän för systemanrop                   | Representativa Linux-systemanrop i gästen                                                                                   | Internt `gvx`-delsystem (`pkg/sentry`)                                                                                         | Interaktion med värdens OS-gräns (efter `hostlockdown`)                                                                                                                                                  |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Process, namnrymd, montering och synk** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuella inloggningsuppgifter, futex-tabell och `VFS2` i minnet (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Noll systemanrop till värden** (100 % tillstånd i Go-minnet; helt osynligt för värdoperativsystemet)                                                                                                     |
| **B. Virtuellt minne (`MM`)**           | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (VMA-träd med 4 KB) och `pgalloc.MemoryFile`                                                                | Dubbelriktade uppdateringar av 4 KB-sidtabeller via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` eller stubbens `mmap`/`mprotect`                                                                         |
| **C. Fil och lagring (`VFS2`)**         | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Monteringstabellens router `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)         | Dubbelriktade `pread`/`pwrite` mot 1 fast `.erofs`-FD eller 1 `.ext4`-FD, avgränsade relativa sökvägar på `*os.Root` eller `gvx-ctrl/2`-RPC                                                              |
| **D. Nätverk och Netfilter**            | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` i användarutrymme (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)              | Trafik inom sandlådan använder **noll systemanrop till värden**; extern trafik mappas till `net.Dial`/`net.Listen` (`-net=nat`, valfri `--nat-policy-file` och bandbreddsbegränsningar) eller 1 UDP-socket (`-net=wg`) |

När hanteraren returnerar `(rval, ctrl, err)` omvandlar `Task.doSyscallInvoke()` eventuella fel till ett negativt Linux-`errno` (`-ExtractErrno(err, sysno)`), skriver returvärdet tillbaka till den delade registersidan (`RAX` på `amd64`, `X0` på `arm64`) och återupptar gästens exekvering.

---

## Lagring (`VFS2`), nätverk med två spår (`netstack`) och livekontroll

All gästens fil- och nätverksoperationer hanteras inne i Go-`Sentry` via `VFS2`-filsystem och två spår i `pkg/netbackend`:

![gvx VFS2-lagringsmotorer och nätverksstack med två spår](/assets/images/gvx/gvx-storage-netstack.png)

| Lagringsmotor         | Monteringsroll i `gvx`                                                   | Underliggande värdresurs               | Anrop av värdens `openat` / `NtCreateFile` under körning | Windows Defender (`WdFilter.sys`) skanningar per fil |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -------------------------------------------------------: | ---------------------------------------------------: |
| **`fsimpl/erofs`**    | Skrivskyddade nedre lager för OCI-avbildningar                           | En enda `<sha256>.erofs`-fil per lager |                                                    `0` |                                                  `0` |
| **`fsimpl/ext4lite`** | Namngivna volymer (`-v name:/path`), `-rootfs-volume`, `type=overlay`-lager | En enda `<name>.ext4`-fil per volym    |                                                    `0` |                                                  `0` |
| **`fsimpl/hostfs`**   | Bind-monteringar från värden (`-workspace`, `-v /host:/guest`, monteringar av enskilda filer) | Fastlåst `*os.Root`-handtag på värden |                                         `O(djup)` per ocachad öppning |                                `1` per stängning av värdfil |

### Varför `ext4lite` är viktigt för Docker, Kubernetes och pakethanterare

Att extrahera eller skriva tiotusentals containerfiler direkt till Windows NTFS eller macOS APFS utlöser skanningar av antivirusets minifilter (`WdFilter.sys`), kollisioner på skiftlägeskänslighet och saknade utökade POSIX-attribut.

`pkg/sentry/fsimpl/ext4lite` implementerar ett rent Go-baserat `ext4`-filsystem inuti en enda förhandsöppnad värdfil (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` på Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` på macOS eller `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` på Linux och Android; kan åsidosättas med `-volume-dir` eller `GVX_VOLUME_DIR`) med:

- **Block om 4 KiB och dynamiska blockgrupper om 16 MiB (`meta_bg`, upp till 64 TiB)**: Växer dynamiskt utan stopp orsakade av allokering av glesa filer (`fallocate` på Linux, `fcntl(F_PREALLOCATE)` på macOS, `FileAllocationInfo` på Windows), stöder tillväxtgränser med `size=` och tillfälliga arbetsvolymer med `ephemeral`, gör frigjorda hål online (`FITRIM`) och komprimerar oanvända avslutande grupper vid ren avmontering eller via `rungvx volume compact`.
- **JBD2-journal i ordnat läge (inod 8) och delade lås**: Atomära transaktionsbekräftelser med CRC-32-kontrollsummor och återkallningsblock, återställning med `fsckLite`, räknare `io.stat` för `cgroup2` och `/proc/diskstats` samt `LOCK_SH`-lås för skrivskyddade volymer som möjliggör grenar av volymer med copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`) samt persistenta rotfilsystem (`-rootfs-volume`).
- **Stöd för övre lager i `overlayfs`**: Implementerar utökade attribut `trusted.overlay.*` och `security.capability`, teckenenhetsvitlistor (`0:0`), rapportering av poster i kataloger med `d_type` och `RENAME_EXCHANGE`.

### Livekontroll (`gvx-ctrl/2`), checkpoint/återställning och tillägg

Senaste `gvx`-utgåvorna utökar modellen med en enda process med verktyg för livscykelhantering som är säkra efter låsning:

- **Livekontroll (`gvx-ctrl/2`)**: Att binda `-S`/`--control-socket` (eller `--name NAME --control`) före låsning möjliggör `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, livesparande `update` (minne, CPU-kvot, PID:er, LAN-isolering, NAT-bandbredd, justerbara parametrar), `port` / `port-forward`, `unix-forward`, `net-policy` och klientbetjänad `mount serve` (`fsimpl/rpcfs`) utan att försvaga begränsningarna på värden.
- **Checkpoint och återställning efter låsning**: Förhandsöppning av `-checkpoint-dir` och `-S` gör det möjligt för `rungvx checkpoint` att ta en ögonblicksbild av hela gästminnet, uppgiftstillståndet, monteringarna och nätverksnamnrymderna i ett paket med 4 filer (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) och återuppta det i en ny låst process via `rungvx restore`.
- **SPI för sandlådetillägg (undermodulen `ext/`)**: Håller den centrala binären `rungvx` ren i Go (`CGO_ENABLED=0`) samtidigt som den tillåter tillägg som väljs vid kompilering, till exempel GPU-rendering på macOS utan skärm (`ext/cmd/rungvx` byggd med `-tags ext_gpu`, med stöd för `-gpu=venus` och `-gpu=virgl` via `gvx-gpu-renderer`). Kör `rungvx version -V` för att granska kompilerade byggalternativ och tillägg.
- **Lagring och nätverk i SDK samt paketering av slimmade utgåvor (`v0.25`–`v0.27`)**: Stöder externa metadatakataloger för `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), valfria inneslutna symboliska länkar på värden (`--mount ...,symlinks=contained`), L3-paketlänkar tillhandahållna av inbäddaren (`NetModeLink` / `Config.LinkConn`), delade `LayerCache`-instanser med persistent cachning av verifiering av `.erofs.id` samt byggen utan oanvända metoder (`tools/slimlink`, vilket minskar arkivstorleken med 13 %–14 %).

---

## Praktiska arbetsbelastningar: Docker Engine, Kubernetes (`k3s` + `Calico`) och Go-SDK

### Installera `rungvx`: SLSA-attesterade förbyggda utgåvor eller `go install`

Du kan ladda ned ett förbyggt arkiv med `rungvx` för `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` eller `android/arm64` (`gvx-android.aar`) från [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (vart och ett byggt av SLSA-releasepipelinen med ett Sigstore-provenanspaket och `SHA256SUMS`), eller installera direkt från källkod med Go `1.27.4+` (`go install`). För ett grafiskt gränssnitt på macOS eller Windows, se appen [GVX Desktop](https://github.com/ironpark/gvx-desktop) som underhålls av communityn.

> **Notering om namnbyte av CLI**: Den fristående CLI-binären och Go-ingångspaketet döptes om från `rungv` (`z.gfire.dev/gvx/cmd/rungv`) till `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) i `v0.23`.

```sh
# Alternativ A: Ladda ned den senaste förbyggda utgåvan (identifierar OS/arkitektur automatiskt; verifierar SHA-256)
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

# Valfritt: verifiera SLSA-provenans om GitHub CLI (gh) är installerat
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Alternativ B: Installera direkt via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> På macOS (`darwin/arm64`) är det förbyggda releasearkivet redan signerat med behörigheten `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` rensar karantänsmarkeringen från webbläsaren). Om du bygger lokalt med `go install` eller `go build` på macOS måste du signera binären med `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Köra en icke-privilegierad Docker Engine (`docker:dind`)

Enligt [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) kan du köra en oförändrad `docker:dind`-container inne i `rungvx` på Windows, macOS eller Linux och styra den med din `docker`-CLI på värden:

```sh
# 1. Skapa värdkatalogen för det vidarebefordrade Unix-uttaget
mkdir -p ~/.gvx

# 2. Starta docker:dind inne i en gvx-sandlåda med en ext4lite-volym
#    --auto-publish binder automatiskt `docker run -p` / Compose-portar till 127.0.0.1
#    (eller ersätt --auto-publish med statisk `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

I en andra terminal pekar du din `docker`-CLI på värden mot sandlådans uttag (lägg till `--host-ca-certs` till `rungvx run` när du arbetar bakom en företagsproxy som granskar TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Utdata: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Köra Kubernetes (`k3s` + `Calico`) i icke-privilegierade sandlådor

Enligt [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md): eftersom `gvx` implementerar `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM-dödaren, `cpu.max` bandbreddsstrypning, `pids.max` och `io.stat`), `/proc/diskstats`, nätverksenheterna `wireguard` och `vxlan` via netlink, `ipset` samt `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`) når en oförändrad `rancher/k3s`-avbildning statusen `Ready` inne i en enda `rungvx`-process:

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

Du kan också ansluta flera `gvx`-noder via WireGuard (`flannel-backend=wireguard-native` eller ett `wg0`-nät) med högtillgänglig inbäddad `etcd`, eller köra **Calico** (`calico-vxlan.yaml` med `FELIX_IPTABLESBACKEND=Legacy`) för att helt inom användarutrymme upprätthålla Kubernetes `NetworkPolicy`.

### 3. Bädda in Linux-containrar i Go via `z.gfire.dev/gvx/pkg/gvx`

Go-applikationer kan bädda in Linux-containrar direkt utan någon extern containerdaemon:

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

## Ytterligare läsning i denna serie

1. **[gvx: Köra Linux-containrar, Docker och Kubernetes i en enda icke-privilegierad process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (detta inlägg)
2. **[Köra Docker, docker build och docker compose utan root eller användarnamnrymder](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hur man startar `docker:dind` i låsta sandlådor där `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` och `/dev/fuse` är blockerade.
3. **[Köra Docker-in-Docker inne i gVisor och kapslade sandlådor med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Varför `apt-get install docker.io` och kapslad `runsc` misslyckas inne i `gVisor` på grund av fem kärnbarriärer, och hur `gvx` kör kapslad `docker:dind` med en futex-loop i delat minne.
4. **[Snabba isolerade Docker-miljöer för rollouts vid agenters förstärkningsinlärning med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalning av `SWE-bench` och rollouts vid förstärkningsinlärning för agenter med hundratals parallella icke-privilegierade instanser av `docker:dind` och återställningar av `.ext4`-volymer med copy-on-write på 100 millisekunder.
