---
id: e62d78ef5850c982dbddc9d3ff9134ae
author: Lemon Mint
title: 'gvx: 単一の非特権プロセスにおけるLinuxコンテナ、Docker、およびKubernetesの実行'
description: gVisorのuser-spaceカーネル上に構築された、セキュリティ強化型のクロスプラットフォームcontainer runtimeであるgvx（rungvx CLIおよびGo SDK）の技術概要。Windows、macOS、Linux、およびAndroidにおいて、単一の非特権プロセス内でLinuxコンテナ、Docker-in-Docker、およびマルチノードHA Kubernetesを安全に実行する。
language: ja
date: 2026-11-06T12:02:56.008516536Z
path: /blog/posts/gvx-cross-platform-linux-containers-z48916d01
go_package: z.gfire.dev/gvx
go_repourl: https://github.com/gfire-sigs/gvx.git
category: lowlevel
---

## 序論: rootやホストdaemonを必要としないセキュリティ強化型コンテナ

開発マシン、CIランナー、あるいはマルチテナントのクラウドノード上でLinuxコンテナ、`docker build`、またはKubernetesを実行する場合、通常は望ましくないセキュリティ上のトレードオフを強いられる。

- **Linux**においては、標準のOCI runtime（`runc`、`crun`、`runsc`）が`root`権限、ホストの`/var/run/docker.sock`の露出、`--privileged`（`CAP_SYS_ADMIN`）、またはホストカーネルのattack surfaceを拡大するuser namespace（`unshare(CLONE_NEWUSER)`）のいずれかを要求する。
- **Windows**および**macOS**においては、container engine（`Docker Desktop`、`Podman Machine`、`Lima`、`OrbStack`）がWSL2、Hyper-V、または`Virtualization.framework`内で完全なLinux virtual machineカーネルを起動し、そのVM内で永続的なバックグラウンドdaemonを実行する。

