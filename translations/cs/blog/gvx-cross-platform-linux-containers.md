---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Spouštění Linux kontejnerů, Dockeru a Kubernetes v jediném neprivilegovaném procesu'
description: Technický přehled gvx (rungvx CLI a Go SDK), bezpečnostně zpevněného a multiplatformního container runtime postaveného na user-space kernelu gVisor, který bezpečně spouští Linux kontejnery, Docker-in-Docker a vícenodové HA Kubernetes v jediném neprivilegovaném procesu napříč systémy Windows, macOS, Linux a Android.
language: cs
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Úvod: Bezpečnostně zpevněné kontejnery bez oprávnění root a bez démonů na hostiteli

Spouštění Linuxových kontejnerů, `docker build` nebo Kubernetes uvnitř vývojového počítače, CI runneru či víceuživatelského cloudového uzlu obvykle vynucuje nepříjemný bezpečnostní kompromis:

- Na **Linuxu** standardní OCI runtime (`runc`, `crun`, `runsc`) vyžadují buď oprávnění `root`, zpřístupnění hostitelského `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`), nebo uživatelské jmenné prostory (`unshare(CLONE_NEWUSER)`), které rozšiřují útočnou plochu jádra hostitele.
- Na **Windows** a **macOS** kontejnerové enginy (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) spouštějí plné jádro virtuálního stroje Linux uvnitř WSL2, Hyper-V nebo `Virtualization.framework` a uvnitř tohoto VM provozují perzistentní démon na pozadí.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx` a Go SDK `z.gfire.dev/gvx/pkg/gvx`) poskytuje **bezpečnou alternativu bez privilegií**. Je vytvořen jako fork uživatelského jádra Linuxu **gVisor** od Googlu (`Sentry`) a uživatelského síťového zásobníku (`netstack`), který lze sledovat v upstreamu, s auditovaným rozdílem `< 5.0 %` oproti týdenním upstream vydáním. `gvx` spouští nezměněné binární soubory ELF64 pro `linux/amd64` a `linux/arm64` a kontejnery OCI přímo uvnitř **jediného neprivilegovaného, samouzamčeného procesu hostitele** na Windows, macOS, Linuxu a Androidu.

> **Bezpečnostní záruka (obrana do hloubky ve třech kruzích)**: `gvx` nikdy neoslabuje hranice zabezpečení hostitelského operačního systému, nikdy neinstaluje ovladače jádra a nikdy nevyžaduje `root`, `sudo`, `--privileged` na hostiteli ani `CLONE_NEWUSER`. Před provedením jediné instrukce hosta `gvx` uzamkne vlastní hostitelský proces pomocí Windows Untrusted/Restricted Tokens a Job Objects, macOS Seatbelt (`deny default`) nebo Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Všechna systémová volání hosta, virtuální oprávnění `UID 0`, připojení (`VFS2`) a síťové tabulky (`netstack`) jsou přísně omezena uvnitř paměťově bezpečného jádra Go `Sentry`.

| Runtime                    | Hostitelský OS                                                     |    Studený start | Paměťová stopa | Vyžadováno správce nebo `sudo` | Démon VM na pozadí | Přímé spuštění OCI obrazu |
| :------------------------- | :----------------------------------------------------------------- | ---------------: | -------------: | :----------------------------- | :----------------- | :------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) a macOS (`arm64`)                       |   `~12 až 20 ms` |      `~30 MiB` | Ne                             | Ne                 | Ano                       |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (pouze volitelně) |    `~2 až 50 ms` |      `~31 MiB` | Ne                             | Ne                 | Ano                       |
| **WSL2 / Docker Desktop**  | Windows a macOS                                                    | `800 až 2500 ms` |    `> 512 MiB` | Ano (počáteční nastavení)      | Ano                | Vyžaduje démona           |
| **QEMU (úplný systém)**    | Windows a macOS                                                    | `1500 až 4000 ms` |    `> 256 MiB` | Ne                             | Ne                 | Vyžaduje diskový obraz    |

Na Windows ani macOS se nespouští žádné jádro virtuálního stroje Linux. Na hostiteli neběží žádný démon na pozadí. Na hostitelském operačním systému nejsou vyžadována oprávnění `root`, `sudo`, uživatelské jmenné prostory (`CLONE_NEWUSER`), `mount(2)`, ovladače `TUN`/`TAP` ani `CAP_NET_ADMIN`. Uvnitř tohoto neprivilegovaného procesu `gvx` provozuje **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` a **vysoce dostupný vícouzlový Kubernetes (`k3s` s vestavěným `etcd` a `Calico` CNI)**.

