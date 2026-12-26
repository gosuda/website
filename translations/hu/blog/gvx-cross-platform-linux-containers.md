---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Linux-konténerek, Docker és Kubernetes futtatása egyetlen nem privilegizált folyamatban'
description: 'A gvx (rungvx CLI és Go SDK) technikai áttekintése: a gVisor felhasználói térben futó kernelre épülő, biztonsággal megerősített, többplatformos container runtime, amely Linux konténereket, Docker-in-Docker környezetet és többcsomópontos HA Kubernetes-fürtöket futtat biztonságosan egyetlen, nem privilegizált folyamatban Windows, macOS, Linux és Android operációs rendszereken.'
language: hu
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Bevezetés: Biztonságosan megerősített konténerek root jogosultság és host daemonok nélkül

Linux konténerek, `docker build` vagy Kubernetes futtatása fejlesztői gépen, CI runneren vagy többbérlős felhőcsomóponton általában kényelmetlen biztonsági kompromisszumra kényszerít:

- **Linuxon** a szabványos OCI futtatókörnyezetek (`runc`, `crun`, `runsc`) vagy `root` jogosultságot, vagy a host `/var/run/docker.sock` elérhetővé tételét, vagy `--privileged` (`CAP_SYS_ADMIN`) kapcsolót, vagy olyan felhasználói névtereket (`unshare(CLONE_NEWUSER)`) igényelnek, amelyek kibővítik a host kernel támadási felületét.
- **Windowson** és **macOS-en** a konténermotorok (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) teljes Linux virtuális gép kernelt indítanak a WSL2, a Hyper-V vagy a `Virtualization.framework` keretében, és ezen a virtuális gépen belül állandó háttérdaemont futtatnak.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI és a `z.gfire.dev/gvx/pkg/gvx` Go SDK) **biztonságos, nulla jogosultságú alternatívát** nyújt. A Google **gVisor** felhasználói térben futó Linux kernelének (`Sentry`) és felhasználói térbeli hálózati veremének (`netstack`) upstream-követhető elágazásaként készült, heti upstream kiadásokhoz képest `< 5.0%` auditált eltéréssel. A `gvx` módosítatlan `linux/amd64` és `linux/arm64` ELF64 binárisokat és OCI konténereket futtat közvetlenül **egyetlen, jogosultság nélküli, önmagát zároló host folyamaton belül** Windowson, macOS-en, Linuxon és Androidon.

