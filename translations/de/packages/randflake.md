---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Verteilte 64-Bit-Unique-ID-Generierung mit Sparx64 Block Cipher'
description: Verteilter 64-Bit-Unique-ID-Generator, der einen 30-Bit-Timestamp, eine 17-Bit-Node-ID, einen 17-Bit-Local-Counter und den Sparx64-ARX-Block-Cipher für nicht erratbare IDs kombiniert.
language: de
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Betrachten wir eine Situation, in der eindeutige 64-Bit-Zufallszahlen generiert werden müssen und externe Parteien nicht in der Lage sein sollen, die nächste oder vorherige Zahl vorherzusagen.

Hierbei kann ein 8-Byte-Zufallswert generiert, überprüft werden, ob er bereits in der Datenbank existiert, und anschließend gespeichert werden, sofern er eindeutig ist.

Diese Methode weist jedoch mehrere Nachteile auf. Um die Eindeutigkeit zu gewährleisten, muss jede generierte Zahl in einer Datenbank gespeichert werden. Die Anforderung von mindestens einem Round Trip zur Datenbank verursacht Latenzprobleme, insbesondere in einer verteilten Umgebung, in der Scalability entscheidend ist.

Zur Lösung dieser Probleme stellen wir Randflake ID vor: einen verteilten, gleichförmigen, unvorhersehbaren und eindeutigen Random-ID-Generator.

## Wie funktioniert Randflake ID?

Randflake ID ist inspiriert von Snowflake ID, dem weit verbreiteten k-sorted-ID-Generierungsmechanismus, der von X (ehemals Twitter) entwickelt wurde.

Snowflake ID verwendet den aktuellen Timestamp, eine Node-ID und einen Local Counter, um einen Identifier zu generieren.

Wir haben diesen Ansatz für die Generierung zufälliger, eindeutiger IDs weiter ausgebaut und ein neues Secret-Key-Element hinzugefügt.

Die zentrale Idee besteht darin, dem bestehenden Unique-ID-Generator eine Block-Cipher-Schicht hinzuzufügen, um die Vorhersagbarkeit der Beziehung zwischen den Zahlen praktisch unmöglich zu machen.

Ein Block Cipher ist eine grundlegende kryptografische Funktion, die einen Plaintext-Block fester Länge in einen Ciphertext-Block gleicher Länge transformiert. Diese Transformation wird durch einen kryptografischen Key gesteuert. Das kennzeichnende Merkmal eines Block Cipher ist seine Umkehrbarkeit: Er muss eine eineindeutige (bijective) Funktion sein, die sicherstellt, dass jede eindeutige Eingabe einer eindeutigen Ausgabe entspricht und umgekehrt. Diese Eigenschaft ist entscheidend für die Decryption, da sie es ermöglicht, den ursprünglichen Plaintext bei Anwendung des korrekten Key aus dem Ciphertext wiederherzustellen.

Durch den Einsatz eines Block Cipher als eineindeutige Funktion lässt sich garantieren, dass jede eindeutige Eingabe innerhalb des definierten Bereichs eine entsprechende eindeutige Ausgabe erzeugt.

## Struktur und Designüberlegungen

Aufbauend auf diesen grundlegenden Konzepten wollen wir untersuchen, wie Randflake ID diese Ideen in der Praxis umsetzt.

Die Struktur von Randflake ID umfasst einen 30-Bit-Unix-Timestamp mit Sekundengenauigkeit, einen 17-Bit-Node-Identifier, einen 17-Bit-Local-Counter sowie einen 64-Bit-Block-Cipher auf Basis des sparx64-Algorithmus.

Nachfolgend einige Designentscheidungen:

- Einige VM-Instanzen in Google Cloud Platform können die Clock mit einer Genauigkeit von 0,2 ms synchronisieren; dieses Maß an Präzision ist jedoch im öffentlichen Internet oder bei anderen Cloud-Providern nicht verfügbar.

- Wir haben eine Sekundengenauigkeit gewählt, da sich die Clock zwischen Nodes effektiv nur im Bereich einiger Millisekunden synchronisieren lässt.

- Ein 17-Bit-Node-Identifier ermöglicht 131072 individuelle Generatoren zur selben Zeit, die pro Process, pro Core oder pro Thread zugewiesen werden können.

- In Systemen mit hohem Throughput kann ein 17-Bit-Local-Counter unzureichend sein. Um dem Throughput gerecht zu werden, können mehrere Generatoren, jeweils mit einer eigenen Node-ID, für den Betrieb in einem einzigen Process oder Thread zugewiesen werden.

- Wir haben sparx64 als 64-Bit-Block-Cipher übernommen, einen modernen, leichtgewichtigen ARX-basierten Block Cipher.

- Randflake IDs bieten interne Nachverfolgbarkeit, indem sie ihre ursprüngliche Node-ID und ihren Timestamp ausschließlich jenen offenbaren, die den Secret Key besitzen.

