---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Kjøring av Linux Containers, Docker og Kubernetes i én uprivilegert prosess'
description: Teknisk oversikt over gvx (rungvx CLI og Go SDK), en sikkerhetsherdet og plattformuavhengig containerkjøretid bygget på gVisor user-space-kjernen, som trygt kjører Linux-containere, Docker-in-Docker og multinode HA Kubernetes i en enkelt prosess uten privilegier på tvers av Windows, macOS, Linux og Android.
language: "no"
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Innledning: Sikrede containere uten root eller vertsdemoner

Å kjøre Linux-containere, `docker build` eller Kubernetes på en utviklingsmaskin, en CI-runner eller en multi-tenant skyserver krever vanligvis en ubehagelig sikkerhetsavveining:

- På **Linux** krever standard OCI-runtimes (`runc`, `crun`, `runsc`) enten `root`-rettigheter, eksponering av vertens `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`) eller brukernavnrom (`unshare(CLONE_NEWUSER)`), som utvider angrepsflaten i vertskjernen.
- På **Windows** og **macOS** starter containermotorer (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) en fullstendig Linux-kjerne i en virtuell maskin via WSL2, Hyper-V eller `Virtualization.framework`, og kjører en vedvarende bakgrunnsdemon inne i den virtuelle maskinen.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`-CLI-en og `z.gfire.dev/gvx/pkg/gvx` Go-SDK-en) gir et **sikkert alternativ uten privilegier**. Det er en gaffel av Googles **gVisor** brukerrom-Linux-kjerne (`Sentry`) og brukerrom-nettverksstakk (`netstack`), bygget for å kunne spores mot oppstrøms-endringer, med en revidert diff på `< 5.0%` sammenlignet med ukentlige oppstrømsutgivelser. `gvx` kjører umodifiserte `linux/amd64`- og `linux/arm64`-ELF64-binærfiler og OCI-containere direkte inne i **en enkelt, uprivilegert og selvlåst vertsprosess** på Windows, macOS, Linux og Android.

> **Sikkerhetsgaranti (tre-ringers forsvar i dybden)**: `gvx` svekker aldri sikkerhetsgrensene i vertsoperativsystemet, installerer aldri kjernedrivere og krever aldri `root`, `sudo`, `--privileged` på verten eller `CLONE_NEWUSER`. Før den utfører en eneste gjestinstruksjon, låser `gvx` sin egen vertsprosess ved hjelp av Windows Untrusted/Restricted Tokens og Job Objects, macOS Seatbelt (`deny default`), eller Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Alle gjestens systemkall, virtuelle `UID 0`-rettigheter, monteringer (`VFS2`) og nettverkstabeller (`netstack`) er strengt begrenset innenfor den minnesikre Go-kjernen `Sentry`.

| Runtime                    | Vertsoperativsystem                                                |     Kaldstart | Minneavtrykk     | Admin eller `sudo` nødvendig | Bakgrunns-VM-demon | Direkte OCI-image-kjøring |
| :------------------------- | :----------------------------------------------------------------- | ------------: | ---------------: | :--------------------------- | :----------------- | :------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) og macOS (`arm64`)                      | `~12 til 20 ms` |     `~30 MiB`    | Nei                          | Nei                | Ja                        |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (kun opt-in)  | `~2 til 50 ms`  |     `~31 MiB`    | Nei                          | Nei                | Ja                        |
| **WSL2 / Docker Desktop**  | Windows og macOS                                                   | `800 til 2500 ms` |   `> 512 MiB`  | Ja (førstegangsoppsett)      | Ja                 | Krever demon              |
| **QEMU (fullt system)**    | Windows og macOS                                                   | `1500 til 4000 ms` |  `> 256 MiB`  | Nei                          | Nei                | Krever diskbilde          |

Ingen Linux-kjerne i en virtuell maskin starter på Windows eller macOS. Ingen bakgrunnsdemon kjører på verten. Det kreves ingen `root`, `sudo`, brukernavnrom (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP`-drivere eller `CAP_NET_ADMIN`-rettigheter på vertsoperativsystemet. Inne i den uprivilegerte prosessen kjører `gvx` **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` og **høytilgjengelig Kubernetes med flere noder (`k3s` med innebygd `etcd` og `Calico` CNI)**.

---

## Containerens livssyklus og tre-ringers vertslåsing

Hver `gvx`-sandkasse kjører inne i én uprivilegert vertsprosess og følger en livssyklus i tre faser: forhåndsåpning av alle nødvendige vertsfilbeskrivere og sokler, låsing av vertsprosessen via `pkg/hostlockdown`, og inngang til den interne `Sentry`-utførelsessløyfen.

![gvx Container Lifecycle and Host Self-Lockdown](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Før kontrollen overføres til den første gjestinstruksjonen, forhåndsåpner `gvx` sine bufrede `.erofs`-bildelagsbeskrivere, `.ext4`-volumfilbeskrivere, `/workspace`-håndtaket `*os.Root`, kontroll- og sjekkpunktbeskrivere (`-S`, `-checkpoint-dir`) og vertens nettverkssokler. Deretter kaller den `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Kaller `AdjustTokenPrivileges` med `SE_PRIVILEGE_REMOVED` for å fjerne rettigheter på stedet, starter låste `winMountBroker`- og `winNetBroker`-hjelpetråder, binder `NULL_SID`-begrensede trådtokener via en bakgrunnsfeier, senker **selve primærtokenet til Untrusted-integritet (`S-1-16-0`)**, tilordner prosessen til et anonymt Job Object med `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` og `JOB_OBJECT_UILIMIT_ALL`, og aktiverer `DisallowWin32kSystemCalls = 1` via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fester `GOMAXPROCS`, setter `RLIMIT_NPROC = 0` og anvender en Seatbelt-profil som starter fra `(version 1)(deny default)` og blokkerer `process-fork`, `process-exec*`, ubundne `file-*`-åpninger og uautoriserte bindinger (tillater kun eksplisitte monteringsstier, pluss `localhost:*`-bindinger når `--auto-publish` eller `--dynamic-ports` er aktiv).
3. **Linux og Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Anvender et **Landlock-regelsett (ABI v1–v5)** avgrenset til monterte vertsstier på tvers av alle tråder, setter `PR_SET_NO_NEW_PRIVS` og installerer Sentry-ens BPF `seccomp`-tillatelsesliste på tvers av alle tråder (`SECCOMP_FILTER_FLAG_TSYNC`) med eksplisitte `EPERM`-regler for `execve`, `execveat`, `clone`, `openat` og `socket`. (På Android oppdager `pkg/hostlockdown` Zygotes `seccomp`-filter, hopper over Landlock og baserer seg på SELinux-domener per UID.)

