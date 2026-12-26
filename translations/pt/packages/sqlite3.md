---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: Driver database/sql com CGO_ENABLED=0 sobre Shared-Memory IPC'
description: Driver database/sql drop-in para SQLite 3.54.1 em Go com CGO_ENABLED=0, isolamento de worker em memória compartilhada HQQ, batch row prefetching de 64 KiB e binários atestados com SLSA.
language: pt
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` é um `driver` `database/sql` com `CGO_ENABLED=0` para Go que executa a `amalgamation` oficial em C do SQLite `3.54.1` no interior de um processo `worker` isolado por meio de `rings` de memória compartilhada [HQQ](https://gosuda.org/hqq). O módulo é registado sob o nome padrão de `driver` `"sqlite3"`, suporta parâmetros de consulta `DSN` de `github.com/mattn/go-sqlite3`, incorpora binários de servidor pré-compilados atestados com SLSA para seis alvos de sistema operativo e arquitetura, e emprega `request pipelining` com `batch prefetching` de 64 KiB para superar o `cgo` em processo em consultas de múltiplas linhas.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## Por que outro Driver SQLite para Go?

O SQLite constitui um dos componentes de software mais amplamente implantados em todo o mundo; contudo, a sua utilização a partir de Go tem historicamente obrigado os engenheiros a uma escolha desconfortável entre simplicidade de compilação e fidelidade do motor.

Por um lado, encontra-se `github.com/mattn/go-sqlite3`, a referência consolidada da comunidade. Este `wrapper` encapsula diretamente a `amalgamation` oficial em C do SQLite via `cgo`. Obtém-se o verdadeiro `query planner` em C, semântica completa de concorrência `WAL` e gestão previsível de memória em C. O custo reside em `CGO_ENABLED=1`: as compilações locais e os `pipelines` de `CI` tornam-se mais lentos, imagens de contentor mínimas `scratch` ou `distroless` exigem bibliotecas de `runtime` em C compatíveis, o `cross-compiling` para outro sistema operativo ou arquitetura de CPU requer uma `cross-toolchain` completa em C, e qualquer corrupção de memória em C partilha o espaço de endereçamento do processo Go.

Por outro lado, existem implementações de SQLite em Go puro geradas mediante tradução mecânica da `amalgamation` em C para código-fonte Go sobre um `runtime` em C emulado (`libc`). Estas restabelecem `CGO_ENABLED=0`, tornando as compilações triviais. Todavia, sob cargas de trabalho sustentadas, o `heap` em C traduzido e as alocações Go por linha aumentam a pressão sobre o `garbage collector`, e casos-limite subtis relativos a `locking`, `busy timeouts` ou interrupção de instruções podem divergir das compilações nativas em C.

Desenvolvemos `gosuda.org/sqlite3` de modo a que as aplicações Go não precisem de optar entre `CGO_ENABLED=0` e o verdadeiro motor SQLite em C. Ao compilar a `amalgamation` oficial em C do SQLite `3.54.1` num servidor dedicado de memória compartilhada (`hqq-sqlite-server`) e ao comunicar através de `gosuda.org/hqq`, o seu binário Go compila com `CGO_ENABLED=0` enquanto executa SQLite em C inalterado e otimizado com `-O3` para além de uma fronteira de processo.

## Execução Zero-Config: de `go get` a `sql.Open`

A substituição de `github.com/mattn/go-sqlite3` numa base de código Go existente exige apenas a alteração do caminho do `blank import`. O `driver` regista-se como `"sqlite3"` (e `"hqq-sqlite"` para seleção explícita) e aceita as mesmas `query strings` de `DSN`:

```go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	_ "gosuda.org/sqlite3"
)

