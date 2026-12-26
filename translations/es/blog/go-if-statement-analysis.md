---
id: 04e03e046bb46ab34aaeeed79279923b
author: Lee Yunjin
title: Generación de código Assembly AMD64 y análisis de instrucciones de bifurcación para la sentencia condicional if en Go
description: Se compara el proceso mediante el cual el compilador de Go traduce sentencias condicionales if-else a instrucciones de bifurcación en código máquina AMD64, tales como CMPQ, JGE y JMP, con los resultados de generación de código de bifurcación de un compilador de C (-O2).
language: es
date: 2026-05-17T12:00:00Z
path: /blog/posts/go-if-statement-analysis-3012d30c
category: lowlevel
---

## La sentencia if en el lenguaje Go

En primer lugar, la razón por la que se ha elegido Go radica en que, entre los lenguajes modernos, presenta el código Assembly más «bello», e incluso en comparación con los lenguajes clásicos, la eficiencia de su sintaxis resulta en ocasiones abrumadora.

Dado que en la lección anterior se comprendió el funcionamiento de un programa sencillo en Go, ahora se procederá a comparar línea por línea Go y Assembly.

### Código fuente

Ante todo, al igual que ocurre en Go, incluso los compiladores modernos, incluido GCC, optimizan automáticamente las sentencias de bifurcación cuyo uso carece de propósito. Los compiladores de lenguaje C como GCC y Clang también aplican optimizaciones sumamente agresivas en el estándar de la industria `-O2`, de modo que la época en que el programador difícilmente puede confiar por completo en el compilador quedó finalmente consolidada desde finales del siglo XX.

Por consiguiente, para que el análisis tenga sentido, al menos es necesario proporcionar una condición que resulte difícil de predecir y sustituir por otra construcción desde la perspectiva del compilador.

```go
package main

import (
    "os"
    "strconv"
)

func main() {
    // Si esto se sustituyera por algo predecible que permita eliminar la bifurcación,
    // como x = 10, el compilador lo optimizaría eliminando la bifurcación.
    // Por lo tanto, para observar este tipo de comportamiento directamente en Assembly,
    // en el lenguaje C se emplea -O0 u otras opciones similares, o bien se utilizan desde
    // el principio valores externos impredecibles para el compilador; sin embargo, como
    // esta sección trata sobre programación moderna, no se recurre a desactivar las
    // optimizaciones del binario de Go.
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

En este caso, dado que el compilador no puede predecir la entrada, la sentencia de bifurcación se traduce directamente a código máquina.

### Lenguaje Assembly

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

Al utilizar `go tool`, se nos indica amablemente y una por una qué instrucción de Assembly corresponde a cada sentencia del código.

Puesto que lo que se estudiará en esta ocasión son las sentencias de comparación y de bifurcación `if`, basta con prestar atención a unas cuantas líneas.

### Instrucción CMPQ e instrucción JL

La instrucción `CMPQ` es una instrucción destinada a comparar tipos de datos de 4 bytes (4 words), y su origen etimológico es **C**o**MP**are**Q**uadword, abreviado como **CMPQ**.

Si se observa la dirección de memoria `0x47a84e`, se encuentra la sentencia `CMPQ os.Args+8(SB), $0x2`.
En este caso, se compara la cantidad de argumentos recibidos por el programa con el valor hexadecimal `0x2` (es decir, simplemente 2).

A continuación, se efectúa un salto tras la comparación mediante `JL` para comprobar si el número de argumentos es menor que 2 (es decir, si el propio programa es el único argumento). Esto corresponde a la abreviatura de **J**ump, **L**ess than, **JL**.
Si en la operación de comparación anterior el argumento resultara menor que 2, se salta a la dirección `0x47a8b0`, donde se encuentra `JGE`.
Sin embargo, dado que esta instrucción utiliza el registro `AX`, es preciso conocer la naturaleza del valor almacenado en dicho registro.

### Instrucción MOVQ

Seguidamente, es necesario comprender cómo se almacena la dirección inicial de los datos utilizando el registro `CX` y cómo se pretende extraer los datos reales tras leer dicha dirección.

Si se observa el rango `0x47858`-`0x47863`, esta operación se ejecuta de manera escalonada.

En primer lugar, la dirección inicial del arreglo de argumentos se introduce en el registro `CX` mediante la instrucción `MOVQ os.Args(SB), CX`. En este punto es necesario comprender el tipo `string` de Go.

El tipo `string` de Go es un `struct`, compuesto por 16 bytes correspondientes a 2 datos de 8 bytes.

| struct | 8 byte      | 8 byte        |
| ------ | ----------- | ------------- |
| string | mem address | string length |

Representado visualmente resulta como se muestra arriba: en los primeros 8 bytes se almacena la dirección inicial del `string`, y en los 8 bytes posteriores se almacena la longitud del `string`.

Por consiguiente, la dirección del `string` se almacena en el registro `AX` y la longitud del `string` en el registro `BX`.

### CALL

También en la publicación anterior, al observar las funciones de la familia `runtime`, aparecía antepuesta la instrucción `CALL`.
Esta se antepone a las funciones utilizadas en Go y significa literalmente **llamar** (`CALL`) a una función determinada. Posteriormente, se utiliza la instrucción `CALL` para convertir el `string` en un entero; en este momento, el lugar donde se almacena dicho entero _permanece abstraído en la función y no resulta visible_.

### Instrucción CMPQ e instrucción JGE

Si se vuelve a la dirección anterior `0x47a86c`, la instrucción **compara la dirección del `string` con el número `0xa` (10 en sistema decimal).**

Esto significa que, dado que dicho argumento ya no se vuelve a utilizar dentro del programa, **se ha sobrescrito la ubicación del `string` para asignar espacio a la variable entera `x`.**

Esta es la realidad de la optimización agresiva que se lleva a cabo en lenguajes como Go.

A continuación, aparece la instrucción `JGE`, abreviatura de **J**ump, **G**reater or **E**quals. Por lo tanto, esta sentencia consulta si el valor es mayor o igual al compararlo con el operando de referencia.

En consecuencia, no se mantiene literalmente la sentencia `x < 10`, sino que **el sentido de comparación de la sentencia se encuentra invertido**.
Esto se debe a que, en código máquina, omitir preventivamente un bloque cuando la condición no se cumple resulta **más intuitivo y ahorra una instrucción** en comparación con realizar primero la comprobación cuando la condición se cumple y volver a verificar después si no se cumple.

Dado que esta optimización es sumamente clásica, a diferencia del ejemplo de `strconv.Atoi` visto anteriormente, conviene conocerla porque constituye un patrón que aparece con frecuencia incluso en compiladores con niveles de optimización bastante bajos.

Por consiguiente, al aplicar este principio es posible obtener un código fuente distinto pero idéntico al 100% en Assembly.

### Ejemplo de código especular

Mediante el siguiente script de Bash se pueden crear dos códigos fuente 100% especulares y verificar que, excluyendo los metadatos variables en cada compilación y observando únicamente `main`, se obtiene exactamente el mismo código Assembly.

```bash
#!/usr/bin/env bash

