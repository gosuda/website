---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Afprøvning af skalerbar eksekvering af en Go server i dotnet aspire
description: 'Metode til skalerbar eksekvering af en Go server med dotnet Aspire: eksempler på horisontal skalering og automatiseret konfiguration ved hjælp af en YARP reverse proxy.'
language: da
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspire er et værktøj, der er udviklet for at bistå udviklere med cloud-native udvikling og konfiguration i takt med den stigende udbredelse af cloud-native miljøer. Dette værktøj gør det muligt for .NET-udviklere på en enkel måde at deploye .NET-projekter, forskelligartet cloud-native infrastruktur samt services og containers skrevet i andre programmeringssprog.

Med lanceringen og driften af teknologier fra docker til k8s migrerer, og har allerede migreret, en betydelig del af sektorer, industrier og udviklere fra eksisterende on-premises miljøer til cloud-native miljøer. Det er nu et modent felt. Derfor finder jeg det ikke nødvendigt at redegøre yderligere for de hidtidige ulemper forbundet med hostnavne, portkonfiguration, firewalls, metric management og lignende.

Ikke desto mindre kan det umiddelbart ud fra ovenstående beskrivelser være vanskeligt at danne sig et præcist indtryk af, hvad dotnet aspire egentlig er. Årsagen er, at selv Microsoft ikke har givet en eksakt definition. Derfor vil jeg heller ikke fremsætte en særskilt definition. I denne artikel vil jeg imidlertid anvende de grundlæggende funktioner i dotnet aspire, således som jeg forstår dem, så læseren med reference hertil selv kan fastlægge sin egen position.

## Projektkonfiguration

### Oprettelse af et dotnet aspire projekt

Hvis dotnet aspire templates ikke allerede er tilgængelige, skal disse installeres først. Installer templates med følgende kommando. Hvis .net ikke er installeret, bedes De selv foretage installationen.

```bash
dotnet new install Aspire.ProjectTemplates
```

Opret derefter en ny solution i en passende mappe.

```bash
dotnet new sln
```

Eksekver dernæst følgende kommando i solution-mappen for at oprette et projekt baseret på `aspire-apphost` templaten.

```bash
dotnet new aspire-apphost -o AppHost
```

Herved oprettes et `aspire-apphost` projekt, som udelukkende indeholder den minimale kode til opsætning.

### Tilføjelse af Valkey

Lad os nu på en enkel måde tilføje Valkey.

