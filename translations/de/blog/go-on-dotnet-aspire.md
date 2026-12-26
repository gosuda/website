---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Skalierbare Ausführung eines Go-Servers in dotnet aspire
description: 'Wie man einen Go-Server mit .NET Aspire skalierbar ausführt: Ein Beispiel für horizontale Skalierung und automatisierte Konfiguration unter Verwendung eines YARP Reverse Proxy.'
language: de
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspire ist ein Werkzeug, das im Zuge der zunehmenden Verbreitung von Cloud-Native-Umgebungen entwickelt wurde, um Entwickler bei der Cloud-Native-Entwicklung und -Konfiguration zu unterstützen. Dieses Werkzeug ermöglicht es .NET-Entwicklern, .NET-Projekte, diverse Cloud-Native-Infrastrukturen sowie in anderen Sprachen geschriebene Services oder Container auf einfache Weise bereitzustellen.

Selbstverständlich haben sich Technologien von Docker bis k8s etabliert und werden im Produktivbetrieb eingesetzt; eine beträchtliche Anzahl von Fachbereichen, Branchen und Entwicklern migriert aus traditionellen On-Premises-Umgebungen in Cloud-Native-Umgebungen oder hat diesen Übergang bereits vollzogen. Es handelt sich mittlerweile um ein ausgereiftes Fachgebiet. Daher erscheint es nicht erforderlich, die bisher bestehenden Unannehmlichkeiten hinsichtlich Hostnamen, Port-Konfiguration, Firewalls, Metrikverwaltung und dergleichen gesondert zu erläutern.

Selbst unter Berücksichtigung der obigen Ausführungen wird man sich daher kaum unmittelbar vorstellen können, was dotnet aspire genau ist. Der Grund dafür ist, dass nicht einmal Microsoft eine präzise Definition vorgibt. Aus diesem Grund werde auch ich keine gesonderte Definition vornehmen. Da in diesem Artikel jedoch die von mir verstandenen grundlegenden Funktionen von dotnet aspire zur Anwendung kommen, möge der Leser dies als Orientierungshilfe heranziehen und eine eigene Einordnung vornehmen.

## Projektkonfiguration

### Erstellung eines dotnet aspire-Projekts

Sofern das dotnet aspire-Template noch nicht vorhanden ist, muss dieses zunächst installiert werden. Installieren Sie das Template mithilfe des folgenden Befehls. Sollte .NET nicht installiert sein, nehmen Sie die Installation bitte eigenständig vor.

```bash
dotnet new install Aspire.ProjectTemplates
```

Erstellen Sie anschließend in einem geeigneten Verzeichnis eine neue Solution.

```bash
dotnet new sln
```

Führen Sie daraufhin im Solution-Verzeichnis den folgenden Befehl aus, um ein Projekt auf Basis des `aspire-apphost`-Templates zu erstellen.

```bash
dotnet new aspire-apphost -o AppHost
```

Daraufhin wird ein `aspire-apphost`-Projekt erstellt, das lediglich einfachen Code für die Einrichtung enthält.

### Hinzufügen von Valkey

Nun fügen wir auf einfache Weise Valkey hinzu.

