---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Ambientes Docker Rápidos e Isolados para Rollouts de RL de Agentes de IA com gvx
description: Como executar com segurança centenas de ambientes Docker e Kubernetes paralelos, fortemente isolados e sem privilégios para SWE-bench e rollouts de reinforcement learning de agentes de codificação com reinicializações de volumes copy-on-write ext4lite em 100 milissegundos.
language: pt
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## O Gargalo de Segurança e Infraestrutura em Rollouts de RL de Agentes de Codificação

O treinamento e a avaliação de agentes de engenharia de software em benchmarks e frameworks de reinforcement learning (RL), tais como **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** e **OpenHands**, exigem a execução de milhares de rollouts concorrentes de **código não confiável gerado por LLM**. Em tarefas reais de engenharia de software, um agente não se limita a editar arquivos de texto: ele executa `docker build`, inicializa bancos de dados e microsserviços por meio de `docker compose`, executa suítes de testes de integração e inspeciona logs de contêineres.

Em escala de rollout (de 128 a 1.024 episódios concorrentes por cluster), a infraestrutura de contêineres existente enfrenta quatro gargalos sistêmicos de segurança e desempenho:

1. **Contenção de Lock do `dockerd` do Host e Vazamento de Estado**: Direcionar centenas de workers de RL concorrentes para um único `/var/run/docker.sock` do host concede a cada agente acesso equivalente a root ao daemon do host, serializa a extração de camadas de imagem, esgota as alocações de sub-rede `docker0`, aciona erros `Another app is currently holding the xtables lock` no `iptables` do host e deixa contêineres órfãos entre episódios.
2. **Risco de Escape de Contêiner DinD Privilegiado**: A execução de contêineres `docker:dind` padrão exige `--privileged` (`CAP_SYS_ADMIN`), o que expõe dispositivos de bloco brutos do host, cgroup release agents e módulos do kernel a rollouts de RL não confiáveis.
3. **Restrições de Virtualização de Hardware (`/dev/kvm`)**: Runtimes de microVM (`Firecracker`, `QEMU`, `Kata Containers`) isolam kernels internos de forma limpa, mas exigem `/dev/kvm`. Pods Kubernetes padrão sem virtualização aninhada, instâncias bare-metal em nuvem nas quais o KVM está desabilitado e sandboxes `gVisor` (`runsc`) existentes não conseguem inicializar microVMs KVM.
4. **Alta Latência na Reinicialização de Episódios (`env.reset()`)**: Iniciar um ambiente `docker:dind` limpo e baixar ou descompactar imagens base para cada episódio de RL leva de 10 a 60 segundos, deixando os workers de treinamento em GPU ociosos enquanto aguardam as reinicializações de ambiente.

