---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Spouštění Dockeru, docker build a docker compose bez rootu nebo uživatelských jmenných prostorů
description: Jak bezpečně spustit kompletní Docker Engine (dockerd, BuildKit, overlayfs a docker compose) uvnitř izolovaného uživatelskopro­storového sandboxu gVisor jako neprivilegovaný uživatel, když jsou blokovány root, sudo, unshare(CLONE_NEWUSER), mount(2) a /dev/fuse.
language: cs
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Rychlé řešení: Bezpečný neprivilegovaný Docker ve třech krocích

Pokud pracujete uvnitř uzamčeného linuxového kontejneru, CI runneru, Kubernetes Podu nebo sandboxu AI coding agenta (například cloudového výpočetního prostředí pro agenty), kde jsou blokovány `root`, `sudo`, uživatelské jmenné prostory (`unshare(CLONE_NEWUSER)`), `mount(2)` a `/dev/fuse`, je **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, přejmenovaný z `rungv` ve verzi `v0.23`) **bezpečným, nenáročným a úsporným řešením z hlediska tokenů** pro spuštění plnohodnotného enginu `docker:dind` v uživatelském prostoru.

> **Nenáročné a úsporné řešení z hlediska tokenů pro AI coding agenty**: Když autonomní coding agent narazí na chybu `Cannot connect to the Docker daemon`, pokus o instalaci a opravu `docker.io`, `podman` nebo `rootlesskit` uvnitř omezeného kontejneru obvykle spotřebuje **15 až 30 kol volání nástrojů a desítky tisíc kontextových tokenů**. Agent přitom cyklí přes chyby `systemctl`, `ulimit`, `iptables`, `unshare` a `runc`, až nakonec selže, nebo přejde k ručnímu přepisování `Dockerfile`. S `gvx` (`rungvx`) agent provede **jeden deterministický třístupňový bootstrap v jediném kole** a ihned spouští standardní příkazy `docker build`, `docker run` a `docker compose` beze změn.
>
> **Proč je `gvx` bezpečný již z principu (nejde o obcházení oprávnění)**: Na rozdíl od připojení hostitelského `/var/run/docker.sock` nebo spuštění `docker run --privileged` (které poskytují kořenovou kontrolu nad jádrem hostitele) `gvx` neobchází ani neoslabuje žádnou bezpečnostní politiku hostitele (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor ani omezení UID pro neroota). Místo toho `rungvx` uzamkne vlastní hostitelský proces (Landlock + `PR_SET_NO_NEW_PRIVS` + přísný BPF `seccomp` allowlist) a spustí `dockerd` uvnitř paměťově bezpečného jádra **gVisor (`Sentry`)** od společnosti Google, které běží v uživatelském prostoru. Všechny capabilities `UID 0` uvnitř hosta, připojení `overlayfs` (`ext4lite`) i pravidla `iptables` zůstávají přísně izolovány v rámci sandboxového procesu.

```sh
# 1. Instalace předkompilovaného statického binárního souboru rungvx do uživatelského prostoru (automaticky detekuje OS/architekturu; Go toolchain není potřeba)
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

# Volitelné: ověření SLSA provenance, pokud je nainstalováno GitHub CLI (gh), nebo instalace ze zdrojového kódu pomocí Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Spuštění docker:dind uvnitř gvx s odpojeným stdio (zabraňuje zablokování bash nástroje agenta)
#    Přesměrovává ~/.gvx/docker.sock (režim 0600) na port 2375 hosta a
#    dynamicky publikuje porty kontejnerů na 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Nasměrování standardního Docker CLI a Docker Compose na uživatelský socket (časově omezené čekání)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Výstup: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Proč standardní rootless nástroje selhávají v omezených sandboxech

Když inženýr nebo autonomní coding agent potřebuje spustit `docker build`, `docker run` nebo `docker compose` uvnitř zabezpečeného kontejneru či víceuživatelského runneru, standardní postupy selhávají na pěti odlišných jaderných bariérách.

### 1. Chybí socket hostitelského Docker daemona (selhává i `systemctl` a `service docker start`)

Příkaz `docker ps` nebo `docker build` okamžitě selže, pokud není hostitelský `/var/run/docker.sock` připojen do prostředí. Pokus o spuštění `docker.io` pomocí `systemctl` nebo `service docker start` selže, protože PID 1 není `systemd` a `/etc/init.d/docker` narazí na pevný limit `ulimit -n` kontejneru:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokuje `sudo` a setuid pomocníky

Zabezpečené kontejnery (`securityContext.allowPrivilegeEscalation: false` v Kubernetes, `--security-opt=no-new-privileges` v Dockeru nebo sandboxy `exebox` / `bwrap`) nastavují na stromu procesů příznak Linuxu `PR_SET_NO_NEW_PRIVS`. Pokus o eskalaci přes `sudo` nebo setuid binárky (`newuidmap`, `newgidmap`, `fusermount3`) selže:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Politiky seccomp a sysctl blokují `unshare(CLONE_NEWUSER)`

Nástroje označované jako „rootless“ (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) stále spoléhají na uživatelské jmenné prostory Linuxu (`CLONE_NEWUSER`). Selhávají vždy, když:

- Výchozí profil seccomp vnějšího kontejneru blokuje `unshare(2)` nebo `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ aktivuje `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Uzly Debianu nebo RHEL nastavují `kernel.unprivileged_userns_clone = 0` nebo `user.max_user_namespaces = 0`.
- `newuidmap` nemůže zapsat do `/proc/self/uid_map`, protože je aktivní `PR_SET_NO_NEW_PRIVS`.

Výsledné chyby vypadají takto:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` a `pivot_root(2)` jsou při `docker build` blokovány bez hostitelského `CAP_SYS_ADMIN`

