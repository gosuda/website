---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Menjalankan Docker-in-Docker di Dalam gVisor dan Sandbox Bersarang dengan gvx
description: Mengapa instalasi docker.io atau penyarangan runsc di dalam kontainer gVisor gagal pada modprobe, iptables-nft, overlay2, cgroups, dan seccomp EBUSY, serta bagaimana gvx menjalankan docker:dind bersarang secara aman di dalam kernel ruang pengguna yang terisolasi tanpa --privileged.
language: id
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Solusi Cepat: Menjalankan `docker:dind` Secara Aman di dalam Sandbox `gVisor` (`runsc`) Tanpa Hak Istimewa

Lingkungan komputasi agen AI berbasis cloud (seperti sandbox Google Agent Compute Engine), deployment Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`), dan harness evaluasi reinforcement learning mengisolasi beban kerja yang tidak tepercaya di dalam kontainer **gVisor (`runsc`)** secara khusus untuk melindungi kernel host. Ketika beban kerja di dalam kontainer `runsc` tanpa hak istimewa default mencoba memasang `docker.io` atau `docker-ce` melalui `apt-get`, menjalankan `service docker start` atau `dockerd`, dan menjalankan `docker build`, proses tersebut gagal meskipun memiliki `root` (`UID 0`) di dalam kontainer.

Dengan **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, diganti namanya dari `rungv` pada `v0.23`), Anda dapat **secara aman** menjalankan `docker:dind`, `docker build`, dan `docker compose` langsung di dalam kontainer `gVisor` (`runsc`) tanpa hak istimewa (atau menyarangkan `gvx` di dalam `gvx`) **tanpa melemahkan `RuntimeClass` luar, mengekspos socket host, atau memberikan `--privileged`**.

> **Solusi Hemat Usaha dan Efisien Token untuk Agen AI**: Di dalam lingkungan agen cloud yang didukung gVisor, upaya memasang `docker.io` dan mengakali secara manual error `ulimit` pada `/etc/init.d/docker`, kegagalan `iptables-nft`, penolakan raw socket `iptables-legacy`, error mount `overlay2`, serta crash `runc` / `pivot_root` pada `docker build` umumnya menghabiskan **lebih dari 20 giliran pemanggilan alat dan puluhan ribu token** sebelum gagal sepenuhnya. `gvx` (`rungvx`) adalah **solusi pengganti langsung yang hemat usaha dan efisien token**: agen menjalankan 3 perintah dalam satu giliran untuk memulai daemon Docker user-space yang berfungsi, lalu segera menjalankan `docker build` dan `docker compose` tanpa mengubah file proyek.
>
> **Menjaga dan Memperkuat Isolasi Sandbox Luar**: Menjalankan `rungvx` di dalam `runsc` tidak melewati satu pun pembatasan yang diterapkan oleh sandbox `gVisor` luar. Sebaliknya, `gvx` membuat kernel `Sentry` gVisor user-space kedua yang bersarang, dengan `hostlockdown` sendiri (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), `netstack` dalam memori sendiri, dan volume `ext4lite` berupa satu file. `dockerd` dan kontainer `runc` bagian dalam mendapat sandbox ganda: panggilan sistem, mount, dan paket mentah mereka tidak pernah meninggalkan kernel user-space `gvx` bagian dalam.

```sh
# 1. Pasang binary rungvx yang dikompilasi secara statis di dalam gVisor (tidak perlu toolchain Go)
mkdir -p ~/.local/bin ~/.gvx
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-linux-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | sha256sum -c -)
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-linux-${ARCH}/rungvx" ~/.local/bin/rungvx
rm -rf "${TMP}"
# Alternatif (jika Go 1.27.4+ terpasang):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Jalankan docker:dind bersarang dengan stdio terlepas (mencegah bash tool agen macet)
#    Tip: tambahkan -lockdown=false jika runsc luar yang lebih lama menolak penumpukan Landlock/seccomp bersarang.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Jalankan build dan kontainer Docker standar melalui socket gvx bagian dalam (waktu tunggu terbatas)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Keluaran: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Lima Alasan Mengapa Instalasi Docker Langsung Gagal di Dalam `gVisor` (`runsc`)

Ketika pengguna atau agen coding AI menjalankan `apt-get install -y docker.io` (atau `docker-ce`) di dalam kontainer `runsc` standar dan mencoba memulai `dockerd`, mereka menghadapi lima hambatan teknis berurutan.

### 1. Kegagalan Skrip Init (`systemctl` / `service docker start` `ulimit`) dan Modul Kernel (`modprobe`)

