---
id: c90263519492728e7cc2d0ce840057b6
author: Yunjin Lee
title: Chamadas diretas de system call no Linux em Pure Go com syscall.Syscall e unsafe.Pointer
description: Invocação direta de system calls do kernel Linux, como SYS_SYSINFO, em Pure Go utilizando structs alinhadas à ABI, unsafe.Pointer e o pacote padrão syscall sem cgo.
language: pt
date: 2025-10-26T12:31:21.655228078Z
path: /blog/posts/go-syscall-is-a-brilliant-replacement-of-low-level-i-o-za50951e1
category: lowlevel
---

## Resumo

Aprenderemos sobre system calls diretas em Go.
Uma vez que Go oferece erros de compiler estritos e um GC rígido, é muito mais vantajoso substituir chamadas de baixo nível em Pure Go.
Felizmente, a maioria das chamadas de função em C encontra-se totalmente reimplementada em Go, de maneira eficaz e contemporânea.
Examinemos essa abordagem.

## System Call

Uma system call constitui uma requisição direta ao sistema operacional.
Dado que o sistema é habitualmente escrito em um estilo rígido e tradicional, pois opera diretamente sobre o hardware, devemos considerar que sua chamada deve fornecer uma forma estrita e correta de requisição.
Por conseguinte, mesmo que não necessitemos de determinadas variáveis, ainda precisamos preencher o tamanho correspondente, independentemente de seu uso.
Verifiquemos esse conceito por meio de um exemplo plenamente funcional.

## Exemplo Completo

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

Este exemplo inclui todas as variáveis e imprime informações abrangentes acerca do estado atual do sistema.
Podemos comparar este código a um armário e a uma chave.
`syscall.SYS_SYSINFO` é uma chave que destranca um armário localizado no interior do kernel.
Portanto, utilizar a chave correta para um armário é fundamental.
O que ocorrerá caso utilizemos `syscall.SYS_GETPID` para esta chamada?
Essa é uma chave para um armário que contém o Process ID.
Tal procedimento tentará obter um PID a partir de um espaço destinado às informações do sistema.
Como resultado, nenhuma das informações poderá ser lida corretamente; a chamada deverá ser retornada em estado de falha.

Agora, precisamos conhecer quais itens estão contidos e de que maneira estão ordenados.
No primeiro espaço de um armário, temos Uptime, com um tamanho de 2^64.
Caso tentemos lê-lo com 2^32, a sequência de bits não será lida integralmente.
Não podemos utilizar esse tipo de dado binário parcial, a menos que recorramos a artifícios de baixo nível.

Após a leitura de 64 bits de dados binários, finalmente alcançamos um segundo espaço.
Ele somente pode ser lido com precisão quando lemos previamente o integer de 64 bits anterior.

Por meio da repetição desses fluxos estritos e lógicos para obter informações adequadas do sistema, podemos manipular corretamente os dados lidos.

## Como ignorar 'nomes de variáveis'

Embora não possamos 'ignorar' as variáveis propriamente ditas, é importante distinguir as variáveis utilizadas daquelas descartadas.
Caso a finalidade do programa seja suficientemente clara, é preferível utilizar variáveis anônimas como placeholders em vez de rotular cada valor, mesmo que permaneçam inutilizados indefinidamente.
Verifiquemos isso por meio de um exemplo, "Verificador de Memória Livre"

## Exemplo - Verificador de Memória Livre

Ao verificar Free Memory/Swaps, não necessitamos de outras informações que indiquem recursos distintos.
Para alcançar uma melhor legibilidade, pode-se criar variáveis anônimas para ocupar espaços específicos.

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
	_         uint16  // variáveis anônimas e não utilizadas são marcadas como _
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

Consequentemente, as variáveis são lidas sem rótulos.
Embora os valores anônimos sejam efetivamente armazenados em uma struct, não há rótulos ou marcas legíveis no código.

## Conclusão

- Utilizar `syscall` e `unsafe` de Go ainda é mais seguro do que C/CGo
- Caso esteja desenvolvendo um projeto de grande porte que possa ser expandido facilmente:
  - Não crie variáveis anônimas; atribua nomes a cada um dos membros.
- Caso esteja desenvolvendo um projeto de uso limitado:
  - Pode-se utilizar variáveis anônimas para ocupar espaços que permanecem efetivamente sem uso.
- O pacote `syscall` de Go é poderoso e moderno para lidar com chamadas de baixo nível

## Leitura Adicional

[syscall](https://pkg.go.dev/syscall)
[unsafe](https://pkg.go.dev/unsafe)
[x/sys/unix](https://pkg.go.dev/golang.org/x/sys/unix)