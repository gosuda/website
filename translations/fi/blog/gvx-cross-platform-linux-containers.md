---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Linux Containers, Docker ja Kubernetes suorittaminen yhdessä etuoikeudettomassa prosessissa'
description: Tekninen yleiskatsaus gvx:stä (rungvx CLI ja Go SDK), turvallisuudeltaan vahvistetusta, alustojen välisestä container runtimesta, joka perustuu gVisor-käyttäjätilan kerneliin ja joka turvallisesti suorittaa Linux-containereita, Docker-in-Docker-ympäristöjä ja usean solmun HA Kubernetes-klustereita yhdessä yksityisoikeuksettomassa prosessissa Windowsissa, macOS:ssä, Linuxissa ja Androidissa.
language: fi
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Johdanto: Turvatut kontit ilman root-oikeuksia tai isäntädemoneita

Linux-konttien, `docker build`-komennon tai Kubernetesin ajaminen kehityskoneella, CI-ajurilla tai usean vuokralaisen pilvisolmulla pakottaa yleensä epämukavaan turvallisuuskompromissiin:

- **Linuxissa** tavanomaiset OCI-ajonaikaiset ympäristöt (`runc`, `crun`, `runsc`) edellyttävät joko `root`-oikeuksia, isännän `/var/run/docker.sock`-tiedoston paljastamista, `--privileged`-lippua (`CAP_SYS_ADMIN`) tai käyttäjänimiavaruuksia (`unshare(CLONE_NEWUSER)`), jotka laajentavat isäntäytimen hyökkäyspintaa.
- **Windowsissa** ja **macOS:ssä** konttimoottorit (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) käynnistävät täyden Linux-virtuaalikoneen ytimen WSL2:n, Hyper-V:n tai `Virtualization.framework`-kehyksen sisällä ja ajavat tuon virtuaalikoneen sisällä pysyvää taustademonia.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`-komentorivityökalu ja `z.gfire.dev/gvx/pkg/gvx` Go-SDK) tarjoaa **turvallisen, nollaoikeuksisen vaihtoehdon**. Se on rakennettu Googlen **gVisor**-käyttäjätilan Linux-ytimen (`Sentry`) ja käyttäjätilan verkkopinon (`netstack`) haarukkana, joka on seurattavissa upstreamista. Sen ero upstreamiin on alle `< 5.0%` ja se tarkastetaan viikoittaisia upstream-julkaisuja vastaan. `gvx` suorittaa muokkaamattomia `linux/amd64`- ja `linux/arm64`-ELF64-binäärejä sekä OCI-kontteja suoraan **yhdessä oikeuksettomassa, itse lukitussa isäntäprosessissa** Windowsissa, macOS:ssä, Linuxissa ja Androidissa.

> **Turvatakuu (kolmirenkainen syvän puolustuksen malli)**: `gvx` ei koskaan heikennä isäntäkäyttöjärjestelmän turvarajoja, ei asenna ydinajureita eikä vaadi koskaan `root`-oikeuksia, `sudo`-komentoa, isännällä `--privileged`-lippua tai `CLONE_NEWUSER`-lippua. Ennen yhdenkään vieraan ohjeen suorittamista `gvx` lukitsee oman isäntäprosessinsa käyttäen Windowsin Untrusted- ja Restricted-tokeneita sekä Job Object -objekteja, macOS:n Seatbelt-profiilia (`deny default`) tai Linuxin Landlockia, `PR_SET_NO_NEW_PRIVS`-lippua ja BPF `seccomp`-suodatinta. Kaikki vieraan järjestelmäkutsut, virtuaaliset `UID 0` -oikeudet, liitokset (`VFS2`) ja verkkotaulukot (`netstack`) on tiukasti rajattu muistiturvalliseen Go-kieliseen `Sentry`-ytimeen.

| Ajonaikainen ympäristö    | Isäntäkäyttöjärjestelmä                                           | Kylmäkäynnistys | Muistijalanjälki | Ylläpitäjän oikeudet tai `sudo` tarvitaan | Taustalla toimiva VM-demoni | Suora OCI-kuvan ajo |
| :------------------------ | :---------------------------------------------------------------- | --------------: | ---------------: | :---------------------------------------- | :-------------------------- | :------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) ja macOS (`arm64`)                     |    `~12–20 ms`  |        `~30 MiB` | Ei                                        | Ei                          | Kyllä               |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (vain valinnaisesti) | `~2–50 ms`      |        `~31 MiB` | Ei                                        | Ei                          | Kyllä               |
| **WSL2 / Docker Desktop**  | Windows ja macOS                                                  |  `800–2500 ms`  |      `> 512 MiB` | Kyllä (alkuasennus)                       | Kyllä                       | Vaatii demonin      |
| **QEMU (koko järjestelmä)** | Windows ja macOS                                                 | `1500–4000 ms`  |      `> 256 MiB` | Ei                                        | Ei                          | Vaatii levykuvan    |

Windowsissa tai macOS:ssä ei käynnisty mitään Linux-virtuaalikoneen ydintä. Isännällä ei ole taustademonia. Isäntäkäyttöjärjestelmä ei vaadi `root`-oikeuksia, `sudo`-komentoa, käyttäjänimiavaruuksia (`CLONE_NEWUSER`), `mount(2)`-kutsua, `TUN`/`TAP`-ajureita tai `CAP_NET_ADMIN`-oikeuksia. Tämän oikeuksettoman prosessin sisällä `gvx` ajaa **Docker-in-Docker (`docker:dind`)**-ympäristöä, `docker build`-komentoa, `docker compose`-komentoa ja **useita solmuja käsittävää korkean saatavuuden Kubernetesia (`k3s` upotetulla `etcd`:llä ja `Calico` CNI:llä)**.

---

## Konttielinkaari ja kolmirenkainen isäntälukitus

Jokainen `gvx`-hiekkalaatikko toimii yhdessä oikeuksettomassa isäntäprosessissa ja noudattaa kolmivaiheista elinkaarta: kaikkien tarvittavien isännän tiedostokuvaajien ja pistokkeiden esiavaaminen, isäntäprosessin käyttöjärjestelmän lukitseminen `pkg/hostlockdown`-paketilla ja siirtyminen prosessin sisäiseen `Sentry`-suoritussilmukkaan.

![gvx-konttielinkaari ja isännän itselukitus](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Ennen hallinnan siirtämistä ensimmäiselle vieraalle ohjeelle `gvx` avaa etukäteen välimuistissa olevien `.erofs`-kuvakerrosten tiedostokuvaajat, `.ext4`-volyymitiedostojen tiedostokuvaajat, `/workspace`-kohteen `*os.Root`-kahvan, ohjaus- ja tarkistuspisteiden tiedostokuvaajat (`-S`, `-checkpoint-dir`) sekä isännän verkkopistokkeet. Sen jälkeen se kutsuu `hostlockdown.Apply()`-funktiota:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Kutsuu `AdjustTokenPrivileges`-funktiota `SE_PRIVILEGE_REMOVED`-lipulla poistaakseen oikeudet paikallaan, käynnistää lukitut `winMountBroker`- ja `winNetBroker`-apusäikeet, sitoo `NULL_SID`-rajoitetut säietokenit taustalla toimivan siivoajan kautta, laskee **ensisijaisen tokenin itsensä Untrusted-eheystasolle (`S-1-16-0`)**, liittää prosessin anonyymiin Job Object -objektiin, jossa on `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` ja `JOB_OBJECT_UILIMIT_ALL`, ja ottaa käyttöön `DisallowWin32kSystemCalls = 1` -asetuksen `SetProcessMitigationPolicy`-funktion kautta.
2. **macOS XNU (`lockdown_darwin.go`)**: Kiinnittää `GOMAXPROCS`-arvon, asettaa `RLIMIT_NPROC = 0` ja soveltaa Seatbelt-profiilia, joka alkaa rivistä `(version 1)(deny default)` ja estää `process-fork`-, `process-exec*`-, sidotut `file-*`-avaukset sekä luvattomat sidonnat (sallien vain eksplisiittiset liitospolut ja `localhost:*`-sidonnat, kun `--auto-publish` tai `--dynamic-ports` on aktiivinen).
3. **Linux ja Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Soveltaa **Landlock-sääntöjoukon (ABI v1–v5)**, joka on rajattu liitettyihin isännän polkuihin kaikissa säikeissä, asettaa `PR_SET_NO_NEW_PRIVS`-lipun ja asentaa Sentryn BPF `seccomp`-sallittujen kutsujen listan kaikkiin säikeisiin (`SECCOMP_FILTER_FLAG_TSYNC`) sekä eksplisiittiset `EPERM`-säännöt kutsuille `execve`, `execveat`, `clone`, `openat` ja `socket`. (Androidilla `pkg/hostlockdown` tunnistaa Zygoten `seccomp`-suodattimen, ohittaa Landlockin ja luottaa käyttäjäkohtaisiin SELinux-verkkotunnuksiin.)

---

## Alustariippumaton järjestelmäkutsujen sieppaus ja 4 KB:n sivutus (`pkg/sentry/platform`)

Linux-ELF64-binäärit olettavat 4 KB (`0x1000`) muistisivun rakeisuuden `mmap(MAP_FIXED)`-segmenttikuvauksille. Windowsin `VirtualAlloc` ja `MapViewOfFile3` kuitenkin edellyttävät 64 KB (`0x10000`) tasausta, Apple Silicon -macOS (`darwin/arm64`), 16 KB:n Linux `arm64`-ytimet ja Android 16 käyttävät 16 KB (`0x4000`) isännän sivuja. Lisäksi kukin käyttöjärjestelmä vaatii erilaisen mekanismin Linuxin `SYSCALL`- (`amd64`) ja `SVC #0` (`arm64`) -käskyjen sieppaamiseen ilman Linux-virtuaalikoneen käynnistämistä.

