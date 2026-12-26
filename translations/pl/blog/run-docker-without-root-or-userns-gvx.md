---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Uruchamianie Docker, docker build oraz docker compose bez uprawnień root i bez user namespaces
description: Jak bezpiecznie uruchomić kompletny Docker Engine (dockerd, BuildKit, overlayfs oraz docker compose) wewnątrz odizolowanego środowiska sandbox gVisor w user space jako użytkownik nieuprzywilejowany, gdy root, sudo, unshare(CLONE_NEWUSER), mount(2) oraz /dev/fuse są zablokowane.
language: pl
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Szybkie rozwiązanie: bezpieczny, nieuprzywilejowany Docker w trzech krokach

Jeżeli praca odbywa się wewnątrz ściśle zabezpieczonego kontenera Linux, środowiska CI runner, zasobu Kubernetes Pod lub środowiska sandbox dla agenta kodującego AI (takiego jak chmurowe środowisko obliczeniowe agenta), w którym `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` oraz `/dev/fuse` są zablokowane, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, przemianowany z `rungv` w wersji `v0.23`) stanowi **bezpieczne, wymagające minimalnego nakładu pracy oraz oszczędne pod względem tokenów rozwiązanie** umożliwiające uruchomienie pełnego silnika `docker:dind` w przestrzeni user space.

> **Rozwiązanie o niskim nakładzie pracy i wysokiej efektywności tokenowej dla agentów kodujących AI**: Gdy autonomiczny agent kodujący napotyka błąd `Cannot connect to the Docker daemon`, próba zainstalowania i zmodyfikowania `docker.io`, `podman` lub `rootlesskit` wewnątrz ograniczonego kontenera zazwyczaj marnuje **od 15 do 30 tur wywołań narzędzi oraz dziesiątki tysięcy tokenów kontekstu** na cykliczne rozwiązywanie błędów `systemctl`, `ulimit`, `iptables`, `unshare` oraz `runc`, wyłącznie po to, aby zakończyć się niepowodzeniem lub zmusić do ręcznego przepisywania plików `Dockerfile`. Za pomocą `gvx` (`rungvx`) agent wykonuje **jeden deterministyczny, trójetapowy proces bootstrap w pojedynczej turze** i natychmiast uruchamia standardowe polecenia `docker build`, `docker run` oraz `docker compose` bez żadnych modyfikacji.
>
> **Dlaczego `gvx` jest bezpieczny z założenia (i nie stanowi obejścia mechanizmów eskalacji uprawnień)**: W przeciwieństwie do montowania gniazda hosta `/var/run/docker.sock` lub uruchamiania `docker run --privileged` (które przyznają kontrolę równoważną uprawnieniom root nad jądrem hosta), `gvx` nie omija ani nie osłabia żadnej polityki bezpieczeństwa hosta (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor ani ograniczeń UID użytkownika nieuprzywilejowanego). Zamiast tego `rungvx` ogranicza własny proces na hoście (Landlock + `PR_SET_NO_NEW_PRIVS` + rygorystyczna allowlist BPF `seccomp`) i uruchamia `dockerd` wewnątrz bezpiecznego pamięciowo jądra user-space **gVisor (`Sentry`)** firmy Google. Wszystkie możliwości gościa `UID 0`, montowania `overlayfs` (`ext4lite`) oraz reguły `iptables` pozostają ściśle odizolowane wewnątrz procesu sandbox.

