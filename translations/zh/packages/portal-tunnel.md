---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel：通过去中心化公共 Relay 暴露 Localhost 服务'
description: 无需账户或安装二进制文件，仅需一条 curl 命令，即可通过多 relay、免许可的 Portal 隧道将本地 HTTP 服务暴露至公共互联网。
language: zh
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal 与 Tunnel

借助 AI，我们可以在任何地方编写程序。
然而，无论程序多么出色，它通常只存在于您自己的计算机上，即 localhost。
![vibecon](/assets/images/portal/vibecon.webp)

若要将其向外部世界公开，通常需要经历路由器配置、防火墙规则、公网 IP 设置以及隧道配置等繁琐步骤。

如果这一切仅需一行命令即可解决，将会如何？

借助 Portal 的 tunnel，您只需一条命令，即可将本地程序转化为公共服务。

## 公开 localhost

1. 首先，在本地运行您的程序。

2. 随后，仅需执行这一行命令：

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. 验证您的应用是否已可被公共网络访问：
   - {app name}.portal.gosuda.org

## 多租户（Multi-tenancy）

Portal 被设计为一个开放网络，而非单一服务。任何人都可以运营一个 portal relay，且单个应用能够同时连接至多个 portal，以实现冗余备份或地理分布式部署。

```bash
# 同时发布至多个 portal relay
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

当前活跃的公共 portal 列表维护于 Portal List 应用中（该应用本身亦托管于 Portal 网络之上）：
https://portal-list.portal.gosuda.org/

这代表了一种真正免许可的发布环境，不依赖于任何特定的提供商或基础设施。

## 与其他服务的对比

ngrok 和 cloudflared 等工具被广泛用于将本地服务暴露至公共互联网。  
然而，Portal 在设计理念与使用模式上均与其存在根本性差异。

ngrok 和 cloudflared 属于中心化的 SaaS 型隧道服务。  
在使用之前，它们要求用户创建账户、签发 token、安装二进制文件并进行配置，且用户不可避免地受制于服务策略与定价模型。

相比之下，Portal Tunnel 具备以下特点：

- 无需安装，一行命令即可运行
- 无需账户或 token，即时发布
- 允许任何人运营 relay
- 支持单个应用同时连接至多个 portal
- 纯粹的网络架构，不依赖任何特定厂商

这些特性使 Portal Tunnel 与传统的隧道服务截然不同，处于完全不同的技术范畴。
