---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx : Exécution de Linux containers, de Docker et de Kubernetes dans un unique processus sans privilèges'
description: Présentation technique de gvx (CLI rungvx et Go SDK), un container runtime multiplateforme à sécurité renforcée, fondé sur le user-space kernel gVisor, qui exécute de manière sécurisée des Linux containers, Docker-in-Docker et du Kubernetes HA multi-node dans un seul processus sans privilèges sur Windows, macOS, Linux et Android.
language: fr
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introduction : Containers à sécurité renforcée sans root ni host daemons

L'exécution de Linux containers, de `docker build` ou de Kubernetes sur une machine de développement, un CI runner ou un nœud cloud multi-tenant impose généralement un compromis de sécurité inconfortable :

- Sur **Linux**, les OCI runtimes standard (`runc`, `crun`, `runsc`) requièrent soit des privilèges `root`, soit l'exposition du socket hôte `/var/run/docker.sock`, soit `--privileged` (`CAP_SYS_ADMIN`), soit des user namespaces (`unshare(CLONE_NEWUSER)`) qui élargissent la surface d'attaque du host kernel.
- Sur **Windows** et **macOS**, les container engines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) amorcent un kernel complet de machine virtuelle Linux dans WSL2, Hyper-V ou `Virtualization.framework` et exécutent un daemon persistant en arrière-plan à l'intérieur de cette VM.

**[gvx](https://github.com/gfire-sigs/gvx)** (la CLI `rungvx` et le Go SDK `z.gfire.dev/gvx/pkg/gvx`) offre une **alternative sécurisée et dépourvue de privilèges**. Conçu comme un fork capable de suivre les mises à jour upstream du user-space Linux kernel **gVisor** de Google (`Sentry`) et de son user-space network stack (`netstack`), avec un diff audité `< 5.0%` par rapport aux versions upstream hebdomadaires, `gvx` exécute des binaires ELF64 `linux/amd64` et `linux/arm64` non modifiés ainsi que des OCI containers directement au sein d'**un unique processus hôte sans privilèges et auto-confiné** sur Windows, macOS, Linux et Android.

> **Garantie de sécurité (défense en profondeur à trois anneaux)** : `gvx` n'affaiblit jamais les frontières de sécurité de l'OS hôte, n'installe jamais de kernel drivers et ne requiert jamais `root`, `sudo`, `--privileged` sur l'hôte ni `CLONE_NEWUSER`. Avant d'exécuter une seule instruction guest, `gvx` verrouille son propre processus hôte à l'aide de Windows Untrusted/Restricted Tokens et de Job Objects, de macOS Seatbelt (`deny default`), ou de Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. L'ensemble des guest system calls, des privilèges virtuels `UID 0`, des mounts (`VFS2`) et des tables réseau (`netstack`) sont strictement confinés à l'intérieur du kernel Go `Sentry` à mémoire sécurisée.

| Runtime                    | Host OS                                                            |        Cold Start | Memory Footprint | Admin ou `sudo` requis | Background VM Daemon | Exécution directe d'image OCI |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :--------------------- | :------------------- | :---------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | Non                    | Non                  | Oui                           |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-in only) |     `~2 to 50 ms` |        `~31 MiB` | Non                    | Non                  | Oui                           |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | Oui (configuration initiale) | Oui                  | Requiert un daemon            |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | Non                    | Non                  | Requiert une disk image       |

Aucun kernel de VM Linux n'est amorcé sur Windows ou macOS. Aucun background daemon ne s'exécute sur l'hôte. Aucun privilège `root`, `sudo`, user namespace (`CLONE_NEWUSER`), `mount(2)`, driver `TUN`/`TAP` ou `CAP_NET_ADMIN` n'est requis sur l'OS hôte. Au sein de ce processus sans privilèges, `gvx` exécute **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` et un **multi-node High-Availability Kubernetes (`k3s` avec `etcd` embarqué et `Calico` CNI)**.

---

## Cycle de vie du container et auto-confinement hôte à trois anneaux

Chaque sandbox `gvx` s'exécute au sein d'un unique processus hôte sans privilèges et impose un cycle de vie en trois phases : la pré-ouverture de tous les file descriptors et sockets hôtes nécessaires, le verrouillage du processus de l'OS hôte via `pkg/hostlockdown`, et l'entrée dans la boucle d'exécution `Sentry` in-process.

![Cycle de vie du container gvx et auto-confinement de l'hôte](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Avant de transférer le contrôle à la première instruction guest, `gvx` pré-ouvre les descripteurs de couches d'image `.erofs` mis en cache, les file descriptors des volumes `.ext4`, le handle `*os.Root` de `/workspace`, les descripteurs de contrôle et de checkpoint (`-S`, `-checkpoint-dir`), ainsi que les sockets réseau hôtes, puis invoque `hostlockdown.Apply()` :

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)** : Appelle `AdjustTokenPrivileges` avec `SE_PRIVILEGE_REMOVED` afin de retirer les privilèges sur place, démarre les threads auxiliaires verrouillés `winMountBroker` et `winNetBroker`, associe des restricted thread tokens `NULL_SID` via un background sweeper, abaisse le **primary token lui-même au niveau d'intégrité Untrusted (`S-1-16-0`)**, assigne le processus à un Job Object anonyme avec `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` et `JOB_OBJECT_UILIMIT_ALL`, et active `DisallowWin32kSystemCalls = 1` via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)** : Fixe `GOMAXPROCS`, définit `RLIMIT_NPROC = 0` et applique un profil Seatbelt commençant par `(version 1)(deny default)` qui bloque `process-fork`, `process-exec*`, les ouvertures `file-*` non liées et les binds non autorisés (en n'autorisant que les chemins de montage explicites, ainsi que les binds `localhost:*` lorsque `--auto-publish` ou `--dynamic-ports` est actif).
3. **Linux et Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)** : Applique un **ruleset Landlock (ABI v1–v5)** restreint aux chemins hôtes montés sur l'ensemble des threads, active `PR_SET_NO_NEW_PRIVS` et installe la Sentry BPF `seccomp` allowlist sur tous les threads (`SECCOMP_FILTER_FLAG_TSYNC`) avec des règles `EPERM` explicites pour `execve`, `execveat`, `clone`, `openat` et `socket`. (Sur Android, `pkg/hostlockdown` détecte le filtre `seccomp` de Zygote, ignore Landlock et s'appuie sur les domaines SELinux par UID.)

