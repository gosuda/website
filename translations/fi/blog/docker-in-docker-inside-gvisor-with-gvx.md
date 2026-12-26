---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Docker-in-Docker-ympäristön ajaminen gVisorin sisällä ja Nested Sandboxeissa gvx:n avulla
description: Miksi docker.io:n asentaminen tai runsc:n sisäkkäinen suoritus gVisor-kontin sisällä epäonnistuu modprobe-, iptables-nft-, overlay2-, cgroups- ja seccomp EBUSY -virheiden kautta, ja miten gvx suorittaa sisäkkäisen docker:dind-ympäristön turvallisesti eristetyn user-space kernelin sisällä ilman --privileged-asetusta.
language: fi
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Pikaratkaisu: `docker:dind`-ympäristön turvallinen suorittaminen rajoittamattomassa `gVisor` (`runsc`) -hiekkalaatikossa

Pilvipohjaiset AI-agenttien laskentaympäristöt (kuten Google Agent Compute Engine -hiekkalaatikot), Kubernetes-`agent-sandbox`-käyttöönotot (`RuntimeClass: gvisor`) ja vahvistusoppimisen arviointiympäristöt eristävät epäluotettavat työkuormat **gVisor (`runsc`)** -konteissa nimenomaan isäntäkäyttöjärjestelmän ytimen suojaamiseksi. Kun työkuorma oletusarvoisessa rajoittamattomassa `runsc`-kontissa yrittää asentaa `docker.io`- tai `docker-ce`-paketin `apt-get`-komennolla, käynnistää `service docker start`- tai `dockerd`-komennon ja suorittaa `docker build`-komennon, se epäonnistuu, vaikka kontin sisällä olisi `root` (`UID 0`).

