---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Hub MCP Local para Clientes de IA na Web'
description: Um servidor MCP em Go (gosuda.org/webjjonku) que anexa repositórios locais e ambientes shell ao Gemini Web, ChatGPT Web e clientes MCP HTTP por meio de um único endpoint persistente.
language: pt
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

O Gemini Web e o ChatGPT Web exigem um único endpoint HTTPS estável. O trabalho local de engenharia de software raramente é estacionário; engenheiros alternam constantemente entre repositórios, branches e ambientes shell. A maioria das ferramentas locais de Model Context Protocol (MCP) impõe um servidor distinto para cada codebase ou a reconfiguração repetida do conector sempre que o foco é alterado. `gosuda.org/webjjonku` elimina esse atrito por meio de um único binário Go que desacopla o servidor persistente dos diretórios individuais de projeto. Não requer qualquer automação de navegador.

Cada profile (`work`, `personal` ou `default`) executa um único Hub em segundo plano, registrado uma única vez no cliente MCP. Em qualquer aba de terminal, `webjjonku up` anexa o diretório atual por meio de IPC local e transmite um snapshot em memória de seu ambiente shell circundante (`direnv`, `mise`, `AWS_PROFILE` e configurações locais semelhantes). Vários repositórios podem compartilhar um mesmo endpoint por meio de aliases de diretório, tais como `api/` e `web/`. Conversas distintas mantêm seleções de projeto independentes e, opcionalmente, Git worktrees desanexadas. Ao pressionar `Ctrl-C`, essa pasta é desanexada e seu snapshot de ambiente é descartado imediatamente, enquanto as montagens adjacentes permanecem inalteradas.

```bash
# Terminal 1: anexa o repositório API sob o profile work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: anexa o repositório web ao mesmo Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Acesso Remoto e Isolamento

Sockets de loopback permanecem inacessíveis a partir de clientes web hospedados; por conseguinte, `webjjonku` expõe o Hub sobre HTTPS por meio de três modos de transporte. Com o Portal (`--tunnel portal`), cada profile recebe uma origem HTTPS dedicada, protegida por autenticação OAuth 2.1 ou Bearer, e o hostname atribuído persiste entre reinicializações sem necessidade de servidor externo. Equipes que operam seu próprio domínio podem hospedar `webjjonku relay` atrás de Caddy, Nginx, Fly.io ou Cloud Run; o modo relay fornece endpoints padrão OAuth ou Bearer, bem como URLs de Magic Link para conectores personalizados sem autenticação. Nos ambientes em que Caddy, Nginx ou Tailscale Serve já realizam a terminação de TLS para serviços locais, basta encaminhar um subpath diretamente para o Hub.

Os profiles segregam portas, credenciais, notas persistentes, logs de auditoria e e-mails de commit do Git permitidos. A inserção de um arquivo `.webjjonku-profile` em um diretório pai permite que todo repositório aninhado herde automaticamente o profile adequado. Antes da execução de qualquer ferramenta, o Hub aplica políticas de read-only, shell e Git push, confinando o acesso a arquivos aos diretórios anexados. Tokens sensíveis passam por redação antes que as respostas deixem o host, e logs de atividade compactos são transmitidos diretamente para a aba de terminal de origem. A redação de saída jamais substitui o controle de acesso; portanto, anexe exclusivamente os diretórios e ambientes que pretende expor.

## Ferramentas e Instalação

O Hub expõe 32 ferramentas de engenharia: busca entre repositórios, edições atômicas marcadas por linha e validadas antes da escrita, diagnósticos inline de language server, Git diff checkpoints e artifact spilling que impede que saídas verbosas de comandos saturem o contexto do modelo. Arquivos pré-compilados para Linux, macOS e Windows estão disponíveis em [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Para compilar a partir do código-fonte, instale o Go 1.27.5 ou superior e inicie uma sessão read-only restrita:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Documentação

- **Repositório GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Primeiros Passos**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Guia de System Prompt**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arquitetura e Segurança**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Ferramentas e Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referência de CLI e Relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
