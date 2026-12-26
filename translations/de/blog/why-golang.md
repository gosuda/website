---
id: 9c37eb84639db83d3a69282adfcbbc84
author: Rabbit Princess
title: Fünf Entwurfsmerkmale der Programmiersprache Go aus der Perspektive des System- und Backend-Engineerings
description: Eine Zusammenfassung der Designphilosophie von Go mit Schwerpunkt auf schneller nativer Kompilierung und Laufzeitleistung, der ohne Frameworks auskommenden Standardbibliothek (net/http, database/sql), dem M:N-Goroutine-Scheduler sowie der Garantie der Abwärtskompatibilität.
language: de
date: 2025-07-17T03:02:30.365542012Z
path: /blog/posts/why-the-go-language-zdb70b280
category: language
---

## Einleitung

Eine Programmiersprache ist ein Werkzeug zur Erstellung von Produkten. Die bloße Wahl einer bestimmten Sprache bestimmt nicht die Kompetenz eines Entwicklers. Welche Sprache man jedoch wählt und wie man sie einsetzt, kann die Denkweise und die Entwicklungsrichtung eines Entwicklers unmittelbar beeinflussen. Insbesondere der Blick über die aktuell genutzte Sprache hinaus und der Vergleich mit anderen Sprachen tragen maßgeblich dazu bei, den technischen Horizont zu erweitern und ein Gespür für das Wesentliche zu entwickeln. In diesem Beitrag soll in fünf Aspekten dargelegt werden, warum ich mich für Go entschieden habe und in welcher Hinsicht es die fachliche Weiterentwicklung eines Entwicklers fördert.

## 1. Go bringt Leistung und Produktivität in Einklang.

Auf der Welt existiert eine Vielzahl von Programmiersprachen, und jede weist je nach ihren Eigenschaften spezifische Vor- und Nachteile auf.

- C bietet herausragende Leistung und Low-Level-Kontrolle, doch muss die Speicherverwaltung manuell durch den Entwickler erfolgen, und das Fehlen von High-Level-Funktionen führt zu geringer Produktivität sowie erschwerter Wartbarkeit.
- C++ und Rust unterstützen vielfältige fortgeschrittene Funktionen wie Objektorientierung, Templates und Metaprogrammierung, weisen jedoch eine komplexe Syntax sowie eine steile Lernkurve auf und eignen sich aufgrund langsamer Kompilierungsgeschwindigkeiten nicht für iterative Deployments.
- Java und C# bieten Plattformunabhängigkeit und Stabilität und werden daher verbreitet für groß angelegte Dienste eingesetzt; allerdings laufen sie auf ressourcenintensiven virtuellen Maschinen, was Deployment und Laufzeitumgebung verkompliziert und hohe Ressourcenanforderungen stellt.
- Python und Javascript eignen sich dank ihrer prägnanten Syntax und ihres umfangreichen Ökosystems für eine rasche Entwicklung, zeigen jedoch eine geringere Laufzeitleistung und eine niedrigere Zuverlässigkeit des Ökosystems, wodurch in großen Systemen strukturelle Grenzen sichtbar werden.

Demgegenüber zeichnet sich Golang durch eine ausgewogene Balance zwischen Leistung und Produktivität aus. Da Go wie C eine kompilierte Sprache ist, gewährleistet es eine hohe Laufzeitleistung und bietet zugleich durch schnelle Kompilierungszeiten eine Deployment-Flexibilität auf dem Niveau interpretierter Sprachen. Mit anderen Worten: Go ist eine ausgewogene Sprache ohne ausgeprägte Schwächen, die in den meisten Umgebungen zuverlässig eingesetzt werden kann.

## 2. Go verhindert Cargo Cult Programming.

> Während des Zweiten Weltkriegs errichteten die Alliierten auf einer Pazifikinsel einen Luftwaffenstützpunkt zur Unterstützung der Kriegsführung. Der Zustrom großer Mengen an Versorgungsgütern und militärischer Ausrüstung veränderte das Leben der Soldaten und der einheimischen Bevölkerung grundlegend. Die Bewohner sahen zum ersten Mal, wie Flugzeuge industriell gefertigte Kleidung, Konserven und andere Güter brachten. Nach Kriegsende wurde der Stützpunkt aufgegeben, und keine Fracht traf mehr ein. Um die Soldaten nachzuahmen, kleideten sich die Inselbewohner wie Fluglotsen, Soldaten und Seeleute, legten eine landebahnähnliche Fläche an und gaben Flugzeugen mit Stöcken Landesignale. Sie setzten ihre Aufmärsche fort, in der Hoffnung, dass Flugzeuge Fracht per Fallschirm abwerfen würden. Doch die Flugzeuge, auf die sie warteten, kehrten nie zurück.

Cargo Cult Programming bezeichnet eine Entwicklungsgewohnheit, bei der lediglich die äußere Form nachgeahmt wird, ohne die zugrunde liegenden Prinzipien von Code oder Technologie zu verstehen. Unter modernen Entwicklern, insbesondere im Bereich der Webentwicklung, ist diese Gewohnheit des unreflektierten Nachahmens weit verbreitet. Dank Frameworks wie React, Next, Spring und Django ist es zwar möglich geworden, ohne Kenntnis der internen Strukturen zu entwickeln, doch führt dies häufig dazu, dass selbst bei einem geringfügigen Error keine angemessene Reaktion erfolgt. Hinzu kommen neuerdings AI-gestützte Code-Generierungstools, wodurch eine Arbeitsweise weiter um sich greift, bei der Ergebnisse bloß kopiert und eingefügt werden, anstatt Code eigenständig zu verfassen oder dessen Prinzipien zu durchdringen.

