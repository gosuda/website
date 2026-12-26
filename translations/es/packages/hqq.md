---
id: 43974d116e135fd9d3478f658dcf71c6
author: Lemon Mint
title: 'HQQ: Aislamiento de bibliotecas en C respecto de Go mediante memoria compartida alineada a líneas de caché'
description: Runtime IPC zero-cgo, compilador IDL (hqq-bindgen) y supervisor de procesos verificado que ejecutan bibliotecas nativas en C11 dentro de procesos worker aislados mediante anillos de memoria compartida.
language: es
date: 2026-10-18T13:56:46.094643498Z
path: /hqq
go_package: gosuda.org/hqq
go_repourl: https://github.com/gosuda/HQQ.git
category: lowlevel
---

`gosuda.org/hqq` es un runtime de comunicación entre procesos zero-cgo y una cadena de herramientas de generación de código para Go y C11. Aísla bibliotecas nativas en C dentro de procesos worker independientes del sistema operativo y los conecta con los invocadores en Go mediante anillos de memoria compartida mapeados en memoria y alineados a líneas de caché. El proyecto combina dos niveles de transporte (`StandardLink` para sesiones dedicadas single-producer single-consumer y `Advanced` para despacho multi-worker MPMC), el compilador IDL `hqq-bindgen` y un supervisor de procesos con verificación de alteraciones (`secureexec` y `launch`).

```bash
go get gosuda.org/hqq
```

## El coste de compartir un espacio de direcciones con C

Todo ingeniero de sistemas en Go se enfrenta finalmente a la misma disyuntiva. Se construye un servicio en Go que compila en segundos con `CGO_ENABLED=0`, se distribuye como un único binario estático, realiza compilación cruzada desde un ordenador portátil hacia destinos Linux o Windows sin un sysroot y se ejecuta dentro de un heap con recolección de basura y seguridad de memoria. Entonces surge la necesidad de emplear una biblioteca en C madura: SQLite para almacenamiento relacional embebido, Zstandard (`libzstd`) para compresión con diccionarios o una biblioteca multimedia o criptográfica acelerada por hardware.

Habilitar `cgo` para enlazar dicha biblioteca en C dentro del proceso Go resuelve el problema inmediato de vinculación, aunque introduce tres desventajas estructurales:

1. **Acoplamiento de la cadena de herramientas y de la compilación cruzada**: `CGO_ENABLED=1` requiere un compilador de C, encabezados libc de destino y un enlazador específico para cada sistema operativo y arquitectura de destino. Generar artefactos `linux/arm64` o `windows/arm64` desde una estación de trabajo `darwin/arm64` convierte un único comando `go build` en una matriz de compiladores cruzados y sysroots.
2. **Sobrecoste de planificación del runtime**: cada llamada `cgo` cruza la frontera del runtime de Go, conmuta desde una pila de goroutine extensible hacia una pila del sistema y fija un hilo del sistema operativo (`M`). En llamadas de grano fino, el gravamen de transición (~50 a 150 ns por llamada) y la contención en el planificador se acumulan con rapidez.
3. **Colapso del dominio de fallos**: el código en C se ejecuta en el mismo espacio de direcciones virtuales que el runtime de Go. Una única escritura fuera de límites, un use-after-free, un desbordamiento de pila o un `abort()` dentro de una función en C corrompe los metadatos del heap de Go o finaliza inmediatamente todo el proceso del servidor, eludiendo `recover()` y provocando la caída de cada petición HTTP o RPC en curso.

Cuando los equipos intentan evitar `cgo`, las alternativas habituales imponen un compromiso diferente. Las traducciones mecánicas a Go puro de bases de código en C preservan `CGO_ENABLED=0`, pero suelen quedar rezagadas respecto de las versiones upstream en C, incorporan una capa emulada de memoria virtual y realizan cuantiosas asignaciones bajo carga. Trasladar la biblioteca en C a un proceso auxiliar mediante TCP de loopback o Unix domain sockets restablece el aislamiento de fallos, pero cada llamada asume dos cambios de contexto del kernel, copias en los búferes de socket y serialización en el cable.

Construimos HQQ tras formular una pregunta directa: ¿qué ocurriría si la biblioteca en C residiera en un proceso independiente del sistema operativo con su propio espacio de direcciones virtuales, mientras Go y C intercambiaran tramas directamente a través de líneas de caché compartidas de la CPU sin ingresar al kernel en el fast path?

