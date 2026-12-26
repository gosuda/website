---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Distribuert generering av 64-bits unike ID-er med blokkchifferet Sparx64'
description: Distribuert 64-bit unik ID-generator som kombinerer en 30-bit tidsstempel, en 17-bit node-ID, en 17-bit lokal teller og Sparx64 ARX-blokkchifferet for uforutsigbare ID-er.
language: "no"
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Tenk deg en situasjon der vi må generere unike 64-biters tilfeldige tall, og eksterne parter skal ikke kunne forutsi det neste eller forrige tallet.

Her kan vi generere en 8-byte tilfeldig verdi, sjekke om den allerede finnes i databasen, og deretter lagre den hvis den er unik.

Denne metoden har imidlertid flere ulemper. Vi må lagre hvert generert tall i en database for å sikre unikhet. Kravet om minst én rundtur til databasen skaper forsinkelsesproblemer, særlig i et distribuert miljø der skalerbarhet er avgjørende.

For å løse disse problemene introduserer vi Randflake ID: en distribuert, uniform, uforutsigbar og unik generator for tilfeldige ID-er.

## Hvordan fungerer Randflake ID?

Randflake ID er inspirert av Snowflake ID, den mye brukte k-sorterte ID-genereringsmekanismen utviklet av X (tidligere Twitter).

Snowflake ID bruker det nåværende tidsstempelet, en node-ID og en lokal teller for å generere en identifikator.

Vi utvidet denne tilnærmingen ytterligere for generering av unike tilfeldige ID-er og la til et nytt element: en hemmelig nøkkel.

Hovedideen er å legge et blokkchifferlag til den eksisterende generatoren for unike ID-er for å oppnå umulighet i å forutsi sammenhengen mellom tall.

En blokkchiffer er en grunnleggende kryptografisk funksjon som transformerer en blokk med fast lengde av klartekst til en chifferblokk av samme lengde. Denne transformasjonen styres av en kryptografisk nøkkel. Det særegne kjennetegnet ved en blokkchiffer er reversibilitet: den må være en én-til-én (bijektiv) funksjon, som sikrer at hver unik inndata tilsvarer en unik utdata, og omvendt. Denne egenskapen er avgjørende for dekryptering, slik at den opprinnelige klarteksten kan gjenvinnes fra chifferteksten når riktig nøkkel benyttes.

Ved å bruke en blokkchiffer som en én-til-én funksjon kan vi garantere at hver unik inndata gir en tilsvarende unik utdata innenfor det definerte området.

## Strukturen og designhensyn

Basert på disse grunnleggende konseptene skal vi se nærmere på hvordan Randflake ID implementerer disse ideene i praksis.

Randflake ID-strukturen inkluderer et 30-biters unix-tidsstempel med sekundpresisjon, en 17-biters node-identifikator, en 17-biters lokal teller og en 64-biters blokkchiffer basert på sparx64-algoritmen.

Her er noen designbeslutninger:

- Noen VM-instanser i Google Cloud Platform kan synkronisere klokken med 0,2 ms presisjon, men et slikt nivå av nøyaktighet er ikke tilgjengelig på det åpne internett eller hos andre skyleverandører.

- Vi valgte sekundpresisjon fordi vi bare effektivt kan synkronisere klokken mellom noder innenfor en oppløsning på noen få millisekunder.

- En 17-biters node-identifikator gir plass til 131072 individuelle generatorer samtidig, som kan tilordnes på prosessnivå, kjerne-nivå eller tråd-nivå.

- I systemer med høy gjennomstrømning kan en 17-biters lokal teller være utilstrekkelig. For å møte gjennomstrømningen kan vi tilordne flere generatorer, hver med en egen node-ID, til å arbeide i én og samme prosess eller tråd.

- Vi tok i bruk sparx64 som en 64-biters blokkchiffer, en moderne lettvektsblokkchiffer basert på ARX-konstruksjon.

- Randflake-ID-er gir intern sporbarhet, og avslører opprinnelig node-ID og tidsstempel kun for dem som har den hemmelige nøkkelen.

