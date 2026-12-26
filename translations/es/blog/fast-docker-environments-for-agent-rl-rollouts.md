---
id: 517bf76b20da9b1bac643f4bac1bfd6b
author: Lemon Mint
title: Entornos Docker rápidos y aislados para rollouts de RL de agentes de IA con gvx
description: Cómo ejecutar de manera segura cientos de entornos Docker y Kubernetes paralelos, sin privilegios y con un fuerte aislamiento para SWE-bench y rollouts de aprendizaje por refuerzo de agentes de programación con restablecimientos de volúmenes ext4lite de copy-on-write en 100 milisegundos.
language: es
date: 2026-11-06T12:02:55.95126412Z
path: /blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ai
---

## El cuello de botella de seguridad e infraestructura en los rollouts de RL para agentes de programación

El entrenamiento y la evaluación de agentes de ingeniería de software en benchmarks y frameworks de reinforcement learning (RL) como **SWE-bench**, **SWE-ReX**, **R2E-Gym**, **SWE-Gym**, **Verl** y **OpenHands** requieren la ejecución de miles de rollouts concurrentes de **código no confiable generado por LLM**. En tareas reales de ingeniería de software, un agente no se limita a editar archivos de texto: ejecuta `docker build`, levanta bases de datos y microservicios mediante `docker compose`, ejecuta suites de pruebas de integración e inspecciona registros de contenedores.

A escala de rollout (de 128 a 1.024 episodios concurrentes por clúster), la infraestructura de contenedores existente choca con cuatro cuellos de botella sistémicos de seguridad y rendimiento:

1. **Contención de bloqueos en `dockerd` del host y fuga de estado**: Apuntar cientos de workers de RL concurrentes a un único `/var/run/docker.sock` del host otorga a cada agente acceso equivalente a root sobre el daemon anfitrión, serializa la extracción de capas de imagen, agota las asignaciones de subred de `docker0`, provoca errores `Another app is currently holding the xtables lock` en `iptables` del host y deja contenedores huérfanos filtrados entre episodios.
2. **Riesgo de escape de contenedor DinD privilegiado**: La ejecución de contenedores `docker:dind` estándar requiere `--privileged` (`CAP_SYS_ADMIN`), lo cual expone dispositivos de bloques sin procesar del host, agentes de liberación de cgroups y módulos del kernel a rollouts de RL no confiables.
3. **Restricciones de virtualización de hardware (`/dev/kvm`)**: Los runtimes de MicroVM (`Firecracker`, `QEMU`, `Kata Containers`) aíslan limpiamente los kernels internos, pero requieren `/dev/kvm`. Los pods estándar de Kubernetes sin virtualización anidada, las instancias de nube bare-metal con KVM deshabilitado y los sandboxes existentes de `gVisor` (`runsc`) no pueden iniciar microVMs basadas en KVM.
4. **Latencia elevada en el restablecimiento de episodios (`env.reset()`)**: Iniciar un entorno `docker:dind` nuevo y descargar o descomprimir las imágenes base para cada episodio de RL demora entre 10 y 60 segundos, dejando inactivos los workers de entrenamiento en GPU mientras esperan el restablecimiento del entorno.

