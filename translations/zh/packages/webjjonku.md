---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: 面向 Web AI 客户端的本地 MCP Hub'
description: 一个 Go MCP server (gosuda.org/webjjonku)，通过单一持久化 endpoint 将本地 repository 与 shell 环境接入 Gemini Web、ChatGPT Web 以及 HTTP MCP 客户端。
language: zh
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web 与 ChatGPT Web 均期望连接至单一且稳定的 HTTPS endpoint。然而，本地软件开发工作极少保持静止；工程师需要在多个 repository、branch 以及 shell 环境之间持续切换。大多数本地 Model Context Protocol (MCP) 工具要求为每个代码库运行独立的 server，或在工作重心转移时反复重新配置 connector。`gosuda.org/webjjonku` 通过单一 Go binary 将持久化 server 与单个项目目录解耦，从而消除了上述摩擦。该工具无需任何浏览器自动化操作。

每个 profile（`work`、`personal` 或 `default`）运行一个后台 Hub，并仅需在您的 MCP 客户端中注册一次。在任意终端标签页中，执行 `webjjonku up` 即可通过本地 IPC 挂载当前目录，并传输其当前 shell 环境（`direnv`、`mise`、`AWS_PROFILE` 以及类似的本地配置）的内存 snapshot。多个 repository 可通过 `api/` 与 `web/` 等目录别名共享同一 endpoint。不同的会话保留各自独立的项目选择及可选的分离式 Git worktree。按下 `Ctrl-C` 即可立即卸载对应目录并销毁其环境 snapshot，而相邻的挂载目录不受任何影响。

```bash
# 终端 1：在 work profile 下挂载 API repository
cd ~/work/api && webjjonku up --profile work --name api

# 终端 2：将 web repository 挂载至同一 Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## 远程访问与隔离机制

由于托管的 Web 客户端无法访问 loopback socket，因此 `webjjonku` 通过三种传输模式将 Hub 暴露于 HTTPS 之上。使用 Portal（`--tunnel portal`）模式时，每个 profile 将获得由 OAuth 2.1 或 Bearer 认证保护的专属 HTTPS origin，且所分配的 hostname 在重启后仍保持持久，无需依赖任何外部服务器。拥有自有域名的团队可在 Caddy、Nginx、Fly.io 或 Cloud Run 后方托管 `webjjonku relay`；relay 模式同时提供标准的 OAuth 或 Bearer endpoint，以及用于零认证自定义 connector 的 Magic Link URL。若 Caddy、Nginx 或 Tailscale Serve 已为本地服务终止了 TLS，则仅需将子路径直接转发至 Hub 即可。

Profile 对端口、凭据、持久化笔记、审计日志以及允许的 Git commit 电子邮件地址进行了严格隔离。在父目录中放置 `.webjjonku-profile` 文件后，其下的每个嵌套 repository 均可自动继承相应的 profile。在任何工具执行之前，Hub 会强制实施只读、shell 以及 Git push 策略，并将文件访问严格限制在已挂载的目录范围内。敏感 token 在响应离开主机之前会经过脱敏处理，精简的活动日志则会直接流式输出至发起请求的终端标签页。输出脱敏绝不可替代访问控制，因此请仅挂载您计划暴露的目录与环境。

## 工具与安装

该 Hub 暴露了 32 项工程工具：跨 repository 搜索、写入前经过验证的带行标记原子编辑、内联 language-server diagnostics、Git diff checkpoint，以及防止冗长命令输出填满模型上下文的 artifact spilling 机制。面向 Linux、macOS 和 Windows 的预构建归档文件可在 [GitHub Releases](https://github.com/gosuda/webjjonku/releases) 获取。若需从源码编译，请安装 Go 1.27.5 或更高版本，并启动受限的只读会话：

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## 文档

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **入门指南**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt 指南**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **架构与安全**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **工具与 Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI 与 Relay 参考**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
