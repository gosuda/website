---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Local MCP Hub for Web AI Clients'
description: A Go MCP server (gosuda.org/webjjonku) that attaches local repositories and shell environments to Gemini Web, ChatGPT Web, and HTTP MCP clients through one persistent endpoint.
language: en
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web and ChatGPT Web expect a single, stable HTTPS endpoint. Local software work is rarely stationary; engineers move constantly across repositories, branches, and shell environments. Most local Model Context Protocol (MCP) tools force a separate server per codebase or repeated connector reconfiguration whenever focus shifts. `gosuda.org/webjjonku` eliminates that friction with one Go binary that decouples the persistent server from individual project directories. It requires no browser automation.

Each profile (`work`, `personal`, or `default`) runs a single background Hub registered once in your MCP client. In any terminal tab, `webjjonku up` attaches the current directory over local IPC and transmits an in-memory snapshot of its ambient shell environment (`direnv`, `mise`, `AWS_PROFILE`, and similar local configuration). Several repositories can share one endpoint through directory aliases such as `api/` and `web/`. Separate chats retain independent project selections and optional detached Git worktrees. Pressing `Ctrl-C` detaches that folder and discards its environment snapshot immediately while adjacent mounts remain untouched.

```bash
# Terminal 1: attach the API repository under the work profile
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: attach the web repository to the same Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Remote Access and Isolation

Loopback sockets remain unreachable from hosted web clients, so `webjjonku` exposes the Hub over HTTPS through three transport modes. With Portal (`--tunnel portal`), each profile receives a dedicated HTTPS origin secured by OAuth 2.1 or Bearer authentication, and the assigned hostname persists across restarts without any external server. Teams operating their own domain can host `webjjonku relay` behind Caddy, Nginx, Fly.io, or Cloud Run; relay mode serves standard OAuth or Bearer endpoints as well as Magic Link URLs for zero-auth custom connectors. Where Caddy, Nginx, or Tailscale Serve already terminates TLS for local services, forwarding a subpath directly to the Hub suffices.

Profiles segregate ports, credentials, persistent notes, audit logs, and permitted Git commit emails. Placing a `.webjjonku-profile` file in a parent directory lets every nested repository inherit the right profile automatically. Before any tool executes, the Hub enforces read-only, shell, and Git push policies while confining file access to attached directories. Sensitive tokens undergo redaction before responses leave the host, and compact activity logs stream directly to the originating terminal tab. Output redaction is never a substitute for access control, so attach only directories and environments you intend to expose.

## Tools and Installation

The Hub exposes 32 engineering tools: cross-repository search, line-tagged atomic edits validated before writing, inline language-server diagnostics, Git diff checkpoints, and artifact spilling that prevents verbose command output from saturating the model context. Prebuilt archives for Linux, macOS, and Windows are available on [GitHub Releases](https://github.com/gosuda/webjjonku/releases). To compile from source, install Go 1.27.5 or newer and launch a restricted read-only session:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentation

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Getting Started**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt Guide**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architecture and Security**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools and Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI and Relay Reference**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
