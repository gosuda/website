---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Exécution extensible d'un serveur Go sous dotnet aspire
description: "Méthode d'exécution extensible d'un serveur Go avec .NET Aspire : exemple de horizontal scaling et de configuration automatisée à l'aide du reverse proxy YARP."
language: fr
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire ?

dotnet aspire est un outil conçu pour accompagner les développeurs dans la conception et la configuration d'applications cloud-native, à mesure que l'adoption des environnements cloud-native s'intensifie. Cet outil permet aux développeurs .NET de déployer aisément des projets .NET, diverses infrastructures cloud-native, ainsi que des services ou des containers écrits dans d'autres langages.

Naturellement, de docker jusqu'à k8s, ces technologies ont été lancées et exploitées à grande échelle, et un nombre considérable de secteurs, d'industries et de développeurs ont migré ou sont en train de migrer des environnements on-premises traditionnels vers des environnements cloud-native. Il s'agit désormais d'un domaine parvenu à maturité. Par conséquent, il paraît superflu d'exposer à nouveau les désagréments historiques liés à la gestion des hostnames, de la configuration des ports, des firewalls ou encore des metrics.

Ainsi, même à la lecture des explications précédentes, il est fort probable que la nature exacte de dotnet aspire demeure difficile à cerner. Cela s'explique par le fait que Microsoft lui-même n'en propose pas de définition précise. Par conséquent, je ne m'avancerai pas non plus à en formuler une. Toutefois, dans la mesure où cet article mobilise les fonctionnalités fondamentales de dotnet aspire telles que je les conçois, il vous appartiendra de vous y référer afin de déterminer votre propre positionnement.

## Configuration du projet

### Création d'un projet dotnet aspire

Si vous ne disposez pas encore des templates dotnet aspire, il convient d'abord de procéder à leur installation. Installez-les à l'aide de la commande suivante. Si .NET n'est pas installé sur votre système, veuillez l'installer au préalable.

```bash
dotnet new install Aspire.ProjectTemplates
```

Ensuite, créez une nouvelle solution dans un répertoire approprié.

```bash
dotnet new sln
```

Par la suite, exécutez la commande suivante dans le répertoire de la solution afin de générer un projet fondé sur le template aspire-apphost.

```bash
dotnet new aspire-apphost -o AppHost
```

Un projet aspire-apphost contenant uniquement le code minimal nécessaire à son initialisation est alors créé.

### Ajout de Valkey

Procédons à présent à l'ajout simple de Valkey.

Avant toute chose, il convient de noter que dotnet aspire propose diverses solutions tierces par l'intermédiaire du community hosting.  
Bien entendu, Valkey bénéficie également de ce support de community hosting et peut être aisément intégré via le package nuget suivant.

```bash
dotnet add package Aspire.Hosting.Valkey
```

De nombreuses autres intégrations d'hébergement sont disponibles et consultables [ici](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Pour en revenir à Valkey, ouvrez le fichier Program.cs dans le projet AppHost et modifiez-le comme suit.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` est une implémentation de l'interface `IResourceBuilder` renfermant les informations nécessaires à la construction du service valkey.  
`WithDataVolume` crée le volume destiné au stockage des données du cache, tandis que `WithPersistence` assure la persistance continue de ces données.  
À ce stade, cela semble remplir une fonction analogue à la directive `volumes` de `docker-compose`.  
Naturellement, vous êtes tout à fait en mesure de mettre en place un mécanisme similaire sans grande difficulté.  
Cependant, comme cela dépasse le cadre du présent article, je ne l'aborderai pas ici.

### Création d'un echo server en Go

Ajoutons maintenant un serveur simple écrit en langage Go.  
Tout d'abord, initialisez un workspace dans le répertoire de la solution au moyen de `go work init`.  
Pour les développeurs .NET, un workspace Go peut être assimilé à une solution.

Créez ensuite un répertoire nommé EchoServer, placez-vous à l'intérieur, puis exécutez `go mod init EchoServer`.  
Cette commande initialise un module Go. Pour les développeurs .NET, un module peut être perçu comme l'équivalent d'un projet.  
Créez enfin un fichier `main.go` et rédigez-le comme suit.

```go
package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	addr := os.Getenv("PORT")
	log.Printf("Server started on %s", addr)

	http.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
		name := request.URL.Query().Get("name")
		writer.Write([]byte("Hello, " + name))
	})

	http.ListenAndServe(":"+addr, nil)
}
```

Lorsque l'Aspire AppHost est exécuté, ce serveur reçoit par injection la variable d'environnement `PORT` sur laquelle il doit effectuer le listening, lit ce port et démarre.  
Il s'agit simplement d'un serveur qui récupère le paramètre de requête `name` et renvoie `Hello, {name}`.

Ajoutons à présent ce serveur à dotnet aspire.

### Intégration de l'echo server dans aspire

