---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Menjalankan Linux Containers, Docker, dan Kubernetes dalam Satu Proses Unprivileged'
description: Ikhtisar teknis gvx (rungvx CLI dan Go SDK), sebuah runtime kontainer lintas platform yang diperkuat keamanannya dan dibangun di atas kernel ruang pengguna gVisor, yang menjalankan kontainer Linux, Docker-in-Docker, dan Kubernetes HA multi-node secara aman dalam satu proses tanpa hak istimewa (unprivileged) di Windows, macOS, Linux, dan Android.
language: id
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Pengantar: Kontainer dengan Penguatan Keamanan Tanpa Root maupun Host Daemon

Menjalankan kontainer Linux, `docker build`, atau Kubernetes di dalam mesin pengembangan, runner CI, atau node cloud multi-tenant biasanya memaksa adanya trade-off keamanan yang tidak nyaman:

- Pada **Linux**, runtime OCI standar (`runc`, `crun`, `runsc`) memerlukan salah satu dari: hak akses `root`, paparan `/var/run/docker.sock` pada host, `--privileged` (`CAP_SYS_ADMIN`), atau user namespace (`unshare(CLONE_NEWUSER)`) yang memperluas permukaan serangan kernel host.
- Pada **Windows** dan **macOS**, mesin kontainer (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) menjalankan kernel mesin virtual Linux penuh di dalam WSL2, Hyper-V, atau `Virtualization.framework` serta menjalankan daemon latar belakang yang persisten di dalam VM tersebut.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx` dan SDK Go `z.gfire.dev/gvx/pkg/gvx`) menyediakan **alternatif yang aman dengan nol hak istimewa**. Dibangun sebagai fork dari gVisor milik Google yang dapat dilacak terhadap upstream, yakni kernel Linux user-space (`Sentry`) dan tumpukan jaringan user-space (`netstack`) dengan selisih (diff) yang telah diaudit sebesar `< 5.0%` terhadap rilis upstream mingguan, `gvx` mengeksekusi binary ELF64 `linux/amd64` dan `linux/arm64` yang tidak dimodifikasi serta kontainer OCI secara langsung di dalam **satu proses host tanpa hak istimewa yang mengunci dirinya sendiri** pada Windows, macOS, Linux, dan Android.

> **Jaminan Keamanan (Pertahanan Mendalam Tiga Lapis)**: `gvx` tidak pernah melemahkan batas keamanan OS host, tidak pernah memasang driver kernel, dan tidak pernah memerlukan `root`, `sudo`, `--privileged` pada host, maupun `CLONE_NEWUSER`. Sebelum mengeksekusi satu instruksi tamu pun, `gvx` mengunci proses host-nya sendiri menggunakan Windows Untrusted/Restricted Tokens dan Job Objects, macOS Seatbelt (`deny default`), atau Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Semua system call tamu, hak `UID 0` virtual, mount (`VFS2`), dan tabel jaringan (`netstack`) dibatasi secara ketat di dalam kernel Go `Sentry` yang aman dari kesalahan memori.

| Runtime                    | Host OS                                                             |        Cold Start | Memory Footprint | Admin atau `sudo` Dibutuhkan | Background VM Daemon | Direct OCI Image Run |
| :------------------------- | :------------------------------------------------------------------ | ----------------: | ---------------: | :--------------------------- | :------------------- | :------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                        |    `~12 to 20 ms` |        `~30 MiB` | Tidak                        | Tidak                | Ya                   |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (hanya opt-in) |     `~2 to 50 ms` |        `~31 MiB` | Tidak                        | Tidak                | Ya                   |
| **WSL2 / Docker Desktop**  | Windows dan macOS                                                   |  `800 to 2500 ms` |      `> 512 MiB` | Ya (Pengaturan Awal)         | Ya                   | Memerlukan Daemon    |
| **QEMU (Full System)**     | Windows dan macOS                                                   | `1500 to 4000 ms` |      `> 256 MiB` | Tidak                        | Tidak                | Memerlukan Disk Image |

Tidak ada kernel VM Linux yang di-boot pada Windows maupun macOS. Tidak ada daemon latar belakang yang berjalan di host. Tidak ada hak `root`, `sudo`, user namespace (`CLONE_NEWUSER`), `mount(2)`, driver `TUN`/`TAP`, atau `CAP_NET_ADMIN` yang diperlukan pada OS host. Di dalam proses tanpa hak istimewa tersebut, `gvx` menjalankan **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose`, dan **Kubernetes High-Availability multi-node (`k3s` dengan `etcd` tertanam dan CNI `Calico`)**.

