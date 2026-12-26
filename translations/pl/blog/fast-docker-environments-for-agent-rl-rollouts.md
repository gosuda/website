---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Szybkie, izolowane środowiska Docker do rolloutów RL agentów AI za pomocą gvx
description: Jak bezpiecznie uruchamiać setki równoległych, silnie izolowanych, nieuprzywilejowanych środowisk Docker i Kubernetes dla SWE-bench oraz rolloutów reinforcement learning agentów programistycznych ze 100-milisekundowym resetowaniem wolumenów ext4lite w trybie copy-on-write.
language: pl
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## Wąskie gardło bezpieczeństwa i infrastruktury w rolloutach RL agentów programistycznych

Trenowanie oraz ewaluacja agentów inżynierii oprogramowania w ramach testów porównawczych i frameworków reinforcement learning (RL), takich jak **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** oraz **OpenHands**, wymaga wykonywania tysięcy równoległych rolloutów **niezaufanego kodu generowanego przez modele LLM**. W rzeczywistych zadaniach z zakresu inżynierii oprogramowania agent nie ogranicza się do edycji plików tekstowych: uruchamia polecenie `docker build`, powołuje bazy danych oraz mikroserwisy za pomocą `docker compose`, wykonuje zestawy testów integracyjnych oraz analizuje logi kontenerów.

W skali typowej dla rolloutów (od 128 do 1 024 równoległych epizodów na klaster) istniejąca infrastruktura kontenerowa napotyka cztery systemowe wąskie gardła w zakresie bezpieczeństwa i wydajności:

1. **Rywalizacja o blokady hostowego `dockerd` oraz wyciek stanu**: Kierowanie setek równoległych procesów wykonawczych RL do pojedynczego gniazda hosta `/var/run/docker.sock` zapewnia każdemu agentowi uprawnienia równoważne kontu root w stosunku do demona hosta, serializuje rozpakowywanie warstw obrazów, wyczerpuje pule podsieci `docker0`, wywołuje błędy `Another app is currently holding the xtables lock` w hostowym `iptables` oraz pozostawia osierocone kontenery między kolejnymi epizodami.
2. **Ryzyko ucieczki z uprzywilejowanego kontenera DinD**: Uruchamianie standardowych kontenerów `docker:dind` wymaga flagi `--privileged` (`CAP_SYS_ADMIN`), co naraża surowe urządzenia blokowe hosta, mechanizmy `cgroup release agents` oraz moduły jądra na kontakt z niezaufanymi rolloutami RL.
3. **Ograniczenia wirtualizacji sprzętowej (`/dev/kvm`)**: Środowiska uruchomieniowe typu microVM (`Firecracker`, `QEMU`, `Kata Containers`) zapewniają czystą izolację wewnętrznych jąder, jednak wymagają dostępu do `/dev/kvm`. Standardowe pody Kubernetes pozbawione zagnieżdżonej wirtualizacji, instancje chmurowe bare-metal z wyłączoną obsługą KVM oraz istniejące piaskownice `gVisor` (`runsc`) nie są w stanie uruchamiać maszyn microVM opartych na KVM.
4. **Wysokie opóźnienie resetowania epizodu (`env.reset()`)**: Uruchomienie czystego środowiska `docker:dind` oraz pobranie lub rozpakowanie obrazów bazowych dla każdego epizodu RL zajmuje od 10 do 60 sekund, w wyniku czego procesy trenujące na GPU pozostają bezczynne w oczekiwaniu na reset środowiska.

