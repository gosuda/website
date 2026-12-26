---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Medii Docker izolate și rapide pentru AI Agent RL Rollouts cu gvx
description: Cum să rulezi în siguranță sute de medii paralele, puternic izolate și fără privilegii Docker și Kubernetes pentru SWE-bench și pentru rollout-urile de reinforcement learning ale agenților de programare, cu resetări de volume ext4lite de tip copy-on-write în 100 de milisecunde.
language: ro
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Blocajul de securitate și infrastructură în rollout-urile RL ale agenților de programare

Antrenarea și evaluarea agenților de inginerie software pe benchmark-uri și pe framework-uri de reinforcement learning (RL), precum **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** și **OpenHands**, necesită executarea a mii de rollout-uri concurente de **cod nesigur, generat de LLM**. În sarcinile reale de inginerie software, un agent nu se limitează la editarea fișierelor text: el rulează `docker build`, pornește baze de date și microservicii prin `docker compose`, execută suite de teste de integrare și inspectează jurnalele containerelor.

La scara rollout-urilor (128 până la 1.024 de episoade concurente per cluster), infrastructura de containere existentă se confruntă cu patru blocaje sistemice de securitate și performanță:

1. **Blocarea (lock contention) `dockerd` de pe gazdă și scurgerea stării**: Direcționarea a sute de workeri RL concurenți către un singur `/var/run/docker.sock` al gazdei oferă fiecărui agent acces echivalent cu cel de root la daemonul gazdei, serializează extragerea straturilor de imagini, epuizează alocările de subrețea ale `docker0`, declanșează erorile `Another app is currently holding the xtables lock` în `iptables` al gazdei și lasă containere orfane între episoade.
2. **Riscul de evadare din container la DinD privilegiat**: Rularea containerelor standard `docker:dind` necesită `--privileged` (`CAP_SYS_ADMIN`), ceea ce expune dispozitivele bloc brute ale gazdei, agenții de eliberare cgroup și modulele kernel către rollout-urile RL nesigure.
3. **Constrângerile virtualizării hardware (`/dev/kvm`)**: Runtime-urile MicroVM (`Firecracker`, `QEMU`, `Kata Containers`) izolează curat kernelurile interne, dar necesită `/dev/kvm`. Podurile Kubernetes standard fără virtualizare imbricată, instanțele cloud bare-metal unde KVM este dezactivat și sandbox-urile `gVisor` (`runsc`) existente nu pot lansa microVM-uri KVM.
4. **Latența lentă a resetării episodului (`env.reset()`)**: Pornirea unui mediu `docker:dind` nou și extragerea sau dezambalarea imaginilor de bază pentru fiecare episod RL durează între 10 și 60 de secunde, lăsând workerii GPU de antrenare inactivi în timp ce așteaptă resetările mediilor.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI-ul `rungvx`, redenumit din `rungv` în `v0.23`, și SDK-ul Go `z.gfire.dev/gvx/pkg/gvx`) oferă un **runtime de rollout sigur, cu efort redus și eficient din punct de vedere al tokenilor**, care rezolvă toate cele patru blocaje. Fiecare mediu de rollout rulează ca **un singur proces user-space nepriviligiat, auto-blocat** (izolat de kernelul Sentry gVisor al Google, de `pkg/hostlockdown` și de un `netstack` în memorie), al cărui întreg stat `/var/lib/docker` se află într-un **singur fișier copy-on-write `.ext4` (`ext4lite`)**.

