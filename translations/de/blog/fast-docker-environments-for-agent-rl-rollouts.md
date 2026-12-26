---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Schnelle, isolierte Docker-Umgebungen für AI-Agent-RL-Rollouts mit gvx
description: Wie sich hunderte parallele, stark isolierte und unprivilegierte Docker- und Kubernetes-Umgebungen für SWE-bench- sowie Coding-Agent-Reinforcement-Learning-Rollouts sicher mit Copy-on-Write-ext4lite-Volume-Resets in 100 Millisekunden betreiben lassen.
language: de
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Der Sicherheits- und Infrastrukturengpass bei Coding-Agent-RL-Rollouts

Das Training und die Evaluation von Software-Engineering-Agenten anhand von Benchmarks und Reinforcement-Learning-(RL-)Frameworks wie **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** und **OpenHands** erfordern die gleichzeitige Ausführung von tausenden Rollouts **nicht vertrauenswürdigen, von LLMs generierten Codes**. Bei realen Software-Engineering-Aufgaben bearbeitet ein Agent nicht bloß Textdateien: Er führt `docker build` aus, startet Datenbanken und Microservices über `docker compose`, führt Integration-Test-Suites aus und inspiziert Container-Logs.

Im Rollout-Maßstab (128 bis 1.024 gleichzeitige Episodes pro Cluster) stößt die bestehende Container-Infrastruktur auf vier systemische Sicherheits- und Performance-Engpässe:

1. **Host-`dockerd`-Lock-Contention und State-Leakage**: Werden hunderte gleichzeitige RL-Worker auf einen einzigen Host-`/var/run/docker.sock` ausgerichtet, erhält jeder Agent root-äquivalenten Zugriff auf den Host-Daemon; zudem wird die Extraktion von Image-Layern serialisiert, `docker0`-Subnetz-Zuweisungen werden erschöpft, im Host-`iptables` werden `Another app is currently holding the xtables lock`-Fehler ausgelöst und verwaiste Container bleiben über Episodes hinweg bestehen.
2. **Container-Escape-Risiko bei privilegiertem DinD**: Der Betrieb standardmäßiger `docker:dind`-Container erfordert `--privileged` (`CAP_SYS_ADMIN`), wodurch rohe Host-Block-Devices, cgroup-Release-Agents und Kernel-Module nicht vertrauenswürdigen RL-Rollouts ausgesetzt werden.
3. **Einschränkungen bei der Hardware-Virtualisierung (`/dev/kvm`)**: MicroVM-Runtimes (`Firecracker`, `QEMU`, `Kata Containers`) isolieren innere Kernel sauber, erfordern jedoch `/dev/kvm`. Standardmäßige Kubernetes-Pods ohne Nested Virtualization, Bare-Metal-Cloud-Instanzen mit deaktiviertem KVM sowie bestehende `gVisor`-(`runsc`-)Sandboxes können keine KVM-MicroVMs starten.
4. **Hohe Latenz beim Episode-Reset (`env.reset()`)**: Das Starten einer frischen `docker:dind`-Umgebung sowie das Herunterladen oder Entpacken von Basis-Images für jede RL-Episode dauert 10 bis 60 Sekunden, wodurch GPU-Training-Worker ungenutzt bleiben, während sie auf Environment-Resets warten.

