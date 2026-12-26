---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: запуск Linux-контейнеров, Docker и Kubernetes в одном непривилегированном процессе'
description: Технический обзор gvx (CLI rungvx и Go SDK), усиленного по безопасности кроссплатформенного container runtime на основе user-space ядра gVisor, который безопасно запускает Linux-контейнеры, Docker-in-Docker и многоузловой HA Kubernetes в одном непривилегированном процессе на Windows, macOS, Linux и Android.
language: ru
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Введение: усиленные по безопасности контейнеры без root и хостовых daemon-процессов

Запуск Linux-контейнеров, `docker build` или Kubernetes на рабочей станции разработчика, в CI runner или на многопользовательском облачном узле обычно вынуждает идти на нежелательный компромисс в области безопасности:

- На **Linux** стандартные OCI runtimes (`runc`, `crun`, `runsc`) требуют либо привилегий `root`, либо проброса хостового сокета `/var/run/docker.sock`, либо флага `--privileged` (`CAP_SYS_ADMIN`), либо user namespaces (`unshare(CLONE_NEWUSER)`), что расширяет поверхность атаки на ядро хостовой операционной системы.
- На **Windows** и **macOS** container engines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) загружают полноценное ядро виртуальной машины Linux внутри WSL2, Hyper-V или `Virtualization.framework` и поддерживают постоянный фоновый daemon внутри данной VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI и Go SDK `z.gfire.dev/gvx/pkg/gvx`) предлагает **безопасную альтернативу с нулевыми привилегиями**. Построенный как отслеживаемый относительно upstream fork разработанного Google user-space ядра Linux **gVisor** (`Sentry`) и user-space сетевого стека (`netstack`) с прошедшим аудит diff объемом `< 5.0%` относительно еженедельных релизов upstream, `gvx` выполняет немодифицированные бинарные файлы `linux/amd64` и `linux/arm64` формата ELF64 и OCI-контейнеры непосредственно внутри **одного непривилегированного, самоизолированного хостового процесса** на Windows, macOS, Linux и Android.

> **Гарантия безопасности (трехуровневая защита в глубину)**: `gvx` никогда не ослабляет границы безопасности хостовой ОС, не устанавливает драйверы ядра и не требует `root`, `sudo`, `--privileged` на хосте или `CLONE_NEWUSER`. Перед выполнением хотя бы одной гостевой инструкции `gvx` блокирует собственный хостовый процесс с использованием Windows Untrusted/Restricted Tokens и Job Objects, macOS Seatbelt (`deny default`) или Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Все гостевые system calls, виртуальные привилегии `UID 0`, точки монтирования (`VFS2`) и сетевые таблицы (`netstack`) строго изолированы внутри memory-safe Go-ядра `Sentry`.

| Runtime                    | Хостовая ОС                                                        |    Холодный старт | Потребление памяти | Нужен Admin или `sudo` | Фоновый VM Daemon | Прямой запуск OCI Image |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | -----------------: | :--------------------- | :---------------- | :---------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) и macOS (`arm64`)                       |    `~12 to 20 ms` |           `~30 MiB` | Нет                    | Нет               | Да                      |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (только opt-in) |     `~2 to 50 ms` |           `~31 MiB` | Нет                    | Нет               | Да                      |
| **WSL2 / Docker Desktop**  | Windows и macOS                                                    |  `800 to 2500 ms` |         `> 512 MiB` | Да (начальная настройка) | Да                | Требуется Daemon        |
| **QEMU (Full System)**     | Windows и macOS                                                    | `1500 to 4000 ms` |         `> 256 MiB` | Нет                    | Нет               | Требуется Disk Image    |

На Windows и macOS не загружается ядро Linux VM. На хосте не выполняется фоновый daemon. В хостовой ОС не требуются `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, драйверы `TUN`/`TAP` или привилегии `CAP_NET_ADMIN`. Внутри этого непривилегированного процесса `gvx` запускает **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` и **многоузловой High-Availability Kubernetes (`k3s` со встроенным `etcd` и `Calico` CNI)**.

---

## Жизненный цикл контейнера и трехуровневая самоизоляция хостового процесса

Каждая sandbox-среда `gvx` выполняется в одном непривилегированном хостовом процессе и обеспечивает соблюдение трехфазного жизненного цикла: предварительное открытие всех необходимых хостовых file descriptors и сокетов, блокировка процесса хостовой ОС с помощью `pkg/hostlockdown` и вход во внутрипроцессный цикл выполнения `Sentry`.

