---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Git Monorepo의 재고찰: 인간과 Coding Agent를 위한 CAS-Native Architecture'
description: parentless trunk snapshot, 격리된 workspace reference, in-memory merge tree, 계층적 OWNERS, 그리고 O(delta) mirror synchronization을 사용하여 표준 Git 위에 zero-daemon, CAS-native monorepo를 구축하는 방법을 다룹니다.
language: ko
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

성장하는 모든 엔지니어링 조직은 결국 다수의 repository를 유지할 것인지, 아니면 하나의 repository로 통합할 것인지 선택의 기로에 놓이게 됩니다. 수십 개의 소규모 repository로 시작하면 처음에는 모든 것이 단순해 보입니다. 각 library는 독립적인 issue tracker와 CI pipeline을 가지며, `git clone` 역시 수 초 이내에 완료됩니다. 그러나 핵심 networking package의 struct를 하나 변경하게 되면, 오후 내내 6개의 downstream repository에 걸쳐 version-bump pull request를 생성하고 CI queue가 topological order에 따라 처리되기를 기다려야 합니다.

모든 코드를 전통적인 Git monorepo로 이전하면 cross-repository coordination 문제는 해결되지만, 그 대가로 repository 크기가 급격히 커집니다. commit history가 깊어지고 과거 revision에 binary asset이 누적됨에 따라 `git fetch`의 속도가 저하됩니다. working tree는 수 gigabyte 규모로 팽창합니다. 머지않아 일상적인 개발 환경을 감당 가능한 수준으로 유지하기 위해 별도의 custom virtual filesystem daemon이나 전용 code review server, 또는 대규모 remote build worker를 도입하자는 제안이 나오게 됩니다.

autonomous coding agent가 팀에 합류하면 이 두 가지 failure mode는 모두 심화됩니다. polyrepo 환경에서는 agent가 cross-project caller를 파악하지 못하며 여러 repository에 걸쳐 credential을 번갈아 다루어야 합니다. 반면 전통적인 monorepo는 매 작업 초기화 시점마다 agent의 container disk와 network bandwidth를 고갈시키며, 동시에 실행되는 여러 agent가 동일한 branch에 접근하면서 끝없는 rebase race를 유발합니다.

저희는 `google3` architecture에서 영감을 받아, 표준 Git plumbing과 범용 object storage만을 활용하여 single-trunk atomic change, sub-second sparse onboarding, 계층적 `OWNERS` 거버넌스, 그리고 독립형 open-source mirror를 구축하였습니다.

이 설계는 Git을 Merkle-tree Content-Addressable Store (CAS)로 취급하므로, custom filesystem daemon이나 서드파티 review appliance를 전혀 필요로 하지 않습니다.

## 느린 Git Monorepo의 핵심에 자리한 오해

개발자들이 Git이 대규모 monorepo로 확장되지 못한다고 불만을 제기할 때, 실제로 Git의 object database 한계에 부딪히는 경우는 드뭅니다. `.git/objects` 내부에서 Git은 SHA-1 (또는 SHA-256) content hash를 key로 하는 세 가지 불변 primitive를 저장합니다.

1. **`blob`**: 단일 파일의 raw byte 내용입니다.
2. **`tree`**: 파일명 및 권한을 `blob` 또는 하위 `tree` hash에 mapping하는 directory listing입니다.
3. **`commit`**: 단일 root `tree` hash, 0개 이상의 parent `commit` hash, 그리고 author metadata를 가리키는 소형 text header(통상 200~300 byte)입니다.

monorepo에 50,000개의 파일이 포함되어 있고 그중 한 파일의 한 줄을 수정하더라도, 새로운 commit은 나머지 49,999개 파일의 기존 `blob` 및 `tree` hash를 정확히 재사용합니다.

전통적인 Git monorepo가 무겁게 느껴지는 이유는 관례상 `refs/heads/main`이라는 단일 reference에 서로 충돌하는 세 가지 역할이 과도하게 부여되어 있기 때문입니다.