func main() {
	dsn := "file:app.db?_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate&_foreign_keys=on"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (name) VALUES (?)`, "Ada Lovelace"); err != nil {
		log.Fatal(err)
	}

	var id int64
	var name string
	if err := db.QueryRowContext(ctx, `SELECT id, name FROM users WHERE name = ?`, "Ada Lovelace").Scan(&id, &name); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("user #%d: %s\n", id, name)
}
```

### Binários Worker Incorporados e Atestados com SLSA

Uma questão natural ao tomar conhecimento de que uma biblioteca utiliza um processo `worker` em C é: _"É necessário instalar ou distribuir um binário C separado em conjunto com o meu programa Go?"_

Não. `gosuda.org/sqlite3` incorpora binários `hqq-sqlite-server` pré-compilados para todos os seis alvos principais diretamente no interior de ficheiros Go com etiquetas de plataforma (`internal/embedded/embed_<goos>_<goarch>.go`). Uma vez que as restrições de compilação de Go compilam exclusivamente o ficheiro correspondente aos valores de destino de `GOOS` e `GOARCH`, a compilação cruzada `GOOS=linux GOARCH=arm64 go build` incorpora automaticamente apenas o binário de servidor `linux/arm64` de aproximadamente 1,4 MiB.

| Sistema Operativo Alvo | Arquitetura Alvo (`GOARCH`) | Binário Incorporado                   | Toolchain de Compilação e Proveniência            |
| :--------------------- | :-------------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**              | `amd64`, `arm64`            | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**              | `arm64`, `amd64`            | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows**            | `amd64`                     | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows**            | `arm64`                     | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Quando `sql.Open` estabelece a sua primeira ligação, `autolaunch.go` materializa o binário incorporado no diretório de cache do utilizador (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), verifica o seu resumo criptográfico SHA-256 face ao mapa fixado `ReleaseHashes` em `hashes.go` através de `gosuda.org/hqq/secureexec`, e inicia o `worker` com `--parent-stdin` para que o seu ciclo de vida fique estritamente vinculado ao processo Go.

### Compatibilidade Clean-Room com `DSN` de `mattn/go-sqlite3`

Para funcionar como um verdadeiro substituto `drop-in`, o analisador sintático de `DSN` (`dsn.go`) implementa uma réplica `clean-room` dos parâmetros de ligação e `pragma` utilizados nas bases de código `mattn/go-sqlite3`:

| Parâmetro de Consulta DSN                                                                     | Valores Aceites                                         | Efeito no SQLite                                                                                   |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Inteiro em milissegundos (ex.: `5000`)                  | Invoca `sqlite3_busy_timeout(db, ms)` aquando da abertura da sessão.                               |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Executa `PRAGMA journal_mode = <mode>`.                                                            |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Seleciona `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` ou `BEGIN DEFERRED` para `db.BeginTx`.              |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Executa `PRAGMA foreign_keys = ON/OFF`.                                                            |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Executa `PRAGMA synchronous = <level>`.                                                            |
| `_cache_size`                                                                                 | Inteiro em páginas ou `-KiB` (ex.: `-20000`)            | Executa `PRAGMA cache_size = <val>`.                                                               |
| `_loc`                                                                                        | `auto` ou fuso horário IANA (ex.: `UTC`, `Asia/Seoul`)  | Converte colunas de texto `DATETIME`/`TIMESTAMP` em `*time.Time` na localização de destino.        |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Define `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` ou `SQLITE_OPEN_MEMORY`. |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Valores booleanos ou inteiros de modo                   | Aplica o respetivo `PRAGMA` de sessão na inicialização da ligação.                                 |

## Converter o Isolamento de Processos numa Vantagem de Throughput

À primeira vista, executar o SQLite num processo separado parece dever ser mais lento do que invocar `sqlite3_step` em processo através de `cgo`. Na prática, verifica-se o oposto assim que uma consulta devolve mais do que uma única linha.

### O Custo Oculto das Chamadas `cgo` Linha a Linha

Num `driver` SQLite convencional baseado em `cgo`, `database/sql` conduz a iteração uma linha e uma coluna de cada vez. A leitura de 1.000 linhas com 4 colunas desencadeia:

- 1.000 chamadas `cgo` a `sqlite3_step`
- 4.000 chamadas `cgo` a `sqlite3_column_type` e `sqlite3_column_int64` / `sqlite3_column_text`
- Milhares de travessias individuais de fronteira entre o escalonador de Go e a pilha de C

### Request Pipelining e Batch Prefetching de 64 KiB

`gosuda.org/sqlite3` elimina as travessias de fronteira por linha ao redesenhar o protocolo de comunicação em torno de dois mecanismos presentes em `stmt.go`, `rows.go` e `sqlite3/server/sqlite3_hooks.c`:

```text
Cliente Go (stmt.go / rows.go)                      Worker C11 (sqlite3_hooks.c)
------------------------------                      ----------------------------
1. Pipeline num único flight:
   ResetAsync + BindValuesAsync
   + StmtInfoAsync + FetchRowsAsync(128)  =======>  reset -> bind -> stmt_info ->
                                                    ciclo sqlite3_step() até 128 linhas
                                          <=======  Lote 1 (linhas 1..128 empacotadas num slot de 64 KiB)
2. Dispara imediatamente o prefetch:
   FetchRowsAsync(128) (Lote 2)           =======>  ciclo sqlite3_step() para as linhas 129..256
   Enquanto C avança o Lote 2, o chamador
   Go lê as linhas 1..128 do Lote 1!      <=======  Lote 2 pronto em memória compartilhada
```

1. **Single-Flight Query Pipelining (`stmt.go`)**: Quando `QueryContext` ou `Stmt.QueryContext` executa uma instrução só de leitura, `s.query()` submete `reset`, `bind_values`, `stmt_info` (na primeira execução) e `fetch_rows` de forma assíncrona num único `flight` em memória compartilhada. Todas as quatro operações são executadas consecutivamente no `worker` em C e devolvidas numa única viagem de ida e volta (`round trip`).
2. **Ciclos Batch Otimizados em C e Prefetch Assíncrono (`rows.go`)**: No interior de `fetch_rows` (`sqlite3_hooks.c`), o `worker` em C avança `sqlite3_step(stmt)` num ciclo nativo em C, codificando até `FetchSize` linhas (predefinição de 128) diretamente no `slot` de resposta em memória compartilhada de 64 KiB até que o limite do lote seja atingido, o `slot` fique cheio ou ocorra `SQLITE_DONE`. Assim que `rows.ingest()` descodifica o Lote 1, dispara `FetchRowsAsync` para o Lote 2 antes de devolver a primeira linha ao chamador. Enquanto o código Go lê o Lote 1, o `worker` em C já se encontra a processar o Lote 2 noutro núcleo de CPU.

Em Apple M4 (`darwin/arm64`), a comparação entre `gosuda.org/sqlite3` (`CGO_ENABLED=0`) e `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) na mesma base de dados SQLite evidencia o efeito do `batching` e do `pipelining`:

| Carga de Trabalho                      | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Velocidade Relativa                          |
| :------------------------------------- | -------------------------------------: | ------------------------------------: | :------------------------------------------- |
| **Seleção Pontual (`QueryRow` por PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01x (paridade, 11x menos alocações)**    |
| **Leitura de 100 Linhas (`rows.Next`)** |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78x mais rápido**                        |
| **Leitura de 1.000 Linhas (`rows.Next`)** |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77x mais rápido**                        |
| **Inserção Preparada (`Autocommit`)**  |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10x mais rápido (0 alocações)**          |
| **Lote de Transação de 100 Linhas**    |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01x (500x menos alocações)**             |

## Cancelamento, Path Sandboxing e Recuperação do Connection Pool

A execução do SQLite num `worker` isolado reforça igualmente a forma como o `driver` lida com `timeouts`, instruções SQL não fidedignas e fronteiras do sistema de ficheiros:

- **Cancelamento Determinístico de Contexto (`conn.go` e `errors.go`)**: Cada chamada ao `driver` ativa uma proteção ligeira `context.AfterFunc` (`cn.guard`). Se o `context.Context` do chamador for cancelado ou se o seu prazo expirar enquanto uma consulta recursiva morosa ou uma espera por `lock` estiver em execução no servidor, a proteção marca a ligação como inválida, encerra a ligação de sessão local e envia uma trama `Cancel()` fora de banda. O `worker` em C invoca imediatamente `sqlite3_interrupt(db)`, desbloqueando `sqlite3_step`, enquanto o `driver` Go mapeia o estado resultante `SQLITE_INTERRUPT` para `context.Canceled` ou `context.DeadlineExceeded` e instrui `database/sql` a substituir a ligação no `pool`.
- **Sandboxing de Diretórios (`sqlsrv_pathrules.c`)**: O `worker` em C impõe regras de caminho `--allow-dir` em todas as chamadas `open_v2`, resolvendo `symlinks` e rejeitando travessias relativas `..` fora do diretório permitido. As funcionalidades `sqlite3_load_extension` e `SQLITE_LIMIT_ATTACHED` encontram-se desativadas por predefinição para que eventuais injeções de SQL não consigam evadir-se do diretório da base de dados nem carregar objetos partilhados arbitrários.

## Estrutura do Repositório

O repositório está estruturado de forma a que o pacote de nível superior disponibilize o `driver` `database/sql` `drop-in`, mantendo `launcher/` e `sqlite3/` acessíveis para implantações avançadas com servidor personalizado:

```text
gosuda.org/sqlite3
├── driver.go / api.go         # Registo do driver database/sql ("sqlite3") e API Connector
├── dsn.go                     # Analisador DSN clean-room de mattn/go-sqlite3 e configuração de pragma
├── conn.go / tx.go            # Ciclo de vida da sessão, guarda de contexto e máquina de estados de transação
├── stmt.go / rows.go          # Single-flight request pipelining e batch prefetching de 64 KiB
├── errors.go                  # Códigos de erro primários/estendidos tipados do SQLite e correspondência sentinel
├── autolaunch.go / hashes.go  # Materialização zero-config do servidor incorporado e fixação SHA-256
├── internal/embedded/         # Binários //go:embed com etiquetas de plataforma (linux, darwin, windows)
├── launcher/                  # Supervisor de processos configurável para implantações de servidor personalizado
└── sqlite3/                   # Cliente Go hqq-bindgen gerado e código-fonte do servidor SQLite em C11
    └── server/                # Implementação do servidor em C11 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Primeiros Passos

Instale o módulo com `go get` e abra a sua base de dados com `sql.Open("sqlite3", dsn)`:

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **Repositório GitHub**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **Referência de DSN e Pragma**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Arquitetura e Protocolo de Comunicação**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)
