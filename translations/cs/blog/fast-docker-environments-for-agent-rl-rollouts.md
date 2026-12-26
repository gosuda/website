---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Rychlá izolovaná prostředí Docker pro AI Agent RL Rollouts s gvx
description: Jak bezpečně spouštět stovky paralelních, silně izolovaných neprivilegovaných prostředí Docker a Kubernetes pro SWE-bench a rollouty reinforcement learningu kódovacích agentů se 100milisekundovým resetováním svazků ext4lite s copy-on-write
language: cs
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Úzké hrdlo zabezpečení a infrastruktury v rolloutech RL pro kódující agenty

Trénování a vyhodnocování agentů pro softwarové inženýrství napříč benchmarky a frameworky pro reinforcement learning (RL), jako jsou **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** a **OpenHands**, vyžaduje spouštění tisíců souběžných rolloutů **nedůvěryhodného kódu generovaného LLM**. V reálných úlohách softwarového inženýrství agent nejen upravuje textové soubory: spouští `docker build`, zprovozňuje databáze a mikroslužby pomocí `docker compose`, provádí sady integračních testů a kontroluje logy kontejnerů.

Na úrovni rolloutů v tomto měřítku (128 až 1 024 souběžných epizod na jeden cluster) narází stávající kontejnerová infrastruktura na čtyři systémová bezpečnostní a výkonnostní úzká hrdla:

1. **Zámková kontence `dockerd` na hostiteli a únik stavu**: Nasměrování stovek souběžných RL workerů na jediný `/var/run/docker.sock` hostitele dává každému agentovi přístup ekvivalentní rootovi k démonu hostitele, serializuje extrakci vrstev obrazů, vyčerpává adresy podsítě `docker0`, vyvolává chyby `Another app is currently holding the xtables lock` v `iptables` hostitele a mezi epizodami způsobuje únik osiřelých kontejnerů.
2. **Únik z kontejneru u privilegovaného DinD**: Spouštění standardních kontejnerů `docker:dind` vyžaduje `--privileged` (`CAP_SYS_ADMIN`), což nechráněným rolloutům RL vystavuje surová bloková zařízení hostitele, cgroup release agenty a kernelové moduly.
3. **Omezení hardwarové virtualizace (`/dev/kvm`)**: MicroVM runtimy (`Firecracker`, `QEMU`, `Kata Containers`) čistě izolují vnitřní kernel, ale vyžadují `/dev/kvm`. Standardní pody Kubernetes bez vnořené virtualizace, bare-metal cloudové instance, na nichž je KVM vypnuto, a stávající sandboxy `gVisor` (`runsc`) nemohou spouštět KVM microVM.
4. **Pomalý reset epizody (`env.reset()`)**: Spuštění nového prostředí `docker:dind` a stahování či rozbalování základních obrazů pro každou epizodu RL trvá 10 až 60 sekund, takže GPU trénovací workery čekají nečinně na reset prostředí.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, přejmenované z `rungv` ve `v0.23`, a Go SDK `z.gfire.dev/gvx/pkg/gvx`) poskytuje **bezpečné, nenáročné na úsilí a úsporné na tokeny běhové prostředí pro rollouty**, které řeší všechna čtyři úzká hrdla. Každé prostředí rolloutu běží jako **jediný proces v uživatelském prostoru bez privilegií a se samozamykáním** (izolovaný jádrem Sentry projektu gVisor od Google, balíčkem `pkg/hostlockdown` a `netstack` v paměti), jehož celý stav `/var/lib/docker` sídlí uvnitř **jediného copy-on-write souboru `.ext4` (`ext4lite`)**.

