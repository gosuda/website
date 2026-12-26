---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite : SDK Go léger pour Portal basé sur le Multi-Relay Binding et net.Listener standard'
description: Client et CLI Portal légers prenant en charge l'interface standard Go net.Listener, le binding simultané sur plusieurs relays, le chiffrement de bout en bout (E2EE) et la récupération automatique de session.
language: fr
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Précédemment, en présentant [Portal](https://github.com/gosuda/portal), nous avons évoqué les défis du web moderne. Grâce à l'émergence des outils de codage par IA, chacun peut désormais créer un site web, mais sa publication demeure encore le domaine réservé des grandes plateformes et du cloud. Portal est un projet qui dissocie l'hébergement web de la création de contenu et qui restitue aux individus le pouvoir de publication en reliant leurs services locaux au reste du monde via des relays chiffrés de bout en bout.

## Annonce de Portalite

Aujourd'hui, je présente [Portalite](https://github.com/gosuda/portalite). Portalite est un **client Portal ultra-léger et un SDK Go conçu avec un minimum de dépendances**.

Si Portal incarne la philosophie consistant à « transformer le web », Portalite constitue la couche d'intégration la plus fine permettant d'attacher cette philosophie à l'application d'un développeur. Sans configuration cloud complexe ni pipeline de déploiement, le développeur peut importer le SDK et ajouter quelques lignes de code afin d'intégrer une ingress Portal à son application. Dès l'exécution de l'application, un serveur qui n'existait que localement devient un service public accessible depuis n'importe quel point d'Internet.

## 1. Une ingress publique en deux lignes de code

Portalite prend en charge l'interface standard de Go [`net.Listener`](https://pkg.go.dev/net#Listener). Il suffit de remplacer le listener de votre framework web ou de votre code serveur existant pour qu'il fonctionne immédiatement.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config :** aucune configuration de port forwarding, d'adresse IP fixe ou de règles entrantes de pare-feu n'est nécessaire.
- **Compatibilité standard :** compatibilité à 100 % avec toutes les bibliothèques Go utilisant le `net.Listener` standard, notamment `http.Server`, `grpc.Server`, Gin, Echo et Chi.

## 2. Fonctionnalité centrale : liaison simultanée multi-relays (Multi-Relay Binding)

La plupart des outils de tunneling reposent sur un point de terminaison unique ; par conséquent, si le serveur relay tombe en panne, le service est interrompu. **Portalite fonctionne en se connectant simultanément à plusieurs serveurs relays.**

- **Isolation des pannes sans interruption (Failover) :** même si certains relays deviennent indisponibles ou subissent une latence réseau, les relays restants continuent d'acheminer le trafic via le même listener virtuel.
- **Élimination du point de défaillance unique (SPOF) :** tant que toutes les sessions relays ne sont pas interrompues simultanément, la boucle `Accept()` de l'application ne s'interrompt pas.
- **Chiffrement de bout en bout (E2EE) :** le trafic est relayé de manière chiffrée, de sorte que les serveurs relays ne peuvent ni inspecter ni altérer les données.
- **Reconnexion automatique et auto-guérison (Self-Healing) :** même en cas de coupure réseau temporaire ou de redémarrage d'un relay, les sessions et les jetons sont automatiquement renégociés en arrière-plan pour rétablir la connexion.

## 3. Utilisation immédiate avec une seule commande CLI

Si vous n'utilisez pas de code Go ou si vous avez besoin d'un test rapide, il suffit de transmettre le numéro de port via la CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Dès l'exécution de la commande, des URL multi-relays sont émises et le service devient immédiatement accessible depuis l'extérieur.

## 4. Des fonctionnalités légères mais puissantes

- **Dépendances minimales :** la réduction des dépendances tierces garantit un binaire léger et une compilation rapide.
- **Prise en charge TLS et UDP :** outre le trafic TLS tel que HTTP/gRPC, il est possible d'exposer aisément des services UDP comme des serveurs de jeux via un backhaul de datagrammes QUIC.

## Pour commencer

- Dépôt GitHub : [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Package Go : `go get gosuda.org/portalite`