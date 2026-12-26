---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID : génération distribuée d''identifiants uniques de 64 bits avec le block cipher Sparx64'
description: Générateur distribué d'identifiants uniques de 64 bits combinant un timestamp de 30 bits, un node ID de 17 bits, un compteur local de 17 bits et le block cipher ARX Sparx64 pour des identifiants imprévisibles.
language: fr
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Considérons une situation dans laquelle nous devons générer des nombres aléatoires uniques de 64 bits, sans que des parties externes puissent prédire le nombre suivant ou précédent.

Dans ce cas, nous pouvons générer une valeur aléatoire de 8 octets, vérifier si elle existe déjà dans la base de données, puis la stocker si elle est unique.

Toutefois, cette méthode présente plusieurs inconvénients. Nous devons stocker chaque nombre généré dans une base de données afin de garantir l'unicité. L'exigence d'au moins un round trip vers la base de données engendre des problèmes de latence, en particulier dans un environnement distribué où la scalabilité est cruciale.

Pour résoudre ces problèmes, nous présentons Randflake ID : un générateur distribué, uniforme, imprévisible et unique d'identifiants aléatoires.

## Comment fonctionne Randflake ID ?

Randflake ID s'inspire de Snowflake ID, le mécanisme largement utilisé de génération d'identifiants k-sorted développé par X (anciennement twitter).

Snowflake ID utilise le timestamp actuel, un node ID et un compteur local pour générer un identifiant.

Nous avons étendu cette approche pour la génération d'identifiants aléatoires uniques et ajouté un nouvel élément de clé secrète.

L'idée principale consiste à ajouter une couche de block cipher au générateur d'identifiants uniques existant afin de rendre impossible en pratique la prédiction de la relation entre les nombres.

Un block cipher est une fonction cryptographique fondamentale qui transforme un bloc de plaintext de longueur fixe en un bloc de ciphertext de même longueur. Cette transformation est régie par une clé cryptographique. La caractéristique distinctive d'un block cipher est sa réversibilité : il doit s'agir d'une fonction bijective (un-à-un), garantissant que chaque entrée unique correspond à une sortie unique, et réciproquement. Cette propriété est cruciale pour le déchiffrement, permettant de retrouver le plaintext d'origine à partir du ciphertext lorsque la clé appropriée est appliquée.

En employant un block cipher comme fonction bijective, nous pouvons garantir que chaque entrée unique produit une sortie unique correspondante au sein de la plage définie.

## Structure et considérations de conception

En nous appuyant sur ces concepts fondamentaux, examinons comment Randflake ID met ces idées en œuvre en pratique.

La structure de Randflake ID comprend un unix timestamp de 30 bits avec une précision à la seconde, un node ID de 17 bits, un compteur local de 17 bits et un block cipher de 64 bits fondé sur l'algorithme sparx64.

Voici quelques décisions de conception :

- Certaines instances de machines virtuelles dans Google Cloud Platform peuvent synchroniser l'horloge avec une précision de 0,2 ms, mais ce niveau d'exactitude n'est pas disponible sur l'Internet public ni chez d'autres fournisseurs cloud.

- Nous avons choisi une précision à la seconde, car nous ne pouvons synchroniser efficacement l'horloge entre les nœuds qu'avec une résolution de quelques millisecondes.

- Un node ID de 17 bits permet 131072 générateurs individuels simultanés, lesquels peuvent être attribués par processus, par cœur ou par thread.

- Dans les systèmes à haut throughput, un compteur local de 17 bits peut s'avérer insuffisant. Pour répondre au throughput requis, nous pouvons affecter plusieurs générateurs, chacun disposant d'un node ID distinct, afin qu'ils opèrent au sein d'un même processus ou thread.

- Nous avons adopté sparx64 comme block cipher de 64 bits, un block cipher léger et moderne basé sur une structure ARX.

- Les identifiants Randflake ID offrent une traçabilité interne, ne révélant leur node ID et leur timestamp d'origine qu'aux détenteurs de la clé secrète.

