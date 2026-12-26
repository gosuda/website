---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Das lebendige Bitmap
description: Vom Konzept des Datenbank-Bitmap-Index über die Funktionsweise von Roaring Bitmap bis hin zur Anwendung in der Sprache Go. Eine Untersuchung von Bitmap-Optimierungen für die effiziente Verarbeitung großer Datensätze.
language: de
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## Was ist ein Bitmap?

> Hierbei handelt es sich bei einem Bitmap um eine Art von Index. Sollten Sie diese Seite in der Erwartung eines Themas aus der Computergrafik geöffnet haben, können Sie die Zurück-Schaltfläche betätigen.

### Grundlegendes Konzept

Ein Bitmap ist eine Form der Indexing-Technologie in Datenbanken. Der Wert einer bestimmten Spalte wird als ein Element oder in Form eines Bit-Arrays beziehungsweise eines Vektors dargestellt, wobei jedes Bit angibt, ob ein bestimmter Wert dieser Spalte existiert. In seiner grundlegendsten Form wird daher jeder Row ein Bit-Index zugewiesen und deren Vorhandensein durch 0 und 1 ausgedrückt.

Nehmen wir beispielsweise an, es existiert eine Tabelle mit einer Spalte für das Geschlecht. Angenommen, diese Tabelle umfasst 5 Rows und die Werte der Geschlechtsspalte lauten wie folgt:

1. Männlich
2. Weiblich
3. Männlich
4. Weiblich
5. Divers

In diesem Fall kann der Bitmap-Index für die Geschlechtsspalte wie folgt dargestellt werden:

- Männlich: 10100
- Weiblich: 01010
- Divers: 00001

### Wofür wird es tatsächlich eingesetzt?

Man wird allgemein annehmen, dass der Zweck nicht bloß in der oben genannten Darstellung liegt. Um die sachgemäße Verwendung eines Bitmap-Index zu veranschaulichen, betrachten wir den folgenden Fall.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Nehmen wir an, diese Tabelle enthält 1.000.000 Rows. Nehmen wir ferner an, die folgende Query wird ausgeführt.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Diese Query ermittelt die Rows, bei denen sowohl die Spalte `active` als auch die Spalte `sex` den Wert TRUE aufweisen. Um auf dem schnellsten Wege die Rows zu finden, welche die Bedingung erfüllen, dass beide Spalten TRUE sind, kann die Bit-AND-Operation herangezogen werden.

- Nehmen wir an, für die Spalte `active` liegt ein vorindizierter Bitmap-Index `1100110011...` (ein Array aus 1.000.000 Bits) vor, und
- für die Spalte `sex` liegt ein vorindizierter Bitmap-Index `1010101010...` (ein Array aus 1.000.000 Bits) vor.

Indem eine Bit-AND-Operation auf die beiden Bitmap-Indizes angewendet wird, lassen sich die Rows, bei denen beide Spalten TRUE sind, rasch ermitteln. Da es sich um eine schlichte Bit-Operation handelt, kann das Ergebnis wesentlich schneller erzielt werden als bei anderen Index Scans.

### Trade-offs

Obschon Bitmap-Indizes äußerst effizient sein können, bringen sie gewisse Trade-offs mit sich. Es existieren zwar zahlreiche weitere Nachteile, doch soll an dieser Stelle lediglich einer hervorgehoben werden.

Bitmap-Indizes eignen sich nämlich eher für eine geringe Cardinality (das heißt, wenn die Anzahl möglicher Werte in einer Spalte gering ist). Wird ein Bitmap-Index auf eine Spalte mit hoher Cardinality angewendet, kann das Bitmap ausgesprochen groß werden.

Bei der Verwendung eines Bitmap-Index auf einer Spalte mit hoher Cardinality muss für jeden eindeutigen Wert ein separates Bitmap erstellt werden, was einen erheblichen Speicherplatzbedarf nach sich ziehen kann. Wenn eine Spalte beispielsweise 1.000.000 eindeutige Werte umfasst, müssen 1.000.000 Bitmaps erzeugt werden, was äußerst ineffizient sein kann.

## Unser Lösungsansatz

