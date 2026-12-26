---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Retour d'expérience sur l'utilisation de MLDSA et MLKEM dans le langage Go
description: Présentation de l'utilisation des algorithmes de cryptographie post-quantique MLDSA et MLKEM en langage Go, accompagnée des caractéristiques de chaque algorithme et d'exemples de code.
language: fr
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Aperçu

### Contexte

Depuis déjà un certain temps, la rapidité de calcul des ordinateurs quantiques est perçue comme une menace pour les systèmes cryptographiques existants. En effet, les mécanismes conventionnels tels que RSA ou ECC pourraient être compromis par cette puissance de calcul quantique. Toutefois, à mesure que le concept d'ordinateur quantique s'est concrétisé au fil des dernières années, des solutions alternatives ont commencé à être étudiées et développées, et le NIST a entrepris la standardisation de la PQC (cryptographie post-quantique).

### MLDSA et MLKEM

En août 2024, le NIST a finalement adopté comme standards MLKEM et MLDSA, respectivement fondés sur CRYSTALS-Kyber et CRYSTALS-Dilithium. Ces deux algorithmes reposent sur un problème appelé MLWE (Module Learning with Errors). Nous désignons cette approche sous le nom de cryptographie fondée sur les réseaux euclidiens (lattice-based cryptography).

Comme son nom l'indique, la cryptographie fondée sur les réseaux euclidiens est un système cryptographique reposant sur la difficulté de problèmes mathématiques définis sur un réseau. Bien que nous ne disposions pas d'une maîtrise mathématique approfondie de ce domaine, elle peut être résumée en une phrase comme le `problème de la résolution d'équations linéaires bruitées dans un réseau modulaire`. Il demeure difficile d'en apprécier l'ampleur exacte, mais ce type de problème est réputé suffisamment ardu pour résister même à un ordinateur quantique.

## MLDSA

Examinons d'abord MLDSA.

### Structure

Comme son nom l'indique, MLDSA est un algorithme de signature asymétrique qui comprend les 2 étapes suivantes :

1. Génération de la signature : création d'une signature pour un message à l'aide de la clé privée
2. Vérification de la signature : contrôle de la validité de la signature générée à l'aide de la clé publique

En outre, MLDSA présente les 3 caractéristiques suivantes :

1. strong existential unforgeability : il est impossible de générer une autre signature valide à partir d'une signature donnée et de la clé publique.
2. chosen message attack : il est impossible de produire une nouvelle signature valide à l'aide de la clé publique, même à partir de la signature d'un message quelconque.
3. side-channel attack : la sécurité est renforcée par l'utilisation continue de nouvelles valeurs aléatoires ainsi que de valeurs pseudo-aléatoires dérivées du message lors de la signature.
4. domain separation : l'utilisation de `seed` distinctes pour des paramètres différents permet de prévenir les problèmes de sécurité récurrents.

### Code

Présentons à présent un exemple simple de code en langage Go.  
Dans cet exemple, l'implémentation de mldsa issue de [cloudflare/circl](github.com/cloudflare/circl) a été utilisée.