- Le throughput maximal théorique est de 17 179 869 184 ID/s, ce qui est suffisant pour la plupart des applications à l'échelle mondiale.

## Pseudocode de la génération de Randflake ID

Afin d'illustrer davantage le processus de génération de Randflake ID, le pseudocode Python suivant fournit une implémentation simplifiée :

```python
import time
import struct
from .sparx64 import Sparx64

# Constantes
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Dimanche 27 octobre 2024 à 03:33:20 UTC

# Allocation des bits
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bits pour le timestamp (durée de vie de 34 ans)
RANDFLAKE_NODE_BITS = 17  # 17 bits pour le node id (max 131072 nœuds)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bits pour la séquence (max 131072 séquences)

# Constantes dérivées
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

Une implémentation de Randflake prête pour la production, intégrant un mécanisme de lease de node ID, est disponible sur [GitHub](https://github.com/gosuda/randflake).

## Autres considérations

Dans cette section, nous abordons quelques considérations supplémentaires pour l'implémentation de Randflake ID.

### Coordination des node ID

Nous recommandons une coordination des node ID fondée sur des leases.

Dans cette approche, un service central de coordination attribue un node ID unique à chaque générateur.

Ce node ID n'est pas réattribué pendant la durée du lease afin de garantir l'unicité, ce qui réduit la nécessité de communications fréquentes avec le service de coordination.

Le générateur détenteur du lease peut demander son renouvellement auprès du service de coordination si la condition de renouvellement est satisfaite.

La condition de renouvellement désigne un ensemble de critères devant être remplis pour que le lease soit renouvelé, par exemple le fait que le générateur soit toujours actif et ait besoin du node ID.

Le leaseholder est le détenteur actuel de la plage de node ID.

Le lease est considéré comme actif et non expiré s'il se trouve dans sa période de validité.

De cette manière, nous pouvons réduire le nombre de round trips à un par période de renouvellement de lease, ce qui minimise la latence et améliore l'efficacité dans les systèmes distribués.

### Atténuation des défauts d'horloge

Le service de lease doit vérifier la cohérence du timestamp lors de l'allocation d'un lease. L'instant de début du lease attribué doit être supérieur ou égal à l'instant de début du dernier lease.

Le générateur doit rejeter la requête si le timestamp actuel est inférieur à l'instant de début du lease ou supérieur à l'instant de fin du lease.

Cette procédure est importante pour préserver l'unicité des identifiants générés lorsque l'horloge effectue un saut en arrière. Par exemple, si une horloge recule, un nouveau lease pourrait être attribué avec un instant de début antérieur à celui d'un lease précédemment attribué, ce qui pourrait entraîner la génération d'identifiants en double. En rejetant les requêtes dont les timestamps se situent dans une période de lease existante, nous prévenons ce scénario et maintenons l'unicité des identifiants.

### Uniformité de la distribution des identifiants

![Histogramme de la distribution des identifiants](/assets/images/randflake/histogram.png)

D'après l'histogramme ci-dessus, nous pouvons observer que la distribution des identifiants Randflake ID générés est très uniforme. Cela indique que la distribution des identifiants peut être utilisée directement comme sharding key.

## Conclusion

Dans cet article, nous avons présenté Randflake, un algorithme novateur de génération d'identifiants qui combine les avantages de Snowflake et de Sparx64.

Nous espérons que cet article vous aura apporté une compréhension exhaustive de Randflake et de son implémentation.

Vous pouvez trouver le code source complet de Randflake sur [GitHub](https://github.com/gosuda/randflake).

Si vous avez des questions ou des suggestions, n'hésitez pas à nous contacter. Nous recherchons également des contributeurs pour aider à améliorer Randflake et à l'implémenter dans d'autres langages de programmation.

Nous prévoyons de publier un service de coordination prêt pour la production pour Randflake et Snowflake, qui sera diffusé en open source sur GitHub. Restez à l'écoute pour les mises à jour !
