---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Analyse des modifications comportementales de encoding/json/v2 dans Go 1.25 et de la couche de compatibilité v1
description: Comparaison de la correspondance sensible à la casse, des changements sémantiques de omitempty/omitzero, de la sérialisation des slices/maps nil ainsi que des options introduites dans encoding/json/v2 en tant que fonctionnalité expérimentale de Go 1.25 (goexperiment.jsonv2).
language: fr
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

La version v2 du package Go `encoding/json` constitue une nouvelle implémentation visant à remédier aux diverses lacunes de la version v1 existante (manque de cohérence, comportements inattendus, problèmes de performances). Il s'agit d'une fonctionnalité expérimentale activée au moyen du build tag `goexperiment.jsonv2`.

Le point le plus essentiel réside dans le fait que **lorsque la version v2 est activée, la version v1 opère comme une couche de compatibilité émulant le comportement de v1 au-dessus de l'implémentation v2**. Cela est réalisé par l'intermédiaire de la fonction `DefaultOptionsV1()` située dans le fichier `v2_v1.go`. En d'autres termes, v2 fournit des options permettant de reproduire intégralement le comportement de v1, tout en proposant simultanément un nouveau comportement par défaut plus strict et plus prévisible.

Les principaux objectifs de la version v2 sont les suivants :

1. **Amélioration de l'exactitude et de la prévisibilité** : des règles plus strictes par défaut (par exemple, la sensibilité à la casse et l'interdiction des clés dupliquées) sont appliquées afin de réduire les comportements inattendus.
2. **Amélioration des performances** : les moteurs de parsing et d'encoding ont été reconçus afin d'accroître l'efficacité.
3. **Extension de la flexibilité et du contrôle** : un système d'options détaillé est introduit afin de permettre aux développeurs de contrôler finement le mode de traitement JSON.

---

## Principales différences sémantiques et comportementales

Nous avons recensé point par point les différences comportementales entre v1 et v2 en nous appuyant principalement sur le fichier `v2_test.go`.

### 1. Correspondance des noms de champs (sensibilité à la casse)

- **Comportement v1** : lors de l'unmarshaling des membres d'un objet JSON vers les champs d'une struct Go, la correspondance s'effectue de manière **insensible à la casse (case-insensitive)**. Tant `"FirstName"` que `"firstname"` sont mappés au champ `FirstName`.
- **Comportement v2** : par défaut, seuls les champs correspondant exactement de manière **sensible à la casse (case-sensitive)** sont mappés.
- **Motif du changement** : la correspondance insensible à la casse peut être à l'origine de comportements inattendus et entraîne une dégradation des performances lors du traitement des champs ne correspondant pas. La version v2 a adopté par défaut un comportement plus clair et plus prévisible.
- **Options associées** : dans v2, il est possible d'activer explicitement l'insensibilité à la casse champ par champ à l'aide de l'option de tag `json:"...,case:ignore"`, ou d'appliquer l'option `json.MatchCaseInsensitiveNames(true)` de manière globale.

### 2. Modification sémantique de l'option de tag `omitempty`

- **Comportement v1** : les champs sont omis en fonction de l'« état vide (empty) » de la valeur Go. Ici, l'« état vide » désigne `false`, `0`, les pointers/interfaces `nil`, ainsi que les arrays/slices/maps/strings de longueur 0.
- **Comportement v2** : les champs sont omis en fonction de l'« état vide » de la valeur JSON encodée. Autrement dit, ils sont omis lorsqu'ils sont encodés en tant que `null`, `""`, `{}` ou `[]`.
- **Motif du changement** : la définition de v1 dépend du système de types de Go. La version v2 s'appuie sur le système de types JSON afin d'offrir un comportement plus cohérent. Par exemple, dans v1, la valeur `false` de type `bool` est omise, tandis que dans v2, `false` constitue une valeur JSON non vide et n'est donc pas omise. La version v2 ajoute l'option `omitzero` afin de remplacer le comportement antérieur de `omitempty` appliqué à `0` ou `false` dans v1.
- **Options associées** : pour obtenir dans v2 un comportement identique à celui de v1, on utilise l'option `json.OmitEmptyWithLegacyDefinition(true)`.

