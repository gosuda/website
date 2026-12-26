---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: Compressão Drop-In compatível com DataDog/zstd com Zero CGO e Isolamento contra Falhas'
description: Biblioteca Go Zstandard com CGO_ENABLED=0 que executa a biblioteca C oficial libzstd 1.5.7 em um processo worker de memória compartilhada com uma API compatível com DataDog/zstd, contextos reutilizáveis e processamento em lote bulk.
language: pt
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` é uma biblioteca de compressão Go com `CGO_ENABLED=0` que executa o motor oficial em C Zstandard (`libzstd 1.5.7`) dentro de um processo `worker` isolado por meio da memória compartilhada [HQQ](https://gosuda.org/hqq). Ela fornece uma API de substituição `drop-in` para `github.com/DataDog/zstd` (incluindo `Compress`/`Decompress` `one-shot`, `io.Writer`/`io.Reader` em `streaming`, dicionários pré-processados e contextos reutilizáveis de `zero-allocation`), mantendo a execução em C completamente fora do espaço de endereçamento do `runtime` Go.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Por Que a Descompressão Deve Ficar Fora do Seu `heap` Go

Em ambientes de `backend` em produção, a compressão e a descompressão situam-se diretamente na fronteira de entradas não confiáveis. Coletores de `log`, `message brokers`, `gateways` RPC e motores de armazenamento descomprimem gigabytes de `frames` fornecidos externamente a cada minuto.

Muitas equipes Go optam por `github.com/DataDog/zstd` porque ela se vincula diretamente à biblioteca C `libzstd` oficial: a implementação em C oferece alto `throughput` em núcleo único, taxas de compressão por dicionário altamente eficientes em registros pequenos e arenas em C `off-heap` (`ZSTD_CCtx` e `ZSTD_DCtx`) que não inflam os tempos de varredura de `garbage-collection` do Go.

A vinculação de `libzstd` a um serviço Go por meio de `cgo`, contudo, acarreta dois inconvenientes operacionais:

1. **Fricção na Compilação e na Implantação**: Assim como `go-sqlite3`, `DataDog/zstd` exige `CGO_ENABLED=1` e uma `toolchain` de compilação C para o alvo desejado. A compilação cruzada de serviços ou a geração de binários estáticos para `linux/arm64` ou `windows/arm64` requer `sysroots` C externos.
2. **Espaço de Endereçamento Compartilhado em Entradas Não Confiáveis**: Descomprimir `payloads` corrompidos ou adversariais no mesmo espaço de endereçamento virtual do servidor Go significa que qualquer falha no código nativo em C ou no tratamento de dicionários personalizados pode encerrar todo o processo Go.

`gosuda.org/zstd` preserva exatamente o motor C `libzstd 1.5.7` oficial e a API familiar de `github.com/DataDog/zstd`, mas desloca a execução em C para um processo filho verificado (`zstd_server`), conectado ao programa Go por meio de memória compartilhada alinhada a `cache-line`.

## Substituição `Drop-In` para `github.com/DataDog/zstd`

A migração a partir de `github.com/DataDog/zstd` exige alterar apenas o caminho de importação para `"gosuda.org/zstd"`. Não é necessária nenhuma instalação de binário externo nem código de configuração adicional: na primeira chamada, `gosuda.org/zstd` materializa um binário `zstd_server` embutido com atestação SLSA para a plataforma correspondente, verifica seu resumo criptográfico SHA-256 via `gosuda.org/hqq/secureexec` e abre um `pool` de sessões em memória compartilhada.

```go
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"gosuda.org/zstd"
)

func main() {
	// 1. Compress / Decompress one-shot (espelha github.com/DataDog/zstd)
	src := []byte("shared-memory zstd payload without cgo")
	compressed, err := zstd.CompressLevel(nil, src, zstd.BestSpeed)
	if err != nil {
		log.Fatal(err)
	}
	plain, err := zstd.Decompress(nil, compressed)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("one-shot: %d bytes -> %d bytes (%s)\n", len(src), len(compressed), plain)

	// 2. Writer e Reader em streaming com suporte a dicionário
	var buf bytes.Buffer
	w := zstd.NewWriterLevel(&buf, zstd.DefaultCompression)
	if _, err := w.Write(src); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}

	r := zstd.NewReader(&buf)
	defer r.Close()
	streamed, err := io.ReadAll(r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("streamed: %s\n", streamed)
}
```

### Plataformas Suportadas e Binários Embutidos

Todas as seis plataformas-alvo são distribuídas com binários `worker` pré-compilados e fixados por SHA-256, embutidos mediante `build tags` específicos de plataforma (`internal/embedded/embed_<goos>_<goarch>.go`):

| Sistema Operacional Alvo | Arquitetura Alvo (`GOARCH`) | Binário Embutido                | Tamanho do Binário | Toolchain de Compilação e Proveniência            |
| :----------------------- | :-------------------------- | :------------------------------ | -----------------: | :------------------------------------------------ |
| **Linux**                | `amd64`, `arm64`            | `zstd_server_linux_<arch>`      |     ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**                | `arm64`, `amd64`            | `zstd_server_darwin_<arch>`     |     ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows**              | `amd64`                     | `zstd_server_windows_amd64.exe` |           ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows**              | `arm64`                     | `zstd_server_windows_arm64.exe` |           ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Por Dentro do Caminho de Dados em Memória Compartilhada

Para manter o `throughput` competitivo com o `cgo` em processo, `gosuda.org/zstd` evita serialização por `socket` e alocações no `heap` durante o `hot path`.

### 1. Codificação de `Slot` com `Zero-Allocation` (`zstd_ctx.go` e `c/zstd_hooks.c`)

Ao utilizar um `zstd.Ctx` reutilizável (ou quando as funções de nível de pacote `Compress` e `Decompress` tomam emprestado um `Ctx` do `pool` interno de sessões), os dados fluem diretamente pelo `slot` mapeado de `StandardLink`:

```text
Go Caller (zstd.Ctx)                    Shared-Memory Slot                    C11 Worker (zstd_hooks.c)
--------------------                    ------------------                    -------------------------
src []byte  ------------------------->  Request Slot Payload  ------------->  ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Response Slot Payload <-------------  Writes compressed frame directly
                                                                              into shared response slot