```sh
# 1. Zainstaluj wstępnie skompilowany statyczny plik binarny rungvx w user space (automatycznie wykrywa OS/arch; toolchain Go nie jest wymagany)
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

# Opcjonalnie: zweryfikuj proweniencję SLSA, jeśli zainstalowano GitHub CLI (gh), lub zainstaluj ze źródeł za pomocą Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Uruchom docker:dind wewnątrz gvx z odłączonym stdio (zapobiega zawieszaniu się narzędzia bash agenta)
#    Przekierowuje ~/.gvx/docker.sock (uprawnienia 0600) do portu gościa 2375 oraz
#    dynamicznie publikuje porty kontenerów na 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Skieruj standardowy Docker CLI oraz Docker Compose na gniazdo user-space (ograniczone oczekiwanie)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Wynik: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Dlaczego standardowe narzędzia typu rootless zawodzą w ograniczonych środowiskach sandbox

Gdy inżynier lub autonomiczny agent kodujący musi uruchomić `docker build`, `docker run` lub `docker compose` wewnątrz utwardzonego kontenera albo wielodostępnego środowiska runner, standardowe obejścia napotykają pięć odrębnych barier na poziomie jądra systemu.

### 1. Brak gniazda demona Docker hosta (`systemctl` oraz `service docker start` również kończą się niepowodzeniem)

Wykonanie `docker ps` lub `docker build` kończy się natychmiastowym niepowodzeniem, gdy gniazdo hosta `/var/run/docker.sock` nie jest zamontowane w środowisku, natomiast próba uruchomienia `docker.io` za pomocą `systemctl` lub `service docker start` zawodzi, ponieważ PID 1 nie jest procesem `systemd`, a `/etc/init.d/docker` napotyka twardy limit `ulimit -n` kontenera:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokuje `sudo` oraz programy pomocnicze setuid

Utwardzone kontenery (`securityContext.allowPrivilegeEscalation: false` w Kubernetes, `--security-opt=no-new-privileges` w Docker lub środowiska sandbox `exebox` / `bwrap`) ustawiają bit `PR_SET_NO_NEW_PRIVS` systemu Linux na drzewie procesów. Próba eskalacji za pomocą `sudo` lub plików binarnych setuid (`newuidmap`, `newgidmap`, `fusermount3`) kończy się błędem:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Polityki Seccomp oraz Sysctl blokują `unshare(CLONE_NEWUSER)`

Narzędzia promowane jako „rootless” (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) nadal opierają się na mechanizmie **user namespaces** (`CLONE_NEWUSER`) systemu Linux. Zawodzą one za każdym razem, gdy:

- Domyślny profil seccomp zewnętrznego kontenera blokuje `unshare(2)` lub `clone(CLONE_NEWUSER)`.
- System Ubuntu 24.04+ włącza ustawienie `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Węzły Debian lub RHEL ustawiają `kernel.unprivileged_userns_clone = 0` lub `user.max_user_namespaces = 0`.
- `newuidmap` nie może zapisać pliku `/proc/self/uid_map`, ponieważ aktywna jest flaga `PR_SET_NO_NEW_PRIVS`.

