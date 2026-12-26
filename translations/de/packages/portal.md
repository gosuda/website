---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: Ende-zu-Ende-verschlüsseltes Open Relay zur Vermittlung lokaler Dienste in externe Netzwerke'
description: Erläutert die Portal-Architektur, die lokale Server über ein Ende-zu-Ende-verschlüsseltes (E2EE) offenes Relay-Netzwerk ohne öffentliche IP oder Cloud-Infrastrukturkonfiguration für das externe Internet zugänglich macht.
language: de
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI und Websites

Das Aufkommen von AI Code Assistants wie Codex, Gemini und Claude code verändert das Paradigma der Website-Erstellung grundlegend. Eine Website, für deren Betrieb früher die Arbeitsteilung von mehreren bis hin zu Dutzenden Personen erforderlich war, kann heute von einer einzelnen schöpferisch tätigen Person eigenständig fertiggestellt werden. Dies verdeutlicht, dass sich das Web nicht mehr als ausschließliches Privileg großer Organisationen versteht, sondern sich zu einer Domäne kreativer Individuen weiterentwickelt.

AI senkt die Einstiegshürden der Programmierung und eröffnet eine Ära, in der jeder mit einer Idee seinen eigenen Dienst unmittelbar realisieren kann. Dennoch besteht weiterhin eine erhebliche Kluft zwischen der Erstellung einer Website und deren Veröffentlichung für die Welt. Diese resultiert nicht aus technischen Beschränkungen, sondern aus künstlichen Barrieren, die durch die Struktur des modernen Webs geschaffen wurden.

## Die zentralisierte Webumgebung

Die moderne Webumgebung ist im Gegensatz zur Bezeichnung World Wide Web extrem zentralisiert. Große Plattformen monopolisieren öffentliche IP-Adressen und Domain-Strukturen und schränken unter dem Vorwand von Zugänglichkeit und Komfort das freie Hosting durch Einzelpersonen ein.

Innerhalb dieser Struktur sehen sich die meisten Kreativen an der Barriere von Domains und Infrastruktur zum Stillstand gezwungen. Sie können zwar eine Website erstellen, sind jedoch nicht in der Lage, sie der Welt zu präsentieren. Folglich verharren Einzelpersonen darin, Inhalte lediglich innerhalb des Rahmens großer Plattformen zu konsumieren, ohne dass ihnen das Recht garantiert wird, ihre eigenen Ideen eigenständig zu hosten und zu betreiben.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) setzt genau bei dieser Problemstellung an. Wie würde sich die Welt verändern, wenn jeder einen auf seinem eigenen Rechner ausgeführten Dienst mit der Welt verbinden könnte? Portal verbindet die lokale Umgebung unmittelbar mit dem Web und ermöglicht es Einzelpersonen, ihre eigenen Dienste mühelos bereitzustellen. Zu diesem Zweck weist Portal die folgenden Merkmale auf.

1. Portal trennt das Hosting des Webs von der Erstellung von Inhalten. Der Host fungiert hierbei nicht mehr als Plattformbetreiber, sondern ausschließlich als Vermittler, der die Inhalte von Einzelpersonen weiterleitet. Das Subjekt der Inhalte ist stets die Einzelperson, und Portal leitet lediglich Ende-zu-Ende-verschlüsselte Verbindungen weiter, ohne persönliche Daten zu speichern oder zu kontrollieren. Dies bedeutet, dass die Eigentumsrechte und die Vergütungsstruktur des Dienstes vollumfänglich bei den Kreativen verbleiben.

2. Portal ist für jeden einfach zu bedienen. Anwendungsentwickler benötigen für die Bereitstellung über Portal weder komplexe Cloud-Konfigurationen noch spezielle Kenntnisse über Server-Infrastrukturen. Durch den Import des SDK und das Hinzufügen weniger Codezeilen wird der eigene lokale Server unmittelbar zu einem weltweit zugänglichen Public Service erweitert.

3. Portal ist ein vollständig quelloffenes Open-Source-Projekt und wird weder von einem zentralen Server noch von einem bestimmten Administrator kontrolliert. Jede Person mit einer öffentlichen IP-Adresse kann eigenständig eine Portal-Instanz bereitstellen und die Weiterleitung von Inhalten anderer Kreativer gestatten. Kreative können frei das Portal ihres Vertrauens wählen oder einen eigenen Portal-Node betreiben.

## YouTube und das Web

Bei der Betrachtung der Zentralisierung des modernen Webs bietet YouTube eine bedeutsame Lehre. Die traditionelle Rundfunkindustrie basierte auf einem zentralisierten Modell, das sowohl die Produktion als auch die Verbreitung von Inhalten monopolisierte. YouTube öffnete jedoch den Bereich der Inhaltserstellung für Einzelpersonen und schuf dadurch ein Ökosystem von beispielloser Größenordnung, an dem Millionen von Kreativen teilnehmen. Jeder konnte mit einer einzigen Kamera zu einem Sender werden, und hinsichtlich Vielfalt, Geschwindigkeit und Umfang der Inhalte vermochte die herkömmliche Rundfunkstruktur mit YouTube nicht mehr Schritt zu halten.

Portal überträgt diese Revolution auf den Bereich des Web-Hostings. Indem die von großen Cloud-Anbietern und Plattformen monopolisierte Befugnis zur Veröffentlichung an Einzelpersonen zurückgegeben wird, sollen die Erstellung und die Bereitstellung im Web vollständig befreit werden.