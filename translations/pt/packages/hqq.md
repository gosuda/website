---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Isolamento de bibliotecas C em relação a Go via shared memory alinhada por cache line'
description: Runtime de IPC zero-cgo, compilador de IDL (hqq-bindgen) e supervisor de processos verificado que executam bibliotecas C11 nativas em processos worker isolados sobre rings em shared memory.
language: pt
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` constitui um runtime de inter-process communication (IPC) zero-cgo e uma toolchain de geração de código para Go e C11. O sistema isola bibliotecas C nativas em processos OS worker distintos e as conecta aos chamadores em Go por meio de rings em shared memory mapeada e alinhada por cache line. O projeto reúne duas camadas de transporte (`StandardLink`, destinado a sessões dedicadas single-producer single-consumer, e `Advanced`, destinado ao despacho multi-worker MPMC), o compilador de IDL `hqq-bindgen` e um supervisor de processos com verificação contra adulteração (`secureexec` e `launch`).

```bash
go get gosuda.org/hqq
```

## O custo de compartilhar um address space com C

Todo engenheiro de sistemas em Go inevitavelmente se depara com a mesma encruzilhada arquitetural. Constrói-se um serviço Go que compila em segundos com `CGO_ENABLED=0`, é distribuído como um único binário estático, realiza cross-compilation de um laptop para alvos Linux ou Windows sem um sysroot e executa dentro de um heap com garbage collection e segurança de memória. Em seguida, surge a necessidade de empregar uma biblioteca C madura: SQLite para armazenamento relacional embarcado, Zstandard (`libzstd`) para compressão com dicionário ou uma biblioteca de mídia ou criptografia acelerada por hardware.

Habilitar o `cgo` para vincular tal biblioteca C ao processo Go soluciona o problema imediato de binding, mas introduz três passivos estruturais:

1. **Acoplamento de toolchain e cross-compilation**: `CGO_ENABLED=1` exige um compilador C, headers libc do alvo e um linker de plataforma para cada OS e arquitetura de destino. Gerar artefatos `linux/arm64` ou `windows/arm64` a partir de uma estação `darwin/arm64` transforma um único comando `go build` em uma matriz de cross-compilers e sysroots.
2. **Overhead de escalonamento do runtime**: toda chamada `cgo` atravessa a fronteira do runtime Go, alterna de uma stack de goroutine expansível para uma system stack e fixa uma OS thread (`M`). Em chamadas de granularidade fina, o custo de transição (~50 a 150 ns por chamada) e a contenção do scheduler acumulam-se rapidamente.
3. **Colapso do fault domain**: o código C executa no mesmo virtual address space que o runtime Go. Uma única escrita fora dos limites, um use-after-free, um stack overflow ou um `abort()` dentro de uma função C corrompe os metadados do heap Go ou encerra imediatamente todo o processo servidor, contornando `recover()` e derrubando consigo todas as requisições HTTP ou RPC em andamento.

Quando as equipes tentam evitar o `cgo`, as alternativas convencionais impõem um compromisso distinto. Traduções mecânicas pure-Go de bases de código C preservam `CGO_ENABLED=0`, mas frequentemente ficam atrás das versões C upstream, carregam uma camada emulada de virtual memory e alocam intensamente sob carga. Mover a biblioteca C para um processo auxiliar via loopback TCP ou Unix domain sockets restaura o fault isolation, porém cada chamada paga por duas context switches de kernel, cópias de socket buffer e serialização em wire.

Construímos o HQQ após formular uma questão direta: o que ocorreria se a biblioteca C residisse em um processo OS separado, com seu próprio virtual address space, enquanto Go e C trocassem frames diretamente por meio de CPU cache lines compartilhadas, sem adentrar o kernel no fast path?

| Modelo de integração               | `CGO_ENABLED=0` | Fault Isolation    | Fast-Path Syscalls | Heap Allocations por chamada | Fidelidade C11 upstream |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ---------------------------: | :---------------------- |
| **Vinculação in-process via `cgo`** | Não             | Nenhum (shared heap) |                  0 |                      0 a 1+ | C upstream exato        |
| **RPC em subprocesso via Socket / Pipe** | Sim         | Fronteira de processo |             2 a 4 |     Múltiplas (framing + I/O) | C upstream exato        |
| **Tradução mecânica de C para Go** | Sim             | In-process Go      |                  0 |    Elevada em chamadas complexas | Runtime C emulado    |
| **HQQ Shared-Memory IPC**          | Sim             | Fronteira de processo | 0 (adaptive spin) |           0 (`StandardLink`) | C upstream exato        |

## Visão geral arquitetural: quatro camadas entre fronteiras de processo

O HQQ separa o isolamento de processos em quatro camadas componíveis, de modo que a mecânica de rings em shared memory, a geração de código RPC tipado, a verificação de integridade binária e a supervisão de processos filhos permaneçam independentes.

```text
+-------------------------------------------------------------------+
| Go Application Process (CGO_ENABLED=0)                            |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Generated Go Client   |     | Process Supervisor            |  |
|  | (gosuda.org/hqq/      |     | (gosuda.org/hqq/launch +      |  |
|  |  bindgen/rt)          |     |  gosuda.org/hqq/secureexec)   |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|  +-----------v-----------+                     | Anonymous Pipe   |
|  | Transport Tier        |                     | Lifeline         |
|  | (StandardLink /       |                     | (--parent-stdin) |
|  |  Advanced MPMC)       |                     |                  |
+--------------+---------------------------------+------------------+
               |                                 |