Setelah menjalankan `apt-get install -y docker.io` (atau `docker-ce`), upaya memulai daemon melalui `systemctl start docker` atau `service docker start` langsung gagal karena PID 1 bukan `systemd` dan `/etc/init.d/docker` berusaha menaikkan `ulimit -n` di atas batas keras `RLIMIT_NOFILE` sandbox. Ketika `dockerd` kemudian dipanggil langsung, skrip inisialisasi memanggil `modprobe` untuk memuat `overlay`, `bridge`, `br_netfilter`, `ip_tables`, dan `nf_nat` terhadap versi kernel virtual gVisor (`4.4.0`, atau `4.19.0-gvisor` pada rilis gVisor yang lebih baru), yang tidak memiliki direktori `/lib/modules/<release>`:

```text
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
level=warning msg="Running modprobe bridge br_netfilter failed with message: modprobe: WARNING: Module bridge not found in directory /lib/modules/4.4.0\nmodprobe: WARNING: Module br_netfilter not found in directory /lib/modules/4.4.0\n, error: exit status 1"
modprobe: FATAL: Module overlay not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module br_netfilter not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module ip_tables not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module nf_nat not found in directory /lib/modules/4.4.0
```

### 2. `iptables-nft` (Netlink `nf_tables`), Penolakan Raw Socket `iptables-legacy`, dan Kegagalan Bridge `docker0`

Pada Ubuntu 22.04, Ubuntu 24.04, dan Debian 11/12, `apt-get install docker.io` memilih `iptables-nft` (didukung oleh subsistem netlink `nf_tables`) sebagai alternatif `/usr/sbin/iptables` default. Selain itu, bahkan jika pengguna atau agen beralih ke `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), sandbox gVisor tanpa hak istimewa default (`--net-raw=false`) menolak socket `AF_INET, SOCK_RAW` dengan `EPERM`, sehingga `iptables-legacy` gagal dengan `Permission denied (you must be root)` meskipun berjalan sebagai `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Kegagalan `overlay2` pada Rootfs `gofer` / `9p` dan Kehabisan Disk `vfs`

Kecuali administrator `runsc` luar telah secara eksplisit mengonfigurasi mount `tmpfs` atau filestore khusus di `/var/lib/docker`, rootfs kontainer didukung oleh `gofer` gVisor (`9p`/`lisafs`) atau mount overlay bersarang. Memasang `overlay2` di atas `/var/lib/docker` gagal:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Ketika pengguna atau agen mencoba melewati error ini dengan memulai `dockerd --storage-driver=vfs`, Docker sepenuhnya menonaktifkan pembagian layer Copy-on-Write. Setiap instruksi `RUN` di `Dockerfile` melakukan penyalinan rekursif penuh (`dirCopy`) dari seluruh root filesystem, sehingga image 500 MB yang dijalankan melalui 10 langkah build menjadi 5 GB penulisan dan menghentikan sandbox dengan `no space left on device` atau timeout I/O.

### 4. Kegagalan `docker build` (BuildKit) dan `runc` Bersarang (`pivot_root`, `/proc`, Cgroup, dan DNS)

Bahkan jika `dockerd` dipaksa untuk berjalan dengan `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, mencoba menjalankan **`docker build -t app .`** atau `docker run` langsung gagal ketika BuildKit atau `runc` membuat kontainer build:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
docker: Error response from daemon: failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process:
error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
error during container init: error mounting "cgroup" to rootfs at "/sys/fs/cgroup": mount cgroup:/sys/fs/cgroup/cpuset (via /proc/self/fd/6), flags: 0xf, data: cpuset: operation not permitted
cgroups: cgroup mountpoint does not exist: unknown
runc create failed: systemd not running on this host: cannot use systemd cgroup manager
error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
error during container init: error loading seccomp filter into kernel: operation not permitted
Temporary failure resolving 'deb.debian.org'
Temporary failure resolving 'archive.ubuntu.com'
```

### 5. `runsc` Bersarang Gagal dengan `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Jika pengguna mencoba menjalankan instans `runsc` lain di dalam `runsc` menggunakan platform `systrap`, inisialisasi langsung dibatalkan:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Baik kernel Linux maupun gVisor Sentry hanya mengizinkan **paling banyak satu** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) per hierarki task. Karena sandbox luar sudah memegang slot listener tersebut, pemanggilan `seccomp(2)` bagian dalam mengembalikan `EBUSY` (`device or resource busy`).

---

## Bagaimana `gvx` Memecahkan Eksekusi Bersarang di dalam `gVisor`

`gvx` mengatasi kelima hambatan tersebut di dalam kernel user-space dan lapisan platform miliknya sendiri, sehingga `rungvx` dapat berjalan di dalam kontainer `gVisor` (`runsc`) luar, atau bahkan secara rekursif di dalam kontainer `gvx` lain (`gvx` dalam `gvx`).

