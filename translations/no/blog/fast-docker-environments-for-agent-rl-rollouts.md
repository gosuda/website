---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Raske, isolerte Docker-miljøer for AI Agent RL Rollouts med gvx
description: Hvordan kjøre hundrevis av parallelle, sterkt isolerte, uprivilegerte Docker- og Kubernetes-miljøer på en sikker måte for SWE-bench og utrulling (rollouts) i forsterkningslæring for kodeagenter, med kopier-ved-skriving-tilbakestilling av ext4lite-volumer på 100 millisekunder.
language: "no"
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Flaskehalsen for sikkerhet og infrastruktur i Coding Agent RL Rollouts

Trening og evaluering av programvareingeniør-agenter på tvers av benchmarks og rammeverk for forsterkningslæring (RL) som **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** og **OpenHands** krever kjøring av tusenvis av samtidige rollouts av **ikke-betrodd, LLM-generert kode**. I reelle programvareutviklingsoppgaver redigerer ikke en agent bare tekstfiler: den kjører `docker build`, starter databaser og mikrotjenester via `docker compose`, utfører suiter med integrasjonstester og inspiserer containerlogger.

Ved rollout-skala (128 til 1 024 samtidige episoder per klynge) møter eksisterende containerinfrastruktur fire systemiske sikkerhets- og ytelsesflaskehalser:

1. **Låsekonflikt i vertens `dockerd` og tilstandslekkasje**: Når hundrevis av samtidige RL-arbeidere peker mot én enkelt `/var/run/docker.sock` på verten, får hver agent tilgang tilsvarende root til vertens daemon, serialiserer utpakking av image-lag, tømmer adressene i undernettet `docker0`, utløser feilmeldingen `Another app is currently holding the xtables lock` i vertens `iptables` og lekker foreldreløse containere på tvers av episoder.
2. **Privilegert DinD og risiko for containerrømning**: Å kjøre standard `docker:dind`-containere krever `--privileged` (`CAP_SYS_ADMIN`), noe som eksponerer rå blokkenheter på verten, cgroup release agents og kjernemoduler for ikke-betrodde RL-rollouts.
3. **Begrensninger for maskinvarevirtualisering (`/dev/kvm`)**: MicroVM-kjøremiljøer (`Firecracker`, `QEMU`, `Kata Containers`) isolerer indre kjerner på en ren måte, men de krever `/dev/kvm`. Standard Kubernetes-pods uten nestet virtualisering, bare-metal-skyinstanser der KVM er deaktivert, og eksisterende `gVisor`-sandkasser (`runsc`) kan ikke starte KVM-microVM-er.
4. **Høy latens ved tilbakestilling av episoden (`env.reset()`)**: Å starte et nytt `docker:dind`-miljø og hente eller pakke ut basisimager for hver RL-episode tar 10 til 60 sekunder, og lar GPU-treningsarbeidere stå inaktive mens de venter på at miljøene tilbakestilles.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`-CLI, omdøpt fra `rungv` i `v0.23`, og `z.gfire.dev/gvx/pkg/gvx` Go SDK) tilbyr et **sikkert, lavinnsats og tokeneffektivt kjøremiljø for rollouts** som løser alle fire flaskehalsene. Hvert rollout-miljø kjører som **én enkelt prosess i brukerrommet uten privilegier og med selvlåsing** (isolert av Googles gVisor `Sentry`-kjerne, `pkg/hostlockdown` og et `netstack` i minnet), og hele tilstanden i `/var/lib/docker` ligger i **én enkelt copy-on-write-fil `.ext4` (`ext4lite`)**.

> **Lavinnsats og tokeneffektiv kjøring for agenter**: Når `docker build` eller `docker compose` fungerer umiddelbart i hver episode (eller kan bootstrappes av agenten i én enkelt tur med tre kommandoer via `rungvx`), bruker RL-rollouts ikke tokens fra kontekstvinduet eller stegbudsjetter på feilsøking av `service docker start`-feil, `ulimit`-feil, `iptables-nft`-feil eller avvisninger av `runc` `pivot_root`. Hvert token i trajektorien går til å løse den faktiske programvareoppgaven.
>
> **Sikkerhet uten privilegier for rollouts med ikke-betrodde agenter**: Hver `gvx`-episode låser sin egen vertsprosess før gjestekode kjøres (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` på Linux, Seatbelt `deny default` på macOS, Untrusted/Restricted Token + Job Object på Windows). Selv om en RL-agent kjører `docker run --privileged` eller destruktive `rm -rf /`-kommandoer inne i sin episode, forblir disse operasjonene strengt begrenset til den episodens `Sentry`-kjerne i brukerrommet og den flyktige volumfilen `.ext4`.

---

## Rollout-arkitektur: parallelle instanser uten privilegier og reflink-øyeblikksbilder