> **Execuție cu efort redus și eficientă din punct de vedere al tokenilor pentru agenți**: Atunci când `docker build` sau `docker compose` funcționează din prima în fiecare episod (sau poate fi inițializat de agent într-un singur tur de 3 comenzi prin `rungvx`), rollout-urile RL nu consumă tokeni din fereastra de context sau bugete de pași pentru depanarea eșecurilor `service docker start` `ulimit`, a erorilor `iptables-nft` sau a respingerilor `pivot_root` ale `runc`. Fiecare token din traiectorie este dedicat rezolvării sarcinii reale de inginerie software.
>
> **Securitate fără privilegii pentru rollout-urile nesigure ale agenților**: Fiecare episod `gvx` își blochează propriul proces de sistem de operare gazdă înainte de a rula codul oaspete (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp` BPF pe Linux, Seatbelt `deny default` pe macOS, Untrusted/Restricted Token + Job Object pe Windows). Chiar dacă un agent RL execută `docker run --privileged` sau comenzi distructive `rm -rf /` în cadrul episodului, aceste operațiuni rămân strict confinate în kernelul user-space `Sentry` al episodului și în fișierul volum `.ext4` efemer.

---

## Arhitectura rollout-ului: instanțe paralele nepriviligiate + snapshot-uri reflink

În `gvx`, fiecare worker de rollout este un proces obișnuit de sistem de operare, nepriviligiat, cu propriul kernel gVisor `Sentry`, propriul `netstack` user-space (`10.0.2.15/24`) și propriul volum bloc `ext4lite` (`ep-N.ext4`), partajând în același timp o cache de imagini OCI `erofs` read-only, adresabilă prin conținut, prin page cache-ul gazdei.

![Arhitectura rollout-urilor RL paralele ale agenților cu gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### De ce volumele `ext4lite` dintr-un singur fișier schimbă economia resetării RL

Deoarece filesystemul `ext4lite` al `gvx` stochează un întreg volum `ext4` cu jurnal JBD2 (inclusiv directoarele straturilor `overlayfs` ale Docker, atributele extinse `trusted.overlay.*`, nodurile de dispozitiv whiteout și metadatele imaginilor) într-un singur fișier obișnuit de pe gazdă, gestionarea ciclului de viață al episodului devine o singură operație pe fișier:

1. **Resetare `env.reset()` în 100 de milisecunde prin `cp --reflink=always`**:
   - Construiți o singură dată un fișier `golden-docker.ext4` care conține imaginile de bază preextrase (`python:3.11`, `postgres:16`, `redis:7` sau imaginile de bază specifice sarcinilor `SWE-bench`).
   - La începutul fiecărui episod RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (pe XFS, Btrfs, ZFS sau macOS APFS) creează în mai puțin de 100 de milisecunde o clonă Copy-on-Write independentă, fără a copia blocurile de disc subiacente.
   - Doar blocurile de 4 KiB modificate în timpul acelui episod specific consumă spațiu suplimentar pe disc, iar `size=` limitează creșterea volumului per episod, astfel încât o compilare defectuoasă să nu poată umple discul workerului.
2. **Dezafectare fără reziduuri (`env.close()`)**:
   - Terminarea procesului `rungvx` (`sb.Close()` în Go) și ștergerea `ep-0042.ext4` recuperează 100% din procesele, socket-urile de rețea, montările și stocarea episodului în aproximativ 10 milisecunde. Nimic nu este montat în tabela de montări a kernelului gazdei și nimic nu este înregistrat în cgroup-urile gazdei.

---

## Flux de lucru pas cu pas: snapshot `.ext4` de referință și resetare rapidă a episodului

Puteți instala `rungvx` pe fiecare nod worker de rollout fie descărcând binarul prebuilt atestat SLSA din [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` și verificând `rungvx-${VERSION}-linux-amd64.tar.gz` cu `--bundle "rungvx-${VERSION}.sigstore.json"`), fie rulând `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Pasul 1: Creați volumul de referință `docker:dind` o singură dată

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Pornește o instanță seed docker:dind susținută de golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Preîncarcă imaginile de bază și cache-ul de build în golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Oprește elegant instanța seed, astfel încât ext4lite să scrie datele pe disc și să compacteze imaginea
kill -INT $SEED_PID
wait $SEED_PID
```

### Pasul 2: Lansați episoade RL paralele în 100 de milisecunde

