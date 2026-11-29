---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Local Web MCP Server in Go'
description: Local Web MCP server in pure Go (gosuda.org/webjjonku) that attaches your working directories to Gemini Web, ChatGPT Web, and HTTP MCP clients over one persistent endpoint.
language: en
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

`gosuda.org/webjjonku` is a local Web MCP server written in pure Go (`CGO_ENABLED=0`). It attaches local working directories to Gemini Web, ChatGPT Web, and HTTP MCP clients over one persistent endpoint, with no browser automation.

Most local MCP setups make you run a separate server per repository or re-register a connector every time you switch projects. `webjjonku` runs one background Hub per profile (`work`, `personal`, or `default`) and lets any terminal attach its directory and live shell environment on the fly. You register the endpoint once, then open and close project folders from normal shell tabs.

## Install

Requires Go 1.27+ when building from source:

```bash
CGO_ENABLED=0 go install gosuda.org/webjjonku/cmd/webjjonku@latest
```

Prebuilt binaries for Linux, macOS, and Windows are on [GitHub Releases](https://github.com/gosuda/webjjonku/releases) with SHA-256 checksums and SLSA provenance attestations.

## Basic Usage

Run `webjjonku up` inside a repository to start the profile Hub on `http://127.0.0.1:3847` and attach that directory along with its shell environment (`direnv`, `mise`, `GH_CONFIG_DIR`, `AWS_PROFILE`):

```bash
# Terminal 1: attach backend/ under the "work" profile
cd ~/work/backend && webjjonku up --profile work

# Terminal 2: attach frontend/ to the same Hub without changing your MCP URL
cd ~/work/frontend && webjjonku up --profile work
```

Both folders are served under the same endpoint using their directory aliases (for example `backend/main.go` and `frontend/src/app.ts`). Press `Ctrl-C` to detach just that folder. Closing the last terminal stops the Hub after a short idle grace period unless `--keep-hub` is set.

All `WEBJJONKU_*` environment variables are stripped before spawning tool subprocesses. Captured terminal environments stay in Hub memory only and are wiped on detach.

## Exposing over HTTPS

To connect from Gemini Web or ChatGPT Web, expose the Hub over HTTPS using one of three options.

### 1. Portal (zero-server setup)

```bash
webjjonku config tunnel portal
webjjonku up
```

Portal provisions a dedicated HTTPS origin per profile using Local TLS and serves OAuth 2.1 and Bearer auth at `/mcp` (Magic Link is disabled in Portal mode). It picks a relay automatically, keeps it sticky across restarts for a stable hostname, and fails over if the relay drops.

### 2. Self-hosted relay

If you want to run on your own domain, start `webjjonku relay` (or `Dockerfile.relay`) behind HTTPS on a public host, then save the relay URL once per profile:

```bash
# On your public server (behind Caddy, Nginx, Fly.io, Cloud Run, etc.)
WEBJJONKU_RELAY_TOKEN="your-shared-secret" webjjonku relay --listen :8080 --base-path /jjonku

# On your local machine (saved to profile config)
webjjonku --profile work config relay https://relay.example.com/jjonku "your-shared-secret"
webjjonku --profile work up
```

In relay mode, `webjjonku up` prints two endpoints:

- **Magic Link URL** (`.../m/wjm_.../mcp`): paste into Gemini Web or ChatGPT Web Custom MCP Connector with No Auth.
- **MCP URL** (`.../mcp`): use with OAuth 2.1 (enter the printed approval key on the consent page) or `Authorization: Bearer wjb_...`.

### 3. Existing reverse proxy

Forward a path prefix such as `/jjonku/work/*` through Caddy, Nginx, or Tailscale Serve to `http://127.0.0.1:3847`, then save the public URL:

```bash
webjjonku --profile work config set-base-path /jjonku
webjjonku --profile work config set-public-url https://my.domain/jjonku/work
```

## Work and Personal Profiles

Separate profiles keep ports, URL prefixes, auth keys, memory notes, audit logs, and allowed Git commit emails apart. Drop a `.webjjonku-profile` file in a parent directory so every repository under it picks the right profile automatically:

```bash
echo work > ~/work/.webjjonku-profile
webjjonku --profile work config allowed-emails "alice@company.com,*@company.com"
webjjonku --profile personal config allowed-emails "alice@gmail.com"
```

Profiles resolve in order: `--profile` flag, `WEBJJONKU_PROFILE`, nearest ancestor `.webjjonku-profile`, and finally `default`. Any `git_commit` whose effective Git email falls outside `git.allowedGitEmails` is rejected before committing.

Each profile stores its settings in `config.json` (mode `0600`) under `~/.config/webjjonku` (for `default`) or `~/.config/webjjonku/profiles/<name>`. Runtime options can be updated live with `webjjonku config`:

```bash
webjjonku config show
webjjonku config read-only true
webjjonku config shell false
webjjonku config secret-shield true
```

## Built-in Tools

`webjjonku` exposes 32 coding tools over MCP with workspace confinement (`*os.Root`), reversible secret redaction, line-hash atomic patching, inline LSP diagnostics, and live terminal logs in every `webjjonku up` tab.

| Group                              | Count | Tools                                                                                              |
| :--------------------------------- | ----: | :------------------------------------------------------------------------------------------------- |
| Workspace and context              |     5 | `get_agent_brief`, `list_projects`, `set_project_root`, `get_environment`, `get_project_doc`       |
| Filesystem, edit, and search       |     8 | `read_file`, `batch_read`, `write_file`, `edit`, `list_directory`, `tree`, `glob`, `grep`          |
| Semantic code intelligence         |     1 | `lsp`                                                                                              |
| Shell execution                    |     2 | `exec_command`, `write_stdin`                                                                      |
| Git and diff checkpoints           |     5 | `git_status`, `git_log`, `show_diff`, `git_commit`, `git_push`                                     |
| Memory, plan, and handoff          |     6 | `recall`, `remember`, `update_memory_note`, `forget_memory_note`, `update_plan`, `session_handoff` |
| Progressive skills                 |     2 | `skills_list`, `skills_read`                                                                       |
| Media, visual compaction, and time |     3 | `view_image`, `pack_to_frames`, `clock_curr_time`                                                  |

## Commands

Global flags: `--config-dir <dir>`, `--profile <name>`, `--json`.

| Subcommand    | Purpose                                                                                                                                                          |
| :------------ | :--------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `up [dir]`    | Attach a directory and its shell environment to the profile Hub, starting the Hub if needed                                                                      |
| `serve`       | Run a persistent headless profile Hub in the foreground (`--root`, `--port`, `--tunnel`, `--relay`)                                                              |
| `status`      | Show live Hub status, mounts, tunnel state, and endpoints (or persisted offline URLs)                                                                            |
| `down`        | Stop the profile's running Hub cleanly                                                                                                                           |
| `rotate-link` | Rotate persisted Magic Link, Bearer, and OAuth approval keys                                                                                                     |
| `revoke`      | Revoke all issued OAuth 2.1 access and refresh tokens                                                                                                            |
| `config`      | Inspect or update profile settings (`show`, `tunnel`, `relay`, `allowed-emails`, `set-base-path`, `set-public-url`, `set-key`, `snap-mode`, and boolean toggles) |
| `doctor`      | Check `git`, `rg`, LSP binaries, config validity, Portal identity permissions, and live Hub state                                                                |
| `failures`    | Inspect or clear recorded runtime, auth, relay, and tool failure records                                                                                         |
| `license`     | Print embedded Go standard library and third-party module licenses                                                                                               |
| `relay`       | Run the self-hosted multi-profile WebSocket+Yamux relay server                                                                                                   |

## Documentation

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Getting Started**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt Guide**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architecture and Security**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools and Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI and Relay Reference**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
