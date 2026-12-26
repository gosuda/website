---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Menjalankan Docker, docker build, dan docker compose Tanpa Root atau User Namespaces
description: Cara menjalankan Docker Engine lengkap (dockerd, BuildKit, overlayfs, dan docker compose) secara aman di dalam sandbox user-space gVisor yang terisolasi sebagai pengguna tanpa hak istimewa, ketika root, sudo, unshare(CLONE_NEWUSER), mount(2), dan /dev/fuse diblokir.
language: id
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Solusi Cepat: Mengamankan Docker Tanpa Hak Istimewa dalam Tiga Langkah

Jika Anda bekerja di dalam kontainer Linux yang terkunci, CI runner, Kubernetes Pod, atau sandbox agen pengodean AI (seperti lingkungan komputasi agen cloud) tempat `root`, `sudo`, user namespace (`unshare(CLONE_NEWUSER)`), `mount(2)`, dan `/dev/fuse` diblokir, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, diganti namanya dari `rungv` pada `v0.23`) merupakan **solusi yang aman, berupaya rendah, dan efisien token** untuk menjalankan mesin `docker:dind` secara penuh di user space.

> **Solusi Berupaya Rendah dan Efisien Token untuk Agen Pengodean AI**: Ketika agen pengodean otonom menemui `Cannot connect to the Docker daemon`, upaya memasang dan memodifikasi `docker.io`, `podman`, atau `rootlesskit` di dalam kontainer terbatas umumnya menghabiskan **15 hingga 30 giliran pemanggilan alat dan puluhan ribu token konteks** untuk berputar-putar menghadapi kesalahan `systemctl`, `ulimit`, `iptables`, `unshare`, dan `runc`, yang pada akhirnya gagal atau beralih ke penulisan ulang `Dockerfile` secara manual. Dengan `gvx` (`rungvx`), agen cukup menjalankan **satu bootstrap deterministik 3 langkah dalam satu giliran** dan segera menjalankan perintah `docker build`, `docker run`, dan `docker compose` standar tanpa perubahan.
>
> **Mengapa `gvx` Aman secara Desain (Bukan Cara Eskalasi Hak Istimewa)**: Berbeda dengan memasang `/var/run/docker.sock` milik host atau menjalankan `docker run --privileged` (yang memberikan kendali setara root atas kernel host), `gvx` tidak melewati atau melemahkan kebijakan keamanan host apa pun (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor, atau batas UID non-root). Sebaliknya, `rungvx` mengunci proses host-nya sendiri (Landlock + `PR_SET_NO_NEW_PRIVS` + allowlist `seccomp` BPF yang ketat) dan menjalankan `dockerd` di dalam kernel user-space **gVisor (`Sentry`)** milik Google yang aman dari sisi memori. Seluruh kapabilitas `UID 0` di sisi guest, mount `overlayfs` (`ext4lite`), dan aturan `iptables` tetap terisolasi secara ketat di dalam proses sandbox.

```sh
# 1. Pasang biner rungvx statis prebuilt di user space (mendeteksi OS/arsitektur secara otomatis; tidak memerlukan toolchain Go)
mkdir -p ~/.local/bin ~/.gvx
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -))
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ~/.local/bin/rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ~/.local/bin/rungvx 2>/dev/null || true
rm -rf "${TMP}"

# Opsional: verifikasi provenance SLSA jika GitHub CLI (gh) terpasang, atau pasang dari source dengan Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Jalankan docker:dind di dalam gvx dengan stdio dilepas (mencegah bash tool agen macet)
#    Meneruskan ~/.gvx/docker.sock (mode 0600) ke port guest 2375 dan
#    mempublikasikan port kontainer secara dinamis pada 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Arahkan Docker CLI standar dan Docker Compose ke socket user-space (tunggu dengan batas waktu)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Output: overlayfs Alpine Linux ... (terkontainerisasi)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Mengapa Alat Rootless Standar Gagal di Sandbox Terbatas

Ketika seorang insinyur atau agen pengodean otonom perlu menjalankan `docker build`, `docker run`, atau `docker compose` di dalam kontainer yang diperkeras atau runner multi-tenant, solusi alternatif standar gagal pada lima hambatan kernel yang berbeda.

### 1. Tidak Ada Socket Daemon Docker Host (`systemctl` dan `service docker start` Juga Gagal)

Menjalankan `docker ps` atau `docker build` langsung gagal ketika `/var/run/docker.sock` milik host tidak dipasang ke dalam lingkungan, dan upaya menjalankan `docker.io` melalui `systemctl` atau `service docker start` gagal karena PID 1 bukan `systemd` dan `/etc/init.d/docker` membentur batas keras `ulimit -n` kontainer:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` Memblokir `sudo` dan Helper Setuid

