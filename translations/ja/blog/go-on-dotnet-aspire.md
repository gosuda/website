---
id: 7ecf5f1e3335910ea27e6beb68f04ae7
author: snowmerak
title: dotnet aspireにおいて拡張可能なGoサーバーを実行する試み
description: '.NET AspireでGoサーバーを拡張可能に実行する方法: YARP reverse proxyを用いた水平拡張および自動化構成の例。'
language: ja
date: 2025-01-05T05:04:22.744778105Z
path: /blog/posts/exploring-the-scalable-execution-of-go-servers-in-net-aspire-z42f3b6ee
category: network
---

## dotnet aspire?

dotnet aspireは、cloud-native環境の拡大に伴い、開発者によるcloud-native開発および構成を支援するために作成されたツールである。このツールにより、.NET開発者は.NETプロジェクト、各種cloud-nativeインフラストラクチャ、さらには他言語で実装されたサービスやcontainerなどを容易にデプロイすることが可能となる。

当然ながら、dockerからk8sに至るまでがリリースおよび運用されており、従来のon-premises環境から極めて多くの分野、産業、開発者がcloud-native環境へと移行しつつあり、また既に移行を完了している。今や成熟した分野である。したがって、host名、port構成、firewall、metrics管理などにおける従来の不便さについて改めて説明する必要はないであろう。

それゆえ、上記の説明だけではdotnet aspireが何であるかを直感的に把握することは困難であろう。なぜなら、これはMicrosoft自身も厳密な定義を下していないためである。したがって、筆者も特別な定義は行わない。ただし、本稿では筆者が理解したdotnet aspireの基本的な機能を使用するため、それを参考に各自の位置付けを定めることができるであろう。

## プロジェクト構成

### dotnet aspireプロジェクトの生成

もしdotnet aspire templateが存在しない場合、まずtemplateをインストールする必要がある。以下のコマンドでtemplateをインストールする。なお、.NETが未インストールである場合は、各自でインストールされたい。

```bash
dotnet new install Aspire.ProjectTemplates
```

そして適切なディレクトリにおいて、新しいsolutionを生成する。

```bash
dotnet new sln
```

その後、solutionディレクトリで以下のコマンドを実行し、aspire-apphost templateのプロジェクトを生成する。

```bash
dotnet new aspire-apphost -o AppHost
```

すると、初期設定用の簡潔なコードのみを含むaspire-apphostプロジェクトが生成される。

### Valkeyの追加

それでは簡潔にValkeyを追加してみよう。

直接追加する前に、dotnet aspireはcommunity hostingを通じて多様なサードパーティソリューションを提供している。  
当然ながらValkeyもこのcommunity hostingのサポートを受けることができ、以下のnuget packageを通じて容易に利用可能である。

```bash
dotnet add package Aspire.Hosting.Valkey
```