---

## Životní cyklus kontejneru a uzamčení hostitele ve třech kruzích

Každá sandboxová jednotka `gvx` běží uvnitř jediného neprivilegovaného hostitelského procesu a vynucuje trojfázový životní cyklus: předotevření všech potřebných deskriptorů souborů a soketů hostitele, uzamčení procesu hostitelského operačního systému přes `pkg/hostlockdown` a vstup do vykonávací smyčky `Sentry` uvnitř procesu.

![Životní cyklus kontejneru gvx a samouzamčení hostitele](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Před předáním řízení první instrukci hosta `gvx` předotevře své uložené deskriptory vrstev obrazu `.erofs`, deskriptory souborů svazků `.ext4`, handle `*os.Root` pro `/workspace`, deskriptory řídicích a kontrolních bodů (`-S`, `-checkpoint-dir`) a sokety síťového rozhraní hostitele. Poté zavolá `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Volá `AdjustTokenPrivileges` s `SE_PRIVILEGE_REMOVED`, aby odebrala oprávnění přímo na místě, spustí uzamčená pomocná vlákna `winMountBroker` a `winNetBroker`, připojí omezené tokeny vláken `NULL_SID` prostřednictvím démona na pozadí, snízí **samotný primární token na integritu Untrusted (`S-1-16-0`)**, přiřadí proces anonymnímu Job Object s `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` a `JOB_OBJECT_UILIMIT_ALL` a povolí `DisallowWin32kSystemCalls = 1` přes `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Připne `GOMAXPROCS`, nastaví `RLIMIT_NPROC = 0` a aplikuje profil Seatbelt začínající na `(version 1)(deny default)`, který blokuje `process-fork`, `process-exec*`, neomezená otevírání `file-*` a neautorizovaná navázání (povoluje pouze explicitní cesty připojení a také `localhost:*` navázání, když je aktivní `--auto-publish` nebo `--dynamic-ports`).
3. **Linux a Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Aplikuje pravidlo Landlock (ABI v1–v5) omezené na připojené cesty hostitele napříč všemi vlákny, nastaví `PR_SET_NO_NEW_PRIVS` a nainstaluje povolený seznam BPF `seccomp` Sentry napříč všemi vlákny (`SECCOMP_FILTER_FLAG_TSYNC`) s explicitními pravidly `EPERM` pro `execve`, `execveat`, `clone`, `openat` a `socket`. (Na Androidu `pkg/hostlockdown` detekuje filtr `seccomp` Zygote, přeskočí Landlock a spoléhá na domény SELinux pro jednotlivé UID.)

---

## Zachytávání systémových volání napříč platformami a stránkování 4 KB (`pkg/sentry/platform`)

Binární soubory ELF64 pro Linux předpokládají granularitu paměťových stránek 4 KB (`0x1000`) pro mapování segmentů `mmap(MAP_FIXED)`. Windows `VirtualAlloc` a `MapViewOfFile3` však vynucují zarovnání na 64 KB (`0x10000`), zatímco macOS na Apple Silicon (`darwin/arm64`), jádra Linux `arm64` se stránkami 16 KB a Android 16 používají stránky hostitele o velikosti 16 KB (`0x4000`). Každý operační systém navíc vyžaduje jiný mechanismus pro zachycení instrukcí Linux `SYSCALL` (`amd64`) a `SVC #0` (`arm64`) bez spuštění virtuálního stroje Linux.

`gvx` řeší oba problémy napříč vykonávacími backendy, které implementují `pkg/sentry/platform.Context` (vybírané přes `--backend=auto|whpx|hvf|systrap`, zatímco `--platform linux/ARCH` vybírá architekturu obrazu OCI):

![Mechanika zachytávání systémových volání a stránkování 4 KB v gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Hardwarový engine Windows: `platform/whpx` (`WinHvPlatform.dll`)

Na `windows/amd64` a `windows/arm64` vytváří `platform/whpx` (sdílí `platform/hvcommon` s `hvf`) lehkou oddíl hypervizoru přes `WHvCreatePartition` bez spuštění jádra hostovaného OS:

- **Oddělovač stránkování 64 KB na 4 KB**: `whpx` registruje každou oblast `pgalloc.MemoryFile` v oddílu jednou prostřednictvím `WHvMapGpaRange`. Následná volání `MapFile` a `Unmap` upravují pouze tabulky stránek hosta uvnitř oddílu a vynucují přesná oprávnění `R/W/X` na úrovni 4 KB navzdory granularitě alokace 64 KB ve Windows.
- **Výměna registrů bez API přes `CommPage`**:
  - Na `amd64` instrukce `SYSCALL` hosta v Ring 3 vstupuje do stubu `MSR_LSTAR` běžícího v Ring 0 uvnitř oddílu (`stubgen_x86.go`), který ukládá GPR rychlé cesty systémových volání (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) do sdílené `CommPage` o velikosti 4 KB a provede `HLT`, aby ukončil `WHvRunVirtualProcessor`.
  - Na `arm64` instrukce `SVC #0` hosta v EL0 vstupuje do vektorů EL1 (`stubgen_a64.go`), ukládá `X0..X8, SP_EL0, ELR_EL1, PSTATE` do `CommPage` a načítá z nenamapované GPA nula, aby vyvolala paměťový návrat zpět do Sentry.

### 2. Hardwarový engine macOS: `platform/hvf` (`Hypervisor.framework`)

Na Apple Silicon (`darwin/arm64`; počítače Mac s procesorem Intel nejsou podporovány) `platform/hvf` spouští vlákna kontejneru uvnitř vCPU `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Dvoustupňový překlad MMU 4 KB přes 16 KB**: Stage-2 (`hv_vm_map`) mapuje části paměťového souboru po 1 GiB do prostoru Intermediate Physical Address (IPA) jednou, s granularitou stránek hostitele 16 KB a oprávněními `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Uvnitř vCPU stub EL1 `bluepill` (`bluepill_arm64.go`) nastaví `TCR_EL1.TG0 = 0b00` (granule 4 KB) v `TTBR0_EL1` a naplní položky tabulky stránek Stage-1 o velikosti 4 KB s přesnými oprávněními `R-X` nebo `RW-` (`UXN=1`). Protože MMU ARM64 vynucuje průnik oprávnění Stage-1 a Stage-2, hardware zachytí chyby oprávnění na přesných hranicích 4 KB.
- **Zachycení systémového volání**: Instrukce `SVC #0` hosta v EL0 je zachycena EL1 `VBAR_EL1`, uloží registry do sdílené `CommPage` o velikosti 4 KB a provede `HVC #0`, aby se vrátila z `hv_vcpu_run` do vlákna Go Sentry.

### 3. Volitelný uživatelský engine Windows: `platform/systrap` (`winsystrap`)

Pokud hardwarová virtualizace není k dispozici (například uvnitř vnořených cloudových VM), `winsystrap` spouští **důvěryhodné** úlohy hosta v uživatelském režimu na `windows/amd64` a `windows/arm64`. Protože Windows nenabízí žádnou jadernou past na systémová volání srovnatelnou s Linux `seccomp`, `--backend=auto` selže v uzavřeném režimu, pokud chybí WHP, pokud explicitně nezvolíte `--backend=systrap` nebo `-allow-unconfined-systrap`:

- **Hardwarová izolace `CR3` / `TTBR0_EL1`**: Vlákna hosta běží uvnitř izolovaných podprocesů stubů spuštěných z vygenerovaného spustitelného souboru o velikosti 1 KB (`stubimage_xplat.go`), omezených tokenem Low-Integrity a Job Object.
- **Patchování binárního kódu na místě a IPC `winSysmsg`**: Na `amd64` patcher (`patcher_amd64_xplat.go`) nahrazuje dvoubajtové instrukce `syscall` (`0f 05`) pěti bajtovými skoky `jmp rel32` (nebo pasti `CC 90`, pokud není k dispozici pětibajtové okno), které směřují do ostrůvku rychlé cesty. Na `arm64` je `svc #0` opraven větvením `B` na slot ostrůvku. Ostrůvek ukládá registry do sdílené stránky `winSysmsg` a synchronizuje se se Sentry přes `WaitOnAddress` a `WakeByAddressSingle`, zatímco nepatchované pasti a chyby stránek se zastaví na Windows Debug Object (`WaitForDebugEventEx`).

### 4. Uživatelský engine Linux a Android: `platform/systrap`

Na `linux/amd64`, `linux/arm64` (s hostitelskými stránkami 4 KiB i 16 KiB, přes `subblock_xplat.go`) a `android/arm64` (balíček jako `librungvx.so` uvnitř `gvx-android.aar`) `systrap` spouští vlákna hosta (`sysmsg`), která zachycují systémová volání hosta přes `SECCOMP_RET_TRAP` (`SIGSYS`) a binárně patchují místa `syscall` do trampolíny ve sdílené paměti (`sysmsg`) synchronizované přes `SYS_FUTEX`. Zároveň stub `syscallThread` (`syscall_thread.go`) provádí operace nad adresním prostorem (`mmap`, `munmap`, `clone`) přes `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Když `gvx` běží uvnitř vnějšího `gVisor` (`runsc`) nebo sandboxu `rungvx`, kde slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` vrací `EBUSY`, `gvx` automaticky přepne `syscallThread` na smyčku futex ve sdílené paměti (`_RUN_SYSCALL_LOOP`), jak je podrobně popsáno v [třetím dílu této série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Jak `gvx` mapuje systémová volání Linux hosta na virtuální podsystémy a hostitelské handle

Jakmile vykonávací engine zachytí instrukci `SYSCALL` (`amd64`) nebo `SVC #0` (`arm64`) hosta a zapíše registry hosta do sdílené stránky o velikosti 4 KB (`CommPage`, `sysmsg` nebo `winSysmsg`), řízení se vrací do goroutiny úlohy Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Místo předávání systémových volání Linux hostitelskému jádru operačního systému `Task.doSyscall()` uloží původní stav registrů (`SyscallSaveOrig()`), vyhodnotí veškeré filtry BPF `seccomp` a zastavení `ptrace` uvnitř hosta a odešle číslo systémového volání přes `linux.AMD64` nebo `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, pokrývající přibližně 370 systémových volání Linux) do čtyř interních domén:

![Jak gvx mapuje systémová volání Linux hosta na podsystémy a hostitelský OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Doména systémových volání                 | Reprezentativní systémová volání Linux hosta                                                                                | Interní podsystém `gvx` (`pkg/sentry`)                                                                                         | Interakce s hranicí hostitelského OS (po `hostlockdown`)                                                                                                                                       |
| :---------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Proces, jmenný prostor, připojení a synchronizace** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuální pověření, tabulka futex a paměťový `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nula systémových volání hostitele** (100% stav Go v paměti; zcela neviditelné pro hostitelský OS)                                                                                              |
| **B. Virtuální paměť (`MM`)**             | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (strom VMA o velikosti 4 KB) a `pgalloc.MemoryFile`                                                         | Obousměrné aktualizace tabulek stránek 4 KB přes `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, nebo stub `mmap`/`mprotect`                                                                     |
| **C. Soubory a úložiště (`VFS2`)**        | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Směrovač tabulky připojení `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)         | Obousměrné `pread`/`pwrite` na 1 připnutém deskriptoru `.erofs` nebo 1 deskriptoru `.ext4`, omezená relativní procházení na `*os.Root`, nebo RPC `gvx-ctrl/2`                                    |
| **D. Síť a Netfilter**                    | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Uživatelský `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Provoz uvnitř sandboxu nepoužívá **žádná systémová volání hostitele**; externí provoz se mapuje na `net.Dial`/`net.Listen` (`-net=nat`, volitelně `--nat-policy-file` a omezení šířky pásma) nebo na 1 UDP soket (`-net=wg`) |

Když handler vrátí `(rval, ctrl, err)`, `Task.doSyscallInvoke()` převede každou chybu na záporný `errno` Linux (`-ExtractErrno(err, sysno)`), zapíše návratovou hodnotu zpět do sdílené stránky registrů (`RAX` na `amd64`, `X0` na `arm64`) a obnoví vykonávání hosta.

---

## Úložiště (`VFS2`), dvoustopá síť (`netstack`) a živé řízení

Všechny souborové a síťové operace hosta jsou obslouženy uvnitř Go `Sentry` prostřednictvím souborových systémů `VFS2` a dvou stop `pkg/netbackend`:

![Úložné enginy VFS2 a dvoustopý netstack v gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Úložný engine        | Role připojení v `gvx`                                                   | Podkladový prostředek hostitele        | Volání `openat` / `NtCreateFile` hostitele za běhu | Skenování po souborech v `WdFilter.sys` (Windows Defender) |
| :------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -------------------------------------------------: | ---------------------------------------------------------: |
| **`fsimpl/erofs`**   | Vrstvy OCI obrazu pouze pro čtení                                        | Jeden soubor `<sha256>.erofs` na vrstvu | `0` | `0` |
| **`fsimpl/ext4lite`** | Pojmenované svazky (`-v name:/path`), `-rootfs-volume`, vrstvy `type=overlay` | Jeden soubor `<name>.ext4` na svazek   | `0` | `0` |
| **`fsimpl/hostfs`**  | Připojení hostitelských adresářů (`-workspace`, `-v /host:/guest`, připojení jednoho souboru) | Připnutý handle hostitele `*os.Root`    | `O(depth)` na neuložené otevření | `1` na uzavření hostitelského souboru |

### Proč `ext4lite` záleží na Dockeru, Kubernetes a správcích balíčků

Rozbalování nebo zápis desítek tisíc souborů kontejneru přímo na Windows NTFS nebo macOS APFS spouští skenování antivirovými minifiltry (`WdFilter.sys`), kolize citlivosti na velikost písmen a chybějící rozšířené atributy POSIX.

`pkg/sentry/fsimpl/ext4lite` implementuje čistě v Go souborový systém `ext4` uvnitř jednoho předotevřeného hostitelského souboru (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` na Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` na macOS nebo `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` na Linuxu a Androidu; přepsatelné přes `-volume-dir` nebo `GVX_VOLUME_DIR`) s těmito vlastnostmi:

- **Bloky 4 KiB a dynamické skupiny bloků 16 MiB (`meta_bg`, až 64 TiB)**: Roste dynamicky bez zdržení při alokaci řídkých souborů (`fallocate` na Linuxu, `fcntl(F_PREALLOCATE)` na macOS, `FileAllocationInfo` na Windows), podporuje limity růstu `size=` a dočasné svazky `ephemeral`, online odděluje uvolněné díry (`FITRIM`) a na čisté odpojení nebo přes `rungvx volume compact` zhutňuje nepoužívané koncové skupiny.
- **Žurnál JBD2 v režimu ordered (inode 8) a sdílené zámky**: Atomické potvrzování transakcí s kontrolními součty CRC-32 a bloky revoke, obnovu `fsckLite`, čítače `cgroup2` `io.stat` a `/proc/diskstats` a zámky `LOCK_SH` pouze pro čtení, které umožňují větvení svazků s copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`) a také perzistentní kořenové souborové systémy (`-rootfs-volume`).
- **Podpora horní vrstvy `overlayfs`**: Implementuje rozšířené atributy `trusted.overlay.*` a `security.capability`, whiteouty znakových zařízení (`0:0`), hlášení položek adresáře `d_type` a `RENAME_EXCHANGE`.

### Živé řízení (`gvx-ctrl/2`), kontrolní body a obnova a rozšíření

Nedávná vydání `gvx` rozšiřují model jediného procesu o nástroje životního cyklu bezpečné vůči uzamčení:

- **Živé řízení (`gvx-ctrl/2`)**: Navázání `-S`/`--control-socket` (nebo `--name NAME --control`) před uzamčením umožňuje `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, živou `update` (paměť, kvótu CPU, PID, izolaci LAN, šířku pásma NAT, ladicí parametry), `port` / `port-forward`, `unix-forward`, `net-policy` a `mount serve` obsluhované klientem (`fsimpl/rpcfs`) bez oslabení omezení hostitele.
- **Kontrolní body a obnova bezpečné vůči uzamčení**: Předotevření `-checkpoint-dir` a `-S` umožňuje `rungvx checkpoint` uložit celou paměť hosta, stav úloh, připojení a síťové jmenné prostory do balíčku se 4 soubory (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) a obnovit jej v novém, uzamčeném procesu přes `rungvx restore`.
- **SPI pro rozšíření sandboxu (podmodul `ext/`)**: Udržuje základní binární soubor `rungvx` čistě v Go (`CGO_ENABLED=0`), a přitom umožňuje rozšíření zvolená při kompilaci, například vykreslování GPU na macOS bez grafického rozhraní (`ext/cmd/rungvx` sestavený s `-tags ext_gpu`, podporující `-gpu=venus` a `-gpu=virgl` přes `gvx-gpu-renderer`). Spuštěním `rungvx version -V` zobrazíte zkompilované možnosti sestavení a rozšíření.
- **Úložiště SDK, síť a balíčkování slim vydání (`v0.25`–`v0.27`)**: Podporuje externí metadatové adresáře `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), volitelné omezené nativní symbolické odkazy hostitele (`--mount ...,symlinks=contained`), L3 propojení paketů dodaná vkládajícím kódem (`NetModeLink` / `Config.LinkConn`), sdílené instance `LayerCache` s perzistentním ukládáním do mezipaměti ověření `.erofs.id` a sestavení vydání bez mrtvých metod (`tools/slimlink`, které snižuje velikost archivu o 13–14 %).

