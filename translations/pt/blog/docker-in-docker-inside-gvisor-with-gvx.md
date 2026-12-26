---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Executando Docker-in-Docker no Interior do gVisor e em Sandboxes Aninhados com gvx
description: Por que a instalação de docker.io ou o aninhamento de runsc dentro de um contêiner gVisor falha em modprobe, iptables-nft, overlay2, cgroups e seccomp EBUSY, e como o gvx executa de forma segura o docker:dind aninhado em um kernel isolado em espaço de usuário sem --privileged.
language: pt
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Solução Rápida: Executando `docker:dind` de Forma Segura no Interior de um Sandbox `gVisor` (`runsc`) Não Privilegiado

Ambientes de computação em nuvem para agentes de IA (como os sandboxes do Google Agent Compute Engine), implantações Kubernetes `agent-sandbox` (`RuntimeClass: gvisor`) e infraestruturas de avaliação de aprendizado por reforço isolam cargas de trabalho não confiáveis dentro de contêineres **gVisor (`runsc`)** especificamente para proteger o kernel do host. Quando uma carga de trabalho dentro de um contêiner `runsc` padrão não privilegiado tenta instalar `docker.io` ou `docker-ce` via `apt-get`, iniciar `service docker start` ou `dockerd` e executar `docker build`, a operação falha mesmo que disponha de privilégios de `root` (`UID 0`) no interior do contêiner.

Com o **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renomeado de `rungv` na versão `v0.23`), é possível executar de forma **segura** `docker:dind`, `docker build` e `docker compose` diretamente dentro de um contêiner `gVisor` (`runsc`) não privilegiado (ou aninhar `gvx` dentro de `gvx`) **sem enfraquecer a `RuntimeClass` externa, sem expor sockets do host e sem conceder `--privileged`**.

> **Solução de Baixo Esforço e Eficiente em Tokens para Agentes de IA**: No interior de um ambiente de agente em nuvem sustentado por gVisor, tentar instalar `docker.io` e contornar manualmente erros de `ulimit` em `/etc/init.d/docker`, falhas de `iptables-nft`, negações de raw socket em `iptables-legacy`, erros de montagem `overlay2` e travamentos de `runc` / `pivot_root` durante `docker build` costuma consumir **mais de 20 turnos de chamadas de ferramentas e dezenas de milhares de tokens** antes de falhar completamente. O `gvx` (`rungvx`) constitui uma **solução substituta de baixo esforço e eficiente em tokens**: o agente executa 3 comandos em um único turno para iniciar um daemon Docker funcional em espaço de usuário e imediatamente executa `docker build` e `docker compose` sem modificar os arquivos do projeto.
>
> **Preservação e Fortalecimento do Isolamento do Sandbox Externo**: A execução do `rungvx` dentro do `runsc` não contorna uma única restrição imposta pelo sandbox `gVisor` externo. Em vez disso, o `gvx` cria um segundo kernel gVisor `Sentry` aninhado em espaço de usuário, com seu próprio `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), sua própria `netstack` em memória e um volume `ext4lite` em arquivo único. O `dockerd` e os contêineres `runc` internos ficam submetidos a um sandbox duplo: suas chamadas de sistema, montagens e pacotes brutos jamais deixam o kernel interno em espaço de usuário do `gvx`.

```sh
# 1. Instalar um binário rungvx pré-compilado e estaticamente vinculado dentro do gVisor (sem necessidade do toolchain Go)
mkdir -p ~/.local/bin ~/.gvx
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-linux-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | sha256sum -c -)
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-linux-${ARCH}/rungvx" ~/.local/bin/rungvx
rm -rf "${TMP}"
# Alternativa (caso o Go 1.27.4+ esteja instalado):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Iniciar docker:dind aninhado com stdio desacoplado (evita bloqueios da ferramenta bash do agente)
#    Dica: adicione -lockdown=false se um runsc externo mais antigo rejeitar empilhamento aninhado de Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Executar builds e contêineres Docker padrão contra o socket interno do gvx (espera limitada)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Saída: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Cinco Razões pelas Quais a Instalação Direta do Docker Falha no Interior do `gVisor` (`runsc`)

Quando um usuário ou agente de codificação de IA executa `apt-get install -y docker.io` (ou `docker-ce`) dentro de um contêiner `runsc` padrão e tenta iniciar o `dockerd`, depara-se com cinco barreiras técnicas sequenciais.

### 1. Falhas no Script de Inicialização (`systemctl` / `service docker start` `ulimit`) e em Módulos do Kernel (`modprobe`)

