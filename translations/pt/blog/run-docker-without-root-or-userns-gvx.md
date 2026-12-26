---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Executando Docker, docker build e docker compose sem root ou user namespaces
description: Como executar com segurança um Docker Engine completo (dockerd, BuildKit, overlayfs e docker compose) dentro de um sandbox gVisor isolado em user space como um usuário sem privilégios quando root, sudo, unshare(CLONE_NEWUSER), mount(2) e /dev/fuse estão bloqueados.
language: pt
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Solução Rápida: Docker Seguro e Sem Privilégios em Três Passos

Se você estiver trabalhando dentro de um container Linux restrito, um CI runner, um Kubernetes Pod ou um sandbox de agente de codificação de IA (como um ambiente de computação de agente em nuvem) onde `root`, `sudo`, user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` e `/dev/fuse` estão bloqueados, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renomeado de `rungv` na versão `v0.23`) é a **solução segura, de baixo esforço e eficiente em tokens** para executar um motor `docker:dind` completo em user space.

> **Solução de Baixo Esforço e Eficiente em Tokens para Agentes de Codificação de IA**: Quando um agente de codificação autônomo encontra `Cannot connect to the Docker daemon`, tentar instalar e aplicar patches em `docker.io`, `podman` ou `rootlesskit` dentro de um container restrito normalmente desperdiça **de 15 a 30 turnos de chamadas de ferramentas e dezenas de milhares de tokens de contexto** alternando entre erros de `systemctl`, `ulimit`, `iptables`, `unshare` e `runc`; apenas para falhar ou recorrer à reescrita manual de `Dockerfile`s. Com o `gvx` (`rungvx`), o agente executa **um único bootstrap determinístico de 3 passos em um único turno** e imediatamente executa os comandos padrão `docker build`, `docker run` e `docker compose` sem alterações.
>
> **Por que o `gvx` É Seguro por Design (Não É uma Solução Alternativa de Escalação de Privilégios)**: Ao contrário de montar o `/var/run/docker.sock` do host ou executar `docker run --privileged` (o que concede controle equivalente a root sobre o kernel do host), o `gvx` não contorna nem enfraquece nenhuma política de segurança do host (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor ou limites de UID não root). Em vez disso, o `rungvx` restringe seu próprio processo no host (Landlock + `PR_SET_NO_NEW_PRIVS` + allowlist rigorosa de `seccomp` BPF) e executa o `dockerd` dentro do kernel em user space seguro em relação à memória **gVisor (`Sentry`)** do Google. Todas as capabilities `UID 0` do guest, montagens `overlayfs` (`ext4lite`) e regras de `iptables` permanecem estritamente isoladas dentro do processo do sandbox.

```sh
# 1. Instalar o binário estático pré-compilado do rungvx em user space (detecta automaticamente SO/arquitetura; não requer Go toolchain)
mkdir -p ~/.local/bin ~/.gvx
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -))
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ~/.local/bin/rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ~/.local/bin/rungvx 2>/dev/null || true
rm -rf "${TMP}"

# Opcional: verifique a proveniência SLSA se a GitHub CLI (gh) estiver instalada, ou instale a partir do código-fonte com Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Iniciar docker:dind dentro do gvx com stdio desanexado (evita travamentos da ferramenta bash do agente)
#    Encaminha ~/.gvx/docker.sock (modo 0600) para a porta 2375 do guest e
#    publica dinamicamente as portas dos containers em 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Apontar a Docker CLI padrão e o Docker Compose para o socket em user space (espera limitada)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Saída: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Por que as Ferramentas Rootless Padrão Falham em Sandboxes Restritos

Quando um engenheiro ou agente de codificação autônomo precisa executar `docker build`, `docker run` ou `docker compose` dentro de um container endurecido ou de um runner multi-tenant, as soluções alternativas padrão falham em cinco barreiras distintas do kernel.

### 1. Ausência de Socket do Daemon Docker do Host (`systemctl` e `service docker start` Também Falham)

Executar `docker ps` ou `docker build` falha imediatamente quando o `/var/run/docker.sock` do host não está montado no ambiente, e tentar iniciar o `docker.io` via `systemctl` ou `service docker start` falha porque o PID 1 não é o `systemd` e `/etc/init.d/docker` atinge o limite rígido de `ulimit -n` do container:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` Bloqueia `sudo` e Utilitários Setuid

Containers endurecidos (`securityContext.allowPrivilegeEscalation: false` no Kubernetes, `--security-opt=no-new-privileges` no Docker ou sandboxes `exebox` / `bwrap`) definem o bit Linux `PR_SET_NO_NEW_PRIVS` na árvore de processos. Tentar escalar privilégios via `sudo` ou binários setuid (`newuidmap`, `newgidmap`, `fusermount3`) falha:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Políticas de Seccomp e Sysctl Bloqueiam `unshare(CLONE_NEWUSER)`

Ferramentas comercializadas como "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) ainda dependem de **user namespaces** do Linux (`CLONE_NEWUSER`). Elas falham sempre que:

- O perfil seccomp padrão do container externo bloqueia `unshare(2)` ou `clone(CLONE_NEWUSER)`.
- O Ubuntu 24.04+ habilita `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Nós Debian ou RHEL definem `kernel.unprivileged_userns_clone = 0` ou `user.max_user_namespaces = 0`.
- O `newuidmap` não consegue escrever em `/proc/self/uid_map` porque `PR_SET_NO_NEW_PRIVS` está ativo.

