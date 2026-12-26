---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Rularea Linux Containers, Docker și Kubernetes într-un singur proces neprivilegiat'
description: Prezentare generală tehnică a gvx (rungvx CLI și Go SDK), un container runtime întărit din punct de vedere al securității și multiplatformă, construit pe nucleul în spațiu utilizator gVisor, care rulează în siguranță containere Linux, Docker-in-Docker și clustere Kubernetes HA multi-nod, într-un singur proces fără privilegii, pe Windows, macOS, Linux și Android.
language: ro
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introducere: Containere cu securitate întărită, fără root și fără daemoni de gazdă

Rularea containerelor Linux, a comenzii `docker build` sau a Kubernetes pe o mașină de dezvoltare, pe un runner CI sau pe un nod cloud multi-tenant impune, de regulă, un compromis de securitate incomod:

- Pe **Linux**, runtime-urile OCI standard (`runc`, `crun`, `runsc`) necesită fie privilegii `root`, fie expunerea socket-ului `/var/run/docker.sock` al gazdei, fie `--privileged` (`CAP_SYS_ADMIN`), fie namespace-uri de utilizator (`unshare(CLONE_NEWUSER)`), care extind suprafața de atac a kernelului gazdă.
- Pe **Windows** și **macOS**, motoarele de containere (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) pornesc un kernel Linux complet, rulat într-o mașină virtuală, în cadrul WSL2, Hyper-V sau `Virtualization.framework`, și execută un daemon persistent în fundal în interiorul acelei mașini virtuale.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI-ul `rungvx` și SDK-ul Go `z.gfire.dev/gvx/pkg/gvx`) oferă o **alternativă sigură, fără privilegii**. Construit ca un fork al kernelului Linux în spațiul utilizator al Google, **gVisor** (`Sentry`), și al stivei de rețea în spațiul utilizator (`netstack`), cu o diferență auditată de `< 5.0%` față de lansările săptămânale ale upstream-ului și cu posibilitatea de a urmări upstream-ul, `gvx` execută direct binare `linux/amd64` și `linux/arm64` ELF64 nemodificate, precum și containere OCI, **într-un singur proces gazdă neprivilegiat, cu autoblocare**, pe Windows, macOS, Linux și Android.

> **Garanția de securitate (apărare în profunzime cu trei niveluri)**: `gvx` nu slăbește niciodată limitele de securitate ale sistemului de operare gazdă, nu instalează drivere de kernel și nu necesită niciodată `root`, `sudo`, `--privileged` pe gazdă sau `CLONE_NEWUSER`. Înainte de a executa vreo instrucțiune a oaspetelui, `gvx` își blochează propriul proces gazdă folosind Windows Untrusted/Restricted Tokens și Job Objects, macOS Seatbelt (`deny default`) sau Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Toate apelurile de sistem ale oaspetelui, privilegiile virtuale `UID 0`, montările (`VFS2`) și tabelele de rețea (`netstack`) sunt strict confinate în interiorul kernelului Go `Sentry`, sigur din punct de vedere al memoriei.

| Runtime                    | Sistem de operare gazdă                                            |   Pornire la rece | Amprenta de memorie | Necesită administrator sau `sudo` | Daemon VM în fundal | Rulare directă a imaginilor OCI |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ------------------: | :-------------------------------- | :------------------ | :------------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) și macOS (`arm64`)                      |    `~12 până la 20 ms` |          `~30 MiB` | Nu                                | Nu                  | Da                              |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (doar opt-in) |     `~2 până la 50 ms` |          `~31 MiB` | Nu                                | Nu                  | Da                              |
| **WSL2 / Docker Desktop**  | Windows și macOS                                                   | `800 până la 2500 ms` |        `> 512 MiB` | Da (configurare inițială)         | Da                  | Necesită daemon                 |
| **QEMU (sistem complet)**  | Windows și macOS                                                   | `1500 până la 4000 ms` |        `> 256 MiB` | Nu                                | Nu                  | Necesită imagine de disc        |

