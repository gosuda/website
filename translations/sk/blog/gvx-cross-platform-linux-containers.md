---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Spúšťanie Linux Containers, Docker a Kubernetes v jednom neprivilegovanom procese'
description: Technický prehľad nástroja gvx (rungvx CLI a Go SDK), bezpečnostne spevneného a multiplatformového container runtime postaveného na používateľskom jadre gVisor, ktorý bezpečne spúšťa Linux kontajnery, Docker-in-Docker a multi-node HA Kubernetes v jedinom neprivilegovanom procese naprieč systémami Windows, macOS, Linux a Android.
language: sk
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Úvod: Bezpečnostne spevnené kontajnery bez root oprávnení a bez hostiteľských démonov

Spúšťanie Linuxových kontajnerov, `docker build` alebo Kubernetes vo vývojovom stroji, CI runneri alebo viacnájomnom cloudovom uzle zvyčajne vynúti nepríjemný bezpečnostný kompromis:

- Na **Linuxe** štandardné OCI runtime (`runc`, `crun`, `runsc`) vyžadujú buď oprávnenia `root`, sprístupnenie hostiteľského `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`), alebo používateľské namespace (`unshare(CLONE_NEWUSER)`), ktoré rozširujú útočnú plochu hostiteľského jadra.
- Na **Windows** a **macOS** kontajnerové enginy (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) spúšťajú plné jadro virtuálneho stroja s Linuxom v rámci WSL2, Hyper-V alebo `Virtualization.framework` a v rámci tohto VM prevádzkujú trvalý démon na pozadí.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx` a Go SDK `z.gfire.dev/gvx/pkg/gvx`) poskytuje **bezpečnú alternatívu bez privilégií**. Je vytvorený ako fork používateľského priestoru Linuxového jadra Google **gVisor** (`Sentry`) a používateľského sieťového zásobníka (`netstack`), ktorý možno sledovať voči upstreamu, s auditovanou zmenou `< 5.0%` oproti týždenným upstream vydaniam. `gvx` spúšťa nezmenené ELF64 binárne súbory `linux/amd64` a `linux/arm64` a kontajnery OCI priamo vnútri **jediného neprivilegovaného, samozamknutého hostiteľského procesu** na systémoch Windows, macOS, Linux a Android.

> **Bezpečnostná záruka (obrana do hĺbky s tromi kruhmi)**: `gvx` nikdy neoslabuje bezpečnostné hranice hostiteľského operačného systému, nikdy neinštaluje ovládače jadra a nikdy nevyžaduje `root`, `sudo`, `--privileged` na hostiteľovi ani `CLONE_NEWUSER`. Predtým, než vykoná jedinú inštrukciu hosťa, `gvx` uzamkne vlastný hostiteľský proces pomocou Windows Untrusted/Restricted Tokens a Job Objects, macOS Seatbelt (`deny default`) alebo Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Všetky systémové volania hosťa, virtuálne privilégiá `UID 0`, pripojenia (`VFS2`) a sieťové tabuľky (`netstack`) sú prísne obmedzené v rámci pamäťovo bezpečného Go jadra `Sentry`.

| Runtime                    | Hostiteľský OS                                                     |     Studený štart | Pamäťová stopa   | Potrebný správca alebo `sudo` | Démon VM na pozadí   | Priame spustenie OCI obrazu |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :---------------------------- | :------------------- | :-------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) a macOS (`arm64`)                       |    `~12 až 20 ms` |        `~30 MiB` | Nie                           | Nie                  | Áno                         |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (iba voliteľne) |     `~2 až 50 ms` |        `~31 MiB` | Nie                           | Nie                  | Áno                         |
| **WSL2 / Docker Desktop**  | Windows a macOS                                                    |  `800 až 2500 ms` |      `> 512 MiB` | Áno (počiatočné nastavenie)   | Áno                  | Vyžaduje démon              |
| **QEMU (Full System)**     | Windows a macOS                                                    | `1500 až 4000 ms` |      `> 256 MiB` | Nie                           | Nie                  | Vyžaduje diskový obraz      |

Na Windows ani macOS sa nespúšťa žiadne Linuxové jadro virtuálneho stroja. Na hostiteľovi nebeží žiadny démon na pozadí. Na hostiteľskom operačnom systéme nie sú potrebné `root`, `sudo`, používateľské namespace (`CLONE_NEWUSER`), `mount(2)`, ovládače `TUN`/`TAP` ani oprávnenia `CAP_NET_ADMIN`. V rámci tohto neprivilegovaného procesu `gvx` spúšťa **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` a **viacuzlový vysoko dostupný Kubernetes (`k3s` s vnoreným `etcd` a `Calico` CNI)**.

