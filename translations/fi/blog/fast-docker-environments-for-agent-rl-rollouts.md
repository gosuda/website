---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Nopeat, eristetyt Docker Environments -ympäristöt AI Agent RL Rollouts -prosesseille gvx:n avulla
description: Kuinka turvallisesti ajaa satoja rinnakkaisia, vahvasti eristettyjä ja ilman etuoikeuksia toimivia Docker- ja Kubernetes-ympäristöjä SWE-bench- ja koodausagenttien reinforcement learning -rollouteihin 100 millisekunnin copy-on-write ext4lite-volyymien nollauksilla.
language: fi
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Turvallisuus- ja infrastruktuurin pullonkaula koodausagenttien RL-rollouteissa

Ohjelmistotekniikan agenttien kouluttaminen ja arviointi benchmarkeissa sekä vahvistusoppimisen (RL) kehyksissä, kuten **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** ja **OpenHands**, edellyttää tuhansien samanaikaisten rollouttien suorittamista ei-luotetulle, LLM:n generoimalle koodille. Todellisissa ohjelmistotekniikan tehtävissä agentti ei pelkästään muokkaa tekstitiedostoja: se suorittaa `docker build` -komennon, pystyttää tietokantoja ja mikropalveluita `docker compose` -komennolla, suorittaa integraatiotestisarjoja ja tarkastelee konttien lokeja.

Rollout-mittakaavassa (128–1 024 samanaikaista episodia klusteria kohden) nykyinen konttiinfrastruktuuri kohtaa neljä järjestelmätason turvallisuus- ja suorituskykypullonkaulaa:

1. **Isännän `dockerd`-lukkiintuminen ja tilan vuotaminen**: Useiden satojen samanaikaisten RL-työntekijöiden ohjaaminen yhteen isännän `/var/run/docker.sock`-tiedostoon antaa jokaiselle agentille juurioikeudet vastaavat oikeudet isäntädaemoniin, sarjallistaa kuvakerrosten purkamisen, ehtyy `docker0`-aliverkon osoitteista, aiheuttaa virheitä `Another app is currently holding the xtables lock` isännän `iptables`-järjestelmässä ja vuotaa orpoja kontteja episodien välillä.
2. **Privilegioitujen DinD-konttien karkaamisriski**: Tavallisten `docker:dind`-konttien ajaminen vaatii `--privileged`-asetuksen (`CAP_SYS_ADMIN`), joka altistaa ei-luotetut RL-rolloutit raa'alle isännän lohkolaitteille, cgroup-vapautusagenteille ja ytimen moduuleille.
3. **Laitteistovirtualisoinnin (`/dev/kvm`) rajoitteet**: MicroVM-ajoympäristöt (`Firecracker`, `QEMU`, `Kata Containers`) eristävät sisemmän ytimen siististi, mutta ne vaativat `/dev/kvm`-laitteen. Tavalliset Kubernetes-podit ilman sisäkkäistä virtualisointia, bare-metal-pilvi-instanssit, joissa KVM on pois käytöstä, ja olemassa olevat `gVisor` (`runsc`) -hiekkalaatikot eivät voi käynnistää KVM-microVM-ympäristöjä.
4. **Hidas episodin nollauksen (`env.reset()`) viive**: Uuden `docker:dind`-ympäristön käynnistäminen sekä peruskuvien lataaminen tai purkaminen jokaiselle RL-episodille vie 10–60 sekuntia ja jättää GPU-koulutustyöntekijät toimettomiksi odottamaan ympäristön nollauksia.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, nimetty uudelleen `rungv`:stä versiossa `v0.23`, sekä `z.gfire.dev/gvx/pkg/gvx` Go SDK) tarjoaa **turvallisen, vähäisen vaivan ja tokenitehokkaan rollout-ajoympäristön**, joka ratkaisee kaikki neljä pullonkaulaa. Jokainen rollout-ympäristö toimii **yhtenä ilman oikeuksia toimivana, itselukittuvana käyttäjätilan prosessina** (eristettynä Googlen gVisor `Sentry`-ytimellä, `pkg/hostlockdown`-moduulilla ja muistinvaraisella `netstack`-verkkopinolla), ja sen koko `/var/lib/docker`-tila sijaitsee **yhdessä copy-on-write `.ext4`-tiedostossa (`ext4lite`)**.