Após executar `apt-get install -y docker.io` (ou `docker-ce`), a tentativa de iniciar o daemon por meio de `systemctl start docker` ou `service docker start` falha imediatamente porque o PID 1 não é o `systemd` e `/etc/init.d/docker` tenta elevar `ulimit -n` acima do limite rígido `RLIMIT_NOFILE` do sandbox. Quando o `dockerd` é então invocado diretamente, os scripts de inicialização chamam `modprobe` para carregar `overlay`, `bridge`, `br_netfilter`, `ip_tables` e `nf_nat` contra a versão virtual do kernel do gVisor (`4.4.0`, ou `4.19.0-gvisor` em versões mais recentes do gVisor), a qual não possui diretório `/lib/modules/<release>`:

```text
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
level=warning msg="Running modprobe bridge br_netfilter failed with message: modprobe: WARNING: Module bridge not found in directory /lib/modules/4.4.0\nmodprobe: WARNING: Module br_netfilter not found in directory /lib/modules/4.4.0\n, error: exit status 1"
modprobe: FATAL: Module overlay not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module br_netfilter not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module ip_tables not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module nf_nat not found in directory /lib/modules/4.4.0
```

### 2. `iptables-nft` (Netlink `nf_tables`), Negações de Raw Socket em `iptables-legacy` e Falhas na Bridge `docker0`

No Ubuntu 22.04, Ubuntu 24.04 e Debian 11/12, `apt-get install docker.io` seleciona `iptables-nft` (sustentado pelo subsistema netlink `nf_tables`) como a alternativa padrão para `/usr/sbin/iptables`. Ademais, mesmo que o usuário ou agente alterne para `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), os sandboxes gVisor padrão não privilegiados (`--net-raw=false`) rejeitam sockets `AF_INET, SOCK_RAW` com `EPERM`, fazendo com que `iptables-legacy` falhe com `Permission denied (you must be root)` mesmo durante a execução como `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Falha do `overlay2` em Rootfs `gofer` / `9p` e Esgotamento de Disco com `vfs`

A menos que o administrador do `runsc` externo tenha pré-configurado explicitamente uma montagem dedicada `tmpfs` ou filestore em `/var/lib/docker`, o sistema de arquivos raiz do contêiner é sustentado pelo `gofer` (`9p`/`lisafs`) do gVisor ou por uma montagem overlay aninhada. A montagem de `overlay2` sobre `/var/lib/docker` falha:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Quando usuários ou agentes tentam contornar esse erro iniciando `dockerd --storage-driver=vfs`, o Docker desativa completamente o compartilhamento de camadas Copy-on-Write. Cada instrução `RUN` em um `Dockerfile` realiza uma cópia recursiva completa (`dirCopy`) de todo o sistema de arquivos raiz, multiplicando uma imagem de 500 MB ao longo de 10 etapas de build em 5 GB de gravações e encerrando o sandbox com `no space left on device` ou com tempo limite esgotado de I/O.

### 4. Falhas de `docker build` (BuildKit) e do `runc` Aninhado (`pivot_root`, `/proc`, Cgroups e DNS)

Mesmo que o `dockerd` seja forçado a iniciar com `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, a tentativa de executar **`docker build -t app .`** ou `docker run` falha imediatamente quando o BuildKit ou o `runc` instancia o contêiner de build:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
docker: Error response from daemon: failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process:
error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
error during container init: error mounting "cgroup" to rootfs at "/sys/fs/cgroup": mount cgroup:/sys/fs/cgroup/cpuset (via /proc/self/fd/6), flags: 0xf, data: cpuset: operation not permitted
cgroups: cgroup mountpoint does not exist: unknown
runc create failed: systemd not running on this host: cannot use systemd cgroup manager
error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
error during container init: error loading seccomp filter into kernel: operation not permitted
Temporary failure resolving 'deb.debian.org'
Temporary failure resolving 'archive.ubuntu.com'
```

### 5. O `runsc` Aninhado Falha com `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Se um usuário tentar executar outra instância de `runsc` dentro de `runsc` utilizando a plataforma `systrap`, a inicialização é abortada imediatamente:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Tanto o kernel Linux quanto o gVisor Sentry permitem **no máximo um** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) por hierarquia de tarefas. Como o sandbox externo já detém esse slot de listener, a chamada `seccomp(2)` interna retorna `EBUSY` (`device or resource busy`).

---

## Como o `gvx` Resolve a Execução Aninhada no Interior do `gVisor`

