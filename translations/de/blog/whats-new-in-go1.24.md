---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Go 1.24 Release-Überblick: Swiss Table Maps, ML-KEM, os.Root und testing/synctest'
description: 'Technischer Überblick über Go 1.24: integrierte Swiss Table Maps, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root und testing/synctest.'
language: de
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 zeichnet sich als ein bedeutendes Release ab, das eine Reihe von Verbesserungen mit Fokus auf Performance, Sicherheit und Developer Experience einführt. Diese Änderungen zielen darauf ab, Go für die Entwicklung moderner Anwendungen noch leistungsfähiger und effizienter zu gestalten.

## Leistungssteigerung

Eine allgemeine Leistungsverbesserung mit einer Reduzierung des CPU-Overheads um 2 bis 3 % über eine Reihe repräsentativer Benchmarks hinweg. Diese Verbesserungen umfassen eine neue integrierte Map-Implementierung, eine effizientere Speicherallokation für kleine Objekte sowie eine neue runtime-interne Mutex-Implementierung. Die Ergebnisse können je nach Anwendung variieren.

## Post-Quantum Cryptography

Einführung des Pakets `crypto/mlkem`, das ML-KEM-768 und ML-KEM-1024 implementiert. ML-KEM ist ein Post-Quantum Key Exchange-Mechanismus, der früher als Kyber bekannt war und in FIPS 203 spezifiziert ist. Diese Ergänzung bereitet Go auf die Zukunft der kryptografischen Sicherheit vor.

## TLS-Erweiterung

Unterstützung für Encrypted Client Hello (ECH) in TLS. Diese Funktion kann durch das Befüllen des Feldes `Config.EncryptedClientHelloKeys` aktiviert werden und erhöht die Privatsphäre sowie die Sicherheit von TLS-Verbindungen.

## Neue Swiss Table Map

Eine verbesserte Map-Implementierung für höhere Performance. Diese neue Implementierung basiert auf Swiss Tables und kann mit dem Build-Flag `GOEXPERIMENT=noswissmap` deaktiviert werden.

## Sync-Map-Aktualisierung

Verbesserte Performance für Map-Modifikationen in `sync.Map`. Modifikationen an disjunkten Mengen von Schlüsseln führen bei größeren Maps mit wesentlich geringerer Wahrscheinlichkeit zu Contention, und es ist keine Anlaufzeit mehr erforderlich, um Lesezugriffe mit geringer Contention auf die Map zu erreichen. Sollten Probleme auftreten, kann mithilfe von `GOEXPERIMENT=nosynchashtriemap` auf die alte Implementierung zurückgegriffen werden.

## Verbessertes JSON-Marshaling

Eine neue Tag-Option `omitempty` für eine intelligentere Auslassung von Struct-Feldern beim JSON-Marshaling. Beim Marshaling wird ein Struct-Feld mit der Option `omitempty` ausgelassen, sofern sein Wert dem Zero-Value entspricht. Besitzt der Feldtyp eine Methode `IsZero() bool`, wird diese herangezogen, um festzustellen, ob der Wert Null ist.

## Runtime Cleanup

Einführung der Funktion `AddCleanup` als Ersatz für `SetFinalizer` zur verbesserten Ressourcenverwaltung. Im Gegensatz zu `SetFinalizer` reaktiviert sie das Objekt, an das sie gebunden ist, nicht für die Finalisierung, und an ein einzelnes Objekt können mehrere Cleanups gebunden werden. Neuer Code sollte `AddCleanup` gegenüber `SetFinalizer` bevorzugen.

## Tool-Direktiven in go.mod

Verbesserte Nachverfolgung ausführbarer Abhängigkeiten mithilfe von Tool-Direktiven in `go.mod`. Dadurch entfällt der bisherige Workaround, Tools als Blank Imports in eine konventionell als „tools.go“ benannte Datei aufzunehmen.

## Verzeichnisbeschränkter Zugriff

Neuer Typ `os.Root` für kontrollierte Dateisystemoperationen. Der Typ `os.Root` bietet die Möglichkeit, Dateisystemoperationen innerhalb eines spezifischen Verzeichnisses auszuführen, und verhindert den Zugriff außerhalb des angegebenen Pfades.

## Verbesserungen beim Testing

Neues Paket `testing/synctest` zum Testen nebenläufigen Codes. Die Funktion `synctest.Run` startet eine Gruppe von Goroutines in einer isolierten „Bubble“, und die Funktion `synctest.Wait` wartet darauf, dass alle Goroutines in der aktuellen Bubble blockieren. Dieses Paket ist experimentell und muss zur Build-Zeit durch Setzen von `GOEXPERIMENT=synctest` aktiviert werden.

## Build-Cache

Mit `go run` ausgeführte Binärdateien werden nun zur schnelleren Ausführung zwischengespeichert. Dies beschleunigt wiederholte Ausführungen auf Kosten eines größeren Caches.

## Cgo-Performance

Neue Annotationen `#cgo noescape` und `#cgo nocallback` für eine bessere Cgo-Performance. `#cgo noescape cFunctionName` teilt dem Compiler mit, dass der an die C-Funktion übergebene Speicher nicht entweicht. `#cgo nocallback cFunctionName` teilt dem Compiler mit, dass die C-Funktion keine Go-Funktionen zurückruft.

## Weak Pointers

Unterstützung für Weak Pointers, um Speicher sicher zu referenzieren, ohne dessen Freigabe zu verhindern. Weak Pointers sind ein Low-Level-Primitiv, das die Erstellung speichereffizienter Strukturen wie Weak Maps zur Zuordnung von Werten, Kanonisierungs-Maps und verschiedener Arten von Caches ermöglicht.

## Benchmark-Verbesserung

Neue Methode `testing.B.Loop` für schnellere und weniger fehleranfällige Benchmarks. Die Benchmark-Funktion wird exakt einmal pro `-count` ausgeführt, sodass aufwendige Setup- und Cleanup-Schritte nur einmalig stattfinden. Parameter und Ergebnisse von Funktionsaufrufen bleiben am Leben, wodurch verhindert wird, dass der Compiler den Schleifenkörper vollständig wegoptimiert.

Go 1.24 zeichnet sich als ein bedeutendes Release ab, das substanzielle Verbesserungen in verschiedenen Aspekten der Sprache und ihres Ökosystems bietet.

![Überblick über Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)