---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel : exposer des services localhost via des relays publics décentralisés'
description: Exposez des services HTTP locaux sur l'Internet public avec une seule commande curl via des tunnels Portal multi-relays et sans permission, sans compte ni installation de binaire.
language: fr
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal et Tunnel

Grâce à l'IA, nous pouvons créer des programmes n'importe où.
Cependant, quelle que soit la qualité d'un programme, il demeure généralement confiné à votre propre ordinateur : sur `localhost`.
![vibecon](/assets/images/portal/vibecon.webp)

Pour l'exposer au monde extérieur, il faut normalement suivre des étapes complexes telles que la configuration du routeur, les règles de pare-feu, la mise en place d'une adresse IP publique et la configuration d'un tunnel.

Et si tout cela pouvait être résolu par une seule ligne de commande ?

Avec le tunnel de Portal, vous pouvez transformer votre programme local en un service public à l'aide d'une seule commande.

## Rendre localhost public

1. Tout d'abord, exécutez votre programme localement.

2. Ensuite, cette unique ligne suffit :

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Vérifiez que votre application est désormais accessible publiquement :
   - {app name}.portal.gosuda.org

## Multi-tenancy

Portal est conçu comme un réseau ouvert et non comme un service unique. N'importe qui peut exploiter un relay Portal, et une même application peut être connectée simultanément à plusieurs portals à des fins de redondance ou de distribution géographique.

```bash
# Publier simultanément sur plusieurs relays Portal
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

Une liste des portals publics actifs est maintenue dans l'application Portal List (qui est elle-même hébergée sur le réseau Portal) :
https://portal-list.portal.gosuda.org/

Cela représente un véritable environnement de publication sans permission (permissionless), indépendant de tout fournisseur ou infrastructure spécifique.

## Comparaison avec d'autres services

Des outils tels que `ngrok` et `cloudflared` sont largement utilisés pour exposer des services locaux sur l'Internet public.  
Cependant, Portal diffère fondamentalement tant par sa philosophie de conception que par son modèle d'utilisation.

`ngrok` et `cloudflared` sont des services de tunneling centralisés basés sur le modèle SaaS.  
Ils nécessitent la création d'un compte, l'émission de jetons, l'installation d'un binaire et une configuration préalable, et les utilisateurs sont inévitablement soumis aux politiques de service et aux modèles tarifaires.

À l'inverse, Portal Tunnel :

- S'exécute en une seule ligne sans installation
- Publie instantanément sans compte ni jeton
- Permet à quiconque d'exploiter un relay
- Permet à une seule application de se connecter simultanément à plusieurs portals
- Constitue une architecture réseau pure sans dépendance à l'égard d'un fournisseur spécifique

Ces caractéristiques placent Portal Tunnel dans une catégorie fondamentalement distincte des services de tunneling traditionnels.