---

## Praktické úlohy: Docker Engine, Kubernetes (`k3s` + `Calico`) a Go SDK

### Instalace `rungvx`: předkompilovaná vydání s atestací SLSA nebo `go install`

Můžete stáhnout předkompilovaný archiv `rungvx` pro `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` nebo `android/arm64` (`gvx-android.aar`) z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (každý sestavený kanálem vydání SLSA s balíčkem původu Sigstore a souborem `SHA256SUMS`), nebo nainstalovat přímo ze zdrojového kódu pomocí Go `1.27.4+` (`go install`). Pro grafické rozhraní na macOS nebo Windows viz aplikaci [GVX Desktop](https://github.com/ironpark/gvx-desktop), kterou udržuje komunita.

> **Poznámka k přejmenování CLI**: Samostatný binární soubor CLI a balíček vstupního bodu Go byly přejmenovány z `rungv` (`z.gfire.dev/gvx/cmd/rungv`) na `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) ve verzi `v0.23`.

```sh
# Možnost A: Stáhněte nejnovější předkompilované vydání (automaticky detekuje OS/architekturu; ověří SHA-256)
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

# Volitelné: ověřte původ SLSA, pokud je nainstalováno GitHub CLI (gh)
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Možnost B: Instalace přímo pomocí Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Na macOS (`darwin/arm64`) je předkompilovaný archiv vydání již podepsán oprávněním `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` odstraní karanténu prohlížeče). Pokud sestavujete lokálně pomocí `go install` nebo `go build` na macOS, podepište binární soubor příkazem `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Spuštění neprivilegovaného Docker Engine (`docker:dind`)

Podle [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) můžete spustit nezměněný kontejner `docker:dind` uvnitř `rungvx` na Windows, macOS nebo Linuxu a ovládat jej pomocí vašeho hostitelského CLI `docker`:

```sh
# 1. Vytvořte hostitelský adresář pro přeposlaný Unix socket
mkdir -p ~/.gvx