> **Biztonsági garancia (háromgyűrűs mélységi védelem)**: A `gvx` soha nem gyengíti a host OS biztonsági határait, soha nem telepít kernel-illesztőprogramot, és soha nem igényel `root`-ot, `sudo`-t, host oldali `--privileged` kapcsolót vagy `CLONE_NEWUSER`-t. Mielőtt egyetlen vendég utasítást végrehajtana, a `gvx` saját host folyamatát zárolja: Windows Untrusted/Restricted tokenekkel és Job Objectekkel, macOS Seatbelt (`deny default`) profillal, vagy Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` segítségével. Minden vendég rendszerhívás, a virtuális `UID 0` jogosultságok, a csatolások (`VFS2`) és a hálózati táblák (`netstack`) szigorúan a memóriabiztos Go `Sentry` kernelen belül vannak korlátozva.

| Futtatókörnyezet           | Host OS                                                            |     Hidegindítás | Memórialábnyom   | Adminisztrátori vagy `sudo` szükséges | Háttérben futó VM-daemon | Közvetlen OCI-képfuttatás |
| :------------------------- | :----------------------------------------------------------------- | ---------------: | ---------------: | :------------------------------------ | :----------------------- | :------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) és macOS (`arm64`)                      | `~12 és 20 ms között` | `~30 MiB`   | Nem                                   | Nem                      | Igen                      |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (csak opcionális bekapcsolással) | `~2 és 50 ms között` | `~31 MiB` | Nem                                   | Nem                      | Igen                      |
| **WSL2 / Docker Desktop**  | Windows és macOS                                                   | `800 és 2500 ms között` | `> 512 MiB` | Igen (kezdeti beállítás)              | Igen                     | Daemont igényel           |
| **QEMU (teljes rendszer)** | Windows és macOS                                                   | `1500 és 4000 ms között` | `> 256 MiB` | Nem                                  | Nem                      | Lemezképet igényel        |

Nincs Linux VM-kernel indítása Windowson vagy macOS-en. A hoston nem fut háttérdaemon. A host OS-en nincs szükség `root`-ra, `sudo`-ra, felhasználói névterekre (`CLONE_NEWUSER`), `mount(2)`-re, `TUN`/`TAP` illesztőprogramokra vagy `CAP_NET_ADMIN` jogosultságra. Ebben a jogosultság nélküli folyamatban a `gvx` futtatja a **Docker-in-Docker (`docker:dind`)** környezetet, a `docker build`-et, a `docker compose`-t és a **többcsomópontos, magas rendelkezésre állású Kubernetes-t (`k3s` beágyazott `etcd`-vel és `Calico` CNI-vel)**.

---

## Konténer életciklus és háromgyűrűs host-zárolás

Minden `gvx` sandbox egyetlen jogosultság nélküli host folyamaton belül fut, és háromfázisú életciklust érvényesít: az összes szükséges host fájlleíró és socket előzetes megnyitását, a host OS folyamat zárolását a `pkg/hostlockdown` segítségével, majd belépést a folyamaton belüli `Sentry` végrehajtási ciklusba.

![gvx Konténer életciklus és host önzárolás](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Mielőtt az első vendég utasításnak átadná a vezérlést, a `gvx` előzetesen megnyitja a gyorsítótárazott `.erofs` képréteg-leírókat, a `.ext4` kötetfájl-leírókat, a `/workspace` `*os.Root` kezelőt, a vezérlő- és ellenőrzőpont-leírókat (`-S`, `-checkpoint-dir`) és a host hálózati socketeket, majd meghívja a `hostlockdown.Apply()` függvényt:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Meghívja az `AdjustTokenPrivileges` függvényt `SE_PRIVILEGE_REMOVED` jelzéssel a jogosultságok helyben történő eltávolítására, elindítja a zárolt `winMountBroker` és `winNetBroker` segédszálakat, háttérben futó takarítóval `NULL_SID` korlátozott szálfunkciókat köt, a **főtokent magát Untrusted integritásszintre (`S-1-16-0`)** állítja, a folyamatot egy névtelen Job Objecthez rendeli `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` és `JOB_OBJECT_UILIMIT_ALL` beállításokkal, és a `SetProcessMitigationPolicy` segítségével engedélyezi a `DisallowWin32kSystemCalls = 1` beállítást.
2. **macOS XNU (`lockdown_darwin.go`)**: Rögzíti a `GOMAXPROCS` értékét, beállítja a `RLIMIT_NPROC = 0` értéket, és olyan Seatbelt profilt alkalmaz, amely a `(version 1)(deny default)` profilból indul, és blokkolja a `process-fork`, `process-exec*`, kötetlen `file-*` megnyitásokat és a jogosulatlan bindeket (csak az explicit csatolási útvonalakat engedélyezi, valamint a `localhost:*` bindeket, ha a `--auto-publish` vagy a `--dynamic-ports` aktív).
3. **Linux és Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Alkalmaz egy **Landlock szabályrendszert (ABI v1–v5)**, amely az összes szálra kiterjedően a csatolt host útvonalakra korlátozódik, beállítja a `PR_SET_NO_NEW_PRIVS` jelzést, és az összes szálra telepíti a Sentry BPF `seccomp` engedélyezési listáját (`SECCOMP_FILTER_FLAG_TSYNC`), explicit `EPERM` szabályokkal az `execve`, `execveat`, `clone`, `openat` és `socket` hívásokra. (Androidon a `pkg/hostlockdown` felismeri a Zygote `seccomp` szűrőjét, kihagyja a Landlockot, és az UID-nként alkalmazott SELinux tartományokra támaszkodik.)

---

## Platformfüggetlen rendszerhívás-elfogás és 4 KB-os lapozás (`pkg/sentry/platform`)

A Linux ELF64 binárisok 4 KB-os (`0x1000`) memórialap-szemcsézettséget feltételeznek a `mmap(MAP_FIXED)` szegmens-leképezésekhez. A Windows `VirtualAlloc` és `MapViewOfFile3` viszont 64 KB-os (`0x10000`) igazítást kényszerít ki, az Apple Silicon macOS (`darwin/arm64`), a 16 KB-os lapú Linux `arm64` kernelek és az Android 16 pedig 16 KB-os (`0x4000`) host lapokat használ. Ráadásul minden operációs rendszer más mechanizmust igényel ahhoz, hogy a Linux `SYSCALL` (`amd64`) és `SVC #0` (`arm64`) utasításokat Linux virtuális gép indítása nélkül elfogja.