> **Nenáročné na úsilí a úsporné na tokeny provádění pro agenty**: Pokud `docker build` nebo `docker compose` funguje ihned po instalaci uvnitř každé epizody (nebo jej agent dokáže zprovoznit jedním tříkrokovým tahem přes `rungvx`), rollouty RL neplýtvají tokeny kontextového okna ani rozpočtem kroků na řešení potíží se selháním `service docker start`, `ulimit`, `iptables-nft` nebo odmítnutím `pivot_root` od `runc`. Každý token v trajektorii směřuje k řešení skutečné úlohy softwarového inženýrství.
>
> **Nulová oprávnění pro bezpečnost nedůvěryhodných rolloutů agentů**: Každá epizoda `gvx` uzamkne vlastní hostitelský proces OS dříve, než spustí kód hosta (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` na Linuxu, Seatbelt `deny default` na macOS, Untrusted/Restricted Token + Job Object na Windows). I kdyby RL agent v epizodě spustil `docker run --privileged` nebo destruktivní příkazy `rm -rf /`, tyto operace zůstanou přísně omezeny na uživatelský prostor jádra `Sentry` dané epizody a na její dočasný svazek `.ext4`.

---

## Architektura rolloutu: paralelní instance bez privilegií + reflink snapshoty

V `gvx` je každý rollout worker běžným procesem OS bez privilegií, se svým vlastním jádrem gVisor `Sentry`, vlastním `netstackem` v uživatelském prostoru (`10.0.2.15/24`) a vlastním blokovým svazkem `ext4lite` (`ep-N.ext4`), přičemž všichni sdílejí read-only obsahově adresovatelnou cache obrazů OCI ve formátu `erofs` přes page cache hostitele.

![Paralelní architektura RL rolloutů agentů s gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Proč jednosouborové svazky `ext4lite` mění ekonomiku resetu RL

Protože filesystém `ext4lite` ukládá celý svazek `ext4` s žurnálem JBD2 (včetně adresářů vrstev `overlayfs` Dockeru, rozšiřujících atributů `trusted.overlay.*`, whiteout device nodů a metadat obrazů) do jediného běžného souboru na hostiteli, správa životního cyklu epizody se redukuje na jedinou operaci nad souborem:

1. **100milisekundový `env.reset()` pomocí `cp --reflink=always`**:
   - Jednou vytvoříte soubor `golden-docker.ext4`, který obsahuje předem stažené základní obrazy (`python:3.11`, `postgres:16`, `redis:7` nebo základní obrazy `SWE-bench` specifické pro úlohu).
   - Na začátku každé epizody RL příkaz `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (na XFS, Btrfs, ZFS nebo macOS APFS) vytvoří nezávislý copy-on-write klon za méně než 100 milisekund, aniž by kopíroval podkladové disková bloky.
   - Dodatečné místo na disku spotřebují pouze 4KiB bloky, které byly během dané epizody změněny, a parametr `size=` omezuje růst svazku epizody, takže nekontrolovaný build nemůže zaplnit disk workeru.
2. **Nulové zbytky při ukončení (`env.close()`)**:
   - Ukončení procesu `rungvx` (`sb.Close()` v Go) a odlinkování `ep-0042.ext4` uvolní 100 % procesů, síťových socketů, připojení a úložiště epizody za přibližně 10 milisekund. Nic se nikdy nepřipojí do tabulky připojení jádra hostitele ani se nezaregistruje v cgroup hostitele.

---

## Postup krok za krokem: zlatý snapshot `.ext4` a rychlý reset epizody

Na každém uzlu rollout workeru můžete nainstalovat `rungvx` buď stažením předkompilovaného binárního souboru s atestací SLSA z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` a ověřením `rungvx-${VERSION}-linux-amd64.tar.gz` pomocí `--bundle "rungvx-${VERSION}.sigstore.json"`), nebo spuštěním `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Krok 1: Vytvořte zlatý svazek `docker:dind` jednou

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Spusťte seed instanci docker:dind podloženou souborem golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Předem naplňte základní obrazy a cache sestavení uvnitř golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Korektně ukončete seed instanci, aby ext4lite zapsal data a zkompaktoval obraz
kill -INT $SEED_PID
wait $SEED_PID
```

### Krok 2: Spuštění paralelních epizod RL za 100 milisekund

Každý paralelní rollout worker klonuje `golden-docker.ext4` přes reflink a spustí izolovanou instanci `docker:dind`, v níž jsou všechny obrazy již přítomny v `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Okamžité klonování Copy-on-Write (~100 ms na XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Spuštění izolované epizody bez privilegií se 4 GiB RAM, 2 CPU, limity PID/disku a izolací LAN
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

# Uvnitř rollout workeru jsou obrazy okamžitě k dispozici bez stahování ze sítě
docker images

# Ukončení epizody po výpočtu odměny (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Nad rámec diskových klonů: teplé checkpointy, CoW překryvy svazků a řízení egressu

Nedávná vydání `gvx` přidávají tři primitiva určená pro flotily pro vyhodnocování s vysokou hustotou:

- **Teplé snapshoty procesů (`rungvx checkpoint` / `rungvx restore`)**: Předem otevřete `-checkpoint-dir` a řídicí socket (`-S`), abyste uložili paměť živého sandboxu, strom procesů, připojení a stav sítě do balíčku a obnovili jej v novém uzamčeném procesu, čímž se vyhnete studenému startu u předem zahřátých prostředí pro vyhodnocování.
- **Copy-on-Write překryvy svazků (`--mount type=overlay`) a dočasné svazky**: Pro sdílené read-only repozitáře benchmarků, datasety nebo cache balíčků (i na filesystémech bez podpory reflink) může sdílet stovky workerů jeden read-only podkladový svazek `.ext4` se zámkem `LOCK_SH` pod dočasným `tmpfs` nebo perzistentní horní větví (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Samotný `/var/lib/docker` ponechte na přímo reflinkovaném svazku `ext4lite`, aby měl vnitřní ovladač `overlayfs` Dockeru horní filesystém jiný než overlay. K automaticky uklízeným omezeným pracovním diskům použijte `--mount type=volume,ephemeral,size=4g,dst=/scratch`.
- **Živé řízení (`gvx-ctrl/2`) a NAT firewally hostitele**: Připojte `-S` pro spouštění `rungvx exec`, `cp`, `stats` a živé `update`, a vynucujte allowlisty pro jednotlivé epizody mimo hosta pomocí `--nat-policy-file` (spolu s `-isolate-lan` a limity šířky pásma `--net-tx-bps`/`--net-rx-bps`).

---

## Programovatelný pool rolloutů pomocí Go SDK `z.gfire.dev/gvx/pkg/gvx`

Pokud je vaše serverové prostředí pro RL nebo evaluační harness napsáno v Go (nebo volá rollout démona v Go přes gRPC), můžete spravovat paralelní epizody kontejnerů přímo prostřednictvím `z.gfire.dev/gvx/pkg/gvx`. Všimněte si kompromisu ohledně uzamčení hostitele: `gvx.New` ve výchozím nastavení aplikuje nevratné uzamčení hostitele na úrovni celého procesu, takže **pro přísnou třístupňovou izolaci hostitele pro každou epizodu spusťte jeden subproces `rungvx` pro každou epizodu**. Pokud běží více epizod uvnitř jednoho dlouhožijícího procesu Go workeru, sdílejte jedinou `LayerCache` (ověřování a cachování `.erofs.id` perzistentní od `v0.25+`) a nastavte `DisableHostLockdown: true`:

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

	// 1. Reflinkové klonování zlatého svazku ext4lite
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Použití časového limitu epizody podle nástěnných hodin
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
		// Vyžadováno při běhu více epizod v jednom hostitelském procesu
		// (pro úplnou třístupňovou izolaci hostitele pro každou epizodu spusťte rungvx pro každou epizodu).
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
				SizeBytes: 10 << 30, // limit růstu 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // limit 4 GiB
			CPUMillis:   2000,    // 2,0 CPU
			PidsLimit:   512,     // 512 úloh v hostovaném prostředí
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

## Srovnání běhových prostředí sandboxů pro agenty RL

| Metrika / požadavek                                       | Sdílený `dockerd` hostitele       | Privilegovaný `docker:dind` | Firecracker / KVM MicroVM          | Standardní `gVisor` (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                                  |
| :-------------------------------------------------------- | :-------------------------------- | :-------------------------- | :--------------------------------- | :---------------------------------- | :------------------------------------------------------------ |
| **Vyžadován `root` hostitele nebo `--privileged`**        | Ano (`docker.sock` = root)        | Ano (`--privileged`)        | Potřeba `/dev/kvm` + nastavení `TAP` | Ano (nebo `userns` + `mount`)       | **Ne (jediný proces bez privilegií)**                         |
| **Funguje uvnitř neprivilegovaných K8s Podů / stávajícího `runsc`** | Ne                          | Ne                          | Ne (bez `/dev/kvm`)                | Selhává (`EBUSY` u vnořeného seccomp) | **Ano (automatický záložní futex loop)**                      |
| **Podporuje vnitřní `docker build` a `docker compose`**   | Sdílí démona hostitele            | Ano                         | Ano                                | Selhává bez ladění host DinD        | **Ano (`overlayfs` na `ext4lite`)**                           |
| **Izolace sítě pro každou epizodu**                       | Sdílený `docker0` / zámek `xtables` | Oddělený namespace        | Oddělená NIC VM                    | Oddělený netns                      | **Izolovaný `netstack` + host NAT politika**                  |
| **Latence resetu teplé epizody (`env.reset()`)**          | 5 s až 30 s (prune kontejnerů/svazků) | 10 s až 60 s (studený démon) | ~150 ms (snapshot VM)           | 5 s až 20 s                         | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**    |
| **Multiplatformní lokální vývoj (Windows / macOS / Linux)** | Vyžaduje VM s Linuxem           | Vyžaduje VM s Linuxem       | Pouze Linux KVM                    | Pouze Linux                         | **Nativně na Windows, macOS, Linuxu a Androidu**              |

---

## Další čtení v této sérii

1. **[gvx: Spouštění kontejnerů Linux, Dockeru a Kubernetes v jediném procesu bez privilegií](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Kompletní architektonický průvodce `gvx` napříč Windows (`whpx`, `systrap`), macOS (`hvf`) a Linuxem (`systrap`).
2. **[Spouštění Dockeru, `docker build` a `docker compose` bez roota nebo user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Rychlý tříkrokový bootstrap a průvodce řešením potíží pro případy, kdy jsou blokovány `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse`.
3. **[Docker-in-Docker uvnitř gVisor a vnořených sandboxů s gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Podrobný rozbor toho, proč `docker.io` a vnořený `runsc` selhávají uvnitř `gVisor` (`runsc`), a jak `gvx` při `EBUSY` přechází na futex smyčku `_RUN_SYSCALL_LOOP`.
4. **[Rychlá izolovaná prostředí Dockeru pro rollouty RL agentů s gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (tento příspěvek)