[**gvx**](https://github.com/gfire-sigs/gvx) (`rungvx`, nimettiin uudelleen `rungv`:stä versiossa `v0.23`) mahdollistaa `docker:dind`-, `docker build`- ja `docker compose` -komentojen **turvallisen** suorittamisen suoraan rajoittamattomassa `gVisor` (`runsc`) -kontissa (tai `gvx`:n sisällä sisäkkäin `gvx`) **ilman, että ulompaa `RuntimeClass`-asetusta heikennetään, isäntäsocketeja paljastetaan tai `--privileged`-oikeuksia myönnetään**.

> **Vähäinen vaiva ja tokenitehokas ratkaisu AI-agenteille**: gVisor-pohjaisessa pilviagenttiympäristössä yritys asentaa `docker.io` ja kiertää manuaalisesti `/etc/init.d/docker`-virheet `ulimit`, `iptables-nft`-virheet, `iptables-legacy`-raaka-socket-kiellot, `overlay2`-liitosvirheet ja `docker build` -kaatumiset `runc` / `pivot_root` -komennoissa kuluttaa tyypillisesti **yli 20 työkalukutsukierrosta ja kymmeniä tuhansia tokeneita** ennen täydellistä epäonnistumista. `gvx` (`rungvx`) on **vähän vaivaa vaativa, tokenitehokas suora korvaava ratkaisu**: agentti suorittaa 3 komentoa yhdellä kierroksella käynnistääkseen toimivan käyttäjätilan Docker-daemonin ja suorittaa heti `docker build`- ja `docker compose` -komennot muokkaamatta projektitiedostoja.
>
> **Ulomman hiekkalaatikon eristyksen säilyttäminen ja vahvistaminen**: `rungvx`:n ajaminen `runsc`:n sisällä ei ohita yhtäkään ulomman `gVisor`-hiekkalaatikon asettamaa rajoitusta. Sen sijaan `gvx` luo toisen, sisäkkäisen käyttäjätilan gVisor-`Sentry`-ytimen, jolla on oma `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), oma muistinvarainen `netstack` ja yksitiedostoinen `ext4lite`-taltio. Sisemmät `dockerd`- ja `runc`-kontit ovat kaksinkertaisesti eristettyjä: niiden järjestelmäkutsut, liitokset ja raa'at paketit eivät koskaan poistu sisemmän `gvx`-käyttäjätilaytimen sisältä.

```sh
# 1. Asenna valmiiksi käännetty, staattisesti linkitetty rungvx-binääri gVisor-ympäristöön (Go-työkaluketjua ei tarvita)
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
# Vaihtoehto (jos Go 1.27.4+ on asennettu):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Käynnistä sisäkkäinen docker:dind irrotetulla vakiosyötteellä ja -tulosteella (estää agentin bash-työkalun jumittumisen)
#    Vinkki: lisää -lockdown=false, jos vanhempi ulompi runsc hylkää sisäkkäisen Landlock/seccomp-pinoamisen.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Suorita tavalliset Docker-buildit ja -kontit sisemmän gvx-socketin kautta (rajoitettu odotusaika)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Tuloste: overlayfs Alpine Linux ... (konttiin eristetty)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Viisi syytä, miksi suora Docker-asennus epäonnistuu `gVisor`-ympäristössä (`runsc`)

Kun käyttäjä tai AI-koodausagentti suorittaa `apt-get install -y docker.io` -komennon (tai `docker-ce`-paketin) tavallisessa `runsc`-kontissa ja yrittää käynnistää `dockerd`-daemonin, se kohtaa viisi peräkkäistä teknistä estettä.

### 1. Init-skriptin (`systemctl` / `service docker start` `ulimit`) ja ytimen moduulin (`modprobe`) epäonnistumiset

Kun `apt-get install -y docker.io` (tai `docker-ce`) on suoritettu, daemonin käynnistäminen komennolla `systemctl start docker` tai `service docker start` epäonnistuu välittömästi, koska PID 1 ei ole `systemd` ja `/etc/init.d/docker` yrittää nostaa `ulimit -n`-arvoa hiekkalaatikon kovan `RLIMIT_NOFILE`-katon yli. Kun `dockerd` käynnistetään sen jälkeen suoraan, alustusskriptit kutsuvat `modprobe`-komentoa ladatakseen moduulit `overlay`, `bridge`, `br_netfilter`, `ip_tables` ja `nf_nat` gVisorin virtuaalisen ytimen versiota vastaan (`4.4.0`, tai `4.19.0-gvisor` uudemmissa gVisor-julkaisuissa). Tällä versiolla ei ole hakemistoa `/lib/modules/<release>`:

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

### 2. `iptables-nft` (`nf_tables` Netlink), `iptables-legacy` raaka-socket-kiellot ja `docker0`-sillan epäonnistumiset

Ubuntu 22.04:ssä, Ubuntu 24.04:ssä ja Debian 11/12:ssa `apt-get install docker.io` valitsee oletusarvoiseksi `/usr/sbin/iptables`-vaihtoehdoksi `iptables-nft`-työkalun (joka perustuu `nf_tables` Netlink -alijärjestelmään). Lisäksi vaikka käyttäjä tai agentti vaihtaisi `iptables-legacy`-työkaluun (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), oletusarvoiset rajoittamattomat gVisor-hiekkalaatikot (`--net-raw=false`) hylkäävät `AF_INET, SOCK_RAW` -socketit virheellä `EPERM`. Tämän vuoksi `iptables-legacy` epäonnistuu virheellä `Permission denied (you must be root)` myös silloin, kun se suoritetaan `UID 0` -käyttäjänä:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `overlay2`-virhe `gofer`- / `9p`-juuritiedostojärjestelmässä ja `vfs`-levytilan ehtyminen

Ellei ulomman `runsc`-ylläpitäjä ole nimenomaisesti määrittänyt omistettua `tmpfs`- tai filestore-liitosta kohteeseen `/var/lib/docker`, kontin juuritiedostojärjestelmä perustuu gVisorin `gofer`- (`9p`/`lisafs`) -toteutukseen tai sisäkkäiseen overlay-liitokseen. `overlay2`-liitoksen asettaminen kohteen `/var/lib/docker` päälle epäonnistuu:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Kun käyttäjät tai agentit yrittävät kiertää tämän virheen käynnistämällä `dockerd --storage-driver=vfs`, Docker poistaa kokonaan Copy-on-Write-kerrosten jakamisen käytöstä. Jokainen `Dockerfile`-tiedoston `RUN`-ohje suorittaa koko juuritiedostojärjestelmän täyden rekursiivisen kopioinnin (`dirCopy`). Tämä moninkertaistaa 500 Mt:n kuvan 10 build-vaiheessa 5 Gt:n kirjoituksiksi ja päättää hiekkalaatikon virheeseen `no space left on device` tai I/O-aikakatkaisuun.

### 4. `docker build` (BuildKit) ja sisäkkäisen `runc`:n epäonnistumiset (`pivot_root`, `/proc`, Cgroupit ja DNS)

Vaikka `dockerd` pakotettaisiin käynnistymään komennolla `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, komennon **`docker build -t app .`** tai `docker run` suoritus epäonnistuu välittömästi, kun BuildKit tai `runc` käynnistää build-kontin:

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

### 5. Sisäkkäinen `runsc` epäonnistuu virheeseen `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Jos käyttäjä yrittää ajaa toista `runsc`-instanssia `runsc`:n sisällä `systrap`-alustaa käyttäen, alustus keskeytyy välittömästi:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Sekä Linux-ydin että gVisor Sentry sallivat **enintään yhden** `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) -kuuntelijan tehtäväHierarkiaa kohden. Koska ulompi hiekkalaatikko pitää jo tuon kuuntelijapaikan hallussaan, sisemmän `seccomp(2)`-kutsun paluuarvo on `EBUSY` (`device or resource busy`).

---

## Miten `gvx` ratkaisee sisäkkäisen suorituksen `gVisor`-ympäristössä

`gvx` käsittelee kaikki viisi estettä omassa käyttäjätilan ytimessään ja alustakerroksessaan. Näin `rungvx` voidaan ajaa ulomman `gVisor` (`runsc`) -kontin sisällä tai jopa rekursiivisesti toisen `gvx`-kontin sisällä (`gvx` gvx:ssä).

![Sisäkkäinen gvx-suoritus ulomman gVisorin sisällä](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Automaattinen `systrap`-varajärjestelmä: siirtyminen virheestä `EBUSY` `_RUN_SYSCALL_LOOP` futex-silmukkaan

Linuxin `systrap`-toteutuksessa jokainen stub-aliprosessi suorittaa kahdenlaisia säikeitä:

- **Vieraan suorituksen säikeet (`sysmsg`)**: Ne sieppaavat vieraan järjestelmäkutsut `SECCOMP_RET_TRAP`-mekanismilla (`SIGSYS`) ja binäärisesti muokatuilla `jmp rel32`-hyppytrampoliineilla (`syshandler`), vaihtaen rekisteritiedot Sentryn kanssa jaetun muistin ja `SYS_FUTEX`-kutsun kautta.
- **Stub-`syscallThread` (`syscall_thread.go`)**: Suorittaa osoiteavaruuden järjestelmäkutsut (`mmap`, `munmap`, `clone`) stub-aliprosessissa Sentryn puolesta.

Upstream-gVisorissa `syscallThread` tukee kahta heräämistilaa tiedostoissa `stub_amd64.s` ja `stub_arm64.s`:

1. **Seccomp User-Notify -silmukka (`_RUN_SECCOMP_LOOP = 6`, kun `t.seccompNotify != nil`)**: `syscallThread.init()`-vaiheessa `t.installSeccompNotify()` asentaa `SECCOMP_RET_USER_NOTIF`-kuuntelijan (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`), jotta Sentry voi lähettää pyyntöjä kutsuilla `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` ja `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Futex-järjestelmäkutsusilmukka (`_RUN_SYSCALL_LOOP = 5`, kun `t.seccompNotify == nil`)**: `syscallThread` suorittaa `syscall_loop`-silmukan (`stub_amd64.s` / `stub_arm64.s`). Se nukkuu `SYS_FUTEX`-kutsussa (`FUTEX_WAIT`) jaetun 2-sivuisen `syscallSentryMessage`-alueen (`PROT_READ` stubissa) ja `syscallStubMessage`-alueen (`PROT_READ | PROT_WRITE` stubissa) päällä.

Upstream-gVisor kutsuu ehdoitta `t.installSeccompNotify()`-funktiota aina, kun `seccompNotifyIsSupported` on tosi. Se keskeyttää stub-luonnin, jos `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` palauttaa `EBUSY`.

`gvx`:ssä (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` ja `syscall_thread.go`) `syscallThread.init()` kutsuu `t.installSeccompNotifyIfFree()`-funktiota:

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