A `gvx` mindkét problémát megoldja a `pkg/sentry/platform.Context` interfészt megvalósító végrehajtási háttérrendszereken keresztül (a `--backend=auto|whpx|hvf|systrap` kapcsolóval választva, míg a `--platform linux/ARCH` az OCI-kép architektúráját határozza meg):

![gvx Platform rendszerhívás-elfogás és 4KB-os lapozás működése](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows hardveres motor: `platform/whpx` (`WinHvPlatform.dll`)

`windows/amd64` és `windows/arm64` rendszeren a `platform/whpx` (a `platform/hvcommon` modult megosztva a `hvf`-fel) könnyű hypervisor partíciót hoz létre a `WHvCreatePartition` függvénnyel, vendég OS-kernel indítása nélkül:

- **64 KB-ról 4 KB-ra váltó lapozási leválasztó**: A `whpx` a `pgalloc.MemoryFile` minden arénáját egyszer regisztrálja a partícióval a `WHvMapGpaRange` segítségével. A későbbi `MapFile` és `Unmap` hívások csak a partíción belüli vendég lapTáblákat módosítják, és a pontos 4 KB-os `R/W/X` jogosultságokat érvényesítik a Windows 64 KB-os foglalási szemcsézettsége ellenére.
- **Nulla API-s regiszter-csere a `CommPage` segítségével**:
  - `amd64` esetén a vendég Ring-3 `SYSCALL` egy partíción belüli Ring-0 `MSR_LSTAR` csonkba (`stubgen_x86.go`) lép, amely a gyors útvonalú rendszerhívás GPR-jeit (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) egy megosztott 4 KB-os `CommPage`-be menti, majd `HLT` utasítást hajt végre a `WHvRunVirtualProcessor` kilépéséhez.
  - `arm64` esetén a vendég EL0 `SVC #0` az EL1 vektorokba lép (`stubgen_a64.go`), a `X0..X8, SP_EL0, ELR_EL1, PSTATE` értékeket a `CommPage`-be menti, majd egy nem leképezett, nulla GPA-címről tölt be, hogy memóriakilépést váltson ki a Sentry felé.

### 2. macOS hardveres motor: `platform/hvf` (`Hypervisor.framework`)

Apple Silicon (`darwin/arm64`; az Intel Mac-ek nem támogatottak) esetén a `platform/hvf` a konténer szálait a `Hypervisor.framework` vCPU-in (`hv_vm_create`, `hv_vcpu_run`) futtatja:

- **Kétszintű 4 KB-os MMU-fordítás 16 KB-os lapokon**: A Stage-2 (`hv_vm_map`) az 1 GiB-os memóriafájl-darabokat egyszer, 16 KB-os host lapszemcsézettséggel képezi le az Intermediate Physical Address (IPA) térbe, a `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC` jogosultságokkal. A vCPU-n belül az EL1 `bluepill` csonk (`bluepill_arm64.go`) beállítja a `TCR_EL1.TG0 = 0b00` értéket (4 KB-os granulátum) a `TTBR0_EL1`-ben, és 4 KB-os Stage-1 lapfordítási bejegyzéseket tölt fel pontos `R-X` vagy `RW-` (`UXN=1`) jogosultságokkal. Mivel az ARM64 MMU a Stage-1 és Stage-2 jogosultságok metszetét érvényesíti, a hardver pontosan 4 KB-os határokon csapdázza a jogosultsági hibákat.
- **Rendszerhívás-csapda**: A vendég EL0 `SVC #0` az EL1 `VBAR_EL1` vektorra csapdázódik, a regisztereket a megosztott 4 KB-os `CommPage`-be menti, majd `HVC #0` utasítást hajt végre, hogy a `hv_vcpu_run` függvényből visszatérjen a Go Sentry szálhoz.

### 3. Windows opcionális felhasználói módú motor: `platform/systrap` (`winsystrap`)

Ha a hardveres virtualizáció nem érhető el (például beágyazott felhőbeli virtuális gépeken), a `winsystrap` **megbízható** vendég munkaterheléseket futtat felhasználói módban `windows/amd64` és `windows/arm64` rendszeren. Mivel a Windows nem kínál a Linux `seccomp`-hez hasonló kernelszintű rendszerhívás-csapdát, a `--backend=auto` zárt módon meghiúsul, ha a WHP hiányzik, kivéve, ha kifejezetten bekapcsolja a `--backend=systrap` vagy a `-allow-unconfined-systrap` kapcsolót:

- **Hardveres `CR3` / `TTBR0_EL1` izoláció**: A vendégszálak izolált csonk-alfolyamatokban futnak, amelyek egy generált 1 KB-os végrehajtható fájlból (`stubimage_xplat.go`) indulnak, és egy Low-Integrity tokennel és Job Objecttel korlátozottak.
- **Helyben történő bináris javítás és `winSysmsg` IPC**: `amd64` esetén a javító (`patcher_amd64_xplat.go`) a 2 bájtos `syscall` (`0f 05`) utasításokat 5 bájtos `jmp rel32` ugrásokra cseréli (vagy `CC 90` töréspont-csapdákra, ha nincs elegendő 5 bájtos ablak), egy gyors útvonali szigetbe. `arm64` esetén az `svc #0` egy `B` elágazásra javítódik egy sziget-helyre. A sziget a regisztereket a megosztott `winSysmsg` lapra menti, és a `WaitOnAddress` és `WakeByAddressSingle` függvényekkel szinkronizál a Sentry-vel, míg a nem javított csapdák és laphibák egy Windows Debug Objecten állnak meg (`WaitForDebugEventEx`).

### 4. Linux és Android felhasználói módú motor: `platform/systrap`

`linux/amd64`, `linux/arm64` (mindkettő 4 KiB-os és 16 KiB-os host lapokkal, a `subblock_xplat.go` révén) és `android/arm64` (a `gvx-android.aar` belsejében `librungvx.so` néven csomagolva) esetén a `systrap` olyan vendégszálakat (`sysmsg`) futtat, amelyek a vendég rendszerhívásokat `SECCOMP_RET_TRAP` (`SIGSYS`) segítségével csapdázzák, és a `syscall` helyeket bináris módon egy megosztott memóriás trambulinba (`sysmsg`) javítják, a `SYS_FUTEX` segítségével szinkronizálva. Ezzel párhuzamosan egy csonk `syscallThread` (`syscall_thread.go`) a címtérműveleteket (`mmap`, `munmap`, `clone`) a `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`) révén hajtja végre. Ha a `gvx` egy külső `gVisor` (`runsc`) vagy `rungvx` sandboxon belül fut, ahol az egyetlen `SECCOMP_FILTER_FLAG_NEW_LISTENER` hely `EBUSY` hibát ad vissza, a `gvx` automatikusan átvált a `syscallThread`-re egy megosztott memóriás futex-ciklusra (`_RUN_SYSCALL_LOOP`), ahogy azt a [sorozat 3. része](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) részletezi.