![Жизненный цикл контейнера gvx и самоизоляция хостового процесса](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Перед передачей управления первой гостевой инструкции `gvx` предварительно открывает кешированные descriptors слоев образов `.erofs`, file descriptors томов `.ext4`, дескриптор `*os.Root` для `/workspace`, descriptors управления и checkpoint (`-S`, `-checkpoint-dir`), а также хостовые сетевые сокеты, после чего вызывает `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: вызывает `AdjustTokenPrivileges` с флагом `SE_PRIVILEGE_REMOVED` для удаления привилегий на месте, запускает заблокированные вспомогательные потоки `winMountBroker` и `winNetBroker`, привязывает ограниченные токены потоков `NULL_SID` посредством фонового sweeper, понижает **основной токен самого процесса до уровня Untrusted integrity (`S-1-16-0`)**, назначает процесс анонимному Job Object с параметрами `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` и `JOB_OBJECT_UILIMIT_ALL`, а также включает `DisallowWin32kSystemCalls = 1` через `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: фиксирует `GOMAXPROCS`, устанавливает `RLIMIT_NPROC = 0` и применяет профиль Seatbelt, начинающийся с `(version 1)(deny default)`, который блокирует `process-fork`, `process-exec*`, несвязанные операции открытия `file-*` и неавторизованные вызовы `bind` (разрешая исключительно явные пути монтирования, а также привязку к `localhost:*`, когда активны флаги `--auto-publish` или `--dynamic-ports`).
3. **Linux и Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: применяет **ruleset Landlock (ABI v1–v5)**, ограниченный смонтированными хостовыми путями для всех потоков, устанавливает `PR_SET_NO_NEW_PRIVS` и инсталлирует allowlist BPF `seccomp` для Sentry на все потоки (`SECCOMP_FILTER_FLAG_TSYNC`) с явными правилами `EPERM` для `execve`, `execveat`, `clone`, `openat` и `socket`. (На Android пакет `pkg/hostlockdown` определяет фильтр `seccomp` процесса Zygote, пропускает Landlock и полагается на домены SELinux с привязкой к UID.)

---

## Кроссплатформенный перехват syscalls и 4 KB paging (`pkg/sentry/platform`)

Бинарные файлы Linux ELF64 предполагают гранулярность страниц памяти 4 KB (`0x1000`) для отображений сегментов `mmap(MAP_FIXED)`. Однако в Windows функции `VirtualAlloc` и `MapViewOfFile3` требуют выравнивания по 64 KB (`0x10000`), а macOS на Apple Silicon (`darwin/arm64`), Linux `arm64` с ядрами 16 KB и Android 16 используют хостовые страницы размером 16 KB (`0x4000`). Кроме того, каждая ОС требует собственного механизма перехвата инструкций Linux `SYSCALL` (`amd64`) и `SVC #0` (`arm64`) без загрузки Linux VM.

`gvx` решает обе задачи в execution backends, реализующих интерфейс `pkg/sentry/platform.Context` (выбирается через `--backend=auto|whpx|hvf|systrap`, в то время как `--platform linux/ARCH` задает архитектуру OCI-образа):

![Механизмы перехвата syscalls и 4 KB paging на платформах gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Аппаратный движок Windows: `platform/whpx` (`WinHvPlatform.dll`)

На `windows/amd64` и `windows/arm64` пакет `platform/whpx` (разделяющий `platform/hvcommon` с `hvf`) создает легковесную партицию hypervisor с помощью `WHvCreatePartition` без загрузки ядра гостевой ОС:

- **Разделитель paging 64 KB на 4 KB**: `whpx` однократно регистрирует каждую арену `pgalloc.MemoryFile` в партиции через `WHvMapGpaRange`. Последующие вызовы `MapFile` и `Unmap` изменяют исключительно гостевые page tables внутри партиции, обеспечивая точные права доступа 4 KB `R/W/X` вопреки гранулярности выделения памяти 64 KB в Windows.
- **Обмен регистрами без вызовов API через `CommPage`**:
  - На `amd64` гостевая инструкция Ring-3 `SYSCALL` передает управление заглушке Ring-0 `MSR_LSTAR` внутри партиции (`stubgen_x86.go`), которая сохраняет fast-path регистры общего назначения syscall (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) в общую страницу `CommPage` размером 4 KB и выполняет `HLT` для выхода из `WHvRunVirtualProcessor`.
  - На `arm64` гостевая инструкция EL0 `SVC #0` входит в векторы EL1 (`stubgen_a64.go`), сохраняет `X0..X8, SP_EL0, ELR_EL1, PSTATE` в `CommPage` и выполняет чтение из невыделенного нулевого GPA, вызывая memory exit и возвращая управление в Sentry.

### 2. Аппаратный движок macOS: `platform/hvf` (`Hypervisor.framework`)

На Apple Silicon (`darwin/arm64`; компьютеры Mac на базе Intel не поддерживаются) `platform/hvf` выполняет потоки контейнера внутри vCPU фреймворка `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Двухуровневая трансляция MMU 4 KB поверх 16 KB**: Stage-2 (`hv_vm_map`) однократно отображает блоки memory-file размером 1 GiB в пространство Intermediate Physical Address (IPA) с хостовой гранулярностью страниц 16 KB и правами `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Внутри vCPU заглушка EL1 `bluepill` (`bluepill_arm64.go`) настраивает `TCR_EL1.TG0 = 0b00` (гранула 4 KB) в `TTBR0_EL1` и заполняет записи page table Stage-1 размером 4 KB с точными правами `R-X` или `RW-` (`UXN=1`). Поскольку MMU архитектуры ARM64 применяет пересечение прав Stage-1 и Stage-2, аппаратное обеспечение генерирует исключения нарушения прав доступа на точных границах 4 KB.
- **Перехват syscall**: гостевая инструкция EL0 `SVC #0` перехватывается вектором EL1 `VBAR_EL1`, сохраняет регистры в общую страницу `CommPage` размером 4 KB и выполняет `HVC #0` для возврата из `hv_vcpu_run` в Go-поток Sentry.

### 3. Пользовательский opt-in движок Windows: `platform/systrap` (`winsystrap`)

Когда аппаратная виртуализация недоступна (например, внутри вложенных облачных VM), `winsystrap` выполняет **доверенные** гостевые рабочие нагрузки в пользовательском режиме на `windows/amd64` и `windows/arm64`. Поскольку Windows не предоставляет механизма перехвата системных вызовов ядра, аналогичного Linux `seccomp`, режим `--backend=auto` завершается с отказом при отсутствии WHP, если пользователь явно не активирует его с помощью `--backend=systrap` или `-allow-unconfined-systrap`:

- **Аппаратная изоляция `CR3` / `TTBR0_EL1`**: гостевые потоки выполняются внутри изолированных подпроцессов-заглушек, запускаемых из сгенерированного исполняемого файла размером 1 KB (`stubimage_xplat.go`), ограниченного токеном Low-Integrity и объектом Job Object.
- **Бинарный патчинг на месте и IPC `winSysmsg`**: на `amd64` патчер (`patcher_amd64_xplat.go`) заменяет 2-байтовые инструкции `syscall` (`0f 05`) на 5-байтовые переходы `jmp rel32` (или на точки останова `CC 90`, когда окно в 5 байт недоступно), ведущие в fast-path островок кода. На `arm64` инструкция `svc #0` заменяется переходом `B` в слот островка. Островок сохраняет регистры в общую страницу `winSysmsg` и синхронизируется с Sentry через `WaitOnAddress` и `WakeByAddressSingle`, в то время как непатченные прерывания и page faults перехватываются через Windows Debug Object (`WaitForDebugEventEx`).

### 4. Пользовательский движок Linux и Android: `platform/systrap`

На `linux/amd64`, `linux/arm64` (как для хостовых страниц 4 KiB, так и для 16 KiB, через `subblock_xplat.go`) и `android/arm64` (поставляемом в виде `librungvx.so` внутри `gvx-android.aar`) движок `systrap` запускает гостевые потоки (`sysmsg`), которые перехватывают гостевые syscalls через `SECCOMP_RET_TRAP` (`SIGSYS`) и выполняют бинарный патчинг вызовов `syscall` на trampoline в разделяемой памяти (`sysmsg`), синхронизируемый посредством `SYS_FUTEX`, в то время как заглушка `syscallThread` (`syscall_thread.go`) выполняет операции с адресным пространством (`mmap`, `munmap`, `clone`) через `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Когда `gvx` работает внутри внешней sandbox-среды `gVisor` (`runsc`) или `rungvx`, где единственный слот `SECCOMP_FILTER_FLAG_NEW_LISTENER` возвращает ошибку `EBUSY`, `gvx` автоматически переключает `syscallThread` на цикл futex в разделяемой памяти (`_RUN_SYSCALL_LOOP`), как подробно описано в [части 3 данной серии](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Как `gvx` отображает гостевые системные вызовы Linux на виртуальные подсистемы и хостовые дескрипторы

Как только платформенный движок перехватывает гостевую инструкцию `SYSCALL` (`amd64`) или `SVC #0` (`arm64`) и записывает гостевые регистры в общую страницу размером 4 KB (`CommPage`, `sysmsg` или `winSysmsg`), управление возвращается в Go-горутину задачи `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Вместо пересылки системных вызовов Linux в ядро нижележащей хостовой ОС метод `Task.doSyscall()` сохраняет исходное состояние регистров (`SyscallSaveOrig()`), оценивает любые внутригостевые фильтры BPF `seccomp` и остановки `ptrace`, а затем направляет номер системного вызова через `linux.AMD64` или `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, охватывая ~370 системных вызовов Linux) в четыре внутренних домена:

![Как gvx отображает гостевые syscalls Linux на подсистемы и хостовую ОС](/assets/images/gvx/gvx-syscall-mapping.png)

| Домен Syscall                               | Репрезентативные гостевые syscalls Linux                                                                                    | Внутренняя подсистема `gvx` (`pkg/sentry`)                                                                                     | Взаимодействие с границей хостовой ОС (после `hostlockdown`)                                                                                                                                    |
| :------------------------------------------ | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Процессы, Namespace, Mount и Sync**    | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, виртуальные учетные данные, таблица futex и `VFS2` в памяти (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Ноль хостовых syscalls** (100% состояние Go в памяти; полностью невидимо для хостовой ОС)                                                                                                     |
| **B. Виртуальная память (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (дерево 4 KB VMA) и `pgalloc.MemoryFile`                                                                    | Двунаправленные обновления page table размером 4 KB через `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` или заглушку `mmap`/`mprotect`                                                            |
| **C. Файлы и хранилище (`VFS2`)**           | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Маршрутизатор таблицы монтирования `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`) | Двунаправленные `pread`/`pwrite` на 1 закрепленный `.erofs` FD или 1 `.ext4` FD, ограниченные относительные обходы через `*os.Root` или RPC `gvx-ctrl/2`                                       |
| **D. Сеть и Netfilter**                     | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Внутрипесочный трафик использует **ноль хостовых syscalls**; внешний трафик отображается на `net.Dial`/`net.Listen` (`-net=nat`, опционально `--nat-policy-file` и лимиты полосы) или 1 UDP-сокет (`-net=wg`) |

Когда обработчик возвращает `(rval, ctrl, err)`, метод `Task.doSyscallInvoke()` преобразует любую ошибку в отрицательный Linux `errno` (`-ExtractErrno(err, sysno)`), записывает возвращаемое значение обратно в общую страницу регистров (`RAX` на `amd64`, `X0` на `arm64`) и возобновляет выполнение гостевого кода.

---

## Хранилище (`VFS2`), двухканальная сеть (`netstack`) и оперативное управление

Все гостевые файловые и сетевые операции обслуживаются внутри Go `Sentry` посредством файловых систем `VFS2` и двух каналов `pkg/netbackend`:

![Движки хранилища VFS2 и двухканальный Netstack в gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Движок хранилища      | Роль монтирования в `gvx`                                                | Базовый хостовой ресурс                | Вызовы `openat` / `NtCreateFile` хоста во время выполнения | Пофайловое сканирование Windows Defender (`WdFilter.sys`) |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | ---------------------------------------------------------: | --------------------------------------------------------: |
| **`fsimpl/erofs`**    | Нижние слои OCI-образов только для чтения                                | Один файл `<sha256>.erofs` на слой     |                                                        `0` |                                                       `0` |
| **`fsimpl/ext4lite`** | Именованные тома (`-v name:/path`), `-rootfs-volume`, слои `type=overlay` | Один файл `<name>.ext4` на том         |                                                        `0` |                                                       `0` |
| **`fsimpl/hostfs`**   | Хостовые bind mounts (`-workspace`, `-v /host:/guest`, одиночные файлы)  | Закрепленный дескриптор `*os.Root` хоста |                        `O(depth)` на некешированное открытие |                          `1` на закрытие хостового файла |

### Почему `ext4lite` имеет решающее значение для Docker, Kubernetes и пакетных менеджеров

Распаковка или запись десятков тысяч файлов контейнера непосредственно на Windows NTFS или macOS APFS инициирует сканирования антивирусных мини-фильтров (`WdFilter.sys`), конфликты чувствительности к регистру и проблемы с отсутствием расширенных атрибутов POSIX.

Пакет `pkg/sentry/fsimpl/ext4lite` реализует файловую систему `ext4` на чистом Go внутри одного предварительно открытого хостового файла (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` на Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` на macOS или `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` на Linux и Android; переопределяется с помощью `-volume-dir` или `GVX_VOLUME_DIR`) со следующими характеристиками:

- **Блоки 4 KiB и динамические группы блоков 16 MiB (`meta_bg`, до 64 TiB)**: динамически расширяется без задержек выделения разреженных файлов (`fallocate` на Linux, `fcntl(F_PREALLOCATE)` на macOS, `FileAllocationInfo` на Windows), поддерживает ограничения роста `size=` и временные тома `ephemeral`, освобождает неиспользуемые блоки в режиме онлайн (`FITRIM`) и сжимает пустые конечные группы при чистом размонтировании или с помощью команды `rungvx volume compact`.
- **Журнал JBD2 в режиме ordered (inode 8) и общие блокировки**: атомарная фиксация транзакций с контрольными суммами CRC-32 и блоками отмены (revoke blocks), восстановление `fsckLite`, счетчики `cgroup2` `io.stat` / `/proc/diskstats` и разделяемые блокировки чтения `LOCK_SH`, позволяющие выполнять ветвление томов copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), а также использовать постоянные корневые файловые системы (`-rootfs-volume`).
- **Поддержка верхнего слоя `overlayfs`**: реализует расширенные атрибуты `trusted.overlay.*` и `security.capability`, символьные устройства whiteout (`0:0`), передачу типа записи каталога `d_type` и операцию `RENAME_EXCHANGE`.

### Оперативное управление (`gvx-ctrl/2`), Checkpoint/Restore и расширения

Недавние релизы `gvx` расширяют однопроцессную модель инструментами управления жизненным циклом, безопасными в условиях блокировки процесса:

- **Оперативное управление (`gvx-ctrl/2`)**: привязка `-S`/`--control-socket` (или `--name NAME --control`) до блокировки открывает доступ к `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, динамическому `update` (память, квота CPU, PIDs, изоляция LAN, пропускная способность NAT, настраиваемые параметры), `port` / `port-forward`, `unix-forward`, `net-policy` и обслуживаемому клиентом `mount serve` (`fsimpl/rpcfs`) без ослабления изоляции хоста.
- **Безопасный для lockdown Checkpoint & Restore**: предварительное открытие `-checkpoint-dir` и `-S` позволяет команде `rungvx checkpoint` создавать снимок полной гостевой памяти, состояния задач, точек монтирования и сетевых namespaces в пакет из 4 файлов (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) и возобновлять его в новом заблокированном процессе через `rungvx restore`.
- **SPI расширений Sandbox (подмодуль `ext/`)**: сохраняет базовый бинарный файл `rungvx` на чистом Go (`CGO_ENABLED=0`), допуская при этом опциональные расширения времени компиляции, такие как headless-рендеринг GPU на macOS (`ext/cmd/rungvx`, собранный с флагом `-tags ext_gpu`, с поддержкой `-gpu=venus` и `-gpu=virgl` через `gvx-gpu-renderer`). Выполните `rungvx version -V`, чтобы просмотреть параметры сборки и скомпилированные расширения.
- **Хранилище SDK, сеть и компактная упаковка релизов (`v0.25`–`v0.27`)**: поддерживает внешние каталоги метаданных `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), включаемые по выбору изолированные нативные хостовые symlinks (`--mount ...,symlinks=contained`), предоставляемые встраивающим приложением каналы пакетов L3 (`NetModeLink` / `Config.LinkConn`), общие экземпляры `LayerCache` с постоянным кешированием проверок `.erofs.id`, а также релизные сборки с удалением неиспользуемых методов (`tools/slimlink`, уменьшающие размер архива на 13%–14%).

---

## Практические рабочие нагрузки: Docker Engine, Kubernetes (`k3s` + `Calico`) и Go SDK

### Установка `rungvx`: предсобранные релизы с аттестацией SLSA или `go install`

Вы можете загрузить предсобранный архив `rungvx` для `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` или `android/arm64` (`gvx-android.aar`) из [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (каждый собран пайплайном релизов SLSA с пакетом Sigstore provenance и файлом `SHA256SUMS`), либо установить напрямую из исходного кода с помощью Go `1.27.4+` (`go install`). Для графического интерфейса на macOS или Windows обратитесь к поддерживаемому сообществом приложению [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Примечание о переименовании CLI**: автономный бинарный файл CLI и пакет точки входа Go были переименованы из `rungv` (`z.gfire.dev/gvx/cmd/rungv`) в `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) в версии `v0.23`.

```sh
# Вариант A: загрузка последнего предсобранного релиза (автоопределение ОС/архитектуры; проверка SHA-256)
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

# Опционально: проверка SLSA provenance при установленном GitHub CLI (gh)
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Вариант B: прямая установка через Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> На macOS (`darwin/arm64`) предсобранный архив релиза уже подписан правом `com.apple.security.hypervisor` (команда `xattr -d com.apple.quarantine ./rungvx` снимает карантин браузера). Если вы выполняете локальную сборку на macOS с помощью `go install` или `go build`, подпишите бинарный файл командой `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Запуск непривилегированного Docker Engine (`docker:dind`)

Согласно [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), вы можете запустить немодифицированный контейнер `docker:dind` внутри `rungvx` на Windows, macOS или Linux и управлять им с помощью вашего хостового CLI `docker`:

```sh
# 1. Создание хостового каталога для проброшенного Unix-сокета
mkdir -p ~/.gvx

# 2. Запуск docker:dind внутри sandbox gvx с томом ext4lite
#    --auto-publish автоматически привязывает порты `docker run -p` / Compose к 127.0.0.1
#    (или замените --auto-publish на статический параметр `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Во втором терминале направьте ваш хостовый CLI `docker` на сокет sandbox (добавьте `--host-ca-certs` к команде `rungvx run`, если работа ведется за корпоративным прокси с инспекцией TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Вывод: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Запуск Kubernetes (`k3s` + `Calico`) в непривилегированных sandboxes

Согласно [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), поскольку `gvx` реализует `/dev/kmsg`, `cgroup` v2 (OOM killer по `memory.max`, ограничение полосы CPU `cpu.max`, `pids.max` и `io.stat`), `/proc/diskstats`, сетевые устройства `wireguard` и `vxlan` через netlink, `ipset` и `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), немодифицированный образ `rancher/k3s` достигает состояния `Ready` внутри одного процесса `rungvx`:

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

Вы также можете объединять несколько узлов `gvx` поверх WireGuard (`flannel-backend=wireguard-native` или mesh-сеть `wg0`) со встроенным механизмом высокой доступности `etcd`, либо запускать **Calico** (`calico-vxlan.yaml` с `FELIX_IPTABLESBACKEND=Legacy`) для принудительного применения Kubernetes `NetworkPolicy` полностью в пользовательском пространстве.

### 3. Встраивание Linux-контейнеров в Go через `z.gfire.dev/gvx/pkg/gvx`

Приложения на языке Go могут встраивать Linux-контейнеры напрямую без внешнего daemon-процесса контейнеров:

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

## Дополнительные материалы в данной серии

1. **[gvx: запуск Linux-контейнеров, Docker и Kubernetes в одном непривилегированном процессе](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (данная статья)
2. **[Запуск Docker, docker build и docker compose без root и User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: как выполнить начальную загрузку `docker:dind` в заблокированных sandboxes, где заблокированы `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` и `/dev/fuse`.
3. **[Запуск Docker-in-Docker внутри gVisor и вложенных sandboxes с помощью gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: почему `apt-get install docker.io` и вложенный `runsc` завершаются сбоем внутри `gVisor` из-за пяти барьеров ядра и как `gvx` запускает вложенный `docker:dind`, используя цикл futex в разделяемой памяти.
4. **[Быстрые изолированные среды Docker для AI Agent RL Rollouts с gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: масштабирование `SWE-bench` и agent reinforcement learning rollouts с помощью сотен параллельных непривилегированных экземпляров `docker:dind` и сброса томов copy-on-write `.ext4` за 100 миллисекунд.