---

## Plattformuavhengig avskjæring av systemkall og 4 KB-paging (`pkg/sentry/platform`)

Linux ELF64-binærfiler forutsetter 4 KB (`0x1000`) minnesidegranularitet for `mmap(MAP_FIXED)`-segmentkartlegginger. Windows `VirtualAlloc` og `MapViewOfFile3` håndhever imidlertid 64 KB (`0x10000`)-justering, mens Apple Silicon macOS (`darwin/arm64`), 16 KB Linux `arm64`-kjerner og Android 16 bruker 16 KB (`0x4000`) vertssider. Dessuten krever hvert operativsystem en ulik mekanisme for å avskjære Linux-instruksjonene `SYSCALL` (`amd64`) og `SVC #0` (`arm64`) uten å starte en Linux-virtuell maskin.

`gvx` løser begge problemene på tvers av utførelsesbakender som implementerer `pkg/sentry/platform.Context` (valgt via `--backend=auto|whpx|hvf|systrap`, mens `--platform linux/ARCH` velger OCI-imagets arkitektur):

![gvx Platform Syscall Interception and 4KB Paging Mechanics](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows-maskinvaremotor: `platform/whpx` (`WinHvPlatform.dll`)

På `windows/amd64` og `windows/arm64` oppretter `platform/whpx` (som deler `platform/hvcommon` med `hvf`) en lettvektspartisjon for hypervisor via `WHvCreatePartition`, uten å starte en gjesteoperativsystemkjerne:

- **64 KB-til-4 KB-paging-dekoppler**: `whpx` registrerer hver arena i `pgalloc.MemoryFile` hos partisjonen én gang via `WHvMapGpaRange`. Påfølgende `MapFile`- og `Unmap`-kall endrer kun gjestens sidetabeller i partisjonen og håndhever nøyaktige 4 KB `R/W/X`-rettigheter til tross for Windows' 64 KB-allokeringsgranularitet.
- **Registerutveksling uten API-kall via `CommPage`**:
  - På `amd64` går gjestens Ring-3 `SYSCALL` inn i en Ring-0 `MSR_LSTAR`-stub i partisjonen (`stubgen_x86.go`), som skriver de hurtige systemkall-GPR-ene (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) til en delt 4 KB `CommPage` og kjører `HLT` for å avslutte `WHvRunVirtualProcessor`.
  - På `arm64` går gjestens EL0 `SVC #0` inn i EL1-vektorer (`stubgen_a64.go`), skriver `X0..X8, SP_EL0, ELR_EL1, PSTATE` til `CommPage` og laster fra en ikke-bakket GPA-null for å utløse en minneavslutning tilbake til Sentry.

### 2. macOS-maskinvaremotor: `platform/hvf` (`Hypervisor.framework`)

På Apple Silicon (`darwin/arm64`; Intel-Mac-er støttes ikke) kjører `platform/hvf` containertråder inne i `Hypervisor.framework`-vCPU-er (`hv_vm_create`, `hv_vcpu_run`):

- **To-trinns 4 KB over 16 KB MMU-oversettelse**: Stage-2 (`hv_vm_map`) kartlegger 1 GiB store minnefilbiter inn i det mellomliggende fysiske adresserommet (IPA) én gang med 16 KB vertssidegranularitet og `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Inne i vCPU-en konfigurerer EL1-stubben `bluepill` (`bluepill_arm64.go`) `TCR_EL1.TG0 = 0b00` (4 KB-granule) i `TTBR0_EL1` og fyller ut 4 KB Stage-1-sidetabelloppføringer med nøyaktige `R-X`- eller `RW-` (`UXN=1`)-rettigheter. Fordi ARM64-MMU-en håndhever snittet av Stage-1- og Stage-2-rettighetene, fanger maskinvaren rettighetsfeil på nøyaktige 4 KB-grenser.
- **Systemkallfelle**: Gjestens EL0 `SVC #0` fanger til EL1 `VBAR_EL1`, skriver registre til den delte 4 KB `CommPage` og kjører `HVC #0` for å returnere fra `hv_vcpu_run` til Go Sentry-tråden.

### 3. Windows opt-in brukermodusmotor: `platform/systrap` (`winsystrap`)

Når maskinvarevirtualisering ikke er tilgjengelig (for eksempel inne i nøstede skyservere), kjører `winsystrap` **pålitelige** gjestearbeidslaster i brukermodus på `windows/amd64` og `windows/arm64`. Fordi Windows ikke tilbyr en kjerne-systemkallfelle som kan sammenlignes med Linux `seccomp`, feiler `--backend=auto` lukket når WHP mangler, med mindre du eksplisitt velger `--backend=systrap` eller `-allow-unconfined-systrap`:

- **Maskinvarebasert `CR3` / `TTBR0_EL1`-isolasjon**: Gjestetråder kjører inne i isolerte stubbundersystemprosesser som startes fra en generert 1 KB kjørbar fil (`stubimage_xplat.go`), begrenset av et Low-Integrity-token og et Job Object.
- **Patching av binærfiler på stedet og `winSysmsg` IPC**: På `amd64` erstatter patcheren (`patcher_amd64_xplat.go`) 2-byte `syscall`-instruksjoner (`0f 05`) med 5-byte `jmp rel32`-hopp (eller `CC 90`-breakpoint-feller når et 5-byte-vindu ikke er tilgjengelig) inn i en hurtigbane-øy. På `arm64` patches `svc #0` med en `B`-gren til en øyplass. Øya skriver registre til den delte `winSysmsg`-siden og synkroniseres med Sentry via `WaitOnAddress` og `WakeByAddressSingle`, mens upatchede feller og sidefeil stopper på et Windows Debug Object (`WaitForDebugEventEx`).

### 4. Linux- og Android-brukermodusmotor: `platform/systrap`

På `linux/amd64`, `linux/arm64` (både 4 KiB og 16 KiB vertssider, via `subblock_xplat.go`) og `android/arm64` (pakket som `librungvx.so` inne i `gvx-android.aar`) kjører `systrap` gjestetråder (`sysmsg`) som fanger gjestens systemkall via `SECCOMP_RET_TRAP` (`SIGSYS`) og binær-patcher `syscall`-steder inn i en trampoline i delt minne (`sysmsg`) som synkroniseres via `SYS_FUTEX`. Samtidig utfører en stub-`syscallThread` (`syscall_thread.go`) adresseromsoperasjoner (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Når `gvx` kjører inne i en ytre `gVisor` (`runsc`)- eller `rungvx`-sandkasse der den enkelte `SECCOMP_FILTER_FLAG_NEW_LISTENER`-plassen returnerer `EBUSY`, bytter `gvx` automatisk `syscallThread` til en futex-løkke i delt minne (`_RUN_SYSCALL_LOOP`), som beskrevet i [del 3 av denne serien](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Hvordan `gvx` kobler gjestens Linux-systemkall til virtuelle delsystemer og vertshåndtak

Når en plattformmotor har fanget en gjest-`SYSCALL` (`amd64`)- eller `SVC #0` (`arm64`)-instruksjon og skrevet gjestens registre til den delte 4 KB-siden (`CommPage`, `sysmsg` eller `winSysmsg`), returnerer kontrollen til Go `Sentry`-oppgavegoroutinen (`pkg/sentry/kernel/task_syscall.go`). I stedet for å videresende Linux-systemkall til vertens underliggende operativsystemkjerne, lagrer `Task.doSyscall()` den opprinnelige registertilstanden (`SyscallSaveOrig()`), evaluerer eventuelle BPF `seccomp`-filtre og `ptrace`-stopp i gjesten, og sender systemkallnummeret gjennom `linux.AMD64` eller `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, som dekker ca. 370 Linux-systemkall) til fire interne domener:

![How gvx Maps Guest Linux Syscalls to Subsystems and Host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Systemkalldomene                        | Representative Linux-systemkall i gjesten                                                                                   | Intern `gvx`-delsystem (`pkg/sentry`)                                                                                          | Samspill med vertsoperativsystemets grense (etter `hostlockdown`)                                                                                                                                             |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Prosess, navnerom, montering og synkronisering** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuelle legitimasjoner, futex-tabell og `VFS2` i minnet (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Null vertssystemkall** (100 % tilstand i Go-minnet; fullstendig usynlig for vertsoperativsystemet)                                                                                                          |
| **B. Virtuelt minne (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB VMA-tre) og `pgalloc.MemoryFile`                                                                      | Tovegs 4 KB-sidetabelloppdateringer via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, eller stub-`mmap`/`mprotect`                                                                                              |
| **C. Filer og lagring (`VFS2`)**        | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem`-monteringstabellruter (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)             | Tovegs `pread`/`pwrite` mot 1 festet `.erofs`-FD eller 1 `.ext4`-FD, avgrensede relative oppslag på `*os.Root`, eller `gvx-ctrl/2`-RPC                                                                         |
| **D. Nettverk og Netfilter**            | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Brukerrom-`pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Trafikk innenfor sandkassen bruker **null vertssystemkall**; ekstern trafikk kartlegges til `net.Dial`/`net.Listen` (`-net=nat`, valgfri `--nat-policy-file` og båndbreddegrenser) eller 1 UDP-sokkel (`-net=wg`) |

Når behandleren returnerer `(rval, ctrl, err)`, konverterer `Task.doSyscallInvoke()` eventuelle feil til en negativ Linux-`errno` (`-ExtractErrno(err, sysno)`), skriver returverdien tilbake til den delte registersiden (`RAX` på `amd64`, `X0` på `arm64`) og gjenopptar gjestekjøringen.

---

## Lagring (`VFS2`), nettverk med to spor (`netstack`) og live-kontroll

Alle filoperasjoner og nettverksoperasjoner i gjesten håndteres inne i Go-`Sentry` gjennom `VFS2`-filsystemer og to `pkg/netbackend`-spor:

![gvx VFS2 Storage Engines and Dual-Track Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Lagringsmotor         | Monteringsrolle i `gvx`                                                   | Bakenforliggende vertsressurs           | Vertens `openat`- / `NtCreateFile`-kall ved kjøretid | Windows Defender (`WdFilter.sys`) skanninger per fil |
| :-------------------- | :------------------------------------------------------------------------ | :-------------------------------------- | ---------------------------------------------------: | ---------------------------------------------------: |
| **`fsimpl/erofs`**    | Skrivebeskyttede nedre OCI-bildelag                                       | Én `<sha256>.erofs`-fil per lag         |                                                 `0` |                                                 `0` |
| **`fsimpl/ext4lite`** | Navngitte volumer (`-v name:/path`), `-rootfs-volume`, `type=overlay`-lag | Én `<name>.ext4`-fil per volum          |                                                 `0` |                                                 `0` |
| **`fsimpl/hostfs`**   | Vertens bind-monteringer (`-workspace`, `-v /host:/guest`, monteringer av enkeltfiler) | Festet `*os.Root`-vertshåndtak |                                  `O(depth)` per ikke-bufret åpning |                              `1` per lukket vertsfil |

### Hvorfor `ext4lite` er viktig for Docker, Kubernetes og pakkehåndterere

Å pakke ut eller skrive titusenvis av containerfiler direkte til Windows NTFS eller macOS APFS utløser skanninger fra antivirusminifilterdrivere (`WdFilter.sys`), kollisjoner i skillet mellom store og små bokstaver og manglende utvidede POSIX-attributter.

`pkg/sentry/fsimpl/ext4lite` implementerer et rent Go-`ext4`-filsystem inne i én forhåndsåpnet vertsfil (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` på Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` på macOS, eller `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` på Linux og Android; overstyres med `-volume-dir` eller `GVX_VOLUME_DIR`), med:

- **4 KiB-blokker og dynamiske blokkgrupper på 16 MiB (`meta_bg`, opptil 64 TiB)**: Vokser dynamisk uten stopp ved allokering av sparsomme filer (`fallocate` på Linux, `fcntl(F_PREALLOCATE)` på macOS, `FileAllocationInfo` på Windows), støtter `size=`-vekstgrenser og `ephemeral`-midlertidige volumer, stanser frigjorte hull online (`FITRIM`) og komprimerer ubrukte etterfølgende grupper ved ren avmontering eller via `rungvx volume compact`.
- **JBD2-journal i ordnet modus (inode 8) og delte låser**: Atomiske transaksjonsbekreftelser med CRC-32-sjekksummer og revoke-blokker, `fsckLite`-gjenoppretting, `cgroup2`-tellere `io.stat` og `/proc/diskstats`, og `LOCK_SH`-skrivebeskyttede låser som muliggjør copy-on-write-grenforgrening av volumer (`--mount type=overlay,src=base,upper=branch,dst=/path`) samt vedvarende rotfilsystemer (`-rootfs-volume`).
- **Støtte for `overlayfs`-øvre lag**: Implementerer utvidede attributter `trusted.overlay.*` og `security.capability`, tegnenhetsutslettinger (`0:0`), rapportering av katalogoppføringer med `d_type` og `RENAME_EXCHANGE`.

### Live-kontroll (`gvx-ctrl/2`), sjekkpunkt/gjenoppretting og utvidelser

Nyere `gvx`-utgivelser utvider modellen med én prosess med verktøy for livssyklus som er sikre under låsing:

- **Live-kontroll (`gvx-ctrl/2`)**: Binding av `-S`/`--control-socket` (eller `--name NAME --control`) før låsing muliggjør `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, live `update` (minne, CPU-kvote, PID-er, LAN-isolasjon, NAT-båndbredde, justeringsparametere), `port` / `port-forward`, `unix-forward`, `net-policy` og klientbetjent `mount serve` (`fsimpl/rpcfs`) uten å svekke vertsinneslutningen.
- **Sjekkpunkt og gjenoppretting etter låsing**: Forhåndsåpning av `-checkpoint-dir` og `-S` gjør det mulig for `rungvx checkpoint` å ta et øyeblikksbilde av hele gjestminnet, oppgavetilstanden, monteringene og nettverksnavnrommene til en pakke med 4 filer (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) og gjenoppta den i en ny låst prosess via `rungvx restore`.
- **Utvidelses-SPI for sandkasse (`ext/`-undermodul)**: Holder kjernebinæren `rungvx` ren Go (`CGO_ENABLED=0`), samtidig som den tillater utvidelser som velges ved kompilering, for eksempel headless GPU-rendring på macOS (`ext/cmd/rungvx` bygget med `-tags ext_gpu`, som støtter `-gpu=venus` og `-gpu=virgl` via `gvx-gpu-renderer`). Kjør `rungvx version -V` for å inspisere kompilerte byggalternativer og utvidelser.
- **SDK-lagring, nettverk og pakking av slanke utgivelser (`v0.25`–`v0.27`)**: Støtter eksterne metadatakataloger for `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), valgfrie begrensede native vertssymlenker (`--mount ...,symlinks=contained`), L3-pakkelenker levert av innbyggeren (`NetModeLink` / `Config.LinkConn`), delte `LayerCache`-instanser med vedvarende bufring av verifisering av `.erofs.id`, og utgivelsesbygg uten døde metoder (`tools/slimlink`, som reduserer arkivstørrelsen med 13 %–14 %).

---

## Praktiske arbeidslaster: Docker-motor, Kubernetes (`k3s` + `Calico`) og Go SDK

### Installere `rungvx`: SLSA-attesterte forhåndsbygde utgivelser eller `go install`

Du kan laste ned et forhåndsbygd `rungvx`-arkiv for `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` eller `android/arm64` (`gvx-android.aar`) fra [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (hver bygget av SLSA-utgivelsespipelinen med en Sigstore-proveniensbunt og `SHA256SUMS`), eller installere direkte fra kildekoden med Go `1.27.4+` (`go install`). For et grafisk grensesnitt på macOS eller Windows, se appen [GVX Desktop](https://github.com/ironpark/gvx-desktop), som vedlikeholdes av fellesskapet.

> **Merknad om omdøping av CLI**: Den frittstående CLI-binæren og Go-inngangspakken ble omdøpt fra `rungv` (`z.gfire.dev/gvx/cmd/rungv`) til `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) i `v0.23`.

```sh
# Alternativ A: Last ned den nyeste forhåndsbygde utgivelsen (oppdager OS/arkitektur automatisk; verifiserer SHA-256)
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

# Valgfritt: verifiser SLSA-proveniens hvis GitHub CLI (gh) er installert
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Alternativ B: Installer direkte via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> På macOS (`darwin/arm64`) er det forhåndsbygde utgivelsesarkivet allerede signert med rettigheten `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` fjerner karanteneflagget fra nettleseren). Hvis du bygger lokalt med `go install` eller `go build` på macOS, signer du binæren med `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Kjøre en uprivilegert Docker-motor (`docker:dind`)

Etter [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) kan du kjøre en umodifisert `docker:dind`-container inne i `rungvx` på Windows, macOS eller Linux og styre den med vertens `docker`-CLI:

```sh
# 1. Opprett vertskatalogen for den videresendte Unix-socketen
mkdir -p ~/.gvx

# 2. Start docker:dind inne i en gvx-sandkasse med et ext4lite-volum
#    --auto-publish binder `docker run -p` / Compose-porter til 127.0.0.1 automatisk
#    (eller erstatt --auto-publish med statisk `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

I et andre terminalvindu peker du vertens `docker`-CLI mot sandkassesocketen (legg til `--host-ca-certs` i `rungvx run` når du opererer bak en bedrifts-proxy som inspiserer TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Utdata: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Kjøre Kubernetes (`k3s` + `Calico`) i uprivilegerte sandkasser

Etter [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), fordi `gvx` implementerer `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM-drepper, `cpu.max`-båndbreddestrupning, `pids.max` og `io.stat`), `/proc/diskstats`, `wireguard`- og `vxlan`-netlink-enheter, `ipset` og `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), når et umodifisert `rancher/k3s`-image status `Ready` inne i en enkelt `rungvx`-prosess:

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

Du kan også koble flere `gvx`-noder sammen over WireGuard (`flannel-backend=wireguard-native` eller et `wg0`-mesh) med innebygd høytilgjengelighet via `etcd`, eller kjøre **Calico** (`calico-vxlan.yaml` med `FELIX_IPTABLESBACKEND=Legacy`) for å håndheve Kubernetes `NetworkPolicy` helt i brukerrommet.

### 3. Bygge inn Linux-containere i Go via `z.gfire.dev/gvx/pkg/gvx`

Go-applikasjoner kan bygge inn Linux-containere direkte uten en ekstern containerdemon:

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

## Videre lesning i denne serien

1. **[gvx: Kjøre Linux-containere, Docker og Kubernetes i én uprivilegert prosess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (dette innlegget)
2. **[Kjøre Docker, docker build og docker compose uten root eller brukernavnrom](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hvordan starte `docker:dind` i låste sandkasser der `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokkert.
3. **[Kjøre Docker-in-Docker inne i gVisor og nøstede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hvorfor `apt-get install docker.io` og nøstet `runsc` feiler inne i `gVisor` på tvers av fem kjernebarrierer, og hvordan `gvx` kjører nøstet `docker:dind` ved hjelp av en futex-løkke i delt minne.
4. **[Raske, isolerte Docker-miljøer for RL-utrulling av AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalering av `SWE-bench` og forsterkningslæring for agenter med hundrevis av parallelle uprivilegerte `docker:dind`-instanser og tilbakestillinger av copy-on-write-`.ext4`-volumer på 100 millisekunder.