### 3. Modification du comportement de l'option de tag `string`

- **Comportement v1** : elle s'applique aux champs de types numériques, booléens et strings. La valeur concernée est réencodée à l'intérieur d'une string JSON (par exemple : `int(42)` -> `"42"`). Elle ne s'applique pas de manière récursive aux valeurs contenues dans des types composites (slices, maps, etc.).
- **Comportement v2** : elle **s'applique uniquement aux types numériques**, et ce de manière récursive. Ainsi, tous les nombres situés à l'intérieur d'une slice telle que `[]int` sont également encodés en tant que strings JSON.
- **Motif du changement** : l'usage principal de l'option `string` consiste à représenter les nombres sous forme de strings afin d'éviter la perte de précision des entiers de 64 bits. Le comportement de v1 était limité et manquait de cohérence. La version v2 se concentre sur cet usage fondamental et étend le comportement de manière récursive afin de le rendre plus utile.
- **Options associées** : il est possible d'émuler le comportement de v1 au moyen de l'option `json.StringifyWithLegacySemantics(true)`.

### 4. Marshaling des slices et maps `nil`

- **Comportement v1** : les slices `nil` et les maps `nil` sont marshalées en `null`.
- **Comportement v2** : par défaut, les slices `nil` sont marshalées en `[]` (array vide) et les maps `nil` en `{}` (objet vide).
- **Motif du changement** : `nil` est un détail d'implémentation du langage Go, et il n'est pas souhaitable de l'exposer dans un format JSON indépendant du langage. Les représentations `[]` et `{}` désignant des collections vides sont plus universelles.
- **Options associées** : dans v2, il est possible de marshaler en `null` comme dans v1 grâce aux options `json.FormatNilSliceAsNull(true)` ou `json.FormatNilMapAsNull(true)`.

### 5. Unmarshaling des arrays

- **Comportement v1** : lors de l'unmarshaling vers un array Go (`[N]T`), aucune erreur n'est déclenchée même si la longueur de l'array JSON diffère de celle de l'array Go. Si la longueur est inférieure, l'espace restant est rempli avec des zero values ; si elle est supérieure, les éléments excédentaires sont ignorés.
- **Comportement v2** : la longueur de l'array JSON doit **correspondre exactement** à celle de l'array Go. Dans le cas contraire, une erreur est générée.
- **Motif du changement** : dans Go, la longueur d'un array de taille fixe revêt souvent une signification importante. Le comportement de v1 peut entraîner une perte silencieuse de données. La version v2 renforce l'exactitude par une règle plus stricte.
- **Options associées** : il est possible d'émuler le comportement de v1 à l'aide de l'option `json.UnmarshalArrayFromAnyLength(true)`.

### 6. Traitement de `time.Duration`

- **Comportement v1** : `time.Duration` est traité en interne comme un `int64` et encodé sous forme de nombre JSON exprimé en nanosecondes.
- **Comportement v2** : la méthode `time.Duration.String()` est utilisée afin d'encoder la valeur sous forme de string JSON au format tel que `"1h2m3s"`.
- **Motif du changement** : les nanosecondes numériques nuisent à la lisibilité, tandis que la représentation standard en string de `time.Duration` s'avère plus utile.
- **Options associées** : il est possible de recourir au comportement de v1 au moyen de l'option de tag `json:",format:nano"` ou de l'option `json.FormatTimeWithLegacySemantics(true)`.

### 7. Traitement des séquences UTF-8 invalides

