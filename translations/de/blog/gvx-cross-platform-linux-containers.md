---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Ausführung von Linux-Containers, Docker und Kubernetes in einem einzigen unprivilegierten Prozess'
description: Technische Übersicht über gvx (rungvx CLI und Go SDK), eine sicherheitsgehärtete, plattformübergreifende Container Runtime auf Basis des gVisor User-Space-Kernels, die Linux-Containers, Docker-in-Docker und Multi-Node HA Kubernetes sicher in einem einzigen unprivilegierten Prozess unter Windows, macOS, Linux und Android ausführt.
language: de
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Einleitung: Sicherheitsgehärtete Containers ohne Root oder Host-Daemons

Die Ausführung von Linux-Containers, `docker build` oder Kubernetes innerhalb einer Entwicklungsmaschine, eines CI-Runners oder eines Multi-Tenant Cloud Node erzwingt üblicherweise einen unangenehmen Sicherheitskompromiss:

- Unter **Linux** erfordern Standard-OCI-Runtimes (`runc`, `crun`, `runsc`) entweder `root`-Privilegien, die Offenlegung des Host-Sockets `/var/run/docker.sock`, `--privileged` (`CAP_SYS_ADMIN`) oder User Namespaces (`unshare(CLONE_NEWUSER)`), welche die Angriffsfläche des Host-Kernels vergrößern.
- Unter **Windows** und **macOS** starten Container Engines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) einen vollständigen Linux Virtual Machine Kernel innerhalb von WSL2, Hyper-V oder `Virtualization.framework` und betreiben einen persistenten Hintergrund-Daemon in dieser VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI und das `z.gfire.dev/gvx/pkg/gvx` Go SDK) bietet eine **sichere Zero-Privilege-Alternative**. Entwickelt als Upstream-verfolgbarer Fork von Googles **gVisor** User-Space Linux Kernel (`Sentry`) und User-Space Network Stack (`netstack`) mit einem `< 5.0%` auditierten Diff gegenüber wöchentlichen Upstream Releases, führt `gvx` unmodifizierte `linux/amd64`- und `linux/arm64`-ELF64-Binaries sowie OCI-Containers direkt innerhalb **eines einzigen unprivilegierten, selbstgesperrten Host-Prozesses** unter Windows, macOS, Linux und Android aus.