I když prostředí povoluje `CLONE_NEWUSER`, nebo je `dockerd` vynuceně spuštěn s `--iptables=false --bridge=none --storage-driver=vfs`, `docker build` selže již u první instrukce `RUN`, protože připojení nového `/proc` nebo volání `pivot_root(2)` uvnitř vnořeného jmenného prostoru připojení je blokováno:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Chybějící `/dev/fuse` znemožňuje `fuse-overlayfs`

Rootless kontejnerové enginy, které nedokážou připojit jádrový `overlayfs`, přecházejí na `fuse-overlayfs`. V minimálních kontejnerech nebo Kubernetes podech bez předání zařízení `/dev/fuse` `fuse-overlayfs` okamžitě selže:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Jak `gvx` spouští `docker:dind` zcela v uživatelském prostoru

`gvx` obchází všech pět jaderných bariér, protože po hostitelském jádře Linuxu nepožaduje vytváření jmenných prostorů, připojování souborových systémů ani konfiguraci síťových rozhraní. Místo toho `rungvx` spouští interní linuxové jádro v uživatelském prostoru (gVisor `Sentry`) a síťový zásobník v uživatelském prostoru (`netstack`) uvnitř jediného běžného neprivilegovaného procesu.

![Spuštění neprivilegovaného Docker-in-Docker pomocí gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Paměťové jmenné prostory a tabulka připojení (`VFS2`)

Když `dockerd`, `containerd` a `runc` běží uvnitř `rungvx`, `systrap` zachytává jejich systémová volání a směruje je do procesu jádra `Sentry` místo hostitelského jádra:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` a `mount(2)` operují nad paměťovou hierarchií úloh a tabulkou připojení `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) jádra Sentry, zatímco hostitelský proces `rungvx` běží pod vaším neprivilegovaným UID na hostiteli.

### 2. Nativní `overlayfs` na souborových systémech `ext4lite` v jednom souboru

