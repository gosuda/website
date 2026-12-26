---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: Executando um servidor Go de forma escalável no dotnet aspire
description: 'Como executar um servidor Go de forma escalável com .NET Aspire: exemplo de escalabilidade horizontal e configuração automatizada utilizando o YARP reverse proxy.'
language: pt
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

O dotnet aspire é uma ferramenta concebida para auxiliar os desenvolvedores no desenvolvimento e na configuração de ambientes cloud-native, à medida que tais ambientes se tornam cada vez mais prevalentes. Essa ferramenta permite que desenvolvedores .NET realizem com facilidade o deployment de projetos .NET, de diversas infraestruturas cloud-native, bem como de serviços ou containers escritos em outras linguagens.

Naturalmente, com o lançamento e a operação de tecnologias que abrangem desde o docker até o k8s, um número considerável de setores, indústrias e desenvolvedores tem migrado e continua a migrar de ambientes on-premises tradicionais para ambientes cloud-native. Trata-se, atualmente, de um domínio maduro. Por essa razão, julga-se desnecessário discorrer sobre os inconvenientes preexistentes relativos à gestão de hostnames, configuração de portas, firewalls e métricas.

Dessa forma, mesmo à luz das descrições acima, pode não ser imediatamente evidente o que constitui o dotnet aspire. Isso ocorre porque nem mesmo a Microsoft estabelece uma definição precisa para a ferramenta. Por conseguinte, tampouco será apresentada uma definição formal neste texto. Contudo, dado que este artigo empregará as funcionalidades básicas do dotnet aspire conforme a compreensão do autor, recomenda-se que o leitor utilize o conteúdo apresentado como referência para situar a ferramenta segundo sua própria perspectiva.

## Configuração do Projeto

### Criação de um projeto dotnet aspire

Caso não disponha dos templates do dotnet aspire, é necessário instalá-los primeiramente. Utilize o seguinte comando para instalar os templates. Se o .NET não estiver instalado, providencie sua instalação previamente.

```bash
dotnet new install Aspire.ProjectTemplates
```

Em seguida, crie uma nova solution em um diretório apropriado.

```bash
dotnet new sln
```

Posteriormente, no diretório da solution, execute o seguinte comando para criar um projeto a partir do template aspire-apphost.

```bash
dotnet new aspire-apphost -o AppHost
```

Isso gerará um projeto aspire-apphost contendo apenas o código mínimo necessário para a configuração inicial.

### Adição do Valkey

Procedamos agora à adição do Valkey de maneira simples.

Antes de adicioná-lo diretamente, convém destacar que o dotnet aspire disponibiliza diversas soluções de terceiros por meio do community hosting.  
Naturalmente, o valkey também é contemplado por esse suporte de community hosting e pode ser facilmente utilizado mediante o seguinte pacote nuget.

```bash
dotnet add package Aspire.Hosting.Valkey
```

Além disso, diversas outras integrações de hosting são disponibilizadas e podem ser consultadas [aqui](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview).  
Retornando ao valkey, abra o arquivo Program.cs no projeto AppHost e modifique-o conforme o código a seguir.

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache` é uma implementação da interface `IResourceBuilder`, que contém as informações necessárias para construir o serviço valkey.  
`WithDataVolume` cria um volume destinado ao armazenamento dos dados de cache, enquanto `WithPersistence` assegura a persistência contínua desses dados.  
Até este ponto, observa-se que tais métodos desempenham um papel análogo ao de `volumes` no `docker-compose`.  
Evidentemente, os leitores também podem implementar tais funcionalidades sem grande dificuldade.  
Todavia, por extrapolarem o escopo deste artigo, esses detalhes não serão abordados neste momento.

### Criação de um servidor echo em linguagem Go

A seguir, será adicionado um servidor simples desenvolvido na linguagem Go.  
Inicialmente, crie um workspace no diretório da solution por meio do comando `go work init`.  
Para desenvolvedores .NET, o workspace do Go pode ser compreendido como um conceito análogo ao de uma solution.

Em seguida, crie um diretório denominado EchoServer, acesse-o e execute `go mod init EchoServer`.  
Esse comando cria um módulo Go. Para desenvolvedores .NET, um módulo pode ser entendido como algo semelhante a um projeto.  
Posteriormente, crie o arquivo `main.go` e insira o conteúdo a seguir.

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

Quando o Aspire AppHost é executado e injeta a variável de ambiente `PORT` indicando a porta na qual o servidor deve realizar listening, este servidor lê o valor correspondente e inicia sua execução.  
Trata-se de um servidor simples que recebe o parâmetro de consulta `name` e retorna `Hello, {name}`.

Agora, adicionemos este servidor ao dotnet aspire.

### Adição do servidor echo ao aspire

Retorne ao projeto Aspire AppHost no qual o Valkey foi adicionado e instale o pacote de community hosting voltado à linguagem Go.

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

Em seguida, abra o arquivo Program.cs e acrescente as instruções abaixo.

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

Aqui, `echoServer` é uma implementação da interface `IResourceBuilder` contendo as informações necessárias para construir o servidor em linguagem Go.  
O método `AddGolangApp`, recém-adicionado, é um método de extensão do host customizado destinado a registrar aplicações escritas em Go.  
Nota-se que ele utiliza de forma fixa a porta 3000 e injeta a variável de ambiente `PORT`.  
Por fim, `WithExternalHttpEndpoints` permite que o serviço seja acessado externamente.

Para fins de teste, ao acessar `http://localhost:3000/?name=world`, será possível verificar que a saída exibida é `Hello, world`.

Contudo, atualmente o dotnet aspire impõe uma severa penalidade aos projetos não-.NET.  
Trata-se justamente de...