Go wirkt diesem Problem bereits auf der Ebene seiner Sprachphilosophie grundlegend entgegen. Go ist nicht um Frameworks herum entworfen, sondern stellt die Standardbibliothek in den Mittelpunkt. Entwickler können allein mit den Basisbibliotheken wie net/http und database/sql Webserver auf Produktionsniveau errichten und entwickeln dadurch auf natürliche Weise ein fundiertes Verständnis und eine Intuition für Low-Level-Strukturen wie Netzwerke, Datenbanken und I/O. Diese Struktur, die es erlaubt, ohne Abhängigkeit von Frameworks solide Grundlagen aufzubauen, bildet das Fundament dafür, dass Entwickler das Wesentliche der Technologie nicht aus den Augen verlieren und sich kontinuierlich weiterentwickeln.

## 3. Go bietet ein leistungsstarkes Concurrency-Modell.

Moderne CPUs entwickeln sich nicht primär durch die Erhöhung der Taktfrequenz eines einzelnen Kerns weiter, sondern durch die parallele Nutzung mehrerer Kerne zur Leistungssteigerung. Folglich ist Concurrency, also die Fähigkeit eines Programms, mehrere Aufgaben gleichzeitig zu verarbeiten, unverzichtbar geworden, und die Bedeutung von Sprachen, die deren effiziente Konzeption und Implementierung ermöglichen, nimmt stetig zu.
Go ist für diese Umgebung optimiert. Eine goroutine ist ein von Go bereitgestellter leichtgewichtiger Thread, der mit einem Stack von wenigen KB erzeugt werden kann und selbst bei gleichzeitiger Ausführung von Tausenden Instanzen kaum Systemressourcen beansprucht. Die Go-Runtime verteilt mithilfe ihres eigenen M:N-Schedulers zahlreiche goroutines effizient auf OS-Threads, wobei dieser Prozess ohne manuelles Eingreifen des Entwicklers automatisch optimiert wird. Dadurch können Entwickler ohne komplexe Synchronisationslogik oder benutzerdefiniertes Scheduling sichere und konsistente Concurrency-Logik entwerfen.

Darüber hinaus unterstützt Go aktiv moderne Concurrency-Entwürfe unter Verwendung von Synchronisationswerkzeugen wie mutex und waitGroup sowie von channel und context. Dank dieser Architektur erwerben Entwickler, ohne sich in komplexer Theorie zu verlieren, auf natürliche Weise ein praktisches Gespür für Concurrency und Parallelismus und erreichen ein hohes Niveau an Abstraktions- und Entwurfskompetenz, das sich von Grund auf anwenden lässt.

## 4. Go wurde maßgeblich von herausragenden Entwicklern geschaffen.

Go entstand unter der Leitung von Google sowie den legendären Entwicklern Robert Griesemer, Rob Pike und Ken Thompson. Insbesondere sie, als Schöpfer von Unix und der Sprache C sowie als führende Persönlichkeiten in den Bereichen Compilerbau und Systemsoftware, verbürgen aus sich heraus die technische Glaubwürdigkeit von Go.
Durch die Einbeziehung der praktischen Erfahrung und des Know-hows zahlreicher Google-Ingenieure im Betrieb groß angelegter Dienste verfolgte Go von Beginn an eine praxisorientierte Problemlösung und entwickelte sich mit einer konsistenten Philosophie und Ausrichtung weiter.

Andere Sprachen sorgen häufig durch Kompatibilitätsbrüche, Entwurfsänderungen, instabile Lizenzen und nicht standardisierte Ökosysteme für Verwirrung in der Community und bei den Nutzern. So spaltete beispielsweise der Kompatibilitätsbruch zwischen Python 2 und 3 das Ökosystem über Jahre hinweg; bei Java nahm nach der Übernahme durch Oracle infolge einer instabilen Lizenzpolitik die Zurückhaltung von Unternehmen bei der Einführung zu. Zudem koexistieren bei Node.js weiterhin CJS und ESM, sodass kein einheitliches Modulsystem bereitgestellt wird.

Im Gegensatz dazu stellt Go Konsistenz und Stabilität an oberste Stelle.
Das Go-Team wahrt die Abwärtskompatibilität strikt und verfolgt auch bei der Einführung neuer Funktionen einen schrittweisen Integrationsansatz, um Konflikte mit bestehendem Code zu vermeiden. Die Syntax verzichtet zudem auf unnötige Schlüsselwörter und begrenzt übermäßige Abstraktionen, um zu verhindern, dass die Sprache selbst unnötig komplex wird.
Darüber hinaus sorgt die einheitliche offizielle Toolchain, bestehend aus go fmt, go mod, go build und go test, dafür, dass sämtliche Go-Projekte über dieselbe Entwicklungsumgebung und Struktur verfügen, während die leistungsstarke und praxisnahe Standardbibliothek die meisten für die reale Entwicklung benötigten Funktionen wie Webserver, Dateiverarbeitung und Datenbankanbindung ohne zusätzliche Frameworks zuverlässig abdeckt.

## 5. Der Gopher ist niedlich.

![Gopher1](/assets/images/why-golang/gopher1.png)

![Gopher2](/assets/images/why-golang/gopher2.png)

![Gopher3](/assets/images/why-golang/gopher3.webp)