> **Sicherheitsgarantie (Three-Ring Defense-in-Depth)**: `gvx` schwächt niemals die Sicherheitsgrenzen des Host-OS, installiert niemals Kernel-Treiber und erfordert auf dem Host niemals `root`, `sudo`, `--privileged` oder `CLONE_NEWUSER`. Bevor eine einzige Gastinstruktion ausgeführt wird, schottet `gvx` seinen eigenen Host-Prozess mithilfe von Windows Untrusted/Restricted Tokens und Job Objects, macOS Seatbelt (`deny default`) oder Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` ab. Alle Gast-Systemaufrufe, virtuellen `UID 0`-Privilegien, Mounts (`VFS2`) und Netzwerkstabellen (`netstack`) sind strikt innerhalb des speichersicheren Go `Sentry`-Kernels eingegrenzt.

| Runtime                    | Host-OS                                                            |        Cold Start | Memory Footprint | Admin oder `sudo` erforderlich | Background VM Daemon | Direkte OCI-Image-Ausführung |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :----------------------------- | :------------------- | :--------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | Nein                           | Nein                 | Ja                           |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (nur opt-in)  |     `~2 to 50 ms` |        `~31 MiB` | Nein                           | Nein                 | Ja                           |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | Ja (Ersteinrichtung)           | Ja                   | Erfordert Daemon             |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | Nein                           | Nein                 | Erfordert Disk Image         |

Unter Windows oder macOS wird kein Linux VM Kernel gebootet. Auf dem Host läuft kein Hintergrund-Daemon. Auf dem Host-OS sind weder `root`, `sudo`, User Namespaces (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP`-Treiber noch `CAP_NET_ADMIN`-Privilegien erforderlich. Innerhalb dieses unprivilegierten Prozesses führt `gvx` **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` und **Multi-Node High-Availability Kubernetes (`k3s` mit eingebettetem `etcd` und `Calico` CNI)** aus.

---

## Container-Lebenszyklus und Three-Ring Host Lockdown

Jede `gvx`-Sandbox wird in einem einzigen unprivilegierten Host-Prozess ausgeführt und erzwingt einen dreiphasigen Lebenszyklus: das Voraböffnen aller erforderlichen Host File Descriptors und Sockets, das Abschotten des Host-OS-Prozesses über `pkg/hostlockdown` und das Eintreten in die In-Process `Sentry`-Ausführungsschleife.

![gvx Container Lifecycle and Host Self-Lockdown](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Bevor die Kontrolle an die erste Gastinstruktion übergeben wird, öffnet `gvx` vorab seine zwischengespeicherten `.erofs`-Image-Layer-Deskriptoren, `.ext4`-Volume-File-Deskriptoren, das `/workspace` `*os.Root`-Handle, die Kontroll-/Checkpoint-Deskriptoren (`-S`, `-checkpoint-dir`) sowie die Host-Netzwerk-Sockets und ruft anschließend `hostlockdown.Apply()` auf:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Ruft `AdjustTokenPrivileges` mit `SE_PRIVILEGE_REMOVED` auf, um Privilegien direkt zu entfernen, startet gesperrte `winMountBroker`- und `winNetBroker`-Helper-Threads, bindet `NULL_SID` Restricted Thread Tokens über einen Background Sweeper, senkt das **primäre Token selbst auf Untrusted Integrity (`S-1-16-0`)**, weist den Prozess einem anonymen Job Object mit `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` und `JOB_OBJECT_UILIMIT_ALL` zu und aktiviert `DisallowWin32kSystemCalls = 1` über `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Pinnt `GOMAXPROCS`, setzt `RLIMIT_NPROC = 0` und wendet ein Seatbelt-Profil an, das mit `(version 1)(deny default)` beginnt und `process-fork`, `process-exec*`, ungebundene `file-*`-Öffnungen sowie unautorisierte Binds blockiert (wobei lediglich explizite Mount-Pfade sowie `localhost:*`-Binds bei aktiviertem `--auto-publish` oder `--dynamic-ports` zugelassen werden).
3. **Linux und Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Wendet ein auf gemountete Host-Pfade beschränktes **Landlock-Regelwerk (ABI v1–v5)** auf alle Threads an, setzt `PR_SET_NO_NEW_PRIVS` und installiert die Sentry BPF `seccomp`-Allowlist für alle Threads (`SECCOMP_FILTER_FLAG_TSYNC`) mit expliziten `EPERM`-Regeln für `execve`, `execveat`, `clone`, `openat` und `socket`. (Unter Android erkennt `pkg/hostlockdown` den `seccomp`-Filter von Zygote, überspringt Landlock und stützt sich auf Per-UID-SELinux-Domains.)

---

## Plattformübergreifende Syscall Interception und 4 KB Paging (`pkg/sentry/platform`)

Linux-ELF64-Binaries setzen für `mmap(MAP_FIXED)`-Segment-Mappings eine Speicher-Page-Granularität von 4 KB (`0x1000`) voraus. Windows `VirtualAlloc` und `MapViewOfFile3` erzwingen jedoch ein Alignment von 64 KB (`0x10000`), und Apple Silicon macOS (`darwin/arm64`), 16-KB-Linux-`arm64`-Kernels sowie Android 16 verwenden 16-KB-Host-Pages (`0x4000`). Darüber hinaus erfordert jedes Betriebssystem einen anderen Mechanismus zum Abfangen von Linux-`SYSCALL`- (`amd64`) und `SVC #0`- (`arm64`) Instruktionen, ohne eine Linux VM zu booten.

`gvx` löst beide Probleme über Execution Backends, die `pkg/sentry/platform.Context` implementieren (ausgewählt über `--backend=auto|whpx|hvf|systrap`, während `--platform linux/ARCH` die OCI-Image-Architektur festlegt):

