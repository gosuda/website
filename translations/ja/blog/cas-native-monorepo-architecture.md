---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Git Monorepoの再考: 人間とCoding AgentのためのCAS-Native Architecture'
description: parentless trunk snapshot、隔離されたworkspace reference、in-memory merge tree、階層的なOWNERS、およびO(delta) mirror synchronizationを用い、標準Git上でzero-daemonかつCAS-nativeなmonorepoを構築する方法。
language: ja
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

成長を続けるあらゆるエンジニアリング組織は、やがて多数のrepositoryか単一のrepositoryかの選択を迫られる。数十個の小規模なrepositoryから始めれば、当初は管理が容易に感じられる。各libraryは独自のissue trackerと独自のCI pipelineを持ち、`git clone`も数秒で完了する。しかし、中核的なnetworking packageのstructを一つ変更した途端、下流の6つのrepositoryにわたってversion-bumpのpull requestを作成し、topological orderに従ってCI queueが消化されるのを待つことに午後の大半を費やすことになる。

すべてを従来のGit monorepoへ移行すると、今度はrepository間の調整コストがrepositoryの規模の問題へと置き換わる。commit historyが深くなり、過去のrevisionにbinary assetが蓄積するにつれて、`git fetch`は低速化する。working treeはgigabyte単位に膨れ上がる。ほどなくして、日常的な開発を維持するためだけに、独自のvirtual filesystem daemonや専用のcode review server、あるいはremote build worker群を立ち上げようという提案が現れる。

自律的なcoding agentがチームに加わると、これら双方のfailure modeはさらに悪化する。polyrepoはagentからプロジェクト横断的なcallerを遮蔽し、複数のrepository間でcredentialを扱い分けることを強いる。一方で従来のmonorepoは、task初期化のたびにagentのcontainer diskとnetwork bandwidthを圧迫し、さらに並行稼働するagentが同一branchへ干渉することで、終わりのないrebase raceを引き起こす。

`google3` architectureに着想を得て、我々は標準のGit plumbingと汎用のobject storageのみを用い、single-trunkのatomic change、sub-secondのsparse onboarding、階層的な`OWNERS` governance、および独立したopen-source mirrorを構築した。

この設計は、GitをMerkle-tree型のContent-Addressable Store (CAS) として扱うため、独自のfilesystem daemonもサードパーティ製のreview applianceも必要としない。

## 低速なGit Monorepoの核心にある誤解

開発者がGitは大規模monorepoへscaleしないと不満を述べるとき、Gitのobject databaseの限界に突き当たっていることは稀である。`.git/objects`の内部において、GitはSHA-1（またはSHA-256）のcontent hashをキーとして、以下の3つのimmutable primitiveを格納している。

1. **`blob`**: 単一ファイルの生のbyte内容。
2. **`tree`**: file名およびpermissionを、`blob`または子`tree`のhashへ対応付けるdirectory一覧。
3. **`commit`**: 単一のroot `tree` hash、0個以上の親`commit` hash、およびauthor metadataを指し示す小規模なtext header（通常200から300 byte）。

monorepoが50,000個のfileを含み、そのうち1ファイルの1行のみを編集した場合、新しいcommitは残る49,999個のfileについて全く同一の`blob`および`tree` hashを再利用する。

従来のGit monorepoが重く感じられる理由は、慣習によって`refs/heads/main`という単一のreferenceに、互いに競合する3つの役割が過負荷に割り当てられているためである。

- すべてのプロジェクトの**統一されたdirectory tree全体**を保持する。
- 初日にまで遡る**親リンクで連結された過去のcommit連鎖全体**を引きずる。
- すべての`git clone`および`git fetch`において、Git serverが既定でadvertiseしnegotiateするnamespaceである`refs/heads/*`の内部に配置される。

開発者またはCI runnerが`refs/heads/main`をfetchするたびに、clientとserverは数千件に及ぶ過去のrevisionにわたってcommit graph reachabilityをnegotiateする。仮に3年前に誰かが誤って100 MBのarchiveをcommitし、翌日に削除したとしても、その`blob`は`refs/heads/main`から到達可能な過去の`tree`にぶら下がり続ける。

## Reference Namespaceの分離

