---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Estrutura de runtime de linguagens managed e análise de assembly AMD64 de binários Go
description: Comparação entre os modelos de execução de linguagens managed e unmanaged, e análise da verificação de stack e da estrutura de chamadas de funções de runtime em binários Go por meio de assembly AMD64 extraído com go tool objdump.
language: pt
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## O que é uma linguagem managed?

Uma linguagem managed, diferentemente de uma linguagem unmanaged (isto é, uma linguagem que apenas executa a lógica escrita pelo programador sem grandes desvios), executa GC, otimizações de runtime, green threads, tratamento de concorrência e recursos semelhantes no próprio runtime, eliminando a necessidade de o usuário realizar um gerenciamento de baixo nível arriscado.
No caso dessas linguagens, há a vantagem de permitir que o desenvolvimento se concentre exclusivamente na lógica de negócio; por outro lado, o comportamento real do programa pode divergir da intuição do programador, razão pela qual ajustes refinados de runtime tornam-se por vezes necessários.
Primeiramente, examinaremos a linguagem Go, que dentre as linguagens managed é a mais fiel à filosofia minimalista e apresenta um assembly transparente.

### Estrutura de um binário em Go

| .text              | .data         | .gopclntab, .typelink etc. |
| ------------------ | ------------- | ------------------------ |
| Código de máquina a ser executado | Dados a serem armazenados | Seções de runtime da linguagem         |

Como a linguagem Go não realiza uma tradução direta de 1:1 para código de máquina daquilo que o usuário escreve, a lógica da seção .text encontra-se intimamente associada às seções de runtime da linguagem.
Além disso, funções como runtime.printnl(), que não foram escritas explicitamente pelo usuário, são adicionadas ao assembly da seção .text.
Por meio dessa inserção automática de código, a linguagem Go auxilia o desenvolvedor a se desvincular do gerenciamento manual.

### Observando apenas a função main em Go

Para começar, escrevamos um código de exemplo simples, main.go, e examinemos a partir da função main **em uma máquina AMD64**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Em seguida, realiza-se o build da seguinte maneira.

```bash
go build main.go

```

Go fornece o utilitário go tool para facilitar o debugging de baixo nível.
Para visualizar apenas o assembly correspondente à função main dentro do pacote main por meio do go tool, utiliza-se o comando abaixo.

```bash
go tool objdump -s "main\.main" ./main

```

### Assembly

```go
TEXT main.main(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:7             0x468f60                493b6610                CMPQ SP, 0x10(R14)
  main.go:7             0x468f64                762f                    JBE 0x468f95
  main.go:7             0x468f66                55                      PUSHQ BP
  main.go:7             0x468f67                4889e5                  MOVQ SP, BP
  main.go:7             0x468f6a                4883ec10                SUBQ $0x10, SP
  main.go:8             0x468f6e                90                      NOPL
  main.go:4             0x468f6f                e8cca3fcff              CALL runtime.printlock(SB)
  main.go:4             0x468f74                488d05da290100          LEAQ 0x129da(IP), AX
  main.go:4             0x468f7b                bb0b000000              MOVL $0xb, BX
  main.go:4             0x468f80                e83bacfcff              CALL runtime.printstring(SB)
  main.go:4             0x468f85                e8f6a5fcff              CALL runtime.printnl(SB)
  main.go:4             0x468f8a                e811a4fcff              CALL runtime.printunlock(SB)
  main.go:9             0x468f8f                4883c410                ADDQ $0x10, SP
  main.go:9             0x468f93                5d                      POPQ BP
  main.go:9             0x468f94                c3                      RET
  main.go:7             0x468f95                e8e6afffff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:7             0x468f9a                ebc4                    JMP main.main(SB)

```

