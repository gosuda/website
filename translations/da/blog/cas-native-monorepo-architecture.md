---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Gentænkning af Git-monorepoet: En CAS-native arkitektur til mennesker og coding agents'
description: Sådan opbygges et zero-daemon, CAS-native monorepo på standard Git ved hjælp af parentless trunk snapshots, isolerede workspace-referencer, in-memory merge trees, hierarkiske OWNERS og O(delta)-mirror-synkronisering.
language: da
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Enhver voksende ingeniørorganisation må på et tidspunkt vælge mellem mange repositories og ét samlet. Begynder man med snesevis af små repositories, fremstår hverdagen i første omgang enkel. Hvert bibliotek har sin egen issue tracker, sin egen CI-pipeline og en `git clone`, der fuldføres på få sekunder. Derefter ændrer man en struct i en central netværkspakke og tilbringer resten af eftermiddagen med at oprette version-bump pull requests på tværs af seks downstream-repositories, mens man afventer, at CI-køerne afvikles i topologisk rækkefølge.

Flytter man alting ind i et traditionelt Git-monorepo, udskifter man koordinering på tværs af repositories med repository-størrelse. Efterhånden som commit-historikken vokser, og binære aktiver akkumuleres i tidligere revisioner, bliver `git fetch` langsommere. Working trees svulmer op til gigabyte. Inden længe foreslår nogen at etablere en specialudviklet virtual filesystem daemon, en dedikeret code review server eller en flåde af remote build workers blot for at holde den daglige udvikling tålelig.

Når autonome coding agents indgår i teamet, forværres begge fejltilstande. Polyrepos gør en agent blind for callers på tværs af projekter og tvinger den til at håndtere credentials på tværs af repositories. Traditionelle monorepos overbelaster agentens containerdisk og netværksbåndbredde ved hver opgaveinitialisering, mens samtidige agents, der arbejder på den samme branch, skaber endeløse rebase races.

Inspireret af `google3`-arkitekturen har vi bygget single-trunk atomic changes, sparse onboarding under ét sekund, hierarkisk `OWNERS`-styring og selvstændige open source-mirrors ved hjælp af standard Git-plumbing og almindelig objektlagring.

Designet kræver hverken en specialudviklet filesystem daemon eller en tredjeparts review-enhed, idet det betragter Git som et Merkle-tree Content-Addressable Store (CAS).

## Misforståelsen i kernen af langsomme Git-monorepos

Når udviklere klager over, at Git ikke skalerer til store monorepos, rammer de sjældent en begrænsning i Gits objektdatabase. Inde i `.git/objects` lagrer Git tre uforanderlige primitiver indekseret efter deres SHA-1- (eller SHA-256-) indholdshash:

1. **`blob`**: Det rå byteindhold af en enkelt fil.
2. **`tree`**: En mappeoversigt, der knytter filnavne og rettigheder til `blob`- eller underordnede `tree`-hashes.
3. **`commit`**: En lille tekst-header (typisk 200 til 300 bytes), der peger på en enkelt root `tree`-hash, nul eller flere parent `commit`-hashes samt forfattermetadata.

Hvis et monorepo indeholder 50.000 filer, og man redigerer en enkelt linje i én fil, genbruger det nye commit de nøjagtige `blob`- og `tree`-hashes for de øvrige 49.999 filer.

Et traditionelt Git-monorepo føles tungt, fordi konventionen overbelaster én enkelt reference, `refs/heads/main`, med tre modstridende opgaver:

- Den rummer det **samlede forenede directory tree** for hvert projekt.
- Den slæber hele den **parent-linked kæde af historiske commits** med tilbage til dag ét.
- Den befinder sig i `refs/heads/*`, det namespace, som Git-servere som standard annoncerer og forhandler ved enhver `git clone` og `git fetch`.

Hver gang en udvikler eller CI-runner henter `refs/heads/main`, forhandler klienten og serveren commit-graph reachability på tværs af tusindvis af historiske revisioner. Hvis nogen ved en fejl committede et arkiv på 100 MB for tre år siden og slettede det næste dag, hænger dets `blob` stadig på et historisk `tree`, der kan nås fra `refs/heads/main`.

## Adskillelse af reference-namespacet

