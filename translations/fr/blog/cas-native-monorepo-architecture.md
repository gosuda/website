---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Repenser le monorepo Git : une architecture CAS-native pour les humains et les coding agents'
description: Comment construire un monorepo CAS-native sans daemon sur Git standard à l'aide de snapshots de trunk sans parent, de références de workspace isolées, d'arbres de merge en mémoire, de fichiers OWNERS hiérarchiques et d'une synchronisation de miroirs en O(delta).
language: fr
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Toute organisation d'ingénierie en croissance finit par devoir choisir entre de multiples dépôts et un dépôt unique. Lorsque l'on débute avec des dizaines de petits dépôts, la situation paraît d'abord simple. Chaque bibliothèque dispose de son propre système de suivi des tickets, de son propre pipeline de CI et d'un `git clone` qui s'exécute en quelques secondes. Puis l'on modifie une structure (`struct`) dans un package réseau central et l'on consacre le reste de l'après-midi à ouvrir des pull requests de montée de version dans six dépôts en aval, en attendant que les files d'attente de CI se vident dans l'ordre topologique.

Si l'on regroupe tout dans un monorepo Git traditionnel, l'on échange la coordination inter-dépôts contre la taille du dépôt. À mesure que l'historique des commits s'allonge et que les ressources binaires s'accumulent dans les révisions passées, `git fetch` ralentit. Les working trees enflent jusqu'à atteindre des gigaoctets. Très vite, quelqu'un suggère de déployer un daemon de système de fichiers virtuel personnalisé, un serveur de code review dédié ou une flotte de workers de build distants simplement pour rendre le développement quotidien supportable.

Lorsque des coding agents autonomes rejoignent l'équipe, ces deux modes de défaillance s'aggravent. Les polyrepos masquent aux agents les appelants inter-projets et les contraignent à jongler avec les identifiants entre les dépôts. Les monorepos traditionnels saturent le disque du container et la bande passante réseau de l'agent à chaque initialisation de tâche, tandis que les agents concurrents intervenant sur la même branche provoquent d'interminables courses au rebase.

Inspirés par l'architecture `google3`, nous avons conçu des modifications atomiques sur un single-trunk, un onboarding sparse en moins d'une seconde, une gouvernance `OWNERS` hiérarchique et des miroirs open-source autonomes en nous appuyant sur la plumbing Git standard et un stockage objet générique.

Cette conception ne requiert ni daemon de système de fichiers personnalisé ni outil de code review tiers, car elle traite Git comme un Content-Addressable Store (CAS) fondé sur des Merkle trees.

## L'idée reçue au cœur de la lenteur des monorepos Git

Lorsque les développeurs se plaignent que Git ne passe pas à l'échelle pour les grands monorepos, ils se heurtent rarement à une limite de la base de données d'objets de Git. À l'intérieur de `.git/objects`, Git stocke trois primitives immuables indexées par leur hash de contenu SHA-1 (ou SHA-256) :

1. **`blob`** : le contenu brut en octets d'un fichier unique.
2. **`tree`** : le contenu d'un répertoire associant les noms de fichiers et les permissions à des hashs de `blob` ou de `tree` enfants.
3. **`commit`** : un en-tête textuel minimal (généralement de 200 à 300 octets) pointant vers un unique hash de `tree` racine, zéro ou plusieurs hashs de `commit` parents, ainsi que les métadonnées de l'auteur.

Si un monorepo contient 50 000 fichiers et que l'on modifie une seule ligne dans un fichier, le nouveau commit réutilise exactement les hashs de `blob` et de `tree` des 49 999 autres fichiers.

Un monorepo Git traditionnel paraît lourd parce que la convention surcharge une unique référence, `refs/heads/main`, de trois responsabilités contradictoires :

- Elle contient l'**intégralité de l'arborescence unifiée des répertoires** de chaque projet.
- Elle traîne l'**intégralité de la chaîne de commits historiques liés par leurs parents** depuis le premier jour.
- Elle réside dans `refs/heads/*`, l'espace de noms que les serveurs Git annoncent et négocient par défaut lors de chaque `git clone` et `git fetch`.

Chaque fois qu'un développeur ou un runner CI récupère `refs/heads/main`, le client et le serveur négocient l'accessibilité du graphe de commits à travers des milliers de révisions historiques. Si quelqu'un a accidentellement commité une archive de 100 Mo il y a trois ans et l'a supprimée le lendemain, son `blob` reste rattaché à un `tree` historique accessible depuis `refs/heads/main`.