| Modelo de integración                  | `CGO_ENABLED=0` | Aislamiento de fallos    | Syscalls en fast path | Asignaciones en heap por llamada | Fidelidad con C11 upstream |
| :--------------------------------- | :-------------- | :----------------- | -----------------: | ------------------------: | :-------------------- |
| **Enlazado en proceso con `cgo`**       | No              | Ninguno (heap compartido) |                  0 |                   0 a 1+ | C upstream exacto      |
| **RPC por subproceso con socket / pipe**   | Sí             | Frontera de proceso   |             2 a 4 |  Múltiples (encuadre + I/O) | C upstream exacto      |
| **Traducción mecánica de C a Go** | Sí             | En proceso Go      |                  0 |     Alta en llamadas complejas | Runtime de C emulado    |
| **IPC en memoria compartida de HQQ**          | Sí             | Frontera de proceso   |  0 (spin adaptativo) |        0 (`StandardLink`) | C upstream exacto      |

## Descripción arquitectónica: cuatro capas a través de fronteras de proceso

HQQ separa el aislamiento de procesos en cuatro capas componibles de modo que la mecánica de los anillos de memoria compartida, la generación de código RPC tipado, la verificación de integridad binaria y la supervisión de procesos hijos permanezcan independientes.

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

### 1. Transporte en memoria compartida (`gosuda.org/hqq` y `c/`)

El paquete base `gosuda.org/hqq` y su contraparte en C11 dentro de `c/` implementan dos modos de transporte en memoria compartida sobre `mmap` de POSIX (Linux y macOS) y `CreateFileMappingW` de Win32 (Windows). Cada segmento compartido comienza con un superbloque `HQQ_STL3` verificado que fija la versión del protocolo, la geometría del búfer y los PID de los extremos antes de leer cualquier índice del anillo.

Todas las palabras de control críticas y encabezados de ranura están alineados a límites de línea de caché de 64 bytes para que los núcleos productor y consumidor nunca compitan por la misma línea de caché mediante false sharing.

```text
StandardLink Slot Layout (64-Byte Cache-Line Aligned)
Byte Offset:  0x00                0x08                0x10                          0x40
              +-------------------+-------------------+-----------------------------+
Header Line:  | seq (u64 atomic)  | len (u32) | flags | reserved (zero-padded)      |
              +-------------------+-------------------+-----------------------------+
Payload Area: | payload bytes [0 .. BufferSize - 1] (directly encoded / decoded)    |
              +---------------------------------------------------------------------+
```

| Campo     | Desplazamiento |         Tamaño | Semántica                                                                                                                  |
| :-------- | -----: | -----------: | :------------------------------------------------------------------------------------------------------------------------- |
| `seq`     | `0x00` |          8 B | Contador de secuencia monótono. Los valores impares señalan una escritura en curso; los valores pares publican una trama confirmada mediante store-release. |
| `len`     | `0x08` |          4 B | Longitud en bytes del payload escrito en la ranura (`0 <= len <= BufferSize`).                                                      |
| `flags`   | `0x0C` |          4 B | Bits de control de trama (continuación, estado de error o notificación de cierre).                                                       |
| `payload` | `0x40` | `BufferSize` | Región contigua de payload leída y escrita directamente en el lugar sin copias intermedias.                                           |

Los invocadores eligen entre dos niveles de transporte según la estructura de concurrencia:

- **`StandardLink` (sesión SPSC 1:1)**: empareja una sesión cliente y una sesión servidor sobre ranuras dedicadas de solicitud y respuesta protegidas por un sequence lock (`SeqLock`). En el fast path, el escritor serializa directamente en la ranura mapeada y confirma mediante un store-release atómico; el lector realiza un breve spin en espacio de usuario antes de recurrir a primitivas de activación del sistema operativo (`futex` en Linux, `__ulock_wait` en macOS, `WaitOnAddress` en Windows). Un viaje de ida y vuelta de una sola trama finaliza en ~200 ns con `0 allocs/op`.
- **`Advanced` (anillo de despacho MPMC)**: multiplexa `M` invocadores concurrentes en Go a través de `N` hilos worker en C mediante un anillo de envío lock-free multi-producer multi-consumer, un pool de ranuras compartido y una tabla de finalización indexada. Los invocadores reservan una ranura, publican su índice en el anillo y esperan en su entrada de finalización mientras los hilos worker extraen y completan las solicitudes fuera de orden.