`gvx` ratkaisee molemmat ongelmat suoritustaustaohjelmissa, jotka toteuttavat `pkg/sentry/platform.Context`-rajapinnan (valitaan `--backend=auto|whpx|hvf|systrap`-lipulla, kun taas `--platform linux/ARCH` valitsee OCI-kuvan arkkitehtuurin):

![gvx-alustan järjestelmäkutsujen sieppaus ja 4 KB:n sivutuksen mekaniikka](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windowsin laitteistomoottori: `platform/whpx` (`WinHvPlatform.dll`)

Ympäristöissä `windows/amd64` ja `windows/arm64` `platform/whpx` (joka jakaa `platform/hvcommon`-paketin `hvf`:n kanssa) luo kevyen hypervisor-osion `WHvCreatePartition`-funktiolla ilman vieraan käyttöjärjestelmän ytimen käynnistämistä:

- **64 KB:n ja 4 KB:n sivutuksen erottaja**: `whpx` rekisteröi jokaisen `pgalloc.MemoryFile`-alueen osiolle kerran `WHvMapGpaRange`-funktiolla. Myöhemmät `MapFile`- ja `Unmap`-kutsut muokkaavat ainoastaan osion sisäisiä vieraan sivutaulukoita ja pakottavat tarkat 4 KB:n `R/W/X`-oikeudet Windowsin 64 KB:n allokointirakeisuudesta huolimatta.
- **Nollakutsuinen rekisterivaihto `CommPage`-alueen kautta**:
  - `amd64`-arkkitehtuurilla vieraan Ring-3 `SYSCALL` siirtyy osion sisäiseen Ring-0 `MSR_LSTAR`-tynkään (`stubgen_x86.go`), joka tallentaa nopean polun järjestelmäkutsun GPR-rekisterit (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) jaettuun 4 KB:n `CommPage`-alueeseen ja suorittaa `HLT`-käskyn poistuakseen `WHvRunVirtualProcessor`-funktiosta.
  - `arm64`-arkkitehtuurilla vieraan EL0 `SVC #0` siirtyy EL1-vektoreihin (`stubgen_a64.go`), tallentaa rekisterit `X0..X8, SP_EL0, ELR_EL1, PSTATE` `CommPage`-alueeseen ja lataa arvon osoitteesta GPA nolla, joka ei ole varattu, laukaisten muistipoistumisen takaisin Sentryyn.

### 2. macOS:n laitteistomoottori: `platform/hvf` (`Hypervisor.framework`)

Apple Silicon -prosessorilla (`darwin/arm64`; Intel-Macit eivät ole tuettuja) `platform/hvf` ajaa konttisäikeitä `Hypervisor.framework`-kehyksen vCPU-ytimissä (`hv_vm_create`, `hv_vcpu_run`):

- **Kaksivaiheinen 4 KB:n muunnos 16 KB:n MMU-sivujen päällä**: Vaihe 2 (`hv_vm_map`) kuvaa 1 GiB:n muistitiedostopalat välitysfyysisen osoiteavaruuden (IPA) sisään kerran 16 KB:n isäntäsivun rakeisuudella oikeuksin `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. vCPU:n sisällä EL1 `bluepill`-tyhjä toteutus (`bluepill_arm64.go`) määrittää `TCR_EL1.TG0 = 0b00` (4 KB:n granulariteetti) `TTBR0_EL1`-rekisterissä ja täyttää 4 KB:n vaiheen 1 sivutaulukon merkinnät tarkoin `R-X`- tai `RW-` (`UXN=1`) -oikeuksin. Koska ARM64-MMU pakottaa vaiheiden 1 ja 2 oikeuksien leikkauksen, laitteisto pysäyttää oikeusvirheet tarkasti 4 KB:n rajoilla.
- **Järjestelmäkutsun pysäytys**: Vieraan EL0 `SVC #0` siirtyy EL1 `VBAR_EL1`-osoitteeseen, tallentaa rekisterit jaettuun 4 KB:n `CommPage`-alueeseen ja suorittaa `HVC #0`-käskyn palatakseen `hv_vcpu_run`-funktiosta Go-kielisen Sentry-säikeen pariin.

### 3. Windowsin valinnainen käyttäjätilamoottori: `platform/systrap` (`winsystrap`)

Kun laitteistovirtualisointi ei ole saatavilla (esimerkiksi sisäkkäisissä pilvivirtuaalikoneissa), `winsystrap` ajaa **luotettuja** vieraita työkuormia käyttäjätilassa ympäristöissä `windows/amd64` ja `windows/arm64`. Koska Windows ei tarjoa Linuxin `seccomp`-tyyppistä ytimen järjestelmäkutsujen pysäytysmekanismia, `--backend=auto` pysähtyy turvallisesti, kun WHP puuttuu, ellet nimenomaisesti valitse `--backend=systrap`- tai `-allow-unconfined-systrap`-asetusta:

- **Laitteistopohjainen `CR3`- / `TTBR0_EL1`-eristys**: Vieraat säikeet toimivat eristetyissä tynkäalaprosesseissa, jotka käynnistetään generoidusta 1 KB:n suoritettavasta tiedostosta (`stubimage_xplat.go`), ja niitä rajoittaa Low-Integrity-token sekä Job Object.
- **Paikallinen binäärikorjaus ja `winSysmsg` IPC**: `amd64`-arkkitehtuurilla korjain (`patcher_amd64_xplat.go`) korvaa 2-tavuiset `syscall`- (`0f 05`) -käskyt 5-tavuisilla `jmp rel32` -hyppyillä (tai `CC 90` -katkaisupisteillä, kun 5 tavun ikkuna ei ole saatavilla) nopean polun saarekkeeseen. `arm64`-arkkitehtuurilla `svc #0` korjataan `B`-haaraksi saarekkeen paikkaan. Saareke tallentaa rekisterit jaettuun `winSysmsg`-sivuun ja synkronoituu Sentryn kanssa `WaitOnAddress`- ja `WakeByAddressSingle`-funktioiden avulla, kun taas korjaamattomat katkaisut ja sivuvirheet pysähtyvät Windowsin Debug Object -objektiin (`WaitForDebugEventEx`).

### 4. Linuxin ja Androidin käyttäjätilamoottori: `platform/systrap`

Ympäristöissä `linux/amd64`, `linux/arm64` (sekä 4 KiB- että 16 KiB-isäntäsivut, `subblock_xplat.go`-tiedoston kautta) ja `android/arm64` (paketoituna `librungvx.so`-tiedostoksi `gvx-android.aar`-arkistossa) `systrap` ajaa vieraita säikeitä (`sysmsg`), jotka pysäyttävät vieraat järjestelmäkutsut `SECCOMP_RET_TRAP`-lipulla (`SIGSYS`) ja korjaavat `syscall`-kohdat binääritasolla jaettuun muistiin perustuvaan välityskoodiin (`sysmsg`), joka synkronoituu `SYS_FUTEX`-funktion kautta. Samalla tynkä `syscallThread` (`syscall_thread.go`) suorittaa osoiteavaruuden toimenpiteet (`mmap`, `munmap`, `clone`) `SECCOMP_RET_USER_NOTIF`-lipun (`_RUN_SECCOMP_LOOP`) kautta. Kun `gvx` ajetaan ulomman `gVisor`- (`runsc`) tai `rungvx`-hiekkalaatikon sisällä, jossa yksittäinen `SECCOMP_FILTER_FLAG_NEW_LISTENER`-paikka palauttaa `EBUSY`-virheen, `gvx` vaihtaa automaattisesti `syscallThread`-säikeen jaettuun muistiin perustuvaan futex-silmukkaan (`_RUN_SYSCALL_LOOP`). Tästä on tarkemmin kerrottu [tämän sarjan osassa 3](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Miten `gvx` kohdistaa vieraan Linuxin järjestelmäkutsut virtuaalisiin alijärjestelmiin ja isännän kahvoihin

Kun alustamoottori on pysäyttänyt vieraan `SYSCALL`- (`amd64`) tai `SVC #0`- (`arm64`) -käskyn ja kirjoittanut vieraan rekisterit 4 KB:n jaettuun sivuun (`CommPage`, `sysmsg` tai `winSysmsg`), hallinta palaa Go-kielisen `Sentry`-tehtävän goroutinelle (`pkg/sentry/kernel/task_syscall.go`). Sen sijaan että Linuxin järjestelmäkutsut välitettäisiin alla olevalle isännän käyttöjärjestelmän ytimelle, `Task.doSyscall()` tallentaa alkuperäisen rekisteritilan (`SyscallSaveOrig()`), arvioi mahdolliset vieraan BPF `seccomp`-suodattimet ja `ptrace`-pysäytykset sekä ohjaa järjestelmäkutsunumeron `linux.AMD64`- tai `linux.ARM64`-rajapinnan kautta (`pkg/sentry/syscalls/linux/linux64.go`, joka kattaa noin 370 Linuxin järjestelmäkutsua) neljään sisäiseen toimialueeseen:

![Miten gvx kohdistaa vieraan Linuxin järjestelmäkutsut alijärjestelmiin ja isäntäkäyttöjärjestelmään](/assets/images/gvx/gvx-syscall-mapping.png)

| Järjestelmäkutsujen toimialue | Edustavat vieraan Linuxin järjestelmäkutsut | Sisäinen `gvx`-alijärjestelmä (`pkg/sentry`) | Vuorovaikutus isännän käyttöjärjestelmän rajapinnan kanssa (`hostlockdown`-lukituksen jälkeen) |
| :---------------------------- | :----------------------------------------------- | :---------------------------------------------- | :--------------------------------------------------------------------------------------------- |
| **A. Prosessit, nimiavaruudet, liitokset ja synkronointi** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, virtuaaliset valtuustiedot, futex-taulukko ja muistissa oleva `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Nolla isännän järjestelmäkutsua** (100 % muistissa oleva Go-tila, täysin näkymätön isännän käyttöjärjestelmälle) |
| **B. Virtuaalinen muisti (`MM`)** | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create` | `mm.MemoryManager` (4 KB:n VMA-puu) ja `pgalloc.MemoryFile` | Kaksisuuntaiset 4 KB:n sivutaulukkopäivitykset `WHvMapGpaRange`-, `hv_vm_map`- + `TTBR0_EL1`- tai tynkä-`mmap`/`mprotect`-kutsujen kautta |
| **C. Tiedostot ja tallennus (`VFS2`)** | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch` | `vfs.VirtualFilesystem`-liitostaulukon reititin (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`) | Kaksisuuntainen `pread`/`pwrite` yhdelle kiinnitetylle `.erofs`-tiedostokuvaajalle tai yhdelle `.ext4`-tiedostokuvaajalle, rajatut suhteelliset polkukulut `*os.Root`-kohteessa tai `gvx-ctrl/2`-RPC |
| **D. Verkko ja Netfilter** | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)` | Käyttäjätilan `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`) | Hiekkalaatikon sisäinen liikenne käyttää **nollaa isännän järjestelmäkutsua**; ulkoinen liikenne kohdistuu `net.Dial`- / `net.Listen`-kutsuihin (`-net=nat`, valinnainen `--nat-policy-file` ja kaistanleveysrajat) tai yhteen UDP-pistokkeeseen (`-net=wg`) |

Kun käsittelijä palauttaa arvon `(rval, ctrl, err)`, `Task.doSyscallInvoke()` muuntaa mahdolliset virheet negatiiviseksi Linuxin `errno`-arvoksi (`-ExtractErrno(err, sysno)`), kirjoittaa paluuarvon takaisin jaettuun rekisterisivuun (`RAX` arkkitehtuurilla `amd64`, `X0` arkkitehtuurilla `arm64`) ja jatkaa vieraan suoritusta.

---

## Tallennus (`VFS2`), kaksiraiteinen verkko (`netstack`) ja reaaliaikainen ohjaus

Kaikki vieraiden tiedosto- ja verkko-operaatiot palvellaan Go-kielisen `Sentry`-ytimen sisällä `VFS2`-tiedostojärjestelmien ja kahden `pkg/netbackend`-raidan kautta:

![gvx VFS2-tallennusmoottorit ja kaksiraiteinen netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Tallennusmoottori | Liitosrooli `gvx`:ssä | Taustalla oleva isäntäresurssi | Isännän `openat`- / `NtCreateFile`-kutsut ajonaikana | Windows Defenderin (`WdFilter.sys`) tiedostokohtaiset tarkistukset |
| :---------------- | :-------------------- | :----------------------------- | ---------------------------------------------------: | -------------------------------------------------------------------: |
| **`fsimpl/erofs`** | Vain luku -tilassa olevat OCI-kuvan alemmat kerrokset | Yksi `<sha256>.erofs`-tiedosto kerrosta kohden | `0` | `0` |
| **`fsimpl/ext4lite`** | Nimetyt volyymit (`-v name:/path`), `-rootfs-volume` ja `type=overlay`-kerrokset | Yksi `<name>.ext4`-tiedosto volyymia kohden | `0` | `0` |
| **`fsimpl/hostfs`** | Isännän sidotut liitokset (`-workspace`, `-v /host:/guest`, yhden tiedoston liitokset) | Kiinnitetty `*os.Root`-isäntäkahva | `O(depth)` jokaista välimuistittomaa avausta kohden | `1` isännän tiedoston sulkemista kohden |

### Miksi `ext4lite` on tärkeä Dockerille, Kubernetesille ja paketinhallinnoille

Kymmenien tuhansien konttitiedostojen purkaminen tai kirjoittaminen suoraan Windowsin NTFS- tai macOS:n APFS-tiedostojärjestelmään laukaisee virustorjunnan minifilter-tarkistuksia (`WdFilter.sys`), kirjainkokoherkkyyden törmäyksiä ja puuttuvia POSIX-laajennettuja attribuutteja.

`pkg/sentry/fsimpl/ext4lite` toteuttaa puhtaasti Go-kielisen `ext4`-tiedostojärjestelmän yhden etukäteen avatun isäntätiedoston sisällä (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` Windowsissa, `~/Library/Application Support/gvx/volumes/<name>.ext4` macOS:ssä tai `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` Linuxissa ja Androidilla; ohitus `-volume-dir`-lipulla tai `GVX_VOLUME_DIR`-ympäristömuuttujalla), ja siinä on:

