---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Ejecución de Linux containers, Docker y Kubernetes en un único proceso sin privilegios'
description: Descripción técnica general de gvx (CLI rungvx y SDK de Go), un container runtime multiplataforma y endurecido en materia de seguridad, construido sobre el user-space kernel gVisor, que ejecuta de forma segura Linux containers, Docker-in-Docker y Kubernetes de alta disponibilidad (HA) multinodo en un único proceso sin privilegios en Windows, macOS, Linux y Android.
language: es
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introducción: containers endurecidos en materia de seguridad sin root ni daemons en el host

La ejecución de Linux containers, `docker build` o Kubernetes dentro de una máquina de desarrollo, un CI runner o un nodo en la nube multi-tenant suele imponer una disyuntiva incómoda en materia de seguridad:

- En **Linux**, los runtimes OCI estándar (`runc`, `crun`, `runsc`) requieren privilegios de `root`, la exposición de `/var/run/docker.sock` del host, `--privileged` (`CAP_SYS_ADMIN`) o user namespaces (`unshare(CLONE_NEWUSER)`) que amplían la superficie de ataque del kernel del host.
- En **Windows** y **macOS**, los motores de containers (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) arrancan un kernel de virtual machine de Linux completo dentro de WSL2, Hyper-V o `Virtualization.framework` y ejecutan un daemon persistente en segundo plano dentro de dicha VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (la CLI `rungvx` y el SDK de Go `z.gfire.dev/gvx/pkg/gvx`) ofrece una **alternativa segura y sin privilegios**. Construido como un fork rastreable con respecto al repositorio upstream del user-space Linux kernel **gVisor** (`Sentry`) y del user-space network stack (`netstack`) de Google, con un diff auditado `< 5.0%` frente a las versiones semanales upstream, `gvx` ejecuta binarios ELF64 `linux/amd64` y `linux/arm64` y OCI containers sin modificar directamente dentro de **un único proceso del host sin privilegios y autobloqueado** en Windows, macOS, Linux y Android.

