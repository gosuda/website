---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky : encodage de clés d’octets préservant l’ordre et zero-allocation pour Go'
description: Bibliothèque Go zero-allocation qui encode des tuples composites en clés d’octets ordonnées selon memcmp, avec tri ASC/DESC indépendant, balises de placement NULL et bornes de prefix-scan.
language: fr
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Lors de l’implémentation de key-value stores et d’index de bases de données reposant sur des LSM-tree ou des B-tree, il est fréquemment nécessaire de combiner des champs composites en une clé d’octets unique.

Les formats de sérialisation standard tels que JSON ou Protocol Buffers ne sont pas conçus à cette fin, car leurs sorties d’octets sérialisées ne préservent pas l’ordre de tri naturel requis par les comparaisons d’octets non signés (`bytes.Compare` ou `memcmp`).

Schottky est une bibliothèque Go conçue pour encoder des tuples composites multitypes en clés d’octets préservant l’ordre.

```bash
go get gosuda.org/schottky@latest
```

### Sérialisation vs. clés de tri

Garantir un tri octet par octet exact exige de traiter plusieurs détails de représentation des données de bas niveau :

- **Entiers** : l’encodage standard big-endian en complément à deux rompt l’ordre naturel en raison du bit de signe le plus significatif. L’inversion du bit de signe est nécessaire pour effectuer des comparaisons d’octets non signés exactes.
- **Nombres à virgule flottante** : nécessitent des ajustements du bit de signe, une inversion de l’ordre pour les valeurs négatives et une gestion cohérente de `NaN` et `-0`.
- **Chaînes et byte slices de longueur variable** : les frontières des champs doivent être préservées sans rompre les ordres de tri des préfixes.
- **Exigences relatives aux clés composites** : prise en charge d’un ordre ASC/DESC indépendant par champ, de règles NULLS FIRST/LAST découplées, d’une précédence lexicographique stricte (les champs antérieurs déterminent l’ordre) et d’une compatibilité avec le prefix scanning.

Schottky convertit chaque valeur en un payload canonique avant d’appliquer les balises de présence et l’orientation directionnelle. Pour les champs DESC, chaque octet du payload ASC subit une inversion bit à bit (`^b`). Le placement de NULL est géré par des balises de présence dédiées et opère indépendamment du sens de tri.

### Utilisation de base

L’exemple suivant construit une clé composite constituée d’un identifiant de compte (`ASC, NULLS LAST`) et d’un nom (`DESC, NULLS FIRST`) :

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky fournit quatre configurations explicites d’ordre de tri :

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

Le positionnement de NULL n’est jamais déduit implicitement. Si une valeur `Order` invalide est transmise, le builder enregistre `ErrInvalidOrder`, qui est retournée lors de l’appel à `Key()` ou à `Err()`.

### Prefix Scanning et bornes de plage

Les clés composites Schottky ne contiennent ni en-têtes globaux, ni métadonnées de nombre de champs, ni type tags, ni marqueurs de fin. En supposant que le schema soit connu à l’avance, les encodages des champs sont simplement concaténés.

En raison de cette disposition, les octets encodés des champs initiaux constituent un préfixe valide pour les range scans. Dans l’exemple ci-dessus, `accountPrefix` peut être utilisé directement comme filtre de préfixe pour parcourir tous les enregistrements pour lesquels `Account ID == 42`.

Pour calculer la borne supérieure exclusive des range scans semi-ouverts `[prefix, upper)`, utilisez `PrefixUpperBound` :

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Range scan semi-ouvert [accountPrefix, upper)
} else {
        // Range scan ouvert non borné
}
```

_Remarque : `Builder.Len()` doit être mesuré à des frontières de champs nettes. Un découpage à l’intérieur du flux d’octets interne d’un champ produit un préfixe invalide._

### Zero-Allocation et gestion des buffers

La génération de clés s’exécute fréquemment sur les chemins critiques des bases de données. Afin d’éliminer les allocations sur le heap et le surcoût lié au redimensionnement des buffers, `Builder` opère strictement dans les limites de la capacité du slice fourni par l’appelant et n’effectue aucune réallocation interne.

Si la capacité du buffer devient insuffisante, `ErrShortBuffer` est enregistrée sans écrire d’octets partiels. Les écritures de champs sont atomiques et la première erreur rencontrée est conservée jusqu’à sa vérification via `Key()` ou `Err()`. Fournir une capacité suffisante dès le départ garantit un encodage zero-allocation.

La taille des buffers peut être calculée à l’avance à l’aide de fonctions utilitaires telles que `EncodedBytesSize`, `EncodedStringSize` et `EncodedDecimalSize`, ou via des constantes de taille fixe. La clé retournée référence directement le buffer fourni, laissant la gestion du cycle de vie de la mémoire à la charge de l’appelant.

Le `Decoder` fonctionne de manière symétrique : il emprunte directement les données depuis la clé d’entrée, requiert des buffers de destination fournis par l’appelant pour les champs de longueur variable et fournit `Remaining() == 0` afin de détecter les octets excédentaires ou les incohérences de schema.

### Types de données pris en charge

- **Entiers** : signés et non signés (de 8 bits à 64 bits), `Int128`
- **Virgule flottante et numériques** : `Float32`, `Float64`, Decimal Text
- **Types de base** : Binary String, Byte Slice, Boolean, Enum Rank
- **Date et heure** : Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Réseau et identifiants** : UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Structures composites** : Nested Tuples, Ranges et encodages structurels bruts
- **Collation** : Unicode Collation Keys et canonical tokens externes

Le mapping des types SQL est aligné sur les règles de tri B-tree de PostgreSQL 18. Les types dépendant des catalogues de base de données ou de l’état interne du moteur sont pris en charge par le passage de canonical tokens externes.

### Collation de chaînes

`Builder.String` utilise par défaut l’ordre binaire UTF-8 brut. Pour un tri tenant compte des paramètres régionaux, Schottky fournit un `Collator` immuable et concurrent-safe :

- **Collation déterministe** : encode la clé de collation conjointement aux octets UTF-8 bruts afin de fournir un critère de départage lorsque les poids de collation sont identiques.
- **Collation non déterministe** : traite les chaînes équivalentes selon la collation comme identiques, en omettant le critère de départage fondé sur les octets bruts.

Les versions Unicode et de profil doivent être suivies dans le schema de métadonnées. Si les fournisseurs de collation ou les paramètres de profil changent, les clés existantes doivent être reconstruites.

### Gestion des schemas

Les clés Schottky étant des séquences d’octets brutes et sans en-tête, la couche de schema doit assurer le suivi des éléments suivants :

1. La séquence des champs et les types de données.
2. Les sens de tri (`ASC`/`DESC`) et l’ordre de NULL (`NULLS FIRST`/`LAST`).
3. Les règles de collation et de normalisation des chaînes.
4. Les versions de Schottky et du profil de collation.

Comparer des clés générées à l’aide de schemas différents ou décoder selon un schema non concordant rompt les garanties d’ordre.

### Performances et liens

Sous Go 1.27+, l’accélération SIMD portable expérimentale peut être activée à l’aide de `GOEXPERIMENT=simd`. Les chemins scalaires et SIMD produisent des clés strictement identiques au niveau de l’octet.

- **Dépôt GitHub** : https://github.com/gosuda/schottky
- **Spécification de disposition des clés** : https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **Guide de mapping des types SQL** : https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Référence de l’API Go** : https://github.com/gosuda/schottky/blob/main/docs/18-api.md