![gvx Platform Syscall Interception and 4KB Paging Mechanics](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows Hardware Engine: `platform/whpx` (`WinHvPlatform.dll`)

Unter `windows/amd64` und `windows/arm64` erstellt `platform/whpx` (das `platform/hvcommon` mit `hvf` teilt) eine leichtgewichtige Hypervisor-Partition über `WHvCreatePartition`, ohne einen Gast-OS-Kernel zu booten:

- **64-KB-zu-4-KB-Paging-Entkoppler**: `whpx` registriert jede Arena von `pgalloc.MemoryFile` einmalig über `WHvMapGpaRange` bei der Partition. Nachfolgende `MapFile`- und `Unmap`-Aufrufe modifizieren ausschließlich die partitionsinternen Guest Page Tables und erzwingen trotz der 64-KB-Allokationsgranularität von Windows exakte 4-KB-`R/W/X`-Berechtigungen.
- **Zero-API-Registeraustausch über `CommPage`**:
  - Unter `amd64` tritt ein Gast-Ring-3-`SYSCALL` in einen partitionsinternen Ring-0-`MSR_LSTAR`-Stub (`stubgen_x86.go`) ein, der die Fast-Path-Syscall-GPRs (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) in eine geteilte 4-KB-`CommPage` schreibt und `HLT` ausführt, um `WHvRunVirtualProcessor` zu verlassen.
  - Unter `arm64` tritt ein Gast-EL0-`SVC #0` in EL1-Vektoren (`stubgen_a64.go`) ein, schreibt `X0..X8, SP_EL0, ELR_EL1, PSTATE` in die `CommPage` und lädt von der nicht hinterlegten GPA Null, um einen Memory Exit zurück zum Sentry auszulösen.

### 2. macOS Hardware Engine: `platform/hvf` (`Hypervisor.framework`)

Auf Apple Silicon (`darwin/arm64`; Intel Macs werden nicht unterstützt) führt `platform/hvf` Container-Threads innerhalb von `Hypervisor.framework`-vCPUs (`hv_vm_create`, `hv_vcpu_run`) aus:

- **Zweistufige 4-KB-über-16-KB-MMU-Übersetzung**: Stage-2 (`hv_vm_map`) bildet 1-GiB-Memory-File-Chunks einmalig mit einer Host-Page-Granularität von 16 KB und den Rechten `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC` in den Intermediate Physical Address (IPA)-Raum ab. Innerhalb der vCPU konfiguriert der EL1-`bluepill`-Stub (`bluepill_arm64.go`) `TCR_EL1.TG0 = 0b00` (4-KB-Granulat) in `TTBR0_EL1` und befüllt 4-KB-Stage-1-Page-Table-Einträge mit exakten `R-X`- oder `RW-`-Berechtigungen (`UXN=1`). Da die ARM64 MMU die Schnittmenge der Stage-1- und Stage-2-Berechtigungen erzwingt, löst die Hardware Permission Faults exakt an 4-KB-Grenzen aus.
- **Syscall Trap**: Gast-EL0-`SVC #0` trappt nach EL1 `VBAR_EL1`, schreibt die Register in die geteilte 4-KB-`CommPage` und führt `HVC #0` aus, um von `hv_vcpu_run` zum Go `Sentry`-Thread zurückzukehren.

### 3. Windows Opt-In User-Mode Engine: `platform/systrap` (`winsystrap`)

Wenn keine Hardware-Virtualisierung verfügbar ist (etwa in verschachtelten Cloud VMs), führt `winsystrap` **vertrauenswürdige** Gast-Workloads im User Mode unter `windows/amd64` und `windows/arm64` aus. Da Windows keinen zu Linux `seccomp` vergleichbaren Kernel Syscall Trap bereitstellt, schlägt `--backend=auto` sicher fehl (fail closed), wenn WHP nicht vorhanden ist, sofern man sich nicht explizit mit `--backend=systrap` oder `-allow-unconfined-systrap` dafür entscheidet:

- **Hardware-`CR3`- / `TTBR0_EL1`-Isolation**: Gast-Threads laufen in isolierten Stub-Subprozessen, die aus einer generierten 1-KB-Programmdatei (`stubimage_xplat.go`) gestartet und durch ein Low-Integrity-Token sowie ein Job Object eingeschränkt werden.
- **In-Place Binary Patching & `winSysmsg` IPC**: Unter `amd64` ersetzt der Patcher (`patcher_amd64_xplat.go`) 2-Byte-`syscall`-Instruktionen (`0f 05`) durch 5-Byte-`jmp rel32`-Sprünge (oder `CC 90`-Breakpoint-Traps, falls kein 5-Byte-Fenster verfügbar ist) in eine Fast-Path-Insel. Unter `arm64` wird `svc #0` mit einem `B`-Branch zu einem Insel-Slot gepatcht. Die Insel schreibt die Register in die geteilte `winSysmsg`-Page und synchronisiert sich mit dem Sentry über `WaitOnAddress` und `WakeByAddressSingle`, während ungepatchte Traps und Page Faults an einem Windows Debug Object (`WaitForDebugEventEx`) anhalten.

### 4. Linux und Android User-Mode Engine: `platform/systrap`

Unter `linux/amd64`, `linux/arm64` (sowohl 4-KiB- als auch 16-KiB-Host-Pages über `subblock_xplat.go`) und `android/arm64` (paketiert als `librungvx.so` innerhalb von `gvx-android.aar`) führt `systrap` Gast-Threads (`sysmsg`) aus, die Gast-Syscalls über `SECCOMP_RET_TRAP` (`SIGSYS`) abfangen und `syscall`-Stellen binär in ein Shared-Memory-Trampolin (`sysmsg`) patchen, das über `SYS_FUTEX` synchronisiert wird, während ein Stub-`syscallThread` (`syscall_thread.go`) Adressraumoperationen (`mmap`, `munmap`, `clone`) über `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`) ausführt. Läuft `gvx` innerhalb einer äußeren `gVisor`- (`runsc`) oder `rungvx`-Sandbox, in der der einzelne `SECCOMP_FILTER_FLAG_NEW_LISTENER`-Slot `EBUSY` zurückgibt, wechselt `gvx` den `syscallThread` automatisch auf eine Shared-Memory-Futex-Schleife (`_RUN_SYSCALL_LOOP`), wie in [Teil 3 dieser Reihe](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) ausführlich dargelegt wird.