Revenez dans le projet Aspire AppHost auquel Valkey a été ajouté, puis ajoutez le package de community hosting destiné au langage Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Ouvrez ensuite le fichier Program.cs et ajoutez les instructions suivantes.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

var echoServer = builder.AddGolangApp("echo-server", "../EchoServer")
    .WithHttpEndpoint(port: 3000, env: "PORT")
    .WithExternalHttpEndpoints();

builder.Build().Run();
```

Ici, `echoServer` est une implémentation de l'interface `IResourceBuilder` contenant les informations requises pour construire le serveur Go.  
La méthode `AddGolangApp` que nous venons d'ajouter est une extension method du host personnalisé permettant d'intégrer un serveur Go.  
On constate qu'elle attribue de manière fixe le port 3000 et injecte la variable d'environnement `PORT`.  
Enfin, `WithExternalHttpEndpoints` autorise l'accès depuis l'extérieur.

Pour effectuer un test, accédez à `http://localhost:3000/?name=world` ; vous devriez alors constater que `Hello, world` s'affiche.

Toutefois, dotnet aspire impose actuellement une pénalité importante aux projets non-.NET.  
Il s'agit de...

## Extension du projet

### Comment réaliser alors un horizontal scaling ?

À l'heure actuelle, dotnet aspire ne fournit l'option `WithReplica` qu'au builder des projets .NET ajoutés via la méthode `AddProject`.  
En revanche, il ne propose pas cette option pour les projets externes tels que le host Go ou `AddContainer`.

Par conséquent, il convient de recourir à un load balancer ou à un reverse proxy distinct et de l'implémenter soi-même.  
Cependant, puisque ce reverse proxy est susceptible de devenir un SPOF, il est préférable qu'il puisse bénéficier de l'option `WithReplica`.  
Dès lors, le reverse proxy doit impérativement être un projet .NET.