---

## Interception multiplateforme des syscalls et pagination 4 KB (`pkg/sentry/platform`)

Les binaires Linux ELF64 supposent une granularité de page mémoire de 4 KB (`0x1000`) pour les mappings de segments `mmap(MAP_FIXED)`. Toutefois, `VirtualAlloc` et `MapViewOfFile3` sous Windows imposent un alignement de 64 KB (`0x10000`), et macOS sur Apple Silicon (`darwin/arm64`), les kernels Linux `arm64` 16 KB et Android 16 utilisent des host pages de 16 KB (`0x4000`). En outre, chaque OS nécessite un mécanisme différent pour intercepter les instructions Linux `SYSCALL` (`amd64`) et `SVC #0` (`arm64`) sans amorcer de VM Linux.

`gvx` résout ces deux problèmes à travers des execution backends qui implémentent `pkg/sentry/platform.Context` (sélectionnés via `--backend=auto|whpx|hvf|systrap`, tandis que `--platform linux/ARCH` sélectionne l'architecture de l'image OCI) :

![Mécanismes d'interception des syscalls et de pagination 4 KB de la plateforme gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Moteur matériel Windows : `platform/whpx` (`WinHvPlatform.dll`)

Sur `windows/amd64` et `windows/arm64`, `platform/whpx` (qui partage `platform/hvcommon` avec `hvf`) crée une hypervisor partition légère via `WHvCreatePartition` sans amorcer de guest OS kernel :

- **Découpleur de pagination 64 KB vers 4 KB** : `whpx` enregistre une seule fois chaque arena de `pgalloc.MemoryFile` auprès de la partition via `WHvMapGpaRange`. Les appels `MapFile` et `Unmap` ultérieurs modifient uniquement les guest page tables internes à la partition, imposant des permissions `R/W/X` exactes à 4 KB malgré la granularité d'allocation de 64 KB de Windows.
- **Échange de registres sans API via `CommPage`** :
  - Sur `amd64`, l'instruction guest Ring-3 `SYSCALL` entre dans un stub Ring-0 `MSR_LSTAR` interne à la partition (`stubgen_x86.go`), qui sauvegarde les fast-path syscall GPRs (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) dans une `CommPage` partagée de 4 KB et exécute `HLT` pour sortir de `WHvRunVirtualProcessor`.
  - Sur `arm64`, l'instruction guest EL0 `SVC #0` entre dans les vecteurs EL1 (`stubgen_a64.go`), sauvegarde `X0..X8, SP_EL0, ELR_EL1, PSTATE` dans `CommPage`, et effectue un chargement depuis la GPA zéro non adossée afin de déclencher une memory exit de retour vers le Sentry.

### 2. Moteur matériel macOS : `platform/hvf` (`Hypervisor.framework`)

Sur Apple Silicon (`darwin/arm64` ; les Mac Intel ne sont pas pris en charge), `platform/hvf` exécute les container threads à l'intérieur de vCPUs `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`) :

- **Traduction MMU à deux niveaux 4 KB sur 16 KB** : Le niveau Stage-2 (`hv_vm_map`) mappe des segments de memory-file de 1 GiB dans l'espace Intermediate Physical Address (IPA) une seule fois avec la granularité des host pages de 16 KB et les droits `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. À l'intérieur du vCPU, le stub EL1 `bluepill` (`bluepill_arm64.go`) configure `TCR_EL1.TG0 = 0b00` (granule de 4 KB) dans `TTBR0_EL1` et remplit des entrées de page table Stage-1 de 4 KB avec des permissions exactes `R-X` ou `RW-` (`UXN=1`). Étant donné que la MMU ARM64 applique l'intersection des permissions Stage-1 et Stage-2, le matériel intercepte les fautes de permission sur des frontières exactes de 4 KB.
- **Syscall Trap** : L'instruction guest EL0 `SVC #0` est interceptée par EL1 `VBAR_EL1`, sauvegarde les registres dans la `CommPage` partagée de 4 KB et exécute `HVC #0` pour revenir de `hv_vcpu_run` vers le thread Go Sentry.

### 3. Moteur user-mode opt-in sous Windows : `platform/systrap` (`winsystrap`)

Lorsque la virtualisation matérielle est indisponible (par exemple au sein de VMs cloud imbriquées), `winsystrap` exécute des charges de travail guest **de confiance** en user mode sur `windows/amd64` et `windows/arm64`. Comme Windows n'offre pas de kernel syscall trap comparable à Linux `seccomp`, `--backend=auto` échoue de manière fermée lorsque WHP est absent, sauf si vous optez explicitement pour `--backend=systrap` ou `-allow-unconfined-systrap` :

- **Isolation matérielle `CR3` / `TTBR0_EL1`** : Les guest threads s'exécutent dans des stub subprocesses isolés amorcés à partir d'un exécutable généré de 1 KB (`stubimage_xplat.go`), confinés par un Low-Integrity token et un Job Object.
- **Binary Patching sur place et IPC `winSysmsg`** : Sur `amd64`, le patcher (`patcher_amd64_xplat.go`) remplace les instructions `syscall` de 2 octets (`0f 05`) par des sauts `jmp rel32` de 5 octets (ou des breakpoint traps `CC 90` lorsqu'une fenêtre de 5 octets n'est pas disponible) vers un fast-path island. Sur `arm64`, `svc #0` est patché avec un branchement `B` vers un emplacement de l'island. L'island sauvegarde les registres dans la page partagée `winSysmsg` et se synchronise avec le Sentry via `WaitOnAddress` et `WakeByAddressSingle`, tandis que les traps non patchés et les page faults s'arrêtent sur un Windows Debug Object (`WaitForDebugEventEx`).

### 4. Moteur user-mode Linux et Android : `platform/systrap`

Sur `linux/amd64`, `linux/arm64` (avec des host pages de 4 KiB et de 16 KiB, via `subblock_xplat.go`) et `android/arm64` (empaqueté en tant que `librungvx.so` dans `gvx-android.aar`), `systrap` exécute des guest threads (`sysmsg`) qui interceptent les guest syscalls via `SECCOMP_RET_TRAP` (`SIGSYS`) et effectuent un binary-patch des sites `syscall` vers un trampoline en mémoire partagée (`sysmsg`) synchronisé via `SYS_FUTEX`, tandis qu'un stub `syscallThread` (`syscall_thread.go`) exécute les opérations d'espace d'adressage (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Lorsque `gvx` s'exécute à l'intérieur d'un sandbox externe `gVisor` (`runsc`) ou `rungvx` où l'unique emplacement `SECCOMP_FILTER_FLAG_NEW_LISTENER` renvoie `EBUSY`, `gvx` bascule automatiquement `syscallThread` vers une boucle futex en mémoire partagée (`_RUN_SYSCALL_LOOP`), comme détaillé dans la [Partie 3 de cette série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Comment `gvx` associe les guest Linux system calls aux sous-systèmes virtuels et aux host handles

Une fois qu'un moteur de plateforme intercepte une instruction guest `SYSCALL` (`amd64`) ou `SVC #0` (`arm64`) et écrit les registres guest dans la page partagée de 4 KB (`CommPage`, `sysmsg` ou `winSysmsg`), le contrôle retourne à la goroutine de tâche Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Plutôt que de transmettre les Linux system calls au host OS kernel sous-jacent, `Task.doSyscall()` sauvegarde l'état initial des registres (`SyscallSaveOrig()`), évalue les éventuels filtres BPF `seccomp` et arrêts `ptrace` internes au guest, et répartit le numéro de system call via `linux.AMD64` ou `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, couvrant ~370 Linux system calls) vers quatre domaines internes :

![Comment gvx associe les guest Linux syscalls aux sous-systèmes et au host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Domaine de syscall                      | Guest Linux syscalls représentatifs                                                                                         | Sous-système interne `gvx` (`pkg/sentry`)                                                                                      | Interaction à la frontière de l'OS hôte (après `hostlockdown`)                                                                                                                               |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Process, Namespace, Mount & Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, credentials virtuels, table futex et `VFS2` en mémoire (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Zéro host syscall** (état Go 100% en mémoire ; totalement invisible pour l'OS hôte)                                                                                                        |
| **B. Virtual Memory (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (arbre VMA 4 KB) & `pgalloc.MemoryFile`                                                                     | Mises à jour bidirectionnelles des page tables 4 KB via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, ou stub `mmap`/`mprotect`                                                               |
| **C. File & Storage (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Routeur de mount table `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)            | `pread`/`pwrite` bidirectionnels sur 1 FD `.erofs` épinglé ou 1 FD `.ext4`, parcours relatifs confinés sur `*os.Root`, ou RPC `gvx-ctrl/2`                                                   |
| **D. Networking & Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Le trafic intra-sandbox utilise **zéro host syscall** ; le trafic externe est mappé sur `net.Dial`/`net.Listen` (`-net=nat`, `--nat-policy-file` et limites de bande passante optionnels) ou 1 socket UDP (`-net=wg`) |

