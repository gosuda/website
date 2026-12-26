---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: hajautettu 64-bittisen yksilöllisen tunnisteen generointi Sparx64-lohkosalauksella'
description: Hajautettu 64-bittinen yksilöllinen tunnisteen generaattori, joka yhdistää 30-bittisen aikaleiman, 17-bittisen solmutunnuksen, 17-bittisen paikallisen laskurin sekä Sparx64 ARX -lohkosalauksen arvaamattomien tunnisteiden muodostamiseksi.
language: fi
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Harkitse tilannetta, jossa meidän on generoitava ainutlaatuisia 64-bittisiä satunnaislukuja, eikä ulkopuolisten osapuolten pitäisi pystyä ennustamaan seuraavaa tai edellistä lukua.

Tässä voimme generoida 8 tavun satunnaisarvon, tarkistaa, onko se jo tietokannassa, ja tallentaa sen, jos se on ainutlaatuinen.

Tällä menetelmällä on kuitenkin useita haittapuolia. Meidän on tallennettava jokainen generoitu luku tietokantaan uniikkiuden varmistamiseksi. Vaatimus vähintään yhdestä kierrosmatkasta tietokantaan aiheuttaa viiveongelmia, erityisesti hajautetussa ympäristössä, jossa skaalautuvuus on ratkaisevan tärkeää.

Näiden ongelmien ratkaisemiseksi esittelemme Randflake ID:n: hajautetun, tasaisesti jakautuvan, ennustamattoman ja ainutlaatuisen satunnaisen tunnisteen generaattorin.

## Miten Randflake ID toimii?

Randflake ID on saanut inspiraationsa Snowflake ID:stä, laajalti käytetystä k-lajitellusta tunnisteiden generointimekanismista, jonka on kehittänyt X (aiemmin Twitter).

Snowflake ID käyttää nykyistä aikaleimaa, solmutunnusta ja paikallista laskuria tunnisteen generoimiseen.

Laajensimme tätä lähestymistapaa edelleen satunnaisten ainutlaatuisten tunnisteiden generointiin ja lisäsimme uuden salaisen avaimen elementin.

Keskeinen ajatus on lisätä lohkosalauskerros olemassa olevaan ainutlaatuisten tunnisteiden generaattoriin, jotta lukujen välisen suhteen ennustaminen on käytännössä mahdotonta.

Lohkosalain on perustavanlaatuinen kryptografinen funktio, joka muuntaa kiinteän pituisen selkotekstilohkon samanpituiseksi salatekstilohkoksi. Tätä muunnosta ohjaa kryptografinen avain. Lohkosalaimen erottava ominaisuus on sen käänteisyys: sen on oltava yksi-yhteen (bijektiivinen) funktio, joka varmistaa, että jokainen yksilöllinen syöte vastaa yksilöllistä tulosta ja päinvastoin. Tämä ominaisuus on ratkaiseva salauksen purkamisen kannalta, sillä se mahdollistaa alkuperäisen selkotekstin palauttamisen salatekstistä oikealla avaimella.

Käyttämällä lohkosalainta yksi-yhteen-funktiona voimme taata, että jokainen yksilöllinen syöte tuottaa vastaavan yksilöllisen tulosteen määritellyllä alueella.

## Rakenne ja suunnittelunäkökohdat

Rakentuen näille perusperiaatteille tarkastellaan seuraavaksi, miten Randflake ID toteuttaa nämä ajatukset käytännössä.

Randflake ID:n rakenne sisältää 30-bittisen Unix-aikaleiman sekuntitarkkuudella, 17-bittisen solmutunnuksen, 17-bittisen paikallisen laskurin sekä 64-bittisen lohkosalaimen, joka perustuu sparx64-algoritmiin.

Tässä on joitakin suunnittelupäätöksiä:

- Jotkin Google Cloud Platformin virtuaalikoneinstanssit voivat synkronoida kellon 0,2 ms:n tarkkuudella, mutta tämä tarkkuustaso ei ole saatavilla julkisessa internetissä tai muilla pilvipalveluntarjoajilla.

- Valitsimme sekuntitarkkuuden, koska voimme tehokkaasti synkronoida kellot solmujen välillä vain muutaman millisekunnin resoluutiolla.

- 17-bittinen solmutunnus mahdollistaa 131 072 yksittäistä generaattoria samanaikaisesti, ja ne voidaan määrittää prosessikohtaisesti, ytimekohtaisesti tai säikeittäin.

- Suuren läpäisykyvyn järjestelmissä 17-bittinen paikallinen laskuri saattaa olla riittämätön. Läpäisykyvyn vastaamiseksi voimme määrittää useita generaattoreita, joilla kullakin on yksilöllinen solmutunnus, toimimaan yhdessä prosessissa tai säikeessä.

- Valitsimme sparx64:n 64-bittiseksi lohkosalaimeksi, joka on moderni kevyt ARX-pohjainen lohkosalain.

