---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Snabba isolerade Docker-miljöer för AI-agenters RL-rollouts med gvx
description: Hur man säkert kör hundratals parallella, starkt isolerade ej privilegierade Docker- och Kubernetes-miljöer för SWE-bench och förstärkningsinlärningsrollouts för kodningsagenter, med återställning av copy-on-write ext4lite-volymer på 100 millisekunder.
language: sv
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Flaskhalsen för säkerhet och infrastruktur i RL-rollouts för kodagenter

Träning och utvärdering av mjukvaruutvecklingsagenter över benchmarks och ramverk för förstärkningsinlärning (reinforcement learning, RL) såsom **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** och **OpenHands** kräver exekvering av tusentals samtidiga rollouts av **ej betrodd, LLM-genererad kod**. I verkliga mjukvaruutvecklingsuppgifter redigerar en agent inte enbart textfiler: den kör `docker build`, startar databaser och mikrotjänster via `docker compose`, exekverar integrationstestsviter och inspekterar containerloggar.

Vid rollout-skala (128 till 1 024 samtidiga episoder per kluster) träffar befintlig containerinfrastruktur fyra systemiska säkerhets- och prestandaflaskhalsar:

1. **Låsning (lock contention) och tillståndsläckage för värddatorns `dockerd`**: Om hundratals samtidiga RL-arbetare riktas mot en enda `/var/run/docker.sock` på värden ger varje agent root-motsvarande åtkomst till värddaemonen, serialiserar extrahering av image-lager, uttömmer `docker0`-subnätsallokeringar, utlöser felmeddelandet `Another app is currently holding the xtables lock` i värdens `iptables` och läcker föräldralösa containrar mellan episoder.
2. **Privilegierad DinD-containerflykt**: Att köra standardcontainrar för `docker:dind` kräver `--privileged` (`CAP_SYS_ADMIN`), vilket exponerar råa blockenheter på värden, cgroup release agents och kärnmoduler för ej betrodda RL-rollouts.
3. **Begränsningar för hårdvarubaserad virtualisering (`/dev/kvm`)**: MicroVM-runtimes (`Firecracker`, `QEMU`, `Kata Containers`) isolerar inre kärnor på ett rent sätt, men de kräver `/dev/kvm`. Vanliga Kubernetes-pods utan nästlad virtualisering, bare metal-molninstanser där KVM är inaktiverat och befintliga `gVisor` (`runsc`)-sandboxar kan inte starta KVM-microVM:ar.
4. **Långsam episodåterställning (`env.reset()`)**: Att starta en ny `docker:dind`-miljö och hämta eller packa upp basimages för varje RL-episod tar 10 till 60 sekunder, vilket lämnar GPU-träningsarbetare overksamma medan de väntar på miljöåterställningar.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, omdöpt från `rungv` i `v0.23`, och `z.gfire.dev/gvx/pkg/gvx` Go SDK) tillhandahåller en **säker, lågansträngande och tokeneffektiv rollout-runtime** som löser alla fyra flaskhalsarna. Varje rollout-miljö körs som **en enda oprivilegierad, självlåst process i användarutrymmet** (isolerad av Googles gVisor `Sentry`-kärna, `pkg/hostlockdown` och ett `netstack` i minnet), vars hela `/var/lib/docker`-tillstånd finns inuti **en enda copy-on-write-fil av typen `.ext4` (`ext4lite`)**.