Fiecare worker de rollout paralel clonează `golden-docker.ext4` prin reflink și pornește o instanță `docker:dind` izolată, cu toate imaginile deja prezente în `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clonă Copy-on-Write instantanee (~100 ms pe XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Lansează episodul izolat, nepriviligiat, cu 4 GiB RAM, 2 CPU-uri, limite PID/disc și izolare LAN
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

# În interiorul workerului de rollout, imaginile sunt disponibile imediat, fără descărcare din rețea
docker images

# Dezafectarea episodului după calcularea recompensei (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Dincolo de clonele de disc: checkpoint-uri calde, suprapuneri de volume CoW și control al egress-ului

Versiunile recente `gvx` adaugă trei primitive destinate flotelor de evaluare cu densitate mare:

- **Snapshot-uri de proces calde (`rungvx checkpoint` / `rungvx restore`)**: Deschideți în prealabil `-checkpoint-dir` și un socket de control (`-S`) pentru a salva în tot bundle-ul memoria, arborele de procese, montările și starea rețelei unui sandbox activ și pentru a-l relua într-un proces nou, blocat (evitând astfel pornirea la rece pentru mediile de evaluare preîncălzite).
- **Suprapuneri de volume Copy-on-Write (`--mount type=overlay`) și volume efemere**: Pentru repository-uri de benchmark, seturi de date sau cache-uri de pachete partajate read-only (chiar și pe filesystemuri fără suport reflink), sute de workeri pot partaja un singur volum de bază `.ext4` read-only, cu `LOCK_SH`, sub un `tmpfs` efemer sau un strat superior persistent (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Păstrați `/var/lib/docker` pe un volum `ext4lite` reflinkat direct, astfel încât driverul `overlayfs` intern al Docker să dispună de un filesystem superior care nu este overlay. Folosiți `--mount type=volume,ephemeral,size=4g,dst=/scratch` pentru discuri scratch limitate și curățate automat.
- **Control live (`gvx-ctrl/2`) și firewall-uri NAT pe gazdă**: Atașați `-S` pentru a rula `rungvx exec`, `cp`, `stats` și `update` în timp real și aplicați liste de permise per episod în afara oaspetelui, cu `--nat-policy-file` (plus `-isolate-lan` și plafoanele de lățime de bandă `--net-tx-bps`/`--net-rx-bps`).

---

## Pool programatic de rollout folosind SDK-ul Go `z.gfire.dev/gvx/pkg/gvx`

Dacă serverul de mediu RL sau harnessul de evaluare este scris în Go (sau apelează un daemon de rollout Go prin gRPC), puteți gestiona episoadele de containere paralele direct prin `z.gfire.dev/gvx/pkg/gvx`. Rețineți compromisul privind blocarea gazdei: `gvx.New` aplică implicit o blocare ireversibilă a gazdei la nivel de proces, deci **pentru o izolare strictă pe trei inele a gazdei per episod, lansați câte un subproces `rungvx` pentru fiecare episod**; atunci când rulați mai multe episoade în interiorul unui singur proces Go de lungă durată, partajați un singur `LayerCache` (cache persistent de verificare `.erofs.id` din `v0.25+`) și setați `DisableHostLockdown: true`:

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

	// 1. Clonează prin reflink volumul ext4lite de referință
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Aplică un timeout de ceas per episod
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
		// Necesar atunci când rulați mai multe episoade într-un singur proces gazdă
		// (pentru blocarea completă pe trei inele a gazdei per episod, lansați rungvx pentru fiecare episod).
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
				SizeBytes: 10 << 30, // plafon de creștere de 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // plafon de 4 GiB
			CPUMillis:   2000,    // 2,0 CPU-uri
			PidsLimit:   512,     // 512 de task-uri ale oaspetelui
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

## Comparație a runtime-urilor de sandbox pentru agenții RL

| Metrică / Cerință                                         | `dockerd` partajat pe gazdă       | `docker:dind` privilegiat | Firecracker / KVM MicroVM      | `gVisor` standard (`runsc`)       | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :-------------------------------------------------------- | :-------------------------------- | :----------------------- | :----------------------------- | :-------------------------------- | :--------------------------------------------------------- |
| **Necesită `root` pe gazdă sau `--privileged`**           | Da (`docker.sock` = root)         | Da (`--privileged`)      | Necesită `/dev/kvm` + configurare `TAP` | Da (sau `userns` + `mount`) | **Nu (un singur proces nepriviligiat)**                    |
| **Funcționează în Pod-uri K8s nepriviligiate / în `runsc` existent** | Nu                     | Nu                       | Nu (fără `/dev/kvm`)           | Eșuează (`EBUSY` la seccomp imbricat) | **Da (revenire automată la bucla futex)**              |
| **Suportă `docker build` și `docker compose` interne**    | Partajează daemonul gazdei        | Da                       | Da                             | Eșuează fără reglaj DinD pe gazdă | **Da (`overlayfs` pe `ext4lite`)**                         |
| **Izolare de rețea per episod**                           | `docker0` partajat / blocare `xtables` | Namespace separat   | NIC VM separat                 | netns separat                     | **`netstack` izolat + politică NAT a gazdei**              |
| **Latența resetării calde a episodului (`env.reset()`)**  | 5 s până la 30 s (curățare containere/volume) | 10 s până la 60 s (daemon la rece) | ~150 ms (snapshot VM) | 5 s până la 20 s | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Dezvoltare locală multiplatformă (Windows / macOS / Linux)** | Necesită VM Linux            | Necesită VM Linux        | Doar KVM pe Linux              | Doar Linux                        | **Nativ pe Windows, macOS, Linux și Android**              |

---

## Lecturi suplimentare din această serie

1. **[gvx: Rularea containerelor Linux, Docker și Kubernetes într-un singur proces nepriviligiat](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Parcurgere arhitecturală completă a `gvx` pe Windows (`whpx`, `systrap`), macOS (`hvf`) și Linux (`systrap`).
2. **[Rularea Docker, docker build și docker compose fără root sau user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Ghid rapid de inițializare în 3 pași și de depanare, pentru situațiile în care `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` și `/dev/fuse` sunt blocate.
3. **[Rularea Docker-in-Docker în gVisor și în sandbox-uri imbricate cu gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Analiză detaliată a motivelor pentru care `docker.io` și `runsc` imbricat eșuează în interiorul `gVisor` (`runsc`) și a modului în care `gvx` revine la bucla futex `_RUN_SYSCALL_LOOP` la `EBUSY`.
4. **[Medii Docker izolate și rapide pentru rollout-urile RL ale agenților AI cu gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (această postare)
