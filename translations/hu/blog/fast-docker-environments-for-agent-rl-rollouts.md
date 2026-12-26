---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Gyors, izolált Docker-környezetek AI-ügynökök RL-rollouthoz gvx-szel
description: Hogyan futtassunk biztonságosan több száz párhuzamos, erősen izolált, jogosultságok nélküli Docker- és Kubernetes-környezetet a SWE-bench és a kódoló ügynökök megerősítéses tanulásához szükséges rollout-folyamatokhoz, 100 milliszekundumos, másolásra írt (copy-on-write) ext4lite kötetvisszaállításokkal?
language: hu
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## A biztonsági és infrastruktúra szűk keresztmetszet a kódoló ügynökök RL rollout-jaiban

Szoftvermérnöki ügynökök betanítása és értékelése olyan benchmarkokon és megerősítéses tanulási (reinforcement learning, RL) keretrendszerekben, mint a **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** és **OpenHands**, több ezer párhuzamos rollout végrehajtását igényli, megbízhatatlan, LLM által generált kódon. Valós szoftvermérnöki feladatok során egy ügynök nem csupán szöveges fájlokat szerkeszt: lefuttatja a `docker build` parancsot, adatbázisokat és mikroszolgáltatásokat indít a `docker compose` segítségével, integrációs tesztcsomagokat hajt végre, és konténernaplókat vizsgál.

Rollout-méretben (klaszterenként 128 és 1 024 egyidejű epizód között) a meglévő konténerinfrastruktúra négy rendszerszintű biztonsági és teljesítménybeli szűk keresztmetszetbe ütközik:

1. **Host `dockerd` zárversengés és állapotszivárgás**: Ha több száz egyidejű RL worker mutat egyetlen host `/var/run/docker.sock` fájlra, minden ügynök root-egyenértékű hozzáférést kap a host daemonhoz, sorba állítja az image-rétegek kibontását, kimeríti a `docker0` alhálózati címtartományát, az `Another app is currently holding the xtables lock` hibákat okozza a host `iptables` rendszerben, és árva konténereket hagy vissza az epizódok között.
2. **Privilegizált DinD konténer-kiszökési kockázat**: A szokásos `docker:dind` konténerek futtatásához `--privileged` (`CAP_SYS_ADMIN`) szükséges, ami a nyers host blokkeszközöket, a cgroup release agentet és a kernelmodulokat teszi elérhetővé a megbízhatatlan RL rolloutok számára.
3. **Hardveres virtualizáció (`/dev/kvm`) korlátai**: A MicroVM futtatókörnyezetek (`Firecracker`, `QEMU`, `Kata Containers`) tisztán izolálják a belső kernelt, ugyanakkor `/dev/kvm` eszközt igényelnek. A beágyazott virtualizáció nélküli szokásos Kubernetes podok, a KVM-et letiltott bare-metal felhőpéldányok és a meglévő `gVisor` (`runsc`) sandboxok nem tudnak KVM microVM-eket indítani.
4. **Lassú epizódvisszaállítás (`env.reset()`) késleltetése**: Minden RL epizódhoz új `docker:dind` környezet indítása, valamint az alapimage-ek letöltése vagy kibontása 10 és 60 másodperc közötti időt vesz igénybe, miközben a GPU-s tanító workerek tétlenül várnak a környezetek visszaállítására.

A **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI, a `v0.23` verziótól `rungv` néven, és a `z.gfire.dev/gvx/pkg/gvx` Go SDK) egy **biztonságos, alacsony erőfeszítésű, token-hatékony rollout futtatókörnyezetet** biztosít, amely mind a négy szűk keresztmetszetet megoldja. Minden rollout-környezet **egyetlen, jogosultság nélküli, önzárolt felhasználói térbeli folyamatként** fut (amelyet a Google gVisor `Sentry` kernele, a `pkg/hostlockdown` és egy memóriabeli `netstack` izolál), és teljes `/var/lib/docker` állapota **egyetlen copy-on-write `.ext4` fájlban (`ext4lite`)** található.