O `gvx` resolve todas as cinco barreiras dentro de seu próprio kernel em espaço de usuário e camada de plataforma, permitindo que o `rungvx` seja executado dentro de um contêiner `gVisor` (`runsc`) externo ou até mesmo recursivamente dentro de outro contêiner `gvx` (`gvx` em `gvx`).

![Execução Aninhada do gvx no Interior do gVisor Externo](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Fallback Automático do `systrap` de `EBUSY` para o Loop Futex `_RUN_SYSCALL_LOOP`

No `systrap` do Linux, cada subprocesso stub executa dois tipos de threads:

- **Threads de execução guest (`sysmsg`)**: Interceptam chamadas de sistema guest via `SECCOMP_RET_TRAP` (`SIGSYS`) e trampolins `jmp rel32` com patch binário (`syshandler`), trocando o estado dos registradores com o Sentry por meio de memória compartilhada e `SYS_FUTEX`.
- **Uma `syscallThread` stub (`syscall_thread.go`)**: Executa chamadas de sistema do espaço de endereçamento (`mmap`, `munmap`, `clone`) dentro do subprocesso stub em nome do Sentry.

No gVisor upstream, `syscallThread` suporta dois modos de ativação em `stub_amd64.s` e `stub_arm64.s`:

1. **Loop Seccomp User-Notify (`_RUN_SECCOMP_LOOP = 6`, quando `t.seccompNotify != nil`)**: Durante `syscallThread.init()`, `t.installSeccompNotify()` instala um listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`) para que o Sentry possa despachar requisições via `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` e `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Loop de Syscall Futex (`_RUN_SYSCALL_LOOP = 5`, quando `t.seccompNotify == nil`)**: A `syscallThread` executa `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), aguardando em `SYS_FUTEX` (`FUTEX_WAIT`) sobre a região compartilhada de 2 páginas composta por `syscallSentryMessage` (`PROT_READ` no stub) e `syscallStubMessage` (`PROT_READ | PROT_WRITE` no stub).

O gVisor upstream chama incondicionalmente `t.installSeccompNotify()` sempre que `seccompNotifyIsSupported` é verdadeiro e aborta a criação do stub caso `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` retorne `EBUSY`.

No `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` e `syscall_thread.go`), `syscallThread.init()` chama `t.installSeccompNotifyIfFree()`:

```go
// pkg/sentry/platform/systrap/seccomp_notify_xplat.go
var seccompNotifyBusy atomic.Bool

func (t *syscallThread) installSeccompNotifyIfFree() (*os.File, error) {
	if seccompNotifyBusy.Load() {
		return nil, nil
	}
	f, err := t.installSeccompNotify()
	if errors.Is(err, unix.EBUSY) {
		if seccompNotifyBusy.CompareAndSwap(false, true) {
			log.Warningf("Another seccomp listener exists in the filter chain of the host process. " +
				"The stub threads use the slower futex loop instead of seccomp-unotify.")
		}
		return nil, nil
	}
	return f, err
}
```

Quando `installSeccompNotify()` retorna `unix.EBUSY` porque um sandbox `gVisor` (`runsc`) externo ou um sandbox `gvx` externo já ocupa o único slot de listener da cadeia de filtros do processo:

- `installSeccompNotifyIfFree()` define `seccompNotifyBusy` (`atomic.Bool`), registra um único aviso para o processo e mantém `t.seccompNotify == nil` para esse stub e para todos os stubs subsequentes.
- Em `syscallThread.detach()` (`syscall_thread_amd64.go` e `syscall_thread_arm64.go`), `t.seccompNotify == nil` define `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) em `amd64` (ou `regs.Regs[9] = _RUN_SYSCALL_LOOP` em `arm64`) em vez de `_RUN_SECCOMP_LOOP` (`6`).
- Em `syscallThread.syscall()` (`syscall_thread.go`), o Sentry interno despacha as syscalls do stub exclusivamente por meio de memória compartilhada e `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Notificar a syscall thread sobre uma nova requisição de syscall.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Aguardar resposta.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Como os filtros `SECCOMP_RET_TRAP` nas threads guest podem ser empilhados arbitrariamente e a `syscallThread` recorre ao `_RUN_SYSCALL_LOOP` sem solicitar um segundo listener de notificação de usuário, o `gvx` executa de maneira limpa dentro do `runsc` e suporta aninhamento recursivo (`rungvx` dentro de `rungvx`). Além disso, a plataforma `systrap` do `gvx` adapta-se às particularidades do `runsc` externo, incluindo a ordenação de mapeamentos fixos, códigos de falha nulos, `ARCH_SET_GS` limpando patches externos e o desmapeamento ao redor da tabela selada de patch de syscalls do Sentry externo (`0x60000`-`0x65000`, evitando `EPERM` em `munmap`/`mseal`).

> **Notas sobre Plataformas Aninhadas (`docs/cli.md`)**: Utilize sempre um binário `rungvx` estaticamente vinculado (`CGO_ENABLED=0`) dentro de imagens de contêiner mínimas. `rungvx`-em-`rungvx` funciona tanto em `linux/amd64` quanto em `linux/arm64` (bem como em hosts macOS `hvf`, de forma mais lenta). Dentro do Docker `runsc` upstream (`--platform=kvm` e `--platform=systrap`), execuções aninhadas em `linux/amd64` são bem-sucedidas (passe `-lockdown=false` caso a sua compilação externa do `runsc` rejeite o empilhamento interno de Landlock/seccomp; o isolamento do `runsc` externo permanece totalmente aplicado). Em `linux/arm64`, o `runsc` upstream atualmente omite `fpsimd_context` dos frames de sinal, ocasionando o código de saída `137` no stub interno.

### 2. `overlayfs` Nativo em Volumes `ext4lite` de Arquivo Único

Para evitar a montagem de `overlayfs` sobre o sistema de arquivos raiz `gofer` (`9p`/`lisafs`) do contêiner gVisor externo, `-v gvx-docker:/var/lib/docker` sustenta `/var/lib/docker` com o sistema de arquivos interno **`ext4lite`** do `gvx`, armazenado em um único arquivo regular (`gvx-docker.ext4`).

Para o `runsc` externo, `gvx-docker.ext4` é apenas um arquivo regular acessado por meio de `pread64(2)` e `pwrite64(2)`. Dentro do `gvx`, o `ext4lite` fornece um sistema de arquivos `ext4` com journaling JBD2, atributos estendidos `trusted.overlay.*` e `security.capability`, nós de dispositivo de caractere whiteout (`0:0`), entradas de diretório `d_type` e `RENAME_EXCHANGE`, permitindo que o `dockerd` interno utilize seu driver de armazenamento `overlayfs` nativo.

### 3. `netstack` Autocontida com `docker0` e `iptables-legacy`

Dentro do `gvx`, o `dockerd` não interage com as interfaces de rede ou tabelas netfilter do contêiner `runsc` externo. Em vez disso:

- O `dockerd` cria sua bridge `docker0` e seus pares `veth` dentro da `netstack` em espaço de usuário própria do `gvx`.
- Todas as regras `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) são executadas contra a implementação interna de netfilter do `gvx`.
- Os contêineres `runc` aninhados montam suas hierarquias `/proc`, `/sys` e `/sys/fs/cgroup` dentro da tabela de montagem `VFS2` em memória do `gvx`, jamais invocando a syscall `mount(2)` do `runsc` externo.