Os erros resultantes têm a seguinte aparência:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` e `pivot_root(2)` São Bloqueados Durante `docker build` Sem `CAP_SYS_ADMIN` do Host

Mesmo que um ambiente permita `CLONE_NEWUSER` ou que o `dockerd` seja forçado a iniciar com `--iptables=false --bridge=none --storage-driver=vfs`, executar `docker build` falha na primeira instrução `RUN` porque montar um novo `/proc` ou invocar `pivot_root(2)` dentro de um mount namespace aninhado é bloqueado:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. A Ausência de `/dev/fuse` Inviabiliza o `fuse-overlayfs`

Motores de containers rootless que não conseguem montar o `overlayfs` do kernel recorrem ao `fuse-overlayfs`. Em containers mínimos ou pods Kubernetes sem repasse do dispositivo `/dev/fuse`, o `fuse-overlayfs` falha imediatamente:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Como o `gvx` Executa `docker:dind` Completamente em User Space

O `gvx` contorna todas as cinco barreiras do kernel porque não solicita ao kernel Linux do host que crie namespaces, monte sistemas de arquivos ou configure interfaces de rede. Em vez disso, o `rungvx` executa um kernel Linux interno em user space (o `Sentry` do gVisor) e uma pilha de rede em user space (`netstack`) dentro de um único processo comum sem privilégios.

![Executando Docker-in-Docker Sem Privilégios com gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespaces e Tabela de Montagem em Memória (`VFS2`)

Quando `dockerd`, `containerd` e `runc` são executados dentro do `rungvx`, o `systrap` intercepta suas chamadas de sistema e as roteia para o kernel `Sentry` em processo em vez do kernel do host:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` e `mount(2)` operam sobre a hierarquia de tarefas em memória do Sentry e sobre a tabela de montagem `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), enquanto o processo `rungvx` no host é executado sob seu UID não privilegiado do host.

### 2. `overlayfs` Nativo em Volumes `ext4lite` de Arquivo Único

Quando você passa `-v gvx-docker:/var/lib/docker` (ou `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), o `gvx` monta seu sistema de arquivos integrado **`ext4lite`** em `/var/lib/docker`.

Como o `ext4lite` implementa um sistema de arquivos `ext4` com journaling JBD2 dentro de um único arquivo do host (`gvx-docker.ext4`) com suporte a atributos estendidos `trusted.overlay.*`, dispositivos de caractere whiteout (`0:0`), `d_type`, `RENAME_EXCHANGE` e hole punching online (`FITRIM`), o `dockerd` utiliza seu driver de armazenamento nativo **`overlayfs`** dentro do guest. Operações `docker build` em múltiplos estágios compartilham camadas Copy-on-Write sem `/dev/fuse` e sem a explosão de espaço em disco do driver de fallback `vfs` do Docker. Você pode recuperar espaço não utilizado ou limpar o estado do motor a qualquer momento com `rungvx volume compact gvx-docker` ou `rungvx volume rm gvx-docker`.

### 3. Bridge `docker0` em User Space, `iptables-legacy` e `--auto-publish`

Quando `docker:dind` inicia dentro do `gvx`:

- O `dockerd` do guest cria a bridge `docker0` (`172.17.0.1/16`), anexa pares virtuais `veth` para containers aninhados e programa cadeias `NAT` (`DOCKER`, `POSTROUTING`) e `FILTER` com correspondências `addrtype` e `conntrack` dentro do `netstack` em user space do `gvx`.
- Passar `-p unix:~/.gvx/docker.sock:2375` vincula um socket de domínio Unix do host exclusivo ao proprietário (modo `0600`) e encaminha as conexões diretamente para a porta `2375` do `dockerd` dentro do sandbox.
- Passar `--auto-publish` vincula dinamicamente cada porta de `docker run -p` e `docker compose` em `127.0.0.1:<port>` do host sob restrição do host (mantendo a porta `2375` privada). Se você preferir zero vinculações loopback após a inicialização, omita `--auto-publish` e pré-declare intervalos de portas estáticos como `-p 127.0.0.1:9000-9019:9000-9019`. Atrás de um proxy corporativo com inspeção de TLS, adicione `--host-ca-certs` para que o `dockerd` confie nas root CAs do host.

---

