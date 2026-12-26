---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: gvx ile gVisor ve İç İçe Sandbox'lar İçinde Docker-in-Docker Çalıştırma
description: Neden docker.io kurulumunun veya runsc'nin bir gVisor konteyneri içinde iç içe çalıştırılmasının modprobe, iptables-nft, overlay2, cgroups ve seccomp EBUSY üzerinden başarısız olduğu ve gvx'in --privileged kullanmadan, yalıtılmış bir kullanıcı alanı çekirdeği içinde iç içe docker:dind'i nasıl güvenli biçimde çalıştırdığı.
language: tr
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Hızlı Çözüm: `gVisor` (`runsc`) Sandbox'ı İçinde Güvenli Biçimde `docker:dind` Çalıştırma

Bulut tabanlı yapay zekâ ajanı hesaplama ortamları (ör. Google Agent Compute Engine sandbox'ları), Kubernetes `agent-sandbox` dağıtımları (`RuntimeClass: gvisor`) ve pekiştirmeli öğrenme değerlendirme altyapıları, güvenilmeyen iş yüklerini özellikle ana makine çekirdeğini korumak amacıyla **gVisor (`runsc`)** konteynerleri içinde izole eder. Varsayılan ayrıcalıksız bir `runsc` konteyneri içindeki bir iş yükü, `apt-get` ile `docker.io` ya da `docker-ce` kurmaya, `service docker start` veya `dockerd` komutlarıyla servisi başlatmaya ve `docker build` çalıştırmaya çalıştığında, konteyner içinde `root` (`UID 0`) yetkisine sahip olsa bile başarısız olur.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, `v0.23` sürümünde `rungv` adından yeniden adlandırılmıştır) ile `docker:dind`, `docker build` ve `docker compose` komutlarını ayrıcalıksız bir `gVisor` (`runsc`) konteyneri içinde doğrudan **güvenli biçimde** çalıştırabilirsiniz (ya da `gvx` içinde `gvx` iç içe kurabilirsiniz); bunu dış `RuntimeClass` yapılandırmasını zayıflatmadan, ana makine soketlerini açmadan veya `--privileged` yetkisi vermeden yapabilirsiniz.

> **Yapay Zekâ Ajanları için Düşük Çabalı, Token Verimli Çözüm**: Bir gVisor destekli bulut ajanı ortamında `docker.io` kurmaya ve `/etc/init.d/docker` `ulimit` hataları, `iptables-nft` arızaları, `iptables-legacy` ham soket reddleri, `overlay2` bağlama hataları ve `docker build` sırasındaki `runc` / `pivot_root` çökmeleri için manuel geçici çözümler denemek, genellikle tamamen başarısız olmadan önce **20'den fazla araç çağrısı turunu ve on binlerce token'ı** tüketir. `gvx` (`rungvx`) ise **düşük çabalı, token verimli, doğrudan kullanılabilir bir çözümdür**: ajan tek bir turda 3 komut çalıştırarak çalışan bir kullanıcı alanı Docker daemon'ı başlatır ve proje dosyalarını değiştirmeden hemen `docker build` ile `docker compose` komutlarını yürütür.
>
> **Dış Sandbox İzolasyonunun Korunması ve Güçlendirilmesi**: `runsc` içinde `rungvx` çalıştırmak, dış `gVisor` sandbox'ı tarafından uygulanan hiçbir kısıtlamayı aşmaz. Bunun yerine `gvx`, kendi `hostlockdown` mekanizmasına (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), kendi bellek içi `netstack` yapısına ve tek dosyalı bir `ext4lite` birimine sahip, ikinci ve iç içe bir kullanıcı alanı gVisor `Sentry` çekirdeği oluşturur. İç `dockerd` ve `runc` konteynerleri çift katmanlı olarak sandbox'lanır: sistem çağrıları, bağlamaları ve ham paketleri iç `gvx` kullanıcı alanı çekirdeğinden asla dışarı çıkmaz.

```sh
# 1. gVisor içine önceden derlenmiş, statik olarak bağlanmış bir rungvx ikilisi kurun (Go araç zinciri gerekmez)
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
# Alternatif (Go 1.27.4+ kuruluysa):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. İç içe docker:dind'i standart girdi/çıktı ayrık olarak başlatın (ajan bash aracının takılmasını önler)
#    İpucu: Eski bir dış runsc iç içe Landlock/seccomp yığınlamasını reddederse -lockdown=false ekleyin.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Standart Docker derlemelerini ve konteynerlerini iç gvx soketine karşı çalıştırın (sınırlı bekleme)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Çıktı: overlayfs Alpine Linux ... (konteynerleştirilmiş)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## gVisor (`runsc`) İçinde Docker Kurulumunun Doğrudan Başarısız Olmasının Beş Nedeni

Bir kullanıcı veya yapay zekâ kodlama ajanı standart bir `runsc` konteyneri içinde `apt-get install -y docker.io` (ya da `docker-ce`) komutunu çalıştırıp `dockerd` başlatmaya çalıştığında, art arda gelen beş teknik engelle karşılaşır.

### 1. Başlatma Betiği (`systemctl` / `service docker start` `ulimit`) ve Çekirdek Modülü (`modprobe`) Hataları

`apt-get install -y docker.io` (ya da `docker-ce`) komutundan sonra, daemon'ı `systemctl start docker` veya `service docker start` ile başlatmaya çalışmak hemen başarısız olur; çünkü PID 1 `systemd` değildir ve `/etc/init.d/docker`, `ulimit -n` değerini sandbox'ın sert `RLIMIT_NOFILE` üst sınırının üzerine çıkarmaya çalışır. `dockerd` doğrudan çağrıldığında ise başlatma betikleri, gVisor'ın sanal çekirdek sürümüne (`4.4.0`, ya da daha yeni gVisor sürümlerinde `4.19.0-gvisor`) karşı `overlay`, `bridge`, `br_netfilter`, `ip_tables` ve `nf_nat` modüllerini yüklemek için `modprobe` çağırır; ancak bu sürümlere ait bir `/lib/modules/<release>` dizini mevcut değildir:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` Ham Soket Reddleri ve `docker0` Köprü Hataları

Ubuntu 22.04, Ubuntu 24.04 ve Debian 11/12 üzerinde `apt-get install docker.io` komutu, varsayılan `/usr/sbin/iptables` alternatifi olarak `iptables-nft` seçer (bu araç `nf_tables` netlink alt sistemini kullanır). Ayrıca kullanıcı veya ajan `iptables-legacy` aracına geçse bile (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), varsayılan ayrıcalıksız gVisor sandbox'ları (`--net-raw=false`) `AF_INET, SOCK_RAW` soketlerini `EPERM` ile reddeder; bu da `UID 0` olarak çalışılsa bile `iptables-legacy` aracının `Permission denied (you must be root)` hatasıyla başarısız olmasına yol açar:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `gofer` / `9p` Kök Dosya Sisteminde `overlay2` Hatası ve `vfs` Disk Tükenmesi

Dış `runsc` yöneticisi `/var/lib/docker` konumunda özel bir `tmpfs` ya da filestore bağlaması önceden açıkça yapılandırmadıkça, konteyner kök dosya sistemi gVisor'ın `gofer` (`9p`/`lisafs`) yapısı ya da iç içe bir overlay bağlaması tarafından desteklenir. `/var/lib/docker` üzerine `overlay2` bağlamak başarısız olur:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Kullanıcılar veya ajanlar bu hatayı `dockerd --storage-driver=vfs` ile başlatarak aşmaya çalıştığında, Docker Copy-on-Write katman paylaşımını tamamen devre dışı bırakır. Bir `Dockerfile` içindeki her `RUN` talimatı, kök dosya sisteminin tamamının özyinelemeli tam kopyasını (`dirCopy`) oluşturur; bu da 10 derleme adımında 500 MB'lık bir imajı 5 GB yazma işlemine dönüştürür ve sandbox'ı `no space left on device` hatası veya G/Ç zaman aşımıyla sonlandırır.

### 4. `docker build` (BuildKit) ve İç İçe `runc` Hataları (`pivot_root`, `/proc`, Cgroup'lar ve DNS)

`dockerd` daemon'ı `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs` ile zorla başlatılsa bile, BuildKit veya `runc` derleme konteynerini başlattığında **`docker build -t app .`** ya da `docker run` komutu hemen başarısız olur:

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

### 5. `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) ile İç İçe `runsc` Hatası

Bir kullanıcı `systrap` platformunu kullanarak `runsc` içinde başka bir `runsc` örneği çalıştırmaya çalışırsa, başlatma hemen iptal edilir:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Hem Linux çekirdeği hem de gVisor Sentry, görev hiyerarşisi başına **en fazla bir** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) dinleyicisine izin verir. Dış sandbox bu dinleyici yuvasını zaten tuttuğu için, iç `seccomp(2)` çağrısı `EBUSY` (`device or resource busy`) döndürür.

