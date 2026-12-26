---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Ejecución escalable de un servidor Go en dotnet aspire
description: 'Cómo ejecutar un servidor Go de forma escalable con .NET Aspire: ejemplo de escalado horizontal y configuración automatizada mediante el reverse proxy YARP.'
language: es
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## ¿dotnet aspire?

dotnet aspire es una herramienta concebida para asistir a los desarrolladores en el desarrollo y la configuración de entornos cloud-native, a medida que estos continúan proliferando. Esta herramienta permite a los desarrolladores de .NET desplegar con facilidad proyectos .NET, diversas infraestructuras cloud-native, así como servicios o contenedores desarrollados en otros lenguajes.

Naturalmente, desde el lanzamiento y la operación de docker hasta k8s, un número considerable de sectores, industrias y desarrolladores han migrado y continúan migrando desde entornos on-premises tradicionales hacia entornos cloud-native. Se trata ya de un ámbito maduro. Por consiguiente, se considera innecesario exponer los inconvenientes tradicionales relacionados con los nombres de host, la configuración de puertos, los firewalls, la gestión de métricas, entre otros.

No obstante, incluso a partir de las explicaciones precedentes, resulta comprensible que no se perciba con claridad qué es exactamente dotnet aspire. Ello obedece a que ni siquiera Microsoft ha formulado una definición precisa al respecto. En consecuencia, en este artículo tampoco se ofrecerá una definición estricta. Sin embargo, dado que se emplearán las funcionalidades básicas de dotnet aspire según la comprensión del autor, el lector podrá utilizarlas como referencia para establecer su propia postura.

## Configuración del proyecto

### Creación de un proyecto dotnet aspire

Si no se dispone de las plantillas de dotnet aspire, es necesario instalarlas previamente. Ejecute el siguiente comando para instalar las plantillas. Si no cuenta con .NET instalado, deberá proceder a su instalación por cuenta propia.

```bash
dotnet new install Aspire.ProjectTemplates
```

A continuación, cree una nueva solución en un directorio adecuado.

```bash
dotnet new sln
```

Posteriormente, ejecute el siguiente comando en el directorio de la solución para generar un proyecto basado en la plantilla aspire-apphost.

```bash
dotnet new aspire-apphost -o AppHost
```

De este modo, se creará un proyecto aspire-apphost que contiene únicamente el código básico necesario para la configuración inicial.

### Adición de Valkey

A continuación, se procederá a añadir Valkey de forma sencilla.