---

## Wie `gvx` Gast-Linux-Systemaufrufe auf virtuelle Subsysteme und Host-Handles abbildet

Sobald eine Platform Engine eine Gast-`SYSCALL`- (`amd64`) oder `SVC #0`- (`arm64`) Instruktion abfängt und die Gastregister in die geteilte 4-KB-Page (`CommPage`, `sysmsg` oder `winSysmsg`) schreibt, kehrt die Kontrolle zur Go-`Sentry`-Task-Goroutine (`pkg/sentry/kernel/task_syscall.go`) zurück. Anstatt Linux-Systemaufrufe an den zugrunde liegenden Host-OS-Kernel weiterzuleiten, sichert `Task.doSyscall()` den ursprünglichen Registerzustand (`SyscallSaveOrig()`), wertet sämtliche gastinternen BPF-`seccomp`-Filter sowie `ptrace`-Stops aus und leitet die Systemaufrufnummer über `linux.AMD64` oder `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, rund 370 Linux-Systemaufrufe) in vier interne Domänen weiter:

![How gvx Maps Guest Linux Syscalls to Subsystems and Host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Syscall-Domäne                          | Repräsentative Gast-Linux-Syscalls                                                                                          | Internes `gvx`-Subsystem (`pkg/sentry`)                                                                                        | Host-OS-Grenzinteraktion (nach `hostlockdown`)                                                                                                                                             |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Prozess, Namespace, Mount & Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuelle Credentials, Futex-Tabelle und In-Memory-`VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Null Host-Syscalls** (100% In-Memory Go State; für das Host-OS vollständig unsichtbar)                                                                                                   |
| **B. Virtueller Speicher (`MM`)**       | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4-KB-VMA-Baum) & `pgalloc.MemoryFile`                                                                      | Bidirektionale 4-KB-Page-Table-Aktualisierungen über `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` oder Stub-`mmap`/`mprotect`                                                               |
| **C. Datei & Speicher (`VFS2`)**        | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` Mount-Table-Router (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | Bidirektionales `pread`/`pwrite` auf 1 gepinnten `.erofs`-FD oder 1 `.ext4`-FD, eingeschränkte relative Traversierungen auf `*os.Root` oder `gvx-ctrl/2` RPC                               |
| **D. Netzwerk & Netfilter**             | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-Space `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Sandbox-interner Verkehr nutzt **null Host-Syscalls**; externer Verkehr wird auf `net.Dial`/`net.Listen` (`-net=nat`, optional `--nat-policy-file` & Bandbreitenlimits) oder 1 UDP-Socket (`-net=wg`) abgebildet |

