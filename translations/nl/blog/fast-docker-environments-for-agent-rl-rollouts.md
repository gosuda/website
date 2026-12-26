---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Snelle geïsoleerde Docker-omgevingen voor AI Agent RL Rollouts met gvx
description: Hoe hunderden parallelle, sterk geïsoleerde niet-geprivilegieerde Docker- en Kubernetes-omgevingen veilig draaien voor SWE-bench- en coding agent-reinforcement learning-rollouts, met 100-milliseconde copy-on-write ext4lite-volumeresets.
language: nl
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## De beveiligings- en infrastructuurbottleneck in RL-rollouts van coding agents

Het trainen en evalueren van software-engineeringagents over benchmarks en reinforcement learning (RL)-frameworks zoals **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** en **OpenHands** vereist het uitvoeren van duizenden gelijktijdige rollouts van **onbetrouwbare, door LLM gegenereerde code**. Bij echte software-engineeringtaken bewerkt een agent niet alleen tekstbestanden: hij voert `docker build` uit, start databases en microservices op via `docker compose`, voert integratietestsuites uit en inspecteert containerlogs.

Op rollout-schaal (128 tot 1.024 gelijktijdige episodes per cluster) loopt de bestaande containerinfrastructuur tegen vier systemische beveiligings- en prestatiebottlenecks aan:

1. **Lockcontentie en statelekkage van de host-`dockerd`**: Wanneer honderden gelijktijdige RL-workers naar één host-`/var/run/docker.sock` verwijzen, krijgt elke agent root-equivalente toegang tot de host-daemon, wordt het extraheren van image-lagen geserialiseerd, raken de `docker0`-subnetallocaties uitgeput, ontstaan er `Another app is currently holding the xtables lock`-fouten in de host-`iptables`, en lekken er verweesde containers tussen episodes.
2. **Risico op ontsnapping uit geprivilegieerde DinD-containers**: Het draaien van standaard `docker:dind`-containers vereist `--privileged` (`CAP_SYS_ADMIN`), wat ruwe host-blokapparaten, cgroup release agents en kernelmodules blootstelt aan onbetrouwbare RL-rollouts.
3. **Beperkingen van hardwarevirtualisatie (`/dev/kvm`)**: MicroVM-runtimes (`Firecracker`, `QEMU`, `Kata Containers`) isoleren de interne kernels goed, maar vereisen `/dev/kvm`. Standaard Kubernetes-pods zonder geneste virtualisatie, bare-metal cloudinstanties waarop KVM is uitgeschakeld, en bestaande `gVisor` (`runsc`)-sandboxes kunnen geen KVM-microVMs starten.
4. **Trage episode-reset (`env.reset()`)-latentie**: Het starten van een nieuwe `docker:dind`-omgeving en het ophalen of uitpakken van basisimages voor elke RL-episode duurt 10 tot 60 seconden, waardoor GPU-trainingworkers stilvallen terwijl ze op omgevingsresets wachten.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`-CLI, hernoemd van `rungv` in `v0.23`, en de `z.gfire.dev/gvx/pkg/gvx` Go SDK) biedt een **veilige, weinig complexe, tokenefficiënte rollout-runtime** die alle vier bottlenecks oplost. Elke rollout-omgeving draait als **één unprivileged, zelf-vergrendeld user-space proces** (geïsoleerd door de Sentry-kernel van Google's gVisor, `pkg/hostlockdown` en een in-memory `netstack`) waarvan de volledige `/var/lib/docker`-status zich bevindt binnen **één copy-on-write `.ext4`-bestand (`ext4lite`)**.

> **Weinig complexe, tokenefficiënte uitvoering voor agents**: Wanneer `docker build` of `docker compose` direct binnen elke episode werkt (of door de agent kan worden geboot in één beurt van 3 commando's via `rungvx`), verspillen RL-rollouts geen contexttokens of stappenbudgetten aan het oplossen van `service docker start`-`ulimit`-fouten, `iptables-nft`-fouten of `runc` `pivot_root`-afwijzingen. Elk token in het traject gaat naar het oplossen van de daadwerkelijke software-engineeringtaak.
>
> **Nulprivilege-beveiliging voor onbetrouwbare agent-rollouts**: Elke `gvx`-episode vergrendelt zijn eigen host-OS-proces voordat gastcode wordt uitgevoerd (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` op Linux, Seatbelt `deny default` op macOS, Untrusted/Restricted Token + Job Object op Windows). Zelfs als een RL-agent `docker run --privileged` of destructieve `rm -rf /`-commando's binnen zijn episode uitvoert, blijven die bewerkingen strikt beperkt tot de user-space `Sentry`-kernel en het tijdelijke `.ext4`-volumebestand van die episode.

---

## Rollout-architectuur: parallelle unprivileged instanties + reflink-snapshots