===============|========= Shared Memory =========|===================
               |     (mmap / CreateFileMapping)  |
+--------------v---------------------------------v------------------+
| C11 Worker Process (Isolated Address Space)                       |
|                                                                   |
|  +-----------------------+     +-------------------------------+  |
|  | Generated C11 Server  |---->| Generation-Checked Handle     |  |
|  | & Batch Shims         |     | Table (hqq_rpc.c)             |  |
|  +-----------+-----------+     +---------------+---------------+  |
|              |                                 |                  |
|              +----------------+----------------+                  |
|                               |                                   |
|                     +---------v---------+                         |
|                     | Native C Library  |                         |
|                     | (SQLite, Zstd...) |                         |
|                     +-------------------+                         |
+-------------------------------------------------------------------+
```

### 1. Transporte em shared memory (`gosuda.org/hqq` e `c/`)

O pacote base `gosuda.org/hqq` e sua contraparte em C11 localizada em `c/` implementam dois modos de transporte em shared memory sobre `mmap` POSIX (Linux e macOS) e `CreateFileMappingW` Win32 (Windows). Cada segmento compartilhado inicia-se com um superblock `HQQ_STL3` verificado, que fixa a versão do protocolo, a geometria do buffer e os PIDs dos endpoints antes que qualquer índice de ring seja lido.

Todas as control words quentes e os headers de slot são alinhados a fronteiras de cache line de 64 bytes, de modo que os núcleos producer e consumer nunca disputem a mesma cache line por false sharing.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Campo     | Offset |      Tamanho | Semântica                                                                                                                        |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | Contador monotônico de sequência. Valores ímpares indicam uma escrita em progresso; valores pares publicam um frame consolidado via store-release. |
| `len`     | `0x08` |          4 B | Comprimento em bytes do payload escrito no slot (`0 <= len <= BufferSize`).                                                      |
| `flags`   | `0x0C` |          4 B | Bits de controle do frame (continuação, status de erro ou notificação de desligamento).                                          |
| `payload` | `0x40` | `BufferSize` | Região contígua de payload lida e escrita in place, sem cópias intermediárias.                                                   |

Os chamadores escolhem entre duas camadas de transporte conforme a estrutura de concorrência:

- **`StandardLink` (sessão SPSC 1:1)**: emparelha uma sessão cliente e uma sessão servidora sobre slots dedicados de requisição e resposta protegidos por um sequence lock (`SeqLock`). No fast path, o escritor serializa diretamente no slot mapeado e consolida por meio de um atomic store-release; o leitor realiza spin brevemente em user space antes de recorrer às primitivas de despertar do OS (`futex` no Linux, `__ulock_wait` no macOS e `WaitOnAddress` no Windows). Um round trip de frame único conclui-se em ~200 ns com `0 allocs/op`.
- **`Advanced` (MPMC Dispatch Ring)**: multiplexa `M` chamadores Go concorrentes entre `N` worker threads em C por meio de um submission ring lock-free multi-producer multi-consumer, um slot pool compartilhado e uma completion table indexada. Os chamadores reservam um slot, publicam seu índice no ring e aguardam sua entrada de conclusão enquanto as worker threads desenfileiram e finalizam as requisições fora de ordem.

Ambas as camadas monitoram continuamente a vivacidade do par. Cada endpoint atualiza um timestamp monotônico atômico via `Heartbeat()` e inspeciona `PeerAlive(timeout)` durante a espera. Caso um processo worker sofra falha no meio de uma chamada, o par detecta imediatamente o heartbeat expirado ou o PID inativo, aborta as esperas bloqueadas com `ErrPeerGone` e oferece suporte à `Takeover` atômica de sessão sem deixar arquivos de shared memory órfãos ou bloqueados.

### 2. RPC zero-allocation e handles verificados por geração (`gosuda.org/hqq/bindgen`)

Escrever manualmente o framing em shared memory para uma biblioteca C com dezenas de funções é trabalhoso e propenso a erros. `hqq-bindgen` é um compilador de esquema que lê um arquivo em Interface Definition Language (`.idl`), ou inicializa um diretamente a partir de um header C `.h` via `hqq-bindgen init`, e emite um pacote cliente Go zero-cgo acompanhado de um esqueleto servidor em C11.

O erro mais perigoso em qualquer binding C consiste em expor ponteiros C brutos (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) através da fronteira de linguagem. Se um chamador passar um ponteiro após liberá-lo, passar um ponteiro pertencente a outra sessão ou corromper um endereço inteiro, a biblioteca C desreferencia memória inválida.

`hqq-bindgen` proíbe ponteiros brutos no wire. Em vez disso, a IDL modela recursos C com estado como declarações tipadas de `handle`:

```text
service sqlite3 {
    handle Db;
    handle Stmt @owned_by(Db);

    fn open_v2(path: string, flags: i32) -> result<Db, i32>;
    fn prepare_one(db: Db, sql: string) -> result<Stmt, i32>;
    fn finalize(stmt: @consume Stmt) -> result<void, i32>;
    fn close(db: @consume Db) -> result<void, i32>;
}
```

No wire, cada handle é um inteiro de 64 bits que empacota um índice de tabela de 32 bits e um contador de geração não nulo de 32 bits: `(uint64_t)generation << 32 | index`. O runtime C (`c/src/hqq_rpc.c`) mantém uma handle table por sessão regida por três invariantes:

1. **Validação de geração**: toda consulta verifica se o slot está ocupado, se a geração armazenada corresponde aos 32 bits superiores do handle e se a tag de tipo do handle corresponde ao tipo do parâmetro (`Db` vs. `Stmt`). A reutilização de um handle fechado falha imediatamente com `HQQRPC_E_BAD_HANDLE` antes de invocar a biblioteca C.
2. **Propriedade hierárquica (`@owned_by`)**: como `Stmt` é anotado com `@owned_by(Db)`, o fechamento de um handle `Db` percorre automaticamente todos os handles filhos `Stmt` ativos pertencentes àquele `Db` e executa seus destrutores em ordem inversa de alocação (`sqlite3_finalize` antes de `sqlite3_close_v2`).
3. **Varredura de encerramento de sessão**: se um cliente Go se desconectar ou sofrer falha sem fechar seus handles, o destrutor de sessão do servidor C varre integralmente a handle table da sessão em ordem inversa, garantindo zero alocações C vazadas entre reinicializações do cliente.

Antes que uma sessão processe sua primeira chamada RPC, cliente e servidor trocam um digest SHA-256 de interface de 32 bytes calculado sobre a IDL canonizada (prefixo `HQQ-BINDGEN-IDL-V1\n`). Caso o cliente Go e o worker C tenham sido compilados a partir de esquemas IDL incompatíveis, o handshake rejeita a conexão no bootstrap.

### 3. Execução binária à prova de adulteração (`gosuda.org/hqq/secureexec`)

Mover código C para um binário worker suscita uma questão de supply chain: como o processo Go assegura que o binário worker em disco não foi modificado ou substituído entre a verificação e a execução?

Invocar `crypto/sha256` sobre um caminho de arquivo seguido de `os/exec.Command(path).Start()` deixa aberta uma janela Time-of-Check to Time-of-Use (TOCTOU) na qual outro processo pode sobrescrever ou trocar o arquivo antes que o kernel o execute. `gosuda.org/hqq/secureexec` elimina essa janela:

- No Linux, `secureexec` abre o binário, transmite seu conteúdo para um file descriptor anônimo em memória criado via `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)` enquanto calcula seu hash SHA-256, verifica o hash contra um digest fixado de 32 bytes ou um manifesto de release assinado com Ed25519 (`cmd/hqq-manifest`), aplica `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)` para que nenhum processo do sistema possa mutar as páginas e inicia o processo filho a partir do descriptor selado.
- No macOS e no Windows, `secureexec` materializa os binários verificados em diretórios de cache com permissões bloqueadas indexados pelo digest SHA-256 e verifica o tamanho do arquivo e a integridade do digest antes da inicialização.

### 4. Supervisão de processos com lifeline do pai (`gosuda.org/hqq/launch`)

Quando uma aplicação Go inicia um processo worker C em segundo plano, o worker jamais deve sobreviver ao seu pai como processo órfão, mesmo que o processo pai Go seja encerrado com `SIGKILL` (`kill -9`) e não consiga executar handlers de limpeza `defer`.

`gosuda.org/hqq/launch` impõe o acoplamento de tempo de vida por meio de um pipe anônimo do OS passado para a entrada padrão do worker com a flag `--parent-stdin`. O pai Go mantém a extremidade de escrita do pipe e nunca escreve nela; o worker C monitora a extremidade de leitura em uma lifeline thread dedicada. Se o processo Go encerrar normalmente, entrar em panic ou for morto pelo kernel do OS (`SIGKILL` ou OOM killer), o kernel fecha imediatamente o descritor de escrita. O worker C recebe `EOF` no pipe em questão de microssegundos, interrompe quaisquer chamadas ativas, executa os destrutores dos handles da sessão, remove os links dos arquivos de shared memory e encerra-se de forma limpa.

## Início rápido: chamando um serviço gerado

Com `hqq-bindgen` e `launch`, invocar um worker C isolado a partir de Go assemelha-se a um cliente Go tipado convencional, mantendo `CGO_ENABLED=0`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"gosuda.org/hqq/bindgen/rt"
	"gosuda.org/hqq/launch"
	"gosuda.org/hqq/secureexec"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hash, err := secureexec.ParseHash("7649b1b45dacd934cde8149f35f4fcc3937f6486fbac23ce976466719b3752bb")
	if err != nil {
		log.Fatal(err)
	}

	listener, err := launch.NewListenerName("demo")
	if err != nil {
		log.Fatal(err)
	}

	srv, err := launch.Start(ctx, launch.Config{
		Binary:   "/path/to/verified-worker",
		SHA256:   hash,
		Listener: listener,
		Args:     []string{listener},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	fmt.Printf("worker running on shared-memory listener %s (opts=%+v)\n", listener, rt.SessionOptions{})
}
```