> **Garantía de seguridad (defense-in-depth de tres anillos)**: `gvx` nunca debilita los límites de seguridad del sistema operativo host, nunca instala kernel drivers y nunca requiere `root`, `sudo`, `--privileged` en el host ni `CLONE_NEWUSER`. Antes de ejecutar una sola instrucción del guest, `gvx` bloquea su propio proceso del host mediante Untrusted/Restricted Tokens y Job Objects de Windows, Seatbelt de macOS (`deny default`) o Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` de Linux. Todas las system calls del guest, los privilegios virtuales de `UID 0`, los mounts (`VFS2`) y las tablas de red (`netstack`) quedan estrictamente confinados dentro del kernel `Sentry` de Go, seguro en cuanto al manejo de la memoria.

| Runtime                    | Sistema operativo host                                             |        Cold Start | Memory Footprint | Admin o `sudo` necesario | VM Daemon en segundo plano | Ejecución directa de imagen OCI |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :----------------------- | :------------------------- | :------------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) y macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | No                       | No                         | Sí                              |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (solo opt-in) |     `~2 to 50 ms` |        `~31 MiB` | No                       | No                         | Sí                              |
| **WSL2 / Docker Desktop**  | Windows y macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | Sí (configuración inicial) | Sí                         | Requiere daemon                 |
| **QEMU (sistema completo)** | Windows y macOS                                                   | `1500 to 4000 ms` |      `> 256 MiB` | No                       | No                         | Requiere imagen de disco        |

No se arranca ningún kernel de VM de Linux en Windows ni en macOS. No se ejecuta ningún daemon en segundo plano en el host. No se requieren `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, drivers `TUN`/`TAP` ni privilegios `CAP_NET_ADMIN` en el sistema operativo host. Dentro de ese proceso sin privilegios, `gvx` ejecuta **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` y **Kubernetes de alta disponibilidad multinodo (`k3s` con `etcd` integrado y `Calico` CNI)**.

---

## Ciclo de vida del container y bloqueo del host en tres anillos

Cada sandbox de `gvx` se ejecuta dentro de un único proceso del host sin privilegios e impone un ciclo de vida de tres fases: la apertura previa de todos los file descriptors y sockets necesarios del host, el bloqueo del proceso del sistema operativo host mediante `pkg/hostlockdown`, y la entrada en el bucle de ejecución en proceso de `Sentry`.

![gvx Container Lifecycle and Host Self-Lockdown](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Antes de transferir el control a la primera instrucción del guest, `gvx` abre previamente sus descriptores de image layer `.erofs` en caché, sus file descriptors de volumen `.ext4`, el handle `*os.Root` de `/workspace`, los descriptores de control y checkpoint (`-S`, `-checkpoint-dir`) y los sockets de red del host, y posteriormente invoca `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Invoca `AdjustTokenPrivileges` con `SE_PRIVILEGE_REMOVED` para eliminar privilegios en el acto, inicia los hilos auxiliares bloqueados `winMountBroker` y `winNetBroker`, vincula thread tokens restringidos `NULL_SID` mediante un sweeper en segundo plano, rebaja el **primary token mismo a integridad Untrusted (`S-1-16-0`)**, asigna el proceso a un Job Object anónimo con `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` y `JOB_OBJECT_UILIMIT_ALL`, y habilita `DisallowWin32kSystemCalls = 1` mediante `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fija `GOMAXPROCS`, establece `RLIMIT_NPROC = 0` y aplica un perfil Seatbelt que parte de `(version 1)(deny default)` para bloquear `process-fork`, `process-exec*`, aperturas `file-*` no vinculadas y binds no autorizados (permitiendo únicamente las rutas de mount explícitas, además de binds en `localhost:*` cuando `--auto-publish` o `--dynamic-ports` están activos).
3. **Linux y Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Aplica un **ruleset de Landlock (ABI v1–v5)** acotado a las rutas del host montadas en todos los hilos, establece `PR_SET_NO_NEW_PRIVS` e instala la allowlist BPF `seccomp` de Sentry en todos los hilos (`SECCOMP_FILTER_FLAG_TSYNC`) con reglas explícitas `EPERM` para `execve`, `execveat`, `clone`, `openat` y `socket`. (En Android, `pkg/hostlockdown` detecta el filtro `seccomp` de Zygote, omite Landlock y se apoya en dominios SELinux por UID.)

---

## Intercepción de syscalls multiplataforma y paginación de 4 KB (`pkg/sentry/platform`)

Los binarios ELF64 de Linux asumen una granularidad de página de memoria de 4 KB (`0x1000`) para los mapeos de segmentos `mmap(MAP_FIXED)`. Sin embargo, `VirtualAlloc` y `MapViewOfFile3` de Windows imponen una alineación de 64 KB (`0x10000`), y macOS en Apple Silicon (`darwin/arm64`), los kernels de Linux `arm64` de 16 KB y Android 16 utilizan páginas de host de 16 KB (`0x4000`). Además, cada sistema operativo requiere un mecanismo distinto para interceptar las instrucciones `SYSCALL` (`amd64`) y `SVC #0` (`arm64`) de Linux sin arrancar una VM de Linux.

`gvx` resuelve ambos problemas a través de los backends de ejecución que implementan `pkg/sentry/platform.Context` (seleccionados mediante `--backend=auto|whpx|hvf|systrap`, mientras que `--platform linux/ARCH` selecciona la arquitectura de la imagen OCI):