Inden vi tilføjer det direkte, skal det bemærkes, at dotnet aspire tilbyder en række third-party løsninger gennem community hosting.  
Naturligvis understøttes valkey også af denne community hosting og kan nemt anvendes via følgende nuget package.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Derudover tilbydes der en lang række andre integrerede hostings, som kan besigtiges [her](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
For at vende tilbage til valkey åbnes filen Program.cs i projektet AppHost og redigeres som følger.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` er en implementation af `IResourceBuilder` interfacet, som indeholder den nødvendige information til at bygge en valkey service.  
`WithDataVolume` opretter en volume til lagring af cache data, og `WithPersistence` sikrer, at cache data kan lagres persistent.  
Betragtet så langt synes det at udfylde en rolle svarende til `volumes` i `docker-compose`.  
Naturligvis vil De også uden større vanskelighed kunne oprette dette selv.  
Da det imidlertid ligger uden for denne artikels rammer, vil det ikke blive behandlet yderligere her.

### Oprettelse af en echo server i sproget Go

Lad os nu tilføje en enkel server skrevet i sproget Go.  
Først oprettes en workspace i solution-mappen via kommandoen `go work init`.  
For en .NET-udvikler kan en Go workspace betragtes som svarende til en solution.

Opret derefter en mappe med navnet EchoServer, naviger ind i den, og eksekver `go mod init EchoServer`.  
Med denne kommando oprettes et Go module. Et module kan for en .NET-udvikler forstås som svarende til et projekt.  
Opret dernæst filen `main.go` og skriv følgende indhold.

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

Når Aspire AppHost eksekveres og injicerer environment variablen `PORT`, som serveren skal lytte på, indlæser denne server den pågældende port og starter.  
Det er en enkel server, der modtager query-parameteren `name` og returnerer `Hello, {name}`.

Lad os nu tilføje denne server til dotnet aspire.

### Tilføjelse af echo serveren til aspire

Naviger tilbage til det Aspire AppHost projekt, hvor Valkey blev tilføjet, og tilføj community hosting for sproget Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Åbn derefter filen Program.cs og tilføj følgende erklæringer.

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

Her er `echoServer` en implementation af `IResourceBuilder` interfacet, som indeholder informationen til at bygge serveren i sproget Go.  
Den netop tilføjede metode `AddGolangApp` er en extension method på en custom host til at tilføje en Go server.  
Det fremgår, at den fast anvender port 3000 og injicerer environment variablen `PORT`.  
Endelig sikrer `WithExternalHttpEndpoints`, at der er adgang udefra.

For at teste løsningen kan De tilgå `http://localhost:3000/?name=world`, hvorefter De vil kunne konstatere, at `Hello, world` bliver udskrevet.

Imidlertid er der på nuværende tidspunkt en alvorlig begrænsning for non-dotnet projects i dotnet aspire.  
Det drejer sig nemlig om...

## Skalering af projektet

### Hvordan udføres horisontal skalering da?

På nuværende tidspunkt tilbyder dotnet aspire udelukkende `WithReplica` optionen på builders for .NET-projekter, der er tilføjet via metoden `AddProject`.  
For eksterne projekter såsom en Go language host eller `AddContainer` stilles denne option ikke til rådighed.

Derfor er det nødvendigt selv at implementere dette ved hjælp af en separat load balancer eller reverse proxy.  
Eftersom den pågældende reverse proxy i så fald kan udgøre en SPOF, er det hensigtsmæssigt, at denne reverse proxy understøtter `WithReplica` optionen.  
Følgelig må denne reverse proxy uundgåeligt være et .NET-projekt.

Tidligere har jeg til lignende problemstillinger benyttet metoder såsom nginx, trafik eller egenudviklede løsninger, men med begrænsningen om, at det skulle være et .NET-projekt, havde jeg ikke umiddelbart en løsning ved hånden.  
Derfor søgte jeg efter en reverse proxy implementeret i .NET, og heldigvis fandtes alternativet [YARP](https://microsoft.github.io/reverse-proxy/).  
YARP er en reverse proxy implementeret i .NET, som tillige kan fungere som load balancer og tilbyder en række funktioner, hvorfor jeg vurderede det som et velegnet valg.

Lad os nu tilføje YARP.

### Konfiguration af reverse proxy med YARP

Opret først et projekt til anvendelse af YARP.

```bash
dotnet new web -n ReverseProxy
```

Naviger derefter ind i projektet og installer YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Når installationen er afsluttet, åbnes filen Program.cs og udfyldes som følger.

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

Denne kode udgør det grundlæggende fundament for at anvende YARP.  
`routes` indeholder den route-information, som vores reverse proxy skal anvende, og `clusters` indeholder den cluster-information, som vores reverse proxy skal anvende.  
Disse informationer indlæses i vores reverse proxy via metoden `LoadFromMemory`.  
Afslutningsvis anvendes metoden `MapReverseProxy` til at mappe og eksekvere vores reverse proxy.

Til praktisk anvendelse tilføjes en reference til reverse proxy projektet fra `aspire apphost` projektet, hvorefter følgende kode tilføjes og redigeres i filen Program.cs.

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

Nu kan vores reverse proxy referere til echo serveren.  
Arkitekturen ændres således, at eksterne forespørgsler modtages af vores reverse proxy og videresendes til echo serveren.

### Redigering af reverse proxy

Først skal den listening-adresse, der er tildelt reverse proxy projektet, ændres.  
Fjern `applicationUrl` i filen `Properties/launchSettings.json`.  
Åbn derefter filen Program.cs og foretag en gennemgribende ændring som vist nedenfor.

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

Først redigeres informationen for henholdsvis `routes` og `clusters`.  
`echo-route` og `echo-cluster` tilføjes hver især for at konfigurere videresendelse af forespørgsler til echo serveren.  
Desuden ændres koden således, at echo serverens adresse indlæses fra en environment variabel og anvendes.

Reglen for denne adresse er `services__{service-name}__http__{index}`.  
For echo serveren er service-navnet `echo-server`, og eftersom der er tale om en enkelt instans, anvendes `0` som index.  
Hvis man tilføjer en asp .net core server, kan flere instanser oprettes via `WithReplica`, hvorfor man kan inkrementere og anvende indexet.  
Fallback-værdien `http://localhost:8080` er en vilkårlig dummy-værdi uden betydning.

Hvis De nu eksekverer projektet og tilgår `http://localhost:3000/?name=world`, vil De kunne konstatere, at `Hello, world` stadig udskrives.

### Udvidelsesidéer

Vi har nu konstateret, hvordan man kan tilføje en Go server til dotnet aspire og videresende forespørgsler via en reverse proxy.  
Denne proces kan nu udvides, så den kan implementeres programmatisk.  
For eksempel kan man oprette flere instanser af echo serveren ved at tilføje et nummer efter service-navnet og automatisk tilføje konfigurationen til vores reverse proxy.

Rediger den kode, der anvender reverse proxy og echo server, i filen Program.cs i `aspire apphost` projektet som følger.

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

Rediger dernæst filen Program.cs i reverse proxy projektet som følger.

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

Der tilføjes destination-konfigurationer for de 8 oprettede instanser af echo serveren.  
Nu besidder vores reverse proxy destination-information om de ekstra echo servere og kan videresende forespørgsler til dem.  
Hvis De tilgår den eksisterende adresse `http://localhost:3000/?name=world`, vil De kunne konstatere, at `Hello, world` fortsat udskrives.

## Afslutning

I denne artikel er processen med at tilføje en Go server til dotnet aspire og videresende forespørgsler via en reverse proxy blevet beskrevet.  
Hvad selve skaleringen angår, er det dog endnu ikke fuldstændigt udarbejdet her, men et eksempel, der kan implementeres mere programmatisk via environment variabler, er blevet udarbejdet i et separat repository.  
For detaljeret projektkonfiguration og kode henvises der til [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Personligt forventer jeg, at dotnet aspire vil kunne udfylde sin egen rolle som et alternativ til docker compose og som et værktøj til cloud deployment.  
Da der allerede eksisterer en [generator](https://prom3theu5.github.io/aspirational-manifests/generate-command.html), der kan danne docker compose eller k8s manifests, er det min opfattelse, at almindelige udvikleres adgang til infrastrukturværktøjer er blevet væsentligt forbedret.
