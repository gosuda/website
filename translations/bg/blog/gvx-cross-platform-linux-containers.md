---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Изпълнение на Linux контейнери, Docker и Kubernetes в един непривилегирован процес'
description: Техническо описание на gvx (rungvx CLI и Go SDK), security-hardened, кросплатформена контейнерна среда за изпълнение, изградена върху потребителското пространство на ядрото gVisor, която безопасно изпълнява Linux контейнери, Docker-in-Docker и многонодови HA Kubernetes в един процес без привилегии в Windows, macOS, Linux и Android.
language: bg
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Въведение: Контейнери с усилена сигурност без root и без хост демони

Изпълнението на Linux контейнери, `docker build` или Kubernetes на компютър за разработка, CI изпълнител или мултиарендаторен облачен възел обикновено налага неудобен компромис със сигурността:

- На **Linux** стандартните OCI runtime (`runc`, `crun`, `runsc`) изискват или `root` привилегии, или излагане на хост `/var/run/docker.sock`, или `--privileged` (`CAP_SYS_ADMIN`), или user namespaces (`unshare(CLONE_NEWUSER)`), които разширяват повърхността за атака на хост ядрото.
- На **Windows** и **macOS** контейнерните енжини (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) стартират пълно Linux ядро на виртуална машина в WSL2, Hyper-V или `Virtualization.framework` и изпълняват постоянен фонов демон в тази виртуална машина.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx` и Go SDK `z.gfire.dev/gvx/pkg/gvx`) предлага **сигурна алтернатива без привилегии**. Изграден като fork на Google **gVisor** user-space Linux ядрото (`Sentry`) и user-space мрежовия стек (`netstack`), който може да се проследява спрямо upstream, с одитирана разлика от `< 5.0%` спрямо седмичните upstream версии, `gvx` изпълнява непроменени `linux/amd64` и `linux/arm64` ELF64 двоични файлове и OCI контейнери директно в **един непривилегирован, самозаключен хост процес** на Windows, macOS, Linux и Android.

> **Гаранция за сигурност (отбрана в дълбочина с три пръстена)**: `gvx` никога не отслабва границите на сигурност на хост ОС, никога не инсталира драйвери за ядрото и никога не изисква `root`, `sudo`, `--privileged` на хоста или `CLONE_NEWUSER`. Преди да изпълни и една инструкция на гост, `gvx` заключва собствения си хост процес, като използва Windows Untrusted/Restricted Tokens и Job Objects, macOS Seatbelt (`deny default`) или Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Всички системни извиквания на госта, виртуалните привилегии `UID 0`, монтиранията (`VFS2`) и мрежовите таблици (`netstack`) са строго ограничени в рамките на безопасното по памет Go ядро `Sentry`.

| Runtime                    | Хост ОС                                                            |        Студен старт | Памет            | Нужни права на администратор или `sudo` | Фонов VM демон | Директно изпълнение на OCI образ |
| :------------------------- | :----------------------------------------------------------------- | ------------------: | ---------------: | :-------------------------------------- | :------------- | :------------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) и macOS (`arm64`)                       |    `~12 до 20 ms`   |        `~30 MiB` | Не                                      | Не             | Да                               |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (само по избор) |     `~2 до 50 ms`   |        `~31 MiB` | Не                                      | Не             | Да                               |
| **WSL2 / Docker Desktop**  | Windows и macOS                                                    |  `800 до 2500 ms`   |      `> 512 MiB` | Да (първоначална настройка)             | Да             | Изисква демон                    |
| **QEMU (Full System)**     | Windows и macOS                                                    | `1500 до 4000 ms`   |      `> 256 MiB` | Не                                      | Не             | Изисква диskов образ             |

На Windows и macOS не се стартира Linux VM ядро. На хоста не работи фонов демон. На хост ОС не се изискват `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, драйвери `TUN`/`TAP` или привилегии `CAP_NET_ADMIN`. В този непривилегирован процес `gvx` изпълнява **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` и **многовъзлов High-Availability Kubernetes (`k3s` с вграден `etcd` и `Calico` CNI)**.

---

## Жизнен цикъл на контейнера и заключване на хоста с три пръстена

Всяка песъчлива среда (sandbox) на `gvx` работи в един непривилегирован хост процес и следва тристепенен жизнен цикъл: предварително отваряне на всички необходими файлови дескриптори и сокети на хоста, заключване на хост процеса на ОС чрез `pkg/hostlockdown` и влизане в изпълнителния цикъл на `Sentry` в процеса.

![Жизнен цикъл на контейнера в gvx и самозаключване на хоста](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Преди предаване на управлението на първата инструкция на госта, `gvx` предварително отваря кешираните дескриптори на слоевете от образа `.erofs`, дескрипторите на томовете `.ext4`, манипулатора `*os.Root` за `/workspace`, дескрипторите за контрол и контролни точки (`-S`, `-checkpoint-dir`) и хост мрежовите сокети, след което извиква `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Извиква `AdjustTokenPrivileges` с `SE_PRIVILEGE_REMOVED`, за да премахне привилегиите на място, стартира заключените помощни нишки `winMountBroker` и `winNetBroker`, свързва ограничени токени на нишки с `NULL_SID` чрез фонов sweeper, понижава **самия първичен токен** до ниво на интегритет Untrusted (`S-1-16-0`), присвоява процеса на анонимен Job Object с `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` и `JOB_OBJECT_UILIMIT_ALL` и активира `DisallowWin32kSystemCalls = 1` чрез `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Фиксира `GOMAXPROCS`, задава `RLIMIT_NPROC = 0` и прилага Seatbelt профил, започващ с `(version 1)(deny default)`, който блокира `process-fork`, `process-exec*`, необвързани отваряния `file-*` и неоторизирани свързвания (bind), като разрешава само изрично зададени пътища за монтиране и `localhost:*` свързвания, когато е активен `--auto-publish` или `--dynamic-ports`).
3. **Linux и Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Прилага **набор от правила Landlock (ABI v1–v5)**, ограничен до монтираните пътища на хоста, за всички нишки, задава `PR_SET_NO_NEW_PRIVS` и инсталира allowlist на Sentry BPF `seccomp` за всички нишки (`SECCOMP_FILTER_FLAG_TSYNC`) с изрични правила `EPERM` за `execve`, `execveat`, `clone`, `openat` и `socket`. (На Android `pkg/hostlockdown` открива филтъра `seccomp` на Zygote, пропуска Landlock и разчита на SELinux домейни за всеки UID.)

---

## Междуплатформено прихващане на системни извиквания и 4 KB страниране (`pkg/sentry/platform`)

Linux ELF64 двоичните файлове предполагат гранулярност на паметта от 4 KB (`0x1000`) за сегментни съпоставяния `mmap(MAP_FIXED)`. Въпреки това Windows `VirtualAlloc` и `MapViewOfFile3` налагат подравняване от 64 KB (`0x10000`), а Apple Silicon macOS (`darwin/arm64`), Linux `arm64` ядрата с 16 KB и Android 16 използват хост страници от 16 KB (`0x4000`). Освен това всяка ОС изисква различен механизъм за прихващане на инструкциите Linux `SYSCALL` (`amd64`) и `SVC #0` (`arm64`) без стартиране на Linux VM.

