---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Comparaison de la conception des langages dans les environnements de génération de code par LLM : coût d''abstraction et caractère explicite de Go'
description: Analyse des raisons pour lesquelles le polymorphisme orienté objet, le syntactic sugar et les arbres de modules complexes augmentent le coût d'inférence contextuelle des LLM, et examen des avantages de Go, doté d'un flux de contrôle explicite et d'une syntaxe simple, pour la génération de code par AI.
language: fr
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Langages modernes

Un langage moderne désigne un langage offrant une productivité, une stabilité, une sécurité et une maintenabilité supérieures à celles des langages du passé. Ces langages intègrent activement des techniques et des concepts récents, fournissant ainsi aux développeurs des outils de développement plus efficaces et plus sûrs. Parmi les langages modernes les plus représentatifs figurent Java, Rust, Python et TypeScript, qui présentent les caractéristiques suivantes.

### 1. Conception orientée objet ( OOP )

La plupart des langages modernes sont conçus autour de concepts orientés objet. L'orientation objet prend en charge des principes tels que l'encapsulation, l'héritage et le polymorphisme, et rend la structure d'un programme claire et flexible en décomposant un système complexe en petites unités d'objets. Cette approche est particulièrement efficace pour maîtriser les coûts et la charge de travail lors du développement de logiciels à grande échelle, ainsi que pour réduire les problèmes susceptibles de survenir durant la maintenance.

### 2. Syntactic sugar et expressions

Les langages modernes proposent divers mécanismes de syntactic sugar et de syntaxe fondée sur les expressions afin d'accroître la lisibilité du code et la productivité du développement. Des fonctionnalités telles que l'opérateur ternaire, les expressions lambda et le pattern matching permettent de réduire le boilerplate code, de rendre le code prévisible et d'améliorer la productivité des développeurs.

### 3. Système de modules

Les langages modernes permettent de diviser un programme en plusieurs unités distinctes et de les gérer grâce à un système de modules. Cela facilite la réutilisation du code ainsi que la gestion des dépendances, et simplifie la maintenance même lorsque la taille du projet augmente. Parmi les exemples représentatifs figurent Maven/Gradle pour Java, Cargo pour Rust et npm/yarn pour TypeScript.

### 4. Langage intermédiaire et machine virtuelle

Les langages modernes adoptent des langages intermédiaires et des machines virtuelles afin d'assurer l'indépendance vis-à-vis de la plateforme, l'optimisation des performances et la sécurité. Les exemples les plus notables comprennent JVM, LLVM, WASM et GraalVM.

## Le développement à l'ère de l'AI et les limites des langages modernes

Les langages modernes ont été conçus en partant du principe que les êtres humains rédigent la majeure partie du code. Naturellement, leur objectif est de réduire les tâches répétitives, d'accroître la productivité et de mettre en œuvre efficacement des logiciels de grande envergure grâce à une structure favorisant la collaboration entre développeurs. Cependant, à l'ère de l'AI, ce postulat s'effrite progressivement. Les outils basés sur l'AI tels que Copilot et Cody automatisent une grande partie de l'écriture du code, augmentant de manière spectaculaire le volume de code qu'un seul développeur peut produire. En conséquence, les caractéristiques des langages modernes qui étaient autrefois perçues comme des atouts deviennent peu à peu des inconvénients obsolètes.

### Conception orientée objet

L'AI peut analyser rapidement et avec précision une structure dans laquelle l'ensemble des informations est explicitement défini au sein d'une seule fonction ou d'un seul module. En revanche, à mesure que le contexte s'accroît, l'espace d'inférence s'élargit, ce qui réduit la productivité et la précision de l'AI. Le code écrit en OOP disperse la logique à travers plusieurs objets plutôt que de la centraliser en un seul endroit, ce qui finit par exiger davantage de contexte de la part de l'AI. Considérons le code ci-dessous.