**[gvx](https://github.com/gfire-sigs/gvx)** (la CLI `rungvx`, renombrada desde `rungv` en `v0.23`, y el SDK de Go `z.gfire.dev/gvx/pkg/gvx`) proporciona un **runtime de rollout seguro, de bajo esfuerzo y eficiente en tokens** que resuelve los cuatro cuellos de botella. Cada entorno de rollout se ejecuta como **un único proceso en user-space sin privilegios y autobloqueado** (aislado mediante el kernel `Sentry` de gVisor de Google, `pkg/hostlockdown` y una `netstack` en memoria) cuyo estado completo de `/var/lib/docker` reside dentro de **un único archivo `.ext4` de copy-on-write (`ext4lite`)**.

> **Ejecución de bajo esfuerzo y eficiente en tokens para agentes**: Cuando `docker build` o `docker compose` funciona de manera inmediata dentro de cada episodio (o puede inicializarse por el agente en un único turno de 3 comandos mediante `rungvx`), los rollouts de RL no desperdician tokens de la ventana de contexto ni presupuesto de pasos solucionando fallos de `ulimit` en `service docker start`, errores de `iptables-nft` o rechazos de `pivot_root` en `runc`. Cada token de la trayectoria se destina a resolver la tarea real de ingeniería de software.
>
> **Seguridad de privilegio cero para rollouts de agentes no confiables**: Cada episodio de `gvx` confina su propio proceso del sistema operativo anfitrión antes de ejecutar código invitado (Landlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp` en Linux, Seatbelt `deny default` en macOS, Untrusted/Restricted Token + Job Object en Windows). Incluso si un agente de RL ejecuta `docker run --privileged` o comandos destructivos `rm -rf /` dentro de su episodio, dichas operaciones permanecen estrictamente confinadas al kernel `Sentry` en user-space de ese episodio y a su archivo de volumen `.ext4` efímero.

---

## Arquitectura de rollout: Instancias paralelas sin privilegios + snapshots con reflink

En `gvx`, cada worker de rollout es un proceso ordinario del sistema operativo sin privilegios con su propio kernel `Sentry` de gVisor, su propia `netstack` en user-space (`10.0.2.15/24`) y su propio volumen de bloques `ext4lite` (`ep-N.ext4`), mientras comparte una caché de imágenes OCI `erofs` direccionable por contenido y de solo lectura a través de la page cache del host.

![Arquitectura de rollout paralelo de RL de agentes con gvx](/assets/images/gvx/gvx-rl-rollout-snapshot.png)

### Por qué los volúmenes `ext4lite` de un solo archivo cambian la economía del restablecimiento en RL

Dado que el sistema de archivos `ext4lite` de `gvx` almacena un volumen `ext4` completo con journaling JBD2 (incluidos los directorios de capas `overlayfs` de Docker, los atributos extendidos `trusted.overlay.*`, los nodos de dispositivo whiteout y los metadatos de imagen) dentro de un único archivo regular del host, la gestión del ciclo de vida del episodio se convierte en una sola operación de archivo:

1. **`env.reset()` en 100 milisegundos mediante `cp --reflink=always`**:
   - Se construye una sola vez un archivo `golden-docker.ext4` que contiene las imágenes base descargadas previamente (`python:3.11`, `postgres:16`, `redis:7` o imágenes base específicas de `SWE-bench`).
   - Al inicio de cada episodio de RL, `cp --reflink=always golden-docker.ext4 ep-0042.ext4` (en XFS, Btrfs, ZFS o APFS en macOS) crea un clon Copy-on-Write independiente en menos de 100 milisegundos sin copiar los bloques subyacentes del disco.
   - Únicamente los bloques de 4 KiB modificados durante ese episodio específico consumen espacio adicional en disco, y `size=` limita el crecimiento del volumen por episodio para que una compilación descontrolada no pueda llenar el disco del worker.
2. **Desmantelamiento sin residuos (`env.close()`)**:
   - Terminar el proceso `rungvx` (`sb.Close()` en Go) y desvincular `ep-0042.ext4` recupera el 100% de los procesos, sockets de red, montajes y almacenamiento del episodio en ~10 milisegundos. Nunca se monta nada en la tabla de montajes del kernel del host ni se registra en los cgroups del host.

---

## Flujo de trabajo paso a paso: Snapshot `.ext4` maestro y restablecimiento rápido de episodios

Es posible instalar `rungvx` en cada nodo worker de rollout ya sea descargando el binario precompilado con atestación SLSA desde [GitHub Releases](https://github.com/gfire-sigs/gvx/releases) (`VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')` y verificando `rungvx-${VERSION}-linux-amd64.tar.gz` con `--bundle "rungvx-${VERSION}.sigstore.json"`) o ejecutando `CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest` (Go `1.27.4+`).

### Paso 1: Crear el volumen `docker:dind` maestro una sola vez

```sh
mkdir -p /srv/rl-snapshots /srv/rl-episodes

# 1. Iniciar una instancia semilla docker:dind respaldada por golden-docker.ext4
rungvx run \
  -p unix:/srv/rl-snapshots/seed.sock:2375 \
  --mount type=volume,src=/srv/rl-snapshots/golden-docker.ext4,dst=/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false &
SEED_PID=$!

# 2. Precargar las imágenes base y la caché de compilación dentro de golden-docker.ext4
export DOCKER_HOST="unix:///srv/rl-snapshots/seed.sock"
until docker info >/dev/null 2>&1; do sleep 0.5; done

docker pull python:3.11-slim
docker pull redis:7-alpine
docker pull postgres:16-alpine

# 3. Detener ordenadamente la instancia semilla para que ext4lite vuelque los cambios y compacte la imagen
kill -INT $SEED_PID
wait $SEED_PID
```

### Paso 2: Generar episodios de RL paralelos en 100 milisegundos

Cada worker de rollout paralelo clona `golden-docker.ext4` mediante reflink e inicia una instancia aislada de `docker:dind` con todas las imágenes ya presentes en `/var/lib/docker`:

```sh
EPISODE_ID="ep-0042"
SOCK="/srv/rl-episodes/${EPISODE_ID}.sock"

# Clonación instantánea Copy-on-Write (~100 ms en XFS/Btrfs/APFS)
cp --reflink=always \
  /srv/rl-snapshots/golden-docker.ext4 \
  "/srv/rl-episodes/${EPISODE_ID}.ext4"

# Iniciar un episodio aislado sin privilegios con 4 GiB de RAM, 2 CPU, límites de PID/disco y aislamiento de LAN
LOG="/tmp/gvx-${EPISODE_ID}.log"
rungvx run \
  -m 4g --cpus 2 --pids-limit 512 \
  -isolate-lan \
  -p "unix:${SOCK}:2375" \
  --mount "type=volume,src=/srv/rl-episodes/${EPISODE_ID}.ext4,dst=/var/lib/docker,size=10g" \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >"$LOG" 2>&1 </dev/null &
EP_PID=$!

export DOCKER_HOST="unix://${SOCK}"
for i in $(seq 1 100); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$EP_PID" 2>/dev/null || { cat "$LOG" >&2; exit 1; }
  sleep 0.2
done

# Dentro del worker de rollout, las imágenes están disponibles de inmediato sin descarga por red
docker images

# Desmantelamiento del episodio tras el cálculo de la recompensa (~10 ms)
kill -KILL $EP_PID
rm -f "/srv/rl-episodes/${EPISODE_ID}.ext4" "${SOCK}"
```

### Más allá de los clones de disco: Checkpoints en caliente, overlays de volumen CoW y control de salida

Las versiones recientes de `gvx` incorporan tres primitivas diseñadas específicamente para flotas de evaluación de alta densidad:

- **Snapshots de procesos en caliente (`rungvx checkpoint` / `rungvx restore`)**: Abra previamente `-checkpoint-dir` y un socket de control (`-S`) para capturar la memoria, el árbol de procesos, los montajes y el estado de red de un sandbox activo en un paquete y reanudarlo en un nuevo proceso confinado, evitando así el arranque en frío en entornos de evaluación precalentados.
- **Overlays de volumen Copy-on-Write (`--mount type=overlay`) y volúmenes efímeros**: Para repositorios de benchmark compartidos de solo lectura, conjuntos de datos o cachés de paquetes (incluso en sistemas de archivos sin soporte de reflink), cientos de workers pueden compartir un único volumen `.ext4` base de solo lectura bajo `LOCK_SH` con una capa superior `tmpfs` efímera o persistente (`--mount type=overlay,src=/srv/rl-snapshots/repo-base.ext4,dst=/repo`). Mantenga `/var/lib/docker` en un volumen `ext4lite` clonado directamente mediante reflink para que el controlador interno `overlayfs` de Docker disponga de un sistema de archivos superior que no sea de tipo overlay. Utilice `--mount type=volume,ephemeral,size=4g,dst=/scratch` para discos temporales acotados con limpieza automática.
- **Control en vivo (`gvx-ctrl/2`) y firewalls NAT en el host**: Adjunte `-S` para ejecutar `rungvx exec`, `cp`, `stats` y `update` en vivo, y aplique listas de permitidos por episodio fuera del entorno invitado con `--nat-policy-file` (además de `-isolate-lan` y límites de ancho de banda `--net-tx-bps`/`--net-rx-bps`).

---

## Pool de rollouts programático utilizando el SDK de Go `z.gfire.dev/gvx/pkg/gvx`

Si su servidor de entornos de RL o framework de evaluación está escrito en Go (o invoca un daemon de rollout en Go a través de gRPC), puede gestionar episodios paralelos de contenedores directamente mediante `z.gfire.dev/gvx/pkg/gvx`. Tenga en cuenta la contrapartida del confinamiento del host: `gvx.New` aplica de forma predeterminada un confinamiento irreversible del host a nivel de todo el proceso, por lo que **para un confinamiento estricto del host en tres anillos por episodio, se debe iniciar un subproceso `rungvx` por episodio**; cuando se ejecutan múltiples episodios dentro de un único proceso worker de Go de larga duración, comparta una sola `LayerCache` (caché de verificación `.erofs.id` persistente en `v0.25+`) y establezca `DisableHostLockdown: true`:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"z.gfire.dev/gvx/pkg/gvx"
	"z.gfire.dev/gvx/pkg/oci"
)

func runEpisode(ctx context.Context, cache *oci.LayerCache, goldenExt4, scratchDir string, epID int) error {
	epExt4 := filepath.Join(scratchDir, fmt.Sprintf("ep-%04d.ext4", epID))
	defer os.Remove(epExt4)

	// 1. Clonar mediante reflink el volumen maestro ext4lite
	cpCmd := exec.CommandContext(ctx, "cp", "--reflink=always", goldenExt4, epExt4)
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("clone golden volume: %w", err)
	}

	// 2. Aplicar un tiempo límite de reloj por episodio
	epCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sb, err := gvx.New(epCtx, gvx.Config{
		Platform:               gvx.PlatformAuto,
		NetworkMode:            gvx.NetModeNAT,
		IsolateLAN:             true,
		NetRaw:                 true,
		AllowPacketSocketWrite: true,
		AllowSUID:              true,
		LayerCache:             cache,
		// Obligatorio cuando se ejecutan múltiples episodios en un solo proceso anfitrión
		// (para un confinamiento completo del host en tres anillos por episodio, invoque rungvx por episodio).
		DisableHostLockdown: true,
		OCIImage:            "docker:dind",
		Entrypoint:          []string{"sh", "-c"},
		EntrypointSet:       true,
		Cmd: []string{
			"dockerd-entrypoint.sh --tls=false >/var/log/dockerd.log 2>&1 & " +
				"until docker info >/dev/null 2>&1; do sleep 0.2; done && " +
				"docker run --rm python:3.11-slim python -c 'print(6 * 7)'",
		},
		Envv: []string{"DOCKER_TLS_CERTDIR="},
		Mounts: []gvx.Mount{
			{
				Kind:      gvx.MountVolume,
				ImagePath: epExt4,
				GuestPath: "/var/lib/docker",
				SizeBytes: 10 << 30, // Límite de crecimiento de 10 GiB
			},
		},
		Resources: gvx.Resources{
			MemoryBytes: 4 << 30, // Límite de 4 GiB
			CPUMillis:   2000,    // 2.0 CPU
			PidsLimit:   512,     // 512 tareas invitadas
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return fmt.Errorf("init episode %d: %w", epID, err)
	}
	defer sb.Close()

	exitCode, err := sb.Run(epCtx)
	if err != nil {
		return fmt.Errorf("run episode %d: %w", epID, err)
	}

	log.Printf("episode %d finished: exit=%d stdout=%q", epID, exitCode, stdout.String())
	return nil
}

func main() {
	ctx := context.Background()
	cache, err := gvx.NewLayerCache("")
	if err != nil {
		log.Fatal(err)
	}
	if err := runEpisode(ctx, cache, "/srv/rl-snapshots/golden-docker.ext4", "/srv/rl-episodes", 1); err != nil {
		log.Fatal(err)
	}
}
```

---

## Comparación de runtimes de sandbox para RL de agentes

| Métrica / Requisito                                             | `dockerd` compartido del host        | `docker:dind` privilegiado | Firecracker / KVM MicroVM          | `gVisor` estándar (`runsc`)           | `gvx` (`rungvx` / `pkg/gvx`)                                |
| :-------------------------------------------------------------- | :----------------------------------- | :------------------------- | :--------------------------------- | :------------------------------------ | :---------------------------------------------------------- |
| **Requiere `root` en el host o `--privileged`**                 | Sí (`docker.sock` = root)            | Sí (`--privileged`)        | Requiere `/dev/kvm` + config `TAP` | Sí (o `userns` + `mount`)             | **No (un único proceso sin privilegios)**                   |
| **Funciona dentro de Pods de K8s sin privilegios o `runsc`**    | No                                   | No                         | No (sin `/dev/kvm`)                | Falla (`EBUSY` en seccomp anidado)    | **Sí (fallback automático al bucle futex)**                 |
| **Soporta `docker build` y `docker compose` internos**          | Comparte el daemon del host          | Sí                         | Sí                                 | Falla sin ajuste de DinD en el host   | **Sí (`overlayfs` sobre `ext4lite`)**                       |
| **Aislamiento de red por episodio**                             | `docker0` / bloqueo `xtables` común  | Namespace separado         | NIC de VM separada                 | Netns separado                        | **`netstack` aislada + política NAT del host**              |
| **Latencia de restablecimiento en caliente (`env.reset()`)**    | 5s a 30s (limpieza cont./volúmenes)  | 10s a 60s (daemon en frío) | ~150 ms (snapshot de VM)           | 5s a 20s                              | **~100 ms (`cp --reflink=always` `.ext4`) / `checkpoint`**  |
| **Desarrollo local multiplataforma (Windows / macOS / Linux)**  | Requiere VM de Linux                 | Requiere VM de Linux       | Solo KVM en Linux                  | Solo Linux                            | **Nativo en Windows, macOS, Linux y Android**               |

---

## Lecturas adicionales en esta serie

1. **[gvx: Ejecución de contenedores Linux, Docker y Kubernetes en un único proceso sin privilegios](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Recorrido arquitectónico completo de `gvx` en Windows (`whpx`, `systrap`), macOS (`hvf`) y Linux (`systrap`).
2. **[Ejecución de Docker, docker build y docker compose sin root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Guía rápida de inicialización en 3 pasos y resolución de problemas cuando `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` y `/dev/fuse` están bloqueados.
3. **[Ejecución de Docker-in-Docker dentro de gVisor y sandboxes anidados con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Análisis detallado de por qué `docker.io` y `runsc` anidado fallan dentro de `gVisor` (`runsc`) y cómo `gvx` recurre al bucle futex `_RUN_SYSCALL_LOOP` ante un error `EBUSY`.
4. **[Entornos Docker rápidos y aislados para rollouts de RL de agentes de IA con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)** (esta publicación)