Gibt der Handler `(rval, ctrl, err)` zurück, konvertiert `Task.doSyscallInvoke()` jeden Fehler in einen negativen Linux-`errno` (`-ExtractErrno(err, sysno)`), schreibt den Rückgabewert in die geteilte Register-Page (`RAX` unter `amd64`, `X0` unter `arm64`) zurück und setzt die Gastausführung fort.

---

## Speicher (`VFS2`), Dual-Track-Networking (`netstack`) und Live-Steuerung

Sämtliche Datei- und Netzwerkoperationen des Gastes werden innerhalb des Go `Sentry` durch `VFS2`-Dateisysteme und zwei `pkg/netbackend`-Tracks bedient:

![gvx VFS2 Storage Engines and Dual-Track Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Storage Engine        | Mount-Rolle in `gvx`                                                     | Zugrunde liegende Host-Ressource          | Host-`openat`- / `NtCreateFile`-Aufrufe zur Laufzeit | Windows Defender (`WdFilter.sys`) Scans pro Datei |
| :-------------------- | :----------------------------------------------------------------------- | :---------------------------------------- | ---------------------------------------------------: | ------------------------------------------------: |
| **`fsimpl/erofs`**    | Schreibgeschützte OCI-Image-Lower-Layer                                  | Einzelne `<sha256>.erofs`-Datei pro Layer |                                                  `0` |                                               `0` |
| **`fsimpl/ext4lite`** | Benannte Volumes (`-v name:/path`), `-rootfs-volume`, `type=overlay`-Layer | Einzelne `<name>.ext4`-Datei pro Volume   |                                                  `0` |                                               `0` |
| **`fsimpl/hostfs`**   | Host Bind Mounts (`-workspace`, `-v /host:/guest`, Single-File-Mounts)   | Gepinntes `*os.Root`-Host-Handle          |               `O(depth)` pro ungecachetem Open       |                      `1` pro geschlossenem Handle |

### Warum `ext4lite` für Docker, Kubernetes und Package Manager entscheidend ist

Das Entpacken oder Schreiben von Zehntausenden Container-Dateien direkt auf Windows NTFS oder macOS APFS löst Antivirus-Minifilter-Scans (`WdFilter.sys`), Case-Sensitivity-Kollisionen und fehlende POSIX Extended Attributes aus.

`pkg/sentry/fsimpl/ext4lite` implementiert ein reines Go-`ext4`-Dateisystem innerhalb einer einzigen vorab geöffneten Host-Datei (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` unter Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` unter macOS oder `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` unter Linux und Android; überschreibbar mit `-volume-dir` oder `GVX_VOLUME_DIR`) mit:

- **4-KiB-Blöcken und dynamischen 16-MiB-Blockgruppen (`meta_bg`, bis zu 64 TiB)**: Wächst dynamisch ohne Sparse-File-Allokationsverzögerungen (`fallocate` unter Linux, `fcntl(F_PREALLOCATE)` unter macOS, `FileAllocationInfo` unter Windows), unterstützt `size=`-Wachstumsgrenzen und `ephemeral`-Scratch-Volumes, gibt freigegebene Lücken online frei (`FITRIM`) und verdichtet ungenutzte Endgruppen beim sauberen Unmount oder über `rungvx volume compact`.
- **JBD2 Ordered-Mode-Journal (Inode 8) und Shared Locks**: Atomare Transaktions-Commits mit CRC-32-Prüfsummen und Revoke Blocks, `fsckLite`-Wiederherstellung, `cgroup2` `io.stat`- / `/proc/diskstats`-Zählern sowie schreibgeschützten `LOCK_SH`-Locks, die Copy-on-Write-Volume-Branching (`--mount type=overlay,src=base,upper=branch,dst=/path`) und persistente Root-Dateisysteme (`-rootfs-volume`) ermöglichen.
- **`overlayfs`-Upper-Layer-Unterstützung**: Implementiert die Extended Attributes `trusted.overlay.*` und `security.capability`, Character-Device-Whiteouts (`0:0`), `d_type`-Verzeichniseintragsmeldungen sowie `RENAME_EXCHANGE`.

### Live-Steuerung (`gvx-ctrl/2`), Checkpoint/Restore und Erweiterungen

Aktuelle `gvx`-Releases erweitern das Single-Process-Modell um Lockdown-sichere Lebenszyklus-Werkzeuge:

- **Live-Steuerung (`gvx-ctrl/2`)**: Das Binden von `-S`/`--control-socket` (oder `--name NAME --control`) vor dem Lockdown ermöglicht `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, Live-`update` (Speicher, CPU-Quota, PIDs, LAN-Isolation, NAT-Bandbreite, Tunables), `port` / `port-forward`, `unix-forward`, `net-policy` und clientseitig bereitgestelltes `mount serve` (`fsimpl/rpcfs`), ohne die Host-Abschottung aufzuweichen.
- **Lockdown-sicheres Checkpoint & Restore**: Das Voraböffnen von `-checkpoint-dir` und `-S` erlaubt es `rungvx checkpoint`, den vollständigen Gast-Speicher, Task-Zustand, Mounts und Network Namespaces in ein vierteiliges Bundle (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) zu sichern und in einem neuen abgeschotteten Prozess über `rungvx restore` wiederaufzunehmen.
- **Sandbox Extension SPI (`ext/`-Submodul)**: Hält das zentrale `rungvx`-Binary in reinem Go (`CGO_ENABLED=0`) und erlaubt gleichzeitig Opt-in-Erweiterungen zur Kompilierzeit wie headless macOS GPU Rendering (`ext/cmd/rungvx`, gebaut mit `-tags ext_gpu`, mit Unterstützung für `-gpu=venus` und `-gpu=virgl` über `gvx-gpu-renderer`). Führen Sie `rungvx version -V` aus, um kompilierte Build-Optionen und Erweiterungen zu prüfen.
- **SDK-Speicher, Netzwerk und schlanke Release-Pakete (`v0.25`–`v0.27`)**: Unterstützt externe `hostfs`-Metadatenverzeichnisse (`WorkspaceMetaDir`, `Mount.MetaDir`), optionale eingegrenzte native Host-Symlinks (`--mount ...,symlinks=contained`), vom Einbetter bereitgestellte L3-Paketverbindungen (`NetModeLink` / `Config.LinkConn`), geteilte `LayerCache`-Instanzen mit persistentem `.erofs.id`-Verifizierungs-Caching sowie Release-Builds mit Eliminierung ungenutzter Methoden (`tools/slimlink`, wodurch die Archivgröße um 13%–14% reduziert wird).

---

## Praktische Workloads: Docker Engine, Kubernetes (`k3s` + `Calico`) und Go SDK

### Installation von `rungvx`: SLSA-attestierte vorgefertigte Releases oder `go install`

Sie können ein vorgefertigtes `rungvx`-Archiv für `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` oder `android/arm64` (`gvx-android.aar`) von [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) herunterladen (jeweils durch die SLSA-Release-Pipeline mit einem Sigstore-Provenance-Bundle und `SHA256SUMS` erstellt) oder direkt aus dem Quellcode mit Go `1.27.4+` (`go install`) installieren. Für eine grafische Oberfläche unter macOS oder Windows steht die von der Community gepflegte Anwendung [GVX Desktop](https://github.com/ironpark/gvx-desktop) zur Verfügung.

> **Hinweis zur CLI-Umbenennung**: Das eigenständige CLI-Binary und das Go-Entrypoint-Paket wurden in `v0.23` von `rungv` (`z.gfire.dev/gvx/cmd/rungv`) in `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) umbenannt.

