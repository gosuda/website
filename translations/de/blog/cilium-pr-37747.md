---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'Die Cilium-Geschichte: Bemerkenswerte Verbesserung der Netzwerkstabilität durch eine geringfügige Code-Änderung'
description: Eine eingehende Betrachtung darüber, wie eine geringfügige Code-Änderung im Cilium-Projekt die Stabilität der LRU-basierten NAT-Verbindungsverwaltung maßgeblich verbessert hat.
language: de
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Einleitung

Vor einiger Zeit habe ich einen PR eines ehemaligen Arbeitskollegen für das Cilium-Projekt betrachtet.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

(Abgesehen vom Testcode) beschränkt sich der Umfang der Änderung auf das Hinzufügen eines einzigen `if`-Anweisungsblocks. Dennoch war die Auswirkung dieser Modifikation außerordentlich groß, und da ich persönlich die Tatsache bemerkenswert fand, dass eine einfache Idee einen erheblichen Beitrag zur Systemstabilität leisten kann, möchte ich diesen Fall so darlegen, dass er auch für Leser ohne Fachkenntnisse im Bereich der Netzwerktechnik leicht verständlich ist.

## Hintergrundwissen

Wenn es ein unverzichtbares Gerät im Alltag moderner Menschen gibt, das ebenso bedeutsam ist wie das Smartphone, dann ist es wohl der WLAN-Router. Ein WLAN-Router kommuniziert über den WLAN-Kommunikationsstandard mit Endgeräten und übernimmt die Aufgabe, die ihm zugewiesene öffentliche IP-Adresse so zu teilen, dass sie von mehreren Geräten gleichzeitig genutzt werden kann. Die hierbei auftretende technische Besonderheit besteht in der Frage, auf welche Weise dieses „Teilen“ bewerkstelligt wird.

Die hierbei eingesetzte Technologie ist genau Network Address Translation (NAT). Da TCP- oder UDP-Kommunikation aus einer Kombination von IP-Adresse und Port-Informationen besteht, ermöglicht NAT die Kommunikation mit der Außenwelt, indem interne Kommunikation über `private IP:Port` auf derzeit ungenutzte `öffentliche IP:Port`-Kombinationen abgebildet wird.

### NAT

Wenn ein internes Gerät eine Verbindung zum externen Internet herstellen möchte, übersetzt ein NAT-Gerät die Kombination aus privater IP-Adresse und Port-Nummer des betreffenden Geräts in die eigene öffentliche IP-Adresse sowie eine beliebige, derzeit ungenutzte Port-Nummer. Diese Übersetzungsinformation wird in der sogenannten NAT-Tabelle innerhalb des NAT-Geräts gespeichert.

Nehmen wir beispielsweise an, ein Smartphone im Haushalt (private IP: `a.a.a.a`, Port: 50000) möchte eine Verbindung zu einem Webserver (öffentliche IP: `c.c.c.c`, Port: 80) herstellen.

```
Smartphone (a.a.a.a:50000) ==> Router (b.b.b.b) ==> Webserver (c.c.c.c:80)
```

Sobald der Router die Anfrage des Smartphones empfängt, erhält er das folgende TCP-Packet.

```
# Vom Router empfangenes TCP-Paket, Smartphone => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Würde dieses Paket unverändert an den Webserver (`c.c.c.c`) weitergeleitet, käme die Antwort nicht beim Smartphone mit der privaten IP-Adresse (`a.a.a.a`) an; daher sucht der Router zunächst einen beliebigen, derzeit nicht an einer Kommunikation beteiligten Port (z. B. 60000) und trägt ihn in seine interne NAT-Tabelle ein.

```
# Interne NAT-Tabelle des Routers
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Nachdem der Router den neuen Eintrag in der NAT-Tabelle gespeichert hat, ändert er die Quell-IP-Adresse und die Quell-Port-Nummer des vom Smartphone empfangenen TCP-Pakets in seine eigene öffentliche IP-Adresse (`b.b.b.b`) sowie die neu zugewiesene Port-Nummer (60000) und übermittelt es an den Webserver.

