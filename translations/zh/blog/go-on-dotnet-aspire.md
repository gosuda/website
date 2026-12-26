---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: 探索在 dotnet aspire 中可扩展地运行 Go 服务器
description: '使用 .NET Aspire 可扩展地运行 Go 服务器的方法：利用 YARP reverse proxy 实现水平扩展与自动化配置的示例。'
language: zh
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

随着云原生环境的日益普及，dotnet aspire 是一款为辅助开发者进行云原生开发与配置而构建的工具。该工具使 .NET 开发者能够轻松地部署 .NET 项目、各类云原生基础设施以及其他语言编写的服务或容器等。

毋庸置疑，从 docker 到 k8s 的发布与运维，相当多的领域、行业及开发者正从传统的本地部署环境向云原生环境迁移，且部分已完成迁移。该领域现已趋于成熟。因此，笔者认为无需再赘述主机名、端口配置、防火墙及指标管理等方面的既有不便之处。

故而，仅凭上述说明，读者或许仍难以确切理解 dotnet aspire 究竟为何物。其原因在于，就连 Microsoft 也未对其作出精确的定义。因此，笔者亦不打算为其下任何特别的定义。不过，本文将使用笔者所理解的 dotnet aspire 的基本功能，读者可资参考，从而自行界定其定位。

## 项目配置

### 创建 dotnet aspire 项目

若环境中尚未安装 dotnet aspire 模板，则须先行安装。请通过以下命令安装模板。若环境中尚未安装 .NET，则请自行安装。

```bash
dotnet new install Aspire.ProjectTemplates
```

随后，在适当的目录中创建一个新的解决方案。

```bash
dotnet new sln
```

此后，在解决方案目录中执行以下命令，以创建 aspire-apphost 模板的项目。

```bash
dotnet new aspire-apphost -o AppHost
```

此时便会生成一个仅包含基础设置代码的 aspire-apphost 项目。

### 添加 Valkey

下面简要演示如何添加 Valkey。

在正式添加之前，需说明 dotnet aspire 通过 community hosting 提供多种第三方解决方案。  
Valkey 自然也获得了此类 community hosting 的支持，可通过以下 nuget 包轻松使用。

```bash
dotnet add package Aspire.Hosting.Valkey
```

此外还提供多种集成托管方案，详情可参阅[此处](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview)。  
言归正传，回到 valkey，打开 AppHost 项目中的 Program.cs 文件，并作如下修改。

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` 是 `IResourceBuilder` 接口的实现，持有可用于构建 valkey 服务的相关信息。  
`WithDataVolume` 用于创建存储缓存数据的卷，`WithPersistence` 则使缓存数据得以持久化存储。  
就此而言，其作用似乎与 `docker-compose` 中的 `volumes` 相似。  
当然，读者亦可不费吹灰之力地自行构建此类配置。  
然此议题已超出本文探讨范畴，故暂不赘述。

### 创建 Go 语言回显服务器

下面添加一个简单的 Go 语言服务器。  
首先，在解决方案目录中通过 `go work init` 创建工作区。  
对于 .NET 开发者而言，Go 工作区可理解为类似于解决方案的概念。

接着创建名为 EchoServer 的目录，进入该目录后执行 `go mod init EchoServer`。  
该命令用于创建 Go 模块。对于 .NET 开发者而言，模块可理解为类似于项目的概念。  
随后创建 `main.go` 文件，并编写如下代码。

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

当 Aspire AppHost 启动时，该服务器会接收注入的用于 listening 的 `PORT` 环境变量，并读取该端口以启动服务。  
这是一个简单的服务器，仅接收 `name` 查询参数并返回 `Hello, {name}`。

现在，将该服务器添加至 dotnet aspire 中。

### 将回显服务器添加至 aspire

返回此前添加 Valkey 的 Aspire AppHost 项目，添加用于 Go 语言的 community hosting。

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

随后打开 Program.cs 文件，添加如下语句。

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

此处 `echoServer` 是 `IResourceBuilder` 接口的实现，持有可用于构建 Go 语言服务器的相关信息。  
方才添加的 `AddGolangApp` 方法是用于添加 Go 语言服务器的自定义宿主扩展方法。  
可以看到，它固定使用了 3000 端口，并注入了 `PORT` 环境变量。  
最后的 `WithExternalHttpEndpoints` 则用于允许外部访问。

为进行测试，可访问 `http://localhost:3000/?name=world`，此时应能看到页面输出 `Hello, world`。

然而，当前的 dotnet aspire 对 non-dotnet project 存在一项较为严苛的限制。  
那便是...

