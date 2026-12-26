---
id: 2bc35fc657eb35eb5dbcb7286c1033ba
author: gosunuts
title: 'Database Server und Embedded Databases: Ein Vergleich von Architektur- und I/O-Eigenschaften'
description: Ein Vergleich von eigenständigen prozessbasierten RDBMS und in-process Embedded Databases wie SQLite, RocksDB, BadgerDB und PebbleDB im Hinblick auf NVMe-SSD-I/O-Latenz, MSA-Datenisolation und Deployment-Struktur.
language: de
date: 2025-08-21T12:11:23.268337247Z
path: /blog/posts/database-servers-and-embedded-databases-zd4cb799f
category: database
---

## Database Server

Ein Database Server bezeichnet eine Datenbank, die als eigenständiger Serverprozess ausgeführt wird und Anfragen von Applikationen über ein Netzwerk verarbeitet. Die meisten etablierten RDBMS wie MySQL, PostgreSQL und Oracle DB folgen diesem Modell. Database Server weisen die folgenden Vorteile auf:

- **Zentralisierte Verwaltung**: Da die Daten an einem zentralen Ort integriert verwaltet werden, lassen sich Konsistenz, Sicherheit, Backup und Recovery auf einfache Weise gewährleisten.
- **Unabhängigkeit der Ressourcen**: Durch die Zuweisung eigener CPU-, Memory- und Storage-Ressourcen wird unabhängig vom Zustand der Applikation eine stabile Performance sichergestellt.
- **Hohe Concurrency und Skalierbarkeit**: Sie sind für den gleichzeitigen Zugriff zahlreicher Benutzer optimiert und ermöglichen eine vergleichsweise unkomplizierte horizontale Skalierung durch Clustering oder Replication.

Aufgrund dieser Eigenschaften haben sich Database Server in den vergangenen Jahrzehnten als Standard der Software-Infrastruktur etabliert. Infolge technologischer Fortschritte und veränderter Rahmenbedingungen traten jedoch in bestimmten Umgebungen die Nachteile von Database Servern zutage, weshalb Embedded Databases als Alternative erneut in den Fokus rücken.

## Ein neuer Trend: Embedded Databases

Eine Embedded Database ist eine Database Engine, die ohne separaten Serverprozess als Bibliothek in die Applikation integriert und innerhalb desselben Prozesses ausgeführt wird. Repräsentative Vertreter sind SQLite, LevelDB und RocksDB. Die Hintergründe dafür, dass sich Embedded Databases in modernen technischen Umgebungen als leistungsfähige Alternative etablieren, sind im Folgenden dargelegt:

- **Das Aufkommen von SSDs**

  In früheren, auf HDDs basierenden Systemumgebungen war die Performance bei zufälligem Zugriff im Vergleich zur sequentiellen Lese- und Schreibperformance erheblich eingeschränkt. Folglich bildeten die Minimierung von Disk-I/O und die Maximierung von Memory Caching den Kern der Performance-Optimierung. Database Server überwanden die physikalischen Grenzen von HDDs, indem sie großdimensionierte Caches betrieben und Schreiboperationen gebündelt verarbeiteten.

  Das Aufkommen von SSDs hat diese Prämisse jedoch grundlegend verändert. SSDs bieten eine um ein Vielfaches, teilweise um mehrere Tausend, höhere Random-I/O-Performance als HDDs sowie eine drastisch geringere Latenz. Infolgedessen verlor die etablierte Annahme, Disk-I/O stelle den größten Bottleneck dar, ihre Gültigkeit; stattdessen rückte die durch den Zugriff auf entfernte DB-Server über das Netzwerk verursachte Latenz als neuer Bottleneck in den Vordergrund.