---

## `gvx`'in `gVisor` İçinde İç İçe Çalıştırmayı Nasıl Çözdüğü

`gvx`, beş engelin tamamını kendi kullanıcı alanı çekirdeği ve platform katmanında ele alır; böylece `rungvx` dış bir `gVisor` (`runsc`) konteyneri içinde ya da başka bir `gvx` konteyneri içinde (`gvx` içinde `gvx`) özyinelemeli olarak çalışabilir.

![gVisor Dışında Çalışan İç İçe gvx Yürütmesi](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. `EBUSY` Durumunda `_RUN_SYSCALL_LOOP` Futex Döngüsüne Otomatik `systrap` Geri Dönüşü

Linux `systrap` içinde her stub alt süreci iki tür iş parçacığı çalıştırır:

- **Konuk yürütme iş parçacıkları (`sysmsg`)**: Konuk sistem çağrılarını `SECCOMP_RET_TRAP` (`SIGSYS`) ve ikili olarak yamalanmış `jmp rel32` atlama yönlendirmeleri (`syshandler`) aracılığıyla yakalar; kayıt durumunu paylaşımlı bellek ve `SYS_FUTEX` üzerinden Sentry ile değiş tokuş eder.
- **Bir stub `syscallThread` (`syscall_thread.go`)**: Sentry adına, adres alanı sistem çağrılarını (`mmap`, `munmap`, `clone`) stub alt süreci içinde yürütür.

Upstream gVisor'da `syscallThread`, `stub_amd64.s` ve `stub_arm64.s` dosyalarında iki uyandırma modunu destekler:

1. **Seccomp Kullanıcı Bildirim Döngüsü (`_RUN_SECCOMP_LOOP = 6`, `t.seccompNotify != nil` olduğunda)**: `syscallThread.init()` sırasında `t.installSeccompNotify()`, bir `SECCOMP_RET_USER_NOTIF` dinleyicisi kurar (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`); böylece Sentry, `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` ve `ioctl(SECCOMP_IOCTL_NOTIF_RECV)` aracılığıyla istekleri gönderebilir.
2. **Futex Sistem Çağrısı Döngüsü (`_RUN_SYSCALL_LOOP = 5`, `t.seccompNotify == nil` olduğunda)**: `syscallThread`, `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`) komutunu çalıştırır ve paylaşımlı 2 sayfalık `syscallSentryMessage` (stub içinde `PROT_READ`) ile `syscallStubMessage` (stub içinde `PROT_READ | PROT_WRITE`) bölgesi üzerinde `SYS_FUTEX` (`FUTEX_WAIT`) ile uyku moduna geçer.

Upstream gVisor, `seccompNotifyIsSupported` doğru olduğunda koşulsuz olarak `t.installSeccompNotify()` çağrısını yapar ve `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` `EBUSY` döndürürse stub oluşturmayı iptal eder.

`gvx` içinde (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` ve `syscall_thread.go`), `syscallThread.init()`, `t.installSeccompNotifyIfFree()` fonksiyonunu çağırır:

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

`installSeccompNotify()`, dış bir `gVisor` (`runsc`) ya da dış `gvx` sandbox'ı süreç filtre zincirinin tek dinleyici yuvasını zaten tuttuğu için `unix.EBUSY` döndürdüğünde:

- `installSeccompNotifyIfFree()`, `seccompNotifyBusy` (`atomic.Bool`) değerini ayarlar, süreç başına tek bir uyarı günlüğe kaydeder ve bu stub ile sonraki tüm stub'lar için `t.seccompNotify == nil` durumunu korur.
- `syscallThread.detach()` (`syscall_thread_amd64.go` ve `syscall_thread_arm64.go`) içinde `t.seccompNotify == nil` ise, `_RUN_SECCOMP_LOOP` (`6`) yerine `amd64` üzerinde `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) ya da `arm64` üzerinde `regs.Regs[9] = _RUN_SYSCALL_LOOP` atanır.
- `syscallThread.syscall()` (`syscall_thread.go`) içinde iç Sentry, stub sistem çağrılarını yalnızca paylaşımlı bellek ve `SYS_FUTEX` üzerinden gönderir:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Yeni bir sistem çağrısı isteği hakkında syscall iş parçacığını bilgilendir.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Yanıt için bekle.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

`SECCOMP_RET_TRAP` filtreleri konuk iş parçacığı yığınında keyfi derinlikte çalıştığı ve `syscallThread`, ikinci bir kullanıcı bildirim dinleyicisi talep etmeden `_RUN_SYSCALL_LOOP` moduna geri döndüğü için, `gvx` `runsc` içinde sorunsuz çalışır ve özyinelemeli iç içe çalıştırmayı destekler (`rungvx` içinde `rungvx`). Buna ek olarak `gvx` içindeki `systrap` platformu; sabit eşleme sırası, sıfır hata kodları, dış yamaları temizleyen `ARCH_SET_GS`, ve dış Sentry'nin mühürlü sistem çağrısı yamalama tablosu etrafındaki eşleme kaldırma işlemleri (`0x60000` ile `0x65000` arası, `munmap`/`mseal` üzerinde `EPERM` hatasından kaçınarak) gibi dış `runsc` inceliklerine uyum sağlar.

> **İç İçe Platform Notları (`docs/cli.md`)**: Minimal konteyner imajlarının içinde her zaman statik olarak bağlanmış bir `rungvx` ikilisi (`CGO_ENABLED=0`) kullanın. `rungvx` içinde `rungvx`, hem `linux/amd64` hem de `linux/arm64` üzerinde çalışır (macOS `hvf` ana makinelerinde de çalışır, ancak daha yavaştır). Upstream Docker `runsc` içinde (`--platform=kvm` ve `--platform=systrap`), `linux/amd64` üzerindeki iç içe çalıştırmalar başarılıdır (dış `runsc` derlemeniz iç Landlock/seccomp yığınlamasını reddederse `-lockdown=false` parametresini geçin; dış `runsc` izolasyonu tamamen uygulanmaya devam eder). `linux/arm64` üzerinde ise upstream `runsc`, sinyal çerçevelerinden `fpsimd_context` bilgisini şu anda dışarıda bırakır ve bu da iç stub çıkış koduna `137` olarak yansır.

### 2. Tek Dosyalı `ext4lite` Birimlerinde Yerel `overlayfs`

Dış gVisor konteynerinin `gofer` (`9p`/`lisafs`) kök dosya sistemi üzerine `overlayfs` bağlamaktan kaçınmak için, `-v gvx-docker:/var/lib/docker` parametresi `/var/lib/docker` dizinini, `gvx-docker.ext4` adlı tek bir normal dosyada saklanan `gvx`'in dahili **`ext4lite`** dosya sistemiyle destekler.

Dış `runsc` için `gvx-docker.ext4`, `pread64(2)` ve `pwrite64(2)` ile erişilen tek bir normal dosyadan ibarettir. `gvx` içinde `ext4lite`, `trusted.overlay.*` ve `security.capability` genişletilmiş öznitelikleri, karakter aygıtı silinme düğümleri (`0:0`), `d_type` dizin girdileri ve `RENAME_EXCHANGE` desteğiyle JBD2 günlüklü bir `ext4` dosya sistemi sağlar; bu da iç `dockerd` daemon'ının kendi yerel `overlayfs` depolama sürücüsünü kullanabilmesini mümkün kılar.

### 3. `docker0` ve `iptables-legacy` ile Kendi İçinde Yeterli `netstack`

`gvx` içinde `dockerd`, dış `runsc` konteynerinin ağ arayüzleri veya netfilter tablolarıyla etkileşime girmez. Bunun yerine:

- `dockerd`, `docker0` köprüsünü ve `veth` çiftlerini `gvx`'in kendi kullanıcı alanı `netstack` yapısı içinde oluşturur.
- Tüm `iptables-legacy` kuralları (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`), `gvx`'in dahili netfilter uygulamasına karşı çalışır.
- İç içe `runc` konteynerleri, `/proc`, `/sys` ve `/sys/fs/cgroup` hiyerarşilerini `gvx`'in bellek içi `VFS2` bağlama tablosunda bağlar ve dış `runsc` `mount(2)` sistem çağrısını hiçbir zaman çağırmaz.

