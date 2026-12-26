---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Exploring the Scalable Execution of Go Servers in dotnet aspire
description: 'How to execute Go servers scalably with .NET Aspire: an example of horizontal scaling and automated configuration using a YARP reverse proxy.'
language: en
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspire is a tool created to assist developers in cloud-native development and configuration as cloud-native environments proliferate. This tool enables .NET developers to easily deploy .NET projects, various cloud-native infrastructure components, and services or containers written in other languages.

Naturally, with technologies ranging from Docker to Kubernetes having been released and operated, a considerable number of fields, industries, and developers have been migrating, and have already migrated, from traditional on-premises environments to cloud-native environments. It is now a mature domain. Consequently, I believe there is no need to explain the conventional inconveniences regarding hostnames, port configurations, firewalls, metrics management, and the like.

Therefore, even judging from the explanations above, one may find it entirely difficult to grasp what dotnet aspire actually is. This is because Microsoft itself has not provided a precise definition for it. Accordingly, I shall not offer a separate definition either. However, since this article will utilize the fundamental features of dotnet aspire as I understand them, you may refer to them to establish your own perspective.

## Project Configuration

### Creating a dotnet aspire Project

If you do not have the dotnet aspire templates, you must install them first. Install the templates using the following command. If you do not have .NET installed, please install it yourself.

```bash
dotnet new install Aspire.ProjectTemplates
```

Next, create a new solution in an appropriate directory.

```bash
dotnet new sln
```

Thereafter, execute the following command in the solution directory to create a project based on the aspire-apphost template.

```bash
dotnet new aspire-apphost -o AppHost
```

This creates an aspire-apphost project containing only minimal code for initial setup.

### Adding Valkey

Now, let us add Valkey in a straightforward manner.

Before adding it directly, it should be noted that dotnet aspire provides a variety of third-party solutions through community hosting.  
Naturally, Valkey can also be supported via such community hosting and can be easily utilized through the following NuGet package.

```bash
dotnet add package Aspire.Hosting.Valkey
```