- 모든 프로젝트의 **전체 통합 directory tree**를 보유합니다.
- 첫날부터 이어진 과거 commit들의 **전체 parent-linked chain**을 함께 끌고 다닙니다.
- 매 `git clone` 및 `git fetch` 시점에 Git server가 기본적으로 advertise하고 negotiate하는 namespace인 `refs/heads/*` 내부에 위치합니다.

개발자나 CI runner가 `refs/heads/main`을 fetch할 때마다, client와 server는 수천 개의 과거 revision에 걸쳐 commit graph reachability를 negotiate합니다. 만약 3년 전 누군가 실수로 100 MB 크기의 archive를 commit했다가 다음 날 삭제했다 하더라도, 해당 `blob`은 여전히 `refs/heads/main`에서 도달 가능한 과거의 `tree`에 매달려 있게 됩니다.

## Reference Namespace의 분리

Git의 wire protocol은 표준 clone 시 `refs/heads/*`와 `refs/tags/*`만을 advertise합니다. `refs/trunk/*`나 `refs/ws/*`와 같은 custom namespace 하위의 reference들은 server의 동일한 object store에 존재하며, 동일한 packfile delta compression의 이점을 누리고, 명시적으로 fetch하거나 push할 수 있지만 기본 clone에는 어떠한 overhead도 유발하지 않습니다.

단일 repository 내에서 이러한 역할들을 별도의 reference로 분리하면 병목 현상이 해소됩니다.

```
refs/heads/main               control plane 전용 (~20 KB: 규칙, .gitconfig, sync 설정, script)
refs/trunk/main               최신 통합 root tree를 가리키는 parentless snapshot commit
refs/trunk/history            정확히 동일한 root tree SHA-1을 공유하는 선형 parent-linked commit chain
refs/ws/<actor>/<id>          개발자 또는 agent별 격리된 workspace snapshot (changelist)
refs/ws/cl/<change-id>/<tip>  불변 patchset: review를 위해 전송된 모든 change의 tip
refs/heads/land/<id>          landing 즉시 삭제되는 임시 merge-queue trigger
```

### 1. Control Plane (`refs/heads/main`)

기본 branch에는 application source code가 전혀 포함되지 않습니다. 오직 repository 운영 규칙(`AGENTS.md`, `README.md`), workflow alias들이 담긴 공유 `.gitconfig`, Starlark synchronization 설정(`sync.star`), 그리고 server-side merge script만을 추적합니다. 기본 branch를 clone할 때 전송되는 데이터는 약 20 KB에 불과하며 수 밀리초 내에 완료됩니다.

### 2. Parentless Trunk Snapshot (`refs/trunk/main`)

`refs/trunk/main`은 조직 전체의 완전한 통합 source tree(`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`)를 가리키지만, 해당 commit object는 **`-p` parent flag 없이** 생성됩니다.

`refs/trunk/main`은 parent가 전혀 없으므로(`parents = []`), 이를 fetch할 때 commit-graph negotiation이 발생하지 않습니다. Git server는 history를 탐색하지 않고, 단일 head commit과 현재 directory의 `tree` object들만 전송합니다. 지난 달의 과거 binary 파일이나 삭제된 파일들은 `refs/trunk/main`에서 도달할 수 없으므로 결코 전송되지 않습니다.

### 3. 선형 Audit History (`refs/trunk/history`)

개발자들은 regression을 조사할 때 여전히 `git blame`과 `git log`를 필요로 합니다. 변경 사항이 land될 때마다 merge script는 **정확히 동일한 root `$NEW_TREE` SHA-1 hash**를 가리키는 두 개의 commit object를 생성합니다.

