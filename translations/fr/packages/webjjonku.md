---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku : Hub MCP local pour les clients Web AI'
description: Un serveur Go MCP (gosuda.org/webjjonku) qui rattache des dépôts locaux et des environnements shell à Gemini Web, ChatGPT Web et aux clients HTTP MCP via un unique endpoint persistant.
language: fr
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web et ChatGPT Web attendent un unique endpoint HTTPS stable. Le travail logiciel local est rarement statique ; les ingénieurs passent constamment d'un dépôt, d'une branche et d'un environnement shell à un autre. La plupart des outils Model Context Protocol (MCP) locaux imposent un serveur distinct par base de code ou une reconfiguration répétée des connectors à chaque changement de contexte. `gosuda.org/webjjonku` élimine cette friction grâce à un unique binary Go qui découple le serveur persistant des répertoires de projet individuels. Il ne nécessite aucune automatisation du navigateur.

Chaque profil (`work`, `personal` ou `default`) exécute un unique Hub en arrière-plan enregistré une seule fois dans votre client MCP. Dans n'importe quel onglet de terminal, `webjjonku up` rattache le répertoire courant via IPC local et transmet un snapshot en mémoire de son environnement shell ambiant (`direnv`, `mise`, `AWS_PROFILE` et toute configuration locale similaire). Plusieurs dépôts peuvent partager un même endpoint par le biais d'alias de répertoires tels que `api/` et `web/`. Les discussions distinctes conservent des sélections de projets indépendantes ainsi que des Git worktrees détachés optionnels. Une pression sur `Ctrl-C` détache ce dossier et supprime immédiatement son snapshot d'environnement tandis que les montages adjacents demeurent intacts.

```bash
# Terminal 1 : rattacher le dépôt API sous le profil work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2 : rattacher le dépôt web au même Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Accès distant et isolation

Les sockets loopback demeurant inaccessibles depuis les clients Web hébergés, `webjjonku` expose le Hub en HTTPS selon trois modes de transport. Avec Portal (`--tunnel portal`), chaque profil reçoit une origine HTTPS dédiée sécurisée par authentification OAuth 2.1 ou Bearer, et le hostname attribué persiste entre les redémarrages sans aucun serveur externe. Les équipes exploitant leur propre domaine peuvent héberger `webjjonku relay` derrière Caddy, Nginx, Fly.io ou Cloud Run ; le mode relay expose des endpoints OAuth ou Bearer standard ainsi que des URL Magic Link pour les connectors personnalisés zero-auth. Lorsque Caddy, Nginx ou Tailscale Serve assure déjà la terminaison TLS pour des services locaux, il suffit de rediriger un subpath directement vers le Hub.

Les profils séparent les ports, les identifiants, les notes persistantes, les logs d'audit et les adresses électroniques autorisées pour les commits Git. Placer un fichier `.webjjonku-profile` dans un répertoire parent permet à chaque dépôt imbriqué d'hériter automatiquement du profil approprié. Avant toute exécution d'outil, le Hub applique les politiques read-only, shell et Git push tout en confinant l'accès aux fichiers aux seuls répertoires rattachés. Les tokens sensibles font l'objet d'une redaction avant que les réponses ne quittent l'hôte, et des logs d'activité compacts sont transmis en flux continu directement vers l'onglet de terminal d'origine. La redaction des sorties ne remplace jamais le contrôle d'accès ; ne rattachez donc que les répertoires et les environnements que vous avez l'intention d'exposer.

## Outils et installation

Le Hub expose 32 outils d'ingénierie : recherche cross-repository, éditions atomiques étiquetées par ligne validées avant l'écriture, diagnostics de language-server en ligne, checkpoints de Git diff et artifact spilling empêchant les sorties de commande verbeuses de saturer le contexte du modèle. Des archives précompilées pour Linux, macOS et Windows sont disponibles sur [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Pour compiler depuis les sources, installez Go 1.27.5 ou une version ultérieure et lancez une session restreinte en mode read-only :

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentation

- **Dépôt GitHub** : [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Prise en main** : [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Guide du system prompt** : [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architecture et sécurité** : [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Outils et Hashline v2** : [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Référence CLI et Relay** : [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
