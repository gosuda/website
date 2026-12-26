---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Spúšťanie Dockeru, docker build a docker compose bez root oprávnení a bez user namespaces
description: Ako bezpečne spustiť úplný Docker Engine (dockerd, BuildKit, overlayfs a docker compose) vo izolovanom používateľskom priestore gVisor ako neprivilegovaný používateľ, keď sú blokované root, sudo, unshare(CLONE_NEWUSER), mount(2) a /dev/fuse.
language: sk
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Rýchle riešenie: Bezpečný neprivilegovaný Docker v troch krokoch

Ak pracujete vo vnútri uzamknutého Linux kontajnera, CI runnera, Kubernetes Podu alebo sandboxu AI kódovacieho agenta (napríklad výpočtového prostredia cloudového agenta), kde sú blokované `root`, `sudo`, používateľské menné priestory (`unshare(CLONE_NEWUSER)`), `mount(2)` a `/dev/fuse`, nástroj **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, premenovaný z `rungv` vo `v0.23`) predstavuje **bezpečné, nenáročné a token-úsporné riešenie** na spustenie plnohodnotného enginu `docker:dind` v používateľskom priestore.

> **Nenáročné a token-úsporné riešenie pre AI kódovacích agentov**: Keď autonómny kódovací agent narazí na chybu `Cannot connect to the Docker daemon`, pokus o inštaláciu a úpravu `docker.io`, `podman` alebo `rootlesskit` vnútri obmedzeného kontajnera zvyčajne spotrebuje **15 až 30 kôl volaní nástrojov a desaťtisíce kontextových tokenov** na cyklické prechádzanie chybami `systemctl`, `ulimit`, `iptables`, `unshare` a `runc`, len aby zlyhal alebo sa uchýlil k ručnému prepisovaniu `Dockerfile`. S `gvx` (`rungvx`) agent vykoná **jeden deterministický 3-krokový bootstrap v jedinom kroku** a ihneď spustí štandardné príkazy `docker build`, `docker run` a `docker compose` bez zmien.
>
> **Prečo je `gvx` bezpečný už zo svojho návrhu (nie ide o obchádzanie eskalácie oprávnení)**: Na rozdiel od pripojenia hostiteľského `/var/run/docker.sock` alebo spustenia `docker run --privileged` (ktoré poskytujú kontrolu na úrovni roota nad jadrom hostiteľa) `gvx` neobchádza ani neoslabuje žiadnu bezpečnostnú politiku hostiteľa (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor ani obmedzenia neroot UID). Namiesto toho `rungvx` uzamkne vlastný hostiteľský proces (Landlock + `PR_SET_NO_NEW_PRIVS` + prísny BPF `seccomp` allowlist) a spustí `dockerd` vnútri pamäťovo bezpečného používateľského jadra **gVisor (`Sentry`)** od spoločnosti Google. Všetky capabilities `UID 0` hosťa, pripojenia `overlayfs` (`ext4lite`) a pravidlá `iptables` zostávajú prísne izolované vnútri procesu sandboxu.

```sh
# 1. Nainštalujte prekompilovaný statický binárny súbor rungvx do používateľského priestoru (automaticky deteguje OS/architektúru; Go toolchain nie je potrebný)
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

# Voliteľné: overte SLSA provenance, ak je nainštalované GitHub CLI (gh), alebo nainštalujte zo zdrojového kódu s Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Spustite docker:dind vnútri gvx s odpojeným stdio (zabraňuje zaseknutiu bash nástroja agenta)
#    Preposiela ~/.gvx/docker.sock (režim 0600) na port 2375 hosťa a
#    dynamicky publikuje porty kontajnerov na 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Nasmerujte štandardný Docker CLI a Docker Compose na používateľský socket (čakanie s časovým limitom)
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

## Prečo štandardné rootless nástroje zlyhávajú v obmedzených sandboxoch

Keď inžinier alebo autonómny kódovací agent potrebuje spustiť `docker build`, `docker run` alebo `docker compose` vnútri zabezpečeného kontajnera alebo viacnájomcového runnera, štandardné obchádzky zlyhajú na piatich odlišných jadrových bariérach.

### 1. Chýbajúci socket hostiteľského Docker daemona (zlyháva aj `systemctl` a `service docker start`)

Spustenie `docker ps` alebo `docker build` zlyhá okamžite, keď hostiteľský `/var/run/docker.sock` nie je pripojený do prostredia. Pokus o spustenie `docker.io` cez `systemctl` alebo `service docker start` zlyhá, pretože PID 1 nie je `systemd` a `/etc/init.d/docker` narazí na tvrdý limit `ulimit -n` kontajnera:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blokuje `sudo` a pomocné programy so setuid

Hardened kontajnery (`securityContext.allowPrivilegeEscalation: false` v Kubernetes, `--security-opt=no-new-privileges` v Dockeri alebo sandboxy `exebox` / `bwrap`) nastavia bit Linuxu `PR_SET_NO_NEW_PRIVS` na strom procesov. Pokus o eskaláciu cez `sudo` alebo binárne súbory so setuid (`newuidmap`, `newgidmap`, `fusermount3`) zlyhá:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Politiky seccomp a sysctl blokujú `unshare(CLONE_NEWUSER)`

Nástroje propagované ako „rootless“ (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) sa stále spoliehajú na používateľské menné priestory Linuxu (`CLONE_NEWUSER`). Zlyhajú vždy, keď:

- Predvolený seccomp profil vonkajšieho kontajnera blokuje `unshare(2)` alebo `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ povolí `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Uzly Debian alebo RHEL nastavia `kernel.unprivileged_userns_clone = 0` alebo `user.max_user_namespaces = 0`.
- `newuidmap` nemôže zapisovať do `/proc/self/uid_map`, pretože je aktívny `PR_SET_NO_NEW_PRIVS`.

Výsledné chyby vyzerajú takto:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` a `pivot_root(2)` sú počas `docker build` blokované bez `CAP_SYS_ADMIN` na hostiteľovi

