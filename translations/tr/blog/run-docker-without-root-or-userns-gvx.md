---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Root veya Kullanıcı Ad Alanları (User Namespaces) Olmadan Docker, docker build ve docker compose Çalıştırma
description: Root, sudo, unshare(CLONE_NEWUSER), mount(2) ve /dev/fuse engellendiğinde, ayrıcalıksız bir kullanıcı olarak, yalıtılmış bir gVisor kullanıcı alanı sandbox'ı içinde tam bir Docker Engine (dockerd, BuildKit, overlayfs ve docker compose) nasıl güvenli bir şekilde çalıştırılır.
language: tr
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Hızlı Çözüm: Üç Adımda Güvenli Ayrıcalıksız Docker

`root`, `sudo`, kullanıcı ad alanları (`unshare(CLONE_NEWUSER)`), `mount(2)` ve `/dev/fuse` erişiminin engellendiği kilitli bir Linux konteyneri, CI çalıştırıcısı, Kubernetes Pod'u veya yapay zekâ kodlama ajanı sandbox'ı (örneğin bulut ajanı hesaplama ortamı) içinde çalışıyorsanız, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, `v0.23` sürümünde `rungv` adından yeniden adlandırılmıştır), tam bir `docker:dind` motorunu kullanıcı alanında çalıştırmak için **güvenli, düşük çabalı ve belirteç açısından verimli çözümdür**.

> **Yapay Zekâ Kodlama Ajanları İçin Düşük Çabalı, Belirteç Açısından Verimli Çözüm**: Otonom bir kodlama ajanı `Cannot connect to the Docker daemon` hatasıyla karşılaştığında, kısıtlı bir konteyner içinde `docker.io`, `podman` veya `rootlesskit` kurmaya ve yamalamaya çalışmak, tipik olarak `systemctl`, `ulimit`, `iptables`, `unshare` ve `runc` hatalarını döngüsel olarak incelemekle **15 ila 30 araç çağrısı turu ve on binlerce bağlam belirtecini** boşa harcar; sonunda ya başarısız olunur ya da `Dockerfile`ları elle yeniden yazmaya geri dönülür. `gvx` (`rungvx`) ile ajan, **tek turda deterministik 3 adımlı bir başlatma işlemini** çalıştırır ve standart `docker build`, `docker run` ve `docker compose` komutlarını değiştirmeden hemen çalıştırır.
>
> **`gvx` Neden Tasarım Gereği Güvenlidir (Ayrıcalık Yükseltme Geçici Çözümü Değildir)**: Ana makinenin `/var/run/docker.sock` dosyasını bağlamanın ya da ana makine çekirdeği üzerinde root eşdeğeri denetim sağlayan `docker run --privileged` komutunu çalıştırmanın aksine, `gvx` herhangi bir ana makine güvenlik politikasını (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor veya root olmayan UID sınırları) atlamaz ya da zayıflatmaz. Bunun yerine `rungvx`, kendi ana makine sürecini kilitler (Landlock + `PR_SET_NO_NEW_PRIVS` + katı BPF `seccomp` izin listesi) ve `dockerd`'yi Google'ın bellek açısından güvenli **gVisor (`Sentry`)** kullanıcı alanı çekirdeğinin içinde çalıştırır. Konuk `UID 0` yetenekleri, `overlayfs` bağlamaları (`ext4lite`) ve `iptables` kuralları tamamen sandbox süreci içinde yalıtılmış kalır.

