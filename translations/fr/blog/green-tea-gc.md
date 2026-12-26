---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: GreenTea GC, le répit d'une tasse de thé vert que le runtime Go s'apprête à vous dérober
description: Le nouveau GreenTea GC de Go améliore les performances en accroissant l'efficacité du GC pour les petits objets grâce à une approche fondée sur les memory spans. Nous examinons les problématiques du GC existant ainsi que les avantages du GreenTea GC.
language: fr
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Pourquoi un nouveau GC voit-il encore le jour

### Pourquoi le GC existant pose problème

Le GC actuel de Go peut être décrit selon les caractéristiques suivantes :

- concurrent tri-color mark and sweep
  - Il suit l'état des objets à l'aide de trois couleurs (blanc, gris et noir).
    - Blanc : objets qui n'ont pas encore été visités
    - Gris : objets visités dont tous les objets enfants n'ont pas encore été visités
    - Noir : objets dont l'ensemble des objets enfants ont été visités
    - À l'issue du parcours, tous les objets blancs sont collectés.
  - Il emploie une Write Barrier afin de protéger la mémoire nouvellement allouée pendant le cycle de GC.
    - Le temps nécessaire à l'activation et à la désactivation de la Write Barrier représente une part considérable de ce que l'on appelle communément Stop-The-World (ci-après STW).
  - Ce processus s'exécute de manière concurrente.
- No Compaction
  - Le GC de Go n'effectue pas de compaction.
  - Une fragmentation de la mémoire peut dès lors survenir.
    - Toutefois, pour les objets d'une taille inférieure ou égale à 32 kb, la fragmentation est minimisée grâce au cache per-P de l'Allocator mémoire du langage Go.
- Non-Generational
  - Le GC de Go ne gère pas les objets par génération.
  - Tous les objets appartiennent à une génération unique.
- Escape Analysis
  - Go détermine, par le biais de l'Escape Analysis, si un objet est alloué sur le heap ou sur la stack.
  - De manière approximative, l'utilisation d'un dangling pointer ou d'une interface entraîne une allocation sur le heap.

### L'élément déterminant

Le point essentiel est que le GC de Go explore l'ensemble des objets à partir des roots afin d'exécuter le marquage tri-color. En une seule phrase, ce processus peut être qualifié d'`algorithme de parcours concurrent de graphe en tri topologique`. Cependant, chaque objet est fortement susceptible de résider dans une zone mémoire distincte. Pour illustrer ce phénomène de manière directe :

1. Considérons deux zones mémoire distantes d'environ 32 MB l'une de l'autre.
2. Cinq objets sont répartis dans ces deux zones mémoire.
   1. Les objets A, B et C se trouvent dans la zone 1.
   2. Les objets D et E se trouvent dans la zone 2.
3. L'ordre des références entre les objets est `A -> D -> B -> E -> C`.
4. Lorsque le GC démarre, il visite successivement A, puis D, puis B, puis E et enfin C.
5. Dès lors que A et D résident dans des zones mémoire distinctes, le passage de la visite de A à celle de D impose un déplacement vers une autre zone mémoire.
6. Ce mécanisme engendre un coût dit de saut mémoire, impliquant le changement de zone mémoire et le chargement de nouvelles cache lines. Une part substantielle du temps CPU consommé par l'application peut ainsi être allouée à ces opérations de GC.
7. Ce coût persiste tout au long de l'exécution du GC.

### Dès lors, quel est le problème ?

Un tel comportement du GC s'avère particulièrement défavorable dans les scénarios suivants :

- Nombre élevé de cœurs et grande quantité de mémoire
  - Le GC de Go s'exécute par défaut de manière concurrente.
  - Néanmoins, lorsque l'espace mémoire est vaste et que les objets sont dispersés, plusieurs cœurs explorent simultanément des zones mémoire variées.
  - Dans ce contexte, si le bus entre le CPU et la mémoire n'est pas suffisamment dimensionné, la bande passante mémoire peut constituer un goulot d'étranglement.
  - En outre, en raison de la distance physique réelle, chaque opération de parcours est susceptible d'entraîner une latence relativement importante.
- Présence massive de petits objets
  - Si vous exploitez en Go des arbres ou des graphes présentant une grande profondeur ou un nombre élevé d'enfants, le GC doit parcourir l'intégralité de ces objets.
  - Si, durant ce processus, les objets sont dispersés dans des zones mémoire distinctes, la latence décrite au premier point se manifeste.
  - De plus, lorsque les petits objets sont nombreux, le GC devant tous les inspecter, les cœurs CPU consacrent une part très importante de leur capacité de calcul à l'exécution du GC.

Afin de remédier à ces problèmes, l'équipe Golang a annoncé le GreenTea GC.

## Vous n'aurez plus le loisir de déguster votre thé vert