---

## Siklus Hidup Kontainer dan Penguncian Host Tiga Lapis

Setiap sandbox `gvx` berjalan di dalam satu proses host tanpa hak istimewa dan menerapkan siklus hidup tiga fase: pra-membuka semua file descriptor dan socket host yang diperlukan, mengunci proses OS host melalui `pkg/hostlockdown`, lalu memasuki loop eksekusi `Sentry` di dalam proses.

![Siklus Hidup Kontainer gvx dan Penguncian Mandiri Host](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Sebelum menyerahkan kendali ke instruksi tamu pertama, `gvx` pra-membuka descriptor layer image `.erofs` yang di-cache, descriptor volume file `.ext4`, handle `*os.Root` untuk `/workspace`, descriptor kontrol/checkpoint (`-S`, `-checkpoint-dir`), dan socket jaringan host, kemudian memanggil `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Memanggil `AdjustTokenPrivileges` dengan `SE_PRIVILEGE_REMOVED` untuk mencabut hak istimewa secara langsung di tempatnya, memulai thread helper `winMountBroker` dan `winNetBroker` yang terkunci, mengikat token thread terbatas `NULL_SID` melalui sweeper latar belakang, menurunkan **token primer itu sendiri ke integritas Untrusted (`S-1-16-0`)**, menugaskan proses ke Job Object anonim dengan `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` dan `JOB_OBJECT_UILIMIT_ALL`, serta mengaktifkan `DisallowWin32kSystemCalls = 1` melalui `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Mengunci `GOMAXPROCS`, menetapkan `RLIMIT_NPROC = 0`, dan menerapkan profil Seatbelt yang dimulai dari `(version 1)(deny default)` yang memblokir `process-fork`, `process-exec*`, pembukaan `file-*` yang tidak terikat, serta bind yang tidak diotorisasi (hanya mengizinkan path mount eksplisit, serta bind `localhost:*` ketika `--auto-publish` atau `--dynamic-ports` aktif).
3. **Linux dan Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Menerapkan **ruleset Landlock (ABI v1–v5)** yang dibatasi pada path host yang di-mount di seluruh thread, menetapkan `PR_SET_NO_NEW_PRIVS`, dan memasang allowlist BPF `seccomp` Sentry di seluruh thread (`SECCOMP_FILTER_FLAG_TSYNC`) dengan aturan `EPERM` eksplisit untuk `execve`, `execveat`, `clone`, `openat`, dan `socket`. (Pada Android, `pkg/hostlockdown` mendeteksi filter `seccomp` milik Zygote, melewati Landlock, dan mengandalkan domain SELinux per-UID.)

---

## Intersepsi System Call Lintas Platform dan Paging 4 KB (`pkg/sentry/platform`)

Binary ELF64 Linux mengasumsikan granularitas halaman memori 4 KB (`0x1000`) untuk pemetaan segmen `mmap(MAP_FIXED)`. Namun, `VirtualAlloc` dan `MapViewOfFile3` pada Windows menerapkan penyelarasan 64 KB (`0x10000`), sedangkan macOS Apple Silicon (`darwin/arm64`), kernel Linux `arm64` dengan halaman 16 KB, dan Android 16 menggunakan halaman host 16 KB (`0x4000`). Selain itu, setiap OS memerlukan mekanisme berbeda untuk mencegat instruksi Linux `SYSCALL` (`amd64`) dan `SVC #0` (`arm64`) tanpa mem-boot VM Linux.

`gvx` memecahkan kedua masalah tersebut di seluruh backend eksekusi yang mengimplementasikan `pkg/sentry/platform.Context` (dipilih melalui `--backend=auto|whpx|hvf|systrap`, sedangkan `--platform linux/ARCH` memilih arsitektur image OCI):

![Mekanisme Intersepsi Syscall Platform gvx dan Paging 4KB](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Engine Perangkat Keras Windows: `platform/whpx` (`WinHvPlatform.dll`)

Pada `windows/amd64` dan `windows/arm64`, `platform/whpx` (berbagi `platform/hvcommon` dengan `hvf`) membuat partisi hypervisor ringan melalui `WHvCreatePartition` tanpa mem-boot kernel OS tamu:

- **Decoupler Paging 64 KB-ke-4 KB**: `whpx` mendaftarkan setiap arena `pgalloc.MemoryFile` ke partisi satu kali melalui `WHvMapGpaRange`. Panggilan `MapFile` dan `Unmap` berikutnya hanya memodifikasi tabel halaman tamu di dalam partisi, sehingga menegakkan izin `R/W/X` 4 KB yang tepat meskipun granularitas alokasi Windows adalah 64 KB.
- **Pertukaran Register Tanpa API melalui `CommPage`**:
  - Pada `amd64`, `SYSCALL` Ring-3 tamu masuk ke stub `MSR_LSTAR` Ring-0 di dalam partisi (`stubgen_x86.go`), yang menyimpan GPR system call jalur cepat (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) ke `CommPage` 4 KB bersama dan mengeksekusi `HLT` untuk keluar dari `WHvRunVirtualProcessor`.
  - Pada `arm64`, `SVC #0` EL0 tamu masuk ke vektor EL1 (`stubgen_a64.go`), menyimpan `X0..X8, SP_EL0, ELR_EL1, PSTATE` ke `CommPage`, dan memuat dari GPA nol yang tidak terpetakan untuk memicu exit memori kembali ke Sentry.

### 2. Engine Perangkat Keras macOS: `platform/hvf` (`Hypervisor.framework`)

Pada Apple Silicon (`darwin/arm64`; Mac Intel tidak didukung), `platform/hvf` menjalankan thread kontainer di dalam vCPU `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Translasi MMU Dua Tahap 4 KB di atas 16 KB**: Stage-2 (`hv_vm_map`) memetakan potongan memory-file 1 GiB ke ruang Intermediate Physical Address (IPA) satu kali dengan granularitas halaman host 16 KB dan `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Di dalam vCPU, stub EL1 `bluepill` (`bluepill_arm64.go`) mengonfigurasi `TCR_EL1.TG0 = 0b00` (granule 4 KB) di `TTBR0_EL1` dan mengisi entri tabel halaman Stage-1 4 KB dengan izin `R-X` atau `RW-` (`UXN=1`) yang tepat. Karena MMU ARM64 menegakkan irisan izin Stage-1 dan Stage-2, perangkat keras menjebak fault izin tepat pada batas 4 KB.
- **Trap System Call**: `SVC #0` EL0 tamu men-trap ke `VBAR_EL1` EL1, menyimpan register ke `CommPage` 4 KB bersama, dan mengeksekusi `HVC #0` untuk kembali dari `hv_vcpu_run` ke thread Go Sentry.

### 3. Engine Mode-Pengguna Opt-In Windows: `platform/systrap` (`winsystrap`)

Ketika virtualisasi perangkat keras tidak tersedia (misalnya di dalam VM cloud bersarang), `winsystrap` menjalankan beban kerja tamu **tepercaya** dalam mode pengguna pada `windows/amd64` dan `windows/arm64`. Karena Windows tidak menawarkan trap system call kernel yang sebanding dengan `seccomp` Linux, `--backend=auto` gagal secara tertutup ketika WHP tidak tersedia, kecuali Anda secara eksplisit memilih opt-in dengan `--backend=systrap` atau `-allow-unconfined-systrap`:

- **Isolasi Perangkat Keras `CR3` / `TTBR0_EL1`**: Thread tamu berjalan di dalam subproses stub terisolasi yang di-boot dari executable 1 KB yang dihasilkan (`stubimage_xplat.go`), dibatasi oleh token Low-Integrity dan Job Object.
- **Patching Binary di Tempat & IPC `winSysmsg`**: Pada `amd64`, patcher (`patcher_amd64_xplat.go`) mengganti instruksi `syscall` 2-byte (`0f 05`) dengan lompatan `jmp rel32` 5-byte (atau trap breakpoint `CC 90` ketika jendela 5-byte tidak tersedia) menuju sebuah fast-path island. Pada `arm64`, `svc #0` ditambal dengan cabang `B` ke slot island. Island menyimpan register ke halaman `winSysmsg` bersama dan menyinkronkan diri dengan Sentry melalui `WaitOnAddress` dan `WakeByAddressSingle`, sementara trap yang tidak ditambal dan page fault berhenti pada Windows Debug Object (`WaitForDebugEventEx`).

### 4. Engine Mode-Pengguna Linux dan Android: `platform/systrap`

Pada `linux/amd64`, `linux/arm64` (baik host dengan halaman 4 KiB maupun 16 KiB, melalui `subblock_xplat.go`), dan `android/arm64` (dikemas sebagai `librungvx.so` di dalam `gvx-android.aar`), `systrap` menjalankan thread tamu (`sysmsg`) yang men-trap system call tamu melalui `SECCOMP_RET_TRAP` (`SIGSYS`) dan melakukan binary patching pada situs `syscall` menjadi trampoline memori bersama (`sysmsg`) yang disinkronkan melalui `SYS_FUTEX`. Sementara itu, thread stub `syscallThread` (`syscall_thread.go`) mengeksekusi operasi ruang alamat (`mmap`, `munmap`, `clone`) melalui `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Ketika `gvx` berjalan di dalam `gVisor` (`runsc`) luar atau sandbox `rungvx` di mana slot tunggal `SECCOMP_FILTER_FLAG_NEW_LISTENER` mengembalikan `EBUSY`, `gvx` secara otomatis beralih `syscallThread` ke loop futex memori bersama (`_RUN_SYSCALL_LOOP`), sebagaimana dijelaskan dalam [Bagian 3 dari seri ini](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Bagaimana `gvx` Memetakan System Call Linux Tamu ke Subsistem Virtual dan Handle Host

Setelah engine platform men-trap instruksi `SYSCALL` (`amd64`) atau `SVC #0` (`arm64`) tamu dan menuliskan register tamu ke halaman bersama 4 KB (`CommPage`, `sysmsg`, atau `winSysmsg`), kendali kembali ke goroutine task Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Alih-alih meneruskan system call Linux ke kernel OS host yang mendasarinya, `Task.doSyscall()` menyimpan status register asli (`SyscallSaveOrig()`), mengevaluasi filter BPF `seccomp` tamu dan berhenti `ptrace` yang ada, lalu mengirimkan nomor system call melalui `linux.AMD64` atau `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, mencakup sekitar 370 system call Linux) ke empat domain internal:

![Bagaimana gvx Memetakan Syscall Linux Tamu ke Subsistem dan OS Host](/assets/images/gvx/gvx-syscall-mapping.png)

| Domain Syscall                          | Contoh Syscall Linux Tamu                                                                                                   | Subsistem Internal `gvx` (`pkg/sentry`)                                                                                        | Interaksi Batas OS Host (Setelah `hostlockdown`)                                                                                                                                          |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Proses, Namespace, Mount & Sinkronisasi** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, kredensial virtual, tabel futex, dan `VFS2` dalam memori (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nol system call host** (100% status Go dalam memori; sepenuhnya tidak terlihat oleh OS host)                                                                                              |
| **B. Memori Virtual (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (pohon VMA 4 KB) & `pgalloc.MemoryFile`                                                                      | Pembaruan tabel halaman 4 KB dua arah melalui `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, atau `mmap`/`mprotect` stub                                                                    |
| **C. File & Penyimpanan (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Router tabel mount `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | `pread`/`pwrite` dua arah pada 1 FD `.erofs` yang dipin atau 1 FD `.ext4`, penelusuran relatif terbatas pada `*os.Root`, atau RPC `gvx-ctrl/2`                                                |
| **D. Jaringan & Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` user-space (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Trafik intra-sandbox menggunakan **nol system call host**; trafik eksternal dipetakan ke `net.Dial`/`net.Listen` (`-net=nat`, opsional `--nat-policy-file` & batas bandwidth) atau 1 socket UDP (`-net=wg`) |

Ketika handler mengembalikan `(rval, ctrl, err)`, `Task.doSyscallInvoke()` mengonversi setiap error menjadi `errno` Linux negatif (`-ExtractErrno(err, sysno)`), menuliskan nilai kembali ke halaman register bersama (`RAX` pada `amd64`, `X0` pada `arm64`), dan melanjutkan eksekusi tamu.

---

## Penyimpanan (`VFS2`), Jaringan Dua Jalur (`netstack`), dan Kontrol Langsung

Semua operasi file dan jaringan tamu dilayani di dalam Go `Sentry` melalui filesystem `VFS2` dan dua jalur `pkg/netbackend`:

![Mesin Penyimpanan VFS2 gvx dan Netstack Dua Jalur](/assets/images/gvx/gvx-storage-netstack.png)

| Engine Penyimpanan    | Peran Mount di `gvx`                                                     | Sumber Daya Host Pendukung             | Panggilan Host `openat` / `NtCreateFile` saat Runtime | Pemindaian Per-File Windows Defender (`WdFilter.sys`) |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | ----------------------------------------------------: | ----------------------------------------------------: |
| **`fsimpl/erofs`**    | Lapisan bawah image OCI hanya-baca                                       | Satu file `<sha256>.erofs` per layer   |                                                  `0` |                                                  `0` |
| **`fsimpl/ext4lite`** | Volume bernama (`-v name:/path`), `-rootfs-volume`, layer `type=overlay` | Satu file `<name>.ext4` per volume     |                                                  `0` |                                                  `0` |
| **`fsimpl/hostfs`**   | Bind mount host (`-workspace`, `-v /host:/guest`, mount file tunggal)    | Handle host `*os.Root` yang dipin      |                                 `O(depth)` per open yang tidak di-cache |                                 `1` per penutupan file host |

### Mengapa `ext4lite` Penting untuk Docker, Kubernetes, dan Package Manager

Mengekstrak atau menulis puluhan ribu file kontainer langsung ke Windows NTFS atau macOS APFS memicu pemindaian minifilter antivirus (`WdFilter.sys`), konflik sensitivitas huruf besar-kecil, dan hilangnya atribut extended POSIX.

`pkg/sentry/fsimpl/ext4lite` mengimplementasikan filesystem `ext4` murni Go di dalam satu file host yang sudah dibuka sebelumnya (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` pada Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` pada macOS, atau `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` pada Linux dan Android; dapat ditimpa dengan `-volume-dir` atau `GVX_VOLUME_DIR`) dengan:

- **Blok 4 KiB dan grup blok dinamis 16 MiB (`meta_bg`, hingga 64 TiB)**: Tumbuh secara dinamis tanpa jeda alokasi file sparse (`fallocate` pada Linux, `fcntl(F_PREALLOCATE)` pada macOS, `FileAllocationInfo` pada Windows), mendukung batas pertumbuhan `size=` dan volume scratch `ephemeral`, melubangi blok yang dibebaskan secara online (`FITRIM`), serta memadatkan grup trailing yang tidak terpakai saat unmount bersih atau melalui `rungvx volume compact`.
- **Journal mode-ordered JBD2 (inode 8) dan kunci bersama**: Commit transaksi atomik dengan checksum CRC-32 dan blok revoke, pemulihan `fsckLite`, penghitung `cgroup2` `io.stat` / `/proc/diskstats`, serta kunci read-only `LOCK_SH` yang memungkinkan percabangan volume copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`) serta filesystem root persisten (`-rootfs-volume`).
- **Dukungan lapisan atas `overlayfs`**: Mengimplementasikan atribut extended `trusted.overlay.*` dan `security.capability`, whiteout device karakter (`0:0`), pelaporan entri direktori `d_type`, dan `RENAME_EXCHANGE`.

### Kontrol Langsung (`gvx-ctrl/2`), Checkpoint/Restore, dan Ekstensi

Rilis `gvx` terbaru memperluas model proses tunggal dengan perangkat siklus hidup yang aman terhadap penguncian:

- **Kontrol langsung (`gvx-ctrl/2`)**: Mengikat `-S`/`--control-socket` (atau `--name NAME --control`) sebelum penguncian memungkinkan `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` langsung (memori, kuota CPU, PID, isolasi LAN, bandwidth NAT, tunable), `port` / `port-forward`, `unix-forward`, `net-policy`, serta `mount serve` yang dilayani klien (`fsimpl/rpcfs`) tanpa melemahkan pembatasan host.
- **Checkpoint & Restore yang aman terhadap penguncian**: Pra-membuka `-checkpoint-dir` dan `-S` memungkinkan `rungvx checkpoint` menyimpan seluruh memori tamu, status task, mount, dan namespace jaringan ke dalam bundel 4 file (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) dan melanjutkannya dalam proses baru yang terkunci melalui `rungvx restore`.
- **Sandbox Extension SPI (submodule `ext/`)**: Menjaga binary `rungvx` inti tetap berupa Go murni (`CGO_ENABLED=0`) sambil memungkinkan ekstensi opt-in saat kompilasi, seperti rendering GPU macOS headless (`ext/cmd/rungvx` dibangun dengan `-tags ext_gpu`, mendukung `-gpu=venus` dan `-gpu=virgl` melalui `gvx-gpu-renderer`). Jalankan `rungvx version -V` untuk memeriksa opsi build dan ekstensi yang terkompilasi.
- **Pengemasan Rilis SDK Storage, Networking, dan Slim (`v0.25`–`v0.27`)**: Mendukung direktori metadata `hostfs` eksternal (`WorkspaceMetaDir`, `Mount.MetaDir`), symlink host native yang terkandung secara opt-in (`--mount ...,symlinks=contained`), tautan paket L3 yang disediakan embedder (`NetModeLink` / `Config.LinkConn`), instance `LayerCache` bersama dengan caching verifikasi `.erofs.id` yang persisten, serta build rilis yang telah menghilangkan metode mati (`tools/slimlink`, mengurangi ukuran arsip sebesar 13%–14%).

---

## Beban Kerja Praktis: Docker Engine, Kubernetes (`k3s` + `Calico`), dan Go SDK

### Memasang `rungvx`: Rilis Prebuilt Teratestasi SLSA atau `go install`

Anda dapat mengunduh arsip `rungvx` prebuilt untuk `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64`, atau `android/arm64` (`gvx-android.aar`) dari [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (masing-masing dibangun oleh pipeline rilis SLSA dengan bundel provenance Sigstore dan `SHA256SUMS`), atau memasang langsung dari source dengan Go `1.27.4+` (`go install`). Untuk antarmuka grafis di macOS atau Windows, lihat aplikasi [GVX Desktop](https://github.com/ironpark/gvx-desktop) yang dikelola komunitas.

> **Catatan Pergantian Nama CLI**: Binary CLI mandiri dan paket entrypoint Go diganti namanya dari `rungv` (`z.gfire.dev/gvx/cmd/rungv`) menjadi `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) pada `v0.23`.

```sh
# Opsi A: Unduh rilis prebuilt terbaru (mendeteksi OS/arsitektur secara otomatis; memverifikasi SHA-256)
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

# Opsional: verifikasi provenance SLSA jika GitHub CLI (gh) terpasang
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opsi B: Pasang langsung melalui Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> Pada macOS (`darwin/arm64`), arsip rilis prebuilt sudah ditandatangani dengan hak `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` menghapus karantina browser). Jika Anda membangun secara lokal dengan `go install` atau `go build` di macOS, tandatangani binary dengan `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Menjalankan Docker Engine Tanpa Hak Istimewa (`docker:dind`)

Mengikuti [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), Anda dapat menjalankan kontainer `docker:dind` yang tidak dimodifikasi di dalam `rungvx` pada Windows, macOS, atau Linux, dan mengontrolnya dengan CLI `docker` host Anda:

```sh
# 1. Buat direktori host untuk socket Unix yang diteruskan
mkdir -p ~/.gvx

# 2. Jalankan docker:dind di dalam sandbox gvx dengan volume ext4lite
#    --auto-publish secara otomatis mengikat `docker run -p` / port Compose pada 127.0.0.1
#    (atau ganti --auto-publish dengan `-p 127.0.0.1:9000-9019:9000-9019` statis)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Di terminal kedua, arahkan CLI `docker` host Anda ke socket sandbox (tambahkan `--host-ca-certs` ke `rungvx run` ketika beroperasi di balik proxy korporat yang memeriksa TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Keluaran: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Menjalankan Kubernetes (`k3s` + `Calico`) di Sandbox Tanpa Hak Istimewa

Mengikuti [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), karena `gvx` mengimplementasikan `/dev/kmsg`, `cgroup` v2 (OOM killer `memory.max`, throttling bandwidth `cpu.max`, `pids.max`, dan `io.stat`), `/proc/diskstats`, perangkat netlink `wireguard` dan `vxlan`, `ipset`, serta `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), image `rancher/k3s` yang tidak dimodifikasi mencapai `Ready` di dalam satu proses `rungvx`:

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

Anda juga dapat menggabungkan beberapa node `gvx` melalui WireGuard (`flannel-backend=wireguard-native` atau mesh `wg0`) dengan ketersediaan tinggi `etcd` tertanam, atau menjalankan **Calico** (`calico-vxlan.yaml` dengan `FELIX_IPTABLESBACKEND=Legacy`) untuk menegakkan `NetworkPolicy` Kubernetes sepenuhnya di dalam user space.

### 3. Menyematkan Kontainer Linux di Go melalui `z.gfire.dev/gvx/pkg/gvx`

Aplikasi Go dapat menyematkan kontainer Linux secara langsung tanpa daemon kontainer eksternal:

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

## Bacaan Lanjutan dalam Seri Ini

1. **[gvx: Menjalankan Kontainer Linux, Docker, dan Kubernetes dalam Satu Proses Tanpa Hak Istimewa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (postingan ini)
2. **[Menjalankan Docker, docker build, dan docker compose Tanpa Root atau User Namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Cara melakukan bootstrap `docker:dind` di sandbox yang terkunci ketat, tempat `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)`, dan `/dev/fuse` diblokir.
3. **[Menjalankan Docker-in-Docker di Dalam gVisor dan Sandbox Bersarang dengan gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Mengapa `apt-get install docker.io` dan `runsc` bersarang gagal di dalam `gVisor` melintasi lima hambatan kernel, dan bagaimana `gvx` menjalankan `docker:dind` bersarang menggunakan loop futex memori bersama.
4. **[Lingkungan Docker Terisolasi Cepat untuk Rollout RL Agen AI dengan gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Menskalakan rollout `SWE-bench` dan reinforcement learning agen dengan ratusan instance `docker:dind` paralel tanpa hak istimewa, serta reset volume `.ext4` copy-on-write dalam 100 milidetik.