Ambos niveles supervisan de forma continua la disponibilidad del par. Cada extremo actualiza una marca de tiempo monótona atómica mediante `Heartbeat()` e inspecciona `PeerAlive(timeout)` durante la espera. Si un proceso worker sufre un fallo en mitad de una llamada, el par detecta inmediatamente el heartbeat obsoleto o el PID inactivo, aborta las esperas bloqueadas con `ErrPeerGone` y admite un `Takeover` atómico de sesión sin dejar archivos de memoria compartida bloqueados.

### 2. RPC sin asignaciones y handles verificados por generación (`gosuda.org/hqq/bindgen`)

Escribir manualmente el encuadre en memoria compartida para una biblioteca en C con docenas de funciones resulta tedioso y propenso a errores. `hqq-bindgen` es un compilador de esquemas que lee un archivo de Interface Definition Language (`.idl`) (o genera uno inicial directamente desde un encabezado `.h` de C mediante `hqq-bindgen init`) y emite un paquete cliente en Go zero-cgo junto con un esqueleto de servidor en C11.

El error más peligroso en cualquier vinculación con C consiste en exponer punteros nativos de C (`sqlite3*`, `sqlite3_stmt*`, `ZSTD_CCtx*`) a través de la frontera del lenguaje. Si un invocador transmite un puntero después de liberarlo, transmite un puntero perteneciente a otra sesión o corrompe una dirección entera, la biblioteca en C desreferencia memoria inválida.

`hqq-bindgen` prohíbe los punteros sin procesar en el cable. En su lugar, el IDL modela los recursos con estado en C como declaraciones `handle` tipadas:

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

En el cable, cada handle es un entero de 64 bits que empaqueta un índice de tabla de 32 bits y un contador de generación distinto de cero de 32 bits: `(uint64_t)generation << 32 | index`. El runtime en C (`c/src/hqq_rpc.c`) mantiene una tabla de handles por sesión con tres invariantes:

1. **Validación de generación**: cada búsqueda comprueba que la ranura esté ocupada, que la generación almacenada coincida con los 32 bits superiores del handle y que la etiqueta de tipo del handle coincida con el tipo del parámetro (`Db` frente a `Stmt`). Reutilizar un handle cerrado falla inmediatamente con `HQQRPC_E_BAD_HANDLE` antes de invocar la biblioteca en C.
2. **Propiedad jerárquica (`@owned_by`)**: puesto que `Stmt` está anotado con `@owned_by(Db)`, cerrar un handle `Db` recorre automáticamente todos los handles hijos `Stmt` activos que pertenecen a dicho `Db` y ejecuta sus destructores en orden inverso de asignación (`sqlite3_finalize` antes de `sqlite3_close_v2`).
3. **Barrido de cierre de sesión**: si un cliente en Go se desconecta o sufre un fallo sin cerrar sus handles, el destructor de sesión del servidor en C recorre toda la tabla de handles de la sesión en orden inverso, garantizando cero asignaciones en C filtradas entre reinicios del cliente.

Antes de que una sesión procese su primera llamada RPC, el cliente y el servidor intercambian un resumen de interfaz SHA-256 de 32 bytes calculado sobre el IDL canonizado (prefijo `HQQ-BINDGEN-IDL-V1\n`). Si el cliente en Go y el worker en C fueron compilados a partir de esquemas IDL incompatibles, el handshake rechaza la conexión en el arranque.

### 3. Ejecución binaria a prueba de alteraciones (`gosuda.org/hqq/secureexec`)

Trasladar código en C a un binario worker plantea una cuestión de cadena de suministro: ¿cómo sabe el proceso Go que el binario worker en disco no fue modificado o sustituido entre la verificación y la ejecución?

Invocar `crypto/sha256` sobre una ruta de archivo seguido de `os/exec.Command(path).Start()` deja una ventana Time-of-Check to Time-of-Use (TOCTOU) en la que otro proceso puede sobrescribir o intercambiar el archivo antes de que el kernel lo ejecute. `gosuda.org/hqq/secureexec` cierra esta ventana:

