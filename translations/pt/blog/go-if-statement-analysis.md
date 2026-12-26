---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Geração de código Assembly AMD64 para declarações condicionais (if) em Go e análise de instruções de desvio
description: Comparação entre o processo pelo qual o compilador Go traduz declarações condicionais if-else em instruções de desvio de linguagem de máquina AMD64, como CMPQ, JGE e JMP, e a geração de código de desvio de um compilador C (-O2).
language: pt
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## A declaração If na linguagem Go

Primeiramente, o motivo pelo qual escolhemos Go reside no fato de que, entre as linguagens modernas, Go produz o Assembly mais 'elegante' e, mesmo quando comparado a linguagens clássicas, a eficiência de suas construções sintáticas mostra-se ocasionalmente esmagadora.

Agora que compreendemos o funcionamento básico de um programa simples em Go na aula anterior, comparemos diretamente Go e Assembly linha por linha.

### Código-fonte

Antes de mais nada, embora o mesmo ocorra em Go, até mesmo compiladores modernos, incluindo o GCC, otimizam automaticamente instruções de desvio que não possuem utilidade prática. Compiladores da linguagem C, como GCC e Clang, também realizam otimizações extremamente agressivas no padrão da indústria -O2, de modo que a era em que o programador dificilmente pode confiar integralmente no compilador consolidou-se definitivamente desde o final do século XX.

Portanto, para que a análise tenha ao menos significado, é necessário fornecer uma condição difícil de prever e substituir por outra construção sintática pelo compilador.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Se substituirmos isso por algo previsível que permita eliminar o desvio, como x = 10,
    // o compilador realizará a otimização e removerá o desvio.
    // Portanto, para observar diretamente esse comportamento em Assembly, na linguagem C utiliza-se -O0
    // ou recorre-se, desde o início, a valores externos imprevisíveis pelo compilador;
    // contudo, como esta seção aborda programação moderna, não utilizaremos o método
    // de desativar a otimização de binários do Go.
    if len(os.Args) < 2 {
        return
    }
    x, _ := strconv.Atoi(os.Args[1])

    if x < 10 {
        println("X is smaller than 10")
    } else {
        println("X is larger or same as 10")
    }
}
```

Nesse caso, visto que o compilador não consegue prever a entrada, a instrução de desvio é traduzida diretamente para linguagem de máquina.

### Linguagem Assembly

```asm
TEXT main.main(SB) /home/yjlee/introduction-to-golang/learn-golang/if-and-switch/golang-if/main.go
  main.go:8             0x47a840                493b6610                CMPQ SP, 0x10(R14)
  main.go:8             0x47a844                7670                    JBE 0x47a8b6
  main.go:8             0x47a846                55                      PUSHQ BP
  main.go:8             0x47a847                4889e5                  MOVQ SP, BP
  main.go:8             0x47a84a                4883ec10                SUBQ $0x10, SP
  main.go:15            0x47a84e                48833d12fb0a0002        CMPQ os.Args+8(SB), $0x2
  main.go:15            0x47a856                7c58                    JL 0x47a8b0
  main.go:15            0x47a858                488b0d01fb0a00          MOVQ os.Args(SB), CX
  main.go:18            0x47a85f                488b4110                MOVQ 0x10(CX), AX
  main.go:18            0x47a863                488b5918                MOVQ 0x18(CX), BX
  main.go:18            0x47a867                e834e8ffff              CALL strconv.Atoi(SB)
  main.go:20            0x47a86c                4883f80a                CMPQ AX, $0xa
  main.go:20            0x47a870                7d1d                    JGE 0x47a88f
  main.go:21            0x47a872                e809befbff              CALL runtime.printlock(SB)
  main.go:21            0x47a877                488d0519f50100          LEAQ 0x1f519(IP), AX
  main.go:21            0x47a87e                bb15000000              MOVL $0x15, BX
  main.go:21            0x47a883                e878c6fbff              CALL runtime.printstring(SB)
  main.go:21            0x47a888                e853befbff              CALL runtime.printunlock(SB)
  main.go:21            0x47a88d                eb1b                    JMP 0x47a8aa
  main.go:23            0x47a88f                e8ecbdfbff              CALL runtime.printlock(SB)
  main.go:23            0x47a894                488d05c8040200          LEAQ 0x204c8(IP), AX
  main.go:23            0x47a89b                bb1a000000              MOVL $0x1a, BX
  main.go:23            0x47a8a0                e85bc6fbff              CALL runtime.printstring(SB)
  main.go:23            0x47a8a5                e836befbff              CALL runtime.printunlock(SB)
  main.go:25            0x47a8aa                4883c410                ADDQ $0x10, SP
  main.go:25            0x47a8ae                5d                      POPQ BP
  main.go:25            0x47a8af                c3                      RET
  main.go:16            0x47a8b0                4883c410                ADDQ $0x10, SP
  main.go:16            0x47a8b4                5d                      POPQ BP
  main.go:16            0x47a8b5                c3                      RET
  main.go:8             0x47a8b6                e845f0feff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:8             0x47a8bb                eb83                    JMP main.main(SB)
