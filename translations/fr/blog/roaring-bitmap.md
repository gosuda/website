---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Bitmap dynamique
description: Du concept de bitmap index dans les bases de données au principe de fonctionnement de Roaring Bitmap et à son utilisation en langage Go. Exploration de l'optimisation des bitmaps pour le traitement efficace de grands ensembles de données.
language: fr
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## Qu'est-ce qu'un bitmap ?

> Ici, le terme bitmap désigne un type d'index. Si vous avez accédé à cette page en pensant au domaine graphique, vous pouvez revenir en arrière.

### Concept fondamental

Le bitmap constitue une forme de technique d'indexing dans les bases de données. Il représente les valeurs d'une colonne spécifique sous la forme d'un élément ou d'une structure de bit array ou de vecteur, chaque bit indiquant si une valeur particulière est présente dans ladite colonne. Ainsi, dans sa forme la plus élémentaire, il consiste à attribuer un index binaire à chaque row et à exprimer la présence ou l'absence par 0 et 1.

Par exemple, supposons l'existence d'une table comportant une colonne relative au genre. Admettons que cette table contienne 5 rows et que les valeurs de la colonne relative au genre soient les suivantes :

1. Homme
2. Femme
3. Homme
4. Femme
5. Autre

Dans ce cas, le bitmap index correspondant à la colonne relative au genre peut être représenté comme suit :

- Homme : 10100
- Femme : 01010
- Autre : 00001

### À quoi sert-il véritablement ?

Chacun pensera sans doute que cette structure ne se limite pas à représenter de tels exemples simples. Afin d'examiner un usage approprié du bitmap index, considérons le cas suivant.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Supposons que cette table contienne 1 000 000 de rows. Supposons également que l'on exécute la requête suivante.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Cette requête recherche les rows pour lesquels les colonnes active et sex ont toutes deux la valeur TRUE. Dès lors, la méthode la plus rapide pour identifier les rows satisfaisant la condition selon laquelle les deux colonnes sont à TRUE consiste à recourir à l'opération bit and.

- Supposons que le bitmap index de la colonne active soit préalablement indexé sous la forme `1100110011...` (un tableau de 1 000 000 de bits),
- et que le bitmap index de la colonne sex soit préalablement indexé sous la forme `1010101010...` (un tableau de 1 000 000 de bits).

En effectuant alors une opération bit and entre les deux bitmap indexes, il est possible d'identifier rapidement les rows dont les deux colonnes ont la valeur TRUE. Puisqu'il s'agit d'une simple opération binaire, l'obtention du résultat s'avère considérablement plus rapide qu'avec d'autres scans d'index.

### Compromis

Bien que le bitmap index puisse s'avérer extrêmement efficace, il présente certains compromis. Malgré l'existence de nombreux autres inconvénients, nous n'en retiendrons qu'un seul pour le moment.

