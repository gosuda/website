---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Pourquoi Go a choisi le retour explicite d'erreurs et panic-recover plutôt que les exceptions try-catch
description: Examen des limites de la structure try-catch qui transfère la responsabilité du traitement des exceptions le long de la call stack, et explication de la conception de Go reposant sur la gestion explicite des erreurs au point d'appel ainsi que sur panic-recover, limité aux états irrécupérables.
language: fr
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go ne prend intentionnellement pas en charge `try-catch` et ne propose que la syntaxe `panic-recover`. Ce choix suscite le mécontentement de nombreux développeurs habitués à la gestion des erreurs via `try-catch`. Quelle est donc la raison de l'absence de `try-catch` ? Cela tient au fait que `try-catch` présente plusieurs problématiques inhérentes.

## try-catch-finally

La construction `try-catch` est une structure syntaxique conçue pour traiter les situations d'erreur et d'exception susceptibles de survenir pendant l'exécution d'un programme (runtime). En outre, la clause `finally` contient le code qui doit impérativement être exécuté, qu'une exception se produise ou non.

## Gestion des erreurs et responsabilité

Dans les années 1980 et 1990, la gestion des erreurs était extrêmement simple. Les messages d'erreur se limitaient à « disquette pleine », « aucune disquette dans le lecteur » ou « absence de droit d'écriture sur la disquette ». À cette époque, lorsqu'une erreur survenait, les développeurs la lançaient (`throw`) jusqu'à un point de traitement centralisé afin de la gérer de manière commune. Dans un tel contexte, la construction `try-catch` fonctionnait efficacement.

Toutefois, avec le temps, la situation a évolué. La logique métier est devenue plus complexe, les bases de données et les transactions sont apparues, les applications doivent désormais appeler de nombreuses API via le réseau et analyser une multitude de requêtes, et l'avènement de la programmation concurrente a même imposé de traiter les erreurs dans des threads autres que le thread principal.

Les erreurs sont devenues trop complexes pour être gérées en un seul endroit, et aucun point unique ne pouvait plus assumer la responsabilité de l'ensemble d'entre elles. C'est précisément là que `try-catch` révèle un grave défaut.

## Le transfert de responsabilité de try-catch

En un mot, `try-catch` est une méthode par laquelle l'entité à l'origine de l'erreur délègue à quelqu'un d'autre la responsabilité de son traitement (le nettoyage). Le destinataire de cette délégation peut être une clause `catch`, la méthode parente, ou encore la méthode parente de la parente de la parente... En d'autres termes, dans un univers où les erreurs se multiplient et se complexifient, l'approche adoptée par `try-catch` consiste à supposer que « quelqu'un s'en occupera ». Considérons le code ci-dessous.

```java
try {
    data = readFile("hello.txt");
    structuredData = parseData(data);
    insertDBStatus(structuredData[1]);
    startHTTPServer(structuredData[2]);
} catch (Exception e) {
    e.printStackTrace();
}
```

Le problème du code ci-dessus est qu'il n'est ni clair de savoir quelle entité gère `printStackTrace`, ni possible d'identifier quelle instruction a provoqué l'erreur. Plus le bloc `try` contient de logique, plus le problème s'aggrave. Paradoxalement, à mesure que le développement gagnait en complexité, les développeurs sont devenus dépendants de la construction `try-catch` qui transfère la responsabilité ; ils ont cessé de réfléchir au traitement des erreurs, leur sens des responsabilités s'est émoussé, et ils ont fini par oublier l'essence même de la gestion des erreurs et des exceptions. Dès lors, comment Golang a-t-il résolu ce problème ?

## panic, recover

L'un des atouts de Go réside dans la présence de multiples mécanismes conçus pour empêcher le développeur de prendre de mauvaises habitudes et l'orienter vers de bonnes pratiques. `panic-recover` en constitue un exemple probant.
​
À première vue, `panic` et `recover` peuvent sembler identiques à `try-catch`, mais ils s'en distinguent par le fait qu'en cas de problème, ils ne rejettent pas la responsabilité vers l'extérieur. En Go, lorsqu'une `panic` survient, il convient de la résoudre à l'endroit même où elle s'est produite plutôt que de la propager à l'extérieur. Cela attribue au développeur la responsabilité directe de la gestion des erreurs et l'incite à réfléchir plus rigoureusement à l'endroit, à l'acteur et à la manière de traiter l'erreur concernée. Ce modèle garantit ainsi l'autonomie de l'utilisateur tout en lui offrant un cadre de réflexion structuré.

En outre, le choix du terme `panic` est particulièrement judicieux : contrairement à `try-recover`, la seule dénomination `panic-recover` exerce sur le développeur une pression implicite l'incitant à ne l'utiliser que dans des situations d'erreur manifestes, et non pour de simples exceptions. Naturellement, le développeur n'abuse pas de `recover` et n'y recourt que là où cela s'avère strictement nécessaire. Cela contribue largement à la rédaction d'un code concis en Go.