> **Alacsony erőfeszítésű, token-hatékony végrehajtás ügynökök számára**: Amikor a `docker build` vagy a `docker compose` minden epizódban azonnal működik (vagy az ügynök egyetlen, 3 parancsból álló körben, a `rungvx` segítségével elindíthatja), az RL rolloutok nem pazarolnak kontextusablak-tokeneket vagy lépéskeretet a `service docker start` `ulimit` hibáinak, az `iptables-nft` hibáknak vagy a `runc` `pivot_root` elutasításainak hibaelhárítására. A trajektória minden tokene a tényleges szoftvermérnöki feladat megoldására fordítódik.
>
> **Jogosultság nélküli biztonság megbízhatatlan ügynöki rolloutokhoz**: Minden `gvx` epizód lezárja saját host OS-folyamatát, mielőtt a vendég kódot futtatná (Linuxon Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`, macOS-en Seatbelt `deny default`, Windowson Untrusted/Restricted Token + Job Object). Még akkor is, ha egy RL ügynök a saját epizódjában `docker run --privileged` vagy romboló `rm -rf /` parancsokat futtat, ezek a műveletek szigorúan az adott epizód felhasználói térbeli `Sentry` kernelére és átmeneti `.ext4` kötetfájljára korlátozódnak.

---

## Rollout-architektúra: Párhuzamos jogosultság nélküli példányok + Reflink pillanatképek

A `gvx` rendszerben minden rollout worker egy közönséges, jogosultság nélküli OS-folyamat, saját gVisor `Sentry` kernellel, saját felhasználói térbeli `netstack` (`10.0.2.15/24`) hálózattal és saját `ext4lite` blokkkötettel (`ep-N.ext4`). Ugyanakkor egy csak olvasható, tartalomcímzett `erofs` OCI image-gyorsítótárat oszt meg a host oldali lapgyorsítótáron keresztül.

![Párhuzamos Agent RL Rollout Architektúra a gvx-szel](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Miért változtatják meg az egyfájlos `ext4lite` kötetek az RL-visszaállítás gazdaságosságát

Mivel a `gvx` `ext4lite` fájlrendszere egy teljes, JBD2 naplózott `ext4` kötetet tárol (beleértve a Docker `overlayfs` réteg-könyvtárait, a `trusted.overlay.*` bővített attribútumokat, a whiteout eszközcsomópontokat és az image-metaadatokat) egyetlen szabályos host fájlban, az epizód életciklus-kezelése egyetlen fájlműveletté válik:

1. **100 milliszekundumos `env.reset()` a `cp --reflink=always` paranccsal**:
   - Egyszer létrehozza a `golden-docker.ext4` fájlt, amely előre letöltött alapimage-eket tartalmaz (`python:3.11`, `postgres:16`, `redis:7`, vagy feladatspecifikus `SWE-bench` alapimage-eket).
   - Minden RL epizód elején a `cp --reflink=always golden-docker.ext4 ep-0042.ext4` parancs (XFS, Btrfs, ZFS vagy macOS APFS rendszeren) 100 milliszekundumon belül független, copy-on-write klónt hoz létre, a mögöttes lemezblokkok másolása nélkül.
   - Csak az adott epizódban módosított 4 KiB-os blokkok foglalnak további lemezterületet, a `size=` pedig korlátozza az epizódonkénti kötetnövekedést, így egy elszabadult build nem töltheti meg a worker lemezét.
2. **Nulla maradványú leállítás (`env.close()`)**:
   - A `rungvx` folyamat leállítása (Go-ban `sb.Close()`) és a `ep-0042.ext4` fájl eltávolítása az epizód összes folyamatát, hálózati socketjét, csatolását és tárolóját körülbelül 10 milliszekundum alatt felszabadítja. Semmi sem kerül csatolásra a host kernel csatolási táblájába, és semmi sem regisztrálódik host cgroupokba.

---

## Lépésről lépésre a munkafolyamat: Aranyszínű `.ext4` pillanatkép és gyors epizódvisszaállítás

A `rungvx` telepítése minden rollout worker csomóponton két módon lehetséges: vagy a SLSA-igazolt, előre lefordított bináris letöltésével a [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) oldalról (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` parancs, valamint a `rungvx-${VERSION}-linux-amd64.tar.gz` fájl ellenőrzése a `--bundle "rungvx-${VERSION}.sigstore.json"` kapcsolóval), vagy a `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` parancs futtatásával (Go `1.27.4+`).

