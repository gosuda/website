---
id: 773766eac9e6ff3c46bd686d78539aed
author: Lemon Mint
title: 'Repensando o Git Monorepo: Uma Arquitetura CAS-Native para Humanos e Coding Agents'
description: Como construir um monorepo zero-daemon e CAS-native sobre Git padrão utilizando trunk snapshots sem pais, referências de workspace isoladas, merge trees em memória, OWNERS hierárquico e sincronização de mirrors em O(delta).
language: pt
date: 2026-10-30T01:17:15.292299Z
path: /blog/posts/rethinking-the-git-monorepo-a-cas-native-architecture-for-humans-and-coding-agents-zfd3d7931
category: lowlevel
---

Toda organização de engenharia em crescimento eventualmente precisa escolher entre múltiplos repositórios e um único repositório. Ao iniciar com dezenas de repositórios pequenos, a rotina parece simples no princípio. Cada biblioteca dispõe de seu próprio issue tracker, de seu próprio CI pipeline e de um `git clone` que se conclui em segundos. Em seguida, altera-se uma struct em um pacote central de redes e despende-se o restante da tarde abrindo pull requests de atualização de versão em seis repositórios downstream, aguardando o esvaziamento das filas de CI em ordem topológica.

Ao mover tudo para um Git monorepo tradicional, troca-se a coordenação entre repositórios pelo tamanho do repositório. À medida que o histórico de commits se estende e os ativos binários se acumulam em revisões passadas, o `git fetch` torna-se lento. As working trees expandem-se até atingir gigabytes. Em pouco tempo, alguém sugere implantar um virtual filesystem daemon personalizado, um servidor dedicado de code review ou uma frota de remote build workers apenas para manter o desenvolvimento diário suportável.

Quando coding agents autônomos passam a integrar a equipe, ambos os modos de falha se agravam. Os polyrepos impedem que um agent visualize callers entre projetos e o forçam a alternar credenciais entre repositórios. Os monorepos tradicionais esgotam o disco do container e a largura de banda de rede do agent a cada inicialização de tarefa, enquanto agents concorrentes atuando sobre a mesma branch provocam incessantes rebase races.

Inspirados pela arquitetura `google3`, construímos alterações atômicas em single-trunk, sparse onboarding abaixo de um segundo, governança hierárquica via `OWNERS` e open-source mirrors independentes com Git plumbing padrão e object storage de commodity.

O projeto não requer um filesystem daemon personalizado nem um appliance de revisão de terceiros, pois trata o Git como um Content-Addressable Store (CAS) baseado em Merkle-tree.

## O Equívoco no Cerne dos Git Monorepos Lentos

Quando desenvolvedores se queixam de que o Git não escala para grandes monorepos, raramente estão atingindo um limite no object database do Git. Dentro de `.git/objects`, o Git armazena três primitivas imutáveis indexadas por seu hash de conteúdo SHA-1 (ou SHA-256):

1. **`blob`**: O conteúdo bruto em bytes de um único arquivo.
2. **`tree`**: Uma listagem de diretório que mapeia nomes de arquivos e permissões para hashes de `blob` ou de `tree` filhas.
3. **`commit`**: Um pequeno cabeçalho de texto (tipicamente de 200 a 300 bytes) que aponta para um único hash de `tree` raiz, zero ou mais hashes de `commit` pais e metadados de autoria.

Se um monorepo contém 50.000 arquivos e uma única linha é editada em um arquivo, o novo commit reutiliza os hashes exatos de `blob` e `tree` para os outros 49.999 arquivos.

Um Git monorepo tradicional parece pesado porque a convenção sobrecarrega uma única referência, `refs/heads/main`, com três funções conflitantes:

- Ela mantém a **árvore de diretórios unificada completa** de cada projeto.
- Ela carrega toda a **cadeia vinculada de commits históricos** desde o primeiro dia.
- Ela reside dentro de `refs/heads/*`, o namespace que os servidores Git anunciam e negociam por padrão em cada `git clone` e `git fetch`.

