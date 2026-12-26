---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Hurtige isolerede Docker-miljøer til AI Agent RL-rollouts med gvx
description: Sådan afvikler man sikkert hundredvis af parallelle, stærkt isolerede uprivilegerede Docker- og Kubernetes-miljøer til SWE-bench og reinforcement learning-rollouts for kodende agenter med 100-millisekunders copy-on-write ext4lite-volumenulstillinger.
language: da
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Sikkerheds- og infrastrukturflaskehalsen i RL-rollouts for kodende agenter

Træning og evaluering af softwareudviklingsagenter på tværs af benchmarks og reinforcement learning (RL)-frameworks såsom **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** og **OpenHands** kræver afvikling af tusindvis af samtidige rollouts af **ikke-betroet, LLM-genereret kode**. I virkelighedsnære softwareudviklingsopgaver redigerer en agent ikke blot tekstfiler: den udfører `docker build`, opstarter databaser og microservices via `docker compose`, afvikler integrationstestsuiter og inspicerer containerlogs.

I rollout-skala (128 til 1.024 samtidige episoder pr. cluster) støder eksisterende containerinfrastruktur på fire systemiske sikkerheds- og ydeevneflaskehalse:

1. **Host `dockerd` Lock Contention og State Leakage**: At pege hundredvis af samtidige RL-workers mod en enkelt host `/var/run/docker.sock` giver hver agent root-ækvivalent adgang til host-daemonen, serialiserer udpakningen af image-lag, udtømmer `docker0`-subnetallokeringer, udløser fejlene `Another app is currently holding the xtables lock` i host `iptables` og efterlader forældreløse containere på tværs af episoder.
2. **Privilegeret DinD Container Escape-risiko**: Afvikling af standard `docker:dind`-containere kræver `--privileged` (`CAP_SYS_ADMIN`), hvilket eksponerer rå host-blokenheder, cgroup release agents og kernemoduler for ikke-betroede RL-rollouts.
3. **Hardwarevirtualiseringsbegrænsninger (`/dev/kvm`)**: MicroVM-runtimes (`Firecracker`, `QEMU`, `Kata Containers`) isolerer indre kerner rent, men de kræver `/dev/kvm`. Standard Kubernetes pods uden nestet virtualisering, bare-metal cloud-instanser hvor KVM er deaktiveret, og eksisterende `gVisor` (`runsc`)-sandkasser kan ikke starte KVM microVMs.
4. **Langsom latens ved episodenulstilling (`env.reset()`)**: Opstart af et nyt `docker:dind`-miljø samt download eller udpakning af basis-images for hver RL-episode tager 10 til 60 sekunder, hvilket efterlader GPU-træningsworkers inaktive, mens de venter på miljønulstillinger.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, omdøbt fra `rungv` i `v0.23`, og `z.gfire.dev/gvx/pkg/gvx` Go SDK) leverer en **sikker, lavindsats- og tokeneffektiv rollout-runtime**, som løser alle fire flaskehalse. Hvert rollout-miljø kører som **en enkelt uprivilegeret, selvlåst user-space-proces** (isoleret af Googles gVisor `Sentry`-kerne, `pkg/hostlockdown` og en in-memory `netstack`), hvis fulde `/var/lib/docker`-tilstand befinder sig i **en enkelt copy-on-write `.ext4`-fil (`ext4lite`)**.