Gitのwire protocolは、標準のclone時には`refs/heads/*`および`refs/tags/*`のみをadvertiseする。`refs/trunk/*`や`refs/ws/*`といったカスタムnamespace配下のreferenceは、server上の全く同一のobject storeに格納され、同一のpackfile delta compressionの恩恵を受け、明示的なfetchやpushが可能であるにもかかわらず、既定のcloneに対して一切のoverheadを課さない。

単一repository内でこれらの役割を別々のreferenceへ分割することで、このbottleneckは解消される。

```
refs/heads/main               Control planeのみ（約20 KB: rules、.gitconfig、sync config、scripts）
refs/trunk/main               最新の統一root treeを指すparentless snapshot commit
refs/trunk/history            完全に同一のroot tree SHA-1を共有する線形な親リンク付きcommit連鎖
refs/ws/<actor>/<id>          開発者またはagentごとに隔離されたworkspace snapshot（changelist）
refs/ws/cl/<change-id>/<tip>  Immutable patchset: reviewのために送信されたchangeの各tip
refs/heads/land/<id>          landing完了時に即座に削除される一時的なmerge-queue trigger
```

### 1. Control Plane (`refs/heads/main`)

既定のbranchにはapplicationのsource codeを含めない。このbranchが追跡するのは、repositoryの運用規則（`AGENTS.md`、`README.md`）、workflow aliasを定義した共有`.gitconfig`、Starlark synchronization config（`sync.star`）、およびserver-side merge scriptのみである。既定branchのcloneはおよそ20 KBを転送するのみで、millisecond単位で完了する。

### 2. Parentless Trunk Snapshot (`refs/trunk/main`)

`refs/trunk/main`は、組織全体の完全かつ統一されたsource tree（`//web/*`、`//net/*`、`//ipc/*`、`//storage/*`、`//crypto/*`、`//ai/*`、`//devtools/*`、`//corp/*`、`//third_party/*`、`//experimental/*`）を指すが、そのcommit objectは**`-p` parent flagを指定せずに**作成される。

`refs/trunk/main`は親を一つも持たない（`parents = []`）ため、これをfetchする際にcommit-graph negotiationは一切発生しない。Git serverは履歴を走査せず、単一のhead commitと現在のdirectory `tree` objectのみを送信する。先月の過去のbinaryや削除済みfileは`refs/trunk/main`から到達不能であるため、転送されることはない。

### 3. 線形な監査履歴 (`refs/trunk/history`)

regressionを調査する際、開発者には依然として`git blame`および`git log`が必要である。changeがlandするたびに、merge scriptは**完全に同一のroot `$NEW_TREE` SHA-1 hash**を指す2つのcommit objectを作成する。

