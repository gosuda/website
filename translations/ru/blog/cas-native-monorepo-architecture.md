---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Переосмысление Git monorepo: архитектура на базе CAS для людей и coding agents'
description: Как построить monorepo с нулевым количеством демонов на базе CAS поверх стандартного Git с использованием snapshot-коммитов trunk без родителей, изолированных workspace references, in-memory merge trees, иерархических OWNERS и O(delta)-синхронизации mirror-репозиториев.
language: ru
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Каждая растущая инженерная организация рано или поздно встаёт перед выбором между множеством репозиториев и одним. Начните с десятков небольших репозиториев, и поначалу всё кажется простым. У каждой библиотеки есть собственный issue tracker, собственный CI pipeline и `git clone`, завершающийся за считанные секунды. Затем вы изменяете одну struct в базовом сетевом пакете и тратите остаток дня на открытие pull requests с повышением версий в шести зависимых репозиториях, ожидая, пока очереди CI очистятся в топологическом порядке.

Перенесите всё в традиционный Git monorepo, и вы обменяете координацию между репозиториями на размер репозитория. По мере того как история commit расширяется и бинарные ресурсы накапливаются в прошлых ревизиях, `git fetch` замедляется. Working trees разрастаются до гигабайтов. Вскоре кто-нибудь предлагает развернуть специализированный демон virtual filesystem, выделенный сервер code review или кластер удалённых build workers исключительно для того, чтобы сделать повседневную разработку приемлемой.

Когда к команде присоединяются автономные coding agents, оба сценария деградации усугубляются. Polyrepos скрывают от агента межпроектных вызывающих абонентов и вынуждают его жонглировать учётными данными между репозиториями. Традиционные monorepos перегружают диск контейнера агента и пропускную способность сети при каждой инициализации задачи, тогда как одновременная работа агентов в одной ветке порождает бесконечные rebase races.

Вдохновившись архитектурой `google3`, мы реализовали атомарные изменения в едином trunk, sparse onboarding за доли секунды, иерархическое управление `OWNERS` и автономные open-source mirrors с помощью стандартного Git plumbing и типового object storage.

Данный проект не требует ни специализированного демона filesystem, ни стороннего устройства code review, поскольку рассматривает Git как Content-Addressable Store (CAS) на основе Merkle-tree.

## Заблуждение, лежащее в основе медленных Git monorepos

Когда разработчики жалуются, что Git не масштабируется для крупных monorepos, они редко сталкиваются с ограничением в object database самого Git. Внутри `.git/objects` Git хранит три неизменяемых примитива, индексируемых по их хэшу содержимого SHA-1 (или SHA-256):

1. **`blob`**: необработанное байтовое содержимое отдельного файла.
2. **`tree`**: список каталогов, сопоставляющий имена файлов и права доступа с хэшами `blob` или дочерних `tree`.
3. **`commit`**: небольшой текстовый заголовок (обычно от 200 до 300 байт), указывающий на один корневой хэш `tree`, ноль или более родительских хэшей `commit` и метаданные автора.

Если monorepo содержит 50 000 файлов и вы редактируете одну строку в одном файле, новый commit повторно использует точные хэши `blob` и `tree` для остальных 49 999 файлов.

Традиционный Git monorepo ощущается тяжёлым, поскольку общепринятая практика перегружает одну reference, `refs/heads/main`, тремя конфликтующими задачами:

- Она удерживает **единое полное дерево каталогов** всех проектов.
- Она тянет за собой **всю связанную через родителей цепочку исторических commits** с самого первого дня.
- Она расположена внутри `refs/heads/*`: namespace, который серверы Git объявляют и согласовывают по умолчанию при каждом `git clone` и `git fetch`.

Каждый раз, когда разработчик или CI runner выполняет fetch `refs/heads/main`, клиент и сервер согласовывают достижимость графа commit по тысячам исторических ревизий. Если три года назад кто-то случайно закоммитил архив размером 100 MB и удалил его на следующий день, его `blob` по-прежнему остаётся привязанным к историческому `tree`, достижимому из `refs/heads/main`.

## Разделение пространства имён references