Lorsque le handler retourne `(rval, ctrl, err)`, `Task.doSyscallInvoke()` convertit toute erreur en un `errno` Linux négatif (`-ExtractErrno(err, sysno)`), écrit la valeur de retour dans la page de registres partagée (`RAX` sur `amd64`, `X0` sur `arm64`), et reprend l'exécution guest.

---

## Stockage (`VFS2`), réseau à double voie (`netstack`) et contrôle en direct

Toutes les opérations guest sur les fichiers et le réseau sont prises en charge à l'intérieur du Go `Sentry` par l'intermédiaire des systèmes de fichiers `VFS2` et de deux voies `pkg/netbackend` :

![Moteurs de stockage VFS2 et Netstack à double voie de gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Moteur de stockage    | Rôle de montage dans `gvx`                                                | Ressource hôte sous-jacente            | Appels hôtes `openat` / `NtCreateFile` à l'exécution | Scans par fichier de Windows Defender (`WdFilter.sys`) |
| :-------------------- | :------------------------------------------------------------------------ | :------------------------------------- | ---------------------------------------------------: | -----------------------------------------------------: |
| **`fsimpl/erofs`**    | Couches inférieures en lecture seule des images OCI                       | Fichier unique `<sha256>.erofs` par couche |                                              `0` |                                                    `0` |
| **`fsimpl/ext4lite`** | Volumes nommés (`-v name:/path`), `-rootfs-volume`, couches `type=overlay` | Fichier unique `<name>.ext4` par volume |                                              `0` |                                                    `0` |
| **`fsimpl/hostfs`**   | Host bind mounts (`-workspace`, `-v /host:/guest`, montages de fichier unique) | Handle hôte `*os.Root` épinglé    |             `O(depth)` par ouverture non mise en cache |                               `1` par fermeture de fichier hôte |

### Pourquoi `ext4lite` est essentiel pour Docker, Kubernetes et les package managers

L'extraction ou l'écriture de dizaines de milliers de fichiers de container directement sur Windows NTFS ou macOS APFS déclenche les scans des minifiltres antivirus (`WdFilter.sys`), des collisions de sensibilité à la casse et l'absence d'attributs étendus POSIX.

`pkg/sentry/fsimpl/ext4lite` implémente un système de fichiers `ext4` en pur Go à l'intérieur d'un seul fichier hôte pré-ouvert (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` sur Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` sur macOS, ou `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` sur Linux et Android ; modifiable avec `-volume-dir` ou `GVX_VOLUME_DIR`) présentant les caractéristiques suivantes :

- **Blocs de 4 KiB et block groups dynamiques de 16 MiB (`meta_bg`, jusqu'à 64 TiB)** : Croît dynamiquement sans blocages d'allocation de fichiers clairsemés (`fallocate` sur Linux, `fcntl(F_PREALLOCATE)` sur macOS, `FileAllocationInfo` sur Windows), prend en charge les limites de croissance `size=` et les volumes temporaires `ephemeral`, libère les trous en ligne (`FITRIM`), et compacte les groupes de fin inutilisés lors d'un démontage propre ou via `rungvx volume compact`.
- **Journal JBD2 en mode ordered (inode 8) et verrous partagés** : Validations de transactions atomiques avec checksums CRC-32 et revoke blocks, récupération `fsckLite`, compteurs `cgroup2` `io.stat` / `/proc/diskstats`, et verrous en lecture seule `LOCK_SH` permettant le branchement de volumes copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`) ainsi que les root filesystems persistants (`-rootfs-volume`).
- **Prise en charge de la couche supérieure `overlayfs`** : Implémente les attributs étendus `trusted.overlay.*` et `security.capability`, les whiteouts de périphériques caractères (`0:0`), le signalement `d_type` des entrées de répertoire et `RENAME_EXCHANGE`.

### Contrôle en direct (`gvx-ctrl/2`), Checkpoint/Restore et extensions

Les versions récentes de `gvx` enrichissent le modèle à processus unique avec des outils de gestion du cycle de vie compatibles avec le verrouillage :

- **Contrôle en direct (`gvx-ctrl/2`)** : La liaison de `-S`/`--control-socket` (ou `--name NAME --control`) avant le verrouillage active `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` en direct (mémoire, quota CPU, PIDs, isolation LAN, bande passante NAT, paramètres ajustables), `port` / `port-forward`, `unix-forward`, `net-policy`, et `mount serve` servi par le client (`fsimpl/rpcfs`) sans affaiblir le confinement hôte.
- **Checkpoint & Restore compatibles avec le verrouillage** : La pré-ouverture de `-checkpoint-dir` et `-S` permet à `rungvx checkpoint` de prendre un instantané complet de la mémoire guest, de l'état des tâches, des mounts et des network namespaces dans une archive de 4 fichiers (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) et de la restaurer dans un nouveau processus verrouillé via `rungvx restore`.
- **Sandbox Extension SPI (sous-module `ext/`)** : Maintient le binaire central `rungvx` en pur Go (`CGO_ENABLED=0`) tout en autorisant des extensions opt-in à la compilation telles que le rendu GPU headless sur macOS (`ext/cmd/rungvx` compilé avec `-tags ext_gpu`, prenant en charge `-gpu=venus` et `-gpu=virgl` via `gvx-gpu-renderer`). Exécutez `rungvx version -V` pour inspecter les options de compilation et les extensions intégrées.
- **Stockage SDK, réseau et empaquetage de release allégé (`v0.25`–`v0.27`)** : Prend en charge les répertoires de métadonnées `hostfs` externes (`WorkspaceMetaDir`, `Mount.MetaDir`), les symlinks hôtes natifs confinés opt-in (`--mount ...,symlinks=contained`), les liaisons de paquets L3 fournies par l'intégrateur (`NetModeLink` / `Config.LinkConn`), les instances `LayerCache` partagées avec mise en cache persistante de vérification `.erofs.id`, et des release builds avec élimination des méthodes mortes (`tools/slimlink`, réduisant la taille des archives de 13% à 14%).

---

## Charges de travail pratiques : Docker Engine, Kubernetes (`k3s` + `Calico`) et Go SDK

### Installation de `rungvx` : Prebuilt Releases attestées SLSA ou `go install`

Vous pouvez télécharger une archive `rungvx` précompilée pour `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` ou `android/arm64` (`gvx-android.aar`) depuis [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (chacune construite par le pipeline de release SLSA avec un bundle de provenance Sigstore et `SHA256SUMS`), ou installer directement depuis les sources avec Go `1.27.4+` (`go install`). Pour une interface graphique sur macOS ou Windows, consultez l'application maintenue par la communauté [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Note sur le renommage de la CLI** : Le binaire CLI autonome et le package d'entrée Go ont été renommés de `rungv` (`z.gfire.dev/gvx/cmd/rungv`) en `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) dans la version `v0.23`.

```sh
# Option A : Télécharger la dernière release précompilée (détecte automatiquement l'OS/architecture ; vérifie SHA-256)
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

# Optionnel : vérifier la provenance SLSA si la GitHub CLI (gh) est installée
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Option B : Installer directement via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Sur macOS (`darwin/arm64`), l'archive de release précompilée est déjà signée avec l'entitlement `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` supprime la quarantaine du navigateur). Si vous compilez localement avec `go install` ou `go build` sur macOS, signez le binaire avec `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Exécution d'un Docker Engine sans privilèges (`docker:dind`)

Conformément à [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), vous pouvez exécuter un container `docker:dind` non modifié à l'intérieur de `rungvx` sur Windows, macOS ou Linux et le contrôler avec votre CLI `docker` hôte :

```sh
# 1. Créer le répertoire hôte pour le socket Unix transféré
mkdir -p ~/.gvx

# 2. Démarrer docker:dind à l'intérieur d'un sandbox gvx avec un volume ext4lite
#    --auto-publish lie automatiquement les ports de `docker run -p` / Compose sur 127.0.0.1
#    (ou remplacez --auto-publish par la plage statique `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Dans un second terminal, faites pointer votre CLI `docker` hôte vers le socket du sandbox (ajoutez `--host-ca-certs` à `rungvx run` lorsque vous travaillez derrière un proxy d'entreprise avec inspection TLS) :

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Sortie : overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Exécution de Kubernetes (`k3s` + `Calico`) dans des sandboxes sans privilèges

Conformément à [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), puisque `gvx` implémente `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM killer, limitation de bande passante `cpu.max`, `pids.max` et `io.stat`), `/proc/diskstats`, les périphériques netlink `wireguard` et `vxlan`, `ipset` et `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), une image `rancher/k3s` non modifiée atteint l'état `Ready` dans un unique processus `rungvx` :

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

Vous pouvez également relier plusieurs nœuds `gvx` via WireGuard (`flannel-backend=wireguard-native` ou un maillage `wg0`) avec haute disponibilité `etcd` embarquée, ou exécuter **Calico** (`calico-vxlan.yaml` avec `FELIX_IPTABLESBACKEND=Legacy`) afin d'appliquer les `NetworkPolicy` de Kubernetes intégralement en user space.

### 3. Intégration de Linux containers en Go via `z.gfire.dev/gvx/pkg/gvx`

Les applications Go peuvent intégrer des Linux containers directement sans container daemon externe :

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

## Lectures complémentaires dans cette série

1. **[gvx : Exécution de Linux containers, de Docker et de Kubernetes dans un unique processus sans privilèges](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (cet article)
2. **[Exécution de Docker, docker build et docker compose sans root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** : Comment amorcer `docker:dind` dans des sandboxes verrouillés où `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` et `/dev/fuse` sont bloqués.
3. **[Exécution de Docker-in-Docker à l'intérieur de gVisor et de sandboxes imbriqués avec gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** : Pourquoi `apt-get install docker.io` et `runsc` imbriqué échouent à l'intérieur de `gVisor` face à cinq barrières du kernel, et comment `gvx` exécute `docker:dind` imbriqué à l'aide d'une boucle futex en mémoire partagée.
4. **[Environnements Docker rapides et isolés pour les rollouts de RL d'agents IA avec gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** : Mise à l'échelle de `SWE-bench` et des rollouts d'apprentissage par renforcement d'agents grâce à des centaines d'instances `docker:dind` parallèles sans privilèges et à des réinitialisations de volumes `.ext4` copy-on-write en 100 millisecondes.