- Randflake ID:t tarjoavat sisäistä jäljitettävyyttä, ja ne paljastavat alkuperäisen solmutunnuksensa ja aikaleimansa ainoastaan niille, jotka hallitsevat salaista avainta.

- Teoreettinen enimmäisläpäisykyky on 17 179 869 184 tunnistetta sekunnissa, mikä riittää useimpiin globaalin mittakaavan sovelluksiin.

## Randflake ID:n generoinnin pseudokoodi

Randflake ID:n generointiprosessin havainnollistamiseksi seuraava Python-pseudokoodi tarjoaa yksinkertaistetun toteutuksen:

```python
import time
import struct
from .sparx64 import Sparx64

# Vakiot
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Sunnuntai, 27. lokakuuta 2024 klo 3.33.20 UTC

# Bittien jakaminen
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bittiä aikaleimalle (elinikä 34 vuotta)
RANDFLAKE_NODE_BITS = 17  # 17 bittiä solmutunnukselle (enintään 131072 solmua)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bittiä sekvenssille (enintään 131072 sekvenssiä)

# Johdetut vakiot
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

Tuotantovalmis Randflake-toteutus, joka sisältää solmutunnuksen vuokrausmekanismin, on saatavilla [GitHubissa](https://github.com/gosuda/randflake).

## Muut näkökohdat

Tässä osiossa käsittelemme joitakin lisänäkökohtia Randflake ID:n toteuttamiseen.

### Solmutunnusten koordinointi

Ehdotamme vuokrapohjaista solmutunnusten koordinointia.

Tässä lähestymistavassa keskitetty koordinointipalvelu määrittää jokaiselle generaattorille yksilöllisen solmutunnuksen.

Tätä solmutunnusta ei uudelleenmääritetä vuokra-ajan aikana uniikkiuden varmistamiseksi, mikä vähentää tarvetta tiheään kommunikointiin koordinointipalvelun kanssa.

Vuokran haltuunottava generaattori voi pyytää vuokran uusimista koordinointipalvelulta, jos uusimisehto täyttyy.

Uusimisehto tarkoittaa joukkoa kriteerejä, joiden on täytyttävä, jotta vuokra voidaan uusia, kuten se, että generaattori on yhä aktiivinen ja tarvitsee solmutunnusta.

Vuokranhaltija on solmutunnusalueen nykyinen haltija.

Vuokra on voimassa ja ei vanhentunut, jos se on sen kelvollisella voimassaoloajanjaksolla.

Näin voimme vähentää kierrosmatkat yhteen per vuokran uusimisjakso, mikä minimoi viiveen ja parantaa tehokkuutta hajautetuissa järjestelmissä.

### Suojautuminen virheellistä kelloa vastaan

Vuokrapalvelun on tarkistettava aikaleimojen johdonmukaisuus vuokraa myöntäessään. Myönnetyn vuokran alkuajan on oltava suurempi tai yhtä suuri kuin viimeksi myönnetyn vuokran alkuaika.

Generaattorin tulee hylätä pyyntö, jos nykyinen aikaleima on pienempi kuin vuokran alkuaika tai suurempi kuin vuokran loppuaika.

Tämä menettely on tärkeä Randflake-tunnisteiden uniikkiuden suojaamiseksi silloin, kun kello hyppää taaksepäin. Esimerkiksi jos kello hyppää taaksepäin, uusi vuokra voitaisiin myöntää alkuajalla, joka on aiemmin myönnetyn vuokran alkuaikaa aikaisempi, mikä voisi johtaa tuplatunnisteiden generoitumiseen. Hylkäämällä pyynnöt, joiden aikaleimat kuuluvat olemassa olevan vuokran voimassaoloajanjaksoon, estämme tämän tilanteen ja ylläpidämme tunnisteiden uniikkiutta.

### Tunnisteiden jakauman tasaisuus

![Histogrammi tunnisteiden jakaumasta](/assets/images/randflake/histogram.png)

Yllä olevan histogrammin perusteella voimme todeta, että generoitujen Randflake-tunnisteiden jakauma on erittäin tasainen. Tämä viittaa siihen, että tunnisteiden jakaumaa voidaan käyttää suoraan shardausavaimena.

## Yhteenveto

Tässä artikkelissa esittelimme Randflaken, uuden tunnisteiden generointialgoritmin, joka yhdistää Snowflaken ja Sparx64:n edut.

Toivomme, että tämä artikkeli on antanut sinulle kattavan käsityksen Randflakesta ja sen toteutuksesta.

Randflaken täyden lähdekoodin löydät [GitHubista](https://github.com/gosuda/randflake).

Jos sinulla on kysymyksiä tai ehdotuksia, älä epäröi ottaa yhteyttä. Etsimme myös avustajia, jotka auttavat kehittämään Randflakea ja toteuttamaan sen muilla ohjelmointikielillä.

Suunnittelemme julkaisevamme tuotantovalmiin koordinointipalvelun Randflakelle ja Snowflakelle, joka avataan GitHubissa. Pysy kuulolla päivitysten osalta!