In `gvx` is elke rollout-worker een gewoon unprivileged OS-proces met zijn eigen gVisor `Sentry`-kernel, zijn eigen user-space `netstack` (`10.0.2.15/24`) en zijn eigen `ext4lite`-blokvolume (`ep-N.ext4`). Tegelijkertijd deelt hij een alleen-lezen, content-addressable `erofs` OCI-imagecache via de page cache van de host.

![Parallelle Agent RL Rollout-architectuur met gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Waarom enkelbestands-`ext4lite`-volumes de RL-resetkosten veranderen

Omdat het `ext4lite`-bestandssysteem een volledig JBD2-gejournaled `ext4`-volume opslaat (inclusief de `overlayfs`-layerdirectories van Docker, `trusted.overlay.*`-extended attributes, whiteout-device-nodes en imagemetadata) binnen één regulier hostbestand, wordt het beheer van de episodelevenscyclus een enkele bestandsbewerking:

1. **100 milliseconden `env.reset()` via `cp --reflink=always`**:
   - Je bouwt eenmalig een `golden-docker.ext4`-bestand met vooraf opgehaalde basisimages (`python:3.11`, `postgres:16`, `redis:7` of taakspecifieke `SWE-bench`-basisimages).
   - Aan het begin van elke RL-episode creëert `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (op XFS, Btrfs, ZFS of macOS APFS) binnen minder dan 100 milliseconden een onafhankelijke Copy-on-Write-kloon zonder onderliggende schijfblokken te kopiëren.
   - Alleen de 4 KiB-blokken die tijdens die specifieke episode zijn gewijzigd, nemen extra schijfruimte in beslag, en `size=` begrenst de groei van het volume per episode, zodat een uit de hand gelopen build de schijf van de worker niet kan vullen.
2. **Opruimen zonder residu (`env.close()`)**:
   - Het beëindigen van het `rungvx`-proces (`sb.Close()` in Go) en het verwijderen van `ep-0042.ext4` geeft binnen ongeveer 10 milliseconden 100% van de processen, netwerksockets, mounts en opslag van de episode vrij. Niets wordt ooit gemount in de mounttabel van de hostkernel of geregistreerd in host-cgroups.

---

## Stap-voor-stap-workflow: gouden `.ext4`-snapshot en snelle episode-reset

U kunt `rungvx` op elk rollout-workerknooppunt installeren, hetzij door het SLSA-geattesteerde vooraf gebouwde binaire bestand te downloaden van [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` en het verifiëren van `rungvx-${VERSION}-linux-amd64.tar.gz` met `--bundle "rungvx-${VERSION}.sigstore.json"`), hetzij door `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` uit te voeren (Go `1.27.4+`).