```

Utilizando o go tool, é possível obter, de maneira detalhada, a correspondência exata entre cada instrução de código-fonte e seu respectivo código Assembly.

Como o foco desta lição recai sobre instruções de comparação e desvios condicionais if, basta atentar para algumas linhas específicas.

### Instrução CMPQ e Instrução JL

A instrução `CMPQ` destina-se à comparação de tipos de dados de 4 bytes (4 words), e sua etimologia provém de **C**o**MP**are**Q**uadword, abreviada como **CMPQ**.

Observando o endereço de memória `0x47a84e`, encontra-se a instrução `CMPQ os.Args+8(SB), $0x2`.
Nesse caso, compara-se a quantidade de argumentos recebidos pelo programa com o valor hexadecimal `0x2` (isto é, simplesmente 2).

Em seguida, verifica-se se o número de argumentos é inferior a 2 (ou seja, se apenas o próprio programa constitui o argumento), executando um salto após a comparação por meio de `JL`. Trata-se da abreviação de **J**ump, **L**ess than, resultando em **JL**.
Caso, na operação de comparação anterior, o número de argumentos tenha sido inferior a 2, ocorre um salto para o endereço `0x47a8b0`, no qual se encontra `JGE`.
Entretanto, como essa instrução utiliza o registrador `AX`, faz-se necessário compreender a identidade do valor nele armazenado.

### Instrução MOVQ

Posteriormente, utilizando de fato o registrador 'CX' para armazenar o endereço inicial dos dados, é preciso entender como os dados reais são extraídos após a leitura do endereço.

No intervalo `0x47858`-`0x47863`, essa operação é executada de maneira escalonada.

Primeiramente, o endereço inicial do array de argumentos é inserido no registrador CX pela instrução `MOVQ os.Args(SB), CX`. Nesse ponto, é indispensável compreender o tipo string do Go.

O tipo `string` em Go é uma struct composta por 16 bytes, formados por dois campos de dados de 8 bytes cada.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Visualmente, a representação equivale à tabela acima: nos primeiros 8 bytes armazena-se o endereço inicial da string e, nos 8 bytes subsequentes, armazena-se o comprimento da string.

Por conseguinte, o endereço da string é armazenado no registrador AX e o comprimento da string, no registrador BX.

### CALL

Na publicação anterior, ao examinar as funções pertencentes a `runtime`, também havia a instrução CALL precedendo-as.
Essa instrução antecede funções utilizadas em Go e significa literalmente **invocar** determinada função, isto é, CALL. Em seguida, recorre-se à instrução CALL para converter a string em um inteiro; contudo, o local onde o inteiro é armazenado _encontra-se abstraído pela função e não fica visível._

### Instrução CMPQ e Instrução JGE

Retornando ao endereço `0x47a86c`, observa-se que a instrução **compara o endereço da string com o número `0xa` (10 em decimal)!**

Isso significa que, como o referido argumento não é mais utilizado no interior do programa, **sobrescreveu-se a posição da string para alocar o espaço destinado à variável inteira `x`.**

Essa é a verdadeira natureza das otimizações agressivas realizadas em linguagens como Go.

A seguir, surge a instrução JGE, abreviação de **J**ump, **G**reater or **E**quals. Portanto, essa instrução verifica se o valor é maior ou igual ao operando comparado.

Consequentemente, em vez da instrução `x < 10` literal, **a direção de comparação da expressão encontra-se invertida** em `x < 10`!
Isso ocorre porque, em linguagem de máquina, saltar preventivamente quando a condição não é satisfeita mostra-se **mais intuitivo e economiza 1 instrução**, em comparação a realizar uma verificação para quando a condição é satisfeita e, em seguida, confirmar novamente se ela não foi atendida.

Visto que tal otimização é deveras clássica, diferentemente do exemplo de `strconv.Atoi` visto acima, trata-se de um padrão frequentemente observado mesmo em compiladores com níveis de otimização significativamente inferiores, sendo, pois, recomendável conhecê-lo.

Assim, aplicando esse conhecimento, é possível obter um código-fonte distinto, mas 100% idêntico no nível de Assembly.

### Exemplo de código espelhado

Por meio do script abaixo, o script em bash gera dois códigos-fonte 100% espelhados e verifica que, desconsiderando os metadados variáveis a cada compilação e observando apenas `main`, obtém-se exatamente o mesmo Assembly.

```bash
#!/usr/bin/env bash

