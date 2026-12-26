---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Масштабируемый запуск Go-сервера в dotnet aspire
description: 'Способ масштабируемого запуска Go-сервера в .NET Aspire: пример горизонтального масштабирования и автоматизации конфигурации с использованием YARP reverse proxy.'
language: ru
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspire представляет собой инструмент, созданный для содействия разработчикам в облачно-нативной разработке и конфигурации по мере распространения cloud-native сред. Данный инструмент позволяет разработчикам .NET с легкостью развертывать проекты .NET, разнообразную cloud-native инфраструктуру, а также сервисы и контейнеры, написанные на иных языках программирования.

Разумеется, с появлением и эксплуатацией решений от docker до k8s значительное число отраслей, направлений и разработчиков осуществляют либо уже осуществили переход от традиционных on-premise сред к cloud-native средам. В настоящее время это уже зрелая область. В связи с этим полагаю, что нет необходимости отдельно разъяснять традиционные неудобства, связанные с именами хостов, настройкой портов, межсетевыми экранами и управлением метриками.

Таким образом, даже исходя из приведенных выше описаний, составить исчерпывающее представление о том, что такое dotnet aspire, может быть затруднительно. Причина заключается в том, что сама компания Microsoft не дает ему строгого определения. По этой причине я также воздержусь от формулирования отдельного определения. Вместо этого в данной статье будут использоваться базовые функции dotnet aspire в моем понимании, опираясь на которые читатель сможет самостоятельно определить место этого инструмента в своей работе.

## Конфигурация проекта

### Создание проекта dotnet aspire

При отсутствии шаблонов dotnet aspire необходимо прежде всего выполнить их установку. Установка шаблонов осуществляется следующей командой. Если платформа .NET отсутствует, ее следует установить самостоятельно.

```bash
dotnet new install Aspire.ProjectTemplates
```

Далее в подходящем каталоге создается новое решение (solution).

```bash
dotnet new sln
```

После этого в каталоге решения выполняется следующая команда для создания проекта на основе шаблона aspire-apphost.

```bash
dotnet new aspire-apphost -o AppHost
```

В результате будет создан проект aspire-apphost, содержащий лишь минимальный код для начальной настройки.

### Добавление Valkey

Теперь выполним простое добавление Valkey.

