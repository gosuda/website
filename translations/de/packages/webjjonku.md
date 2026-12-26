---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Lokaler MCP-Hub für Web-AI-Clients'
description: Ein Go-MCP-Server (gosuda.org/webjjonku), der lokale Repositories und Shell-Umgebungen über einen einzigen persistenten Endpoint an Gemini Web, ChatGPT Web und HTTP-MCP-Clients anbindet.
language: de
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web und ChatGPT Web erwarten einen einzigen, stabilen HTTPS-Endpoint. Lokale Softwareentwicklung ist jedoch selten stationär; Entwickler wechseln kontinuierlich zwischen Repositories, Branches und Shell-Umgebungen. Die meisten lokalen Werkzeuge für das Model Context Protocol (MCP) erzwingen bei jedem Fokuswechsel einen separaten Server pro Codebase oder eine wiederholte Neukonfiguration des Connectors. `gosuda.org/webjjonku` beseitigt diese Reibungsverluste durch ein einzelnes Go-Binary, das den persistenten Server von einzelnen Projektverzeichnissen entkoppelt. Es erfordert keinerlei Browser-Automatisierung.

Jedes Profil (`work`, `personal` oder `default`) betreibt einen einzelnen im Hintergrund laufenden Hub, der einmalig im MCP-Client registriert wird. In jedem beliebigen Terminal-Tab bindet `webjjonku up` das aktuelle Verzeichnis über lokale IPC an und überträgt einen In-Memory-Snapshot der umgebenden Shell-Umgebung (`direnv`, `mise`, `AWS_PROFILE` und ähnliche lokale Konfigurationen). Mehrere Repositories können sich über Directory-Aliase wie `api/` und `web/` einen einzigen Endpoint teilen. Getrennte Chats behalten unabhängige Projektauswahlen sowie optionale detached Git worktrees bei. Das Betätigen von `Ctrl-C` trennt das betreffende Verzeichnis und verwirft dessen Umgebungs-Snapshot unverzüglich, während benachbarte Mounts unberührt bleiben.

```bash
# Terminal 1: Das API-Repository unter dem Profil work anbinden
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: Das Web-Repository an denselben Hub anbinden
cd ~/work/web && webjjonku up --profile work --name web
```

## Remote Access und Isolation

Da Loopback-Sockets von gehosteten Web-Clients nicht erreichbar sind, stellt `webjjonku` den Hub über drei Transportmodi per HTTPS bereit. Mit Portal (`--tunnel portal`) erhält jedes Profil eine dedizierte HTTPS-Origin, die durch OAuth 2.1 oder Bearer-Authentifizierung abgesichert ist, und der zugewiesene Hostname bleibt ohne externen Server über Neustarts hinweg erhalten. Teams, die eine eigene Domain betreiben, können `webjjonku relay` hinter Caddy, Nginx, Fly.io oder Cloud Run hosten; der Relay-Modus stellt sowohl standardmäßige OAuth- oder Bearer-Endpoints als auch Magic-Link-URLs für Zero-Auth-Custom-Connectors bereit. Wo Caddy, Nginx oder Tailscale Serve bereits TLS für lokale Dienste terminiert, genügt die direkte Weiterleitung eines Subpaths an den Hub.

Profile trennen Ports, Credentials, persistente Notizen, Audit-Logs und zulässige Git-Commit-E-Mail-Adressen strikt voneinander. Durch das Ablegen einer `.webjjonku-profile`-Datei in einem übergeordneten Verzeichnis erbt jedes darin verschachtelte Repository automatisch das zutreffende Profil. Vor der Ausführung eines jeden Tools setzt der Hub Read-only-, Shell- und Git-Push-Richtlinien durch und beschränkt den Dateizugriff auf die angebundenen Verzeichnisse. Sensible Tokens werden bereinigt, bevor Antworten den Host verlassen, und kompakte Aktivitätsprotokolle werden direkt in den ursprünglichen Terminal-Tab gestreamt. Die Bereinigung der Ausgabe stellt jedoch niemals einen Ersatz für Zugriffskontrollen dar; binden Sie daher ausschließlich Verzeichnisse und Umgebungen an, deren Freigabe ausdrücklich beabsichtigt ist.

## Tools und Installation

Der Hub stellt 32 Engineering-Tools bereit: Cross-Repository-Suche, vor dem Schreibvorgang validierte zeilenmarkierte atomare Bearbeitungen, Inline-Language-Server-Diagnosen, Git-Diff-Checkpoints sowie Artifact-Spilling, das verhindert, dass umfangreiche Befehlsausgaben den Model Context überladen. Vorkompilierte Archive für Linux, macOS und Windows sind unter [GitHub Releases](https://github.com/gosuda/webjjonku/releases) verfügbar. Um aus dem Quellcode zu kompilieren, installieren Sie Go 1.27.5 oder neuer und starten Sie eine eingeschränkte Read-only-Sitzung:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentation

- **GitHub Repository**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Erste Schritte**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System-Prompt-Leitfaden**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architektur und Sicherheit**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Tools und Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI- und Relay-Referenz**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