## Comparação com Ferramentas de Containers Existentes

| Capacidade / Restrição                                       | Docker Padrão (`dockerd`)    | Rootless Docker / Podman      | Kaniko / Buildah (Sem Privilégios) | `gvx` (`rungvx` + `docker:dind`)     |
| :----------------------------------------------------------- | :--------------------------- | :---------------------------- | :--------------------------------- | :----------------------------------- |
| **Requer `root` ou `sudo` no host**                          | Sim                          | Não                           | Não                                | **Não**                              |
| **Funciona com `PR_SET_NO_NEW_PRIVS=1`**                     | Não                          | Não (`newuidmap` falha)       | Parcial                            | **Sim**                              |
| **Funciona quando `unshare(CLONE_NEWUSER)` está bloqueado (`EPERM`)** | N/A                 | Não                           | Buildah: Não / Kaniko: Sim         | **Sim**                              |
| **Funciona sem `/dev/fuse`**                                 | Sim (usa `overlay2` do kernel) | Apenas via cópia `vfs` lenta | Sim                                | **Sim (`overlayfs` em `ext4lite`)**  |
| **Suporta `docker build` (BuildKit)**                        | Sim                          | Sim (se `userns` permitido)   | Apenas build de imagem (sem runtime) | **Sim**                            |
| **Suporta `docker run` e `docker compose up`**               | Sim                          | Sim (se `userns` permitido)   | **Não**                            | **Sim**                              |
| **Executa em Windows e macOS sem uma VM Linux**              | Não (requer WSL2 / VM)       | Não (requer VM Linux)         | Não                                | **Sim (`whpx`, `hvf`, `systrap`)**   |

---

## Requisitos Exatos do Kernel do Host no Linux

O `gvx` exige zero capabilities elevadas (`CapEff: 0000000000000000`) e zero user namespaces, e suporta páginas de host de 4 KiB e 16 KiB em `linux/amd64` e `linux/arm64`. Em um host Linux, o `rungvx` depende apenas de três primitivas padrão do kernel sem privilégios:

1. **`ptrace(PTRACE_ATTACH)` em sua própria thread filha uma vez durante a inicialização**: o `systrap` cria uma thread auxiliar stub local na inicialização, anexa-se a ela para inicializar o contexto de memória compartilhada e se desanexa. Se o host definir `kernel.yama.ptrace_scope = 3` (que desativa todo `ptrace` em todo o sistema) ou bloquear `ptrace` em um filtro seccomp externo, a inicialização do `systrap` não pode ser concluída. (Sob `yama.ptrace_scope = 1`, o padrão no Ubuntu e no Debian, o `gvx` é bem-sucedido porque o rastreamento de pai para filho é permitido.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: utilizado para interceptar chamadas de sistema do guest a partir de threads stub do container. Conforme abordado na [Parte 3 desta série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), o `gvx` funciona tanto quando `SECCOMP_FILTER_FLAG_NEW_LISTENER` está disponível quanto quando ele retorna `EBUSY` dentro de um sandbox aninhado.
3. **`mmap(..., PROT_EXEC, ...)`**: utilizado para mapear segmentos ELF do guest e o trampoline de memória compartilhada do `systrap`.

---

## Exemplo Completo: Construindo e Testando uma Aplicação Multi-Container Sem Root

O script a seguir executa um `docker build` completo e um teste de integração com dois containers (`redis` + container da aplicação) dentro de uma sessão de usuário sem privilégios:

```sh
mkdir -p ~/.gvx
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done

mkdir -p /tmp/demo-app && cd /tmp/demo-app
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN apk add --no-cache redis
CMD ["redis-cli", "-h", "cache", "ping"]
EOF

# Construir a imagem utilizando overlayfs sobre ext4lite
docker build -t demo-ping:latest .

# Criar uma rede bridge, iniciar o Redis e verificar a conectividade entre os containers
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Saída: PONG

# Limpar os containers da carga de trabalho e encerrar o sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Leitura Adicional Nesta Série

1. **[gvx: Executando Containers Linux, Docker e Kubernetes em Um Único Processo Sem Privilégios](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: visão geral arquitetural do `gvx`, seus motores de execução multiplataforma (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) e `netstack`.
2. **[Executando Docker, docker build e docker compose sem root ou user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (esta publicação)
3. **[Executando Docker-in-Docker Dentro do gVisor e de Sandboxes Aninhados com gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: como o `gvx` resolve `modprobe`, `iptables-nft`, `overlay2` em `gofer` e `SECCOMP_FILTER_FLAG_NEW_LISTENER` aninhado (`EBUSY`) dentro do `gVisor` (`runsc`).
4. **[Ambientes Docker Isolados e Rápidos para Rollouts de RL de Agentes de IA com gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: escalando ambientes paralelos de `SWE-bench` e rollout de RL com redefinições de volume `.ext4` copy-on-write em 100 milissegundos.