Le bitmap index convient particulièrement aux colonnes à faible cardinality (c'est-à-dire lorsque le nombre de valeurs possibles dans la colonne est réduit). L'utilisation d'un bitmap index sur une colonne à forte cardinality peut engendrer des bitmaps de taille considérable.

En effet, l'application d'un bitmap index à une colonne à forte cardinality impose la création d'un bitmap distinct pour chaque valeur unique, ce qui peut nécessiter un espace de stockage important. Par exemple, si une colonne comporte 1 000 000 de valeurs uniques, il convient de générer 1 000 000 de bitmaps, ce qui peut se révéler particulièrement inefficace.

## Dès lors, quelle solution adopter ?

Pour pallier les limites des bitmaps face à une forte cardinality, il est possible d'utiliser Roaring Bitmap. Bien que Roaring Bitmap possède de multiples caractéristiques, sa philosophie directrice et sa propriété majeure consistent à `sélectionner dynamiquement le mode de stockage le plus approprié selon la densité des données, afin de maximiser à la fois le taux de compression et la vitesse de calcul`.

### Concept fondamental de Roaring Bitmap

#### Indexing en deux niveaux

Pour stocker un entier, Roaring Bitmap procède d'abord selon les deux étapes suivantes. Bien que l'on parle d'indexing en deux niveaux, il suffit de le concevoir comme un tableau bidimensionnel.

- Extraction des 16 bits de poids fort : les 16 bits supérieurs de l'entier sont extraits afin de servir d'index. Ils constituent l'index du tableau externe au sein d'un tableau bidimensionnel d'une longueur totale de 65536. Ce tableau stocke les adresses des containers décrits ci-après.
- Extraction des 16 bits de poids faible : les 16 bits inférieurs de l'entier sont extraits afin de servir de position à l'intérieur du container.

#### Container

Ce container correspond au tableau interne du tableau bidimensionnel évoqué à titre d'analogie. Toutefois, contrairement à la structure associée aux 16 bits de poids fort, la structure interne de ce container varie en fonction de la quantité de données qu'il contient. Roaring Bitmap prend en charge les 3 types de containers suivants.

- Array Container : ce container est employé lorsque le volume de données stockées en son sein est réduit. Plus précisément, il est utilisé pour stocker au maximum 4096 éléments. Il est simplement implémenté sous la forme d'un tableau d'entiers trié. La recherche d'un élément s'effectue par recherche dichotomique (binary search).
- Bitmap Container : ce container est employé lorsque le volume de données stockées en son sein est important. Plus précisément, il est utilisé pour stocker plus de 4096 éléments. Il est implémenté sous la forme d'un bitmap de 65536 bits (8192 octets). Chaque bit indique la présence ou l'absence de l'entier correspondant à cette position.
- Run Container : ce container est employé pour stocker des plages d'entiers consécutifs. Par exemple, il est efficace pour stocker des entiers consécutifs tels que 1, 2, 3, 4 et 5. Il est implémenté sous la forme d'une liste de paires (valeur de départ, longueur). Si l'ensemble des valeurs est présent, cela signifie qu'elles s'étendent du début à la fin ; il suffit donc de ne stocker que la paire (0, 65536).

Cette approche permet à Roaring Bitmap d'utiliser la mémoire avec une grande efficacité et d'offrir des performances optimales face à diverses densités de données.

### Fonctionnalités de Roaring Bitmap

#### Fonctionnalités de base

Roaring Bitmap fournit les fonctionnalités fondamentales suivantes.

- Insertion : ajoute un nouvel entier au bitmap. Au cours de ce processus, le container approprié est sélectionné ou converti si nécessaire.
- Suppression : retire un entier existant du bitmap. Là encore, un traitement adapté est appliqué en fonction de l'état du container.
- Recherche : vérifie si un entier donné est présent dans le bitmap. Cette opération s'exécute avec une très grande rapidité.

#### Opérations ensemblistes

Roaring Bitmap prend également en charge les opérations ensemblistes suivantes.

- Union (Union) : génère un nouveau bitmap contenant l'ensemble des éléments des deux bitmaps.
- Intersection (Intersection) : génère un nouveau bitmap contenant uniquement les éléments présents simultanément dans les deux bitmaps.
- Différence symétrique (Symmetric Difference) : génère un nouveau bitmap contenant les éléments présents dans l'un des deux bitmaps exclusivement.

Ces opérations sont optimisées en fonction du type de container des bitmaps, ce qui leur permet de s'exécuter très rapidement.

### En langage Go

En langage Go, il est aisé d'exploiter Roaring Bitmap à l'aide du package `github.com/RoaringBitmap/roaring`. Ce package offre l'intégralité des fonctionnalités de Roaring Bitmap et est optimisé conformément aux spécificités du langage Go.

#### Installation

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Exemple d'utilisation

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Initialisation avec 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Initialisation avec 2, 4, 6, 8, 12

	b1.Add(5)  // Ajout de 5
	b2.Add(10) // Ajout de 10

	b2.Remove(12) // Suppression de 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Création d'une copie car l'opération bitmap modifie l'original
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

Parmi les principales fonctionnalités non illustrées dans l'exemple de code ci-dessus figurent les suivantes :

- `Contains(x uint32) bool` : vérifie si une valeur spécifique est présente dans le bitmap
- `GetCardinality() uint64` : renvoie le nombre d'éléments contenus dans le bitmap
- `Rank(x uint32) uint64` : renvoie le nombre d'éléments inférieurs ou égaux à une valeur donnée
- `ToBytes() ([]byte, error)` : sérialise le bitmap en un byte slice
- `FromBytes(data []byte) error` : restaure le bitmap à partir d'un byte slice
- `Clone() *Bitmap` : génère une copie du bitmap
- `Clear()` : réinitialise le bitmap
- `NextValue(x uint32) int64` : renvoie l'élément suivant supérieur ou égal à x
- `PreviousValue(x uint32) int64` : inférieur ou égal à x
- `Maximum() uint32` : renvoie le plus grand élément du bitmap
- `Minimum() uint32` : renvoie le plus petit élément du bitmap

Telles sont les fonctionnalités disponibles. Pour de plus amples informations, veuillez consulter la [documentation officielle](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

À titre indicatif, le package roaring inclut en interne un package prenant en charge non seulement uint32 mais également uint64. Offrant une interface presque identique, il peut être substitué directement.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Initialisation avec 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Initialisation avec 2, 4, 6, 8, 12

	b1.Add(5)  // Ajout de 5
	b2.Add(10) // Ajout de 10

	b2.Remove(12) // Suppression de 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Création d'une copie car l'opération bitmap modifie l'original
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Conclusion

Roaring Bitmap constitue un outil puissant permettant de stocker et de manipuler efficacement des ensembles d'entiers à forte cardinality. L'utilisation du package `github.com/RoaringBitmap/roaring` en langage Go permet d'exploiter aisément l'ensemble des fonctionnalités de Roaring Bitmap. Grâce à ses différents types de containers et à ses opérations optimisées, ce package maximise la consommation mémoire ainsi que les performances. Roaring Bitmap peut être employé pour mettre en œuvre un traitement efficace des données dans de nombreux domaines, tels que l'indexing de bases de données, l'analyse de logs ou les calculs statistiques.

Roaring Bitmap offre des performances particulièrement élevées sur de vastes ensembles de données et peut être utilisé de manière avantageuse dans une grande variété d'applications. Associé à la syntaxe concise et efficace du langage Go, Roaring Bitmap met un outil performant à la disposition des développeurs. Il est permis d'espérer que l'évolution continue de Roaring Bitmap apportera à l'avenir encore davantage de fonctionnalités et d'optimisations.

> Vous demandez-vous pourquoi j'ai entrepris cela ? Pour assurer l'indexing de chaque tag et exécuter des opérations d'union rapides au sein d'une time-series database.