**[gvx](https://github.com/gfire-sigs/gvx)**（`rungvx` CLIおよび`z.gfire.dev/gvx/pkg/gvx` Go SDK）は、**安全かつゼロ特権の代替手段**を提供する。Googleの**gVisor** user-space Linuxカーネル（`Sentry`）およびuser-spaceネットワークスタック（`netstack`）の上流追跡可能なforkとして構築され、週次の上流リリースに対する監査済みdiffを`< 5.0%`に抑えた`gvx`は、Windows、macOS、Linux、およびAndroid上の**単一の非特権かつ自己ロックされたホストプロセス**内で、無改変の`linux/amd64`および`linux/arm64` ELF64バイナリならびにOCIコンテナを直接実行する。

> **セキュリティ保証（三層Defense-in-Depth）**: `gvx`はホストOSのセキュリティ境界を一切弱体化させず、kernel driverをインストールせず、ホスト上での`root`、`sudo`、`--privileged`、または`CLONE_NEWUSER`を一切要求しない。ゲスト命令を1つでも実行する前に、`gvx`はWindowsのUntrusted/Restricted TokensおよびJob Objects、macOSのSeatbelt（`deny default`）、またはLinuxのLandlock + `PR_SET_NO_NEW_PRIVS` + BPF `seccomp`を用いて自身のホストプロセスをロックダウンする。すべてのゲストsystem call、仮想`UID 0`権限、mount（`VFS2`）、およびネットワークテーブル（`netstack`）は、メモリ安全なGo製`Sentry`カーネル内に厳格に閉じ込められる。

| Runtime                    | ホストOS                                                            |        Cold Start | メモリフットプリント | 管理者権限または`sudo`の要否 | バックグラウンドVM daemon | 直接OCIイメージ実行 |
| :------------------------- | :----------------------------------------------------------------- | ----------------: | ---------------: | :--------------------- | :------------------- | :------------------- |
| **`gvx` (`whpx` / `hvf`)** | Windows (`amd64`, `arm64`) & macOS (`arm64`)                       |    `~12 to 20 ms` |        `~30 MiB` | 不要                     | 不要                   | 対応                  |
| **`gvx` (`systrap`)**      | Linux (`amd64`, `arm64`), Android (`arm64`), Windows (opt-inのみ) |     `~2 to 50 ms` |        `~31 MiB` | 不要                     | 不要                   | 対応                  |
| **WSL2 / Docker Desktop**  | Windows & macOS                                                    |  `800 to 2500 ms` |      `> 512 MiB` | 要（初期セットアップ）    | 要                  | daemonが必要      |
| **QEMU (Full System)**     | Windows & macOS                                                    | `1500 to 4000 ms` |      `> 256 MiB` | 不要                     | 不要                   | Disk Imageが必要  |

WindowsまたはmacOS上でLinux VMカーネルが起動することはない。ホスト上でバックグラウンドdaemonが実行されることもない。ホストOS上で`root`、`sudo`、user namespace（`CLONE_NEWUSER`）、`mount(2)`、`TUN`/`TAP` driver、または`CAP_NET_ADMIN`権限は一切不要である。その非特権プロセス内で、`gvx`は**Docker-in-Docker（`docker:dind`）**、`docker build`、`docker compose`、および**マルチノードHigh-Availability Kubernetes（組み込み`etcd`および`Calico` CNIを備えた`k3s`）**を実行する。

---

## コンテナのライフサイクルと三層ホストロックダウン

すべての`gvx` sandboxは単一の非特権ホストプロセス内で実行され、必要なすべてのホストfile descriptorおよびsocketの事前オープン、`pkg/hostlockdown`を介したホストOSプロセスのロックダウン、およびプロセス内`Sentry`実行ループへの進入という3段階のライフサイクルを強制する。

![gvxコンテナライフサイクルとホスト自己ロックダウン](/assets/images/gvx/gvx-lifecycle-lockdown.png)

最初のゲスト命令へ制御を移譲する前に、`gvx`はキャッシュされた`.erofs`イメージレイヤーのdescriptor、`.ext4`ボリュームのfile descriptor、`/workspace`の`*os.Root` handle、制御/checkpoint用descriptor（`-S`、`-checkpoint-dir`）、およびホストネットワークsocketを事前にオープンし、続いて`hostlockdown.Apply()`を呼び出す。

1. **Windows NT (`lockdown_windows.go`, `broker_windows.go`, `netbroker_windows.go`)**: `SE_PRIVILEGE_REMOVED`を指定して`AdjustTokenPrivileges`を呼び出し、その場で権限を剥奪する。さらに、ロックされた`winMountBroker`および`winNetBroker`ヘルパースレッドを起動し、バックグラウンドsweeperを介して`NULL_SID`制限付きスレッドトークンをバインドし、**プライマリトークン自体をUntrusted integrity（`S-1-16-0`）に降格**させ、`JOB_OBJECT_LIMIT_ACTIVE_PROCESS = 1`および`JOB_OBJECT_UILIMIT_ALL`を備えた無名Job Objectにプロセスを割り当て、`SetProcessMitigationPolicy`を介して`DisallowWin32kSystemCalls = 1`を有効化する。
2. **macOS XNU (`lockdown_darwin.go`)**: `GOMAXPROCS`を固定し、`RLIMIT_NPROC = 0`を設定し、`(version 1)(deny default)`で始まるSeatbeltプロファイルを適用する。このプロファイルは、`process-fork`、`process-exec*`、非束縛の`file-*`オープン、および未承認のbindをブロックする（明示的なmountパス、ならびに`--auto-publish`または`--dynamic-ports`が有効な場合の`localhost:*`へのbindのみを許可する）。
3. **LinuxおよびAndroid (`landlock_linux.go`, `lockdown_linux.go`, `pkg/gvx/syscallfilter_linux.go`)**: 全スレッドにわたりmountされたホストパスにスコープされた**Landlock ruleset（ABI v1–v5）**を適用し、`PR_SET_NO_NEW_PRIVS`を設定し、`execve`、`execveat`、`clone`、`openat`、および`socket`に対する明示的な`EPERM`ルールを備えたSentry BPF `seccomp` allowlistを全スレッドにインストールする（`SECCOMP_FILTER_FLAG_TSYNC`）。（Androidでは、`pkg/hostlockdown`がZygoteの`seccomp`フィルタを検出し、LandlockをスキップしてUIDごとのSELinuxドメインに依拠する。）

---

## クロスプラットフォームsyscallインターセプトと4 KB paging（`pkg/sentry/platform`）

Linux ELF64バイナリは、`mmap(MAP_FIXED)`セグメントマッピングにおいて4 KB（`0x1000`）のメモリページ粒度を前提としている。しかし、Windowsの`VirtualAlloc`および`MapViewOfFile3`は64 KB（`0x10000`）アライメントを強制し、Apple Silicon macOS（`darwin/arm64`）、16 KB Linux `arm64`カーネル、およびAndroid 16は16 KB（`0x4000`）のホストページを使用する。さらに、各OSはLinux VMを起動せずにLinuxの`SYSCALL`（`amd64`）命令および`SVC #0`（`arm64`）命令をインターセプトするため、それぞれ異なる機構を必要とする。

`gvx`は、`pkg/sentry/platform.Context`を実装する実行バックエンド群（`--backend=auto|whpx|hvf|systrap`で選択し、`--platform linux/ARCH`でOCIイメージのアーキテクチャを選択）を通じて、これら双方の課題を解決する。

![gvxプラットフォームのsyscallインターセプトと4KB paging機構](/assets/images/gvx/gvx-platform-syscalls.png)

### 1. Windowsハードウェアエンジン: `platform/whpx`（`WinHvPlatform.dll`）

`windows/amd64`および`windows/arm64`において、`platform/whpx`（`hvf`と`platform/hvcommon`を共有）はゲストOSカーネルを起動することなく、`WHvCreatePartition`を介して軽量なhypervisor partitionを作成する。

- **64 KBから4 KBへのpagingデカプラー**: `whpx`は`WHvMapGpaRange`を通じて`pgalloc.MemoryFile`の各arenaをpartitionに一度だけ登録する。以降の`MapFile`および`Unmap`呼び出しはpartition内のゲストページテーブルのみを変更するため、Windowsの64 KB割り当て粒度にもかかわらず厳密な4 KB単位の`R/W/X`権限を強制する。
- **`CommPage`を介したゼロAPIレジスタ交換**:
  - `amd64`では、ゲストRing-3の`SYSCALL`がpartition内のRing-0 `MSR_LSTAR`スタブ（`stubgen_x86.go`）に入り、fast-path syscallのGPR（`RAX, RDI, RSI, RDX, R10, R8, R9, RIP, RSP`）を共有4 KB `CommPage`に退避して`HLT`を実行し、`WHvRunVirtualProcessor`を終了する。
  - `arm64`では、ゲストEL0の`SVC #0`がEL1ベクタ（`stubgen_a64.go`）に入り、`X0..X8, SP_EL0, ELR_EL1, PSTATE`を`CommPage`に退避し、未割り当てのGPA zeroからロードすることでメモリ終了を発生させSentryへ戻る。

### 2. macOSハードウェアエンジン: `platform/hvf`（`Hypervisor.framework`）

Apple Silicon（`darwin/arm64`。Intel Macは非対応）において、`platform/hvf`は`Hypervisor.framework`のvCPU（`hv_vm_create`、`hv_vcpu_run`）内でコンテナスレッドを実行する。

- **16 KB上の4 KB二段階MMU変換**: Stage-2（`hv_vm_map`）は1 GiBのmemory-fileチャンクを、`HV_MEMORY_READ | HV_MEMORY_WRITE | HV_MEMORY_EXEC`を指定した16 KBホストページ粒度でIntermediate Physical Address（IPA）空間に一度だけマップする。vCPU内では、EL1 `bluepill`スタブ（`bluepill_arm64.go`）が`TTBR0_EL1`において`TCR_EL1.TG0 = 0b00`（4 KB granule）を構成し、厳密な`R-X`または`RW-`（`UXN=1`）権限を持つ4 KB Stage-1ページテーブルエントリを配置する。ARM64 MMUはStage-1権限とStage-2権限の積集合を強制するため、ハードウェアは厳密な4 KB境界で権限faultをトラップする。
- **syscallトラップ**: ゲストEL0の`SVC #0`はEL1 `VBAR_EL1`にトラップし、レジスタを共有4 KB `CommPage`に退避して`HVC #0`を実行し、`hv_vcpu_run`からGo製Sentryスレッドへ復帰する。

### 3. Windows opt-inユーザーモードエンジン: `platform/systrap`（`winsystrap`）

ハードウェア仮想化が利用できない場合（ネストされたクラウドVM内など）、`winsystrap`は`windows/amd64`および`windows/arm64`上のユーザーモードで**信頼された**ゲストワークロードを実行する。WindowsはLinuxの`seccomp`に相当するカーネルsyscallトラップを提供しないため、`--backend=auto`はWHPが存在しない場合にfail-closedとなり、`--backend=systrap`または`-allow-unconfined-systrap`による明示的なopt-inが必要となる。

- **ハードウェア`CR3` / `TTBR0_EL1`分離**: ゲストスレッドは、Low-IntegrityトークンおよびJob Objectによって制限された、生成済みの1 KB実行ファイル（`stubimage_xplat.go`）から起動される分離されたスタブサブプロセス内で実行される。
- **インプレース・バイナリパッチおよび`winSysmsg` IPC**: `amd64`では、patcher（`patcher_amd64_xplat.go`）が2バイトの`syscall`命令（`0f 05`）をfast-path islandへの5バイトの`jmp rel32`ジャンプ（5バイトのウィンドウが利用できない場合は`CC 90`ブレークポイントトラップ）に置換する。`arm64`では、`svc #0`がislandスロットへの`B`分岐にパッチされる。islandはレジスタを共有`winSysmsg`ページに退避し、`WaitOnAddress`および`WakeByAddressSingle`を介してSentryと同期する一方、未パッチのトラップおよびpage faultはWindows Debug Object（`WaitForDebugEventEx`）で停止する。

### 4. LinuxおよびAndroidユーザーモードエンジン: `platform/systrap`

`linux/amd64`、`linux/arm64`（`subblock_xplat.go`を介した4 KiBおよび16 KiB双方のホストページ）、および`android/arm64`（`gvx-android.aar`内に`librungvx.so`としてパッケージ化）において、`systrap`は`SECCOMP_RET_TRAP`（`SIGSYS`）を介してゲストsyscallをトラップするゲストスレッド（`sysmsg`）を実行し、`syscall`箇所を`SYS_FUTEX`で同期される共有メモリtrampoline（`sysmsg`）にバイナリパッチする。その間、スタブの`syscallThread`（`syscall_thread.go`）は`SECCOMP_RET_USER_NOTIF`（`_RUN_SECCOMP_LOOP`）を介してアドレス空間操作（`mmap`、`munmap`、`clone`）を実行する。単一の`SECCOMP_FILTER_FLAG_NEW_LISTENER`スロットが`EBUSY`を返す外側の`gVisor`（`runsc`）または`rungvx` sandbox内で`gvx`が実行される場合、`gvx`は`syscallThread`を共有メモリfutexループ（`_RUN_SYSCALL_LOOP`）へ自動的に切り替える。詳細は[本シリーズの第3部](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)に述べられている。

---

## `gvx`がゲストLinux system callを仮想サブシステムおよびホストhandleへマッピングする仕組み

プラットフォームエンジンがゲストの`SYSCALL`（`amd64`）または`SVC #0`（`arm64`）命令をトラップし、4 KB共有ページ（`CommPage`、`sysmsg`、または`winSysmsg`）にゲストレジスタを書き込むと、制御はGo製`Sentry`タスクgoroutine（`pkg/sentry/kernel/task_syscall.go`）に戻る。`Task.doSyscall()`はLinux system callを下層のホストOSカーネルに転送するのではなく、元のレジスタ状態を保存し（`SyscallSaveOrig()`）、ゲスト内のBPF `seccomp`フィルタおよび`ptrace`停止を評価した上で、system call番号を`linux.AMD64`または`linux.ARM64`（`pkg/sentry/syscalls/linux/linux64.go`、約370個のLinux system callを網羅）を通じて4つの内部ドメインにディスパッチする。

![gvxがゲストLinux syscallをサブシステムおよびホストOSへマッピングする仕組み](/assets/images/gvx/gvx-syscall-mapping.png)

| Syscallドメイン                          | 代表的なゲストLinux syscall                                                                                         | 内部`gvx`サブシステム（`pkg/sentry`）                                                                                        | ホストOS境界での相互作用（`hostlockdown`後）                                                                                                                                         |
| :-------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Process, Namespace, Mount & Sync** | `clone`, `execve`, `unshare`, `setns`, `mount`, `umount2`, `pivot_root`, `setuid`, `capset`, `futex`, `epoll_wait`, `pipe2` | `kernel.Task`、仮想credentials、futexテーブル、およびインメモリ`VFS2`（`procfs`、`sysfs`、`cgroupfs` v2、`tmpfs`、`overlayfs`） | **ホストsyscallゼロ**（100%インメモリGo状態。ホストOSからは完全に不可視）                                                                                                       |
| **B. Virtual Memory (`MM`)**            | `mmap`, `munmap`, `mremap`, `mprotect`, `brk`, `madvise`, `memfd_create`                                                    | `mm.MemoryManager`（4 KB VMAツリー）および`pgalloc.MemoryFile`                                                                      | `WHvMapGpaRange`、`hv_vm_map` + `TTBR0_EL1`、またはスタブの`mmap`/`mprotect`を介した双方向4 KBページテーブル更新                                                                            |
| **C. File & Storage (`VFS2`)**          | `openat`, `pread64`, `pwrite64`, `getdents64`, `statx`, `renameat2`, `setxattr`, `mknod`, `inotify_add_watch`               | `vfs.VirtualFilesystem` mountテーブルルーター（`fsimpl/erofs`、`fsimpl/ext4lite`、`fsimpl/hostfs`、`fsimpl/rpcfs`）                | 1つの固定`.erofs` FDまたは1つの`.ext4` FDに対する双方向`pread`/`pwrite`、`*os.Root`上のスコープ付き相対探索、または`gvx-ctrl/2` RPC                                                            |
| **D. Networking & Netfilter**           | `socket`, `bind`, `listen`, `connect`, `sendmsg`, `recvmsg`, `netlink`, `setsockopt(IPT_SO_SET_REPLACE)`                    | User-space `pkg/tcpip`（`lo`、`eth0`、`docker0`、`veth`、`vxlan`、`wireguard`、`ipset`、`iptables-legacy`）                     | sandbox内通信は**ホストsyscallゼロ**。外部通信は`net.Dial`/`net.Listen`（`-net=nat`、オプションで`--nat-policy-file`および帯域幅制限）または1つのUDP socket（`-net=wg`）にマッピング |

ハンドラが`(rval, ctrl, err)`を返すと、`Task.doSyscallInvoke()`はあらゆるエラーを負のLinux `errno`（`-ExtractErrno(err, sysno)`）に変換し、共有レジスタページ（`amd64`では`RAX`、`arm64`では`X0`）に戻り値を書き戻し、ゲストの実行を再開する。

---

## ストレージ（`VFS2`）、デュアルトラックネットワーキング（`netstack`）、およびライブ制御

すべてのゲストファイル操作およびネットワーク操作は、`VFS2` filesystemおよび2つの`pkg/netbackend`トラックを通じてGo製`Sentry`内で処理される。

![gvx VFS2ストレージエンジンとデュアルトラックNetstack](/assets/images/gvx/gvx-storage-netstack.png)

| ストレージエンジン        | `gvx`におけるmountの役割                                                      | バックアップとなるホストリソース                  | 実行時のホスト`openat` / `NtCreateFile`呼び出し数 | Windows Defender (`WdFilter.sys`)のファイル単位スキャン |
| :-------------------- | :----------------------------------------------------------------------- | :------------------------------------- | -----------------------------------------------: | -----------------------------------------------: |
| **`fsimpl/erofs`**    | 読み取り専用OCIイメージ下部レイヤー                                         | レイヤーごとに単一の`<sha256>.erofs`ファイル |                                              `0` |                                              `0` |
| **`fsimpl/ext4lite`** | 名前付きボリューム（`-v name:/path`）、`-rootfs-volume`、`type=overlay`レイヤー | ボリュームごとに単一の`<name>.ext4`ファイル   |                                              `0` |                                              `0` |
| **`fsimpl/hostfs`**   | ホストbind mount（`-workspace`、`-v /host:/guest`、単一ファイルmount）   | 固定された`*os.Root`ホストhandle          |                     未キャッシュのopenごとに`O(depth)` |                          ホストファイルクローズごとに`1` |

### Docker、Kubernetes、およびパッケージマネージャにおいて`ext4lite`が重要である理由

数万個のコンテナファイルをWindows NTFSまたはmacOS APFS上に直接展開または書き込むと、アンチウイルスminifilterスキャン（`WdFilter.sys`）、大文字・小文字の区別に関する衝突、およびPOSIX拡張属性の欠落を引き起こす。

`pkg/sentry/fsimpl/ext4lite`は、事前にオープンされた単一のホストファイル（Windowsでは`%LOCALAPPDATA%\gvx\cache\volumes\<name>.ext4`、macOSでは`~/Library/Application Support/gvx/volumes/<name>.ext4`、LinuxおよびAndroidでは`$XDG_DATA_HOME/gvx/volumes/<name>.ext4` / `~/.local/share/gvx/volumes/<name>.ext4`。`-volume-dir`または`GVX_VOLUME_DIR`で上書き可能）内に純粋なGo製`ext4` filesystemを実装しており、以下の機能を備える。

- **4 KiBブロックおよび16 MiB動的ブロックグループ（`meta_bg`、最大64 TiB）**: sparse-file割り当ての停止なしに動的に拡張され（Linuxでは`fallocate`、macOSでは`fcntl(F_PREALLOCATE)`、Windowsでは`FileAllocationInfo`）、`size=`拡張上限および`ephemeral`スクラッチボリュームをサポートし、解放されたホールをオンラインで破棄（`FITRIM`）し、クリーンアンマウント時または`rungvx volume compact`を介して未使用の末尾グループをコンパクションする。
- **JBD2 ordered-modeジャーナル（inode 8）および共有ロック**: CRC-32チェックサムとrevokeブロックを備えたアトミックなトランザクションコミット、`fsckLite`リカバリ、`cgroup2`の`io.stat` / `/proc/diskstats`カウンタ、および永続的なroot filesystem（`-rootfs-volume`）と同様にcopy-on-writeボリュームブランチング（`--mount type=overlay,src=base,upper=branch,dst=/path`）を可能にする`LOCK_SH`読み取り専用ロックを提供する。
- **`overlayfs`上部レイヤーのサポート**: `trusted.overlay.*`および`security.capability`拡張属性、キャラクターデバイスwhiteout（`0:0`）、`d_type`ディレクトリエントリ報告、および`RENAME_EXCHANGE`を実装する。

### ライブ制御（`gvx-ctrl/2`）、Checkpoint/Restore、および拡張機能

近年の`gvx`リリースでは、ロックダウンに安全なライフサイクルツール群によって単一プロセスモデルが拡張されている。

- **ライブ制御（`gvx-ctrl/2`）**: ロックダウン前に`-S`/`--control-socket`（または`--name NAME --control`）をバインドすることで、ホストの閉じ込めを弱体化させることなく、`rungvx exec`、`cp`、`export`、`stats`、`top`、`dmesg`、`events`、`pause`/`unpause`、ライブ`update`（メモリ、CPU quota、PID、LAN分離、NAT帯域幅、tunables）、`port` / `port-forward`、`unix-forward`、`net-policy`、およびクライアント提供の`mount serve`（`fsimpl/rpcfs`）が利用可能になる。
- **ロックダウン安全なCheckpoint & Restore**: `-checkpoint-dir`および`-S`を事前にオープンしておくことで、`rungvx checkpoint`はゲストメモリ、タスク状態、mount、およびネットワークnamespaceの全体を4ファイルバンドル（`manifest.json`、`state.img`、`pages.meta`、`pages.img`）にスナップショットし、`rungvx restore`を介して新しいロックダウン済みプロセス内で再開できる。
- **Sandbox Extension SPI（`ext/`サブモジュール）**: コアとなる`rungvx`バイナリを純粋なGo（`CGO_ENABLED=0`）に保ちつつ、コンパイル時のopt-in拡張機能（`ext/cmd/rungvx`を`-tags ext_gpu`でビルドし、`gvx-gpu-renderer`を介して`-gpu=venus`および`-gpu=virgl`をサポートするヘッドレスmacOS GPUレンダリングなど）を可能にする。コンパイルされたビルドオプションおよび拡張機能を確認するには、`rungvx version -V`を実行する。
- **SDKストレージ、ネットワーキング、およびスリムリリースパッケージング（`v0.25`–`v0.27`）**: 外部`hostfs`メタデータディレクトリ（`WorkspaceMetaDir`、`Mount.MetaDir`）、opt-inの包含型ネイティブホストsymlink（`--mount ...,symlinks=contained`）、埋め込み側が提供するL3パケットリンク（`NetModeLink` / `Config.LinkConn`）、永続的な`.erofs.id`検証キャッシュを備えた共有`LayerCache`インスタンス、および不要メソッド除去を施したリリースビルド（`tools/slimlink`、アーカイブサイズを13%–14%削減）をサポートする。

---

## 実践的ワークロード: Docker Engine、Kubernetes（`k3s` + `Calico`）、およびGo SDK

### `rungvx`のインストール: SLSA認証済みビルド済みリリースまたは`go install`

`linux/amd64`、`linux/arm64`、`linux/arm64v8.2`、`darwin/arm64`、`windows/amd64`、`windows/arm64`、または`android/arm64`（`gvx-android.aar`）向けのビルド済み`rungvx`アーカイブを[GitHub Releases](https://github.com/gfire-sigs/gvx/releases)からダウンロードできる（それぞれがSigstore provenanceバンドルと`SHA256SUMS`を伴うSLSAリリースパイプラインでビルドされている）。あるいは、Go `1.27.4+`（`go install`）を使用してソースから直接インストールすることもできる。macOSまたはWindows上のグラフィカルインターフェースについては、コミュニティによって保守されている[GVX Desktop](https://github.com/ironpark/gvx-desktop)アプリを参照されたい。

> **CLI名称変更に関する注記**: スタンドアロンCLIバイナリおよびGoエントリポイントパッケージは、`v0.23`において`rungv`（`z.gfire.dev/gvx/cmd/rungv`）から`rungvx`（`z.gfire.dev/gvx/cmd/rungvx`）へ名称変更された。

```sh
# オプションA: 最新のビルド済みリリースをダウンロード（OS/アーキテクチャを自動検出。SHA-256を検証）
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
VERSION=$(curl -fsSL https://api.github.com/repos/gfire-sigs/gvx/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p')
ARCHIVE="rungvx-${VERSION}-${OS}-${ARCH}.tar.gz"
BASE="https://github.com/gfire-sigs/gvx/releases/download/${VERSION}"

curl -fsSLO "${BASE}/${ARCHIVE}" "${BASE}/SHA256SUMS"
grep " ${ARCHIVE}\$" SHA256SUMS | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -)
tar -xzf "${ARCHIVE}"
mv "rungvx-${VERSION}-${OS}-${ARCH}/rungvx" ./rungvx
chmod +x ./rungvx
[ "$OS" = "darwin" ] && xattr -d com.apple.quarantine ./rungvx 2>/dev/null || true

# オプション: GitHub CLI (gh) がインストールされている場合はSLSA provenanceを検証
if command -v gh >/dev/null 2>&1; then
  curl -fsSLO "${BASE}/rungvx-${VERSION}.sigstore.json"
  gh attestation verify "${ARCHIVE}" \
    --bundle "rungvx-${VERSION}.sigstore.json" \
    --repo gfire-sigs/gvx \
    --signer-workflow gfire-sigs/gvx/.github/workflows/release.yml \
    --source-ref "refs/tags/${VERSION}" --deny-self-hosted-runners
fi

# オプションB: Go 1.27.4+ を介して直接インストール (Linux / Windows / macOS)
CGO_ENABLED=0 go install z.gfire.dev/gvx/cmd/rungvx@latest
```

> macOS（`darwin/arm64`）では、ビルド済みリリースアーカイブはすでに`com.apple.security.hypervisor` entitlementで署名されている（`xattr -d com.apple.quarantine ./rungvx`によりブラウザの検疫属性が解除される）。macOS上で`go install`または`go build`を用いてローカルビルドする場合は、`curl -fsSLO https://raw.githubusercontent.com/gfire-sigs/gvx/main/entitlements.plist && codesign --sign - --entitlements entitlements.plist --force "$(go env GOPATH)/bin/rungvx"`でバイナリに署名されたい。

### 1. 非特権Docker Engine（`docker:dind`）の実行

[`docs/recipes/docker-engine.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/docker-engine.md)に従うことで、Windows、macOS、またはLinux上の`rungvx`内で無改変の`docker:dind`コンテナを実行し、ホストの`docker` CLIで制御できる。

```sh
# 1. 転送されるUnix socket用のホストディレクトリを作成
mkdir -p ~/.gvx

# 2. ext4liteボリュームを備えたgvx sandbox内でdocker:dindを起動
#    --auto-publish は `docker run -p` / Composeポートを127.0.0.1に自動バインドする
#    （あるいは --auto-publish を静的な `-p 127.0.0.1:9000-9019:9000-9019` に置き換える）
rungvx run \
  --auto-publish \
  -p unix:~/.gvx/docker.sock:2375 \
  -v gvx-docker:/var/lib/docker \
  -e DOCKER_TLS_CERTDIR= \
  docker:dind --tls=false
```

2つ目のターミナルで、ホストの`docker` CLIをsandbox socketに向ける（企業のTLS検査プロキシ配下で運用する場合は、`rungvx run`に`--host-ca-certs`を追加する）。

```sh
docker context create gvx --docker host=unix://$HOME/.gvx/docker.sock
docker context use gvx

docker info --format '{{.Driver}} {{.OperatingSystem}}'
# 出力: overlayfs Alpine Linux ... (containerized)

docker build -t myapp ./app
docker compose up -d
```

### 2. 非特権sandboxでのKubernetes（`k3s` + `Calico`）の実行

[`docs/recipes/kubernetes.md`](https://github.com/gfire-sigs/gvx/blob/main/docs/recipes/kubernetes.md)に従い、`gvx`は`/dev/kmsg`、`cgroup` v2（`memory.max` OOM killer、`cpu.max`帯域幅スロットリング、`pids.max`、および`io.stat`）、`/proc/diskstats`、`wireguard`および`vxlan` netlinkデバイス、`ipset`、ならびに`iptables-legacy`（`addrtype`、`conntrack`、`statistic`、`recent`、`rpfilter`）を実装しているため、無改変の`rancher/k3s`イメージが単一の`rungvx`プロセス内で`Ready`状態に到達する。

```sh
mkdir -p ~/.gvx/k3s

rungvx run \
  -e IPTABLES_MODE=legacy \
  -p 127.0.0.1:6443:6443 \
  -p 127.0.0.1:30000-30019:30000-30019 \
  -v k3s:/var/lib/rancher \
  --mount type=bind,src=$HOME/.gvx/k3s,dst=/output \
  rancher/k3s:v1.31.4-k3s1 server \
  --disable=traefik,servicelb \
  --write-kubeconfig=/output/kubeconfig.yaml \
  --write-kubeconfig-mode=644
```

また、組み込み`etcd` high availabilityを用いてWireGuard経由（`flannel-backend=wireguard-native`または`wg0`メッシュ）で複数の`gvx`ノードを参加させることもでき、あるいは**Calico**（`FELIX_IPTABLESBACKEND=Legacy`を指定した`calico-vxlan.yaml`）を実行してKubernetes `NetworkPolicy`を完全にuser space内で強制することもできる。

### 3. `z.gfire.dev/gvx/pkg/gvx`を介したGoへのLinuxコンテナの組み込み

Goアプリケーションは、外部のコンテナdaemonなしでLinuxコンテナを直接組み込むことができる。

```go
package main

import (
	"context"
	"fmt"
	"os"

	"z.gfire.dev/gvx/pkg/gvx"
)

func main() {
	ctx := context.Background()
	sb, err := gvx.New(ctx, gvx.Config{
		Platform:      gvx.PlatformAuto,
		NetworkMode:   gvx.NetModeNAT,
		OCIImage:      "alpine/git:latest",
		WorkspacePath: "./repo",
		Argv:          []string{"sh", "-c", "git init /workspace && git -C /workspace status"},
		Stdout:        os.Stdout,
		Stderr:        os.Stderr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init sandbox: %v\n", err)
		os.Exit(1)
	}
	defer sb.Close()

	exitCode, err := sb.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run sandbox: %v\n", err)
		os.Exit(1)
	}
	os.Exit(exitCode)
}
```

---

## 本シリーズの関連文献

1. **[gvx: 単一の非特権プロセスにおけるLinuxコンテナ、Docker、およびKubernetesの実行](/blog/posts/gvx-cross-platform-linux-containers-z48916d01)**（本記事）
2. **[rootおよびuser namespaceなしでDocker、docker build、およびdocker composeを実行する](/blog/posts/run-docker-without-root-or-userns-gvx-z48916d02)**: `sudo`、`unshare(CLONE_NEWUSER)`、`mount(2)`、および`/dev/fuse`がブロックされたロックダウン済みsandbox内で`docker:dind`をブートストラップする方法。
3. **[gvxを用いたgVisorおよびネストされたsandbox内でのDocker-in-Dockerの実行](/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03)**: 5つのカーネル障壁にわたり`gVisor`内で`apt-get install docker.io`およびネストされた`runsc`が失敗する理由と、`gvx`が共有メモリfutexループを用いてネストされた`docker:dind`を実行する仕組み。
4. **[gvxを用いたAIエージェントRLロールアウトのための高速かつ分離されたDocker環境](/blog/posts/fast-docker-environments-for-agent-rl-rollouts-z48916d04)**: 数百個の並列な非特権`docker:dind`インスタンスと100ミリ秒のcopy-on-write `.ext4`ボリュームリセットによって`SWE-bench`およびエージェント強化学習ロールアウトをスケールさせる手法。
