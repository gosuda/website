---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: Die Muße einer Tasse grünen Tees, die die Go Runtime Ihnen nehmen wird, GreenTea GC
description: Der neue GreenTea GC von Go steigert auf Basis von Memory Spans die GC-Effizienz für kleine Objekte und verbessert damit die Leistung. Im Folgenden werden die Probleme der bisherigen GC sowie die Vorteile des GreenTea GC erläutert.
language: de
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Warum erscheint erneut ein neuer GC?

### Warum die bisherige GC?

Die aktuelle GC von Go lässt sich durch folgende Merkmale beschreiben:

- concurrent tri-color mark and sweep
  - Es werden insgesamt drei Farben (Weiß, Grau, Schwarz) verwendet, um den Zustand von Objekten zu verfolgen.
    - Weiß: Noch nicht besuchte Objekte
    - Grau: Besuchte Objekte, deren Kindobjekte noch nicht vollständig besucht wurden
    - Schwarz: Objekte, deren sämtliche Kindobjekte besucht wurden
    - Nach Abschluss der Traversierung werden sämtliche weißen Objekte eingesammelt.
  - Durch den Einsatz einer Write Barrier wird während des GC-Laufs neu allokierter Speicher geschützt.
    - Die Zeit zum Ein- und Ausschalten der Write Barrier macht einen wesentlichen Teil des allgemein als Stop-The-World (im Folgenden STW) bezeichneten Vorgangs aus.
  - Dieser Prozess wird nebenläufig (concurrent) ausgeführt.
- No Compaction
  - Die GC von Go führt keine Compaction durch.
  - Dadurch kann es zu Speicherfragmentierung kommen.
    - Für Objekte bis 32kb wird die Fragmentierung jedoch durch die Nutzung des per-P Cache des Memory Allocators der Programmiersprache Go minimiert.
- Non-Generational
  - Die GC von Go verwaltet Objekte nicht nach Generationen.
  - Alle Objekte gehören derselben Generation an.
- Escape Analysis
  - Go bestimmt mittels Escape Analysis, ob ein Objekt auf dem Heap oder auf dem Stack allokiert wird.
  - Vereinfacht lässt sich sagen, dass bei der Verwendung von Dangling Pointers oder Interfaces eine Allokation auf dem Heap erfolgt.

### Das Wesentliche

Das Wesentliche besteht darin, dass die GC von Go ausgehend von den Roots sämtliche Objekte traversiert und ein tri-color marking durchführt. In einem Satz zusammengefasst lässt sich dieser Prozess als `nebenläufiger Graph-Traversierungsalgorithmus in topologischer Sortierung` bezeichnen. Allerdings besteht eine hohe Wahrscheinlichkeit, dass sich die einzelnen Objekte in unterschiedlichen Speicherbereichen befinden. Anschaulich dargestellt:

1. Nehmen wir an, es existieren zwei Speicherbereiche, die etwa 32MB voneinander entfernt liegen.
2. In diesen beiden Speicherbereichen sind insgesamt 5 Objekte allokiert.
   1. Die Objekte A, B und C befinden sich in Bereich 1.
   2. Die Objekte D und E befinden sich in Bereich 2.
3. Die Referenzierungsreihenfolge der Objekte lautet `A -> D -> B -> E -> C`.
4. Sobald der GC startet, besucht er zunächst A, anschließend D, dann B, dann E und schließlich C.
5. Da sich A und D in unterschiedlichen Speicherbereichen befinden, muss beim Übergang von A zu D ein Wechsel des Speicherbereichs erfolgen.
6. Bei diesem Vorgang fallen sogenannte Memory-Jump-Kosten an, etwa durch den Wechsel des Speicherbereichs und das Laden neuer Cache Lines. Ein beträchtlicher Teil der von der Anwendung genutzten CPU-Zeit kann für solche GC-Arbeiten beansprucht werden.
7. Diese Kosten entstehen kontinuierlich während der gesamten Laufzeit des GC.

### Worin besteht also das Problem?

Dieses Verhalten der GC erweist sich insbesondere in den folgenden Szenarien als äußerst nachteilig:

- Bei hoher Core-Anzahl und großem Arbeitsspeicher
  - Die GC von Go arbeitet standardmäßig nebenläufig.
  - Sind jedoch der Speicherbereich groß und die Objekte weit verstreut, traversieren mehrere Cores gleichzeitig Objekte in unterschiedlichen Speicherbereichen.
  - Wenn der Bus zwischen CPU und Arbeitsspeicher dabei nicht ausreichend dimensioniert ist, kann die Speicherbandbreite zum Engpass werden.
  - Zudem führt die physische Entfernung dazu, dass jeder einzelne Traversierungsschritt mit einer vergleichsweise hohen Latenz behaftet ist.
- Bei einer großen Anzahl kleiner Objekte
  - Wenn in Go Bäume oder Graphen mit großer Tiefe oder vielen Kindknoten betrieben werden, muss der GC all diese Objekte traversieren.
  - Sind die Objekte dabei über verschiedene Speicherbereiche verteilt, tritt aufgrund des ersten genannten Grundes eine Verzögerung auf.
  - Darüber hinaus bindet die Traversierung einer großen Anzahl kleiner Objekte während des GC-Laufs einen erheblichen Anteil der Kapazität der CPU-Cores.

Zur Lösung dieser Probleme hat das Golang-Team den GreenTea GC vorgestellt.

## Ihnen bleibt keine Zeit mehr für eine weitere Tasse grünen Tee