### Stap 1: maak het gouden `docker:dind`-volume eenmalig aan

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Start een seed-docker:dind-instantie gebaseerd op golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Vul de basisimages en de build-cache vooraf in binnen golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Stop de seed-instantie netjes zodat ext4lite de image kan wegschrijven en compacteren
kill -INT $SEED_PID
wait $SEED_PID
```

### Stap 2: start parallelle RL-episodes in 100 milliseconden

Elke parallelle rollout-worker kloont `golden-docker.ext4` via reflink en start een geïsoleerde `docker:dind`-instantie waarbij alle images al aanwezig zijn in `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Directe Copy-on-Write-kloon (~100 ms op XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Start een geïsoleerde unprivileged episode met 4 GiB RAM, 2 CPU's, PID/schijflimieten en LAN-isolatie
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

# Binnen de rollout-worker zijn images direct beschikbaar zonder netwerkpull
docker images

# Opruimen van de episode na de rewardberekening (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Verder dan schijfklonen: warme checkpoints, CoW-volume-overlays en egress-controle

Recente `gvx`-releases voegen drie primitieven toe die zijn afgestemd op fleets voor evaluatie met hoge dichtheid:

- **Warme procesnapshots (`rungvx checkpoint` / `rungvx restore`)**: Open vooraf `-checkpoint-dir` en een control-socket (`-S`) om het geheugen, de processtructuur, de mounts en de netwerkstatus van een levende sandbox vast te leggen in een bundel en deze te hervatten in een nieuw, vergrendeld proces. Zo wordt een koude opstart voor vooraf opgewarmde evaluatieomgevingen vermeden.
- **Copy-on-Write-volume-overlays (`--mount type=overlay`) & tijdelijke volumes**: Voor gedeelde, alleen-lezen benchmarkrepositories, datasets of package-caches (ook op bestandssystemen zonder reflink-ondersteuning) kunnen honderden workers één `LOCK_SH` alleen-lezen basis-`.ext4`-volume delen onder een tijdelijke `tmpfs` of een persistente bovenste branch (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Houd `/var/lib/docker` zelf op een rechtstreeks gereflinkt `ext4lite`-volume, zodat het interne `overlayfs`-stuurprogramma van Docker een niet-overlay bovenste bestandssysteem heeft. Gebruik `--mount type=volume,ephemeral,size=4g,dst=/scratch` voor automatisch opgeruimde, begrensde scratchschijven.
- **Live-besturing (`gvx-ctrl/2`) & host-NAT-firewalls**: Voeg `-S` toe om `rungvx exec`, `cp`, `stats` en live `update` uit te voeren, en dwing allowlists per episode buiten de gast af met `--nat-policy-file` (plus `-isolate-lan` en `--net-tx-bps`/`--net-rx-bps` voor bandbreedtelimieten).

---

## Programmatische rollout-pool met de `z.gfire.dev/gvx/pkg/gvx` Go SDK

Als uw RL-omgevingsserver of evaluatieharnas is geschreven in Go (of een Go-rollout-daemon via gRPC aanroept), kunt u parallelle containerepisodes rechtstreeks beheren via `z.gfire.dev/gvx/pkg/gvx`. Let op de afweging bij host-lockdown: `gvx.New` past standaard een onomkeerbare lockdown van het hele proces op de host toe. Daarom geldt: **voor strikte drie-ring host-inperking per episode start u één `rungvx`-subproces per episode**. Wanneer u meerdere episodes binnen één langlopend Go-workerproces uitvoert, deelt u één enkele `LayerCache` (`v0.25+` persistente `.erofs.id`-verificatiecaching) en stelt u `DisableHostLockdown: true` in:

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

	// 1. Reflink-kloon het gouden ext4lite-volume
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Pas de wall-clock timeout per episode toe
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
		// Vereist bij het uitvoeren van meerdere episodes in één hostproces
		// (voor volledige drie-ring host-lockdown per episode, start rungvx per episode).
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
				SizeBytes: 10 << 30, // 10 GiB groeilimiet
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB limiet
			CPUMillis:   2000,    // 2,0 CPU's
			PidsLimit:   512,     // 512 taken in de gast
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

## Vergelijking van RL-sandboxruntimes voor agents

| Metriek / Vereiste                                        | Gedeelde host-`dockerd`           | Geprivilegieerde `docker:dind` | Firecracker / KVM MicroVM       | Standaard `gVisor` (`runsc`)        | `gvx` (`rungvx` / `pkg/gvx`)                                  |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------------- | :------------------------------ | :---------------------------------- | :------------------------------------------------------------ |
| **Host-`root` of `--privileged` vereist**                 | Ja (`docker.sock` = root)         | Ja (`--privileged`)            | Vereist `/dev/kvm` + `TAP`-setup | Ja (of `userns` + `mount`)          | **Nee (één unprivileged proces)**                             |
| **Werkt binnen unprivileged K8s-Pods / bestaande `runsc`** | Nee                               | Nee                            | Nee (geen `/dev/kvm`)           | Mislukt (`EBUSY` bij geneste seccomp) | **Ja (automatische futex-loop-fallback)**                     |
| **Ondersteunt geneste `docker build` & `docker compose`** | Deelt host-daemon                 | Ja                             | Ja                              | Mislukt zonder host-DinD-afstelling | **Ja (`overlayfs` op `ext4lite`)**                            |
| **Netwerkisolatie per episode**                           | Gedeelde `docker0` / `xtables`-lock | Aparte namespace              | Aparte VM-NIC                   | Aparte netns                        | **Geïsoleerde `netstack` + host-NAT-beleid**                  |
| **Latentie warme episode-reset (`env.reset()`)**          | 5s tot 30s (container-/volume-prune) | 10s tot 60s (koude daemon)   | ~150 ms (VM-snapshot)           | 5s tot 20s                          | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**    |
| **Cross-platform lokale ontwikkeling (Windows / macOS / Linux)** | Vereist Linux-VM                  | Vereist Linux-VM               | Alleen Linux KVM                | Alleen Linux                        | **Native op Windows, macOS, Linux en Android**                |

---

## Verder lezen in deze reeks

1. **[gvx: Linux-containers, Docker en Kubernetes uitvoeren in één unprivileged proces](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Volledige architectuurbespreking van `gvx` op Windows (`whpx`, `systrap`), macOS (`hvf`) en Linux (`systrap`).
2. **[Docker, docker build en docker compose uitvoeren zonder root of user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Snelle bootstrap in 3 stappen en probleemoplossingsgids wanneer `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` en `/dev/fuse` zijn geblokkeerd.
3. **[Docker-in-Docker uitvoeren binnen gVisor en geneste sandboxes met gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Diepgaande analyse van waarom `docker.io` en geneste `runsc` falen binnen `gVisor` (`runsc`) en hoe `gvx` terugvalt op de `_RUN_SYSCALL_LOOP` futex-loop bij `EBUSY`.
4. **[Snelle geïsoleerde Docker-omgevingen voor AI-agent RL-rollouts met gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (dit bericht)