Als Ersatz für ein herkömmliches Bitmap bei hoher Cardinality kann ein sogenanntes Roaring Bitmap eingesetzt werden. Ein Roaring Bitmap weist diverse Eigenschaften auf, doch seine fundamentalste Philosophie und Charakteristik besteht darin, `abhängig von der Dichte der Daten dynamisch die am besten geeignete Speichermethode zu wählen, um sowohl die Kompressionsrate als auch die Operationsgeschwindigkeit zu maximieren`.

### Grundlegendes Konzept von Roaring Bitmap

#### Zweistufiges Indexing

Um eine einzelne Ganzzahl zu speichern, durchläuft ein Roaring Bitmap zunächst die folgenden zwei Stufen. Obgleich von zweistufigem Indexing die Rede ist, kann man sich dies schlicht als zweidimensionales Array vorstellen.

- Extraktion der oberen 16 Bits: Die oberen 16 Bits der Ganzzahl werden extrahiert und als Index verwendet. Dies dient als Index des äußeren Arrays innerhalb eines zweidimensionalen Arrays der Gesamtlänge 65536. Dieses Array speichert die Adresse des nachfolgend beschriebenen Containers.
- Extraktion der unteren 16 Bits: Die unteren 16 Bits der Ganzzahl werden extrahiert und als Position innerhalb des Containers verwendet.

#### Container

Dieser Container entspricht gemäß der obigen Analogie dem inneren Array des zweidimensionalen Arrays. Im Gegensatz zum Array der oberen 16 Bits variiert die interne Struktur dieses Containers jedoch in Abhängigkeit von der Menge der darin enthaltenen Daten. Ein Roaring Bitmap unterstützt die folgenden 3 Container:

- Array Container: Dieser Container wird verwendet, wenn nur wenige Daten darin gespeichert sind. Konkret kommt er bei der Speicherung von höchstens 4096 Elementen zum Einsatz. Dieser Container ist einfach als sortiertes Array aus Ganzzahlen implementiert. Elemente können mittels Binary Search aufgefunden werden.
- Bitmap Container: Dieser Container wird verwendet, wenn viele Daten darin gespeichert sind. Konkret kommt er bei der Speicherung von mehr als 4096 Elementen zum Einsatz. Dieser Container ist als Bitmap von 65536 Bits (8192 Bytes) implementiert. Jedes Bit gibt an, ob die Ganzzahl an der entsprechenden Position existiert.
- Run Container: Dieser Container wird verwendet, wenn zusammenhängende Ganzzahlbereiche gespeichert werden. Er ist beispielsweise effizient für die Speicherung aufeinanderfolgender Ganzzahlen wie 1, 2, 3, 4, 5. Dieser Container ist als Liste von (Startwert, Länge)-Paaren implementiert. Was geschieht, wenn alle Werte vorhanden sind? Da dies bedeutet, dass sämtliche Werte von Anfang bis Ende vorliegen, genügt die Speicherung eines einzigen Paares (0, 65536).

Diese Vorgehensweise ermöglicht es dem Roaring Bitmap, den Speicher äußerst effizient zu nutzen und für verschiedene Datendichten eine optimale Leistung bereitzustellen.

### Funktionen von Roaring Bitmap

#### Grundlegende Funktionen

Ein Roaring Bitmap stellt die folgenden grundlegenden Funktionen bereit:

- Einfügen: Fügt dem Bitmap eine neue Ganzzahl hinzu. In diesem Zuge kann der geeignete Container ausgewählt oder bei Bedarf konvertiert werden.
- Löschen: Entfernt eine bestehende Ganzzahl aus dem Bitmap. Auch hierbei erfolgt eine dem Zustand des Containers entsprechende Verarbeitung.
- Suche: Überprüft, ob eine bestimmte Ganzzahl im Bitmap existiert. Dieser Vorgang wird äußerst schnell ausgeführt.

#### Mengenoperationen

Ein Roaring Bitmap unterstützt zudem die folgenden Mengenoperationen:

- Vereinigung (Union): Erstellt ein neues Bitmap, das sämtliche Elemente beider Bitmaps enthält.
- Schnittmenge (Intersection): Erstellt ein neues Bitmap, das ausschließlich jene Elemente enthält, die in beiden Bitmaps vorkommen.
- Symmetrische Differenz (Symmetric Difference): Erstellt ein neues Bitmap, das jene Elemente enthält, die nur in genau einem der beiden Bitmaps vorkommen.

