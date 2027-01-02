---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Pourquoi nous avons besoin de la programmation offensive
description: Comment la programmation défensive prématurée fige des formes de système défaillantes, pourquoi l'IA réduit le coût de la construction de murs défensifs qui freinent le progrès, et comment séparer l'exploration des invariants life-or-death.
language: fr
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Programmation défensive

Le génie logiciel évolue de manière défensive depuis des décennies. Nous ajoutons des tests, définissons des interfaces, séparons les responsabilités, préservons la rétrocompatibilité et nous prémunissons contre les défaillances. La plupart des ingénieurs considèrent ces habitudes comme une discipline professionnelle élémentaire, et une grande partie de cette sagesse est née de pannes réelles. Récemment, cependant, je ne cesse de me demander si cette habitude résout encore nos problèmes, ou si elle n'est pas devenue discrètement notre principal obstacle.

## Programmation défensive et responsabilité

Pourquoi la programmation défensive l'emporte-t-elle toujours au sein des organisations ? Je pense qu'une large part de la réponse tient à la question de la responsabilité individuelle.

Les organisations répugnent à confier des décisions de jugement majeures entre les mains d'une seule personne. Si un individu prend une décision et que celle-ci échoue, l'ingénieur concerné et le responsable qui lui a délégué cette décision sont tous deux exposés. Les procédures semblent plus sûres que les personnes. Multipliez les règles, ajoutez suffisamment de validations et réduisez la marge de discrétion, et vous obtiendrez un résultat prévisible, quelle que soit la personne assise à ce poste.

Renoncer au jugement est également rationnel pour l'ingénieur. Dites « cette règle n'est pas nécessaire ici », et la moindre défaillance retombera entièrement sur vous. Suivez le manuel, et même un mauvais résultat sera absorbé par le processus.

Jusqu'à un certain point, cette réaction est compréhensible. Après une panne causée par une mauvaise gestion d'exception, la codification d'une règle prévient la répétition exacte de la même erreur. Le problème commence lorsque nous oublions que le risque se répartit sur un large spectre. Appliquer des règles défensives uniformes à chaque modification après un seul incident revient à traiter de la même façon une gêne mineure et une défaillance catastrophique. La défense cesse alors de gérer le risque et commence à se substituer à la réflexion. Chaque règle protège davantage les individus contre le blâme, tout en rendant le système plus difficile à faire évoluer.

## Programmation défensive et forme du système

La défense prématurée a un autre coût, moins souvent évoqué. Lorsque nous commençons à construire un système, nous ne connaissons pas encore sa forme appropriée. Chaque frontière de module, chaque interface et chaque répartition des responsabilités relève de l'hypothèse. Si l'on construit de manière défensive dès le premier jour, les tests, les abstractions et les habitudes opérationnelles se figent autour de cette hypothèse initiale, comme du béton. Lorsque l'on réalise qu'une frontière est erronée, une part trop importante du code la suppose déjà. Les couches défensives protègent une mauvaise forme avec la même fidélité qu'une bonne.

## IA et murs défensifs

La défense était autrefois coûteuse. Écrire des gardes exhaustives demandait de réels jours d'ingénierie, ce qui obligeait les équipes à choisir leurs combats et maintenait des bases de code relativement légères. Puisqu'il était impossible de tout défendre, on défendait ce qui comptait le plus.

L'IA fait rapidement chuter le coût du code défensif. Une fois une structure de base établie, la génération de tests unitaires, l'énumération des cas limites, l'ajout de contrôles d'entrée, l'écriture de fuzzers et la mise en place de la télémétrie deviennent tous peu coûteux.

Parallèlement, le code généré par l'IA laisse subsister de nombreuses failles subtiles. Vous examinez une fonction générée et vous demandez si elle a réellement traité tous les cas ; vous réclamez donc davantage de validations, de replis et de gardes. Chaque nouvelle ligne de logique arrive enveloppée de son propre mur défensif.

La progression s'enlise au sein de ces murs. Bloquer chaque défaillance hypothétique en amont repousse de plus en plus loin le code qui fait réellement avancer le produit. On se retrouve avec des fragments solidement blindés, à l'intérieur d'un programme qui s'alourdit, fragile à modifier et intimidant à faire évoluer. Les ingénieurs se piègent eux-mêmes derrière leurs propres gardes, cessent de livrer, et appellent cette paralysie sécurité.

## Programmation offensive

C'est pourquoi je parle de programmation offensive. L'offensive et la défense ne sont pas des rivales ; elles appartiennent à des étapes différentes de la construction logicielle.

Tant que la bonne conception n'est pas claire, il faut travailler de manière offensive. Redessinez les frontières, supprimez les abstractions spéculatives et brisez votre propre structure lorsqu'une forme plus propre apparaît. Une fois que vous avez arrêté une forme qui tient à l'usage réel, cessez de la casser. Décidez ce qui ne peut réellement pas être autorisé à échouer, et placez-y vos couches défensives.

Ce qui compte, c'est de trouver le bon moment pour passer de l'une à l'autre.

## Problèmes de vie ou de mort

Travailler de manière offensive remet le poids sur le jugement personnel, car aucun manuel ne vous indique quand rompre un contrat existant.

Puis-je casser cette API ? Quelqu'un a-t-il réellement besoin de la rétrocompatibilité ici ? Faut-il remplacer cette disposition des données ? Si ce chemin échoue, que devient l'utilisateur ?

Si l'on pousse ces questions suffisamment loin, elles se résument à une seule : s'agit-il d'un problème de vie ou de mort ?

Je pense que les ingénieurs devraient poser cette question beaucoup plus franchement. La perte des fonds des clients et la modification de la signature d'une fonction interne n'ont pas leur place dans la même discussion. Corrompre un état durable n'a rien à voir avec la réécriture d'un test défaillant. Violer une frontière de sécurité n'a rien à voir avec la suppression d'une interface d'enveloppe interne.

Au sein des grandes organisations défensives, ces distinctions s'estompent. Chaque ticket est urgent et chaque interface est sacrée. Lorsque tout est critique, rien ne l'est. Alerter à chaque anomalie conduit les gens à couper le canal. Envelopper chaque structure dans une interface empêche quiconque d'extraire une véritable abstraction. Fortifier chaque jointure interne fait oublier quelle frontière protège réellement le système.

Nous devons décider ce qui ne doit jamais échouer et ce qui peut se briser puis être corrigé. Refuser de trancher pour rester irréprochable nous rend incapables de protéger les quelques éléments qui comptent vraiment. Une bonne ingénierie consiste à distinguer les risques majeurs des risques mineurs, et à assumer la responsabilité de tracer cette ligne.
