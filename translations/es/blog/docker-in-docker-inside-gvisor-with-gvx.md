---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: Ejecución de Docker-in-Docker dentro de gVisor y sandboxes anidados con gvx
description: Por qué la instalación de docker.io o el anidamiento de runsc dentro de un contenedor gVisor falla en modprobe, iptables-nft, overlay2, cgroups y seccomp EBUSY, y cómo gvx ejecuta de forma segura docker:dind anidado dentro de un kernel de espacio de usuario aislado sin --privileged.
language: es
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## Solución rápida: ejecución segura de `docker:dind` dentro de un sandbox `gVisor` (`runsc`) sin privilegios

Los entornos de cómputo en la nube para agentes de IA (como los sandboxes de Google Agent Compute Engine), los despliegues `agent-sandbox` de Kubernetes (`RuntimeClass: gvisor`) y los entornos de evaluación de aprendizaje por refuerzo aíslan las cargas de trabajo no confiables dentro de contenedores **gVisor (`runsc`)** específicamente para proteger el kernel del host. Cuando una carga de trabajo dentro de un contenedor `runsc` predeterminado sin privilegios intenta instalar `docker.io` o `docker-ce` mediante `apt-get`, iniciar `service docker start` o `dockerd`, y ejecutar `docker build`, falla incluso si dispone de `root` (`UID 0`) dentro del contenedor.

Con **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renombrado desde `rungv` en `v0.23`), es posible ejecutar de forma **segura** `docker:dind`, `docker build` y `docker compose` directamente dentro de un contenedor `gVisor` (`runsc`) sin privilegios (o anidar `gvx` dentro de `gvx`) **sin debilitar la `RuntimeClass` externa, exponer sockets del host ni otorgar `--privileged`**.

> **Solución de bajo esfuerzo y eficiente en tokens para agentes de IA**: Dentro de un entorno de agente en la nube respaldado por gVisor, intentar instalar `docker.io` y sortear manualmente los errores de `ulimit` en `/etc/init.d/docker`, los fallos de `iptables-nft`, las denegaciones de raw-socket en `iptables-legacy`, los errores de montaje de `overlay2` y los fallos de `runc` / `pivot_root` en `docker build` suele consumir **más de 20 turnos de llamadas a herramientas y decenas de miles de tokens** antes de fracasar por completo. `gvx` (`rungvx`) es una **solución directa de bajo esfuerzo y eficiente en tokens**: el agente ejecuta 3 comandos en un solo turno para iniciar un daemon de Docker funcional en espacio de usuario e inmediatamente ejecuta `docker build` y `docker compose` sin modificar los archivos del proyecto.
>
> **Preservación y fortalecimiento del aislamiento del sandbox externo**: La ejecución de `rungvx` dentro de `runsc` no elude ninguna restricción aplicada por el sandbox `gVisor` externo. En su lugar, `gvx` crea un segundo kernel `Sentry` de gVisor anidado en espacio de usuario con su propio `hostlockdown` (Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`), su propio `netstack` en memoria y un volumen `ext4lite` de un solo archivo. Los contenedores internos `dockerd` y `runc` quedan doblemente aislados en sandbox: sus system calls, montajes y paquetes en bruto nunca abandonan el kernel de espacio de usuario interno de `gvx`.

```sh
# 1. Instalar un binario rungvx precompilado y enlazado estáticamente dentro de gVisor (no se requiere la toolchain de Go)
mkdir -p ~/.local/bin ~/.gvx
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-linux-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | sha256sum -c -)
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-linux-${ARCH}/rungvx" ~/.local/bin/rungvx
rm -rf "${TMP}"
# Alternativa (si Go 1.27.4+ está instalado):
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Iniciar docker:dind anidado con stdio desacoplado (evita bloqueos en la herramienta bash del agente)
#    Sugerencia: añada -lockdown=false si un runsc externo antiguo rechaza el apilamiento anidado de Landlock/seccomp.
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Ejecutar compilaciones y contenedores estándar de Docker contra el socket interno de gvx (espera acotada)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Salida: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## Cinco razones por las que la instalación directa de Docker falla dentro de `gVisor` (`runsc`)

