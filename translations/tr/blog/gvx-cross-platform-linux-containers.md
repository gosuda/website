---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Ayrıcalıksız Tek Bir Süreçte Linux Containers, Docker ve Kubernetes Çalıştırma'
description: gvx (rungvx CLI ve Go SDK) için teknik genel bakış; gVisor kullanıcı alanı çekirdeği üzerine inşa edilmiş, güvenlik açısından sertleştirilmiş, platformlar arası bir konteyner çalışma zamanıdır. Linux konteynerlerini, Docker-in-Docker yapılarını ve çok düğümlü HA Kubernetes kümelerini Windows, macOS, Linux ve Android üzerinde, tek bir ayrıcalıksız süreç içinde güvenli biçimde çalıştırır.
language: tr
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Giriş: Root veya Ana Makine Daemon'ları Olmadan Güvenlik Sertleştirilmiş Konteynerler

Bir geliştirme makinesi, CI runner'ı veya çok kiracılı bulut düğümü içinde Linux konteynerlerini, `docker build` komutunu veya Kubernetes'i çalıştırmak genellikle rahatsız edici bir güvenlik ödünleşimini zorunlu kılar:

- **Linux** üzerinde standart OCI çalışma zamanları (`runc`, `crun`, `runsc`), `root` ayrıcalıkları, ana makinede `/var/run/docker.sock` erişimi, `--privileged` (`CAP_SYS_ADMIN`) veya ana makine çekirdeğinin saldırı yüzeyini genişleten kullanıcı ad alanları (`unshare(CLONE_NEWUSER)`) gerektirir.
- **Windows** ve **macOS** üzerinde konteyner motorları (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`), WSL2, Hyper-V veya `Virtualization.framework` içinde tam bir Linux sanal makine çekirdeği başlatır ve bu VM içinde kalıcı bir arka plan daemon'ı çalıştırır.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI ve `z.gfire.dev/gvx/pkg/gvx` Go SDK), **güvenli, sıfır ayrıcalıklı bir alternatif** sunar. Google'ın **gVisor** kullanıcı alanı Linux çekirdeğinin (`Sentry`) ve kullanıcı alanı ağ yığınının (`netstack`) upstream ile takip edilebilir bir çatalı olarak geliştirilen `gvx`, haftalık upstream sürümlerine karşı `< 5.0%` denetlenmiş fark oranıyla, değiştirilmemiş `linux/amd64` ve `linux/arm64` ELF64 ikililerini ve OCI konteynerlerini Windows, macOS, Linux ve Android üzerinde **tek bir ayrıcalıksız, kendini kilitleyen ana makine süreci** içinde doğrudan çalıştırır.

> **Güvenlik Garantisi (Üç Halkalı Derinlemesine Savunma)**: `gvx`, ana makine işletim sistemi güvenlik sınırlarını hiçbir zaman zayıflatmaz, çekirdek sürücüleri kurmaz ve ana makinede hiçbir zaman `root`, `sudo`, `--privileged` veya `CLONE_NEWUSER` gerektirmez. Tek bir konuk talimatı çalıştırmadan önce `gvx`, kendi ana makine sürecini Windows Untrusted/Restricted Token'ları ve Job Object'leri, macOS Seatbelt (`deny default`) veya Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` kullanarak kilitler. Tüm konuk sistem çağrıları, sanal `UID 0` ayrıcalıkları, bağlamalar (`VFS2`) ve ağ tabloları (`netstack`), bellek güvenli Go `Sentry` çekirdeği içinde kesin olarak sınırlandırılır.

| Çalışma Zamanı             | Ana İşletim Sistemi                                                |   Soğuk Başlatma | Bellek Ayak İzi | Yönetici veya `sudo` Gerekli | Arka Plan VM Daemon'ı | Doğrudan OCI İmaj Çalıştırma |
| :------------------------- | :----------------------------------------------------------------- | ---------------: | --------------: | :--------------------------- | :-------------------- | :--------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |   `~12 ile 20 ms` |       `~30 MiB` | Hayır                        | Hayır                 | Evet                         |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (yalnızca isteğe bağlı) |    `~2 ile 50 ms` |       `~31 MiB` | Hayır                        | Hayır                 | Evet                         |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    | `800 ile 2500 ms` |     `> 512 MiB` | Evet (İlk Kurulum)           | Evet                  | Daemon Gerektirir            |
| **QEMU (Tam Sistem)**      | Windows & macOS                                                    | `1500 ile 4000 ms` |     `> 256 MiB` | Hayır                        | Hayır                 | Disk İmajı Gerektirir        |

Windows veya macOS üzerinde hiçbir Linux VM çekirdeği başlatılmaz. Ana makinede hiçbir arka plan daemon'ı çalışmaz. Ana makine işletim sisteminde `root`, `sudo`, kullanıcı ad alanları (`CLONE_NEWUSER`), `mount(2)`, `TUN`/`TAP` sürücüleri veya `CAP_NET_ADMIN` ayrıcalıkları gerekmez. Bu ayrıcalıksız süreç içinde `gvx`, **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` ve **çok düğümlü Yüksek Erişilebilirlikli Kubernetes (`k3s`, gömülü `etcd` ve `Calico` CNI ile)** çalıştırır.

---

## Konteyner Yaşam Döngüsü ve Üç Halkalı Ana Makine Kilitlemesi

Her `gvx` sandbox'ı tek bir ayrıcalıksız ana makine süreci içinde çalışır ve üç aşamalı bir yaşam döngüsü uygular: gerekli tüm ana makine dosya tanımlayıcılarının ve soketlerinin önceden açılması, `pkg/hostlockdown` aracılığıyla ana makine işletim sistemi sürecinin kilitlenmesi ve süreç içi `Sentry` yürütme döngüsüne girilmesi.

![gvx Konteyner Yaşam Döngüsü ve Ana Makine Öz Kilitlemesi](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Kontrolü ilk konuk talimatına devretmeden önce `gvx`, önbelleğe alınmış `.erofs` imaj katmanı tanımlayıcılarını, `.ext4` birim dosyası tanımlayıcılarını, `/workspace` `*os.Root` tutamacını, kontrol/checkpoint tanımlayıcılarını (`-S`, `-checkpoint-dir`) ve ana makine ağ soketlerini önceden açar, ardından `hostlockdown.Apply()` çağrısını yapar:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Ayrıcalıkları yerinde kaldırmak için `SE_PRIVILEGE_REMOVED` ile `AdjustTokenPrivileges` çağrısı yapar, kilitli `winMountBroker` ve `winNetBroker` yardımcı thread'lerini başlatır, arka plan tarayıcısı aracılığıyla `NULL_SID` kısıtlı thread token'larını bağlar, **birincil token'ı doğrudan Untrusted bütünlük seviyesine (`S-1-16-0`) düşürür**, süreci `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` ve `JOB_OBJECT_UILIMIT_ALL` ayarlarına sahip anonim bir Job Object'e atar ve `SetProcessMitigationPolicy` ile `DisallowWin32kSystemCalls = 1` özelliğini etkinleştirir.
2. **macOS XNU (`lockdown_darwin.go`)**: `GOMAXPROCS` değerini sabitler, `RLIMIT_NPROC = 0` ayarlar ve `(version 1)(deny default)` ile başlayan bir Seatbelt profili uygular; bu profil `process-fork`, `process-exec*`, sınırsız `file-*` açmalarını ve yetkisiz bağlamaları engeller (yalnızca açıkça belirtilen bağlama yollarına izin verir, ayrıca `--auto-publish` veya `--dynamic-ports` etkinken `localhost:*` bağlamalarına izin verir).
3. **Linux ve Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Bağlanan ana makine yollarıyla sınırlandırılmış bir **Landlock kuralı kümesini (ABI v1–v5)** tüm thread'lere uygular, `PR_SET_NO_NEW_PRIVS` ayarını yapar ve Sentry BPF `seccomp` izin listesini tüm thread'lere yükler (`SECCOMP_FILTER_FLAG_TSYNC`); `execve`, `execveat`, `clone`, `openat` ve `socket` için açık `EPERM` kuralları içerir. (Android'de `pkg/hostlockdown`, Zygote'un `seccomp` filtresini algılar, Landlock'u atlar ve UID bazlı SELinux alanlarına güvenir.)

---

## Platformlar Arası Sistem Çağrısı Yakalama ve 4 KB Sayfalama (`pkg/sentry/platform`)

Linux ELF64 ikilileri, `mmap(MAP_FIXED)` segment eşlemeleri için 4 KB (`0x1000`) bellek sayfa ayrıntı düzeyi varsayar. Ancak Windows `VirtualAlloc` ve `MapViewOfFile3`, 64 KB (`0x10000`) hizalaması uygular; Apple Silicon macOS (`darwin/arm64`), 16 KB Linux `arm64` çekirdekleri ve Android 16 ise 16 KB (`0x4000`) ana makine sayfaları kullanır. Ayrıca her işletim sistemi, bir Linux VM başlatmadan Linux `SYSCALL` (`amd64`) ve `SVC #0` (`arm64`) talimatlarını yakalamak için farklı bir mekanizma gerektirir.

`gvx`, `pkg/sentry/platform.Context` arayüzünü uygulayan yürütme arka uçları genelinde bu iki sorunu da çözer (`--backend=auto|whpx|hvf|systrap` ile seçilir; `--platform linux/ARCH` ise OCI imaj mimarisini seçer):

![gvx Platform Sistem Çağrısı Yakalama ve 4KB Sayfalama Mekanizmaları](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windows Donanım Motoru: `platform/whpx` (`WinHvPlatform.dll`)

`windows/amd64` ve `windows/arm64` üzerinde `platform/whpx` (`hvf` ile `platform/hvcommon` paylaşarak), konuk işletim sistemi çekirdeği başlatmadan `WHvCreatePartition` aracılığıyla hafif bir hipervizör bölümü oluşturur:

- **64 KB'tan 4 KB'a Sayfalama Ayrıştırıcısı**: `whpx`, `pgalloc.MemoryFile` alanlarının her birini `WHvMapGpaRange` ile bölüme bir kez kaydeder. Sonraki `MapFile` ve `Unmap` çağrıları yalnızca bölüm içi konuk sayfa tablolarını değiştirir; Windows'un 64 KB tahsis ayrıntı düzeyine rağmen tam 4 KB `R/W/X` izinlerini uygular.
- **CommPage Üzerinden API Gerektirmeyen Register Aktarımı**:
  - `amd64` üzerinde, konuk Ring-3 `SYSCALL` komutu bölüm içi bir Ring-0 `MSR_LSTAR` stub'ına (`stubgen_x86.go`) girer; bu stub hızlı yol sistem çağrısı GPR'lerini (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) paylaşılan 4 KB `CommPage` alanına yazar ve `WHvRunVirtualProcessor` işlevinden çıkmak için `HLT` komutunu çalıştırır.
  - `arm64` üzerinde, konuk EL0 `SVC #0` komutu EL1 vektörlerine girer (`stubgen_a64.go`), `X0..X8, SP_EL0, ELR_EL1, PSTATE` değerlerini `CommPage` alanına yazar ve Sentry'ye geri dönmek için bellek çıkışını tetiklemek üzere arka planı olmayan GPA sıfırından yükleme yapar.

### 2. macOS Donanım Motoru: `platform/hvf` (`Hypervisor.framework`)

Apple Silicon (`darwin/arm64`; Intel Mac'ler desteklenmez) üzerinde `platform/hvf`, konteyner thread'lerini `Hypervisor.framework` vCPU'ları içinde çalıştırır (`hv_vm_create`, `hv_vcpu_run`):

- **16 KB Üzerinde İki Aşamalı 4 KB MMU Çevirisi**: Aşama-2 (`hv_vm_map`), 1 GiB bellek dosyası parçalarını, `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC` izinleriyle, 16 KB ana makine sayfası ayrıntı düzeyinde bir kez Ara Fiziksel Adres (IPA) alanına eşler. vCPU içinde EL1 `bluepill` stub'ı (`bluepill_arm64.go`), `TTBR0_EL1` içinde `TCR_EL1.TG0 = 0b00` (4 KB granülü) değerini yapılandırır ve tam `R-X` veya `RW-` (`UXN=1`) izinlerine sahip 4 KB Aşama-1 sayfa tablosu girişlerini doldurur. ARM64 MMU, Aşama-1 ve Aşama-2 izinlerinin kesişimini uyguladığı için donanım, izin hatalarını tam 4 KB sınırlarında yakalar.
- **Sistem Çağrısı Yakalama**: Konuk EL0 `SVC #0` komutu EL1 `VBAR_EL1` vektörüne yönlendirilir, register'ları paylaşılan 4 KB `CommPage` alanına yazar ve `hv_vcpu_run` işlevinden Go Sentry thread'ine dönmek için `HVC #0` komutunu çalıştırır.

### 3. Windows Katılımlı Kullanıcı Modu Motoru: `platform/systrap` (`winsystrap`)

Donanım sanallaştırması kullanılamadığında (iç içe bulut VM'lerinde olduğu gibi), `winsystrap`, `windows/amd64` ve `windows/arm64` üzerinde **güvenilir** konuk iş yüklerini kullanıcı modunda çalıştırır. Windows, Linux `seccomp` ile karşılaştırılabilir bir çekirdek sistem çağrısı tuzağı sunmadığından, WHP mevcut değilken `--backend=auto` güvenli başarısızlık moduna geçer; bu durum, açıkça `--backend=systrap` veya `-allow-unconfined-systrap` seçeneğini belirtmediğiniz sürece geçerlidir:

- **Donanım `CR3` / `TTBR0_EL1` Yalıtımı**: Konuk thread'leri, Düşük Bütünlüklü bir token ve bir Job Object ile sınırlandırılmış, oluşturulmuş 1 KB çalıştırılabilir dosyadan (`stubimage_xplat.go`) başlatılan yalıtılmış stub alt süreçleri içinde çalışır.
- **Yerinde İkili Yama ve `winSysmsg` IPC**: `amd64` üzerinde yama aracı (`patcher_amd64_xplat.go`), 2 baytlık `syscall` (`0f 05`) komutlarını 5 baytlık `jmp rel32` atlamalarıyla değiştirir (5 baytlık pencere kullanılamadığında `CC 90` kesme noktası tuzakları kullanılır) ve bunları hızlı yol adasına yönlendirir. `arm64` üzerinde `svc #0` komutu, bir ada yuvasına `B` dallanmasıyla yamalanır. Ada, register'ları paylaşılan `winSysmsg` sayfasına yazar ve `WaitOnAddress` ile `WakeByAddressSingle` aracılığıyla Sentry ile senkronize olur; yamalanmamış tuzaklar ve sayfa hataları ise bir Windows Debug Object (`WaitForDebugEventEx`) üzerinde durdurulur.

### 4. Linux ve Android Kullanıcı Modu Motoru: `platform/systrap`

`linux/amd64`, `linux/arm64` (hem 4 KiB hem 16 KiB ana makine sayfaları, `subblock_xplat.go` aracılığıyla) ve `android/arm64` (`gvx-android.aar` içinde `librungvx.so` olarak paketlenmiş) üzerinde `systrap`, `sysmsg` konuk thread'lerini çalıştırır. Bu thread'ler konuk sistem çağrılarını `SECCOMP_RET_TRAP` (`SIGSYS`) ile yakalar ve `syscall` noktalarını, `SYS_FUTEX` ile senkronize edilen paylaşımlı bellek trampolinine (`sysmsg`) ikili yama ile yönlendirir. Bu sırada bir stub `syscallThread` (`syscall_thread.go`), adres alanı işlemlerini (`mmap`, `munmap`, `clone`) `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`) aracılığıyla gerçekleştirir. `gvx`, tek `SECCOMP_FILTER_FLAG_NEW_LISTENER` yuvasının `EBUSY` döndürdüğü dış bir `gVisor` (`runsc`) veya `rungvx` sandbox'ı içinde çalıştığında, `syscallThread` bileşenini otomatik olarak paylaşılan bellek futex döngüsüne (`_RUN_SYSCALL_LOOP`) geçirir; ayrıntılar [bu serinin 3. bölümünde](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) açıklanmıştır.

---

## `gvx`, Konuk Linux Sistem Çağrılarını Sanal Alt Sistemlere ve Ana Makine Tutamaçlarına Nasıl Eşler

Bir platform motoru konuk `SYSCALL` (`amd64`) veya `SVC #0` (`arm64`) talimatını yakaladığında ve konuk register'larını 4 KB paylaşılan sayfaya (`CommPage`, `sysmsg` veya `winSysmsg`) yazdığında, kontrol Go `Sentry` görev goroutine'ine (`pkg/sentry/kernel/task_syscall.go`) döner. `Task.doSyscall()`, Linux sistem çağrılarını altta yatan ana makine işletim sistemi çekirdeğine iletmek yerine, özgün register durumunu kaydeder (`SyscallSaveOrig()`), konuk içindeki BPF `seccomp` filtrelerini ve `ptrace` duraklamalarını değerlendirir ve sistem çağrısı numarasını `linux.AMD64` veya `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, yaklaşık 370 Linux sistem çağrısını kapsar) üzerinden dört iç alana yönlendirir:

![gvx Konuk Linux Sistem Çağrılarının Alt Sistemlere ve Ana İşletim Sistemine Eşlenmesi](/assets/images/gvx/gvx-syscall-mapping.png)

| Sistem Çağrısı Alanı                    | Temsili Konuk Linux Sistem Çağrıları                                                                                        | Dahili `gvx` Alt Sistemi (`pkg/sentry`)                                                                                        | Ana İşletim Sistemi Sınırı Etkileşimi (`hostlockdown` Sonrası)                                                                                                                                             |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Süreç, Ad Alanı, Bağlama ve Senkronizasyon** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, sanal kimlik bilgileri, futex tablosu ve bellek içi `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Sıfır ana makine sistem çağrısı** (%100 bellek içi Go durumu; ana işletim sistemi tarafından tamamen görünmez)                                                                                                       |
| **B. Sanal Bellek (`MM`)**              | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (4 KB VMA ağacı) ve `pgalloc.MemoryFile`                                                                      | `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` veya stub `mmap`/`mprotect` aracılığıyla çift yönlü 4 KB sayfa tablosu güncellemeleri                                                                            |
| **C. Dosya ve Depolama (`VFS2`)**       | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` bağlama tablosu yönlendiricisi (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)                | Sabitlenmiş 1 `.erofs` FD veya 1 `.ext4` FD üzerinde çift yönlü `pread`/`pwrite`, `*os.Root` üzerinde kapsamlı göreli gezinmeler veya `gvx-ctrl/2` RPC                                                            |
| **D. Ağ Oluşturma ve Netfilter**        | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Kullanıcı alanı `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)                     | Sandbox içi trafik **sıfır ana makine sistem çağrısı** kullanır; dış trafik `net.Dial`/`net.Listen` (`-net=nat`, isteğe bağlı `--nat-policy-file` ve bant genişliği sınırları) veya 1 UDP soketi (`-net=wg`) ile eşlenir |

Tanımlayıcı `(rval, ctrl, err)` döndürdüğünde, `Task.doSyscallInvoke()` herhangi bir hatayı negatif bir Linux `errno` değerine dönüştürür (`-ExtractErrno(err, sysno)`), dönüş değerini paylaşılan register sayfasına yazar (`amd64` üzerinde `RAX`, `arm64` üzerinde `X0`) ve konuk yürütmeyi devam ettirir.

---

## Depolama (`VFS2`), İki Parçalı Ağ Oluşturma (`netstack`) ve Canlı Kontrol

Tüm konuk dosya ve ağ işlemleri, `VFS2` dosya sistemleri ve iki `pkg/netbackend` parçası aracılığıyla Go `Sentry` içinde gerçekleştirilir:

![gvx VFS2 Depolama Motorları ve İki Parçalı Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Depolama Motoru       | `gvx` İçindeki Bağlama Rolü                                              | Destekleyen Ana Makine Kaynağı         | Çalışma Zamanında Ana Makine `openat` / `NtCreateFile` Çağrıları | Windows Defender (`WdFilter.sys`) Dosya Başına Taramalar |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | ---------------------------------------------------------------: | -------------------------------------------------------: |
| **`fsimpl/erofs`**    | Salt okunur OCI imajı alt katmanları                                     | Katman başına tek `<sha256>.erofs` dosyası |                                                             `0` |                                                      `0` |
| **`fsimpl/ext4lite`** | Adlandırılmış birimler (`-v name:/path`), `-rootfs-volume`, `type=overlay` katmanları | Birim başına tek `<name>.ext4` dosyası |                                                             `0` |                                                      `0` |
| **`fsimpl/hostfs`**   | Ana makine bağlamaları (`-workspace`, `-v /host:/guest`, tek dosya bağlamaları) | Sabitlenmiş `*os.Root` ana makine tutamacı |                                          Önbelleğe alınmamış açma başına `O(depth)` |                                  Ana makine dosyası kapatma başına `1` |

### `ext4lite`'ın Docker, Kubernetes ve Paket Yöneticileri İçin Neden Önemli Olduğu

On binlerce konteyner dosyasını doğrudan Windows NTFS veya macOS APFS üzerine çıkarmak veya yazmak, antivirüs minifilter taramalarını (`WdFilter.sys`), büyük/küçük harf duyarlılığı çakışmalarını ve eksik POSIX genişletilmiş özniteliklerini tetikler.

`pkg/sentry/fsimpl/ext4lite`, önceden açılmış tek bir ana makine dosyasının içinde saf Go ile yazılmış bir `ext4` dosya sistemi uygular (Windows'ta `%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4`, macOS'ta `~/Library/Application Support/gvx/volumes/<name>.ext4`, Linux ve Android'de `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` veya `~/.local/share/gvx/volumes/<name>.ext4`; `-volume-dir` veya `GVX_VOLUME_DIR` ile geçersiz kılınabilir) ve şunları sağlar:

- **4 KiB bloklar ve 16 MiB dinamik blok grupları (`meta_bg`, 64 TiB'a kadar)**: Seyrek dosya tahsis duraklamaları olmadan dinamik olarak büyür (Linux'ta `fallocate`, macOS'ta `fcntl(F_PREALLOCATE)`, Windows'ta `FileAllocationInfo`), `size=` büyüme sınırlarını ve `ephemeral` geçici birimleri destekler, boş blokları çevrimiçi olarak serbest bırakır (`FITRIM`) ve temiz ayırmada veya `rungvx volume compact` ile kullanılmayan sondaki grupları sıkıştırır.
- **JBD2 sıralı mod günlüğü (inode 8) ve paylaşılan kilitler**: CRC-32 sağlama toplamları ve revoke blokları içeren atomik işlem commit'leri, `fsckLite` kurtarma, `cgroup2` `io.stat` / `/proc/diskstats` sayaçları ve kopyala-yaz birim dallanmasını (`--mount type=overlay,src=base,upper=branch,dst=/path`) ve kalıcı kök dosya sistemlerini (`-rootfs-volume`) etkinleştiren `LOCK_SH` salt okunur kilitleri.
- **`overlayfs` üst katman desteği**: `trusted.overlay.*` ve `security.capability` genişletilmiş öznitelikleri, karakter aygıtı silme işaretlerini (`0:0`), `d_type` dizin girdisi raporlamasını ve `RENAME_EXCHANGE` işlemini uygular.

### Canlı Kontrol (`gvx-ctrl/2`), Checkpoint/Restore ve Uzantılar

Son `gvx` sürümleri, tek süreç modelini kilitleme güvenli yaşam döngüsü araçlarıyla genişletir:

- **Canlı kontrol (`gvx-ctrl/2`)**: Kilitlemeden önce `-S`/`--control-socket` (veya `--name NAME --control`) bağlamak; `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, canlı `update` (bellek, CPU kotası, PID'ler, LAN yalıtımı, NAT bant genişliği, ayarlanabilir parametreler), `port` / `port-forward`, `unix-forward`, `net-policy` ve istemci tarafından sunulan `mount serve` (`fsimpl/rpcfs`) komutlarını, ana makine sınırlandırmasını zayıflatmadan etkinleştirir.
- **Kilitleme güvenli Checkpoint ve Restore**: `-checkpoint-dir` ve `-S` tanımlayıcılarının önceden açılması, `rungvx checkpoint` komutunun tüm konuk belleğini, görev durumunu, bağlamaları ve ağ ad alanlarını 4 dosyalık bir paket (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) olarak anlık görüntülemesine ve bunu `rungvx restore` ile yeni bir kilitlenmiş süreçte sürdürmesine olanak tanır.
- **Sandbox Uzantı SPI'si (`ext/` alt modülü)**: Çekirdek `rungvx` ikilisini saf Go (`CGO_ENABLED=0`) olarak tutarken, başsız macOS GPU işleme gibi derleme zamanı katılımlı uzantılara izin verir (`ext/cmd/rungvx`, `-tags ext_gpu` ile derlenir; `gvx-gpu-renderer` aracılığıyla `-gpu=venus` ve `-gpu=virgl` destekler). Derlenmiş derleme seçeneklerini ve uzantıları incelemek için `rungvx version -V` komutunu çalıştırın.
- **SDK Depolama, Ağ Oluşturma ve Hafif Sürüm Paketleme (`v0.25`–`v0.27`)**: Harici `hostfs` meta veri dizinlerini (`WorkspaceMetaDir`, `Mount.MetaDir`), isteğe bağlı sınırlandırılmış yerel ana makine sembolik bağlantılarını (`--mount ...,symlinks=contained`), gömülü uygulamanın sağladığı L3 paket bağlantılarını (`NetModeLink` / `Config.LinkConn`), kalıcı `.erofs.id` doğrulama önbelleklemesine sahip paylaşılan `LayerCache` örneklerini ve kullanılmayan metotların elendiği sürüm derlemelerini (`tools/slimlink`, arşiv boyutunu %13–%14 azaltır) destekler.

---

## Uygulamalı İş Yükleri: Docker Engine, Kubernetes (`k3s` + `Calico`) ve Go SDK

### `rungvx` Kurulumu: SLSA ile Doğrulanmış Önceden Derlenmiş Sürümler veya `go install`

`linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` veya `android/arm64` (`gvx-android.aar`) için önceden derlenmiş bir `rungvx` arşivini [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) üzerinden indirebilirsiniz (her biri SLSA sürüm hattı tarafından bir Sigstore kaynak paketi ve `SHA256SUMS` ile derlenmiştir). Alternatif olarak Go `1.27.4+` (`go install`) ile doğrudan kaynak koddan kurabilirsiniz. macOS veya Windows için grafik arayüz gerekiyorsa, topluluk tarafından bakımı yapılan [GVX Desktop](https://github.com/ironpark/gvx-desktop) uygulamasına bakın.

> **CLI Yeniden Adlandırma Notu**: Bağımsız CLI ikilisi ve Go giriş noktası paketi, `v0.23` sürümünde `rungv` (`z.gfire.dev/gvx/cmd/rungv`) adından `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) adına değiştirilmiştir.

```sh
# Seçenek A: En son önceden derlenmiş sürümü indirin (işletim sistemi/mimariyi otomatik algılar; SHA-256 doğrular)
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

# İsteğe bağlı: GitHub CLI (gh) kuruluysa SLSA kaynağını doğrulayın
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Seçenek B: Go 1.27.4+ ile doğrudan kurun (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> macOS üzerinde (`darwin/arm64`), önceden derlenmiş sürüm arşivi zaten `com.apple.security.hypervisor` yetkisiyle imzalanmıştır (`xattr -d com.apple.quarantine ./rungvx` komutu tarayıcı karantina işaretini temizler). macOS üzerinde `go install` veya `go build` ile yerel olarak derlerseniz, ikiliyi `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"` komutuyla imzalayın.

### 1. Ayrıcalıksız Docker Engine Çalıştırma (`docker:dind`)

[`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) belgesini izleyerek, değiştirilmemiş bir `docker:dind` konteynerini Windows, macOS veya Linux üzerinde `rungvx` içinde çalıştırabilir ve ana makinedeki `docker` CLI ile kontrol edebilirsiniz:

```sh
# 1. Yönlendirilmiş Unix soketi için ana makine dizinini oluşturun
mkdir -p ~/.gvx

# 2. ext4lite birimi ile bir gvx sandbox içinde docker:dind başlatın
#    --auto-publish, `docker run -p` / Compose portlarını otomatik olarak 127.0.0.1 üzerine bağlar
#    (veya --auto-publish yerine statik `-p 127.0.0.1:9000-9019:9000-9019` kullanın)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

İkinci bir terminalde, ana makinedeki `docker` CLI'ı sandbox soketine yönlendirin (kurumsal TLS denetleyen bir proxy arkasında çalışırken `rungvx run` komutuna `--host-ca-certs` ekleyin):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Çıktı: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Ayrıcalıksız Sandbox'larda Kubernetes (`k3s` + `Calico`) Çalıştırma

[`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md) belgesini izleyerek, `gvx` `/dev/kmsg`, cgroup v2 (`memory.max` OOM öldürücüsü, `cpu.max` bant genişliği kısıtlaması, `pids.max` ve `io.stat`), `/proc/diskstats`, `wireguard` ve `vxlan` netlink aygıtları, `ipset` ve `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`) özelliklerini uyguladığından, değiştirilmemiş bir `rancher/k3s` imajı tek bir `rungvx` süreci içinde `Ready` durumuna ulaşır:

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

Ayrıca birden fazla `gvx` düğümünü WireGuard üzerinden birleştirebilir (`flannel-backend=wireguard-native` veya bir `wg0` ağ örgüsü ile) ve gömülü `etcd` yüksek erişilebilirliği ile çalıştırabilir ya da Kubernetes `NetworkPolicy` kurallarını tamamen kullanıcı alanında uygulamak için **Calico** (`FELIX_IPTABLESBACKEND=Legacy` ile `calico-vxlan.yaml`) çalıştırabilirsiniz.

### 3. `z.gfire.dev/gvx/pkg/gvx` ile Go'da Linux Konteynerlerini Gömme

Go uygulamaları, harici bir konteyner daemon'ı olmadan Linux konteynerlerini doğrudan gömebilir:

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

## Bu Serideki Diğer Okumalar

1. **[gvx: Tek Bir Ayrıcalıksız Süreçte Linux Konteynerleri, Docker ve Kubernetes Çalıştırma](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (bu yazı)
2. **[Root veya User Namespace Olmadan Docker, docker build ve docker compose Çalıştırma](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ve `/dev/fuse` erişiminin engellendiği kilitlenmiş sandbox'larda `docker:dind` ortamının nasıl başlatılacağı.
3. **[gvx ile gVisor ve İç İçe Sandbox'lar İçinde Docker-in-Docker Çalıştırma](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: `apt-get install docker.io` ve iç içe `runsc` komutlarının `gVisor` içinde beş çekirdek bariyeri nedeniyle neden başarısız olduğu ve `gvx`'in iç içe `docker:dind` ortamını paylaşılan bellek futex döngüsü kullanarak nasıl çalıştırdığı.
4. **[gvx ile AI Agent RL Rollout'ları için Hızlı İzole Docker Ortamları](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Yüzlerce paralel ayrıcalıksız `docker:dind` örneği ve 100 milisaniyelik kopyala-yaz `.ext4` birim sıfırlamaları ile `SWE-bench` ve ajan pekiştirmeli öğrenme rollout'larının ölçeklendirilmesi.
