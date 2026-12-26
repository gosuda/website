---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Lingkungan Docker Terisolasi yang Cepat untuk Rollout RL Agen AI dengan gvx
description: Cara mengoperasikan ratusan lingkungan Docker dan Kubernetes paralel yang terisolasi secara kuat dan tidak memiliki hak istimewa (unprivileged) secara aman untuk SWE-bench dan rollout reinforcement learning agen pengodean, dengan reset volume ext4lite copy-on-write dalam waktu 100 milidetik.
language: id
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Hambatan Keamanan dan Infrastruktur dalam Rollout RL Coding Agent

Pelatihan dan evaluasi software engineering agent pada berbagai benchmark dan framework reinforcement learning (RL) seperti **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl**, dan **OpenHands** memerlukan eksekusi ribuan rollout konkuren atas **kode untrusted yang dihasilkan LLM**. Dalam tugas software engineering dunia nyata, agent tidak hanya menyunting file teks: agent menjalankan `docker build`, menjalankan database dan microservice melalui `docker compose`, mengeksekusi integration test suite, dan memeriksa log container.

Pada skala rollout (128 hingga 1.024 episode konkuren per cluster), infrastruktur container yang ada menghadapi empat hambatan sistemik di bidang keamanan dan performa:

1. **Lock Contention dan State Leakage pada Host `dockerd`**: Mengarahkan ratusan worker RL konkuren ke satu `/var/run/docker.sock` host memberikan setiap agent akses setara root ke daemon host, membuat ekstraksi layer image berjalan secara serial, menghabiskan alokasi subnet `docker0`, memicu error `Another app is currently holding the xtables lock` pada `iptables` host, serta membocorkan orphan container antar-episode.
2. **Risiko Container Escape pada DinD Privileged**: Menjalankan container `docker:dind` standar memerlukan `--privileged` (`CAP_SYS_ADMIN`), yang mengekspos block device host mentah, cgroup release agent, dan kernel module kepada rollout RL yang untrusted.
3. **Keterbatasan Virtualisasi Perangkat Keras (`/dev/kvm`)**: Runtime MicroVM (`Firecracker`, `QEMU`, `Kata Containers`) mengisolasi kernel internal dengan bersih, tetapi memerlukan `/dev/kvm`. Pod Kubernetes standar tanpa nested virtualization, instans cloud bare-metal yang KVM-nya dinonaktifkan, dan sandbox `gVisor` (`runsc`) yang ada tidak dapat menjalankan microVM KVM.
4. **Latensi Reset Episode (`env.reset()`) yang Lambat**: Memulai lingkungan `docker:dind` baru serta menarik atau membuka base image untuk setiap episode RL membutuhkan waktu 10 hingga 60 detik, sehingga worker training GPU menganggur selama menunggu reset lingkungan.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, berganti nama dari `rungv` pada `v0.23`, dan Go SDK `z.gfire.dev/gvx/pkg/gvx`) menyediakan **runtime rollout yang aman, berupaya rendah, dan hemat token** yang mengatasi keempat hambatan tersebut. Setiap lingkungan rollout berjalan sebagai **satu proses user-space tanpa privilege dan terkunci sendiri** (diisolasi oleh kernel `Sentry` gVisor milik Google, `pkg/hostlockdown`, dan `netstack` dalam memori) yang seluruh state `/var/lib/docker`-nya berada di dalam **satu file `.ext4` copy-on-write (`ext4lite`)**.

