---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: Execução de Linux Containers, Docker e Kubernetes em um Único Processo Sem Privilégios'
description: Visão geral técnica do gvx (rungvx CLI e Go SDK), um container runtime multiplataforma e endurecido em termos de segurança, construído sobre o user-space kernel gVisor, que executa com segurança Linux containers, Docker-in-Docker e Kubernetes HA multi-node em um único processo sem privilégios no Windows, macOS, Linux e Android.
language: pt
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Introdução: Containers com Segurança Reforçada Sem Root nem Host Daemons

A execução de Linux containers, `docker build` ou Kubernetes em uma máquina de desenvolvimento, em um CI runner ou em um nó de nuvem multi-tenant normalmente impõe um compromisso de segurança desconfortável:

- No **Linux**, os OCI runtimes padrão (`runc`, `crun`, `runsc`) exigem privilégios de `root`, exposição do `/var/run/docker.sock` do host, `--privileged` (`CAP_SYS_ADMIN`) ou user namespaces (`unshare(CLONE_NEWUSER)`) que ampliam a superfície de ataque do kernel do host.
- No **Windows** e no **macOS**, os container engines (`Docker Desktop`, `Podman Machine`, `Lima`, `OrbStack`) inicializam um kernel completo de máquina virtual Linux dentro do WSL2, Hyper-V ou `Virtualization.framework` e executam um daemon persistente em segundo plano dentro dessa VM.

O **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx` CLI e o Go SDK `z.gfire.dev/gvx/pkg/gvx`) oferece uma **alternativa segura e sem privilégios**. Construído como um fork rastreável upstream do user-space Linux kernel **gVisor** da Google (`Sentry`) e da pilha de rede em espaço de usuário (`netstack`), com um diff auditado `< 5.0%` em relação às versões semanais upstream, o `gvx` executa binários `linux/amd64` e `linux/arm64` ELF64 não modificados e OCI containers diretamente dentro de **um único processo de host sem privilégios e auto-confinado** no Windows, macOS, Linux e Android.

> **Garantia de Segurança (Defesa em Profundidade de Três Anéis)**: O `gvx` nunca enfraquece os limites de segurança do sistema operacional do host, nunca instala drivers de kernel e nunca exige `root`, `sudo`, `--privileged` no host ou `CLONE_NEWUSER`. Antes de executar uma única instrução do guest, o `gvx` bloqueia seu próprio processo de host utilizando Windows Untrusted/Restricted Tokens e Job Objects, macOS Seatbelt (`deny default`) ou Linux Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`. Todas as system calls do guest, privilégios virtuais `UID 0`, mounts (`VFS2`) e tabelas de rede (`netstack`) ficam estritamente confinados dentro do kernel Go `Sentry`, seguro quanto ao uso de memória.

| Runtime                    | Sistema Operacional do Host                                        |        Cold Start | Memory Footprint | Admin ou `sudo` Necessário | Background VM Daemon | Execução Direta de Imagem OCI |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :------------------------- | :------------------- | :---------------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) e macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | Não                        | Não                  | Sim                           |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-in apenas) |     `~2 to 50 ms` |        `~31 MiB` | Não                        | Não                  | Sim                           |
| **WSL2 / Docker Desktop**  | Windows e macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | Sim (Configuração Inicial) | Sim                  | Requer Daemon                 |
| **QEMU (Full System)**     | Windows e macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | Não                        | Não                  | Requer Imagem de Disco        |

Nenhum kernel de VM Linux é inicializado no Windows ou no macOS. Nenhum daemon em segundo plano é executado no host. Não são exigidos `root`, `sudo`, user namespaces (`CLONE_NEWUSER`), `mount(2)`, drivers `TUN`/`TAP` nem privilégios `CAP_NET_ADMIN` no sistema operacional do host. Dentro desse processo sem privilégios, o `gvx` executa **Docker-in-Docker (`docker:dind`)**, `docker build`, `docker compose` e **Kubernetes de Alta Disponibilidade multi-node (`k3s` com `etcd` embarcado e `Calico` CNI)**.

---

## Ciclo de Vida do Container e Bloqueio de Host em Três Anéis