- En Linux, `secureexec` abre el binario, transmite su contenido hacia un descriptor de archivo en memoria anónima creado mediante `memfd_create(MFD_CLOEXEC | MFD_ALLOW_SEALING)` mientras calcula su hash SHA-256, verifica el hash contra un resumen fijado de 32 bytes o un manifiesto de versión firmado con Ed25519 (`cmd/hqq-manifest`), aplica `fcntl(F_ADD_SEALS, F_SEAL_SEAL | F_SEAL_SHRINK | F_SEAL_GROW | F_SEAL_WRITE)` para que ningún proceso del sistema pueda mutar las páginas y lanza el proceso hijo desde el descriptor sellado.
- En macOS y Windows, `secureexec` materializa los binarios verificados en directorios de caché con permisos restringidos indexados por resumen SHA-256 y verifica el tamaño del archivo y la integridad del resumen antes del arranque.

### 4. Supervisión de procesos mediante parent-lifeline (`gosuda.org/hqq/launch`)

Cuando una aplicación en Go lanza un proceso worker en C en segundo plano, dicho worker nunca debe sobrevivir a su padre como proceso huérfano, incluso si el proceso padre en Go finaliza mediante `SIGKILL` (`kill -9`) y no puede ejecutar los manejadores de limpieza `defer`.

`gosuda.org/hqq/launch` impone el acoplamiento de ciclo de vida mediante una tubería anónima del sistema operativo pasada a la entrada estándar del worker con el indicador `--parent-stdin`. El proceso padre en Go conserva el extremo de escritura de la tubería y nunca escribe en él; el worker en C supervisa el extremo de lectura en un hilo lifeline dedicado. Si el proceso Go termina normalmente, entra en pánico o es eliminado por el kernel del sistema operativo (`SIGKILL` u OOM killer), el kernel cierra inmediatamente el descriptor de escritura. El worker en C recibe `EOF` en la tubería en cuestión de microsegundos, interrumpe cualquier llamada activa, ejecuta los destructores de handles de su sesión, desvincula los archivos de memoria compartida y finaliza de manera ordenada.

## Inicio rápido: invocación de un servicio generado

Con `hqq-bindgen` y `launch`, invocar un worker aislado en C desde Go presenta el aspecto de un cliente tipado habitual en Go manteniendo `CGO_ENABLED=0`:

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

## Estructura del repositorio

Cada subsistema de `gosuda.org/hqq` se organiza en paquetes especializados con fronteras explícitas:

```text
gosuda.org/hqq
├── standard.go / ring.go      # StandardLink (SPSC) y primitivas de anillo de memoria compartida de bajo nivel
├── advanced.go / slotpool.go  # Despachador Advanced (MPMC), pool de ranuras y tabla de finalización
├── shm_*.go / wait_*.go       # mmap/CreateFileMapping y futex/ulock/WaitOnAddress específicos del sistema operativo
├── c/                         # Biblioteca de transporte C11 (hqq.c) y runtime del servidor RPC (hqq_rpc.c)
├── bindgen/                   # Analizador IDL hqq-bindgen, verificador (V1-V41) y generador de código Go/C11
│   └── rt/                    # Runtime cliente en Go sin asignaciones para servicios generados
├── secureexec/                # Verificación de manifiestos SHA-256 / Ed25519 y ejecución sellada mediante memfd
├── launch/                    # Supervisor de procesos worker con gestión de lifeline --parent-stdin
├── cmd/hqq-manifest/          # Herramienta CLI para generar y firmar manifiestos binarios de versión
└── spec/                      # Especificaciones ejecutables en el cable y vectores de prueba dorados (BINDGEN.md)
```

Para comprobar cómo HQQ impulsa sustituciones de producción directas para dos de las bibliotecas `cgo` más utilizadas en el ecosistema de Go, consulte los paquetes complementarios construidos sobre esta pila:

- **[`gosuda.org/sqlite3`](https://gosuda.org/sqlite3)**: controlador `database/sql` de sustitución directa compatible con `github.com/mattn/go-sqlite3`, que ejecuta SQLite nativo en C `3.54.1` sobre memoria compartida con precarga por lotes canalizada.
- **[`gosuda.org/zstd`](https://gosuda.org/zstd)**: sustitución directa de `github.com/DataDog/zstd`, que ejecuta `libzstd 1.5.7` nativo en C dentro de un worker aislado de memoria compartida con contextos sin asignaciones y procesamiento por lotes masivo.
- **Repositorio de GitHub**: [https://github.com/gosuda/HQQ](https://github.com/gosuda/HQQ)
