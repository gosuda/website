---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Ejecución de Docker, docker build y docker compose sin root ni user namespaces
description: Cómo ejecutar de manera segura un Docker Engine completo (dockerd, BuildKit, overlayfs y docker compose) dentro de un sandbox aislado de espacio de usuario gVisor como usuario sin privilegios cuando root, sudo, unshare(CLONE_NEWUSER), mount(2) y /dev/fuse están bloqueados.
language: es
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Solución rápida: Docker sin privilegios y seguro en tres pasos

Si usted trabaja dentro de un contenedor Linux restringido, un CI runner, un Kubernetes Pod o un sandbox para AI coding agents (como un entorno de cómputo de agente en la nube) donde `root`, `sudo`, los user namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` y `/dev/fuse` están bloqueados, **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, renombrado desde `rungv` en `v0.23`) constituye la **solución segura, de bajo esfuerzo y eficiente en tokens** para ejecutar un motor `docker:dind` completo en el espacio de usuario.

> **Solución de bajo esfuerzo y eficiente en tokens para AI coding agents**: Cuando un agente autónomo de programación encuentra el error `Cannot connect to the Docker daemon`, intentar instalar y parchear `docker.io`, `podman` o `rootlesskit` dentro de un contenedor restringido suele desperdiciar **de 15 a 30 turnos de llamadas a herramientas y decenas de miles de tokens de contexto** iterando a través de errores de `systemctl`, `ulimit`, `iptables`, `unshare` y `runc`, únicamente para fracasar o recurrir a la reescritura manual de archivos `Dockerfile`. Con `gvx` (`rungvx`), el agente ejecuta **un único arranque determinista de tres pasos en un solo turno** y ejecuta de inmediato los comandos estándar `docker build`, `docker run` y `docker compose` sin modificaciones.
>
> **Por qué `gvx` es seguro por diseño (no una evasión de escalada de privilegios)**: A diferencia de montar `/var/run/docker.sock` del host o ejecutar `docker run --privileged` (lo cual otorga un control equivalente a root sobre el kernel del host), `gvx` no elude ni debilita ninguna política de seguridad del host (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor o límites de UID no root). En su lugar, `rungvx` restringe su propio proceso en el host (Landlock + `PR_SET_NO_NEW_PRIVS` + una lista de permitidos estricta de BPF `seccomp`) y ejecuta `dockerd` dentro del kernel de espacio de usuario con seguridad de memoria **gVisor (`Sentry`)** de Google. Todas las capacidades `UID 0` del guest, los montajes `overlayfs` (`ext4lite`) y las reglas de `iptables` permanecen estrictamente aislados dentro del proceso del sandbox.

```sh
# 1. Instalar el binario estático precompilado rungvx en espacio de usuario (detecta automáticamente SO/arquitectura; no requiere la toolchain de Go)
mkdir -p ~/.local/bin ~/.gvx
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

TMP=$(mktemp -d)
curl -fsSL "${BASE}/${ARCHIVE}" -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMP}/SHA256SUMS"
(cd "${TMP}" && grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -))
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -m 0755 "${TMP}/rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ~/.local/bin/rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ~/.local/bin/rungvx 2>/dev/null || true
rm -rf "${TMP}"

# Opcional: verificar la procedencia SLSA si GitHub CLI (gh) está instalado, o instalar desde el código fuente con Go 1.27.4+:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. Iniciar docker:dind dentro de gvx con stdio desacoplado (evita bloqueos en la herramienta bash del agente)
#    Reenvía ~/.gvx/docker.sock (modo 0600) al puerto 2375 del guest y
#    publica dinámicamente los puertos del contenedor en 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Apuntar el Docker CLI estándar y Docker Compose al socket en espacio de usuario (espera acotada)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Salida: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Por qué fallan las herramientas rootless estándar en sandboxes restringidos

Cuando un ingeniero o un agente autónomo de programación necesita ejecutar `docker build`, `docker run` o `docker compose` dentro de un contenedor endurecido o un runner multi-tenant, las soluciones alternativas estándar fallan en cinco barreras distintas del kernel.

### 1. Ausencia del socket del daemon Docker del host (`systemctl` y `service docker start` también fallan)

La ejecución de `docker ps` o `docker build` falla de inmediato cuando `/var/run/docker.sock` del host no está montado en el entorno, e intentar iniciar `docker.io` mediante `systemctl` o `service docker start` falla debido a que el PID 1 no es `systemd` y `/etc/init.d/docker` alcanza el límite estricto de `ulimit -n` del contenedor:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` bloquea `sudo` y los auxiliares setuid

Los contenedores endurecidos (`securityContext.allowPrivilegeEscalation: false` en Kubernetes, `--security-opt=no-new-privileges` en Docker o sandboxes `exebox` / `bwrap`) establecen el bit `PR_SET_NO_NEW_PRIVS` de Linux en el árbol de procesos. Intentar escalar privilegios mediante `sudo` o binarios setuid (`newuidmap`, `newgidmap`, `fusermount3`) fracasa:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Las políticas de seccomp y sysctl bloquean `unshare(CLONE_NEWUSER)`

Las herramientas comercializadas como "rootless" (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`) siguen dependiendo de los **user namespaces** de Linux (`CLONE_NEWUSER`). Fallan siempre que:

- El perfil seccomp predeterminado del contenedor externo bloquea `unshare(2)` o `clone(CLONE_NEWUSER)`.
- Ubuntu 24.04+ habilita `kernel.apparmor_restrict_unprivileged_userns = 1`.
- Los nodos Debian o RHEL establecen `kernel.unprivileged_userns_clone = 0` o `user.max_user_namespaces = 0`.
- `newuidmap` no puede escribir en `/proc/self/uid_map` porque `PR_SET_NO_NEW_PRIVS` está activo.

Los errores resultantes presentan el siguiente aspecto:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` y `pivot_root(2)` están bloqueados durante `docker build` sin `CAP_SYS_ADMIN` en el host

Incluso si un entorno permite `CLONE_NEWUSER` o se fuerza el inicio de `dockerd` con `--iptables=false --bridge=none --storage-driver=vfs`, la ejecución de `docker build` falla en la primera instrucción `RUN` porque montar un nuevo `/proc` o invocar `pivot_root(2)` dentro de un mount namespace anidado está bloqueado:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. La ausencia de `/dev/fuse` impide el funcionamiento de `fuse-overlayfs`

Los motores de contenedores rootless que no pueden montar `overlayfs` del kernel recurren a `fuse-overlayfs`. En contenedores mínimos o pods de Kubernetes sin passthrough del dispositivo `/dev/fuse`, `fuse-overlayfs` falla de inmediato:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Cómo `gvx` ejecuta `docker:dind` completamente en el espacio de usuario

`gvx` sortea las cinco barreras del kernel porque no solicita al kernel Linux del host que cree namespaces, monte sistemas de archivos o configure interfaces de red. En su lugar, `rungvx` ejecuta un kernel Linux interno de espacio de usuario (el `Sentry` de gVisor) y una pila de red de espacio de usuario (`netstack`) dentro de un único proceso ordinario sin privilegios.

![Ejecución de Docker-in-Docker sin privilegios con gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. Namespaces en memoria y tabla de montajes (`VFS2`)

Cuando `dockerd`, `containerd` y `runc` se ejecutan dentro de `rungvx`, `systrap` intercepta sus llamadas al sistema y las enruta hacia el kernel `Sentry` en proceso en lugar del kernel del host:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` y `mount(2)` operan sobre la jerarquía de tareas en memoria de Sentry y la tabla de montajes `VFS2` (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2), mientras que el proceso `rungvx` en el host se ejecuta bajo su UID no privilegiado del host.

### 2. `overlayfs` nativo sobre volúmenes `ext4lite` de un solo archivo

Al pasar `-v gvx-docker:/var/lib/docker` (o `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`), `gvx` monta su sistema de archivos integrado **`ext4lite`** en `/var/lib/docker`.

Dado que `ext4lite` implementa un sistema de archivos `ext4` con registro JBD2 dentro de un único archivo en el host (`gvx-docker.ext4`) con soporte para extended attributes `trusted.overlay.*`, dispositivos de caracteres whiteout (`0:0`), `d_type`, `RENAME_EXCHANGE` y hole punching en línea (`FITRIM`), `dockerd` emplea su controlador de almacenamiento nativo **`overlayfs`** dentro del guest. Las operaciones `docker build` de múltiples etapas comparten capas Copy-on-Write sin `/dev/fuse` y sin la explosión de espacio en disco del controlador alternativo `vfs` de Docker. Puede reclamar espacio no utilizado o borrar el estado del motor en cualquier momento mediante `rungvx volume compact gvx-docker` o `rungvx volume rm gvx-docker`.

### 3. Bridge `docker0` en espacio de usuario, `iptables-legacy` y `--auto-publish`

Cuando `docker:dind` se inicia dentro de `gvx`:

- El `dockerd` del guest crea el bridge `docker0` (`172.17.0.1/16`), conecta pares `veth` virtuales para los contenedores anidados y programa cadenas `NAT` (`DOCKER`, `POSTROUTING`) y `FILTER` con coincidencias `addrtype` y `conntrack` dentro del `netstack` en espacio de usuario de `gvx`.
- Al pasar `-p unix:~/.gvx/docker.sock:2375` se vincula un Unix domain socket en el host exclusivo del propietario (modo `0600`) y se reenvían las conexiones directamente al puerto `2375` de `dockerd` dentro del sandbox.
- Al pasar `--auto-publish` se vincula dinámicamente cada puerto de `docker run -p` y `docker compose` en `127.0.0.1:<port>` del host bajo las restricciones del host (manteniendo privado el puerto `2375`). Si prefiere cero vinculaciones loopback tras el arranque, omita `--auto-publish` y predeclare rangos de puertos estáticos tales como `-p 127.0.0.1:9000-9019:9000-9019`. Detrás de un proxy corporativo con inspección TLS, añada `--host-ca-certs` para que `dockerd` confíe en las CA raíz del host.