Toda vez que um desenvolvedor ou CI runner realiza o fetch de `refs/heads/main`, o cliente e o servidor negociam a alcançabilidade do commit graph através de milhares de revisões históricas. Se alguém cometeu acidentalmente um arquivo de 100 MB há três anos e o excluiu no dia seguinte, seu `blob` ainda permanece ligado a uma `tree` histórica alcançável a partir de `refs/heads/main`.

## Separando o Namespace de Referências

O wire protocol do Git anuncia apenas `refs/heads/*` e `refs/tags/*` durante um clone padrão. Referências sob namespaces personalizados, tais como `refs/trunk/*` ou `refs/ws/*`, residem exatamente no mesmo object store no servidor, beneficiam-se da mesma compressão delta de packfile e podem ser obtidas ou enviadas explicitamente, embora não imponham sobrecarga alguma aos clones padrão.

Dividir essas funções entre referências distintas em um único repositório elimina o gargalo:

```
refs/heads/main               Apenas control plane (~20 KB: regras, .gitconfig, configuração de sync, scripts)
refs/trunk/main               Commit snapshot sem pais apontando para a root tree unificada mais recente
refs/trunk/history            Cadeia linear de commits vinculados por pais compartilhando o SHA-1 exato da root tree
refs/ws/<actor>/<id>          Snapshots de workspace isolados (changelists) por desenvolvedor ou agent
refs/ws/cl/<change-id>/<tip>  Patchsets imutáveis: cada tip de uma alteração enviada para revisão
refs/heads/land/<id>          Gatilho efêmero de merge-queue excluído imediatamente após o landing
```

### 1. O Control Plane (`refs/heads/main`)

A branch padrão não contém código-fonte de aplicação. Ela rastreia apenas as regras operacionais do repositório (`AGENTS.md`, `README.md`), um `.gitconfig` compartilhado de aliases de workflow, a configuração de sincronização em Starlark (`sync.star`) e os scripts de merge server-side. Clonar a branch padrão transfere aproximadamente 20 KB e conclui-se em milissegundos.

### 2. O Trunk Snapshot sem Pais (`refs/trunk/main`)

`refs/trunk/main` aponta para a árvore de código-fonte completa e unificada de toda a organização (`//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*`, `//corp/*`, `//third_party/*`, `//experimental/*`), porém seu objeto commit é criado **sem a flag `-p` de pai**.

Como `refs/trunk/main` possui zero pais (`parents = []`), obtê-lo via fetch exige zero negociação de commit-graph. O servidor Git não percorre o histórico; ele envia apenas o único head commit e seus objetos `tree` de diretório atuais. Binários históricos ou arquivos excluídos do mês anterior são inalcançáveis a partir de `refs/trunk/main` e jamais são transferidos.

### 3. O Histórico Linear de Auditoria (`refs/trunk/history`)

Desenvolvedores ainda necessitam de `git blame` e `git log` ao investigar regressões. Toda vez que uma alteração realiza landing, o script de merge cria dois objetos commit apontando para o **mesmo hash SHA-1 exato da raiz `$NEW_TREE`**:

```bash
# Commit snapshot sem pais para checkouts instantâneos de workspace com profundidade 1
SNAP=$(git commit-tree "$NEW_TREE" -m "$RAW_MSG")

# Commit vinculado por pai para git log e git blame lineares
HIST=$(git commit-tree "$NEW_TREE" -p "$OLD_HIST" -m "$RAW_MSG")

git push --atomic origin \
  --force-with-lease="refs/trunk/main:${OLD_MAIN}" \
  --force-with-lease="refs/trunk/history:${OLD_HIST}" \
  "${SNAP}:refs/trunk/main" \
  "${HIST}:refs/trunk/history"
```

Manter tanto `refs/trunk/main` quanto `refs/trunk/history` não duplica o consumo de armazenamento. Como ambos os commits referenciam o hash idêntico `$NEW_TREE`, o content-addressable store do Git deduplica 100% dos objetos `tree` e `blob`. O custo adicional de armazenamento do snapshot sem pais corresponde a um único cabeçalho de commit de 250 bytes.

