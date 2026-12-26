---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Zero-Allocation, Order-Preserving Byte-Key Encoding für Go'
description: Zero-Allocation Go-Bibliothek, die Composite Tuples in memcmp-geordnete Byte Keys mit unabhängiger ASC/DESC-Sortierung, NULL-Platzierungs-Tags und Prefix-Scan-Grenzen kodiert.
language: de
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Bei der Implementierung von LSM-Tree- oder B-Tree-basierten Key-Value Stores und Datenbankindizes müssen zusammengesetzte Felder häufig in einem einzigen Byte Key kombiniert werden.

Standard-Serialisierungsformate wie JSON oder Protocol Buffers sind für diesen Zweck nicht konzipiert, da ihre serialisierten Byte-Ausgaben nicht die natürliche Sortierreihenfolge bewahren, die für vorzeichenlose byteweise Vergleiche (`bytes.Compare` oder `memcmp`) erforderlich ist.

Schottky ist eine Go-Bibliothek, die darauf ausgelegt ist, Composite Tuples aus mehreren Datentypen in Order-Preserving Byte Keys zu kodieren.

```bash
go get gosuda.org/schottky@latest
```

### Serialisierung vs. Sort Keys

Die Gewährleistung einer korrekten byteweisen Sortierung erfordert die Berücksichtigung mehrerer Low-Level-Details der Datenrepräsentation:

- **Integers**: Die standardmäßige Two's-Complement-Big-Endian-Kodierung bricht die natürliche Sortierreihenfolge aufgrund des höchstwertigen Sign Bits. Das Invertieren des Sign Bits ist für korrekte vorzeichenlose Byte-Vergleiche erforderlich.
- **Floating-Point-Zahlen**: Erfordert Anpassungen des Sign Bits, eine invertierte Sortierreihenfolge für negative Werte sowie eine konsistente Behandlung von `NaN` und `-0`.
- **Strings variabler Länge und Byte Slices**: Feldgrenzen müssen gewahrt bleiben, ohne die Prefix-Sortierreihenfolge zu verletzen.
- **Anforderungen an Composite Keys**: Unterstützung für unabhängige ASC/DESC-Sortierung pro Feld, entkoppelte NULLS FIRST/LAST-Regeln, strikte lexikografische Präzedenz (frühere Felder bestimmen die Reihenfolge) sowie Kompatibilität mit Prefix Scanning.

Schottky wandelt jeden Wert in eine kanonische Payload um, bevor Presence Tags und die Sortierrichtung angewendet werden. Bei DESC-Feldern wird jedes Byte der ASC-Payload bitweise invertiert (`^b`). Die NULL-Platzierung erfolgt über dedizierte Presence Tags und arbeitet unabhängig von der Sortierrichtung.

### Grundlegende Verwendung

Das folgende Beispiel erstellt einen Composite Key bestehend aus einer Account ID (`ASC, NULLS LAST`) und einem Namen (`DESC, NULLS FIRST`):

```go
package main

import (
        "fmt"

        "gosuda.org/schottky"
)

func main() {
        storage := make([]byte, 0, 128)
        builder := schottky.NewBuilder(storage)

        builder.Int64(42, schottky.AscNullsLast)
        accountPrefixLen := builder.Len()

        builder.String("Ada", schottky.DescNullsFirst)
        key, err := builder.Key()

        if err != nil {
                panic(err)
        }
        accountPrefix := key[:accountPrefixLen]
        fmt.Printf("key=%x\nprefix=%x\n", key, accountPrefix)
}
```

Schottky stellt vier explizite Konfigurationen für die Sortierreihenfolge bereit:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

Die NULL-Positionierung wird niemals implizit abgeleitet. Wird ein ungültiger `Order`-Wert übergeben, zeichnet der Builder `ErrInvalidOrder` auf, was beim Aufruf von `Key()` oder `Err()` zurückgegeben wird.

### Prefix Scanning und Range Bounds

Composite Keys von Schottky enthalten keine globalen Header, keine Metadaten zur Feldanzahl, keine Type Tags und keine Trailer. Unter der Annahme, dass das Schema im Voraus bekannt ist, werden die Feldkodierungen schlicht aneinandergehängt.

Aufgrund dieses Aufbaus bilden die kodierten Bytes führender Felder ein gültiges Prefix für Range Scans. Im obigen Beispiel kann `accountPrefix` direkt als Prefix-Filter verwendet werden, um alle Datensätze zu scannen, bei denen `Account ID == 42` gilt.