```
# Vom Router gesendetes TCP-Paket, Router => Webserver
# SNAT durchgeführt
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Nun erkennt der Webserver (`c.c.c.c`) die Anfrage als von Port 60000 des Routers (`b.b.b.b`) kommend und sendet das Antwortpaket wie folgt an den Router zurück.

```
# Vom Router empfangenes TCP-Paket, Webserver => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

Wenn der Router dieses Antwortpaket empfängt, ermittelt er in der NAT-Tabelle die zur Ziel-IP-Adresse (`b.b.b.b`) und Port-Nummer (60000) gehörige ursprüngliche private IP-Adresse (`a.a.a.a`) und Port-Nummer (50000) und ändert das Ziel des Pakets auf das Smartphone.

```
# Vom Router gesendetes TCP-Paket, Router => Smartphone
# DNAT durchgeführt
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Durch diesen Vorgang entsteht für das Smartphone der Eindruck, als würde es unmittelbar mit einer eigenen öffentlichen IP-Adresse mit dem Webserver kommunizieren. Dank NAT können mehrere interne Geräte gleichzeitig über eine einzige öffentliche IP-Adresse auf das Internet zugreifen.

### Kubernetes

Kubernetes verfügt über eine der ausgereiftesten und zugleich komplexesten Netzwerkarchitekturen unter den modernen Technologien. Selbstverständlich kommt auch das zuvor beschriebene NAT an zahlreichen Stellen zum Einsatz. Die beiden typischsten Anwendungsfälle sind die folgenden.

#### Kommunikation von einem Pod nach außerhalb des Clusters

Pods innerhalb eines Kubernetes-Clusters erhalten im Regelfall private IP-Adressen, die lediglich innerhalb des Cluster-Netzwerks routbar sind. Soll ein Pod daher mit dem externen Internet kommunizieren, ist für den aus dem Cluster herausführenden Datenverkehr NAT erforderlich. In diesem Fall wird NAT überwiegend auf dem jeweiligen Kubernetes-Node (den einzelnen Servern des Clusters) durchgeführt, auf dem der Pod ausgeführt wird. Sendet ein Pod ein nach außen gerichtetes Paket, wird dieses zunächst an den zugehörigen Node weitergeleitet. Der Node ersetzt die Quell-IP-Adresse dieses Pakets (die private IP des Pods) durch seine eigene öffentliche IP-Adresse, passt den Quell-Port entsprechend an und leitet es nach außen weiter. Dieser Ablauf entspricht weitgehend dem zuvor am Beispiel des WLAN-Routers erläuterten NAT-Verfahren.

Nehmen wir beispielsweise an, ein Pod im Kubernetes-Cluster (`10.0.1.10`, Port: 40000) stellt eine Verbindung zu einem externen API-Server (`203.0.113.45`, Port: 443) her; in diesem Fall empfängt der Kubernetes-Node das folgende Paket vom Pod,

```
# Vom Node empfangenes TCP-Paket, Pod => Node
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

speichert der Node den folgenden Eintrag

```
# Interne NAT-Tabelle des Nodes (Beispiel)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

und sendet das Paket nach Durchführung von SNAT wie folgt nach außen.

```
# Vom Node gesendetes TCP-Paket, Node => API-Server
# SNAT durchgeführt
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

Der weitere Ablauf folgt demselben Muster wie im zuvor dargelegten Smartphone-Router-Beispiel.

#### Kommunikation von außerhalb des Clusters mit einem Pod über NodePort

Eine Möglichkeit, einen Service in Kubernetes nach außen bereitzustellen, ist die Verwendung eines NodePort-Service. Bei einem NodePort-Service wird auf jedem Node im Cluster ein bestimmter Port (NodePort) geöffnet, und der an diesem Port eingehende Datenverkehr wird an die dem Service zugeordneten Pods weitergeleitet. Externe Nutzer können über die IP-Adresse eines Cluster-Nodes und den NodePort auf den Service zugreifen.