Jusqu'à présent, face à ce type de problématique, j'ai eu recours à nginx, Traefik ou à des implémentations sur mesure ; toutefois, sous la contrainte d'un projet .NET, je ne disposais d'aucune solution immédiate.  
J'ai donc recherché un reverse proxy implémenté en .NET et, fort heureusement, l'option [YARP](https://microsoft.github.io/reverse-proxy/) existait.  
YARP étant un reverse proxy développé en .NET capable d'assurer également le rôle de load balancer et offrant un large éventail de fonctionnalités, je l'ai jugé particulièrement pertinent.

Procédons maintenant à l'ajout de YARP.

### Configuration d'un reverse proxy avec YARP

Commencez par créer un projet destiné à héberger YARP.

```bash
dotnet new web -n ReverseProxy
```

Déplacez-vous ensuite dans ce projet et installez YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Une fois l'installation achevée, ouvrez le fichier Program.cs et rédigez-le comme suit.

```csharp
using Yarp.ReverseProxy.Configuration;

var builder = WebApplication.CreateBuilder(args);

var routes = new List<RouteConfig>();
var clusters = new List<ClusterConfig>();

builder.Services.AddReverseProxy()
    .LoadFromMemory(routes, clusters);

var app = builder.Build();

app.MapReverseProxy();
app.Run(url: $"http://0.0.0.0:{Environment.GetEnvironmentVariable("PORT") ?? "5000"}");
```

Ce code constitue la base minimale requise pour utiliser YARP.  
`routes` contient les informations de routage utilisées par le reverse proxy, tandis que `clusters` renferme les informations de cluster qu'il exploite.  
Ces données sont chargées dans le reverse proxy à l'aide de la méthode `LoadFromMemory`.  
Enfin, la méthode `MapReverseProxy` permet de mapper et de démarrer le reverse proxy.

Pour une utilisation effective, ajoutez ensuite une référence au projet reverse proxy depuis le projet aspire apphost, puis ajoutez et modifiez les instructions suivantes dans le fichier Program.cs.

```bash
dotnet add reference ../ReverseProxy
```

```csharp
var echoServer = builder.AddGolangApp("echo-server", "../EchoServer")
    .WithHttpEndpoint(env: "PORT");

var reverseProxy = builder.AddProject<Projects.ReverseProxy>("gateway")
    .WithReference(echoServer)
    .WithHttpEndpoint(port: 3000, env: "PORT", isProxied: true)
    .WithExternalHttpEndpoints();
```

Le reverse proxy peut désormais référencer l'echo server.  
L'architecture évolue ainsi vers un modèle dans lequel les requêtes externes sont reçues par le reverse proxy puis transmises à l'echo server.

### Modification du reverse proxy

En premier lieu, il convient de modifier l'adresse de listening attribuée au projet de reverse proxy.  
Supprimez la propriété `applicationUrl` dans le fichier `Properties/launchSettings.json`.  
Ouvrez ensuite le fichier Program.cs et procédez à une refonte substantielle comme indiqué ci-dessous.

```csharp
using Yarp.ReverseProxy.Configuration;

var builder = WebApplication.CreateBuilder(args);

var routes = new List<RouteConfig>
{
    new RouteConfig
    {
        ClusterId = "cluster-echo",
        RouteId = "route-echo",
        Match = new RouteMatch
        {
            Path = "/"
        }
    }
};

var echoServerAddr = Environment.GetEnvironmentVariable("services__echo-server__http__0") ?? "http://localhost:8080";

var clusters = new List<ClusterConfig>
{
    new ClusterConfig
    {
        ClusterId = "cluster-echo",
        Destinations = new Dictionary<string, DestinationConfig>
        {
            { "destination-echo", new DestinationConfig { Address = echoServerAddr } }
        }
    }
};

builder.Services.AddReverseProxy()
    .LoadFromMemory(routes, clusters);

var app = builder.Build();

app.MapReverseProxy();
app.Run(url: $"http://0.0.0.0:{Environment.GetEnvironmentVariable("PORT") ?? "5000"}");
```

Modifiez d'abord les informations relatives à `routes` et `clusters`.  
Ajoutez respectivement `echo-route` et `echo-cluster` afin de configurer l'acheminement des requêtes vers l'echo server.  
Modifiez ensuite le code de manière à lire et utiliser l'adresse de l'echo server à partir de la variable d'environnement.

La convention de nommage de cette adresse est `services__{service-name}__http__{index}`.  
Dans le cas de l'echo server, le nom du service est `echo-server` et, s'agissant d'une instance unique, l'index utilisé est `0`.  
Si vous ajoutiez un serveur ASP.NET Core, plusieurs instances pourraient être créées via `WithReplica`, ce qui permettrait d'incrémenter cet index.  
La valeur par défaut `http://localhost:8080` utilisée pour le traitement de l'absence de variable est une valeur arbitraire dépourvue de signification.

Exécutez maintenant le projet et accédez à `http://localhost:3000/?name=world` ; vous constaterez que `Hello, world` s'affiche toujours.

### Pistes d'extension

Nous avons désormais vérifié l'ajout d'un serveur Go dans dotnet aspire ainsi que la transmission des requêtes via un reverse proxy.  
Il est dès lors envisageable d'étendre ce processus afin de le mettre en œuvre de manière programmatic.  
Par exemple, il est possible de générer plusieurs instances de l'echo server en ajoutant un suffixe numérique au nom du service, et d'injecter automatiquement la configuration correspondante dans le reverse proxy.

Dans le fichier Program.cs du projet aspire apphost, modifiez le code utilisant le reverse proxy et l'echo server comme suit.

```csharp
var reverseProxy = builder.AddProject<Projects.ReverseProxy>("gateway")
    .WithHttpEndpoint(port: 3000, env: "PORT", isProxied: true)
    .WithExternalHttpEndpoints();

for (var i = 0; i < 8; i++)
{
    var echoServer = builder.AddGolangApp($"echo-server-{i}", "../EchoServer")
        .WithHttpEndpoint(env: "PORT");
    reverseProxy.WithReference(echoServer);
}
```

Modifiez ensuite le fichier Program.cs du projet reverse proxy comme suit.

```csharp
var echoServerDestinations = new Dictionary<string, DestinationConfig>();
for (var i = 0; i < 8; i++)
{
    echoServerDestinations[$"destination-{i}"] = new DestinationConfig
    {
        Address = Environment.GetEnvironmentVariable($"services__echo-server-{i}__http__0") ?? "http://localhost:8080"
    };
}

var clusters = new List<ClusterConfig>
{
    new ClusterConfig
    {
        ClusterId = "cluster-echo",
        Destinations = echoServerDestinations
    }
};
```

La configuration des destinations est ainsi ajoutée pour les 8 instances de l'echo server.  
Le reverse proxy dispose désormais des informations de destination relatives à l'ensemble de ces instances et peut leur acheminer les requêtes.  
Si vous accédez de nouveau à `http://localhost:3000/?name=world`, vous constaterez que `Hello, world` continue de s'afficher.

## Conclusion

Dans cet article, nous avons exposé la démarche permettant d'ajouter un serveur Go à dotnet aspire et de relayer les requêtes par l'intermédiaire d'un reverse proxy.  
Cependant, la partie relative à l'extension n'a pas encore été intégralement rédigée ici, et j'ai placé dans un dépôt distinct un exemple permettant une mise en œuvre plus programmatic au moyen des variables d'environnement.  
Pour la structure détaillée du projet et le code complet, veuillez consulter [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

À titre personnel, j'estime que dotnet aspire peut jouer un rôle propre en tant qu'alternative à docker compose et en tant qu'outil de déploiement cloud.  
L'existence d'un [générateur](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) capable de produire des manifests docker compose ou k8s contribue déjà, selon moi, à rendre les outils d'infrastructure plus accessibles aux développeurs généralistes.
