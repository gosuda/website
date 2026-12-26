---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Rýchle izolované Docker prostredia pre RL rollouty AI agentov s gvx
description: Ako bezpečne spúšťať stovky paralelných, silne izolovaných neprivilegovaných prostredí Docker a Kubernetes pre SWE-bench a rollouty posilňovaného učenia kódovacích agentov so 100-milisekundovými resetmi zväzkov ext4lite typu copy-on-write.
language: sk
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Bezpečnostné a infraštruktúrne úzke hrdlo v RL rolloutoch kódovacích agentov

Trénovanie a hodnotenie agentov pre softvérové inžinierstvo naprieč benchmarkmi a frameworkmi pre reinforcement learning (RL), ako sú **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** a **OpenHands**, vyžaduje spúšťanie tisícov súbežných rolloutov **nedôveryhodného kódu generovaného LLM**. V reálnych úlohách softvérového inžinierstva agent nielen upravuje textové súbory: spúšťa `docker build`, spúšťa databázy a mikroslužby pomocou `docker compose`, vykonáva integračné testovacie sady a kontroluje logy kontajnerov.

Pri škálovaní rolloutov (128 až 1 024 súbežných epizód na klaster) existujúca kontajnerová infraštruktúra narazí na štyri systémové bezpečnostné a výkonnostné úzke hrdlá:

1. **Host `dockerd` Lock Contention and State Leakage**: Nasmerovanie stoviek súbežných RL workerov na jediný `/var/run/docker.sock` hostiteľa dá každému agentovi prístup ekvivalentný rootovi k démonu hostiteľa, serializuje extrakciu vrstiev obrazov, vyčerpá podsiete `docker0`, spôsobí chyby `Another app is currently holding the xtables lock` v `iptables` hostiteľa a zanecháva osirelé kontajnery naprieč epizódami.
2. **Privileged DinD Container Escape Risk**: Spúšťanie štandardných kontajnerov `docker:dind` vyžaduje `--privileged` (`CAP_SYS_ADMIN`), čo vystavuje nedôveryhodným RL rolloutom surové blokové zariadenia hostiteľa, cgroup release agenty a jadrové moduly.
3. **Hardware Virtualization (`/dev/kvm`) Constraints**: MicroVM runtime (`Firecracker`, `QEMU`, `Kata Containers`) čisto izolujú vnútorné jadrá, ale vyžadujú `/dev/kvm`. Štandardné Kubernetes pody bez vnorenej virtualizácie, bare-metal cloudové inštancie, kde je KVM vypnuté, a existujúce sandboxy `gVisor` (`runsc`) nedokážu spúšťať KVM microVM.
4. **Slow Episode Reset (`env.reset()`) Latency**: Spustenie nového prostredia `docker:dind` a stiahnutie alebo rozbalenie základných obrazov pre každú RL epizódu trvá 10 až 60 sekúnd, pričom GPU trénovacie workery čakajú nečinne na resety prostredí.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, premenované z `rungv` vo `v0.23`, a Go SDK `z.gfire.dev/gvx/pkg/gvx`) poskytuje **bezpečné, nenáročné na úsilie a token-úsporné rolloutové runtime**, ktoré rieši všetky štyri úzke hrdlá. Každé prostredie rolloutu beží ako **jediný neprivilegovaný, samozamknutý proces v používateľskom priestore** (izolovaný jadrom gVisor `Sentry` od Googlu, `pkg/hostlockdown` a pamäťovým `netstack`), ktorého celý stav `/var/lib/docker` sa nachádza v **jedinom copy-on-write súbore `.ext4` (`ext4lite`)**.