- **MSA und Datenunabhängigkeit**

  In der Vergangenheit war eine Architektur üblich, bei der eine einzelne umfangreiche monolithische Applikation von einer zentralisierten Datenbank abhing. Dieser Ansatz ist zwar einfach, doch mit zunehmender Größe der Services erschweren sich Änderungen am Datenschema, und durch die gemeinsame Nutzung derselben DB durch sämtliche Services entsteht eine übermäßig starke Kopplung.

  In modernen Microservice Architectures wird zur Lösung dieser Problematik dem Prinzip „Database per Service“ große Bedeutung beigemessen. Indem jeder Service seinen eigenen dedizierten Datenspeicher besitzt und kapselt, wird die Unabhängigkeit zwischen den Services gewährleistet, wodurch Fehlerisolation und Skalierung erleichtert werden. In diesem Zusammenhang erweist sich eine Embedded DB als ideale Wahl für einen servicebezogenen Datenspeicher. Sie ist ressourcenschonend sowie schnell und kann gemeinsam mit dem Service-Code deployed werden, sodass sie sich ausgezeichnet für MSA-Umgebungen eignet.

  Insbesondere in Kubernetes-Umgebungen ist es weit verbreitet, über das Sidecar Pattern eine Embedded DB neben dem Applikations-Container zu platzieren, um die lokale Datenverarbeitung zu optimieren. Dies führt zu einer Reduzierung von Netzwerk-Bottlenecks und zu einer Minimierung der Zugriffsverzögerungen auf Daten.

- **Vereinfachung der Betriebsumgebung**

  Database Server erfordern komplexe Betriebsprozesse wie Installation, Patching, Backup, Disaster Recovery, Replication und Performance Monitoring, wofür dedizierte DBAs und spezialisiertes Betriebspersonal notwendig sind. Insbesondere in großskaligen Umgebungen ist dieser Verwaltungsaufwand erheblich.

  Embedded DBs mildern diese Problematik erheblich. Sobald die Datenbank in die Applikation integriert ist, erfolgen Unit Testing, Build, Versionierung und Deployment gemeinsam, wodurch ein separater Serverbetrieb entfällt. Zudem skaliert die Embedded DB beim Scale-out der Applikation automatisch mit, und eine automatisierte Verwaltung über DevOps-Praktiken sowie CI/CD-Pipelines wird ermöglicht. Insbesondere bei Start-ups, kleineren Services und im Prototyping senken Embedded Databases die betriebliche Komplexität drastisch und steigern die Entwicklungs- sowie Deployment-Geschwindigkeit erheblich.

- **Entwicklung leistungsfähiger Systemsprachen und Ökosysteme**

  Früher war es üblich, Datenbanken und Applikationen in unterschiedlichen Programmiersprachen zu implementieren. Beispielsweise wurden leistungskritische Database Engines vorwiegend in C oder C++ verfasst, während Applikationen in Sprachen wie Java, Python oder PHP entwickelt wurden. Obgleich dieser Ansatz für die Performance-Optimierung wirksam war, wies er Einschränkungen hinsichtlich Memory Safety, komplexer Concurrency-Verarbeitung, Latenz sowie Schwierigkeiten bei der Integration und dem Deployment von Bibliotheken auf.

  Mit dem Aufkommen moderner Systemprogrammiersprachen wie Go und Rust wurden diese Einschränkungen jedoch deutlich abgemildert. Insbesondere Go eignet sich sowohl für hochperformante Applikationen als auch für systemnahe Programme wie Database Engines, sodass Datenbank und Applikation innerhalb eines gemeinsamen Sprachökosystems behandelt werden können.

  Tatsächlich werden in Golang hochperformante Embedded Databases wie [BadgerDB](https://github.com/hypermodeinc/badger) und [PebbleDB](https://github.com/cockroachdb/pebble) aktiv eingesetzt. Dies verdeutlicht, dass sich Embedded Databases über die Rolle einer ressourcenschonenden Alternative zu Database Servern hinaus als eigenständig wettbewerbsfähige und bedeutende Option etablieren.

## Fazit

Unter Bedingungen, die eine zentrale Verwaltung großer Datenmengen, komplexe Transaktionen und eine hohe Concurrency erfordern, stellen Database Server nach wie vor die leistungsfähigste Lösung dar. Für einzelne Services in MSA-Umgebungen, IoT-Edge-Devices, schnelles Prototyping sowie Projekte, bei denen Betriebseffizienz im Vordergrund steht, können Embedded Databases jedoch die effizientere und zweckmäßigere Wahl sein. Entscheidend ist letztlich die Auswahl des optimalen Werkzeugs, das den jeweiligen Rahmenbedingungen und Anforderungen am besten entspricht; die Weiterentwicklung von Embedded Databases eröffnet hierbei ein breiteres und vielfältigeres Spektrum an Optionen.