# 1. Reinicialização completa dos arquivos e diretórios residuais existentes
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Escrita do código-fonte da versão original (main.go)
echo "[2/6] Generating main.go..."
cat << 'EOF' > main.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        if x < 10 {
                println(s1)
        } else {
                println(s2)
        }
}
EOF

# 3. Escrita do código-fonte da versão espelhada (main_from_asm.go)
# Sincronização simétrica perfeita da estrutura de operadores para que o compilador utilize exatamente o template de otimização (JGE)
echo "[3/6] Generating main_from_asm.go..."
cat << 'EOF' > main_from_asm.go
package main

import (
        "os"
        "strconv"
)

func main() {
        if len(os.Args) < 2 {
                return
        }
        x, _ := strconv.Atoi(os.Args[1])

        s1 := "X is smaller than 10"
        s2 := "X is larger or same as 10"

        // Mantendo a estrutura x < 10 com base em 10, o compilador adota exatamente
        // o mesmo mecanismo JGE e o mesmo posicionamento de blocos de main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Execução da compilação de ambos os arquivos no mesmo caminho de diretório e com o mesmo nome de arquivo
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Extração da função Assembly main.main pura utilizando go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Remoção dos textos de endereços virtuais, offsets e bytes de linguagem de máquina,
# filtrando apenas os campos do conjunto puro de instruções (Opcode & Operands) a serem executadas pela CPU
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Verificação via diff da estrutura de ambas as instruções de máquina
echo "[6/6] Verifying assembly structural integrity via diff..."
echo "------------------------------------------------------------"
if diff orig_pure.asm asm_pure.asm > /dev/null; then
    echo "===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <==="
    echo "컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다."
else
    echo "===> [실패] 어셈블리 명령어 구조에 차이점이 발견되었습니다. <==="
    diff -u orig_pure.asm asm_pure.asm
fi
echo "------------------------------------------------------------"
```

Ao executar efetivamente o código-fonte, obtêm-se as informações apresentadas abaixo.

```text
[1/6] Cleaning up old artifacts...
[2/6] Generating main.go...
[3/6] Generating main_from_asm.go...
[4/6] Compiling both sources inside 'test_dir'...
[5/6] Extracting main.main assembly sections...
[6/6] Verifying assembly structural integrity via diff...
------------------------------------------------------------
===> [성공] 두 바이너리의 main.main 기계어 로직이 100% 일치합니다! <===
컴파일러의 최적화 파이프라인 가이드라인을 완벽하게 동기화하여 동일한 어셈블리를 얻었습니다.
------------------------------------------------------------
```

### Conclusão

Foi possível constatar que, embora as linguagens de programação ofereçam inúmeras abstrações, por trás delas ocultam-se otimizações deveras interessantes e agressivas. Ademais, explorando essa característica em sentido inverso, foi igualmente possível criar um código espelhado cujo código-fonte é diferente, mas cujo Assembly é idêntico. Caso haja interesse em programação de baixo nível e se depare com software proprietário escrito em Go, não parece de todo impossível desmontar e analisar diretamente o Assembly para recuperar o código-fonte.

## Próxima aula

Na próxima oportunidade, examinaremos a instrução `select-case`, que apresenta um interesse distinto da declaração If.
