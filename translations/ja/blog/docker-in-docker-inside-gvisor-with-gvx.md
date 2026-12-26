---
id: 83fb2c108243a7df80db3a6e78290daf
author: Lemon Mint
title: gvxを用いてgVisorおよびネストされたsandbox内でDocker-in-Dockerを実行する方法
description: gVisor container内部でのdocker.ioのインストールやrunscのネストがmodprobe、iptables-nft、overlay2、cgroups、およびseccomp EBUSYにわたって失敗する理由、ならびにgvxが--privilegedなしで隔離されたuser-space kernel内にネストされたdocker:dindを安全に実行する仕組みを解説する。
language: ja
date: 2026-11-06T12:02:55.931762327Z
path: /blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 迅速な解決策: 非特権の`gVisor`（`runsc`）sandbox内で`docker:dind`を安全に実行する

クラウド上のAI agent計算環境（Google Agent Compute Engineのsandboxなど）、Kubernetesの`agent-sandbox`デプロイメント（`RuntimeClass: gvisor`）、および強化学習評価harnessは、特にhost kernelを保護する目的で、信頼できないworkloadを**gVisor（`runsc`）**container内に隔離している。デフォルトの非特権`runsc` container内部のworkloadが`apt-get`を介して`docker.io`または`docker-ce`をインストールし、`service docker start`や`dockerd`を起動して`docker build`を実行しようとすると、container内で`root`（`UID 0`）権限を有していたとしても失敗する。