Cuando un usuario o un agente de programación de IA ejecuta `apt-get install -y docker.io` (o `docker-ce`) dentro de un contenedor `runsc` estándar e intenta iniciar `dockerd`, se encuentra con cinco barreras técnicas secuenciales.

### 1. Fallos del script de inicio (`systemctl` / `ulimit` en `service docker start`) y de módulos del kernel (`modprobe`)

Tras ejecutar `apt-get install -y docker.io` (o `docker-ce`), intentar iniciar el daemon mediante `systemctl start docker` o `service docker start` falla de inmediato porque el PID 1 no es `systemd` y `/etc/init.d/docker` intenta elevar `ulimit -n` por encima del límite estricto `RLIMIT_NOFILE` del sandbox. Cuando posteriormente se invoca `dockerd` de forma directa, los scripts de inicialización ejecutan `modprobe` para cargar `overlay`, `bridge`, `br_netfilter`, `ip_tables` y `nf_nat` respecto a la versión virtual del kernel de gVisor (`4.4.0`, o `4.19.0-gvisor` en versiones más recientes de gVisor), la cual carece del directorio `/lib/modules/<release>`:

```text
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
level=warning msg="Running modprobe bridge br_netfilter failed with message: modprobe: WARNING: Module bridge not found in directory /lib/modules/4.4.0\nmodprobe: WARNING: Module br_netfilter not found in directory /lib/modules/4.4.0\n, error: exit status 1"
modprobe: FATAL: Module overlay not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module br_netfilter not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module ip_tables not found in directory /lib/modules/4.4.0
modprobe: FATAL: Module nf_nat not found in directory /lib/modules/4.4.0
```

### 2. Fallos de `iptables-nft` (Netlink `nf_tables`), denegaciones de raw socket en `iptables-legacy` y errores del bridge `docker0`

En Ubuntu 22.04, Ubuntu 24.04 y Debian 11/12, `apt-get install docker.io` selecciona `iptables-nft` (respaldado por el subsistema netlink `nf_tables`) como la alternativa predeterminada de `/usr/sbin/iptables`. Asimismo, incluso si el usuario o el agente cambia a `iptables-legacy` (`update-alternatives --set iptables /usr/sbin/iptables-legacy`), los sandboxes gVisor predeterminados sin privilegios (`--net-raw=false`) rechazan los sockets `AF_INET, SOCK_RAW` con `EPERM`, lo que provoca que `iptables-legacy` falle con `Permission denied (you must be root)` incluso al ejecutarse como `UID 0`:

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. Fallo de `overlay2` en rootfs `gofer` / `9p` y agotamiento de disco con `vfs`

A menos que el administrador del `runsc` externo haya preconfigurado explícitamente un montaje dedicado de `tmpfs` o filestore en `/var/lib/docker`, el rootfs del contenedor está respaldado por `gofer` (`9p`/`lisafs`) de gVisor o por un montaje overlay anidado. Montar `overlay2` sobre `/var/lib/docker` falla:

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

Cuando los usuarios o los agentes intentan eludir este error iniciando `dockerd --storage-driver=vfs`, Docker deshabilita por completo el uso compartido de capas Copy-on-Write. Cada instrucción `RUN` en un `Dockerfile` realiza una copia recursiva completa (`dirCopy`) de todo el sistema de archivos raíz, multiplicando una imagen de 500 MB a través de 10 pasos de compilación en 5 GB de escrituras y finalizando el sandbox con `no space left on device` o un tiempo de espera agotado de E/S.

### 4. Fallos de `docker build` (BuildKit) y de `runc` anidado (`pivot_root`, `/proc`, Cgroups y DNS)

