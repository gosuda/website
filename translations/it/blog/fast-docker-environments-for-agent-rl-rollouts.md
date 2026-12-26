---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Ambienti Docker isolati e rapidi per i rollout di RL degli agenti AI con gvx
description: Come eseguire in modo sicuro centinaia di ambienti Docker e Kubernetes paralleli, fortemente isolati e senza privilegi, destinati a SWE-bench e ai rollout di apprendimento per rinforzo di agenti di codifica, con ripristini dei volumi ext4lite a copia-su-scrittura in 100 millisecondi.
language: it
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## La strozzatura di sicurezza e infrastruttura nei rollout RL degli agenti di coding

L'addestramento e la valutazione di agenti di ingegneria del software su benchmark e framework di reinforcement learning (RL) come **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** e **OpenHands** richiedono l'esecuzione di migliaia di rollout concorrenti di **codice non attendibile generato da LLM**. Nelle attività reali di ingegneria del software, un agente non si limita a modificare file di testo: esegue `docker build`, avvia database e microservizi tramite `docker compose`, esegue suite di test di integrazione e ispeziona i log dei container.

Su scala di rollout (da 128 a 1.024 episodi concorrenti per cluster), l'infrastruttura di container esistente incontra quattro colli di bottiglia sistemici in termini di sicurezza e prestazioni:

1. **Contesa di lock su `dockerd` dell'host e fuga di stato**: far puntare centinaia di worker RL concorrenti a un singolo `/var/run/docker.sock` dell'host concede a ogni agente un accesso equivalente a root sul daemon dell'host, serializza l'estrazione dei layer delle immagini, esaurisce le allocazioni di sottorete di `docker0`, provoca gli errori `Another app is currently holding the xtables lock` in `iptables` dell'host e lascia container orfani tra un episodio e l'altro.
2. **Rischio di escape dai container DinD privilegiati**: l'esecuzione di container `docker:dind` standard richiede `--privileged` (`CAP_SYS_ADMIN`), che espone ai rollout RL non attendibili i dispositivi a blocchi grezzi dell'host, i release agent di cgroup e i moduli del kernel.
3. **Vincoli della virtualizzazione hardware (`/dev/kvm`)**: i runtime MicroVM (`Firecracker`, `QEMU`, `Kata Containers`) isolano in modo pulito i kernel interni, ma richiedono `/dev/kvm`. I pod Kubernetes standard senza virtualizzazione annidata, le istanze cloud bare-metal in cui KVM è disabilitato e le sandbox `gVisor` (`runsc`) esistenti non possono avviare microVM KVM.
4. **Latenza lenta del reset degli episodi (`env.reset()`)**: avviare un nuovo ambiente `docker:dind` e scaricare o decomprimere le immagini di base per ogni episodio RL richiede da 10 a 60 secondi, lasciando inattivi i worker di addestramento GPU in attesa del reset degli ambienti.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, rinominata da `rungv` nella `v0.23`, e SDK Go `z.gfire.dev/gvx/pkg/gvx`) fornisce un **runtime di rollout sicuro, a basso sforzo e a basso consumo di token** che risolve tutti e quattro i colli di bottiglia. Ogni ambiente di rollout viene eseguito come **un unico processo user-space senza privilegi, bloccato autonomamente** (isolato dal kernel `Sentry` di gVisor di Google, da `pkg/hostlockdown` e da un `netstack` in memoria), il cui intero stato di `/var/lib/docker` risiede in **un unico file `.ext4` copy-on-write (`ext4lite`)**.

