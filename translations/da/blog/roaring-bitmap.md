---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Det livlige Bitmap
description: Fra konceptet bag database-bitmap-indekser til funktionsmåden for Roaring Bitmap og anvendelse i sproget Go. En undersøgelse af bitmap-optimering til effektiv behandling af storskala datasæt.
language: da
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## Hvad er et bitmap?

> Her er et bitmap en type indeks. Hvis De gik ind i denne artikel med grafik i tankerne, bedes De trykke på tilbage-knappen.

### Grundlæggende koncept

Et bitmap er en form for indekseringsteknologi i databaser. Værdierne i en specifik kolonne repræsenteres som et element eller en form i et bit-array eller en vektor, således at hver bit angiver, om en specifik værdi i den pågældende kolonne eksisterer. Den mest grundlæggende form består således i at tildele et bit-indeks til hver row og udtrykke tilstedeværelsen med 0 og 1.

Antag eksempelvis, at der findes en tabel med en kolonne for køn. Lad os antage, at denne tabel indeholder 5 rows, og at værdierne i kolonnen for køn er som følger:

1. Mand
2. Kvinde
3. Mand
4. Kvinde
5. Andet

I dette tilfælde kan bitmap-indekset for kolonnen for køn repræsenteres som følger:

- Mand: 10100
- Kvinde: 01010
- Andet: 00001

### Hvad det faktisk anvendes til

Alle vil formodentlig antage, at det ikke blot tjener til at repræsentere ovenstående. Lad os betragte følgende tilfælde for at anvende et bitmap-indeks på hensigtsmæssig vis.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Antag, at denne tabel indeholder 1.000.000 rows. Lad os desuden antage, at følgende query udføres.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

Denne query søger efter rows, hvor både kolonnen `active` og kolonnen `sex` er `TRUE`. Den hurtigste metode til at finde de rows, der opfylder betingelsen om, at begge kolonner er `TRUE`, vil da være at anvende en bit-and-operation.

- Antag, at bitmap-indekset for kolonnen `active`, `1100110011...` (et array på 1.000.000 bits), er forhåndsindekseret,
- og at bitmap-indekset for kolonnen `sex`, `1010101010...` (et array på 1.000.000 bits), er forhåndsindekseret.

Man kan da udføre en bit-and-operation på de to bitmap-indekser for hurtigt at finde de rows, hvor begge kolonner er `TRUE`. Eftersom der er tale om en simpel bit-operation, kan resultatet opnås væsentligt hurtigere end ved andre index scans.

### Trade-offs

Bitmap-indekser kan være særdeles effektive, men de indebærer visse trade-offs. Selvom der findes adskillige andre ulemper, vil kun én blive berørt på nuværende tidspunkt.

Et bitmap-indeks er netop mere velegnet til lav cardinality (dvs. tilfælde, hvor antallet af mulige værdier i en kolonne er lavt). Hvis et bitmap-indeks anvendes på en kolonne med høj cardinality, kan bitmap'et blive overordentligt stort.

Når et bitmap-indeks anvendes på en kolonne med høj cardinality, skal der oprettes et separat bitmap for hver unik værdi, hvilket kan kræve en betydelig mængde lagerplads. Hvis en kolonne eksempelvis har 1.000.000 unikke værdier, skal der oprettes 1.000.000 bitmaps, hvilket kan være yderst ineffektivt.

## Derfor anvender vi

Som erstatning for bitmaps i situationer med høj cardinality kan man anvende et Roaring Bitmap. Roaring Bitmap besidder adskillige egenskaber, men dets mest fundamentale filosofi og karakteristikum er `dynamisk at vælge den mest hensigtsmæssige lagringsmetode i henhold til dataenes tæthed for at maksimere både komprimeringsgrad og beregningshastighed`.

### Grundlæggende koncept bag Roaring Bitmap

#### 2-trins indeksering

For at lagre et enkelt heltal gennemløber Roaring Bitmap først følgende 2 trin. Selvom det betegnes som 2-trins indeksering, kan man blot opfatte det som et 2-dimensionalt array.

- Udtrækning af de øverste 16 bits: De øverste 16 bits af heltallet udtrækkes og anvendes som indeks. Dette bliver indekset for det ydre array i et 2-dimensionalt array med en samlet længde på 65536. Dette array lagrer adressen på den container, der beskrives nedenfor.
- Udtrækning af de nederste 16 bits: De nederste 16 bits af heltallet udtrækkes og anvendes som positionen i containeren.

#### Container

Denne container svarer, som i den netop anførte analogi, til det indre array i det 2-dimensionale array. I modsætning til det ydre array for de øverste 16 bits varierer denne containers interne struktur imidlertid afhængigt af, hvor meget data den indeholder. Roaring Bitmap understøtter følgende 3 typer containers.

- Array Container: Denne container anvendes, når mængden af lagrede data er lille. Specifikt anvendes den ved lagring af 4096 eller færre elementer. Denne container er blot implementeret som et sorteret heltals-array. Elementer kan findes ved hjælp af binary search.
- Bitmap Container: Denne container anvendes, når mængden af lagrede data er stor. Specifikt anvendes den ved lagring af flere end 4096 elementer. Denne container er implementeret som et bitmap på 65536 bits (8192 bytes). Hver bit angiver, om heltallet på den pågældende position eksisterer.
- Run Container: Denne container anvendes til lagring af sammenhængende heltalsintervaller. Den er eksempelvis effektiv til lagring af sammenhængende heltal såsom 1, 2, 3, 4 og 5. Denne container er implementeret som en liste af par bestående af (startværdi, længde). Hvad hvis alle værdier er til stede? Det indebærer blot, at alt fra begyndelsen til slutningen er til stede, hvorfor det er tilstrækkeligt at lagre et enkelt par: (0, 65536).