```

1. O cliente gerado pelo `hqq-bindgen` copia `src` diretamente para o `slot` de requisição mapeado em memória e alterna a palavra de sequência do `SeqLock`.
2. O `worker` em C lê `src` diretamente no local (`in place`) a partir do `slot` de requisição e passa o ponteiro do `payload` do `slot` de resposta diretamente como `buffer` de destino para `ZSTD_compressCCtx` ou `ZSTD_decompressDCtx`.
3. O cliente Go copia o `slice` resultante do `slot` de resposta para o `slice` `dst` fornecido pelo chamador. Em estado estacionário, `ctx.CompressTo(dst, src, level)` e `ctx.DecompressInto(dst, src)` executam `0 allocs/op`.

Os dicionários pré-processados (`CDict` e `DDict`) residem no `worker` em C sob `handles` de 64 bits verificados por geração (`handle CDict`, `handle DDict` em `zstd.idl`). Criar um dicionário uma única vez por meio de `ctx.NewCDict(rawDict, level)` analisa as tabelas do dicionário dentro do `worker` em C e retorna um `handle` leve que pode ser reutilizado em milhares de chamadas sem reenviar os bytes do dicionário.

### 2. Amortização do `Overhead` de IPC com Enquadramento `Bulk` (`zstd_bulk.go`)

Para `payloads` grandes (16 KiB ou mais), o `round trip` de ~200 ns em memória compartilhada é desprezível em comparação ao tempo de CPU gasto dentro de `libzstd`. Para cargas de trabalho que comprimem simultaneamente milhares de pequenas mensagens de 100 bytes a 1 KiB, contudo, arcar até mesmo com 200 ns por item acumula-se rapidamente.

`gosuda.org/zstd` disponibiliza `CompressBulk` e `DecompressBulk` em `BulkCtx` (`zstd_bulk.go`) para eliminar os `round trips` por item:

```go
bctx, err := client.NewBulkCtx(1 << 20)
if err != nil {
	log.Fatal(err)
}
defer bctx.Close()

items := [][]byte{
	[]byte(`{"event":"login","user":101}`),
	[]byte(`{"event":"purchase","user":101,"amount":4200}`),
	[]byte(`{"event":"logout","user":101}`),
}
compressedItems, err := bctx.CompressBulk(nil, items, zstd.DefaultCompression)
```

`CompressBulk` empacota todo o lote `[][]byte` em um único `frame` de requisição prefixado por comprimento na memória compartilhada. O `worker` em C percorre cada item em C (`compress_bulk` em `c/zstd_hooks.c`), escreve todos os `frames` comprimidos de forma contígua no `slot` de resposta e retorna o lote inteiro em um único `round trip` de memória compartilhada.

### 3. Sobrevivência ao Encerramento do `Worker` Sem Derrubar o Chamador

Como `zstd_server` executa em um processo separado do sistema operacional, uma falha fatal no interior do `worker` em C jamais derruba a aplicação Go:

- Caso `zstd_server` seja encerrado externamente (por exemplo, por `SIGKILL` ou por um evento de OOM), a camada de transporte HQQ detecta imediatamente a interrupção do par e retorna um `*rt.TransportError` tipado a partir da chamada `Compress` ou `Decompress` em andamento.
- As funções de nível de pacote (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) detectam automaticamente que o `worker` padrão compartilhado não está mais ativo, iniciam uma nova instância verificada de `zstd_server` na próxima chamada e retomam a operação normal.

## Estrutura do Repositório

A base de código separa a fachada `drop-in` de `DataDog/zstd` das primitivas de sessão e de processamento `bulk` de baixo nível do `hqq-bindgen`:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # API drop-in Compress/Decompress, pool de autorrecuperação e hashes SHA-256
├── zstd_stream.go             # Writer/Reader em streaming (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Wrappers Ctx, CDict e DDict de zero-allocation sobre hqq-bindgen
├── zstd_bulk.go               # Enquadramento CompressBulk e DecompressBulk em round trip único
├── zstd.go                    # Cliente Go hqq-bindgen gerado para o serviço IDL zstd
├── zstd.idl                   # Esquema IDL HQQ que define Context, CDict, DDict e métodos RPC
├── internal/embedded/         # Binários zstd_server //go:embed marcados por plataforma (6 alvos OS/Arch)
└── c/                         # Implementação do servidor C11 (zstd_server.c, zstd_hooks.c, main.c)
```

## Primeiros Passos

Instale `gosuda.org/zstd` com `go get` e utilize-a com `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **Repositório GitHub**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Arquitetura e Benchmarks**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **Runtime Principal HQQ**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