> **Eksekusi Rendah Usaha dan Hemat Token untuk Agent**: Ketika `docker build` atau `docker compose` berfungsi langsung di dalam setiap episode (atau dapat di-bootstrap oleh agent dalam satu turn 3 perintah melalui `rungvx`), rollout RL tidak membuang token context window maupun step budget untuk memecahkan masalah kegagalan `service docker start`, `ulimit`, error `iptables-nft`, atau penolakan `pivot_root` oleh `runc`. Setiap token dalam trajectory diarahkan untuk menyelesaikan tugas software engineering yang sebenarnya.
>
> **Keamanan Tanpa Privilege untuk Rollout Agent yang Untrusted**: Setiap episode `gvx` mengunci proses OS host miliknya sendiri sebelum menjalankan kode guest (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` pada Linux, Seatbelt `deny default` pada macOS, Untrusted/Restricted Token + Job Object pada Windows). Bahkan jika agent RL menjalankan `docker run --privileged` atau perintah destruktif `rm -rf /` di dalam episodenya, operasi tersebut tetap terkurung secara ketat dalam kernel user-space `Sentry` dan file volume `.ext4` sementara milik episode tersebut.

---

## Arsitektur Rollout: Instans Paralel Tanpa Privilege + Snapshot Reflink

Dalam `gvx`, setiap worker rollout adalah proses OS biasa tanpa privilege dengan kernel `Sentry` gVisor sendiri, `netstack` user-space sendiri (`10.0.2.15/24`), dan volume block `ext4lite` sendiri (`ep-N.ext4`), sementara itu berbagi cache image OCI `erofs` yang bersifat read-only dan content-addressable melalui page cache host.

![Arsitektur Rollout RL Agent Paralel dengan gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Mengapa Volume `ext4lite` Berkas Tunggal Mengubah Ekonomi Reset RL

Karena filesystem `ext4lite` milik `gvx` menyimpan satu volume `ext4` ber-journal JBD2 secara utuh (termasuk direktori layer `overlayfs` milik Docker, extended attribute `trusted.overlay.*`, whiteout device node, dan metadata image) di dalam satu file reguler pada host, manajemen siklus hidup episode menjadi satu operasi file:

1. **`env.reset()` 100 Milidetik melalui `cp --reflink=always`**:
   - Anda membangun file `golden-docker.ext4` sekali saja yang berisi base image yang sudah di-pull sebelumnya (`python:3.11`, `postgres:16`, `redis:7`, atau base image `SWE-bench` spesifik tugas).
   - Pada awal setiap episode RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (pada XFS, Btrfs, ZFS, atau macOS APFS) membuat clone Copy-on-Write yang independen dalam waktu kurang dari 100 milidetik tanpa menyalin blok disk yang mendasarinya.
   - Hanya blok 4 KiB yang diubah selama episode tertentu yang memakan ruang disk tambahan, dan `size=` membatasi pertumbuhan volume per episode sehingga build yang tidak terkendali tidak dapat memenuhi disk worker.
2. **Teardown Tanpa Residu (`env.close()`)**:
   - Menghentikan proses `rungvx` (`sb.Close()` pada Go) dan menghapus tautan `ep-0042.ext4` membebaskan 100% proses, socket jaringan, mount, dan penyimpanan milik episode dalam sekitar 10 milidetik. Tidak ada yang pernah di-mount pada mount table kernel host atau didaftarkan pada cgroup host.

---

## Alur Kerja Langkah demi Langkah: Snapshot `.ext4` Golden dan Reset Episode Cepat

Anda dapat memasang `rungvx` pada setiap node worker rollout dengan cara mengunduh binary prebuilt yang telah diattestasi SLSA dari [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` lalu memverifikasi `rungvx-${VERSION}-linux-amd64.tar.gz` dengan `--bundle "rungvx-${VERSION}.sigstore.json"`) atau dengan menjalankan `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Langkah 1: Membuat Volume `docker:dind` Golden Sekali Saja

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Jalankan instance seed docker:dind yang didukung oleh golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Isi awal base image dan build cache di dalam golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Hentikan instance seed secara halus agar ext4lite melakukan flush dan kompaksi image
kill -INT $SEED_PID
wait $SEED_PID
```

### Langkah 2: Menjalankan Episode RL Paralel dalam 100 Milidetik

