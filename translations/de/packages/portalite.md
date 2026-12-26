---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: Ein schlankes Portal Go SDK auf Basis von Multi-Relay-Binding und dem Standard-net.Listener'
description: Ein schlanker Portal-Client und ein CLI mit Unterstützung für das Go-Standard-Interface net.Listener, gleichzeitiges Multi-Relay-Binding, End-to-End-Verschlüsselung (E2EE) und automatische Session-Wiederherstellung.
language: de
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Bereits bei der Vorstellung von [Portal](https://github.com/gosuda/portal) haben wir die Probleme des modernen Webs thematisiert. Durch das Aufkommen von AI-Coding-Werkzeugen ist heute jeder in der Lage, eine Website zu erstellen; dennoch bleibt deren Veröffentlichung für die Welt weiterhin das Monopol großer Plattformen und Cloud-Anbieter. Portal ist ein Projekt, das Hosting und Inhaltserstellung im Web voneinander trennt und lokale Dienste von Einzelpersonen über End-to-End-verschlüsselte Relays weltweit erreichbar macht, um die Befugnis zur Veröffentlichung an das Individuum zurückzugeben.

## Vorstellung von Portalite

Heute stelle ich [Portalite](https://github.com/gosuda/portalite) vor. Portalite ist ein **ultraleichter Portal-Client und ein Go SDK mit minimalen Dependencies**.

Wenn Portal die Philosophie darstellt, „wie das Web verändert werden soll“, dann ist Portalite das dünnste Bindeglied, um diese Philosophie in die Anwendung eines Entwicklers einzubetten. Ohne komplexe Cloud-Konfiguration oder Deployment-Pipelines können Entwickler das SDK importieren, wenige Zeilen Code hinzufügen und einen Portal-Ingress in ihre Anwendung integrieren. Sobald die Anwendung startet, wird ein Server, der zuvor nur lokal existierte, zu einem öffentlichen Dienst, der von überall im Internet aus erreichbar ist.

## 1. Öffentlicher Ingress mit zwei Zeilen Code

Portalite unterstützt das Go-Standard-Interface [`net.Listener`](https://pkg.go.dev/net#Listener). Durch einfaches Ersetzen des Listeners in einem bestehenden Web-Framework oder Server-Code ist es sofort einsatzbereit.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-Config:** Port Forwarding, statische IP-Adressen oder Inbound-Firewall-Regeln sind nicht erforderlich.
- **Standardkompatibel:** Zu 100 % kompatibel mit allen Go-Bibliotheken, die das Standard-`net.Listener`-Interface verwenden, darunter `http.Server`, `grpc.Server`, Gin, Echo und Chi.

## 2. Kernfunktion: Gleichzeitiges Multi-Relay-Binding

Da die meisten Tunneling-Werkzeuge von einem einzigen Endpoint abhängen, fällt der Dienst aus, sobald der Relay-Server nicht mehr erreichbar ist. **Portalite verbindet sich gleichzeitig mit mehreren Relay-Servern.**

- **Unterbrechungsfreie Fehlerisolierung (Failover):** Selbst wenn einige Relays ausfallen oder Netzwerkverzögerungen auftreten, leiten die verbleibenden aktiven Relays den Datenverkehr weiterhin über denselben virtuellen Listener weiter.
- **Beseitigung des Single Point of Failure (SPOF):** Solange nicht sämtliche Relay-Sessions gleichzeitig abbrechen, wird die `Accept()`-Schleife der Anwendung nicht unterbrochen.
- **End-to-End-Verschlüsselung (E2EE):** Da der Datenverkehr verschlüsselt weitergeleitet wird, können Relay-Server die Daten weder einsehen noch manipulieren.
- **Automatische Wiederverbindung und Self-Healing:** Bei vorübergehenden Netzwerkunterbrechungen oder Relay-Neustarts werden Sessions und Tokens im Hintergrund automatisch neu ausgehandelt, um die Verbindung wiederherzustellen.

## 3. Sofortige Nutzung mit einer einzigen CLI-Zeile

Für Projekte außerhalb von Go oder schnelle Tests genügt es, die Portnummer über das CLI anzugeben.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Unmittelbar nach Ausführung des Befehls werden mehrere Relay-URLs bereitgestellt, und der Dienst ist sofort von außen erreichbar.

## 4. Leichtgewichtig, aber leistungsstark

- **Minimale Dependencies:** Durch den Verzicht auf unnötige Drittanbieter-Dependencies bleiben die Binaries schlank und die Build-Zeiten kurz.
- **Unterstützung für TLS und UDP:** Neben TLS-basiertem Datenverkehr wie HTTP und gRPC lassen sich über ein QUIC-Datagram-Backhaul auch UDP-Dienste wie Spieleserver problemlos freigeben.

## Erste Schritte

- GitHub-Repository: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Go-Paket: `go get gosuda.org/portalite`