```bash
# 즉각적인 depth-1 workspace checkout을 위한 parentless snapshot commit
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# 선형적인 git log와 git blame을 위한 parent-linked commit
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

`refs/trunk/main`과 `refs/trunk/history`를 모두 유지하더라도 저장 공간이 두 배로 증가하지 않습니다. 두 commit이 동일한 `$NEW_TREE` hash를 참조하므로, Git의 content-addressable store가 `tree` 및 `blob` object의 100%를 중복 제거합니다. parentless snapshot으로 인한 추가 저장 비용은 250 byte 크기의 commit header 하나뿐입니다.

### 4. 격리된 Workspace (`refs/ws/<actor>/<id>`)

작업 중인 branch들은 `refs/heads/*` 대신 `refs/ws/<actor>/<id>`로 push됩니다. 수백 개의 coding agent가 매분 checkpoint를 저장하더라도 branch dropdown 목록을 오염시키거나 인간 엔지니어들의 `git fetch` 속도를 저하시키지 않습니다.

## 4단계 온보딩: Sparse 및 Blobless Checkout의 동작 방식

이러한 reference layout을 사용하면 신규 개발자나 임시 coding-agent container가 custom CLI나 FUSE driver를 설치할 필요가 없습니다. 온보딩은 표준 Git과 repository의 alias만을 사용하여 4단계로 완료됩니다.

```bash
# 1. blob filtering 및 sparse 모드가 활성화된 상태로 20 KB control plane을 clone합니다.
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. repository alias를 로드하고 refs/trunk/*를 연결합니다.
git config include.path ../.gitconfig
git trunk-init

# 3. 해당 작업에 필요한 domain directory를 선언합니다.
git sparse-checkout set net/relay ipc/codec

# 4. 최신 trunk snapshot을 기반으로 격리된 workspace를 생성합니다.
git ws-new alice/optimize-framing
```

각 단계는 필요한 데이터만을 fetch합니다.

1. `git clone --filter=blob:none --sparse`는 `refs/heads/main`에 위치한 20 KB control plane을 다운로드합니다.
2. `git trunk-init`은 `+refs/trunk/*:refs/remotes/origin/trunk/*`를 설정하고 blobless fetch를 실행합니다. Git은 `refs/trunk/main`의 `tree` metadata(통상 수십 kilobyte)만 다운로드하며 **file blob은 전혀 다운로드하지 않습니다**.
3. `git sparse-checkout set net/relay ipc/codec`은 Git의 cone-mode index filter에 root directory와 해당 두 subtree만을 materialize하도록 지시합니다.
4. `git ws-new`는 `origin/trunk/main`을 기반으로 하는 새 branch로 전환합니다. 이때 Git은 `net/relay` 및 `ipc/codec` 내부의 `blob` object만을 on demand로 요청합니다. monorepo의 나머지 95%는 disk로 결코 다운로드되지 않습니다.

### 향후 전망: `refs/trunk/main`의 Virtual Filesystem (VFS) 마운트

blobless clone을 결합한 sparse checkout은 별도의 client 도구 없이도 일상적인 workflow를 충분히 지원합니다. 나아가 `refs/trunk/main`이 이미 Content-Addressable Store 내의 순수한 Merkle tree이므로, 이 architecture는 Linux의 FUSE, macOS의 FileProvider, 또는 Windows의 ProjFS를 통한 선택적 userspace Virtual Filesystem (VFS)을 구축하기 위한 직접적인 기반을 제공합니다.

1. **즉각적인 Full-Tree Mount**: 경량 local mount daemon이 `refs/trunk/main`의 root `tree` object를 읽어 수 밀리초 만에 전체 monorepo directory 계층 구조를 working directory에 투영함으로써 `git sparse-checkout set`을 실행할 필요를 없앱니다.
2. **On-Demand Blob Faulting**: compiler, IDE 또는 agent가 `open(2)` 또는 `read(2)` system call을 호출하기 전까지 파일 내용은 가상 상태로 유지됩니다. 호출이 발생하면 daemon은 CAS endpoint에서 해당 SHA-1 `blob`을 fetch하여 local NVMe storage에 cache합니다.
3. **Workspace를 위한 Copy-on-Write Overlay**: 로컬 수정 사항은 경량 upper overlay layer에 기록됩니다. `git ws-save`를 실행하면 해당 overlay 내의 dirty path들만 hash 처리하여 갱신된 `blob` 및 `tree` object를 기록하고, 수정되지 않은 directory를 탐색하지 않은 채 결과 commit을 `refs/ws/<actor>/<id>`로 push합니다.

## 순수 Git 위의 Changelist Model: In-Memory Server-Side Landing

전통적인 Git workflow에서 feature branch를 병합하면 history를 비선형적으로 만드는 2-parent merge commit이 생성되거나, 개발자가 수동으로 rebase를 수행하며 `main`에 대한 동시 push들과 경쟁해야 합니다.

`google3` Changelist (CL) model에서 영감을 받아, 본 architecture의 모든 workspace는 trunk snapshot에 대한 **단일 atomic change**를 나타냅니다. 개발자나 agent는 `ws/alice/optimize-framing`에서 로컬로 작업하는 동안 10개의 증분 commit(`wip`, `fix tests`, `lint`)을 생성할 수 있습니다. 변경 사항이 land할 준비가 되면 server는 CI runner에 working directory를 checkout하지 않고도 workspace의 delta를 단일 선형 trunk revision으로 병합합니다.

다음은 landing script(`land.sh`)가 Git 2.40+ plumbing을 사용하여 메모리 내에서 실행되는 방식입니다.

```bash
# 1. workspace가 분기된 root snapshot commit을 식별합니다.
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. working tree checkout 없이 메모리 내에서 병합된 root tree를 계산합니다.
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

2단계에서는 다음과 같은 작업이 수행됩니다.

- workspace branch에서 얼마나 많은 로컬 commit이 생성되었는지와 무관하게, script는 오직 세 개의 tree hash만을 비교합니다: 원본 base snapshot(`$BASE_TREE`), 현재 trunk snapshot(`$MAIN_TREE`), 그리고 최종 workspace tree(`$WORK_TREE`).
- Alice가 `//net/relay`를 수정하는 동안 `refs/trunk/main`이 `//web/blog`에서 앞질러 나갔다면, `git merge-tree --write-tree`는 runner의 filesystem에 파일을 기록하지 않고 Git object store 내부에서 직접 수 밀리초 만에 결합된 root tree `$NEW_TREE`를 계산합니다.
- 아래의 정책 검증을 통과하면 `--force-with-lease` 옵션이 포함된 단일 `git push --atomic` 명령이 `refs/trunk/main`을 갱신하고 `refs/trunk/history`에 단일 선형 commit을 추가하며, landing trigger인 `refs/heads/land/<id>`는 삭제됩니다.

## Architecture 경계 강제: 4계층 Visibility 및 계층적 `OWNERS`

단일 repository로 코드를 통합하는 전략은 commit이 land되기 전에 domain 간의 경계가 기계적으로 강제될 때에만 유효합니다. `git merge-tree --write-tree`가 `$NEW_TREE`를 생성한 직후(그리고 `git push --atomic`이 trunk를 갱신하기 직전), 저희의 정책 엔진은 `git diff-tree "$MAIN_TREE" "$NEW_TREE"` 결과에 대해 두 가지 O(delta) 검사를 수행합니다.

### 1. 4계층 Domain Visibility

root tree는 네 개의 visibility 계층으로 분할됩니다.

| Directory Prefix                                                                       | 계층              | 허용된 Import                                    | 금지된 Import                  | `OWNERS` Gate          |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :--------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | 강제됨                 |
| `//third_party/*`                                                                      | External Vendor   | 독립적 구성 또는 `//third_party/*`               | 모든 비-`third_party` domain   | 강제됨                 |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | 강제됨                 |
| `//experimental/<actor>/*`                                                             | Sandbox           | 모든 비-`corp` package                           | `//corp/*`                     | 면제됨 (자동 승인)     |

`//web/*` 하위의 public package가 `//corp/*`의 내부 package나 `//experimental/*`의 미승격 prototype을 import하려 시도하면, landing job은 `refs/trunk/main`을 변경하기 전에 중단됩니다.

### 2. Gerrit Server 없는 계층적 `OWNERS` 검증

검증기는 상속 규칙이 적용된 directory 단위의 `OWNERS` 파일을 강제합니다.

- `$MAIN_TREE`와 `$NEW_TREE` 사이에서 수정된 모든 경로에 대해, 검증기는 해당 파일의 directory에서 `//OWNERS`까지 상위 방향으로 탐색합니다.
- 모든 `OWNERS` 파일은 상위 directory로부터의 상속 승인을 차단하기 위해 `set noparent`를 선언하거나, 파일명 glob별로 승인 대상을 제한하기 위해 `per-file *.sql=@dba-team`을 선언할 수 있습니다.
- **변조 방지 불변성(Anti-Tampering Invariant)**: 기존의 `OWNERS` 파일은 항상 `$NEW_TREE`가 아닌 `$MAIN_TREE`(현재 trunk tree)에서 읽어옵니다. 승인이 없는 작성자가 동일한 workspace commit 내에서 `OWNERS`를 수정하여 스스로에게 권한을 부여할 수는 없습니다.
- **Sandbox 면제**: `//experimental/<actor>/*` 하위의 모든 경로는 `OWNERS` 검사를 우회하므로, 엔지니어와 agent는 `git ws-exp <actor> <project>`로 자유롭게 prototype을 제작한 뒤 추후 `git ws-graduate`를 통해 해당 package를 production domain으로 승격시킬 수 있습니다.

## 마찰 없는 Code Review: 임시 PR과 Snapshot Diff

`refs/heads/main`은 control plane만을 보유하고 `refs/trunk/main`은 parentless commit이므로, workspace branch에서 `main`으로 직접 표준 GitHub Pull Request를 생성하면 서로 관련 없는 history를 비교하려 시도하게 됩니다. 저희는 변경의 성격에 맞춘 세 가지 review workflow로 이 문제를 해결하였습니다.

1. **즉각적인 Two-Dot Workspace Diff (`git ws-save` + Edge Diff Router)**
   `git ws-save`로 workspace를 push하면 경량 edge worker를 통해 `refs/ws/<actor>/<id>`가 노출됩니다. 이 worker는 `refs/trunk/main`과 workspace reference를 각각의 commit SHA로 해석한 뒤 GitHub의 two-dot compare 화면(`/compare/<trunk-sha>..<ws-sha>`)으로 redirect합니다. 소규모 patch나 agent가 생성한 변경 사항의 경우, reviewer는 diff를 검토하고 web UI에서 직접 **Land**를 클릭할 수 있습니다.
2. **임시 GitHub Pull Request (`git ws-pr`)**
   GitHub에서 줄 단위 review를 수행하기 위해, `git ws-pr`은 root snapshot commit(`$(git rev-list --max-parents=0 HEAD)`)을 `refs/heads/base/<id>`로, workspace tip을 `refs/heads/review/<id>`로 push합니다. 그런 다음 `review/<id>`를 `base/<id>`와 비교하는 GitHub Pull Request를 생성합니다. base branch가 해당 workspace가 분기된 바로 그 snapshot이므로, GitHub의 **Files changed** 탭에는 오직 workspace의 delta만 표시됩니다. reviewer가 **Merge pull request**를 클릭하면 webhook이 head commit을 `refs/heads/land/<id>`로 승격시키고, in-memory landing pipeline을 실행한 뒤, `refs/heads/base/<id>`와 `refs/heads/review/<id>`를 모두 자동으로 삭제합니다.
3. **외부 Mirror Pull Request**
   open-source contributor들은 monorepo workflow를 학습할 필요가 없습니다. 평소와 같이 독립형 mirror repository를 fork하고 pull request를 생성하면 됩니다.

### Change, Patchset 및 승인 승계(Approval Carry-Over)

branch 이름은 하나의 change를 식별할 수 없습니다. agent는 land하기 전까지 branch 이름을 변경하거나, tip을 amend하거나, 최신 trunk 위로 여러 차례 rebase할 수 있습니다. Gerrit과 마찬가지로 본 workflow는 tip commit message에 포함된 `Change-Id: I<40 hex>` trailer를 통해 change를 식별합니다. `git ws-save`, `git ws-pr`, 그리고 `git ws-land`는 tip에 해당 trailer가 없으면 추가하고 이미 있으면 유지하므로, amend, rebase, 이름 변경 과정에서도 id가 보존됩니다. land된 trunk commit은 이 trailer를 유지하고 review pull request 번호를 함께 기록하므로, `git trunk-cl <number|Change-Id>`를 통해 `refs/trunk/history`에서 해당 commit을 찾을 수 있습니다.

review를 위해 전송된 모든 tip은 하나의 patchset이 됩니다. `git ws-pr`은 review branch들 옆에 불변 reference인 `refs/ws/cl/<change-id>/<tip>`으로 이를 push합니다. amend나 `git ws-sync` 이후에 `git ws-pr`을 다시 실행하면 동일한 pull request에 새로운 patchset이 추가됩니다. `git ws-ps`는 현재 change의 patchset 목록을 출력하며, `git ws-psdiff <a> <b>`는 두 patchset 간의 interdiff를 출력하므로, reviewer는 직전 라운드 이후 변경된 부분만 읽으면 됩니다.

GitHub은 승인을 단일 commit에 결합하므로, 일반적으로 매 rebase마다 새로운 review가 필요합니다. 본 landing pipeline은 두 patchset이 각자의 base snapshot에 대해 동일한 patch를 만들어내는 경우, 동일 change의 다른 patchset에 부여된 승인도 수용합니다. 이를 위해 전체 binary diff에 대해 `git patch-id --verbatim`을 비교합니다. 최신 trunk 위로 깔끔하게 rebase된 경우 추가 review 없이 land되며, 공백 문자나 file-mode 변경을 포함한 어떠한 내용 수정이 발생하더라도 새로운 승인이 요구됩니다.

## O(delta) 양방향 동기화와 분리된 Production Branch

많은 조직이 외부 사용자들이 monorepo를 건드리지 않고도 단일 프로젝트를 `go get`, `cargo install`, 또는 fork할 수 있도록 개별 package를 독립형 GitHub repository로 배포합니다. 정적 블로그나 release-gated web app과 같은 일부 프로젝트는 `main`과 함께 별도의 `production` branch를 유지하기도 합니다.

저희의 Starlark synchronization engine은 outbound export와 inbound contribution 모두를 monorepo 전체 크기가 아닌 commit에서 변경된 파일 수에 비례하는 **O(delta)** 시간에 처리합니다.

- **Blobless Index Splicing**: mirror repository의 subtree를 monorepo root tree에 삽입하거나 추출할 때, engine은 `GIT_NO_LAZY_FETCH=1`을 설정하고 `git update-index --index-info`에 이어 `git write-tree --missing-ok`를 실행합니다. 수정되지 않은 subtree와 blob들은 SHA-1으로 참조된 상태를 유지하며 CI runner로 다운로드되지 않습니다.
- **Delta-Only Blob Prefetching**: export된 commit을 독립형 mirror에 push하기 전에, script는 `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"`를 실행하고 `git cat-file --batch`를 통해 수정된 파일들의 이전 및 이후 blob만을 prefetch합니다. 이후 Git은 thin delta pack을 계산하여 수 초 내에 mirror repository로 push할 수 있습니다.
- **Workflow 및 Release Branch 보존**: outbound export 과정에서 synchronizer는 각 독립형 repository 고유의 `.github/workflows/` directory를 보존하여 mirror에서 공개 CI runner가 프로젝트 테스트를 실행할 수 있도록 합니다. Starlark 설정의 각 workflow는 `main`과 같은 명시적 branch를 대상으로 삼으므로, 별도의 `production` branch에서 배포되는 repository들의 release gate를 유지합니다. monorepo의 landing 사항은 mirror의 `main` branch와 동기화되며, `main`에 기록된 자동화된 metadata 또는 번역 commit은 webhook을 통해 `refs/trunk/main`으로 역동기화됩니다. `main`을 `production`으로 승격하는 작업은 여전히 명시적인 release 단계로 남습니다.

## 맺음말

본 architecture는 Git의 object store를 Content-Addressable Store로 취급하고, `refs/heads/main`을 `refs/trunk/main` 및 `refs/trunk/history`로부터 분리하며, 불변 patchset과 `Change-Id`로 각 change를 식별하고, `git merge-tree --write-tree`를 통해 메모리 내에서 tree를 병합합니다. 온보딩 비용은 작업에 필요한 directory 규모에 비례하며, landing 및 mirror sync 비용은 repository 전체 크기가 아닌 단일 change의 크기에 비례합니다.