![gvx Platform Syscall Interception and 4KB Paging Mechanics](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Motor de hardware de Windows: `platform/whpx` (`WinHvPlatform.dll`)

En `windows/amd64` y `windows/arm64`, `platform/whpx` (que comparte `platform/hvcommon` con `hvf`) crea una partición ligera de hypervisor mediante `WHvCreatePartition` sin arrancar un kernel de sistema operativo guest:

- **Desacoplador de paginación de 64 KB a 4 KB**: `whpx` registra una sola vez cada arena de `pgalloc.MemoryFile` con la partición a través de `WHvMapGpaRange`. Las llamadas posteriores a `MapFile` y `Unmap` modifican únicamente las guest page tables dentro de la partición, imponiendo permisos exactos `R/W/X` de 4 KB a pesar de la granularidad de asignación de 64 KB de Windows.
- **Intercambio de registros sin API mediante `CommPage`**:
  - En `amd64`, la instrucción `SYSCALL` de Ring-3 del guest entra en un stub `MSR_LSTAR` de Ring-0 dentro de la partición (`stubgen_x86.go`), que vuelca los GPR de syscall de ruta rápida (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) en una `CommPage` compartida de 4 KB y ejecuta `HLT` para salir de `WHvRunVirtualProcessor`.
  - En `arm64`, la instrucción `SVC #0` de EL0 del guest entra en los vectores EL1 (`stubgen_a64.go`), vuelca `X0..X8, SP_EL0, ELR_EL1, PSTATE` en `CommPage` y carga desde la GPA cero no respaldada para provocar una salida de memoria de vuelta a Sentry.

### 2. Motor de hardware de macOS: `platform/hvf` (`Hypervisor.framework`)

En Apple Silicon (`darwin/arm64`; los Mac con Intel no son compatibles), `platform/hvf` ejecuta los hilos del container dentro de vCPUs de `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Traducción MMU de dos etapas de 4 KB sobre 16 KB**: La etapa 2 (`hv_vm_map`) mapea fragmentos de archivo de memoria de 1 GiB en el espacio Intermediate Physical Address (IPA) una sola vez con una granularidad de página de host de 16 KB y permisos `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Dentro de la vCPU, el stub `bluepill` de EL1 (`bluepill_arm64.go`) configura `TCR_EL1.TG0 = 0b00` (gránulo de 4 KB) en `TTBR0_EL1` y rellena las entradas de la page table de etapa 1 de 4 KB con permisos exactos `R-X` o `RW-` (`UXN=1`). Dado que la MMU ARM64 impone la intersección de los permisos de etapa 1 y etapa 2, el hardware atrapa los fallos de permisos en límites exactos de 4 KB.
- **Syscall Trap**: La instrucción `SVC #0` de EL0 del guest queda atrapada en `VBAR_EL1` de EL1, vuelca los registros en la `CommPage` compartida de 4 KB y ejecuta `HVC #0` para regresar de `hv_vcpu_run` al hilo Sentry de Go.

### 3. Motor de modo de usuario opt-in de Windows: `platform/systrap` (`winsystrap`)

Cuando la virtualización por hardware no está disponible (por ejemplo, dentro de VMs anidadas en la nube), `winsystrap` ejecuta cargas de trabajo de guest **de confianza** en modo de usuario en `windows/amd64` y `windows/arm64`. Debido a que Windows no ofrece una syscall trap de kernel comparable a `seccomp` de Linux, `--backend=auto` falla de forma segura (fail closed) cuando WHP está ausente, a menos que se opte explícitamente por `--backend=systrap` o `-allow-unconfined-systrap`:

- **Aislamiento por hardware `CR3` / `TTBR0_EL1`**: Los hilos del guest se ejecutan dentro de subprocesos stub aislados arrancados desde un ejecutable generado de 1 KB (`stubimage_xplat.go`), confinados por un token de baja integridad (Low-Integrity) y un Job Object.
- **Parcheo binario en el lugar e IPC `winSysmsg`**: En `amd64`, el patcher (`patcher_amd64_xplat.go`) reemplaza las instrucciones `syscall` de 2 bytes (`0f 05`) por saltos `jmp rel32` de 5 bytes (o traps de punto de interrupción `CC 90` cuando no hay disponible una ventana de 5 bytes) hacia una isla de ruta rápida. En `arm64`, `svc #0` se parchea con un salto `B` hacia una ranura de la isla. La isla vuelca los registros en la página compartida `winSysmsg` y se sincroniza con Sentry mediante `WaitOnAddress` y `WakeByAddressSingle`, mientras que las traps sin parchear y los page faults se detienen en un Debug Object de Windows (`WaitForDebugEventEx`).

### 4. Motor de modo de usuario de Linux y Android: `platform/systrap`

En `linux/amd64`, `linux/arm64` (tanto en páginas de host de 4 KiB como de 16 KiB, mediante `subblock_xplat.go`) y `android/arm64` (empaquetado como `librungvx.so` dentro de `gvx-android.aar`), `systrap` ejecuta hilos de guest (`sysmsg`) que atrapan las syscalls del guest mediante `SECCOMP_RET_TRAP` (`SIGSYS`) y parchean binariamente los sitios `syscall` en un trampoline de memoria compartida (`sysmsg`) sincronizado mediante `SYS_FUTEX`, mientras que un `syscallThread` stub (`syscall_thread.go`) ejecuta operaciones del espacio de direcciones (`mmap`, `munmap`, `clone`) mediante `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Cuando `gvx` se ejecuta dentro de un sandbox externo `gVisor` (`runsc`) o `rungvx` donde la única ranura `SECCOMP_FILTER_FLAG_NEW_LISTENER` devuelve `EBUSY`, `gvx` cambia automáticamente `syscallThread` a un bucle futex en memoria compartida (`_RUN_SYSCALL_LOOP`), tal como se detalla en la [Parte 3 de esta serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Cómo mapea `gvx` las system calls de Linux del guest a subsistemas virtuales y handles del host

Una vez que un motor de plataforma atrapa una instrucción `SYSCALL` (`amd64`) o `SVC #0` (`arm64`) del guest y escribe sus registros en la página compartida de 4 KB (`CommPage`, `sysmsg` o `winSysmsg`), el control regresa a la goroutine de tarea `Sentry` de Go (`pkg/sentry/kernel/task_syscall.go`). En lugar de reenviar las system calls de Linux al kernel del sistema operativo host subyacente, `Task.doSyscall()` guarda el estado original de los registros (`SyscallSaveOrig()`), evalúa cualquier filtro BPF `seccomp` y parada `ptrace` dentro del guest, y despacha el número de system call a través de `linux.AMD64` o `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, que abarca ~370 system calls de Linux) hacia cuatro dominios internos:

![How gvx Maps Guest Linux Syscalls to Subsystems and Host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Dominio de syscall                          | Syscalls de Linux representativas del guest                                                                                 | Subsistema interno de `gvx` (`pkg/sentry`)                                                                                     | Interacción con el límite del SO host (después de `hostlockdown`)                                                                                                                                      |
| :------------------------------------------ | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Proceso, namespace, mount y sync**     | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, credenciales virtuales, tabla futex y `VFS2` en memoria (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Cero host syscalls** (100% estado Go en memoria; completamente invisible para el SO host)                                                                                                            |
| **B. Memoria virtual (`MM`)**               | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (árbol VMA de 4 KB) y `pgalloc.MemoryFile`                                                                  | Actualizaciones bidireccionales de page tables de 4 KB mediante `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, o `mmap`/`mprotect` de stub                                                               |
| **C. Archivos y almacenamiento (`VFS2`)**   | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Enrutador de tabla de mounts `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)      | `pread`/`pwrite` bidireccionales en 1 FD `.erofs` fijado o 1 FD `.ext4`, recorridos relativos acotados en `*os.Root`, o RPC `gvx-ctrl/2`                                                                 |
| **D. Red y netfilter**                      | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` en user space (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                  | El tráfico intra-sandbox utiliza **cero host syscalls**; el tráfico externo se mapea a `net.Dial`/`net.Listen` (`-net=nat`, `--nat-policy-file` opcional y límites de ancho de banda) o 1 socket UDP (`-net=wg`) |

Cuando el handler devuelve `(rval, ctrl, err)`, `Task.doSyscallInvoke()` convierte cualquier error en un `errno` negativo de Linux (`-ExtractErrno(err, sysno)`), escribe el valor de retorno de vuelta en la página compartida de registros (`RAX` en `amd64`, `X0` en `arm64`) y reanuda la ejecución del guest.

---

## Almacenamiento (`VFS2`), red de doble vía (`netstack`) y control en vivo

Todas las operaciones de archivo y red del guest se atienden dentro del `Sentry` de Go mediante filesystems `VFS2` y dos vías de `pkg/netbackend`:

![gvx VFS2 Storage Engines and Dual-Track Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Motor de almacenamiento | Función de mount en `gvx`                                                      | Recurso del host de respaldo             | Llamadas `openat` / `NtCreateFile` del host en tiempo de ejecución | Escaneos por archivo de Windows Defender (`WdFilter.sys`) |
| :---------------------- | :----------------------------------------------------------------------------- | :--------------------------------------- | -----------------------------------------------------------------: | --------------------------------------------------------: |
| **`fsimpl/erofs`**      | Capas inferiores de solo lectura de imágenes OCI                               | Único archivo `<sha256>.erofs` por capa  |                                                                `0` |                                                       `0` |
| **`fsimpl/ext4lite`**   | Volúmenes con nombre (`-v name:/path`), `-rootfs-volume`, capas `type=overlay` | Único archivo `<name>.ext4` por volumen  |                                                                `0` |                                                       `0` |
| **`fsimpl/hostfs`**     | Bind mounts del host (`-workspace`, `-v /host:/guest`, mounts de un solo archivo) | Handle de host `*os.Root` fijado       |                             `O(depth)` por apertura no almacenada en caché |                                `1` por cierre de archivo del host |

### Por qué `ext4lite` es determinante para Docker, Kubernetes y gestores de paquetes

Extraer o escribir decenas de miles de archivos de container directamente en NTFS de Windows o APFS de macOS activa escaneos del minifiltro antivirus (`WdFilter.sys`), colisiones de sensibilidad a mayúsculas y minúsculas, y ausencia de extended attributes POSIX.

`pkg/sentry/fsimpl/ext4lite` implementa un filesystem `ext4` en Go puro dentro de un único archivo del host abierto previamente (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` en Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` en macOS, o `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` en Linux y Android; se puede sobrescribir con `-volume-dir` o `GVX_VOLUME_DIR`) con:

- **Bloques de 4 KiB y block groups dinámicos de 16 MiB (`meta_bg`, hasta 64 TiB)**: Crece dinámicamente sin interrupciones por asignación de sparse files (`fallocate` en Linux, `fcntl(F_PREALLOCATE)` en macOS, `FileAllocationInfo` en Windows), admite límites de crecimiento `size=` y volúmenes temporales `ephemeral`, libera huecos en línea (`FITRIM`) y compacta grupos finales no utilizados al desmontar limpiamente o mediante `rungvx volume compact`.
- **Journal JBD2 en modo ordered (inodo 8) y shared locks**: Commits de transacciones atómicas con checksums CRC-32 y revoke blocks, recuperación `fsckLite`, contadores `cgroup2` `io.stat` / `/proc/diskstats` y bloqueos de solo lectura `LOCK_SH` que habilitan ramificación de volúmenes copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), así como root filesystems persistentes (`-rootfs-volume`).
- **Soporte de capa superior para `overlayfs`**: Implementa los extended attributes `trusted.overlay.*` y `security.capability`, character device whiteouts (`0:0`), notificación de entradas de directorio `d_type` y `RENAME_EXCHANGE`.

### Control en vivo (`gvx-ctrl/2`), Checkpoint/Restore y extensiones

Las versiones recientes de `gvx` amplían el modelo de proceso único con herramientas de ciclo de vida seguras frente al bloqueo (lockdown):

- **Control en vivo (`gvx-ctrl/2`)**: Vincular `-S`/`--control-socket` (o `--name NAME --control`) antes del bloqueo habilita `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` en vivo (memoria, cuota de CPU, PIDs, aislamiento LAN, ancho de banda NAT, parámetros ajustables), `port` / `port-forward`, `unix-forward`, `net-policy` y `mount serve` servido por el cliente (`fsimpl/rpcfs`) sin debilitar el confinamiento del host.
- **Checkpoint y Restore seguros frente al bloqueo**: La apertura previa de `-checkpoint-dir` y `-S` permite que `rungvx checkpoint` capture una instantánea completa de la memoria del guest, el estado de las tareas, los mounts y los network namespaces en un paquete de 4 archivos (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) y la reanude en un nuevo proceso bloqueado mediante `rungvx restore`.
- **Sandbox Extension SPI (submódulo `ext/`)**: Mantiene el binario central `rungvx` en Go puro (`CGO_ENABLED=0`) al tiempo que permite extensiones opt-in en tiempo de compilación, como el renderizado headless por GPU en macOS (`ext/cmd/rungvx` compilado con `-tags ext_gpu`, compatible con `-gpu=venus` y `-gpu=virgl` mediante `gvx-gpu-renderer`). Ejecute `rungvx version -V` para inspeccionar las opciones de compilación y las extensiones incluidas.
- **Almacenamiento del SDK, redes y empaquetado de versiones reducidas (`v0.25`–`v0.27`)**: Admite directorios de metadatos externos para `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), symlinks nativos del host contenidos y opt-in (`--mount ...,symlinks=contained`), enlaces de paquetes L3 proporcionados por el integrador (`NetModeLink` / `Config.LinkConn`), instancias compartidas de `LayerCache` con caché persistente de verificación `.erofs.id` y compilaciones de versión con eliminación de métodos muertos (`tools/slimlink`, que reduce el tamaño del archivo entre un 13% y un 14%).

---

## Cargas de trabajo prácticas: Docker Engine, Kubernetes (`k3s` + `Calico`) y SDK de Go

### Instalación de `rungvx`: versiones precompiladas con certificación SLSA o `go install`

Puede descargar un archivo precompilado de `rungvx` para `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` o `android/arm64` (`gvx-android.aar`) desde [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (cada uno compilado por el pipeline de publicación SLSA con un bundle de procedencia Sigstore y `SHA256SUMS`), o instalarlo directamente desde el código fuente con Go `1.27.4+` (`go install`). Para una interfaz gráfica en macOS o Windows, consulte la aplicación mantenida por la comunidad [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Nota sobre el cambio de nombre de la CLI**: El binario CLI independiente y el paquete de punto de entrada de Go cambiaron de nombre de `rungv` (`z.gfire.dev/gvx/cmd/rungv`) a `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) en `v0.23`.

```sh
# Opción A: Descargar la última versión precompilada (detecta automáticamente el SO/arquitectura; verifica SHA-256)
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

# Opcional: verificar la procedencia SLSA si GitHub CLI (gh) está instalado
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opción B: Instalar directamente mediante Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> En macOS (`darwin/arm64`), el archivo de la versión precompilada ya está firmado con el entitlement `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` elimina la cuarentena del navegador). Si compila localmente con `go install` o `go build` en macOS, firme el binario con `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Ejecución de un Docker Engine sin privilegios (`docker:dind`)

Siguiendo [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), puede ejecutar un container `docker:dind` sin modificar dentro de `rungvx` en Windows, macOS o Linux y controlarlo con su CLI `docker` del host:

```sh
# 1. Crear el directorio del host para el socket Unix reenviado
mkdir -p ~/.gvx

# 2. Iniciar docker:dind dentro de un sandbox gvx con un volumen ext4lite
#    --auto-publish vincula automáticamente los puertos de `docker run -p` / Compose en 127.0.0.1
#    (o reemplace --auto-publish con `-p 127.0.0.1:9000-9019:9000-9019` estático)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

En una segunda terminal, apunte su CLI `docker` del host al socket del sandbox (añada `--host-ca-certs` a `rungvx run` cuando opere detrás de un proxy corporativo con inspección TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Salida: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Ejecución de Kubernetes (`k3s` + `Calico`) en sandboxes sin privilegios

Siguiendo [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), dado que `gvx` implementa `/dev/kmsg`, `cgroup` v2 (OOM killer `memory.max`, limitación de ancho de banda `cpu.max`, `pids.max` e `io.stat`), `/proc/diskstats`, dispositivos netlink `wireguard` y `vxlan`, `ipset` e `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), una imagen `rancher/k3s` sin modificar alcanza el estado `Ready` dentro de un único proceso `rungvx`:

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

También puede unir múltiples nodos `gvx` sobre WireGuard (`flannel-backend=wireguard-native` o una malla `wg0`) con alta disponibilidad de `etcd` integrada, o ejecutar **Calico** (`calico-vxlan.yaml` con `FELIX_IPTABLESBACKEND=Legacy`) para aplicar `NetworkPolicy` de Kubernetes completamente en user space.

### 3. Integración de Linux containers en Go mediante `z.gfire.dev/gvx/pkg/gvx`

Las aplicaciones Go pueden integrar Linux containers directamente sin un daemon de containers externo:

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

## Lecturas adicionales en esta serie

1. **[gvx: Ejecución de Linux containers, Docker y Kubernetes en un único proceso sin privilegios](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (esta publicación)
2. **[Ejecución de Docker, docker build y docker compose sin root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Cómo arrancar `docker:dind` en sandboxes bloqueados donde `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` y `/dev/fuse` están bloqueados.
3. **[Ejecución de Docker-in-Docker dentro de gVisor y sandboxes anidados con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Por qué `apt-get install docker.io` y `runsc` anidado fallan dentro de `gVisor` debido a cinco barreras del kernel, y cómo `gvx` ejecuta `docker:dind` anidado mediante un bucle futex en memoria compartida.
4. **[Entornos Docker rápidos y aislados para RL rollouts de agentes de IA con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Escalamiento de `SWE-bench` y reinforcement learning rollouts de agentes con cientos de instancias paralelas sin privilegios de `docker:dind` y restablecimientos copy-on-write de volúmenes `.ext4` en 100 milisegundos.
