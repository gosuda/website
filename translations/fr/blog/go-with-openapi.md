---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go et l'écosystème OpenAPI
description: Présentation des bibliothèques et des stratégies disponibles pour le développement d'API basées sur OpenAPI en langage Go.
language: fr
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Introduction

Lors du développement d'un serveur Production Backend en langage Go, l'un des premiers défis auxquels la quasi-totalité des développeurs sont confrontés est le suivant :

> Comment documenter une API... ?

Après quelques recherches sur ce sujet, on réalise rapidement qu'il est avantageux de rédiger une documentation conforme à la spécification OpenAPI, ce qui conduit naturellement à rechercher une bibliothèque compatible avec OpenAPI. Cependant, même une fois cette décision prise, un problème ultérieur se présente :

> Il existe de nombreuses bibliothèques liées à OpenAPI... laquelle devrais-je utiliser ?

Ce document constitue une brève présentation de bibliothèques rédigée à l'intention des débutants en Go qui se trouvent dans cette situation. Rédigé à la fin de l'année 2024, il convient, compte tenu de l'évolution constante de l'écosystème du langage, de le consulter tout en surveillant régulièrement les évolutions les plus récentes.

### Stratégies des bibliothèques face à OpenAPI

Comme vous le savez sans doute déjà, OpenAPI est une spécification destinée à définir et documenter clairement les REST API. En définissant les endpoints, les requêtes et les formats de réponse d'une API au format YAML ou JSON, elle apporte une aide précieuse non seulement aux développeurs, mais également en automatisant la génération de code côté frontend et backend, ce qui réduit les répétitions inutiles ainsi que les petites erreurs humaines.

Afin d'intégrer naturellement OpenAPI à un projet, les bibliothèques de l'écosystème Go adoptent principalement les trois stratégies suivantes.

#### 1. Agréger les commentaires Go en un document de spécification OpenAPI

L'une des difficultés lors du développement d'une API conformément à OpenAPI réside dans le fait que la documentation effective et le code qui l'implémente se trouvent dans des fichiers distincts, à des emplacements totalement différents ; par conséquent, il arrive plus souvent qu'on ne le pense que le code soit mis à jour sans la documentation, ou inversement que la documentation soit mise à jour sans le code.

Pour illustrer cela par un exemple simple :

1. La logique relative à l'API est modifiée dans le fichier `./internal/server/user.go`,
2. Tandis que la documentation réelle se trouve dans `./openapi3.yaml`, et la modification correspondante peut être involontairement oubliée.
3. Si une Pull Request est soumise et révisée par des collègues sans que ce problème n'ait été détecté,
4. Les réviseurs ne voyant pas non plus de modification dans `./openapi3.yaml`,
   il peut survenir la situation fâcheuse où la spécification de l'API demeure inchangée alors que son implémentation réelle a été modifiée.

La rédaction de la documentation d'API sous forme de commentaires Go permet d'atténuer ce problème dans une certaine mesure. Étant donné que le code et la documentation résident au même endroit, il est possible de mettre à jour les commentaires en même temps que le code. Il existe des outils qui génèrent automatiquement un document de spécification OpenAPI à partir de ces commentaires.

