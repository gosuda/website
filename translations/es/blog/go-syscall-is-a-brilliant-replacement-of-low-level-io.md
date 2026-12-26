---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: System Calls directas de Linux en Pure Go con syscall.Syscall y unsafe.Pointer
description: Invocación de system calls del kernel de Linux como SYS_SYSINFO directamente desde Pure Go mediante structs alineados con la ABI, unsafe.Pointer y el paquete estándar syscall sin cgo.
language: es
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Resumen

En este documento se estudiará el uso de system calls directas en Go.
Dado que Go ofrece errores de compilación estrictos y un GC rígido, resulta mucho más conveniente sustituir las llamadas de bajo nivel por implementaciones en Pure Go.
Afortunadamente, la mayoría de las llamadas a funciones de C han sido reimplementadas íntegramente en Go, de una manera adecuada y contemporánea.
Examinemos cómo funcionan.

## System Call

Una system call es una solicitud directa al sistema operativo.
Dado que los sistemas suelen estar escritos con un estilo rígido y tradicional debido a que se ejecutan directamente sobre el hardware, es necesario considerar que la llamada debe entregar una solicitud en una forma estricta y correcta.
Por consiguiente, incluso si no se requieren ciertas variables, sigue siendo necesario completar su tamaño con independencia de su uso.
Comprobémoslo mediante un ejemplo completamente funcional.

## Ejemplo completo

```go
package main
import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	Uptime    int64
	Loads     [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	Procs     uint16
	Pad       uint16
	_         [4]byte
	Totalhigh uint64
	Freehigh  uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	scale := float64(1 << 16)
	fmt.Printf("Uptime: %d seconds\n", info.Uptime)
	fmt.Printf("Load Average: %.2f %.2f %.2f\n",
		float64(info.Loads[0])/scale,
		float64(info.Loads[1])/scale,
		float64(info.Loads[2])/scale)
	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Processes: %d\n", info.Procs)
}
```

Este ejemplo incluye todas las variables e imprime información exhaustiva acerca del estado actual del sistema.
Es posible comparar este código con un casillero y una llave.
`syscall.SYS_SYSINFO` constituye la llave que abre un casillero situado en el interior del kernel.
Por lo tanto, resulta fundamental utilizar la llave correcta para cada casillero.
¿Qué sucedería si se emplease `syscall.SYS_GETPID` para esta llamada?
Esa es una llave correspondiente a un casillero que contiene el Process ID.
En consecuencia, se intentaría obtener un PID a partir de un espacio reservado para la información del sistema.
Como resultado, ninguno de los datos podrá leerse correctamente; la llamada necesariamente habrá de devolverse en estado de fallo.

Ahora bien, es preciso conocer qué elementos se encuentran contenidos y en qué orden están dispuestos.
En la primera ranura del casillero se encuentra Uptime, con un tamaño de 2^64.
Si se intenta leer dicho valor con 2^32, la secuencia de bits no se lee en su totalidad.
No es posible utilizar este tipo de datos binarios parciales a menos que se recurra a técnicas de bajo nivel.

Tras leer 64 bits de datos binarios, finalmente se alcanza la segunda ranura.
Esta solo puede leerse con precisión una vez que se ha leído el entero de 64 bits precedente.

Mediante la repetición de estos flujos estrictos y lógicos para obtener la información adecuada del sistema, es posible gestionar correctamente los datos leídos.

## Cómo omitir los 'nombres de variables'

Si bien no es posible 'omitir' las variables en sí mismas, resulta importante distinguir entre las variables utilizadas y las descartadas.
Cuando el propósito del programa es suficientemente claro, conviene emplear variables sin nombre como marcadores de posición en lugar de etiquetar cada valor si estos no van a utilizarse nunca.
Examinemos esto con un ejemplo: "Verificador de memoria libre".

## Ejemplo - Verificador de memoria libre

Al comprobar la memoria libre o el swap, no se requiere otra información que haga referencia a recursos distintos.
Con el fin de lograr una mayor legibilidad, es posible definir variables anónimas para reservar espacios específicos.

```go
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type sysinfo_t struct {
	_          int64
	_         [3]uint64
	Totalram  uint64
	Freeram   uint64
	Sharedram uint64
	Bufferram uint64
	Totalswap uint64
	Freeswap  uint64
	_         uint16  // los campos anónimos y no utilizados se marcan como _
	_         uint16
	_         [4]byte
	_         uint64
	_         uint64
	MemUnit   uint32
	_         [4]byte
}

func main() {
	var info sysinfo_t
	_, _, errno := syscall.Syscall(syscall.SYS_SYSINFO, uintptr(unsafe.Pointer(&info)), 0, 0)
	if errno != 0 {
		fmt.Println("sysinfo syscall failed:", errno)
		return
	}

	fmt.Printf("Memory: total=%d MB free=%d MB buffer=%d MB\n",
		info.Totalram*uint64(info.MemUnit)/1024/1024,
		info.Freeram*uint64(info.MemUnit)/1024/1024,
		info.Bufferram*uint64(info.MemUnit)/1024/1024)
	fmt.Printf("Swap: total=%d MB free=%d MB\n",
		info.Totalswap*uint64(info.MemUnit)/1024/1024,
		info.Freeswap*uint64(info.MemUnit)/1024/1024)
}
```

Por consiguiente, las variables se leen sin etiquetas.
Aunque los valores anónimos se almacenan efectivamente en la estructura, no existen etiquetas ni marcas legibles en el código.

## Conclusión

- El uso de `syscall` y `unsafe` en Go sigue siendo más seguro que C/CGo
- Si se está desarrollando un proyecto de gran envergadura susceptible de ampliarse con facilidad:
  - No se deben crear variables anónimas; conviene asignar un nombre a cada uno de los miembros.
- Si se está desarrollando un proyecto de alcance limitado:
  - Pueden emplearse variables anónimas para reservar los espacios que en la práctica no se utilizan.
- El paquete `syscall` de Go es potente y moderno para gestionar llamadas de bajo nivel

## Lectura adicional

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)