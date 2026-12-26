---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: '重新思考 Git Monorepo：面向人类与 Coding Agents 的 CAS-Native 架构'
description: 如何基于标准 Git，利用无父节点的 trunk snapshots、隔离的 workspace references、内存中的 merge trees、层级化 OWNERS 以及 O(delta) 镜像同步，构建一个无 daemon 的 CAS-native monorepo。
language: zh
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

每一个不断发展的工程组织最终都必须在多个仓库与单一仓库之间做出抉择。最初从数十个小型仓库起步时，一切显得十分简便。每个库拥有各自的问题追踪器、各自的 CI pipeline，以及数秒内即可完成的 `git clone`。然而，一旦修改了核心网络包中的某个 struct，便不得不花费整个下午在六个下游仓库中提交版本升级的 pull requests，并按拓扑顺序等待 CI 队列清空。

若将所有代码迁入传统的 Git monorepo，则是以仓库体积换取跨仓库协作的便利。随着提交历史不断增长以及二进制资产在历史版本中持续累积，`git fetch` 会逐渐变慢。工作树（working tree）会膨胀至数 GB。不久之后，便会有人提议部署自定义的虚拟文件系统 daemon、专用的代码评审服务器，或是远程构建工作节点集群，仅为了使日常开发勉强维持在可接受的水平。

当自主 coding agents 加入团队时，这两种失效模式均会进一步恶化。Polyrepos 使 agent 无法感知跨项目的调用方，并迫使其在多个仓库之间切换凭据。传统 monorepos 则会在每次任务初始化时耗尽 agent 的容器磁盘与网络带宽，而并发 agents 在同一分支上的操作还会引发无休止的 rebase 竞争。

受 `google3` 架构的启发，我们仅借助标准的 Git plumbing 与通用对象存储，便构建了 single-trunk 原子变更、亚秒级 sparse onboarding、层级化 `OWNERS` 治理以及独立的开源镜像。

该设计既不需要自定义文件系统 daemon，也不需要第三方评审设备，因为其将 Git 视为一种 Merkle-tree Content-Addressable Store (CAS)。

## 缓慢 Git Monorepo 核心处的认知误区

当开发者抱怨 Git 无法扩展至大型 monorepo 时，其极少真正触及 Git 对象数据库的极限。在 `.git/objects` 内部，Git 存储着三种以其 SHA-1（或 SHA-256）内容哈希作为键的不可变原语：

1. **`blob`**：单个文件的原始字节内容。
2. **`tree`**：将文件名与权限映射至 `blob` 或子 `tree` 哈希的目录列表。
3. **`commit`**：一个微小的文本头部（通常为 200 至 300 字节），指向单个根 `tree` 哈希、零个或多个父 `commit` 哈希以及作者元数据。

若一个 monorepo 包含 50,000 个文件，而你仅编辑其中一个文件的单行内容，那么新的 commit 会直接复用其余 49,999 个文件完全相同的 `blob` 与 `tree` 哈希。

传统的 Git monorepo 之所以显得沉重，是因为惯例将三项相互冲突的职责全部重载到了单个引用 `refs/heads/main` 之上：

- 其承载着每个项目的**完整统一目录树**。
- 其拖曳着可追溯至项目第一天的**完整父链历史 commits**。
- 其位于 `refs/heads/*` 命名空间内，即 Git 服务器在每次执行 `git clone` 和 `git fetch` 时默认通告并协商的命名空间。

每当开发者或 CI runner 拉取 `refs/heads/main` 时，客户端与服务器都必须在数千个历史版本之间协商 commit 图的可达性。若某人在三年前不小心提交了一个 100 MB 的归档文件并于次日将其删除，该文件的 `blob` 仍然挂载于可从 `refs/heads/main` 到达的历史 `tree` 之上。

## 分离引用命名空间

在标准克隆期间，Git 的 wire protocol 仅通告 `refs/heads/*` 与 `refs/tags/*`。位于自定义命名空间（例如 `refs/trunk/*` 或 `refs/ws/*`）下的引用与前者存储在服务器完全相同的对象存储中，享有相同的 packfile delta 压缩优势，且支持显式拉取或推送，但对默认克隆造成的开销为零。