Hierbei übernimmt NAT eine wesentliche Rolle, wobei insbesondere **DNAT (Destination NAT)** und **SNAT (Source NAT)** **gleichzeitig** stattfinden. Trifft Datenverkehr von außen am NodePort eines bestimmten Nodes ein, muss das Kubernetes-Netzwerk diesen Verkehr letztlich an den Pod weiterleiten, der den entsprechenden Service bereitstellt. In diesem Prozess erfolgt zunächst DNAT, wodurch die Ziel-IP-Adresse und die Ziel-Port-Nummer des Pakets in die IP-Adresse und Port-Nummer des Pods geändert werden.

Nehmen wir beispielsweise an, ein externer Nutzer außerhalb des Clusters (`203.0.113.10`, Port: 30000) greift über den NodePort (`30001`) eines Nodes (`192.168.1.5`) im Kubernetes-Cluster auf einen Service zu. Dabei wird angenommen, dass dieser Service intern auf einen Pod mit der IP-Adresse `10.0.2.15` und dem Port `8080` verweist.

```
Externer Nutzer (203.0.113.10:30000) ==> Kubernetes-Node (extern:192.168.1.5:30001 / intern: 10.0.1.1:42132) ==> Kubernetes-Pod (10.0.2.15:8080)
```

In diesem Fall verfügt der Kubernetes-Node sowohl über die von außen erreichbare IP-Adresse 192.168.1.5 als auch über die im internen Kubernetes-Netzwerk gültige IP-Adresse 10.0.1.1. (Abhängig von der verwendeten CNI-Implementierung variieren die entsprechenden Richtlinien; in diesem Beitrag wird jedoch Cilium als Grundlage herangezogen.)

Sobald die Anfrage des externen Nutzers beim Node eintrifft, muss dieser sie an den zuständigen Pod weiterleiten. Hierzu wendet der Node die folgende DNAT-Regel an, um die Ziel-IP-Adresse und die Ziel-Port-Nummer des Pakets zu ändern.

```
# TCP-Paket, das der Node für den Versand an den Pod vorbereitet
# Nach Anwendung von DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

Entscheidend ist hierbei, dass beim Versand der Antwort durch den Pod die Quell-IP-Adresse seine eigene IP-Adresse (`10.0.2.15`) und die Ziel-IP-Adresse die IP-Adresse des anfragenden externen Nutzers (`203.0.113.10`) ist. In einem solchen Fall würde der externe Nutzer eine Antwort von einer ihm unbekannten IP-Adresse erhalten, an die er niemals eine Anfrage gerichtet hat, und das betreffende Paket verwerfen (DROP). Daher führt der Kubernetes-Node zusätzlich **SNAT** durch, um die Quell-IP-Adresse des Pakets auf die IP-Adresse des Nodes (192.168.1.5 oder die interne Netzwerk-IP 10.0.1.1; in diesem Fall wird mit 10.0.1.1 fortgefahren) abzuändern.

```
# TCP-Paket, das der Node für den Versand an den Pod vorbereitet
# Nach Anwendung von DNAT und SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Nun antwortet der Pod, der dieses Paket empfangen hat, an den Node, der die Anfrage ursprünglich über NodePort entgegengenommen hatte, und der Node wendet exakt dieselben DNAT- und SNAT-Vorgänge in umgekehrter Richtung an, um die Daten an den externen Nutzer zurückzugeben. Während dieses Prozesses speichert der jeweilige Node die folgenden Informationen.

```
# Interne DNAT-Tabelle des Nodes
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Interne SNAT-Tabelle des Nodes
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Hauptteil

Unter Linux werden derartige NAT-Vorgänge üblicherweise über iptables durch das Subsystem conntrack verwaltet und ausgeführt. Tatsächlich greifen andere CNI-Projekte wie flannel oder calico darauf zurück, um die oben beschriebenen Aufgaben zu bewältigen. Die Besonderheit besteht jedoch darin, dass Cilium durch den Einsatz der eBPF-Technologie diesen traditionellen Linux-Netzwerkstack vollständig umgeht. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

Infolgedessen hat Cilium den Weg gewählt, aus der oben abgebildeten Funktionalität des herkömmlichen Linux-Netzwerkstacks lediglich jene Funktionen eigenständig zu implementieren, die im Kontext von Kubernetes erforderlich sind. Für das zuvor erwähnte SNAT-Verfahren verwaltet Cilium die SNAT-Tabelle daher selbst in Form einer LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Cilium SNAT-Tabelle
# !Beispiel zur vereinfachten Erläuterung. Tatsächliche Definition: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack und sonstige Metadaten
----------------------------------------------
|            |          |         |          |
```