A variety of other integrated hosting options are provided, which can be reviewed [here](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Returning to Valkey, open the `Program.cs` file in the `AppHost` project and modify it as follows.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` is an implementation of the `IResourceBuilder` interface that holds the information required to build the Valkey service.  
`WithDataVolume` creates a volume for storing cache data, while `WithPersistence` enables the cache data to be persisted continuously.  
At this point, it appears to perform a role similar to `volumes` in `docker-compose`.  
Naturally, this is something that you can also implement without much difficulty.  
However, since that lies beyond the scope of this article, I will not discuss it here.

### Creating a Go Echo Server

Next, let us add a simple Go server.  
First, create a workspace in the solution directory using `go work init`.  
For .NET developers, a Go workspace can be regarded as analogous to a solution.

Then, create a directory named `EchoServer`, navigate into it, and execute `go mod init EchoServer`.  
This command creates a Go module. .NET developers may understand a module as being analogous to a project.  
Next, create a `main.go` file and write the following code.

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

When the Aspire AppHost runs, it injects the `PORT` environment variable specifying the port on which to listen, and this server reads that port and starts accordingly.  
It is a simple server that receives the `name` query parameter and returns `Hello, {name}`.

Now, let us add this server to dotnet aspire.

### Adding the Echo Server to aspire

Return to the Aspire AppHost project where Valkey was added, and install the community hosting package for the Go language.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Then, open the `Program.cs` file and add the following statements.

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

Here, `echoServer` is an implementation of the `IResourceBuilder` interface containing the information required to build the Go server.  
The `AddGolangApp` method just added is an extension method of the custom host for adding a Go server.  
One can observe that it statically uses port 3000 and injects the `PORT` environment variable.  
Finally, `WithExternalHttpEndpoints` makes the endpoint externally accessible.

For testing, if you access `http://localhost:3000/?name=world`, you will be able to verify that `Hello, world` is output.

However, dotnet aspire currently imposes a severe penalty on non-.NET projects.  
That penalty is...

## Project Scaling

### How Do We Achieve Horizontal Scaling?

Currently, dotnet aspire provides the `WithReplica` option only for builders of .NET projects added via the `AddProject` method.  
It does not provide this option for external projects such as Go hosts or `AddContainer`.

Consequently, one must implement horizontal scaling manually using a separate load balancer or reverse proxy.  
However, since such a reverse proxy could become a SPOF, it is preferable for the reverse proxy itself to support the `WithReplica` option.  
Therefore, the reverse proxy must inevitably be a .NET project.

Until now, I have addressed this problem using methods such as nginx, Traefik, or custom implementations; however, once constrained to a .NET project, I had no immediate solution at hand.  
Thus, I searched for a reverse proxy implemented in .NET and fortunately found an option called [YARP](https://microsoft.github.io/reverse-proxy/).  
Since YARP is a reverse proxy implemented in .NET that can also function as a load balancer and provides a wide range of features, I judged it to be a sound choice.

Now, let us add YARP.

### Configuring a Reverse Proxy with YARP

First, create a project to use YARP.

```bash
dotnet new web -n ReverseProxy
```

Then, navigate into the project directory and install YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Once the installation is complete, open the `Program.cs` file and write the following code.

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

This code represents the basic configuration required to use YARP.  
`routes` holds the routing information to be used by the reverse proxy, and `clusters` holds the cluster information to be used by the reverse proxy.  
This information is loaded into the reverse proxy via the `LoadFromMemory` method.  
Finally, the `MapReverseProxy` method is used to map and run the reverse proxy.

For practical use, add a reference to the reverse proxy project in the aspire apphost project, and add and modify the following statements in `Program.cs`.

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

Now the reverse proxy can reference the echo server.  
The architecture is transitioning such that incoming external requests are received by the reverse proxy and forwarded to the echo server.

### Modifying the Reverse Proxy

First, we must change the listening address of the project assigned to the reverse proxy.  
Remove `applicationUrl` from the `Properties/launchSettings.json` file.  
Then, open the `Program.cs` file and make extensive modifications as follows.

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

First, modify the information for `routes` and `clusters`.  
Add `echo-route` and `echo-cluster`, respectively, to configure requests to be forwarded to the echo server.  
Then, modify the code so that the address of the echo server is read from an environment variable.

The naming convention for this address is `services__{service-name}__http__{index}`.  
In the case of the echo server, the service name is `echo-server`, and because it is a single instance, `0` is used as the index.  
If an ASP.NET Core server were added, multiple instances could be created via `WithReplica`, so one would increment the index accordingly.  
The fallback value `http://localhost:8080` is a meaningless dummy value.

Now, if you run the project and access `http://localhost:3000/?name=world`, you will verify that `Hello, world` is still output.

### Scaling Idea

We have now confirmed that a Go server can be added to dotnet aspire and that requests can be forwarded to it through a reverse proxy.  
Accordingly, we can extend this process so that it can be implemented programmatically.  
For example, we can create multiple instances of the echo server by appending a numerical suffix to the service name and automatically add the corresponding configurations to the reverse proxy.

Modify the code utilizing the reverse proxy and echo server in the `Program.cs` file of the aspire apphost project as follows.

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

Then, modify the `Program.cs` file of the reverse proxy project as follows.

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

This adds destination configurations for the eight echo server instances.  
The reverse proxy now possesses destination information for the expanded set of echo servers and can forward requests accordingly.  
If you access the existing `http://localhost:3000/?name=world` endpoint, you will confirm that `Hello, world` is still output.

## Conclusion

In this article, I have explained the process of adding a Go server to dotnet aspire and forwarding requests to it via a reverse proxy.  
However, regarding scaling, I have not written everything here; instead, I have prepared an example demonstrating a more programmatic implementation via environment variables in a separate repository.  
For detailed project configuration and code, please refer to [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Personally, I anticipate that dotnet aspire will fulfill its own distinct role as an alternative to Docker Compose and as a cloud deployment tool.  
Given that a [generator](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) for creating Docker Compose files and Kubernetes manifests already exists, I believe accessibility to infrastructure tools for general developers has improved.