```sh
# Option A: Das neueste vorgefertigte Release herunterladen (erkennt OS/Arch automatisch; verifiziert SHA-256)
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

# Optional: SLSA-Provenance verifizieren, falls die GitHub CLI (gh) installiert ist
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Option B: Direkte Installation über Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Unter macOS (`darwin/arm64`) ist das vorgefertigte Release-Archiv bereits mit dem Entitlement `com.apple.security.hypervisor` signiert (`xattr -d com.apple.quarantine ./rungvx` entfernt die Browser-Quarantäne). Wenn Sie unter macOS lokal mit `go install` oder `go build` bauen, signieren Sie das Binary mit `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Ausführung einer unprivilegierten Docker Engine (`docker:dind`)

Gemäß [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) können Sie einen unmodifizierten `docker:dind`-Container innerhalb von `rungvx` unter Windows, macOS oder Linux ausführen und ihn über Ihre Host-`docker`-CLI steuern:

```sh
# 1. Host-Verzeichnis für den weitergeleiteten Unix-Socket erstellen
mkdir -p ~/.gvx

# 2. docker:dind in einer gvx-Sandbox mit einem ext4lite-Volume starten
#    --auto-publish bindet `docker run -p` / Compose-Ports automatisch auf 127.0.0.1
#    (oder --auto-publish durch statisches `-p 127.0.0.1:9000-9019:9000-9019` ersetzen)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Richten Sie in einem zweiten Terminal Ihre Host-`docker`-CLI auf den Sandbox-Socket aus (fügen Sie `--host-ca-certs` zu `rungvx run` hinzu, wenn Sie hinter einem TLS-inspizierenden Unternehmens-Proxy arbeiten):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ausgabe: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Ausführung von Kubernetes (`k3s` + `Calico`) in unprivilegierten Sandboxes

Gemäß [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md) erreicht ein unmodifiziertes `rancher/k3s`-Image innerhalb eines einzigen `rungvx`-Prozesses den Zustand `Ready`, da `gvx` `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM Killer, `cpu.max` Bandbreitendrosselung, `pids.max` und `io.stat`), `/proc/diskstats`, `wireguard`- und `vxlan`-Netlink-Geräte, `ipset` sowie `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`) implementiert:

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