> **Lavindsats- og tokeneffektiv eksekvering for agenter**: Når `docker build` eller `docker compose` fungerer direkte i hver episode (eller kan bootstrappes af agenten i en enkelt 3-kommandos tur via `rungvx`), spilder RL-rollouts ikke context window tokens eller trinbudgetter på fejlfinding af `service docker start` `ulimit`-fejl, `iptables-nft`-fejl eller `runc` `pivot_root`-afvisninger. Hver token i trajektoriet går til at løse den faktiske softwareudviklingsopgave.
>
> **Zero-Privilege-sikkerhed for ikke-betroede agent-rollouts**: Hver `gvx`-episode låser sin egen host OS-proces ned, før der afvikles guest-kode (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` på Linux, Seatbelt `deny default` på macOS, Untrusted/Restricted Token + Job Object på Windows). Selv hvis en RL-agent udfører `docker run --privileged` eller destruktive `rm -rf /`-kommandoer i sin episode, forbliver disse operationer strengt afgrænset til den pågældende episodes user-space `Sentry`-kerne og flygtige `.ext4`-volumenfil.

---

## Rollout-arkitektur: Parallelle uprivilegerede instanser + Reflink-snapshots

I `gvx` er hver rollout-worker en almindelig uprivilegeret OS-proces med sin egen gVisor `Sentry`-kerne, sin egen user-space `netstack` (`10.0.2.15/24`) og sit eget `ext4lite`-blokvolumen (`ep-N.ext4`), mens den deler en skrivebeskyttet indholdsadresserbar `erofs` OCI image-cache på tværs af hostens page cache.

![Parallel Agent RL Rollout Architecture with gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Hvorfor enkeltfils `ext4lite`-volumener ændrer økonomien i RL-nulstillinger

Fordi `gvx`'s `ext4lite`-filsystem gemmer et helt JBD2-journaliseret `ext4`-volumen (herunder Dockers `overlayfs`-lagmapper, `trusted.overlay.*` extended attributes, whiteout-enhedsnoder og image-metadata) i én almindelig host-fil, bliver livscyklusstyring af episoder til en enkelt filoperation:

1. **100-millisekunders `env.reset()` via `cp --reflink=always`**:
   - Man bygger en `golden-docker.ext4`-fil én gang indeholdende forudhentede basis-images (`python:3.11`, `postgres:16`, `redis:7` eller opgavespecifikke `SWE-bench`-basis-images).
   - Ved starten af hver RL-episode opretter `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (på XFS, Btrfs, ZFS eller macOS APFS) en uafhængig Copy-on-Write-klon på under 100 millisekunder uden at kopiere underliggende diskblokke.
   - Kun de 4 KiB-blokke, der ændres i den specifikke episode, forbruger yderligere diskplads, og `size=` begrænser volumenvækst pr. episode, så et løbsk build ikke kan fylde workerens disk.
2. **Nedrivning uden rester (`env.close()`)**:
   - Afslutning af `rungvx`-processen (`sb.Close()` i Go) og sletning af `ep-0042.ext4` frigør 100% af episodens processer, netværks-sockets, mounts og lagerplads på ~10 millisekunder. Intet bliver nogensinde mounted i host-kernens mount-tabel eller registreret i host cgroups.

---

## Trin-for-trin-arbejdsgang: Golden `.ext4`-snapshot og hurtig episodenulstilling

Du kan installere `rungvx` på hver rollout-worker-node enten ved at downloade den SLSA-attesterede præbyggede binære fil fra [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` og verificere `rungvx-${VERSION}-linux-amd64.tar.gz` med `--bundle "rungvx-${VERSION}.sigstore.json"`) eller ved at køre `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Trin 1: Opret det gyldne `docker:dind`-volumen én gang

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Start en seed docker:dind-instans understøttet af golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Forudfyld basis-images og build cache i golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Stop seed-instansen kontrolleret, så ext4lite tømmer og komprimerer imaget
kill -INT $SEED_PID
wait $SEED_PID
```

### Trin 2: Start parallelle RL-episoder på 100 millisekunder

Hver parallel rollout-worker kloner `golden-docker.ext4` via reflink og booter en isoleret `docker:dind`-instans med alle images allerede til stede i `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Øjeblikkelig Copy-on-Write-klon (~100 ms på XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Start isoleret uprivilegeret episode med 4 GiB RAM, 2 CPU'er, PID/disk-grænser og LAN-isolering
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

# I rollout-workeren er images umiddelbart tilgængelige uden netværksoverførsel
docker images

# Nedrivning af episode efter beregning af reward (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Ud over diskkloner: Varme checkpoints, CoW Volume Overlays og Egress Control

Nyere `gvx`-udgivelser tilføjer tre primitiver skræddersyet til evalueringsflåder med høj tæthed:

- **Varme processnapshots (`rungvx checkpoint` / `rungvx restore`)**: Forudåbn `-checkpoint-dir` og en kontrol-socket (`-S`) for at tage et snapshot af en kørende sandkasses hukommelse, procestræ, mounts og netværkstilstand i en bundle og genoptage den i en ny nedlåst proces, hvorved kold opstart undgås for forvarmede evalueringsmiljøer.
- **Copy-on-Write Volume Overlays (`--mount type=overlay`) og flygtige volumener**: For delte skrivebeskyttede benchmark-repos, datasæt eller pakke-caches (selv på filsystemer uden reflink-understøttelse) kan hundredvis af workers dele ét `LOCK_SH`-skrivebeskyttet basis-`.ext4`-volumen under en flygtig `tmpfs`- eller persistent upper branch (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Behold selve `/var/lib/docker` på et direkte reflinket `ext4lite`-volumen, så Dockers indre `overlayfs`-driver har et ikke-overlay upper filesystem. Brug `--mount type=volume,ephemeral,size=4g,dst=/scratch` til automatisk rensede afgrænsede scratch-diske.
- **Live kontrol (`gvx-ctrl/2`) og Host NAT Firewalls**: Tilknyt `-S` for at køre `rungvx exec`, `cp`, `stats` og live `update`, og håndhæv allowlists pr. episode uden for guesten med `--nat-policy-file` (samt `-isolate-lan` og `--net-tx-bps`/`--net-rx-bps`-båndbreddegrænser).

---

## Programmatisk rollout-pool ved hjælp af `z.gfire.dev/gvx/pkg/gvx` Go SDK

Hvis din RL-miljøserver eller evalueringsharness er skrevet i Go (eller kalder en Go rollout-daemon over gRPC), kan du administrere parallelle containerepisoder direkte via `z.gfire.dev/gvx/pkg/gvx`. Bemærk afvejningen vedrørende host lockdown: `gvx.New` anvender som standard en irreversibel procesomfattende host lockdown, så **for streng tre-rings host-indkapsling pr. episode bør man starte én `rungvx`-underproces pr. episode**; når man kører flere episoder i én langlivet Go worker-proces, deles en enkelt `LayerCache` (`v0.25+` persistent `.erofs.id`-verifikationscaching), og `DisableHostLockdown: true` sættes:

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

	// 1. Reflink-klon det gyldne ext4lite-volumen
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Anvend wall-clock timeout pr. episode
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
		// Påkrævet ved kørsel af flere episoder i én host-proces
		// (for fuld tre-rings host lockdown pr. episode, start rungvx pr. episode).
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
				SizeBytes: 10 << 30, // 10 GiB vækstgrænse
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB grænse
			CPUMillis:   2000,    // 2.0 CPU'er
			PidsLimit:   512,     // 512 guest tasks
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

## Sammenligning af Agent RL sandbox-runtimes

| Målepunkt / Krav                                         | Delt Host `dockerd`               | Privilegeret `docker:dind` | Firecracker / KVM MicroVM      | Standard `gVisor` (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :------------------------------------------------------- | :-------------------------------- | :------------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Host `root` eller `--privileged` påkrævet**            | Ja (`docker.sock` = root)         | Ja (`--privileged`)        | Kræver `/dev/kvm` + `TAP`-setup | Ja (eller `userns` + `mount`)     | **Nej (enkelt uprivilegeret proces)**                      |
| **Virker i uprivilegerede K8s Pods / eksisterende `runsc`** | Nej                            | Nej                        | Nej (ingen `/dev/kvm`)         | Fejler (`EBUSY` på nestet seccomp) | **Ja (automatisk futex loop fallback)**                    |
| **Understøtter indre `docker build` og `docker compose`** | Deler host-daemon                | Ja                         | Ja                             | Fejler uden host DinD-tuning      | **Ja (`overlayfs` på `ext4lite`)**                         |
| **Netværksisolering pr. episode**                        | Delt `docker0` / `xtables`-lås    | Separat namespace          | Separat VM NIC                 | Separat netns                     | **Isoleret `netstack` + host NAT policy**                  |
| **Latens ved varm episodenulstilling (`env.reset()`)**   | 5s til 30s (container/vol prune)  | 10s til 60s (kold daemon)  | ~150 ms (VM-snapshot)          | 5s til 20s                        | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Krydsplatform lokal udvikling (Windows / macOS / Linux)** | Kræver Linux VM                | Kræver Linux VM            | Kun Linux KVM                  | Kun Linux                         | **Native på Windows, macOS, Linux og Android**             |

---

## Videre læsning i denne serie

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Komplet arkitektonisk gennemgang af `gvx` på tværs af Windows (`whpx`, `systrap`), macOS (`hvf`) og Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Hurtig 3-trins bootstrap- og fejlfindingsguide, når `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` og `/dev/fuse` er blokeret.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Dybdegående analyse af, hvorfor `docker.io` og nestet `runsc` fejler inde i `gVisor` (`runsc`), og hvordan `gvx` falder tilbage til `_RUN_SYSCALL_LOOP` futex loop ved `EBUSY`.
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (dette indlæg)