### Was Ihnen den grünen Tee nimmt

Als Bereich, in dem sich die schnellste Lösung für die bestehende GC anwenden lässt, scheint die Memory Locality betrachtet worden zu sein. Das bedeutet, Objekte nahe beieinander zu platzieren, um Memory Jumps zu minimieren. Da sich jedoch die Programmiermuster der Entwickler nicht erzwingen lassen und die Objektallokation je nach Workflow unvorhersehbar ist, lässt sich dies nicht direkt steuern.

Daher hat sich das Golang-Team für den Ansatz des **Memory Span** entschieden.

### Was ist ein Memory Span?

Ein Memory Span ist ein vergleichsweise großer allokierter Speicherbereich, in dem kleine Objekte abgelegt werden. Der als GreenTea GC bezeichnete neue GC führt die Garbage Collection direkt auf diesen Memory Spans durch. Die Detailabläufe entsprechen nahezu vollständig dem bestehenden Tri-Color Mark and Sweep.

### Funktionsweise des GreenTea GC

Zunächst allokiert der GreenTea GC einen Memory Span. Die Größe beträgt, wie bereits angedeutet, beachtliche 8KiB. Darin können Objekte mit einer maximalen Größe von 512 bytes allokiert werden. Diese Größe entspricht in etwa der typischen Größe von Baum- oder Graphknoten beziehungsweise gewöhnlichen Structs, die auf den Heap escapen. Immer wenn ein Objekt mit höchstens 512 bytes auf den Heap escapet, wird es in diesem Memory Span abgelegt; sobald der Memory Span vollständig gefüllt ist, wird ein neuer Memory Span allokiert.

Tritt nun ein GC-Zyklus ein, reiht der GreenTea GC diese Memory Spans in eine Queue ein und prüft sie sequenziell. In diesem Prozess verwendet der GreenTea GC ein Scheduling, das dem bestehenden GMP-Modell weitgehend ähnelt. Mechanismen wie Work Stealing sind ebenfalls implementiert. Ein Worker, der einen Memory Span aus der Queue entnimmt, überprüft die darin enthaltenen Objekte. Hierbei kommt dasselbe Tri-Color-Mark-and-Sweep-Verfahren zum Einsatz.

### Welche Vorteile bietet dies?

Der wesentliche Unterschied zur bisherigen GC lässt sich in diesem Prozess auf einen einzigen Punkt reduzieren: Die Verarbeitungseinheit, auf der der GC jeweils operiert, hat sich vom einzelnen **Objekt** zum **Memory Span** verschoben. Daraus ergeben sich folgende Vorteile:

- Memory Locality: Da die Objekte gebündelt in einem Memory Span liegen, werden Memory Jumps beim Traversieren minimiert. Der CPU Cache kann somit optimal ausgenutzt werden.
- Steigerung der GC-Leistung: Durch die GC-Ausführung auf Ebene von Memory Spans arbeitet der GC in Multi-Core-Umgebungen deutlich effizienter.
- Optimierung der Speicherallokation: Da Memory Spans mit fester Größe allokiert werden, sinkt der Allokations-Overhead für kleine Objekte und die Wahrscheinlichkeit von Fragmentierung verringert sich. Dies erhöht die Effizienz der Speicherfreigabe.

Kurz gesagt bedeutet dies, dass wir Objekte bis 512 bytes künftig häufiger und mit geringerem Aufwand allokieren können.

Allerdings gibt es auch hier besonders günstige Einsatzbereiche:

- Baum- und Graphstrukturen: Szenarien mit hohem Fan-out und geringer Änderungshäufigkeit
  - B+ Tree, Trie, AST (Abstract Syntax Tree)
  - Cache-freundliche Datenstrukturen
- Batch-Verarbeitung: Workflows mit massenhafter Allokation kleiner Datenstrukturen
  - Eine Vielzahl kleiner Objekte, die beim JSON Parsing entstehen
  - DAO-Objekte aus Datenbank-Resultsets

In diesen Fällen kann der GreenTea GC eine höhere Leistung als die bisherige GC erzielen. Dies gilt jedoch nicht uneingeschränkt für sämtliche Szenarien; insbesondere wenn Objekte weiterhin über unterschiedliche Speicherbereiche verstreut sind, ist nach wie vor kaum mit einer drastischen Leistungssteigerung zu rechnen.

## Fazit

Das Golang-Team scheint die GC langfristig kontinuierlich weiterentwickeln zu wollen. Der vorliegende GreenTea GC kann als geringfügige Änderung in einem spezifischen Teilbereich betrachtet werden und ersetzt die bestehende GC nicht. Dennoch stellt der GreenTea GC ein aufschlussreiches Beispiel dar, das Einblick in die aktuellen oder erwarteten Herausforderungen des Golang-Teams gewährt. Obgleich es sich um ein unerwartet komplexes Problem handelt, ist der Ansatz bemerkenswert, dieses durch das Hinzufügen eines vergleichsweise einfachen Konzepts zu adressieren. Aus persönlicher Sicht handelt es sich um einen äußerst interessanten Fall.

Der GreenTea GC ist ein experimentelles Feature, das ab Go 1.25 eingeführt wird. Er lässt sich über die Umgebungsvariable `GOEXPERIMENT=greenteagc` aktivieren. Da sich diese Funktion noch im experimentellen Stadium befindet, sind vor dem Einsatz in einer Produktionsumgebung umfassende Tests erforderlich.

## Referenzen

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