Diese Operationen werden in Abhängigkeit vom Container-Typ des Bitmaps optimiert und äußerst schnell ausgeführt.

### In der Sprache Go

In der Sprache Go lässt sich ein Roaring Bitmap mithilfe des Pakets `github.com/RoaringBitmap/roaring` mühelos nutzen. Dieses Paket bietet sämtliche Funktionen von Roaring Bitmap und ist auf die Eigenheiten der Sprache Go hin optimiert.

#### Installation

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Anwendungsbeispiel

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Initialisierung mit 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Initialisierung mit 2, 4, 6, 8, 12

	b1.Add(5)  // 5 hinzufügen
	b2.Add(10) // 10 hinzufügen

	b2.Remove(12) // 12 entfernen

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Da die Bitmap-Operation das Original verändert, wird eine Kopie erstellt und verwendet
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

Zu den wesentlichen Funktionen, die im obigen Beispielcode nicht vorkommen, gehören:

- `Contains(x uint32) bool`: Überprüft, ob ein bestimmter Wert im Bitmap vorhanden ist
- `GetCardinality() uint64`: Gibt die Anzahl der im Bitmap enthaltenen Elemente zurück
- `Rank(x uint32) uint64`: Gibt die Anzahl der Elemente kleiner oder gleich einem bestimmten Wert zurück
- `ToBytes() ([]byte, error)`: Serialisiert das Bitmap in ein Byte-Slice
- `FromBytes(data []byte) error`: Stellt ein Bitmap aus einem Byte-Slice wieder her
- `Clone() *Bitmap`: Erstellt eine Kopie des Bitmaps
- `Clear()`: Setzt das Bitmap zurück
- `NextValue(x uint32) int64`: Gibt das nächste Element zurück, das größer oder gleich x ist
- `PreviousValue(x uint32) int64`: Kleiner als oder x
- `Maximum() uint32`: Gibt das größte Element im Bitmap zurück
- `Minimum() uint32`: Gibt das kleinste Element im Bitmap zurück

Diese Funktionen stehen zur Verfügung. Weitere Einzelheiten entnehmen Sie bitte der [offiziellen Dokumentation](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

Es sei zudem angemerkt, dass das roaring-Paket intern ein Paket umfasst, das neben uint32 auch uint64 unterstützt. Da es eine nahezu identische Schnittstelle bereitstellt, kann es unmittelbar ausgetauscht und verwendet werden.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Initialisierung mit 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Initialisierung mit 2, 4, 6, 8, 12

	b1.Add(5)  // 5 hinzufügen
	b2.Add(10) // 10 hinzufügen

	b2.Remove(12) // 12 entfernen

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Da die Bitmap-Operation das Original verändert, wird eine Kopie erstellt und verwendet
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Abschließende Bemerkungen

Ein Roaring Bitmap ist ein leistungsfähiges Werkzeug zur effizienten Speicherung und Manipulation von Ganzzahlmengen hoher Cardinality. Durch die Verwendung des Pakets `github.com/RoaringBitmap/roaring` in der Sprache Go lassen sich sämtliche Funktionen von Roaring Bitmap unkompliziert nutzen. Dieses Paket maximiert durch vielfältige Container-Typen und optimierte Operationen sowohl den Speicherverbrauch als auch die Leistung. In diversen Bereichen wie dem Datenbank-Indexing, der Log-Analyse und der statistischen Berechnung kann Roaring Bitmap eingesetzt werden, um eine effiziente Datenverarbeitung zu realisieren.

Ein Roaring Bitmap entfaltet insbesondere bei großen Datensätzen eine hohe Leistung und findet in verschiedensten Anwendungen nützliche Verwendung. In Verbindung mit der prägnanten und effizienten Syntax der Sprache Go bietet Roaring Bitmap den Entwicklern ein mächtiges Instrument. Es ist zu erwarten, dass mit der fortschreitenden Entwicklung von Roaring Bitmap künftig noch weitere Funktionen und Optimierungen realisiert werden.

> Warum ich mich überhaupt damit befasst habe? Für das tag-spezifische Indexing und schnelle Union-Operationen in einer Time-Series-Datenbank.