```go
package main

import (
	"crypto"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
)

func main() {
    // Génère les clés selon la spécification mldsa44.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Génère la signature.
    // Point d'attention : dans la version actuelle au 22 décembre 2024, une erreur survient si l'argument diffère de crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Invoque le scheme de la clé publique afin d'effectuer la vérification.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> La valeur de la signature a été omise en raison de sa longueur excessive. Si vous souhaitez consulter le résultat intégral, veuillez l'exécuter sur le [playground](https://go.dev/play/p/nqbUnKpFW3j).

Bien qu'elle soit encodée en base64, une taille de 3228 octets demeure relativement contraignante.  
L'idée de devoir prochainement échanger des signatures de cette dimension pour se prémunir contre les ordinateurs quantiques paraît quelque peu pesante.

## MLKEM

### Structure

MLKEM est un Key Encapsulation Mechanism (mécanisme d'encapsulation de clé). Un KEM est un algorithme qui emploie la cryptographie à clé publique afin de permettre à deux parties d'établir une clé partagée (shared key). Le mécanisme d'échange de clé de MLKEM suit le processus suivant :

1. Encapsulation de clé : l'émetteur utilise la clé publique du destinataire pour générer un message chiffré (cipher text) ainsi qu'une clé partagée (shared key). Ce message chiffré est transmis initialement au destinataire afin qu'il puisse l'exploiter.
2. Décapsulation de clé : le destinataire utilise sa propre clé privée pour extraire la clé partagée à partir du message chiffré.

MLKEM propose au total 3 ensembles de paramètres : MLKEM-512, MLKEM-768 et MLKEM-1024. Plus la valeur est faible, plus les clés et le texte chiffré sont courts ; plus elle est élevée, plus les clés et le texte chiffré sont longs, et plus le niveau de sécurité est élevé.

### Code

Étant donné que MLKEM doit être ajouté dans go 1.24, la version go 1.24rc1 disponible au moment de la rédaction a été utilisée.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Génère la PrivateKey du destinataire.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // Dans MLKEM, le terme EncapsulationKey est employé plutôt que PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // La clé a été dupliquée afin de montrer simplement qu'il est possible d'extraire puis de réutiliser la clé à l'aide de Bytes() et de NewEncapsulationKeyX de EncapsulationKey.
    // Bien entendu, dans un contexte réel, ce processus correspond à la reconstruction par l'émetteur, sous forme d'objet, de la EncapsulationKey du destinataire publiée au format texte.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // L'émetteur génère le texte chiffré et la clé partagée à l'aide de Encapsulate.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // La clé a été volontairement dupliquée afin d'illustrer la sauvegarde et la récupération de la clé privée du destinataire.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Le destinataire utilise sa clé privée pour effectuer Decapsulate sur le texte chiffré et générer une autre clé partagée.
	sharedKeyReceiver, err := clonedReceiverKey.Decapsulate(cipherText)
	if err != nil {
		panic(err)
	}

	fmt.Println(base64.StdEncoding.EncodeToString(SenderSharedKey))
	fmt.Println(base64.StdEncoding.EncodeToString(sharedKeyReceiver))
}
```

```sh
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
```

On constate ainsi que des clés partagées de taille identique sont générées.

Ce code peut également être consulté sur le [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Conclusion

Les spécifications, les niveaux de sécurité ainsi que les tailles des clés privées, des clés publiques et des signatures ou textes chiffrés de chaque algorithme peuvent être résumés comme suit. Chacun affiche des dimensions considérables, dignes de l'appellation PQC.

| Algorithme  | Niveau de sécurité NIST | Taille de la clé privée | Taille de la clé publique | Taille de la signature/du texte chiffré |
| ----------- | ----------------------- | ----------------------- | ------------------------- | --------------------------------------- |
| ML-DSA-44   | 2                       | 2,560                   | 1,312                     | 2,420                                   |
| ML-DSA-65   | 3                       | 4,032                   | 1,952                     | 3,309                                   |
| ML-DSA-87   | 5                       | 4,896                   | 2,592                     | 4,627                                   |
| ML-KEM-512  | 1                       | 1,632                   | 800                       | 768                                     |
| ML-KEM-768  | 3                       | 2,400                   | 1,184                     | 1,088                                   |
| ML-KEM-1024 | 5                       | 3,168                   | 1,568                     | 1,568                                   |

Grâce à ces algorithmes, nous pouvons espérer bénéficier d'un Internet suffisamment sécurisé même face aux ordinateurs quantiques ; toutefois, il semble inévitable que l'augmentation relative de la taille des clés ainsi que des signatures et des textes chiffrés entraîne un volume de calcul plus important.

Néanmoins, dans la mesure où chaque algorithme est implémenté de manière efficace en langage Go, il convient d'espérer qu'ils seront activement mobilisés aux emplacements appropriés afin de préserver votre sécurité.
