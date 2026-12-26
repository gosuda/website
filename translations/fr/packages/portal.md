---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal : relais ouvert chiffré de bout en bout pour exposer des services locaux vers des réseaux externes'
description: Présente l’architecture Portal permettant d’exposer des serveurs locaux sur Internet via un réseau de relais ouvert chiffré de bout en bout (E2EE), sans configuration d’IP publique ni d’infrastructure cloud.
language: fr
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## L’AI et les sites web

L’émergence d’assistants de code AI tels que Codex, Gemini et Claude Code transforme profondément le paradigme de création de sites web. Des sites web qui nécessitaient auparavant le travail collaboratif de plusieurs à plusieurs dizaines de personnes pour être exploités peuvent désormais être réalisés intégralement par un seul créateur. Cela signifie que le web n’est plus l’apanage des grandes organisations, mais qu’il évolue vers le domaine de l’individu créatif.

L’AI a abaissé les barrières à la programmation et ouvert une ère dans laquelle toute personne disposant d’une idée peut concevoir son propre service. Toutefois, un fossé considérable subsiste entre la création d’un site web et sa publication au monde entier. Cet écart ne résulte pas de limitations techniques, mais de barrières artificielles engendrées par la structure contemporaine du web.

## Un environnement web centralisé

Contrairement à son nom de World Wide Web, l’environnement web moderne est extrêmement centralisé. Les grandes plateformes monopolisent les adresses IP publiques et le système de noms de domaine, restreignant ainsi la liberté d’hébergement des particuliers sous prétexte d’accessibilité et de commodité.

Dans une telle structure, la majorité des créateurs se heurtent à la barrière des noms de domaine et de l’infrastructure. Ils peuvent créer des sites web, mais ils ne peuvent pas les montrer au monde. Par conséquent, les individus en sont réduits à consommer du contenu dans le cadre imposé par les grandes plateformes, sans voir garantir leur droit d’héberger et d’exploiter directement leurs propres idées.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) naît précisément de ce constat critique. Comment le monde évoluerait-il si quiconque pouvait connecter un service exécuté sur son propre ordinateur au reste du monde ? Portal connecte directement un environnement local au web, permettant aux particuliers de déployer aisément leurs propres services. À cette fin, Portal présente les caractéristiques suivantes.

1. Portal dissocie l’hébergement web de la création de contenu. Ici, l’hôte n’est plus un opérateur de plateforme, mais fonctionne uniquement comme un intermédiaire relayant le contenu individuel. Le titulaire du contenu demeure toujours l’individu, et Portal se contente de relayer des connexions chiffrées de bout en bout sans stocker ni contrôler les données personnelles. Cela signifie que la propriété du service et sa structure de rémunération appartiennent intégralement au créateur.

2. Portal est simple d’utilisation pour tous. Les développeurs d’applications n’ont besoin ni de configuration cloud complexe ni de connaissances approfondies en infrastructure serveur pour déployer sur Portal. En important le SDK et en ajoutant quelques lignes de code seulement, leur serveur local devient un service public accessible depuis n’importe où dans le monde.

3. Portal est un projet intégralement open source qui n’est contrôlé par aucun serveur central ni administrateur particulier. Toute personne disposant d’une adresse IP publique peut déployer sa propre instance Portal et autoriser le relais du contenu d’autres créateurs. Les créateurs peuvent choisir librement le Portal en lequel ils ont confiance ou exploiter directement leur propre nœud Portal.

## YouTube et le web

Lorsqu’on examine la centralisation du web moderne, YouTube offre un enseignement majeur. Par le passé, l’industrie de la radiodiffusion reposait sur un modèle centralisé monopolisant à la fois la production et la distribution de contenu. Cependant, en ouvrant la création de contenu aux particuliers, YouTube a engendré un écosystème d’une ampleur sans précédent réunissant des millions de créateurs. Quiconque possédait une simple caméra pouvait devenir une chaîne de diffusion, et le système audiovisuel traditionnel n’a plus pu rivaliser avec YouTube en termes de diversité, de rapidité et d’échelle de contenu.

Portal étend cette révolution au domaine de l’hébergement web. En restituant aux individus le pouvoir de publier sur le monde, jusqu’alors monopolisé par les grands fournisseurs cloud et les plateformes, il rendra la création et la distribution sur le web entièrement libres.