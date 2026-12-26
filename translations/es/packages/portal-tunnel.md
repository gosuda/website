---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: Exposición de servicios en localhost mediante relays públicos descentralizados'
description: Exponga servicios HTTP locales a Internet pública con un solo comando curl a través de túneles Portal multi-relay y permissionless, sin cuentas ni instalación de binarios.
language: es
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal y Tunnel

Con la IA podemos crear programas en cualquier lugar.
Sin embargo, por muy excelente que sea un programa, por lo general solo reside en su propio ordenador: en localhost.
![vibecon](/assets/images/portal/vibecon.webp)

Para exponerlo al mundo exterior, normalmente se deben atravesar pasos complejos como la configuración del router, las reglas de firewall, la asignación de una IP pública y la configuración de túneles.

¿Qué sucedería si todo esto pudiera resolverse con una sola línea de comando?

Con el túnel de Portal, puede convertir su programa local en un servicio público con un único comando.

## Haga público localhost

1. En primer lugar, ejecute su programa de forma local.

2. A continuación, esta única línea es todo lo que necesita:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Compruebe que su aplicación ya es públicamente accesible:
   - {app name}.portal.gosuda.org

## Multi-tenancy

Portal está diseñado como una red abierta, no como un único servicio. Cualquier persona puede operar un portal relay, y una misma aplicación puede conectarse simultáneamente a múltiples portals con fines de redundancia o distribución geográfica.

```bash
# Publicar en múltiples portal relays a la vez
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

En la aplicación Portal List (la cual está alojada en la propia red de Portal) se mantiene una lista de portals públicos activos:
https://portal-list.portal.gosuda.org/

Esto representa un entorno de publicación verdaderamente permissionless que no depende de ningún proveedor ni infraestructura específicos.

## Comparación con otros servicios

Herramientas como ngrok y cloudflared se utilizan ampliamente para exponer servicios locales a Internet pública.  
No obstante, Portal difiere fundamentalmente tanto en su filosofía de diseño como en su modelo de uso.

ngrok y cloudflared son servicios de tunneling centralizados basados en SaaS.  
Requieren la creación de una cuenta, la emisión de tokens, la instalación de binarios y configuración previa antes de su uso, y los usuarios quedan inevitablemente sujetos a las políticas del servicio y a los modelos de precios.

Por el contrario, Portal Tunnel:

- Se ejecuta en una sola línea sin necesidad de instalación
- Publica de inmediato sin cuentas ni tokens
- Permite que cualquier persona opere un relay
- Permite que una sola aplicación se conecte simultáneamente a múltiples portals
- Constituye una arquitectura de red pura sin dependencia de ningún proveedor específico

Estas características sitúan a Portal Tunnel en una categoría completamente distinta a la de los servicios de tunneling tradicionales.