```java
public class AnimalHandler {
    public void handle(Animal animal) {
        animal.speak();
    }
}

public class Main {
    public static void main(String[] args) {
        AnimalHandler handler = new AnimalHandler();

        Animal a1 = new Dog();
        Animal a2 = new Cat();
        Animal a3 = new Horse();

        handler.handle(a1);
        handler.handle(a2);
        handler.handle(a3);
    }
}
```

Dans le code ci-dessus, afin de déterminer le comportement effectif de la méthode speak(), l'AI doit répéter les inférences suivantes

1. De quelle classe concrète animal est-il une instance ?
2. Où est définie la méthode speak() redéfinie (override) dans cette classe ?
3. Où se trouvent les définitions des classes Dog et Cat, et quel est leur comportement interne ?
4. Existe-t-il une possibilité que les classes Dog et Cat soient redéfinies par d'autres classes ?

Ces informations ne sont pas regroupées dans un même fichier ni dans une même fonction ; elles ne peuvent être comprises qu'en parcourant les relations et la hiérarchie d'héritage entre les fichiers de classes. De plus, les éléments déterminés à l'exécution (runtime), tels que la reflection ou le dynamic loading, constituent pour l'AI de véritables boîtes noires, rendant leur analyse pratiquement impossible.

### Syntactic sugar et expressions

L'AI privilégie les comportements explicites aux comportements implicites, et préfère combiner des structures simples pour produire une réponse unique plutôt que de recourir à des structures complexes. À l'inverse, le syntactic sugar autorise des formulations variées dont le fonctionnement interne est souvent identique ou similaire. L'AI doit apprendre individuellement la signification de chacune de ces formulations, et peut éprouver des difficultés à déterminer la priorité quant à la syntaxe à recommander dans une situation donnée.

### Langage intermédiaire et machine virtuelle

L'AI est principalement entraînée à partir de code source. En revanche, dans un langage intermédiaire (bytecode), la sémantique telle que les noms de variables est supprimée lors du processus de compilation, et la machine virtuelle doit procéder à une réinterprétation au moment de l'exécution. Il s'agit là d'une tâche extrêmement difficile à comprendre ou à convertir pour l'AI. Par exemple, il est possible de demander à l'AI de convertir du code TypeScript en Go, mais convertir le bytecode de V8 engine en bytecode de JVM ou en langage machine est pratiquement impossible.

## Le véritable langage moderne de l'ère de l'AI

À travers ce qui précède, nous pouvons constater que les caractéristiques des langages modernes constituent en réalité des éléments obsolètes, inadaptés à l'ère de l'AI. Dès lors, quel langage peut devenir le langage moderne le plus approprié pour l'ère de l'AI ? La réponse peut être esquissée à partir des éléments que les langages modernes du passé avaient écartés. Un langage moderne de l'ère de l'AI doit

1. Disposer d'une syntaxe explicite et d'un flux naturel.
2. S'affranchir des structures OOP excessives pour adopter une structure plate et simple.
3. Plutôt que de recourir à du syntactic sugar ou à des patterns implicites superflus, construire diverses fonctionnalités uniquement à partir d'un ensemble restreint de keywords de base.
4. S'appuyer sur un build system simple et prévisible, plutôt que sur un build system complexe.

Le langage qui répond le mieux à ces critères est Golang. Le langage Go a été conçu de manière à permettre la mise en œuvre de la plupart des fonctionnalités pratiques grâce à un nombre minimal de keywords fondamentaux et à une combinaison simple de règles syntaxiques, tout en éliminant rigoureusement les abstractions superflues et les comportements implicites. Cette architecture s'avère avantageuse non seulement pour les développeurs, mais aussi pour l'AI lors de l'interprétation et de la génération de code.

Ainsi, les caractéristiques de Go, qui privilégient une structure prévisible et plate, un flux explicite et une syntaxe cohérente, s'accordent mieux avec un environnement de développement auquel l'AI participe activement que les langages modernes traditionnels conçus à l'échelle du développeur humain. La philosophie de conception conservatrice de Go, autrefois jugée dépassée, s'impose paradoxalement comme le choix le plus avant-gardiste à l'ère de l'AI.