Incluso si se fuerza el inicio de `dockerd` mediante `dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`, intentar ejecutar **`docker build -t app .`** o `docker run` falla de inmediato cuando BuildKit o `runc` genera el contenedor de compilación:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
docker: Error response from daemon: failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process:
error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
error during container init: error mounting "cgroup" to rootfs at "/sys/fs/cgroup": mount cgroup:/sys/fs/cgroup/cpuset (via /proc/self/fd/6), flags: 0xf, data: cpuset: operation not permitted
cgroups: cgroup mountpoint does not exist: unknown
runc create failed: systemd not running on this host: cannot use systemd cgroup manager
error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
error during container init: error loading seccomp filter into kernel: operation not permitted
Temporary failure resolving 'deb.debian.org'
Temporary failure resolving 'archive.ubuntu.com'
```

### 5. `runsc` anidado falla con `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`)

Si un usuario intenta ejecutar otra instancia de `runsc` dentro de `runsc` utilizando la plataforma `systrap`, la inicialización se aborta de inmediato:

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Tanto el kernel de Linux como el Sentry de gVisor permiten **como máximo un** listener `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`SECCOMP_RET_USER_NOTIF`) por jerarquía de tareas. Dado que el sandbox externo ya ocupa esa ranura de listener, la llamada interna a `seccomp(2)` devuelve `EBUSY` (`device or resource busy`).

---

## Cómo `gvx` resuelve la ejecución anidada dentro de `gVisor`

`gvx` aborda las cinco barreras dentro de su propio kernel de espacio de usuario y su capa de plataforma, permitiendo que `rungvx` se ejecute dentro de un contenedor `gVisor` (`runsc`) externo o incluso de forma recursiva dentro de otro contenedor `gvx` (`gvx` en `gvx`).