`gvx` решава и двата проблема в рамките на изпълнителните engine, които имплементират `pkg/sentry/platform.Context` (избират се чрез `--backend=auto|whpx|hvf|systrap`, докато `--platform linux/ARCH` избира архитектурата на OCI образа):

![Механика на прихващане на системните извиквания и 4KB страниране в gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Хардуерен engine за Windows: `platform/whpx` (`WinHvPlatform.dll`)

На `windows/amd64` и `windows/arm64` `platform/whpx` (споделящ `platform/hvcommon` с `hvf`) създава лек хипервайзър дял чрез `WHvCreatePartition` без зареждане на ядро на гост ОС:

- **Декуплер за страниране 64 KB към 4 KB**: `whpx` регистрира всеки арена на `pgalloc.MemoryFile` в дяла еднократно чрез `WHvMapGpaRange`. Следващите извиквания `MapFile` и `Unmap` променят само гост таблиците на страниците в дяла, налагайки точни права `R/W/X` върху 4 KB, въпреки гранулярността на заделяне от 64 KB на Windows.
- **Обмен на регистри без API чрез `CommPage`**:
  - На `amd64` `SYSCALL` от гост Ring-3 влиза в стъб `MSR_LSTAR` в Ring-0 в дяла (`stubgen_x86.go`), който записва GPR регистрите за бързия път на системните извиквания (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) в споделена 4 KB `CommPage` и изпълнява `HLT`, за да излезе от `WHvRunVirtualProcessor`.
  - На `arm64` `SVC #0` от гост EL0 влиза във векторите на EL1 (`stubgen_a64.go`), записва `X0..X8, SP_EL0, ELR_EL1, PSTATE` в `CommPage` и зарежда от неподкрепен GPA нула, за да предизвика изход от паметта обратно към Sentry.

### 2. Хардуерен engine за macOS: `platform/hvf` (`Hypervisor.framework`)

На Apple Silicon (`darwin/arm64`; Intel Mac не се поддържат) `platform/hvf` изпълнява контейнерните нишки във vCPU на `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Двустепенна MMU транслация 4 KB върху 16 KB**: Stage-2 (`hv_vm_map`) съпоставя части от файл на паметта по 1 GiB в пространството на междинните физически адреси (IPA) еднократно, с гранулярност на хост страниците от 16 KB и с `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Вътре в vCPU стъбът EL1 `bluepill` (`bluepill_arm64.go`) конфигурира `TCR_EL1.TG0 = 0b00` (гранула 4 KB) в `TTBR0_EL1` и попълва записите на таблиците на страниците Stage-1 по 4 KB с точни права `R-X` или `RW-` (`UXN=1`). Тъй като ARM64 MMU налага сечението на правата на Stage-1 и Stage-2, хардуерът прихваща грешките в правата точно на границите от 4 KB.
- **Прихващане на системни извиквания**: `SVC #0` от гост EL0 се прихваща към EL1 `VBAR_EL1`, записва регистрите в споделената 4 KB `CommPage` и изпълнява `HVC #0`, за да се върне от `hv_vcpu_run` към нишката Go Sentry.

### 3. Engine в потребителски режим по избор за Windows: `platform/systrap` (`winsystrap`)

Когато хардуерната виртуализация не е налична (например във вложени облачни VM), `winsystrap` изпълнява **доверени** гост натоварвания в потребителски режим на `windows/amd64` и `windows/arm64`. Тъй като Windows не предлага прихващане на системни извиквания на ядрото, сравнимо с Linux `seccomp`, `--backend=auto` преустановява работата си при липса на WHP, освен ако изрично не се включи чрез `--backend=systrap` или `-allow-unconfined-systrap`:

- **Хардуерна изолация `CR3` / `TTBR0_EL1`**: Гост нишките работят в изолирани стъб подпроцеси, стартирани от генерирано 1 KB изпълнимо (`stubimage_xplat.go`), ограничени от токен с ниско ниво на интегритет и Job Object.
- **Патчване на двоичния файл на място и `winSysmsg` IPC**: На `amd64` патчерът (`patcher_amd64_xplat.go`) заменя 2-байтовите инструкции `syscall` (`0f 05`) с 5-байтови скокове `jmp rel32` (или с `CC 90` breakpoint капани, когато 5-байтов прозорец не е наличен) към island за бързия път. На `arm64` `svc #0` се патчва с клон `B` към слот на island. Island записва регистрите в споделената страница `winSysmsg` и се синхронизира със Sentry чрез `WaitOnAddress` и `WakeByAddressSingle`, докато непатчнатите капани и грешките в страниците спират на Windows Debug Object (`WaitForDebugEventEx`).

### 4. Engine в потребителски режим за Linux и Android: `platform/systrap`

На `linux/amd64`, `linux/arm64` (и с 4 KiB, и с 16 KiB хост страници, чрез `subblock_xplat.go`) и `android/arm64` (пакетиран като `librungvx.so` в `gvx-android.aar`), `systrap` изпълнява гост нишки (`sysmsg`), които прихващат гост системни извиквания чрез `SECCOMP_RET_TRAP` (`SIGSYS`) и бинарно патчват местата `syscall` в трамплин (`sysmsg`) в споделена памет, синхронизиран чрез `SYS_FUTEX`, докато стъб нишката `syscallThread` (`syscall_thread.go`) изпълнява операции върху адресното пространство (`mmap`, `munmap`, `clone`) чрез `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Когато `gvx` работи във външен `gVisor` (`runsc`) или в песъчлива среда `rungvx`, където единственият слот `SECCOMP_FILTER_FLAG_NEW_LISTENER` връща `EBUSY`, `gvx` автоматично превключва `syscallThread` към цикъл с futex в споделена памет (`_RUN_SYSCALL_LOOP`), както е описано в [Част 3 от тази серия](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Как `gvx` съпоставя гост системните извиквания на Linux с виртуални подсистеми и хост дескриптори

След като engine на платформата прихване инструкция `SYSCALL` (`amd64`) или `SVC #0` (`arm64`) на госта и запише регистрите на госта в споделената 4 KB страница (`CommPage`, `sysmsg` или `winSysmsg`), управлението се връща към горутината на задачата Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Вместо да препраща системните извиквания на Linux към базовото ядро на хост ОС, `Task.doSyscall()` запазва оригиналното състояние на регистрите (`SyscallSaveOrig()`), оценява всички филтри BPF `seccomp` и спирания `ptrace` в госта и изпраща номера на системното извикване през `linux.AMD64` или `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, покриващи около 370 системни извиквания на Linux) към четири вътрешни домейна:

![Как gvx съпоставя системните извиквания на госта с подсистеми и хост ОС](/assets/images/gvx/gvx-syscall-mapping.png)

| Домейн на системните извиквания              | Представителни системни извиквания на гост Linux                                                                            | Вътрешна подсистема на `gvx` (`pkg/sentry`)                                                                                    | Взаимодействие с границата на хост ОС (след `hostlockdown`)                                                                                                                                 |
| :------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Процеси, namespace, монтиране и синхронизация** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, виртуални идентичности, таблица на futex и `VFS2` в паметта (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Нула системни извиквания на хоста** (100% състояние в паметта на Go; напълно невидимо за хост ОС)                                                                                          |
| **B. Виртуална памет (`MM`)**                | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (дърво VMA от 4 KB) и `pgalloc.MemoryFile`                                                                  | Двупосочни актуализации на таблиците на страниците по 4 KB чрез `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` или стъб `mmap`/`mprotect`                                                    |
| **C. Файлове и съхранение (`VFS2`)**         | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Маршрутизатор на таблицата за монтиране `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`) | Двупосочни `pread`/`pwrite` върху 1 закачен FD `.erofs` или 1 FD `.ext4`, ограничени относителни обхождания на `*os.Root` или RPC `gvx-ctrl/2`                                                   |
| **D. Мрежа и Netfilter**                     | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Потребителски `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                  | Трафикът в рамките на песъчливата среда използва **нула системни извиквания на хоста**; външният трафик се съпоставя с `net.Dial`/`net.Listen` (`-net=nat`, по избор `--nat-policy-file` и ограничения на честотната лента) или 1 UDP сокет (`-net=wg`) |

Когато обработчикът върне `(rval, ctrl, err)`, `Task.doSyscallInvoke()` превръща всяка грешка в отрицателен Linux `errno` (`-ExtractErrno(err, sysno)`), записва върнатата стойност обратно в споделената страница с регистри (`RAX` на `amd64`, `X0` на `arm64`) и възобновява изпълнението на госта.

---

## Съхранение (`VFS2`), мрежа с две траектории (`netstack`) и управление в реално време

Всички файлови и мрежови операции на госта се обслужват в Go `Sentry` чрез файловите системи `VFS2` и две траектории `pkg/netbackend`:

![VFS2 механизми за съхранение и netstack с две траектории в gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Механизъм за съхранение | Роля при монтиране в `gvx`                                               | Базов хост ресурс                       | Извиквания на хоста `openat` / `NtCreateFile` по време на изпълнение | Сканирания по файл от Windows Defender (`WdFilter.sys`) |
| :---------------------- | :----------------------------------------------------------------------- | :-------------------------------------- | -------------------------------------------------------------------: | ------------------------------------------------------: |
| **`fsimpl/erofs`**      | Долни слоеве на OCI образа само за четене                                | Един файл `<sha256>.erofs` на слой      |                                                                  `0` |                                                     `0` |
| **`fsimpl/ext4lite`**   | Именувани томове (`-v name:/path`), `-rootfs-volume`, слоеве `type=overlay` | Един файл `<name>.ext4` на том          |                                                                  `0` |                                                     `0` |
| **`fsimpl/hostfs`**     | Bind монтирания от хоста (`-workspace`, `-v /host:/guest`, монтирания на единични файлове) | Закачен манипулатор `*os.Root` на хоста |                                                `O(depth)` на непрекеширано отваряне |                                  `1` при затваряне на файл на хоста |

### Защо `ext4lite` е важен за Docker, Kubernetes и мениджърите на пакети

Извличането или записването на десетки хиляди контейнерни файлове директно върху Windows NTFS или macOS APFS предизвиква сканиране от антивирусния minifilter (`WdFilter.sys`), конфликти при чувствителност към регистъра и липсващи разширени POSIX атрибути.

`pkg/sentry/fsimpl/ext4lite` имплементира чисто Go файлова система `ext4` в рамките на един предварително отворен файл на хоста (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` на Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` на macOS или `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` на Linux и Android; може да се замести с `-volume-dir` или `GVX_VOLUME_DIR`) със следните възможности:

- **Блокове от 4 KiB и динамични групи блокове от 16 MiB (`meta_bg`, до 64 TiB)**: Расте динамично, без забавяния при заделяне на разредени файлове (`fallocate` на Linux, `fcntl(F_PREALLOCATE)` на macOS, `FileAllocationInfo` на Windows), поддържа ограничения за растеж `size=` и временни томове `ephemeral`, освобождава свободните дупки онлайн (`FITRIM`) и уплътнява неизползваните крайни групи при коректно демонтиране или чрез `rungvx volume compact`.
- **Журнал JBD2 в ordered режим (inode 8) и споделени заключвания**: Атомарни фиксирания на транзакции с CRC-32 контролни суми и revoke блокове, възстановяване чрез `fsckLite`, броячи `cgroup2` `io.stat` и `/proc/diskstats`, както и заключвания `LOCK_SH` само за четене, които дават възможност за разклоняване на томове с copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), както и за устойчиви root файлови системи (`-rootfs-volume`).
- **Поддръжка на горния слой на `overlayfs`**: Имплементира разширените атрибути `trusted.overlay.*` и `security.capability`, whiteout устройства (`0:0`), отчитане на записите в директории чрез `d_type` и `RENAME_EXCHANGE`.

### Управление в реално време (`gvx-ctrl/2`), контролни точки и възстановяване и разширения

Последните версии на `gvx` разширяват модела с един процес с инструменти за жизнения цикъл, съвместими със заключването:

- **Управление в реално време (`gvx-ctrl/2`)**: Свързването на `-S`/`--control-socket` (или `--name NAME --control`) преди заключването активира `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` в реално време (памет, CPU квота, PIDs, LAN изолация, ограничения на NAT честотната лента, настройки), `port` / `port-forward`, `unix-forward`, `net-policy` и обслужван от клиента `mount serve` (`fsimpl/rpcfs`), без да се отслабва ограничението на хоста.
- **Контролна точка и възстановяване, съвместими със заключването**: Предварителното отваряне на `-checkpoint-dir` и `-S` позволява на `rungvx checkpoint` да запише пълната памет на госта, състоянието на задачите, монтиранията и мрежовите namespace в пакет от 4 файла (`manifest.json`, `state.img`, `pages.meta`, `pages.img`), който се възобновява в нов, заключен процес чрез `rungvx restore`.
- **SPI за разширения на песъчливата среда (подмодул `ext/`)**: Запазва основния двоичен файл `rungvx` чисто Go (`CGO_ENABLED=0`), като същевременно позволява разширения по избор при компилация, например рендиране на GPU на headless macOS (`ext/cmd/rungvx`, компилиран с `-tags ext_gpu`, поддържащ `-gpu=venus` и `-gpu=virgl` чрез `gvx-gpu-renderer`). Изпълнете `rungvx version -V`, за да проверите компилираните опции и разширенията.
- **Съхранение, мрежа и опаковане на облекчени версии в SDK (`v0.25`–`v0.27`)**: Поддържа външни метаданни директории за `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), опционални ограничени native символични връзки на хоста (`--mount ...,symlinks=contained`), L3 пакетни връзки, предоставяни от вграждащата програма (`NetModeLink` / `Config.LinkConn`), споделени инстанции на `LayerCache` с кеширане на проверката на `.erofs.id`, както и release сборки с премахнати неизползвани методи (`tools/slimlink`, намаляващи размера на архива с 13%–14%).