- **Comportement v1** : lors du marshaling/unmarshaling, la présence d'octets UTF-8 invalides dans une string entraîne leur **remplacement silencieux** par le caractère de remplacement Unicode (`\uFFFD`).
- **Comportement v2** : par défaut, lorsqu'une séquence UTF-8 invalide est rencontrée, une **erreur est retournée**.
- **Motif du changement** : cette approche vise à prévenir toute corruption silencieuse des données et à se conformer à un standard JSON plus strict (RFC 7493).
- **Options associées** : il est possible d'émuler le comportement de v1 via l'option `jsontext.AllowInvalidUTF8(true)`.

### 8. Traitement des noms de membres d'objet dupliqués

- **Comportement v1** : l'apparition de membres portant le même nom au sein d'un objet JSON est autorisée. La valeur est écrasée par la dernière occurrence rencontrée.
- **Comportement v2** : par défaut, la présence de noms de membres dupliqués entraîne le **retour d'une erreur**.
- **Motif du changement** : la norme RFC 8259 ne définit pas le comportement applicable aux noms dupliqués, ce qui peut conduire à des comportements divergents selon les implémentations et constituer une vulnérabilité de sécurité. La version v2 les rejette explicitement afin d'accroître l'exactitude et la sécurité.
- **Options associées** : il est possible d'émuler le comportement de v1 grâce à l'option `jsontext.AllowDuplicateNames(true)`.

---

## Différences d'implémentation et d'architecture

- **v1** : repose fortement sur `decodeState` dans `decode.go` ainsi que sur une state machine écrite manuellement dans `scanner.go`. Il s'agit d'une structure monolithique dans laquelle la logique de parsing et l'analyse sémantique sont étroitement couplées.
- **v2** : l'architecture est davantage modularisée.
  - **`encoding/json/jsontext`** : fournit un tokenizer JSON (`Decoder`) et un encoder (`Encoder`) de bas niveau et à hautes performances. Ce package se concentre exclusivement sur les aspects syntaxiques (syntax) de JSON.
  - **`encoding/json/v2`** : s'appuie sur `jsontext` pour traiter la conversion sémantique (semantic) entre les types Go et les valeurs JSON.
  - Cette séparation permet de dissocier l'analyse syntaxique de l'analyse sémantique, améliorant ainsi la clarté du code et les performances.

---

## Nouvelles API et fonctionnalités de v2

La version v2 offre des capacités de contrôle particulièrement flexibles grâce au système `json.Options`.

- **`json.Options`** : ensemble d'options permettant de modifier le comportement de marshaling/unmarshaling.
- **`json.JoinOptions(...)`** : fusionne plusieurs options en une seule.
- **`WithMarshalers` / `WithUnmarshalers`** : fonctionnalité puissante permettant d'injecter une logique de sérialisation/désérialisation pour un type donné sans devoir implémenter les interfaces `Marshaler`/`Unmarshaler`. Cela s'avère particulièrement utile lors du traitement de types provenant de packages externes.
- **Nouvelles options** : divers contrôles comportementaux impossibles dans v1 deviennent accessibles, tels que `RejectUnknownMembers`, `Deterministic(false)`, `FormatNilSliceAsNull`, etc.

---

## Conclusion

`encoding/json` v2 est une implémentation moderne qui, en tirant parti de l'expérience acquise avec v1, améliore considérablement **l'exactitude, les performances et la flexibilité**. Bien que le comportement par défaut soit devenu plus strict, son système élaboré d'`Options` prend intégralement en charge l'ensemble des comportements de v1, permettant d'adopter progressivement les avantages de v2 tout en préservant la compatibilité avec le code existant.

- Pour un **nouveau projet**, il est recommandé d'utiliser v2 par défaut.
- Pour un **projet existant**, il est possible de continuer à utiliser `jsonv1` tel quel, ou d'opter pour une stratégie de migration vers `jsonv2` en introduisant progressivement les comportements stricts de v2 par l'intermédiaire de `DefaultOptionsV1()`.