- **4 KiB:n lohkot ja 16 MiB:n dynaamiset lohkoryhmät (`meta_bg`, enintään 64 TiB)**: Kasvaa dynaamisesti ilman harvatiedostojen allokointiviiveitä (`fallocate` Linuxissa, `fcntl(F_PREALLOCATE)` macOS:ssä, `FileAllocationInfo` Windowsissa), tukee `size=`-kasvurajoja ja `ephemeral`-väliaikaisia volyymeja, poistaa vapautuneita aukkoja verkossa (`FITRIM`) ja tiivistää käyttämättömät loppuryhmät puhtaan irrotuksen yhteydessä tai komennolla `rungvx volume compact`.
- **JBD2-järjestetyn tilan loki (inode 8) ja jaetut lukitukset**: Atomiset transaktiotallennukset CRC-32-tarkistussummilla ja peruutuslohkoilla, `fsckLite`-palautus, `cgroup2`-laskurit `io.stat` ja `/proc/diskstats`, sekä `LOCK_SH`-lukitukset vain luku -tilassa, jotka mahdollistavat kopioi-kirjoittaessa tapahtuvan volyymihaarautumisen (`--mount type=overlay,src=base,upper=branch,dst=/path`) sekä pysyvät juurijärjestelmät (`-rootfs-volume`).
- **`overlayfs`-ylemmän kerroksen tuki**: Toteuttaa `trusted.overlay.*`- ja `security.capability`-laajennetut attribuutit, merkkilaitteiden poistomerkinnät (`0:0`), `d_type`-hakemistomerkintöjen raportoinnin ja `RENAME_EXCHANGE`-toiminnon.

