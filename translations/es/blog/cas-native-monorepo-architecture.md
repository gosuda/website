---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Reconsiderando el monorepo de Git: una arquitectura CAS-native para humanos y agentes de codificación'
description: Cómo construir un monorepo CAS-native sin daemon sobre Git estándar mediante snapshots de trunk sin padre, referencias de workspace aisladas, merge trees en memoria, OWNERS jerárquicos y sincronización de mirrors O(delta).
language: es
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Toda organización de ingeniería en crecimiento termina eligiendo entre múltiples repositorios o uno solo. Al comenzar con docenas de repositorios pequeños, la operativa resulta sencilla en un primer momento. Cada biblioteca dispone de su propio gestor de incidencias, su propio CI pipeline y un `git clone` que concluye en cuestión de segundos. Posteriormente, se modifica un `struct` en un paquete central de redes y se dedica el resto de la tarde a abrir pull requests de actualización de versión en seis repositorios dependientes, esperando a que las colas de CI se despejen en orden topológico.

Al trasladar todo a un monorepo tradicional de Git, la coordinación entre repositorios se intercambia por el tamaño del repositorio. A medida que el historial de commits se extiende y los activos binarios se acumulan en revisiones pasadas, `git fetch` se ralentiza. Los árboles de trabajo crecen hasta alcanzar varios gigabytes. Al poco tiempo, alguien propone desplegar un daemon de sistema de archivos virtual personalizado, un servidor dedicado de revisión de código o una flota de workers de compilación remotos únicamente para mantener soportable el desarrollo diario.

Cuando los agentes autónomos de codificación se incorporan al equipo, ambos modos de fallo se agravan. Los polyrepos impiden al agente observar a los invocadores entre proyectos y lo obligan a gestionar credenciales entre distintos repositorios. Los monorepos tradicionales saturan el disco del contenedor y el ancho de banda de red del agente en cada inicialización de tarea, mientras que los agentes concurrentes que operan sobre la misma rama generan interminables condiciones de carrera en los procesos de rebase.

Inspirados por la arquitectura `google3`, implementamos cambios atómicos sobre un único trunk, incorporación sparse en menos de un segundo, gobernanza jerárquica mediante `OWNERS` y mirrors independientes de código abierto utilizando únicamente Git plumbing estándar y almacenamiento de objetos de uso común.

Este diseño no requiere ni un daemon de sistema de archivos personalizado ni una solución de revisión de terceros, puesto que trata a Git como un Content-Addressable Store (CAS) basado en Merkle-tree.

## El concepto erróneo en el origen de la lentitud de los monorepos de Git

Cuando los desarrolladores señalan que Git no escala para grandes monorepos, rara vez se encuentran ante un límite de la base de datos de objetos de Git. Dentro de `.git/objects`, Git almacena tres primitivas inmutables indexadas por su hash de contenido SHA-1 (o SHA-256):

1. **`blob`**: El contenido bruto en bytes de un único archivo.
2. **`tree`**: Un listado de directorio que asigna nombres de archivo y permisos a hashes de `blob` o de `tree` secundarios.
3. **`commit`**: Un pequeño encabezado de texto (por lo general, de 200 a 300 bytes) que apunta a un único hash de `tree` raíz, a cero o más hashes de `commit` padre y a los metadatos del autor.

Si un monorepo contiene 50.000 archivos y se edita una sola línea en un archivo, el nuevo commit reutiliza exactamente los mismos hashes de `blob` y `tree` para los otros 49.999 archivos.

Un monorepo tradicional de Git resulta pesado debido a que la convención sobrecarga una única referencia, `refs/heads/main`, con tres responsabilidades en conflicto:

- Aloja la **totalidad del árbol de directorios unificado** de todos los proyectos.
- Arrastra consigo la **cadena completa de commits históricos enlazados a sus padres** desde el primer día.
- Reside dentro de `refs/heads/*`, el namespace que los servidores Git anuncian y negocian por defecto en cada `git clone` y `git fetch`.

Cada vez que un desarrollador o un CI runner ejecuta un fetch de `refs/heads/main`, el cliente y el servidor negocian la alcanzabilidad del grafo de commits a lo largo de miles de revisiones históricas. Si alguien incluyó accidentalmente en un commit un archivo comprimido de 100 MB hace tres años y lo eliminó al día siguiente, su `blob` continúa vinculado a un `tree` histórico alcanzable desde `refs/heads/main`.

## Separación del namespace de referencias