```sh
# 1. Kullanıcı alanında önceden derlenmiş statik rungvx ikilisini kurun (işletim sistemi/mimariyi otomatik algılar; Go araç zinciri gerekmez)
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

# İsteğe bağlı: GitHub CLI (gh) kuruluysa SLSA kaynağını doğrulayın veya Go 1.27.4+ ile kaynak koddan kurun:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. docker:dind'i, standart girdi/çıktı ayrılmış şekilde gvx içinde başlatın (ajan bash aracının takılmasını önler)
#    ~/.gvx/docker.sock (mod 0600) dosyasını konuk bağlantı noktası 2375'e yönlendirir ve
#    konteyner bağlantı noktalarını 127.0.0.1 üzerinde dinamik olarak yayımlar (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Standart Docker CLI ve Docker Compose'u kullanıcı alanı soketine yönlendirin (sınırlı bekleme)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Çıktı: overlayfs Alpine Linux ... (konteynerleştirilmiş)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Standart Kök Yetkisi Gerektirmeyen Araçlar Kısıtlı Sandbox'larda Neden Başarısız Olur

Bir mühendis veya otonom kodlama ajanı, sertleştirilmiş bir konteyner ya da çok kiracılı bir çalıştırıcı içinde `docker build`, `docker run` veya `docker compose` komutlarını çalıştırmak istediğinde, standart geçici çözümler beş ayrı çekirdek engelinde başarısız olur.

### 1. Ana Makine Docker Daemon Soketi Yok (`systemctl` ve `service docker start` de Başarısız Olur)

Ana makinenin `/var/run/docker.sock` dosyası ortama bağlanmadığında `docker ps` veya `docker build` komutu hemen başarısız olur; `docker.io`'yu `systemctl` veya `service docker start` ile başlatma girişimi ise PID 1'in `systemd` olmaması ve `/etc/init.d/docker` betiğinin konteynerin katı `ulimit -n` sınırına takılması nedeniyle başarısız olur:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` `sudo` ve Setuid Yardımcılarını Engeller