Wire protocol Git объявляет только `refs/heads/*` и `refs/tags/*` во время стандартного clone. References в пользовательских namespaces, таких как `refs/trunk/*` или `refs/ws/*`, располагаются в том же самом object store на сервере, используют то же самое packfile delta compression и могут быть явно fetched или pushed, однако не создают никаких накладных расходов при clones по умолчанию.

Разделение этих обязанностей между отдельными references в одном репозитории устраняет узкое место:

```
refs/heads/main               Только control plane (~20 KB: правила, .gitconfig, конфигурация sync, скрипты)
refs/trunk/main               Snapshot commit без родителей, указывающий на последнее объединённое корневое дерево
refs/trunk/history            Линейная цепочка commit с родительскими связями, разделяющая точный SHA-1 корневого дерева
refs/ws/<actor>/<id>          Изолированные workspace snapshots (changelists) для каждого разработчика или агента
refs/ws/cl/<change-id>/<tip>  Неизменяемые patchsets: каждый tip изменения, отправленный на review
refs/heads/land/<id>          Эфемерный триггер merge-queue, удаляемый сразу после landing
```

### 1. Control plane (`refs/heads/main`)

Ветка по умолчанию не содержит исходного кода приложений. Она отслеживает исключительно рабочие правила репозитория (`AGENTS.md`, `README.md`), общий `.gitconfig` с workflow aliases, конфигурацию синхронизации Starlark (`sync.star`) и серверные merge scripts. Клонирование ветки по умолчанию передаёт примерно 20 KB и завершается за миллисекунды.

### 2. Snapshot trunk без родителей (`refs/trunk/main`)

`refs/trunk/main` указывает на полное, объединённое дерево исходного кода всей организации (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), однако его объект commit создаётся **без флага родителя `-p`**.

Поскольку `refs/trunk/main` имеет ноль родителей (`parents = []`), его fetch не требует согласования графа commit. Сервер Git не обходит историю; он отправляет один головной commit и его текущие объекты каталогов `tree`. Исторические бинарные файлы или удалённые файлы прошлого месяца недостижимы из `refs/trunk/main` и никогда не передаются.

### 3. Линейная история аудита (`refs/trunk/history`)

Разработчикам по-прежнему нужны `git blame` и `git log` при расследовании регрессий. Каждый раз, когда изменение выполняет landing, merge script создаёт два объекта commit, указывающих на **абсолютно одинаковый корневой SHA-1 хэш `$NEW_TREE`**:

```bash
# Snapshot commit без родителей для мгновенных depth-1 workspace checkouts
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Commit с родительской ссылкой для линейных git log и git blame
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Одновременное хранение `refs/trunk/main` и `refs/trunk/history` не удваивает объём занимаемого хранилища. Поскольку оба commit ссылаются на идентичный хэш `$NEW_TREE`, content-addressable store Git выполняет дедупликацию 100% объектов `tree` и `blob`. Дополнительная стоимость хранения snapshot без родителей составляет один заголовок commit размером 250 байт.

### 4. Изолированные workspaces (`refs/ws/<actor>/<id>`)

Ветки в процессе разработки отправляются через push в `refs/ws/<actor>/<id>`, а не в `refs/heads/*`. Сотня coding agents может сохранять контрольные точки каждую минуту, не засоряя выпадающие списки веток и не замедляя `git fetch` для инженеров.

## Onboarding за четыре шага: как работает sparse + blobless checkout

С такой схемой references новому разработчику или эфемерному контейнеру coding-agent не требуется устанавливать пользовательский CLI или драйвер FUSE. Onboarding занимает четыре шага со стандартным Git и aliases репозитория:

```bash
# 1. Клонировать control plane размером 20 KB с включёнными фильтрацией blob и режимом sparse
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Загрузить aliases репозитория и подключить refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Объявить каталоги доменов, необходимые для этой задачи
git sparse-checkout set net/relay ipc/codec

# 4. Создать изолированный workspace от последнего snapshot trunk
git ws-new alice/optimize-framing
```

Каждый шаг извлекает только то, что необходимо:

1. `git clone --filter=blob:none --sparse` загружает control plane размером 20 KB в `refs/heads/main`.
2. `git trunk-init` настраивает `+refs/trunk/*:refs/remotes/origin/trunk/*` и выполняет blobless fetch. Git загружает метаданные `tree` для `refs/trunk/main` (обычно несколько десятков килобайт) и **ноль file blobs**.
3. `git sparse-checkout set net/relay ipc/codec` предписывает cone-mode index filter в Git материализовать только корневой каталог и эти два поддерева.
4. `git ws-new` переключается на новую ветку, берущую начало от `origin/trunk/main`. Затем Git запрашивает по требованию исключительно объекты `blob` внутри `net/relay` и `ipc/codec`. Оставшиеся 95% monorepo никогда не загружаются на диск.

### Перспектива развития: монтирование `refs/trunk/main` как Virtual Filesystem (VFS)

Sparse checkout с blobless clones покрывает повседневные workflows без дополнительного клиентского инструментария. Поскольку `refs/trunk/main` уже представляет собой чистое Merkle tree в Content-Addressable Store, архитектура также предоставляет прямую основу для опциональной userspace Virtual Filesystem (VFS) через FUSE на Linux, FileProvider на macOS или ProjFS на Windows:

1. **Мгновенное монтирование полного дерева**: легковесный локальный mount daemon считывает корневой объект `tree` из `refs/trunk/main` и проецирует всю иерархию каталогов monorepo в рабочий каталог за миллисекунды, устраняя необходимость выполнять `git sparse-checkout set`.
2. **Подкачка blob по требованию**: содержимое файлов остаётся виртуальным до тех пор, пока компилятор, IDE или агент не выполнит системный вызов `open(2)` или `read(2)`. Затем демон загружает соответствующий SHA-1 `blob` с конечной точки CAS и кэширует его в локальном хранилище NVMe.
3. **Copy-on-Write overlay для workspaces**: локальные правки записываются в легковесный верхний слой overlay. Выполнение `git ws-save` хэширует только изменённые пути в этом overlay, записывает обновлённые объекты `blob` и `tree` и отправляет полученный commit в `refs/ws/<actor>/<id>` без сканирования неизменённых каталогов.

## Модель changelist на чистом Git: server-side landing в памяти

В традиционном Git workflow слияние feature branch либо создаёт merge commit с двумя родителями, делая историю нелинейной, либо вынуждает разработчиков вручную выполнять rebase и конкурировать с одновременными pushes в `main`.

Вдохновлённый моделью Changelist (CL) из `google3`, каждый workspace в нашей архитектуре представляет собой **одно атомарное изменение** относительно snapshot trunk. Работая локально в `ws/alice/optimize-framing`, разработчик или агент может сделать десять инкрементальных commits (`wip`, `fix tests`, `lint`). Когда изменение готово к landing, сервер сворачивает delta рабочего пространства в одну линейную ревизию trunk без создания working directory на CI runner.

Ниже показано, как скрипт landing (`land.sh`) выполняется в памяти с использованием plumbing Git 2.40+:

```bash
# 1. Определить корневой snapshot commit, от которого ответвился workspace
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Вычислить объединённое корневое дерево в памяти без working tree checkout
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

На шаге 2:

- Независимо от количества локальных commits в ветке workspace, скрипт сравнивает только три хэша деревьев: исходный базовый snapshot (`$BASE_TREE`), текущий snapshot trunk (`$MAIN_TREE`) и итоговое дерево workspace (`$WORK_TREE`).
- Если `refs/trunk/main` продвинулся в `//web/blog`, пока Alice редактировала `//net/relay`, `git merge-tree --write-tree` вычисляет объединённое корневое дерево `$NEW_TREE` непосредственно внутри object store Git за миллисекунды, не записывая файлы в файловую систему runner.
- После успешного прохождения проверок политик ниже одна команда `git push --atomic` с `--force-with-lease` обновляет `refs/trunk/main`, добавляет один линейный commit в `refs/trunk/history`, а триггер landing `refs/heads/land/<id>` удаляется.

## Обеспечение архитектурных границ: четырёхуровневая видимость и иерархические `OWNERS`

Консолидация кода в одном репозитории работает лишь в том случае, если границы между доменами проверяются механически до того, как commit сможет выполнить landing. Сразу после того, как `git merge-tree --write-tree` формирует `$NEW_TREE` (и до того, как `git push --atomic` обновляет trunk), наш движок политик запускает две проверки сложности O(delta) по `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Четырёхуровневая видимость доменов

Корневое дерево разделено на четыре уровня видимости:

| Префикс каталога                                                                       | Уровень           | Разрешённые импорты                               | Запрещённые импорты           | Контроль `OWNERS`         |
| :------------------------------------------------------------------------------------- | :---------------- | :------------------------------------------------ | :---------------------------- | :------------------------ |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`              | `//corp/*`, `//experimental/*` | Применяется               |
| `//third_party/*`                                                                      | External Vendor   | Самодостаточные или `//third_party/*`             | Все домены, кроме `third_party` | Применяется               |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*`  | `//experimental/*`            | Применяется               |
| `//experimental/<actor>/*`                                                             | Sandbox           | Любой пакет, кроме `corp`                         | `//corp/*`                    | Исключение (автоодобрение) |

Если публичный пакет в `//web/*` пытается импортировать внутренний пакет из `//corp/*` или не прошедший graduation прототип из `//experimental/*`, задача landing прерывается до изменения `refs/trunk/main`.

### 2. Иерархическая проверка `OWNERS` без сервера Gerrit

Верификатор обеспечивает соблюдение файлов `OWNERS` на уровне каталогов с правилами наследования:

- Для каждого пути, изменённого между `$MAIN_TREE` и `$NEW_TREE`, верификатор проходит вверх от каталога файла до `//OWNERS`.
- Любой файл `OWNERS` может объявить `set noparent`, чтобы заблокировать унаследованные одобрения из родительских каталогов, или `per-file *.sql=@dba-team`, чтобы ограничить область одобрений по маске имени файла.
- **Инвариант защиты от подмены**: существующие файлы `OWNERS` всегда считываются из `$MAIN_TREE` (текущего дерева trunk), но никогда из `$NEW_TREE`. Неодобренный автор не может предоставить себе разрешение, отредактировав `OWNERS` в том же commit workspace.
- **Исключение для sandbox**: любой путь внутри `//experimental/<actor>/*` обходит проверки `OWNERS`, позволяя инженерам и агентам свободно прототипировать с помощью `git ws-exp <actor> <project>` и позднее переводить пакет в производственный домен с помощью `git ws-graduate`.

## Code review без лишнего трения: эфемерные PR и snapshot diffs

Поскольку `refs/heads/main` содержит только control plane, а `refs/trunk/main` является commit без родителей, открытие стандартного GitHub Pull Request напрямую из ветки workspace в `main` попыталось бы сравнить несвязанные истории. Мы решили эту задачу с помощью трёх review workflows, адаптированных к различным изменениям:

1. **Мгновенные two-dot workspace diffs (`git ws-save` + Edge Diff Router)**
   Отправка workspace через push с помощью `git ws-save` открывает доступ к `refs/ws/<actor>/<id>` через легковесный edge worker. Этот worker разрешает `refs/trunk/main` и workspace reference в их commit SHA и перенаправляет на two-dot compare view на GitHub (`/compare/<trunk-sha>..<ws-sha>`). Для небольших патчей или изменений, сгенерированных агентами, рецензенты могут изучить diff и нажать **Land** непосредственно в веб-интерфейсе.
2. **Эфемерные GitHub Pull Requests (`git ws-pr`)**
   Для построчного review на GitHub команда `git ws-pr` отправляет корневой snapshot commit (`$(git rev-list --max-parents=0 HEAD)`) в `refs/heads/base/<id>`, а tip рабочего пространства в `refs/heads/review/<id>`. Затем она открывает GitHub Pull Request, сравнивающий `review/<id>` с `base/<id>`. Поскольку базовой веткой является snapshot, от которого ответвился workspace, вкладка **Files changed** на GitHub отображает исключительно delta рабочего пространства. Когда рецензент нажимает **Merge pull request**, webhook повышает головной commit до `refs/heads/land/<id>`, запускает конвейер landing в памяти и автоматически удаляет как `refs/heads/base/<id>`, так и `refs/heads/review/<id>`.
3. **Внешние mirror Pull Requests**
   Участникам open-source не требуется изучать monorepo workflow. Они делают fork и открывают pull requests в автономных mirror-репозиториях в обычном режиме.

### Changes, patchsets и перенос одобрений

Имя ветки не может идентифицировать изменение. Агент может переименовать свою ветку, выполнить amend для tip или несколько раз сделать rebase поверх более нового trunk перед landing. Как и в Gerrit, workflow идентифицирует изменение по trailer `Change-Id: I<40 hex>` в сообщении коммита tip. Команды `git ws-save`, `git ws-pr` и `git ws-land` добавляют этот trailer, если у tip его нет, и сохраняют его в противном случае, благодаря чему идентификатор переживает amends, rebases и переименования. Прошедший landing commit в trunk сохраняет trailer и фиксирует номер своего review pull request, поэтому `git trunk-cl <number|Change-Id>` находит его в `refs/trunk/history`.

Каждый tip, отправленный на review, становится patchset. `git ws-pr` отправляет его в неизменяемую reference `refs/ws/cl/<change-id>/<tip>` рядом с ветками review. Повторный запуск `git ws-pr` после amend или `git ws-sync` добавляет patchset к тому же pull request. `git ws-ps` перечисляет patchsets текущего изменения, а `git ws-psdiff <a> <b>` выводит interdiff между двумя из них, благодаря чему рецензент читает только то, что изменилось с предыдущего раунда.

GitHub привязывает одобрение к одному конкретному commit, поэтому каждый rebase обычно требует нового review. Конвейер landing также принимает одобрение, выданное другому patchset того же изменения, если оба patchset вносят одинаковый патч относительно собственного базового snapshot. Он сравнивает `git patch-id --verbatim` по полному бинарному diff. Чистый rebase поверх более нового trunk проходит landing без повторного review, тогда как любое изменение содержимого, включая изменение пробельных символов или прав доступа файла, требует нового одобрения.

## Двусторонняя синхронизация O(delta) и отдельные ветки production

Многие организации публикуют отдельные пакеты как автономные репозитории GitHub, чтобы внешние пользователи могли выполнять `go get`, `cargo install` или делать fork одного проекта, не затрагивая monorepo. Некоторые проекты, такие как статические блоги или веб-приложения с release gates, также поддерживают отдельную ветку `production` наряду с `main`.

Наш движок синхронизации на Starlark обрабатывает как исходящие экспорты, так и входящие изменения за время **O(delta)**, пропорциональное количеству файлов, изменённых в commit, а не размеру monorepo:

- **Blobless index splicing**: при встраивании или извлечении поддерева mirror-репозитория в корневое дерево monorepo движок задаёт `GIT_NO_LAZY_FETCH=1` и выполняет `git update-index --index-info`, а затем `git write-tree --missing-ok`. Неизменённые поддеревья и blobs остаются со ссылками по SHA-1 и никогда не загружаются на CI runner.
- **Delta-only prefetching для blobs**: перед отправкой экспортированного commit в автономный mirror скрипт запускает `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` и предварительно загружает только старые и новые blobs изменённых файлов через `git cat-file --batch`. Затем Git может вычислить компактный delta pack и отправить его в mirror-репозиторий за секунды.
- **Сохранение workflows и release branches**: при исходящем экспорте синхронизатор сохраняет собственный каталог `.github/workflows/` каждого автономного репозитория, чтобы публичные CI runners выполняли тесты проекта на mirror. Каждый workflow в конфигурации Starlark нацелен на явную ветку, например `main`, что сохраняет release gates для репозиториев, разворачиваемых из отдельной ветки `production`. Landings в monorepo синхронизируются с веткой `main` на mirror, а автоматические commits метаданных или переводов в `main` синхронизируются обратно в `refs/trunk/main` через webhook. Продвижение `main` в `production` остаётся явным шагом релиза.

## Заключение

Данная архитектура рассматривает object store Git как Content-Addressable Store, отделяет `refs/heads/main` от `refs/trunk/main` и `refs/trunk/history`, идентифицирует каждое изменение посредством `Change-Id` с неизменяемыми patchsets и объединяет деревья в памяти с помощью `git merge-tree --write-tree`. Стоимость onboarding растёт пропорционально каталогам, необходимым для задачи, а стоимость landing и синхронизации mirrors растёт пропорционально размеру изменения, а не размеру репозитория.