## Séparer l'espace de noms des références

Le protocole réseau de Git n'annonce que `refs/heads/*` et `refs/tags/*` lors d'un clone standard. Les références placées sous des espaces de noms personnalisés tels que `refs/trunk/*` ou `refs/ws/*` résident exactement dans le même object store sur le serveur, bénéficient de la même compression delta des packfiles et peuvent être récupérées ou poussées explicitement, tout en n'imposant aucun surcoût aux clones par défaut.

Répartir ces responsabilités entre des références distinctes au sein d'un même dépôt élimine ce goulot d'étranglement :

```
refs/heads/main               Control plane uniquement (~20 Ko : règles, .gitconfig, config de sync, scripts)
refs/trunk/main               Snapshot commit sans parent pointant vers le dernier root tree unifié
refs/trunk/history            Chaîne linéaire de commits liés par parent partageant exactement le SHA-1 du root tree
refs/ws/<actor>/<id>          Snapshots de workspace isolés (changelists) par développeur ou agent
refs/ws/cl/<change-id>/<tip>  Patchsets immuables : chaque tip d'une modification soumise à revue
refs/heads/land/<id>          Déclencheur éphémère de merge-queue supprimé immédiatement après le landing
```

### 1. Le control plane (`refs/heads/main`)

La branche par défaut ne contient aucun code source applicatif. Elle ne suit que les règles de fonctionnement du dépôt (`AGENTS.md`, `README.md`), un fichier `.gitconfig` partagé regroupant les alias de workflow, la configuration de synchronisation Starlark (`sync.star`) et les scripts de merge côté serveur. Le clonage de la branche par défaut transfère environ 20 Ko et s'achève en quelques millisecondes.

### 2. Le snapshot de trunk sans parent (`refs/trunk/main`)

`refs/trunk/main` pointe vers l'arborescence source complète et unifiée de l'ensemble de l'organisation (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), mais son objet commit est créé **sans drapeau parent `-p`**.

Étant donné que `refs/trunk/main` ne possède aucun parent (`parents = []`), sa récupération ne nécessite aucune négociation du graphe de commits. Le serveur Git ne parcourt pas l'historique ; il transmet l'unique commit de tête et ses objets `tree` de répertoire courants. Les binaires historiques ou les fichiers supprimés le mois précédent sont inaccessibles depuis `refs/trunk/main` et ne sont jamais transférés.

### 3. L'historique d'audit linéaire (`refs/trunk/history`)

Les développeurs ont néanmoins besoin de `git blame` et de `git log` lorsqu'ils enquêtent sur des régressions. À chaque fois qu'une modification est intégrée (landing), le script de merge crée deux objets commit pointant vers le **même hash SHA-1 de racine `$NEW_TREE`** :