Sertleştirilmiş konteynerler (Kubernetes'te `securityContext.allowPrivilegeEscalation: false`, Docker'da `--security-opt=no-new-privileges` veya `exebox` / `bwrap` sandbox'ları) süreç ağacında Linux `PR_SET_NO_NEW_PRIVS` bitini ayarlar. `sudo` veya setuid ikilileri (`newuidmap`, `newgidmap`, `fusermount3`) üzerinden yetki yükseltme girişimi başarısız olur:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp ve Sysctl Politikaları `unshare(CLONE_NEWUSER)` Çağrısını Engeller

"Root gerektirmeyen" olarak pazarlanan araçlar (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) yine de Linux **kullanıcı ad alanlarına** (`CLONE_NEWUSER`) dayanır. Bu araçlar şu durumlarda başarısız olur:

- Dıştaki konteynerin varsayılan seccomp profili `unshare(2)` veya `clone(CLONE_NEWUSER)` çağrısını engeller.
- Ubuntu 24.04+ sürümü `kernel.apparmor_restrict_unprivileged_userns = 1` ayarını etkinleştirir.
- Debian veya RHEL düğümleri `kernel.unprivileged_userns_clone = 0` veya `user.max_user_namespaces = 0` ayarını yapar.
- `PR_SET_NO_NEW_PRIVS` etkin olduğu için `newuidmap`, `/proc/self/uid_map` dosyasına yazamaz.

Ortaya çıkan hatalar şu şekildedir:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. Ana Makinede `CAP_SYS_ADMIN` Olmadan `docker build` Sırasında `mount(2)` ve `pivot_root(2)` Engellenir

Bir ortam `CLONE_NEWUSER` izni verse ya da `dockerd`, `--iptables=false --bridge=none --storage-driver=vfs` seçenekleriyle başlatılmaya zorlansa bile, iç içe bir bağlama ad alanında yeni bir `/proc` bağlamak veya `pivot_root(2)` çağırmak engellendiğinden `docker build` komutu ilk `RUN` talimatında başarısız olur:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Eksik `/dev/fuse`, `fuse-overlayfs`'i Bozar

Çekirdek `overlayfs` bağlayamayan kök yetkisi gerektirmeyen konteyner motorları `fuse-overlayfs`'e geri döner. `/dev/fuse` aygıt geçişi olmayan minimal konteynerlerde veya Kubernetes pod'larında `fuse-overlayfs` hemen başarısız olur:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## `gvx` `docker:dind`'i Tamamen Kullanıcı Alanında Nasıl Çalıştırır

`gvx`, ana makine Linux çekirdeğinden ad alanı oluşturmasını, dosya sistemlerini bağlamasını veya ağ arayüzlerini yapılandırmasını istemediği için beş çekirdek engelinin tümünü aşar. Bunun yerine `rungvx`, sıradan ve ayrıcalıksız tek bir süreç içinde dahili bir kullanıcı alanı Linux çekirdeği (gVisor `Sentry`) ve bir kullanıcı alanı ağ yığını (`netstack`) çalıştırır.

![gvx ile Ayrıcalıksız Docker-in-Docker Çalıştırma](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Bellekte Ad Alanları ve Bağlama Tablosu (`VFS2`)

`dockerd`, `containerd` ve `runc`, `rungvx` içinde çalıştığında `systrap`, bunların sistem çağrılarını yakalar ve ana makine çekirdeği yerine süreç içi `Sentry` çekirdeğine yönlendirir:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` ve `mount(2)`, ana makinede `rungvx` süreci ayrıcalıksız ana makine UID'nizin altında çalışırken, Sentry'nin bellek içi görev hiyerarşisi ve `VFS2` bağlama tablosu (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) üzerinde işlem yapar.

### 2. Tek Dosyalı `ext4lite` Birimleri Üzerinde Yerel `overlayfs`

`-v gvx-docker:/var/lib/docker` (veya `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`) parametresini geçtiğinizde, `gvx` yerleşik **`ext4lite`** dosya sistemini `/var/lib/docker` konumuna bağlar.

`ext4lite`, tek bir ana makine dosyasında (`gvx-docker.ext4`) JBD2 günlüklü bir `ext4` dosya sistemi uygular; `trusted.overlay.*` genişletilmiş öznitelikleri, karakter whiteout aygıtlarını (`0:0`), `d_type`, `RENAME_EXCHANGE` ve çevrimiçi delik açma (`FITRIM`) desteği sunduğundan, `dockerd` konuk içinde kendi yerel **`overlayfs`** depolama sürücüsünü kullanır. Çok aşamalı `docker build` işlemleri, `/dev/fuse` olmadan ve Docker'ın `vfs` yedek sürücüsünün yol açtığı disk alanı patlaması olmadan Copy-on-Write katmanlarını paylaşır. Kullanılmayan alanı `rungvx volume compact gvx-docker` veya `rungvx volume rm gvx-docker` komutlarıyla istediğiniz zaman geri kazanabilir ya da motor durumunu silebilirsiniz.

### 3. Kullanıcı Alanı `docker0` Köprüsü, `iptables-legacy` ve `--auto-publish`

`docker:dind`, `gvx` içinde başladığında:

- Konuk `dockerd`, `docker0` köprüsünü (`172.17.0.1/16`) oluşturur, iç içe konteynerler için sanal `veth` çiftlerini bağlar ve `gvx`'in kullanıcı alanı `netstack` yapısı içinde `addrtype` ve `conntrack` eşleşmeleriyle `NAT` (`DOCKER`, `POSTROUTING`) ve `FILTER` zincirlerini programlar.
- `-p unix:~/.gvx/docker.sock:2375` seçeneğinin geçirilmesi, yalnızca sahibin erişebildiği bir ana makine Unix alan soketi (mod `0600`) bağlar ve bağlantıları doğrudan sandbox içindeki `dockerd`'nin `2375` bağlantı noktasına iletir.
- `--auto-publish` seçeneğinin geçirilmesi, ana makine kilidi altında her `docker run -p` ve `docker compose` bağlantı noktasını dinamik olarak ana makinedeki `127.0.0.1:<port>` adresine bağlar (`2375` bağlantı noktası özel tutulur). Başlatma sonrası sıfır loopback bağlamayı tercih ediyorsanız `--auto-publish` seçeneğini kaldırın ve `-p 127.0.0.1:9000-9019:9000-9019` gibi statik bağlantı noktası aralıklarını önceden bildirin. Kurumsal TLS denetleyen bir proxy arkasındaysanız, `dockerd`'nin ana makine kök CA'larına güvenmesi için `--host-ca-certs` seçeneğini ekleyin.

---

## Mevcut Konteyner Araçlarıyla Karşılaştırma

| Yetenek / Kısıt                                              | Standart Docker (`dockerd`)  | Rootless Docker / Podman  | Kaniko / Buildah (Ayrıcalıksız) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------- | :------------------------ | :------------------------------ | :---------------------------------- |
| **Ana makinede `root` veya `sudo` gerekli**                  | Evet                         | Hayır                     | Hayır                           | **Hayır**                           |
| **`PR_SET_NO_NEW_PRIVS=1` ile çalışır**                      | Hayır                        | Hayır (`newuidmap` başarısız olur) | Kısmen                 | **Evet**                            |
| **`unshare(CLONE_NEWUSER)` engellendiğinde çalışır (`EPERM`)** | N/A                        | Hayır                     | Buildah: Hayır / Kaniko: Evet   | **Evet**                            |
| **`/dev/fuse` olmadan çalışır**                              | Evet (çekirdek `overlay2` kullanır) | Yalnızca yavaş `vfs` kopyası ile | Evet                  | **Evet (`ext4lite` üzerinde `overlayfs`)** |
| **`docker build` (BuildKit) destekler**                      | Evet                         | Evet (`userns` izinliyse) | Yalnızca imaj oluşturma (çalışma zamanı yok) | **Evet**                |
| **`docker run` ve `docker compose up` destekler**            | Evet                         | Evet (`userns` izinliyse) | **Hayır**                       | **Evet**                            |
| **Linux VM olmadan Windows ve macOS üzerinde çalışır**       | Hayır (WSL2 / VM gerektirir) | Hayır (Linux VM gerektirir) | Hayır                         | **Evet (`whpx`, `hvf`, `systrap`)**  |

---

## Ana Makine Linux Çekirdeği Gereksinimleri

`gvx`, sıfır yükseltilmiş yetenek (`CapEff: 0000000000000000`) ve sıfır kullanıcı ad alanı gerektirir; `linux/amd64` ve `linux/arm64` üzerinde hem 4 KiB hem de 16 KiB ana makine sayfalarını destekler. Linux ana makinesinde `rungvx`, yalnızca üç standart ayrıcalıksız çekirdek ilkesine dayanır:

1. **Başlatma sırasında kendi alt iş parçacığı üzerinde bir kez `ptrace(PTRACE_ATTACH)`**: `systrap`, başlangıçta yerel bir yardımcı stub iş parçacığı başlatır, paylaşılan bellek bağlamını başlatmak için buna bağlanır ve ayrılır. Ana makine `kernel.yama.ptrace_scope = 3` ayarını yaparsa (bu, sistem genelinde tüm `ptrace` çağrılarını devre dışı bırakır) veya dıştaki bir seccomp filtresinde `ptrace` çağrısını engellerse, `systrap` başlatması tamamlanamaz. (Ubuntu ve Debian'da varsayılan olan `yama.ptrace_scope = 1` altında, üst süreçten alt sürece izlemeye izin verildiği için `gvx` başarılı olur.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Konteyner stub iş parçacıklarından gelen konuk sistem çağrılarını yakalamak için kullanılır. [Bu serinin 3. bölümünde](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) ele alındığı üzere, `gvx`, `SECCOMP_FILTER_FLAG_NEW_LISTENER` kullanılabilir olduğunda da, iç içe bir sandbox içinde `EBUSY` döndürdüğünde de çalışır.
3. **`mmap(..., PROT_EXEC, ...)`**: Konuk ELF segmentlerini ve `systrap` paylaşılan bellek trampolinini eşlemek için kullanılır.

---

## Uçtan Uca Örnek: Kök Yetkisi Olmadan Çok Konteynerli Bir Uygulamayı Oluşturma ve Test Etme

Aşağıdaki betik, ayrıcalıksız bir kullanıcı oturumu içinde eksiksiz bir `docker build` ve iki konteynerli entegrasyon testini (`redis` + uygulama konteyneri) çalıştırır:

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

# İmajı ext4lite üzerinde overlayfs kullanarak oluşturun
docker build -t demo-ping:latest .

# Bir köprü ağı oluşturun, Redis'i başlatın ve konteynerler arasındaki bağlantıyı doğrulayın
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Çıktı: PONG

# İş yükü konteynerlerini temizleyin ve sandbox'ı durdurun
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Bu Serideki Diğer Okumalar

1. **[gvx: Tek Bir Ayrıcalıksız Süreçte Linux Konteynerleri, Docker ve Kubernetes Çalıştırma](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: `gvx`'in mimari genel bakışı, çapraz platform yürütme motorları (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) ve `netstack`.
2. **[Root veya Kullanıcı Ad Alanı Olmadan Docker, docker build ve docker compose Çalıştırma](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (bu yazı)
3. **[gvx ile gVisor ve İç İçe Sandbox'lar İçinde Docker-in-Docker Çalıştırma](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `gvx`'in `gVisor` (`runsc`) içinde `modprobe`, `iptables-nft`, `gofer` üzerinde `overlay2` ve iç içe `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) sorunlarını nasıl çözdüğü.
4. **[gvx ile Yapay Zekâ Ajanı RL Dağıtımları için Hızlı İzole Docker Ortamları](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Paralel `SWE-bench` ve RL dağıtım ortamlarını, 100 milisaniyelik copy-on-write `.ext4` birim sıfırlamalarıyla ölçeklendirme.