Da es sich um eine Hash Table handelt, existiert für schnelle Abfragen ein Schlüsselwert; hierbei wird die [Kombination aus](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) `src ip`, `src port`, `dst ip` und `dst port` als Schlüssel verwendet.

### Problemerkennung

#### Phänomen - 1: Abfrage

Daraus ergibt sich ein erstes Problem: Um zu prüfen, ob ein eBPF durchlaufendes Paket im Rahmen des NAT-Vorgangs SNAT oder DNAT erfordert, muss die oben genannte Hash Table abgefragt werden; wie bereits gesehen, treten im SNAT-Verfahren jedoch zwei Arten von Paketen auf: 1. von innen nach außen gehende Pakete und 2. die als Antwort von außen nach innen eintreffenden Pakete. Beide Pakettypen erfordern eine NAT-Übersetzung, zeichnen sich jedoch dadurch aus, dass die Werte für src ip, port und dst ip, port vertauscht sind.

Für eine schnelle Abfrage ist es daher notwendig, entweder einen weiteren Eintrag mit vertauschten src- und dst-Werten als key in die Hash Table aufzunehmen oder dieselbe Hash Table für jedes einzelne Paket (selbst für solche ohne Bezug zu SNAT) zweimal abzufragen. Selbstverständlich hat sich Cilium zugunsten höherer Leistung dafür entschieden, dieselben Daten unter der Bezeichnung [RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254) ein zweites Mal einzufügen.

#### Phänomen - 2: LRU

Unabhängig vom obigen Problem stehen keiner Hardware unbegrenzte Ressourcen zur Verfügung, und insbesondere da es sich um hardwarenahe Logik handelt, die hohe Leistung verlangt und keine dynamischen Datenstrukturen einsetzen kann, müssen bei Ressourcenknappheit bestehende Daten verdrängt (evict) werden. Cilium löst dies durch die Nutzung der von Linux standardmäßig bereitgestellten Datenstruktur LRU Hash Map.

#### Phänomen 1 + Phänomen 2 = Verbindungsverlust

https://github.com/cilium/cilium/issues/31643

Das heißt, für eine einzelne per SNAT übersetzte TCP- (oder UDP-)Verbindung gilt:

1. In derselben Hash Table sind dieselben Daten zweimal gespeichert, einmal für ausgehende und einmal für eingehende Pakete, und
2. aufgrund der LRU-Logik kann jederzeit einer der beiden Einträge verloren gehen.

Fällt in dieser Konstellation auch nur einer der beiden NAT-Einträge (im Folgenden „entry“) für die ausgehenden oder eingehenden Pakete der LRU-Verdrängung zum Opfer, kann NAT nicht mehr ordnungsgemäß durchgeführt werden, was zum Verlust der gesamten Verbindung führen kann.

### Lösung

An dieser Stelle treten die bereits erwähnten PRs auf den Plan.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Bisher wird beim Durchlaufen von eBPF aus der Kombination von src ip, src port, dst ip und dst port ein Schlüssel gebildet und eine Abfrage in der SNAT-Tabelle durchgeführt. Existiert der Schlüssel nicht, werden gemäß den SNAT-Regeln neue NAT-Informationen erzeugt und in die Tabelle eingetragen. Handelt es sich um eine neue Verbindung, führt dies zu einer regulären Kommunikation; wurde der Schlüssel hingegen unbeabsichtigt durch LRU entfernt, wird NAT mit einem anderen als dem bisher verwendeten Port neu durchgeführt, woraufhin die Gegenseite den Empfang verweigert und die Verbindung mit einem RST-Paket beendet wird.

Der Ansatz der oben genannten PRs ist dabei denkbar einfach.