**[gvx](https://github.com/gfire-sigs/gvx)** (narzędzie CLI `rungvx`, przemianowane z `rungv` w wersji `v0.23`, oraz SDK dla języka Go `z.gfire.dev/gvx/pkg/gvx`) dostarcza **bezpieczne, niewymagające dużego nakładu pracy oraz oszczędne pod względem zużycia tokenów środowisko wykonawcze dla rolloutów**, które eliminuje wszystkie cztery wskazane wąskie gardła. Każde środowisko rolloutu działa jako **pojedynczy, nieuprzywilejowany, samodzielnie blokujący się proces przestrzeni użytkownika** (izolowany przez jądro gVisor `Sentry` firmy Google, pakiet `pkg/hostlockdown` oraz działający w pamięci stos sieciowy `netstack`), którego cały stan katalogu `/var/lib/docker` znajduje się wewnątrz **pojedynczego pliku `.ext4` działającego w trybie copy-on-write (`ext4lite`)**.

> **Niskonakładowe i oszczędne tokenowo wykonywanie zadań przez agentów**: Gdy polecenia `docker build` lub `docker compose` działają od razu w każdym epizodzie (albo mogą zostać uruchomione przez agenta w pojedynczej turze obejmującej trzy polecenia za pośrednictwem `rungvx`), rollouty RL nie marnują tokenów okna kontekstowego ani budżetu kroków na diagnozowanie błędów `ulimit` przy uruchamianiu `service docker start`, błędów `iptables-nft` czy odrzuceń `pivot_root` w `runc`. Każdy token w trajektorii jest przeznaczany na rozwiązanie właściwego zadania z zakresu inżynierii oprogramowania.
>
> **Bezpieczeństwo bez uprawnień dla niezaufanych rolloutów agentowych**: Każdy epizod `gvx` blokuje własny proces systemu operacyjnego hosta przed uruchomieniem kodu gościa (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` w systemie Linux, Seatbelt `deny default` w systemie macOS, Untrusted/Restricted Token + Job Object w systemie Windows). Nawet jeśli agent RL wykona polecenie `docker run --privileged` lub destrukcyjne `rm -rf /` wewnątrz swojego epizodu, operacje te pozostają ściśle ograniczone do jądra `Sentry` w przestrzeni użytkownika oraz efemerycznego pliku wolumenu `.ext4` danego epizodu.

---

## Architektura rolloutów: równoległe nieuprzywilejowane instancje i migawki reflink

W rozwiązaniu `gvx` każdy proces wykonawczy rolloutu jest zwykłym, nieuprzywilejowanym procesem systemu operacyjnego z własnym jądrem gVisor `Sentry`, własnym stosem sieciowym `netstack` w przestrzeni użytkownika (`10.0.2.15/24`) oraz własnym wolumenem blokowym `ext4lite` (`ep-N.ext4`), współdzieląc jednocześnie dostępną tylko do odczytu, adresowaną zawartością pamięć podręczną obrazów OCI w formacie `erofs` za pośrednictwem pamięci podręcznej stron hosta.

![Parallel Agent RL Rollout Architecture with gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Dlaczego jednoplikowe wolumeny `ext4lite` zmieniają ekonomię resetowania w RL

Ponieważ system plików `ext4lite` w `gvx` przechowuje cały wolumen `ext4` z dziennikiem JBD2 (w tym katalogi warstw `overlayfs` platformy Docker, rozszerzone atrybuty `trusted.overlay.*`, węzły urządzeń whiteout oraz metadane obrazów) wewnątrz jednego zwykłego pliku hosta, zarządzanie cyklem życia epizodu sprowadza się do pojedynczej operacji na pliku:

1. **100-milisekundowe `env.reset()` za pomocą `cp --reflink=always`**:
   - Plik `golden-docker.ext4` buduje się jednorazowo, umieszczając w nim wstępnie pobrane obrazy bazowe (`python:3.11`, `postgres:16`, `redis:7` lub specyficzne dla zadań obrazy bazowe `SWE-bench`).
   - Na początku każdego epizodu RL polecenie `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (w systemach plików XFS, Btrfs, ZFS lub macOS APFS) tworzy niezależnego klona w trybie Copy-on-Write w czasie poniżej 100 milisekund bez kopiowania fizycznych bloków dyskowych.
   - Dodatkową przestrzeń dyskową zajmują wyłącznie bloki o rozmiarze 4 KiB zmodyfikowane podczas danego epizodu, natomiast parametr `size=` ogranicza maksymalny przyrost wolumenu, dzięki czemu niekontrolowane budowanie obrazu nie zapełni dysku węzła wykonawczego.
2. **Sprzątanie bez pozostałości (`env.close()`)**:
   - Zakończenie procesu `rungvx` (`sb.Close()` w języku Go) i usunięcie pliku `ep-0042.ext4` odzyskuje 100% procesów, gniazd sieciowych, punktów montowania oraz przestrzeni dyskowej epizodu w czasie około 10 milisekund. W tablicy montowań jądra hosta ani w grupach cgroups hosta nigdy nie są rejestrowane żadne zasoby.

---

## Procedura krok po kroku: wzorcowa migawka `.ext4` i szybkie resetowanie epizodów

Narzędzie `rungvx` można zainstalować na każdym węźle wykonawczym rolloutów, pobierając poświadczony zgodnie ze SLSA gotowy plik binarny z [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` oraz weryfikując archiwum `rungvx-${VERSION}-linux-amd64.tar.gz` przy użyciu `--bundle "rungvx-${VERSION}.sigstore.json"`) lub wykonując polecenie `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Krok 1: Jednorazowe utworzenie wzorcowego wolumenu `docker:dind`

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Uruchomienie instancji bazowej docker:dind opartej na pliku golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Wstępne pobranie obrazów bazowych oraz zapełnienie pamięci podręcznej budowania w pliku golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Łagodne zatrzymanie instancji bazowej, aby system plików ext4lite zapisał bufor i skompresował obraz
kill -INT $SEED_PID
wait $SEED_PID
```

### Krok 2: Uruchamianie równoległych epizodów RL w 100 milisekund

Każdy równoległy proces wykonawczy rolloutu klonuje plik `golden-docker.ext4` za pomocą mechanizmu reflink i uruchamia izolowaną instancję `docker:dind`, w której wszystkie obrazy są już obecne w katalogu `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Natychmiastowy klon Copy-on-Write (~100 ms w systemach plików XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Uruchomienie izolowanego, nieuprzywilejowanego epizodu z 4 GiB RAM, 2 CPU, limitami PID/dysku oraz izolacją LAN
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

# Wewnątrz procesu wykonawczego rolloutu obrazy są natychmiast dostępne bez pobierania z sieci
docker images

# Zakończenie epizodu i zwolnienie zasobów po obliczeniu nagrody (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Poza klonowaniem dysków: ciepłe migawki checkpoint, nakładki CoW na wolumeny oraz kontrola ruchu wychodzącego

Nowsze wydania `gvx` wprowadzają trzy prymitywy zaprojektowane z myślą o klastrach ewaluacyjnych o dużej gęstości:

- **Ciepłe migawki procesów (`rungvx checkpoint` / `rungvx restore`)**: Wstępne otwarcie katalogu `-checkpoint-dir` oraz gniazda sterującego (`-S`) umożliwia wykonanie migawki pamięci, drzewa procesów, punktów montowania i stanu sieci działającej piaskownicy do pakietu oraz wznowienie jej w nowym, zablokowanym procesie, co pozwala uniknąć zimnego rozruchu wstępnie rozgrzanych środowisk ewaluacyjnych.
- **Nakładki Copy-on-Write na wolumeny (`--mount type=overlay`) oraz wolumeny efemeryczne**: W przypadku współdzielonych, dostępnych tylko do odczytu repozytoriów testowych, zbiorów danych lub pamięci podręcznych pakietów (również w systemach plików nieobsługujących mechanizmu reflink) setki procesów wykonawczych mogą współdzielić jeden wolumen bazowy `.ext4` zablokowany w trybie `LOCK_SH` do odczytu pod efemeryczną warstwą `tmpfs` lub trwałą gałęzią górną (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Sam katalog `/var/lib/docker` należy jednak utrzymywać na bezpośrednio sklonowanym przez reflink wolumenie `ext4lite`, aby wewnętrzny sterownik `overlayfs` platformy Docker dysponował górnym systemem plików niebędącym nakładką overlay. Do obsługi automatycznie czyszczonych, ograniczonych rozmiarowo dysków roboczych służy opcja `--mount type=volume,ephemeral,size=4g,dst=/scratch`.
- **Sterowanie na żywo (`gvx-ctrl/2`) oraz zapory sieciowe NAT hosta**: Dołączenie flagi `-S` pozwala uruchamiać polecenia `rungvx exec`, `cp`, `stats` oraz `update` w czasie rzeczywistym, natomiast flaga `--nat-policy-file` umożliwia egzekwowanie list dozwolonych adresów dla każdego epizodu poza środowiskiem gościa (w połączeniu z `-isolate-lan` oraz limitami przepustowości `--net-tx-bps`/`--net-rx-bps`).

---

## Programowa pula rolloutów z użyciem SDK Go `z.gfire.dev/gvx/pkg/gvx`

Jeżeli serwer środowisk RL lub narzędzie ewaluacyjne jest napisane w języku Go (bądź wywołuje demona rolloutów w Go za pośrednictwem gRPC), równoległymi epizodami kontenerowymi można zarządzać bezpośrednio poprzez pakiet `z.gfire.dev/gvx/pkg/gvx`. Należy zwrócić uwagę na kompromis związany z blokadą hosta: funkcja `gvx.New` domyślnie nakłada nieodwracalną blokadę hosta na cały proces, dlatego **w celu uzyskania ścisłej, trójwarstwowej izolacji hosta dla każdego epizodu należy uruchamiać oddzielny podproces `rungvx` na epizod**; natomiast podczas uruchamiania wielu epizodów w ramach jednego długotrwałego procesu roboczego w Go należy współdzielić jedną instancję `LayerCache` (z wprowadzonym w wersji `v0.25+` trwałym buforowaniem weryfikacji `.erofs.id`) oraz ustawić opcję `DisableHostLockdown: true`:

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

	// 1. Klonowanie wzorcowego wolumenu ext4lite za pomocą mechanizmu reflink
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Zastosowanie limitu czasu rzeczywistego dla pojedynczego epizodu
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
		// Wymagane podczas uruchamiania wielu epizodów w jednym procesie hosta
		// (w celu uzyskania pełnej trójwarstwowej blokady hosta dla każdego epizodu należy uruchamiać oddzielny proces rungvx).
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
				SizeBytes: 10 << 30, // Limit przyrostu rozmiaru: 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Limit pamięci: 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 zadań gościa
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

## Porównanie środowisk piaskownicowych dla rolloutów RL agentów

| Metryka / Wymaganie                                               | Współdzielony hostowy `dockerd`       | Uprzywilejowany `docker:dind` | Firecracker / KVM MicroVM          | Standardowy `gVisor` (`runsc`)            | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :---------------------------------------------------------------- | :------------------------------------ | :---------------------------- | :--------------------------------- | :---------------------------------------- | :---------------------------------------------------------- |
| **Wymagany `root` hosta lub `--privileged`**                      | Tak (`docker.sock` = root)            | Tak (`--privileged`)          | Wymaga `/dev/kvm` + konfiguracji `TAP` | Tak (lub `userns` + `mount`)              | **Nie (pojedynczy nieuprzywilejowany proces)**              |
| **Działanie w nieuprzywilejowanych podach K8s / wewnątrz `runsc`** | Nie                                   | Nie                           | Nie (brak `/dev/kvm`)              | Błąd (`EBUSY` przy zagnieżdżonym seccomp) | **Tak (automatyczny powrót do pętli futex)**                |
| **Obsługa wewnętrznych `docker build` i `docker compose`**        | Współdzieli demona hosta              | Tak                           | Tak                                | Błąd bez strojenia hostowego DinD         | **Tak (`overlayfs` na `ext4lite`)**                         |
| **Izolacja sieciowa dla każdego epizodu**                         | Wspólna blokada `docker0` / `xtables` | Oddzielna przestrzeń nazw     | Oddzielny interfejs NIC VM         | Oddzielny netns                           | **Izolowany `netstack` + polityka NAT hosta**               |
| **Opóźnienie ciepłego resetu epizodu (`env.reset()`)**            | 5 s do 30 s (czyszczenie kont./wol.)  | 10 s do 60 s (zimny demon)    | ~150 ms (migawka VM)               | 5 s do 20 s                               | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**  |
| **Wieloplatformowy rozwój lokalny (Windows / macOS / Linux)**     | Wymaga maszyny wirtualnej Linux       | Wymaga maszyny wirtualnej Linux | Wyłącznie Linux KVM                | Wyłącznie Linux                           | **Natywnie w Windows, macOS, Linux oraz Android**           |

---

## Dalsza lektura w tej serii

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Kompletne omówienie architektury `gvx` w systemach Windows (`whpx`, `systrap`), macOS (`hvf`) oraz Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Szybki przewodnik uruchomieniowy w 3 krokach oraz rozwiązywanie problemów, gdy `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` oraz `/dev/fuse` są zablokowane.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Szczegółowa analiza przyczyn niepowodzenia działania `docker.io` oraz zagnieżdżonego `runsc` wewnątrz `gVisor` (`runsc`), a także sposobu, w jaki `gvx` przełącza się na pętlę futex `_RUN_SYSCALL_LOOP` po wystąpieniu błędu `EBUSY`.
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (niniejszy wpis)