I `gvx` er hver rollout-arbeider en vanlig OS-prosess uten privilegier, med sin egen gVisor `Sentry`-kjerne, sitt eget `netstack` i brukerrommet (`10.0.2.15/24`) og sitt eget `ext4lite`-blokkvolum (`ep-N.ext4`), mens den deler en skrivebeskyttet, innholdsadressert OCI-bildecache i `erofs` på tvers av vertens sidecache.

![Parallell arkitektur for RL-rollouts med agenter og gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Hvorfor enkeltfilvolumer i `ext4lite` endrer økonomien ved RL-tilbakestilling

Fordi `gvx`s `ext4lite`-filsystem lagrer et helt JBD2-journalført `ext4`-volum (inkludert Dockers lagkataloger for `overlayfs`, utvidede attributter `trusted.overlay.*`, whiteout-enhetsnoder og image-metadata) i én vanlig vertsfil, blir håndteringen av episodens livssyklus til én enkelt filoperasjon:

1. **100 millisekunder `env.reset()` via `cp --reflink=always`**:
   - Du bygger én gang en fil `golden-docker.ext4` som inneholder forhåndshentede basisimager (`python:3.11`, `postgres:16`, `redis:7`, eller oppgavespesifikke basisimager for `SWE-bench`).
   - Ved starten av hver RL-episode oppretter `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (på XFS, Btrfs, ZFS eller macOS APFS) en uavhengig copy-on-write-kloning på under 100 millisekunder, uten å kopiere underliggende diskblokker.
   - Bare de 4 KiB-blokkene som endres under den spesifikke episoden bruker ekstra diskplass, og `size=` begrenser volumveksten per episode, slik at et ukontrollert bygg ikke kan fylle arbeiderens disk.
2. **Nullrest-nedrivning (`env.close()`)**:
   - Å avslutte `rungvx`-prosessen (`sb.Close()` i Go) og fjerne `ep-0042.ext4` frigjør 100 % av episodens prosesser, nettverkssokkeler, monteringer og lagring på ca. 10 millisekunder. Ingenting monteres noen gang i vertskjernens monteringstabell, og ingenting registreres i vertens cgroups.

---

## Trinn-for-trinn-arbeidsflyt: gull-øyeblikksbilde `.ext4` og rask tilbakestilling av episoden

Du kan installere `rungvx` på hver rollout-arbeiderknute enten ved å laste ned den SLSA-attesterte, forhåndsbygde binærfilen fra [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` og verifisere `rungvx-${VERSION}-linux-amd64.tar.gz` med `--bundle "rungvx-${VERSION}.sigstore.json"`) eller ved å kjøre `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Trinn 1: Opprett det gylne `docker:dind`-volumet én gang

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Start en seed-instans av docker:dind lagret i golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Forhåndsfyll basisimager og byggecache inne i golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Stopp seed-instansen på en kontrollert måte, slik at ext4lite tømmer buffere og komprimerer avbildningen
kill -INT $SEED_PID
wait $SEED_PID
```

### Trinn 2: Start parallelle RL-episoder på 100 millisekunder