El wire protocol de Git únicamente anuncia `refs/heads/*` y `refs/tags/*` durante un clone estándar. Las referencias bajo namespaces personalizados, como `refs/trunk/*` o `refs/ws/*`, residen exactamente en el mismo object store en el servidor, se benefician de la misma compresión delta de los packfiles y pueden obtenerse o enviarse de forma explícita, aunque no imponen ningún overhead en los clones por defecto.

La división de estas funciones en referencias separadas dentro de un mismo repositorio elimina el cuello de botella:

```
refs/heads/main               Solo plano de control (~20 KB: reglas, .gitconfig, configuración de sincronización, scripts)
refs/trunk/main               Commit snapshot sin padre que apunta al último tree raíz unificado
refs/trunk/history            Cadena lineal de commits enlazados al padre que comparten exactamente el mismo SHA-1 del tree raíz
refs/ws/<actor>/<id>          Snapshots de workspace aislados (changelists) por desarrollador o agente
refs/ws/cl/<change-id>/<tip>  Patchsets inmutables: cada tip de un cambio enviado a revisión
refs/heads/land/<id>          Disparador efímero de la merge-queue eliminado inmediatamente tras el landing
```

### 1. El plano de control (`refs/heads/main`)

La rama por defecto no contiene código fuente de aplicaciones. Únicamente realiza el seguimiento de las reglas operativas del repositorio (`AGENTS.md`, `README.md`), un archivo `.gitconfig` compartido con alias de flujo de trabajo, la configuración de sincronización en Starlark (`sync.star`) y los scripts de merge del lado del servidor. Clonar la rama por defecto transfiere aproximadamente 20 KB y finaliza en milisegundos.

### 2. El snapshot del trunk sin padre (`refs/trunk/main`)

`refs/trunk/main` apunta al árbol de código fuente completo y unificado de toda la organización (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), pero su objeto commit se crea **sin el flag de padre `-p`**.

Debido a que `refs/trunk/main` tiene cero padres (`parents = []`), obtenerlo requiere cero negociación del grafo de commits. El servidor Git no recorre el historial; envía únicamente el commit principal y sus objetos `tree` de directorio actuales. Los binarios históricos o archivos eliminados del mes pasado no son alcanzables desde `refs/trunk/main` y nunca se transfieren.

### 3. El historial lineal de auditoría (`refs/trunk/history`)

Los desarrolladores continúan necesitando `git blame` y `git log` al investigar regresiones. Cada vez que un cambio realiza el landing, el script de merge crea dos objetos commit que apuntan **exactamente al mismo hash SHA-1 raíz `$NEW_TREE`**:

