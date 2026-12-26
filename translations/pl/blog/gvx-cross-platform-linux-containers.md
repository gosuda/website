---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: uruchamianie kontenerów Linux, Docker oraz Kubernetes w jednym nieuprzywilejowanym procesie'
description: Przegląd techniczny gvx (CLI rungvx oraz Go SDK), wzmocnionego pod względem bezpieczeństwa, wieloplatformowego runtime kontenerów zbudowanego na bazie jądra user-space gVisor, które bezpiecznie uruchamia kontenery Linux, Docker-in-Docker oraz wielowęzłowe klastry HA Kubernetes w pojedynczym nieuprzywilejowanym procesie w systemach Windows, macOS, Linux i Android.
language: pl
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Wprowadzenie: kontenery o podwyższonym poziomie bezpieczeństwa bez uprawnień root i daemonów hosta

Uruchamianie kontenerów Linux, polecenia `docker build` lub platformy Kubernetes na maszynie deweloperskiej, w środowisku CI runner albo na wielodzierżawionym węźle chmurowym zazwyczaj wymusza niekorzystny kompromis w zakresie bezpieczeństwa:

- W systemie **Linux** standardowe środowiska OCI runtime (`runc`, `crun`, `runsc`) wymagają uprawnień `root`, udostępnienia gniazda `/var/run/docker.sock` hosta, trybu `--privileged` (`CAP_SYS_ADMIN`) lub przestrzeni nazw użytkowników (`unshare(CLONE_NEWUSER)`), co poszerza powierzchnię ataku na jądro systemu hosta.
- W systemach **Windows** i **macOS** silniki kontenerowe (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) uruchamiają pełne jądro maszyny wirtualnej Linux wewnątrz WSL2, Hyper-V lub `Virtualization.framework` oraz utrzymują stale działający proces daemon w tle wewnątrz tej maszyny wirtualnej.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI oraz Go SDK `z.gfire.dev/gvx/pkg/gvx`) stanowi **bezpieczną alternatywę niewymagającą żadnych uprawnień uprzywilejowanych**. Zaprojektowane jako możliwe do śledzenia z upstream odgałęzienie jądra Linux user-space firmy Google **gVisor** (`Sentry`) oraz stosu sieciowego user-space (`netstack`), z audytowaną różnicą `< 5.0%` względem cotygodniowych wydań upstream, rozwiązanie `gvx` wykonuje niezmodyfikowane pliki binarne ELF64 dla architektur `linux/amd64` i `linux/arm64` oraz kontenery OCI bezpośrednio wewnątrz **pojedynczego nieuprzywilejowanego, samodzielnie zablokowanego procesu hosta** w systemach Windows, macOS, Linux i Android.

> **Gwarancja bezpieczeństwa (trójpierścieniowa obrona w głąb, Defense-in-Depth)**: `gvx` nigdy nie osłabia granic bezpieczeństwa systemu operacyjnego hosta, nigdy nie instaluje sterowników jądra i nigdy nie wymaga uprawnień `root`, `sudo`, flagi `--privileged` na hoście ani `CLONE_NEWUSER`. Przed wykonaniem choćby jednej instrukcji gościa `gvx` blokuje własny proces hosta przy użyciu tokenów Untrusted/Restricted oraz obiektów Job Object w systemie Windows, mechanizmu Seatbelt (`deny default`) w systemie macOS albo kombinacji Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` w systemie Linux. Wszystkie wywołania systemowe gościa, wirtualne uprawnienia `UID 0`, punkty montowania (`VFS2`) oraz tablice sieciowe (`netstack`) pozostają ściśle odizolowane wewnątrz bezpiecznego pamięciowo jądra `Sentry` napisanego w języku Go.

| Runtime                    | System operacyjny hosta                                            |        Zimny start | Zużycie pamięci | Wymagany administrator lub `sudo` | Daemon VM w tle | Bezpośrednie uruchamianie obrazów OCI |
| :------------------------- | :----------------------------------------------------------------- | -----------------: | --------------: | :-------------------------------- | :-------------- | :------------------------------------ |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) i macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | Nie                               | Nie             | Tak                                   |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (tylko opt-in) |     `~2 to 50 ms` |        `~31 MiB` | Nie                               | Nie             | Tak                                   |
| **WSL2 / Docker Desktop**  | Windows i macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | Tak (konfiguracja początkowa)     | Tak             | Wymaga daemona                        |
| **QEMU (pełny system)**    | Windows i macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | Nie                               | Nie             | Wymaga obrazu dysku                   |

W systemach Windows ani macOS nie jest uruchamiane żadne jądro maszyny wirtualnej Linux. Na hoście nie działa żaden daemon w tle. System operacyjny hosta nie wymaga uprawnień `root`, `sudo`, przestrzeni nazw użytkowników (`CLONE_NEWUSER`), wywołania `mount(2)`, sterowników `TUN`/`TAP` ani uprawnienia `CAP_NET_ADMIN`. Wewnątrz tego nieuprzywilejowanego procesu `gvx` uruchamia **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` oraz **wielowęzłowy klaster High-Availability Kubernetes (`k3s` z wbudowanym `etcd` oraz CNI `Calico`)**.

