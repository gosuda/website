---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Das Git-Monorepo neu gedacht: Eine CAS-native Architektur für Menschen und Coding Agents'
description: Wie sich ein zero-daemon, CAS-natives Monorepo auf Standard-Git mittels elternloser Trunk-Snapshots, isolierter Workspace-Referenzen, In-Memory-Merge-Trees, hierarchischer OWNERS-Dateien und einer O(delta)-Mirror-Synchronisation errichten lässt.
language: de
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Jede wachsende Engineering-Organisation steht früher oder später vor der Entscheidung zwischen zahlreichen einzelnen Repositories und einem einzigen. Beginnt man mit Dutzenden kleiner Repositories, wirkt der Alltag zunächst unkompliziert. Jede Bibliothek verfügt über einen eigenen Issue Tracker, eine eigene CI-Pipeline und ein `git clone`, das in wenigen Sekunden abgeschlossen ist. Ändert man jedoch eine `struct` in einem zentralen Networking-Paket, verbringt man den Rest des Nachmittags damit, Version-Bump Pull Requests in sechs nachgelagerten Repositories zu öffnen und darauf zu warten, dass die CI-Queues in topologischer Reihenfolge abgearbeitet werden.

Verlegt man hingegen sämtlichen Quellcode in ein traditionelles Git-Monorepo, tauscht man die Koordinationsaufwände zwischen Repositories gegen die schiere Repository-Größe ein. Mit zunehmender Tiefe der Commit-History und der Ansammlung binärer Assets in früheren Revisionen verlangsamt sich `git fetch`. Die Working Trees schwellen auf Gigabyte an. Schon bald schlägt jemand vor, einen eigenen Virtual Filesystem Daemon, einen dedizierten Code-Review-Server oder eine Flotte von Remote Build Workers zu betreiben, nur um die tägliche Entwicklung erträglich zu halten.

Sobald autonome Coding Agents dem Team beitreten, verschärfen sich beide Fehlerszenarien erheblich. Polyrepos versperren einem Agent den Blick auf projektübergreifende Caller und zwingen ihn dazu, Credentials über zahlreiche Repositories hinweg zu verwalten. Traditionelle Monorepos überlasten bei jeder Task-Initialisierung den Container-Speicher und die Netzwerkbandbreite des Agents, während gleichzeitig agierende Agents auf demselben Branch endlose Rebase Races verursachen.

Inspiriert von der `google3`-Architektur haben wir atomare Single-Trunk-Änderungen, Sub-Second Sparse Onboarding, eine hierarchische `OWNERS`-Governance sowie eigenständige Open-Source-Mirrors mithilfe von Standard-Git-Plumbing und gewöhnlichem Object Storage realisiert.

Der Entwurf benötigt weder einen benutzerdefinierten Filesystem Daemon noch eine Drittanbieter-Review-Appliance, da er Git als Merkle-Tree Content-Addressable Store (CAS) behandelt.

## Das Missverständnis im Kern langsamer Git-Monorepos

Wenn Entwickler darüber klagen, dass Git bei großen Monorepos nicht skaliert, stoßen sie nur selten an eine Grenze der Object Database von Git. Innerhalb von `.git/objects` speichert Git drei unveränderliche Primitive, die über ihren SHA-1- (oder SHA-256-)Inhalts-Hash adressiert werden:

1. **`blob`**: Der rohe Byte-Inhalt einer einzelnen Datei.
2. **`tree`**: Eine Verzeichnisauflistung, die Dateinamen und Berechtigungen auf `blob`- oder untergeordnete `tree`-Hashes abbildet.
3. **`commit`**: Ein winziger Text-Header (typischerweise 200 bis 300 Bytes), der auf einen einzelnen Root-`tree`-Hash, null oder mehr Parent-`commit`-Hashes sowie Autoren-Metadaten verweist.

Umfasst ein Monorepo 50.000 Dateien und wird eine einzige Zeile in einer Datei geändert, verwendet der neue Commit exakt dieselben `blob`- und `tree`-Hashes für die übrigen 49.999 Dateien wieder.

Ein traditionelles Git-Monorepo wirkt vor allem deshalb schwerfällig, weil die gängige Konvention eine einzige Referenz, nämlich `refs/heads/main`, mit drei widersprüchlichen Aufgaben überfrachtet:

- Sie hält den **gesamten vereinheitlichten Verzeichnisbaum** jedes einzelnen Projekts.
- Sie schleppt die **gesamte über Parents verknüpfte Kette historischer Commits** bis zum ersten Tag mit sich.
- Sie liegt innerhalb von `refs/heads/*`, also in jenem Namespace, den Git-Server bei jedem `git clone` und `git fetch` standardmäßig ankündigen und aushandeln.

Jedes Mal, wenn ein Entwickler oder ein CI Runner `refs/heads/main` abruft, handeln Client und Server die Erreichbarkeit im Commit Graph über Tausende historischer Revisionen hinweg aus. Wurde vor drei Jahren versehentlich ein 100 MB großes Archiv committet und am nächsten Tag wieder gelöscht, hängt dessen `blob` noch immer an einem historischen `tree`, der über `refs/heads/main` erreichbar ist.

## Trennung des Reference Namespace

Das Wire Protocol von Git kündigt bei einem Standard-Clone ausschließlich `refs/heads/*` und `refs/tags/*` an. Referenzen unter benutzerdefinierten Namespaces wie `refs/trunk/*` oder `refs/ws/*` liegen auf dem Server in exakt demselben Object Store, profitieren von derselben Packfile Delta Compression und können explizit abgerufen oder gepusht werden, verursachen jedoch keinerlei Overhead bei Standard-Clones.

Die Aufteilung dieser Aufgaben auf getrennte Referenzen innerhalb eines einzigen Repositories beseitigt den Engpass:

```
refs/heads/main               Nur Control Plane (~20 KB: Regeln, .gitconfig, Sync Config, Skripte)
refs/trunk/main               Elternloser Snapshot-Commit mit Verweis auf den neuesten vereinheitlichten Root Tree
refs/trunk/history            Lineare, über Parents verknüpfte Commit-Kette mit exakt demselben Root-Tree-SHA-1
refs/ws/<actor>/<id>          Isolierte Workspace-Snapshots (Changelists) pro Entwickler oder Agent
refs/ws/cl/<change-id>/<tip>  Unveränderliche Patchsets: jeder Tip einer zur Review eingereichten Änderung
refs/heads/land/<id>          Ephemere Merge-Queue-Auslösung, die unmittelbar nach dem Landing gelöscht wird
```

### 1. Die Control Plane (`refs/heads/main`)

Der Default Branch enthält keinen Anwendungs-Quellcode. Er verwaltet ausschließlich die Betriebsregeln des Repositories (`AGENTS.md`, `README.md`), eine gemeinsame `.gitconfig` mit Workflow-Aliasen, die Starlark-Synchronisationskonfiguration (`sync.star`) sowie serverseitige Merge-Skripte. Das Klonen des Default Branch überträgt rund 20 KB und ist in Millisekunden abgeschlossen.

### 2. Der elternlose Trunk-Snapshot (`refs/trunk/main`)

`refs/trunk/main` verweist auf den vollständigen, vereinheitlichten Source Tree der gesamten Organisation (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), doch sein Commit-Objekt wird **ohne ein `-p`-Parent-Flag** erzeugt.

Da `refs/trunk/main` null Parents besitzt (`parents = []`), erfordert der Abruf keinerlei Commit-Graph-Aushandlung. Der Git-Server durchläuft keine Historie; er sendet lediglich den einzelnen Head-Commit und dessen aktuelle Verzeichnis-`tree`-Objekte. Historische Binärdateien oder gelöschte Dateien aus dem Vormonat sind von `refs/trunk/main` aus nicht erreichbar und werden niemals übertragen.

### 3. Die lineare Audit History (`refs/trunk/history`)

Entwickler benötigen bei der Untersuchung von Regressionen weiterhin `git blame` und `git log`. Jedes Mal, wenn eine Änderung landet, erstellt das Merge-Skript zwei Commit-Objekte, die auf **exakt denselben Root-`$NEW_TREE`-SHA-1-Hash** verweisen:

```bash
# Elternloser Snapshot-Commit für unmittelbare Depth-1-Workspace-Checkouts
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Über Parent verknüpfter Commit für lineares git log und git blame
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Das Vorhalten sowohl von `refs/trunk/main` als auch von `refs/trunk/history` verdoppelt den Speicherbedarf nicht. Da beide Commits auf denselben `$NEW_TREE`-Hash verweisen, dedupliziert der Content-Addressable Store von Git 100 % der `tree`- und `blob`-Objekte. Der zusätzliche Speicheraufwand für den elternlosen Snapshot beschränkt sich auf einen einzelnen 250-Byte-Commit-Header.

### 4. Isolierte Workspaces (`refs/ws/<actor>/<id>`)

Work-in-Progress-Branches werden nach `refs/ws/<actor>/<id>` statt nach `refs/heads/*` gepusht. Hundert Coding Agents können im Minutentakt Checkpoints sichern, ohne Branch-Dropdowns zu verunreinigen oder `git fetch` für menschliche Entwickler zu verlangsamen.

## Onboarding in vier Schritten: Funktionsweise von Sparse + Blobless Checkout

Mit diesem Referenz-Layout muss weder ein neuer Entwickler noch ein ephemerer Coding-Agent-Container eine eigene CLI oder einen FUSE-Treiber installieren. Das Onboarding erfolgt in vier Schritten mit Standard-Git und den Aliasen des Repositories:

```bash
# 1. Die 20 KB große Control Plane mit aktiviertem Blob Filtering und Sparse Mode klonen
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Repository-Aliase laden und refs/trunk/* einbinden
git config include.path ../.gitconfig
git trunk-init

# 3. Die für diese Aufgabe benötigten Domain-Verzeichnisse deklarieren
git sparse-checkout set net/relay ipc/codec

# 4. Einen isolierten Workspace auf Basis des neuesten Trunk-Snapshots erstellen
git ws-new alice/optimize-framing
```

Jeder Schritt ruft ausschließlich das Notwendige ab:

1. `git clone --filter=blob:none --sparse` lädt die 20 KB große Control Plane auf `refs/heads/main` herunter.
2. `git trunk-init` konfiguriert `+refs/trunk/*:refs/remotes/origin/trunk/*` und führt einen Blobless Fetch aus. Git lädt die `tree`-Metadaten für `refs/trunk/main` (typischerweise wenige Dutzend Kilobyte) und **null Datei-Blobs** herunter.
3. `git sparse-checkout set net/relay ipc/codec` weist den Cone-Mode Index Filter von Git an, ausschließlich das Root-Verzeichnis sowie diese beiden Subtrees zu materialisieren.
4. `git ws-new` wechselt zu einem neuen Branch, der auf `origin/trunk/main` basiert. Erst dann fordert Git bei Bedarf ausschließlich die `blob`-Objekte innerhalb von `net/relay` und `ipc/codec` an. Die verbleibenden 95 % des Monorepos werden niemals auf die Festplatte heruntergeladen.

### Zukunftsperspektive: Einbinden von `refs/trunk/main` als Virtual Filesystem (VFS)

Sparse Checkout in Kombination mit Blobless Clones deckt den täglichen Workflow ohne zusätzliche Client-Werkzeuge ab. Da `refs/trunk/main` bereits ein reiner Merkle Tree in einem Content-Addressable Store ist, bildet die Architektur zugleich eine unmittelbare Grundlage für ein optionales Userspace Virtual Filesystem (VFS) über FUSE unter Linux, FileProvider unter macOS oder ProjFS unter Windows:

1. **Unmittelbares Full-Tree-Mount**: Ein leichtgewichtiger lokaler Mount Daemon liest das Root-`tree`-Objekt von `refs/trunk/main` und projiziert die gesamte Verzeichnishierarchie des Monorepos in Millisekunden in das Arbeitsverzeichnis, sodass `git sparse-checkout set` entfällt.
2. **On-Demand Blob Faulting**: Dateiinhalte bleiben virtuell, bis ein Compiler, eine IDE oder ein Agent einen `open(2)`- oder `read(2)`-Systemaufruf absetzt. Daraufhin ruft der Daemon den entsprechenden SHA-1-`blob` vom CAS-Endpunkt ab und cacht ihn auf lokalem NVMe-Speicher.
3. **Copy-on-Write Overlay für Workspaces**: Lokale Änderungen werden in eine leichtgewichtige obere Overlay-Schicht geschrieben. Der Aufruf von `git ws-save` hasht ausschließlich die geänderten Pfade innerhalb dieses Overlays, schreibt die aktualisierten `blob`- und `tree`-Objekte und pusht den resultierenden Commit nach `refs/ws/<actor>/<id>`, ohne unveränderte Verzeichnisse zu durchsuchen.

## Das Changelist-Modell auf reinem Git: Serverseitiges In-Memory Landing

In einem traditionellen Git-Workflow erzeugt das Mergen eines Feature Branch entweder einen Merge Commit mit zwei Parents, wodurch die Historie nichtlinear wird, oder es zwingt Entwickler zu manuellem Rebasing und zu Wettläufen gegen gleichzeitige Pushes nach `main`.

Inspiriert vom Changelist-(CL-)Modell von `google3` repräsentiert jeder Workspace in unserer Architektur eine **einzelne atomare Änderung** gegenüber dem Trunk-Snapshot. Während der lokalen Arbeit in `ws/alice/optimize-framing` kann ein Entwickler oder Agent zehn inkrementelle Commits (`wip`, `fix tests`, `lint`) anlegen. Sobald die Änderung bereit zum Landing ist, verdichtet der Server das Workspace-Delta zu einer einzelnen linearen Trunk-Revision, ohne jemals ein Arbeitsverzeichnis auf dem CI Runner auszuchecken.

Nachfolgend wird gezeigt, wie das Landing-Skript (`land.sh`) mithilfe von Git-2.40+-Plumbing vollständig im Arbeitsspeicher ausgeführt wird:

```bash
# 1. Den Root-Snapshot-Commit ermitteln, von dem der Workspace abgezweigt wurde
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Den zusammengeführten Root Tree im Arbeitsspeicher ohne Working-Tree-Checkout berechnen
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

In Schritt 2 gilt:

- Unabhängig davon, wie viele lokale Commits auf dem Workspace-Branch erzeugt wurden, vergleicht das Skript lediglich drei Tree-Hashes: den ursprünglichen Basis-Snapshot (`$BASE_TREE`), den aktuellen Trunk-Snapshot (`$MAIN_TREE`) und den finalen Workspace Tree (`$WORK_TREE`).
- Falls `refs/trunk/main` in `//web/blog` fortgeschritten ist, während Alice `//net/relay` bearbeitet hat, berechnet `git merge-tree --write-tree` den kombinierten Root Tree `$NEW_TREE` in Millisekunden direkt im Git Object Store, ohne Dateien in das Dateisystem des Runners zu schreiben.
- Nachdem die nachstehenden Policy Checks erfolgreich abgeschlossen wurden, aktualisiert ein einzelnes `git push --atomic` mit `--force-with-lease` die Referenz `refs/trunk/main`, hängt einen linearen Commit an `refs/trunk/history` an, und der Landing-Trigger `refs/heads/land/<id>` wird gelöscht.

## Durchsetzung von Architekturgrenzen: Vierstufige Sichtbarkeit und hierarchische `OWNERS`

Die Konsolidierung von Quellcode in einem einzigen Repository funktioniert nur dann zuverlässig, wenn die Grenzen zwischen Domains mechanisch durchgesetzt werden, bevor ein Commit landen kann. Unmittelbar nachdem `git merge-tree --write-tree` den Tree `$NEW_TREE` erzeugt hat (und bevor `git push --atomic` den Trunk aktualisiert), führt unsere Policy Engine zwei O(delta)-Prüfungen über `git diff-tree "$MAIN_TREE" "$NEW_TREE"` aus.

### 1. Vierstufige Domain-Sichtbarkeit

Der Root Tree ist in vier Sichtbarkeitsstufen unterteilt:

| Verzeichnispräfix                                                                      | Stufe             | Zulässige Imports                                | Unzulässige Imports            | `OWNERS`-Gate              |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :------------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | Durchgesetzt               |
| `//third_party/*`                                                                      | External Vendor   | Eigenständig oder `//third_party/*`              | Alle Nicht-`third_party`-Domains | Durchgesetzt             |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | Durchgesetzt               |
| `//experimental/<actor>/*`                                                             | Sandbox           | Jedes Nicht-`corp`-Paket                         | `//corp/*`                     | Befreit (auto-genehmigt)   |

Versucht ein öffentliches Paket in `//web/*`, ein internes Paket aus `//corp/*` oder einen noch nicht graduierten Prototypen aus `//experimental/*` zu importieren, bricht der Landing Job ab, bevor `refs/trunk/main` berührt wird.

### 2. Hierarchische `OWNERS`-Prüfung ohne Gerrit-Server

Der Verifier setzt `OWNERS`-Dateien auf Verzeichnisebene mitsamt Vererbungsregeln durch:

- Für jeden zwischen `$MAIN_TREE` und `$NEW_TREE` geänderten Pfad wandert der Verifier vom Verzeichnis der Datei aufwärts bis zu `//OWNERS`.
- Jede `OWNERS`-Datei kann `set noparent` deklarieren, um vererbte Genehmigungen aus übergeordneten Verzeichnissen zu unterbinden, oder `per-file *.sql=@dba-team` nutzen, um Genehmigungen anhand eines Dateinamen-Globs einzugrenzen.
- **Anti-Tampering-Invariante**: Bestehende `OWNERS`-Dateien werden stets aus `$MAIN_TREE` (dem aktuellen Trunk Tree) gelesen, niemals aus `$NEW_TREE`. Ein nicht autorisierter Autor kann sich nicht selbst Berechtigungen erteilen, indem er `OWNERS` in demselben Workspace-Commit verändert.
- **Sandbox-Ausnahme**: Jeder Pfad unter `//experimental/<actor>/*` umgeht die `OWNERS`-Prüfungen, sodass Entwickler und Agents mit `git ws-exp <actor> <project>` frei prototypisieren und das Paket später mit `git ws-graduate` in eine Produktions-Domain überführen können.

## Code Review ohne Reibungsverluste: Ephemere PRs und Snapshot Diffs

Da `refs/heads/main` ausschließlich die Control Plane enthält und `refs/trunk/main` ein elternloser Commit ist, würde das Öffnen eines regulären GitHub Pull Request direkt von einem Workspace-Branch gegen `main` versuchen, nicht verwandte Historien zu vergleichen. Wir haben dieses Problem durch drei auf unterschiedliche Änderungsarten zugeschnittene Review-Workflows gelöst:

1. **Unmittelbare Two-Dot Workspace Diffs (`git ws-save` + Edge Diff Router)**
   Das Pushen eines Workspaces mit `git ws-save` macht `refs/ws/<actor>/<id>` über einen leichtgewichtigen Edge Worker zugänglich. Dieser Worker löst `refs/trunk/main` und die Workspace-Referenz in ihre jeweiligen Commit-SHAs auf und leitet auf die Two-Dot-Vergleichsansicht von GitHub (`/compare/<trunk-sha>..<ws-sha>`) weiter. Bei kleineren Patches oder von Agents generierten Änderungen können Reviewer den Diff prüfen und direkt in der Web-UI auf **Land** klicken.
2. **Ephemere GitHub Pull Requests (`git ws-pr`)**
   Für ein zeilenweises Review auf GitHub pusht `git ws-pr` den Root-Snapshot-Commit (`$(git rev-list --max-parents=0 HEAD)`) nach `refs/heads/base/<id>` und den Workspace-Tip nach `refs/heads/review/<id>`. Anschließend öffnet es einen GitHub Pull Request, der `review/<id>` mit `base/<id>` vergleicht. Da der Base Branch genau jenem Snapshot entspricht, von dem der Workspace abgezweigt wurde, zeigt der Reiter **Files changed** auf GitHub ausschließlich das Workspace-Delta an. Klickt der Reviewer auf **Merge pull request**, befördert ein Webhook den Head-Commit nach `refs/heads/land/<id>`, führt die In-Memory-Landing-Pipeline aus und löscht anschließend automatisch sowohl `refs/heads/base/<id>` als auch `refs/heads/review/<id>`.
3. **Externe Mirror Pull Requests**
   Open-Source-Mitwirkende müssen den Monorepo-Workflow niemals erlernen. Sie forken die eigenständigen Mirror-Repositories und öffnen dort wie gewohnt ihre Pull Requests.

### Änderungen, Patchsets und Approval Carry-Over

Ein Branch-Name kann eine Änderung nicht eindeutig identifizieren. Ein Agent kann seinen Branch umbenennen, den Tip nachbessern oder vor dem Landing mehrfach auf einen neueren Trunk rebasen. Wie in Gerrit identifiziert der Workflow eine Änderung über einen `Change-Id: I<40 hex>`-Trailer in der Commit-Nachricht des Tips. `git ws-save`, `git ws-pr` und `git ws-land` fügen den Trailer hinzu, sofern der Tip noch keinen besitzt, und behalten ihn andernfalls bei, sodass die ID Amends, Rebases und Umbenennungen überdauert. Der gelandete Trunk-Commit behält den Trailer und verzeichnet die Nummer seines Review Pull Request, sodass `git trunk-cl <number|Change-Id>` ihn in `refs/trunk/history` auffindet.

Jeder zur Review eingereichte Tip wird zu einem Patchset. `git ws-pr` pusht ihn neben den Review-Branches auf die unveränderliche Referenz `refs/ws/cl/<change-id>/<tip>`. Ein erneuter Aufruf von `git ws-pr` nach einem Amend oder einem `git ws-sync` fügt demselben Pull Request ein weiteres Patchset hinzu. `git ws-ps` listet die Patchsets der aktuellen Änderung auf, und `git ws-psdiff <a> <b>` gibt den Interdiff zwischen zwei von ihnen aus, sodass ein Reviewer nur das liest, was sich seit der letzten Runde geändert hat.

GitHub bindet eine Genehmigung an einen einzelnen Commit, weshalb jeder Rebase normalerweise ein neues Review erfordern würde. Die Landing-Pipeline akzeptiert jedoch auch eine Genehmigung, die für ein anderes Patchset derselben Änderung erteilt wurde, sofern beide Patchsets gegenüber ihrem jeweiligen Basis-Snapshot denselben Patch erzeugen. Hierzu vergleicht sie `git patch-id --verbatim` über den vollständigen Binär-Diff. Ein sauberer Rebase auf einen neueren Trunk landet ohne erneutes Review, während jede inhaltliche Bearbeitung, einschließlich einer Whitespace- oder Dateimodusänderung, eine neue Genehmigung erfordert.

## Bidirektionale O(delta)-Synchronisation und getrennte Produktions-Branches

Viele Organisationen veröffentlichen einzelne Pakete als eigenständige GitHub-Repositories, damit externe Nutzer mittels `go get`, `cargo install` oder eines Forks auf ein einzelnes Projekt zugreifen können, ohne das Monorepo zu berühren. Manche Projekte, etwa statische Blogs oder durch Releases abgesicherte Web-Anwendungen, pflegen zudem neben `main` einen separaten `production`-Branch.

Unsere Starlark-Synchronisations-Engine wickelt sowohl ausgehende Exporte als auch eingehende Beiträge in **O(delta)**-Zeit ab, also proportional zur Anzahl der in einem Commit geänderten Dateien statt zur Gesamtgröße des Monorepos:

- **Blobless Index Splicing**: Beim Einfügen oder Herauslösen des Subtrees eines Mirror-Repositories in beziehungsweise aus dem Root Tree des Monorepos setzt die Engine `GIT_NO_LAZY_FETCH=1` und führt `git update-index --index-info` gefolgt von `git write-tree --missing-ok` aus. Unveränderte Subtrees und Blobs bleiben über SHA-1 referenziert und werden niemals auf den CI Runner heruntergeladen.
- **Delta-Only Blob Prefetching**: Vor dem Pushen eines exportierten Commits in einen eigenständigen Mirror führt das Skript `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` aus und lädt über `git cat-file --batch` ausschließlich die alten und neuen Blobs der modifizierten Dateien vorab. Anschließend kann Git ein schlankes Delta Pack berechnen und binnen Sekunden in das Mirror-Repository pushen.
- **Bewahrung von Workflow- und Release-Branches**: Während des ausgehenden Exports bewahrt der Synchronizer das eigene Verzeichnis `.github/workflows/` jedes eigenständigen Repositories, sodass öffentliche CI Runner die Projekttests auf dem Mirror ausführen. Jeder Workflow in der Starlark-Konfiguration zielt auf einen expliziten Branch wie `main` ab, wodurch Release Gates für Repositories erhalten bleiben, die aus einem separaten `production`-Branch deployen. Landings aus dem Monorepo werden mit dem `main`-Branch des Mirrors synchronisiert, und automatisierte Metadaten- oder Übersetzungs-Commits auf `main` werden per Webhook zurück nach `refs/trunk/main` synchronisiert. Die Beförderung von `main` nach `production` bleibt ein expliziter Release-Schritt.

## Schlussbemerkungen

Diese Architektur behandelt den Object Store von Git als Content-Addressable Store, trennt `refs/heads/main` von `refs/trunk/main` und `refs/trunk/history`, identifiziert jede Änderung über eine `Change-Id` mit unveränderlichen Patchsets und führt Trees mittels `git merge-tree --write-tree` im Arbeitsspeicher zusammen. Der Onboarding-Aufwand wächst mit den Verzeichnissen, die eine Aufgabe erfordert, und der Aufwand für Landing sowie Mirror-Synchronisation wächst mit dem Umfang einer Änderung, nicht mit der Größe des Repositories.