```bash
# depth-1の即時workspace checkout用のparentless snapshot commit
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# 線形なgit logおよびgit blame用の親リンク付きcommit
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

`refs/trunk/main`と`refs/trunk/history`の双方を保持しても、storage使用量は2倍にはならない。両commitが同一の`$NEW_TREE` hashを参照しているため、Gitのcontent-addressable storeは`tree`および`blob` objectを100% deduplicateする。parentless snapshotの追加storageコストは、単一の250 byteのcommit headerのみである。

### 4. 隔離されたWorkspace (`refs/ws/<actor>/<id>`)

作業中のbranchは`refs/heads/*`ではなく`refs/ws/<actor>/<id>`へpushされる。100個のcoding agentが毎分checkpointを保存しても、branchのdropdownを汚染したり、人間エンジニアの`git fetch`を低速化させたりすることはない。

## 4ステップでのOnboarding: Sparse + Blobless Checkoutの動作

このreference layoutを用いれば、新しい開発者や一時的なcoding-agent containerは、独自のCLIやFUSE driverをインストールする必要がない。onboardingは、標準Gitとrepositoryのaliasを用いた4ステップで完了する。

```bash
# 1. blob filteringとsparse modeを有効にして20 KBのcontrol planeをcloneする
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. repositoryのaliasを読み込み、refs/trunk/*を関連付ける
git config include.path ../.gitconfig
git trunk-init

# 3. このtaskに必要なdomain directoryを宣言する
git sparse-checkout set net/relay ipc/codec

# 4. 最新のtrunk snapshotを起点とする隔離されたworkspaceを作成する
git ws-new alice/optimize-framing
```

各ステップは、必要なもののみをfetchする。

1. `git clone --filter=blob:none --sparse`は、`refs/heads/main`上の20 KBのcontrol planeをダウンロードする。
2. `git trunk-init`は`+refs/trunk/*:refs/remotes/origin/trunk/*`を設定し、blobless fetchを実行する。Gitは`refs/trunk/main`の`tree` metadata（通常は数十kilobyte）をダウンロードし、**file blobは一つもダウンロードしない**。
3. `git sparse-checkout set net/relay ipc/codec`は、Gitのcone-mode index filterに対し、root directoryとそれら2つのsubtreeのみを実体化するよう指示する。
4. `git ws-new`は、`origin/trunk/main`を起点とする新しいbranchへ切り替える。この時点でGitは、`net/relay`および`ipc/codec`内部の`blob` objectのみをオンデマンドで要求する。monorepoの残りの95%は、diskへダウンロードされることがない。

### 将来の展望: Virtual Filesystem (VFS) としての`refs/trunk/main`のマウント

blobless cloneとsparse checkoutの組み合わせにより、追加のclient toolingなしで日常のworkflowは完結する。さらに`refs/trunk/main`は既にContent-Addressable Store内の純粋なMerkle treeであるため、このarchitectureは、LinuxにおけるFUSE、macOSにおけるFileProvider、あるいはWindowsにおけるProjFSを介したオプションのuserspace Virtual Filesystem (VFS) に対する直接的な基盤も提供する。

1. **即時のFull-Tree Mount**: 軽量なlocal mount daemonが`refs/trunk/main`のroot `tree` objectを読み取り、monorepo全体のdirectory階層をmillisecond単位でworking directoryへ投影する。これにより`git sparse-checkout set`の実行が不要となる。
2. **オンデマンドのBlob Faulting**: compiler、IDE、またはagentが`open(2)`あるいは`read(2)` system callを発行するまで、file内容はvirtualなまま維持される。その後daemonがCAS endpointから対応するSHA-1 `blob`をfetchし、local NVMe storageへcacheする。
3. **Workspace向けCopy-on-Write Overlay**: ローカルでの編集は軽量な上位overlay layerへ書き込まれる。`git ws-save`を実行すると、そのoverlay内で変更されたpathのみがhash化され、更新された`blob`および`tree` objectが書き込まれて、未変更directoryを走査することなく結果のcommitが`refs/ws/<actor>/<id>`へpushされる。

## 純粋なGit上のChangelist Model: In-Memory Server-Side Landing

従来のGit workflowでは、feature branchをmergeすると履歴を非線形にする2親のmerge commitが作成されるか、あるいは開発者が手動でrebaseし、`main`への並行pushと競合（race）することを強いられる。

`google3`のChangelist (CL) modelに着想を得て、我々のarchitectureにおけるすべてのworkspaceは、trunk snapshotに対する**単一のatomic change**を表す。`ws/alice/optimize-framing`上でローカル作業を行っている間、開発者やagentは10個の増分commit（`wip`、`fix tests`、`lint`）を作成するかもしれない。changeがlandの準備を整えると、serverはCI runner上にworking directoryを一切checkoutすることなく、workspaceのdeltaを単一の線形なtrunk revisionへと集約する。

以下は、Git 2.40+ plumbingを用いてlanding script（`land.sh`）がmemory内でどのように実行されるかを示したものである。

```bash
# 1. workspaceが分岐元としたroot snapshot commitを特定する
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. working treeのcheckoutを行わず、memory内でmerge後のroot treeを計算する
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

ステップ2では以下の処理が行われる。

- workspace branch上でいくつのローカルcommitが作成されたかにかかわらず、scriptが比較するのは3つのtree hashのみである。すなわち、元のbase snapshot（`$BASE_TREE`）、現在のtrunk snapshot（`$MAIN_TREE`）、および最終的なworkspace tree（`$WORK_TREE`）である。
- Aliceが`//net/relay`を編集している間に`refs/trunk/main`が`//web/blog`で前進していた場合、`git merge-tree --write-tree`はrunnerのfilesystemへfileを一切書き込むことなく、Git object store内部で直接、統合されたroot tree `$NEW_TREE`をmillisecond単位で計算する。
- 後述のpolicy checkを通過した後、`--force-with-lease`を伴う1回の`git push --atomic`が`refs/trunk/main`を更新し、`refs/trunk/history`へ1つの線形commitを追加するとともに、landing triggerである`refs/heads/land/<id>`が削除される。

## Architecture境界の強制: 4階層Visibilityと階層的`OWNERS`

単一repositoryへのcode統合は、commitがlandする前にdomain間の境界が機械的に強制されて初めて機能する。`git merge-tree --write-tree`が`$NEW_TREE`を生成した直後（かつ`git push --atomic`がtrunkを更新する前）に、我々のpolicy engineは`git diff-tree "$MAIN_TREE" "$NEW_TREE"`に対して2つのO(delta)検査を実行する。

### 1. 4階層のDomain Visibility

root treeは4つのvisibility階層に分割される。

| Directory Prefix                                                                       | 階層              | 許可されるImport                                 | 禁止されるImport               | `OWNERS` Gate          |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :--------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | 強制                   |
| `//third_party/*`                                                                      | External Vendor   | 自己完結、または`//third_party/*`                | すべての非`third_party` domain | 強制                   |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | 強制                   |
| `//experimental/<actor>/*`                                                             | Sandbox           | すべての非`corp` package                         | `//corp/*`                     | 免除（自動承認）       |

`//web/*`内のpublic packageが、`//corp/*`の内部packageや`//experimental/*`の未卒業prototypeをimportしようとした場合、landing jobは`refs/trunk/main`へ触れる前に中断される。

### 2. Gerrit Serverを用いない階層的`OWNERS`検証

verifierは、継承規則を備えたdirectoryレベルの`OWNERS` fileを強制する。

- `$MAIN_TREE`と`$NEW_TREE`の間で変更されたすべてのpathについて、verifierはそのfileのdirectoryから`//OWNERS`まで上方へ走査する。
- 任意の`OWNERS` fileは、`set noparent`を宣言して親directoryからの継承承認を遮断することや、`per-file *.sql=@dba-team`によってfile名globごとに承認範囲を限定することができる。
- **改竄防止不変条件 (Anti-Tampering Invariant)**: 既存の`OWNERS` fileは常に`$NEW_TREE`ではなく`$MAIN_TREE`（現在のtrunk tree）から読み取られる。未承認のauthorが、同一のworkspace commit内で`OWNERS`を編集することによって自身へ権限を付与することはできない。
- **Sandbox免除**: `//experimental/<actor>/*`配下のあらゆるpathは`OWNERS`検査を回避するため、エンジニアやagentは`git ws-exp <actor> <project>`で自由に試作し、その後に`git ws-graduate`によって当該packageをproduction domainへ昇格させることができる。

## 摩擦のないCode Review: 一時的PRとSnapshot Diff

`refs/heads/main`がcontrol planeのみを保持し、`refs/trunk/main`がparentless commitであるため、workspace branchから`main`へ直接標準のGitHub Pull Requestを作成すると、無関係な履歴同士を比較しようとすることになる。我々は、異なるchangeの性質に合わせて調整された3つのreview workflowによってこれを解決した。

1. **即時の2点間Workspace Diff（`git ws-save` + Edge Diff Router）**
   `git ws-save`によってworkspaceをpushすると、軽量なedge workerを通じて`refs/ws/<actor>/<id>`が公開される。このworkerは`refs/trunk/main`とworkspace referenceをそれぞれのcommit SHAへ解決し、GitHubのtwo-dot compare view（`/compare/<trunk-sha>..<ws-sha>`）へredirectする。小規模なpatchやagentが生成したchangeであれば、reviewerはweb UI上で直接diffを確認して**Land**をクリックできる。
2. **一時的なGitHub Pull Request（`git ws-pr`）**
   GitHub上で1行単位のreviewを行うため、`git ws-pr`はroot snapshot commit（`$(git rev-list --max-parents=0 HEAD)`）を`refs/heads/base/<id>`へ、workspaceのtipを`refs/heads/review/<id>`へそれぞれpushする。その後、`base/<id>`に対する`review/<id>`の比較としてGitHub Pull Requestを作成する。base branchがworkspaceの分岐元snapshotであるため、GitHubの**Files changed**タブにはworkspaceのdeltaのみが表示される。reviewerが**Merge pull request**をクリックすると、webhookがhead commitを`refs/heads/land/<id>`へ昇格させ、in-memory landing pipelineを実行し、`refs/heads/base/<id>`と`refs/heads/review/<id>`の双方を自動的に削除する。
3. **外部Mirror Pull Request**
   open-source contributorはmonorepoのworkflowを学ぶ必要が一切ない。従来通り、独立したmirror repositoryをforkしてpull requestを作成すればよい。

### Change、Patchset、および承認の引き継ぎ

branch名はchangeを識別できない。agentはlandする前に、branch名の変更、tipのamend、あるいは新しいtrunkへのrebaseを複数回行う可能性があるためである。Gerritと同様に、本workflowはtip commit message内の`Change-Id: I<40 hex>` trailerによってchangeを識別する。`git ws-save`、`git ws-pr`、および`git ws-land`は、tipにtrailerが存在しない場合は追加し、既に存在する場合は保持するため、このidはamend、rebase、およびrenameを越えて維持される。landされたtrunk commitはtrailerを保持し、かつreview pull requestの番号を記録するため、`git trunk-cl <number|Change-Id>`によって`refs/trunk/history`内から検索できる。

reviewのために送信された各tipはpatchsetとなる。`git ws-pr`は、これをreview branchと並べてimmutable referenceである`refs/ws/cl/<change-id>/<tip>`へpushする。amendまたは`git ws-sync`の後に再度`git ws-pr`を実行すると、同一pull requestへpatchsetが追加される。`git ws-ps`は現在のchangeのpatchset一覧を表示し、`git ws-psdiff <a> <b>`は2つのpatchset間のinterdiffを出力するため、reviewerは前回のラウンド以降に変更された箇所のみを読めばよい。

GitHubは承認を単一のcommitへ紐付けるため、通常であればrebaseのたびに新しいreviewが必要となる。しかし本landing pipelineは、両patchsetがそれぞれのbase snapshotに対して同一のpatchを構成している場合、同一changeの別のpatchsetに与えられた承認を受け入れる。判定には完全なbinary diffに対する`git patch-id --verbatim`を比較する。新しいtrunkへのcleanなrebaseは再reviewなしでlandされる一方、空白文字やfile modeの変更を含むあらゆる内容の編集には新しい承認が必要となる。

## O(delta)の双方向Synchronizationと独立したProduction Branch

多くの組織は、外部ユーザーがmonorepoに触れることなく`go get`、`cargo install`、あるいは単一プロジェクトのforkを行えるよう、個別のpackageを独立したGitHub repositoryとして公開している。static blogやrelease-gated web appといった一部のプロジェクトでは、`main`と並行して独立した`production` branchも維持している。

我々のStarlark synchronization engineは、外部へのexportと内部への取り込みの双方を、monorepo全体の規模ではなく1 commit内で変更されたfile数に比例する**O(delta)**時間で処理する。

- **Blobless Index Splicing**: mirror repositoryのsubtreeをmonorepoのroot treeへ結合または切り離す際、engineは`GIT_NO_LAZY_FETCH=1`を設定して`git update-index --index-info`を実行し、続けて`git write-tree --missing-ok`を実行する。未変更のsubtreeおよびblobはSHA-1による参照のまま維持され、CI runnerへダウンロードされることはない。
- **Delta限定のBlob Prefetching**: exportされたcommitを独立mirrorへpushする前に、scriptは`git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"`を実行し、`git cat-file --batch`を介して変更されたfileの旧blobと新blobのみをprefetchする。これによりGitはthin delta packを計算し、mirror repositoryへ数秒でpushできる。
- **WorkflowおよびRelease Branchの保持**: 外部へのexport時、synchronizerは各独立repository独自の`.github/workflows/` directoryを保持するため、公開CI runner上でmirror上のプロジェクトtestが実行される。Starlark config内の各workflowは`main`などの明示的なbranchを標的とするため、独立した`production` branchからdeployを行うrepositoryにおいてもrelease gateが維持される。monorepoでのlandingはmirrorの`main` branchと同期され、`main`上の自動metadata commitや翻訳commitはwebhook経由で`refs/trunk/main`へ逆同期される。`main`から`production`への昇格は、明示的なrelease手順のまま維持される。

## 結語

このarchitectureは、Gitのobject storeをContent-Addressable Storeとして扱い、`refs/heads/main`を`refs/trunk/main`および`refs/trunk/history`から分離し、immutable patchsetを伴う`Change-Id`によって各changeを識別し、`git merge-tree --write-tree`を用いてmemory内でtreeをmergeする。onboardingのコストはtaskが必要とするdirectory数に応じて増加し、landingおよびmirror syncのコストはrepositoryの規模ではなくchangeの規模に応じて増加する。