### 4. Workspaces Isolados (`refs/ws/<actor>/<id>`)

Branches de trabalho em progresso são enviadas para `refs/ws/<actor>/<id>` em vez de `refs/heads/*`. Uma centena de coding agents pode salvar checkpoints a cada minuto sem poluir as listas suspensas de branches nem tornar lento o `git fetch` para engenheiros humanos.

## Onboarding em Quatro Passos: Como Funciona o Checkout Sparse + Blobless

Com essa organização de referências, um novo desenvolvedor ou um container efêmero de coding agent não precisa instalar uma CLI personalizada nem um driver FUSE. O onboarding requer quatro passos com Git padrão e os aliases do repositório:

```bash
# 1. Clonar o control plane de 20 KB com filtragem de blobs e modo sparse habilitados
git clone --filter=blob:none --sparse https://github.com/example-org/monorepo.git
cd monorepo

# 2. Carregar os aliases do repositório e anexar refs/trunk/*
git config include.path ../.gitconfig
git trunk-init

# 3. Declarar os diretórios de domínio necessários para esta tarefa
git sparse-checkout set net/relay ipc/codec

# 4. Criar um workspace isolado baseado no trunk snapshot mais recente
git ws-new alice/optimize-framing
```

Cada passo obtém exclusivamente aquilo de que necessita:

1. `git clone --filter=blob:none --sparse` baixa o control plane de 20 KB em `refs/heads/main`.
2. `git trunk-init` configura `+refs/trunk/*:refs/remotes/origin/trunk/*` e executa um blobless fetch. O Git baixa os metadados de `tree` para `refs/trunk/main` (tipicamente algumas dezenas de kilobytes) e **zero file blobs**.
3. `git sparse-checkout set net/relay ipc/codec` instrui o filtro de índice em cone-mode do Git a materializar apenas o diretório raiz e essas duas subárvores.
4. `git ws-new` alterna para uma nova branch baseada em `origin/trunk/main`. O Git então solicita sob demanda apenas os objetos `blob` presentes em `net/relay` e `ipc/codec`. Os 95% restantes do monorepo jamais são baixados para o disco.

### Horizonte Futuro: Montando `refs/trunk/main` como um Virtual Filesystem (VFS)

O sparse checkout com blobless clones cobre os workflows diários sem ferramental adicional no cliente. Como `refs/trunk/main` já é uma Merkle tree pura em um Content-Addressable Store, a arquitetura também fornece uma base direta para um Virtual Filesystem (VFS) opcional em userspace via FUSE no Linux, FileProvider no macOS ou ProjFS no Windows:

1. **Montagem Instantânea da Árvore Completa**: Um daemon local leve de montagem lê o objeto `tree` raiz de `refs/trunk/main` e projeta toda a hierarquia de diretórios do monorepo no diretório de trabalho em milissegundos, eliminando a necessidade de executar `git sparse-checkout set`.
2. **Blob Faulting Sob Demanda**: Os conteúdos dos arquivos permanecem virtuais até que um compilador, IDE ou agent emita uma chamada de sistema `open(2)` ou `read(2)`. O daemon então obtém o `blob` SHA-1 correspondente a partir do endpoint CAS e o armazena em cache no armazenamento NVMe local.
3. **Overlay Copy-on-Write para Workspaces**: Edições locais são gravadas em uma camada superior leve de overlay. Executar `git ws-save` calcula o hash apenas dos caminhos modificados nessa camada de overlay, grava os objetos `blob` e `tree` atualizados e envia o commit resultante para `refs/ws/<actor>/<id>` sem percorrer diretórios inalterados.

## O Modelo Changelist em Git Puro: Server-Side Landing em Memória

Em um workflow Git tradicional, realizar o merge de uma feature branch ou cria um merge commit de dois pais, o que torna o histórico não linear, ou exige que os desenvolvedores executem rebase manualmente e disputem contra pushes concorrentes para `main`.

