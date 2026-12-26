---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Distribueret 64-bit unik ID-generering med Sparx64 block cipher'
description: Distribueret 64-bit unik ID-generator, der kombinerer et 30-bit timestamp, et 17-bit node ID, en 17-bit local counter og Sparx64 ARX block cipher til uforudsigelige ID'er.
language: da
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Betragt en situation, hvor det er nødvendigt at generere unikke 64-bit tilfældige tal, og hvor eksterne parter ikke må være i stand til at forudsige det næste eller det foregående tal.

I et sådant tilfælde kan man generere en 8-byte tilfældig værdi, kontrollere, om den allerede eksisterer i databasen, og derefter lagre den, hvis den er unik.

Denne metode er imidlertid behæftet med adskillige ulemper. Man er nødt til at lagre hvert eneste genereret tal i en database for at sikre entydighed. Kravet om mindst ét round trip til databasen medfører latency-problemer, særligt i et distribueret miljø, hvor skalerbarhed er afgørende.

For at løse disse problemer introducerer vi Randflake ID: en distribueret, uniform, uforudsigelig og unik tilfældig ID-generator.

## Hvordan fungerer Randflake ID?

Randflake ID er inspireret af Snowflake ID, den udbredte k-sorted ID-genereringsmekanisme udviklet af X (tidligere Twitter).

Snowflake ID anvender det aktuelle timestamp, et node ID og en local counter til at generere en identifikator.

Vi udvidede denne tilgang yderligere til generering af tilfældige unikke ID'er og tilføjede et nyt hemmeligt nøgleelement.

Hovedidéen består i at tilføje et block cipher-lag til den eksisterende unikke ID-generator for at gøre det praktisk umuligt at forudsige sammenhængen mellem tal.

En block cipher er en grundlæggende kryptografisk funktion, der transformerer en blok plaintext af fast længde til en blok ciphertext af samme længde. Denne transformation styres af en kryptografisk nøgle. Det karakteristiske kendetegn ved en block cipher er dens reversibilitet: den skal være en en-til-en-funktion (bijective), hvilket sikrer, at ethvert unikt input svarer til et unikt output og omvendt. Denne egenskab er afgørende for dekryptering, idet den gør det muligt at genskabe den oprindelige plaintext ud fra ciphertexten, når den korrekte nøgle anvendes.

Ved at anvende en block cipher som en en-til-en-funktion kan vi garantere, at ethvert unikt input frembringer et tilsvarende unikt output inden for det definerede område.

## Struktur og designovervejelser

Med udgangspunkt i disse grundlæggende begreber vil vi nu undersøge, hvordan Randflake ID implementerer disse idéer i praksis.

Strukturen for Randflake ID omfatter et 30-bit unix timestamp med sekundpræcision, en 17-bit node-identifikator, en 17-bit local counter samt en 64-bit block cipher baseret på sparx64-algoritmen.

Her er nogle designbeslutninger:

- Visse VM-instanser i Google Cloud Platform kan synkronisere uret med en præcision på 0,2 ms, men et sådant nøjagtighedsniveau er ikke tilgængeligt på det offentlige internet eller hos andre cloud-udbydere.

- Vi valgte sekundpræcision, fordi vi effektivt kun kan synkronisere uret mellem nodes inden for en opløsning på få millisekunder.

- En 17-bit node-identifikator muliggør 131.072 individuelle generatorer på samme tidspunkt, hvilke kan tildeles pr. process, pr. core eller pr. thread.

- I systemer med høj throughput kan en 17-bit local counter være utilstrækkelig. For at imødekomme kravene til throughput kan vi tildele flere generatorer, hver med et særskilt node ID, til at arbejde i en enkelt process eller thread.

- Vi valgte sparx64 som 64-bit block cipher, en moderne og letvægts ARX-baseret block cipher.

- Randflake ID'er tilbyder intern sporbarhed, idet de udelukkende afslører deres oprindelige node ID og timestamp for dem, der er i besiddelse af den hemmelige nøgle.