その他にも多様な統合ホスティングが提供されており、[こちら](https://learn.microsoft.com/ko-kr/dotnet/aspire/fundamentals/integrations-overview)で確認できる。  
再びValkeyに戻り、AppHostプロジェクト内のProgram.csファイルを開いて以下のように修正する。

```csharp
var builder = DistributedApplication.CreateBuilder(args);

var cache = builder.AddValkey("cache")
    .WithDataVolume(isReadOnly: false)
    .WithPersistence(interval: TimeSpan.FromMinutes(5),
        keysChangedThreshold: 100);

builder.Build().Run();
```

`cache`はValkeyサービスをビルドするための情報を保持する`IResourceBuilder` interfaceの実装である。  
`WithDataVolume`はcacheデータを保存するvolumeを生成し、`WithPersistence`はcacheデータを永続的に保存できるようにする。  
ここまでを見ると、`docker-compose`の`volumes`と類似した役割を果たしているように見受けられる。  
当然ながら、これらを読者自身が構築することも困難ではない。  
しかし、それは本稿の範囲を超えるため、ここでは言及しないこととする。

### Go言語echo serverの生成

次に、簡潔なGo言語サーバーを追加してみよう。  
まずsolutionディレクトリにおいて`go work init`を実行し、workspaceを生成する。  
.NET開発者にとっては、Go workspaceはsolutionに類似したものと捉えればよい。

そしてEchoServerというディレクトリを作成し、その内部に移動した後、`go mod init EchoServer`を実行する。  
このコマンドによってGo moduleを生成する。moduleは.NET開発者にとってprojectに類似したものと認識すればよい。  
次に`main.go`ファイルを作成し、以下のように記述する。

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

このサーバーは、Aspire AppHostが起動する際にlistening対象となる`PORT`環境変数を注入されると、該当するportを読み込んでサーバーを実行する。  
単純に`name` queryを受け取り、`Hello, {name}`を返すサーバーである。

では、このサーバーをdotnet aspireに追加してみよう。

### echo serverをaspireに追加する

先ほどValkeyを追加したAspire AppHostプロジェクトに再び移動し、Go言語向けのcommunity hostingを追加する。

```bash
dotnet add package CommunityToolkit.Aspire.Hosting.Golang
```

そしてProgram.csファイルを開き、以下の記述を追加する。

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

ここで`echoServer`はGo言語サーバーをビルドするための情報を保持する`IResourceBuilder` interfaceの実装である。  
先ほど追加した`AddGolangApp` methodは、Go言語サーバーを追加するためのカスタムホストの拡張methodである。  
固定で3000 portを使用し、`PORT`環境変数を注入していることが確認できる。  
最後に`WithExternalHttpEndpoints`は、外部からのアクセスを可能にするものである。

検証のために`http://localhost:3000/?name=world`へアクセスすると、`Hello, world`が出力されることを確認できるであろう。

しかしながら、現在のdotnet aspireにはnon-dotnet projectに対して課される重大な制約が存在する。  
それはすなわち...

## プロジェクトの拡張

### 水平拡張はどうするのか

現在のdotnet aspireは、`AddProject` methodで追加された.NETプロジェクトに対するbuilderにのみ`WithReplica`オプションを提供している。  
しかし、Go言語ホストや`AddContainer`のような外部プロジェクトに対してはこのオプションを提供していない。

したがって、別途load balancerやreverse proxyを使用して独自に実装する必要がある。  
しかしこの場合、当該reverse proxyがSPOFとなり得るため、reverse proxyは`WithReplica`オプションを提供することが望ましい。  
となれば、必然的にreverse proxyは.NETプロジェクトでなければならない。

これまでこのような課題に対して、nginx、traefik、あるいは独自実装などの手法を用いてきたが、.NETプロジェクトという制約が課される以上、筆者の手元には即座に利用可能な手段がなかった。  
そこで.NETで実装されたreverse proxyを調査したところ、幸いにも[YARP](https://microsoft.github.io/reverse-proxy/)という選択肢が存在した。  
YARPは.NETで実装されたreverse proxyであり、load balancerとしての役割も果たすことができ、多様な機能を提供していたため、適切な選択であると判断した。

では、YARPを追加してみよう。

### YARPによるreverse proxyの構成

まずYARPを使用するためのプロジェクトを生成する。

```bash
dotnet new web -n ReverseProxy
```

そしてプロジェクトへ移動し、YARPをインストールする。

```bash
dotnet add package Yarp.ReverseProxy --version 2.2.0
```

インストールが完了したら、Program.csファイルを開いて以下のように記述する。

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

このコードはYARPを使用するための基本的なコードである。  
`routes`はreverse proxyが使用するroute情報を、`clusters`はreverse proxyが使用するcluster情報を格納している。  
これらの情報は`LoadFromMemory` methodによってreverse proxyにロードされる。  
最後に`MapReverseProxy` methodを用いてreverse proxyをマッピングし実行する。

そして実運用のために、aspire apphostプロジェクトにおいてreverse proxyプロジェクトを参照として追加し、Program.csファイルに以下の記述を追加および修正する。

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

これでreverse proxyがecho serverを参照できるようになった。  
外部から到達するリクエストをreverse proxyが受信し、echo serverへ転送する構造へと変更されている。

### Reverse proxyの修正

まず、reverse proxyに割り当てられたプロジェクトのlisteningアドレスを変更する必要がある。  
`Properties/launchSettings.json`ファイル内部の`applicationUrl`を削除する。  
そしてProgram.csファイルを開き、以下のように大幅に修正する。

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

まず`routes`と`clusters`に関する情報を修正する。  
それぞれ`echo-route`と`echo-cluster`を追加し、echo serverへリクエストを送信するよう設定する。  
そして、echo serverのアドレスを環境変数から読み込んで使用するよう修正する。

このアドレスの規則は`services__{service-name}__http__{index}`である。  
echo serverの場合、サービス名が`echo-server`であり、単一instanceであるためindexとして`0`を使用する。  
もしASP.NET Coreサーバーを追加する場合、`WithReplica`によって複数instanceが生成され得るため、indexをインクリメントして使用すればよい。  
例外処理として記述されている`http://localhost:8080`は、何ら意味を持たないダミー値である。

これでプロジェクトを実行し、`http://localhost:3000/?name=world`へアクセスすれば、引き続き`Hello, world`が出力されることを確認できるであろう。

### 拡張のアイデア

ここまでで、dotnet aspireにGoサーバーを追加し、reverse proxyを通じてリクエストを転送することを確認した。  
であれば、この過程をprogrammaticに実装できるよう拡張することが可能である。  
例えば、echo serverについてサービス名の末尾に連番を付与して複数instanceを生成し、reverse proxyの設定を自動的に追加することができる。

aspire apphostプロジェクトのProgram.csファイルにおいて、reverse proxyとecho serverを使用するコードを以下のように修正する。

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

そしてreverse proxyプロジェクトのProgram.csファイルを以下のように修正する。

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

8個に増加したecho server instanceに対して宛先設定を追加する。  
これによりreverse proxyは、増加したecho server群の宛先情報を保持し、リクエストを転送できるようになった。  
従来通り`http://localhost:3000/?name=world`へアクセスすれば、引き続き`Hello, world`が出力されることを確認できるであろう。

## おわりに

本稿では、dotnet aspireにGoサーバーを追加し、reverse proxyを通じてリクエストを転送する過程を解説した。  
ただし、拡張に関してはまだすべてを記述し終えておらず、環境変数を用いてよりprogrammaticに実装可能な例を別リポジトリに作成してある。  
詳細なプロジェクト構成およびコードについては、[snowmerak/AspireStartPack](https://github.com/snowmerak/AspireStarterPack)を参照されたい。

筆者は個人的に、dotnet aspireがdocker composeの代替として、またcloudデプロイメントツールとして独自の役割を果たし得ると期待している。  
既にdocker composeやk8s manifestを生成する[ジェネレータ](https://prom3theu5.github.io/aspirational-manifests/generate-command.html)が存在しており、一般の開発者にとってインフラストラクチャツールへのアクセス性がより向上したのではないかと考えられる。