> Sobald ein Paket in einer beliebigen Richtung beobachtet wird, soll auch der entry für die Gegenrichtung erneut aktualisiert werden.

Wird Kommunikation in irgendeiner Richtung registriert, werden beide entries erneut aktualisiert und rücken dadurch in der Eviction-Prioritätsliste der LRU-Logik nach hinten, wodurch die Wahrscheinlichkeit gesenkt wird, dass lediglich einer der beiden entries gelöscht wird und die gesamte Kommunikation zusammenbricht.

Obwohl dies als ein überaus schlichter Ansatz und eine einfache Idee erscheinen mag, lässt sich dadurch das Problem, dass die NAT-Informationen für Antwortpakete vorzeitig ablaufen und Verbindungen abbrechen, wirksam beheben und die Systemstabilität erheblich steigern. Zudem handelt es sich um eine bedeutende Verbesserung, die im Hinblick auf die Netzwerkstabilität folgende Ergebnisse erzielt hat.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Fazit

Ich betrachte diesen PR als ein hervorragendes Beispiel dafür, wie ausgehend von grundlegendem Informatikwissen über die Funktionsweise von NAT eine einzige einfache Idee selbst innerhalb eines komplexen Systems eine tiefgreifende Veränderung bewirken kann.

Gewiss habe ich die eigentliche Komplexität des Systems in diesem Artikel nicht unmittelbar vorgeführt. Um diesen PR jedoch wirklich zu verstehen, habe ich fast drei Stunden lang `DeepSeek V3 0324` sogar mit dem Wort `Please` inständig um Hilfe gebeten, und als Ergebnis erhielt ich sowohl einen Wissenszuwachs über Cilium (+1) als auch die nachstehende Abbildung. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

Und als mich beim Lesen der Issues und PRs die ungute Vorahnung beschlich, das Problem könnte durch etwas verursacht worden sein, das ich selbst vor längerer Zeit erstellt hatte, verfasste ich diesen Beitrag auch als eine Art Ausgleichsreaktion.

## Nachwort - 1

Im Übrigen gibt es eine äußerst wirksame Methode zur Umgehung dieses Problems: Da die Grundursache des Fehlers Platzmangel in der NAT-Tabelle ist, genügt es, die Größe der NAT-Tabelle zu erhöhen. :-D

In einer Situation, in der mancher andere bei demselben Problem nicht einmal ein Issue eröffnet, sondern lediglich die NAT-Tabelle vergrößert und weitergezogen wäre, habe ich die Leidenschaft von [gyutaeb](https://github.com/gyutaeb) bewundert und respektiert, der trotz fehlender eigener direkter Betroffenheit das Problem gründlich analysiert, durchdrungen und auf Basis objektiver Belegdaten sogar zum Cilium-Ökosystem beigetragen hat.

Dies war der eigentliche Anlass für meinen Entschluss, diesen Artikel zu verfassen.

## Nachwort - 2

Eigentlich passt diese Geschichte thematisch nicht unmittelbar zu Gosuda, das sich schwerpunktmäßig mit der Sprache Go befasst. Da die Sprache Go und das Cloud-Ökosystem jedoch eng miteinander verknüpft sind und die Mitwirkenden von Cilium über fundierte Kenntnisse in Go verfügen, habe ich einen Inhalt, der ebenso in einem persönlichen Blog hätte erscheinen können, hier bei Gosuda veröffentlicht.

Da die Erlaubnis eines der Administratoren (meiner Wenigkeit) vorlag, dürfte dies wohl in Ordnung sein.

Sollten Sie dies nicht für angemessen halten, empfehle ich, den Beitrag rasch als PDF zu sichern, da man nicht wissen kann, wann er möglicherweise gelöscht wird. ;)

## Nachwort - 3

Bei der Erstellung dieses Artikels erhielt ich maßgebliche Unterstützung durch Cline und Llama 4 Maveric. Zwar begann ich die Analyse mit Gemini und bat DeepSeek inständig um Hilfe, die entscheidende Unterstützung leistete jedoch letztlich Llama 4. Llama 4 ist ausgezeichnet; probieren Sie es unbedingt aus.
