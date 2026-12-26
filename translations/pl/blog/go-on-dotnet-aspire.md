---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Skalowalne uruchamianie serwera Go w środowisku dotnet aspire
description: 'Metoda skalowalnego uruchamiania serwera Go z wykorzystaniem .NET Aspire: przykład skalowania horyzontalnego oraz zautomatyzowanej konfiguracji przy użyciu YARP reverse proxy.'
language: pl
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspire to narzędzie zaprojektowane w celu wspierania programistów w tworzeniu i konfiguracji rozwiązań cloud-native w obliczu rosnącej powszechności tego typu środowisk. Narzędzie to umożliwia programistom .NET łatwe wdrażanie projektów .NET, różnorodnej infrastruktury cloud-native, a także usług lub kontenerów napisanych w innych językach programowania.

Naturalnie, wraz z upowszechnieniem i eksploatacją technologii od docker po k8s, znaczna liczba dziedzin, branż oraz programistów migruje lub już przeprowadziła migrację z tradycyjnych środowisk on-premises do środowisk cloud-native. Jest to obecnie dojrzały obszar technologiczny. W związku z tym nie wydaje się konieczne ponowne omawianie dotychczasowych niedogodności związanych z konfiguracją nazw hostów, portów, zaporami sieciowymi czy zarządzaniem metrykami.

Niemniej jednak nawet na podstawie powyższego opisu trudno jest jednoznacznie uchwycić, czym właściwie jest dotnet aspire. Wynika to z faktu, że nawet firma Microsoft nie przedstawia jego ścisłej definicji. Z tego powodu w niniejszym tekście również nie zostanie zaproponowana odrębna definicja. Zamiast tego wykorzystane zostaną podstawowe funkcje dotnet aspire zgodne z przyjętym tu rozumieniem tego narzędzia, co pozwoli Czytelnikowi samodzielnie określić jego miejsce we własnym kontekście technologicznym.

## Konfiguracja projektu

### Tworzenie projektu dotnet aspire

Jeżeli szablony dotnet aspire nie są jeszcze zainstalowane, należy w pierwszej kolejności przeprowadzić ich instalację. Służy do tego poniższe polecenie. W przypadku braku zainstalowanego środowiska .NET należy zainstalować je samodzielnie.

```bash
dotnet new install Aspire.ProjectTemplates
```

Następnie w wybranym katalogu należy utworzyć nową solucję.

```bash
dotnet new sln
```

Po wykonaniu tego kroku należy uruchomić poniższe polecenie w katalogu solucji, aby utworzyć projekt oparty na szablonie aspire-apphost.

```bash
dotnet new aspire-apphost -o AppHost
```

W rezultacie powstanie projekt aspire-apphost zawierający wyłącznie minimalny kod niezbędny do wstępnej konfiguracji.

### Dodawanie Valkey

Następnie zostanie dodana usługa Valkey.