Wynikowe błędy przyjmują następującą postać:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` oraz `pivot_root(2)` są blokowane podczas `docker build` bez uprawnienia `CAP_SYS_ADMIN` na hoście

Nawet jeśli środowisko zezwala na `CLONE_NEWUSER` lub `dockerd` zostanie wymuszony do uruchomienia z flagami `--iptables=false --bridge=none --storage-driver=vfs`, wykonanie `docker build` kończy się niepowodzeniem przy pierwszej instrukcji `RUN`, ponieważ zamontowanie nowego systemu `/proc` lub wywołanie `pivot_root(2)` wewnątrz zagnieżdżonej przestrzeni montowania jest zablokowane:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Brak `/dev/fuse` uniemożliwia działanie `fuse-overlayfs`

Silniki kontenerowe typu rootless, które nie mogą zamontować jądrowego `overlayfs`, przełączają się na `fuse-overlayfs`. W minimalnych kontenerach lub podach Kubernetes bez przekazywania urządzenia `/dev/fuse` działanie `fuse-overlayfs` kończy się natychmiastowym błędem:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## W jaki sposób `gvx` uruchamia `docker:dind` całkowicie w user space

`gvx` omija wszystkie pięć barier jądra, ponieważ nie żąda od jądra Linux hosta tworzenia namespaces, montowania systemów plików ani konfigurowania interfejsów sieciowych. Zamiast tego `rungvx` uruchamia wewnętrzne jądro Linux w user space (gVisor `Sentry`) oraz stos sieciowy w user space (`netstack`) wewnątrz jednego zwykłego, nieuprzywilejowanego procesu.

![Running Unprivileged Docker-in-Docker with gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Przestrzenie nazw (namespaces) i tabela montowań w pamięci (`VFS2`)

Kiedy `dockerd`, `containerd` oraz `runc` są wykonywane wewnątrz `rungvx`, mechanizm `systrap` przechwytuje ich wywołania systemowe i kieruje je do wbudowanego jądra `Sentry` zamiast do jądra hosta:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` oraz `mount(2)` operują na hierarchii zadań w pamięci jądra Sentry oraz tabeli montowań `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), podczas gdy proces `rungvx` na hoście działa pod zwykłym, nieuprzywilejowanym UID hosta.

### 2. Natywny `overlayfs` na jednoplikowych wolumenach `ext4lite`

Po przekazaniu flagi `-v gvx-docker:/var/lib/docker` (lub `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` montuje wbudowany system plików **`ext4lite`** w katalogu `/var/lib/docker`.

Ponieważ `ext4lite` implementuje system plików `ext4` z kroniką JBD2 wewnątrz pojedynczego pliku na hoście (`gvx-docker.ext4`) z obsługą rozszerzonych atrybutów `trusted.overlay.*`, urządzeń znakowych typu whiteout (`0:0`), `d_type`, `RENAME_EXCHANGE` oraz operacji dziurkowania w locie (`FITRIM`), `dockerd` korzysta wewnątrz gościa ze swojego natywnego sterownika pamięci masowej **`overlayfs`**. Wieloetapowe operacje `docker build` współdzielą warstwy typu Copy-on-Write bez konieczności użycia `/dev/fuse` oraz bez nadmiernego zużycia przestrzeni dyskowej charakterystycznego dla awaryjnego sterownika `vfs` platformy Docker. Niewykorzystaną przestrzeń można odzyskać lub całkowicie wyczyścić stan silnika w dowolnym momencie za pomocą poleceń `rungvx volume compact gvx-docker` lub `rungvx volume rm gvx-docker`.

### 3. Most `docker0` w user space, `iptables-legacy` oraz `--auto-publish`

Po uruchomieniu `docker:dind` wewnątrz `gvx`:

- Gość `dockerd` tworzy most `docker0` (`172.17.0.1/16`), dołącza wirtualne pary interfejsów `veth` dla zagnieżdżonych kontenerów oraz programuje łańcuchy `NAT` (`DOCKER`, `POSTROUTING`) i `FILTER` z dopasowaniami `addrtype` oraz `conntrack` wewnątrz stosu sieciowego `netstack` w user space należącego do `gvx`.
- Przekazanie `-p unix:~/.gvx/docker.sock:2375` wiąże gniazdo Unix domain socket na hoście dostępne wyłącznie dla właściciela (uprawnienia `0600`) i przekierowuje połączenia bezpośrednio na port `2375` procesu `dockerd` wewnątrz środowiska sandbox.
- Przekazanie `--auto-publish` dynamicznie wiąże każdy port z poleceń `docker run -p` oraz `docker compose` na adresie hosta `127.0.0.1:<port>` w ramach rygorystycznego ograniczenia hosta (utrzymując port `2375` prywatnym). Jeżeli preferowany jest brak jakichkolwiek powiązań pętli zwrotnej po uruchomieniu, należy pominąć `--auto-publish` i z góry zadeklarować statyczne zakresy portów, takie jak `-p 127.0.0.1:9000-9019:9000-9019`. W przypadku pracy za firmowym serwerem proxy przeprowadzającym inspekcję TLS należy dodać flagę `--host-ca-certs`, aby `dockerd` ufał głównym certyfikatom CA hosta.

---

## Porównanie z istniejącymi narzędziami kontenerowymi

| Możliwość / Ograniczenie                                       | Standardowy Docker (`dockerd`) | Rootless Docker / Podman     | Kaniko / Buildah (nieuprzywilejowany) | `gvx` (`rungvx` + `docker:dind`)    |
| :------------------------------------------------------------- | :----------------------------- | :--------------------------- | :------------------------------------ | :---------------------------------- |
| **Wymagany `root` lub `sudo` na hoście**                       | Tak                            | Nie                          | Nie                                   | **Nie**                             |
| **Działa przy `PR_SET_NO_NEW_PRIVS=1`**                        | Nie                            | Nie (`newuidmap` zawodzi)    | Częściowo                             | **Tak**                             |
| **Działa, gdy `unshare(CLONE_NEWUSER)` jest zablokowane (`EPERM`)** | Nie dotyczy                 | Nie                          | Buildah: Nie / Kaniko: Tak            | **Tak**                             |
| **Działa bez `/dev/fuse`**                                     | Tak (używa jądrowego `overlay2`) | Wyłącznie przez powolne kopiowanie `vfs` | Tak                      | **Tak (`overlayfs` na `ext4lite`)** |
| **Obsługuje `docker build` (BuildKit)**                        | Tak                            | Tak (gdy `userns` dozwolone) | Tylko budowanie obrazów (brak runtime) | **Tak**                            |
| **Obsługuje `docker run` oraz `docker compose up`**            | Tak                            | Tak (gdy `userns` dozwolone) | **Nie**                               | **Tak**                             |
| **Działa na Windows i macOS bez maszyny wirtualnej Linux**     | Nie (wymaga WSL2 / VM)         | Nie (wymaga VM Linux)        | Nie                                   | **Tak (`whpx`, `hvf`, `systrap`)**  |

---

## Dokładne wymagania względem jądra hosta w systemie Linux

`gvx` nie wymaga żadnych podwyższonych uprawnień (`CapEff: 0000000000000000`) ani żadnych user namespaces, a także obsługuje zarówno strony hosta o rozmiarze 4 KiB, jak i 16 KiB na architekturach `linux/amd64` oraz `linux/arm64`. Na hoście Linux `rungvx` polega wyłącznie na trzech standardowych, nieuprzywilejowanych prymitywach jądra:

1. **Jednorazowe wywołanie `ptrace(PTRACE_ATTACH)` na własnym wątku potomnym podczas inicjalizacji**: `systrap` tworzy przy starcie lokalny wątek pomocniczy stub, dołącza się do niego w celu zainicjowania kontekstu pamięci współdzielonej, a następnie odłącza. Jeżeli host ustawia `kernel.yama.ptrace_scope = 3` (co wyłącza wszystkie operacje `ptrace` w skali całego systemu) lub blokuje `ptrace` w zewnętrznym filtrze seccomp, inicjalizacja `systrap` nie może zostać ukończona. (Przy ustawieniu `yama.ptrace_scope = 1`, domyślnym w systemach Ubuntu i Debian, `gvx` działa poprawnie, ponieważ śledzenie relacji rodzic-dziecko jest dozwolone).
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Stosowane do przechwytywania wywołań systemowych gościa z wątków stub kontenera. Jak omówiono w [części 3 tej serii](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` działa zarówno wtedy, gdy flaga `SECCOMP_FILTER_FLAG_NEW_LISTENER` jest dostępna, jak i wtedy, gdy zwraca ona błąd `EBUSY` wewnątrz zagnieżdżonego środowiska sandbox.
3. **`mmap(..., PROT_EXEC, ...)`**: Stosowane do mapowania segmentów ELF gościa oraz trampoliny pamięci współdzielonej mechanizmu `systrap`.