---

## Životný cyklus kontajnera a trojkruhové zamknutie hostiteľa

Každá sandbox `gvx` beží vnútri jediného neprivilegovaného hostiteľského procesu a vynucuje trojfázový životný cyklus: predotvorenie všetkých potrebných deskriptorov súborov a soketov hostiteľa, zamknutie procesu hostiteľského operačného systému prostredníctvom `pkg/hostlockdown` a vstup do vykonávacej slučky `Sentry` v rámci procesu.

![Životný cyklus kontajnera gvx a samozamknutie hostiteľa](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Predtým, než odovzdá riadenie prvej inštrukcii hosťa, `gvx` predotvorí svoje cachované deskriptory vrstiev obrazu `.erofs`, deskriptory súborov zväzkov `.ext4`, handle `/workspace` `*os.Root`, kontrolné/checkpointové deskriptory (`-S`, `-checkpoint-dir`) a sieťové sokety hostiteľa, potom zavolá `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Volá `AdjustTokenPrivileges` s `SE_PRIVILEGE_REMOVED`, aby odobralo privilégiá na mieste, spúšťa uzamknuté pomocné vlákna `winMountBroker` a `winNetBroker`, viaže vlákna s obmedzeným tokenom `NULL_SID` cez prehliadacieho na pozadí, znižuje **primárny token samotný na integritu Untrusted (`S-1-16-0`)**, priraďuje proces k anonymnému Job Object s `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` a `JOB_OBJECT_UILIMIT_ALL` a povoľuje `DisallowWin32kSystemCalls = 1` cez `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Pripína `GOMAXPROCS`, nastavuje `RLIMIT_NPROC = 0` a aplikuje profil Seatbelt začínajúci od `(version 1)(deny default)`, ktorý blokuje `process-fork`, `process-exec*`, nenaviazané otvorenia `file-*` a neautorizované väzby (povoľuje iba explicitné cesty pripojenia, plus väzby `localhost:*`, keď je aktívny `--auto-publish` alebo `--dynamic-ports`).
3. **Linux a Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Aplikuje **sadu pravidiel Landlock (ABI v1–v5)** obmedzenú na pripojené cesty hostiteľa naprieč všetkými vláknami, nastavuje `PR_SET_NO_NEW_PRIVS` a inštaluje povolený zoznam BPF `seccomp` `Sentry` naprieč všetkými vláknami (`SECCOMP_FILTER_FLAG_TSYNC`) s explicitnými pravidlami `EPERM` pre `execve`, `execveat`, `clone`, `openat` a `socket`. (Na Androide `pkg/hostlockdown` deteguje filter `seccomp` procesu Zygote, preskakuje Landlock a spolieha sa na SELinux domény podľa UID.)

---

## Zachytávanie systémových volaní naprieč platformami a stránkovanie 4 KB (`pkg/sentry/platform`)

Binárne súbory Linuxu ELF64 predpokladajú granularitu pamäťových stránok 4 KB (`0x1000`) pre mapovanie segmentov `mmap(MAP_FIXED)`. Avšak `VirtualAlloc` a `MapViewOfFile3` vo Windows vynucujú zarovnanie na 64 KB (`0x10000`) a Apple Silicon macOS (`darwin/arm64`), 16 KB jadrá Linuxu `arm64` a Android 16 používajú hostiteľské stránky 16 KB (`0x4000`). Každý operačný systém navyše vyžaduje iný mechanizmus na zachytenie inštrukcií Linuxu `SYSCALL` (`amd64`) a `SVC #0` (`arm64`) bez spustenia Linuxového VM.

`gvx` rieši oba problémy naprieč vykonávacími backendmi, ktoré implementujú `pkg/sentry/platform.Context` (vyberané cez `--backend=auto|whpx|hvf|systrap`, pričom `--platform linux/ARCH` vyberá architektúru obrazu OCI):

![Zachytávanie systémových volaní gvx na platforme a mechanika stránkovania 4KB](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Hardvérový engine Windows: `platform/whpx` (`WinHvPlatform.dll`)

Na `windows/amd64` a `windows/arm64` `platform/whpx` (zdieľajúci `platform/hvcommon` s `hvf`) vytvára ľahkú partíciu hypervisora cez `WHvCreatePartition` bez spustenia jadra hosťovského operačného systému:

- **Oddeľovač stránkovania 64 KB na 4 KB**: `whpx` registruje každú arénu `pgalloc.MemoryFile` pri partícii raz cez `WHvMapGpaRange`. Následné volania `MapFile` a `Unmap` upravujú iba tabuľky stránok hosťa v rámci partície a vynucujú presné oprávnenia `R/W/X` na úrovni 4 KB napriek granularite alokácie 64 KB vo Windows.
- **Výmena registrov bez API cez `CommPage`**:
  - Na `amd64` `SYSCALL` hosťa v Ring 3 vstupuje do stubu `MSR_LSTAR` bežiaceho v Ring 0 v rámci partície (`stubgen_x86.go`), ktorý uloží GPR rýchlej cesty systémových volaní (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) do zdieľanej `CommPage` veľkosti 4 KB a vykoná `HLT` na ukončenie `WHvRunVirtualProcessor`.
  - Na `arm64` `SVC #0` hosťa EL0 vstupuje do vektorov EL1 (`stubgen_a64.go`), ukladá `X0..X8, SP_EL0, ELR_EL1, PSTATE` do `CommPage` a načíta z nenamapovanej GPA nula, aby spustil pamäťový výstup späť do `Sentry`.

### 2. Hardvérový engine macOS: `platform/hvf` (`Hypervisor.framework`)

Na Apple Silicon (`darwin/arm64`; Intel Mac nie sú podporované) `platform/hvf` spúšťa vlákna kontajnerov vnútri vCPU `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Dvojstupňový prevod MMU 4 KB cez 16 KB**: Stage-2 (`hv_vm_map`) mapuje časti pamäťového súboru po 1 GiB do priestoru Intermediate Physical Address (IPA) raz pri granularite hostiteľskej stránky 16 KB s `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Vnútri vCPU stub EL1 `bluepill` (`bluepill_arm64.go`) konfiguruje `TCR_EL1.TG0 = 0b00` (granula 4 KB) v `TTBR0_EL1` a napĺňa položky tabuliek stránok Stage-1 o veľkosti 4 KB s presnými oprávneniami `R-X` alebo `RW-` (`UXN=1`). Keďže ARM64 MMU vynucuje prienik oprávnení Stage-1 a Stage-2, hardvér zachytáva chyby oprávnení presne na hraniciach 4 KB.
- **Zachytenie systémového volania**: `SVC #0` hosťa EL0 smeruje do `VBAR_EL1` úrovne EL1, uloží registre do zdieľanej `CommPage` veľkosti 4 KB a vykoná `HVC #0`, aby sa vrátil z `hv_vcpu_run` do vlákna Go `Sentry`.

### 3. Voliteľný používateľský režim Windows: `platform/systrap` (`winsystrap`)

Keď hardvérová virtualizácia nie je k dispozícii (napríklad vo vnorených cloudových VM), `winsystrap` spúšťa **dôveryhodné** pracovné záťaže hosťa v používateľskom režime na `windows/amd64` a `windows/arm64`. Keďže Windows neponúka jadrové zachytenie systémových volaní porovnateľné s `seccomp` v Linuxe, `--backend=auto` zlyháva uzavretým spôsobom, keď chýba WHP, pokiaľ explicitne nezvolíte `--backend=systrap` alebo `-allow-unconfined-systrap`:

- **Hardvérová izolácia `CR3` / `TTBR0_EL1`**: Vlákna hosťa bežia vnútri izolovaných podprocesov stubov spúšťaných z vygenerovaného spustiteľného súboru veľkosti 1 KB (`stubimage_xplat.go`), obmedzených tokenom Low-Integrity a Job Object.
- **Opravy binárneho kódu na mieste a IPC `winSysmsg`**: Na `amd64` patcher (`patcher_amd64_xplat.go`) nahrádza 2-bajtové inštrukcie `syscall` (`0f 05`) 5-bajtovými skokmi `jmp rel32` (alebo pascami bodov zlomu `CC 90`, keď nie je dostupné 5-bajtové okno) do ostrova rýchlej cesty. Na `arm64` je `svc #0` opravené vetvou `B` do slotu ostrova. Ostrov ukladá registre do zdieľanej stránky `winSysmsg` a synchronizuje sa so `Sentry` cez `WaitOnAddress` a `WakeByAddressSingle`, zatiaľ čo neopravené pasce a chyby stránok sa zastavujú na Windows Debug Object (`WaitForDebugEventEx`).

### 4. Používateľský režim Linux a Android: `platform/systrap`

Na `linux/amd64`, `linux/arm64` (obe hostiteľské stránky 4 KiB aj 16 KiB, cez `subblock_xplat.go`) a `android/arm64` (zabalené ako `librungvx.so` v `gvx-android.aar`) `systrap` spúšťa vlákna hosťa (`sysmsg`), ktoré zachytávajú systémové volania hosťa cez `SECCOMP_RET_TRAP` (`SIGSYS`) a binárne opravujú miesta `syscall` do trampolíny v zdieľanej pamäti (`sysmsg`) synchronizovanej cez `SYS_FUTEX`. Pomocné `syscallThread` (`syscall_thread.go`) vykonáva operácie nad adresným priestorom (`mmap`, `munmap`, `clone`) cez `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Keď `gvx` beží vnútri vonkajšieho `gVisor` (`runsc`) alebo sandboxu `rungvx`, kde jediný slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` vracia `EBUSY`, `gvx` automaticky prepne `syscallThread` na slučku futex v zdieľanej pamäti (`_RUN_SYSCALL_LOOP`), ako je podrobne opísané v [3. časti tejto série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Ako `gvx` mapuje systémové volania Linuxu hosťa na virtuálne podsystémy a handle hostiteľa

Keď engine platformy zachytí inštrukciu `SYSCALL` (`amd64`) alebo `SVC #0` (`arm64`) hosťa a zapíše registre hosťa do zdieľanej stránky 4 KB (`CommPage`, `sysmsg` alebo `winSysmsg`), riadenie sa vráti do goroutine úlohy `Sentry` v jazyku Go (`pkg/sentry/kernel/task_syscall.go`). Namiesto preposielania systémových volaní Linuxu do jadra hostiteľského operačného systému `Task.doSyscall()` uloží pôvodný stav registrov (`SyscallSaveOrig()`), vyhodnotí všetky BPF `seccomp` filtre v rámci hosťa a zastavenia `ptrace` a odošle číslo systémového volania cez `linux.AMD64` alebo `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, pokrývajúc ~370 systémových volaní Linuxu) do štyroch interných domén:

![Ako gvx mapuje systémové volania Linuxu hosťa na podsystémy a hostiteľský OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Doména systémových volaní                | Reprezentatívne systémové volania Linuxu hosťa                                                                              | Interný podsystém `gvx` (`pkg/sentry`)                                                                                         | Interakcia s hranicou hostiteľského OS (po `hostlockdown`)                                                                                                                                  |
| :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Proces, namespace, mount a synchronizácia** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuálne poverenia, tabuľka futex a `VFS2` v pamäti (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nulové systémové volania hostiteľa** (100% stav Go v pamäti; úplne neviditeľné pre hostiteľský OS)                                                                                       |
| **B. Virtuálna pamäť (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (strom VMA 4 KB) a `pgalloc.MemoryFile`                                                                     | Obojsmerné aktualizácie tabuliek stránok 4 KB cez `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` alebo `mmap`/`mprotect` stubu                                                                |
| **C. Súbory a úložisko (`VFS2`)**        | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Smerovač tabuľky pripojení `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)       | Obojsmerné `pread`/`pwrite` nad 1 pripnutým FD `.erofs` alebo 1 FD `.ext4`, obmedzené relatívne prechádzania nad `*os.Root` alebo RPC `gvx-ctrl/2`                                       |
| **D. Sieťovanie a Netfilter**            | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Používateľský priestor `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)        | Komunikácia v rámci sandboxu nepoužíva **žiadne systémové volania hostiteľa**; externá komunikácia sa mapuje na `net.Dial`/`net.Listen` (`-net=nat`, voliteľne `--nat-policy-file` a limity šírky pásma) alebo 1 UDP soket (`-net=wg`) |

Keď handler vráti `(rval, ctrl, err)`, `Task.doSyscallInvoke()` prevedie každú chybu na záporný Linux `errno` (`-ExtractErrno(err, sysno)`), zapíše návratovú hodnotu späť do zdieľanej stránky registrov (`RAX` na `amd64`, `X0` na `arm64`) a obnoví vykonávanie hosťa.

---

## Úložisko (`VFS2`), dvojstopová sieť (`netstack`) a živé riadenie

Všetky operácie so súbormi a sieťou hosťa sú obsluhované vnútri jazyka Go `Sentry` cez súborové systémy `VFS2` a dve stopy `pkg/netbackend`:

![Úložiská VFS2 gvx a dvojstopový netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Úložný engine         | Úloha pripojenia v `gvx`                                                 | Podporný prostriedok hostiteľa           | Volania `openat` / `NtCreateFile` hostiteľa za behu | Skenovanie `WdFilter.sys` (Windows Defender) pre každý súbor |
| :-------------------- | :----------------------------------------------------------------------- | :--------------------------------------- | ---------------------------------------------------: | -----------------------------------------------------------: |
| **`fsimpl/erofs`**    | Iba na čítanie, spodné vrstvy OCI obrazu                                 | Jediný súbor `<sha256>.erofs` na vrstvu  |                                                  `0` |                                                          `0` |
| **`fsimpl/ext4lite`** | Pomenované zväzky (`-v name:/path`), `-rootfs-volume`, vrstvy `type=overlay` | Jediný súbor `<name>.ext4` na zväzok     |                                                  `0` |                                                          `0` |
| **`fsimpl/hostfs`**   | Bind mounty hostiteľa (`-workspace`, `-v /host:/guest`, pripojenia jedného súboru) | Pripnutý handle hostiteľa `*os.Root`     |                                  `O(hĺbka)` pre každé neuložené otvorenie |                                     `1` pri zatvorení každého hostiteľského súboru |

### Prečo `ext4lite` záleží pre Docker, Kubernetes a správcov balíkov

Extrahovanie alebo zápis desiatok tisíc kontajnerových súborov priamo na Windows NTFS alebo macOS APFS spúšťa skenovanie antivírusových minifiltrov (`WdFilter.sys`), kolízie citlivosti na veľkosť písmen a chýbajúce rozšírené atribúty POSIX.

`pkg/sentry/fsimpl/ext4lite` implementuje čisto Go súborový systém `ext4` vnútri jedného vopred otvoreného hostiteľského súboru (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` na Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` na macOS alebo `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` na Linuxe a Androide; prepísanie cez `-volume-dir` alebo `GVX_VOLUME_DIR`) s týmito vlastnosťami:

- **Bloky 4 KiB a dynamické skupiny blokov 16 MiB (`meta_bg`, až 64 TiB)**: Rastú dynamicky bez zastavení alokácie riedkych súborov (`fallocate` na Linuxe, `fcntl(F_PREALLOCATE)` na macOS, `FileAllocationInfo` na Windows), podporujú limity rastu `size=` a dočasné zväzky `ephemeral`, online uvoľňujú voľné diery (`FITRIM`) a kompaktujú nepoužívané koncové skupiny pri čistom odpojení alebo cez `rungvx volume compact`.
- **Žurnál JBD2 v režime ordered (inode 8) a zdieľané zámky**: Atómové potvrdenia transakcií s kontrolnými súčtami CRC-32 a blokmi revoke, obnova `fsckLite`, počítadlá `cgroup2` `io.stat` a `/proc/diskstats` a zámky `LOCK_SH` len na čítanie, ktoré umožňujú vetvenie zväzkov copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), ako aj trvalé koreňové súborové systémy (`-rootfs-volume`).
- **Podpora hornej vrstvy `overlayfs`**: Implementuje rozšírené atribúty `trusted.overlay.*` a `security.capability`, znakové zariadenia whiteout (`0:0`), hlásenie záznamov adresárov `d_type` a `RENAME_EXCHANGE`.

### Živé riadenie (`gvx-ctrl/2`), checkpoint/obnova a rozšírenia

Posledné vydania `gvx` rozširujú model jedného procesu o nástroje životného cyklu bezpečné voči zamknutiu:

- **Živé riadenie (`gvx-ctrl/2`)**: Viazanie `-S`/`--control-socket` (alebo `--name NAME --control`) pred zamknutím umožňuje `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, živé `update` (pamäť, kvóta CPU, PIDs, izolácia LAN, šírka pásma NAT, ladiace parametre), `port` / `port-forward`, `unix-forward`, `net-policy` a `mount serve` obsluhované klientom (`fsimpl/rpcfs`) bez oslabenia obmedzení hostiteľa.
- **Checkpoint a obnova bezpečné voči zamknutiu**: Predotvorenie `-checkpoint-dir` a `-S` umožňuje `rungvx checkpoint` zachytiť celú pamäť hosťa, stav úloh, pripojenia a sieťové namespace do balíka so 4 súbormi (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) a obnoviť ho v novom zamknutom procese cez `rungvx restore`.
- **SPI rozšírení sandboxu (podmodul `ext/`)**: Udržiava hlavný binárny súbor `rungvx` čisto v jazyku Go (`CGO_ENABLED=0`), zatiaľ čo umožňuje rozšírenia zvolené pri kompilácii, napríklad headless renderovanie GPU na macOS (`ext/cmd/rungvx` zostavený s `-tags ext_gpu`, podporujúci `-gpu=venus` a `-gpu=virgl` cez `gvx-gpu-renderer`). Spustite `rungvx version -V`, aby ste zistili skompilované možnosti zostavenia a rozšírenia.
- **Úložisko SDK, sieťovanie a balíkovanie úsporných vydaní (`v0.25`–`v0.27`)**: Podporuje externé metadátové adresáre `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), voliteľné obmedzené natívne symbolické odkazy hostiteľa (`--mount ...,symlinks=contained`), prepojenia paketov L3 dodané vkladačom (`NetModeLink` / `Config.LinkConn`), zdieľané inštancie `LayerCache` s overovacím cachovaním `.erofs.id` a zostavenia vydaní s eliminovanými nepoužívanými metódami (`tools/slimlink`, znižujúce veľkosť archívu o 13 % – 14 %).

---

## Praktické pracovné záťaže: Docker Engine, Kubernetes (`k3s` + `Calico`) a Go SDK

### Inštalácia `rungvx`: predkompilované vydania s SLSA atestáciou alebo `go install`

Môžete stiahnuť predkompilovaný archív `rungvx` pre `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` alebo `android/arm64` (`gvx-android.aar`) z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (každý zostavený SLSA release pipeline s balíkom proveniencie Sigstore a `SHA256SUMS`), alebo nainštalovať priamo zo zdrojového kódu pomocou Go `1.27.4+` (`go install`). Pre grafické rozhranie na macOS alebo Windows pozrite komunitne udržiavanú aplikáciu [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Poznámka k premenovaniu CLI**: Samostatný binárny súbor CLI a vstupný balík Go boli premenované z `rungv` (`z.gfire.dev/gvx/cmd/rungv`) na `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) vo `v0.23`.

```sh
# Možnosť A: Stiahnite najnovšie predkompilované vydanie (automaticky deteguje OS/arch; overuje SHA-256)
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

# Voliteľné: overte SLSA proveniencie, ak je nainštalovaný GitHub CLI (gh)
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Možnosť B: Inštalácia priamo cez Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Na macOS (`darwin/arm64`) je predkompilovaný archív vydania už podpísaný oprávnením `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` odstráni karanténu prehliadača). Ak zostavujete lokálne pomocou `go install` alebo `go build` na macOS, podpíšte binárny súbor príkazom `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Spustenie neprivilegovaného Docker Engine (`docker:dind`)

Podľa [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) môžete spustiť nezmenený kontajner `docker:dind` vnútri `rungvx` na Windows, macOS alebo Linuxe a riadiť ho pomocou vášho hostiteľského CLI `docker`:

```sh
# 1. Vytvorte hostiteľský adresár pre preposlaný Unix socket
mkdir -p ~/.gvx

# 2. Spustite docker:dind vnútri gvx sandboxu so zväzkom ext4lite
#    --auto-publish automaticky viaže `docker run -p` / porty Compose na 127.0.0.1
#    (alebo nahraďte --auto-publish statickým `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

V druhom termináli nasmerujte vaše hostiteľské CLI `docker` na socket sandboxu (pridajte `--host-ca-certs` k `rungvx run`, ak pracujete za firemným proxy so inšpekciou TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Výstup: overlayfs Alpine Linux ... (v kontajneri)

docker build -t myapp ./app
docker compose up -d
```

### 2. Spustenie Kubernetes (`k3s` + `Calico`) v neprivilegovaných sandboxoch

Podľa [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), keďže `gvx` implementuje `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM killer, `cpu.max` škrtenie šírky pásma, `pids.max` a `io.stat`), `/proc/diskstats`, sieťové zariadenia netlink `wireguard` a `vxlan`, `ipset` a `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), nezmenený obraz `rancher/k3s` dosiahne stav `Ready` vnútri jediného procesu `rungvx`:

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

Môžete tiež pripojiť viacero uzlov `gvx` cez WireGuard (`flannel-backend=wireguard-native` alebo sieť `wg0`) s vysokou dostupnosťou vnoreného `etcd`, alebo spustiť **Calico** (`calico-vxlan.yaml` s `FELIX_IPTABLESBACKEND=Legacy`), aby ste úplne v používateľskom priestore presadzovali `NetworkPolicy` Kubernetes.

### 3. Vkladanie kontajnerov Linuxu do jazyka Go cez `z.gfire.dev/gvx/pkg/gvx`

Aplikácie v jazyku Go môžu vkladať kontajnery Linuxu priamo bez externého démona kontajnerov:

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

## Ďalšie čítanie v tejto sérii

1. **[gvx: Spúšťanie Linuxových kontajnerov, Docker a Kubernetes v jednom neprivilegovanom procese](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (tento príspevok)
2. **[Spúšťanie Docker, docker build a docker compose bez root oprávnení alebo používateľských namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Ako zaviesť `docker:dind` v uzamknutých sandboxoch, kde sú blokované `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse`.
3. **[Spúšťanie Docker-in-Docker vnútri gVisor a vnorených sandboxov s gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Prečo `apt-get install docker.io` a vnorený `runsc` zlyhávajú vnútri `gVisor` na piatich bariérach jadra a ako `gvx` spúšťa vnorený `docker:dind` pomocou slučky futex v zdieľanej pamäti.
4. **[Rýchle izolované Docker prostredia pre RL rollouty AI agentov s gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Škálovanie `SWE-bench` a rollouty posilňovaného učenia agentov so stovkami paralelných neprivilegovaných inštancií `docker:dind` a 100-milisekundovými resetmi zväzkov `.ext4` typu copy-on-write.