## 项目扩展

### 那么应如何进行水平扩展？

目前，dotnet aspire 仅向通过 `AddProject` 方法添加的 .NET 项目构建器提供 `WithReplica` 选项。  
而对于 Go 语言宿主或 `AddContainer` 等外部项目，则未提供该选项。

因此，必须借助独立的 load balancer 或 reverse proxy 自行实现。  
然而，如此一来，该 reverse proxy 本身可能会成为 SPOF，故 reverse proxy 最好能够支持 `WithReplica` 选项。  
那么，reverse proxy 便必然应当是一个 .NET 项目。

此前面对此类问题时，笔者曾采用 nginx、trafik 或自行实现等方案，但在须为 .NET 项目这一限制之下，笔者一时并无良策。  
于是，笔者寻找了以 .NET 实现的 reverse proxy，幸而发现了 [YARP](https://microsoft.github.io/reverse-proxy/) 这一选项。  
YARP 是一款以 .NET 实现的 reverse proxy，既可充当 load balancer，亦提供诸多丰富功能，故笔者判断其为上佳之选。

下面开始添加 YARP。

### 使用 YARP 配置 reverse proxy

首先，创建一个用于使用 YARP 的项目。

```bash
dotnet new web -n ReverseProxy
```

随后进入该项目目录并安装 YARP。

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

安装完成后，打开 Program.cs 文件，并编写如下代码。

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

上述代码是使用 YARP 的基础代码。  
`routes` 存储 reverse proxy 所使用的路由信息，`clusters` 存储 reverse proxy 所使用的集群信息。  
这些信息通过 `LoadFromMemory` 方法加载至 reverse proxy 中。  
最后，使用 `MapReverseProxy` 方法映射并运行 reverse proxy。

为了投入实际使用，请在 aspire apphost 项目中添加对 reverse proxy 项目的引用，并在 Program.cs 文件中添加及修改如下语句。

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

至此，reverse proxy 已可引用 echo server。  
架构正逐步演变为：外部传入的请求由 reverse proxy 接收，再转发至 echo server。

### 修改 Reverse proxy

首先，须更改分配给 reverse proxy 项目的 listening 地址。  
请删除 `Properties/launchSettings.json` 文件中的 `applicationUrl`。  
随后打开 Program.cs 文件，作如下大幅修改。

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

首先修改 `routes` 与 `clusters` 的相关信息。  
分别添加 `echo-route` 与 `echo-cluster`，以配置将请求转发至 echo server。  
同时修改为从环境变量中读取并使用 echo server 的地址。

该地址的命名规则为 `services__{service-name}__http__{index}`。  
就 echo server 而言，由于其服务名为 `echo-server` 且为单实例，故索引使用 `0`。  
若添加的是 asp .net core 服务器，因可通过 `WithReplica` 创建多个实例，故可递增索引进行使用。  
作为异常处理默认值出现的 `http://localhost:8080` 并无任何实际意义，仅属无效占位值。

此时运行项目并访问 `http://localhost:3000/?name=world`，应仍可看到页面输出 `Hello, world`。

### 扩展思路

至此，我们已验证了在 dotnet aspire 中添加 Go 服务器，并通过 reverse proxy 转发请求的流程。  
接下来，便可进一步扩展，以 programmatic 的方式实现这一过程。  
例如，可在 echo server 的服务名后附加编号以创建多个实例，并自动添加相应的 reverse proxy 配置。

请将 aspire apphost 项目 Program.cs 文件中使用 reverse proxy 与 echo server 的代码修改如下。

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

并将 reverse proxy 项目的 Program.cs 文件修改如下。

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

为扩展至 8 个的 echo server 实例添加目标地址配置。  
如今，reverse proxy 已持有扩展后各 echo server 的目标地址信息，并能够转发请求。  
访问原有的 `http://localhost:3000/?name=world`，应仍可看到页面输出 `Hello, world`。

## 结语

本文阐述了在 dotnet aspire 中添加 Go 服务器，并通过 reverse proxy 转发请求的整个过程。  
不过，关于扩展部分本文尚未尽述，笔者已在单独的仓库中编写了通过环境变量以更 programmatic 的方式实现的示例。  
详细的项目配置与代码请参阅 [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack)。

就笔者个人而言，期待 dotnet aspire 作为 docker compose 的替代方案以及云部署工具，能够发挥其独特的作用。  
目前已有用于生成 docker compose 或 k8s manifest 的[生成器](https://prom3theu5.github.io/aspirational-manifests/generate-command.html)，笔者认为这亦使得普通开发者能够更加便捷地使用基础设施工具。