- Teoretisk maksimal gjennomstrømning er 17 179 869 184 ID/s, noe som er tilstrekkelig for de fleste globale applikasjoner.

## Pseudokode for generering av Randflake ID

For ytterligere å illustrere genereringsprosessen for Randflake ID gir følgende Python-pseudokode en forenklet implementasjon:

```python
import time
import struct
from .sparx64 import Sparx64

# Konstanter
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Søndag 27. oktober 2024 kl. 03:33:20 UTC

# Bitfordeling
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 biter for tidsstempel (levetid på 34 år)
RANDFLAKE_NODE_BITS = 17  # 17 biter for node-ID (maks 131072 noder)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 biter for sekvens (maks 131072 sekvenser)

# Avledede konstanter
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

En produksjonsklar implementasjon av Randflake, med en mekanisme for leasing av node-ID, er tilgjengelig på [GitHub](https://github.com/gosuda/randflake).

## Andre hensyn

I denne delen drøfter vi noen tilleggshensyn for implementering av Randflake ID.

### Koordinering av node-ID

Vi foreslår leasingbasert koordinering av node-ID.

I denne tilnærmingen tildeler en sentral koordineringstjeneste en unik node-ID til hver generator.

Denne node-ID-en blir ikke tildelt på nytt i leieperioden for å sikre unikhet, noe som reduserer behovet for hyppig kommunikasjon med koordineringstjenesten.

Generatoren som har leieavtalen kan be koordineringstjenesten om fornyelse av leieavtalen dersom fornyelsesvilkårene er oppfylt.

Fornyelsesvilkårene viser til et sett med kriterier som må være oppfylt for at leieavtalen skal fornyes, for eksempel at generatoren fortsatt er aktiv og har behov for node-ID-en.

Leietakeren er den nåværende innehaveren av node-ID-området.

Leieavtalen anses som aktiv og ikke utløpt dersom den er innenfor sin gyldige tidsperiode.

På denne måten kan vi redusere rundturer til én per leieperiode, noe som minimerer forsinkelser og forbedrer effektiviteten i distribuerte systemer.

### Beskyttelse mot feilaktig klokke

Leasetjenesten må kontrollere tidsstempelkonsistens når den tildeler en leieavtale. Den tildelte starttiden for leieavtalen må være større than eller lik den siste starttiden for leieavtale.

Generatoren skal avvise forespørselen dersom det nåværende tidsstempelet er mindre enn starttiden for leieavtalen eller større enn sluttiden for leieavtalen.

Denne prosedyren er viktig for å beskytte unikheten til de genererte ID-ene når klokken hopper bakover. For eksempel, dersom en klokke hopper bakover, kan en ny leieavtale tildeles med en starttid tidligere enn en tidligere tildelt leieavtale, noe som potensielt kan føre til at dupliserte ID-er genereres. Ved å avvise forespørsler med tidsstempler innenfor en eksisterende leieperiode forhindrer vi dette scenariet og opprettholder unikheten til ID-ene.

### Uniformitet i ID-fordelingen

![Histogram of ID distribution](/assets/images/randflake/histogram.png)

Basert på histogrammet ovenfor ser vi at fordelingen av genererte Randflake-ID-er er svært uniform. Dette tyder på at ID-fordelingen kan brukes direkte som en shardingnøkkel.

## Konklusjon

I denne artikkelen introduserte vi Randflake, en ny ID-genereringsalgoritme som kombinerer fordelene ved Snowflake og Sparx64.

Vi håper at denne artikkelen har gitt deg en omfattende forståelse av Randflake og dens implementering.

Du finner hele kildekoden til Randflake på [GitHub](https://github.com/gosuda/randflake).

Dersom du har spørsmål eller forslag, ikke nøl med å ta kontakt. Vi søker også bidragsytere som kan hjelpe til med å forbedre Randflake og implementere den i andre programmeringsspråk.

Vi planlegger å gi ut en produksjonsklar koordineringstjeneste for Randflake og Snowflake, som vil bli open source på GitHub. Følg med for oppdateringer!