Aj keď prostredie povoľuje `CLONE_NEWUSER` alebo sa `dockerd` vynúti spustiť s `--iptables=false --bridge=none --storage-driver=vfs`, `docker build` zlyhá pri prvej inštrukcii `RUN`, pretože pripojenie nového `/proc` alebo volanie `pivot_root(2)` vnútri vnoreného menného priestoru pripojení je blokované:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Chýbajúci `/dev/fuse` narúša `fuse-overlayfs`

Rootless enginy kontajnerov, ktoré nedokážu pripojiť jadrový `overlayfs`, sa vracajú k `fuse-overlayfs`. V minimalistických kontajneroch alebo Kubernetes podoch bez prechodu zariadenia `/dev/fuse` `fuse-overlayfs` okamžite zlyhá:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Ako `gvx` spúšťa `docker:dind` úplne v používateľskom priestore

`gvx` obchádza všetkých päť jadrových bariér, pretože od hostiteľského jadra Linuxu nežiada vytváranie menných priestorov, pripájanie súborových systémov ani konfiguráciu sieťových rozhraní. Namiesto toho `rungvx` spúšťa interné používateľské jadro Linuxu (gVisor `Sentry`) a používateľský sieťový zásobník (`netstack`) vnútri jedného bežného neprivilegovaného procesu.