## Escalabilidade do Projeto

### Como realizar a escalabilidade horizontal?

Atualmente, o dotnet aspire disponibiliza a opção `WithReplica` apenas para builders de projetos .NET adicionados por meio do método `AddProject`.  
Entretanto, essa opção não é oferecida para projetos externos, como hosts em linguagem Go ou serviços adicionados via `AddContainer`.

Por conseguinte, torna-se necessário implementar essa capacidade diretamente mediante o uso de um load balancer ou reverse proxy separado.  
Contudo, como tal reverse proxy pode constituir um SPOF, é recomendável que ele próprio disponha da opção `WithReplica`.  
Dessa forma, o reverse proxy deve, inevitavelmente, ser um projeto .NET.

Até então, diante desse problema, recorria-se a alternativas como nginx, traefik ou implementações próprias; porém, ao impor a restrição de que se trate de um projeto .NET, não havia solução imediata disponível.  
Por essa razão, buscou-se um reverse proxy implementado em .NET e, felizmente, encontrou-se a alternativa [YARP](https://microsoft.github.io/reverse-proxy/).  
O YARP é um reverse proxy implementado em .NET capaz de atuar também como load balancer e oferecer diversos recursos, razão pela qual foi considerado uma escolha adequada.

Procedamos, portanto, à adição do YARP.

### Configuração do reverse proxy com YARP

Primeiramente, crie um projeto destinado à utilização do YARP.

```bash
dotnet new web -n ReverseProxy
```

Em seguida, acesse o diretório do projeto e instale o YARP.

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

Concluída a instalação, abra o arquivo Program.cs e insira o código a seguir.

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

Esse código constitui a estrutura básica para utilização do YARP.  
`routes` armazena as informações de roteamento utilizadas pelo reverse proxy, enquanto `clusters` contém as informações dos clusters correspondentes.  
Essas informações são carregadas no reverse proxy por meio do método `LoadFromMemory`.  
Por fim, utiliza-se o método `MapReverseProxy` para mapear e executar o reverse proxy.

Em seguida, para uso efetivo, adicione o projeto reverse proxy como referência no projeto aspire apphost e modifique o arquivo Program.cs conforme indicado abaixo.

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

Agora o reverse proxy é capaz de referenciar o echo server.  
A arquitetura está sendo alterada para que as requisições externas sejam recebidas pelo reverse proxy e encaminhadas ao echo server.

### Modificação do reverse proxy

Inicialmente, é necessário alterar o endereço de listening atribuído ao projeto do reverse proxy.  
Remova a propriedade `applicationUrl` contida no arquivo `Properties/launchSettings.json`.  
Em seguida, abra o arquivo Program.cs e modifique-o extensivamente conforme demonstrado a seguir.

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

Primeiramente, atualizam-se as informações referentes a `routes` e `clusters`.  
Adicionam-se respectivamente `echo-route` e `echo-cluster`, configurando o encaminhamento das requisições para o echo server.  
Além disso, altera-se o código para ler o endereço do echo server a partir da variável de ambiente correspondente.

A convenção desse endereço segue o padrão `services__{service-name}__http__{index}`.  
No caso do echo server, o nome do serviço é `echo-server` e, por se tratar de uma instância única, utiliza-se o índice `0`.  
Caso seja adicionado um servidor ASP.NET Core, múltiplas instâncias podem ser criadas mediante `WithReplica`, bastando incrementar o índice para utilizá-las.  
O valor `http://localhost:8080` empregado como fallback não possui significado funcional, tratando-se apenas de um valor arbitrário.

Agora, ao executar o projeto e acessar `http://localhost:3000/?name=world`, pode-se verificar que a resposta exibida permanece sendo `Hello, world`.

### Ideias de expansão

Constatou-se, até aqui, como adicionar um servidor Go ao dotnet aspire e encaminhar requisições por meio de um reverse proxy.  
A partir disso, é possível expandir esse processo para que seja implementado de forma programática.  
Por exemplo, pode-se acrescentar numeração ao final do nome de serviço do echo server a fim de criar múltiplas instâncias e registrar automaticamente as configurações correspondentes no reverse proxy.

Modifique o código que utiliza o reverse proxy e o echo server no arquivo Program.cs do projeto aspire apphost conforme apresentado a seguir.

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

Em seguida, modifique o arquivo Program.cs do projeto reverse proxy da seguinte maneira.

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

Adicionam-se as configurações de destino para as 8 instâncias criadas do echo server.  
Agora o reverse proxy dispõe das informações de destino relativas aos múltiplos echo servers e pode distribuir as requisições entre eles.  
Ao acessar novamente `http://localhost:3000/?name=world`, será possível confirmar que a saída continua sendo `Hello, world`.

## Conclusão

Neste artigo, descreveu-se o processo de adição de um servidor Go ao dotnet aspire e de encaminhamento de requisições por meio de um reverse proxy.  
Entretanto, no que tange à escalabilidade, nem todos os detalhes foram integralmente expostos aqui; um exemplo que permite uma implementação mais programática mediante variáveis de ambiente foi disponibilizado em um repositório separado.  
Para consultar a configuração completa do projeto e o código-fonte, consulte [snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack).

Pessoalmente, espera-se que o dotnet aspire possa desempenhar um papel próprio como alternativa ao docker compose e como ferramenta de deployment em nuvem.  
A existência de um [gerador](https://prom3theu5.github.io/aspirational-manifests/generate-command.html) capaz de produzir arquivos docker compose e manifests do k8s já contribui para aprimorar a acessibilidade de ferramentas de infraestrutura para desenvolvedores em geral.