---

## Verificando `docker:dind` Aninhado no Interior do `gVisor` (ou `gvx` em `gvx`)

É possível verificar ambos os cenários (`rungvx` dentro de `runsc` em `linux/amd64`, ou `rungvx` dentro de `rungvx` em `linux/amd64` e `linux/arm64`) com os comandos a seguir:

```sh
# Dentro de um contêiner gVisor (runsc) externo ou de um contêiner rungvx externo:
mkdir -p ~/.gvx
rungvx run \
  --backend=systrap \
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

# Verificar se o daemon Docker interno está utilizando overlayfs nativo (e não vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Saída: Storage Driver: overlayfs

# Executar um build multicamada e executar um contêiner aninhado
mkdir -p /tmp/nested-test && cd /tmp/nested-test
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN adduser -D -u 1001 appuser && mkdir -p /app && chown appuser:appuser /app
USER appuser
WORKDIR /app
RUN echo "nested-build-ok" > status.txt
CMD ["cat", "/app/status.txt"]
EOF

docker build -t nested-test:latest .
docker run --rm nested-test:latest
# Saída: nested-build-ok

kill -INT $DIND_PID
```

---

## Leitura Complementar Nesta Série

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Visão geral do `gvx` em Windows (`whpx`, `systrap`), macOS (`hvf`) e Linux (`systrap`).
2. **[Running Docker, docker build, and docker compose Without Root or User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Como o `gvx` executa `docker:dind` quando `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` estão bloqueados.
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (esta publicação)
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Como utilizar o `gvx` e snapshots copy-on-write `ext4lite` em arquivo único para executar centenas de ambientes paralelos de `SWE-bench` e rollouts de aprendizado por reforço com reinicializações de 100 milissegundos.