Pe Windows sau macOS nu pornește niciun kernel de mașină virtuală Linux. Pe gazdă nu rulează niciun daemon în fundal. Pe sistemul de operare gazdă nu sunt necesare privilegii `root`, `sudo`, namespace-uri de utilizator (`CLONE_NEWUSER`), `mount(2)`, drivere `TUN`/`TAP` sau `CAP_NET_ADMIN`. În interiorul acestui proces neprivilegiat, `gvx` rulează **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` și **clustere Kubernetes multi-nod cu înaltă disponibilitate (`k3s` cu `etcd` încorporat și CNI `Calico`)**.

---

## Ciclul de viață al containerului și blocarea gazdei pe trei niveluri

Fiecare sandbox `gvx` rulează într-un singur proces gazdă neprivilegiat și aplică un ciclu de viață în trei faze: pre-deschiderea tuturor descriptorilor de fișiere și a socket-urilor necesare de pe gazdă, blocarea procesului sistemului de operare gazdă prin `pkg/hostlockdown` și intrarea în bucla de execuție `Sentry` din proces.

![Ciclul de viață al containerului gvx și autoblocarea gazdei](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Înainte de a transfera controlul către prima instrucțiune a oaspetelui, `gvx` pre-deschide descriptorii de fișiere ai straturilor de imagine `.erofs` din cache, descriptorii de fișiere ai volumelor `.ext4`, handle-ul `*os.Root` pentru `/workspace`, descriptorii de control/checkpoint (`-S`, `-checkpoint-dir`) și socket-urile de rețea ale gazdei, apoi invocă `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Apelează `AdjustTokenPrivileges` cu `SE_PRIVILEGE_REMOVED` pentru a elimina privilegiile direct, pornește firele de execuție ajutătoare blocate `winMountBroker` și `winNetBroker`, leagă tokenuri de fir restricționate `NULL_SID` printr-un sweeper de fundal, coboară **tokenul primar în sine la integritate Untrusted (`S-1-16-0`)**, asignează procesul unui Job Object anonim cu `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` și `JOB_OBJECT_UILIMIT_ALL` și activează `DisallowWin32kSystemCalls = 1` prin `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fixează `GOMAXPROCS`, setează `RLIMIT_NPROC = 0` și aplică un profil Seatbelt care pornește de la `(version 1)(deny default)` și blochează `process-fork`, `process-exec*`, deschiderile `file-*` nelegate și legările neautorizate (permițând doar căile de montare explicite, plus legările `localhost:*` când sunt active `--auto-publish` sau `--dynamic-ports`).
3. **Linux și Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Aplică un set de reguli **Landlock (ABI v1–v5)** limitat la căile de gazdă montate, pentru toate firele de execuție, setează `PR_SET_NO_NEW_PRIVS` și instalează lista permisă BPF `seccomp` a Sentry pentru toate firele (`SECCOMP_FILTER_FLAG_TSYNC`), cu reguli explicite `EPERM` pentru `execve`, `execveat`, `clone`, `openat` și `socket`. (Pe Android, `pkg/hostlockdown` detectează filtrul `seccomp` al Zygote, omite Landlock și se bazează pe domeniile SELinux pe UID.)

---

## Interceptarea apelurilor de sistem multiplatformă și paginarea de 4 KB (`pkg/sentry/platform`)

Binarele Linux ELF64 presupun o granularitate a paginilor de memorie de 4 KB (`0x1000`) pentru mapările de segmente `mmap(MAP_FIXED)`. Totuși, `VirtualAlloc` și `MapViewOfFile3` din Windows impun aliniere de 64 KB (`0x10000`), iar macOS pe Apple Silicon (`darwin/arm64`), kernelurile Linux `arm64` cu pagini de 16 KB și Android 16 folosesc pagini gazdă de 16 KB (`0x4000`). În plus, fiecare sistem de operare necesită un mecanism diferit pentru a intercepta instrucțiunile Linux `SYSCALL` (`amd64`) și `SVC #0` (`arm64`) fără a porni o mașină virtuală Linux.