![Nested gvx Execution Inside Outer gVisor](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. Reversión automática de `systrap` desde `EBUSY` al bucle futex `_RUN_SYSCALL_LOOP`

En `systrap` de Linux, cada subproceso stub ejecuta dos tipos de hilos:

- **Hilos de ejecución invitados (`sysmsg`)**: Interceptan las system calls del invitado mediante `SECCOMP_RET_TRAP` (`SIGSYS`) y trampolines `jmp rel32` parcheados en binario (`syshandler`), intercambiando el estado de los registros con el Sentry a través de memoria compartida y `SYS_FUTEX`.
- **Un `syscallThread` de stub (`syscall_thread.go`)**: Ejecuta system calls del espacio de direcciones (`mmap`, `munmap`, `clone`) dentro del subproceso stub en nombre del Sentry.

En el gVisor upstream, `syscallThread` admite dos modos de activación en `stub_amd64.s` y `stub_arm64.s`:

1. **Bucle de notificación de usuario seccomp (`_RUN_SECCOMP_LOOP = 6`, cuando `t.seccompNotify != nil`)**: Durante `syscallThread.init()`, `t.installSeccompNotify()` instala un listener `SECCOMP_RET_USER_NOTIF` (`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`) para que el Sentry pueda despachar solicitudes mediante `ioctl(SECCOMP_IOCTL_NOTIF_SEND)` e `ioctl(SECCOMP_IOCTL_NOTIF_RECV)`.
2. **Bucle de syscalls con futex (`_RUN_SYSCALL_LOOP = 5`, cuando `t.seccompNotify == nil`)**: El `syscallThread` ejecuta `syscall_loop` (`stub_amd64.s` / `stub_arm64.s`), permaneciendo en espera en `SYS_FUTEX` (`FUTEX_WAIT`) sobre la región compartida de 2 páginas `syscallSentryMessage` (`PROT_READ` en el stub) y `syscallStubMessage` (`PROT_READ | PROT_WRITE` en el stub).

El gVisor upstream invoca incondicionalmente `t.installSeccompNotify()` siempre que `seccompNotifyIsSupported` es verdadero, y aborta la creación del stub si `seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)` devuelve `EBUSY`.

En `gvx` (`pkg/sentry/platform/systrap/seccomp_notify_xplat.go` y `syscall_thread.go`), `syscallThread.init()` llama a `t.installSeccompNotifyIfFree()`:

```go
// pkg/sentry/platform/systrap/seccomp_notify_xplat.go
var seccompNotifyBusy atomic.Bool

func (t *syscallThread) installSeccompNotifyIfFree() (*os.File, error) {
	if seccompNotifyBusy.Load() {
		return nil, nil
	}
	f, err := t.installSeccompNotify()
	if errors.Is(err, unix.EBUSY) {
		if seccompNotifyBusy.CompareAndSwap(false, true) {
			log.Warningf("Another seccomp listener exists in the filter chain of the host process. " +
				"The stub threads use the slower futex loop instead of seccomp-unotify.")
		}
		return nil, nil
	}
	return f, err
}
```

Cuando `installSeccompNotify()` devuelve `unix.EBUSY` debido a que un sandbox externo `gVisor` (`runsc`) o `gvx` ya retiene la única ranura de listener de la cadena de filtros del proceso:

- `installSeccompNotifyIfFree()` establece `seccompNotifyBusy` (`atomic.Bool`), registra una advertencia para el proceso y deja `t.seccompNotify == nil` para ese stub y todos los stubs subsiguientes.
- En `syscallThread.detach()` (`syscall_thread_amd64.go` y `syscall_thread_arm64.go`), `t.seccompNotify == nil` asigna `regs.Rbx = _RUN_SYSCALL_LOOP` (`5`) en `amd64` (o `regs.Regs[9] = _RUN_SYSCALL_LOOP` en `arm64`) en lugar de `_RUN_SECCOMP_LOOP` (`6`).
- En `syscallThread.syscall()` (`syscall_thread.go`), el Sentry interno despacha las syscalls del stub únicamente a través de memoria compartida y `SYS_FUTEX`:

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// Notificar al hilo de syscalls sobre una nueva solicitud de syscall.
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// Esperar la respuesta.
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

Dado que los filtros `SECCOMP_RET_TRAP` en los hilos invitados se apilan a una profundidad arbitraria y `syscallThread` recurre a `_RUN_SYSCALL_LOOP` sin solicitar un segundo listener de notificación de usuario, `gvx` se ejecuta de manera limpia dentro de `runsc` y admite el anidamiento recursivo (`rungvx` dentro de `rungvx`). Además, la plataforma `systrap` de `gvx` se adapta a las particularidades del `runsc` externo, incluidas el ordenamiento de mapas fijos, los códigos de fallo cero, la limpieza de parches externos por parte de `ARCH_SET_GS` y el desmapeo alrededor de la tabla sellada de parcheo de syscalls del Sentry externo (`0x60000`–`0x65000`, evitando `EPERM` en `munmap`/`mseal`).

> **Notas sobre la plataforma anidada (`docs/cli.md`)**: Utilice siempre un binario `rungvx` enlazado estáticamente (`CGO_ENABLED=0`) dentro de imágenes de contenedor mínimas. `rungvx`-en-`rungvx` funciona tanto en `linux/amd64` como en `linux/arm64` (así como en hosts macOS `hvf`, de forma más lenta). Dentro del `runsc` upstream de Docker (`--platform=kvm` y `--platform=systrap`), las ejecuciones anidadas en `linux/amd64` tienen éxito (pase `-lockdown=false` si su compilación externa de `runsc` rechaza el apilamiento interno de Landlock/seccomp; el aislamiento del `runsc` externo permanece plenamente vigente). En `linux/arm64`, el `runsc` upstream omite actualmente `fpsimd_context` de los marcos de señal, lo que provoca el código de salida `137` en el stub interno.

### 2. `overlayfs` nativo en volúmenes `ext4lite` de un solo archivo

Para evitar el montaje de `overlayfs` sobre el sistema de archivos raíz `gofer` (`9p`/`lisafs`) del contenedor gVisor externo, `-v gvx-docker:/var/lib/docker` respalda `/var/lib/docker` con el sistema de archivos interno **`ext4lite`** de `gvx` almacenado en un único archivo regular (`gvx-docker.ext4`).

Para el `runsc` externo, `gvx-docker.ext4` es simplemente un archivo regular al que se accede mediante `pread64(2)` y `pwrite64(2)`. Dentro de `gvx`, `ext4lite` proporciona un sistema de archivos `ext4` con registro JBD2 que admite los atributos extendidos `trusted.overlay.*` y `security.capability`, nodos whiteout de dispositivo de caracteres (`0:0`), entradas de directorio `d_type` y `RENAME_EXCHANGE`, lo que permite al `dockerd` interno utilizar su controlador de almacenamiento nativo `overlayfs`.

### 3. `netstack` autónomo con `docker0` e `iptables-legacy`

Dentro de `gvx`, `dockerd` no interactúa con las interfaces de red ni con las tablas de netfilter del contenedor `runsc` externo. En su lugar:

- `dockerd` crea su bridge `docker0` y sus pares `veth` dentro del `netstack` de espacio de usuario propio de `gvx`.
- Todas las reglas de `iptables-legacy` (`-t nat -N DOCKER`, `MASQUERADE`, `conntrack`, `addrtype`) se ejecutan contra la implementación interna de netfilter de `gvx`.
- Los contenedores `runc` anidados montan sus jerarquías `/proc`, `/sys` y `/sys/fs/cgroup` dentro de la tabla de montaje `VFS2` en memoria de `gvx`, sin invocar nunca la syscall `mount(2)` del `runsc` externo.

---

## Verificación de `docker:dind` anidado dentro de `gVisor` (o `gvx` en `gvx`)

Es posible verificar ambos escenarios (`rungvx` dentro de `runsc` en `linux/amd64`, o `rungvx` dentro de `rungvx` en `linux/amd64` y `linux/arm64`) mediante los siguientes comandos:

```sh
# Dentro de un contenedor gVisor (runsc) externo o un contenedor rungvx externo:
mkdir -p ~/.gvx
rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done

# Verificar que el daemon de Docker interno utiliza overlayfs nativo (no vfs)
docker info --format 'Storage Driver: {{.Driver}}'
# Salida: Storage Driver: overlayfs

# Ejecutar una compilación multicapa y poner en marcha un contenedor anidado
mkdir -p /tmp/nested-test && cd /tmp/nested-test
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN adduser -D -u 1001 appuser && mkdir -p /app && chown appuser:appuser /app
USER appuser
WORKDIR /app
RUN echo "nested-build-ok" > status.txt
CMD ["cat", "/app/status.txt"]
EOF

docker build -t nested-test:latest .
docker run --rm nested-test:latest
# Salida: nested-build-ok

kill -INT $DIND_PID
```

---

## Lecturas adicionales en esta serie

1. **[gvx: Ejecución de contenedores Linux, Docker y Kubernetes en un único proceso sin privilegios](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Descripción general de `gvx` en Windows (`whpx`, `systrap`), macOS (`hvf`) y Linux (`systrap`).
2. **[Ejecución de Docker, docker build y docker compose sin root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: Cómo `gvx` ejecuta `docker:dind` cuando `root`, `sudo`, `unshare(CLONE_NEWUSER)`, `mount(2)` y `/dev/fuse` están bloqueados.
3. **[Ejecución de Docker-in-Docker dentro de gVisor y sandboxes anidados con gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)** (esta publicación)
4. **[Entornos Docker rápidos y aislados para rollouts de aprendizaje por refuerzo de agentes de IA con gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Cómo utilizar `gvx` y snapshots copy-on-write `ext4lite` de un solo archivo para ejecutar cientos de entornos paralelos de `SWE-bench` y rollouts de aprendizaje por refuerzo con reinicios de 100 milisegundos.