Gits wire-protokol annoncerer kun `refs/heads/*` og `refs/tags/*` under en standard-clone. Referencer under brugerdefinerede namespaces såsom `refs/trunk/*` eller `refs/ws/*` ligger i nøjagtig det samme object store på serveren, drager fordel af den samme packfile delta compression og kan hentes eller pushes eksplicit, men de pålægger nul overhead på standard-clones.

Ved at fordele disse opgaver på separate referencer i ét enkelt repository fjernes flaskehalsen:

```
refs/heads/main               Control plane only (~20 KB: rules, .gitconfig, sync config, scripts)
refs/trunk/main               Parentless snapshot commit pointing to the latest unified root tree
refs/trunk/history            Linear parent-linked commit chain sharing the exact root tree SHA-1
refs/ws/<actor>/<id>          Isolated workspace snapshots (changelists) per developer or agent
refs/ws/cl/<change-id>/<tip>  Immutable patchsets: every tip of a change sent for review
refs/heads/land/<id>          Ephemeral merge-queue trigger deleted immediately upon landing
```

### 1. Kontrolplanet (`refs/heads/main`)

Standard-branchen indeholder ingen applikationskildekode. Den sporer udelukkende repositoryets driftsregler (`AGENTS.md`, `README.md`), en delt `.gitconfig` med workflow-aliases, Starlark-synkroniseringskonfigurationen (`sync.star`) samt server-side merge scripts. Kloning af standard-branchen overfører omtrent 20 KB og fuldføres på millisekunder.

### 2. Det parentless trunk snapshot (`refs/trunk/main`)

`refs/trunk/main` peger på hele organisationens komplette, forenede kildekodetræ (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), men dets commit-objekt oprettes **uden et `-p` parent-flag**.

Eftersom `refs/trunk/main` har nul parents (`parents = []`), kræver hentning heraf ingen commit-graph-forhandling. Git-serveren gennemløber ikke historikken; den sender det enkelte head commit og dets aktuelle directory `tree`-objekter. Historiske binære filer eller slettede filer fra sidste måned kan ikke nås fra `refs/trunk/main` og overføres aldrig.

### 3. Den lineære revisionshistorik (`refs/trunk/history`)

Udviklere har stadig behov for `git blame` og `git log`, når de undersøger regressioner. Hver gang en ændring landes, opretter merge-scriptet to commit-objekter, der peger på **nøjagtig den samme root `$NEW_TREE` SHA-1-hash**:

