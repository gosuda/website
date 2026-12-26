---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: esecuzione di Linux Containers, Docker e Kubernetes in un unico processo non privilegiato'
description: Panoramica tecnica di gvx (CLI rungvx e Go SDK), un runtime di container cross-platform e rafforzato dal punto di vista della sicurezza, costruito sul kernel user-space gVisor, che esegue in sicurezza container Linux, Docker-in-Docker e cluster Kubernetes ad alta disponibilità multi-nodo in un singolo processo non privilegiato su Windows, macOS, Linux e Android.
language: it
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introduzione: Container con indurimento di sicurezza senza root né daemon dell'host

Eseguire container Linux, `docker build` o Kubernetes su una macchina di sviluppo, un runner CI o un nodo cloud multi-tenant impone di solito un compromesso di sicurezza poco confortevole:

- Su **Linux**, i runtime OCI standard (`runc`, `crun`, `runsc`) richiedono privilegi `root`, l'esposizione di `/var/run/docker.sock` dell'host, `--privileged` (`CAP_SYS_ADMIN`) oppure user namespace (`unshare(CLONE_NEWUSER)`), che ampliano la superficie d'attacco del kernel dell'host.
- Su **Windows** e **macOS**, i motori di container (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) avviano un intero kernel Linux in una macchina virtuale tramite WSL2, Hyper-V o `Virtualization.framework` ed eseguono un daemon persistente in background all'interno di tale VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx` e SDK Go `z.gfire.dev/gvx/pkg/gvx`) fornisce un'**alternativa sicura e a privilegi zero**. Realizzato come fork di Google **gVisor**, tracciabile rispetto a monte, del kernel Linux in user space (`Sentry`) e dello stack di rete in user space (`netstack`), con una differenza `< 5.0%` sottoposta a verifica rispetto alle release settimanali di upstream, `gvx` esegue direttamente binari ELF64 `linux/amd64` e `linux/arm64` non modificati e container OCI all'interno di **un unico processo host non privilegiato e auto-bloccato** su Windows, macOS, Linux e Android.

> **Garanzia di sicurezza (difesa in profondità a tre anelli)**: `gvx` non indebolisce mai i confini di sicurezza del sistema operativo host, non installa mai driver del kernel e non richiede mai `root`, `sudo`, `--privileged` sull'host o `CLONE_NEWUSER`. Prima di eseguire una singola istruzione guest, `gvx` blocca il proprio processo host tramite Untrusted/Restricted Token e Job Object di Windows, Seatbelt di macOS (`deny default`) oppure Landlock + `PR_SET_NO_NEW_PRIVS` + filtro BPF `seccomp` di Linux. Tutte le system call guest, i privilegi virtuali `UID 0`, i mount (`VFS2`) e le tabelle di rete (`netstack`) sono rigorosamente confinati all'interno del kernel `Sentry` in Go, sicuro dal punto di vista della memoria.

| Runtime                    | Sistema operativo host                                             |        Avvio a freddo | Impronta di memoria | Richiede amministratore o `sudo` | Daemon VM in background | Esecuzione diretta di immagini OCI |
| :------------------------- | :----------------------------------------------------------------- | --------------------: | ------------------: | :------------------------------- | :---------------------- | :--------------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) e macOS (`arm64`)                       |      `~12 a 20 ms`    |        `~30 MiB`    | No                               | No                      | Sì                                 |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (solo opt-in) |       `~2 a 50 ms`    |        `~31 MiB`    | No                               | No                      | Sì                                 |
| **WSL2 / Docker Desktop**  | Windows e macOS                                                    |    `800 a 2500 ms`    |      `> 512 MiB`    | Sì (configurazione iniziale)     | Sì                      | Richiede daemon                    |
| **QEMU (sistema completo)** | Windows e macOS                                                   |   `1500 a 4000 ms`    |      `> 256 MiB`    | No                               | No                      | Richiede immagine disco            |