---

## Hogyan képezi le a `gvx` a vendég Linux rendszerhívásokat virtuális alrendszerekre és host-erőforrásokra

Miután a platformmotor elfogta a vendég `SYSCALL` (`amd64`) vagy `SVC #0` (`arm64`) utasítást, és a vendég regisztereket a 4 KB-os megosztott lapra (`CommPage`, `sysmsg` vagy `winSysmsg`) írta, a vezérlés visszatér a Go `Sentry` task goroutine-hoz (`pkg/sentry/kernel/task_syscall.go`). Ahelyett, hogy a Linux rendszerhívásokat a mögöttes host OS kernelnek továbbítaná, a `Task.doSyscall()` elmenti az eredeti regiszterállapotot (`SyscallSaveOrig()`), kiértékeli a vendégen belüli BPF `seccomp` szűrőket és `ptrace` megállásokat, majd a rendszerhívás számát a `linux.AMD64` vagy a `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, mintegy 370 Linux rendszerhívást lefedve) segítségével négy belső tartományba irányítja:

![Hogyan képezi le a gvx a vendég Linux rendszerhívásokat alrendszerekre és a host OS-re](/assets/images/gvx/gvx-syscall-mapping.png)

| Rendszerhívás-tartomány                  | Reprezentatív vendég Linux rendszerhívások                                                                                  | Belső `gvx` alrendszer (`pkg/sentry`)                                                                                          | Host OS határinterakció (`hostlockdown` után)                                                                                                                                              |
| :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Folyamat, névtér, csatolás és szinkronizáció** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuális hitelesítő adatok, futex-tábla és memóriabeli `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nulla host rendszerhívás** (100%-ban memóriabeli Go állapot; a host OS számára teljesen láthatatlan)                                                                                      |
| **B. Virtuális memória (`MM`)**          | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB-os VMA-fa) és `pgalloc.MemoryFile`                                                                    | Kétirányú 4 KB-os lapfordítás-frissítések a `WHvMapGpaRange`, a `hv_vm_map` + `TTBR0_EL1`, vagy a csonk `mmap`/`mprotect` révén                                                             |
| **C. Fájl és tárolás (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` csatolási táblaútválasztó (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)         | Kétirányú `pread`/`pwrite` egy rögzített `.erofs` FD-n vagy egy `.ext4` FD-n, hatókörre korlátozott relatív bejárások a `*os.Root`-on, vagy `gvx-ctrl/2` RPC                              |
| **D. Hálózat és Netfilter**              | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Felhasználói térbeli `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)           | A sandboxon belüli forgalom **nulla host rendszerhívást** használ; a külső forgalom a `net.Dial`/`net.Listen` függvényekre (`-net=nat`, opcionális `--nat-policy-file` és sávszélesség-korlátok) vagy 1 UDP socketre (`-net=wg`) képeződik le |