```bash
# Parentless snapshot commit til øjeblikkelige depth-1 workspace checkouts
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Parent-linked commit til lineær git log og git blame
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

At bevare både `refs/trunk/main` og `refs/trunk/history` fordobler ikke lagerforbruget. Fordi begge commits refererer til den identiske `$NEW_TREE`-hash, deduplikerer Gits content-addressable store 100% af `tree`- og `blob`-objekterne. Den ekstra lageromkostning ved det parentless snapshot udgør én enkelt commit-header på 250 bytes.

### 4. Isolerede workspaces (`refs/ws/<actor>/<id>`)

Work-in-progress branches pushes til `refs/ws/<actor>/<id>` i stedet for `refs/heads/*`. Hundrede coding agents kan gemme checkpoints hvert minut uden at forurene branch-oversigter eller sinke `git fetch` for menneskelige ingeniører.

## Onboarding i fire trin: Sådan fungerer sparse + blobless checkout

Med denne referencestruktur behøver en ny udvikler eller en efemerisk coding-agent-container hverken at installere en specialudviklet CLI eller en FUSE-driver. Onboarding foregår i fire trin med standard Git og repositoryets aliases:

```bash
# 1. Klon kontrolplanet på 20 KB med blob filtering og sparse mode aktiveret
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Indlæs repository-aliases og tilknyt refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Erklær de domænemapper, der er nødvendige for denne opgave
git sparse-checkout set net/relay ipc/codec

# 4. Opret et isoleret workspace forankret i det nyeste trunk snapshot
git ws-new alice/optimize-framing
```

Hvert trin henter udelukkende det nødvendige:

1. `git clone --filter=blob:none --sparse` henter kontrolplanet på 20 KB på `refs/heads/main`.
2. `git trunk-init` konfigurerer `+refs/trunk/*:refs/remotes/origin/trunk/*` og udfører en blobless fetch. Git henter `tree`-metadataene for `refs/trunk/main` (typisk nogle få dusin kilobyte) og **nul fil-blobs**.
3. `git sparse-checkout set net/relay ipc/codec` instruerer Gits cone-mode index filter om kun at materialisere rodmappen og disse to undertræer.
4. `git ws-new` skifter til en ny branch forankret i `origin/trunk/main`. Git anmoder derefter on demand kun om de `blob`-objekter, der ligger i `net/relay` og `ipc/codec`. De resterende 95% af monorepoet downloades aldrig til disken.

### Fremtidsperspektiv: Montering af `refs/trunk/main` som et Virtual Filesystem (VFS)

Sparse checkout med blobless clones dækker daglige arbejdsgange uden yderligere klientværktøjer. Da `refs/trunk/main` allerede er et rent Merkle tree i et Content-Addressable Store, danner arkitekturen tillige et direkte fundament for et valgfrit userspace Virtual Filesystem (VFS) via FUSE på Linux, FileProvider på macOS eller ProjFS på Windows:

1. **Øjeblikkelig full-tree mount**: En letvægts lokal mount daemon indlæser root `tree`-objektet for `refs/trunk/main` og projicerer hele monorepoets mappehierarki ind i arbejdsmappen på millisekunder, hvilket eliminerer behovet for at køre `git sparse-checkout set`.
2. **On-demand blob faulting**: Filindhold forbliver virtuelt, indtil en compiler, IDE eller agent udsteder et `open(2)`- eller `read(2)`-systemkald. Daemonen henter derefter den tilsvarende SHA-1 `blob` fra CAS-endpointet og cacher den på lokal NVMe-lagring.
3. **Copy-on-write overlay til workspaces**: Lokale ændringer skrives til et letvægts øvre overlay-lag. Kørsel af `git ws-save` hasher kun de ændrede stier i dette overlay, skriver de opdaterede `blob`- og `tree`-objekter og pusher det resulterende commit til `refs/ws/<actor>/<id>` uden at scanne uændrede mapper.

## Changelist-modellen på ren Git: In-memory server-side landing

I et traditionelt Git-workflow skaber merging af en feature branch enten et merge commit med to parents, hvilket gør historikken ikke-lineær, eller kræver, at udviklere rebaser manuelt og konkurrerer mod samtidige pushes til `main`.

Inspireret af `google3` Changelist-modellen (CL) repræsenterer hvert workspace i vores arkitektur én **enkelt atomar ændring** i forhold til trunk snapshot. Under det lokale arbejde i `ws/alice/optimize-framing` kan en udvikler eller agent foretage ti inkrementelle commits (`wip`, `fix tests`, `lint`). Når ændringen er klar til at blive landet, sammenfatter serveren workspace-deltaet til én enkelt lineær trunk-revision uden nogensinde at tjekke en arbejdsmappe ud på CI-runneren.

Nedenfor vises det, hvordan landing-scriptet (`land.sh`) udføres in-memory ved hjælp af Git 2.40+ plumbing:

```bash
# 1. Identificer det root snapshot commit, som workspacet branched ud fra
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Beregn det flettede root tree in-memory uden et working tree checkout
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

I trin 2:

- Uanset hvor mange lokale commits der er foretaget på workspace-branchen, sammenligner scriptet kun tre tree-hashes: det oprindelige base snapshot (`$BASE_TREE`), det aktuelle trunk snapshot (`$MAIN_TREE`) og det endelige workspace tree (`$WORK_TREE`).
- Hvis `refs/trunk/main` er rykket frem i `//web/blog`, mens Alice redigerede `//net/relay`, beregner `git merge-tree --write-tree` det kombinerede root tree `$NEW_TREE` direkte inde i Gits object store på millisekunder uden at skrive filer til runnerens filsystem.
- Efter at policy-kontrollerne nedenfor er bestået, opdaterer én `git push --atomic` med `--force-with-lease` `refs/trunk/main` og tilføjer ét lineært commit til `refs/trunk/history`, hvorefter landing-triggeren `refs/heads/land/<id>` slettes.

## Håndhævelse af arkitekturgrænser: Fire-niveauers synlighed og hierarkiske `OWNERS`

Konsolidering af kode i ét repository fungerer kun, hvis grænserne mellem domæner håndhæves mekanisk, før et commit kan lande. Umiddelbart efter at `git merge-tree --write-tree` har produceret `$NEW_TREE` (og før `git push --atomic` opdaterer trunk), kører vores policy engine to O(delta)-kontroller over `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Fire-niveauers domænesynlighed

Rodtræet er opdelt i fire synlighedsniveauer:

| Directory Prefix                                                                       | Tier              | Allowed Imports                                  | Prohibited Imports             | `OWNERS` Gate          |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :--------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | Håndhæves              |
| `//third_party/*`                                                                      | External Vendor   | Self-contained eller `//third_party/*`           | Alle non-`third_party`-domæner | Håndhæves              |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | Håndhæves              |
| `//experimental/<actor>/*`                                                             | Sandbox           | Enhver non-`corp`-pakke                          | `//corp/*`                     | Undtaget (auto-godkendt) |

Hvis en offentlig pakke i `//web/*` forsøger at importere en intern pakke fra `//corp/*` eller en ufærdig prototype fra `//experimental/*`, afbrydes landing-jobbet, før `refs/trunk/main` berøres.

### 2. Hierarkisk `OWNERS`-verifikation uden en Gerrit-server

Verifikatoren håndhæver mappeniveau-`OWNERS`-filer med arveregler:

- For hver sti, der er ændret mellem `$MAIN_TREE` og `$NEW_TREE`, vandrer verifikatoren opad fra filens mappe til `//OWNERS`.
- Enhver `OWNERS`-fil kan deklarere `set noparent` for at blokere nedarvede godkendelser fra overordnede mapper, eller `per-file *.sql=@dba-team` for at afgrænse godkendelser efter filnavns-glob.
- **Anti-manipulationsinvariant**: Eksisterende `OWNERS`-filer læses altid fra `$MAIN_TREE` (det aktuelle trunk tree), aldrig fra `$NEW_TREE`. En ikke-godkendt forfatter kan ikke give sig selv tilladelse ved at redigere `OWNERS` i det samme workspace commit.
- **Sandbox-undtagelse**: Enhver sti under `//experimental/<actor>/*` omgår `OWNERS`-kontroller, så ingeniører og agents frit kan prototype med `git ws-exp <actor> <project>` og senere overføre pakken til et produktionsdomæne med `git ws-graduate`.

## Code review uden friktion: Efemeriske PRs og snapshot diffs

Eftersom `refs/heads/main` kun rummer kontrolplanet, og `refs/trunk/main` er et parentless commit, ville oprettelsen af en standard GitHub Pull Request direkte fra en workspace-branch til `main` forsøge at sammenligne urelaterede historikker. Vi har løst dette med tre review-workflows, der er tilpasset forskellige typer ændringer:

1. **Øjeblikkelige two-dot workspace diffs (`git ws-save` + Edge Diff Router)**
   Når et workspace pushes med `git ws-save`, eksponeres `refs/ws/<actor>/<id>` gennem en letvægts edge worker. Denne worker opløser `refs/trunk/main` og workspace-referencen til deres commit SHAs og omdirigerer til GitHubs two-dot compare-visning (`/compare/<trunk-sha>..<ws-sha>`). Ved mindre rettelser eller agentgenererede ændringer kan reviewers inspicere diffet og klikke på **Land** direkte i webgrænsefladen.
2. **Efemeriske GitHub Pull Requests (`git ws-pr`)**
   Til linje-for-linje review på GitHub pusher `git ws-pr` root snapshot commitet (`$(git rev-list --max-parents=0 HEAD)`) til `refs/heads/base/<id>` og workspace-tippet til `refs/heads/review/<id>`. Den åbner derefter en GitHub Pull Request, der sammenligner `review/<id>` mod `base/<id>`. Eftersom base-branchen er det snapshot, workspacet branched ud fra, viser GitHubs fane **Files changed** udelukkende workspace-deltaet. Når revieweren klikker på **Merge pull request**, forfremmer en webhook head commitet til `refs/heads/land/<id>`, kører in-memory landing-pipelinen og sletter automatisk både `refs/heads/base/<id>` og `refs/heads/review/<id>`.
3. **Eksterne mirror pull requests**
   Open source-bidragydere behøver aldrig at lære monorepo-workflowet. De forker og åbner pull requests mod selvstændige mirror-repositories som sædvanligt.

### Changes, patchsets og approval carry-over

Et branchnavn kan ikke identificere en ændring. En agent kan omdøbe sin branch, foretage amend på tippet eller rebase oven på en nyere trunk flere gange før landing. Som i Gerrit identificerer workflowet en ændring ved hjælp af en `Change-Id: I<40 hex>`-trailer i tip commit-beskeden. `git ws-save`, `git ws-pr` og `git ws-land` tilføjer traileren, hvis tippet ikke har en, og bevarer den ellers, så id'et overlever amends, rebases og omdøbninger. Det landede trunk commit bevarer traileren og registrerer nummeret på dets review pull request, så `git trunk-cl <number|Change-Id>` finder det i `refs/trunk/history`.

Hvert tip, der sendes til review, bliver et patchset. `git ws-pr` pusher det til den uforanderlige reference `refs/ws/cl/<change-id>/<tip>` ved siden af review-branches. Kørsel af `git ws-pr` igen efter et amend eller en `git ws-sync` tilføjer et patchset til den samme pull request. `git ws-ps` oplister patchsets for den aktuelle ændring, og `git ws-psdiff <a> <b>` udskriver interdiffet mellem to af dem, så en reviewer kun læser det, der er ændret siden sidste runde.

GitHub knytter en godkendelse til et enkelt commit, så enhver rebase ville normalt kræve et nyt review. Landing-pipelinen accepterer imidlertid også en godkendelse givet til et andet patchset af den samme ændring, når begge patchsets udgør den samme patch i forhold til deres eget base snapshot. Den sammenligner `git patch-id --verbatim` over det fulde binære diff. En ren rebase oven på en nyere trunk lander uden et nyt review, mens enhver indholdsændring, herunder ændringer i whitespace eller filrettigheder, kræver en ny godkendelse.

## O(delta) tovejssynkronisering og separate produktionsbranches

Mange organisationer udgiver individuelle pakker som selvstændige GitHub-repositories, så eksterne brugere kan køre `go get`, `cargo install` eller forke et enkelt projekt uden at berøre monorepoet. Nogle projekter, såsom statiske blogs eller release-gated webapps, vedligeholder desuden en separat `production`-branch sideløbende med `main`.

Vores Starlark-synkroniseringsmotor håndterer både udgående eksporter og indgående bidrag i **O(delta)**-tid, proportionalt med antallet af ændrede filer i et commit frem for monorepoets størrelse:

- **Blobless index splicing**: Når et mirror-repositorys subtree flettes ind i eller ud af monorepoets root tree, sætter motoren `GIT_NO_LAZY_FETCH=1` og kører `git update-index --index-info` efterfulgt af `git write-tree --missing-ok`. Uændrede undertræer og blobs forbliver refereret via SHA-1 og downloades aldrig til CI-runneren.
- **Delta-only blob prefetching**: Før et eksporteret commit pushes til et selvstændigt mirror, kører scriptet `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` og prefetcher kun de gamle og nye blobs for de ændrede filer via `git cat-file --batch`. Git kan derefter beregne en tynd delta pack og pushe til mirror-repositoryet på få sekunder.
- **Bevarelse af workflow- og release-branches**: Under udgående eksport bevarer synkronisatoren hvert selvstændigt repositorys egen `.github/workflows/`-mappe, så offentlige CI-runners udfører projekttests på mirroret. Hvert workflow i Starlark-konfigurationen er målrettet mod en eksplicit branch såsom `main`, hvilket bevarer release gates for repositories, der deployer fra en separat `production`-branch. Monorepo-landings synkroniserer med mirrorets `main`-branch, og automatiserede metadata- eller oversættelsescommits på `main` synkroniseres tilbage til `refs/trunk/main` via webhook. Forfremmelse af `main` til `production` forbliver et eksplicit release-trin.

## Afsluttende bemærkninger

Denne arkitektur behandler Gits object store som et Content-Addressable Store, adskiller `refs/heads/main` fra `refs/trunk/main` og `refs/trunk/history`, identificerer hver ændring ved et `Change-Id` med uforanderlige patchsets og fletter træer in-memory med `git merge-tree --write-tree`. Onboarding-omkostningen vokser med de mapper, en opgave kræver, og omkostningen ved landing og mirror-synkronisering vokser med størrelsen på en ændring, ikke med størrelsen på repositoryet.