Sie können zudem mehrere `gvx`-Nodes über WireGuard (`flannel-backend=wireguard-native` oder ein `wg0`-Mesh) mit eingebetteter `etcd`-Hochverfügbarkeit verbinden oder **Calico** (`calico-vxlan.yaml` mit `FELIX_IPTABLESBACKEND=Legacy`) ausführen, um Kubernetes-`NetworkPolicy` vollständig im User Space durchzusetzen.

### 3. Einbettung von Linux-Containers in Go über `z.gfire.dev/gvx/pkg/gvx`

Go-Anwendungen können Linux-Containers direkt ohne externen Container-Daemon einbetten:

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

## Weiterführende Lektüre in dieser Reihe

1. **[gvx: Ausführung von Linux-Containers, Docker und Kubernetes in einem einzigen unprivilegierten Prozess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (dieser Beitrag)
2. **[Ausführung von Docker, docker build und docker compose ohne Root oder User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Wie man `docker:dind` in abgeschotteten Sandboxes startet, in denen `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` und `/dev/fuse` blockiert sind.
3. **[Ausführung von Docker-in-Docker innerhalb von gVisor und verschachtelten Sandboxes mit gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Warum `apt-get install docker.io` und verschachteltes `runsc` innerhalb von `gVisor` an fünf Kernel-Barrieren scheitern und wie `gvx` verschachteltes `docker:dind` mithilfe einer Shared-Memory-Futex-Schleife ausführt.
4. **[Schnelle isolierte Docker-Umgebungen für AI Agent RL Rollouts mit gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalierung von `SWE-bench` und Agent Reinforcement Learning Rollouts mit Hunderten parallelen unprivilegierten `docker:dind`-Instanzen und Copy-on-Write-`.ext4`-Volume-Resets im Bereich von 100 Millisekunden.