Setiap worker rollout paralel melakukan clone `golden-docker.ext4` melalui reflink dan menjalankan instance `docker:dind` yang terisolasi dengan semua image sudah tersedia di `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clone Copy-on-Write instan (~100 ms pada XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Jalankan episode terisolasi tanpa privilege dengan RAM 4 GiB, 2 CPU, batas PID/disk, dan isolasi LAN
LOG="/tmp/gvx-${EPISODE_ID}.log"
rungvx run \
  -m 4g --cpus 2 --pids-limit 512 \
  -isolate-lan \
  -p "unix:${SOCK}:2375" \
  --mount "type=volume,src=/srv/rl-episodes/${EPISODE_ID}.ext4,dst=/var/lib/docker,size=10g" \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >"$LOG" 2>&1 </dev/null &
EP_PID=$!

export DOCKER_HOST="unix://${SOCK}"
for i in $(seq 1 100); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$EP_PID" 2>/dev/null || { cat "$LOG" >&2; exit 1; }
  sleep 0.2
done

# Di dalam worker rollout, image langsung tersedia tanpa pull melalui jaringan
docker images

# Teardown episode setelah perhitungan reward (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Melampaui Clone Disk: Warm Checkpoint, Overlay Volume CoW, dan Kontrol Egress

Rilis `gvx` terbaru menambahkan tiga primitif yang dirancang untuk fleet evaluasi berkepadatan tinggi:

- **Warm Process Snapshot (`rungvx checkpoint` / `rungvx restore`)**: Buka terlebih dahulu `-checkpoint-dir` dan control socket (`-S`) untuk menyimpan memori, process tree, mount, dan state jaringan sandbox yang sedang berjalan ke dalam sebuah bundle, lalu lanjutkan di proses baru yang terkunci; cara ini menghindari cold startup untuk lingkungan evaluasi yang sudah dipanaskan sebelumnya.
- **Copy-on-Write Volume Overlay (`--mount type=overlay`) & Volume Ephemeral**: Untuk repositori benchmark read-only, dataset, atau package cache bersama (bahkan pada filesystem tanpa dukungan reflink), ratusan worker dapat berbagi satu volume `.ext4` dasar read-only dengan `LOCK_SH` di bawah `tmpfs` ephemeral atau upper branch persisten (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Simpan `/var/lib/docker` pada volume `ext4lite` reflinked secara langsung agar driver `overlayfs` internal Docker memiliki filesystem upper yang bukan overlay. Gunakan `--mount type=volume,ephemeral,size=4g,dst=/scratch` untuk disk scratch terbatas yang dibersihkan otomatis.
- **Kontrol Langsung (`gvx-ctrl/2`) & Firewall NAT Host**: Lampirkan `-S` untuk menjalankan `rungvx exec`, `cp`, `stats`, dan `update` secara langsung, serta menerapkan allowlist per episode di luar guest dengan `--nat-policy-file` (ditambah `-isolate-lan` dan batas bandwidth `--net-tx-bps`/`--net-rx-bps`).

---

## Pool Rollout Terprogram Menggunakan Go SDK `z.gfire.dev/gvx/pkg/gvx`

Jika server lingkungan RL atau harness evaluasi Anda ditulis dalam Go (atau memanggil daemon rollout Go melalui gRPC), Anda dapat mengelola episode container paralel secara langsung melalui `z.gfire.dev/gvx/pkg/gvx`. Perlu diperhatikan trade-off lockdown host: `gvx.New` menerapkan lockdown host tingkat proses yang tidak dapat dibatalkan secara default, sehingga **untuk confinement host tiga-cincin yang ketat per episode, jalankan satu subprocess `rungvx` per episode**; ketika menjalankan beberapa episode di dalam satu proses worker Go yang berjalan lama, gunakan satu `LayerCache` bersama (caching verifikasi `.erofs.id` persisten `v0.25+`) dan atur `DisableHostLockdown: true`:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"z.gfire.dev/gvx/pkg/gvx"
	"z.gfire.dev/gvx/pkg/oci"
)

func runEpisode(ctx context.Context, cache *oci.LayerCache, goldenExt4, scratchDir string, epID int) error {
	epExt4 := filepath.Join(scratchDir, fmt.Sprintf("ep-%04d.ext4", epID))
	defer os.Remove(epExt4)

	// 1. Clone reflink volume ext4lite golden
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Terapkan timeout wall-clock per episode
	epCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sb, err := gvx.New(epCtx, gvx.Config{
		Platform:               gvx.PlatformAuto,
		NetworkMode:            gvx.NetModeNAT,
		IsolateLAN:             true,
		NetRaw:                 true,
		AllowPacketSocketWrite: true,
		AllowSUID:              true,
		LayerCache:             cache,
		// Wajib saat menjalankan beberapa episode dalam satu proses host
		// (untuk full three-ring host lockdown per episode, jalankan rungvx per episode).
		DisableHostLockdown: true,
		OCIImage:            "docker:dind",
		Entrypoint:          []string{"sh", "-c"},
		EntrypointSet:       true,
		Cmd: []string{
			"dockerd-entrypoint.sh --tls=false >/var/log/dockerd.log 2>&1 & " +
				"until docker info >/dev/null 2>&1; do sleep 0.2; done && " +
				"docker run --rm python:3.11-slim python -c 'print(6 * 7)'",
		},
		Envv: []string{"DOCKER_TLS_CERTDIR="},
		Mounts: []gvx.Mount{
			{
				Kind:      gvx.MountVolume,
				ImagePath: epExt4,
				GuestPath: "/var/lib/docker",
				SizeBytes: 10 << 30, // batas pertumbuhan 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // batas 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 task guest
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return fmt.Errorf("init episode %d: %w", epID, err)
	}
	defer sb.Close()

	exitCode, err := sb.Run(epCtx)
	if err != nil {
		return fmt.Errorf("run episode %d: %w", epID, err)
	}

	log.Printf("episode %d finished: exit=%d stdout=%q", epID, exitCode, stdout.String())
	return nil
}

func main() {
	ctx := context.Background()
	cache, err := gvx.NewLayerCache("")
	if err != nil {
		log.Fatal(err)
	}
	if err := runEpisode(ctx, cache, "/srv/rl-snapshots/golden-docker.ext4", "/srv/rl-episodes", 1); err != nil {
		log.Fatal(err)
	}
}
```