> **Low-Effort, Token-Efficient Execution for Agents**: Keď `docker build` alebo `docker compose` funguje hneď po vybalení v každej epizóde (alebo ho agent môže spustiť v jedinom 3-príkazovom kroku cez `rungvx`), RL rollouty neplytvajú tokenmi kontextového okna ani krokmi rozpočtu na riešenie problémov so `service docker start`, chybami `ulimit`, chybami `iptables-nft` alebo odmietnutiami `pivot_root` zo strany `runc`. Každý token v trajektórii smeruje k riešeniu skutočnej úlohy softvérového inžinierstva.
>
> **Zero-Privilege Security for Untrusted Agent Rollouts**: Každá epizóda `gvx` zamkne vlastný proces hostiteľského OS skôr, než spustí hosťovský kód (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` na Linuxe, Seatbelt `deny default` na macOS, Untrusted/Restricted Token + Job Object na Windows). Aj keby RL agent spustil `docker run --privileged` alebo deštruktívne príkazy `rm -rf /` vo svojej epizóde, tieto operácie zostávajú prísne obmedzené na jadro `Sentry` v používateľskom priestore danej epizódy a na jej dočasný súbor zväzku `.ext4`.

---

## Architektúra rolloutu: Paralelné neprivilegované inštancie + Reflink snapshoty

V `gvx` je každý rolloutový worker bežný neprivilegovaný proces OS s vlastným jadrom gVisor `Sentry`, vlastným `netstack` v používateľskom priestore (`10.0.2.15/24`) a vlastným blokovým zväzkom `ext4lite` (`ep-N.ext4`), pričom zdieľa obsahovo adresovateľnú cache obrazov OCI `erofs` určenú len na čítanie, naprieč page cache hostiteľa.

![Architektúra paralelného RL rolloutu agentov s gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Prečo zväzky `ext4lite` v jednom súbore menia ekonomiku resetu RL

Keďže súborový systém `ext4lite` v `gvx` uchováva celý zväzok `ext4` s žurnálom JBD2 (vrátane adresárov vrstiev `overlayfs` Dockera, rozšírených atribútov `trusted.overlay.*`, whiteout device uzlov a metadát obrazov) v jedinom bežnom súbore hostiteľa, správa životného cyklu epizódy sa stáva jedinou operáciou nad súborom:

1. **`env.reset()` za 100 milisekúnd cez `cp --reflink=always`**:
   - Raz vytvoríte súbor `golden-docker.ext4`, ktorý obsahuje vopred stiahnuté základné obrazy (`python:3.11`, `postgres:16`, `redis:7` alebo základné obrazy `SWE-bench` špecifické pre danú úlohu).
   - Na začiatku každej RL epizódy `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (na XFS, Btrfs, ZFS alebo macOS APFS) vytvorí nezávislý klon Copy-on-Write za menej ako 100 milisekúnd bez kopírovania podkladových diskových blokov.
   - Iba 4 KiB bloky zmenené počas tejto konkrétnej epizódy spotrebúvajú ďalšie miesto na disku a `size=` obmedzuje rast zväzku na epizódu, takže nekontrolovaný build nemôže zaplniť disk workera.
2. **Zero-Residue Teardown (`env.close()`)**:
   - Ukončenie procesu `rungvx` (`sb.Close()` v Go) a odstránenie súboru `ep-0042.ext4` uvoľní 100 % procesov, sieťových socketov, pripojení a úložiska epizódy za približne 10 milisekúnd. Nič sa nikdy nepripojí do tabuľky pripojení jadra hostiteľa ani sa nezaregistruje v cgroup hostiteľa.

---

## Postup krok za krokom: Zlatý snapshot `.ext4` a rýchly reset epizódy

Na každom uzle rolloutového workera môžete nainštalovať `rungvx` buď stiahnutím prekompilovaného binárneho súboru s atestáciou SLSA z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` a overením `rungvx-${VERSION}-linux-amd64.tar.gz` pomocou `--bundle "rungvx-${VERSION}.sigstore.json"`), alebo spustením `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Krok 1: Vytvorte zlatý zväzok `docker:dind` iba raz

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Spustite seed inštanciu docker:dind s backendom golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Vopred naplňte základné obrazy a build cache vo vnútri golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Elegantne zastavte seed inštanciu, aby ext4lite zapísal dáta a skomprimoval obraz
kill -INT $SEED_PID
wait $SEED_PID
```

### Krok 2: Spúšťajte paralelné RL epizódy za 100 milisekúnd

Každý paralelný rolloutový worker klonuje `golden-docker.ext4` cez reflink a spustí izolovanú inštanciu `docker:dind` so všetkými obrazmi, ktoré už sú prítomné v `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Okamžitý klon Copy-on-Write (~100 ms na XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Spustenie izolovanej neprivilegovanej epizódy so 4 GiB RAM, 2 CPU, limitmi PID/disku a izoláciou LAN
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

# Vo vnútri rolloutového workera sú obrazy okamžite dostupné bez sťahovania cez sieť
docker images

# Ukončenie epizódy po výpočte odmeny (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Nad rámec diskových klonov: Teplé checkpointy, CoW prekrytia zväzkov a kontrola egressu

Najnovšie vydania `gvx` pridávajú tri primitíva prispôsobené pre vysokohustotné evaluačné flotily:

- **Warm Process Snapshots (`rungvx checkpoint` / `rungvx restore`)**: Vopred otvorte `-checkpoint-dir` a riadiaci socket (`-S`), aby ste pamäť živého sandboxu, strom procesov, pripojenia a sieťový stav uložili do balíka a obnovili ho v novom uzamknutom procese, čím sa vyhnete studenému štartu pre vopred zahriate evaluačné prostredia.
- **Copy-on-Write Volume Overlays (`--mount type=overlay`) & Ephemeral Volumes**: Pre zdieľané repozitáre benchmarkov, datasety alebo cache balíkov určené len na čítanie (aj na súborových systémoch bez podpory reflink) môže stovka workerov zdieľať jeden zväzok `.ext4` určený len na čítanie so zámkom `LOCK_SH` pod dočasným `tmpfs` alebo perzistentnou hornou vetvou (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Samotný `/var/lib/docker` ponechajte na priamo reflinkovanom zväzku `ext4lite`, aby vnútorný ovládač `overlayfs` Dockera mal horný súborový systém, ktorý nie je overlay. Použite `--mount type=volume,ephemeral,size=4g,dst=/scratch` pre automaticky čistené ohraničené dočasné disky.
- **Live Control (`gvx-ctrl/2`) & Host NAT Firewalls**: Pripojte `-S` na spustenie `rungvx exec`, `cp`, `stats` a živého `update`, a vynucujte allowlisty pre jednotlivé epizódy mimo hosťa pomocou `--nat-policy-file` (spolu s `-isolate-lan` a obmedzeniami šírky pásma `--net-tx-bps`/`--net-rx-bps`).

---

## Programatický rolloutový pool s Go SDK `z.gfire.dev/gvx/pkg/gvx`

Ak je vaše RL serverové prostredie alebo evaluačný harness napísané v Go (alebo volá rolloutový démon v Go cez gRPC), môžete spravovať paralelné kontajnerové epizódy priamo cez `z.gfire.dev/gvx/pkg/gvx`. Upozornenie na kompromis pri zamykaní hostiteľa: `gvx.New` predvolene aplikuje nevratné zamknutie hostiteľa na úrovni celého procesu, preto **na striktné trojvrstvové obmedzenie hostiteľa pre každú epizódu spúšťajte jeden podproces `rungvx` pre každú epizódu**. Keď v jednom dlhodobo bežiacom procese Go workera spúšťate viacero epizód, zdieľajte jediný `LayerCache` (perzistentné cachovanie overovania `.erofs.id` od `v0.25+`) a nastavte `DisableHostLockdown: true`:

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

	// 1. Reflink klon zlatého zväzku ext4lite
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Uplatnenie časového limitu epizódy podľa reálneho času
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
		// Vyžadované pri spúšťaní viacerých epizód v jednom procese hostiteľa
		// (pre úplné trojvrstvové zamknutie hostiteľa na epizódu spúšťajte rungvx pre každú epizódu).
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
				SizeBytes: 10 << 30, // limit rastu 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // limit 4 GiB
			CPUMillis:   2000,    // 2,0 CPU
			PidsLimit:   512,     // 512 úloh hosťa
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

## Porovnanie runtime pieskovísk pre RL agentov

| Metrika / Požiadavka                                      | Zdieľaný `dockerd` hostiteľa      | Privilegovaný `docker:dind` | Firecracker / KVM MicroVM      | Štandardný `gVisor` (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :-------------------------- | :----------------------------- | :---------------------------------- | :--------------------------------------------------------- |
| **Vyžaduje `root` hostiteľa alebo `--privileged`**        | Áno (`docker.sock` = root)        | Áno (`--privileged`)        | Vyžaduje `/dev/kvm` + nastavenie `TAP` | Áno (alebo `userns` + `mount`)      | **Nie (jediný neprivilegovaný proces)**                    |
| **Funguje vnútri neprivilegovaných K8s Podov / existujúceho `runsc`** | Nie                  | Nie                         | Nie (bez `/dev/kvm`)           | Zlyhá (`EBUSY` pri vnorenom seccomp) | **Áno (automatický záložný futex loop)**                   |
| **Podporuje vnútorný `docker build` a `docker compose`**  | Zdieľa démon hostiteľa            | Áno                         | Áno                            | Zlyhá bez ladenia DinD na hostiteľovi | **Áno (`overlayfs` na `ext4lite`)**                        |
| **Izolácia siete na epizódu**                             | Zdieľaný `docker0` / zámok `xtables` | Oddelený namespace       | Oddelená sieťová karta VM      | Oddelený netns                      | **Izolovaný `netstack` + politika NAT hostiteľa**          |
| **Latencia teplého resetu epizódy (`env.reset()`)**       | 5 s až 30 s (orezanie kontajnerov/zväzkov) | 10 s až 60 s (studený démon) | ~150 ms (snapshot VM)  | 5 s až 20 s                         | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Multiplatformný lokálny vývoj (Windows / macOS / Linux)** | Vyžaduje VM s Linuxom           | Vyžaduje VM s Linuxom       | Iba Linux KVM                  | Iba Linux                           | **Natívne na Windows, macOS, Linuxe a Androide**           |

---

## Ďalšie čítanie v tejto sérii

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Kompletný architektonický prehľad `gvx` naprieč Windows (`whpx`, `systrap`), macOS (`hvf`) a Linuxom (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Rýchly 3-krokový bootstrap a sprievodca riešením problémov, keď sú `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` a `/dev/fuse` zablokované.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Hĺbkový pohľad na to, prečo `docker.io` a vnorený `runsc` zlyhávajú vnútri `gVisor` (`runsc`) a ako `gvx` pri `EBUSY` prechádza na futex slučku `_RUN_SYSCALL_LOOP`.
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (tento príspevok)
