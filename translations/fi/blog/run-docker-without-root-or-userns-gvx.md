---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Dockerin, docker buildin ja docker composen suorittaminen ilman juurioikeuksia tai user namespaceja
description: Kuinka ajaa täydellinen Docker Engine (dockerd, BuildKit, overlayfs ja docker compose) turvallisesti eristetyssä gVisor-käyttäjätilan hiekkalaatikossa käyttäjänä ilman etuoikeuksia, kun root, sudo, unshare(CLONE_NEWUSER), mount(2) ja /dev/fuse on estetty.
language: fi
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Pikaratkaisu: Suojattu käyttäjätason Docker kolmessa vaiheessa

Jos työskentelet lukitussa Linux-kontissa, CI-ajurissa, Kubernetes-podissa tai AI-koodausagentin sandboxissa (esimerkiksi pilvipohjaisessa agentin laskentaympäristössä), jossa `root`, `sudo`, käyttäjänimiavaruudet (`unshare(CLONE_NEWUSER)`), `mount(2)` ja `/dev/fuse` on estetty, on **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, nimetty uudelleen nimestä `rungv` versiossa `v0.23`) **turvallinen, vähän vaivaa vaativa ja tokenitehokas ratkaisu** `docker:dind`-moottorin ajamiseen käyttäjätilassa.

> **Vähän vaivaa vaativa, tokenitehokas ratkaisu AI-koodausagenteille**: Kun autonominen koodausagentti kohtaa virheen `Cannot connect to the Docker daemon`, `docker.io`:n, `podman`:in tai `rootlesskit`:in asentaminen ja korjaaminen rajoitetussa kontissa kuluttaa tyypillisesti **15 ja 30 työkalukutsun välillä ja kymmeniä tuhansia kontekstitokeneita**, kun agentti kiertää `systemctl`-, `ulimit`-, `iptables`-, `unshare`- ja `runc`-virheitä. Lopulta yritys epäonnistuu tai agentti joutuu kirjoittamaan `Dockerfile`-tiedostot käsin uudelleen. `gvx`:n (`rungvx`) avulla agentti suorittaa **yhden deterministisen 3-vaiheisen käynnistyksen yhdellä vuorolla** ja ajaa heti standardit `docker build`-, `docker run`- ja `docker compose`-komennot muuttamattomina.
>
> **Miksi `gvx` on turvallinen suunnittelun ansiosta (ei oikeuksien korotuksen kiertotapa)**: Toisin kuin isäntäkoneen `/var/run/docker.sock`-tiedoston liittäminen tai `docker run --privileged`, jotka antavat juuritason vastaavan hallinnan isäntäkernelin yli, `gvx` ei ohita eikä heikennä mitään isäntäkoneen tietoturvakäytäntöä (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor tai ei-juuri-UID-rajoitukset). Sen sijaan `rungvx` lukitsee oman isäntäprosessinsa (Landlock + `PR_SET_NO_NEW_PRIVS` + tiukka BPF-`seccomp`-sallintalista) ja ajaa `dockerd`:n Googlen muistiturvallisessa **gVisor (`Sentry`)** -käyttäjätilan kernelissä. Kaikki vierasjärjestelmän `UID 0` -valtuudet, `overlayfs`-liitokset (`ext4lite`) ja `iptables`-säännöt pysyvät tiukasti eristettyinä sandbox-prosessin sisällä.

```sh
# 1. Asenna valmiiksi käännetty staattinen rungvx-binääri käyttäjätilaan (tunnistaa käyttöjärjestelmän ja arkkitehtuurin automaattisesti; Go-työkaluketjua ei tarvita)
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

# Valinnainen: vahvista SLSA-todistus, jos GitHub CLI (gh) on asennettu, tai asenna lähdekoodista Go 1.27.4+:lla:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Käynnistä docker:dind gvx:n sisällä, stdio irrotettuna (estää agentin bash-työkalun jumittumisen)
#    Välittää ~/.gvx/docker.sock-tiedoston (oikeudet 0600) vieraan porttiin 2375 ja
#    julkaisee konttien portit dynaamisesti osoitteeseen 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Ohjaa tavallinen Docker CLI ja Docker Compose käyttäjätilan socketiin (rajoitettu odotusaika)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Tuloste: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Miksi tavalliset rootless-työkalut epäonnistuvat rajoitetuissa sandboxeissa

Kun insinööri tai autonominen koodausagentti tarvitsee `docker build`-, `docker run`- tai `docker compose`-komentoja kovennetussa kontissa tai monivuokraajaajossa, tavalliset kiertotavat epäonnistuvat viidessä eri kernel-esteessä.

### 1. Isäntäkoneen Docker-daemonin socket puuttuu (`systemctl` ja `service docker start` epäonnistuvat myös)

`docker ps` tai `docker build` epäonnistuu välittömästi, kun isäntäkoneen `/var/run/docker.sock` ei ole liitetty ympäristöön. Myös `docker.io`:n käynnistäminen komennoilla `systemctl` tai `service docker start` epäonnistuu, koska PID 1 ei ole `systemd` ja `/etc/init.d/docker` osuu kontin kovaan `ulimit -n` -rajaan:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` estää `sudo`-komennon ja setuid-apuohjelmat