**[gvx](https://github.com/gfire-sigs/gvx)** (CLI `rungvx`, renomeada de `rungv` na `v0.23`, e SDK Go `z.gfire.dev/gvx/pkg/gvx`) fornece um **runtime de rollout seguro, de baixo esforço e eficiente em tokens** que resolve todos os quatro gargalos. Cada ambiente de rollout é executado como **um único processo em user-space sem privilégios e autobloqueado** (isolado pelo kernel `Sentry` do gVisor do Google, `pkg/hostlockdown` e um `netstack` em memória), cujo estado completo de `/var/lib/docker` reside dentro de **um único arquivo `.ext4` copy-on-write (`ext4lite`)**.

> **Execução de Baixo Esforço e Eficiente em Tokens para Agentes**: Quando `docker build` ou `docker compose` funciona prontamente em cada episódio (ou pode ser inicializado pelo agente em um único turno de 3 comandos via `rungvx`), os rollouts de RL não desperdiçam tokens da janela de contexto nem orçamento de etapas diagnosticando falhas de `ulimit` em `service docker start`, erros de `iptables-nft` ou rejeições de `pivot_root` do `runc`. Cada token na trajetória é direcionado à resolução da tarefa real de engenharia de software.
>
> **Segurança de Privilégio Zero para Rollouts de Agentes Não Confiáveis**: Cada episódio `gvx` bloqueia seu próprio processo no sistema operacional do host antes de executar código guest (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` no Linux, Seatbelt `deny default` no macOS, Untrusted/Restricted Token + Job Object no Windows). Mesmo que um agente de RL execute `docker run --privileged` ou comandos destrutivos `rm -rf /` dentro de seu episódio, tais operações permanecem estritamente confinadas ao kernel `Sentry` em user-space daquele episódio e ao arquivo de volume `.ext4` efêmero.

---

## Arquitetura de Rollout: Instâncias Paralelas Sem Privilégios + Snapshots Reflink

No `gvx`, cada worker de rollout é um processo comum do sistema operacional sem privilégios, com seu próprio kernel `Sentry` do gVisor, seu próprio `netstack` em user-space (`10.0.2.15/24`) e seu próprio volume de bloco `ext4lite` (`ep-N.ext4`), compartilhando simultaneamente um cache de imagens OCI `erofs` endereçável por conteúdo e somente leitura por meio do page cache do host.

![Arquitetura Paralela de Rollout de RL de Agentes com gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Por Que Volumes `ext4lite` de Arquivo Único Alteram a Economia de Reinicialização de RL

Como o sistema de arquivos `ext4lite` do `gvx` armazena um volume `ext4` completo com journaling JBD2 (incluindo os diretórios de camada `overlayfs` do Docker, atributos estendidos `trusted.overlay.*`, nós de dispositivo whiteout e metadados de imagem) dentro de um único arquivo regular do host, o gerenciamento do ciclo de vida de episódios torna-se uma única operação de arquivo:

1. **`env.reset()` em 100 Milissegundos via `cp --reflink=always`**:
   - Constrói-se um arquivo `golden-docker.ext4` uma única vez contendo imagens base pré-baixadas (`python:3.11`, `postgres:16`, `redis:7` ou imagens base `SWE-bench` específicas de tarefas).
   - No início de cada episódio de RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (em XFS, Btrfs, ZFS ou APFS do macOS) cria um clone Copy-on-Write independente em menos de 100 milissegundos sem copiar os blocos de disco subjacentes.
   - Somente os blocos de 4 KiB modificados durante aquele episódio específico consomem espaço adicional em disco, e `size=` limita o crescimento do volume por episódio para que um build descontrolado não possa preencher o disco do worker.
2. **Desmontagem Sem Resíduos (`env.close()`)**:
   - Encerrar o processo `rungvx` (`sb.Close()` em Go) e desvincular `ep-0042.ext4` recupera 100% dos processos, sockets de rede, pontos de montagem e armazenamento do episódio em cerca de 10 milissegundos. Nada é montado na tabela de montagem do kernel do host nem registrado nos cgroups do host.

---

## Fluxo de Trabalho Passo a Passo: Snapshot `.ext4` Dourado e Reinicialização Rápida de Episódio

É possível instalar o `rungvx` em cada nó worker de rollout baixando o binário pré-compilado atestado por SLSA nas [Releases do GitHub](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` e verificando `rungvx-${VERSION}-linux-amd64.tar.gz` com `--bundle "rungvx-${VERSION}.sigstore.json"`) ou executando `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Etapa 1: Criar o Volume `docker:dind` Dourado Uma Única Vez

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Inicia uma instância semente docker:dind respaldada por golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Pré-popula imagens base e cache de build dentro de golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Encerra graciosamente a instância semente para que o ext4lite descarregue e compacte a imagem
kill -INT $SEED_PID
wait $SEED_PID
```

### Etapa 2: Gerar Episódios de RL Paralelos em 100 Milissegundos

Cada worker de rollout paralelo clona `golden-docker.ext4` via reflink e inicializa uma instância `docker:dind` isolada com todas as imagens já presentes em `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clone Copy-on-Write instantâneo (~100 ms em XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Inicia episódio isolado sem privilégios com 4 GiB de RAM, 2 CPUs, limites de PID/disco e isolamento de LAN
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

# Dentro do worker de rollout, as imagens estão imediatamente disponíveis sem download da rede
docker images

# Desmontagem do episódio após o cálculo da recompensa (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Além de Clones de Disco: Checkpoints Quentes, Overlays de Volume CoW e Controle de Egress

Releases recentes do `gvx` adicionam três primitivas projetadas para frotas de avaliação de alta densidade:

- **Snapshots de Processo Quentes (`rungvx checkpoint` / `rungvx restore`)**: Pré-abra `-checkpoint-dir` e um socket de controle (`-S`) para capturar um snapshot da memória, árvore de processos, pontos de montagem e estado de rede de um sandbox ativo em um bundle e retomá-lo em um novo processo bloqueado, evitando inicializações a frio para ambientes de avaliação pré-aquecidos.
- **Overlays de Volume Copy-on-Write (`--mount type=overlay`) e Volumes Efêmeros**: Para repositórios de benchmark, conjuntos de dados ou caches de pacotes compartilhados somente leitura (mesmo em sistemas de arquivos sem suporte a reflink), centenas de workers podem compartilhar um único volume base `.ext4` somente leitura `LOCK_SH` sob um branch superior `tmpfs` efêmero ou persistente (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Mantenha `/var/lib/docker` diretamente em um volume `ext4lite` clonado por reflink para que o driver `overlayfs` interno do Docker possua um sistema de arquivos superior que não seja overlay. Utilize `--mount type=volume,ephemeral,size=4g,dst=/scratch` para discos temporários limitados e limpos automaticamente.
- **Controle em Tempo Real (`gvx-ctrl/2`) e Firewalls NAT do Host**: Anexe `-S` para executar `rungvx exec`, `cp`, `stats` e `update` em tempo real, e aplique allowlists por episódio fora do guest com `--nat-policy-file` (além de `-isolate-lan` e limites de largura de banda `--net-tx-bps`/`--net-rx-bps`).

---

## Pool de Rollout Programático Utilizando o SDK Go `z.gfire.dev/gvx/pkg/gvx`

Caso seu servidor de ambiente de RL ou harness de avaliação seja escrito em Go (ou invoque um daemon de rollout em Go via gRPC), é possível gerenciar episódios de contêineres paralelos diretamente por meio de `z.gfire.dev/gvx/pkg/gvx`. Observe o compromisso de bloqueio do host: `gvx.New` aplica, por padrão, um bloqueio irreversível em todo o processo do host; portanto, **para confinamento estrito de três anéis no host por episódio, gere um subprocesso `rungvx` por episódio**. Ao executar múltiplos episódios dentro de um único processo worker Go de longa duração, compartilhe um único `LayerCache` (cache de verificação `.erofs.id` persistente a partir da `v0.25+`) e defina `DisableHostLockdown: true`:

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

	// 1. Clona via reflink o volume ext4lite dourado
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Aplica timeout de relógio de parede por episódio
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
		// Obrigatório ao executar múltiplos episódios em um único processo do host
		// (para bloqueio completo de três anéis por episódio, gere um rungvx por episódio).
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
				SizeBytes: 10 << 30, // Limite de crescimento de 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Limite de 4 GiB
			CPUMillis:   2000,    // 2.0 CPUs
			PidsLimit:   512,     // 512 tarefas guest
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

## Comparação entre Runtimes de Sandbox para RL de Agentes

| Métrica / Requisito                                              | `dockerd` Compartilhado do Host          | `docker:dind` Privilegiado | Firecracker / KVM MicroVM         | `gVisor` Padrão (`runsc`)            | `gvx` (`rungvx` / `pkg/gvx`)                               |
| :--------------------------------------------------------------- | :--------------------------------------- | :------------------------- | :-------------------------------- | :----------------------------------- | :--------------------------------------------------------- |
| **`root` ou `--privileged` necessário no host**                  | Sim (`docker.sock` = root)               | Sim (`--privileged`)       | Exige `/dev/kvm` + config. `TAP`  | Sim (ou `userns` + `mount`)          | **Não (único processo sem privilégios)**                   |
| **Funciona em Pods K8s sem privilégios / `runsc` existente**     | Não                                      | Não                        | Não (sem `/dev/kvm`)              | Falha (`EBUSY` em seccomp aninhado)  | **Sim (fallback automático para loop futex)**              |
| **Suporta `docker build` e `docker compose` internos**           | Compartilha o daemon do host             | Sim                        | Sim                               | Falha sem ajuste DinD no host        | **Sim (`overlayfs` sobre `ext4lite`)**                     |
| **Isolamento de rede por episódio**                              | `docker0` / lock `xtables` compartilhado | Namespace separado         | NIC de VM separada                | Netns separado                       | **`netstack` isolado + política NAT do host**              |
| **Latência de reinicialização quente (`env.reset()`)**           | 5s a 30s (limpeza de contêiner/vol)      | 10s a 60s (daemon a frio)  | ~150 ms (snapshot de VM)          | 5s a 20s                             | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`** |
| **Desenvolvimento local multiplataforma (Windows/macOS/Linux)**  | Exige VM Linux                           | Exige VM Linux             | Somente Linux KVM                 | Somente Linux                        | **Nativo em Windows, macOS, Linux e Android**              |

---

## Leituras Complementares nesta Série

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Visão arquitetural completa do `gvx` em Windows (`whpx`, `systrap`), macOS (`hvf`) e Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Guia rápido de inicialização em 3 etapas e resolução de problemas quando `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` estão bloqueados.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Análise detalhada sobre o motivo pelo qual `docker.io` e `runsc` aninhado falham dentro do `gVisor` (`runsc`) e como o `gvx` recorre ao loop futex `_RUN_SYSCALL_LOOP` em caso de `EBUSY`.
4. **[Ambientes Docker Rápidos e Isolados para Rollouts de RL de Agentes de IA com gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (este artigo)