> **Esecuzione a basso sforzo e a basso consumo di token per gli agenti**: quando `docker build` o `docker compose` funzionano immediatamente in ogni episodio (oppure possono essere avviati dall'agente in un singolo turno di 3 comandi tramite `rungvx`), i rollout RL non sprecano token della finestra di contesto o budget di passaggi per risolvere problemi con `service docker start`, errori di `ulimit`, errori di `iptables-nft` o rifiuti di `pivot_root` da parte di `runc`. Ogni token della traiettoria è dedicato alla risoluzione dell'effettiva attività di ingegneria del software.
>
> **Sicurezza senza privilegi per rollout di agenti non attendibili**: ogni episodio `gvx` blocca il proprio processo del sistema operativo host prima di eseguire il codice guest (Landlock, `PR_SET_NO_NEW_PRIVS` e `seccomp` BPF su Linux, `deny default` di Seatbelt su macOS, Untrusted/Restricted Token e Job Object su Windows). Anche se un agente RL esegue `docker run --privileged` o comandi distruttivi `rm -rf /` all'interno del proprio episodio, tali operazioni restano strettamente confinate al kernel `Sentry` user-space di quell'episodio e al relativo file di volume `.ext4` effimero.

---

## Architettura del rollout: istanze parallele non privilegiate + snapshot reflink

In `gvx`, ogni worker di rollout è un normale processo del sistema operativo senza privilegi, con il proprio kernel `Sentry` di gVisor, il proprio `netstack` user-space (`10.0.2.15/24`) e il proprio volume a blocchi `ext4lite` (`ep-N.ext4`), condividendo al contempo una cache di immagini OCI `erofs` in sola lettura, indirizzata dal contenuto, tramite la page cache dell'host.

![Architettura parallela di rollout RL degli agenti con gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Perché i volumi `ext4lite` a file singolo cambiano l'economia del reset RL

Poiché il filesystem `ext4lite` di `gvx` memorizza un intero volume `ext4` con journal JBD2 (incluse le directory dei layer `overlayfs` di Docker, gli attributi estesi `trusted.overlay.*`, i nodi dispositivo whiteout e i metadati delle immagini) all'interno di un unico file regolare dell'host, la gestione del ciclo di vita dell'episodio diventa un'unica operazione su file:

1. **`env.reset()` in 100 millisecondi tramite `cp --reflink=always`**:
   - Si costruisce una volta sola un file `golden-docker.ext4` contenente le immagini di base prescaricate (`python:3.11`, `postgres:16`, `redis:7` oppure le immagini di base specifiche per attività di `SWE-bench`).
   - All'inizio di ogni episodio RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (su XFS, Btrfs, ZFS o macOS APFS) crea in meno di 100 millisecondi un clone copy-on-write indipendente, senza copiare i blocchi sottostanti del disco.
   - Solo i blocchi da 4 KiB modificati durante quello specifico episodio occupano spazio aggiuntivo su disco, e i limiti `size=` contengono la crescita del volume per episodio, così che una build fuori controllo non possa riempire il disco del worker.
2. **Smantellamento senza residui (`env.close()`)**:
   - Terminare il processo `rungvx` (`sb.Close()` in Go) e rimuovere il collegamento di `ep-0042.ext4` recupera in circa 10 millisecondi il 100% dei processi, dei socket di rete, dei mount e dello storage dell'episodio. Nulla viene mai montato nella tabella dei mount del kernel dell'host né registrato nei cgroup dell'host.

---

## Flusso di lavoro passo dopo passo: snapshot `.ext4` golden e reset rapido dell'episodio

È possibile installare `rungvx` su ogni nodo worker di rollout, scaricando il binario precompilato con attestazione SLSA dalle [Release su GitHub](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` e verificando `rungvx-${VERSION}-linux-amd64.tar.gz` con `--bundle "rungvx-${VERSION}.sigstore.json"`), oppure eseguendo `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Passo 1: creare una sola volta il volume `docker:dind` golden

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Avvia un'istanza seed docker:dind basata su golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Precarica le immagini di base e la cache di build all'interno di golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Arresta con garbo l'istanza seed affinché ext4lite scarichi e compatti l'immagine
kill -INT $SEED_PID
wait $SEED_PID
```

### Passo 2: avviare episodi RL paralleli in 100 millisecondi

Ogni worker di rollout parallelo clona `golden-docker.ext4` tramite reflink e avvia un'istanza `docker:dind` isolata con tutte le immagini già presenti in `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clone copy-on-write istantaneo (~100 ms su XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Avvia l'episodio isolato senza privilegi con 4 GiB di RAM, 2 CPU, limiti di PID/disco e isolamento LAN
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

# All'interno del worker di rollout, le immagini sono subito disponibili senza pull dalla rete
docker images

# Smantellamento dell'episodio dopo il calcolo della ricompensa (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Oltre i clone del disco: checkpoint caldi, overlay di volumi CoW e controllo dell'egress

Le recenti release di `gvx` aggiungono tre primitive pensate per flotte di valutazione ad alta densità:

- **Snapshot di processo caldi (`rungvx checkpoint` / `rungvx restore`)**: aprire in anticipo `-checkpoint-dir` e un socket di controllo (`-S`) per salvare in un bundle la memoria, l'albero dei processi, i mount e lo stato di rete di una sandbox attiva e riprenderla in un nuovo processo bloccato, evitando l'avvio a freddo per ambienti di valutazione preriscaldati.
- **Overlay di volumi copy-on-write (`--mount type=overlay`) e volumi effimeri**: per repository di benchmark, dataset o cache di pacchetti condivisi in sola lettura (anche su filesystem privi di supporto reflink), centinaia di worker possono condividere un unico volume `.ext4` di base in sola lettura con `LOCK_SH`, sotto un ramo superiore `tmpfs` effimero o persistente (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Conservare `/var/lib/docker` su un volume `ext4lite` reflink diretto, in modo che il driver `overlayfs` interno di Docker disponga di un filesystem superiore non overlay. Usare `--mount type=volume,ephemeral,size=4g,dst=/scratch` per dischi di scratch limitati con pulizia automatica.
- **Controllo live (`gvx-ctrl/2`) e firewall NAT dell'host**: collegare `-S` per usare `rungvx exec`, `cp`, `stats` e `update` a caldo, e applicare allowlist per episodio all'esterno del guest con `--nat-policy-file` (oltre a `-isolate-lan` e ai limiti di banda `--net-tx-bps`/`--net-rx-bps`).

---

## Pool di rollout programmatico tramite l'SDK Go `z.gfire.dev/gvx/pkg/gvx`

Se il server dell'ambiente RL o l'harness di valutazione è scritto in Go (oppure invoca un daemon di rollout in Go tramite gRPC), è possibile gestire direttamente gli episodi paralleli di container tramite `z.gfire.dev/gvx/pkg/gvx`. Si noti il compromesso del blocco dell'host: `gvx.New` applica per impostazione predefinita un blocco irreversibile dell'host a livello di processo, quindi **per un confinamento rigoroso su tre anelli dell'host per episodio, avviare un sottoprocesso `rungvx` per ciascun episodio**; quando si eseguono più episodi all'interno di un unico processo worker Go di lunga durata, condividere un singolo `LayerCache` (cache persistente di verifica `.erofs.id` dalla `v0.25+`) e impostare `DisableHostLockdown: true`:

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

	// 1. Clona tramite reflink il volume ext4lite golden
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Applica il timeout dell'orologio da parete per episodio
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
		// Richiesto quando si eseguono più episodi in un unico processo host
		// (per un blocco completo dell'host su tre anelli per episodio, avviare rungvx per ciascun episodio).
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
				SizeBytes: 10 << 30, // limite di crescita di 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // limite di 4 GiB
			CPUMillis:   2000,    // 2,0 CPU
			PidsLimit:   512,     // 512 task guest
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

## Confronto tra i runtime di sandbox per agenti RL

| Metrica / Requisito                                       | `dockerd` condiviso dell'host     | `docker:dind` privilegiato | Firecracker / KVM MicroVM      | `gVisor` standard (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :------------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Richiede `root` dell'host o `--privileged`**            | Sì (`docker.sock` = root)         | Sì (`--privileged`)        | Richiede `/dev/kvm` + setup TAP | Sì (o `userns` + `mount`)        | **No (singolo processo senza privilegi)**                  |
| **Funziona in Pod K8s senza privilegi / `runsc` esistenti** | No                              | No                         | No (nessun `/dev/kvm`)         | Fallisce (`EBUSY` su seccomp annidato) | **Sì (fallback automatico al loop futex)**           |
| **Supporta `docker build` e `docker compose` interni**    | Condivide il daemon dell'host     | Sì                         | Sì                             | Fallisce senza tuning di DinD sull'host | **Sì (`overlayfs` su `ext4lite`)**                    |
| **Isolamento di rete per episodio**                       | `docker0` / lock `xtables` condivisi | Namespace separato      | NIC di VM separata             | Netns separato                    | **`netstack` isolato + policy NAT dell'host**              |
| **Latenza di reset dell'episodio (`env.reset()`)**        | Da 5 s a 30 s (prune di container/volumi) | Da 10 s a 60 s (daemon a freddo) | ~150 ms (snapshot della VM) | Da 5 s a 20 s                 | **~100 ms (`cp --reflink=always` di `.ext4`) / `checkpoint`** |
| **Sviluppo locale multipiattaforma (Windows / macOS / Linux)** | Richiede una VM Linux         | Richiede una VM Linux      | Solo Linux KVM                 | Solo Linux                        | **Nativo su Windows, macOS, Linux e Android**              |

---

## Ulteriori letture in questa serie

1. **[gvx: eseguire container Linux, Docker e Kubernetes in un unico processo senza privilegi](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: walkthrough architetturale completo di `gvx` su Windows (`whpx`, `systrap`), macOS (`hvf`) e Linux (`systrap`).
2. **[Eseguire Docker, docker build e docker compose senza root né user namespace](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: guida rapida di avvio in 3 passi e di risoluzione dei problemi quando `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` sono bloccati.
3. **[Eseguire Docker-in-Docker all'interno di gVisor e sandbox annidate con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: approfondimento sul motivo per cui `docker.io` e `runsc` annidato falliscono all'interno di `gVisor` (`runsc`) e su come `gvx` ricorre al loop futex `_RUN_SYSCALL_LOOP` in caso di `EBUSY`.
4. **[Ambienti Docker isolati e rapidi per i rollout RL di agenti IA con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (questo articolo)