Kovennetut kontit (`securityContext.allowPrivilegeEscalation: false` Kubernetesissa, `--security-opt=no-new-privileges` Dockerissa tai `exebox`- ja `bwrap`-sandboxit) asettavat prosessipuulle Linuxin `PR_SET_NO_NEW_PRIVS`-bitin. Oikeuksien korotus `sudo`-komennolla tai setuid-binääreillä (`newuidmap`, `newgidmap`, `fusermount3`) epäonnistuu:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- ja sysctl-käytännöt estävät `unshare(CLONE_NEWUSER)`-kutsun

Työkalut, jotka mainostavat itseään "rootless"-työkaluina (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`), luottavat edelleen Linuxin **käyttäjänimiavaruuksiin** (`CLONE_NEWUSER`). Ne epäonnistuvat aina, kun:

- ulomman kontin oletus-seccomp-profiili estää `unshare(2)`- tai `clone(CLONE_NEWUSER)`-kutsun
- Ubuntu 24.04 tai uudempi ottaa käyttöön asetuksen `kernel.apparmor_restrict_unprivileged_userns = 1`
- Debian- tai RHEL-solmut asettavat `kernel.unprivileged_userns_clone = 0` tai `user.max_user_namespaces = 0`
- `newuidmap` ei voi kirjoittaa tiedostoon `/proc/self/uid_map`, koska `PR_SET_NO_NEW_PRIVS` on aktiivinen

Syntyvät virheet näyttävät tältä:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` ja `pivot_root(2)` estetään `docker build`-vaiheessa ilman isäntäkoneen `CAP_SYS_ADMIN`-oikeutta

Vaikka ympäristö sallisi `CLONE_NEWUSER`-kutsun tai `dockerd` pakotettaisiin käynnistymään asetuksilla `--iptables=false --bridge=none --storage-driver=vfs`, `docker build` epäonnistuu ensimmäisessä `RUN`-ohjeessa, koska tuoreen `/proc`-tiedoston liittäminen tai `pivot_root(2)`-kutsu sisäkkäisessä mount-nimiavaruudessa estetään:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Puuttuva `/dev/fuse` rikkoo `fuse-overlayfs`-toiminnon

Rootless-konttimoottorit, jotka eivät voi liittää kernel-`overlayfs`-järjestelmää, siirtyvät `fuse-overlayfs`-toteutukseen. Minimaalisissa konteissa tai Kubernetes-podeissa ilman `/dev/fuse`-laitteen välitystä `fuse-overlayfs` epäonnistuu välittömästi:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Kuinka `gvx` ajaa `docker:dind`-moottorin kokonaan käyttäjätilassa

`gvx` ohittaa kaikki viisi kernel-esteä, koska se ei pyydä isäntä-Linux-kerneliä luomaan nimiavaruuksia, liittämään tiedostojärjestelmiä tai konfiguroimaan verkkoliitäntöjä. Sen sijaan `rungvx` ajaa sisäisen käyttäjätilan Linux-kernelin (gVisor `Sentry`) ja käyttäjätilan verkkopinon (`netstack`) yhdessä tavallisessa, ei-juuri-prosessissa.

![Unprivileged Docker-in-Docker -ajo gvx:llä](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Muistinsisäiset nimiavaruudet ja liitostaulu (`VFS2`)

Kun `dockerd`, `containerd` ja `runc` suoritetaan `rungvx`:n sisällä, `systrap` sieppaa niiden järjestelmäkutsut ja ohjaa ne prosessin sisäiseen `Sentry`-kerneliin isäntäkernelin sijaan:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` ja `mount(2)` toimivat Sentryn muistinsisäisessä tehtävähierarkiassa ja `VFS2`-liitostaulussa (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), kun isäntäprosessi `rungvx` toimii omalla ei-juuri-UID:llasi.

### 2. Natiivi `overlayfs` yksittäistiedostoisilla `ext4lite`-volyymeillä

Kun annat `-v gvx-docker:/var/lib/docker`-parametrin (tai `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` liittää sisäänrakennetun **`ext4lite`**-tiedostojärjestelmän kohtaan `/var/lib/docker`.

Koska `ext4lite` toteuttaa JBD2-journaloidun `ext4`-tiedostojärjestelmän yhden isäntätiedoston (`gvx-docker.ext4`) sisällä ja tukee `trusted.overlay.*`-laajennettuja attribuutteja, merkkilaitteina toteutettuja whiteout-tiedostoja (`0:0`), `d_type`-tyyppejä, `RENAME_EXCHANGE`-kutsua ja online-reikien leikkaamista (`FITRIM`), `dockerd` käyttää vieraassa ympäristössä omaa natiivia **`overlayfs`**-tallennusajuriaan. Monivaiheiset `docker build`-operaatiot jakavat Copy-on-Write-kerroksia ilman `/dev/fuse`-laitetta ja ilman Dockerin `vfs`-varajuriin liittyvää levytilan räjähdysmäistä kasvua. Voit vapauttaa käyttämättömän tilan tai pyyhkiä moottorin tilan milloin tahansa komennoilla `rungvx volume compact gvx-docker` tai `rungvx volume rm gvx-docker`.

### 3. Käyttäjätilan `docker0`-silta, `iptables-legacy` ja `--auto-publish`

Kun `docker:dind` käynnistyy `gvx`:n sisällä:

- Vieras `dockerd` luo `docker0`-sillan (`172.17.0.1/16`), liittää virtuaaliset `veth`-parit sisäkkäisille konteille ja ohjelmoi `NAT`- (`DOCKER`, `POSTROUTING`) ja `FILTER`-ketjut käyttäen `addrtype`- ja `conntrack`-vastaavuuksia `gvx`:n käyttäjätilan `netstack`-pinossa.
- Parametri `-p unix:~/.gvx/docker.sock:2375` sitoo isäntäkoneen Unix-domain-socketin, johon vain omistaja pääsee (oikeudet `0600`), ja välittää yhteydet suoraan sandboxin sisällä olevan `dockerd`:n porttiin `2375`.
- Parametri `--auto-publish` sitoo dynaamisesti jokaisen `docker run -p`- ja `docker compose`-portin isäntäkoneen osoitteeseen `127.0.0.1:<port>` isäntälukituksen alaisuudessa (portti `2375` pysyy yksityisenä). Jos haluat välttää käynnistyksen jälkeiset loopback-sidonnat kokonaan, jätä `--auto-publish` pois ja määritä etukäteen staattiset porttialueet, kuten `-p 127.0.0.1:9000-9019:9000-9019`. Yrityksen TLS-tarkastavan välityspalvelimen takana lisää `--host-ca-certs`, jotta `dockerd` luottaa isäntäkoneen juurivarmenteisiin.

---

## Vertailu olemassa oleviin konttityökaluihin

| Ominaisuus / rajoite                                         | Tavallinen Docker (`dockerd`) | Rootless Docker / Podman  | Kaniko / Buildah (ei-juuri)     | `gvx` (`rungvx` + `docker:dind`)     |
| :----------------------------------------------------------- | :---------------------------- | :------------------------ | :------------------------------ | :----------------------------------- |
| **Vaatii isäntäkoneen `root`- tai `sudo`-oikeuden**          | Kyllä                         | Ei                        | Ei                              | **Ei**                               |
| **Toimii, kun `PR_SET_NO_NEW_PRIVS=1`**                      | Ei                            | Ei (`newuidmap` epäonnistuu) | Osittain                     | **Kyllä**                            |
| **Toimii, kun `unshare(CLONE_NEWUSER)` on estetty (`EPERM`)** | Ei sovellu                   | Ei                        | Buildah: Ei / Kaniko: Kyllä     | **Kyllä**                            |
| **Toimii ilman `/dev/fuse`-laitetta**                        | Kyllä (käyttää kernel-`overlay2`:ta) | Vain hidas `vfs`-kopiointi | Kyllä                       | **Kyllä (`overlayfs` `ext4lite`:llä)** |
| **Tukee `docker build`-komentoa (BuildKit)**                 | Kyllä                         | Kyllä (jos `userns` sallittu) | Vain image-rakennus (ei ajoaikaa) | **Kyllä**                       |
| **Tukee `docker run`- ja `docker compose up`-komentoja**     | Kyllä                         | Kyllä (jos `userns` sallittu) | **Ei**                      | **Kyllä**                            |
| **Toimii Windowsissa ja macOS:ssä ilman Linux-virtuaalikonetta** | Ei (vaatii WSL2:n / VM:n)  | Ei (vaatii Linux-VM:n)    | Ei                              | **Kyllä (`whpx`, `hvf`, `systrap`)** |

---

## Tarkat isäntäkernelin vaatimukset Linuxissa

`gvx` ei vaadi lisäoikeuksia (`CapEff: 0000000000000000`) eikä käyttäjänimiavaruuksia, ja se tukee sekä 4 KiB että 16 KiB isäntäsivukokoja arkkitehtuureissa `linux/amd64` ja `linux/arm64`. Linux-isäntäkoneella `rungvx` nojaa vain kolmeen tavalliseen ei-juuri-kernel-primitiiviin:

1. **`ptrace(PTRACE_ATTACH)` omaan lapsisäikeeseensä kerran alustuksen aikana**: `systrap` käynnistää paikallisen tukisäikeen käynnistyksen yhteydessä, liittyy siihen jaetun muistin kontekstin alustamiseksi ja irrottautuu. Jos isäntäkone asettaa `kernel.yama.ptrace_scope = 3`:n (joka kytkee kaiken `ptrace`:n pois järjestelmän laajuisesti) tai estää `ptrace`:n ulomman seccomp-suodattimen avulla, `systrap`:n alustus ei voi valmistua. (Asetuksella `yama.ptrace_scope = 1`, joka on oletus Ubuntussa ja Debianissa, `gvx` onnistuu, koska vanhempi-lapsi-jäljitys on sallittu.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Käytetään vieraiden järjestelmäkutsujen pysäyttämiseen kontin tukisäikeistä. Kuten [tämän sarjan osassa 3](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) kerrotaan, `gvx` toimii sekä silloin, kun `SECCOMP_FILTER_FLAG_NEW_LISTENER` on käytettävissä, että silloin, kun se palauttaa `EBUSY`:n sisäkkäisessä sandboxissa.
3. **`mmap(..., PROT_EXEC, ...)`**: Käytetään vieraiden ELF-segmenttien ja `systrap`:n jaetun muistin trampoliinin kuvaamiseen.

---

## Päästä päähän -esimerkki: monikonttisen sovelluksen rakentaminen ja testaaminen ilman juurioikeuksia

Seuraava skripti suorittaa täydellisen `docker build`-vaiheen ja kahden kontin integraatiotestin (`redis` ja sovelluskontti) ei-juuri-käyttäjäistunnossa:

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

# Rakenna image käyttäen overlayfs-tiedostojärjestelmää ext4lite-volyymin päällä
docker build -t demo-ping:latest .

# Luo siltaverkko, käynnistä Redis ja varmista yhteys konttien välillä
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Tuloste: PONG

# Siivoa työkuormakontit ja pysäytä sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Lisälukemista tästä sarjasta

1. **[gvx: Linux-konttien, Dockerin ja Kubernetesin ajaminen yhdessä ei-juuri-prosessissa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: `gvx`:n arkkitehtuurin yleiskatsaus, sen alustariippumattomat suoritusmoottorit (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) ja `netstack`.
2. **[Docker, docker build ja docker compose ilman juurioikeuksia tai käyttäjänimiavaruuksia](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (tämä kirjoitus)
3. **[Docker-in-Docker gVisorin ja sisäkkäisten sandboxien sisällä gvx:n avulla](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Miten `gvx` ratkaisee `modprobe`-, `iptables-nft`-, `overlay2`-ongelmat `gofer`-järjestelmässä ja sisäkkäisen `SECCOMP_FILTER_FLAG_NEW_LISTENER`-kutsun (`EBUSY`) `gVisor` (`runsc`) -ympäristössä.
4. **[Nopeat eristetyt Docker-ympäristöt AI-agenttien RL-ajoihin gvx:n avulla](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Rinnakkaisten `SWE-bench`- ja RL-ajoympäristöjen skaalaaminen 100 millisekunnin Copy-on-Write-`.ext4`-volyymien palautuksilla.