---

## Kompleksowy przykład: budowanie i testowanie aplikacji wielokontenerowej bez uprawnień root

Poniższy skrypt wykonuje kompletne budowanie `docker build` oraz dwukontenerowy test integracyjny (`redis` + kontener aplikacji) wewnątrz nieuprzywilejowanej sesji użytkownika:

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

# Zbuduj obraz za pomocą overlayfs na ext4lite
docker build -t demo-ping:latest .

# Utwórz sieć typu bridge, uruchom Redis i zweryfikuj łączność między kontenerami
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Wynik: PONG

# Posprzątaj kontenery obciążenia roboczego i zatrzymaj środowisko sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Dalsza lektura w tej serii

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Przegląd architektury `gvx`, jego wieloplatformowych silników wykonawczych (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) oraz `netstack`.
2. **[Uruchamianie Docker, docker build oraz docker compose bez uprawnień root i bez user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (niniejszy wpis)
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: W jaki sposób `gvx` rozwiązuje problemy z `modprobe`, `iptables-nft`, `overlay2` na `gofer` oraz zagnieżdżonym `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) wewnątrz `gVisor` (`runsc`).
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalowanie równoległych środowisk `SWE-bench` i rolloutów RL z wykorzystaniem 100-milisekundowych resetów wolumenów `.ext4` typu copy-on-write.
