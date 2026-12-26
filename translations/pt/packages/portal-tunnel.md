---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: exponha serviços em localhost por meio de relays públicos descentralizados'
description: Exponha serviços HTTP locais à internet pública com um único comando curl por meio de tunnels Portal sem permissão e baseados em multi-relay, sem necessidade de contas ou instalação de binários.
language: pt
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal e Tunnel

Podemos criar programas em qualquer lugar com o auxílio de IA.
No entanto, por mais notável que um programa seja, ele geralmente permanece restrito ao seu próprio computador: em localhost.
![vibecon](/assets/images/portal/vibecon.webp)

Para expô-lo ao mundo externo, normalmente é necessário percorrer etapas complexas, como configuração de roteador, regras de firewall, obtenção de IP público e configuração de tunnel.

E se tudo isso pudesse ser resolvido com uma única linha de comando?

Com o tunnel do Portal, você pode transformar seu programa local em um serviço público utilizando apenas um comando.

## Torne o localhost público

1. Primeiramente, execute seu programa localmente.

2. Em seguida, esta única linha é tudo o que você precisa:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Verifique se sua aplicação já está acessível publicamente:
   - {app name}.portal.gosuda.org

## Multi-tenancy

O Portal é projetado como uma rede aberta, e não como um serviço único. Qualquer pessoa pode operar um relay Portal, e uma única aplicação pode conectar-se simultaneamente a múltiplos portais para fins de redundância ou distribuição geográfica.

```bash
# Publicar em múltiplos relays Portal simultaneamente
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

Uma lista de portais públicos ativos é mantida na aplicação Portal List (que é, ela própria, hospedada na rede Portal):
https://portal-list.portal.gosuda.org/

Isso representa um ambiente de publicação verdadeiramente sem permissão, independente de qualquer provedor ou infraestrutura específica.

## Comparação com outros serviços

Ferramentas como ngrok e cloudflared são amplamente utilizadas para expor serviços locais à internet pública.  
Contudo, o Portal difere fundamentalmente tanto em sua filosofia de design quanto em seu modelo de utilização.

ngrok e cloudflared são serviços de tunneling centralizados baseados em SaaS.  
Eles exigem criação de conta, emissão de tokens, instalação de binários e configuração prévia ao uso, além de submeterem inevitavelmente os usuários às políticas e aos modelos de precificação do serviço.

Em contrapartida, o Portal Tunnel:

- Executa em uma única linha, sem instalação
- Publica instantaneamente, sem contas ou tokens
- Permite que qualquer pessoa opere um relay
- Possibilita que uma única aplicação se conecte a múltiplos portais simultaneamente
- Consiste em uma arquitetura de rede pura, sem dependência de qualquer fornecedor específico

Essas características situam o Portal Tunnel em uma categoria inteiramente distinta dos serviços tradicionais de tunneling.