Le projet emblématique dans cette catégorie est [Swag](https://github.com/swaggo/swag). Swag analyse les commentaires du code Go afin de générer un document au format OpenAPI 2. Son utilisation est simple : il suffit d'écrire des commentaires au-dessus de la fonction handler en respectant le format défini par chaque bibliothèque.

```go
// @Summary Création d'un utilisateur
// @Description Crée un nouvel utilisateur.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "유저 정보"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Lorsque les commentaires sont rédigés ainsi, la CLI nommée Swag les analyse pour générer un document OpenAPI 2. Cette opération est généralement exécutée dans le cadre du processus de CI, et le document de spécification OpenAPI généré est déployé dans le Git Repository, dans le résultat final du build, ou dans un système externe dédié à la gestion de la documentation d'API afin d'être utilisé lors de collaborations avec d'autres projets.

**Avantages :**

- Les commentaires résidant avec le code, **la probabilité que le code réel et la documentation divergent est réduite.**
- Il est possible de **documenter de manière simple et libre** uniquement à l'aide de commentaires, sans outil supplémentaire ni configuration complexe.
- Étant donné que les commentaires n'affectent pas la logique réelle de l'API, cette approche est pratique pour **ajouter des fonctionnalités temporaires qu'il serait délicat d'exposer dans la documentation.**

**Inconvénients :**

- À mesure que le nombre de lignes de commentaires augmente, **la lisibilité d'un fichier de code unique peut se dégrader.**
- Il peut être **difficile d'exprimer** l'intégralité de la spécification d'une API **sous forme de commentaires.**
- Comme la documentation n'impose aucune contrainte au code, **il n'est pas possible de garantir que la documentation OpenAPI corresponde parfaitement à la logique réelle.**

## 2. Générer du code Go à partir d'un document de spécification OpenAPI

Il existe également une approche consistant à placer la Single source of Truth (SSOT) non pas dans le code Go, mais dans la documentation. Elle consiste à définir d'abord la spécification OpenAPI, puis à générer le code Go sur la base du contenu défini. Étant donné que la spécification de l'API génère directement le code, cette approche favorise une culture de développement imposant de concevoir l'API en premier lieu ; comme la définition de la spécification constitue la toute première étape du développement, elle présente l'avantage d'éviter de façon précoce les situations regrettables où un oubli n'est détecté qu'une fois le développement achevé, obligeant à modifier à la fois la spécification et l'ensemble du code.

Les projets les plus représentatifs adoptant cette méthode sont [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) et [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Son utilisation est simple :

1. Rédiger un document YAML ou JSON conforme à la spécification OpenAPI,
2. Exécuter la CLI,
3. Ce qui génère le code Go stub correspondant.
4. Il ne reste alors plus qu'à implémenter manuellement la logique détaillée de chaque API afin que ce stub puisse l'utiliser.

Voici un exemple de code généré par oapi-codegen :

```go
// StrictServerInterface représente l'ensemble des handlers du serveur.
type StrictServerInterface interface {
	// ...
	// Renvoie tous les animaux de compagnie
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Par l'intermédiaire de l'interface ci-dessus, le code généré par oapi-codegen effectue la logique d'analyse et de Validation des query parameters, des headers et du body, puis appelle la method appropriée déclarée dans l'interface. L'utilisateur n'a qu'à fournir une implémentation de cette interface pour achever les travaux nécessaires à la réalisation de l'API.

**Avantages :**

- **La spécification étant élaborée avant le développement**, cela facilite le **travail en parallèle** lorsque plusieurs équipes collaborent.
- Le code correspondant à des **tâches répétitives et fastidieuses** étant **généré automatiquement**, **l'efficacité du travail augmente** tout en demeurant **avantageuse pour le débogage**.
- Il est facile de garantir que **la documentation et le code demeurent en permanence parfaitement alignés**.

**Inconvénients :**

- Si l'on ne maîtrise pas encore la spécification OpenAPI elle-même, **la courbe d'apprentissage initiale est relativement prononcée.**
- La structure du code de gestion des API étant générée automatiquement par le projet, **il peut s'avérer difficile de répondre aux besoins de personnalisation.**

> Commentaire de l'auteur.
> En date d'octobre 2024, le code Go généré par OpenAPI Generator impose non seulement la logique de l'API mais également la structure entière du projet, dont l'architecture rigide produit un code inadapté à l'ajout des diverses fonctionnalités requises dans un véritable environnement de Production. Il est vivement recommandé à ceux qui adoptent cette approche d'utiliser oapi-codegen. L'auteur utilise oapi-codegen + echo + StrictServerInterface.

## 3. Générer un document de spécification OpenAPI à partir du code Go

Lorsque des dizaines, voire des centaines de personnes développent un même serveur, un problème survient inévitablement : la perte d'homogénéité entre les différentes API individuelles. Pour prendre un exemple parlant, si l'on déclare la spécification de plus de 100 API Endpoints dans un seul fichier OpenAPI YAML, ce fichier devient un monstre dépassant les 10 000 lignes ; en ajoutant de nouveaux API Endpoints, l'homogénéité globale de l'API commence inévitablement à se dégrader par des déclarations en double du même modèle, l'omission de certains champs ou encore l'apparition de conventions de nommage de Path non conformes.

Pour résoudre ces problèmes, il serait possible de désigner un Owner dédié à la gestion du fichier OpenAPI YAML, ou de développer un Linter afin de détecter automatiquement les anomalies durant le processus de CI ; toutefois, il est également possible de définir un Domain-specific language (DSL) en langage Go afin d'imposer une uniformité cohérente à l'ensemble des API.

Un projet emblématique utilisant cette technique est Kubernetes (développé en interne sans bibliothèque tierce), et il est également possible d'essayer des projets tels que [go-restful](https://github.com/emicklei/go-restful) ou [goa](https://goa.design/). Voici un exemple d'utilisation de `goa` :

```go
var _ = Service("user", func() {
    Method("create", func() {
        Payload(UserPayload)
        Result(User)
        HTTP(func() {
            POST("/users")
            Response(StatusOK)
        })
    })
})
```

En écrivant ainsi du code Go compilable, on bénéficie de l'avantage de définir simultanément l'implémentation et la documentation de l'API `POST /users`.

**Avantages :**

- Tout découlant du code, **il est aisé de maintenir la cohérence des API à l'échelle de l'ensemble du projet**.
- En tirant parti du système de typage fort de Go, on peut obtenir une **spécification plus précise et exempte d'ambiguïté** qu'en utilisant l'ensemble des fonctionnalités d'OpenAPI 3.

**Inconvénients :**

- **Il est nécessaire d'apprendre le DSL défini par chaque framework**, et **son application à du code existant peut s'avérer difficile.**
- Étant contraint de suivre les règles imposées par le framework, **la liberté et la flexibilité peuvent s'en trouver réduites.**

**En conclusion**

Chaque méthode comporte ses avantages et ses inconvénients, et il importe de sélectionner celle qui convient le mieux aux exigences du projet et aux préférences de l'équipe. Ce qui compte le plus n'est jamais de déterminer quelle approche est intrinsèquement supérieure, mais d'évaluer quelle solution est la plus adaptée à votre situation actuelle afin d'accroître votre productivité et de profiter d'un **départ rapide du bureau** ainsi que d'un **équilibre satisfaisant entre vie professionnelle et vie privée**.

Bien que cet article ait été rédigé à la date d'octobre 2024, l'écosystème Go et OpenAPI est en constante évolution ; en tenant compte du temps écoulé depuis cette rédaction, je vous encourage à suivre régulièrement l'actualité de chaque bibliothèque et projet ainsi que l'évolution de leurs avantages et inconvénients respectifs.

Bonne programmation en Go ! 😘
