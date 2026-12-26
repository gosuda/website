---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite：基于多 relay 绑定与标准 net.Listener 的轻量级 Portal Go SDK'
description: 一款轻量级 Portal 客户端与 CLI，支持 Go 标准 net.Listener 接口、多 relay 并发绑定、端到端加密（E2EE）以及自动会话恢复。
language: zh
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

此前在介绍 [Portal](https://github.com/gosuda/portal) 时，我们曾探讨过现代 Web 所面临的困境。随着 AI 编程工具的兴起，任何人都可以构建网站，但将其向世界公开仍属于大型平台与云服务商的垄断领域。Portal 致力于将 Web 托管与内容创作解耦，通过端到端加密的 relay 将个人的本地服务连接至全球网络，从而将发布的自主权重新交还给个人。

## 发布 Portalite

今日，我正式发布 [Portalite](https://github.com/gosuda/portalite)。Portalite 是一款**以极简依赖构建的超轻量级 Portal 客户端与 Go SDK**。

如果说 Portal 代表的是“如何变革 Web”的理念，那么 Portalite 便是将该理念融入开发者应用的最轻薄的粘合剂。开发者无需进行繁琐的云端配置或搭建部署流水线，只需导入该 SDK 并添加数行代码，即可为自己的应用接入 portal ingress。应用程序一经启动，原本仅在本地运行的服务器便会成为互联网随处可访问的公共服务。

## 1. 仅需两行代码即可实现公共 Ingress

Portalite 支持 Go 的标准接口 [`net.Listener`](https://pkg.go.dev/net#Listener)。仅需替换现有 Web 框架或服务器代码中的 listener，即可立即投入使用。

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **零配置（Zero-config）：** 完全无需设置端口转发、固定 IP 或防火墙入站规则。
- **标准兼容：** 与 `http.Server`、`grpc.Server`、Gin、Echo、Chi 等所有采用标准 `net.Listener` 的 Go 类库 100% 兼容。

## 2. 核心特性：多 relay 并发绑定（Multi-Relay Binding）

绝大多数隧道工具依赖单一端点，一旦 relay 服务器发生故障，服务亦将随之断线。**Portalite 则能够同时连接多个 relay 服务器并协同工作。**

- **无中断故障隔离（Failover）：** 即便部分 relay 宕机或出现网络延迟，其余正常运行的 relay 仍可通过同一虚拟 listener 持续接收流量。
- **消除单点故障（SPOF）：** 只要并非所有 relay 会话同时中断，应用程序的 `Accept()` 循环便不会终止。
- **端到端加密（E2EE）：** 流量在加密状态下进行中继，relay 服务器无法窥探或篡改数据内容。
- **自动重连与自愈（Self-Healing）：** 在遭遇短暂网络断开或 relay 重启时，系统亦可在后台自动重新协商会话与 token，从而恢复连接。

## 3. 一行 CLI 命令即刻启用

若非使用 Go 语言开发，或仅需进行快速测试，只需通过 CLI 传入端口号即可。

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

命令执行完毕后，系统将立即分配多 relay URL，服务随即处于可供外部访问的状态。

## 4. 轻量而强大的功能

- **极简依赖：** 剔除了多余的第三方依赖，生成的二进制文件极为轻巧，编译速度迅速。
- **TLS 与 UDP 支持：** 除 HTTP/gRPC 等 TLS 流量外，亦可借助 QUIC datagram backhaul 轻松公开游戏服务器等 UDP 服务。

## 快速开始

- GitHub 仓库：[https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Go package：`go get gosuda.org/portalite`
