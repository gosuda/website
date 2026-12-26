---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Limites de la capacité de canal de Shannon et architecture de communication sémantique basée sur l'IA (Semantic Communication)
description: Examen des limites physiques de la capacité de canal selon le théorème de Shannon-Hartley, et présentation de la communication sémantique qui compresse les données transmises par unité de sens plutôt que par bit grâce à une base de connaissances partagée et des encodeurs/décodeurs sémantiques.
language: fr
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## La loi de Shannon

Les communications actuelles se sont développées sur la base de la loi de Shannon (Shannon's Law). Il s'agit d'une théorie permettant de déterminer les limites des communications réseau, et de nombreuses avancées ont visé à accroître la capacité maximale du canal définie dans l'équation ci-dessous. On peut citer à titre d'exemple des technologies telles que MIMO (Multiple Input Multiple Output). Ces technologies s'inscrivent dans l'effort visant à atteindre une capacité de canal supérieure en s'appuyant sur la théorie de Shannon.

La loi de Shannon est exprimée par l'équation suivante qui calcule la capacité de canal :

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Ces variables désignent respectivement la **capacité de canal (Channel Capacity)**, la **bande passante (Bandwidth)** et le **rapport signal sur bruit (Signal-to-Noise Ratio)**.
En termes plus accessibles, le **débit maximal de communication (C)** correspond au produit de la quantité totale de ressources fréquentielles physiques disponibles pour le système (B) par l'**efficacité (log₂(1 + S/N))**, qui indique combien de bits d'information peuvent être transportés par Hertz selon la qualité du signal (S/N).

À la suite de l'apparition de cette loi de calcul de la capacité de canal, l'industrie des télécommunications a concentré ses efforts sur l'augmentation de cette capacité. Ainsi, pendant environ 70 ans, la plupart des innovations dans le domaine des communications ont porté sur l'amélioration de la capacité de canal.

Cependant, à l'époque actuelle, les ressources de traitement ont considérablement progressé. Les communications sont passées de l'envoi de simple texte à la transmission de vecteurs spatiaux. Fractionner et transmettre de manière fiable l'ensemble de ces données commence à atteindre ses limites. Par exemple, les données générées par un véhicule autonome peuvent atteindre plusieurs téraoctets par jour, un volume qu'il est pratiquement impossible de supporter avec les réseaux de communication actuels. Résoudre ce problème simplement en posant davantage de câbles et en déployant plus d'antennes se heurte à des limites économiques et physiques.

C'est ainsi qu'est née la recherche sur un nouveau paradigme : au lieu de viser la transmission exacte de l'intégralité des bits, il s'agit d'introduire de l'intelligence au sein de la communication afin de ne transmettre que le contexte. (*Le concept lui-même existe depuis plusieurs décennies.) Cette évolution découle des progrès rapides des modèles intelligents récents et du besoin de communiquer des volumes de données toujours plus considérables.

Ce paradigme, consacré à l'échange de significations, est appelé Semantic Communication (communication sémantique).

## La communication sémantique (Semantic Communication)

Alors que les systèmes traditionnels transmettaient l'intégralité des données, la communication sémantique vise désormais à n'en transmettre que le sens essentiel, c'est-à-dire le **contexte**.

Cette problématique avait déjà été soulevée dans le modèle de communication de Shannon et Weaver, qui ont divisé la maturité de la communication en trois niveaux :

1. Problème technique : avec quelle précision les symboles (Symbols) peuvent-ils être transmis ? (Il s'agit du domaine central de la théorie de Shannon.)
2. Problème sémantique : avec quelle précision les symboles transmis véhiculent-ils le « sens » souhaité ?
3. Problème d'efficacité : dans quelle mesure le sens transmis influence-t-il efficacement le comportement du destinataire ?

Jusqu'à présent, le développement des télécommunications a quasiment résolu le problème technique ; il s'attache désormais à aborder les problèmes sémantiques et d'efficacité.

Pour illustrer la différence entre le niveau 1 et les niveaux 2 et 3 (communication sémantique), l'exemple de la maison en feu est fréquemment employé.

Une maison est en train de brûler.

Dans le paradigme de communication actuel, cette scène est numérisée en détail et transmise sous forme de photographie.

Dans la communication sémantique, au lieu d'envoyer l'ensemble des données descriptives telles que « de la fumée noire et des flammes s'échappent de la fenêtre », on ne transmet que le « sens » essentiel : « incendie détecté, intervention immédiate requise ». Cela permet d'omettre délibérément les informations superflues afin d'amener le destinataire à exécuter une action spécifique (intervenir).

Si les deux extrémités de la communication partagent la même base de connaissances dans le domaine de la lutte contre l'incendie, le volume de données transmis nécessaire à l'évaluation de la situation peut être réduit de manière spectaculaire.

Bien qu'il s'agisse d'un paradigme de communication, la logique centrale d'encodage et de décodage de la communication sémantique s'exécute au niveau de la couche applicative. Du côté émetteur, un encodeur sémantique convertit les données brutes en données sémantiques ; du côté récepteur, un décodeur sémantique les transforme en un format exploitable par le système en aval. Les deux entités prendront probablement la forme de modèles d'inférence partageant la même base de connaissances, rendant ainsi possible l'échange sémantique sans transfert massif de données.

Naturellement, ce paradigme repose sur la maturité acquise du paradigme de communication traditionnel. Il faut d'abord pouvoir transmettre techniquement les symboles avec exactitude, un niveau de maturité déjà atteint. L'enjeu principal consiste désormais à déterminer dans quelle mesure les symboles transmis véhiculent et permettent d'interpréter correctement la sémantique de l'information, un domaine dont la recherche ne fait que commencer.

Toutefois, contrairement aux systèmes de communication syntaxiques traditionnels, un système fondé sur le contexte sémantique fait reposer sa **fiabilité (reliability)** sur l'IA, ce qui engendre un risque élevé de dysfonctionnements. Même avec une base de connaissances (Knowledge Base) identique, des interprétations divergentes peuvent émerger de l'opacité inhérente à la boîte noire des modèles.

## Épilogue

Il est avancé que la 6G (sixième génération de télécommunications mobiles) intégrera cette communication sémantique afin d'établir une infrastructure Internet intelligente. Néanmoins, on peut s'interroger sur les raisons pour lesquelles un paradigme opérant au-dessus de la couche applicative devient un sujet de recherche pour les opérateurs de télécommunications mobiles. Selon mon intuition, le rôle des opérateurs consiste à garantir le premier niveau de maturité en assurant la transmission technique exacte des symboles et des bits, tandis que la communication sémantique relève déjà du domaine des applications.

Par ailleurs, dans un domaine tel que les télécommunications où la fiabilité constitue une valeur fondamentale, il existe également des doutes quant à la viabilité de ce nouveau paradigme. Je partage moi-même ces réserves et adopte personnellement une position plutôt sceptique.

Néanmoins, si j'ai choisi de rédiger cet article, c'est parce que l'évolution du prochain paradigme des communications mobiles se dessine sous une forme particulièrement intéressante. L'adoption de l'Internet par satellite pour étendre la capacité de canal est déjà pratiquement acquise avec l'émergence de Project Kuiper et de Starlink, et les tentatives visant à dépasser de manière inédite les limites imposées par la loi de Shannon s'avèrent tout à fait fascinantes.