- A instrução CMPQ compara o stack pointer (SP) atual com o valor de stack guard armazenado no registrador do bloco de controle da goroutine (R14) a fim de verificar se há espaço suficiente no stack frame da goroutine corrente; caso o espaço seja insuficiente, realiza-se um salto (JBE) para o endereço 0x468f95, que constitui o entrypoint de expansão do stack.
- Executa-se PUSHQ BP para empilhar e preservar o base pointer anterior.
- Copia-se o stack pointer (SP) atual para o registrador do base pointer (BP), fixando o ponto de referência do stack no início da função.
- Em seguida, alocam-se 16 bytes de espaço no stack para variáveis locais (SUBQ $0x10, SP) e emprega-se NOPL como instrução nula para efetuar o alinhamento de cache da CPU.
- No runtime de Go, invoca-se runtime.printlock(SB) para adquirir um lock visando à sincronização da saída padrão interna de strings.
- Mediante a instrução LEAQ, armazena-se o endereço inicial da string alocada como constante ("Hello World") no registrador de propósito geral AX, utilizado como primeiro parâmetro segundo a especificação da ABI de Go.
- Subsequentemente, armazena-se o valor correspondente ao comprimento da string no registrador do segundo parâmetro, BX (MOVL $0xb, BX, isto é, 11 em notação decimal).
- Invoca-se runtime.printstring(SB) para imprimir no console com base nas informações fornecidas em AX (endereço dos dados) e BX (comprimento).
- Chama-se runtime.printnl(SB) para efetuar a quebra de linha.
- Concluída a saída, libera-se o lock por meio de runtime.printunlock(SB).
- Com ADDQ $0x10, SP, restaura-se a memória de stack de 16 bytes previamente alocada.
- Com POPQ BP, restaura-se o base pointer anterior.
- Mediante RET, devolve-se o controle ao ponto em que a função foi invocada.
- Caso o espaço tenha se mostrado insuficiente na verificação inicial do stack, invoca-se runtime.morestack_noctxt.abi0(SB) no endereço 0x468f95 para expandir dinamicamente o stack em runtime, conforme esperado de uma linguagem managed.
- Terminada a expansão do stack, retorna-se (JMP) ao ponto de entrada de main.main(SB).
  Como se observa, o assembly da lógica de negócio é bastante claro, apresentando apenas o acréscimo de uma fina camada de gerenciamento de runtime.

### Na ausência de otimizações

O formato apresentado acima resulta do fato de o compilador Go aplicar automaticamente inlining para otimizar as duas funções separadas. Contudo, para fins didáticos, impediremos neste caso que sayHello sofra inlining.
Para tanto, compila-se o código-fonte com a seguinte flag.

```bash
go build -gcflags="-l" main.go

```

Ao inspecionar o resultado no shell, constata-se a presença de instruções de assembly redundantes.

```bash
yjlee@elegant:~/compare-assembly/go$ go build -gcflags="-l" main.go

go tool objdump -s "main\.sayHello" ./main
TEXT main.sayHello(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:3             0x468f60                493b6610               CMPQ SP, 0x10(R14)
  main.go:3             0x468f64                7636                   JBE 0x468f9c
  main.go:3             0x468f66                55                     PUSHQ BP
  main.go:3             0x468f67                4889e5                 MOVQ SP, BP
  main.go:3             0x468f6a                4883ec10               SUBQ $0x10, SP
  main.go:5             0x468f6e                4889442420             MOVQ AX, 0x20(SP)
  main.go:5             0x468f73                48895c2428             MOVQ BX, 0x28(SP)
  main.go:4             0x468f78                e8c3a3fcff             CALL runtime.printlock(SB)
  main.go:4             0x468f7d                488b442420             MOVQ 0x20(SP), AX
  main.go:4             0x468f82                488b5c2428             MOVQ 0x28(SP), BX
  main.go:4             0x468f87                e834acfcff             CALL runtime.printstring(SB)
  main.go:4             0x468f8c                e8efa5fcff             CALL runtime.printnl(SB)
  main.go:4             0x468f91                e80aa4fcff             CALL runtime.printunlock(SB)
  main.go:5             0x468f96                4883c410               ADDQ $0x10, SP
  main.go:5             0x468f9a                5d                     POPQ BP
  main.go:5             0x468f9b                c3                     RET
  main.go:3             0x468f9c                4889442408             MOVQ AX, 0x8(SP)
  main.go:3             0x468fa1                48895c2410             MOVQ BX, 0x10(SP)
  main.go:3             0x468fa6                e8d5afffff             CALL runtime.morestack_noctxt.abi0(SB)
  main.go:3             0x468fab                488b442408             MOVQ 0x8(SP), AX
  main.go:3             0x468fb0                488b5c2410             MOVQ 0x10(SP), BX
  main.go:3             0x468fb5                eba9                   JMP main.sayHello(SB)

```

Ao desabilitar o inlining, são inseridas operações MOVQ que recarregam os valores em offsets do stack pointer, como 0x20(SP), com o intuito de preservar os parâmetros (AX, BX) em conformidade com a convenção de chamada de funções.
Verifica-se, portanto, que o alvo das otimizações do compilador consiste justamente nessas operações desnecessárias de movimentação de memória e no overhead de chamadas.

### Próxima etapa

Na próxima etapa, serão abordadas as estruturas if e switch na linguagem Go. Posteriormente, havendo disponibilidade de tempo, pretende-se analisar também as seções de runtime de Go.