Прежде чем приступить непосредственно к добавлению, следует отметить, что dotnet aspire предоставляет широкий спектр сторонних решений посредством community hosting.  
Разумеется, valkey также поддерживается в рамках community hosting и легко подключается через следующий пакет nuget.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Помимо этого доступны и другие интегрированные варианты хостинга, с которыми можно ознакомиться [здесь](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Возвращаясь к valkey, откроем файл Program.cs в проекте AppHost и внесем следующие изменения.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` является реализацией интерфейса `IResourceBuilder`, содержащей информацию для построения сервиса valkey.  
Метод `WithDataVolume` создает volume для хранения данных кэша, а метод `WithPersistence` обеспечивает постоянное сохранение данных кэша.  
На данном этапе может показаться, что это выполняет роль, аналогичную разделу `volumes` в `docker-compose`.  
Разумеется, подобную функциональность несложно реализовать и самостоятельно.  
Однако этот вопрос выходит за рамки настоящей статьи, поэтому он не будет рассматриваться здесь.

### Создание echo-сервера на языке Go

Теперь добавим простой сервер на языке Go.  
Сначала создадим workspace в каталоге решения с помощью команды `go work init`.  
Для разработчиков .NET workspace в Go можно рассматривать как аналог solution.

Далее создадим каталог EchoServer, перейдем в него и выполним команду `go mod init EchoServer`.  
Эта команда создает модуль Go. Разработчики .NET могут воспринимать модуль как аналог проекта.  
Затем создадим файл `main.go` и запишем в него следующий код.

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

При запуске Aspire AppHost данному серверу передается переменная окружения `PORT`, указывающая порт для listening, после чего сервер считывает этот порт и начинает работу.  
Этот сервер принимает параметр запроса `name` и возвращает строку `Hello, {name}`.

Теперь добавим данный сервер в dotnet aspire.

### Добавление echo-сервера в aspire

Снова перейдем в проект Aspire AppHost, в который ранее был добавлен Valkey, и установим пакет community hosting для языка Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Затем откроем файл Program.cs и добавим следующие строки.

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

Здесь `echoServer` представляет собой реализацию интерфейса `IResourceBuilder`, содержащую сведения для сборки сервера на языке Go.  
Только что добавленный метод `AddGolangApp` является методом расширения пользовательского хоста для подключения сервера на языке Go.  
Можно убедиться, что здесь фиксированно используется порт 3000 и выполняется передача переменной окружения `PORT`.  
Наконец, метод `WithExternalHttpEndpoints` обеспечивает возможность внешнего доступа.

Для проверки можно перейти по адресу `http://localhost:3000/?name=world` и убедиться, что возвращается ответ `Hello, world`.

Однако в настоящее время dotnet aspire накладывает существенное ограничение на проекты, не относящиеся к .NET (non-dotnet project).  
А именно...

## Масштабирование проекта

### Каким образом выполняется горизонтальное масштабирование?

В текущей версии dotnet aspire опция `WithReplica` предоставляется исключительно для builder-объектов проектов .NET, добавленных с помощью метода `AddProject`.  
Для внешних проектов, таких как хосты на языке Go или добавляемых посредством `AddContainer`, данная опция не предусмотрена.

Следовательно, возникает необходимость самостоятельной реализации с использованием отдельного load balancer или reverse proxy.  
Однако в таком случае соответствующий reverse proxy может стать SPOF, ввиду чего целесообразно, чтобы reverse proxy поддерживал опцию `WithReplica`.  
Из этого неизбежно следует, что reverse proxy должен представлять собой проект .NET.

До сих пор для решения подобных задач применялись nginx, trafik, собственные реализации и другие подходы, однако при ограничении, требующем использования проекта .NET, привычные средства оказывались неприменимы.  
Поэтому был выполнен поиск reverse proxy, реализованного на .NET, и, к счастью, нашлось решение [YARP](https://microsoft.github.io/reverse-proxy/).  
YARP представляет собой reverse proxy на платформе .NET, способный также выполнять функции load balancer и обладающий широким набором возможностей, в связи с чем он был признан оптимальным выбором.

Теперь перейдем к добавлению YARP.

### Конфигурация reverse proxy с помощью YARP

Сначала создадим проект для использования YARP.

```bash
dotnet new web -n ReverseProxy
```

Далее перейдем в созданный проект и установим YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

После завершения установки откроем файл Program.cs и запишем в него следующий код.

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

Этот код представляет собой базовую конфигурацию для работы с YARP.  
Переменная `routes` содержит сведения о маршрутах, используемых reverse proxy, а `clusters` хранит информацию о кластерах.  
Эти сведения загружаются в reverse proxy посредством метода `LoadFromMemory`.  
Наконец, метод `MapReverseProxy` выполняет сопоставление маршрутов и запуск reverse proxy.

Для практического применения добавим ссылку на проект reverse proxy в проект aspire apphost, а также внесем соответствующие изменения и дополнения в файл Program.cs.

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

Теперь reverse proxy может ссылаться на echo-сервер.  
Архитектура изменяется таким образом, что внешние запросы принимаются reverse proxy и перенаправляются к echo-серверу.

### Модификация reverse proxy

Прежде всего необходимо изменить адрес listening, назначенный проекту reverse proxy.  
Для этого следует удалить параметр `applicationUrl` в файле `Properties/launchSettings.json`.  
После чего откроем файл Program.cs и выполним его масштабную переработку согласно следующему примеру.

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

Сначала обновляются сведения о `routes` и `clusters`.  
Добавляются `echo-route` и `echo-cluster` соответственно, чтобы настроить перенаправление запросов на echo-сервер.  
Затем логика изменяется таким образом, чтобы адрес echo-сервера считывался из переменной окружения.

Правило формирования этого имени имеет вид `services__{service-name}__http__{index}`.  
В случае echo-сервера имя сервиса составляет `echo-server`, и, поскольку используется единственный экземпляр, применяется индекс `0`.  
При добавлении сервера ASP.NET Core с использованием `WithReplica` может создаваться несколько экземпляров, поэтому для обращения к ним следует последовательно увеличивать индекс.  
Указанное в качестве резервного значения `http://localhost:8080` является произвольным значением-заглушкой без смысловой нагрузки.

Если теперь запустить проект и обратиться к `http://localhost:3000/?name=world`, можно убедиться, что по-прежнему возвращается `Hello, world`.

### Идея дальнейшего расширения

К этому моменту мы убедились в возможности добавления Go-сервера в dotnet aspire и перенаправления запросов через reverse proxy.  
Далее данный процесс можно расширить для программной (programmatic) реализации.  
Например, можно создавать множество экземпляров echo-сервера путем добавления нумерации к имени сервиса и автоматически формировать соответствующую конфигурацию для reverse proxy.

Изменим код использования reverse proxy и echo-сервера в файле Program.cs проекта aspire apphost следующим образом.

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

Затем изменим файл Program.cs проекта reverse proxy следующим образом.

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

Таким образом добавляется конфигурация назначений (destinations) для восьми экземпляров echo-сервера.  
Теперь reverse proxy располагает информацией о назначениях всех созданных echo-серверов и способен перенаправлять им запросы.  
При обращении к прежнему адресу `http://localhost:3000/?name=world` можно убедиться, что вывод по-прежнему составляет `Hello, world`.

## Заключение

В данной статье был рассмотрен процесс добавления Go-сервера в dotnet aspire и перенаправления запросов через reverse proxy.  
При этом вопросы масштабирования здесь описаны не в полном объеме; пример более программной (programmatic) реализации с использованием переменных окружения подготовлен в отдельном репозитории.  
Подробную структуру проекта и исходный код можно изучить в репозитории [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Лично я полагаю, что dotnet aspire способен занять собственную нишу в качестве альтернативы docker compose и инструмента облачного развертывания.  
Уже существует [генератор](https://prom3theu5.github.io/aspirational-manifests/generate-command.html), позволяющий формировать конфигурации docker compose и k8s manifest, благодаря чему, как представляется, доступность инфраструктурных инструментов для рядовых разработчиков существенно возросла.