```bash
# Snapshot commit sans parent pour des checkouts de workspace instantanés à profondeur 1
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Commit lié à son parent pour un git log et un git blame linéaires
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Conserver à la fois `refs/trunk/main` et `refs/trunk/history` ne double pas l'empreinte de stockage. Comme les deux commits référencent le hash `$NEW_TREE` identique, le Content-Addressable Store de Git déduplique 100 % des objets `tree` et `blob`. Le coût de stockage supplémentaire du snapshot sans parent se résume à un unique en-tête de commit de 250 octets.

### 4. Workspaces isolés (`refs/ws/<actor>/<id>`)

Les branches de travail en cours sont poussées vers `refs/ws/<actor>/<id>` plutôt que vers `refs/heads/*`. Une centaine de coding agents peuvent enregistrer des points de contrôle chaque minute sans polluer les listes déroulantes de branches ni ralentir `git fetch` pour les ingénieurs humains.

## Onboarding en quatre étapes : fonctionnement du sparse checkout + blobless

Avec cette organisation des références, un nouveau développeur ou un container de coding agent éphémère n'a pas besoin d'installer une CLI personnalisée ni un pilote FUSE. L'onboarding s'effectue en quatre étapes avec Git standard et les alias du dépôt :

```bash
# 1. Cloner le control plane de 20 Ko avec le filtrage de blobs et le mode sparse activés
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Charger les alias du dépôt et attacher refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Déclarer les répertoires de domaine requis pour cette tâche
git sparse-checkout set net/relay ipc/codec

# 4. Créer un workspace isolé enraciné sur le dernier snapshot de trunk
git ws-new alice/optimize-framing
```

Chaque étape ne récupère que ce dont elle a besoin :

1. `git clone --filter=blob:none --sparse` télécharge le control plane de 20 Ko sur `refs/heads/main`.
2. `git trunk-init` configure `+refs/trunk/*:refs/remotes/origin/trunk/*` et exécute un fetch blobless. Git télécharge les métadonnées `tree` pour `refs/trunk/main` (typiquement quelques dizaines de kilo-octets) et **zéro blob de fichier**.
3. `git sparse-checkout set net/relay ipc/codec` demande au filtre d'index en mode cone de Git de ne matérialiser que le répertoire racine et ces deux sous-arbres.
4. `git ws-new` bascule vers une nouvelle branche enracinée sur `origin/trunk/main`. Git requiert ensuite à la demande uniquement les objets `blob` situés dans `net/relay` et `ipc/codec`. Les 95 % restants du monorepo ne sont jamais téléchargés sur le disque.

### Perspective future : monter `refs/trunk/main` en tant que Virtual Filesystem (VFS)

Le sparse checkout associé aux clones blobless couvre les workflows quotidiens sans outillage client supplémentaire. Parce que `refs/trunk/main` constitue déjà un Merkle tree pur au sein d'un Content-Addressable Store, l'architecture offre également une base directe pour un Virtual Filesystem (VFS) optionnel en espace utilisateur via FUSE sous Linux, FileProvider sous macOS ou ProjFS sous Windows :

1. **Montage complet instantané** : un daemon de montage local léger lit l'objet `tree` racine de `refs/trunk/main` et projette l'intégralité de la hiérarchie de répertoires du monorepo dans le répertoire de travail en quelques millisecondes, éliminant ainsi la nécessité d'exécuter `git sparse-checkout set`.
2. **Chargement de blobs à la demande** : le contenu des fichiers demeure virtuel jusqu'à ce qu'un compilateur, un IDE ou un agent émette un appel système `open(2)` ou `read(2)`. Le daemon récupère alors le `blob` SHA-1 correspondant auprès du point de terminaison CAS et le met en cache sur le stockage NVMe local.
3. **Overlay Copy-on-Write pour les workspaces** : les modifications locales sont écrites dans une couche overlay supérieure légère. L'exécution de `git ws-save` ne calcule le hash que des chemins modifiés dans cet overlay, écrit les objets `blob` et `tree` mis à jour et pousse le commit résultant vers `refs/ws/<actor>/<id>` sans analyser les répertoires non modifiés.

## Le modèle Changelist sur Git pur : landing en mémoire côté serveur

Dans un workflow Git traditionnel, la fusion d'une branche de fonctionnalité crée soit un merge commit à deux parents, ce qui rend l'historique non linéaire, soit oblige les développeurs à effectuer des rebases manuels et à entrer en compétition avec des pushes concurrents sur `main`.

Inspiré du modèle Changelist (CL) de `google3`, chaque workspace de notre architecture représente une **unique modification atomique** par rapport au snapshot de trunk. En travaillant localement dans `ws/alice/optimize-framing`, un développeur ou un agent peut créer dix commits incrémentaux (`wip`, `fix tests`, `lint`). Lorsque la modification est prête à être intégrée, le serveur réduit le delta du workspace en une seule révision linéaire sur le trunk sans jamais effectuer de checkout d'un répertoire de travail sur le runner CI.

Voici comment le script de landing (`land.sh`) s'exécute en mémoire grâce à la plumbing Git 2.40+ :

```bash
# 1. Identifier le snapshot commit racine à partir duquel le workspace a divergé
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Calculer le root tree fusionné en mémoire sans checkout de working tree
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

À l'étape 2 :

- Quel que soit le nombre de commits locaux effectués sur la branche de workspace, le script ne compare que trois hashs d'arbre : le snapshot de base d'origine (`$BASE_TREE`), le snapshot de trunk courant (`$MAIN_TREE`) et l'arbre final du workspace (`$WORK_TREE`).
- Si `refs/trunk/main` a avancé dans `//web/blog` pendant qu'Alice modifiait `//net/relay`, `git merge-tree --write-tree` calcule l'arbre racine combiné `$NEW_TREE` directement dans l'object store de Git en quelques millisecondes, sans écrire de fichiers sur le système de fichiers du runner.
- Une fois les vérifications de politique ci-dessous réussies, un unique `git push --atomic` avec `--force-with-lease` met à jour `refs/trunk/main` et ajoute un commit linéaire à `refs/trunk/history`, puis le déclencheur de landing `refs/heads/land/<id>` est supprimé.

## Appliquer les frontières architecturales : visibilité à quatre niveaux et `OWNERS` hiérarchiques

Consolider le code dans un dépôt unique ne fonctionne que si les frontières entre les domaines sont appliquées mécaniquement avant qu'un commit ne puisse être intégré. Juste après que `git merge-tree --write-tree` a produit `$NEW_TREE` (et avant que `git push --atomic` ne mette à jour le trunk), notre moteur de politique exécute deux vérifications en O(delta) sur `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Visibilité des domaines à quatre niveaux

L'arbre racine est partitionné en quatre niveaux de visibilité :

| Préfixe de répertoire                                                                  | Niveau            | Imports autorisés                                | Imports interdits             | Contrôle `OWNERS`     |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :---------------------------- | :-------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | Appliqué              |
| `//third_party/*`                                                                      | External Vendor   | Autonome ou `//third_party/*`                    | Tous les domaines hors `third_party` | Appliqué        |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`            | Appliqué              |
| `//experimental/<actor>/*`                                                             | Sandbox           | Tout package hors `corp`                         | `//corp/*`                    | Exempté (auto-approuvé) |

Si un package public dans `//web/*` tente d'importer un package interne de `//corp/*` ou un prototype non promu de `//experimental/*`, la tâche de landing échoue avant de toucher à `refs/trunk/main`.

### 2. Vérification `OWNERS` hiérarchique sans serveur Gerrit

Le vérificateur applique les fichiers `OWNERS` au niveau des répertoires selon des règles d'héritage :

- Pour chaque chemin modifié entre `$MAIN_TREE` et `$NEW_TREE`, le vérificateur remonte du répertoire du fichier jusqu'à `//OWNERS`.
- Tout fichier `OWNERS` peut déclarer `set noparent` pour bloquer les approbations héritées des répertoires parents, ou `per-file *.sql=@dba-team` pour restreindre les approbations par motif glob de nom de fichier.
- **Invariant anti-altération** : les fichiers `OWNERS` existants sont toujours lus depuis `$MAIN_TREE` (l'arbre de trunk courant), jamais depuis `$NEW_TREE`. Un auteur non approuvé ne peut pas s'octroyer de permissions en modifiant `OWNERS` dans le même commit de workspace.
- **Exemption Sandbox** : tout chemin sous `//experimental/<actor>/*` contourne les vérifications `OWNERS` afin que les ingénieurs et les agents puissent prototyper librement avec `git ws-exp <actor> <project>` et promouvoir ultérieurement le package vers un domaine de production avec `git ws-graduate`.

## Code review sans friction : PR éphémères et diffs de snapshot

Parce que `refs/heads/main` ne contient que le control plane et que `refs/trunk/main` est un commit sans parent, l'ouverture d'une Pull Request GitHub standard directement depuis une branche de workspace vers `main` tenterait de comparer des historiques sans lien. Nous avons résolu ce problème grâce à trois workflows de revue adaptés à différents types de modifications :

1. **Diffs de workspace instantanés à deux points (`git ws-save` + Edge Diff Router)**
   Le fait de pousser un workspace avec `git ws-save` expose `refs/ws/<actor>/<id>` par l'intermédiaire d'un edge worker léger. Ce worker résout `refs/trunk/main` et la référence du workspace vers leurs SHA de commit respectifs et redirige vers la vue de comparaison à deux points de GitHub (`/compare/<trunk-sha>..<ws-sha>`). Pour les petits patchs ou les modifications générées par des agents, les relecteurs peuvent inspecter le diff et cliquer directement sur **Land** dans l'interface web.
2. **Pull Requests GitHub éphémères (`git ws-pr`)**
   Pour une revue ligne par ligne sur GitHub, `git ws-pr` pousse le snapshot commit racine (`$(git rev-list --max-parents=0 HEAD)`) vers `refs/heads/base/<id>` et le tip du workspace vers `refs/heads/review/<id>`. Il ouvre ensuite une Pull Request GitHub comparant `review/<id>` à `base/<id>`. Comme la branche de base est le snapshot dont le workspace est issu, l'onglet **Files changed** de GitHub n'affiche que le delta du workspace. Lorsque le relecteur clique sur **Merge pull request**, un webhook promeut le commit de tête vers `refs/heads/land/<id>`, exécute le pipeline de landing en mémoire et supprime automatiquement `refs/heads/base/<id>` et `refs/heads/review/<id>`.
3. **Pull Requests sur les miroirs externes**
   Les contributeurs open-source n'ont jamais à apprendre le workflow du monorepo. Ils forquent et ouvrent des pull requests sur les dépôts miroirs autonomes comme à l'accoutumée.

### Modifications, patchsets et report d'approbation

Un nom de branche ne peut pas identifier une modification. Un agent peut renommer sa branche, amender le tip ou effectuer un rebase sur un trunk plus récent à plusieurs reprises avant le landing. Comme dans Gerrit, le workflow identifie une modification par un trailer `Change-Id: I<40 hex>` dans le message du commit de tip. `git ws-save`, `git ws-pr` et `git ws-land` ajoutent ce trailer lorsque le tip n'en possède pas et le conservent dans le cas contraire, si bien que l'identifiant survit aux amends, aux rebases et aux renommages. Le commit de trunk intégré conserve le trailer et enregistre le numéro de sa pull request de revue, de sorte que `git trunk-cl <number|Change-Id>` le retrouve dans `refs/trunk/history`.

Chaque tip envoyé en revue devient un patchset. `git ws-pr` le pousse vers la référence immuable `refs/ws/cl/<change-id>/<tip>` à côté des branches de revue. Exécuter de nouveau `git ws-pr` après un amend ou un `git ws-sync` ajoute un patchset à la même pull request. `git ws-ps` liste les patchsets de la modification courante, et `git ws-psdiff <a> <b>` affiche l'interdiff entre deux d'entre eux, afin qu'un relecteur ne lise que ce qui a changé depuis le tour précédent.

GitHub lie une approbation à un commit unique, si bien que chaque rebase exigerait normalement une nouvelle revue. Le pipeline de landing accepte également une approbation accordée à un autre patchset de la même modification lorsque les deux patchsets produisent le même patch par rapport à leur snapshot de base respectif. Il compare `git patch-id --verbatim` sur l'intégralité du diff binaire. Un rebase propre sur un trunk plus récent est intégré sans nouvelle revue, tandis que toute modification de contenu, y compris un changement d'espace blanc ou de mode de fichier, requiert une nouvelle approbation.

## Synchronisation bidirectionnelle en O(delta) et branches de production distinctes

De nombreuses organisations publient des packages individuels sous forme de dépôts GitHub autonomes afin que les utilisateurs externes puissent exécuter `go get`, `cargo install` ou forker un projet unique sans toucher au monorepo. Certains projets, tels que les blogs statiques ou les applications web soumises à des gates de release, maintiennent également une branche `production` distincte aux côtés de `main`.

Notre moteur de synchronisation Starlark gère à la fois les exports sortants et les contributions entrantes en un temps **O(delta)** proportionnel aux fichiers modifiés dans un commit plutôt qu'à la taille du monorepo :

- **Épissure d'index blobless (Blobless Index Splicing)** : lors de l'insertion ou de l'extraction du sous-arbre d'un dépôt miroir dans le root tree du monorepo, le moteur définit `GIT_NO_LAZY_FETCH=1` et exécute `git update-index --index-info` suivi de `git write-tree --missing-ok`. Les sous-arbres et blobs non modifiés restent référencés par SHA-1 et ne sont jamais téléchargés sur le runner CI.
- **Préchargement de blobs limité au delta** : avant de pousser un commit exporté vers un miroir autonome, le script exécute `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` et ne précharge que les anciens et nouveaux blobs des fichiers modifiés via `git cat-file --batch`. Git peut ainsi calculer un thin delta pack et pousser vers le dépôt miroir en quelques secondes.
- **Préservation des workflows et des branches de release** : lors de l'export sortant, le synchroniseur préserve le répertoire `.github/workflows/` propre à chaque dépôt autonome afin que les runners CI publics exécutent les tests du projet sur le miroir. Chaque workflow dans la configuration Starlark cible une branche explicite telle que `main`, ce qui préserve les gates de release pour les dépôts déployés depuis une branche `production` distincte. Les landings du monorepo se synchronisent avec la branche `main` du miroir, et les commits automatisés de métadonnées ou de traduction sur `main` sont resynchronisés vers `refs/trunk/main` via webhook. La promotion de `main` vers `production` demeure une étape de release explicite.

## Remarques finales

Cette architecture traite l'object store de Git comme un Content-Addressable Store, sépare `refs/heads/main` de `refs/trunk/main` et de `refs/trunk/history`, identifie chaque modification par un `Change-Id` accompagné de patchsets immuables, et fusionne les arbres en mémoire avec `git merge-tree --write-tree`. Le coût d'onboarding croît en fonction des répertoires requis par une tâche, et le coût de landing et de synchronisation des miroirs croît en fonction de la taille d'une modification, et non de la taille du dépôt.