- Der theoretisch maximale Throughput beträgt 17.179.869.184 ID/s, was für die meisten Anwendungen im globalen Maßstab ausreichend ist.

## Pseudocode der Randflake-ID-Generierung

Um den Prozess der Randflake-ID-Generierung weiter zu veranschaulichen, stellt der folgende Python-Pseudocode eine vereinfachte Implementierung dar:

```python
import time
import struct
from .sparx64 import Sparx64

# Konstanten
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Sonntag, 27. Oktober 2024, 03:33:20 UTC

# Bitzuweisung
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 Bits für den Timestamp (Lebensdauer von 34 Jahren)
RANDFLAKE_NODE_BITS = 17  # 17 Bits für die Node-ID (max. 131072 Nodes)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 Bits für die Sequence (max. 131072 Sequences)

# Abgeleitete Konstanten
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

Eine produktionsreife Implementierung von Randflake mit einem Node-ID-Lease-Mechanismus ist auf [GitHub](https://github.com/gosuda/randflake) verfügbar.

## Weitere Überlegungen

In diesem Abschnitt erörtern wir einige zusätzliche Überlegungen zur Implementierung von Randflake ID.

### Node-ID-Koordination

Wir schlagen eine Lease-basierte Node-ID-Koordination vor.

Bei diesem Ansatz weist ein zentraler Coordination Service jedem Generator eine eindeutige Node-ID zu.

Diese Node-ID wird während der Dauer des Lease nicht neu vergeben, um Eindeutigkeit zu gewährleisten, wodurch die Notwendigkeit häufiger Kommunikation mit dem Coordination Service reduziert wird.

Der Generator, der den Lease hält, kann beim Coordination Service eine Verlängerung des Lease anfordern, sofern die Verlängerungsbedingung erfüllt ist.

Die Verlängerungsbedingung bezeichnet eine Reihe von Kriterien, die erfüllt sein müssen, damit der Lease verlängert wird, wie etwa dass der Generator weiterhin aktiv ist und die Node-ID benötigt.

Der Leaseholder ist der aktuelle Inhaber des Node-ID-Bereichs.

Der Lease gilt als aktiv und nicht abgelaufen, solange er sich innerhalb seines gültigen Zeitraums befindet.

Auf diese Weise lassen sich die Round Trips auf einen pro Lease-Verlängerungszeitraum reduzieren, wodurch die Latenz minimiert und die Effizienz in verteilten Systemen verbessert wird.

### Maßnahmen gegen fehlerhafte Clocks

Der Lease Service muss bei der Zuweisung eines Lease die Timestamp-Konsistenz überprüfen. Die zugewiesene Lease-Startzeit muss größer oder gleich der letzten Lease-Startzeit sein.

Der Generator sollte die Anfrage ablehnen, wenn der aktuelle Timestamp kleiner als die Lease-Startzeit oder größer als die Lease-Endzeit ist.

Dieses Verfahren ist wichtig, um die Eindeutigkeit der generierten IDs zu schützen, wenn die Clock rückwärts springt. Springt beispielsweise eine Clock rückwärts, könnte ein neuer Lease mit einer Startzeit zugewiesen werden, die vor einem zuvor zugewiesenen Lease liegt, was potenziell zur Generierung doppelter IDs führen kann. Durch das Ablehnen von Anfragen mit Timestamps innerhalb eines bestehenden Lease-Zeitraums verhindern wir dieses Szenario und wahren die Eindeutigkeit der IDs.

### Gleichförmigkeit der ID-Verteilung

![Histogramm der ID-Verteilung](/assets/images/randflake/histogram.png)

Anhand des obigen Histogramms lässt sich erkennen, dass die Verteilung der generierten Randflake IDs sehr gleichförmig ist. Dies legt nahe, dass die ID-Verteilung direkt als Sharding Key verwendet werden kann.

## Fazit

In diesem Artikel haben wir Randflake vorgestellt, einen neuartigen ID-Generierungsalgorithmus, der die Vorteile von Snowflake und Sparx64 vereint.

Wir hoffen, dass dieser Artikel Ihnen ein umfassendes Verständnis von Randflake und dessen Implementierung vermittelt hat.

Den vollständigen Source Code für Randflake finden Sie auf [GitHub](https://github.com/gosuda/randflake).

Sollten Sie Fragen oder Anregungen haben, zögern Sie bitte nicht, uns zu kontaktieren. Zudem suchen wir Contributors, die dazu beitragen, Randflake zu verbessern und in weiteren Programmiersprachen zu implementieren.

Wir planen, einen produktionsreifen Coordination Service für Randflake und Snowflake zu veröffentlichen, der als Open Source auf GitHub bereitgestellt wird. Halten Sie sich für weitere Aktualisierungen auf dem Laufenden!