- Den teoretiske maksimale throughput er 17.179.869.184 ID/s, hvilket er tilstrækkeligt til de fleste applikationer på global skala.

## Pseudokode for generering af Randflake ID

For yderligere at illustrere processen for generering af Randflake ID præsenterer følgende Python-pseudokode en forenklet implementering:

```python
import time
import struct
from .sparx64 import Sparx64

# Konstanter
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Søndag den 27. oktober 2024 kl. 03:33:20 UTC

# Bit-allokering
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bits til timestamp (levetid på 34 år)
RANDFLAKE_NODE_BITS = 17  # 17 bits til node id (maks. 131072 nodes)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bits til sequence (maks. 131072 sequences)

# Afledte konstanter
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

En produktionsklar implementering af Randflake, udstyret med en lease-mekanisme for node ID, er tilgængelig på [GitHub](https://github.com/gosuda/randflake).

## Øvrige overvejelser

I dette afsnit vil vi gennemgå nogle yderligere overvejelser i forbindelse med implementeringen af Randflake ID.

### Koordinering af node ID

Vi anbefaler lease-baseret koordinering af node ID.

Ved denne tilgang tildeler en central koordineringstjeneste et unikt node ID til hver generator.

Dette node ID gentildeles ikke i løbet af lease-perioden for at sikre entydighed, hvilket reducerer behovet for hyppig kommunikation med koordineringstjenesten.

Den generator, der indehaver leasen, kan anmode om en fornyelse af leasen fra koordineringstjenesten, såfremt fornyelsesbetingelsen er opfyldt.

Fornyelsesbetingelsen refererer til et sæt kriterier, der skal være opfyldt, for at leasen kan fornyes, såsom at generatoren fortsat er aktiv og har behov for node ID'et.

En leaseholder er den aktuelle indehaver af node ID-området.

Leasen betragtes som aktiv og ikke udløbet, hvis den befinder sig inden for sin gyldighedsperiode.

På denne måde kan vi reducere antallet af round trips til ét pr. lease-fornyelsesperiode, hvilket minimerer latency og forbedrer effektiviteten i distribuerede systemer.

### Afbødning mod fejlbehæftede ure

Lease-tjenesten skal kontrollere konsistensen af timestamps ved tildeling af en lease. Den tildelte starttid for leasen skal være større end eller lig med den seneste starttid for en lease.

Generatoren bør afvise forespørgslen, hvis det aktuelle timestamp er mindre end starttiden for leasen eller større end sluttiden for leasen.

Denne procedure er vigtig for at beskytte entydigheden af genererede ID'er, hvis uret springer baglæns. Hvis et ur for eksempel springer baglæns, kan en ny lease blive tildelt med en starttid, der ligger tidligere end en tidligere tildelt lease, hvilket potentielt kan føre til generering af duplikerede ID'er. Ved at afvise forespørgsler med timestamps inden for en eksisterende lease-periode forhindrer vi dette scenarie og opretholder ID'ernes entydighed.

### Ensartethed i ID-fordeling

![Histogram over ID-fordeling](/assets/images/randflake/histogram.png)

Ud fra histogrammet ovenfor kan vi se, at fordelingen af genererede Randflake ID'er er meget ensartet. Dette antyder, at ID-fordelingen kan anvendes direkte som en sharding key.

## Konklusion

I denne artikel introducerede vi Randflake, en ny ID-genereringsalgoritme, der kombinerer fordelene ved Snowflake og Sparx64.

Vi håber, at denne artikel har givet en omfattende forståelse af Randflake og dets implementering.

Den fulde kildekode til Randflake kan findes på [GitHub](https://github.com/gosuda/randflake).

Hvis du har spørgsmål eller forslag, er du velkommen til at tage kontakt. Vi søger også bidragydere til at hjælpe med at forbedre Randflake og implementere det i andre programmeringssprog.

Vi planlægger at udgive en produktionsklar koordineringstjeneste til Randflake og Snowflake, som vil blive gjort open source på GitHub. Hold øje med opdateringer!