```bash
# Commit snapshot sin padre para checkouts instantáneos de workspace de profundidad 1
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Commit enlazado al padre para git log y git blame lineales
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Mantener tanto `refs/trunk/main` como `refs/trunk/history` no duplica el consumo de almacenamiento. Dado que ambos commits referencian el mismo hash `$NEW_TREE`, el content-addressable store de Git deduplica el 100% de los objetos `tree` y `blob`. El coste adicional de almacenamiento del snapshot sin padre equivale a un único encabezado de commit de 250 bytes.

### 4. Workspaces aislados (`refs/ws/<actor>/<id>`)

Las ramas de trabajo en curso se envían a `refs/ws/<actor>/<id>` en lugar de `refs/heads/*`. Cien agentes de codificación pueden guardar puntos de control cada minuto sin contaminar los menús desplegables de ramas ni ralentizar `git fetch` para los ingenieros humanos.

## Incorporación en cuatro pasos: cómo funciona el checkout sparse y blobless

Con esta disposición de referencias, un nuevo desarrollador o un contenedor efímero de agente de codificación no necesita instalar una CLI personalizada ni un controlador FUSE. La incorporación requiere cuatro pasos con Git estándar y los alias del repositorio:

```bash
# 1. Clonar el plano de control de 20 KB con filtrado de blobs y modo sparse habilitados
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Cargar los alias del repositorio y adjuntar refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Declarar los directorios de dominio necesarios para esta tarea
git sparse-checkout set net/relay ipc/codec

# 4. Crear un workspace aislado enraizado en el último snapshot del trunk
git ws-new alice/optimize-framing
```

Cada paso descarga únicamente lo necesario:

1. `git clone --filter=blob:none --sparse` descarga el plano de control de 20 KB en `refs/heads/main`.
2. `git trunk-init` configura `+refs/trunk/*:refs/remotes/origin/trunk/*` y ejecuta un fetch blobless. Git descarga los metadatos `tree` de `refs/trunk/main` (normalmente unas pocas decenas de kilobytes) y **cero blobs de archivo**.
3. `git sparse-checkout set net/relay ipc/codec` indica al filtro de índice cone-mode de Git que materialice únicamente el directorio raíz y esos dos subárboles.
4. `git ws-new` cambia a una nueva rama enraizada en `origin/trunk/main`. A continuación, Git solicita bajo demanda únicamente los objetos `blob` contenidos en `net/relay` e `ipc/codec`. El 95% restante del monorepo jamás se descarga al disco.

### Horizonte futuro: montaje de `refs/trunk/main` como un Virtual Filesystem (VFS)

El sparse checkout con clones blobless cubre los flujos de trabajo diarios sin herramientas cliente adicionales. Dado que `refs/trunk/main` ya constituye un Merkle tree puro dentro de un Content-Addressable Store, la arquitectura proporciona asimismo una base directa para un Virtual Filesystem (VFS) opcional en userspace mediante FUSE en Linux, FileProvider en macOS o ProjFS en Windows:

1. **Montaje instantáneo del árbol completo**: Un daemon de montaje local ligero lee el objeto `tree` raíz de `refs/trunk/main` y proyecta toda la jerarquía de directorios del monorepo en el directorio de trabajo en milisegundos, eliminando la necesidad de ejecutar `git sparse-checkout set`.
2. **Carga bajo demanda de blobs**: El contenido de los archivos permanece virtual hasta que un compilador, IDE o agente emite una llamada al sistema `open(2)` o `read(2)`. En ese momento, el daemon descarga el `blob` SHA-1 correspondiente desde el endpoint del CAS y lo almacena en caché en almacenamiento NVMe local.
3. **Overlay Copy-on-Write para workspaces**: Las ediciones locales se escriben en una capa overlay superior ligera. Al ejecutar `git ws-save`, únicamente se calcula el hash de las rutas modificadas en dicha overlay, se escriben los objetos `blob` y `tree` actualizados y se envía el commit resultante a `refs/ws/<actor>/<id>` sin examinar los directorios no modificados.

## El modelo Changelist sobre Git puro: landing en memoria del lado del servidor

En un flujo de trabajo tradicional de Git, fusionar una rama de funcionalidad o bien crea un merge commit de dos padres, lo cual vuelve no lineal el historial, o bien exige que los desarrolladores realicen rebases manuales y compitan contra pushes concurrentes a `main`.

Inspirado en el modelo Changelist (CL) de `google3`, cada workspace en nuestra arquitectura representa un **único cambio atómico** frente al snapshot del trunk. Mientras trabaja localmente en `ws/alice/optimize-framing`, un desarrollador o agente puede realizar diez commits incrementales (`wip`, `fix tests`, `lint`). Cuando el cambio está listo para el landing, el servidor condensa el delta del workspace en una única revisión lineal del trunk sin necesidad de realizar un checkout del directorio de trabajo en el CI runner.

A continuación se muestra cómo el script de landing (`land.sh`) se ejecuta en memoria utilizando plumbing de Git 2.40+:

```bash
# 1. Identificar el commit snapshot raíz desde el cual se ramificó el workspace
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Calcular el tree raíz fusionado en memoria sin un checkout del árbol de trabajo
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

En el paso 2:

- Con independencia de cuántos commits locales se hayan realizado en la rama del workspace, el script compara únicamente tres hashes de árbol: el snapshot base original (`$BASE_TREE`), el snapshot actual del trunk (`$MAIN_TREE`) y el árbol final del workspace (`$WORK_TREE`).
- Si `refs/trunk/main` avanzó en `//web/blog` mientras Alice editaba `//net/relay`, `git merge-tree --write-tree` calcula el tree raíz combinado `$NEW_TREE` directamente dentro del object store de Git en milisegundos, sin escribir archivos en el sistema de archivos del runner.
- Una vez superadas las comprobaciones de política detalladas a continuación, un único `git push --atomic` con `--force-with-lease` actualiza `refs/trunk/main` y añade un commit lineal a `refs/trunk/history`, eliminando el disparador de landing `refs/heads/land/<id>`.

## Cumplimiento de los límites arquitectónicos: visibilidad de cuatro niveles y `OWNERS` jerárquicos

Consolidar el código en un único repositorio solo resulta eficaz si los límites entre dominios se aplican mecánicamente antes de que un commit pueda incorporarse. Inmediatamente después de que `git merge-tree --write-tree` genere `$NEW_TREE` (y antes de que `git push --atomic` actualice el trunk), nuestro motor de políticas ejecuta dos comprobaciones O(delta) sobre `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Visibilidad de dominio de cuatro niveles

El árbol raíz se divide en cuatro niveles de visibilidad:

| Prefijo de directorio                                                                  | Nivel             | Importaciones permitidas                         | Importaciones prohibidas       | Control de `OWNERS`      |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :----------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Public Production | Public Production, `//third_party/*`             | `//corp/*`, `//experimental/*` | Obligatorio              |
| `//third_party/*`                                                                      | External Vendor   | Autocontenido o `//third_party/*`                | Todos los dominios no `third_party` | Obligatorio         |
| `//corp/*`                                                                             | Internal Private  | Public Production, `//corp/*`, `//third_party/*` | `//experimental/*`             | Obligatorio              |
| `//experimental/<actor>/*`                                                             | Sandbox           | Cualquier paquete no `corp`                      | `//corp/*`                     | Exento (autoaprobado)    |

Si un paquete público en `//web/*` intenta importar un paquete interno de `//corp/*` o un prototipo no graduado de `//experimental/*`, la tarea de landing se aborta antes de modificar `refs/trunk/main`.

### 2. Verificación jerárquica de `OWNERS` sin servidor Gerrit

El verificador aplica archivos `OWNERS` a nivel de directorio mediante reglas de herencia:

- Para cada ruta modificada entre `$MAIN_TREE` y `$NEW_TREE`, el verificador asciende desde el directorio del archivo hasta `//OWNERS`.
- Cualquier archivo `OWNERS` puede declarar `set noparent` para bloquear las aprobaciones heredadas de directorios superiores, o `per-file *.sql=@dba-team` para delimitar aprobaciones mediante un glob de nombre de archivo.
- **Invariante antimanipulación**: Los archivos `OWNERS` existentes se leen siempre desde `$MAIN_TREE` (el árbol actual del trunk), nunca desde `$NEW_TREE`. Un autor no autorizado no puede concederse permiso a sí mismo editando `OWNERS` en el mismo commit del workspace.
- **Exención de sandbox**: Cualquier ruta bajo `//experimental/<actor>/*` omite las comprobaciones de `OWNERS` para que ingenieros y agentes puedan crear prototipos libremente con `git ws-exp <actor> <project>` y graduar posteriormente el paquete a un dominio de producción con `git ws-graduate`.

## Revisión de código sin fricción: PRs efímeros y snapshot diffs

Debido a que `refs/heads/main` únicamente contiene el plano de control y `refs/trunk/main` es un commit sin padre, abrir un Pull Request estándar de GitHub directamente desde una rama de workspace hacia `main` intentaría comparar historiales no relacionados. Hemos resuelto esto mediante tres flujos de revisión adaptados a diferentes tipos de cambios:

1. **Workspace diffs instantáneos de dos puntos (`git ws-save` + Edge Diff Router)**
   Al enviar un workspace con `git ws-save`, se expone `refs/ws/<actor>/<id>` a través de un edge worker ligero. Este worker resuelve `refs/trunk/main` y la referencia del workspace a sus respectivos commit SHAs y redirige a la vista de comparación de dos puntos de GitHub (`/compare/<trunk-sha>..<ws-sha>`). Para parches pequeños o cambios generados por agentes, los revisores pueden inspeccionar el diff y hacer clic en **Land** directamente en la interfaz web.
2. **Pull Requests efímeros en GitHub (`git ws-pr`)**
   Para una revisión línea por línea en GitHub, `git ws-pr` envía el commit snapshot raíz (`$(git rev-list --max-parents=0 HEAD)`) a `refs/heads/base/<id>` y el tip del workspace a `refs/heads/review/<id>`. A continuación, abre un Pull Request en GitHub que compara `review/<id>` con `base/<id>`. Dado que la rama base es el snapshot del cual se ramificó el workspace, la pestaña **Files changed** de GitHub muestra exclusivamente el delta del workspace. Cuando el revisor hace clic en **Merge pull request**, un webhook promueve el commit principal a `refs/heads/land/<id>`, ejecuta el pipeline de landing en memoria y elimina automáticamente tanto `refs/heads/base/<id>` como `refs/heads/review/<id>`.
3. **Pull Requests de mirrors externos**
   Los colaboradores de código abierto nunca tienen que aprender el flujo de trabajo del monorepo. Hacen un fork y abren pull requests contra los repositorios mirror independientes de la manera habitual.

### Cambios, patchsets y arrastre de aprobaciones

Un nombre de rama no puede identificar un cambio. Un agente puede renombrar su rama, enmendar el tip o realizar un rebase sobre un trunk más reciente varias veces antes del landing. Al igual que en Gerrit, el flujo de trabajo identifica cada cambio mediante un trailer `Change-Id: I<40 hex>` en el mensaje del commit tip. `git ws-save`, `git ws-pr` y `git ws-land` añaden el trailer cuando el tip carece de él y lo conservan en caso contrario, de modo que el identificador sobrevive a enmiendas, rebases y cambios de nombre. El commit incorporado en el trunk conserva el trailer y registra el número de su pull request de revisión, por lo que `git trunk-cl <number|Change-Id>` lo encuentra en `refs/trunk/history`.

Cada tip enviado a revisión se convierte en un patchset. `git ws-pr` lo envía a la referencia inmutable `refs/ws/cl/<change-id>/<tip>` junto a las ramas de revisión. Ejecutar `git ws-pr` nuevamente tras un amend o un `git ws-sync` añade un patchset al mismo pull request. `git ws-ps` enumera los patchsets del cambio actual y `git ws-psdiff <a> <b>` imprime el interdiff entre dos de ellos, de modo que el revisor solo lee lo que cambió desde la última ronda.

GitHub vincula cada aprobación a un único commit, por lo que cada rebase normalmente exigiría una nueva revisión. El pipeline de landing también acepta una aprobación otorgada a otro patchset del mismo cambio cuando ambos patchsets aplican el mismo parche sobre su respectivo snapshot base. Para ello compara `git patch-id --verbatim` sobre el diff binario completo. Un rebase limpio sobre un trunk más reciente realiza el landing sin otra revisión, mientras que cualquier modificación de contenido, incluido un cambio en espacios en blanco o permisos de archivo, requiere una nueva aprobación.

## Sincronización bidireccional O(delta) y ramas de producción separadas

Muchas organizaciones publican paquetes individuales como repositorios independientes de GitHub para que los usuarios externos puedan ejecutar `go get`, `cargo install` o hacer fork de un único proyecto sin interactuar con el monorepo. Algunos proyectos, como blogs estáticos o aplicaciones web con control de lanzamientos, también mantienen una rama `production` separada junto a `main`.

Nuestro motor de sincronización en Starlark gestiona tanto las exportaciones salientes como las contribuciones entrantes en un tiempo **O(delta)** proporcional a los archivos modificados en un commit, en lugar del tamaño total del monorepo:

- **Empalme de índice blobless**: Al empalmar el subárbol de un repositorio mirror dentro o fuera del tree raíz del monorepo, el motor establece `GIT_NO_LAZY_FETCH=1` y ejecuta `git update-index --index-info` seguido de `git write-tree --missing-ok`. Los subárboles y blobs no modificados permanecen referenciados por SHA-1 y nunca se descargan al CI runner.
- **Precarga de blobs exclusivamente del delta**: Antes de enviar un commit exportado a un mirror independiente, el script ejecuta `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` y precarga únicamente los blobs antiguos y nuevos de los archivos modificados mediante `git cat-file --batch`. Git puede entonces calcular un delta pack compacto y enviarlo al repositorio mirror en segundos.
- **Preservación de workflows y ramas de lanzamiento**: Durante la exportación saliente, el sincronizador conserva el propio directorio `.github/workflows/` de cada repositorio independiente para que los CI runners públicos ejecuten las pruebas del proyecto en el mirror. Cada workflow de la configuración en Starlark apunta a una rama explícita como `main`, lo que preserva los controles de lanzamiento para repositorios que se despliegan desde una rama `production` separada. Los landings del monorepo se sincronizan con la rama `main` del mirror, y los commits automatizados de metadatos o traducciones en `main` se sincronizan de vuelta hacia `refs/trunk/main` mediante webhook. Promover `main` a `production` continúa siendo un paso de lanzamiento explícito.

## Conclusión

Esta arquitectura trata el object store de Git como un Content-Addressable Store, separa `refs/heads/main` de `refs/trunk/main` y `refs/trunk/history`, identifica cada cambio mediante un `Change-Id` con patchsets inmutables y fusiona árboles en memoria con `git merge-tree --write-tree`. El coste de incorporación crece en función de los directorios que necesita una tarea, y el coste de landing y sincronización de mirrors crece en función del tamaño del cambio, no del tamaño del repositorio.