# 2. Spusťte docker:dind uvnitř sandboxu gvx s svazkem ext4lite
#    --auto-publish automaticky naváže `docker run -p` / porty Compose na 127.0.0.1
#    (nebo nahraďte --auto-publish statickým `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

V druhém terminálu nasměrujte své hostitelské CLI `docker` na socket sandboxu (při provozu za firemním proxy serverem s kontrolou TLS přidejte `--host-ca-certs` k `rungvx run`):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Výstup: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Spuštění Kubernetes (`k3s` + `Calico`) v neprivilegovaných sandboxech

Podle [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), protože `gvx` implementuje `/dev/kmsg`, `cgroup` v2 (`memory.max` s OOM killerem, omezování šířky pásma `cpu.max`, `pids.max` a `io.stat`), `/proc/diskstats`, síťová zařízení netlink `wireguard` a `vxlan`, `ipset` a `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), dosáhne nezměněný obraz `rancher/k3s` stavu `Ready` uvnitř jediného procesu `rungvx`:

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

Několik uzlů `gvx` můžete také připojit přes WireGuard (`flannel-backend=wireguard-native` nebo síť `wg0`) s vestavěným vysoce dostupným `etcd`, nebo spustit **Calico** (`calico-vxlan.yaml` s `FELIX_IPTABLESBACKEND=Legacy`) a vynucovat `NetworkPolicy` Kubernetes výhradně v uživatelském prostoru.

### 3. Vkládání kontejnerů Linux do Go přes `z.gfire.dev/gvx/pkg/gvx`

Aplikace v Go mohou vkládat kontejnery Linux přímo bez externího démona kontejnerů:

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

## Další čtení v této sérii

1. **[gvx: Spouštění kontejnerů Linux, Dockeru a Kubernetes v jediném neprivilegovaném procesu](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (tento příspěvek)
2. **[Spouštění Dockeru, docker build a docker compose bez root oprávnění nebo uživatelských jmenných prostorů](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Jak zavést `docker:dind` v uzamčených sandboxech, kde jsou blokovány `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse`.
3. **[Spouštění Docker-in-Docker uvnitř gVisor a vnořených sandboxů s gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Proč `apt-get install docker.io` a vnořený `runsc` selhávají uvnitř `gVisor` přes pět jaderných bariér a jak `gvx` spouští vnořený `docker:dind` pomocí smyčky futex ve sdílené paměti.
4. **[Rychlá izolovaná prostředí Dockeru pro rollouty posilovacího učení agentů AI s gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Škálování `SWE-bench` a rolloutů posilovacího učení agentů pomocí stovek paralelních neprivilegovaných instancí `docker:dind` a resetů svazků `.ext4` s copy-on-write za 100 milisekund.