Zur Berechnung der exklusiven oberen Grenze für halboffene `[prefix, upper)` Range Scans ist `PrefixUpperBound` zu verwenden:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Halboffener [accountPrefix, upper) Range Scan
} else {
        // Unbegrenzter offener Range Scan
}
```

_Hinweis: `Builder.Len()` muss an sauberen Feldgrenzen gemessen werden. Ein Slicing innerhalb des internen Byte-Streams eines Feldes erzeugt ein ungültiges Prefix._

### Zero-Allocation und Buffer Management

Die Schlüsselgenerierung wird häufig auf kritischen Datenbankpfaden ausgeführt. Um Heap Allocations und den Overhead durch Buffer Resizing zu eliminieren, arbeitet `Builder` strikt innerhalb der Kapazität des vom Aufrufer bereitgestellten Slices und führt keine interne Reallokation durch.

Reicht die Kapazität des Buffers nicht aus, wird `ErrShortBuffer` aufgezeichnet, ohne unvollständige Bytes zu schreiben. Feldschreibvorgänge sind atomar, und der erste aufgetretene Fehler bleibt erhalten, bis er über `Key()` oder `Err()` abgefragt wird. Durch die vorherige Bereitstellung ausreichender Kapazität wird eine Zero-Allocation-Kodierung sichergestellt.

Buffer-Größen können im Voraus mithilfe von Hilfsfunktionen wie `EncodedBytesSize`, `EncodedStringSize` und `EncodedDecimalSize` oder über Konstanten fester Größe berechnet werden. Der zurückgegebene Key referenziert den bereitgestellten Buffer direkt, sodass die Verwaltung des Speicherlebenszyklus dem Aufrufer obliegt.

Der `Decoder` arbeitet symmetrisch: Er entleiht direkt aus dem Eingabeschlüssel, erfordert vom Aufrufer bereitgestellte Ziel-Buffer für Felder variabler Länge und stellt `Remaining() == 0` bereit, um nachfolgende überschüssige Bytes oder Schema-Abweichungen zu erkennen.

### Unterstützte Datentypen

- **Integers**: Signed und Unsigned (8-bit bis 64-bit), `Int128`
- **Floating-Point & Numerics**: `Float32`, `Float64`, Decimal Text
- **Basic Types**: Binary String, Byte Slice, Boolean, Enum Rank
- **Date & Time**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Network & Identifiers**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Composite Structures**: Nested Tuples, Ranges und rohe strukturelle Kodierungen
- **Collation**: Unicode Collation Keys und externe kanonische Tokens

Das SQL Type Mapping orientiert sich an den B-Tree-Sortierregeln von PostgreSQL 18. Typen, die von Datenbankkatalogen oder dem internen Engine-Zustand abhängen, werden durch die Übergabe externer kanonischer Tokens behandelt.

### String Collation

`Builder.String` verwendet standardmäßig die rohe binäre UTF-8-Sortierreihenfolge. Für eine gebietsschemaabhängige Sortierung stellt Schottky einen Concurrent-Safe, unveränderlichen `Collator` bereit:

- **Deterministic Collation**: Kodiert den Collation Key zusammen mit den rohen UTF-8-Bytes, um einen Tie-Breaker bei identischen Collation Weights bereitzustellen.
- **Nondeterministic Collation**: Behandelt hinsichtlich der Collation gleiche Strings als identisch und lässt den Tie-Breaker über rohe Bytes weg.

Unicode- und Profilversionen sollten im Metadaten-Schema nachverfolgt werden. Ändern sich Collation Providers oder Profileinstellungen, müssen bestehende Keys neu aufgebaut werden.

### Schema Management

Da Schottky Keys rohe Byte-Sequenzen ohne Header sind, muss die Schema-Schicht Folgendes nachverfolgen:

1. Feldreihenfolge und Datentypen.
2. Sortierrichtungen (`ASC`/`DESC`) und NULL-Sortierung (`NULLS FIRST`/`LAST`).
3. Regeln für String Collation und Normalisierung.
4. Versionen von Schottky und dem Collation-Profil.

Der Vergleich von Keys, die mit unterschiedlichen Schemata generiert wurden, oder das Dekodieren gegen ein nicht passendes Schema bricht die Sortiergarantien.

### Performance und Links

Ab Go 1.27+ kann eine experimentelle portable SIMD-Beschleunigung über `GOEXPERIMENT=simd` aktiviert werden. Skalarer und SIMD-Pfad erzeugen byte-identische Keys.

- **GitHub Repository**: https://github.com/gosuda/schottky
- **Key Layout Specification**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **SQL Type Mapping Guide**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Go API Reference**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md