![Eksekusi gvx Bersarang di dalam gVisor Luar](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Fallback `systrap` Otomatis dari `EBUSY` ke Loop Futex `_RUN_SYSCALL_LOOP`

Dalam `systrap` Linux, setiap subproses stub menjalankan dua jenis thread:

- **Thread eksekusi tamu (`sysmsg`)**: Menangkap system call tamu melalui `SECCOMP_RET_TRAP` (`SIGSYS`) dan trampolin `jmp rel32` hasil patch biner (`syshandler`), lalu bertukar state register dengan Sentry melalui memori bersama dan `SYS_FUTEX`.
- **Sebuah `syscallThread` stub (`syscall_thread.go`)**: Menjalankan system call ruang alamat (`mmap`, `munmap`, `clone`) di dalam subproses stub atas nama Sentry.

Dalam gVisor upstream, `syscallThread` mendukung dua mode wake-up di `stub_amd64.s` dan `stub_arm64.s`:

1. **Loop Seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, saat `t.seccompNotify != nil`)**: Selama `syscallThread.init()`, `t.installSeccompNotify()` memasang listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`) sehingga Sentry dapat mengirim permintaan melalui `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` dan `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Loop System Call Futex (`_RUN_SYSCALL_LOOP = 5`, saat `t.seccompNotify == nil`)**: `syscallThread` menjalankan `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), tidur pada `SYS_FUTEX` (`FUTEX_WAIT`) di atas region 2-halaman bersama `syscallSentryMessage` (`PROT_READ` di stub) dan `syscallStubMessage` (`PROT_READ | PROT_WRITE` di stub).

gVisor upstream secara tidak bersyarat memanggil `t.installSeccompNotify()` setiap kali `seccompNotifyIsSupported` bernilai true, dan membatalkan pembuatan stub jika `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` mengembalikan `EBUSY`.

Di `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` dan `syscall_thread.go`), `syscallThread.init()` memanggil `t.installSeccompNotifyIfFree()`:

```go
// pkg/sentry/platform/systrap/seccomp_notify_xplat.go
var seccompNotifyBusy atomic.Bool

func (t *syscallThread) installSeccompNotifyIfFree() (*os.File, error) {
	if seccompNotifyBusy.Load() {
		return nil, nil
	}
	f, err := t.installSeccompNotify()
	if errors.Is(err, unix.EBUSY) {
		if seccompNotifyBusy.CompareAndSwap(false, true) {
			log.Warningf("Another seccomp listener exists in the filter chain of the host process. " +
				"The stub threads use the slower futex loop instead of seccomp-unotify.")
		}
		return nil, nil
	}
	return f, err
}
```

Ketika `installSeccompNotify()` mengembalikan `unix.EBUSY` karena sandbox `gVisor` (`runsc`) atau sandbox `gvx` luar sudah memegang slot listener tunggal pada filter chain proses:

- `installSeccompNotifyIfFree()` menetapkan `seccompNotifyBusy` (`atomic.Bool`), mencatat satu peringatan untuk proses tersebut, dan membiarkan `t.seccompNotify == nil` untuk stub tersebut dan semua stub berikutnya.
- Di `syscallThread.detach()` (`syscall_thread_amd64.go` dan `syscall_thread_arm64.go`), `t.seccompNotify == nil` menetapkan `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) pada `amd64` (atau `regs.Regs[9] = _RUN_SYSCALL_LOOP` pada `arm64`) alih-alih `_RUN_SECCOMP_LOOP` (`6`).
- Di `syscallThread.syscall()` (`syscall_thread.go`), Sentry bagian dalam mengirim system call stub hanya melalui memori bersama dan `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Beri tahu thread syscall tentang permintaan syscall baru.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Tunggu balasan.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Karena filter `SECCOMP_RET_TRAP` pada tumpukan thread tamu dapat sangat dalam secara sewenang-wenang dan `syscallThread` kembali ke `_RUN_SYSCALL_LOOP` tanpa meminta listener notifikasi pengguna kedua, `gvx` berjalan dengan bersih di dalam `runsc` dan mendukung penyarangan rekursif (`rungvx` di dalam `rungvx`). Selain itu, platform `systrap` `gvx` menyesuaikan diri dengan kekhasan `runsc` luar, termasuk urutan fixed-map, fault code bernilai nol, `ARCH_SET_GS` yang menghapus patch luar, serta unmapping di sekitar tabel patching syscall tersegel milik Sentry luar (`0x60000` hingga `0x65000`, menghindari `EPERM` pada `munmap`/`mseal`).

> **Catatan Platform Bersarang (`docs/cli.md`)**: Selalu gunakan binary `rungvx` yang dikompilasi secara statis (`CGO_ENABLED=0`) di dalam image kontainer minimal. `rungvx` di dalam `rungvx` berfungsi pada `linux/amd64` dan `linux/arm64` (serta host macOS `hvf`, yang lebih lambat). Di dalam `runsc` Docker upstream (`--platform=kvm` dan `--platform=systrap`), eksekusi bersarang `linux/amd64` berhasil (berikan `-lockdown=false` jika build `runsc` luar Anda menolak penumpukan Landlock/seccomp bagian dalam; isolasi `runsc` luar tetap diterapkan sepenuhnya). Pada `linux/arm64`, `runsc` upstream saat ini menghilangkan `fpsimd_context` dari signal frame, sehingga menyebabkan exit code stub bagian dalam `137`.

### 2. Overlayfs Native pada Volume `ext4lite` Single-File

Untuk menghindari pemasangan `overlayfs` di atas rootfs `gofer` (`9p`/`lisafs`) kontainer gVisor luar, `-v gvx-docker:/var/lib/docker` mendukung `/var/lib/docker` dengan filesystem internal `gvx` yaitu **`ext4lite`** yang disimpan dalam satu file reguler (`gvx-docker.ext4`).

Bagi `runsc` luar, `gvx-docker.ext4` hanyalah satu file reguler yang diakses melalui `pread64(2)` dan `pwrite64(2)`. Di dalam `gvx`, `ext4lite` menyediakan filesystem `ext4` dengan jurnal JBD2, atribut diperluas `trusted.overlay.*` dan `security.capability`, node whiteout character device (`0:0`), entri direktori `d_type`, dan `RENAME_EXCHANGE`, sehingga `dockerd` bagian dalam dapat menggunakan driver penyimpanan `overlayfs` native miliknya.

### 3. `netstack` Mandiri dengan `docker0` dan `iptables-legacy`

Di dalam `gvx`, `dockerd` tidak berinteraksi dengan antarmuka jaringan atau tabel netfilter kontainer `runsc` luar. Sebaliknya:

- `dockerd` membuat bridge `docker0` dan pasangan `veth` di dalam `netstack` user-space milik `gvx`.
- Semua aturan `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) dieksekusi terhadap implementasi netfilter internal `gvx`.
- Kontainer `runc` bersarang memasang hierarki `/proc`, `/sys`, dan `/sys/fs/cgroup` mereka di dalam tabel mount `VFS2` dalam memori milik `gvx`, tanpa pernah memanggil system call `mount(2)` `runsc` luar.