**[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx`、`v0.23`において`rungv`から改称）を用いることにより、**外側の`RuntimeClass`の弱体化、host socketの公開、または`--privileged`権限の付与を行うことなく**、非特権の`gVisor`（`runsc`）container内部で`docker:dind`、`docker build`、および`docker compose`を直接かつ**安全に**実行することが可能である（あるいは`gvx`を`gvx`内部にネストすることもできる）。

> **AI agent向けの低負荷かつtoken効率の高い解決策**: gVisorを基盤とするクラウドagent環境において、`docker.io`のインストールを試み、`/etc/init.d/docker`の`ulimit`エラー、`iptables-nft`の障害、`iptables-legacy`のraw socket拒否、`overlay2`のmountエラー、および`docker build`における`runc` / `pivot_root`クラッシュを手動で回避しようとすると、通常は完全に失敗するまでに**20回以上のtool-callターンと数万token**を消費する。`gvx`（`rungvx`）は**低負荷かつtoken効率の高いdrop-in解決策**である。agentは単一のターン内で3つのcommandを実行するだけで動作可能なuser-space Docker daemonを起動し、プロジェクトファイルを一切変更せずに直ちに`docker build`および`docker compose`を実行することができる。
>
> **外側sandboxの隔離の維持と強化**: `runsc`内部で`rungvx`を実行しても、外側の`gVisor` sandboxによって強制されている制限は一つたりとも迂回されない。その代わりに、`gvx`は独自の`hostlockdown`（Landlock + `PR_SET_NO_NEW_PRIVS` + `seccomp`）、独自のin-memory `netstack`、および単一ファイルの`ext4lite` volumeを備えた第2のネストされたuser-space gVisor `Sentry` kernelを生成する。内側の`dockerd`および`runc` containerは二重にsandbox化される。すなわち、それらのsystem call、mount、およびraw packetは内側の`gvx` user-space kernelの外へ出ることはない。

```sh
# 1. gVisor内に事前ビルド済みの静的リンクrungvxバイナリをインストールする（Go toolchainは不要）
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
# 代替手法（Go 1.27.4以上がインストールされている場合）:
# CGO_ENABLED=0 GOBIN=~/.local/bin go install z.gfire.dev/gvx/cmd/rungvx@latest

# 2. stdioを切り離した状態でネストされたdocker:dindを起動する（agentのbash toolのハングを防止）
#    ヒント: 古い外側のrunscがネストされたLandlock/seccompスタッキングを拒否する場合は、-lockdown=falseを追加すること。
~/.local/bin/rungvx run \
  --backend=systrap \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false >/tmp/gvx-dind.log 2>&1 </dev/null &
DIND_PID=$!

# 3. 内側のgvx socketに対して標準的なDockerビルドおよびcontainerを実行する（有界待機）
export DOCKER_HOST="unix://$HOME/.gvx/docker.sock"
for i in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  kill -0 "$DIND_PID" 2>/dev/null || { cat /tmp/gvx-dind.log >&2; exit 1; }
  sleep 0.5
done
docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 出力: overlayfs Alpine Linux ... (containerized)

docker build -t nested-app:test .
docker run --rm nested-app:test
```

---

## `gVisor`（`runsc`）内でのDockerの直接インストールが失敗する5つの理由

利用者またはAIコーディングagentが標準的な`runsc` container内部で`apt-get install -y docker.io`（または`docker-ce`）を実行し、`dockerd`を起動しようとすると、以下の5つの連続的な技術的障壁に直面する。

### 1. init script（`systemctl` / `service docker start`の`ulimit`）およびkernel module（`modprobe`）の失敗

`apt-get install -y docker.io`（または`docker-ce`）を実行した後、`systemctl start docker`または`service docker start`を介してdaemonを起動しようとすると、PID 1が`systemd`ではなく、かつ`/etc/init.d/docker`が`ulimit -n`をsandboxのhard `RLIMIT_NOFILE`上限を超えて引き上げようとするため、直ちに失敗する。続いて`dockerd`を直接呼び出すと、初期化scriptは`/lib/modules/<release>`ディレクトリが存在しないgVisorの仮想kernelバージョン（`4.4.0`、あるいはより新しいgVisorリリースでは`4.19.0-gvisor`）に対して、`overlay`、`bridge`、`br_netfilter`、`ip_tables`、および`nf_nat`をロードするために`modprobe`を呼び出す。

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

### 2. `iptables-nft`（`nf_tables` netlink）、`iptables-legacy`のraw socket拒否、および`docker0` bridgeの失敗

Ubuntu 22.04、Ubuntu 24.04、およびDebian 11/12においては、`apt-get install docker.io`はデフォルトの`/usr/sbin/iptables` alternativeとして`iptables-nft`（`nf_tables` netlink subsystemに基づく）を選択する。さらに、利用者またはagentが`iptables-legacy`（`update-alternatives --set iptables /usr/sbin/iptables-legacy`）に切り替えたとしても、デフォルトの非特権gVisor sandbox（`--net-raw=false`）は`AF_INET, SOCK_RAW` socketを`EPERM`で拒否するため、`UID 0`として実行している場合であっても、`iptables-legacy`は`Permission denied (you must be root)`で失敗する。

```text
failed to start daemon: Error initializing network controller: error obtaining controller instance: failed to register "bridge" driver: failed to create NAT chain DOCKER: iptables failed: iptables --wait -t nat -N DOCKER: iptables v1.8.10 (nf_tables): Could not fetch rule set generation id: Invalid argument
iptables v1.8.10 (legacy): can't initialize iptables table `nat': Permission denied (you must be root)
Perhaps iptables or your kernel needs to be upgraded.
iptables v1.8.10 (legacy): can't initialize iptables table 'nat': Table does not exist (do you need to insmod?)
iptables: No chain/target/match by that name.
Unable to enable SKIP DNAT rule: (iptables failed: iptables --wait -t nat -I DOCKER -i docker0 -j RETURN: iptables: No chain/target/match by that name.)
Error initializing network controller: error obtaining controller instance: failed to create bridge "docker0": operation not permitted
```

### 3. `gofer` / `9p` rootfs上の`overlay2`の失敗と`vfs`によるdisk枯渇

外側の`runsc`管理者が`/var/lib/docker`に専用の`tmpfs`またはfilestore mountを明示的に事前構成していない限り、containerのrootfsはgVisorの`gofer`（`9p`/`lisafs`）またはネストされたoverlay mountによって支えられている。`/var/lib/docker`の上に`overlay2`をmountすることは失敗する。

```text
level=error msg="[graphdriver] prior storage driver overlay2 failed: driver not supported"
failed to mount overlay: invalid argument
Error starting daemon: error initializing graphdriver: driver not supported: overlay2
```

利用者またはagentが`dockerd --storage-driver=vfs`を起動してこのエラーを回避しようとすると、DockerはCopy-on-Writeによるlayer共有を完全に無効化する。`Dockerfile`内のすべての`RUN`命令がroot filesystem全体の完全な再帰的コピー（`dirCopy`）を実行し、10個のビルドステップにわたって500 MBのimageが5 GBの書き込みへと膨張し、最終的に`no space left on device`またはI/O timeoutによってsandboxが終了する。

### 4. `docker build`（BuildKit）およびネストされた`runc`の失敗（`pivot_root`、`/proc`、cgroups、およびDNS）

たとえ`dockerd --iptables=false --ip6tables=false --bridge=none --storage-driver=vfs`によって`dockerd`を強制的に起動したとしても、**`docker build -t app .`**または`docker run`を実行しようとすると、BuildKitまたは`runc`がビルドcontainerを生成した時点で直ちに失敗する。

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

### 5. ネストされた`runsc`が`SECCOMP_FILTER_FLAG_NEW_LISTENER`（`EBUSY`）で失敗する

利用者が`systrap` platformを用いて`runsc`内部で別の`runsc` instanceを実行しようとすると、初期化が直ちに中断される。

```text
creating subprocess: sysmsg: failed to initialize thread: failed to install seccomp notify rules: device or resource busy
```

Linux kernelおよびgVisor Sentryの双方は、task階層ごとに**最大1つの**`SECCOMP_FILTER_FLAG_NEW_LISTENER`（`SECCOMP_RET_USER_NOTIF`）listenerしか許可しない。外側のsandboxがすでにそのlistenerスロットを保持しているため、内側の`seccomp(2)`呼び出しは`EBUSY`（`device or resource busy`）を返す。

---

## `gvx`が`gVisor`内でのネストされた実行を解決する方法

`gvx`は自身のuser-space kernelおよびplatform layer内部でこれら5つの障壁すべてに対処しており、`rungvx`を外側の`gVisor`（`runsc`）container内部で実行すること、さらには別の`gvx` container内部で再帰的に実行すること（`gvx` in `gvx`）を可能にする。

![外側のgVisor内におけるネストされたgvxの実行](/assets/images/gvx/gvx-nested-seccomp-futex.png)

### 1. `EBUSY`から`_RUN_SYSCALL_LOOP` futex loopへの`systrap`自動フォールバック

Linuxの`systrap`において、各stub subprocessは2種類のthreadを実行する。

- **guest実行thread（`sysmsg`）**: `SECCOMP_RET_TRAP`（`SIGSYS`）およびバイナリパッチされた`jmp rel32` trampoline（`syshandler`）を介してguestのsystem callをトラップし、共有メモリおよび`SYS_FUTEX`を介してSentryとレジスタ状態を交換する。
- **stubの`syscallThread`（`syscall_thread.go`）**: Sentryの代理としてstub subprocess内でaddress-space系system call（`mmap`、`munmap`、`clone`）を実行する。

upstreamのgVisorにおいては、`syscallThread`は`stub_amd64.s`および`stub_arm64.s`で2つのウェイクアップモードをサポートしている。

1. **Seccomp User-Notify Loop（`_RUN_SECCOMP_LOOP = 6`、`t.seccompNotify != nil`の場合）**: `syscallThread.init()`の間に、`t.installSeccompNotify()`が`SECCOMP_RET_USER_NOTIF` listener（`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, stubSyscallRules)`）をインストールし、Sentryが`ioctl(SECCOMP_IOCTL_NOTIF_SEND)`および`ioctl(SECCOMP_IOCTL_NOTIF_RECV)`を介して要求をディスパッチできるようにする。
2. **Futex Syscall Loop（`_RUN_SYSCALL_LOOP = 5`、`t.seccompNotify == nil`の場合）**: `syscallThread`は`syscall_loop`（`stub_amd64.s` / `stub_arm64.s`）を実行し、共有の2ページの`syscallSentryMessage`（stub内では`PROT_READ`）および`syscallStubMessage`（stub内では`PROT_READ | PROT_WRITE`）領域上で`SYS_FUTEX`（`FUTEX_WAIT`）によりスリープする。

upstreamのgVisorは、`seccompNotifyIsSupported`が真であるときは常に無条件で`t.installSeccompNotify()`を呼び出し、`seccomp(SECCOMP_SET_MODE_FILTER, SECCOMP_FILTER_FLAG_NEW_LISTENER, ...)`が`EBUSY`を返すとstubの生成を中断する。

`gvx`（`pkg/sentry/platform/systrap/seccomp_notify_xplat.go`および`syscall_thread.go`）では、`syscallThread.init()`は`t.installSeccompNotifyIfFree()`を呼び出す。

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

外側の`gVisor`（`runsc`）または外側の`gvx` sandboxがすでにプロセスfilterチェーンの単一listenerスロットを保持しているために`installSeccompNotify()`が`unix.EBUSY`を返した場合、以下の動作が行われる。

- `installSeccompNotifyIfFree()`は`seccompNotifyBusy`（`atomic.Bool`）を設定し、プロセスごとに1回だけ警告をログ出力し、当該stubおよびそれ以降のすべてのstubについて`t.seccompNotify == nil`のままにする。
- `syscallThread.detach()`（`syscall_thread_amd64.go`および`syscall_thread_arm64.go`）において、`t.seccompNotify == nil`であることにより、`_RUN_SECCOMP_LOOP`（`6`）の代わりに`amd64`では`regs.Rbx = _RUN_SYSCALL_LOOP`（`5`）（`arm64`では`regs.Regs[9] = _RUN_SYSCALL_LOOP`）が設定される。
- `syscallThread.syscall()`（`syscall_thread.go`）において、内側のSentryは純粋に共有メモリおよび`SYS_FUTEX`を通じてstub syscallをディスパッチする。

```go
// pkg/sentry/platform/systrap/syscall_thread.go
// 新しいsyscall要求についてsyscall threadへ通知する。
atomic.AddUint32(&sentryMsg.state, 1)
futexWakeUint32(&sentryMsg.state)