`gvx` rezolvă ambele probleme în motoarele de execuție care implementează `pkg/sentry/platform.Context` (selectate prin `--backend=auto|whpx|hvf|systrap`, în timp ce `--platform linux/ARCH` selectează arhitectura imaginii OCI):

![Mecanismele de interceptare a apelurilor de sistem și paginarea de 4 KB în gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Motorul hardware Windows: `platform/whpx` (`WinHvPlatform.dll`)

Pe `windows/amd64` și `windows/arm64`, `platform/whpx` (care împarte `platform/hvcommon` cu `hvf`) creează o partiție hipervizor ușoară prin `WHvCreatePartition`, fără a porni un kernel de sistem de operare oaspete:

- **Decuplatorul de paginare 64 KB-la-4 KB**: `whpx` înregistrează fiecare arenă a `pgalloc.MemoryFile` la partiție o singură dată, prin `WHvMapGpaRange`. Apelurile ulterioare `MapFile` și `Unmap` modifică doar tabelele de pagini ale oaspetelui din partiție, aplicând permisiuni `R/W/X` exacte de 4 KB, în ciuda granularității de alocare de 64 KB a Windows.
- **Schimb de registre fără API prin `CommPage`**:
  - Pe `amd64`, `SYSCALL` din Ring-3 al oaspetelui intră într-un stub `MSR_LSTAR` din Ring-0, aflat în partiție (`stubgen_x86.go`), care salvează registrele GPR ale apelului de sistem rapid (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) într-o `CommPage` partajată de 4 KB și execută `HLT` pentru a ieși din `WHvRunVirtualProcessor`.
  - Pe `arm64`, `SVC #0` din EL0 al oaspetelui intră în vectorii EL1 (`stubgen_a64.go`), salvează `X0..X8, SP_EL0, ELR_EL1, PSTATE` în `CommPage` și încarcă de la GPA zero, neasociat, pentru a declanșa o ieșire din memorie înapoi către Sentry.

### 2. Motorul hardware macOS: `platform/hvf` (`Hypervisor.framework`)

Pe Apple Silicon (`darwin/arm64`; Mac-urile Intel nu sunt suportate), `platform/hvf` rulează firele containerelor în vCPU-uri `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Traducerea MMU în două etape, de la 4 KB peste 16 KB**: Etapa 2 (`hv_vm_map`) mapează fragmente de fișier de memorie de 1 GiB în spațiul de adrese fizice intermediar (IPA) o singură dată, la granularitatea paginilor gazdă de 16 KB, cu `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. În interiorul vCPU-ului, stub-ul EL1 `bluepill` (`bluepill_arm64.go`) configurează `TCR_EL1.TG0 = 0b00` (granulă de 4 KB) în `TTBR0_EL1` și populează intrările de tabelă de pagini Stage-1 de 4 KB cu permisiuni exacte `R-X` sau `RW-` (`UXN=1`). Deoarece MMU-ul ARM64 aplică intersecția permisiunilor Stage-1 și Stage-2, hardware-ul capturează erorile de permisiune la limitele exacte de 4 KB.
- **Capturarea apelurilor de sistem**: `SVC #0` din EL0 al oaspetelui trece în `VBAR_EL1` din EL1, salvează registrele în `CommPage` partajată de 4 KB și execută `HVC #0` pentru a reveni din `hv_vcpu_run` către firul Go al Sentry.

### 3. Motorul Windows în modul utilizator, opt-in: `platform/systrap` (`winsystrap`)

Când virtualizarea hardware nu este disponibilă (de exemplu, în mașini virtuale cloud imbricate), `winsystrap` rulează sarcini de lucru oaspete **de încredere** în modul utilizator pe `windows/amd64` și `windows/arm64`. Deoarece Windows nu oferă o captură a apelurilor de sistem la nivel de kernel comparabilă cu `seccomp` din Linux, `--backend=auto` eșuează în mod sigur (fail closed) când WHP lipsește, cu excepția cazului în care optezi explicit pentru `--backend=systrap` sau `-allow-unconfined-systrap`:

- **Izolarea hardware `CR3` / `TTBR0_EL1`**: Firele oaspete rulează în subprocese stub izolate, pornite dintr-un executabil generat de 1 KB (`stubimage_xplat.go`), confinate de un token cu integritate scăzută și de un Job Object.
- **Patching binar in-place și IPC `winSysmsg`**: Pe `amd64`, patcher-ul (`patcher_amd64_xplat.go`) înlocuiește instrucțiunile `syscall` (`0f 05`) de 2 octeți cu salturi `jmp rel32` de 5 octeți (sau cu capcane de breakpoint `CC 90` când o fereastră de 5 octeți nu este disponibilă) către o insulă de cale rapidă. Pe `arm64`, `svc #0` este patch-uit cu un branch `B` către un slot din insulă. Insula salvează registrele în pagina partajată `winSysmsg` și se sincronizează cu Sentry prin `WaitOnAddress` și `WakeByAddressSingle`, în timp ce capcanele nepatch-uite și erorile de pagină se opresc pe un Windows Debug Object (`WaitForDebugEventEx`).

### 4. Motorul Linux și Android în modul utilizator: `platform/systrap`

Pe `linux/amd64`, `linux/arm64` (atât cu pagini gazdă de 4 KiB, cât și de 16 KiB, prin `subblock_xplat.go`) și pe `android/arm64` (împachetat ca `librungvx.so` în `gvx-android.aar`), `systrap` rulează firele oaspete (`sysmsg`) care capturează apelurile de sistem ale oaspetelui prin `SECCOMP_RET_TRAP` (`SIGSYS`) și patch-uiesc binar locurile de apel `syscall` într-un trampolin de memorie partajată (`sysmsg`), sincronizat prin `SYS_FUTEX`. În paralel, un `syscallThread` stub (`syscall_thread.go`) execută operațiile asupra spațiului de adrese (`mmap`, `munmap`, `clone`) prin `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Când `gvx` rulează în interiorul unui `gVisor` extern (`runsc`) sau al unui sandbox `rungvx` în care singurul slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` returnează `EBUSY`, `gvx` trece automat `syscallThread` la o buclă futex cu memorie partajată (`_RUN_SYSCALL_LOOP`), după cum este detaliat în [Partea 3 a acestei serii](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Cum mapează `gvx` apelurile de sistem Linux ale oaspetelui către subsisteme virtuale și handle-uri de gazdă

Odată ce un motor al platformei capturează o instrucțiune `SYSCALL` (`amd64`) sau `SVC #0` (`arm64`) a oaspetelui și scrie registrele oaspetelui în pagina partajată de 4 KB (`CommPage`, `sysmsg` sau `winSysmsg`), controlul revine la goroutine-ul task-ului Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). În loc să redirecționeze apelurile de sistem Linux către kernelul sistemului de operare gazdă, `Task.doSyscall()` salvează starea originală a registrelor (`SyscallSaveOrig()`), evaluează eventualele filtre BPF `seccomp` și opririle `ptrace` din oaspete și trimite numărul apelului de sistem prin `linux.AMD64` sau `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, care acoperă aproximativ 370 de apeluri de sistem Linux) către patru domenii interne:

![Cum mapează gvx apelurile de sistem Linux ale oaspetelui către subsisteme și sistemul de operare gazdă](/assets/images/gvx/gvx-syscall-mapping.png)

| Domeniu de apeluri de sistem             | Apeluri de sistem Linux reprezentative ale oaspetelui                                                                       | Subsistem intern `gvx` (`pkg/sentry`)                                                                                          | Interacțiunea cu granița sistemului de operare gazdă (după `hostlockdown`)                                                                                                                                     |
| :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Proces, namespace, montare și sincronizare** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, credențiale virtuale, tabela futex și `VFS2` în memorie (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Zero apeluri de sistem pe gazdă** (100% stare Go în memorie; complet invizibilă pentru sistemul de operare gazdă)                                                                                              |
| **B. Memorie virtuală (`MM`)**           | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (arbore VMA de 4 KB) și `pgalloc.MemoryFile`                                                                | Actualizări bidirecționale ale tabelelor de pagini de 4 KB prin `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` sau `mmap`/`mprotect` stub                                                                          |
| **C. Fișiere și stocare (`VFS2`)**       | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Routerul tabelei de montare `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)         | `pread`/`pwrite` bidirecționale pe 1 FD `.erofs` fixat sau pe 1 FD `.ext4`, parcurgeri relative limitate pe `*os.Root` sau RPC `gvx-ctrl/2`                                                                   |
| **D. Rețea și Netfilter**                | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` în spațiul utilizator (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)         | Traficul intra-sandbox folosește **zero apeluri de sistem pe gazdă**; traficul extern este mapat la `net.Dial`/`net.Listen` (`-net=nat`, opțional `--nat-policy-file` și limite de lățime de bandă) sau la 1 socket UDP (`-net=wg`) |

Când handler-ul returnează `(rval, ctrl, err)`, `Task.doSyscallInvoke()` convertește orice eroare într-un `errno` Linux negativ (`-ExtractErrno(err, sysno)`), scrie valoarea de return înapoi în pagina partajată de registre (`RAX` pe `amd64`, `X0` pe `arm64`) și reia execuția oaspetelui.

---

## Stocare (`VFS2`), rețea pe două trasee (`netstack`) și control în timp real

Toate operațiile de fișiere și de rețea ale oaspetelui sunt gestionate în interiorul Go `Sentry`, prin sistemele de fișiere `VFS2` și prin două trasee `pkg/netbackend`:

![Motoarele de stocare VFS2 și netstack pe două trasee în gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Motor de stocare      | Rolul montării în `gvx`                                                  | Resursa de gazdă asociată                 | Apeluri `openat` / `NtCreateFile` pe gazdă la rulare | Scanări per fișier de către Windows Defender (`WdFilter.sys`) |
| :-------------------- | :----------------------------------------------------------------------- | :---------------------------------------- | ---------------------------------------------------: | -----------------------------------------------------------: |
| **`fsimpl/erofs`**    | Straturi inferioare de imagini OCI, doar citire                          | Un singur fișier `<sha256>.erofs` per strat |                                                `0` |                                                          `0` |
| **`fsimpl/ext4lite`** | Volume denumite (`-v name:/path`), `-rootfs-volume`, straturi `type=overlay` | Un singur fișier `<name>.ext4` per volum  |                                                `0` |                                                          `0` |
| **`fsimpl/hostfs`**   | Montări bind de pe gazdă (`-workspace`, `-v /host:/guest`, montări de fișiere unice) | Handle `*os.Root` fixat pe gazdă          |                              `O(adâncime)` per deschidere necache-uită |                              `1` per închidere de fișier de pe gazdă |

### De ce contează `ext4lite` pentru Docker, Kubernetes și managerii de pachete

Extragerea sau scrierea a zeci de mii de fișiere de container direct pe NTFS-ul Windows sau pe APFS-ul macOS declanșează scanări ale minifiltrelor antivirus (`WdFilter.sys`), coliziuni de sensibilitate la majuscule și lipsa atributelor extinse POSIX.

`pkg/sentry/fsimpl/ext4lite` implementează un sistem de fișiere `ext4` pur Go în interiorul unui singur fișier de gazdă pre-deschis (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` pe Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` pe macOS sau `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` pe Linux și Android; se poate suprascrie cu `-volume-dir` sau `GVX_VOLUME_DIR`), cu:

- **Blocuri de 4 KiB și grupuri dinamice de blocuri de 16 MiB (`meta_bg`, până la 64 TiB)**: Crește dinamic, fără blocaje la alocarea fișierelor sparse (`fallocate` pe Linux, `fcntl(F_PREALLOCATE)` pe macOS, `FileAllocationInfo` pe Windows), suportă limite de creștere `size=` și volume temporare `ephemeral`, eliberează online golurile libere (`FITRIM`) și compactează grupurile finale neutilizate la demontarea curată sau prin `rungvx volume compact`.
- **Jurnal JBD2 în modul ordonat (inode 8) și blocări partajate**: Comiterea atomică a tranzacțiilor cu sume de control CRC-32 și blocuri de revocare, recuperare `fsckLite`, contoare `cgroup2` `io.stat` și `/proc/diskstats` și blocări `LOCK_SH` doar pentru citire, care permit ramificarea volumelor copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), precum și sisteme de fișiere root persistente (`-rootfs-volume`).
- **Suport pentru stratul superior `overlayfs`**: Implementează atributele extinse `trusted.overlay.*` și `security.capability`, whiteout-urile de dispozitive caracter (`0:0`), raportarea intrărilor de director `d_type` și `RENAME_EXCHANGE`.

### Control în timp real (`gvx-ctrl/2`), checkpoint/restore și extensii

Versiunile recente ale `gvx` extind modelul cu un singur proces prin instrumente de ciclu de viață compatibile cu blocarea:

- **Control în timp real (`gvx-ctrl/2`)**: Legarea `-S`/`--control-socket` (sau `--name NAME --control`) înainte de blocare activează `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` în timp real (memorie, cotă CPU, PID-uri, izolarea LAN, lățimea de bandă NAT, parametri ajustabili), `port` / `port-forward`, `unix-forward`, `net-policy` și `mount serve` servit de client (`fsimpl/rpcfs`), fără a slăbi confinarea gazdei.
- **Checkpoint și restore compatibile cu blocarea**: Pre-deschiderea `-checkpoint-dir` și `-S` permite lui `rungvx checkpoint` să salveze întreaga memorie a oaspetelui, starea task-urilor, montările și namespace-urile de rețea într-un pachet de 4 fișiere (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) și să îl reia într-un proces nou, blocat, prin `rungvx restore`.
- **SPI pentru extensii de sandbox (submodulul `ext/`)**: Menține binarul de bază `rungvx` ca Go pur (`CGO_ENABLED=0`), permițând în același timp extensii opt-in la compilare, precum randarea GPU headless pe macOS (`ext/cmd/rungvx` construit cu `-tags ext_gpu`, cu suport pentru `-gpu=venus` și `-gpu=virgl` prin `gvx-gpu-renderer`). Rulați `rungvx version -V` pentru a inspecta opțiunile de build și extensiile compilate.
- **Stocare SDK, rețea și împachetare slim a lansărilor (`v0.25`–`v0.27`)**: Suportă directoare externe de metadate `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), legături simbolice native contenționate pe gazdă, opt-in (`--mount ...,symlinks=contained`), legături de pachete L3 furnizate de embedder (`NetModeLink` / `Config.LinkConn`), instanțe partajate `LayerCache` cu cache persistent de verificare `.erofs.id`, și build-uri de lansare fără metode moarte (`tools/slimlink`, care reduc dimensiunea arhivei cu 13%–14%).