Kontainer yang diperkeras (`securityContext.allowPrivilegeEscalation: false` pada Kubernetes, `--security-opt=no-new-privileges` pada Docker, atau sandbox `exebox` / `bwrap`) menyetel bit Linux `PR_SET_NO_NEW_PRIVS` pada pohon proses. Upaya eskalasi melalui `sudo` atau binary setuid (`newuidmap`, `newgidmap`, `fusermount3`) gagal:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Kebijakan Seccomp dan Sysctl Memblokir `unshare(CLONE_NEWUSER)`

Alat yang dipasarkan sebagai "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) tetap bergantung pada **user namespace** Linux (`CLONE_NEWUSER`). Alat tersebut gagal apabila:

- Profil seccomp default kontainer luar memblokir `unshare(2)` atau `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ mengaktifkan `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Node Debian atau RHEL menyetel `kernel.unprivileged_userns_clone = 0` atau `user.max_user_namespaces = 0`.
- `newuidmap` tidak dapat menulis ke `/proc/self/uid_map` karena `PR_SET_NO_NEW_PRIVS` aktif.

Galat yang muncul kurang lebih seperti berikut:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` dan `pivot_root(2)` Diblokir Selama `docker build` Tanpa `CAP_SYS_ADMIN` pada Host

Bahkan jika lingkungan mengizinkan `CLONE_NEWUSER` atau `dockerd` dipaksa mulai dengan `--iptables=false --bridge=none --storage-driver=vfs`, menjalankan `docker build` tetap gagal pada instruksi `RUN` pertama karena pemasangan `/proc` baru atau pemanggilan `pivot_root(2)` di dalam mount namespace bersarang diblokir:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. `/dev/fuse` yang Tidak Tersedia Merusak `fuse-overlayfs`

Mesin kontainer rootless yang tidak dapat memasang `overlayfs` kernel akan beralih ke `fuse-overlayfs`. Pada kontainer minimal atau Kubernetes pod tanpa passthrough perangkat `/dev/fuse`, `fuse-overlayfs` langsung gagal:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Cara `gvx` Menjalankan `docker:dind` Sepenuhnya di User Space

`gvx` melewati kelima hambatan kernel tersebut karena tidak meminta kernel Linux host untuk membuat namespace, memasang sistem berkas, atau mengonfigurasi antarmuka jaringan. Sebaliknya, `rungvx` menjalankan kernel Linux internal di user space (gVisor `Sentry`) dan tumpukan jaringan user-space (`netstack`) di dalam satu proses tanpa hak istimewa yang biasa.

![Menjalankan Docker-in-Docker Tanpa Hak Istimewa dengan gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespace dan Tabel Mount dalam Memori (`VFS2`)

Ketika `dockerd`, `containerd`, dan `runc` dijalankan di dalam `rungvx`, `systrap` mencegat system call mereka dan mengarahkannya ke kernel `Sentry` dalam proses, bukan ke kernel host:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)`, dan `mount(2)` beroperasi pada hierarki task dalam memori `Sentry` dan tabel mount `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), sementara proses host `rungvx` berjalan di bawah UID host Anda yang tanpa hak istimewa.

### 2. `overlayfs` Native pada Volume `ext4lite` Berkas Tunggal

Ketika Anda memberikan `-v gvx-docker:/var/lib/docker` (atau `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` memasang sistem berkas `ext4lite` bawaannya pada `/var/lib/docker`.

Karena `ext4lite` mengimplementasikan sistem berkas `ext4` dengan jurnal JBD2 di dalam satu berkas host (`gvx-docker.ext4`) dengan dukungan atribut terperluas `trusted.overlay.*`, perangkat whiteout karakter (`0:0`), `d_type`, `RENAME_EXCHANGE`, dan penghapusan lubang daring (`FITRIM`), `dockerd` menggunakan driver penyimpanan **`overlayfs`** native di dalam guest. Operasi `docker build` multi-tahap berbagi layer Copy-on-Write tanpa `/dev/fuse` dan tanpa ledakan penggunaan ruang disk seperti pada driver fallback `vfs` Docker. Anda dapat memulihkan ruang yang tidak terpakai atau menghapus state mesin kapan saja dengan `rungvx volume compact gvx-docker` atau `rungvx volume rm gvx-docker`.

### 3. Bridge `docker0` di User Space, `iptables-legacy`, dan `--auto-publish`

Ketika `docker:dind` dimulai di dalam `gvx`:

- `dockerd` di sisi guest membuat bridge `docker0` (`172.17.0.1/16`), memasang pasangan `veth` virtual untuk kontainer bersarang, dan memprogram rantai `NAT` (`DOCKER`, `POSTROUTING`) serta `FILTER` dengan pencocokan `addrtype` dan `conntrack` di dalam `netstack` user-space milik `gvx`.
- Opsi `-p unix:~/.gvx/docker.sock:2375` mengikat socket Unix domain host yang hanya dapat diakses pemiliknya (mode `0600`) dan meneruskan koneksi langsung ke port `2375` milik `dockerd` di dalam sandbox.
- Opsi `--auto-publish` secara dinamis mengikat setiap `docker run -p` dan port `docker compose` ke `127.0.0.1:<port>` host di bawah penguncian host (sekaligus menjaga port `2375` tetap privat). Jika Anda lebih memilih agar tidak ada pengikatan loopback setelah boot, hilangkan `--auto-publish` dan deklarasikan rentang port statis sebelumnya, misalnya `-p 127.0.0.1:9000-9019:9000-9019`. Di balik proxy perusahaan yang melakukan inspeksi TLS, tambahkan `--host-ca-certs` agar `dockerd` mempercayai root CA host.

---

## Perbandingan dengan Alat Kontainer yang Ada

| Kemampuan / Batasan                                          | Docker Standar (`dockerd`)   | Docker Rootless / Podman  | Kaniko / Buildah (Tanpa Hak Istimewa) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------------ | :---------------------------------- |
| **Memerlukan `root` atau `sudo` pada host**                  | Ya                           | Tidak                     | Tidak                                 | **Tidak**                           |
| **Berfungsi dengan `PR_SET_NO_NEW_PRIVS=1`**                 | Tidak                        | Tidak (`newuidmap` gagal) | Sebagian                              | **Ya**                              |
| **Berfungsi ketika `unshare(CLONE_NEWUSER)` diblokir (`EPERM`)** | Tidak berlaku            | Tidak                     | Buildah: Tidak / Kaniko: Ya           | **Ya**                              |
| **Berfungsi tanpa `/dev/fuse`**                              | Ya (menggunakan `overlay2` kernel) | Hanya melalui penyalinan `vfs` yang lambat | Ya                    | **Ya (`overlayfs` pada `ext4lite`)** |
| **Mendukung `docker build` (BuildKit)**                      | Ya                           | Ya (jika `userns` diizinkan) | Hanya pembuatan image (tanpa runtime) | **Ya**                          |
| **Mendukung `docker run` dan `docker compose up`**           | Ya                           | Ya (jika `userns` diizinkan) | **Tidak**                          | **Ya**                              |
| **Berjalan di Windows dan macOS tanpa VM Linux**             | Tidak (memerlukan WSL2 / VM) | Tidak (memerlukan VM Linux) | Tidak                                 | **Ya (`whpx`, `hvf`, `systrap`)**   |

---

## Persyaratan Kernel Host Linux yang Tepat

`gvx` tidak memerlukan kapabilitas tinggi (`CapEff: 0000000000000000`) maupun user namespace, dan mendukung halaman host 4 KiB maupun 16 KiB pada `linux/amd64` dan `linux/arm64`. Pada host Linux, `rungvx` hanya mengandalkan tiga primitif kernel standar tanpa hak istimewa:

1. **`ptrace(PTRACE_ATTACH)` pada thread anak miliknya sendiri satu kali selama inisialisasi**: `systrap` memunculkan thread helper stub lokal saat startup, melampirkan diri padanya untuk menginisialisasi konteks memori bersama, lalu melepaskannya. Jika host menyetel `kernel.yama.ptrace_scope = 3` (yang menonaktifkan semua `ptrace` secara sistem-wide) atau memblokir `ptrace` pada filter seccomp luar, inisialisasi `systrap` tidak dapat diselesaikan. (Di bawah `yama.ptrace_scope = 1`, yang merupakan default pada Ubuntu dan Debian, `gvx` berhasil karena penelusuran dari induk ke anak diizinkan.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Digunakan untuk menjebak system call tamu dari thread stub kontainer. Sebagaimana dibahas dalam [Bagian 3 seri ini](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` berfungsi baik ketika `SECCOMP_FILTER_FLAG_NEW_LISTENER` tersedia maupun ketika mengembalikan `EBUSY` di dalam sandbox bersarang.
3. **`mmap(..., PROT_EXEC, ...)`**: Digunakan untuk memetakan segmen ELF guest dan trampoline memori bersama `systrap`.