> **Vähäisen vaivan ja tokenitehokas suoritus agenteille**: Kun `docker build` tai `docker compose` toimii valmiina jokaisessa episodissa (tai agentti voi käynnistää ne yhdellä 3 komennon vuorolla `rungvx`-työkalun avulla), RL-rolloutit eivät hukkaa kontekstiikkunan tokeneita tai vaiheiden budjetteja `service docker start` -komennon, `ulimit`-virheiden, `iptables-nft`-virheiden tai `runc`-komponentin `pivot_root`-hylkäysten vianmääritykseen. Jokainen trajektorian token käytetään varsinaisen ohjelmistotekniikan tehtävän ratkaisemiseen.
>
> **Nollaoikeuksinen turvallisuus ei-luotetuille agenttien rollouteille**: Jokainen `gvx`-episodi lukitsee oman isäntäkäyttöjärjestelmäprosessinsa ennen vieraskoodin suorittamista (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` Linuxissa, Seatbelt `deny default` macOS:ssä, Untrusted/Restricted Token + Job Object Windowsissa). Vaikka RL-agentti suorittaisi episodissaan `docker run --privileged`-komennon tai tuhoavan `rm -rf /`-komennon, nämä toiminnot pysyvät tiukasti rajattuina kyseisen episodin käyttäjätilan `Sentry`-ytimeen ja väliaikaiseen `.ext4`-volyymitiedostoon.

---

## Rollout-arkkitehtuuri: rinnakkaiset oikeudettomat instanssit + reflink-tilannekuvat

`gvx`:ssä jokainen rollout-työntekijä on tavallinen oikeudeton käyttöjärjestelmäprosessi, jolla on oma gVisor `Sentry`-ydin, oma käyttäjätilan `netstack` (`10.0.2.15/24`) ja oma `ext4lite`-lohkovolyymi (`ep-N.ext4`). Ne jakavat kuitenkin isännän sivuvälimuistin kautta yhden vain-luku-tilassa olevan sisältöosoitteellisen `erofs` OCI-kuvavälimuistin.

![Rinnakkainen agentti-RL-rollout-arkkitehtuuri gvx:llä](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Miksi yhden tiedoston `ext4lite`-volyymit muuttavat RL-nollauksen talousmallia

Koska `gvx`:n `ext4lite`-tiedostojärjestelmä tallentaa koko JBD2-journaloidun `ext4`-volyymin (mukaan lukien Dockerin `overlayfs`-kerroshakemistot, `trusted.overlay.*`-laajennetut attribuutit, whiteout-laitesolmut ja kuvametatiedot) yhteen tavalliseen isäntätiedostoon, episodin elinkaren hallinta muuttuu yhdeksi tiedostotoiminnoksi:

1. **100 millisekunnin `env.reset()` komennolla `cp --reflink=always`**:
   - Rakennat kerran `golden-docker.ext4`-tiedoston, joka sisältää esiladatut peruskuvat (`python:3.11`, `postgres:16`, `redis:7` tai tehtäväkohtaiset `SWE-bench`-peruskuvat).
   - Jokaisen RL-episodin alussa `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (XFS:ssä, Btrfs:ssä, ZFS:ssä tai macOS APFS:ssä) luo itsenäisen Copy-on-Write-kloonin alle 100 millisekunnissa kopioimatta taustalla olevia levylohkoja.
   - Vain kyseisen episodin aikana muokatut 4 KiB:n lohkot kuluttavat lisää levytilaa, ja `size=`-rajoitus rajaa episodikohtaisen volyymin kasvun, jotta karannut build ei täytä työntekijän levyä.
2. **Jäämätön purku (`env.close()`)**:
   - `rungvx`-prosessin lopettaminen (`sb.Close()` Go-kielessä) ja `ep-0042.ext4`-tiedoston poistaminen vapauttaa 100 % episodin prosesseista, verkkoyhteyksistä, liitoksista ja tallennustilasta noin 10 millisekunnissa. Mitään ei koskaan liitetä isännän ytimen liitostauluun eikä rekisteröidä isännän cgroupeihin.

---

## Vaiheittainen työnkulku: golden `.ext4`-tilannekuva ja nopea episodin nollaus

Voit asentaa `rungvx`-työkalun jokaiseen rollout-työntekijäsolmuun joko lataamalla SLSA-todennetun valmiiksi käännetyn binäärin [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) -sivulta (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` ja todentamalla tiedoston `rungvx-${VERSION}-linux-amd64.tar.gz` komennolla `--bundle "rungvx-${VERSION}.sigstore.json"`) tai ajamalla `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Vaihe 1: Luo golden `docker:dind`-volyymi kerran

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Käynnistä siemen-docker:dind-instanssi, joka käyttää golden-docker.ext4-tiedostoa
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Esilataa peruskuvat ja build-välimuisti golden-docker.ext4-tiedoston sisään
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Pysäytä siemen-instanssi hallitusti, jotta ext4lite tyhjentää ja tiivistää kuvan
kill -INT $SEED_PID
wait $SEED_PID
```

### Vaihe 2: Käynnistä rinnakkaiset RL-episodit 100 millisekunnissa

Jokainen rinnakkainen rollout-työntekijä kloonaa `golden-docker.ext4`-tiedoston reflinkin avulla ja käynnistää eristetyn `docker:dind`-instanssin, jossa kaikki kuvat ovat jo läsnä kohdassa `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Välitön Copy-on-Write-kloonaus (~100 ms XFS/Btrfs/APFS-järjestelmillä)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Käynnistä eristetty oikeudeton episodi 4 GiB RAM-muistilla, 2 CPU:lla, PID- ja levyrajoituksilla sekä LAN-eristyksellä
LOG="/tmp/gvx-${EPISODE_ID}.log"
rungvx run \
  -m 4g --cpus 2 --pids-limit 512 \
  -isolate-lan \
  -p "unix:${SOCK}:2375" \
  --mount "type=volume,src=/srv/rl-episodes/${EPISODE_ID}.ext4,dst=/var/lib/docker,size=10g" \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >"$LOG" 2>&1 </dev/null &
EP_PID=$!

export DOCKER_HOST="unix://${SOCK}"
for i in $(seq 1 100); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$EP_PID" 2>/dev/null || { cat "$LOG" >&2; exit 1; }
  sleep 0.2
done

# Rollout-työntekijän sisällä kuvat ovat heti käytettävissä ilman verkkolatausta
docker images

# Episodin purku palkkion laskennan jälkeen (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Levyklooneja pidemmälle: lämpimät tarkistuspisteet, CoW-volyymipeitot ja egress-hallinta

Viimeisimmät `gvx`-julkaisut lisäävät kolme primitiiviä, jotka on suunniteltu suuritiheyksisiin arviointiflotteihin:

- **Lämpimät prosessitilannekuvat (`rungvx checkpoint` / `rungvx restore`)**: Määritä etukäteen `-checkpoint-dir` ja ohjaussokettti (`-S`), jolla voit tallentaa elävän hiekkalaatikon muistin, prosessipuun, liitokset ja verkkotilan pakettiin ja jatkaa sitä uudessa lukitussa prosessissa. Tämä välttää kylmän käynnistyksen esilämmitetyissä arviointiympäristöissä.
- **Copy-on-Write-volyymipeitot (`--mount type=overlay`) ja väliaikaiset volyymit**: Jaettuja vain-luku-benchmark-repositorioita, datasettejä tai paketti-välimuisteja varten (myös tiedostojärjestelmissä, joissa reflink-tuki puuttuu) satoja työntekijöitä voi jakaa yhden `LOCK_SH`-vain-luku-perusvolyymin `.ext4`-tiedoston, jonka päällä on väliaikainen `tmpfs` tai pysyvä ylempi haara (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Pidä `/var/lib/docker` itse suoraan reflinkatulla `ext4lite`-volyymilla, jotta Dockerin sisäisellä `overlayfs`-ajurilla on ei-overlay-ylätiedostojärjestelmä. Käytä `--mount type=volume,ephemeral,size=4g,dst=/scratch` -asetusta automaattisesti siivottaville, rajatun kokoisille väliaikaislevyille.
- **Live-hallinta (`gvx-ctrl/2`) ja isännän NAT-palomuurit**: Liitä `-S` käyttöön ajaaksesi `rungvx exec`-, `cp`-, `stats`- ja live-`update`-komentoja, ja pakota episodikohtaiset sallitut listat vieraan ulkopuolelta käyttämällä `--nat-policy-file`-asetusta (sekä `-isolate-lan`- ja `--net-tx-bps`/`--net-rx-bps` -kaistanleveysrajoituksia).

---

## Ohjelmallinen rollout-allas `z.gfire.dev/gvx/pkg/gvx` Go SDK:lla

Jos RL-ympäristöpalvelimesi tai arviointiharjoittimesi on kirjoitettu Go-kielellä (tai kutsuu Go-rollout-daemonia gRPC:n yli), voit hallita rinnakkaisia konttiepisodeja suoraan `z.gfire.dev/gvx/pkg/gvx`-paketin kautta. Huomaa isännän lukituksen kompromissi: `gvx.New` ottaa käyttöön peruuttamattoman koko prosessin kattavan isäntälukituksen oletuksena, joten **tiukan kolmen renkaan isäntäeristyksen saavuttamiseksi episodikohtaisesti käynnistä yksi `rungvx`-aliprosessi per episodi**. Kun ajat useita episodeja yhden pitkäikäisen Go-työntekijäprosessin sisällä, jaa yksi `LayerCache` (`v0.25+` pysyvä `.erofs.id`-varmennusvälimuisti) ja aseta `DisableHostLockdown: true`:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"z.gfire.dev/gvx/pkg/gvx"
	"z.gfire.dev/gvx/pkg/oci"
)

func runEpisode(ctx context.Context, cache *oci.LayerCache, goldenExt4, scratchDir string, epID int) error {
	epExt4 := filepath.Join(scratchDir, fmt.Sprintf("ep-%04d.ext4", epID))
	defer os.Remove(epExt4)

	// 1. Reflink-kloonaa golden ext4lite-volyymi
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Aseta episodikohtainen seinäkellon aikaraja
	epCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sb, err := gvx.New(epCtx, gvx.Config{
		Platform:               gvx.PlatformAuto,
		NetworkMode:            gvx.NetModeNAT,
		IsolateLAN:             true,
		NetRaw:                 true,
		AllowPacketSocketWrite: true,
		AllowSUID:              true,
		LayerCache:             cache,
		// Vaaditaan, kun useita episodeja ajetaan yhdessä isäntäprosessissa
		// (täyttä kolmen renkaan isäntälukitusta varten episodikohtaisesti, käynnistä rungvx episodikohtaisesti).
		DisableHostLockdown: true,
		OCIImage:            "docker:dind",
		Entrypoint:          []string{"sh", "-c"},
		EntrypointSet:       true,
		Cmd: []string{
			"dockerd-entrypoint.sh --tls=false >/var/log/dockerd.log 2>&1 & " +
				"until docker info >/dev/null 2>&1; do sleep 0.2; done && " +
				"docker run --rm python:3.11-slim python -c 'print(6 * 7)'",
		},
		Envv: []string{"DOCKER_TLS_CERTDIR="},
		Mounts: []gvx.Mount{
			{
				Kind:      gvx.MountVolume,
				ImagePath: epExt4,
				GuestPath: "/var/lib/docker",
				SizeBytes: 10 << 30, // 10 GiB kasvurajoitus
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB raja
			CPUMillis:   2000,    // 2,0 CPU:ta
			PidsLimit:   512,     // 512 vierasprosessia (tasks)
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return fmt.Errorf("init episode %d: %w", epID, err)
	}
	defer sb.Close()

	exitCode, err := sb.Run(epCtx)
	if err != nil {
		return fmt.Errorf("run episode %d: %w", epID, err)
	}

	log.Printf("episode %d finished: exit=%d stdout=%q", epID, exitCode, stdout.String())
	return nil
}

func main() {
	ctx := context.Background()
	cache, err := gvx.NewLayerCache("")
	if err != nil {
		log.Fatal(err)
	}
	if err := runEpisode(ctx, cache, "/srv/rl-snapshots/golden-docker.ext4", "/srv/rl-episodes", 1); err != nil {
		log.Fatal(err)
	}
}
```

---

## Agentti-RL-hiekkalaatikkoajoympäristöjen vertailu

| Mittari / vaatimus                                        | Jaettu isännän `dockerd`          | Privilegioitu `docker:dind` | Firecracker / KVM MicroVM      | Tavallinen `gVisor` (`runsc`)     | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :-------------------------------------------------------- | :-------------------------------- | :-------------------------- | :----------------------------- | :-------------------------------- | :---------------------------------------------------------- |
| **Isännän `root` tai `--privileged` vaaditaan**           | Kyllä (`docker.sock` = root)      | Kyllä (`--privileged`)      | Vaatii `/dev/kvm`- ja `TAP`-asetukset | Kyllä (tai `userns` + `mount`) | **Ei (yksi oikeudeton prosessi)**                           |
| **Toimii oikeudettomissa K8s-podeissa / olemassa olevassa `runsc`:ssä** | Ei                  | Ei                          | Ei (ei `/dev/kvm`-laitetta)    | Epäonnistuu (`EBUSY` sisäkkäisessä seccompissa) | **Kyllä (automaattinen futex-silmukkavaraus)**     |
| **Tukee sisäistä `docker build`- ja `docker compose` -komentoa** | Jakaa isännän daemonin      | Kyllä                       | Kyllä                          | Epäonnistuu ilman isännän DinD-viritystä | **Kyllä (`overlayfs` `ext4lite`:n päällä)**        |
| **Episodikohtainen verkkoeristys**                        | Jaettu `docker0` / `xtables`-lukko | Erillinen nimiavaruus      | Erillinen VM-verkkokortti      | Erillinen netns                   | **Eristetty `netstack` + isännän NAT-käytäntö**             |
| **Lämmin episodin nollauksen viive (`env.reset()`)**      | 5 s–30 s (kontti-/volyymisiivous) | 10 s–60 s (kylmä daemon)    | ~150 ms (VM-tilannekuva)       | 5 s–20 s                          | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Alustojen välinen paikallinen kehitys (Windows / macOS / Linux)** | Vaatii Linux-VM       | Vaatii Linux-VM             | Vain Linux KVM                 | Vain Linux                        | **Natiivi Windowsissa, macOS:ssä, Linuxissa ja Androidissa** |

---

## Lisälukemista tästä sarjasta

1. **[gvx: Linux-konttien, Dockerin ja Kubernetesin ajaminen yhdessä oikeudettomassa prosessissa](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Täydellinen arkkitehtuurikatsaus `gvx`:stä Windowsissa (`whpx`, `systrap`), macOS:ssä (`hvf`) ja Linuxissa (`systrap`).
2. **[Docker-, docker build- ja docker compose -komentojen ajaminen ilman juurioikeuksia tai käyttäjänimiavaruuksia](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Nopea 3 vaiheen käynnistysopas ja vianmääritysopas tilanteisiin, joissa `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` ja `/dev/fuse` on estetty.
3. **[Docker-in-Docker gVisorin ja sisäkkäisten hiekkalaatikoiden sisällä gvx:n avulla](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Syvällinen katsaus siihen, miksi `docker.io` ja sisäkkäinen `runsc` epäonnistuvat `gVisor`-ympäristön (`runsc`) sisällä, ja siihen, miten `gvx` siirtyy `_RUN_SYSCALL_LOOP`-futex-silmukkaan `EBUSY`-virheen ilmetessä.
4. **[Nopeat eristetyt Docker-ympäristöt AI-agenttien RL-rollouteille gvx:llä](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (tämä artikkeli)