将这些职责拆分至同一仓库中的不同引用，即可消除该瓶颈：

```
refs/heads/main               仅包含 control plane（约 20 KB：规则、.gitconfig、同步配置、脚本）
refs/trunk/main               指向最新统一根树的无父节点 snapshot commit
refs/trunk/history            共享完全相同根树 SHA-1 的线性父链 commit 链
refs/ws/<actor>/<id>          面向每个开发者或 agent 的隔离 workspace snapshots (changelists)
refs/ws/cl/<change-id>/<tip>  不可变 patchsets：每次提交评审的变更的每一个 tip
refs/heads/land/<id>          临时合并队列触发器，在 landing 完成后立即删除
```

### 1. Control Plane (`refs/heads/main`)

默认分支不包含任何应用源代码。其仅追踪仓库运行规则（`AGENTS.md`、`README.md`）、包含工作流别名的共享 `.gitconfig`、Starlark 同步配置（`sync.star`）以及服务端合并脚本。克隆默认分支仅传输约 20 KB 数据，并在毫秒级内完成。

### 2. 无父节点的 Trunk Snapshot (`refs/trunk/main`)

`refs/trunk/main` 指向整个组织的完整统一源代码树（`//web/*`、`//net/*`、`//ipc/*`、`//storage/*`、`//crypto/*`、`//ai/*`、`//devtools/*`、`//corp/*`、`//third_party/*`、`//experimental/*`），但其 commit 对象在创建时**不附带 `-p` 父节点标志**。

由于 `refs/trunk/main` 没有父节点（`parents = []`），拉取该引用无需进行任何 commit 图协商。Git 服务器不会遍历历史记录；其仅发送单个头 commit 及其当前的目录 `tree` 对象。上个月的历史二进制文件或已删除文件从 `refs/trunk/main` 不可达，因此永不会被传输。

### 3. 线性审计历史 (`refs/trunk/history`)

在排查回归问题时，开发者仍然需要 `git blame` 与 `git log`。每次有变更 land 时，合并脚本都会创建两个指向**完全相同的根 `$NEW_TREE` SHA-1 哈希**的 commit 对象：