Su Windows o macOS non viene avviato alcun kernel Linux di macchina virtuale. Sull'host non viene eseguito alcun daemon in background. Sul sistema operativo host non sono richiesti `root`, `sudo`, user namespace (`CLONE_NEWUSER`), `mount(2)`, driver `TUN`/`TAP` o privilegi `CAP_NET_ADMIN`. All'interno di questo processo non privilegiato, `gvx` esegue **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` e **Kubernetes multi-nodo ad alta disponibilità (`k3s` con `etcd` integrato e CNI `Calico`)**.

---

## Ciclo di vita del container e blocco dell'host a tre anelli

Ogni sandbox `gvx` viene eseguita all'interno di un unico processo host non privilegiato e applica un ciclo di vita in tre fasi: pre-apertura di tutti i descrittori di file e i socket dell'host necessari, blocco del processo del sistema operativo host tramite `pkg/hostlockdown` e ingresso nel ciclo di esecuzione `Sentry` interno al processo.

![Ciclo di vita del container gvx e auto-blocco dell'host](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Prima di cedere il controllo alla prima istruzione guest, `gvx` pre-apre i descrittori dei layer immagine `.erofs` in cache, i descrittori dei file volume `.ext4`, l'handle `*os.Root` di `/workspace`, i descrittori di controllo e checkpoint (`-S`, `-checkpoint-dir`) e i socket di rete dell'host, quindi invoca `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: chiama `AdjustTokenPrivileges` con `SE_PRIVILEGE_REMOVED` per rimuovere i privilegi sul posto, avvia i thread helper bloccati `winMountBroker` e `winNetBroker`, associa token di thread ristretti `NULL_SID` tramite un sweeper in background, abbassa il **token primario stesso** al livello di integrità Untrusted (`S-1-16-0`), assegna il processo a un Job Object anonimo con `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` e `JOB_OBJECT_UILIMIT_ALL`, e abilita `DisallowWin32kSystemCalls = 1` tramite `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: fissa `GOMAXPROCS`, imposta `RLIMIT_NPROC = 0` e applica un profilo Seatbelt che parte da `(version 1)(deny default)` e blocca `process-fork`, `process-exec*`, le aperture `file-*` non vincolate e i bind non autorizzati (consentendo solo i percorsi di mount espliciti, più i bind `localhost:*` quando sono attivi `--auto-publish` o `--dynamic-ports`).
3. **Linux e Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: applica un ruleset **Landlock (ABI v1–v5)** limitato ai percorsi host montati su tutti i thread, imposta `PR_SET_NO_NEW_PRIVS` e installa la allowlist BPF `seccomp` di Sentry su tutti i thread (`SECCOMP_FILTER_FLAG_TSYNC`), con regole `EPERM` esplicite per `execve`, `execveat`, `clone`, `openat` e `socket`. (Su Android, `pkg/hostlockdown` rileva il filtro `seccomp` di Zygote, salta Landlock e si affida ai domini SELinux per UID.)

---

## Intercettazione delle system call multipiattaforma e paginazione a 4 KB (`pkg/sentry/platform`)

I binari ELF64 di Linux presuppongono una granularità delle pagine di memoria di 4 KB (`0x1000`) per i mapping dei segmenti `mmap(MAP_FIXED)`. Tuttavia, `VirtualAlloc` e `MapViewOfFile3` di Windows impongono un allineamento a 64 KB (`0x10000`), mentre macOS su Apple Silicon (`darwin/arm64`), i kernel Linux `arm64` con pagine a 16 KB e Android 16 usano pagine host da 16 KB (`0x4000`). Inoltre, ogni sistema operativo richiede un meccanismo diverso per intercettare le istruzioni Linux `SYSCALL` (`amd64`) e `SVC #0` (`arm64`) senza avviare una VM Linux.

`gvx` risolve entrambi i problemi nei backend di esecuzione che implementano `pkg/sentry/platform.Context` (selezionati tramite `--backend=auto|whpx|hvf|systrap`, mentre `--platform linux/ARCH` seleziona l'architettura dell'immagine OCI):