### Ce qui vous prive de ce thé vert

Le domaine jugé le plus propice à l'application rapide d'une solution au GC existant semble être la localité mémoire. Autrement dit, il s'agit de rapprocher physiquement les objets les uns des autres afin de minimiser les sauts mémoire. Toutefois, il est impossible d'imposer des schémas de programmation aux développeurs, et l'allocation des objets demeure imprévisible selon les workflows.

C'est probablement pour cette raison que l'équipe Golang a opté pour le **Memory Span**.

### Qu'est-ce qu'un Memory Span ?

Un Memory Span consiste à allouer une zone mémoire relativement vaste destinée à recevoir l'allocation de petits objets. Le nouveau GC, baptisé GreenTea GC, procède alors au ramasse-miettes sur ces Memory Spans. Son fonctionnement détaillé demeure quasiment identique à celui du Tri-Color Mark and Sweep existant.

### Fonctionnement du GreenTea GC

Tout d'abord, le GreenTea GC alloue un Memory Span. Comme évoqué précédemment, sa taille est relativement conséquente et s'élève à 8KiB. À l'intérieur de celui-ci peuvent être alloués des objets d'une taille maximale de 512 bytes. Cela correspond précisément à l'ordre de grandeur d'un nœud d'arbre ou de graphe pris en exemple, ou encore d'une structure classique s'échappant vers le heap, qui dépasse rarement cette limite. Chaque fois qu'un objet de 512 bytes ou moins s'échappe vers le heap, il est placé dans ce Memory Span ; lorsque ce dernier est plein, un nouveau Memory Span est alloué.

Ensuite, lorsqu'un cycle de GC se déclenche, le GreenTea GC place ces Memory Spans dans une file d'attente afin de les inspecter séquentiellement. Durant ce processus, le GreenTea GC repose sur un ordonnancement très similaire au modèle GMP existant. Des mécanismes tels que le work stealing y sont également implémentés. En tout état de cause, un worker qui extrait un Memory Span de la file inspecte les objets internes contenus dans le Memory Span qui lui a été assigné. Le Tri-Color Mark and Sweep est employé à l'identique lors de cette étape.

### Quels en sont les avantages ?

À ce stade, la différence majeure avec le GC existant tient en un seul point : l'unité de traitement atomique du GC passe de l'**objet** au **Memory Span**. De ce fait, le GC bénéficie des avantages suivants :

- Localité mémoire : les objets étant regroupés au sein d'un même Memory Span, les sauts mémoire lors de leur parcours sont réduits au minimum. Le cache CPU peut ainsi être exploité de manière optimale.
- Amélioration des performances du GC : en exécutant la collecte à l'échelle du Memory Span, le GC opère plus efficacement dans les environnements multicœurs.
- Optimisation de l'allocation mémoire : les Memory Spans étant alloués selon une taille fixe, le surcoût lié à l'allocation de petits objets diminue et le risque de fragmentation est réduit. Cela accroît l'efficacité de la libération mémoire.

En résumé, nous pouvons désormais allouer plus fréquemment et avec davantage de sérénité des objets d'une taille inférieure ou égale à 512 bytes.

Certains cas d'usage demeurent toutefois particulièrement avantageux :

- Structures en arbre ou en graphe : lorsque le fan-out est élevé et que les mutations sont peu fréquentes
  - B+ tree, Trie, AST (Abstract Syntax Tree)
  - Structures de données favorables au cache
- Traitement par lots : workflows impliquant l'allocation massive de petites données
  - Nombreux petits objets générés par le parsing JSON
  - Objets DAO issus des jeux de résultats de bases de données

Dans ces situations, le GreenTea GC est susceptible d'offrir de meilleures performances que le GC existant. Cela ne s'applique néanmoins pas à tous les cas, et en particulier lorsque les objets demeurent dispersés dans différentes zones mémoire, il reste difficile d'escompter un gain de performance spectaculaire.

## En conclusion

L'équipe Golang semble envisager une amélioration continue du GC sur le long terme. Ce GreenTea GC peut être considéré comme une évolution mineure dans un périmètre restreint et ne remplace pas le GC existant. Il constitue néanmoins un cas d'étude instructif permettant d'entrevoir les problématiques auxquelles l'équipe Golang est confrontée ou qu'elle anticipe. Bien que le problème soit étonnamment complexe, la tentative de le résoudre par l'ajout d'un concept relativement simple s'avère particulièrement remarquable. Il s'agit, à titre personnel, d'une approche fort intéressante.

Le GreenTea GC est une fonctionnalité expérimentale introduite à partir de Go 1.25. Elle peut être activée en définissant la variable d'environnement `GOEXPERIMENT=greenteagc`. Cette fonctionnalité demeurant expérimentale, des tests approfondis sont indispensables avant tout déploiement en environnement de production.

## Références

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