Unmittelbar vor dem Hinzufügen sei darauf hingewiesen, dass dotnet aspire über Community Hosting diverse Third-Party-Lösungen bereitstellt.  
Selbstverständlich kann auch Valkey von diesem Community Hosting unterstützt werden und lässt sich über das folgende NuGet-Paket unkompliziert nutzen.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Darüber hinaus werden verschiedene integrierte Hosting-Optionen bereitgestellt, die [hier](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview) eingesehen werden können.  
Zurück zu Valkey: Öffnen Sie die Datei `Program.cs` im AppHost-Projekt und passen Sie diese wie folgt an.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` ist eine Implementierung des Interfaces `IResourceBuilder`, das die Informationen zum Erstellen des Valkey-Services enthält.  
`WithDataVolume` erzeugt ein Volume zur Speicherung der Cache-Daten, während `WithPersistence` eine persistente Speicherung der Cache-Daten ermöglicht.  
Bis zu diesem Punkt scheint dies eine ähnliche Funktion wie `volumes` in `docker-compose` zu erfüllen.  
Selbstverständlich lässt sich dies auch von Ihnen ohne größeren Aufwand umsetzen.  
Da dies jedoch den Rahmen dieses Artikels überschreitet, wird an dieser Stelle nicht weiter darauf eingegangen.

### Erstellung eines Go Echo-Servers

Als Nächstes fügen wir einen einfachen Server in der Sprache Go hinzu.  
Erstellen Sie zunächst im Solution-Verzeichnis mithilfe von `go work init` einen Workspace.  
Für .NET-Entwickler lässt sich ein Go-Workspace als Äquivalent zu einer Solution betrachten.

Erstellen Sie anschließend ein Verzeichnis namens `EchoServer`, wechseln Sie in dieses hinein und führen Sie `go mod init EchoServer` aus.  
Durch diesen Befehl wird ein Go-Modul erstellt. Ein Modul kann aus Sicht eines .NET-Entwicklers als Äquivalent zu einem Projekt verstanden werden.  
Erstellen Sie sodann die Datei `main.go` und fügen Sie den folgenden Inhalt ein.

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

Wenn Aspire AppHost gestartet wird und die Umgebungsvariable `PORT` injiziert, auf der der Server auf Anfragen lauschen soll, liest dieser Server den entsprechenden Port aus und startet den Betrieb.  
Es handelt sich um einen einfachen Server, der den Query-Parameter `name` entgegennimmt und `Hello, {name}` zurückgibt.

Nun fügen wir diesen Server zu dotnet aspire hinzu.

### Hinzufügen des Echo-Servers zu aspire

Wechseln Sie erneut in das Aspire AppHost-Projekt, dem zuvor Valkey hinzugefügt wurde, und ergänzen Sie das Community Hosting für die Sprache Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Öffnen Sie anschließend die Datei `Program.cs` und fügen Sie die folgenden Anweisungen hinzu.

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

Hierbei ist `echoServer` eine Implementierung des Interfaces `IResourceBuilder`, das die Informationen zum Erstellen des Go-Servers enthält.  
Die soeben hinzugefügte Methode `AddGolangApp` ist eine Erweiterungsmethode eines benutzerdefinierten Hosts zum Einbinden eines Go-Servers.  
Es ist erkennbar, dass fest der Port 3000 verwendet und die Umgebungsvariable `PORT` injiziert wird.  
Abschließend ermöglicht `WithExternalHttpEndpoints` den Zugriff von außen.

Wenn Sie zu Testzwecken `http://localhost:3000/?name=world` aufrufen, können Sie feststellen, dass `Hello, world` ausgegeben wird.

Gegenwärtig besteht jedoch in dotnet aspire ein erheblicher Nachteil für Non-.NET-Projekte.  
Dieser besteht darin, dass...

## Erweiterung des Projekts

### Wie erfolgt die horizontale Skalierung?

Derzeit stellt dotnet aspire die Option `WithReplica` ausschließlich für Builder von .NET-Projekten bereit, die über die Methode `AddProject` hinzugefügt wurden.  
Für externe Projekte wie den Go-Host oder `AddContainer` wird diese Option jedoch nicht angeboten.

Folglich muss eine entsprechende Lösung mithilfe eines separaten Load Balancers oder Reverse Proxy eigenständig implementiert werden.  
Da der betreffende Reverse Proxy in diesem Fall jedoch zu einem SPOF werden kann, ist es ratsam, dass der Reverse Proxy die Option `WithReplica` unterstützt.  
Daraus folgt zwangsläufig, dass es sich bei dem Reverse Proxy um ein .NET-Projekt handeln muss.