![Spúšťanie neprivilegovaného Docker-in-Docker pomocou gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Pamäťové menné priestory a tabuľka pripojení (`VFS2`)

Keď `dockerd`, `containerd` a `runc` bežia vnútri `rungvx`, `systrap` zachytáva ich systémové volania a smeruje ich do procesu `Sentry` namiesto hostiteľského jadra:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` a `mount(2)` operujú nad pamäťovou hierarchiou úloh a tabuľkou pripojení `VFS2` v `Sentry` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), zatiaľ čo hostiteľský proces `rungvx` beží pod vaším neprivilegovaným UID na hostiteľovi.

### 2. Natívny `overlayfs` na jednosúborových zväzkoch `ext4lite`

Keď odovzdáte `-v gvx-docker:/var/lib/docker` (alebo `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` pripojí svoj vstavaný súborový systém **`ext4lite`** na `/var/lib/docker`.

Keďže `ext4lite` implementuje súborový systém `ext4` so žurnálom JBD2 vnútri jedného hostiteľského súboru (`gvx-docker.ext4`), s podporou rozšírených atribútov `trusted.overlay.*`, znakových whiteout zariadení (`0:0`), `d_type`, `RENAME_EXCHANGE` a online dierovania (`FITRIM`), `dockerd` používa svoj natívny ovládač úložiska **`overlayfs`** vnútri hosťa. Viacstupňové operácie `docker build` zdieľajú vrstvy Copy-on-Write bez `/dev/fuse` a bez explózie diskového priestoru, ktorú spôsobuje záložný ovládač `vfs` v Dockeri. Nepoužitý priestor môžete kedykoľvek uvoľniť alebo vymazať stav enginu príkazom `rungvx volume compact gvx-docker` alebo `rungvx volume rm gvx-docker`.

### 3. Používateľský most `docker0`, `iptables-legacy` a `--auto-publish`

Keď sa `docker:dind` spustí vnútri `gvx`:

- `dockerd` hosťa vytvorí most `docker0` (`172.17.0.1/16`), pripojí virtuálne páry `veth` pre vnorené kontajnery a naprogramuje reťazce `NAT` (`DOCKER`, `POSTROUTING`) a `FILTER` s použitím zhôd `addrtype` a `conntrack` vnútri používateľského `netstack` nástroja `gvx`.
- Odovzdanie `-p unix:~/.gvx/docker.sock:2375` naviaže unixový doménový socket hostiteľa, prístupný len vlastníkovi (režim `0600`), a preposiela spojenia priamo na port `2375` `dockerd` vnútri sandboxu.
- Odovzdanie `--auto-publish` dynamicky naviaže každý port z `docker run -p` a `docker compose` na hostiteľské `127.0.0.1:<port>` v rámci uzamknutia hostiteľa (port `2375` zostáva súkromný). Ak uprednostňujete nulové väzby na loopback po spustení, vynechajte `--auto-publish` a vopred deklarujte statické rozsahy portov, napríklad `-p 127.0.0.1:9000-9019:9000-9019`. Za firemným proxy so inšpekciou TLS pridajte `--host-ca-certs`, aby `dockerd` dôveroval koreňovým certifikátom CA hostiteľa.

---

## Porovnanie s existujúcimi nástrojmi pre kontajnery

| Schopnosť / obmedzenie                                       | Štandardný Docker (`dockerd`) | Rootless Docker / Podman  | Kaniko / Buildah (neprivilegovaný) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :---------------------------- | :------------------------ | :--------------------------------- | :---------------------------------- |
| **Vyžaduje `root` alebo `sudo` na hostiteľovi**              | Áno                           | Nie                       | Nie                                | **Nie**                             |
| **Funguje s `PR_SET_NO_NEW_PRIVS=1`**                        | Nie                           | Nie (`newuidmap` zlyhá)   | Čiastočne                          | **Áno**                             |
| **Funguje, keď je `unshare(CLONE_NEWUSER)` blokované (`EPERM`)** | N/A                       | Nie                       | Buildah: Nie / Kaniko: Áno         | **Áno**                             |
| **Funguje bez `/dev/fuse`**                                  | Áno (používa jadrový `overlay2`) | Iba cez pomalú kópiu `vfs` | Áno                           | **Áno (`overlayfs` na `ext4lite`)** |
| **Podporuje `docker build` (BuildKit)**                      | Áno                           | Áno (ak je `userns` povolený) | Iba zostavenie obrazu (bez runtime) | **Áno**                       |
| **Podporuje `docker run` a `docker compose up`**             | Áno                           | Áno (ak je `userns` povolený) | **Nie**                        | **Áno**                             |
| **Beží na Windows a macOS bez Linux VM**                     | Nie (vyžaduje WSL2 / VM)      | Nie (vyžaduje Linux VM)   | Nie                                | **Áno (`whpx`, `hvf`, `systrap`)**  |

---

## Presné požiadavky na jadro hostiteľa Linux

`gvx` nevyžaduje žiadne zvýšené capabilities (`CapEff: 0000000000000000`) ani žiadne používateľské menné priestory a podporuje 4 KiB aj 16 KiB stránky hostiteľa na `linux/amd64` a `linux/arm64`. Na hostiteľovi Linux sa `rungvx` spolieha iba na tri štandardné neprivilegované primitíva jadra:

1. **`ptrace(PTRACE_ATTACH)` na vlastné podriadené vlákno raz počas inicializácie**: `systrap` pri štarte vytvorí pomocné lokálne stub vlákno, pripojí sa k nemu, aby inicializoval zdieľaný kontext pamäte, a odpojí sa. Ak hostiteľ nastaví `kernel.yama.ptrace_scope = 3` (čo zakazuje všetky `ptrace` v celom systéme) alebo blokuje `ptrace` vo vonkajšom filtri seccomp, inicializácia `systrap` sa nemôže dokončiť. (Pri `yama.ptrace_scope = 1`, čo je predvolené nastavenie na Ubuntu a Debian, `gvx` funguje, pretože sledovanie z rodiča na potomka je povolené.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Používa sa na zachytávanie systémových volaní hosťa z vlákien stub kontajnerov. Ako je popísané v [3. časti tejto série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` funguje tak, keď je dostupné `SECCOMP_FILTER_FLAG_NEW_LISTENER`, ako aj vtedy, keď vracia `EBUSY` vo vnorenom sandboxe.
3. **`mmap(..., PROT_EXEC, ...)`**: Používa sa na mapovanie segmentov ELF hosťa a trampolíny zdieľanej pamäte `systrap`.

---

## Záverečný príklad: zostavenie a testovanie viackontajnerovej aplikácie bez roota

Nasledujúci skript spustí kompletný `docker build` a dvojkontajnerový integračný test (`redis` + aplikačný kontajner) v neprivilegovanej používateľskej relácii:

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

# Zostavte obraz pomocou overlayfs na ext4lite
docker build -t demo-ping:latest .

# Vytvorte bridge sieť, spustite Redis a overte konektivitu medzi kontajnermi
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Výstup: PONG

# Vyčistite pracovné kontajnery a zastavte sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Ďalšie čítanie v tejto sérii

1. **[gvx: Spúšťanie Linux kontajnerov, Dockeru a Kubernetes v jednom neprivilegovanom procese](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Architektonický prehľad `gvx`, jeho multiplatformových exekučných enginov (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) a `netstack`.
2. **[Spúšťanie Dockeru, docker build a docker compose bez roota alebo používateľských menných priestorov](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (tento príspevok)
3. **[Spúšťanie Docker-in-Docker vnútri gVisor a vnorených sandboxov pomocou gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Ako `gvx` rieši `modprobe`, `iptables-nft`, `overlay2` na `gofer` a vnorené `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) vnútri `gVisor` (`runsc`).
4. **[Rýchle izolované Docker prostredia pre RL rollouty AI agentov pomocou gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Škálovanie paralelných prostredí `SWE-bench` a RL rollout s resetmi `.ext4` zväzkov typu copy-on-write za 100 milisekúnd.