Antes de incorporarlo directamente, cabe señalar que dotnet aspire ofrece diversas soluciones de terceros mediante community hosting.  
Por supuesto, Valkey también cuenta con soporte a través de dicho community hosting y puede integrarse fácilmente mediante el siguiente paquete nuget.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Además, se dispone de una amplia variedad de integraciones de hosting que pueden consultarse en [este enlace](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Retomando la configuración de Valkey, abra el archivo Program.cs en el proyecto AppHost y modifíquelo de la siguiente manera.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` constituye una implementación de la interfaz `IResourceBuilder`, la cual contiene la información necesaria para compilar y construir el servicio Valkey.  
`WithDataVolume` crea un volumen destinado a almacenar los datos de la caché, mientras que `WithPersistence` permite persistir dichos datos de manera continua.  
En este punto, parece desempeñar una función análoga a `volumes` en `docker-compose`.  
Evidentemente, ustedes también podrían implementar esta funcionalidad sin mayor dificultad.  
Sin embargo, dado que excede el alcance del presente artículo, no se abordará en este momento.

### Creación de un servidor echo en lenguaje Go

A continuación, se añadirá un sencillo servidor implementado en lenguaje Go.  
En primer lugar, cree un workspace en el directorio de la solución mediante el comando `go work init`.  
Para los desarrolladores de .NET, un workspace de Go puede considerarse equivalente a una solución.

Seguidamente, cree un directorio denominado EchoServer, acceda a él y ejecute `go mod init EchoServer`.  
Este comando inicializa un módulo de Go. Para los desarrolladores de .NET, un módulo puede entenderse como el equivalente a un proyecto.  
Posteriormente, cree el archivo `main.go` y escriba el siguiente contenido.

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

Cuando Aspire AppHost se ejecuta e inyecta la variable de entorno `PORT` en la que el servidor debe realizar listening, este servidor lee dicho puerto e inicia su ejecución.  
Se trata de un servidor básico que recibe el parámetro de consulta `name` y devuelve `Hello, {name}`.

Ahora se procederá a incorporar este servidor a dotnet aspire.

### Incorporación del servidor echo a aspire

Regrese al proyecto Aspire AppHost donde se añadió Valkey e incorpore el paquete de community hosting para el lenguaje Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Seguidamente, abra el archivo Program.cs y añada las siguientes instrucciones.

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

En este contexto, `echoServer` es una implementación de la interfaz `IResourceBuilder` que contiene la información necesaria para construir el servidor en lenguaje Go.  
El método `AddGolangApp` recién incorporado es un método de extensión del host personalizado destinado a añadir un servidor en Go.  
Se observa que utiliza de manera fija el puerto 3000 e inyecta la variable de entorno `PORT`.  
Por último, `WithExternalHttpEndpoints` habilita el acceso externo al servicio.

Para realizar una prueba, al acceder a `http://localhost:3000/?name=world` se podrá comprobar que la respuesta devuelta es `Hello, world`.

No obstante, actualmente dotnet aspire impone una limitación severa a los non-dotnet projects.  
Esta limitación consiste precisamente en...

## Escalado del proyecto

### ¿Cómo se realiza entonces el escalado horizontal?

Actualmente, dotnet aspire ofrece la opción `WithReplica` únicamente para el builder de proyectos .NET añadidos mediante el método `AddProject`.  
Sin embargo, no proporciona esta opción para proyectos externos tales como el host de Go o `AddContainer`.

En consecuencia, es necesario implementarlo manualmente utilizando un load balancer o un reverse proxy independiente.  
No obstante, dado que dicho reverse proxy podría convertirse en un SPOF, resulta recomendable que el propio reverse proxy disponga de la opción `WithReplica`.  
Por consiguiente, el reverse proxy debe ser inevitablemente un proyecto .NET.

Hasta ahora, para resolver este tipo de problemas se había recurrido a alternativas como nginx, trafik o implementaciones propias; sin embargo, ante la restricción de que sea un proyecto .NET, no se contaba con una solución inmediata.  
Por ello, se buscaron reverse proxies implementados en .NET y, afortunadamente, existía la opción de [YARP](https://microsoft.github.io/reverse-proxy/).  
Se determinó que YARP constituía una elección idónea, puesto que se trata de un reverse proxy implementado en .NET capaz de desempeñar también funciones de load balancer y de ofrecer diversas características adicionales.

A continuación, se procederá a añadir YARP.

### Configuración del reverse proxy con YARP

En primer lugar, cree un proyecto para utilizar YARP.

```bash
dotnet new web -n ReverseProxy
```

Acceda al proyecto e instale YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Una vez finalizada la instalación, abra el archivo Program.cs e inserte el siguiente código.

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

Este código representa la configuración básica requerida para emplear YARP.  
`routes` contiene la información de enrutamiento que utilizará el reverse proxy, mientras que `clusters` almacena la información de los clústeres correspondientes.  
Estos datos se cargan en el reverse proxy mediante el método `LoadFromMemory`.  
Finalmente, se emplea el método `MapReverseProxy` para mapear y ejecutar el reverse proxy.

Para su uso efectivo, añada una referencia al proyecto del reverse proxy desde el proyecto aspire apphost y agregue o modifique las siguientes instrucciones en el archivo Program.cs.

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

Ahora el reverse proxy puede referenciar al echo server.  
La arquitectura pasa a recibir las solicitudes externas en el reverse proxy y reenviarlas posteriormente al echo server.

### Modificación del reverse proxy

En primer lugar, es necesario modificar la dirección de listening asignada al proyecto del reverse proxy.  
Elimine la propiedad `applicationUrl` del archivo `Properties/launchSettings.json`.  
A continuación, abra el archivo Program.cs y realice las siguientes modificaciones sustanciales.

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

En primer lugar, se actualiza la información de `routes` y `clusters`.  
Se añaden respectivamente `echo-route` y `echo-cluster` con el fin de redirigir las solicitudes hacia el echo server.  
Asimismo, se modifica la configuración para leer la dirección del echo server desde una variable de entorno.

La convención de denominación de dicha dirección es `services__{service-name}__http__{index}`.  
En el caso del echo server, dado que el nombre del servicio es `echo-server` y se trata de una única instancia, se utiliza el índice `0`.  
Si se añadiese un servidor ASP.NET Core, sería posible generar múltiples instancias mediante `WithReplica`, por lo que bastaría con incrementar el índice para acceder a cada una de ellas.  
El valor `http://localhost:8080` establecido en el manejo de excepciones es un valor ficticio carente de significado operativo.

Al ejecutar ahora el proyecto y acceder a `http://localhost:3000/?name=world`, se podrá verificar que continúa devolviendo `Hello, world`.

### Ideas de expansión

Se ha comprobado cómo añadir un servidor Go en dotnet aspire y reenviar solicitudes mediante un reverse proxy.  
A partir de ello, es posible extender este proceso para implementarlo de manera programmatic.  
Por ejemplo, se pueden generar múltiples instancias del echo server añadiendo un sufijo numérico al nombre del servicio y configurar automáticamente el reverse proxy correspondiente.

Modifique el código que emplea el reverse proxy y el echo server en el archivo Program.cs del proyecto aspire apphost de la siguiente manera.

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

A continuación, modifique el archivo Program.cs del proyecto reverse proxy tal como se muestra a continuación.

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

Se añaden configuraciones de destino para las 8 instancias incrementadas del echo server.  
De este modo, el reverse proxy dispone de la información de destino de todas las instancias del echo server y puede distribuir las solicitudes entre ellas.  
Si accede nuevamente a `http://localhost:3000/?name=world`, podrá comprobar que se sigue mostrando `Hello, world`.

## Conclusión

En el presente artículo se ha descrito el procedimiento para añadir un servidor Go en dotnet aspire y reenviar solicitudes a través de un reverse proxy.  
No obstante, no se han expuesto todos los aspectos relativos al escalado, por lo que se ha preparado un ejemplo en un repositorio independiente que muestra cómo implementarlo de forma más programmatic mediante variables de entorno.  
Para consultar en detalle la estructura del proyecto y el código fuente, diríjase a [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Personalmente, el autor considera que dotnet aspire puede desempeñar un papel propio tanto como alternativa a docker compose como en calidad de herramienta de despliegue en la nube.  
Dado que ya existen [generadores](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) capaces de producir docker compose o k8s manifests, se estima que la accesibilidad de los desarrolladores convencionales a las herramientas de infraestructura ha mejorado considerablemente.