---

## Memverifikasi `docker:dind` Bersarang di dalam `gVisor` (atau `gvx` dalam `gvx`)

Anda dapat memverifikasi kedua skenario (`rungvx` di dalam `runsc` pada `linux/amd64`, atau `rungvx` di dalam `rungvx` pada `linux/amd64` dan `linux/arm64`) dengan perintah berikut:

```sh
# Di dalam kontainer gVisor (runsc) luar atau kontainer rungvx luar:
mkdir -p ~/.gvx
rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done

# Verifikasi bahwa daemon Docker bagian dalam menggunakan overlayfs native (bukan vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Keluaran: Storage Driver: overlayfs

# Jalankan build multi-layer dan eksekusi kontainer bersarang
mkdir -p /tmp/nested-test && cd /tmp/nested-test
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN adduser -D -u 1001 appuser && mkdir -p /app && chown appuser:appuser /app
USER appuser
WORKDIR /app
RUN echo "nested-build-ok" > status.txt
CMD ["cat", "/app/status.txt"]
EOF

docker build -t nested-test:latest .
docker run --rm nested-test:latest
# Keluaran: nested-build-ok

kill -INT $DIND_PID
```

---

## Bacaan Lanjutan dalam Seri Ini

1. **[gvx: Menjalankan Kontainer Linux, Docker, dan Kubernetes dalam Satu Proses Tanpa Hak Istimewa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Ikhtisar `gvx` di Windows (`whpx`, `systrap`), macOS (`hvf`), dan Linux (`systrap`).
2. **[Menjalankan Docker, docker build, dan docker compose Tanpa Root atau User Namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Cara `gvx` menjalankan `docker:dind` ketika `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)`, dan `/dev/fuse` diblokir.
3. **[Menjalankan Docker-in-Docker di dalam gVisor dan Sandbox Bersarang dengan gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (artikel ini)
4. **[Lingkungan Docker Terisolasi yang Cepat untuk Rollout RL Agen AI dengan gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Cara menggunakan `gvx` dan snapshot copy-on-write `ext4lite` single-file untuk menjalankan ratusan lingkungan paralel rollout SWE-bench dan RL dengan reset 100 milidetik.
