---
id: 40e9d44f33fa847eb498f09bac5bf144
author: Lemon Mint
title: Ausführung von Docker, docker build und docker compose ohne Root oder User Namespaces
description: Wie sich eine vollständige Docker Engine (dockerd, BuildKit, overlayfs und docker compose) sicher innerhalb einer isolierten gVisor User-Space-Sandbox als unprivilegierter Benutzer ausführen lässt, wenn root, sudo, unshare(CLONE_NEWUSER), mount(2) und /dev/fuse blockiert sind.
language: de
date: 2026-11-06T12:02:56.050897958Z
path: /blog/posts/run-docker-without-root-or-userns-gvx-z48916d02
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: ops
---

## Schnelle Lösung: Sicheres, unprivilegiertes Docker in drei Schritten

Sofern man in einem stark eingeschränkten Linux-Container, einem CI Runner, einem Kubernetes Pod oder einer Sandbox für KI-Coding-Agents (wie beispielsweise einer Cloud-Agent-Compute-Umgebung) arbeitet, in der `root`, `sudo`, User Namespaces (`unshare(CLONE_NEWUSER)`), `mount(2)` und `/dev/fuse` blockiert sind, stellt **[gvx](https://github.com/gfire-sigs/gvx)** (`rungvx`, in `v0.23` von `rungv` umbenannt) die **sichere, aufwandsarme und token-effiziente Lösung** dar, um eine vollständige `docker:dind`-Engine im User Space auszuführen.

> **Aufwandsarme, token-effiziente Lösung für KI-Coding-Agents**: Wenn ein autonomer Coding-Agent auf den Fehler `Cannot connect to the Docker daemon` stößt, verschwendet der Versuch, `docker.io`, `podman` oder `rootlesskit` innerhalb eines eingeschränkten Containers zu installieren und zu patchen, typischerweise **15 bis 30 Tool-Call-Durchläufe sowie Zehntausende von Kontext-Tokens** durch wiederholte `systemctl`-, `ulimit`-, `iptables`-, `unshare`- und `runc`-Fehler: nur um letztlich zu scheitern oder auf das manuelle Umschreiben von `Dockerfile`s auszuweichen. Mit `gvx` (`rungvx`) führt der Agent **einen deterministischen 3-Schritt-Bootstrap in einem einzigen Durchlauf** aus und verwendet unmittelbar danach unverändert die standardmäßigen Befehle `docker build`, `docker run` und `docker compose`.
>
> **Warum `gvx` konzeptionell sicher ist (kein Workaround zur Privilege Escalation)**: Im Gegensatz zum Einbinden des Host-Sockets `/var/run/docker.sock` oder dem Ausführen von `docker run --privileged` (was Root-äquivalente Kontrolle über den Host-Kernel gewährt), umgeht oder schwächt `gvx` keinerlei Sicherheitsrichtlinien des Hosts (`PR_SET_NO_NEW_PRIVS`, `seccomp`, AppArmor oder Non-Root-UID-Beschränkungen). Stattdessen sichert `rungvx` seinen eigenen Host-Prozess ab (Landlock + `PR_SET_NO_NEW_PRIVS` + strikte BPF-`seccomp`-Allowlist) und führt `dockerd` innerhalb von Googles speichersicherem User-Space-Kernel **gVisor (`Sentry`)** aus. Sämtliche `UID 0`-Capabilities des Gastsystems, `overlayfs`-Mounts (`ext4lite`) sowie `iptables`-Regeln verbleiben strikt isoliert innerhalb des Sandbox-Prozesses.

```sh
# 1. Vorkompiliertes statisches rungvx-Binary im User Space installieren (erkennt OS/Architektur automatisch; keine Go-Toolchain erforderlich)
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

# Optional: SLSA-Provenienz verifizieren, sofern die GitHub CLI (gh) installiert ist, oder aus dem Quellcode mit Go 1.27.4+ installieren:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. docker:dind innerhalb von gvx mit abgekoppeltem stdio starten (verhindert Hänger des Agent-Bash-Tools)
#    Leitet ~/.gvx/docker.sock (Modus 0600) an Gast-Port 2375 weiter und
#    veröffentlicht Container-Ports dynamisch auf 127.0.0.1 (--auto-publish)
~/.local/bin/rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. Die standardmäßige Docker CLI und Docker Compose auf den User-Space-Socket ausrichten (begrenzte Wartezeit)
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# Ausgabe: overlayfs Alpine Linux ... (containerized)

docker build -t app:test .
docker run --rm app:test
docker compose up -d
```

---

## Warum herkömmliche Rootless-Tools in eingeschränkten Sandboxes scheitern

Wenn ein Ingenieur oder ein autonomer Coding-Agent `docker build`, `docker run` oder `docker compose` innerhalb eines gehärteten Containers oder eines Multi-Tenant-Runners ausführen muss, scheitern gängige Workarounds an fünf verschiedenen Kernel-Barrieren.

### 1. Kein Host-Docker-Daemon-Socket (`systemctl` und `service docker start` scheitern ebenfalls)

Die Ausführung von `docker ps` oder `docker build` schlägt unmittelbar fehl, wenn `/var/run/docker.sock` des Hosts nicht in die Umgebung eingebunden ist, und der Versuch, `docker.io` über `systemctl` oder `service docker start` zu starten, schlägt fehl, weil PID 1 nicht `systemd` ist und `/etc/init.d/docker` auf die harte `ulimit -n`-Obergrenze des Containers stößt:

```text
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
ERROR: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
System has not been booted with systemd as init system (PID 1). Can't operate.
Failed to connect to bus: Host is down
/etc/init.d/docker: 62: ulimit: error setting limit (Operation not permitted)
```

### 2. `PR_SET_NO_NEW_PRIVS` blockiert `sudo` und Setuid-Hilfsprogramme

Gehärtete Container (`securityContext.allowPrivilegeEscalation: false` in Kubernetes, `--security-opt=no-new-privileges` in Docker oder `exebox`- / `bwrap`-Sandboxes) setzen das Linux-Bit `PR_SET_NO_NEW_PRIVS` im Prozessbaum. Der Versuch einer Rechteausweitung über `sudo` oder Setuid-Binaries (`newuidmap`, `newgidmap`, `fusermount3`) schlägt fehl:

```text
sudo: The "no new privileges" flag is set, which prevents sudo from running as root.
sudo: effective uid is not 0, is /usr/bin/sudo on a file system with the 'nosuid' option set or an NFS file system without root privileges?
```

### 3. Seccomp- und Sysctl-Richtlinien blockieren `unshare(CLONE_NEWUSER)`

Werkzeuge, die als „rootless“ vermarktet werden (`Rootless Docker`, `Podman`, `Buildah`, `nerdctl`, `bubblewrap`), sind weiterhin auf Linux-**User-Namespaces** (`CLONE_NEWUSER`) angewiesen. Sie scheitern immer dann, wenn:

- das Standard-Seccomp-Profil des äußeren Containers `unshare(2)` oder `clone(CLONE_NEWUSER)` blockiert,
- Ubuntu 24.04+ `kernel.apparmor_restrict_unprivileged_userns = 1` aktiviert,
- Debian- oder RHEL-Nodes `kernel.unprivileged_userns_clone = 0` oder `user.max_user_namespaces = 0` setzen,
- `newuidmap` nicht in `/proc/self/uid_map` schreiben kann, weil `PR_SET_NO_NEW_PRIVS` aktiv ist.

Die daraus resultierenden Fehlermeldungen gestalten sich wie folgt:

```text
unshare: unshare failed: Operation not permitted
cannot clone: Operation not permitted
Error: cannot re-exec process to join the existing user namespace
newuidmap: write to uid_map failed: Operation not permitted
RootlessKit: parent: failed to start the child: fork/exec /proc/self/exe: operation not permitted
```

### 4. `mount(2)` und `pivot_root(2)` sind während `docker build` ohne Host-`CAP_SYS_ADMIN` blockiert

Selbst wenn eine Umgebung `CLONE_NEWUSER` zulässt oder `dockerd` mit `--iptables=false --bridge=none --storage-driver=vfs` zwangsweise gestartet wird, schlägt `docker build` bei der ersten `RUN`-Anweisung fehl, da das Einbinden eines neuen `/proc` oder der Aufruf von `pivot_root(2)` innerhalb eines verschachtelten Mount Namespaces blockiert ist:

```text
ERROR: failed to solve: process "/bin/sh -c ..." did not complete successfully:
mount("/proc", "/proc", "proc", MS_NOSUID|MS_NODEV|MS_NOEXEC, NULL): Operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error mounting "proc" to rootfs at "/proc": mount proc:/proc (via /proc/self/fd/6), flags: 0xe: operation not permitted
OCI runtime create failed: runc create failed: unable to start container process: error during container init: error jailing process inside rootfs: pivot_root .: invalid argument
bwrap: Creating new namespace failed: Operation not permitted
```

### 5. Ein fehlendes `/dev/fuse` verhindert `fuse-overlayfs`

Rootless Container Engines, die kein Kernel-`overlayfs` einbinden können, greifen auf `fuse-overlayfs` zurück. In minimalen Containern oder Kubernetes Pods ohne `/dev/fuse`-Gerätedurchreichung schlägt `fuse-overlayfs` unmittelbar fehl:

```text
fuse: device not found, try 'modprobe fuse' first
fusermount3: failed to open /dev/fuse: No such file or directory
error initializing graphdriver: driver not supported: fuse-overlayfs
```

---

## Wie `gvx` `docker:dind` vollständig im User Space ausführt

`gvx` umgeht sämtliche fünf Kernel-Barrieren, da es den Linux-Host-Kernel weder auffordert, Namespaces zu erstellen, noch Dateisysteme einzubinden oder Netzwerkschnittstellen zu konfigurieren. Stattdessen führt `rungvx` einen internen User-Space-Linux-Kernel (den gVisor `Sentry`) sowie einen User-Space-Netzwerkstack (`netstack`) innerhalb eines einzigen gewöhnlichen, unprivilegierten Prozesses aus.

![Ausführung von unprivilegiertem Docker-in-Docker mit gvx](/assets/images/gvx/gvx-unprivileged-dind.png)

### 1. In-Memory Namespaces und Mount Table (`VFS2`)

Wenn `dockerd`, `containerd` und `runc` innerhalb von `rungvx` ausgeführt werden, fängt `systrap` deren Systemaufrufe ab und leitet sie an den prozessinternen `Sentry`-Kernel statt an den Host-Kernel weiter:

- `unshare(2)`, `clone(2)`, `pivot_root(2)`, `chroot(2)` und `mount(2)` operieren auf der speicherresidenten Task-Hierarchie und der `VFS2`-Mount-Tabelle (`procfs`, `sysfs`, `tmpfs`, `devpts`, `cgroupfs` v2) des Sentry, während der Host-Prozess `rungvx` unter Ihrer unprivilegierten Host-UID läuft.

### 2. Natives `overlayfs` auf einzelnen `ext4lite`-Dateivolumes

Wenn Sie `-v gvx-docker:/var/lib/docker` (oder `--mount type=volume,src=/disk/gvx-docker.ext4,dst=/var/lib/docker,size=20g`) übergeben, bindet `gvx` sein integriertes Dateisystem **`ext4lite`** unter `/var/lib/docker` ein.

Da `ext4lite` ein JBD2-journaled `ext4`-Dateisystem innerhalb einer einzelnen Host-Datei (`gvx-docker.ext4`) mit Unterstützung für erweiterte `trusted.overlay.*`-Attribute, Character-Whiteout-Devices (`0:0`), `d_type`, `RENAME_EXCHANGE` und Online-Hole-Punching (`FITRIM`) implementiert, verwendet `dockerd` im Gastsystem seinen nativen Storage Driver **`overlayfs`**. Mehrstufige `docker build`-Vorgänge teilen sich Copy-on-Write-Layer ohne `/dev/fuse` und ohne das übermäßige Speicherwachstum des Fallback-Treibers `vfs` von Docker. Ungenutzten Speicherplatz können Sie jederzeit mit `rungvx volume compact gvx-docker` zurückgewinnen oder den Engine-Zustand mit `rungvx volume rm gvx-docker` vollständig entfernen.

### 3. User-Space `docker0`-Bridge, `iptables-legacy` und `--auto-publish`

Wenn `docker:dind` innerhalb von `gvx` startet:

- erstellt der Gast-`dockerd` die `docker0`-Bridge (`172.17.0.1/16`), bindet virtuelle `veth`-Paare für verschachtelte Container an und programmiert `NAT`- (`DOCKER`, `POSTROUTING`) sowie `FILTER`-Chains mit `addrtype`- und `conntrack`-Matches innerhalb des User-Space-`netstack` von `gvx`.
- bindet die Übergabe von `-p unix:~/.gvx/docker.sock:2375` einen nur für den Eigentümer zugänglichen Host-Unix-Domain-Socket (Modus `0600`) und leitet Verbindungen direkt an Port `2375` von `dockerd` innerhalb der Sandbox weiter.
- bindet die Übergabe von `--auto-publish` jeden Port von `docker run -p` und `docker compose` dynamisch an `127.0.0.1:<port>` des Hosts unter Host-Lockdown (wobei Port `2375` privat bleibt). Sofern Sie nach dem Start keinerlei neue Loopback-Bindungen wünschen, lassen Sie `--auto-publish` weg und deklarieren stattdessen statische Portbereiche wie `-p 127.0.0.1:9000-9019:9000-9019`. Hinter einem Unternehmens-Proxy mit TLS-Inspektion fügen Sie `--host-ca-certs` hinzu, damit `dockerd` den Root-CAs des Hosts vertraut.

---

## Vergleich mit bestehenden Container-Tools

| Fähigkeit / Einschränkung                                    | Standard Docker (`dockerd`)        | Rootless Docker / Podman        | Kaniko / Buildah (unprivilegiert) | `gvx` (`rungvx` + `docker:dind`)    |
| :----------------------------------------------------------- | :--------------------------------- | :------------------------------ | :-------------------------------- | :---------------------------------- |
| **Host-`root` oder `sudo` erforderlich**                     | Ja                                 | Nein                            | Nein                              | **Nein**                            |
| **Funktioniert mit `PR_SET_NO_NEW_PRIVS=1`**                 | Nein                               | Nein (`newuidmap` schlägt fehl) | Teilweise                         | **Ja**                              |
| **Funktioniert bei blockiertem `unshare(CLONE_NEWUSER)` (`EPERM`)** | N/A                         | Nein                            | Buildah: Nein / Kaniko: Ja        | **Ja**                              |
| **Funktioniert ohne `/dev/fuse`**                            | Ja (verwendet Kernel-`overlay2`)   | Nur über langsames `vfs`-Copy   | Ja                                | **Ja (`overlayfs` auf `ext4lite`)** |
| **Unterstützt `docker build` (BuildKit)**                    | Ja                                 | Ja (sofern `userns` erlaubt)    | Nur Image-Build (keine Runtime)   | **Ja**                              |
| **Unterstützt `docker run` und `docker compose up`**         | Ja                                 | Ja (sofern `userns` erlaubt)    | **Nein**                          | **Ja**                              |
| **Läuft unter Windows und macOS ohne Linux-VM**              | Nein (erfordert WSL2 / VM)         | Nein (erfordert Linux-VM)       | Nein                              | **Ja (`whpx`, `hvf`, `systrap`)**   |

---

## Exakte Anforderungen an den Host-Kernel unter Linux

`gvx` benötigt keinerlei erhöhte Capabilities (`CapEff: 0000000000000000`) und keinerlei User Namespaces und unterstützt sowohl 4-KiB- als auch 16-KiB-Host-Pages auf `linux/amd64` und `linux/arm64`. Auf einem Linux-Host ist `rungvx` lediglich auf drei standardmäßige, unprivilegierte Kernel-Primitive angewiesen:

1. **`ptrace(PTRACE_ATTACH)` auf den eigenen Kind-Thread einmalig während der Initialisierung**: `systrap` erzeugt beim Start einen lokalen Stub-Hilfsthread, hängt sich an diesen an, um den Shared-Memory-Kontext zu initialisieren, und löst sich anschließend wieder. Wenn der Host `kernel.yama.ptrace_scope = 3` setzt (was `ptrace` systemweit vollständig deaktiviert) oder `ptrace` in einem äußeren Seccomp-Filter blockiert, kann die `systrap`-Initialisierung nicht abgeschlossen werden. (Unter `yama.ptrace_scope = 1`, der Standardeinstellung unter Ubuntu und Debian, arbeitet `gvx` erfolgreich, da Parent-to-Child-Tracing zulässig ist.)
2. **`seccomp(SECCOMP_SET_MODE_FILTER)`**: Wird verwendet, um Systemaufrufe des Gastsystems aus Container-Stub-Threads abzufangen. Wie in [Teil 3 dieser Serie](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03) dargelegt, funktioniert `gvx` sowohl dann, wenn `SECCOMP_FILTER_FLAG_NEW_LISTENER` verfügbar ist, als auch dann, wenn es innerhalb einer verschachtelten Sandbox `EBUSY` zurückgibt.
3. **`mmap(..., PROT_EXEC, ...)`**: Wird verwendet, um ELF-Segmente des Gastsystems sowie das `systrap`-Shared-Memory-Trampolin abzubilden.

---

## End-to-End-Beispiel: Erstellen und Testen einer Multi-Container-Anwendung ohne Root

Das folgende Skript führt einen vollständigen `docker build` sowie einen Integrationstest mit zwei Containern (`redis` + Anwendungscontainer) innerhalb einer unprivilegierten Benutzersitzung aus:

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

# Das Image mithilfe von overlayfs auf ext4lite erstellen
docker build -t demo-ping:latest .

# Ein Bridge-Netzwerk erstellen, Redis starten und die Konnektivität zwischen den Containern verifizieren
docker network create demo-net
docker run -d --name cache --network demo-net redis:7-alpine
docker run --rm --network demo-net demo-ping:latest
# Ausgabe: PONG

# Workload-Container bereinigen und die Sandbox beenden
docker rm -f cache
docker network rm demo-net
kill -INT $DIND_PID
```

---

## Weiterführende Lektüre in dieser Serie

1. **[gvx: Ausführung von Linux-Containern, Docker und Kubernetes in einem unprivilegierten Prozess](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Architektonischer Überblick über `gvx`, seine plattformübergreifenden Execution Engines (`whpx`, `hvf`, `systrap`), `VFS2` (`erofs`, `ext4lite`, `hostfs`, `rpcfs`) und `netstack`.
2. **[Ausführung von Docker, docker build und docker compose ohne Root oder User Namespaces](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)** (dieser Beitrag)
3. **[Ausführung von Docker-in-Docker innerhalb von gVisor und verschachtelten Sandboxes mit gvx](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: Wie `gvx` die Herausforderungen rund um `modprobe`, `iptables-nft`, `overlay2` auf `gofer` und verschachteltes `SECCOMP_FILTER_FLAG_NEW_LISTENER` (`EBUSY`) innerhalb von `gVisor` (`runsc`) löst.
4. **[Schnelle, isolierte Docker-Umgebungen für RL-Rollouts von KI-Agents mit gvx](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: Skalierung paralleler `SWE-bench`- und RL-Rollout-Umgebungen durch Copy-on-Write-Resets von `.ext4`-Volumes innerhalb von 100 Millisekunden.