Cada sandbox do `gvx` é executado dentro de um único processo de host sem privilégios e impõe um ciclo de vida em três fases: pré-abertura de todos os file descriptors e sockets de host necessários, bloqueio do processo do sistema operacional do host via `pkg/hostlockdown` e entrada no loop de execução in-process do `Sentry`.

![gvx Container Lifecycle and Host Self-Lockdown](/assets/images/gvx/gvx-lifecycle-lockdown.png)

Antes de transferir o controle para a primeira instrução do guest, o `gvx` pré-abre seus descritores de camada de imagem `.erofs` em cache, file descriptors de volume `.ext4`, o handle `*os.Root` de `/workspace`, os descritores de controle/checkpoint (`-S`, `-checkpoint-dir`) e os sockets de rede do host, invocando em seguida `hostlockdown.Apply()`:

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: Invoca `AdjustTokenPrivileges` com `SE_PRIVILEGE_REMOVED` para remover privilégios in-place, inicia threads auxiliares bloqueadas `winMountBroker` e `winNetBroker`, vincula thread tokens restritos com `NULL_SID` por meio de um sweeper em segundo plano, rebaixa o **próprio primary token para integridade Untrusted (`S-1-16-0`)**, atribui o processo a um Job Object anônimo com `JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1` e `JOB_OBJECT_UILIMIT_ALL`, e habilita `DisallowWin32kSystemCalls = 1` via `SetProcessMitigationPolicy`.
2. **macOS XNU (`lockdown_darwin.go`)**: Fixa `GOMAXPROCS`, define `RLIMIT_NPROC = 0` e aplica um perfil Seatbelt que começa em `(version 1)(deny default)`, bloqueando `process-fork`, `process-exec*`, aberturas `file-*` não vinculadas e binds não autorizados (permitindo apenas caminhos de mount explícitos, além de binds em `localhost:*` quando `--auto-publish` ou `--dynamic-ports` estiver ativo).
3. **Linux e Android (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: Aplica um **ruleset Landlock (ABI v1–v5)** restrito aos caminhos de host montados em todas as threads, define `PR_SET_NO_NEW_PRIVS` e instala a allowlist BPF `seccomp` do Sentry em todas as threads (`SECCOMP_FILTER_FLAG_TSYNC`) com regras explícitas de `EPERM` para `execve`, `execveat`, `clone`, `openat` e `socket`. (No Android, `pkg/hostlockdown` detecta o filtro `seccomp` do Zygote, ignora o Landlock e recorre aos domínios SELinux por UID.)

---

## Interceptação de Syscalls Multiplataforma e Paginação de 4 KB (`pkg/sentry/platform`)

Binários Linux ELF64 assumem granularidade de página de memória de 4 KB (`0x1000`) para mapeamentos de segmentos `mmap(MAP_FIXED)`. Entretanto, `VirtualAlloc` e `MapViewOfFile3` no Windows impõem alinhamento de 64 KB (`0x10000`), e o macOS em Apple Silicon (`darwin/arm64`), kernels Linux `arm64` de 16 KB e o Android 16 utilizam páginas de host de 16 KB (`0x4000`). Além disso, cada sistema operacional exige um mecanismo distinto para interceptar instruções Linux `SYSCALL` (`amd64`) e `SVC #0` (`arm64`) sem inicializar uma VM Linux.

O `gvx` soluciona ambos os problemas por meio de backends de execução que implementam `pkg/sentry/platform.Context` (selecionados via `--backend=auto|whpx|hvf|systrap`, enquanto `--platform linux/ARCH` seleciona a arquitetura da imagem OCI):

![gvx Platform Syscall Interception and 4KB Paging Mechanics](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Motor de Hardware do Windows: `platform/whpx` (`WinHvPlatform.dll`)

Em `windows/amd64` e `windows/arm64`, o `platform/whpx` (que compartilha `platform/hvcommon` com o `hvf`) cria uma partição leve de hypervisor via `WHvCreatePartition` sem inicializar um kernel de sistema operacional guest:

- **Desacoplador de Paginação de 64 KB para 4 KB**: O `whpx` registra cada arena de `pgalloc.MemoryFile` na partição uma única vez por meio de `WHvMapGpaRange`. Chamadas subsequentes de `MapFile` e `Unmap` modificam apenas as guest page tables dentro da partição, impondo permissões exatas `R/W/X` de 4 KB apesar da granularidade de alocação de 64 KB do Windows.
- **Troca de Registradores Zero-API via `CommPage`**:
  - Em `amd64`, a instrução `SYSCALL` em Ring-3 do guest entra em um stub `MSR_LSTAR` em Ring-0 dentro da partição (`stubgen_x86.go`), que despeja os GPRs de fast-path da syscall (`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`) em uma `CommPage` compartilhada de 4 KB e executa `HLT` para sair de `WHvRunVirtualProcessor`.
  - Em `arm64`, a instrução `SVC #0` em EL0 do guest entra nos vetores EL1 (`stubgen_a64.go`), despeja `X0..X8, SP_EL0, ELR_EL1, PSTATE` na `CommPage` e executa uma carga a partir do GPA zero não respaldado para acionar uma saída de memória de volta ao Sentry.

### 2. Motor de Hardware do macOS: `platform/hvf` (`Hypervisor.framework`)

No Apple Silicon (`darwin/arm64`; Macs Intel não são suportados), o `platform/hvf` executa as threads do container dentro de vCPUs do `Hypervisor.framework` (`hv_vm_create`, `hv_vcpu_run`):

- **Tradução MMU de Dois Estágios de 4 KB sobre 16 KB**: O Stage-2 (`hv_vm_map`) mapeia blocos de 1 GiB do memory file no espaço Intermediate Physical Address (IPA) uma única vez com granularidade de página de host de 16 KB e permissões `HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`. Dentro da vCPU, o stub `bluepill` em EL1 (`bluepill_arm64.go`) configura `TCR_EL1.TG0 = 0b00` (grânulo de 4 KB) em `TTBR0_EL1` e preenche as entradas da Stage-1 page table de 4 KB com permissões exatas `R-X` ou `RW-` (`UXN=1`). Como a MMU ARM64 impõe a interseção das permissões de Stage-1 e Stage-2, o hardware intercepta falhas de permissão exatamente nos limites de 4 KB.
- **Syscall Trap**: A instrução `SVC #0` em EL0 do guest realiza trap para `VBAR_EL1` em EL1, despeja os registradores na `CommPage` compartilhada de 4 KB e executa `HVC #0` para retornar de `hv_vcpu_run` para a thread Go do Sentry.

### 3. Motor Opt-In em Modo de Usuário do Windows: `platform/systrap` (`winsystrap`)

Quando a virtualização por hardware não está disponível (como dentro de VMs de nuvem aninhadas), o `winsystrap` executa workloads de guest **confiáveis** em modo de usuário em `windows/amd64` e `windows/arm64`. Como o Windows não oferece um trap de syscall de kernel comparável ao `seccomp` do Linux, `--backend=auto` falha de forma fechada quando o WHP está ausente, a menos que você habilite explicitamente com `--backend=systrap` ou `-allow-unconfined-systrap`:

- **Isolamento por Hardware `CR3` / `TTBR0_EL1`**: As threads do guest são executadas dentro de subprocessos stub isolados, inicializados a partir de um executável gerado de 1 KB (`stubimage_xplat.go`) confinado por um token Low-Integrity e por um Job Object.
- **Patching Binário In-Place e IPC `winSysmsg`**: Em `amd64`, o patcher (`patcher_amd64_xplat.go`) substitui instruções `syscall` de 2 bytes (`0f 05`) por saltos `jmp rel32` de 5 bytes (ou breakpoint traps `CC 90` quando uma janela de 5 bytes não está disponível) para uma ilha de fast-path. Em `arm64`, `svc #0` recebe patch com um branch `B` para um slot da ilha. A ilha despeja os registradores na página compartilhada `winSysmsg` e sincroniza com o Sentry via `WaitOnAddress` e `WakeByAddressSingle`, enquanto traps sem patch e page faults param em um Windows Debug Object (`WaitForDebugEventEx`).

### 4. Motor em Modo de Usuário do Linux e Android: `platform/systrap`

Em `linux/amd64`, `linux/arm64` (tanto em páginas de host de 4 KiB quanto de 16 KiB, via `subblock_xplat.go`) e `android/arm64` (empacotado como `librungvx.so` dentro de `gvx-android.aar`), o `systrap` executa threads de guest (`sysmsg`) que interceptam syscalls do guest via `SECCOMP_RET_TRAP` (`SIGSYS`) e aplicam patch binário nos pontos de `syscall` para um trampoline em memória compartilhada (`sysmsg`) sincronizado via `SYS_FUTEX`, enquanto uma thread stub `syscallThread` (`syscall_thread.go`) executa operações de espaço de endereçamento (`mmap`, `munmap`, `clone`) via `SECCOMP_RET_USER_NOTIF` (`_RUN_SECCOMP_LOOP`). Quando o `gvx` é executado dentro de um sandbox `gVisor` (`runsc`) ou `rungvx` externo onde o único slot `SECCOMP_FILTER_FLAG_NEW_LISTENER` retorna `EBUSY`, o `gvx` alterna automaticamente o `syscallThread` para um loop futex em memória compartilhada (`_RUN_SYSCALL_LOOP`), conforme detalhado na [Parte 3 desta série](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03).

---

## Como o `gvx` Mapeia System Calls Linux do Guest para Subsistemas Virtuais e Handles do Host

Assim que um motor de plataforma intercepta uma instrução `SYSCALL` (`amd64`) ou `SVC #0` (`arm64`) do guest e grava os registradores do guest na página compartilhada de 4 KB (`CommPage`, `sysmsg` ou `winSysmsg`), o controle retorna para a goroutine de tarefa do Go `Sentry` (`pkg/sentry/kernel/task_syscall.go`). Em vez de encaminhar as system calls Linux para o kernel do sistema operacional host subjacente, `Task.doSyscall()` salva o estado original dos registradores (`SyscallSaveOrig()`), avalia quaisquer filtros BPF `seccomp` e paradas `ptrace` internos ao guest e despacha o número da system call por meio de `linux.AMD64` ou `linux.ARM64` (`pkg/sentry/syscalls/linux/linux64.go`, cobrindo ~370 system calls Linux) para quatro domínios internos:

![How gvx Maps Guest Linux Syscalls to Subsystems and Host OS](/assets/images/gvx/gvx-syscall-mapping.png)

| Domínio de Syscall                           | System Calls Linux Representativas do Guest                                                                                 | Subsistema Interno do `gvx` (`pkg/sentry`)                                                                                       | Interação com a Fronteira do Sistema Operacional Host (Após `hostlockdown`)                                                                                                                 |
| :------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Processos, Namespaces, Mount e Sync**   | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`, credenciais virtuais, tabela futex e `VFS2` em memória (`procfs`, `sysfs`, `cgroupfs` v2, `tmpfs`, `overlayfs`)   | **Zero syscalls de host** (estado Go 100% em memória; completamente invisível ao sistema operacional do host)                                                                               |
| **B. Memória Virtual (`MM`)**                | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager` (árvore VMA de 4 KB) e `pgalloc.MemoryFile`                                                                   | Atualizações bidirecionais de page table de 4 KB via `WHvMapGpaRange`, `hv_vm_map` + `TTBR0_EL1`, ou stub `mmap`/`mprotect`                                                                 |
| **C. Arquivos e Armazenamento (`VFS2`)**     | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | Roteador de tabela de montagem `vfs.VirtualFilesystem` (`fsimpl/erofs`, `fsimpl/ext4lite`, `fsimpl/hostfs`, `fsimpl/rpcfs`)      | `pread`/`pwrite` bidirecionais em 1 FD `.erofs` fixado ou 1 FD `.ext4`, percursos relativos restritos em `*os.Root`, ou RPC `gvx-ctrl/2`                                                    |
| **D. Rede e Netfilter**                      | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | `pkg/tcpip` em espaço de usuário (`lo`, `eth0`, `docker0`, `veth`, `vxlan`, `wireguard`, `ipset`, `iptables-legacy`)             | O tráfego intra-sandbox usa **zero syscalls de host**; o tráfego externo é mapeado para `net.Dial`/`net.Listen` (`-net=nat`, opcional `--nat-policy-file` e limites de largura de banda) ou 1 socket UDP (`-net=wg`) |

Quando o handler retorna `(rval, ctrl, err)`, `Task.doSyscallInvoke()` converte qualquer erro em um `errno` Linux negativo (`-ExtractErrno(err, sysno)`), grava o valor de retorno de volta na página compartilhada de registradores (`RAX` em `amd64`, `X0` em `arm64`) e retoma a execução do guest.

---

## Armazenamento (`VFS2`), Rede Dual-Track (`netstack`) e Controle em Tempo Real

Todas as operações de arquivo e rede do guest são atendidas dentro do Go `Sentry` por meio dos sistemas de arquivos `VFS2` e de duas trilhas `pkg/netbackend`:

![gvx VFS2 Storage Engines and Dual-Track Netstack](/assets/images/gvx/gvx-storage-netstack.png)

| Motor de Armazenamento | Papel de Mount no `gvx`                                                 | Recurso de Host Subjacente                | Chamadas `openat` / `NtCreateFile` do Host em Tempo de Execução | Verificações por Arquivo do Windows Defender (`WdFilter.sys`) |
| :--------------------- | :---------------------------------------------------------------------- | :---------------------------------------- | --------------------------------------------------------------: | ------------------------------------------------------------: |
| **`fsimpl/erofs`**     | Camadas inferiores de imagem OCI somente leitura                        | Único arquivo `<sha256>.erofs` por camada |                                                             `0` |                                                           `0` |
| **`fsimpl/ext4lite`**  | Volumes nomeados (`-v name:/path`), `-rootfs-volume`, camadas `type=overlay` | Único arquivo `<name>.ext4` por volume    |                                                             `0` |                                                           `0` |
| **`fsimpl/hostfs`**    | Bind mounts do host (`-workspace`, `-v /host:/guest`, mounts de arquivo único) | Handle de host `*os.Root` fixado          |                               `O(depth)` por abertura sem cache |                             `1` por fechamento de arquivo no host |

### Por Que o `ext4lite` É Importante para Docker, Kubernetes e Gerenciadores de Pacotes

Extrair ou gravar dezenas de milhares de arquivos de container diretamente no NTFS do Windows ou no APFS do macOS aciona verificações de minifiltro antivírus (`WdFilter.sys`), colisões de sensibilidade a maiúsculas e minúsculas e ausência de extended attributes POSIX.

O `pkg/sentry/fsimpl/ext4lite` implementa um sistema de arquivos `ext4` em Go puro dentro de um único arquivo de host pré-aberto (`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4` no Windows, `~/Library/Application Support/gvx/volumes/<name>.ext4` no macOS ou `$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4` no Linux e Android; substituível via `-volume-dir` ou `GVX_VOLUME_DIR`) com:

- **Blocos de 4 KiB e grupos de blocos dinâmicos de 16 MiB (`meta_bg`, até 64 TiB)**: Cresce dinamicamente sem travamentos de alocação de arquivos esparsos (`fallocate` no Linux, `fcntl(F_PREALLOCATE)` no macOS, `FileAllocationInfo` no Windows), oferece suporte a limites de crescimento `size=` e volumes temporários `ephemeral`, libera lacunas on-line (`FITRIM`) e compacta grupos finais não utilizados na desmontagem limpa ou via `rungvx volume compact`.
- **Journal JBD2 em modo ordered (inode 8) e shared locks**: Commits atômicos de transação com checksums CRC-32 e revoke blocks, recuperação `fsckLite`, contadores `cgroup2` `io.stat` / `/proc/diskstats` e travas somente leitura `LOCK_SH` que habilitam ramificação de volume copy-on-write (`--mount type=overlay,src=base,upper=branch,dst=/path`), bem como sistemas de arquivos raiz persistentes (`-rootfs-volume`).
- **Suporte à camada superior de `overlayfs`**: Implementa os extended attributes `trusted.overlay.*` e `security.capability`, whiteouts de dispositivo de caractere (`0:0`), relatório `d_type` de entradas de diretório e `RENAME_EXCHANGE`.

### Controle em Tempo Real (`gvx-ctrl/2`), Checkpoint/Restore e Extensões

Versões recentes do `gvx` ampliam o modelo de processo único com ferramentas de ciclo de vida seguras sob lockdown:

- **Controle em tempo real (`gvx-ctrl/2`)**: Vincular `-S`/`--control-socket` (ou `--name NAME --control`) antes do lockdown habilita `rungvx exec`, `cp`, `export`, `stats`, `top`, `dmesg`, `events`, `pause`/`unpause`, `update` ao vivo (memória, cota de CPU, PIDs, isolamento de LAN, largura de banda NAT, tunables), `port` / `port-forward`, `unix-forward`, `net-policy` e `mount serve` fornecido pelo cliente (`fsimpl/rpcfs`) sem enfraquecer o confinamento do host.
- **Checkpoint e Restore seguros sob lockdown**: A pré-abertura de `-checkpoint-dir` e `-S` permite que `rungvx checkpoint` capture um snapshot completo da memória do guest, do estado das tarefas, dos mounts e dos network namespaces em um pacote de 4 arquivos (`manifest.json`, `state.img`, `pages.meta`, `pages.img`) e o retome em um novo processo bloqueado via `rungvx restore`.
- **Sandbox Extension SPI (submódulo `ext/`)**: Mantém o binário principal `rungvx` em Go puro (`CGO_ENABLED=0`), permitindo extensões opt-in em tempo de compilação, como renderização headless de GPU no macOS (`ext/cmd/rungvx` compilado com `-tags ext_gpu`, com suporte a `-gpu=venus` e `-gpu=virgl` via `gvx-gpu-renderer`). Execute `rungvx version -V` para inspecionar as opções de build e extensões compiladas.
- **Armazenamento SDK, Rede e Empacotamento Slim de Release (`v0.25`–`v0.27`)**: Oferece suporte a diretórios externos de metadados `hostfs` (`WorkspaceMetaDir`, `Mount.MetaDir`), symlinks nativos contidos opt-in do host (`--mount ...,symlinks=contained`), links de pacotes L3 fornecidos pelo embedder (`NetModeLink` / `Config.LinkConn`), instâncias compartilhadas de `LayerCache` com cache persistente de verificação `.erofs.id` e builds de release com eliminação de métodos mortos (`tools/slimlink`, reduzindo o tamanho do arquivo em 13%–14%).

---

## Workloads Práticos: Docker Engine, Kubernetes (`k3s` + `Calico`) e Go SDK

### Instalação do `rungvx`: Releases Pré-Compiladas Atestadas por SLSA ou `go install`

Você pode baixar um arquivo pré-compilado do `rungvx` para `linux/amd64`, `linux/arm64`, `linux/arm64v8.2`, `darwin/arm64`, `windows/amd64`, `windows/arm64` ou `android/arm64` (`gvx-android.aar`) em [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (cada um compilado pelo pipeline de release SLSA com um bundle de proveniência Sigstore e `SHA256SUMS`), ou instalar diretamente a partir do código-fonte com Go `1.27.4+` (`go install`). Para uma interface gráfica no macOS ou Windows, consulte o aplicativo mantido pela comunidade [GVX Desktop](https://github.com/ironpark/gvx-desktop).

> **Nota sobre a Renomeação da CLI**: O binário CLI autônomo e o pacote entrypoint Go foram renomeados de `rungv` (`z.gfire.dev/gvx/cmd/rungv`) para `rungvx` (`z.gfire.dev/gvx/cmd/rungvx`) na versão `v0.23`.

```sh
# Opção A: Baixar a release pré-compilada mais recente (detecta SO/arquitetura automaticamente; verifica SHA-256)
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

curl -fsSLO "${BASE}/${ARCHIVE}" "${BASE}/SHA256SUMS"
grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -)
tar -xzf "${ARCHIVE}"
mv "rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ./rungvx
chmod +x ./rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ./rungvx 2>/dev/null || true

# Opcional: verificar a proveniência SLSA se a GitHub CLI (gh) estiver instalada
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# Opção B: Instalar diretamente via Go 1.27.4+ (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> No macOS (`darwin/arm64`), o arquivo de release pré-compilado já é assinado com o entitlement `com.apple.security.hypervisor` (`xattr -d com.apple.quarantine ./rungvx` remove a quarentena do navegador). Caso você compile localmente com `go install` ou `go build` no macOS, assine o binário com `curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`.

### 1. Executando um Docker Engine Sem Privilégios (`docker:dind`)

Seguindo [`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md), você pode executar um container `docker:dind` não modificado dentro do `rungvx` no Windows, macOS ou Linux e controlá-lo com a sua CLI `docker` do host:

```sh
# 1. Criar o diretório do host para o socket Unix encaminhado
mkdir -p ~/.gvx

# 2. Iniciar docker:dind dentro de um sandbox gvx com um volume ext4lite
#    --auto-publish vincula portas `docker run -p` / Compose em 127.0.0.1 automaticamente
#    (ou substitua --auto-publish por `-p 127.0.0.1:9000-9019:9000-9019` estático)
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

Em um segundo terminal, aponte a sua CLI `docker` do host para o socket do sandbox (adicione `--host-ca-certs` ao `rungvx run` ao operar atrás de um proxy corporativo com inspeção TLS):

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Saída: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. Executando Kubernetes (`k3s` + `Calico`) em Sandboxes Sem Privilégios

Seguindo [`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md), como o `gvx` implementa `/dev/kmsg`, `cgroup` v2 (OOM killer de `memory.max`, limitação de largura de banda de `cpu.max`, `pids.max` e `io.stat`), `/proc/diskstats`, dispositivos netlink `wireguard` e `vxlan`, `ipset` e `iptables-legacy` (`addrtype`, `conntrack`, `statistic`, `recent`, `rpfilter`), uma imagem `rancher/k3s` não modificada atinge o estado `Ready` dentro de um único processo `rungvx`:

```sh
mkdir -p ~/.gvx/k3s

rungvx run \
  -e IPTABLES_MODE=legacy \
  -p 127.0.0.1:6443:6443 \
  -p 127.0.0.1:30000-30019:30000-30019 \
  -v k3s:/var/lib/rancher \
  --mount type=bind,src=$HOME/.gvx/k3s,dst=/output \
  rancher/k3s:v1.31.4-k3s1 server \
  --disable=traefik,servicelb \
  --write-kubeconfig=/output/kubeconfig.yaml \
  --write-kubeconfig-mode=644
```

Você também pode ingressar múltiplos nós `gvx` via WireGuard (`flannel-backend=wireguard-native` ou uma malha `wg0`) com alta disponibilidade por `etcd` embarcado, ou executar **Calico** (`calico-vxlan.yaml` com `FELIX_IPTABLESBACKEND=Legacy`) para impor Kubernetes `NetworkPolicy` completamente em espaço de usuário.

### 3. Embarcando Linux Containers em Go via `z.gfire.dev/gvx/pkg/gvx`

Aplicações Go podem embarcar Linux containers diretamente sem um container daemon externo:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"z.gfire.dev/gvx/pkg/gvx"
)

func main() {
	ctx := context.Background()
	sb, err := gvx.New(ctx, gvx.Config{
		Platform:      gvx.PlatformAuto,
		NetworkMode:   gvx.NetModeNAT,
		OCIImage:      "alpine/git:latest",
		WorkspacePath: "./repo",
		Argv:          []string{"sh", "-c", "git init /workspace && git -C /workspace status"},
		Stdout:        os.Stdout,
		Stderr:        os.Stderr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init sandbox: %v\n", err)
		os.Exit(1)
	}
	defer sb.Close()

	exitCode, err := sb.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run sandbox: %v\n", err)
		os.Exit(1)
	}
	os.Exit(exitCode)
}
```

---

## Leitura Adicional Nesta Série

1. **[gvx: Execução de Linux Containers, Docker e Kubernetes em um Único Processo Sem Privilégios](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)** (este artigo)
2. **[Executando Docker, docker build e docker compose Sem Root nem User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Como inicializar `docker:dind` em sandboxes bloqueados onde `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` e `/dev/fuse` são bloqueados.
3. **[Executando Docker-in-Docker Dentro do gVisor e de Sandboxes Aninhados com o gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Por que `apt-get install docker.io` e o `runsc` aninhado falham dentro do `gVisor` devido a cinco barreiras de kernel, e como o `gvx` executa `docker:dind` aninhado usando um loop futex em memória compartilhada.
4. **[Ambientes Docker Rápidos e Isolados para Rollouts de RL de Agentes de IA com o gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Como escalar o `SWE-bench` e rollouts de aprendizado por reforço de agentes com centenas de instâncias paralelas sem privilégios de `docker:dind` e redefinições de volume `.ext4` copy-on-write em 100 milissegundos.
