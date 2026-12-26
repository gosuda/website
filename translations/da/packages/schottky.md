---
id: f5707f0f4f230a276a3428b1eb1e6469
author: Lemon Mint
title: 'Schottky: Zero-Allocation, Order-Preserving Byte-Key Encoding til Go'
description: Zero-allocation Go-bibliotek, der koder composite tuples til memcmp-ordnede byte keys med uafhængig ASC/DESC-sortering, NULL-placeringstags og prefix-scan-grænser.
language: da
date: 2026-08-31T07:47:42.614875839Z
path: /schottky
go_package: gosuda.org/schottky
go_repourl: https://github.com/gosuda/schottky.git
category: database
---

Ved implementering af LSM-tree- eller B-tree-baserede key-value stores og databaseindekser er det ofte nødvendigt at kombinere sammensatte felter i én enkelt byte key.

Standardformater til serialization såsom JSON eller Protocol Buffers er ikke udformet til dette formål, eftersom deres serialiserede byte outputs ikke bevarer den naturlige sorteringsrækkefølge, som kræves af unsigned bytewise comparisons (`bytes.Compare` eller `memcmp`).

Schottky er et Go-bibliotek, der er udformet til at kode multi-type composite tuples til order-preserving byte keys.

```bash
go get gosuda.org/schottky@latest
```

### Serialization vs. Sort Keys

At garantere korrekt bytewise sorting kræver håndtering af adskillige lavniveaudetaljer vedrørende datarepræsentation:

- **Integers**: Standard two's complement big-endian encoding bryder den naturlige ordning på grund af det mest signifikante sign bit. Invertering af sign bit er nødvendig for korrekte unsigned byte comparisons.
- **Floating-point numbers**: Kræver justeringer af sign bit, inverteret ordning for negative værdier samt konsistent håndtering af `NaN` og `-0`.
- **Variable-length strings og byte slices**: Feltgrænser skal bevares uden at bryde prefix sort orders.
- **Composite key-krav**: Understøttelse af uafhængig ASC/DESC-ordning pr. felt, afkoblede NULLS FIRST/LAST-regler, streng leksikografisk præcedens (tidligere felter afgør rækkefølgen) samt kompatibilitet med prefix scanning.

Schottky konverterer hver værdi til en kanonisk payload, før der påføres presence tags og retningsbestemt orientering. For DESC-felter inverteres hver byte i ASC-payload'en bitwise (`^b`). NULL-placering håndteres via dedikerede presence tags og fungerer uafhængigt af sorteringsretningen.

### Grundlæggende anvendelse

Følgende eksempel opbygger en composite key bestående af et Account ID (`ASC, NULLS LAST`) og et Name (`DESC, NULLS FIRST`):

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

Schottky tilbyder fire eksplicitte sort order-konfigurationer:

- `AscNullsFirst`
- `AscNullsLast`
- `DescNullsFirst`
- `DescNullsLast`

NULL-placering udledes aldrig implicit. Såfremt en ugyldig `Order`-værdi videregives, registrerer builder'en `ErrInvalidOrder`, som returneres ved kald af `Key()` eller `Err()`.

### Prefix Scanning og Range Bounds

Composite keys i Schottky indeholder ingen globale headers, feltantal-metadata, type tags eller trailers. Under forudsætning af at schemaet er kendt på forhånd, konkateneres feltkodningerne blot.

På grund af dette layout udgør de kodede bytes for de indledende felter et gyldigt prefix til range scans. I ovenstående eksempel kan `accountPrefix` anvendes direkte som prefix-filter til at scanne alle poster, hvor `Account ID == 42`.

For at beregne den eksklusive øvre grænse til halvåbne `[prefix, upper)` range scans anvendes `PrefixUpperBound`:

```go
upperStorage := make([]byte, 0, len(accountPrefix))
upper, finite, err := schottky.PrefixUpperBound(upperStorage, accountPrefix)

if err != nil {
        panic(err)
}

if finite {
        // Halvåbent [accountPrefix, upper) range scan
} else {
        // Ubegrænset åbent range scan
}
```