> **Lågansträngande, tokeneffektiv exekvering för agenter**: När `docker build` eller `docker compose` fungerar direkt i varje episod (eller kan bootstrapas av agenten i en enda 3-kommandoturn via `rungvx`) slösar RL-rollouts inte kontextfönstertokens eller stegbudgetar på felsökning av `service docker start`-fel med `ulimit`, `iptables-nft`-fel eller `runc` `pivot_root`-avvisningar. Varje token i trajektorian går till att lösa den faktiska mjukvaruutvecklingsuppgiften.
>
> **Nollprivilegiesäkerhet för ej betrodda agentrollouts**: Varje `gvx`-episod låser ned sin egen värd-OS-process innan gästkod körs (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` på Linux, Seatbelt `deny default` på macOS, Untrusted/Restricted Token + Job Object på Windows). Även om en RL-agent kör `docker run --privileged` eller destruktiva `rm -rf /`-kommandon inom sin episod, förblir dessa operationer strikt begränsade till den episodens `Sentry`-kärna i användarutrymmet och dess tillfälliga `.ext4`-volymfil.

---

## Rollout-arkitektur: Parallella oprivilegierade instanser + reflink-snapshots

I `gvx` är varje rollout-arbetare en vanlig oprivilegierad OS-process med sin egen gVisor `Sentry`-kärna, sitt eget `netstack` i användarutrymmet (`10.0.2.15/24`) och sin egen `ext4lite`-blockvolym (`ep-N.ext4`), medan den delar en skrivskyddad, innehållsadresserbar `erofs`-OCI-imagecache över värdens sidcache.

![Parallell RL-rolloutarkitektur för agenter med gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Varför enfilsvolymer i `ext4lite` förändrar RL-återställningsekonomin

Eftersom `ext4lite`-filsystemet lagrar en hel JBD2-journalförd `ext4`-volym (inklusive Dockers `overlayfs`-lagerkataloger, `trusted.overlay.*`-utökade attribut, whiteout-enhetsnoder och imagemetadata) inuti en enda vanlig värdfil, blir hanteringen av episodens livscykel en enda filoperation:

1. **100 millisekunders `env.reset()` via `cp --reflink=always`**:
   - Du bygger en gång en fil `golden-docker.ext4` som innehåller förhämtade basimages (`python:3.11`, `postgres:16`, `redis:7` eller uppgiftsspecifika `SWE-bench`-basimages).
   - I början av varje RL-episod skapar `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (på XFS, Btrfs, ZFS eller macOS APFS) en oberoende Copy-on-Write-klon på under 100 millisekunder utan att kopiera underliggande diskblock.
   - Endast de 4 KiB-block som ändras under just den episoden förbrukar ytterligare diskutrymme, och `size=` begränsar volymtillväxten per episod så att en okontrollerad build inte kan fylla arbetardiskens utrymme.
2. **Nollrestsnedmontering (`env.close()`)**:
   - Att avsluta `rungvx`-processen (`sb.Close()` i Go) och ta bort `ep-0042.ext4` återtar 100 procent av episodens processer, nätverkssocketar, monteringar och lagring på ungefär 10 millisekunder. Ingenting monteras någonsin i värdkärnans monteringstabell eller registreras i värdens cgroups.

---

## Steg-för-steg-arbetsflöde: Golden `.ext4`-snapshot och snabb episodåterställning

Du kan installera `rungvx` på varje rollout-arbetarnod antingen genom att ladda ner den SLSA-attesterade förkompilerade binären från [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` och verifiera `rungvx-${VERSION}-linux-amd64.tar.gz` med `--bundle "rungvx-${VERSION}.sigstore.json"`) eller genom att köra `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Steg 1: Skapa golden `docker:dind`-volymen en gång

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Starta en seed-instans av docker:dind med golden-docker.ext4 som lagring
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Förladda basimages och build-cache inuti golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Stoppa seed-instansen på ett kontrollerat sätt så att ext4lite spolar och komprimerar imagen
kill -INT $SEED_PID
wait $SEED_PID
```

### Steg 2: Starta parallella RL-episoder på 100 millisekunder

Varje parallell rollout-arbetare klonar `golden-docker.ext4` via reflink och startar en isolerad `docker:dind`-instans med alla images redan närvarande i `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Omedelbar Copy-on-Write-klon (~100 ms på XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Starta en isolerad oprivilegierad episod med 4 GiB RAM, 2 CPU:er, PID- och diskbegränsningar samt LAN-isolering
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

# Inuti rollout-arbetaren är images omedelbart tillgängliga utan hämtning över nätverket
docker images

# Nedmontering av episoden efter beräkning av belöningen (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Bortom diskkloner: Varma checkpoints, CoW-volymöverlägg och egress-kontroll

Senaste `gvx`-versionerna lägger till tre primitiver anpassade för utvärderingsflottor med hög densitet:

- **Varma processnapshots (`rungvx checkpoint` / `rungvx restore`)**: Öppna i förväg `-checkpoint-dir` och en kontrollsocket (`-S`) för att snapshotta en levande sandboxs minne, processträd, monteringar och nätverkstillstånd till ett paket och återuppta det i en ny låst process, vilket undviker kall start för förvärmda utvärderingsmiljöer.
- **Copy-on-Write-volymöverlägg (`--mount type=overlay`) och tillfälliga volymer**: För delade skrivskyddade benchmark-repon, dataset eller paketcache (även på filsystem utan reflink-stöd) kan hundratals arbetare dela en enda skrivskyddad basvolym `.ext4` med `LOCK_SH` under en tillfällig `tmpfs` eller en beständig övre gren (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Behåll `/var/lib/docker` självt på en direkt reflinkad `ext4lite`-volym så att Dockers interna `overlayfs`-drivrutin får ett övre filsystem som inte är ett overlay. Använd `--mount type=volume,ephemeral,size=4g,dst=/scratch` för automatiskt rensade, avgränsade scratch-diskar.
- **Live-kontroll (`gvx-ctrl/2`) och NAT-brandväggar på värden**: Bifoga `-S` för att köra `rungvx exec`, `cp`, `stats` och live-`update`, och tillämpa tillåtelselistor per episod utanför gästen med `--nat-policy-file` (tillsammans med `-isolate-lan` och bandbreddsbegränsningarna `--net-tx-bps`/`--net-rx-bps`).

---

## Programmatisk rollout-pool med Go SDK:t `z.gfire.dev/gvx/pkg/gvx`

Om din RL-miljöserver eller utvärderingsharness är skriven i Go (eller anropar en Go-rollout-daemon via gRPC) kan du hantera parallella containerepisoder direkt via `z.gfire.dev/gvx/pkg/gvx`. Observera avvägningen kring värdlåsning: `gvx.New` tillämpar en oåterkallelig låsning av hela processen på värden som standard, så **för strikt tre-ringars värdinneslutning per episod ska du starta en `rungvx`-underprocess per episod**. När flera episoder körs inuti en och samma långlivade Go-arbetarprocess ska du dela en enda `LayerCache` (`v0.25+` med persistent cachning av verifiering av `.erofs.id`) och sätta `DisableHostLockdown: true`:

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

	// 1. Reflink-klona den golden ext4lite-volymen
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Tillämpa en tidsgräns i verklig tid per episod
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
		// Krävs när flera episoder körs i en och samma värdprocess
		// (för fullständig tre-ringars värdlåsning per episod, starta en rungvx per episod).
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
				SizeBytes: 10 << 30, // 10 GiB tillväxtgräns
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB gräns
			CPUMillis:   2000,    // 2,0 CPU:er
			PidsLimit:   512,     // 512 gästuppgifter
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

## Jämförelse av sandbox-runtimes för RL-agenter

| Mått / krav                                               | Delad värd-`dockerd`              | Privilegierad `docker:dind` | Firecracker / KVM MicroVM      | Standard `gVisor` (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :-------------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Host `root` eller `--privileged` krävs**                | Ja (`docker.sock` = root)         | Ja (`--privileged`)         | Kräver `/dev/kvm` + `TAP`-konfiguration | Ja (eller `userns` + `mount`) | **Nej (en enda oprivilegierad process)**                   |
| **Fungerar i oprivilegierade K8s-pods / befintlig `runsc`** | Nej                             | Nej                         | Nej (ingen `/dev/kvm`)         | Misslyckas (`EBUSY` vid nästlad seccomp) | **Ja (automatisk futex-loop-reserv)**                      |
| **Stöder inre `docker build` och `docker compose`**       | Delar värddaemonen                | Ja                          | Ja                             | Misslyckas utan värd-DinD-justering | **Ja (`overlayfs` på `ext4lite`)**                        |
| **Nätverksisolering per episod**                          | Delat `docker0` / `xtables`-lås   | Separat namnrymd            | Separat VM-NIC                 | Separat netns                     | **Isolerat `netstack` + värd-NAT-policy**                  |
| **Fördröjning vid varm episodåterställning (`env.reset()`)** | 5 s till 30 s (rensning av container/volym) | 10 s till 60 s (kall daemon) | ~150 ms (VM-snapshot)  | 5 s till 20 s                     | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Plattformsoberoende lokal utveckling (Windows / macOS / Linux)** | Kräver Linux-VM            | Kräver Linux-VM             | Endast Linux KVM               | Endast Linux                      | **Native på Windows, macOS, Linux och Android**            |

---

## Vidare läsning i denna serie

1. **[gvx: Kör Linux-containrar, Docker och Kubernetes i en enda oprivilegierad process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Fullständig arkitekturgenomgång av `gvx` över Windows (`whpx`, `systrap`), macOS (`hvf`) och Linux (`systrap`).
2. **[Kör Docker, docker build och docker compose utan root eller användarnamnrymder](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Snabb startguide i 3 steg och felsökningsguide för när `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` och `/dev/fuse` är blockerade.
3. **[Kör Docker-in-Docker inuti gVisor och nästlade sandboxar med gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Djupgående genomgång av varför `docker.io` och nästlad `runsc` misslyckas inuti `gVisor` (`runsc`) och hur `gvx` faller tillbaka till `_RUN_SYSCALL_LOOP`-futex-loopen vid `EBUSY`.
4. **[Snabba isolerade Docker-miljöer för RL-rollouts med AI-agenter med gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (detta inlägg)