---

## Практически натоварвания: Docker Engine, Kubernetes (`k3s` + `Calico`) и Go SDK

### Инсталиране на `rungvx`: предварително компилирани версии с SLSA атестация или `go install`

Можете да изтеглите предварително компилиран архив `rungvx` за `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` или `android/arm64` (`gvx-android.aar`) от [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (всеки е изграден от конвейера за издаване SLSA със связка за произход Sigstore и `SHA256SUMS`), или да инсталирате директно от изходния код с Go `1.27.4+` (`go install`). За графичен интерфейс на macOS или Windows вижте приложението [GVX Desktop](https://github.com/ironpark/gvx-desktop), поддържано от общността.

> **Бележка за преименуване на CLI**: Самостоятелният CLI двоичен файл и пакетът входна точка на Go бяха преименувани от `rungv` (`z.gfire.dev/gvx/cmd/rungv`) на `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) във `v0.23`.

```sh
# Вариант A: Изтеглете последната предварително компилирана версия (автоматично открива ОС/архитектура; проверява SHA-256)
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

# По избор: проверете SLSA произхода, ако е инсталиран GitHub CLI (gh)
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Вариант B: Инсталиране директно чрез Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> На macOS (`darwin/arm64`) предварително компилираният архив е вече подписан с правото `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` премахва карантината на браузъра). Ако компилирате локално с `go install` или `go build` на macOS, подпишете двоичния файл с `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Изпълнение на непривилегирован Docker Engine (`docker:dind`)

Следвайки [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), можете да изпълните непроменен контейнер `docker:dind` в `rungvx` на Windows, macOS или Linux и да го управлявате с вашия хост CLI `docker`:

```sh
# 1. Създайте хост директорията за препратения Unix сокет
mkdir -p ~/.gvx

# 2. Стартирайте docker:dind в песъчлива среда gvx с том ext4lite
#    --auto-publish автоматично свързва портовете на `docker run -p` / Compose към 127.0.0.1
#    (или заменете --auto-publish със статично `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Във втори терминал насочете вашия хост CLI `docker` към сокета на песъчливата среда (добавете `--host-ca-certs` към `rungvx run`, когато работите зад корпоративен прокси със TLS инспекция):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Изход: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Изпълнение на Kubernetes (`k3s` + `Calico`) в непривилегировани песъчливи среди

Следвайки [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), тъй като `gvx` имплементира `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM killer, `cpu.max` ограничаване на честотната лента, `pids.max` и `io.stat`), `/proc/diskstats`, netlink устройствата `wireguard` и `vxlan`, `ipset` и `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), непроменен образ `rancher/k3s` достига състояние `Ready` в рамките на един процес `rungvx`:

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