### 1. lépés: Az aranyszínű `docker:dind` kötet egyszeri létrehozása

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Indíts egy kezdeti docker:dind példányt, amelynek háttértára golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Töltsd fel az alapimage-eket és a build-gyorsítótárat a golden-docker.ext4 fájlon belül
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Állítsd le szabályosan a kezdeti példányt, hogy az ext4lite kiírja és tömörítse az image-eket
kill -INT $SEED_PID
wait $SEED_PID
```

### 2. lépés: Párhuzamos RL epizódok indítása 100 milliszekundum alatt

Minden párhuzamos rollout worker reflinken keresztül klónozza a `golden-docker.ext4` fájlt, és elindít egy izolált `docker:dind` példányt, amelyben az összes image már jelen van a `/var/lib/docker` könyvtárban:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Azonnali copy-on-write klón (~100 ms XFS/Btrfs/APFS rendszeren)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Izolált, jogosultság nélküli epizód indítása 4 GiB RAM-mal, 2 CPU-val, PID- és lemezkorláttal, valamint LAN-izolációval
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

# A rollout workeren belül az image-ek azonnal elérhetők hálózati letöltés nélkül
docker images

# Az epizód leállítása a jutalomszámítás után (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### A lemezklónokon túl: Meleg ellenőrzőpontok, CoW kötetrétegek és kimenő forgalom szabályozása

A `gvx` legutóbbi kiadásai három, nagy sűrűségű értékelési flottákra szabott primitívet adnak hozzá:

- **Meleg folyamat-pillanatképek (`rungvx checkpoint` / `rungvx restore`)**: A `-checkpoint-dir` és egy vezérlő socket (`-S`) előzetes megnyitásával egy élő sandbox memóriája, folyamatfája, csatolásai és hálózati állapota egy kötegbe menthető, majd új, lezárt folyamatban folytatható. Ezzel elkerülhető a hideg indítás az előre felmelegített értékelő környezetek esetében.
- **Copy-on-Write kötetrétegek (`--mount type=overlay`) és átmeneti kötetek**: Megosztott, csak olvasható benchmark-repókhoz, adathalmazokhoz vagy csomag-gyorsítótárakhoz (akár reflinket nem támogató fájlrendszereken is) több száz worker oszthat meg egyetlen `LOCK_SH` csak olvasható alap `.ext4` kötetet egy átmeneti `tmpfs` vagy egy tartós felső ággal együtt (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). A `/var/lib/docker` könyvtárat magán a közvetlen, reflinkelt `ext4lite` kötetén tartsd, hogy a Docker belső `overlayfs` illesztőprogramja nem overlay felső fájlrendszert kapjon. Az automatikusan törölt, korlátos ideiglenes lemezekhez használd a `--mount type=volume,ephemeral,size=4g,dst=/scratch` kapcsolót.
- **Élő vezérlés (`gvx-ctrl/2`) és host NAT tűzfalak**: A `-S` kapcsoló csatolásával használható a `rungvx exec`, `cp`, `stats` és az élő `update` parancs, valamint a `--nat-policy-file` kapcsolóval a vendégen kívülről érvényesíthetők az epizódonkénti engedélyezőlisták (a `-isolate-lan` és a `--net-tx-bps`/`--net-rx-bps` sávszélesség-korlátok mellett).

---

## Programozott rollout-készlet a `z.gfire.dev/gvx/pkg/gvx` Go SDK használatával

Ha az RL környezetszerver vagy az értékelő keretrendszer Go nyelven íródott (vagy gRPC-n keresztül egy Go rollout démont hív), a párhuzamos konténerepizódokat közvetlenül a `z.gfire.dev/gvx/pkg/gvx` csomaggal kezelheted. Figyelj a host-lezárás kompromisszumára: a `gvx.New` alapértelmezés szerint visszavonhatatlan, folyamatszintű host-lezárást alkalmaz, ezért **az epizódonkénti szigorú háromgyűrűs host-korlátozáshoz indíts egy `rungvx` alfolyamatot epizódonként**. Ha több epizódot futtatsz egyetlen hosszú életű Go worker folyamaton belül, oszd meg egyetlen `LayerCache` példányt (`v0.25+` tartós `.erofs.id` ellenőrzési gyorsítótárazás), és állítsd be a `DisableHostLockdown: true` értéket:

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

	// 1. Az aranyszínű ext4lite kötet reflink klónozása
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Epizódonkénti falióra-időkorlát alkalmazása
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
		// Szükséges, ha több epizódot futtatunk egy host folyamaton belül
		// (epizódonkénti teljes háromgyűrűs host-lezáráshoz rungvx-et indíts epizódonként).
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
				SizeBytes: 10 << 30, // 10 GiB növekedési korlát
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // 4 GiB korlát
			CPUMillis:   2000,    // 2,0 CPU
			PidsLimit:   512,     // 512 vendég task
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

## Agent RL homokozó futtatókörnyezetek összehasonlítása

| Mutató / követelmény                                      | Megosztott host `dockerd`         | Privilegizált `docker:dind` | Firecracker / KVM MicroVM       | Szokásos `gVisor` (`runsc`)        | `gvx` (`rungvx` / `pkg/gvx`)                                 |
| :-------------------------------------------------------- | :-------------------------------- | :-------------------------- | :------------------------------ | :--------------------------------- | :----------------------------------------------------------- |
| **Host `root` vagy `--privileged` szükséges**             | Igen (`docker.sock` = root)       | Igen (`--privileged`)       | `/dev/kvm` + `TAP` beállítás szükséges | Igen (vagy `userns` + `mount`)     | **Nem (egyetlen jogosultság nélküli folyamat)**              |
| **Jogosultság nélküli K8s podokban / meglévő `runsc` alatt működik** | Nem                    | Nem                         | Nem (nincs `/dev/kvm`)          | Hibás (`EBUSY` beágyazott seccompnál) | **Igen (automatikus futex-ciklus tartalék megoldással)**     |
| **Belső `docker build` és `docker compose` támogatása**   | Host daemont használ               | Igen                        | Igen                            | Host DinD hangolás nélkül hibás    | **Igen (`overlayfs` `ext4lite` fölött)**                     |
| **Epizódonkénti hálózati izoláció**                       | Megosztott `docker0` / `xtables` zár | Külön névtér              | Külön VM hálózati interfész     | Külön netns                        | **Izolált `netstack` + host NAT szabályzat**                 |
| **Meleg epizódvisszaállítás késleltetése (`env.reset()`)** | 5 s és 30 s között (konténer/kötet törlés) | 10 s és 60 s között (hideg daemon) | ~150 ms (VM-pillanatkép)   | 5 s és 20 s között                 | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**   |
| **Platformfüggetlen helyi fejlesztés (Windows / macOS / Linux)** | Linux VM szükséges          | Linux VM szükséges          | Csak Linux KVM                  | Csak Linux                         | **Natív támogatás Windowson, macOS-en, Linuxon és Androidon** |

---

## További olvasnivalók ebben a sorozatban

1. **[gvx: Linux konténerek, Docker és Kubernetes futtatása egyetlen jogosultság nélküli folyamatban](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: A `gvx` teljes architekturális áttekintése Windowson (`whpx`, `systrap`), macOS-en (`hvf`) és Linuxon (`systrap`).
2. **[Docker, docker build és docker compose futtatása root vagy user namespace nélkül](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Gyors, 3 lépéses indítási és hibaelhárítási útmutató arra az esetre, ha a `sudo`, az `unshare(CLONE_NEWUSER)`, a `mount(2)` és a `/dev/fuse` le van tiltva.
3. **[Docker-in-Docker futtatása gVisorban és beágyazott sandboxokban a gvx segítségével](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Részletes elemzés arról, miért hibásodik meg a `docker.io` és a beágyazott `runsc` a `gVisor` (`runsc`) belsejében, és hogyan vált a `gvx` az `_RUN_SYSCALL_LOOP` futex-ciklusra `EBUSY` esetén.
4. **[Gyors, izolált Docker környezetek AI ügynökök RL rolloutjaihoz a gvx-szel](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (ez a bejegyzés)
