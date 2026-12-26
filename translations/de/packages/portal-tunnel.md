---
id: 43210fd43f7878fd6c6b931640fb2175
author: gosunuts
title: 'Portal Tunnel: Lokale Dienste über dezentrale öffentliche Relays freigeben'
description: Geben Sie lokale HTTP-Dienste mit einem einzigen curl-Befehl über Multi-Relay- und genehmigungsfreie Portal-Tunnels ohne Benutzerkonto oder Binary-Installation im öffentlichen Internet frei.
language: de
date: 2025-12-06T05:35:03.047352133Z
path: /blog/posts/make-localhost-public-with-one-curl-—-portal-tunnel-z2f33ae49
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Portal und Tunnel

Mit AI können wir überall Programme erstellen.
Doch egal wie herausragend ein Programm auch sein mag, es existiert meist nur auf dem eigenen Rechner: auf `localhost`.
![vibecon](/assets/images/portal/vibecon.webp)

Um es der Außenwelt zugänglich zu machen, müssen normalerweise komplizierte Schritte wie Router-Konfiguration, Firewall-Regeln, Einrichtung einer öffentlichen IP-Adresse und Tunnel-Konfiguration durchlaufen werden.

Was wäre, wenn all dies mit einer einzigen Befehlszeile gelöst werden könnte?

Mit dem Tunnel von Portal können Sie Ihr lokales Programm mit nur einem Befehl in einen öffentlichen Dienst verwandeln.

## localhost öffentlich machen

1. Starten Sie zunächst Ihr Programm lokal.

2. Danach genügt diese eine Zeile:

   ```bash
   curl -fsSL portal.gosuda.org/tunnel | PORT=3000 NAME={app name} sh
   ```

3. Überprüfen Sie, ob Ihre Anwendung nun öffentlich erreichbar ist:
   - {app name}.portal.gosuda.org

## Multi-Tenancy

Portal ist als offenes Netzwerk und nicht als einzelner Dienst konzipiert. Jeder kann ein Portal-Relay betreiben, und eine einzelne Anwendung kann zur Redundanz oder geografischen Verteilung gleichzeitig mit mehreren Portals verbunden werden.

```bash
# Auf mehreren Portal-Relays gleichzeitig veröffentlichen
curl -fsSL http://portal.gosuda.org/tunnel | \
PORT=3000 \
NAME={app_name} \
RELAY_URL=portal.thumbgo.kr,portal.iwanhae.kr,s-h.day,portal.lmmt.eu.org \
sh
```

Eine Liste aktiver öffentlicher Portals wird in der Portal-List-Anwendung gepflegt (die selbst im Portal-Netzwerk gehostet wird):
https://portal-list.portal.gosuda.org/

Dies stellt eine wahrhaft genehmigungsfreie (permissionless) Veröffentlichungsumgebung dar, die von keinem spezifischen Anbieter und keiner bestimmten Infrastruktur abhängig ist.

## Vergleich mit anderen Diensten

Werkzeuge wie ngrok und cloudflared werden häufig genutzt, um lokale Dienste im öffentlichen Internet freizugeben.  
Portal unterscheidet sich jedoch grundlegend sowohl in der Designphilosophie als auch im Nutzungsmodell.

ngrok und cloudflared sind zentralisierte, SaaS-basierte Tunneling-Dienste.  
Sie erfordern vor der Nutzung die Erstellung eines Benutzerkontos, die Ausstellung von Tokens, die Installation einer Binary sowie Konfigurationen; zudem unterliegen die Nutzer zwangsläufig den jeweiligen Dienstleistungsrichtlinien und Preismodellen.

Im Gegensatz dazu bietet Portal Tunnel folgende Eigenschaften:

- Ausführung in einer einzigen Zeile ohne Installation
- Sofortige Veröffentlichung ohne Benutzerkonten oder Tokens
- Jeder kann ein Relay betreiben
- Gleichzeitige Verbindung einer einzelnen Anwendung mit mehreren Portals
- Eine reine Netzwerkarchitektur ohne Abhängigkeit von einem bestimmten Anbieter

Diese Merkmale ordnen Portal Tunnel einer völlig anderen Kategorie zu als herkömmliche Tunneling-Dienste.
