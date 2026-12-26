---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Hub MCP local para clientes de IA web'
description: Un servidor MCP en Go (gosuda.org/webjjonku) que conecta repositorios locales y entornos de shell a Gemini Web, ChatGPT Web y clientes MCP HTTP mediante un único endpoint persistente.
language: es
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web y ChatGPT Web esperan un único endpoint HTTPS estable. El trabajo de desarrollo de software local rara vez es estacionario; los ingenieros se desplazan constantemente entre repositorios, ramas y entornos de shell. La mayoría de las herramientas locales de Model Context Protocol (MCP) obligan a ejecutar un servidor independiente por base de código o a reconfigurar repetidamente el conector cada vez que cambia el foco de trabajo. `gosuda.org/webjjonku` elimina dicha fricción mediante un único binario en Go que desacopla el servidor persistente de los directorios de proyecto individuales. No requiere automatización del navegador.

Cada perfil (`work`, `personal` o `default`) ejecuta un único Hub en segundo plano registrado una sola vez en su cliente MCP. En cualquier pestaña de terminal, `webjjonku up` adjunta el directorio actual mediante IPC local y transmite una instantánea en memoria de su entorno de shell ambiente (`direnv`, `mise`, `AWS_PROFILE` y configuraciones locales similares). Varios repositorios pueden compartir un único endpoint mediante alias de directorio tales como `api/` y `web/`. Las conversaciones independientes conservan selecciones de proyecto diferenciadas y Git worktrees desacoplados opcionales. Al presionar `Ctrl-C`, dicha carpeta se desvincula y su instantánea de entorno se descarta de inmediato, mientras que los montajes adyacentes permanecen intactos.

```bash
# Terminal 1: adjuntar el repositorio API bajo el perfil work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: adjuntar el repositorio web al mismo Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Acceso remoto y aislamiento

Los sockets de loopback permanecen inaccesibles desde los clientes web alojados, por lo que `webjjonku` expone el Hub sobre HTTPS mediante tres modos de transporte. Con Portal (`--tunnel portal`), cada perfil recibe un origen HTTPS dedicado protegido mediante autenticación OAuth 2.1 o Bearer, y el hostname asignado persiste entre reinicios sin necesidad de ningún servidor externo. Los equipos que operan su propio dominio pueden alojar `webjjonku relay` detrás de Caddy, Nginx, Fly.io o Cloud Run; el modo relay expone endpoints estándar de OAuth o Bearer, así como URL de Magic Link para conectores personalizados sin autenticación. En aquellos entornos donde Caddy, Nginx o Tailscale Serve ya finalizan TLS para los servicios locales, basta con reenviar una subruta directamente al Hub.

Los perfiles segregan puertos, credenciales, notas persistentes, registros de auditoría y correos electrónicos permitidos para los commits de Git. La ubicación de un archivo `.webjjonku-profile` en un directorio padre permite que cada repositorio anidado herede automáticamente el perfil correspondiente. Antes de la ejecución de cualquier herramienta, el Hub aplica políticas de solo lectura, shell y Git push, al tiempo que restringe el acceso a archivos únicamente a los directorios adjuntos. Los tokens sensibles se censuran antes de que las respuestas abandonen el host, y los registros compactos de actividad se transmiten directamente a la pestaña de terminal de origen. La censura de la salida nunca sustituye al control de acceso, por lo que deben adjuntarse únicamente aquellos directorios y entornos que se desee exponer.

## Herramientas e instalación

El Hub expone 32 herramientas de ingeniería: búsqueda entre repositorios, ediciones atómicas etiquetadas por línea validadas antes de la escritura, diagnósticos de language-server en línea, puntos de control de Git diff y volcado de artefactos que evita que la salida extensa de comandos sature el contexto del modelo. Los archivos precompilados para Linux, macOS y Windows están disponibles en [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Para compilar desde el código fuente, instale Go 1.27.5 o una versión posterior e inicie una sesión restringida de solo lectura:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentación

- **Repositorio de GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Primeros pasos**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Guía de System Prompt**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arquitectura y seguridad**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Herramientas y Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referencia de CLI y Relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