Inspirado pelo modelo de Changelist (CL) do `google3`, cada workspace em nossa arquitetura representa uma **única alteração atômica** em relação ao trunk snapshot. Enquanto trabalha localmente em `ws/alice/optimize-framing`, um desenvolvedor ou agent pode criar dez commits incrementais (`wip`, `fix tests`, `lint`). Quando a alteração está pronta para landing, o servidor condensa o delta do workspace em uma única revisão linear do trunk sem jamais realizar o checkout de um diretório de trabalho no CI runner.

A seguir apresenta-se como o script de landing (`land.sh`) é executado em memória utilizando plumbing do Git 2.40+:

```bash
# 1. Identificar o commit snapshot raiz a partir do qual o workspace se ramificou
BASE=$(git rev-list --max-parents=0 "$WORK_SHA")

BASE_TREE=$(git rev-parse "${BASE}^{tree}")
MAIN_TREE=$(git rev-parse "${OLD_MAIN}^{tree}")
WORK_TREE=$(git rev-parse "${WORK_SHA}^{tree}")

# 2. Calcular a root tree resultante do merge em memória sem checkout de working tree
if [ "$MAIN_TREE" = "$BASE_TREE" ]; then
  NEW_TREE="$WORK_TREE"
elif OUT=$(git merge-tree --write-tree --merge-base="$BASE_TREE" "$MAIN_TREE" "$WORK_TREE"); then
  NEW_TREE=$(head -n1 <<<"$OUT")
else
  echo "Merge conflict detected; run git ws-sync to rebase." >&2
  exit 1
fi
```

No passo 2:

- Independentemente de quantos commits locais foram criados na branch do workspace, o script compara apenas três hashes de árvore: o snapshot base original (`$BASE_TREE`), o trunk snapshot atual (`$MAIN_TREE`) e a árvore final do workspace (`$WORK_TREE`).
- Se `refs/trunk/main` avançou em `//web/blog` enquanto Alice editava `//net/relay`, `git merge-tree --write-tree` calcula a root tree combinada `$NEW_TREE` diretamente dentro do object store do Git em milissegundos, sem gravar arquivos no sistema de arquivos do runner.
- Após a aprovação nas verificações de política descritas a seguir, um único `git push --atomic` com `--force-with-lease` atualiza `refs/trunk/main` e acrescenta um commit linear a `refs/trunk/history`, enquanto o gatilho de landing `refs/heads/land/<id>` é excluído.

## Aplicando Fronteiras Arquiteturais: Visibilidade em Quatro Níveis e `OWNERS` Hierárquico

Consolidar código em um único repositório só funciona se as fronteiras entre domínios forem impostas mecanicamente antes que um commit possa realizar landing. Logo após `git merge-tree --write-tree` produzir `$NEW_TREE` (e antes que `git push --atomic` atualize o trunk), nosso motor de políticas executa duas verificações em O(delta) sobre `git diff-tree "$MAIN_TREE" "$NEW_TREE"`.

### 1. Visibilidade de Domínio em Quatro Níveis

A root tree é particionada em quatro níveis de visibilidade:

| Prefixo de Diretório                                                                   | Nível             | Imports Permitidos                               | Imports Proibidos              | Gate `OWNERS`          |
| :------------------------------------------------------------------------------------- | :---------------- | :----------------------------------------------- | :----------------------------- | :--------------------- |
| `//web/*`, `//net/*`, `//ipc/*`, `//storage/*`, `//crypto/*`, `//ai/*`, `//devtools/*` | Produção Pública  | Produção Pública, `//third_party/*`              | `//corp/*`, `//experimental/*` | Aplicado               |
| `//third_party/*`                                                                      | Fornecedor Externo| Autocontido ou `//third_party/*`                 | Todos os domínios não-`third_party` | Aplicado          |
| `//corp/*`                                                                             | Interno Privado   | Produção Pública, `//corp/*`, `//third_party/*`  | `//experimental/*`             | Aplicado               |
| `//experimental/<actor>/*`                                                             | Sandbox           | Qualquer pacote não-`corp`                       | `//corp/*`                     | Isento (autoaprovado)  |