// 応答を待機する。
futexWaitWake(&sentryMsg.state, atomic.LoadUint32(&sentryMsg.state))
```

guest thread上の`SECCOMP_RET_TRAP` filterは任意の深さでスタック可能であり、かつ`syscallThread`は第2のuser-notification listenerを要求することなく`_RUN_SYSCALL_LOOP`へフォールバックするため、`gvx`は`runsc`内部でクリーンに動作し、再帰的なネスト（`rungvx`内の`rungvx`）をサポートする。さらに、`gvx`の`systrap` platformは、固定マッピングの順序付け、ゼロフォルトコード、外側のパッチをクリアする`ARCH_SET_GS`、および外側のSentryのsealされたsyscallパッチテーブル（`0x60000`–`0x65000`、`munmap`/`mseal`時の`EPERM`を回避）を迂回したunmapといった、外側の`runsc`特有の挙動にも適応している。

> **ネストされたplatformに関する注記（`docs/cli.md`）**: 最小構成のcontainer image内部では常に静的リンクされた`rungvx`バイナリ（`CGO_ENABLED=0`）を使用すること。`rungvx`-in-`rungvx`は`linux/amd64`および`linux/arm64`の双方で動作する（macOSの`hvf` host上でも動作するが、より低速である）。upstreamのDocker `runsc`（`--platform=kvm`および`--platform=systrap`）内部では、`linux/amd64`のネスト実行が成功する（外側の`runsc`ビルドが内側のLandlock/seccompスタッキングを拒否する場合は`-lockdown=false`を渡すこと。外側の`runsc`による隔離は完全に強制されたまま維持される）。`linux/arm64`においては、upstreamの`runsc`が現在signal frameから`fpsimd_context`を省略しているため、内側のstubが終了コード`137`で終了する。

### 2. 単一ファイル`ext4lite` volume上のネイティブ`overlayfs`

外側のgVisor containerの`gofer`（`9p`/`lisafs`）root filesystemの上に`overlayfs`をmountすることを回避するため、`-v gvx-docker:/var/lib/docker`は単一の通常ファイル（`gvx-docker.ext4`）に格納された`gvx`内部の**`ext4lite`** filesystemによって`/var/lib/docker`をバックエンド化する。

外側の`runsc`から見れば、`gvx-docker.ext4`は`pread64(2)`および`pwrite64(2)`を介してアクセスされる単なる1つの通常ファイルにすぎない。`gvx`の内部では、`ext4lite`は`trusted.overlay.*`および`security.capability`拡張属性、character deviceのwhiteout node（`0:0`）、`d_type`ディレクトリエントリ、ならびに`RENAME_EXCHANGE`を備えたJBD2ジャーナリング対応の`ext4` filesystemを提供し、内側の`dockerd`がそのネイティブ`overlayfs` storage driverを使用できるようにする。

### 3. `docker0`および`iptables-legacy`を備えた自己完結型`netstack`

`gvx`内部では、`dockerd`は外側の`runsc` containerのnetwork interfaceやnetfilterテーブルとは一切やり取りを行わない。その代わりに、以下の構成がとられる。

- `dockerd`は`gvx`自身のuser-space `netstack`内部に`docker0` bridgeおよび`veth`ペアを作成する。
- すべての`iptables-legacy`ルール（`-t nat -N DOCKER`、`MASQUERADE`、`conntrack`、`addrtype`）は、`gvx`内部のnetfilter実装に対して実行される。
- ネストされた`runc` containerは、外側の`runsc`の`mount(2)` syscallを一切呼び出すことなく、`gvx`のin-memory `VFS2` mountテーブル内部にそれぞれの`/proc`、`/sys`、および`/sys/fs/cgroup`階層をmountする。

---

## `gVisor`内（または`gvx` in `gvx`）におけるネストされた`docker:dind`の検証

以下のcommandを用いて、双方のシナリオ（`linux/amd64`上の`runsc`内での`rungvx`、または`linux/amd64`および`linux/arm64`上の`rungvx`内での`rungvx`）を検証することができる。

```sh
# 外側のgVisor（runsc）container内、または外側のrungvx container内で実行する:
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