Amikor a kezelő `(rval, ctrl, err)` értékkel tér vissza, a `Task.doSyscallInvoke()` minden hibát negatív Linux `errno`-vá alakít (`-ExtractErrno(err, sysno)`), a visszatérési értéket visszaírja a megosztott regiszterlapra (`amd64` esetén `RAX`, `arm64` esetén `X0`), és folytatja a vendég végrehajtását.

---

## Tárolás (`VFS2`), kétsávos hálózat (`netstack`) és élő vezérlés

Minden vendég fájl- és hálózati művelet a Go `Sentry`-n belül zajlik, `VFS2` fájlrendszereken és két `pkg/netbackend` sávon keresztül:

![gvx VFS2 tárolómotorok és kétsávos netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Tárolómotor           | Csatolási szerep a `gvx`-ben                                             | Mögöttes host erőforrás                | Host `openat` / `NtCreateFile` hívások futás közben | Fájlonkénti Windows Defender (`WdFilter.sys`) vizsgálatok |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | ---------------------------------------------------: | --------------------------------------------------------: |
| **`fsimpl/erofs`**    | Csak olvasható OCI-képrétegek alsó rétegei                               | Rétegenként egy `<sha256>.erofs` fájl  |                                                `0` |                                                      `0` |
| **`fsimpl/ext4lite`** | Elnevezett kötetek (`-v name:/path`), `-rootfs-volume`, `type=overlay` rétegek | Kötetenként egy `<name>.ext4` fájl |                                                `0` |                                                      `0` |
| **`fsimpl/hostfs`**   | Host bind csatolások (`-workspace`, `-v /host:/guest`, egyfájlos csatolások) | Rögzített `*os.Root` host kezelő      |                             Gyorsítótárazatlan megnyitásonként `O(depth)` |                                  Host fájlonként lezáráskor `1` |

### Miért fontos az `ext4lite` a Docker, a Kubernetes és a csomagkezelők számára

Több tízezer konténerfájl közvetlen kiírása vagy kibontása Windows NTFS-re vagy macOS APFS-re vírusirtó minifilter-vizsgálatokat (`WdFilter.sys`), kis- és nagybetű-ütközéseket és hiányzó POSIX kiterjesztett attribútumokat vált ki.

A `pkg/sentry/fsimpl/ext4lite` egy tisztán Go nyelvű `ext4` fájlrendszert valósít meg egyetlen, előzetesen megnyitott host fájlban (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` Windowson, `~/Library/Application Support/gvx/volumes/<name>.ext4` macOS-en, vagy `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` Linuxon és Androidon; felülírható a `-volume-dir` kapcsolóval vagy a `GVX_VOLUME_DIR` változóval), az alábbiakkal:

- **4 KiB-os blokkok és 16 MiB-os dinamikus blokkcsoportok (`meta_bg`, legfeljebb 64 TiB)**: Dinamikusan nő anélkül, hogy ritka fájl-foglalási torlódások lépnének fel (`fallocate` Linuxon, `fcntl(F_PREALLOCATE)` macOS-en, `FileAllocationInfo` Windowson), támogatja a `size=` növekedési korlátokat és az `ephemeral` ideiglenes köteteket, online lyukasztja a felszabadult területeket (`FITRIM`), és tiszta leválasztáskor vagy a `rungvx volume compact` paranccsal tömöríti a nem használt záró csoportokat.
- **JBD2 rendezett módú napló (inode 8) és megosztott zárak**: Atomi tranzakciós véglegesítések CRC-32 ellenőrző összegekkel és visszavonási blokkokkal, `fsckLite` helyreállítás, `cgroup2` `io.stat` és `/proc/diskstats` számlálók, valamint `LOCK_SH` csak olvasható zárak, amelyek lehetővé teszik a másolás-íráskor (copy-on-write) történő kötetágazásokat (`--mount type=overlay,src=base,upper=branch,dst=/path`), valamint a tartós gyökérfájlrendszereket (`-rootfs-volume`).
- **`overlayfs` felső réteg támogatás**: Megvalósítja a `trusted.overlay.*` és a `security.capability` kiterjesztett attribútumokat, a karaktereszköz-whiteouteket (`0:0`), a `d_type` könyvtárbejegyzés-jelentést és a `RENAME_EXCHANGE` műveletet.

### Élő vezérlés (`gvx-ctrl/2`), ellenőrzőpontkészítés és visszaállítás, valamint kiterjesztések

A legutóbbi `gvx` kiadások az egyfolyamatos modellt olyan életciklus-eszközökkel bővítik, amelyek biztonságosan működnek a zárolás mellett:

- **Élő vezérlés (`gvx-ctrl/2`)**: A `-S`/`--control-socket` (vagy `--name NAME --control`) kapcsoló zárolás előtti megkötése lehetővé teszi a `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, élő `update` (memória, CPU-kvóta, PID-ek, LAN-izoláció, NAT-sávszélesség, hangolási paraméterek), `port` / `port-forward`, `unix-forward`, `net-policy` parancsokat, valamint a kliens által kiszolgált `mount serve` (`fsimpl/rpcfs`) funkciót a host-korlátozások gyengítése nélkül.
- **Zárolás-barát ellenőrzőpontkészítés és visszaállítás**: A `-checkpoint-dir` és a `-S` előzetes megnyitása lehetővé teszi, hogy a `rungvx checkpoint` a teljes vendégmemóriát, a task-állapotot, a csatolásokat és a hálózati névtereket egy 4 fájlból álló csomagba (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) mentse, majd a `rungvx restore` paranccsal egy új, zárolt folyamatban folytassa.
- **Sandbox kiterjesztési SPI (`ext/` almodul)**: Megtartja a `rungvx` alapbináris tisztán Go nyelvűnek (`CGO_ENABLED=0`), miközben fordítási időben opcionális kiterjesztéseket tesz lehetővé, például headless macOS GPU-renderelést (`ext/cmd/rungvx` `-tags ext_gpu` jelzéssel építve, a `-gpu=venus` és `-gpu=virgl` opciókat támogatva a `gvx-gpu-renderer` segítségével). A fordítási beállítások és a kiterjesztések megtekintéséhez futtassa a `rungvx version -V` parancsot.
- **SDK tárolás, hálózat és csökkentett méretű kiadási csomagolás (`v0.25`–`v0.27`)**: Támogatja a külső `hostfs` metaadat-könyvtárakat (`WorkspaceMetaDir`, `Mount.MetaDir`), az opcionálisan bekapcsolható, konténerezett natív host szimbolikus linkeket (`--mount ...,symlinks=contained`), a beágyazó által biztosított L3 csomagkapcsolatokat (`NetModeLink` / `Config.LinkConn`), a megosztott `LayerCache` példányokat a tartós `.erofs.id` ellenőrzési gyorsítótárazással, valamint a halott metódusokat kiiktató kiadási buildeket (`tools/slimlink`, amely 13%–14%-kal csökkenti az archívum méretét).

---

## Gyakorlati terhelések: Docker Engine, Kubernetes (`k3s` + `Calico`) és Go SDK

### Az `rungvx` telepítése: SLSA-hitelesített előre elkészített kiadások vagy `go install`

Letölthet egy előre elkészített `rungvx` archívumot `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` vagy `android/arm64` (`gvx-android.aar`) platformokra a [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) oldalról (mindegyiket a SLSA kiadási folyamat építette, Sigstore provenance csomaggal és `SHA256SUMS` fájllal), vagy közvetlenül telepíthet forráskódból Go `1.27.4+` verzióval (`go install`). Grafikus felületért macOS vagy Windows rendszeren lásd a közösség által karbantartott [GVX Desktop](https://github.com/ironpark/gvx-desktop) alkalmazást.

> **CLI átnevezési megjegyzés**: Az önálló CLI bináris és a Go belépési csomag neve `rungv` (`z.gfire.dev/gvx/cmd/rungv`) helyett `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) lett a `v0.23` verzióban.

```sh
# A lehetőség: Legújabb előre elkészített kiadás letöltése (automatikusan felismeri az OS-t/architektúrát; ellenőrzi a SHA-256 értéket)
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

# Opcionális: SLSA provenance ellenőrzése, ha a GitHub CLI (gh) telepítve van
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# B lehetőség: Közvetlen telepítés Go 1.27.4+ verzióval (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> macOS (`darwin/arm64`) rendszeren az előre elkészített kiadási archívum már alá van írva a `com.apple.security.hypervisor` jogosultsággal (az `xattr -d com.apple.quarantine ./rungvx` törli a böngésző karantén-jelölését). Ha macOS-en helyben épít `go install` vagy `go build` paranccsal, írja alá a binárist a következővel: `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Jogosultság nélküli Docker Engine futtatása (`docker:dind`)

A [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) útmutatót követve, egy módosítatlan `docker:dind` konténert futtathat `rungvx` alatt Windowson, macOS-en vagy Linuxon, és vezérelheti a host `docker` CLI-jével:

```sh
# 1. Hozza létre a host könyvtárat az átirányított Unix socketnek
mkdir -p ~/.gvx

# 2. Indítsa el a docker:dind konténert egy gvx sandboxban, ext4lite kötettel
#    A --auto-publish automatikusan a 127.0.0.1 címre köti a `docker run -p` / Compose portokat
#    (vagy cserélje le a --auto-publish kapcsolót statikus `-p 127.0.0.1:9000-9019:9000-9019` megadásra)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Egy második terminálban irányítsa a host `docker` CLI-t a sandbox socketjére (adja hozzá a `--host-ca-certs` kapcsolót az `rungvx run` parancshoz, ha vállalati TLS-ellenőrző proxy mögött dolgozik):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Kimenet: overlayfs Alpine Linux ... (konténerizált)

docker build -t myapp ./app
docker compose up -d
```

### 2. Kubernetes (`k3s` + `Calico`) futtatása jogosultság nélküli sandboxokban

A [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md) útmutatót követve, mivel a `gvx` implementálja a `/dev/kmsg`-et, a cgroup v2-t (`memory.max` OOM-gyilkos, `cpu.max` sávszélesség-fojtás, `pids.max` és `io.stat`), a `/proc/diskstats`-ot, a `wireguard` és `vxlan` netlink eszközöket, az `ipset`-et és az `iptables-legacy`-t (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), egy módosítatlan `rancher/k3s` image eléri a `Ready` állapotot egyetlen `rungvx` folyamaton belül:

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

Több `gvx` csomópontot is összekapcsolhat WireGuard-on keresztül (`flannel-backend=wireguard-native` vagy `wg0` háló) beágyazott `etcd` magas rendelkezésre állással, vagy futtathatja a **Calico**-t (`calico-vxlan.yaml` a `FELIX_IPTABLESBACKEND=Legacy` beállítással), hogy a Kubernetes `NetworkPolicy` szabályokat teljes egészében felhasználói térben érvényesítse.

### 3. Linux konténerek beágyazása Go-ba a `z.gfire.dev/gvx/pkg/gvx` csomagon keresztül

A Go alkalmazások külső konténerdaemon nélkül közvetlenül beágyazhatnak Linux konténereket:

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

## További olvasmányok ebben a sorozatban

1. **[gvx: Linux konténerek, Docker és Kubernetes futtatása egyetlen jogosultság nélküli folyamatban](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (ez a bejegyzés)
2. **[Docker, docker build és docker compose futtatása root vagy felhasználói névterek nélkül](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hogyan indítsuk el a `docker:dind`-et olyan zárolt sandboxokban, ahol a `sudo`, az `unshare(CLONE_NEWUSER)`, a `mount(2)` és a `/dev/fuse` le van tiltva.
3. **[Docker-in-Docker futtatása gVisor-on belül és beágyazott sandboxokban a gvx segítségével](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Miért nem működik az `apt-get install docker.io` és a beágyazott `runsc` a `gVisor` belsejében öt kernelkorláton át, és hogyan futtatja a `gvx` a beágyazott `docker:dind`-et egy megosztott memóriás futex-ciklussal.
4. **[Gyors, izolált Docker-környezetek AI-ügynökök RL-kiértékeléseihez a gvx segítségével](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: `SWE-bench` és ügynök-megerősítéses tanulási kiértékelések skálázása száz párhuzamos, jogosultság nélküli `docker:dind` példánnyal és 100 milliszekundumos, másolás-íráskor (copy-on-write) történő `.ext4` kötetvisszaállítással.