Se um pacote público em `//web/*` tentar importar um pacote interno de `//corp/*` ou um protótipo não graduado de `//experimental/*`, o job de landing é abortado antes de alterar `refs/trunk/main`.

### 2. Verificação Hierárquica de `OWNERS` Sem um Servidor Gerrit

O verificador aplica arquivos `OWNERS` em nível de diretório com regras de herança:

- Para cada caminho modificado entre `$MAIN_TREE` e `$NEW_TREE`, o verificador percorre de baixo para cima desde o diretório do arquivo até `//OWNERS`.
- Qualquer arquivo `OWNERS` pode declarar `set noparent` para bloquear aprovações herdadas de diretórios pais, ou `per-file *.sql=@dba-team` para restringir aprovações por glob de nome de arquivo.
- **Invariante Anti-Adulteração**: Arquivos `OWNERS` existentes são sempre lidos a partir de `$MAIN_TREE` (a trunk tree atual), nunca a partir de `$NEW_TREE`. Um autor não aprovado não pode conceder permissão a si mesmo editando `OWNERS` no mesmo commit de workspace.
- **Isenção de Sandbox**: Qualquer caminho sob `//experimental/<actor>/*` ignora as verificações de `OWNERS` de modo que engenheiros e agents possam prototipar livremente com `git ws-exp <actor> <project>` e posteriormente graduar o pacote para um domínio de produção com `git ws-graduate`.

## Code Review Sem Atrito: PRs Efêmeros e Snapshot Diffs

Como `refs/heads/main` mantém apenas o control plane e `refs/trunk/main` é um commit sem pais, abrir um GitHub Pull Request padrão diretamente de uma branch de workspace para `main` tentaria comparar históricos não relacionados. Resolvemos esse problema com três workflows de revisão adaptados a diferentes tipos de alteração:

1. **Workspace Diffs Instantâneos de Dois Pontos (`git ws-save` + Edge Diff Router)**
   Enviar um workspace com `git ws-save` expõe `refs/ws/<actor>/<id>` por meio de um edge worker leve. Esse worker resolve `refs/trunk/main` e a referência do workspace para seus SHAs de commit e redireciona para a visualização de comparação de dois pontos do GitHub (`/compare/<trunk-sha>..<ws-sha>`). Para pequenos patches ou alterações geradas por agents, os revisores podem inspecionar o diff e clicar em **Land** diretamente na interface web.
2. **GitHub Pull Requests Efêmeros (`git ws-pr`)**
   Para revisão linha a linha no GitHub, `git ws-pr` envia o commit snapshot raiz (`$(git rev-list --max-parents=0 HEAD)`) para `refs/heads/base/<id>` e o tip do workspace para `refs/heads/review/<id>`. Em seguida, abre um GitHub Pull Request comparando `review/<id>` contra `base/<id>`. Como a branch base é o snapshot a partir do qual o workspace se ramificou, a aba **Files changed** do GitHub exibe apenas o delta do workspace. Quando o revisor clica em **Merge pull request**, um webhook promove o head commit para `refs/heads/land/<id>`, executa o pipeline de landing em memória e exclui automaticamente tanto `refs/heads/base/<id>` quanto `refs/heads/review/<id>`.
3. **Pull Requests de Mirrors Externos**
   Contribuidores open-source nunca precisam aprender o workflow do monorepo. Eles realizam forks e abrem pull requests contra os repositórios mirror independentes normalmente.

### Changes, Patchsets e Preservação de Aprovação

Um nome de branch não é capaz de identificar uma alteração. Um agent pode renomear sua branch, aplicar amend no tip ou executar rebase sobre um trunk mais recente diversas vezes antes do landing. Assim como no Gerrit, o workflow identifica uma alteração por meio de um trailer `Change-Id: I<40 hex>` na mensagem do commit tip. `git ws-save`, `git ws-pr` e `git ws-land` adicionam o trailer quando o tip não o possui e o preservam caso contrário, de modo que o identificador sobrevive a amends, rebases e renomeações. O commit que realizou landing no trunk mantém o trailer e registra o número de seu pull request de revisão, de modo que `git trunk-cl <number|Change-Id>` o localiza em `refs/trunk/history`.