---

## Comparación con herramientas de contenedores existentes

| Capacidad / Restricción                                       | Docker estándar (`dockerd`)      | Rootless Docker / Podman      | Kaniko / Buildah (sin privilegios) | `gvx` (`rungvx` + `docker:dind`)       |
| :------------------------------------------------------------ | :------------------------------- | :---------------------------- | :--------------------------------- | :------------------------------------- |
| **Requiere `root` o `sudo` en el host**                       | Sí                               | No                            | No                                 | **No**                                 |
| **Funciona con `PR_SET_NO_NEW_PRIVS=1`**                      | No                               | No (`newuidmap` falla)        | Parcial                            | **Sí**                                 |
| **Funciona cuando `unshare(CLONE_NEWUSER)` está bloqueado (`EPERM`)** | N/A                      | No                            | Buildah: No / Kaniko: Sí           | **Sí**                                 |
| **Funciona sin `/dev/fuse`**                                  | Sí (usa `overlay2` del kernel)   | Solo mediante copia lenta `vfs` | Sí                               | **Sí (`overlayfs` en `ext4lite`)**     |
| **Soporta `docker build` (BuildKit)**                         | Sí                               | Sí (si `userns` está permitido) | Solo construcción de imagen (sin runtime) | **Sí**                        |
| **Soporta `docker run` y `docker compose up`**                | Sí                               | Sí (si `userns` está permitido) | **No**                           | **Sí**                                 |
| **Se ejecuta en Windows y macOS sin una VM Linux**            | No (requiere WSL2 / VM)          | No (requiere VM Linux)        | No                                 | **Sí (`whpx`, `hvf`, `systrap`)**      |

---

## Requisitos exactos del kernel del host en Linux

`gvx` requiere cero capacidades elevadas (`CapEff: 0000000000000000`) y cero user namespaces, y admite páginas de host tanto de 4 KiB como de 16 KiB en `linux/amd64` y `linux/arm64`. En un host Linux, `rungvx` depende únicamente de tres primitivas estándar del kernel sin privilegios:

1. **`ptrace(PTRACE_ATTACH)` en su propio hilo hijo una vez durante la inicialización**: `systrap` genera un hilo auxiliar stub local al iniciar, se adjunta a él para inicializar el contexto de memoria compartida y se desacopla. Si el host establece `kernel.yama.ptrace_scope = 3` (lo cual deshabilita todo `ptrace` en todo el sistema) o bloquea `ptrace` en un filtro seccomp externo, la inicialización de `systrap` no puede completarse. (Bajo `yama.ptrace_scope = 1`, el valor predeterminado en Ubuntu y Debian, `gvx` tiene éxito porque se permite la traza de padre a hijo.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Se utiliza para interceptar las llamadas al sistema del guest desde los hilos stub del contenedor. Como se expone en la [Parte 3 de esta serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03), `gvx` funciona tanto cuando `SECCOMP_FILTER_FLAG_NEW_LISTENER` está disponible como cuando devuelve `EBUSY` dentro de un sandbox anidado.
3. **`mmap(..., PROT_EXEC, ...)`**: Se emplea para mapear los segmentos ELF del guest y el trampolín de memoria compartida de `systrap`.

---

## Ejemplo completo: construcción y prueba de una aplicación multicontenedor sin root

El siguiente script ejecuta un `docker build` completo y una prueba de integración de dos contenedores (`redis` + contenedor de aplicación) dentro de una sesión de usuario sin privilegios:

```sh
mkdir -p ~/.gvx
rungvx run \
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

mkdir -p /tmp/demo-app && cd /tmp/demo-app
cat <<'EOF' > Dockerfile
FROM alpine:3.20
RUN apk add --no-cache redis
CMD ["redis-cli", "-h", "cache", "ping"]
EOF

# Construir la imagen utilizando overlayfs sobre ext4lite
docker build -t demo-ping:latest .

# Crear una red bridge, iniciar Redis y verificar la conectividad entre contenedores
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Salida: PONG

# Limpiar los contenedores de carga de trabajo y detener el sandbox
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Lecturas adicionales en esta serie

1. **[gvx: Running Linux Containers, Docker, and Kubernetes in One Unprivileged Process](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Visión general arquitectónica de `gvx`, sus motores de ejecución multiplataforma (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) y `netstack`.
2. **[Ejecución de Docker, docker build y docker compose sin root ni user namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (esta publicación)
3. **[Running Docker-in-Docker Inside gVisor and Nested Sandboxes with gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Cómo `gvx` resuelve `modprobe`, `iptables-nft`, `overlay2` en `gofer` y `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) anidado dentro de `gVisor` (`runsc`).
4. **[Fast Isolated Docker Environments for AI Agent RL Rollouts with gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Escalamiento paralelo de entornos `SWE-bench` y RL rollout con restablecimientos de volúmenes `.ext4` Copy-on-Write de 100 milisegundos.