## Estrutura do repositório

Cada subsistema em `gosuda.org/hqq` é organizado em pacotes concisos com fronteiras explícitas:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) e primitivas de baixo nível de ring em shared memory
├── advanced.go / slotpool.go  # Dispatcher Advanced (MPMC), slot pool e completion table
├── shm_*.go / wait_*.go       # mmap/CreateFileMapping e futex/ulock/WaitOnAddress específicos por OS
├── c/                         # Biblioteca de transporte C11 (hqq.c) e runtime de servidor RPC (hqq_rpc.c)
├── bindgen/                   # Parser de IDL hqq-bindgen, verificador (V1-V41) e gerador de código Go/C11
│   └── rt/                    # Runtime cliente Go zero-allocation para serviços gerados
├── secureexec/                # Verificação de manifesto SHA-256 / Ed25519 e execução selada via memfd
├── launch/                    # Supervisor de processos worker com gerenciamento de lifeline --parent-stdin
├── cmd/hqq-manifest/          # Ferramenta CLI para geração e assinatura de manifestos de binários de release
└── spec/                      # Especificações executáveis de wire e vetores de teste golden (BINDGEN.md)
```

Para observar como o HQQ viabiliza substituições de produção diretas para duas das bibliotecas `cgo` mais amplamente utilizadas no ecossistema Go, consulte os pacotes complementares construídos sobre esta stack:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: driver `database/sql` substituto direto compatível com `github.com/mattn/go-sqlite3`, executando SQLite `3.54.1` nativo em C sobre shared memory com batch prefetching em pipeline.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: substituto direto para `github.com/DataDog/zstd`, executando `libzstd 1.5.7` nativo em C em um worker isolado em shared memory com contextos zero-allocation e bulk batching.
- **Repositório GitHub**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