---

## Perbandingan Runtime Sandbox RL Agent

| Metrik / Persyaratan                                      | `dockerd` Host Bersama            | `docker:dind` Privileged | Firecracker / KVM MicroVM      | `gVisor` Standar (`runsc`)        | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Memerlukan `root` host atau `--privileged`**            | Ya (`docker.sock` = root)         | Ya (`--privileged`)      | Memerlukan `/dev/kvm` + setup `TAP` | Ya (atau `userns` + `mount`)  | **Tidak (satu proses tanpa privilege)**                    |
| **Berjalan di dalam Pod K8s tanpa privilege / `runsc` yang ada** | Tidak                      | Tidak                    | Tidak (tanpa `/dev/kvm`)       | Gagal (`EBUSY` pada seccomp bersarang) | **Ya (fallback loop futex otomatis)**                 |
| **Mendukung `docker build` & `docker compose` di dalam**  | Berbagi daemon host               | Ya                       | Ya                             | Gagal tanpa penyesuaian DinD host | **Ya (`overlayfs` pada `ext4lite`)**                       |
| **Isolasi jaringan per episode**                          | `docker0` / lock `xtables` bersama | Namespace terpisah      | NIC VM terpisah                | Netns terpisah                    | **`netstack` terisolasi + kebijakan NAT host**             |
| **Latensi reset episode hangat (`env.reset()`)**          | 5 dtk hingga 30 dtk (prune container/volume) | 10 dtk hingga 60 dtk (daemon dingin) | ~150 ms (snapshot VM) | 5 dtk hingga 20 dtk              | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Pengembangan lokal lintas platform (Windows / macOS / Linux)** | Memerlukan VM Linux        | Memerlukan VM Linux      | Hanya KVM Linux                | Hanya Linux                       | **Native pada Windows, macOS, Linux, dan Android**         |

---

## Bacaan Lanjutan dalam Seri Ini

1. **[gvx: Menjalankan Linux Container, Docker, dan Kubernetes dalam Satu Proses Tanpa Privilege](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Penjelasan arsitektur lengkap `gvx` di Windows (`whpx`, `systrap`), macOS (`hvf`), dan Linux (`systrap`).
2. **[Menjalankan Docker, docker build, dan docker compose Tanpa Root atau User Namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Panduan bootstrap cepat 3 langkah dan pemecahan masalah ketika `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)`, dan `/dev/fuse` diblokir.
3. **[Menjalankan Docker-in-Docker di dalam gVisor dan Sandbox Bersarang dengan gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Pembahasan mendalam mengenai alasan `docker.io` dan `runsc` bersarang gagal di dalam `gVisor` (`runsc`) serta cara `gvx` beralih ke loop futex `_RUN_SYSCALL_LOOP` ketika terjadi `EBUSY`.
4. **[Lingkungan Docker Terisolasi yang Cepat untuk Rollout RL Agent AI dengan gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (postingan ini)
