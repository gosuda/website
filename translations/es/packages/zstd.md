---
id: e52d68870be3de9f644fcfc584bd8aec
author: Lemon Mint
title: 'gosuda.org/zstd: compresión drop-in de DataDog/zstd con cero CGO y aislamiento de fallos'
description: Biblioteca Go de Zstandard con CGO_ENABLED=0 que ejecuta la versión upstream en C de libzstd 1.5.7 en un worker de shared-memory con una API compatible con DataDog/zstd, contextos reutilizables y bulk batching.
language: es
date: 2026-10-18T14:07:11.281986997Z
path: /zstd
go_package: gosuda.org/zstd
go_repourl: https://github.com/gosuda/hqq-zstd.git
category: lowlevel
---

`gosuda.org/zstd` es una biblioteca de compresión en Go con `CGO_ENABLED=0` que ejecuta el motor oficial en C de Zstandard (`libzstd 1.5.7`) dentro de un proceso worker aislado sobre shared memory de [HQQ](https://gosuda.org/hqq). Proporciona una API de reemplazo drop-in para `github.com/DataDog/zstd` (incluidos `Compress`/`Decompress` de una sola operación, streaming mediante `io.Writer`/`io.Reader`, diccionarios preprocesados y contextos reutilizables con cero asignaciones), manteniendo la ejecución en C completamente fuera del espacio de direcciones del runtime de Go.

```bash
go get gosuda.org/zstd@v0.3.10507
```

## Por qué la descompresión pertenece fuera del heap de Go

En los backends de producción, la compresión y la descompresión se ubican directamente en la frontera de entrada no confiable. Los recolectores de registros, brokers de mensajes, gateways RPC y motores de almacenamiento descomprimen gigabytes de frames suministrados externamente cada minuto.

Numerosos equipos de Go eligen `github.com/DataDog/zstd` porque se enlaza directamente con la versión upstream en C de `libzstd`: la implementación en C ofrece un alto rendimiento por núcleo individual, ratios ajustados de compresión por diccionario en registros pequeños y arenas en C fuera del heap (`ZSTD_CCtx` y `ZSTD_DCtx`) que no incrementan los tiempos de escaneo de garbage collection de Go.

Sin embargo, enlazar `libzstd` en un servicio Go mediante `cgo` introduce dos inconvenientes operativos:

1. **Fricción en la compilación y el despliegue**: al igual que `go-sqlite3`, `DataDog/zstd` requiere `CGO_ENABLED=1` y una toolchain de compilador C de destino. La compilación cruzada de servicios o la generación de binarios estáticos para `linux/arm64` o `windows/arm64` exige sysroots de C externos.
2. **Espacio de direcciones compartido para entradas no confiables**: descomprimir payloads corruptos o adversarios dentro del mismo espacio de direcciones virtuales que el servidor Go implica que cualquier defecto en el código nativo en C o en el manejo de diccionarios personalizados puede terminar la totalidad del proceso de Go.

`gosuda.org/zstd` conserva exactamente el motor upstream en C `libzstd 1.5.7` y la conocida API de `github.com/DataDog/zstd`, pero traslada la ejecución en C a un proceso hijo verificado (`zstd_server`) conectado al programa Go mediante shared memory alineada a cache line.

## Reemplazo drop-in para `github.com/DataDog/zstd`

La migración desde `github.com/DataDog/zstd` requiere únicamente modificar la ruta de importación a `"gosuda.org/zstd"`. No se precisa instalación de binarios externos ni código de configuración adicional: en la primera llamada, `gosuda.org/zstd` materializa un binario `zstd_server` embebido con atestación SLSA para la plataforma correspondiente, verifica su digest SHA-256 mediante `gosuda.org/hqq/secureexec` y abre un pool de sesiones de shared memory.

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
	// 1. Compress / Decompress de una sola operación (refleja github.com/DataDog/zstd)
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

	// 2. Writer y Reader de streaming con soporte de diccionarios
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

### Plataformas soportadas y binarios embebidos

Las seis plataformas de destino se distribuyen con binarios worker precompilados y fijados mediante SHA-256, embebidos a través de build tags específicos de plataforma (`internal/embedded/embed_<goos>_<goarch>.go`):

| SO de destino | Arquitectura de destino (`GOARCH`) | Binario embebido                | Tamaño del binario | Toolchain de compilación y procedencia            |
| :------------ | :--------------------------------- | :------------------------------ | -----------------: | :------------------------------------------------ |
| **Linux**     | `amd64`, `arm64`                   | `zstd_server_linux_<arch>`      |     ~770 - 880 KiB | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**     | `arm64`, `amd64`                   | `zstd_server_darwin_<arch>`     |     ~660 - 795 KiB | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows**   | `amd64`                            | `zstd_server_windows_amd64.exe` |           ~818 KiB | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows**   | `arm64`                            | `zstd_server_windows_arm64.exe` |           ~551 KiB | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

## Interior del data path de shared memory

Para mantener un rendimiento competitivo frente a `cgo` en proceso, `gosuda.org/zstd` evita la serialización por sockets y las asignaciones en el heap en el hot path.

### 1. Codificación de slots sin asignaciones (`zstd_ctx.go` y `c/zstd_hooks.c`)

Cuando se utiliza un `zstd.Ctx` reutilizable (o cuando las funciones de nivel de paquete `Compress` y `Decompress` toman prestado un `Ctx` del pool de sesiones interno), los datos fluyen directamente a través del slot `StandardLink` mapeado:

```text
Llamador Go (zstd.Ctx)                  Slot de shared memory                 Worker C11 (zstd_hooks.c)
----------------------                  ---------------------                 -------------------------
src []byte  ------------------------->  Payload del slot de solicitud  -----> ZSTD_compressCCtx(
                                                                                cctx, resp_slot, src, level)
dst []byte  <-------------------------  Payload del slot de respuesta  <----- Escribe el frame comprimido directamente
                                                                              en el slot de respuesta compartido
```

1. El cliente generado por `hqq-bindgen` copia `src` directamente en el slot de solicitud mapeado en memoria e invierte la palabra de secuencia del `SeqLock`.
2. El worker en C lee `src` in situ desde el slot de solicitud y pasa el puntero del payload del slot de respuesta directamente como buffer de destino a `ZSTD_compressCCtx` o `ZSTD_decompressDCtx`.
3. El cliente Go copia el slice resultante desde el slot de respuesta al slice `dst` suministrado por el llamador. En estado estacionario, `ctx.CompressTo(dst, src, level)` y `ctx.DecompressInto(dst, src)` realizan `0 allocs/op`.

Los diccionarios preprocesados (`CDict` y `DDict`) residen en el worker en C detrás de handles de 64 bits verificados por generación (`handle CDict`, `handle DDict` en `zstd.idl`). La creación de un diccionario una sola vez mediante `ctx.NewCDict(rawDict, level)` analiza las tablas del diccionario dentro del worker en C y devuelve un handle ligero que puede reutilizarse en miles de llamadas sin reenviar los bytes del diccionario.

### 2. Amortización de la sobrecarga IPC mediante bulk framing (`zstd_bulk.go`)

Para payloads grandes (16 KiB o más), el round trip de shared memory de aproximadamente 200 ns resulta despreciable en comparación con el tiempo de CPU empleado dentro de `libzstd`. No obstante, para cargas de trabajo que comprimen simultáneamente miles de mensajes pequeños de 100 bytes a 1 KiB, asumir incluso 200 ns por elemento se acumula significativamente.

`gosuda.org/zstd` proporciona `CompressBulk` y `DecompressBulk` en `BulkCtx` (`zstd_bulk.go`) para eliminar los round trips por elemento:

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

`CompressBulk` empaqueta la totalidad del lote `[][]byte` en un único frame de solicitud prefijado por longitud en shared memory. El worker en C itera sobre cada elemento en C (`compress_bulk` en `c/zstd_hooks.c`), escribe todos los frames comprimidos de manera contigua en el slot de respuesta y devuelve el lote completo en un único round trip de shared memory.

### 3. Supervivencia ante la terminación del worker sin provocar el fallo del llamador

Dado que `zstd_server` se ejecuta en un proceso independiente del sistema operativo, un fallo fatal dentro del worker en C nunca interrumpe la aplicación Go:

- Si `zstd_server` finaliza externamente (por ejemplo, a causa de `SIGKILL` o un evento OOM), la capa de transporte de HQQ detecta de inmediato la caída del peer y devuelve un `*rt.TransportError` tipado en la llamada en curso de `Compress` o `Decompress`.
- Las funciones de nivel de paquete (`zstd.Compress`, `zstd.Decompress`, `zstd.NewWriter`, `zstd.NewReader`) detectan automáticamente que el worker predeterminado compartido ya no está disponible, generan una nueva instancia verificada de `zstd_server` en la siguiente llamada y reanudan la operación normal.

## Estructura del repositorio

La base de código separa la fachada drop-in de `DataDog/zstd` de las primitivas de sesión y bulk de bajo nivel de `hqq-bindgen`:

```text
gosuda.org/zstd
├── autolaunch.go / hashes.go  # API drop-in Compress/Decompress, pool de autorrecuperación y hashes SHA-256
├── zstd_stream.go             # Writer/Reader de streaming (NewWriterLevelDict, NewReaderDict)
├── zstd_ctx.go                # Wrappers Ctx, CDict y DDict sin asignaciones sobre hqq-bindgen
├── zstd_bulk.go               # Framing de CompressBulk y DecompressBulk en un solo round trip
├── zstd.go                    # Cliente Go generado por hqq-bindgen para el servicio IDL zstd
├── zstd.idl                   # Esquema IDL de HQQ que define Context, CDict, DDict y los métodos RPC
├── internal/embedded/         # Binarios zstd_server //go:embed etiquetados por plataforma (6 destinos OS/Arch)
└── c/                         # Implementación del servidor en C11 (zstd_server.c, zstd_hooks.c, main.c)
```

## Primeros pasos

Instale `gosuda.org/zstd` con `go get` y utilícelo con `CGO_ENABLED=0`:

```bash
go get gosuda.org/zstd@v0.3.10507
```

- **Repositorio en GitHub**: [https://github.com/gosuda/hqq-zstd](https://github.com/gosuda/hqq-zstd)
- **Arquitectura y benchmarks**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-zstd/blob/main/docs/ARCHITECTURE.md)
- **Runtime principal de HQQ**: [https://gosuda.org/hqq](https://gosuda.org/hqq)