Denne tilgang gør det muligt for Roaring Bitmap at udnytte hukommelsen yderst effektivt og levere optimal ydeevne for varierende datatætheder.

### Funktioner i Roaring Bitmap

#### Grundlæggende funktioner

Roaring Bitmap tilbyder følgende grundlæggende funktioner.

- Indsættelse: Tilføjer et nyt heltal til bitmap'et. Under denne proces kan der vælges en passende container, eller containeren kan konverteres efter behov.
- Sletning: Fjerner et eksisterende heltal fra bitmap'et. Også under denne proces foretages en passende håndtering afhængigt af containerens tilstand.
- Søgning: Kontrollerer, om et specifikt heltal eksisterer i bitmap'et. Denne proces udføres overordentligt hurtigt.

#### Mængdeoperationer

Roaring Bitmap understøtter desuden følgende mængdeoperationer.

- Foreningsmængde (Union): Genererer et nyt bitmap, der indeholder alle elementer fra begge bitmaps.
- Fællesmængde (Intersection): Genererer et nyt bitmap, der udelukkende indeholder de elementer, som eksisterer i begge bitmaps.
- Symmetrisk differens (Symmetric Difference): Genererer et nyt bitmap, der indeholder de elementer, som kun eksisterer i ét af de to bitmaps.

Disse operationer er optimeret i henhold til bitmap'ets container-type og udføres derfor særdeles hurtigt.

### I sproget Go

I sproget Go kan man nemt anvende Roaring Bitmap ved hjælp af package `github.com/RoaringBitmap/roaring`. Denne package tilbyder samtlige funktioner i Roaring Bitmap og er optimeret til Go-sprogets karakteristika.

#### Installation

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Anvendelseseksempel

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Initialiserer med 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Initialiserer med 2, 4, 6, 8, 12

	b1.Add(5)  // Tilføjer 5
	b2.Add(10) // Tilføjer 10

	b2.Remove(12) // Fjerner 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Opretter en kopi til brug, da bitmap-operationen ændrer originalen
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

Blandt væsentlige funktioner, som ikke fremgår af ovenstående eksempelkode, findes

- `Contains(x uint32) bool`: Kontrollerer, om en specifik værdi eksisterer i bitmap'et
- `GetCardinality() uint64`: Returnerer antallet af elementer, der er indeholdt i bitmap'et
- `Rank(x uint32) uint64`: Returnerer antallet af elementer, der er mindre end eller lig med en specifik værdi
- `ToBytes() ([]byte, error)`: Serialiserer bitmap'et til et byte slice
- `FromBytes(data []byte) error`: Gendanner bitmap'et fra et byte slice
- `Clone() *Bitmap`: Opretter en kopi af bitmap'et
- `Clear()`: Initialiserer bitmap'et
- `NextValue(x uint32) int64`: Returnerer det næste element, der er større end eller lig med x
- `PreviousValue(x uint32) int64`: Mindre end x eller
- `Maximum() uint32`: Returnerer det største element i bitmap'et
- `Minimum() uint32`: Returnerer det mindste element i bitmap'et

Disse funktioner er tilgængelige. For yderligere oplysninger henvises til den [officielle dokumentation](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

Til orientering indeholder package `roaring` internt ikke blot understøttelse for `uint32`, men også en package, der understøtter `uint64`. Eftersom den tilbyder et næsten identisk interface, kan den udskiftes direkte og anvendes umiddelbart.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Initialiserer med 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Initialiserer med 2, 4, 6, 8, 12

	b1.Add(5)  // Tilføjer 5
	b2.Add(10) // Tilføjer 10

	b2.Remove(12) // Fjerner 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Opretter en kopi til brug, da bitmap-operationen ændrer originalen
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Afslutning

Roaring Bitmap er et kraftfuldt værktøj til effektiv lagring og manipulation af heltalsmængder med høj cardinality. Ved at anvende package `github.com/RoaringBitmap/roaring` i sproget Go kan man nemt udnytte samtlige funktioner i Roaring Bitmap. Denne package maksimerer hukommelsesudnyttelse og ydeevne gennem varierende container-typer og optimerede operationer. Roaring Bitmap kan anvendes til at implementere effektiv databehandling inden for adskillige områder såsom databaseindeksering, loganalyse og statistisk beregning.

Roaring Bitmap udviser især høj ydeevne i storskala datasæt og kan anvendes nyttigt i mange forskellige applikationer. I kombination med Go-sprogets koncise og effektive syntaks tilbyder Roaring Bitmap udviklere et kraftfuldt værktøj. Med den fortsatte udvikling af Roaring Bitmap forventes det, at der fremover vil blive introduceret endnu flere funktioner og optimeringer.

> Hvis De skulle spørge, hvorfor jeg beskæftigede mig med dette? Det var med henblik på indeksering af hvert tag samt hurtige union-operationer i en time series database.