_Bemærk: `Builder.Len()` skal måles ved rene feltgrænser. Slicing inde i et felts interne byte stream frembringer et ugyldigt prefix._

### Zero-Allocation og Buffer Management

Nøglegenerering udføres hyppigt på kritiske databasestier. For at eliminere heap allocations og overhead fra ændring af bufferstørrelse arbejder `Builder` strengt inden for kapaciteten af den slice, som kalderen stiller til rådighed, og reallokerer ikke internt.

Såfremt bufferen løber tør for kapacitet, registreres `ErrShortBuffer`, uden at der skrives delvise bytes. Feltskrivninger er atomiske, og den første fejl, der opstår, bevares, indtil den kontrolleres via `Key()` eller `Err()`. Tilvejebringelse af tilstrækkelig kapacitet på forhånd sikrer zero-allocation encoding.

Bufferstørrelser kan beregnes på forhånd ved hjælp af hjælpefunktioner såsom `EncodedBytesSize`, `EncodedStringSize` og `EncodedDecimalSize` eller via konstanter af fast størrelse. Den returnerede key refererer direkte til den angivne buffer, hvilket overlader memory lifecycle management til kalderen.

`Decoder` fungerer symmetrisk: den låner direkte fra input-nøglen, kræver destinationsbuffere leveret af kalderen for variable-length felter og stiller `Remaining() == 0` til rådighed for at detektere efterfølgende bytes eller schema mismatches.

### Understøttede datatyper

- **Integers**: Signed og Unsigned (8-bit til 64-bit), `Int128`
- **Floating-Point & Numerics**: `Float32`, `Float64`, Decimal Text
- **Grundlæggende typer**: Binary String, Byte Slice, Boolean, Enum Rank
- **Dato og tid**: Date, Time, Zoned Time, Timestamp, Duration, Calendar Interval
- **Netværk og identifikatorer**: UUID, MAC, IP, IP Prefix, Canonical Network Prefix, LSN
- **Composite Structures**: Nested Tuples, Ranges og rå strukturelle kodninger
- **Collation**: Unicode Collation Keys og eksterne kanoniske tokens

SQL type mapping er afstemt med PostgreSQL 18 B-tree-sorteringsreglerne. Typer, der afhænger af database catalogs eller intern engine state, håndteres ved at videregive eksterne kanoniske tokens.

### String Collation

`Builder.String` anvender som standard rå UTF-8 binary order. Til locale-aware sortering tilbyder Schottky en concurrent-safe, immutable `Collator`:

- **Deterministic Collation**: Koder collation key sammen med rå UTF-8 bytes for at tilvejebringe en tie-breaker, når collation weights er identiske.
- **Nondeterministic Collation**: Behandler collation-lige strenge som identiske og udelader den rå byte tie-breaker.

Unicode- og profilversioner bør spores i metadata-schemaet. Såfremt collation providers eller profilindstillinger ændres, skal eksisterende keys genopbygges.

### Schema Management

Eftersom Schottky keys er rå, headerless byte sequences, skal schema-laget spore:

1. Feltsekvens og datatyper.
2. Sorteringsretninger (`ASC`/`DESC`) og NULL-ordning (`NULLS FIRST`/`LAST`).
3. String collation og normaliseringsregler.
4. Schottky- og Collation-profilversioner.

Sammenligning af keys, der er genereret med forskellige schemas, eller afkodning mod et ikke-matchende schema bryder ordningsgarantierne.

### Ydeevne og links

På Go 1.27+ kan eksperimentel portabel SIMD-acceleration aktiveres ved brug af `GOEXPERIMENT=simd`. Scalar- og SIMD-stier frembringer byte-identiske keys.

- **GitHub Repository**: https://github.com/gosuda/schottky
- **Key Layout-specifikation**: https://github.com/gosuda/schottky/blob/main/docs/03-key-layout.md
- **SQL Type Mapping-guide**: https://github.com/gosuda/schottky/blob/main/docs/17-sql-type-map.md
- **Go API-reference**: https://github.com/gosuda/schottky/blob/main/docs/18-api.md