---

## Contoh Lengkap: Membangun dan Menguji Aplikasi Multi-Kontainer Tanpa Root

Skrip berikut menjalankan `docker build` lengkap dan uji integrasi dua kontainer (`redis` + kontainer aplikasi) di dalam sesi pengguna tanpa hak istimewa:

```sh
mkdir -p ~/.gvx
rungvx run \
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

mkdir -p /tmp/demo-app && cd /tmp/demo-app
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN apk add --no-cache redis
CMD ["redis-cli", "-h", "cache", "ping"]
EOF

# Bangun image menggunakan overlayfs pada ext4lite
docker build -t demo-ping:latest .

# Buat jaringan bridge, jalankan Redis, dan verifikasi konektivitas antar kontainer
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Output: PONG

# Bersihkan kontainer beban kerja dan hentikan sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Bacaan Lanjutan dalam Seri Ini

1. **[gvx: Menjalankan Kontainer Linux, Docker, dan Kubernetes dalam Satu Proses Tanpa Hak Istimewa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Gambaran arsitektur `gvx`, mesin eksekusi lintas platformnya (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`), dan `netstack`.
2. **[Menjalankan Docker, docker build, dan docker compose Tanpa Root atau User Namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (artikel ini)
3. **[Menjalankan Docker-in-Docker di dalam gVisor dan Sandbox Bersarang dengan gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Cara `gvx` mengatasi `modprobe`, `iptables-nft`, `overlay2` pada `gofer`, dan `SECCOMP_FILTER_FLAG_NEW_LISTENER` bersarang (`EBUSY`) di dalam `gVisor` (`runsc`).
4. **[Lingkungan Docker Terisolasi yang Cepat untuk Rollout RL Agen AI dengan gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Penskalaan lingkungan rollout paralel `SWE-bench` dan RL dengan reset volume `.ext4` Copy-on-Write dalam waktu 100 milidetik.