---

## gVisor (veya `gvx` içinde `gvx`) İçinde İç İçe `docker:dind`'in Doğrulanması

Her iki senaryoyu da (`linux/amd64` üzerinde `runsc` içinde `rungvx` veya `linux/amd64` ve `linux/arm64` üzerinde `rungvx` içinde `rungvx`) aşağıdaki komutlarla doğrulayabilirsiniz:

```sh
# Dış bir gVisor (runsc) konteyneri veya dış bir rungvx konteyneri içinde:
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

# İç Docker daemon'ının vfs yerine yerel overlayfs kullandığını doğrulayın
docker info --format 'Storage Driver: {{.Driver}}'
# Çıktı: Storage Driver: overlayfs

# Çok katmanlı bir derleme çalıştırın ve iç içe bir konteyner yürütün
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
# Çıktı: nested-build-ok

kill -INT $DIND_PID
```

---

## Bu Seridäki Diğer Okumalar

1. **[gvx: Tek Ayrıcalıksız Süreçte Linux Konteynerleri, Docker ve Kubernetes Çalıştırma](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: `gvx`'in Windows (`whpx`, `systrap`), macOS (`hvf`) ve Linux (`systrap`) üzerindeki genel görünümü.
2. **[Root veya Kullanıcı Ad Alanları Olmadan Docker, docker build ve docker compose Çalıştırma](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ve `/dev/fuse` engellendiğinde `gvx`'in `docker:dind`'i nasıl çalıştırdığı.
3. **[gvx ile gVisor ve İç İçe Sandbox'larda Docker-in-Docker Çalıştırma](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (bu yazı)
4. **[Yapay Zekâ Ajanı RL Denemeleri için gvx ile Hızlı İzole Docker Ortamları](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: `gvx` ve tek dosyalı `ext4lite` kopya-üzerine-yazma anlık görüntülerinin, 100 milisaniyelik sıfırlamalarla yüzlerce paralel `SWE-bench` ve RL deneme ortamını nasıl çalıştırdığı.