Przed przystąpieniem do właściwej konfiguracji warto zaznaczyć, że dotnet aspire udostępnia liczne rozwiązania firm trzecich poprzez mechanizm community hosting.  
Również Valkey podlega wsparciu w ramach community hosting i może zostać w prosty sposób zintegrowany za pomocą następującego pakietu NuGet.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Ponadto dostępnych jest wiele innych zintegrowanych rozwiązań hostingowych, z którymi można zapoznać się [tutaj](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Powracając do konfiguracji Valkey, należy otworzyć plik Program.cs w projekcie AppHost i zmodyfikować go w następujący sposób.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` jest implementacją interfejsu `IResourceBuilder`, przechowującą informacje niezbędne do zbudowania usługi Valkey.  
Metoda `WithDataVolume` tworzy wolumen przeznaczony do przechowywania danych cache, natomiast `WithPersistence` zapewnia trwałe zapisywanie danych cache.  
Na tym etapie rozwiązanie to pełni funkcję zbliżoną do sekcji `volumes` w `docker-compose`.  
Oczywiście osiągnięcie podobnego efektu nie stanowi większej trudności również na własną rękę.  
Zagadnienie to wykracza jednak poza zakres niniejszego artykułu, dlatego nie będzie w tym miejscu szerzej omawiane.

### Tworzenie serwera echo w języku Go

Kolejnym krokiem jest dodanie prostego serwera napisanego w języku Go.  
W pierwszej kolejności w katalogu solucji należy utworzyć workspace za pomocą polecenia `go work init`.  
Dla programistów .NET koncepcja workspace w języku Go odpowiada w dużym przybliżeniu pojęciu solucji.

Następnie należy utworzyć katalog o nazwie EchoServer, przejść do jego wnętrza i wykonać polecenie `go mod init EchoServer`.  
Polecenie to inicjuje moduł Go. Z perspektywy programisty .NET moduł można traktować jako odpowiednik projektu.  
Kolejno należy utworzyć plik `main.go` i umieścić w nim następującą zawartość.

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

Podczas uruchamiania przez Aspire AppHost serwer ten otrzymuje zmienną środowiskową `PORT` określającą port dla operacji listening, odczytuje ją i rozpoczyna nasłuchiwanie.  
Jest to prosty serwer przyjmujący parametr zapytania `name` i zwracający w odpowiedzi tekst `Hello, {name}`.

Teraz serwer ten zostanie dodany do projektu dotnet aspire.

### Dodawanie serwera echo do aspire

Należy ponownie przejść do projektu Aspire AppHost, do którego wcześniej dodano Valkey, i zainstalować pakiet community hosting przeznaczony dla języka Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Następnie należy otworzyć plik Program.cs i uzupełnić go o poniższe instrukcje.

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

W tym przypadku `echoServer` jest implementacją interfejsu `IResourceBuilder` zawierającą informacje wymagane do zbudowania serwera w języku Go.  
Dodana metoda `AddGolangApp` stanowi metodę rozszerzającą pochodzącą z niestandardowego hosta, przeznaczoną do rejestrowania aplikacji w języku Go.  
Konfiguracja ta na stałe przydziela port 3000 i wstrzykuje wartość zmiennej środowiskowej `PORT`.  
Z kolei wywołanie `WithExternalHttpEndpoints` umożliwia dostęp do usługi z zewnątrz.

W celu weryfikacji działania można otworzyć adres `http://localhost:3000/?name=world`, co powinno skutkować wyświetleniem komunikatu `Hello, world`.

Obecna wersja dotnet aspire nakłada jednak istotne ograniczenie na projekty typu non-dotnet project.  
Chodzi mianowicie o...

## Skalowanie projektu

### Jak zatem zrealizować skalowanie horyzontalne?

Aktualnie dotnet aspire udostępnia opcję `WithReplica` wyłącznie dla obiektów builder reprezentujących projekty .NET dodawane za pomocą metody `AddProject`.  
Opcja ta nie jest natomiast dostępna dla hostów języka Go ani innych projektów zewnętrznych dodawanych na przykład poprzez `AddContainer`.

W konsekwencji konieczne jest samodzielne wdrożenie odrębnego komponentu typu load balancer lub reverse proxy.  
Ponieważ jednak taki reverse proxy mógłby stać się pojedynczym punktem awarii (SPOF), wskazane jest, aby również on mógł korzystać z opcji `WithReplica`.  
To z kolei sprawia, że reverse proxy musi być zaimplementowany jako projekt .NET.

Choć w przeszłości tego rodzaju problemy rozwiązywano za pomocą narzędzi takich jak nginx, trafik lub własnych implementacji, ograniczenie wymuszające użycie projektu .NET wykluczało dotychczasowe rozwiązania.  
W związku z tym poszukiwano komponentu reverse proxy zrealizowanego w technologii .NET, co doprowadziło do wyboru [YARP](https://microsoft.github.io/reverse-proxy/).  
YARP jest komponentem reverse proxy zaimplementowanym w .NET, który może również pełnić funkcję load balancera i oferuje szeroki zestaw możliwości, dzięki czemu stanowi odpowiedni wybór do tego zadania.

Poniżej przedstawiono proces dodawania i konfiguracji YARP.

### Konfiguracja reverse proxy przy użyciu YARP

Najpierw należy utworzyć projekt, w którym wykorzystany zostanie YARP.

```bash
dotnet new web -n ReverseProxy
```

Następnie należy przejść do katalogu utworzonego projektu i zainstalować pakiet YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Po zakończeniu instalacji należy otworzyć plik Program.cs i umieścić w nim następujący kod.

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

Powyższy kod stanowi podstawową konfigurację wymaganą do uruchomienia YARP.  
Zmienna `routes` przechowuje definicje tras wykorzystywanych przez reverse proxy, natomiast zmienna `clusters` zawiera informacje o klastrach.  
Konfiguracje te są ładowane do reverse proxy za pomocą metody `LoadFromMemory`.  
Na koniec metoda `MapReverseProxy` mapuje i uruchamia mechanizm reverse proxy.

Aby wykorzystać ten projekt w praktyce, należy dodać odwołanie do projektu reverse proxy z poziomu projektu aspire apphost, a następnie zaktualizować plik Program.cs zgodnie z poniższym przykładem.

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

Od tego momentu reverse proxy dysponuje referencją do serwera echo.  
Architektura ulega tym samym zmianie: żądania przychodzące z zewnątrz są odbierane przez reverse proxy i przekazywane do serwera echo.

### Modyfikacja reverse proxy

W pierwszej kolejności należy zmienić adres nasłuchiwania przypisany do projektu reverse proxy.  
W tym celu należy usunąć wpis `applicationUrl` z pliku `Properties/launchSettings.json`.  
Następnie należy otworzyć plik Program.cs i wprowadzić w nim rozbudowane zmiany przedstawione poniżej.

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

Na początku modyfikowane są definicje `routes` oraz `clusters`.  
Dodawane są odpowiednio konfiguracje `echo-route` oraz `echo-cluster`, aby kierować żądania do serwera echo.  
Ponadto adres serwera echo jest odczytywany dynamicznie ze zmiennej środowiskowej.

Schemat nazewnictwa tej zmiennej ma postać `services__{service-name}__http__{index}`.  
W przypadku serwera echo nazwa usługi wynosi `echo-server`, a ze względu na istnienie pojedynczej instancji indeks przyjmuje wartość `0`.  
Jeżeli dodawany byłby serwer ASP.NET Core, metoda `WithReplica` umożliwiłaby uruchomienie wielu instancji, co pozwalałoby na odwoływanie się do nich poprzez inkrementację indeksu.  
Wartość domyślna `http://localhost:8080` użyta w obsłudze wyjątku jest wyłącznie bezużytecznym wypełniaczem.

Po uruchomieniu projektu i przejściu pod adres `http://localhost:3000/?name=world` w dalszym ciągu wyświetlany będzie komunikat `Hello, world`.

### Pomysł na dalsze skalowanie

Na tym etapie potwierdzono już możliwość dodania serwera Go do dotnet aspire oraz przekazywania do niego żądań przez reverse proxy.  
Rozwiązanie to można następnie rozszerzyć, aby realizować cały proces w sposób programmatic.  
Przykładowo możliwe jest utworzenie wielu instancji serwera echo poprzez dodanie numeracji do nazwy usługi oraz automatyczne wygenerowanie odpowiadającej im konfiguracji reverse proxy.

W pliku Program.cs projektu aspire apphost należy zmodyfikować kod odpowiedzialny za konfigurację reverse proxy i serwera echo w następujący sposób.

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

Następnie w pliku Program.cs projektu reverse proxy należy wprowadzić poniższe zmiany.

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

Dla ośmiu uruchomionych instancji serwera echo dodawane są odpowiadające im konfiguracje miejsc docelowych.  
W efekcie reverse proxy posiada informacje o wszystkich instancjach serwera echo i może rozsyłać do nich żądania.  
Ponowne odwiedzenie dotychczasowego adresu `http://localhost:3000/?name=world` nadal zwróci komunikat `Hello, world`.

## Podsumowanie

W niniejszym artykule przedstawiono proces dodawania serwera Go do środowiska dotnet aspire oraz kierowania do niego żądań za pośrednictwem reverse proxy.  
Zagadnienie skalowania nie zostało jednak w pełni wyczerpane w treści wpisu; przykład umożliwiający bardziej programmatic podejście w oparciu o zmienne środowiskowe udostępniono w osobnym repozytorium.  
Szczegółowa struktura projektu oraz kod źródłowy znajdują się w repozytorium [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

W ocenie autora dotnet aspire może odgrywać istotną rolę zarówno jako alternatywa dla docker compose, jak i narzędzie wspomagające wdrażanie aplikacji w chmurze.  
Istnienie [generatora](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) tworzącego pliki docker compose lub manifesty k8s sprawia, że narzędzia infrastrukturalne stają się bardziej przystępne dla ogółu programistów.
