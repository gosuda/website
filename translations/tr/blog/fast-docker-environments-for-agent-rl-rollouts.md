---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: gvx ile AI Agent RL Rollouts için Hızlı ve İzole Docker Ortamları
description: SWE-bench ve kodlama ajanı pekiştirmeli öğrenme rollout'ları için, yüz-100 milisaniyelik kopyala-yazarken-kopyala (copy-on-write) ext4lite hacim sıfırlamalarıyla, yüzlerce paralel, güçlü şekilde izole edilmiş ve ayrıcalıksız Docker ve Kubernetes ortamını güvenli bir şekilde nasıl çalıştırabilirsiniz?
language: tr
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Kodlama Ajanı RL Rollout'larında Güvenlik ve Altyapı Darboğazı

**SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** ve **OpenHands** gibi benchmark'lar ve reinforcement learning (RL) çerçeveleri üzerinden yazılım mühendisliği ajanlarını eğitmek ve değerlendirmek, güvenilmeyen, LLM tarafından üretilmiş kodun binlerce eşzamanlı rollout'unun yürütülmesini gerektirir. Gerçek dünya yazılım mühendisliği görevlerinde bir ajan yalnızca metin dosyalarını düzenlemez: `docker build` çalıştırır, `docker compose` aracılığıyla veritabanları ve mikro servisler başlatır, entegrasyon test paketlerini yürütür ve container günlüklerini inceler.

RL rollout ölçeğinde (küme başına 128 ila 1.024 eşzamanlı episode), mevcut container altyapısı dört sistemik güvenlik ve performans darboğazıyla karşılaşır:

1. **Host `dockerd` Kilit Çekişmesi ve Durum Sızıntısı**: Yüzlerce eşzamanlı RL worker'ını tek bir host `/var/run/docker.sock` soketine yönlendirmek, her ajana host daemon'ına root eşdeğeri erişim verir, image katmanı çıkarmayı seri hale getirir, `docker0` alt ağ tahsislerini tüketir, host `iptables` üzerinde `Another app is currently holding the xtables lock` hatalarını tetikler ve episode'lar arasında yetim container'ların sızmasına neden olur.
2. **Ayrıcalıklı DinD Container Kaçış Riski**: Standart `docker:dind` container'ları `--privileged` (`CAP_SYS_ADMIN`) gerektirir; bu da ham host blok aygıtlarını, cgroup release agent'larını ve kernel modüllerini güvenilmeyen RL rollout'larına açar.
3. **Donanım Sanallaştırma (`/dev/kvm`) Kısıtları**: MicroVM çalışma zamanları (`Firecracker`, `QEMU`, `Kata Containers`) iç kernel'leri temiz biçimde izole eder, ancak `/dev/kvm` gerektirirler. İç içe sanallaştırması olmayan standart Kubernetes pod'ları, KVM'nin devre dışı olduğu bare-metal bulut instance'ları ve mevcut `gVisor` (`runsc`) sandbox'ları KVM microVM'lerini başlatamaz.
4. **Yavaş Episode Sıfırlama (`env.reset()`) Gecikmesi**: Her RL episode için yeni bir `docker:dind` ortamı başlatmak ve temel image'ları çekmek veya açmak 10 ila 60 saniye sürer; bu süre boyunca GPU eğitim worker'ları ortam sıfırlamasını beklerken boşta kalır.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, `v0.23` sürümünde `rungv` adından yeniden adlandırılmış, ve `z.gfire.dev/gvx/pkg/gvx` Go SDK), dört darboğazın tamamını çözen **güvenli, düşük çabalı, token açısından verimli bir rollout çalışma zamanı** sağlar. Her rollout ortamı, **tek bir ayrıcalıksız, kendi kendini kilitleyen kullanıcı alanı süreci** olarak çalışır (Google'ın gVisor `Sentry` kerneli, `pkg/hostlockdown` ve bellek içi bir `netstack` ile izole edilmiş); tüm `/var/lib/docker` durumu **tek bir copy-on-write `.ext4` dosyasında (`ext4lite`)** bulunur.

> **Ajanlar için Düşük Çabalı, Token Açısından Verimli Yürütme**: Her episode içinde `docker build` veya `docker compose` kutudan çıktığı gibi çalıştığında (ya da ajan tarafından `rungvx` ile tek bir 3 komutluk turda başlatılabildiğinde), RL rollout'ları `service docker start` `ulimit` hatalarını, `iptables-nft` hatalarını veya `runc` `pivot_root` reddetmelerini gidermek için bağlam penceresi token'larını ya da adım bütçelerini harcamaz. Trajectory'deki her token, gerçek yazılım mühendisliği görevini çözmeye yönelir.
>
> **Güvenilmeyen Ajan Rollout'ları için Sıfır Ayrıcalık Güvenliği**: Her `gvx` episode'u, guest kodunu çalıştırmadan önce kendi host işletim sistemi sürecini kilitler (Linux'ta Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`, macOS'te Seatbelt `deny default`, Windows'ta Untrusted/Restricted Token + Job Object). Bir RL ajanı episode'u içinde `docker run --privileged` veya yıkıcı `rm -rf /` komutlarını çalıştırsa bile, bu işlemler kesinlikle o episode'un kullanıcı alanı `Sentry` kerneli ve geçici `.ext4` volume dosyasıyla sınırlı kalır.

---

## Rollout Mimarisi: Paralel Ayrıcalıksız Instance'lar + Reflink Snapshot'lar

`gvx` içinde her rollout worker'ı, kendi gVisor `Sentry` kerneli, kendi kullanıcı alanı `netstack`'i (`10.0.2.15/24`) ve kendi `ext4lite` blok volume'u (`ep-N.ext4`) ile birlikte çalışan sıradan bir ayrıcalıksız OS sürecidir; aynı zamanda host page cache'i üzerinde salt okunur, içerik adresli bir `erofs` OCI image önbelleğini paylaşır.

![gvx ile Paralel Ajan RL Rollout Mimarisi](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Tek Dosyalı `ext4lite` Volume'lerin RL Sıfırlama Ekonomisini Neden Değiştirdiği

`gvx`'in `ext4lite` dosya sistemi, tüm JBD2 journal'lı `ext4` volume'unu (Docker'ın `overlayfs` katman dizinleri, `trusted.overlay.*` genişletilmiş öznitelikleri, whiteout aygıt düğümleri ve image metadata'sı dahil) tek bir normal host dosyası içinde sakladığı için episode yaşam döngüsü yönetimi tek bir dosya işlemine dönüşür:

1. **`cp --reflink=always` ile 100 Milisaniyelik `env.reset()`**:
   - Önceden çekilmiş temel image'ları (`python:3.11`, `postgres:16`, `redis:7` veya göreve özgü `SWE-bench` temel image'ları) içeren `golden-docker.ext4` dosyasını bir kez oluşturursunuz.
   - Her RL episode'un başlangıcında, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` komutu (XFS, Btrfs, ZFS veya macOS APFS üzerinde) temel disk bloklarını kopyalamadan 100 milisaniyenin altında bağımsız bir Copy-on-Write klon oluşturur.
   - Yalnızca o belirli episode sırasında kirlenen 4 KiB bloklar ek disk alanı tüketir ve `size=` sınırı, episode başına volume büyümesini sınırlar; böylece kontrolden çıkmış bir build worker diskini dolduramaz.
2. **Sıfır Artıklı Kapatma (`env.close()`)**:
   - `rungvx` sürecini sonlandırmak (Go'da `sb.Close()`) ve `ep-0042.ext4` dosyasının bağlantısını kaldırmak, episode'un tüm süreçlerini, ağ soketlerini, mount'larını ve depolamasını yaklaşık 10 milisaniyede %100 geri kazanır. Host kernel'in mount tablosunda hiçbir şey mount edilmez ve host cgroup'larına hiçbir şey kaydedilmez.

---

## Adım Adım İş Akışı: Golden `.ext4` Snapshot ve Hızlı Episode Sıfırlama

`rungvx`'i her rollout worker düğümüne ya SLSA ile doğrulanmış hazır binary'yi [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) üzerinden indirerek (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` ve `rungvx-${VERSION}-linux-amd64.tar.gz` dosyasını `--bundle "rungvx-${VERSION}.sigstore.json"` ile doğrulayarak) ya da `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` komutunu çalıştırarak (Go `1.27.4+`) kurabilirsiniz.

### Adım 1: Golden `docker:dind` Volume'unu Bir Kez Oluşturun

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. golden-docker.ext4 ile desteklenen bir seed docker:dind instance'ı başlatın
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Temel image'ları ve build önbelleğini golden-docker.ext4 içinde önceden doldurun
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. ext4lite'ın image'ı boşaltıp sıkıştırabilmesi için seed instance'ını nazikçe durdurun
kill -INT $SEED_PID
wait $SEED_PID
```

### Adım 2: 100 Milisaniyede Paralel RL Episode'larını Başlatın

Her paralel rollout worker'ı `golden-docker.ext4` dosyasını reflink ile klonlar ve tüm image'ları zaten `/var/lib/docker` içinde bulunan izole bir `docker:dind` instance'ı başlatır:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Anlık Copy-on-Write klonu (XFS/Btrfs/APFS üzerinde ~100 ms)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# 4 GiB RAM, 2 CPU, PID/disk sınırları ve LAN izolasyonu ile izole ayrıcalıksız episode'u başlatın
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

# Ağ çekmeye gerek kalmadan image'lar rollout worker'ı içinde hemen kullanılabilir
docker images

# Ödül hesaplamasından sonra episode kapatma (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Disk Klonlarının Ötesinde: Sıcak Checkpoint'ler, CoW Volume Overlay'ler ve Egress Kontrolü

Son `gvx` sürümleri, yüksek yoğunluklu değerlendirme filoları için üç ilkel ekler:

- **Sıcak Process Snapshot'ları (`rungvx checkpoint` / `rungvx restore`)**: Canlı bir sandbox'ın belleğini, process ağacını, mount'larını ve ağ durumunu bir bundle'a kaydetmek ve onu yeni bir kilitli süreçte sürdürmek için `-checkpoint-dir` ve bir kontrol soketini (`-S`) önceden açın; böylece önceden ısıtılmış değerlendirme ortamları için soğuk başlatmadan kaçınılır.
- **Copy-on-Write Volume Overlay'leri (`--mount type=overlay`) ve Geçici Volume'ler**: Paylaşılan salt okunur benchmark repo'ları, veri setleri veya paket önbellekleri için (reflink desteği olmayan dosya sistemlerinde bile), yüzlerce worker tek bir `LOCK_SH` salt okunur temel `.ext4` volume'unu geçici bir `tmpfs` veya kalıcı bir üst dal altında paylaşabilir (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Docker'ın iç `overlayfs` sürücüsünün overlay olmayan bir üst dosya sistemine sahip olması için `/var/lib/docker` dizinini doğrudan reflink'lenmiş bir `ext4lite` volume'unda tutun. Otomatik temizlenen sınırlı geçici diskler için `--mount type=volume,ephemeral,size=4g,dst=/scratch` kullanın.
- **Canlı Kontrol (`gvx-ctrl/2`) ve Host NAT Güvenlik Duvarları**: `rungvx exec`, `cp`, `stats` ve canlı `update` çalıştırmak için `-S` ekleyin ve `--nat-policy-file` (artı `-isolate-lan` ve `--net-tx-bps`/`--net-rx-bps` bant genişliği sınırları) ile misafirin dışında episode başına izin listeleri uygulayın.

---

## `z.gfire.dev/gvx/pkg/gvx` Go SDK ile Programatik Rollout Havuzu

RL ortam sunucunuz veya değerlendirme harness'iniz Go ile yazılmışsa (ya da gRPC üzerinden bir Go rollout daemon'ını çağırıyorsa), paralel container episode'larını doğrudan `z.gfire.dev/gvx/pkg/gvx` üzerinden yönetebilirsiniz. Host kilitleme ödünleşimine dikkat edin: `gvx.New` varsayılan olarak geri döndürülemez bir process çapında host kilitlemesi uygular; bu nedenle episode başına katı üç halkalı host sınırlaması için **her episode için bir `rungvx` alt süreci başlatın**; uzun ömürlü tek bir Go worker süreci içinde birden fazla episode çalıştırırken tek bir `LayerCache` paylaşın (`v0.25+` kalıcı `.erofs.id` doğrulama önbelleği) ve `DisableHostLockdown: true` ayarını yapın:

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

	// 1. Golden ext4lite volume'unu reflink ile klonlayın
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Episode başına duvar saati zaman aşımı uygulayın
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
		// Tek bir host sürecinde birden fazla episode çalıştırıldığında gereklidir
		// (episode başına tam üç halkalı host kilitlemesi için her episode'da ayrı bir rungvx başlatın).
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
				SizeBytes: 10 << 30, // 10 GiB büyüme sınırı
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB sınır
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 guest task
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

## Agent RL Sandbox Çalışma Zamanlarının Karşılaştırması

| Metrik / Gereksinim                                       | Paylaşımlı Host `dockerd`         | Ayrıcalıklı `docker:dind` | Firecracker / KVM MicroVM        | Standart `gVisor` (`runsc`)          | `gvx` (`rungvx` / `pkg/gvx`)                                 |
| :-------------------------------------------------------- | :-------------------------------- | :------------------------ | :------------------------------- | :----------------------------------- | :----------------------------------------------------------- |
| **Host `root` veya `--privileged` gerekli mi**            | Evet (`docker.sock` = root)       | Evet (`--privileged`)     | `/dev/kvm` + `TAP` kurulumu gerekir | Evet (veya `userns` + `mount`)       | **Hayır (tek ayrıcalıksız süreç)**                           |
| **Ayrıcalıksız K8s Pod'ları / mevcut `runsc` içinde çalışır** | Hayır                         | Hayır                     | Hayır (`/dev/kvm` yok)           | Başarısız (iç içe seccomp'ta `EBUSY`) | **Evet (otomatik futex döngüsü yedeği)**                     |
| **İç `docker build` ve `docker compose` destekler**       | Host daemon'ını paylaşır          | Evet                      | Evet                             | Host DinD ayarı olmadan başarısız    | **Evet (`ext4lite` üzerinde `overlayfs`)**                   |
| **Episode başına ağ izolasyonu**                          | Paylaşılan `docker0` / `xtables` kilidi | Ayrı namespace      | Ayrı VM NIC                      | Ayrı netns                           | **İzole `netstack` + host NAT politikası**                   |
| **Sıcak episode sıfırlama gecikmesi (`env.reset()`)**     | 5 sn ila 30 sn (container/volume temizliği) | 10 sn ila 60 sn (soğuk daemon) | ~150 ms (VM snapshot)    | 5 sn ila 20 sn                       | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**   |
| **Platformlar arası yerel geliştirme (Windows / macOS / Linux)** | Linux VM gerekir            | Linux VM gerekir          | Yalnızca Linux KVM               | Yalnızca Linux                       | **Windows, macOS, Linux ve Android'de yerel**                |

---

## Bu Serideki Diğer Okumalar

1. **[gvx: Tek Bir Ayrıcalıksız Süreçte Linux Container'ları, Docker ve Kubernetes Çalıştırmak](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: `gvx`'in Windows (`whpx`, `systrap`), macOS (`hvf`) ve Linux (`systrap`) üzerinde tam mimari anlatımı.
2. **[Root veya User Namespace Olmadan Docker, docker build ve docker compose Çalıştırmak](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ve `/dev/fuse` engellendiğinde hızlı 3 adımlı bootstrap ve sorun giderme kılavuzu.
3. **[gVisor ve İç İçe Sandbox'larda gvx ile Docker-in-Docker Çalıştırmak](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `docker.io` ve iç içe `runsc`'in `gVisor` (`runsc`) içinde neden başarısız olduğuna ve `gvx`'in `EBUSY` durumunda `_RUN_SYSCALL_LOOP` futex döngüsüne nasıl geri döndüğüne dair derinlemesine inceleme.
4. **[gvx ile AI Ajan RL Rollout'ları için Hızlı İzole Docker Ortamları](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (bu yazı)