### Reaaliaikainen ohjaus (`gvx-ctrl/2`), tarkistuspisteet ja palautus sekä laajennukset

Uudemmat `gvx`-julkaisut laajentavat yhden prosessin mallia elinkaaren hallintatyökaluilla, jotka ovat turvallisia lukituksen kannalta:

- **Reaaliaikainen ohjaus (`gvx-ctrl/2`)**: `-S`/`--control-socket` (tai `--name NAME --control`) -asetuksen sitominen ennen lukitusta mahdollistaa komennot `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, reaaliaikaisen `update`-komennon (muisti, CPU-kiintiö, PID:t, LAN-eristys, NAT-kaistanleveys, säätimet), `port` / `port-forward`, `unix-forward`, `net-policy` ja asiakaspalvelimen tarjoaman `mount serve` (`fsimpl/rpcfs`) ilman isäntärajoitusten heikentämistä.
- **Lukituksen kanssa yhteensopiva tarkistuspiste ja palautus**: `-checkpoint-dir`- ja `-S`-kohteiden esiavaaminen mahdollistaa sen, että `rungvx checkpoint` tallentaa koko vieraan muistin, tehtävätilan, liitokset ja verkkonimiavaruudet 4-tiedostoiseen pakettiin (`manifest.json`, `state.img`, `pages.meta`, `pages.img`), ja jatkaa sen uudessa, lukitussa prosessissa komennolla `rungvx restore`.
- **Hiekkalaatikon laajennusrajapinta (`ext/`-alimoduuli)**: Pitää ydin-`rungvx`-binäärin puhtaana Go-koodina (`CGO_ENABLED=0`) ja sallii käännösaikaiset valinnaiset laajennukset, kuten macOS:n ilman näyttöä toimivan GPU-renderöinnin (`ext/cmd/rungvx`, käännetty lipulla `-tags ext_gpu`, tukee `-gpu=venus`- ja `-gpu=virgl`-asetuksia `gvx-gpu-renderer`-työkalun kautta). Suorita `rungvx version -V` tarkastaaksesi käännösvaihtoehdot ja laajennukset.
- **SDK:n tallennus, verkko ja kevyt julkaisupakkaus (`v0.25`–`v0.27`)**: Tukee ulkoisia `hostfs`-metatietohakemistoja (`WorkspaceMetaDir`, `Mount.MetaDir`), valinnaisia rajattuja isännän natiiveja symbolisia linkkejä (`--mount ...,symlinks=contained`), upottajan tarjoamia L3-pakettilinkkejä (`NetModeLink` / `Config.LinkConn`), jaettuja `LayerCache`-instansseja pysyvällä `.erofs.id`-vahvistusvälimuistilla sekä kuolleiden metodien poistettuja julkaisukäännöksiä (`tools/slimlink`, joka pienentää arkiston kokoa 13–14 %).

---

## Käytännön työkuormat: Docker Engine, Kubernetes (`k3s` + `Calico`) ja Go SDK

### `rungvx`-komennon asennus: SLSA-todennetut valmiit julkaisut tai `go install`

Voit ladata valmiiksi käännetyn `rungvx`-arkiston järjestelmille `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` tai `android/arm64` (`gvx-android.aar`) [GitHub-julkaisuista](https://github.com/gfire-sigs/gvx/releases) (jokaisen rakentaa SLSA-julkaisuputki Sigstore-alkuperätiedoston ja `SHA256SUMS`-tiedoston kanssa), tai asentaa suoraan lähdekoodista Go `1.27.4+` -versiolla (`go install`). Graafista käyttöliittymää macOS:lle tai Windowsille varten katso yhteisön ylläpitämä [GVX Desktop](https://github.com/ironpark/gvx-desktop) -sovellus.

> **Komentorivityökalun nimen muutos**: Itsenäinen komentorivibinääri ja Go-sisääntulopaketti nimettiin uudelleen `rungv`-nimestä (`z.gfire.dev/gvx/cmd/rungv`) nimeen `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) versiossa `v0.23`.