Kun `installSeccompNotify()` palauttaa `unix.EBUSY`, koska ulompi `gVisor` (`runsc`) tai ulompi `gvx`-hiekkalaatikko pitää jo prosessin suodatinketjun ainoaa kuuntelijapaikkaa hallussaan:

- `installSeccompNotifyIfFree()` asettaa `seccompNotifyBusy`-muuttujan (`atomic.Bool`), kirjaa prosessille yhden varoituksen ja jättää `t.seccompNotify == nil` -arvoon kyseisen stubin ja kaikki sen jälkeiset stubit.
- `syscallThread.detach()`-funktiossa (`syscall_thread_amd64.go` ja `syscall_thread_arm64.go`) ehdolla `t.seccompNotify == nil` asetetaan `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) arkkitehtuurissa `amd64` (tai `regs.Regs[9] = _RUN_SYSCALL_LOOP` arkkitehtuurissa `arm64`) `_RUN_SECCOMP_LOOP`-arvon (`6`) sijaan.
- `syscallThread.syscall()`-funktiossa (`syscall_thread.go`) sisempi Sentry välittää stub-järjestelmäkutsut yksinomaan jaetun muistin ja `SYS_FUTEX`-kutsun kautta:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Ilmoita syscall-säikeelle uudesta syscall-pyynnöstä.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Odota vastausta.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Koska `SECCOMP_RET_TRAP`-suodattimet toimivat mielivaltaisen syvällä vieraiden säikeiden pinossa ja `syscallThread` siirtyy `_RUN_SYSCALL_LOOP`-tilaan pyytämättä toista käyttäjäilmoituksen kuuntelijaa, `gvx` toimii siististi `runsc`:n sisällä ja tukee rekursiivista sisäkkäisyyttä (`rungvx` `rungvx`:n sisällä). Lisäksi `gvx`:n `systrap`-alusta mukautuu ulomman `runsc`:n erityispiirteisiin, kuten kiinteän kartoituksen järjestykseen, nollavirhekoodeihin, `ARCH_SET_GS`-kutsun ulomman korjauksia tyhjentävään vaikutukseen sekä ulomman Sentryn lukitun järjestelmäkutsujen muokkaustaulun (`0x60000`–`0x65000`) kartoituksen purkamiseen, jotta vältetään `EPERM`-virhe kutsuissa `munmap`/`mseal`.

> **Sisäkkäisen alustan huomiot (`docs/cli.md`)**: Käytä aina staattisesti linkitettyä `rungvx`-binääriä (`CGO_ENABLED=0`) minimaalisissa konttikuvissa. `rungvx` `rungvx`:n sisällä toimii sekä `linux/amd64`- että `linux/arm64`-arkkitehtuureilla (sekä macOS `hvf` -isännillä, joskin hitaammin). Upstream Docker `runsc`:n sisällä (`--platform=kvm` ja `--platform=systrap`) `linux/amd64`-sisäkkäiset suoritukset onnistuvat (lisää `-lockdown=false`, jos ulompi `runsc`-versiosi hylkää sisemmän Landlock/seccomp-pinoamisen; ulomman `runsc`:n eristys pysyy kuitenkin täysin voimassa). Arkkitehtuurilla `linux/arm64` upstream-`runsc` jättää tällä hetkellä `fpsimd_context`-tiedon pois signaalikehyksistä, mikä aiheuttaa sisemmän stubin poistumiskoodin `137`.

### 2. Natiivi `overlayfs` yksitiedostoisissa `ext4lite`-taltioissa

Jotta `overlayfs`-liitosta ei tarvitse asentaa ulomman gVisor-kontin `gofer`- (`9p`/`lisafs`) -juuritiedostojärjestelmän päälle, `-v gvx-docker:/var/lib/docker` tukee kohdetta `/var/lib/docker` `gvx`:n sisäisellä **`ext4lite`**-tiedostojärjestelmällä, joka on tallennettu yhteen tavalliseen tiedostoon (`gvx-docker.ext4`).

Ulommalle `runsc`:lle `gvx-docker.ext4` on vain yksi tavallinen tiedosto, jota käsitellään kutsuilla `pread64(2)` ja `pwrite64(2)`. `gvx`:n sisällä `ext4lite` tarjoaa JBD2-journaloidun `ext4`-tiedostojärjestelmän, jossa on laajennetut attribuutit `trusted.overlay.*` ja `security.capability`, merkkilaitteiden whiteout-solmut (`0:0`), `d_type`-hakemistomerkinnät ja `RENAME_EXCHANGE`. Tämä mahdollistaa sen, että sisempi `dockerd` voi käyttää omaa natiivia `overlayfs`-tallennusajuriaan.

### 3. Itsenäinen `netstack`, jossa on `docker0` ja `iptables-legacy`

`gvx`:n sisällä `dockerd` ei ole vuorovaikutuksessa ulomman `runsc`-kontin verkkoliitäntöjen tai netfilter-taulukoiden kanssa. Sen sijaan:

- `dockerd` luo `docker0`-siltansa ja `veth`-parit `gvx`:n omassa käyttäjätilan `netstack`-toteutuksessa.
- Kaikki `iptables-legacy`-säännöt (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) suoritetaan `gvx`:n sisäistä netfilter-toteutusta vasten.
- Sisäkkäiset `runc`-kontit liittävät `/proc`-, `/sys`- ja `/sys/fs/cgroup`-hierarkiansa `gvx`:n muistinvaraiseen `VFS2`-liitostauluun eivätkä koskaan kutsu ulomman `runsc`:n `mount(2)`-järjestelmäkutsua.

---

## Sisäkkäisen `docker:dind`-ympäristön varmentaminen `gVisor`-ympäristössä (tai `gvx` gvx:ssä)

Voit varmentaa molemmat skenaariot (`rungvx` `runsc`:n sisällä arkkitehtuurilla `linux/amd64`, tai `rungvx` `rungvx`:n sisällä arkkitehtuureilla `linux/amd64` ja `linux/arm64`) seuraavilla komennoilla:

```sh
# Ulomman gVisor (runsc) -kontin tai ulomman rungvx-kontin sisällä:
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