Bislang wurden für derartige Problemstellungen Ansätze wie nginx, Traefik oder Eigenimplementierungen herangezogen; unter der Einschränkung eines .NET-Projekts stand mir jedoch zunächst keine unmittelbare Lösung zur Verfügung.  
Daher suchte ich nach einem in .NET implementierten Reverse Proxy und fand erfreulicherweise die Alternative [YARP](https://microsoft.github.io/reverse-proxy/).  
Da YARP ein in .NET implementierter Reverse Proxy ist, der zugleich die Rolle eines Load Balancers übernehmen kann und vielfältige Funktionen bietet, wurde er als geeignete Wahl bewertet.

Nun fügen wir YARP hinzu.

### Konfiguration eines Reverse Proxy mit YARP

Erstellen Sie zunächst ein Projekt für die Verwendung von YARP.

```bash
dotnet new web -n ReverseProxy
```

Wechseln Sie anschließend in das Projektverzeichnis und installieren Sie YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Nach Abschluss der Installation öffnen Sie die Datei `Program.cs` und verfassen den folgenden Code.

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

Bei diesem Code handelt es sich um die grundlegende Implementierung für die Nutzung von YARP.  
`routes` enthält die vom Reverse Proxy zu verwendenden Routing-Informationen, während `clusters` die vom Reverse Proxy zu verwendenden Cluster-Informationen speichert.  
Diese Informationen werden mithilfe der Methode `LoadFromMemory` in den Reverse Proxy geladen.  
Abschließend wird der Reverse Proxy mittels der Methode `MapReverseProxy` zugeordnet und ausgeführt.

Fügen Sie für die praktische Nutzung im `aspire-apphost`-Projekt einen Verweis auf das Reverse-Proxy-Projekt hinzu und ergänzen sowie modifizieren Sie die folgenden Anweisungen in der Datei `Program.cs`.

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

Nun kann der Reverse Proxy den Echo-Server referenzieren.  
Die Architektur wird dahingehend verändert, dass eingehende externe Anfragen vom Reverse Proxy entgegengenommen und an den Echo-Server weitergeleitet werden.

### Anpassung des Reverse Proxy

Zunächst muss die Listening-Adresse des dem Reverse Proxy zugewiesenen Projekts geändert werden.  
Entfernen Sie den Eintrag `applicationUrl` innerhalb der Datei `Properties/launchSettings.json`.  
Öffnen Sie anschließend die Datei `Program.cs` und nehmen Sie die folgende umfassende Änderung vor.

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

Zunächst werden die Informationen für `routes` und `clusters` angepasst.  
Es werden jeweils `echo-route` und `echo-cluster` hinzugefügt, um Anfragen an den Echo-Server weiterzuleiten.  
Zudem wird die Adresse des Echo-Servers so konfiguriert, dass sie aus einer Umgebungsvariablen ausgelesen und verwendet wird.

Die Regel für diese Adresse lautet `services__{service-name}__http__{index}`.  
Im Falle des Echo-Servers lautet der Service-Name `echo-server`, und da es sich um eine einzelne Instanz handelt, wird als Index `0` verwendet.  
Sollte ein ASP.NET Core-Server hinzugefügt werden, können über `WithReplica` mehrere Instanzen erzeugt werden, sodass der Index entsprechend inkrementiert werden kann.  
Der als Ausnahmebehandlung angegebene Wert `http://localhost:8080` ist ein bedeutungsloser Platzhalterwert.

Wenn Sie nun das Projekt ausführen und `http://localhost:3000/?name=world` aufrufen, können Sie feststellen, dass weiterhin `Hello, world` ausgegeben wird.

### Erweiterungsidee

Damit wurde verifiziert, dass ein Go-Server zu dotnet aspire hinzugefügt und Anfragen über einen Reverse Proxy weitergeleitet werden können.  
Dieser Prozess lässt sich nun dahingehend erweitern, dass er programmatisch umgesetzt werden kann.  
Beispielsweise können durch das Anfügen einer Nummerierung an den Service-Namen des Echo-Servers mehrere Instanzen erstellt und die Konfiguration des Reverse Proxy automatisch ergänzt werden.

Passen Sie den Code, der den Reverse Proxy und den Echo-Server in der Datei `Program.cs` des `aspire-apphost`-Projekts verwendet, wie folgt an.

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

Passen Sie anschließend die Datei `Program.cs` des Reverse-Proxy-Projekts wie folgt an.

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

Für die auf 8 erweiterten Instanzen des Echo-Servers werden die entsprechenden Zielkonfigurationen hinzugefügt.  
Nun verfügt der Reverse Proxy über die Zielinformationen für die skalierten Echo-Server und kann Anfragen an diese weiterleiten.  
Wenn Sie die bisherige Adresse `http://localhost:3000/?name=world` aufrufen, werden Sie feststellen, dass weiterhin `Hello, world` ausgegeben wird.

## Fazit

In diesem Artikel wurde der Prozess beschrieben, einen Go-Server in dotnet aspire einzubinden und Anfragen über einen Reverse Proxy weiterzuleiten.  
Allerdings wurde der Bereich der Skalierung noch nicht vollständig ausgearbeitet; ein Beispiel, das sich über Umgebungsvariablen noch stärker programmatisch umsetzen lässt, wurde in einem separaten Repository bereitgestellt.  
Für eine detaillierte Projektstruktur und den vollständigen Code konsultieren Sie bitte [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Ich persönlich erwarte, dass dotnet aspire als Alternative zu Docker Compose sowie als Cloud-Deployment-Tool eine eigenständige Rolle einnehmen kann.  
Da bereits ein [Generator](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) existiert, der `docker-compose`-Dateien oder k8s-Manifeste erzeugt, bin ich der Ansicht, dass sich die Zugänglichkeit von Infrastrukturwerkzeugen für allgemeine Entwickler weiter verbessert hat.