```sh
# Vaihtoehto A: Lataa uusin valmiiksi käännetty julkaisu (tunnistaa käyttöjärjestelmän ja arkkitehtuurin automaattisesti; tarkistaa SHA-256)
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

# Valinnainen: tarkista SLSA-alkuperä, jos GitHub CLI (gh) on asennettu
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Vaihtoehto B: Asenna suoraan Go 1.27.4+:lla (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> macOS:llä (`darwin/arm64`) valmiiksi käännetty julkaisuarkisto on jo allekirjoitettu `com.apple.security.hypervisor`-oikeudella (`xattr -d com.apple.quarantine ./rungvx` poistaa selaimen karanteenimerkinnän). Jos käännät binäärin paikallisesti `go install`- tai `go build`-komennolla macOS:llä, allekirjoita binääri komennolla `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Oikeuksettoman Docker Enginen ajaminen (`docker:dind`)

[`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md)-ohjeen mukaisesti voit ajaa muokkaamattoman `docker:dind`-kontin `rungvx`:n sisällä Windowsissa, macOS:ssä tai Linuxissa ja hallita sitä isännän `docker`-komentorivityökalulla:

```sh
# 1. Luo isännälle hakemisto välitettyä Unix-pistokkeetta varten
mkdir -p ~/.gvx

# 2. Käynnistä docker:dind gvx-hiekkalaatikossa ext4lite-taltiolla
#    --auto-publish sitoo `docker run -p`- ja Compose-portit automaattisesti osoitteeseen 127.0.0.1
#    (tai korvaa --auto-publish staattisella `-p 127.0.0.1:9000-9019:9000-9019`-asetuksella)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Toisessa terminaalissa ohjaa isännän `docker`-komentorivityökalu hiekkalaatikon pistokkeeseen (lisää `--host-ca-certs` komentoon `rungvx run`, kun toimit yrityksen TLS-tarkastavan välityspalvelimen takana):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Tuloste: overlayfs Alpine Linux ... (konttiympäristössä)

docker build -t myapp ./app
docker compose up -d
```

### 2. Kubernetesin (`k3s` + `Calico`) ajaminen oikeudettomissa hiekkalaatikoissa

[`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md)-ohjeen mukaisesti, koska `gvx` toteuttaa `/dev/kmsg`-laitteen, cgroup v2 -version (`memory.max` OOM-tappajan, `cpu.max` kaistanleveyskuristuksen, `pids.max`-rajan ja `io.stat`-laskurit), `/proc/diskstats`-tiedoston, `wireguard`- ja `vxlan`-netlink-laitteet, `ipset`-työkalun sekä `iptables-legacy`-työkalun (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), muokkaamaton `rancher/k3s`-kuva saavuttaa tilan `Ready` yhden `rungvx`-prosessin sisällä:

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