# Varmista, että sisempi Docker-daemon käyttää natiivia overlayfs-ajuria (ei vfs:ää)
docker info --format 'Storage Driver: {{.Driver}}'
# Tuloste: Storage Driver: overlayfs

# Suorita monikerroksinen build ja aja sisäkkäinen kontti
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
# Tuloste: nested-build-ok

kill -INT $DIND_PID
```

---

## Lisälukemista tässä sarjassa

1. **[gvx: Linux-konttien, Dockerin ja Kubernetesin ajaminen yhdessä rajoittamattomassa prosessissa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Yleiskatsaus `gvx`:stä Windowsissa (`whpx`, `systrap`), macOS:ssä (`hvf`) ja Linuxissa (`systrap`).
2. **[Docker-, docker build- ja docker compose -komentojen ajaminen ilman juurioikeuksia tai käyttäjänimiavaruuksia](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Miten `gvx` ajaa `docker:dind`-ympäristön, kun `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ja `/dev/fuse` on estetty.
3. **[Docker-in-Docker gVisorin ja sisäkkäisten hiekkalaatikoiden sisällä gvx:n avulla](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (tämä kirjoitus)
4. **[Nopeat eristetyt Docker-ympäristöt AI-agenttien RL-rollouteihin gvx:n avulla](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Miten `gvx`:ää ja yksitiedostoisia `ext4lite`-copy-on-write-tilannekuvia käytetään satojen rinnakkaisten `SWE-bench`- ja RL-rollout-ympäristöjen ajamiseen 100 millisekunnin nollauksilla.