---

## Sarcini practice: Docker Engine, Kubernetes (`k3s` + `Calico`) și SDK-ul Go

### Instalarea `rungvx`: lansări precompilate atestate SLSA sau `go install`

Puteți descărca o arhivă `rungvx` precompilată pentru `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` sau `android/arm64` (`gvx-android.aar`) din [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (fiecare construită de pipeline-ul de lansare SLSA, cu un pachet de provenință Sigstore și `SHA256SUMS`), sau puteți instala direct din sursă, cu Go `1.27.4+` (`go install`). Pentru o interfață grafică pe macOS sau Windows, consultați aplicația [GVX Desktop](https://github.com/ironpark/gvx-desktop), întreținută de comunitate.

> **Notă privind redenumirea CLI-ului**: Binarul CLI independent și pachetul punct de intrare Go au fost redenumite din `rungv` (`z.gfire.dev/gvx/cmd/rungv`) în `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) în `v0.23`.

```sh
# Opțiunea A: Descărcați ultima lansare precompilată (detectează automat OS/arhitectura; verifică SHA-256)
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

# Opțional: verificați provenința SLSA dacă GitHub CLI (gh) este instalat
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opțiunea B: Instalați direct prin Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Pe macOS (`darwin/arm64`), arhiva de lansare precompilată este deja semnată cu drepturile `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` elimină carantina browserului). Dacă construiți local cu `go install` sau `go build` pe macOS, semnați binarul cu `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Rularea unui Docker Engine neprivilegiat (`docker:dind`)

Urmând [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), puteți rula un container `docker:dind` nemodificat în interiorul `rungvx` pe Windows, macOS sau Linux și îl puteți controla cu CLI-ul `docker` al gazdei:

```sh
# 1. Creați directorul de pe gazdă pentru socket-ul Unix redirecționat
mkdir -p ~/.gvx

# 2. Porniți docker:dind într-un sandbox gvx cu un volum ext4lite
#    --auto-publish leagă automat `docker run -p` / porturile Compose pe 127.0.0.1
#    (sau înlocuiți --auto-publish cu `-p 127.0.0.1:9000-9019:9000-9019` static)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Într-un al doilea terminal, indicați CLI-ul `docker` de pe gazdă către socket-ul sandbox-ului (adăugați `--host-ca-certs` la `rungvx run` când operați în spatele unui proxy corporativ care inspectează TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ieșire: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Rularea Kubernetes (`k3s` + `Calico`) în sandbox-uri neprivilegiate

Urmând [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), deoarece `gvx` implementează `/dev/kmsg`, `cgroup` v2 (`memory.max` cu OOM killer, limitarea lățimii de bandă `cpu.max`, `pids.max` și `io.stat`), `/proc/diskstats`, dispozitivele netlink `wireguard` și `vxlan`, `ipset` și `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), o imagine `rancher/k3s` nemodificată ajunge în starea `Ready` în interiorul unui singur proces `rungvx`:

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

Puteți, de asemenea, să uniți mai multe noduri `gvx` prin WireGuard (`flannel-backend=wireguard-native` sau o rețea mesh `wg0`), cu `etcd` încorporat și înaltă disponibilitate, sau să rulați **Calico** (`calico-vxlan.yaml` cu `FELIX_IPTABLESBACKEND=Legacy`) pentru a aplica `NetworkPolicy` Kubernetes complet în spațiul utilizator.

### 3. Încorporarea containerelor Linux în Go prin `z.gfire.dev/gvx/pkg/gvx`

Aplicațiile Go pot încorpora containere Linux direct, fără un daemon extern de containere:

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

## Lectură suplimentară în această serie

1. **[gvx: Rularea containerelor Linux, a Docker și a Kubernetes într-un singur proces neprivilegiat](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (această postare)
2. **[Rularea Docker, docker build și docker compose fără root sau namespace-uri de utilizator](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Cum se pornește `docker:dind` în sandbox-uri blocate, unde `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` și `/dev/fuse` sunt blocate.
3. **[Rularea Docker-in-Docker în interiorul gVisor și al sandbox-urilor imbricate cu gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: De ce eșuează `apt-get install docker.io` și `runsc` imbricat în `gVisor` din cauza a cinci bariere ale kernelului și cum rulează `gvx` un `docker:dind` imbricat folosind o buclă futex cu memorie partajată.
4. **[Medii Docker izolate și rapide pentru rollout-urile de RL ale agenților AI cu gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Scalarea rollout-urilor `SWE-bench` și ale învățării prin întărire a agenților cu sute de instanțe `docker:dind` neprivilegiate, în paralel, și resetări ale volumelor `.ext4` copy-on-write în 100 de milisecunde.