Voit myös liittää useita `gvx`-solmuja WireGuardin kautta (`flannel-backend=wireguard-native` tai `wg0`-verkko) upotetulla `etcd`:n korkealla saatavuudella tai ajaa **Calicoa** (`calico-vxlan.yaml` asetuksella `FELIX_IPTABLESBACKEND=Legacy`) Kubernetesin `NetworkPolicy`-sääntöjen täysimittaiseen toteutukseen kokonaan käyttäjätilassa.

### 3. Linux-konttien upottaminen Go-kieliseen ohjelmaan `z.gfire.dev/gvx/pkg/gvx`-paketin kautta

Go-sovellukset voivat upottaa Linux-kontteja suoraan ilman ulkoista konttidemonia:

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

## Lisälukemista tästä sarjasta

1. **[gvx: Linux-konttien, Dockerin ja Kubernetesin ajaminen yhdessä oikeuksettomassa prosessissa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (tämä kirjoitus)
2. **[Docker-, docker build- ja docker compose -komentojen ajaminen ilman root-oikeuksia tai käyttäjänimiavaruuksia](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Miten `docker:dind` käynnistetään lukituissa hiekkalaatikoissa, joissa `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ja `/dev/fuse` on estetty.
3. **[Docker-in-Docker -ympäristön ajaminen gVisorin ja sisäkkäisten hiekkalaatikoiden sisällä gvx:llä](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Miksi `apt-get install docker.io` ja sisäkkäinen `runsc` epäonnistuvat `gVisorin` sisällä viiden ydintason esteen takia ja miten `gvx` ajaa sisäkkäistä `docker:dind`-ympäristöä jaetun muistin futex-silmukan avulla.
4. **[Nopeat eristetyt Docker-ympäristöt tekoälyagenttien RL-ajoihin gvx:n avulla](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: `SWE-bench`-testien ja agenttien vahvistusoppimisen skaalaaminen sadoilla rinnakkaisilla oikeudettomilla `docker:dind`-instansseilla ja 100 millisekunnin kopioi-kirjoittaessa tapahtuvilla `.ext4`-volyymien palautuksilla.