Když předáte `-v gvx-docker:/var/lib/docker` (nebo `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` připojí vestavěný souborový systém **`ext4lite`** do adresáře `/var/lib/docker`.

Protože `ext4lite` implementuje systém `ext4` s žurnálem JBD2 uvnitř jediného souboru na hostiteli (`gvx-docker.ext4`) a podporuje atributy `trusted.overlay.*`, znakové whiteout zařízení (`0:0`), `d_type`, `RENAME_EXCHANGE` a online děrování (`FITRIM`), `dockerd` v hostovi používá svůj nativní ovladač úložiště **`overlayfs`**. Vícestupňové operace `docker build` sdílejí vrstvy Copy-on-Write bez `/dev/fuse` a bez explozivního nárůstu využití disku, který je typický pro záložní ovladač `vfs` v Dockeru. Nevyužité místo můžete kdykoli uvolnit nebo smazat stav enginu příkazy `rungvx volume compact gvx-docker` nebo `rungvx volume rm gvx-docker`.

### 3. Uživatelský most `docker0`, `iptables-legacy` a `--auto-publish`

Když se `docker:dind` spouští uvnitř `gvx`:

- Hostovský `dockerd` vytvoří most `docker0` (`172.17.0.1/16`), připojí virtuální páry `veth` pro vnořené kontejnery a naprogramuje řetězce `NAT` (`DOCKER`, `POSTROUTING`) a `FILTER` s využitím shod `addrtype` a `conntrack` uvnitř uživatelského `netstack` v `gvx`.
- Parametr `-p unix:~/.gvx/docker.sock:2375` vytvoří hostitelský unixový doménový socket přístupný pouze vlastníkovi (režim `0600`) a přesměrovává spojení přímo na port `2375` `dockerd` uvnitř sandboxu.
- Parametr `--auto-publish` dynamicky naváže každý port z `docker run -p` a `docker compose` na hostitelské `127.0.0.1:<port>` v rámci uzamčení hostitele (port `2375` zůstává privátní). Pokud preferujete žádné loopback vazby po spuštění, vynechte `--auto-publish` a předem deklarujte statické rozsahy portů, například `-p 127.0.0.1:9000-9019:9000-9019`. Za firemní proxy, která provádí kontrolu TLS, přidejte `--host-ca-certs`, aby `dockerd` důvěřoval kořenovým certifikátům CA hostitele.

---

## Srovnání s existujícími kontejnerovými nástroji

| Schopnost / omezení                                          | Standardní Docker (`dockerd`) | Rootless Docker / Podman  | Kaniko / Buildah (neprivilegovaný) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :---------------------------- | :------------------------ | :--------------------------------- | :---------------------------------- |
| **Vyžaduje `root` nebo `sudo` na hostiteli**                 | Ano                           | Ne                        | Ne                                 | **Ne**                              |
| **Funguje s `PR_SET_NO_NEW_PRIVS=1`**                        | Ne                            | Ne (`newuidmap` selže)    | Částečně                           | **Ano**                             |
| **Funguje, když je `unshare(CLONE_NEWUSER)` blokováno (`EPERM`)** | Nelze použít             | Ne                        | Buildah: Ne / Kaniko: Ano          | **Ano**                             |
| **Funguje bez `/dev/fuse`**                                  | Ano (využívá jádrový `overlay2`) | Pouze přes pomalé kopírování `vfs` | Ano                        | **Ano (`overlayfs` na `ext4lite`)** |
| **Podporuje `docker build` (BuildKit)**                      | Ano                           | Ano (pokud je `userns` povoleno) | Pouze sestavení image (bez běhového prostředí) | **Ano**                    |
| **Podporuje `docker run` a `docker compose up`**             | Ano                           | Ano (pokud je `userns` povoleno) | **Ne**                      | **Ano**                             |
| **Běží na Windows a macOS bez lineární VM**                  | Ne (vyžaduje WSL2 / VM)       | Ne (vyžaduje linuxovou VM) | Ne                                | **Ano (`whpx`, `hvf`, `systrap`)**  |

---

## Přesné požadavky na jádro hostitele Linux

`gvx` nevyžaduje žádné zvýšené schopnosti (`CapEff: 0000000000000000`) ani žádné uživatelské jmenné prostory a podporuje stránky hostitele o velikosti 4 KiB i 16 KiB na `linux/amd64` a `linux/arm64`. Na hostiteli Linux se `rungvx` spoléhá pouze na tři standardní neprivilegované primitivy jádra:

1. **`ptrace(PTRACE_ATTACH)` na vlastní podřízené vlákno jednorázově při inicializaci**: `systrap` při startu vytvoří pomocné lokální stub vlákno, připojí se k němu, aby inicializoval sdílený kontext paměti, a odpojí se. Pokud hostitel nastaví `kernel.yama.ptrace_scope = 3` (což zakazuje veškeré `ptrace` v systému) nebo blokuje `ptrace` ve vnějším filtru seccomp, inicializace `systrap` se nedokončí. (Při `yama.ptrace_scope = 1`, což je výchozí nastavení na Ubuntu a Debianu, `gvx` uspěje, protože trasování z rodiče na potomka je povoleno.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Slouží k zachycování systémových volání hosta z vláken stub kontejneru. Jak je popsáno v [3. části této série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` funguje jak v případě, kdy je k dispozici `SECCOMP_FILTER_FLAG_NEW_LISTENER`, tak v případě, kdy vrací `EBUSY` uvnitř vnořeného sandboxu.
3. **`mmap(..., PROT_EXEC, ...)`**: Slouží k mapování segmentů ELF hosta a sdíleného trampolínového kódu `systrap` v paměti.

---

## Příklad od začátku do konce: sestavení a testování vícekontejnerové aplikace bez rootu

Následující skript spouští kompletní `docker build` a integrační test se dvěma kontejnery (`redis` + aplikační kontejner) uvnitř neprivilegované uživatelské relace:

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

# Sestavení image s využitím overlayfs na ext4lite
docker build -t demo-ping:latest .

# Vytvoření mostové sítě, spuštění Redis a ověření připojení mezi kontejnery
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Výstup: PONG

# Úklid pracovních kontejnerů a zastavení sandboxu
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Další čtení v této sérii

1. **[gvx: Spouštění linuxových kontejnerů, Dockeru a Kubernetes v jediném neprivilegovaném procesu](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Architektonický přehled `gvx`, jeho multiplatformní běhová jádra (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) a `netstack`.
2. **[Spouštění Dockeru, docker build a docker compose bez rootu nebo uživatelských jmenných prostorů](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (tento příspěvek)
3. **[Spouštění Docker-in-Docker uvnitř gVisor a vnořených sandboxů pomocí gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Jak `gvx` řeší `modprobe`, `iptables-nft`, `overlay2` na `gofer` a vnořený `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) uvnitř `gVisor` (`runsc`).
4. **[Rychlá izolovaná Docker prostředí pro RL rollouty AI agentů pomocí gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Škálování paralelních prostředí `SWE-bench` a RL rolloutů se resetem svazků `.ext4` typu copy-on-write za 100 milisekund.
