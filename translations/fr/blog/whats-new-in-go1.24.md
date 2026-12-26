---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Présentation de la version Go 1.24 : Swiss Table Maps, ML-KEM, os.Root et testing/synctest'
description: 'Présentation technique de Go 1.24 : maps intégrées Swiss Table, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root et testing/synctest.'
language: fr
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 s'annonce comme une version majeure, introduisant un ensemble d'améliorations axées sur les performances, la sécurité et l'expérience des développeurs. Ces évolutions visent à rendre Go encore plus puissant et plus efficient pour la conception d'applications modernes.

## Amélioration des performances

Une amélioration générale des performances se traduit par une réduction de 2 à 3 % de la surcharge CPU sur une suite de benchmarks représentatifs. Ces perfectionnements comprennent une nouvelle implémentation de map intégrée, une allocation mémoire plus efficiente des petits objets ainsi qu'une nouvelle implémentation de mutex interne au runtime. Les résultats peuvent varier selon les applications.

## Cryptographie post-quantique

Introduction du paquet `crypto/mlkem`, qui implémente ML-KEM-768 et ML-KEM-1024. ML-KEM est un mécanisme d'échange de clés post-quantique anciennement connu sous le nom de Kyber et spécifié dans la norme FIPS 203. Cet ajout prépare Go à l'avenir de la sécurité cryptographique.

## Amélioration de TLS

Prise en charge d'Encrypted Client Hello (ECH) dans TLS. Cette fonctionnalité peut être activée en renseignant le champ `Config.EncryptedClientHelloKeys`, ce qui renforce la confidentialité et la sécurité des connexions TLS.

## Nouvelle map Swiss Table

Une implémentation améliorée de map destinée à accroître les performances. Cette nouvelle implémentation repose sur des Swiss Tables et peut être désactivée à l'aide du drapeau de compilation `GOEXPERIMENT=noswissmap`.

## Mise à jour de sync.Map

Amélioration des performances pour les modifications de map dans `sync.Map`. Les modifications portant sur des ensembles disjoints de clés sont nettement moins susceptibles d'entraîner de la contention sur les maps de grande taille, et aucun temps de montée en charge n'est désormais requis pour obtenir des lectures à faible contention depuis la map. En cas de problème, il est possible de revenir à l'ancienne implémentation à l'aide de `GOEXPERIMENT=nosynchashtriemap`.

## Amélioration du marshaling JSON

Une nouvelle option de tag `omitempty` permet une omission plus intelligente des champs de struct lors du JSON marshaling. Lors du marshaling, un champ de struct portant l'option `omitempty` est omis si sa valeur est nulle (zero). Si le type du champ dispose d'une méthode `IsZero() bool`, celle-ci est utilisée pour déterminer si la valeur est nulle.

## Nettoyage au niveau du runtime

Introduction de la fonction `AddCleanup` destinée à remplacer `SetFinalizer` pour une meilleure gestion des ressources. Contrairement à `SetFinalizer`, elle ne ressuscite pas l'objet auquel elle est attachée en vue de sa finalization, et plusieurs cleanups peuvent être attachés à un même objet. Le nouveau code devrait privilégier `AddCleanup` par rapport à `SetFinalizer`.

## Directives tool dans go.mod

Amélioration du suivi des dépendances exécutables grâce aux directives tool dans `go.mod`. Cela supprime la nécessité du contournement antérieur consistant à ajouter les outils en tant que blank imports dans un fichier nommé par convention « tools.go ».

## Accès limité à un répertoire

Nouveau type `os.Root` destiné aux opérations contrôlées sur le système de fichiers. Le type `os.Root` offre la possibilité d'effectuer des opérations sur le système de fichiers à l'intérieur d'un répertoire spécifique, tout en empêchant tout accès en dehors du chemin spécifié.

## Améliorations des tests

Nouveau paquet `testing/synctest` pour tester le code concurrent. La fonction `synctest.Run` démarre un groupe de goroutines dans une « bubble » isolée, et la fonction `synctest.Wait` attend que toutes les goroutines de la bubble courante soient bloquées. Ce paquet est expérimental et doit être activé en définissant `GOEXPERIMENT=synctest` au moment de la compilation.

## Cache de compilation

Les exécutables `go run` sont désormais mis en cache afin d'accélérer leur exécution. Cela rend les exécutions répétées plus rapides, au détriment d'une taille de cache plus importante.

## Performances de Cgo

Nouvelles annotations `#cgo noescape` et `#cgo nocallback` pour améliorer les performances de Cgo. `#cgo noescape cFunctionName` indique au compilateur que la mémoire transmise à la fonction C ne s'échappe pas. `#cgo nocallback cFunctionName` indique au compilateur que la fonction C n'effectue aucun rappel vers des fonctions Go.

## Weak Pointers

Prise en charge des weak pointers permettant de référencer la mémoire de manière sûre sans en empêcher la récupération. Les weak pointers constituent une primitive de bas niveau fournie afin de permettre la création de structures économes en mémoire, telles que les weak maps pour l'association de valeurs, les canonicalizations maps ainsi que divers types de caches.

## Amélioration des benchmarks

Nouvelle méthode `testing.B.Loop` pour des benchmarks plus rapides et moins sujets aux erreurs. La fonction de benchmark s'exécute exactement une fois par `-count`, de sorte que les étapes coûteuses d'initialisation et de nettoyage ne sont exécutées qu'une seule fois. Les paramètres et les résultats des appels de fonction sont maintenus actifs, empêchant le compilateur d'éliminer entièrement le corps de la boucle par optimisation.

Go 1.24 s'annonce comme une version majeure, offrant des améliorations substantielles dans divers aspects du langage et de son écosystème.

![Aperçu de Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)