![Intercettazione delle syscall della piattaforma gvx e meccanismi di paginazione a 4KB](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Motore hardware Windows: `platform/whpx` (`WinHvPlatform.dll`)

Su `windows/amd64` e `windows/arm64`, `platform/whpx` (che condivide `platform/hvcommon` con `hvf`) crea una partizione hypervisor leggera tramite `WHvCreatePartition` senza avviare il kernel di un sistema operativo guest:

- **Disaccoppiatore di paginazione da 64 KB a 4 KB**: `whpx` registra ogni arena di `pgalloc.MemoryFile` nella partizione una sola volta tramite `WHvMapGpaRange`. Le successive chiamate `MapFile` e `Unmap` modificano soltanto le tabelle delle pagine guest interne alla partizione, applicando permessi `R/W/X` esatti a 4 KB nonostante la granularità di allocazione da 64 KB di Windows.
- **Scambio di registri senza API tramite `CommPage`**:
  - Su `amd64`, un `SYSCALL` guest in Ring-3 entra in uno stub `MSR_LSTAR` in Ring-0 interno alla partizione (`stubgen_x86.go`), che riversa i GPR delle syscall a percorso rapido (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) in una `CommPage` condivisa da 4 KB ed esegue `HLT` per uscire da `WHvRunVirtualProcessor`.
  - Su `arm64`, un `SVC #0` guest in EL0 entra nei vettori EL1 (`stubgen_a64.go`), riversa `X0..X8, SP_EL0, ELR_EL1, PSTATE` nella `CommPage` e carica dal GPA zero non associato per innescare un'uscita di memoria verso Sentry.

### 2. Motore hardware macOS: `platform/hvf` (`Hypervisor.framework`)

Su Apple Silicon (`darwin/arm64`; i Mac Intel non sono supportati), `platform/hvf` esegue i thread dei container all'interno dei vCPU di `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Traduzione MMU a due stadi, 4 KB su 16 KB**: lo Stage-2 (`hv_vm_map`) mappa blocchi da 1 GiB del memory-file nello spazio degli indirizzi fisici intermedi (IPA) una sola volta, con granularità di pagina host da 16 KB, usando `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. All'interno del vCPU, lo stub EL1 `bluepill` (`bluepill_arm64.go`) configura `TCR_EL1.TG0 = 0b00` (granule da 4 KB) in `TTBR0_EL1` e popola le voci delle tabelle di pagina Stage-1 da 4 KB con permessi esatti `R-X` o `RW-` (`UXN=1`). Poiché la MMU ARM64 applica l'intersezione dei permessi Stage-1 e Stage-2, l'hardware intercetta le violazioni di permesso esattamente ai confini di 4 KB.
- **Intercettazione delle syscall**: il `SVC #0` guest in EL0 passa a `VBAR_EL1` di EL1, riversa i registri nella `CommPage` condivisa da 4 KB ed esegue `HVC #0` per restituire il controllo da `hv_vcpu_run` al thread Go di Sentry.

### 3. Motore Windows user-mode opt-in: `platform/systrap` (`winsystrap`)

Quando la virtualizzazione hardware non è disponibile (ad esempio all'interno di VM cloud annidate), `winsystrap` esegue carichi guest **attendibili** in user mode su `windows/amd64` e `windows/arm64`. Poiché Windows non offre un'intercettazione delle syscall a livello kernel paragonabile a `seccomp` di Linux, `--backend=auto` fallisce in modo sicuro quando WHP è assente, a meno che non si scelga esplicitamente `--backend=systrap` o `-allow-unconfined-systrap`:

- **Isolamento hardware tramite `CR3` / `TTBR0_EL1`**: i thread guest vengono eseguiti in sottoprocessi stub isolati, avviati da un eseguibile generato da 1 KB (`stubimage_xplat.go`) confinato da un token a Bassa Integrità e da un Job Object.
- **Patching binario sul posto e IPC `winSysmsg`**: su `amd64`, il patcher (`patcher_amd64_xplat.go`) sostituisce le istruzioni `syscall` (`0f 05`) di 2 byte con salti `jmp rel32` di 5 byte (oppure trap di breakpoint `CC 90` quando non è disponibile una finestra di 5 byte) verso un'isola a percorso rapido. Su `arm64`, `svc #0` viene sostituito con un ramo `B` verso uno slot dell'isola. L'isola riversa i registri nella pagina condivisa `winSysmsg` e si sincronizza con Sentry tramite `WaitOnAddress` e `WakeByAddressSingle`, mentre le trap non patchate e i page fault si fermano su un Windows Debug Object (`WaitForDebugEventEx`).

### 4. Motore user-mode Linux e Android: `platform/systrap`

Su `linux/amd64`, `linux/arm64` (sia con pagine host da 4 KiB sia da 16 KiB, tramite `subblock_xplat.go`) e `android/arm64` (confezionato come `librungvx.so` all'interno di `gvx-android.aar`), `systrap` esegue thread guest (`sysmsg`) che intercettano le syscall guest tramite `SECCOMP_RET_TRAP` (`SIGSYS`) e applicano patch binarie ai siti `syscall` verso un trampolino a memoria condivisa (`sysmsg`) sincronizzato tramite `SYS_FUTEX`. Un thread stub `syscallThread` (`syscall_thread.go`) esegue invece le operazioni sullo spazio degli indirizzi (`mmap`, `munmap`, `clone`) tramite `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Quando `gvx` viene eseguito all'interno di un `gVisor` esterno (`runsc`) o di una sandbox `rungvx` in cui l'unico slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` restituisce `EBUSY`, `gvx` passa automaticamente `syscallThread` a un ciclo futex su memoria condivisa (`_RUN_SYSCALL_LOOP`), come descritto in [Parte 3 di questa serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Come `gvx` associa le system call Linux guest ai sottosistemi virtuali e agli handle dell'host

Una volta che un motore di piattaforma intercetta un'istruzione guest `SYSCALL` (`amd64`) o `SVC #0` (`arm64`) e scrive i registri guest nella pagina condivisa da 4 KB (`CommPage`, `sysmsg` o `winSysmsg`), il controllo ritorna alla goroutine task Go di `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Anziché inoltrare le system call Linux al kernel del sistema operativo host sottostante, `Task.doSyscall()` salva lo stato originale dei registri (`SyscallSaveOrig()`), valuta gli eventuali filtri BPF `seccomp` interni al guest e le fermate `ptrace`, e smista il numero della system call tramite `linux.AMD64` o `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, che copre circa 370 system call Linux) in quattro domini interni:

![Come gvx associa le syscall Linux guest ai sottosistemi e al sistema operativo host](/assets/images/gvx/gvx-syscall-mapping.png)

| Dominio di syscall                      | Syscall Linux guest rappresentative                                                                                         | Sottosistema interno di `gvx` (`pkg/sentry`)                                                                                   | Interazione con il confine del sistema operativo host (dopo `hostlockdown`)                                                                                                                                  |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Processi, namespace, mount e sincronizzazione** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, credenziali virtuali, tabella dei futex e `VFS2` in memoria (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Zero syscall host** (100% stato Go in memoria; completamente invisibile al sistema operativo host)                                                                                                         |
| **B. Memoria virtuale (`MM`)**          | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (albero VMA a 4 KB) e `pgalloc.MemoryFile`                                                                  | Aggiornamenti bidirezionali delle tabelle di pagina a 4 KB tramite `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, oppure `mmap`/`mprotect` dello stub                                                        |
| **C. File e archiviazione (`VFS2`)**    | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Router della tabella dei mount `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)      | `pread`/`pwrite` bidirezionali su 1 FD `.erofs` fissato o 1 FD `.ext4`, attraversamenti relativi limitati su `*os.Root`, oppure RPC `gvx-ctrl/2`                                                             |
| **D. Rete e Netfilter**                 | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` in user space (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                   | Il traffico interno alla sandbox usa **zero syscall host**; il traffico esterno viene mappato su `net.Dial`/`net.Listen` (`-net=nat`, con `--nat-policy-file` e limiti di banda opzionali) oppure su 1 socket UDP (`-net=wg`) |

Quando il gestore restituisce `(rval, ctrl, err)`, `Task.doSyscallInvoke()` converte qualsiasi errore in un `errno` Linux negativo (`-ExtractErrno(err, sysno)`), riscrive il valore di ritorno nella pagina condivisa dei registri (`RAX` su `amd64`, `X0` su `arm64`) e riprende l'esecuzione guest.

---

## Archiviazione (`VFS2`), rete a doppio binario (`netstack`) e controllo live

Tutte le operazioni guest su file e rete vengono gestite all'interno di Go `Sentry` tramite file system `VFS2` e due tracce `pkg/netbackend`:

![Motori di archiviazione VFS2 di gvx e netstack a doppio binario](/assets/images/gvx/gvx-storage-netstack.png)

| Motore di archiviazione | Ruolo di mount in `gvx`                                                     | Risorsa host di supporto                | Chiamate host `openat` / `NtCreateFile` a runtime | Scansioni per file di Windows Defender (`WdFilter.sys`) |
| :---------------------- | :-------------------------------------------------------------------------- | :-------------------------------------- | ------------------------------------------------: | ------------------------------------------------------: |
| **`fsimpl/erofs`**      | Layer inferiori in sola lettura delle immagini OCI                          | Singolo file `<sha256>.erofs` per layer |                                              `0`  |                                                     `0` |
| **`fsimpl/ext4lite`**   | Volumi denominati (`-v name:/path`), `-rootfs-volume`, layer `type=overlay` | Singolo file `<name>.ext4` per volume   |                                              `0`  |                                                     `0` |
| **`fsimpl/hostfs`**     | Bind mount dell'host (`-workspace`, `-v /host:/guest`, mount di singoli file) | Handle host `*os.Root` fissato          |                             `O(profondità)` per apertura non in cache |                                  `1` per chiusura di file host |

### Perché `ext4lite` è importante per Docker, Kubernetes e gestori di pacchetti

Estrarre o scrivere decine di migliaia di file di container direttamente su NTFS di Windows o APFS di macOS attiva le scansioni dell'antivirus (minifilter `WdFilter.sys`), collisioni di sensibilità alle maiuscole e minuscole e attributi estesi POSIX mancanti.

`pkg/sentry/fsimpl/ext4lite` implementa un file system `ext4` in puro Go all'interno di un unico file host pre-aperto (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` su Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` su macOS, oppure `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` su Linux e Android; sovrascrivibile con `-volume-dir` o `GVX_VOLUME_DIR`), con:

- **Blocchi da 4 KiB e gruppi di blocchi dinamici da 16 MiB (`meta_bg`, fino a 64 TiB)**: cresce dinamicamente senza stalli di allocazione dei file sparsi (`fallocate` su Linux, `fcntl(F_PREALLOCATE)` su macOS, `FileAllocationInfo` su Windows), supporta limiti di crescita `size=` e volumi temporanei `ephemeral`, libera online le aree non utilizzate (`FITRIM`) e compatta i gruppi finali inutilizzati allo smontaggio pulito o tramite `rungvx volume compact`.
- **Journal JBD2 in modalità ordered (inode 8) e lock condivisi**: commit transazionali atomici con checksum CRC-32 e blocchi di revoca, recupero `fsckLite`, contatori `io.stat` di `cgroup2` e `/proc/diskstats`, e lock di sola lettura `LOCK_SH` che abilitano la diramazione dei volumi copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`) oltre ai file system root persistenti (`-rootfs-volume`).
- **Supporto allo strato superiore di `overlayfs`**: implementa gli attributi estesi `trusted.overlay.*` e `security.capability`, i whiteout dei dispositivi a caratteri (`0:0`), la segnalazione di `d_type` nelle voci di directory e `RENAME_EXCHANGE`.

### Controllo live (`gvx-ctrl/2`), checkpoint/ripristino ed estensioni

Le release recenti di `gvx` estendono il modello a processo singolo con strumenti di gestione del ciclo di vita compatibili con il blocco:

- **Controllo live (`gvx-ctrl/2`)**: l'associazione di `-S`/`--control-socket` (oppure `--name NAME --control`) prima del blocco abilita `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` a caldo (memoria, quota CPU, PID, isolamento LAN, banda NAT, parametri regolabili), `port` / `port-forward`, `unix-forward`, `net-policy` e `mount serve` servito dal client (`fsimpl/rpcfs`), senza indebolire il confinamento dell'host.
- **Checkpoint e ripristino compatibili con il blocco**: pre-aprire `-checkpoint-dir` e `-S` consente a `rungvx checkpoint` di salvare in uno snapshot l'intera memoria guest, lo stato dei task, i mount e i namespace di rete in un bundle di 4 file (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) e di riprenderlo in un nuovo processo bloccato tramite `rungvx restore`.
- **SPI di estensione della sandbox (sottomodulo `ext/`)**: mantiene il binario core `rungvx` in puro Go (`CGO_ENABLED=0`) consentendo estensioni opt-in in fase di compilazione, come il rendering GPU headless su macOS (`ext/cmd/rungvx` compilato con `-tags ext_gpu`, che supporta `-gpu=venus` e `-gpu=virgl` tramite `gvx-gpu-renderer`). Eseguire `rungvx version -V` per ispezionare le opzioni di build e le estensioni compilate.
- **Archiviazione SDK, rete e packaging di release leggere (`v0.25`–`v0.27`)**: supporta directory di metadati `hostfs` esterne (`WorkspaceMetaDir`, `Mount.MetaDir`), symlink nativi dell'host contenuti opt-in (`--mount ...,symlinks=contained`), collegamenti di pacchetti L3 forniti dall'embedder (`NetModeLink` / `Config.LinkConn`), istanze condivise di `LayerCache` con cache persistente di verifica `.erofs.id`, e build di release senza metodi morti (`tools/slimlink`, che riduce la dimensione dell'archivio del 13%–14%).

---

## Carichi di lavoro pratici: Docker Engine, Kubernetes (`k3s` + `Calico`) e SDK Go

### Installazione di `rungvx`: release precompilate con attestazione SLSA o `go install`

È possibile scaricare un archivio `rungvx` precompilato per `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` o `android/arm64` (`gvx-android.aar`) dalle [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (ognuna compilata dalla pipeline di release SLSA con un bundle di provenienza Sigstore e `SHA256SUMS`), oppure installarlo direttamente dai sorgenti con Go `1.27.4+` (`go install`). Per un'interfaccia grafica su macOS o Windows, consultare l'applicazione mantenuta dalla comunità [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Nota sulla rinomina della CLI**: il binario CLI autonomo e il package di ingresso Go sono stati rinominati da `rungv` (`z.gfire.dev/gvx/cmd/rungv`) a `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) nella `v0.23`.

```sh
# Opzione A: scaricare l'ultima release precompilata (rileva automaticamente OS/architettura; verifica SHA-256)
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

# Facoltativo: verificare la provenienza SLSA se GitHub CLI (gh) è installato
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opzione B: installare direttamente tramite Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Su macOS (`darwin/arm64`), l'archivio di release precompilato è già firmato con il diritto `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` rimuove la quarantena del browser). Se si compila localmente con `go install` o `go build` su macOS, firmare il binario con `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Esecuzione di un Docker Engine non privilegiato (`docker:dind`)

Seguendo [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), è possibile eseguire un container `docker:dind` non modificato all'interno di `rungvx` su Windows, macOS o Linux e controllarlo con la CLI `docker` dell'host:

```sh
# 1. Creare la directory dell'host per il socket Unix inoltrato
mkdir -p ~/.gvx

# 2. Avviare docker:dind all'interno di una sandbox gvx con un volume ext4lite
#    --auto-publish associa automaticamente `docker run -p` / le porte di Compose su 127.0.0.1
#    (oppure sostituire --auto-publish con `-p 127.0.0.1:9000-9019:9000-9019` statico)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

In un secondo terminale, indirizzare la CLI `docker` dell'host verso il socket della sandbox (aggiungere `--host-ca-certs` a `rungvx run` quando si opera dietro un proxy aziendale che ispeziona il TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Output: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Esecuzione di Kubernetes (`k3s` + `Calico`) in sandbox non privilegiate

Seguendo [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), poiché `gvx` implementa `/dev/kmsg`, `cgroup` v2 (OOM killer tramite `memory.max`, throttling della banda CPU tramite `cpu.max`, `pids.max` e `io.stat`), `/proc/diskstats`, i dispositivi netlink `wireguard` e `vxlan`, `ipset` e `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), un'immagine `rancher/k3s` non modificata raggiunge lo stato `Ready` all'interno di un unico processo `rungvx`:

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

È inoltre possibile collegare più nodi `gvx` tramite WireGuard (`flannel-backend=wireguard-native` oppure una mesh `wg0`) con `etcd` integrato in alta disponibilità, oppure eseguire **Calico** (`calico-vxlan.yaml` con `FELIX_IPTABLESBACKEND=Legacy`) per applicare le `NetworkPolicy` di Kubernetes interamente nello user space.

### 3. Integrazione di container Linux in Go tramite `z.gfire.dev/gvx/pkg/gvx`

Le applicazioni Go possono integrare direttamente container Linux senza un daemon di container esterno:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"z.gfire.dev/gvx/pkg/gvx"
)

func main() {
	// Crea il contesto di base per la sandbox
	ctx := context.Background()
	// Inizializza la sandbox con piattaforma automatica, modalità NAT e immagine OCI alpine/git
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
	// Chiude la sandbox al termine della funzione
	defer sb.Close()

	// Esegue la sandbox e recupera il codice di uscita
	exitCode, err := sb.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run sandbox: %v\n", err)
		os.Exit(1)
	}
	os.Exit(exitCode)
}
```

---

## Letture consigliate in questa serie

1. **[gvx: eseguire container Linux, Docker e Kubernetes in un unico processo non privilegiato](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (questo articolo)
2. **[Eseguire Docker, docker build e docker compose senza root né user namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: come avviare `docker:dind` in sandbox bloccate in cui `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` sono bloccati.
3. **[Eseguire Docker-in-Docker all'interno di gVisor e di sandbox annidate con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: perché `apt-get install docker.io` e `runsc` annidato falliscono all'interno di `gVisor` attraverso cinque barriere del kernel, e come `gvx` esegue `docker:dind` annidato tramite un ciclo futex su memoria condivisa.
4. **[Ambienti Docker isolati e veloci per i rollout RL degli agenti AI con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: come scalare `SWE-bench` e i rollout di reinforcement learning degli agenti con centinaia di istanze `docker:dind` parallele non privilegiate e ripristini di volumi `.ext4` copy-on-write in 100 millisecondi.