Cada tip enviado para revisão torna-se um patchset. `git ws-pr` o envia para a referência imutável `refs/ws/cl/<change-id>/<tip>` ao lado das branches de revisão. Executar `git ws-pr` novamente após um amend ou um `git ws-sync` adiciona um patchset ao mesmo pull request. `git ws-ps` lista os patchsets da alteração atual e `git ws-psdiff <a> <b>` exibe o interdiff entre dois deles, permitindo que o revisor leia apenas o que mudou desde a última rodada.

O GitHub vincula uma aprovação a um único commit, de modo que cada rebase normalmente exigiria uma nova revisão. O pipeline de landing também aceita uma aprovação concedida a outro patchset da mesma alteração quando ambos os patchsets aplicam o mesmo patch sobre seus respectivos snapshots base. Ele compara `git patch-id --verbatim` sobre o diff binário completo. Um rebase limpo sobre um trunk mais recente realiza landing sem nova revisão, enquanto qualquer edição de conteúdo, incluindo alterações de espaço em branco ou de modo de arquivo, exige uma nova aprovação.

## Sincronização Bidirecional em O(delta) e Branches de Produção Separadas

Muitas organizações publicam pacotes individuais como repositórios GitHub independentes para que usuários externos possam executar `go get`, `cargo install` ou fazer fork de um único projeto sem interagir com o monorepo. Alguns projetos, como blogs estáticos ou aplicações web protegidas por release gates, também mantêm uma branch `production` separada ao lado de `main`.

Nosso motor de sincronização em Starlark trata tanto exportações outbound quanto contribuições inbound em tempo **O(delta)** proporcional aos arquivos modificados em um commit, em vez do tamanho do monorepo:

- **Blobless Index Splicing**: Ao inserir ou extrair a subárvore de um repositório mirror na root tree do monorepo ou a partir dela, o motor define `GIT_NO_LAZY_FETCH=1` e executa `git update-index --index-info` seguido de `git write-tree --missing-ok`. Subárvores e blobs inalterados permanecem referenciados por SHA-1 e jamais são baixados para o CI runner.
- **Prefetching de Blobs Apenas do Delta**: Antes de enviar um commit exportado para um mirror independente, o script executa `git diff-tree -r --diff-filter=AM "$ext_parent" "$export_tree"` e realiza o prefetch apenas dos blobs antigos e novos dos arquivos modificados via `git cat-file --batch`. O Git pode então calcular um thin delta pack e enviá-lo para o repositório mirror em segundos.
- **Preservação de Workflow e Release Branches**: Durante a exportação outbound, o sincronizador preserva o diretório `.github/workflows/` próprio de cada repositório independente para que CI runners públicos executem os testes do projeto no mirror. Cada workflow na configuração Starlark aponta para uma branch explícita, como `main`, o que preserva os release gates para repositórios que realizam deploy a partir de uma branch `production` separada. Os landings no monorepo são sincronizados com a branch `main` do mirror, e commits automatizados de metadados ou tradução em `main` são sincronizados de volta para `refs/trunk/main` via webhook. Promover `main` para `production` permanece uma etapa explícita de release.

## Considerações Finais

Essa arquitetura trata o object store do Git como um Content-Addressable Store, separa `refs/heads/main` de `refs/trunk/main` e `refs/trunk/history`, identifica cada alteração por meio de um `Change-Id` com patchsets imutáveis e realiza o merge de árvores em memória com `git merge-tree --write-tree`. O custo de onboarding cresce proporcionalmente aos diretórios que uma tarefa exige, e o custo de landing e sincronização de mirrors cresce proporcionalmente ao tamanho de uma alteração, não ao tamanho do repositório.
