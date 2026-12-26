---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Estructura del runtime de los lenguajes managed y análisis de ensamblador AMD64 de binarios en Go
description: Comparación entre los modelos de ejecución de los lenguajes managed y unmanaged, y análisis de la verificación del stack y la estructura de llamadas a funciones del runtime en un binario de Go mediante ensamblador AMD64 extraído con go tool objdump.
language: es
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## ¿Qué es un lenguaje managed?

Un lenguaje managed es aquel que, a diferencia de los lenguajes unmanaged (es decir, aquellos que simplemente ejecutan la lógica escrita por el programador sin desviarse significativamente de ella), ejecuta en el runtime tareas como GC, optimización en el runtime, green threads y gestión de concurrencia, evitando que el usuario tenga que asumir la peligrosa administración de bajo nivel.
En este tipo de lenguajes existe la ventaja de poder concentrarse exclusivamente en la lógica de negocio durante el desarrollo; sin embargo, como contrapartida, el comportamiento real del programa puede diferir de la intuición del programador, por lo que en ocasiones se requiere un ajuste minucioso del runtime.
En primer lugar, se examinará el lenguaje Go, que entre los lenguajes managed es el más fiel a la filosofía minimalista y cuyo ensamblador resulta más honesto.

### Estructura binaria del lenguaje Go

| .text                     | .data             | .gopclntab, .typelink, etc.        |
| ------------------------- | ----------------- | ---------------------------------- |
| Código máquina a ejecutar | Datos a almacenar | Secciones del runtime del lenguaje |

Dado que el lenguaje Go no traduce el código introducido por el usuario en una relación 1:1 a código máquina, la lógica de la sección .text se encuentra estrechamente vinculada con las secciones del runtime del lenguaje.
Asimismo, se añaden al ensamblador de la sección .text funciones como runtime.printnl(), que el usuario no ha escrito explícitamente.
Mediante esta inserción automática de código, el lenguaje Go libera al desarrollador de la gestión manual.

### Inspección únicamente de la función main en Go

Primero, se escribirá un código fuente de ejemplo sencillo, main.go, para examinarlo a partir de main **en una máquina AMD64**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

A continuación, se compila de la siguiente manera.

```bash
go build main.go

```

Go ofrece soporte para go tool con el fin de facilitar la depuración de bajo nivel.
Para visualizar únicamente el ensamblador correspondiente a la función main dentro del paquete main mediante go tool, se introduce la siguiente instrucción.

```bash
go tool objdump -s "main\.main" ./main

```

### Ensamblador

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

- Tras comparar con CMPQ el valor de stack guard almacenado en el registro del bloque de control de la goroutine (R14) con el stack pointer actual (SP) para verificar si el espacio del stack frame de la goroutine actual es suficiente, en caso de resultar insuficiente se realiza un salto (JBE) hacia la dirección 0x468f95, que constituye el entrypoint para la expansión del stack.
- Se inserta en el stack el base pointer anterior mediante PUSHQ BP con el fin de preservarlo.
- Se copia el stack pointer actual (SP) en el registro base pointer (BP) para fijar el punto de referencia del stack al inicio de la función.
- A continuación, se asignan 16 bytes de espacio de stack para variables locales (SUBQ $0x10, SP) y se emplea NOPL como instrucción ficticia de relleno para alinear la caché de la CPU.
- Para sincronizar la salida estándar interna de cadenas en el runtime de Go, se invoca runtime.printlock(SB) con el objeto de adquirir un lock.
- Mediante la instrucción LEAQ, se almacena la dirección inicial de la cadena asignada como constante ("Hello World") en el registro de propósito general AX, el cual se utiliza como primer parámetro conforme a la convención ABI de Go.
- Seguidamente, se guarda el valor que representa la longitud de la cadena en el registro del segundo parámetro, BX (MOVL $0xb, BX, es decir, 11 en decimal).
- Se invoca runtime.printstring(SB) para imprimir en consola a partir de la información transmitida en AX (dirección de los datos) y BX (longitud).
- Se invoca runtime.printnl(SB) para gestionar el salto de línea.
- Una vez concluida la impresión, se libera el lock mediante runtime.printunlock(SB).
- Se recuperan los 16 bytes de memoria del stack asignados previamente mediante ADDQ $0x10, SP.
- Se restaura el base pointer anterior mediante POPQ BP.
- Mediante RET, se devuelve el control al punto desde el cual se invocó la función.
- Si en la verificación inicial del stack el espacio resultaba insuficiente, se invoca runtime.morestack_noctxt.abi0(SB) en la dirección 0x468f95 para expandir dinámicamente el stack del runtime, como corresponde a un lenguaje managed.
- Una vez finalizada la expansión del stack, se regresa (JMP) nuevamente al punto de entrada de main.main(SB).
  Como puede observarse, el ensamblador de la lógica de negocio resulta bastante claro y presenta únicamente una ligera capa de gestión del runtime añadida.

### Sin optimización

La forma anterior es el resultado de que el compilador de Go realice automáticamente el inlining y la optimización de dos funciones definidas por separado. Sin embargo, con fines de aprendizaje, en este caso se evitará el inlining de sayHello.
Para ello, el código fuente se compila con la siguiente flag.

```bash
go build -gcflags="-l" main.go

```

Al inspeccionar el resultado en la shell, se observa código ensamblador duplicado.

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

Al deshabilitar el inlining, se insertan operaciones MOVQ que vuelven a cargar los valores en desplazamientos del stack pointer como 0x20(SP) con el fin de preservar los parámetros (AX, BX) conforme a la convención de llamada de funciones.
En consecuencia, se confirma que aquello que el compilador optimiza son precisamente estas operaciones innecesarias de movimiento de memoria y el overhead de llamada.

### Próxima entrega

En la próxima entrega se abordarán las sentencias if y switch en el lenguaje Go. Si el tiempo lo permite más adelante, también se analizarán las secciones del runtime de Go.