# 内側のDocker daemonがネイティブのoverlayfs（vfsではなく）を使用していることを検証する
docker info --format 'Storage Driver: {{.Driver}}'
# 出力: Storage Driver: overlayfs

# 複数layerのビルドを実行し、ネストされたcontainerを起動する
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
# 出力: nested-build-ok

kill -INT $DIND_PID
```

---

## 本シリーズの関連記事

1. **[gvx: 単一の非特権プロセスでLinux container、Docker、およびKubernetesを実行する](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**: Windows（`whpx`、`systrap`）、macOS（`hvf`）、およびLinux（`systrap`）にわたる`gvx`の概要。
2. **[root権限やuser namespaceなしでDocker、docker build、およびdocker composeを実行する](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `root`、`sudo`、`unshare(CLONE_NEWUSER)`、`mount(2)`、および`/dev/fuse`がブロックされている環境で`gvx`が`docker:dind`を実行する仕組み。
3. **[gvxを用いてgVisorおよびネストされたsandbox内でDocker-in-Dockerを実行する方法](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**（本記事）
4. **[gvxによるAI agent RL rollout向けの高速隔離Docker環境](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: `gvx`および単一ファイル`ext4lite` copy-on-writeスナップショットを用いて、100ミリ秒のリセットで数百の並列`SWE-bench`およびRL rollout環境を実行する方法。