Hver parallelle rollout-arbeider kloner `golden-docker.ext4` via reflink og starter en isolert `docker:dind`-instans med alle imager allerede tilstede i `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Øyeblikkelig copy-on-write-kloning (~100 ms på XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Start en isolert episode uten privilegier med 4 GiB RAM, 2 CPU-er, grenser for PID og disk, og LAN-isolasjon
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

# Inne i rollout-arbeideren er imagene umiddelbart tilgjengelige uten nedlasting over nettverket
docker images

# Nedrivning av episoden etter beregning av belønning (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Utover diskkloner: varme sjekkpunkter, CoW-volumoverlegg og egress-kontroll

Nyere `gvx`-utgivelser legger til tre primitiver som er tilpasset evalueringsflåter med høy tetthet:

- **Varme prosessøyeblikksbilder (`rungvx checkpoint` / `rungvx restore`)**: Angi `-checkpoint-dir` og en kontrollsokkel (`-S`) på forhånd for å ta et øyeblikksbilde av en levende sandkasses minne, prosesstre, monteringer og nettverkstilstand til en pakke, og gjenoppta den i en ny, låst prosess uten privilegier. Dette unngår kaldstart for forhåndsvarmede evalueringsmiljøer.
- **Copy-on-write-volumoverlegg (`--mount type=overlay`) og flyktige volumer**: For delte, skrivebeskyttede benchmark-repoer, datasett eller pakkecacher (også på filsystemer uten støtte for reflink) kan hundrevis av arbeidere dele ett skrivebeskyttet basisvolum `.ext4` med `LOCK_SH` under et flyktig `tmpfs` eller en vedvarende øvre gren (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Behold `/var/lib/docker` selv på et direkte reflinket `ext4lite`-volum, slik at Dockers interne `overlayfs`-driver får et øvre filsystem som ikke er et overlay. Bruk `--mount type=volume,ephemeral,size=4g,dst=/scratch` for automatisk ryddede, størrelsesbegrensede midlertidige disker.
- **Live-kontroll (`gvx-ctrl/2`) og NAT-brannmurer på verten**: Legg til `-S` for å kjøre `rungvx exec`, `cp`, `stats` og live `update`, og håndhev tillatelseslister per episode utenfor gjesten med `--nat-policy-file` (sammen med `-isolate-lan` og `--net-tx-bps`/`--net-rx-bps` for båndbreddebegrensning).

---

## Programmatisk rollout-pool ved bruk av `z.gfire.dev/gvx/pkg/gvx` Go SDK

Hvis ditt RL-miljøserver eller evalueringsrammeverk er skrevet i Go (eller kaller en Go-rollout-daemon via gRPC), kan du administrere parallelle containerepisoder direkte gjennom `z.gfire.dev/gvx/pkg/gvx`. Merk avveiningen knyttet til låsing av verten: `gvx.New` anvender som standard en irreversibel låsing av hele prosessen på verten, så **for streng konfinering av verten i tre ringer per episode, start én `rungvx`-underprosess per episode**. Når flere episoder kjøres inne i én langvarig Go-arbeiderprosess, deler du én enkelt `LayerCache` (`v0.25+` persistent caching av `.erofs.id`-verifisering) og setter `DisableHostLockdown: true`:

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

	// 1. Reflink-kloning av det gylne ext4lite-volumet
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Anvend en tidsgrense i sanntid per episode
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
		// Påkrevd når flere episoder kjøres i én vertsprosess
		// (for full låsing av verten med tre ringer per episode, start rungvx per episode).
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
				SizeBytes: 10 << 30, // Øvre grense for vekst på 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Øvre grense på 4 GiB
			CPUMillis:   2000,    // 2,0 CPU-er
			PidsLimit:   512,     // 512 gjesteoppgaver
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

## Sammenligning av kjøremiljøer for RL-sandkasser for agenter

| Metrikk / krav                                            | Delt vert-`dockerd`               | Privilegert `docker:dind` | Firecracker / KVM MicroVM       | Standard `gVisor` (`runsc`)        | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :------------------------ | :------------------------------ | :--------------------------------- | :--------------------------------------------------------- |
| **Krever `root` på verten eller `--privileged`**          | Ja (`docker.sock` = root)         | Ja (`--privileged`)       | Krever `/dev/kvm` + `TAP`-oppsett | Ja (eller `userns` + `mount`)    | **Nei (én enkelt prosess uten privilegier)**               |
| **Fungerer i K8s-pods uten privilegier / eksisterende `runsc`** | Nei                         | Nei                       | Nei (ingen `/dev/kvm`)          | Feiler (`EBUSY` ved nestet seccomp) | **Ja (automatisk fallback til futex-løkke)**              |
| **Støtter indre `docker build` og `docker compose`**      | Deler vertens daemon              | Ja                        | Ja                              | Feiler uten justering av DinD på verten | **Ja (`overlayfs` på `ext4lite`)**                    |
| **Nettverksisolasjon per episode**                        | Delt `docker0` / `xtables`-lås    | Eget namespace            | Eget VM-nettverkskort           | Eget netns                         | **Isolert `netstack` + NAT-policy på verten**              |
| **Latens for varm tilbakestilling av episode (`env.reset()`)** | 5 s til 30 s (beskjæring av container/volum) | 10 s til 60 s (kald daemon) | ~150 ms (VM-øyeblikksbilde) | 5 s til 20 s                   | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Lokal utvikling på tvers av plattformer (Windows / macOS / Linux)** | Krever Linux-VM        | Krever Linux-VM           | Kun Linux KVM                   | Kun Linux                          | **Innebygd støtte på Windows, macOS, Linux og Android**    |

---

## Videre lesning i denne serien

1. **[gvx: Kjøring av Linux-containere, Docker og Kubernetes i én prosess uten privilegier](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Fullstendig arkitekturgjennomgang av `gvx` på tvers av Windows (`whpx`, `systrap`), macOS (`hvf`) og Linux (`systrap`).
2. **[Kjøring av Docker, docker build og docker compose uten root eller brukernavnerom](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Rask bootstrap i tre trinn og feilsøkingsveiledning når `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokkert.
3. **[Kjøring av Docker-in-Docker inne i gVisor og nestede sandkasser med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Dyptgående gjennomgang av hvorfor `docker.io` og nestet `runsc` feiler inne i `gVisor` (`runsc`), og hvordan `gvx` faller tilbake til futex-løkken `_RUN_SYSCALL_LOOP` ved `EBUSY`.
4. **[Raske isolerte Docker-miljøer for RL-rollouts med AI-agenter ved hjelp av gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (dette innlegget)