# 1. Inicialización completa de archivos y directorios residuales existentes
echo "[1/6] Cleaning up old artifacts..."
rm -rf test_dir main_orig main_asm orig.asm asm.asm orig_pure.asm asm_pure.asm
mkdir -p test_dir

# 2. Creación del código fuente de la versión original (main.go)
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

# 3. Creación del código fuente de la versión especular (main_from_asm.go)
# Sincronización simétrica perfecta de la estructura de operadores para que el compilador reutilice exactamente la plantilla de optimización (JGE)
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

        // Si se toma 10 como referencia y se mantiene la estructura x < 10, el compilador
        // adopta exactamente el mismo mecanismo JGE y la misma disposición de bloques que main.go.
        switch {
        case x < 10:
                println(s1)
        default:
                println(s2)
        }
}
EOF

# 4. Compilación de ambos códigos fuente en el mismo entorno de ruta de directorio y nombre de archivo
echo "[4/6] Compiling both sources inside 'test_dir'..."
cp main.go test_dir/main.go
cd test_dir && go build -o ../main_orig main.go && cd ..
rm test_dir/main.go

cp main_from_asm.go test_dir/main.go
cd test_dir && go build -o ../main_asm main.go && cd ..

# 5. Extracción de la sección de Assembly pura main.main mediante go tool objdump
echo "[5/6] Extracting main.main assembly sections..."
go tool objdump -s "main\.main" main_orig > orig.asm
go tool objdump -s "main\.main" main_asm > asm.asm

# Eliminación de direcciones virtuales, offsets y texto de datos de bytes en código máquina,
# filtrando únicamente los campos del conjunto de instrucciones puras (Opcode y Operands) que ejecutará la CPU
awk '{print $4, $5, $6, $7}' orig.asm > orig_pure.asm
awk '{print $4, $5, $6, $7}' asm.asm > asm_pure.asm

# 6. Verificación mediante diff de la estructura de ambas instrucciones en código máquina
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

Al ejecutar efectivamente el código fuente, se puede obtener la información que se muestra a continuación.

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

### Conclusión

Se ha podido comprobar que, si bien los lenguajes de programación ofrecen numerosas abstracciones, detrás de estas se ocultan optimizaciones muy interesantes y agresivas. Asimismo, aprovechando esta característica en sentido inverso, también fue posible construir un código especular con un código fuente distinto pero idéntico en Assembly. Para quienes tengan interés en la programación de bajo nivel y se encuentren con software propietario desarrollado en Go, tampoco parece imposible desensamblar y analizar directamente el código Assembly con el fin de reconstruir el código fuente.

## Próxima lección

En la próxima ocasión se examinará la sentencia `select-case`, la cual ofrece un interés distinto al de la sentencia `if`.