---

## Cykl życia kontenera i trójpierścieniowa blokada hosta

Każdy sandbox `gvx` działa w obrębie jednego nieuprzywilejowanego procesu hosta i egzekwuje trójfazowy cykl życia: wstępne otwarcie wszystkich wymaganych deskryptorów plików oraz gniazd hosta, zablokowanie procesu systemu operacyjnego hosta za pośrednictwem pakietu `pkg/hostlockdown`, a następnie wejście do wewnętrznej pętli wykonawczej `Sentry`.

![Cykl życia kontenera gvx i samoblokada hosta](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Przed przekazaniem sterowania do pierwszej instrukcji gościa `gvx` wstępnie otwiera buforowane deskryptory warstw obrazów `.erofs`, deskryptory plików wolumenów `.ext4`, uchwyt `*os.Root` dla `/workspace`, deskryptory sterowania i punktów kontrolnych (`-S`, `-checkpoint-dir`) oraz gniazda sieciowe hosta, po czym wywołuje funkcję `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: wywołuje `AdjustTokenPrivileges` z flagą `SE_PRIVILEGE_REMOVED`, aby trwale usunąć przywileje w miejscu, uruchamia zablokowane wątki pomocnicze `winMountBroker` i `winNetBroker`, wiąże ograniczone tokeny wątków `NULL_SID` za pomocą wątku porządkującego działającego w tle, obniża **sam token podstawowy do poziomu integralności Untrusted (`S-1-16-0`)**, przypisuje proces do anonimowego obiektu Job Object z ustawieniami `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` oraz `JOB_OBJECT_UILIMIT_ALL`, a także włącza `DisallowWin32kSystemCalls = 1` poprzez `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: ustala stałą wartość `GOMAXPROCS`, ustawia `RLIMIT_NPROC = 0` i stosuje profil Seatbelt zaczynający się od `(version 1)(deny default)`, który blokuje `process-fork`, `process-exec*`, niepowiązane operacje otwarcia `file-*` oraz nieautoryzowane operacje bind (zezwalając wyłącznie na jawnie zamontowane ścieżki oraz wiązania `localhost:*`, gdy aktywne są opcje `--auto-publish` lub `--dynamic-ports`).
3. **Linux i Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: stosuje **zestaw reguł Landlock (ABI v1–v5)** ograniczony do zamontowanych ścieżek hosta dla wszystkich wątków, ustawia `PR_SET_NO_NEW_PRIVS` oraz instaluje białą listę BPF `seccomp` komponentu Sentry dla wszystkich wątków (`SECCOMP_FILTER_FLAG_TSYNC`) z jawnymi regułami `EPERM` dla wywołań `execve`, `execveat`, `clone`, `openat` i `socket`. (W systemie Android pakiet `pkg/hostlockdown` wykrywa filtr `seccomp` procesu Zygote, pomija Landlock i polega na domenach SELinux przypisanych do poszczególnych UID.)

---

## Wieloplatformowe przechwytywanie wywołań systemowych i stronicowanie 4 KB (`pkg/sentry/platform`)

Pliki binarne Linux ELF64 zakładają ziarnistość stron pamięci wynoszącą 4 KB (`0x1000`) dla mapowań segmentów `mmap(MAP_FIXED)`. Tymczasem funkcje Windows `VirtualAlloc` oraz `MapViewOfFile3` wymuszają wyrównanie do 64 KB (`0x10000`), natomiast system macOS na procesorach Apple Silicon (`darwin/arm64`), jądra Linux `arm64` ze stronami 16 KB oraz system Android 16 wykorzystują strony hosta o rozmiarze 16 KB (`0x4000`). Ponadto każdy system operacyjny wymaga odmiennego mechanizmu przechwytywania instrukcji Linux `SYSCALL` (`amd64`) oraz `SVC #0` (`arm64`) bez uruchamiania maszyny wirtualnej Linux.

Rozwiązanie `gvx` rozwiązuje oba te problemy w ramach backendów wykonawczych implementujących interfejs `pkg/sentry/platform.Context` (wybieranych za pomocą flagi `--backend=auto|whpx|hvf|systrap`, podczas gdy flaga `--platform linux/ARCH` wybiera architekturę obrazu OCI):

![Mechanizmy przechwytywania syscall i stronicowania 4 KB na platformach gvx](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Sprzętowy silnik Windows: `platform/whpx` (`WinHvPlatform.dll`)

W systemach `windows/amd64` oraz `windows/arm64` moduł `platform/whpx` (współdzielący `platform/hvcommon` z `hvf`) tworzy lekką partycję hypervisora za pomocą funkcji `WHvCreatePartition` bez uruchamiania jądra systemu operacyjnego gościa:

- **Rozdzielenie stronicowania 64 KB i 4 KB**: `whpx` jednokrotnie rejestruje każdą arenę `pgalloc.MemoryFile` w partycji poprzez `WHvMapGpaRange`. Kolejne wywołania `MapFile` oraz `Unmap` modyfikują wyłącznie wewnętrzne tablice stron gościa w partycji, egzekwując dokładne uprawnienia `R/W/X` z ziarnistością 4 KB pomimo narzuconej przez Windows ziarnistości alokacji 64 KB.
- **Wymiana rejestrów bez wywołań API przez `CommPage`**:
  - W architekturze `amd64` instrukcja `SYSCALL` wykonywana w trybie Ring-3 gościa przechodzi do wewnętrznej procedury Ring-0 `MSR_LSTAR` (`stubgen_x86.go`), która zapisuje rejestry ogólnego przeznaczenia szybkiej ścieżki syscall (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) na współdzielonej stronie `CommPage` o rozmiarze 4 KB i wykonuje instrukcję `HLT`, aby opuścić `WHvRunVirtualProcessor`.
  - W architekturze `arm64` instrukcja `SVC #0` wykonywana w trybie EL0 gościa wchodzi do wektorów EL1 (`stubgen_a64.go`), zapisuje rejestry `X0..X8, SP_EL0, ELR_EL1, PSTATE` na stronie `CommPage` i wykonuje odczyt z niezmapowanego adresu GPA zero, wywołując wyjście pamięciowe z powrotem do Sentry.

### 2. Sprzętowy silnik macOS: `platform/hvf` (`Hypervisor.framework`)

Na platformie Apple Silicon (`darwin/arm64`; komputery Mac z procesorami Intel nie są obsługiwane) moduł `platform/hvf` uruchamia wątki kontenera wewnątrz vCPU dostarczanych przez `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Dwustopniowa translacja MMU 4 KB na 16 KB**: etap drugi (`hv_vm_map`) jednokrotnie mapuje fragmenty pliku pamięci o rozmiarze 1 GiB do przestrzeni Intermediate Physical Address (IPA) z ziarnistością stron hosta 16 KB oraz flagami `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Wewnątrz vCPU procedura EL1 `bluepill` (`bluepill_arm64.go`) konfiguruje `TCR_EL1.TG0 = 0b00` (ziarnistość 4 KB) w rejestrze `TTBR0_EL1` i wypełnia wpisy tablicy stron etapu pierwszego o rozmiarze 4 KB dokładnymi uprawnieniami `R-X` lub `RW-` (`UXN=1`). Ponieważ MMU architektury ARM64 egzekwuje część wspólną uprawnień etapu pierwszego i drugiego, sprzęt zgłasza błędy uprawnień dokładnie na granicach 4 KB.
- **Pułapka syscall**: instrukcja `SVC #0` wykonywana w trybie EL0 gościa powoduje pułapkę do wektora EL1 `VBAR_EL1`, zapis rejestrów na współdzielonej stronie `CommPage` o rozmiarze 4 KB oraz wykonanie `HVC #0` w celu powrotu z `hv_vcpu_run` do wątku Go komponentu Sentry.

### 3. Opcjonalny silnik user-mode dla Windows: `platform/systrap` (`winsystrap`)

Gdy wirtualizacja sprzętowa jest niedostępna (na przykład wewnątrz zagnieżdżonych maszyn wirtualnych w chmurze), `winsystrap` uruchamia **zaufane** obciążenia gościa w trybie user-mode w systemach `windows/amd64` oraz `windows/arm64`. Ponieważ Windows nie udostępnia mechanizmu przechwytywania wywołań systemowych w jądrze porównywalnego z linuksowym `seccomp`, tryb `--backend=auto` kończy działanie w sposób bezpieczny (fail closed) w przypadku braku WHP, chyba że użytkownik jawnie wybierze `--backend=systrap` lub `-allow-unconfined-systrap`:

- **Sprzętowa izolacja `CR3` / `TTBR0_EL1`**: wątki gościa działają wewnątrz odizolowanych podprocesów pośredniczących uruchamianych z wygenerowanego pliku wykonywalnego o rozmiarze 1 KB (`stubimage_xplat.go`), ograniczonego tokenem Low-Integrity oraz obiektem Job Object.
- **Łatanie binarne w miejscu i IPC `winSysmsg`**: w architekturze `amd64` mechanizm patchera (`patcher_amd64_xplat.go`) zastępuje 2-bajtowe instrukcje `syscall` (`0f 05`) 5-bajtowym skokiem `jmp rel32` (albo pułapką breakpoint `CC 90`, gdy 5-bajtowe okno nie jest dostępne) prowadzącym do wyspy szybkiej ścieżki (fast-path island). W architekturze `arm64` instrukcja `svc #0` jest łatana instrukcją gałęzi `B` do odpowiedniego slotu na wyspie. Wyspa zapisuje rejestry na współdzielonej stronie `winSysmsg` i synchronizuje się z Sentry poprzez `WaitOnAddress` oraz `WakeByAddressSingle`, podczas gdy niezałatane pułapki i błędy stron zatrzymują wykonanie na obiekcie Windows Debug Object (`WaitForDebugEventEx`).

### 4. Silnik user-mode dla systemów Linux i Android: `platform/systrap`

W systemach `linux/amd64`, `linux/arm64` (zarówno ze stronami hosta 4 KiB, jak i 16 KiB, dzięki `subblock_xplat.go`) oraz `android/arm64` (pakowany jako `librungvx.so` wewnątrz `gvx-android.aar`) moduł `systrap` uruchamia wątki gościa (`sysmsg`), które przechwytują wywołania systemowe gościa poprzez `SECCOMP_RET_TRAP` (`SIGSYS`) i binarnie łatają miejsca wywołania `syscall`, przekierowując je do trampoliny w pamięci współdzielonej (`sysmsg`) synchronizowanej za pomocą `SYS_FUTEX`, podczas gdy wątek pomocniczy `syscallThread` (`syscall_thread.go`) wykonuje operacje na przestrzeni adresowej (`mmap`, `munmap`, `clone`) przez `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Gdy `gvx` działa wewnątrz zewnętrznego sandboxa `gVisor` (`runsc`) lub `rungvx`, w którym pojedynczy slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` zwraca `EBUSY`, `gvx` automatycznie przełącza wątek `syscallThread` na pętlę futex w pamięci współdzielonej (`_RUN_SYSCALL_LOOP`), co szczegółowo opisano w [części 3 tej serii](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## W jaki sposób `gvx` odwzorowuje wywołania systemowe Linux gościa na podsystemy wirtualne i uchwyty hosta

Gdy silnik platformy przechwyci instrukcję `SYSCALL` (`amd64`) lub `SVC #0` (`arm64`) gościa i zapisze jego rejestry na współdzielonej stronie o rozmiarze 4 KB (`CommPage`, `sysmsg` lub `winSysmsg`), sterowanie wraca do gorutyny zadania `Sentry` w języku Go (`pkg/sentry/kernel/task_syscall.go`). Zamiast przekazywać linuksowe wywołania systemowe do jądra systemu operacyjnego hosta, funkcja `Task.doSyscall()` zapisuje pierwotny stan rejestrów (`SyscallSaveOrig()`), ewaluuje ewentualne wewnętrzne filtry BPF `seccomp` gościa oraz punkty zatrzymania `ptrace`, a następnie kieruje numer wywołania systemowego przez tablice `linux.AMD64` lub `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, obejmujące ~370 wywołań systemowych Linux) do czterech wewnętrznych domen:

![Jak gvx mapuje wywołania systemowe Linux gościa na podsystemy i system hosta](/assets/images/gvx/gvx-syscall-mapping.png)

| Domena syscall                                   | Reprezentatywne wywołania systemowe Linux gościa                                                                            | Wewnętrzny podsystem `gvx` (`pkg/sentry`)                                                                                     | Interakcja na granicy systemu hosta (po `hostlockdown`)                                                                                                                                      |
| :----------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **A. Procesy, przestrzenie nazw, montowanie i synchronizacja** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, wirtualne poświadczenia, tablica futex oraz działający w pamięci `VFS2` (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`) | **Zero wywołań syscall hosta** (100% stanu w pamięci Go; całkowicie niewidoczne dla systemu operacyjnego hosta)                                                                              |
| **B. Pamięć wirtualna (`MM`)**                   | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (drzewo VMA 4 KB) i `pgalloc.MemoryFile`                                                                    | Dwukierunkowe aktualizacje tablic stron 4 KB przez `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1` lub pomocnicze `mmap`/`mprotect`                                                              |
| **C. Pliki i pamięć masowa (`VFS2`)**            | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Router tablicy montowania `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)         | Dwukierunkowe operacje `pread`/`pwrite` na 1 przypiętym FD `.erofs` lub 1 FD `.ext4`, ograniczone relatywne przejścia na `*os.Root` albo RPC `gvx-ctrl/2`                                     |
| **D. Sieć i Netfilter**                          | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | Przestrzeń użytkownika `pkg/tcpip` (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)         | Ruch wewnątrz sandboxa wykonuje **zero wywołań syscall hosta**; ruch zewnętrzny mapowany jest na `net.Dial`/`net.Listen` (`-net=nat`, opcjonalnie `--nat-policy-file` i limity przepustowości) lub 1 gniazdo UDP (`-net=wg`) |

Po zwróceniu przez procedurę obsługi wartości `(rval, ctrl, err)` funkcja `Task.doSyscallInvoke()` konwertuje ewentualny błąd na ujemną wartość linuksowego `errno` (`-ExtractErrno(err, sysno)`), zapisuje wartość zwracaną z powrotem na współdzielonej stronie rejestrów (`RAX` w `amd64`, `X0` w `arm64`) i wznawia wykonanie kodu gościa.

---

## Pamięć masowa (`VFS2`), dwutorowa sieć (`netstack`) i sterowanie na żywo

Wszystkie operacje plikowe i sieciowe gościa są obsługiwane wewnątrz komponentu `Sentry` w języku Go poprzez systemy plików `VFS2` oraz dwa tory pakietu `pkg/netbackend`:

![Silniki pamięci masowej VFS2 oraz dwutorowy Netstack w gvx](/assets/images/gvx/gvx-storage-netstack.png)

| Silnik pamięci masowej | Rola montowania w `gvx`                                                  | Zasób wspierający na hoście            | Wywołania `openat` / `NtCreateFile` hosta w czasie wykonania | Skanowania poszczególnych plików przez Windows Defender (`WdFilter.sys`) |
| :--------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -----------------------------------------------------------: | ---------------------------------------------------------------------: |
| **`fsimpl/erofs`**     | Warstwy dolne obrazów OCI wyłącznie do odczytu                           | Pojedynczy plik `<sha256>.erofs` na warstwę |                                                          `0` |                                                                    `0` |
| **`fsimpl/ext4lite`**  | Nazwane wolumeny (`-v name:/path`), `-rootfs-volume`, warstwy `type=overlay` | Pojedynczy plik `<name>.ext4` na wolumen |                                                          `0` |                                                                    `0` |
| **`fsimpl/hostfs`**    | Montowania typu bind z hosta (`-workspace`, `-v /host:/guest`, pojedyncze pliki) | Przypięty uchwyt hosta `*os.Root`      |                     `O(depth)` na niebuforowane otwarcie |                                  `1` na zamknięcie pliku hosta |

### Dlaczego `ext4lite` ma znaczenie dla Docker, Kubernetes i menedżerów pakietów

Rozpakowywanie lub zapisywanie dziesiątek tysięcy plików kontenerowych bezpośrednio na systemach plików Windows NTFS lub macOS APFS wywołuje skanowania sterownika minifiltra antywirusowego (`WdFilter.sys`), konflikty wielkości liter w nazwach plików oraz braki rozszerzonych atrybutów POSIX.

Pakiet `pkg/sentry/fsimpl/ext4lite` implementuje system plików `ext4` w czystym języku Go wewnątrz jednego wstępnie otwartego pliku hosta (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` w systemie Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` w systemie macOS albo `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` w systemach Linux i Android; lokalizację można nadpisać za pomocą `-volume-dir` lub `GVX_VOLUME_DIR`), zapewniając:

- **Bloki 4 KiB i dynamiczne grupy bloków 16 MiB (`meta_bg`, do 64 TiB)**: dynamiczny rozrost bez przestojów alokacji plików rzadkich (`fallocate` w systemie Linux, `fcntl(F_PREALLOCATE)` w systemie macOS, `FileAllocationInfo` w systemie Windows), obsługę limitów wzrostu `size=` oraz tymczasowych wolumenów `ephemeral`, zwalnianie wolnych obszarów online (`FITRIM`), a także kompaktowanie nieużywanych końcowych grup podczas poprawnego odmontowania lub poprzez polecenie `rungvx volume compact`.
- **Dziennik JBD2 w trybie ordered (inode 8) i współdzielone blokady**: atomowe zatwierdzanie transakcji z sumami kontrolnymi CRC-32 i blokami unieważnień (revoke blocks), odzyskiwanie `fsckLite`, liczniki `cgroup2` `io.stat` / `/proc/diskstats` oraz blokady `LOCK_SH` wyłącznie do odczytu umożliwiające rozgałęzianie wolumenów typu copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), jak również trwałe główne systemy plików (`-rootfs-volume`).
- **Obsługa górnej warstwy `overlayfs`**: implementuje rozszerzone atrybuty `trusted.overlay.*` oraz `security.capability`, pliki whiteout będące urządzeniami znakowymi (`0:0`), zgłaszanie typu wpisów katalogu `d_type` oraz operację `RENAME_EXCHANGE`.

### Sterowanie na żywo (`gvx-ctrl/2`), punkty kontrolne / przywracanie i rozszerzenia

Najnowsze wydania `gvx` rozszerzają model jednoprocesowy o narzędzia cyklu życia bezpieczne dla mechanizmu blokady (lockdown-safe):

- **Sterowanie na żywo (`gvx-ctrl/2`)**: powiązanie opcji `-S`/`--control-socket` (lub `--name NAME --control`) przed uruchomieniem blokady umożliwia wykonywanie poleceń `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, aktualizacji na żywo `update` (pamięć, przydział CPU, PID, izolacja LAN, przepustowość NAT, parametry tunables), `port` / `port-forward`, `unix-forward`, `net-policy` oraz udostępnianego przez klienta `mount serve` (`fsimpl/rpcfs`) bez osłabiania izolacji hosta.
- **Bezpieczne dla blokady Checkpoint i Restore**: wstępne otwarcie `-checkpoint-dir` oraz `-S` pozwala poleceniu `rungvx checkpoint` zapisać migawkę całej pamięci gościa, stanu zadań, punktów montowania i przestrzeni nazw sieciowych do 4-plikowego pakietu (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) i wznowić jego działanie w nowym zablokowanym procesie przy użyciu `rungvx restore`.
- **SPI rozszerzeń sandboxa (`ext/` submodule)**: utrzymuje główny plik binarny `rungvx` w czystym języku Go (`CGO_ENABLED=0`), jednocześnie umożliwiając opcjonalne rozszerzenia dołączane w czasie kompilacji, takie jak bezekranowe renderowanie GPU na systemie macOS (`ext/cmd/rungvx` zbudowany z flagą `-tags ext_gpu`, obsługujący `-gpu=venus` oraz `-gpu=virgl` za pośrednictwem `gvx-gpu-renderer`). Polecenie `rungvx version -V` pozwala sprawdzić skompilowane opcje budowania oraz rozszerzenia.
- **Pamięć masowa SDK, sieć i odchudzone pakiety wydań (`v0.25`–`v0.27`)**: obsługuje zewnętrzne katalogi metadanych `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), opcjonalne ograniczone natywne dowiązania symboliczne hosta (`--mount ...,symlinks=contained`), dostarczane przez środowisko osadzające łącza pakietów L3 (`NetModeLink` / `Config.LinkConn`), współdzielone instancje `LayerCache` z trwałym buforowaniem weryfikacji `.erofs.id` oraz kompilacje wydań z eliminacją martwych metod (`tools/slimlink`, redukujące rozmiar archiwum o 13%–14%).

---

## Praktyczne obciążenia: Docker Engine, Kubernetes (`k3s` + `Calico`) i Go SDK

### Instalacja `rungvx`: gotowe wydania z poświadczeniem SLSA lub `go install`

Gotowe archiwum `rungvx` dla platform `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` lub `android/arm64` (`gvx-android.aar`) można pobrać z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (każde z nich jest budowane w potoku wydawniczym SLSA wraz z pakietem pochodzenia Sigstore i plikiem `SHA256SUMS`) albo zainstalować bezpośrednio ze źródeł przy użyciu Go `1.27.4+` (`go install`). Dla użytkowników poszukujących interfejsu graficznego w systemach macOS lub Windows dostępna jest utrzymywana przez społeczność aplikacja [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Uwaga dotycząca zmiany nazwy CLI**: samodzielny plik binarny CLI oraz pakiet wejściowy Go zostały w wersji `v0.23` przemianowane z `rungv` (`z.gfire.dev/gvx/cmd/rungv`) na `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`).

```sh
# Opcja A: Pobierz najnowsze gotowe wydanie (automatyczne wykrywanie OS/arch; weryfikacja SHA-256)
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

# Opcjonalnie: zweryfikuj pochodzenie SLSA, jeśli zainstalowano GitHub CLI (gh)
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opcja B: Zainstaluj bezpośrednio przez Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> W systemie macOS (`darwin/arm64`) gotowe archiwum wydania jest już podpisane uprawnieniem `com.apple.security.hypervisor` (polecenie `xattr -d com.apple.quarantine ./rungvx` usuwa kwarantannę przeglądarki). W przypadku lokalnej kompilacji za pomocą `go install` lub `go build` na macOS należy podpisać plik binarny poleceniem `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Uruchamianie nieuprzywilejowanego silnika Docker Engine (`docker:dind`)

Zgodnie z dokumentem [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md) można uruchomić niezmodyfikowany kontener `docker:dind` wewnątrz `rungvx` w systemie Windows, macOS lub Linux i sterować nim przy użyciu klienta `docker` CLI na hoście:

```sh
# 1. Utwórz katalog hosta dla przekazywanego gniazda Unix
mkdir -p ~/.gvx

# 2. Uruchom docker:dind wewnątrz sandboxa gvx z wolumenem ext4lite
#    --auto-publish automatycznie wiąże porty `docker run -p` / Compose na 127.0.0.1
#    (lub zastąp --auto-publish statycznym zakresem `-p 127.0.0.1:9000-9019:9000-9019`)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

W drugim terminalu należy skierować hostowego klienta `docker` CLI na gniazdo sandboxa (w środowiskach z korporacyjnym proxy dokonującym inspekcji TLS należy dodać flagę `--host-ca-certs` do polecenia `rungvx run`):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Wyjście: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Uruchamianie Kubernetes (`k3s` + `Calico`) w nieuprzywilejowanych sandboxach

Zgodnie z dokumentem [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), ponieważ `gvx` implementuje `/dev/kmsg`, `cgroup` v2 (`memory.max` OOM killer, ograniczanie przepustowości `cpu.max`, `pids.max` oraz `io.stat`), `/proc/diskstats`, urządzenia netlink `wireguard` i `vxlan`, `ipset` oraz `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), niezmodyfikowany obraz `rancher/k3s` osiąga stan `Ready` wewnątrz pojedynczego procesu `rungvx`:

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

Można również połączyć wiele węzłów `gvx` za pośrednictwem WireGuard (`flannel-backend=wireguard-native` lub siatki `wg0`) z wbudowanym mechanizmem wysokiej dostępności `etcd`, albo uruchomić **Calico** (`calico-vxlan.yaml` z parametrem `FELIX_IPTABLESBACKEND=Legacy`), aby egzekwować reguły Kubernetes `NetworkPolicy` w całości w przestrzeni użytkownika.

### 3. Osadzanie kontenerów Linux w języku Go przez `z.gfire.dev/gvx/pkg/gvx`

Aplikacje w języku Go mogą bezpośrednio osadzać kontenery Linux bez konieczności korzystania z zewnętrznego daemona kontenerowego:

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

## Dalsza lektura w tej serii

1. **[gvx: uruchamianie kontenerów Linux, Docker oraz Kubernetes w jednym nieuprzywilejowanym procesie](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (ten wpis)
2. **[Uruchamianie Docker, docker build i docker compose bez uprawnień root ani przestrzeni nazw użytkowników](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: jak zainicjować `docker:dind` w zablokowanych sandboxach, w których wywołania `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` oraz `/dev/fuse` są zablokowane.
3. **[Uruchamianie Docker-in-Docker wewnątrz gVisor i zagnieżdżonych sandboxów przy użyciu gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: dlaczego `apt-get install docker.io` oraz zagnieżdżone `runsc` zawodzą wewnątrz `gVisor` z powodu pięciu barier jądra i w jaki sposób `gvx` uruchamia zagnieżdżony `docker:dind`, wykorzystując pętlę futex w pamięci współdzielonej.
4. **[Szybkie odizolowane środowiska Docker do rolloutów RL agentów AI z gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: skalowanie testów `SWE-bench` oraz rolloutów uczenia przez wzmacnianie agentów przy użyciu setek równoległych nieuprzywilejowanych instancji `docker:dind` i 100-milisekundowych resetów wolumenów `.ext4` typu copy-on-write.