```bash
# 用于实现即时 depth-1 workspace 检出的无父节点 snapshot commit
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# 用于线性 git log 与 git blame 的父链 commit
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

同时维护 `refs/trunk/main` 与 `refs/trunk/history` 并不会使存储占用翻倍。由于两个 commits 引用了相同的 `$NEW_TREE` 哈希，Git 的 content-addressable store 会对 `tree` 与 `blob` 对象实现 100% 的去重。无父节点 snapshot 带来的额外存储成本仅为一个 250 字节的 commit 头部。

### 4. 隔离 Workspaces (`refs/ws/<actor>/<id>`)

进行中的工作分支被推送至 `refs/ws/<actor>/<id>`，而非 `refs/heads/*`。即便有上百个 coding agents 每分钟保存一次 checkpoints，也不会污染分支下拉列表，亦不会拖慢人类工程师的 `git fetch` 速度。

## 四步完成 Onboarding：Sparse 与 Blobless 检出的工作原理

借助该引用布局，新开发者或临时 coding-agent 容器无需安装自定义 CLI 或 FUSE 驱动。使用标准 Git 及仓库别名，仅需四个步骤即可完成 onboarding：

```bash
# 1. 在启用 blob filtering 与 sparse 模式的情况下克隆 20 KB 的 control plane
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. 加载仓库别名并挂载 refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. 声明当前任务所需的领域目录
git sparse-checkout set net/relay ipc/codec

# 4. 创建基于最新 trunk snapshot 的隔离 workspace
git ws-new alice/optimize-framing
```

每一步仅拉取自身所需的数据：

1. `git clone --filter=blob:none --sparse` 下载位于 `refs/heads/main` 的 20 KB control plane。
2. `git trunk-init` 配置 `+refs/trunk/*:refs/remotes/origin/trunk/*` 并执行一次 blobless 拉取。Git 仅下载 `refs/trunk/main` 的 `tree` 元数据（通常为数十 KB）以及**零个文件 blobs**。
3. `git sparse-checkout set net/relay ipc/codec` 指示 Git 的 cone-mode index 过滤器仅物化根目录及这两个子树。
4. `git ws-new` 切换至基于 `origin/trunk/main` 的新分支。此后 Git 仅按需请求位于 `net/relay` 与 `ipc/codec` 内的 `blob` 对象。monorepo 中其余 95% 的内容永不会被下载至磁盘。

### 未来展望：将 `refs/trunk/main` 挂载为 Virtual Filesystem (VFS)

结合 blobless 克隆的 sparse checkout 无需额外客户端工具即可满足日常工作流。由于 `refs/trunk/main` 本身已是 Content-Addressable Store 中的一棵纯 Merkle tree，该架构还为通过 Linux 上的 FUSE、macOS 上的 FileProvider 或 Windows 上的 ProjFS 实现可选的用户态 Virtual Filesystem (VFS) 提供了直接基础：

1. **即时全树挂载**：一个轻量级的本地挂载 daemon 读取 `refs/trunk/main` 的根 `tree` 对象，并在毫秒级内将整个 monorepo 目录层级投影至工作目录，从而免去执行 `git sparse-checkout set` 的需要。
2. **按需 Blob 加载（Blob Faulting）**：文件内容保持虚拟化状态，直至编译器、IDE 或 agent 发出 `open(2)` 或 `read(2)` 系统调用。随后该 daemon 从 CAS 端点拉取相应的 SHA-1 `blob` 并将其缓存至本地 NVMe 存储。
3. **面向 Workspaces 的写时复制 Overlay**：本地编辑写入轻量级的上层 overlay 层。执行 `git ws-save` 时仅对该 overlay 中的脏路径进行哈希计算，写入更新后的 `blob` 与 `tree` 对象，并将生成的 commit 推送至 `refs/ws/<actor>/<id>`，而无需扫描未修改的目录。

## 纯 Git 上的 Changelist 模型：服务端内存 Landing

在传统的 Git 工作流中，合并功能分支要么会创建一个双父节点的 merge commit，从而导致历史记录变为非线性；要么要求开发者手动进行 rebase 并与向 `main` 的并发推送发生竞争。

受 `google3` Changelist (CL) 模型的启发，我们架构中的每个 workspace 均代表相对于 trunk snapshot 的**单次原子变更**。在本地 `ws/alice/optimize-framing` 中工作时，开发者或 agent 可能会提交十个增量 commits（`wip`、`fix tests`、`lint`）。当变更准备就绪可以 land 时，服务器会将 workspace delta 折叠为单条线性的 trunk 修订版本，全程无需在 CI runner 上检出工作目录。

以下是 landing 脚本（`land.sh`）使用 Git 2.40+ plumbing 在内存中执行的方式：

```bash
# 1. 识别 workspace 分支所基于的根 snapshot commit
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. 无需检出工作树，在内存中计算合并后的根树
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

在第 2 步中：

- 无论 workspace 分支上产生了多少个本地 commits，该脚本仅比对三个 tree 哈希：原始基准 snapshot（`$BASE_TREE`）、当前 trunk snapshot（`$MAIN_TREE`）以及最终 workspace tree（`$WORK_TREE`）。
- 若在 Alice 编辑 `//net/relay` 期间 `refs/trunk/main` 在 `//web/blog` 上有所推进，`git merge-tree --write-tree` 会直接在 Git 对象存储内部于毫秒级内计算出合并后的根树 `$NEW_TREE`，而无需向 runner 的文件系统写入任何文件。
- 在下述策略检查全部通过后，单条附带 `--force-with-lease` 的 `git push --atomic` 命令会更新 `refs/trunk/main` 并向 `refs/trunk/history` 追加一个线性 commit，同时删除 landing 触发器 `refs/heads/land/<id>`。

## 强制执行架构边界：四层可见性与层级化 `OWNERS`

将代码整合至单个仓库只有在 commit 能够 land 之前机械化地强制执行领域边界时方才行之有效。在 `git merge-tree --write-tree` 生成 `$NEW_TREE` 之后（且在 `git push --atomic` 更新 trunk 之前），我们的策略引擎会针对 `git diff-tree "$MAIN_TREE" "$NEW_TREE"` 执行两项 O(delta) 复杂度的检查。

### 1. 四层领域可见性

根树被划分为四个可见性层级：

| 目录前缀                                                                               | 层级              | 允许的 Imports                                   | 禁止的 Imports                | `OWNERS` 门禁      |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :---------------------------- | :----------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production、`//third_party/*`             | `//corp/*`、`//experimental/*` | 强制执行           |
| `//third_party/*`                                                                      | External Vendor   | 自包含或 `//third_party/*`                       | 所有非 `third_party` 领域     | 强制执行           |
| `//corp/*`                                                                             | Internal Private  | Public Production、`//corp/*`、`//third_party/*` | `//experimental/*`            | 强制执行           |
| `//experimental/<actor>/*`                                                             | Sandbox           | 任何非 `corp` 包                                 | `//corp/*`                    | 豁免（自动批准）   |

若位于 `//web/*` 中的公开包试图引入来自 `//corp/*` 的内部包或来自 `//experimental/*` 的未毕业原型，landing 任务会在触及 `refs/trunk/main` 之前中止。

### 2. 无需 Gerrit 服务器的层级化 `OWNERS` 校验

校验器通过继承规则强制执行目录级别的 `OWNERS` 文件：

- 对于在 `$MAIN_TREE` 与 `$NEW_TREE` 之间修改的每一个路径，校验器从该文件所在目录逐级向上遍历至 `//OWNERS`。
- 任何 `OWNERS` 文件均可声明 `set noparent` 以阻断从父目录继承的审批权限，或声明 `per-file *.sql=@dba-team` 以按文件名 glob 限定审批范围。
- **防篡改不变量**：现有的 `OWNERS` 文件始终从 `$MAIN_TREE`（当前 trunk 树）中读取，而绝不从 `$NEW_TREE` 中读取。未经批准的作者无法在同一 workspace commit 中通过编辑 `OWNERS` 为自己授予权限。
- **Sandbox 豁免**：`//experimental/<actor>/*` 下的任何路径均可绕过 `OWNERS` 检查，以便工程师与 agents 使用 `git ws-exp <actor> <project>` 自由构建原型，并在日后通过 `git ws-graduate` 将该包毕业移入生产领域。

## 无摩擦代码评审：临时 PRs 与 Snapshot Diffs

由于 `refs/heads/main` 仅承载 control plane，且 `refs/trunk/main` 是一个无父节点的 commit，因此直接从 workspace 分支向 `main` 发起标准 GitHub Pull Request 会试图比较互不相关的历史记录。我们通过三种针对不同变更定制的评审工作流解决了这一问题：

1. **即时双点 Workspace Diffs（`git ws-save` + Edge Diff Router）**
   通过 `git ws-save` 推送 workspace 后，轻量级 edge worker 会将 `refs/ws/<actor>/<id>` 暴露出来。该 worker 将 `refs/trunk/main` 与 workspace 引用解析为其对应的 commit SHAs，并重定向至 GitHub 的双点对比视图（`/compare/<trunk-sha>..<ws-sha>`）。对于小型补丁或 agent 生成的变更，评审者可直接在 Web UI 中检视 diff 并点击 **Land**。
2. **临时 GitHub Pull Requests（`git ws-pr`）**
   如需在 GitHub 上进行逐行评审，`git ws-pr` 会将根 snapshot commit（`$(git rev-list --max-parents=0 HEAD)`）推送至 `refs/heads/base/<id>`，并将 workspace tip 推送至 `refs/heads/review/<id>`。随后，其会创建一个将 `review/<id>` 与 `base/<id>` 进行对比的 GitHub Pull Request。由于基准分支正是该 workspace 分叉出来的 snapshot，GitHub 的 **Files changed** 选项卡仅展示该 workspace 的 delta。当评审者点击 **Merge pull request** 时，webhook 会将头 commit 提升至 `refs/heads/land/<id>`，执行内存中的 landing pipeline，并自动删除 `refs/heads/base/<id>` 与 `refs/heads/review/<id>`。
3. **外部镜像 Pull Requests**
   开源贡献者完全无需学习 monorepo 工作流。其可照常 fork 独立的镜像仓库并向其提交 pull requests。

### 变更、Patchsets 与审批结转（Approval Carry-Over）

分支名称无法唯一标识一项变更。在 landing 之前，agent 可能会多次重命名其分支、amend 其 tip，或将其 rebase 至更新的 trunk。与 Gerrit 类似，该工作流通过在 tip commit 消息中添加 `Change-Id: I<40 hex>` trailer 来标识一项变更。当 tip 不存在该 trailer 时，`git ws-save`、`git ws-pr` 与 `git ws-land` 会自动添加该 trailer，否则予以保留，从而确保该 id 在经历 amends、rebases 与重命名后依然维持不变。已 land 的 trunk commit 会保留该 trailer 并记录其评审 pull request 的编号，因此 `git trunk-cl <number|Change-Id>` 能够在 `refs/trunk/history` 中找到该变更。

每次提交评审的 tip 均会成为一个 patchset。`git ws-pr` 会将其推送至位于评审分支旁的不可变引用 `refs/ws/cl/<change-id>/<tip>`。在执行 amend 或 `git ws-sync` 后再次运行 `git ws-pr`，会向同一个 pull request 添加一个新的 patchset。`git ws-ps` 会列出当前变更的所有 patchsets，而 `git ws-psdiff <a> <b>` 会输出任意两个 patchsets 之间的 interdiff，以便评审者仅阅读自上一轮以来的变更内容。

GitHub 将审批绑定至单个 commit，因此每次 rebase 通常都需要重新评审。当两个 patchsets 对各自的基准 snapshot 产生了相同的补丁时，landing pipeline 也会接受授予同一变更另一 patchset 的审批。其通过基于完整二进制 diff 计算的 `git patch-id --verbatim` 进行比对。一次无冲突地 rebase 至更新 trunk 上的操作无需再次评审即可 land，而任何内容修改（包括空白字符或文件模式的变更）均需要重新获取审批。

## O(delta) 双向同步与独立的生产分支

许多组织将各个包发布为独立的 GitHub 仓库，以便外部用户无需接触 monorepo 即可执行 `go get`、`cargo install` 或 fork 单个项目。某些项目（如静态博客或受发布门禁控制的 Web 应用）还会在 `main` 之外维护一个独立的 `production` 分支。

我们的 Starlark 同步引擎以与 commit 中变更文件数成正比（而非与 monorepo 总规模成正比）的 **O(delta)** 时间复杂度处理出站导出与入站贡献：

- **Blobless 索引拼接（Blobless Index Splicing）**：在将镜像仓库的子树拼接进或移出 monorepo 根树时，该引擎会设置 `GIT_NO_LAZY_FETCH=1`，并执行 `git update-index --index-info`，随后执行 `git write-tree --missing-ok`。未修改的子树与 blobs 继续以 SHA-1 引用，永不会被下载至 CI runner。
- **仅 Delta 的 Blob 预取（Delta-Only Blob Prefetching）**：在向独立镜像推送导出的 commit 之前，脚本会运行 `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"`，并通过 `git cat-file --batch` 仅预取已修改文件的新旧 blobs。此后 Git 即可计算出轻量的 delta pack，并在数秒内推送至镜像仓库。
- **Workflow 与发布分支保留**：在出站导出期间，同步器会保留每个独立仓库自身的 `.github/workflows/` 目录，以便公共 CI runners 在镜像仓库上执行项目测试。Starlark 配置中的每条工作流均指向显式分支（例如 `main`），从而为从独立 `production` 分支部署的仓库保留发布门禁。Monorepo 的 landings 会同步至镜像的 `main` 分支，而 `main` 上的自动化元数据或翻译 commits 会通过 webhook 同步回 `refs/trunk/main`。将 `main` 提升至 `production` 则继续作为一项显式的发布步骤。

## 结语

该架构将 Git 的对象存储视为 Content-Addressable Store，将 `refs/heads/main` 与 `refs/trunk/main` 及 `refs/trunk/history` 分离，利用 `Change-Id` 与不可变 patchsets 标识每一项变更，并借助 `git merge-tree --write-tree` 在内存中合并树对象。Onboarding 成本仅随任务所需目录的数量增长，而 landing 与镜像同步的成本仅随单次变更的规模增长，而非随整个仓库的规模增长。