**[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`-CLI, in `v0.23` von `rungv` umbenannt, sowie das Go-SDK `z.gfire.dev/gvx/pkg/gvx`) stellt eine **sichere, aufwandsarme und token-effiziente Rollout-Runtime** bereit, die alle vier Engpässe beseitigt. Jede Rollout-Umgebung läuft als **ein einziger unprivilegierter, selbstabgeriegelter User-Space-Prozess** (isoliert durch Googles gVisor-`Sentry`-Kernel, `pkg/hostlockdown` und einen In-Memory-`netstack`), dessen gesamter `/var/lib/docker`-Zustand in **einer einzigen Copy-on-Write-`.ext4`-Datei (`ext4lite`)** liegt.

> **Aufwandsarme, token-effiziente Ausführung für Agenten**: Wenn `docker build` oder `docker compose` innerhalb jeder Episode unmittelbar funktioniert (oder vom Agenten in einem einzigen Turn mit drei Befehlen über `rungvx` per Bootstrap eingerichtet werden kann), verschwenden RL-Rollouts weder Context-Window-Tokens noch Schrittbudgets auf die Fehlerbehebung von `service docker start`-`ulimit`-Fehlschlägen, `iptables-nft`-Fehlern oder `runc`-`pivot_root`-Ablehnungen. Jedes Token in der Trajektorie fließt in die Lösung der eigentlichen Software-Engineering-Aufgabe.
>
> **Zero-Privilege-Sicherheit für nicht vertrauenswürdige Agent-Rollouts**: Jede `gvx`-Episode riegelt ihren eigenen Host-OS-Prozess ab, bevor Guest-Code ausgeführt wird (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF-`seccomp` unter Linux, Seatbelt `deny default` unter macOS, Untrusted/Restricted Token + Job Object unter Windows). Selbst wenn ein RL-Agent innerhalb seiner Episode `docker run --privileged` oder destruktive `rm -rf /`-Befehle ausführt, bleiben diese Operationen strikt auf den User-Space-`Sentry`-Kernel und die ephemere `.ext4`-Volume-Datei dieser Episode beschränkt.

---

## Rollout-Architektur: Parallele unprivilegierte Instanzen + Reflink-Snapshots

In `gvx` ist jeder Rollout-Worker ein gewöhnlicher unprivilegierter OS-Prozess mit einem eigenen gVisor-`Sentry`-Kernel, einem eigenen User-Space-`netstack` (`10.0.2.15/24`) und einem eigenen `ext4lite`-Block-Volume (`ep-N.ext4`), während ein schreibgeschützter, inhaltsadressierbarer `erofs`-OCI-Image-Cache über den Host-Page-Cache gemeinsam genutzt wird.

![Parallele Agent-RL-Rollout-Architektur mit gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Warum Single-File-`ext4lite`-Volumes die RL-Reset-Ökonomie verändern

Da das `ext4lite`-Dateisystem von `gvx` ein vollständiges JBD2-journaled `ext4`-Volume (einschließlich Dockers `overlayfs`-Layer-Verzeichnissen, erweiterten Attributen `trusted.overlay.*`, Whiteout-Device-Nodes und Image-Metadaten) in einer einzigen regulären Host-Datei speichert, reduziert sich die Verwaltung des Episode-Lebenszyklus auf eine einzelne Dateioperation:

1. **100-Millisekunden-`env.reset()` über `cp --reflink=always`**:
   - Sie erstellen einmalig eine `golden-docker.ext4`-Datei mit vorab heruntergeladenen Basis-Images (`python:3.11`, `postgres:16`, `redis:7` oder aufgabenspezifischen `SWE-bench`-Basis-Images).
   - Zu Beginn jeder RL-Episode erzeugt `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (auf XFS, Btrfs, ZFS oder macOS APFS) einen unabhängigen Copy-on-Write-Klon in unter 100 Millisekunden, ohne die zugrunde liegenden Disk-Blöcke zu kopieren.
   - Ausschließlich die 4-KiB-Blöcke, die während dieser spezifischen Episode verändert werden, belegen zusätzlichen Speicherplatz, und `size=` begrenzt das Volume-Wachstum pro Episode, sodass ein aus dem Ruder laufender Build nicht die Worker-Festplatte füllen kann.
2. **Rückstandsloses Teardown (`env.close()`)**:
   - Das Beenden des `rungvx`-Prozesses (`sb.Close()` in Go) und das Löschen von `ep-0042.ext4` geben 100 % der Prozesse, Netzwerk-Sockets, Mounts und des Speicherplatzes der Episode in ~10 Millisekunden frei. Es wird zu keinem Zeitpunkt etwas in der Mount-Tabelle des Host-Kernels gemountet oder in Host-cgroups registriert.

---

## Schritt-für-Schritt-Workflow: Golden-`.ext4`-Snapshot und schneller Episode-Reset

Sie können `rungvx` auf jedem Rollout-Worker-Node entweder installieren, indem Sie das SLSA-attestierte vorkompilierte Binary aus den [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) herunterladen (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` und `rungvx-${VERSION}-linux-amd64.tar.gz` mit `--bundle "rungvx-${VERSION}.sigstore.json"` verifizieren), oder indem Sie `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`) ausführen.

### Schritt 1: Das Golden-`docker:dind`-Volume einmalig erstellen

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Eine Seed-docker:dind-Instanz starten, die durch golden-docker.ext4 gestützt wird
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Basis-Images und Build-Cache innerhalb von golden-docker.ext4 vorab befüllen
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Die Seed-Instanz ordnungsgemäß beenden, damit ext4lite das Image flusht und kompaktiert
kill -INT $SEED_PID
wait $SEED_PID
```

### Schritt 2: Parallele RL-Episodes in 100 Millisekunden starten

Jeder parallele Rollout-Worker klont `golden-docker.ext4` per Reflink und startet eine isolierte `docker:dind`-Instanz, in der alle Images bereits in `/var/lib/docker` vorhanden sind:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Sofortiger Copy-on-Write-Klon (~100 ms auf XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Isolierte unprivilegierte Episode mit 4 GiB RAM, 2 CPUs, PID-/Disk-Limits und LAN-Isolation starten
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

# Innerhalb des Rollout-Workers stehen Images sofort ohne Netzwerk-Pull zur Verfügung
docker images

# Teardown der Episode nach der Reward-Berechnung (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Über Disk-Klone hinaus: Warm-Checkpoints, CoW-Volume-Overlays und Egress-Kontrolle

Aktuelle `gvx`-Releases ergänzen drei Primitiven, die auf hochdichte Evaluationsflotten zugeschnitten sind:

- **Warme Prozess-Snapshots (`rungvx checkpoint` / `rungvx restore`)**: Öffnen Sie `-checkpoint-dir` und einen Control-Socket (`-S`) vorab, um Speicher, Prozessbaum, Mounts und Netzwerkzustand einer laufenden Sandbox in einem Bundle als Snapshot zu sichern und sie in einem neuen, abgeriegelten Prozess fortzusetzen, wodurch ein Kaltstart für vorgewärmte Evaluationsumgebungen vermieden wird.
- **Copy-on-Write-Volume-Overlays (`--mount type=overlay`) und ephemere Volumes**: Für gemeinsam genutzte, schreibgeschützte Benchmark-Repositories, Datensätze oder Package-Caches (selbst auf Dateisystemen ohne Reflink-Unterstützung) können hunderte Worker ein einziges schreibgeschütztes `LOCK_SH`-Basis-`.ext4`-Volume unter einem ephemeren `tmpfs` oder einem persistenten Upper-Branch teilen (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Belassen Sie `/var/lib/docker` selbst auf einem direkt per Reflink geklonten `ext4lite`-Volume, damit Dockers innerer `overlayfs`-Treiber über ein Upper-Dateisystem verfügt, das kein Overlay ist. Nutzen Sie `--mount type=volume,ephemeral,size=4g,dst=/scratch` für automatisch bereinigte, begrenzte Scratch-Disks.
- **Live-Kontrolle (`gvx-ctrl/2`) und Host-NAT-Firewalls**: Binden Sie `-S` an, um `rungvx exec`, `cp`, `stats` und Live-`update` auszuführen, und setzen Sie episodenbezogene Allowlists außerhalb des Guests mit `--nat-policy-file` durch (zuzüglich `-isolate-lan` sowie `--net-tx-bps`/`--net-rx-bps`-Bandbreitenbegrenzungen).

---

## Programmatischer Rollout-Pool mit dem Go-SDK `z.gfire.dev/gvx/pkg/gvx`

Wenn Ihr RL-Environment-Server oder Ihr Evaluations-Harness in Go geschrieben ist (oder einen Go-Rollout-Daemon über gRPC aufruft), können Sie parallele Container-Episodes direkt über `z.gfire.dev/gvx/pkg/gvx` verwalten. Beachten Sie den Kompromiss beim Host-Lockdown: `gvx.New` wendet standardmäßig einen irreversiblen prozessweiten Host-Lockdown an, sodass Sie **für eine strikte dreiringige Host-Abschottung pro Episode einen eigenen `rungvx`-Subprozess pro Episode starten sollten**; wenn mehrere Episodes innerhalb eines einzigen langlebigen Go-Worker-Prozesses ausgeführt werden, teilen Sie einen einzigen `LayerCache` (`v0.25+` persistentes `.erofs.id`-Verifizierungs-Caching) und setzen `DisableHostLockdown: true`:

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

	// 1. Das Golden-ext4lite-Volume per Reflink klonen
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Ein episodenbezogenes Wall-Clock-Timeout anwenden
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
		// Erforderlich, wenn mehrere Episodes in einem Host-Prozess laufen
		// (für einen vollständigen dreiringigen Host-Lockdown pro Episode rungvx pro Episode starten).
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
				SizeBytes: 10 << 30, // 10 GiB Wachstumslimit
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB Limit
			CPUMillis:   2000,    // 2,0 CPUs
			PidsLimit:   512,     // 512 Guest-Tasks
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

## Vergleich von Agent-RL-Sandbox-Runtimes

| Kennzahl / Anforderung                                                   | Gemeinsam genutzter Host-`dockerd`  | Privilegiertes `docker:dind` | Firecracker- / KVM-MicroVM           | Standard-`gVisor` (`runsc`)            | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :----------------------------------------------------------------------- | :---------------------------------- | :--------------------------- | :----------------------------------- | :------------------------------------- | :--------------------------------------------------------- |
| **Host-`root` oder `--privileged` erforderlich**                         | Ja (`docker.sock` = root)           | Ja (`--privileged`)          | Benötigt `/dev/kvm` + `TAP`-Setup    | Ja (oder `userns` + `mount`)           | **Nein (einzelner unprivilegierter Prozess)**              |
| **Funktioniert in unprivilegierten K8s-Pods / bestehendem `runsc`**      | Nein                                | Nein                         | Nein (kein `/dev/kvm`)               | Schlägt fehl (`EBUSY` bei nested seccomp) | **Ja (automatischer Futex-Loop-Fallback)**                 |
| **Unterstützt inneres `docker build` & `docker compose`**                | Teilt Host-Daemon                   | Ja                           | Ja                                   | Schlägt ohne Host-DinD-Tuning fehl     | **Ja (`overlayfs` auf `ext4lite`)**                        |
| **Netzwerkisolation pro Episode**                                        | Gemeinsamer `docker0`-/`xtables`-Lock | Separater Namespace          | Separate VM-NIC                      | Separater netns                        | **Isolierter `netstack` + Host-NAT-Policy**                |
| **Latenz beim warmen Episode-Reset (`env.reset()`)**                     | 5s bis 30s (Container-/Vol-Prune)   | 10s bis 60s (kalter Daemon)  | ~150 ms (VM-Snapshot)                | 5s bis 20s                             | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Plattformübergreifende lokale Entwicklung (Windows / macOS / Linux)**  | Erfordert Linux-VM                  | Erfordert Linux-VM           | Nur Linux-KVM                        | Nur Linux                              | **Nativ unter Windows, macOS, Linux und Android**          |

---

## Weiterführende Artikel dieser Reihe

1. **[gvx: Linux-Container, Docker und Kubernetes in einem einzigen unprivilegierten Prozess ausführen](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Vollständige Architekturübersicht von `gvx` unter Windows (`whpx`, `systrap`), macOS (`hvf`) und Linux (`systrap`).
2. **[Docker, docker build und docker compose ohne Root oder User Namespaces ausführen](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Schneller 3-Schritte-Bootstrap- und Troubleshooting-Leitfaden, wenn `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` und `/dev/fuse` blockiert sind.
3. **[Docker-in-Docker innerhalb von gVisor und verschachtelten Sandboxes mit gvx ausführen](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Tiefgehende Analyse, weshalb `docker.io` und verschachteltes `runsc` innerhalb von `gVisor` (`runsc`) fehlschlagen und wie `gvx` bei `EBUSY` auf den `_RUN_SYSCALL_LOOP`-Futex-Loop zurückfällt.
4. **[Schnelle, isolierte Docker-Umgebungen für AI-Agent-RL-Rollouts mit gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (dieser Beitrag)
