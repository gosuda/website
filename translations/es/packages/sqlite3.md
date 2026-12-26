---
id: 134c150de56c188c925476664026a1ff
author: Lemon Mint
title: 'gosuda.org/sqlite3: Driver de database/sql con CGO_ENABLED=0 sobre IPC de memoria compartida'
description: Driver de sustitución directa de SQLite 3.54.1 para database/sql en Go con CGO_ENABLED=0, aislamiento de worker en memoria compartida HQQ, prefetching por lotes de filas de 64 KiB y binarios con atestación SLSA.
language: es
date: 2026-10-18T14:02:16.803040007Z
path: /sqlite3
go_package: gosuda.org/sqlite3
go_repourl: https://github.com/gosuda/hqq-sqlite3.git
category: database
---

`gosuda.org/sqlite3` es un driver de `database/sql` para Go con `CGO_ENABLED=0` que ejecuta la amalgamation oficial en C de SQLite `3.54.1` dentro de un proceso worker aislado sobre anillos de memoria compartida [HQQ](https://gosuda.org/hqq). Se registra bajo el nombre de driver estándar `"sqlite3"`, admite los parámetros de consulta DSN de `github.com/mattn/go-sqlite3`, incorpora binarios de servidor precompilados con atestación SLSA para seis objetivos de sistema operativo y arquitectura, y emplea request pipelining con batch prefetching de 64 KiB para superar el rendimiento de `cgo` en proceso en consultas de múltiples filas.

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

## ¿Por qué otro driver de SQLite para Go?

SQLite constituye una de las piezas de software más ampliamente desplegadas en el mundo; sin embargo, su utilización desde Go ha obligado históricamente a los ingenieros a afrontar una disyuntiva incómoda entre la simplicidad de compilación y la fidelidad del motor.

En un extremo se encuentra `github.com/mattn/go-sqlite3`, el estándar histórico de la comunidad. Este encapsula directamente la amalgamation oficial en C de SQLite mediante `cgo`. Se obtiene el query planner real en C, la semántica completa de concurrencia WAL y una gestión de memoria en C predecible. El costo es `CGO_ENABLED=1`: las compilaciones locales y los pipelines de CI se ralentizan, las imágenes de contenedor mínimas de tipo scratch o distroless requieren bibliotecas de tiempo de ejecución en C coincidentes, la compilación cruzada hacia otro sistema operativo o arquitectura de CPU exige un cross-toolchain completo de C, y cualquier corrupción de memoria en C comparte el espacio de direcciones del proceso de Go.

En el otro extremo se hallan los ports de SQLite en Go puro generados mediante la traducción mecánica de la amalgamation en C a código fuente de Go sobre un runtime en C emulado (`libc`). Estos restauran `CGO_ENABLED=0`, lo cual simplifica notablemente las compilaciones. No obstante, bajo cargas de trabajo sostenidas, el heap de C traducido y las asignaciones en Go por fila incrementan la presión sobre el garbage collector, y ciertos casos límite sutiles en el bloqueo, los busy timeouts o la interrupción de sentencias pueden divergir de las compilaciones nativas en C.

Desarrollamos `gosuda.org/sqlite3` para que las aplicaciones en Go no tengan que elegir entre `CGO_ENABLED=0` y el motor real de SQLite en C. Al compilar la amalgamation oficial en C de SQLite `3.54.1` en un servidor dedicado de memoria compartida (`hqq-sqlite-server`) y comunicarse mediante `gosuda.org/hqq`, su binario en Go se compila con `CGO_ENABLED=0` mientras ejecuta SQLite en C sin modificar y optimizado con `-O3` a través de una frontera de procesos.

## Ejecución sin configuración: de `go get` a `sql.Open`

Reemplazar `github.com/mattn/go-sqlite3` en una base de código de Go existente requiere modificar únicamente la ruta de importación en blanco. El driver se registra como `"sqlite3"` (y `"hqq-sqlite"` para selección explícita) y acepta las mismas cadenas de consulta DSN:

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

### Binarios de worker incrustados con atestación SLSA

Una pregunta natural al escuchar que una biblioteca utiliza un proceso worker en C es: _"¿Debo instalar o distribuir un binario en C por separado junto con mi programa en Go?"_

No. `gosuda.org/sqlite3` incrusta binarios precompilados de `hqq-sqlite-server` para los seis objetivos principales directamente dentro de archivos de Go con etiquetas de plataforma (`internal/embedded/embed_<goos>_<goarch>.go`). Dado que las restricciones de compilación de Go compilan únicamente el archivo que coincide con su `GOOS` y `GOARCH` de destino, la compilación cruzada con `GOOS=linux GOARCH=arm64 go build` incrusta automáticamente solo el binario del servidor para `linux/arm64` de aproximadamente 1.4 MiB.

| SO de destino | Arquitectura de destino (`GOARCH`) | Binario incrustado                    | Toolchain de compilación y procedencia            |
| :------------ | :--------------------------------- | :------------------------------------ | :------------------------------------------------ |
| **Linux**     | `amd64`, `arm64`                   | `hqq-sqlite-server_linux_<arch>`      | GCC `-O3`, SLSA Build L3 Provenance               |
| **macOS**     | `arm64`, `amd64`                   | `hqq-sqlite-server_darwin_<arch>`     | AppleClang `-O3`, SLSA Build L3 Provenance        |
| **Windows**   | `amd64`                            | `hqq-sqlite-server_windows_amd64.exe` | MSVC `-O2`, SLSA Build L3 Provenance              |
| **Windows**   | `arm64`                            | `hqq-sqlite-server_windows_arm64.exe` | `zig cc -target aarch64-windows-gnu -O3`, SLSA L3 |

Cuando `sql.Open` establece su primera conexión, `autolaunch.go` materializa el binario incrustado en el directorio de caché del usuario (`$XDG_CACHE_HOME/hqq/bin/<sha256>/`), verifica su resumen criptográfico SHA-256 contra el mapa fijado `ReleaseHashes` en `hashes.go` mediante `gosuda.org/hqq/secureexec`, e inicia el worker con `--parent-stdin` para que su ciclo de vida quede estrictamente vinculado a su proceso de Go.

### Compatibilidad DSN de sala limpia con `mattn/go-sqlite3`

Para funcionar como un verdadero reemplazo directo, el parser de DSN (`dsn.go`) implementa una réplica de sala limpia de las opciones de conexión y pragma utilizadas en las bases de código de `mattn/go-sqlite3`:

| Parámetro de consulta DSN                                                                     | Valores aceptados                                       | Efecto en SQLite                                                                                   |
| :-------------------------------------------------------------------------------------------- | :------------------------------------------------------ | :------------------------------------------------------------------------------------------------- |
| `_busy_timeout` / `_timeout`                                                                  | Milisegundos enteros (p. ej., `5000`)                   | Invoca `sqlite3_busy_timeout(db, ms)` al abrir la sesión.                                          |
| `_journal_mode` / `_journal`                                                                  | `DELETE`, `TRUNCATE`, `PERSIST`, `MEMORY`, `WAL`, `OFF` | Ejecuta `PRAGMA journal_mode = <mode>`.                                                            |
| `_txlock`                                                                                     | `immediate`, `exclusive`, `deferred`                    | Selecciona `BEGIN IMMEDIATE`, `BEGIN EXCLUSIVE` o `BEGIN DEFERRED` para `db.BeginTx`.              |
| `_foreign_keys` / `_fk`                                                                       | `on`, `true`, `1`, `off`, `false`, `0`                  | Ejecuta `PRAGMA foreign_keys = ON/OFF`.                                                            |
| `_synchronous` / `_sync`                                                                      | `0`/`OFF`, `1`/`NORMAL`, `2`/`FULL`, `3`/`EXTRA`        | Ejecuta `PRAGMA synchronous = <level>`.                                                            |
| `_cache_size`                                                                                 | Páginas enteras o `-KiB` (p. ej., `-20000`)             | Ejecuta `PRAGMA cache_size = <val>`.                                                               |
| `_loc`                                                                                        | `auto` o zona horaria IANA (p. ej., `UTC`, `Asia/Seoul`) | Analiza las columnas de texto `DATETIME`/`TIMESTAMP` en `*time.Time` en la ubicación de destino.  |
| `mode`                                                                                        | `ro`, `rw`, `rwc`, `memory`                             | Establece `SQLITE_OPEN_READONLY`, `SQLITE_OPEN_READWRITE`, `SQLITE_OPEN_CREATE` o `SQLITE_OPEN_MEMORY`. |
| `_case_sensitive_like`, `_query_only`, `_recursive_triggers`, `_secure_delete`, `_AutoVacuum` | Valores booleanos o enteros de modo                     | Aplica el `PRAGMA` de sesión correspondiente durante la inicialización de la conexión.             |

## Transformación del aislamiento de procesos en una ventaja de rendimiento

A primera vista, ejecutar SQLite en un proceso separado parece implicar necesariamente una mayor lentitud que invocar `sqlite3_step` dentro del mismo proceso mediante `cgo`. En la práctica, ocurre lo contrario en cuanto una consulta devuelve más de una sola fila.

### El costo oculto de las llamadas `cgo` fila por fila

En un driver convencional de SQLite basado en `cgo`, `database/sql` conduce la iteración una fila y una columna a la vez. La lectura de 1,000 filas con 4 columnas desencadena:

- 1,000 llamadas `cgo` a `sqlite3_step`
- 4,000 llamadas `cgo` a `sqlite3_column_type` y `sqlite3_column_int64` / `sqlite3_column_text`
- Miles de cruces de frontera individuales entre el scheduler de Go y el stack de C

### Request pipelining y batch prefetching de 64 KiB

`gosuda.org/sqlite3` elimina los cruces de frontera por fila al rediseñar el protocolo de red en torno a dos mecanismos en `stmt.go`, `rows.go` y `sqlite3/server/sqlite3_hooks.c`:

```text
Cliente Go (stmt.go / rows.go)                      Worker C11 (sqlite3_hooks.c)
------------------------------                      ----------------------------
1. Pipeline en 1 solo envío:
   ResetAsync + BindValuesAsync
   + StmtInfoAsync + FetchRowsAsync(128)  =======>  reset -> bind -> stmt_info ->
                                                    bucle sqlite3_step() hasta 128 filas
                                          <=======  Lote 1 (filas 1..128 empaquetadas en slot de 64 KiB)
2. Lanzamiento inmediato del prefetch:
   FetchRowsAsync(128) (Lote 2)           =======>  bucle sqlite3_step() para filas 129..256
   Mientras C avanza el Lote 2, el código
   Go lee las filas 1..128 del Lote 1!    <=======  Lote 2 listo en memoria compartida
```

1. **Request pipelining de un solo envío (`stmt.go`)**: Cuando `QueryContext` o `Stmt.QueryContext` ejecuta una sentencia de solo lectura, `s.query()` envía `reset`, `bind_values`, `stmt_info` (en la primera ejecución) y `fetch_rows` de manera asíncrona en un único envío por memoria compartida. Las cuatro operaciones se ejecutan consecutivamente en el worker en C y retornan en un solo viaje de ida y vuelta.
2. **Bucles compactos por lotes en C y prefetch asíncrono (`rows.go`)**: Dentro de `fetch_rows` (`sqlite3_hooks.c`), el worker en C invoca `sqlite3_step(stmt)` en un bucle nativo en C, codificando hasta `FetchSize` filas (128 por defecto) directamente en el slot de respuesta de memoria compartida de 64 KiB hasta que se alcanza el límite del lote, el slot se llena o se produce `SQLITE_DONE`. Tan pronto como `rows.ingest()` decodifica el Lote 1, dispara `FetchRowsAsync` para el Lote 2 antes de devolver la primera fila al llamador. Mientras su código en Go escanea el Lote 1, el worker en C ya está procesando el Lote 2 en otro núcleo de CPU.

En Apple M4 (`darwin/arm64`), la comparación de `gosuda.org/sqlite3` (`CGO_ENABLED=0`) frente a `github.com/mattn/go-sqlite3` (`CGO_ENABLED=1`) sobre la misma base de datos SQLite evidencia el efecto del procesamiento por lotes y del pipelining:

| Carga de trabajo                     | `gosuda.org/sqlite3` (`CGO_ENABLED=0`) |  `mattn/go-sqlite3` (`CGO_ENABLED=1`) | Velocidad relativa                            |
| :----------------------------------- | -------------------------------------: | ------------------------------------: | :-------------------------------------------- |
| **Point Select (`QueryRow` por PK)** |            `3.52 µs/op` (9 B, 1 alloc) |       `3.56 µs/op` (232 B, 11 allocs) | **1.01x (paridad, 11x menos allocs)**         |
| **Escaneo de 100 filas (`rows.Next`)**   |    `20.41 µs/op` (30.5 KB, 211 allocs) |   `36.34 µs/op` (21.8 KB, 309 allocs) | **1.78x más rápido**                          |
| **Escaneo de 1,000 filas (`rows.Next`)** |  `125.92 µs/op` (296 KB, 2,030 allocs) | `349.10 µs/op` (216 KB, 3,009 allocs) | **2.77x más rápido**                          |
| **Prepared Insert (Autocommit)**     |           `5.33 µs/op` (0 B, 0 allocs) |        `5.88 µs/op` (120 B, 5 allocs) | **1.10x más rápido (0 allocs)**               |
| **Lote de transacción de 100 filas** |         `189.99 µs/op` (16 B, 1 alloc) |  `191.50 µs/op` (12.1 KB, 503 allocs) | **1.01x (500x menos allocs)**                 |

## Cancelación, sandboxing de rutas y recuperación del pool de conexiones

Ejecutar SQLite en un worker aislado también refuerza la manera en que el driver gestiona los timeouts, el SQL no confiable y los límites del sistema de archivos:

- **Cancelación determinista del contexto (`conn.go` y `errors.go`)**: Cada llamada al driver activa una guarda ligera `context.AfterFunc` (`cn.guard`). Si el `context.Context` del llamador se cancela o su fecha límite expira mientras se ejecuta una consulta recursiva lenta o una espera de bloqueo en el servidor, la guarda marca la conexión como defectuosa, termina el enlace de sesión local y envía un frame `Cancel()` fuera de banda. El worker en C invoca `sqlite3_interrupt(db)` de inmediato, desbloqueando `sqlite3_step`, mientras que el driver de Go mapea el estado resultante `SQLITE_INTERRUPT` a `context.Canceled` o `context.DeadlineExceeded` e instruye a `database/sql` para reemplazar la conexión en el pool.
- **Sandboxing de directorios (`sqlsrv_pathrules.c`)**: El worker en C aplica las reglas de ruta `--allow-dir` en cada llamada a `open_v2`, resolviendo enlaces simbólicos y rechazando recorridos relativos `..` fuera del directorio permitido. `sqlite3_load_extension` y `SQLITE_LIMIT_ATTACHED` están deshabilitados por defecto para que una inyección SQL no pueda escapar del directorio de la base de datos ni cargar objetos compartidos arbitrarios.

## Estructura del repositorio

El repositorio está estructurado de modo que el paquete de nivel superior provee el driver de sustitución directa para `database/sql`, mientras que `launcher/` y `sqlite3/` permanecen accesibles para despliegues avanzados con servidor personalizado:

```text
gosuda.org/sqlite3
├── driver.go / api.go         # Registro del driver database/sql ("sqlite3") y API Connector
├── dsn.go                     # Parser de DSN de sala limpia para mattn/go-sqlite3 y configuración pragma
├── conn.go / tx.go            # Ciclo de vida de la sesión, guarda de contexto y máquina de estados de transacciones
├── stmt.go / rows.go          # Request pipelining de un solo envío y batch prefetching de 64 KiB
├── errors.go                  # Códigos de error primarios/extendidos tipados de SQLite y coincidencia de sentinels
├── autolaunch.go / hashes.go  # Materialización sin configuración del servidor incrustado y fijación SHA-256
├── internal/embedded/         # Binarios //go:embed etiquetados por plataforma (linux, darwin, windows)
├── launcher/                  # Supervisor de procesos configurable para despliegues de servidor personalizados
└── sqlite3/                   # Cliente Go generado por hqq-bindgen y código fuente del servidor SQLite en C11
    └── server/                # Implementación del servidor en C11 (sqlite3_hooks.c, sqlsrv_policy.c)
```

## Primeros pasos

Instale el módulo con `go get` y abra su base de datos mediante `sql.Open("sqlite3", dsn)`:

```bash
go get gosuda.org/sqlite3@v0.3.3540100
```

- **Repositorio en GitHub**: [https://github.com/gosuda/hqq-sqlite3](https://github.com/gosuda/hqq-sqlite3)
- **Referencia de DSN y Pragma**: [docs/DSN.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/DSN.md)
- **Arquitectura y protocolo de red**: [docs/ARCHITECTURE.md](https://github.com/gosuda/hqq-sqlite3/blob/main/docs/ARCHITECTURE.md)