Можете също да свържете множество възли `gvx` през WireGuard (`flannel-backend=wireguard-native` или mesh `wg0`) с вграден `etcd` за висока достъпност или да стартирате **Calico** (`calico-vxlan.yaml` с `FELIX_IPTABLESBACKEND=Legacy`), за да наложите Kubernetes `NetworkPolicy` изцяло в потребителското пространство.

### 3. Вграждане на Linux контейнери в Go чрез `z.gfire.dev/gvx/pkg/gvx`

Go приложенията могат да вграждат Linux контейнери директно, без външен демон за контейнери:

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

## Допълнително четиво в тази серия

1. **[gvx: Изпълнение на Linux контейнери, Docker и Kubernetes в един непривилегирован процес](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (тази публикация)
2. **[Изпълнение на Docker, docker build и docker compose без root или User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Как да стартирате `docker:dind` в заключени песъчливи среди, където `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse` са блокирани.
3. **[Изпълнение на Docker-in-Docker в gVisor и вложени песъчливи среди с gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Защо `apt-get install docker.io` и вложеният `runsc` се провалят в `gVisor` през пет ядрени бариери и как `gvx` изпълнява вложен `docker:dind` чрез цикъл с futex в споделена памет.
4. **[Бързи изолирани Docker среди за RL rollouts на AI агенти с gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Мащабиране на `SWE-bench` и rollouts на агентно обучение с подсилване със стотици паралелни непривилегировани инстанции `docker:dind` и 100-милисекундни нулиране на томове `.ext4` с copy-on-write.
