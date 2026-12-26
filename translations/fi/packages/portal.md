---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: avoin päätteestä päähän salattu rele, joka välittää paikallisia palveluita ulkoiseen verkkoon'
description: Tässä kuvataan Portal-arkkitehtuuri, jossa paikallinen palvelin julkaistaan ulkoiseen internetiin päästä päähän salatun (E2EE) avoimen releverkon kautta ilman julkista IP-osoitetta tai pilvi-infrastruktuurin määrityksiä.
language: fi
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Tekoäly ja verkkosivustot

Codex, Gemini, Claude Code ja muut tekoälyavusteiset koodausavustajat muuttavat täysin verkkosivustojen tuottamisen paradigmaa. Aiemmin palvelun tarjoaminen verkkosivustona vaati useiden henkilöiden tai jopa kymmenien henkilöiden työnjakoa, mutta nykyään yksi luova tekijä voi viedä sen loppuun yksin. Tämä merkitsee sitä, että web on kehittymässä yhä enemmän luovien yksilöiden alueeksi eikä enää suurten organisaatioiden yksinoikeudeksi.

Tekoäly on madaltanut ohjelmoinnin kynnystä ja avannut aikakauden, jossa kuka tahansa voi itse kokeilla omien palveluidensa luomista, kunhan hänellä on idea. Silti verkon rakentamisen ja sen julkistamisen välillä on yhä suuri kuilu. Kyse ei ole teknisestä rajoitteesta, vaan nykyisen verkkorakenteen aiheuttamasta keinotekoisesta esteestä.

## Keskittynyt verkkoympäristö

Nykyinen verkkoympäristö on nimestään huolimatta World Wide Web äärimmäisen keskittynyt. Suuret alustat monopolisoivat julkiset IP-osoitteet ja domain-järjestelmän, ja ne rajoittavat yksittäisten henkilöiden vapaata isännöintiä saavutettavuuden ja mukavuuden varjolla.

Tässä rakenteessa suurin osa tekijöistä pysähtyy domainien ja infrastruktuurin esteen eteen. Verkkosivuston voi toki rakentaa, mutta sitä ei voi näyttää maailmalle. Lopputuloksena yksilöt jäävät kuluttamaan sisältöä suurten alustojen kehyksissä, eivätkä he saa taattua oikeutta isännöidä ja ylläpitää omia ideoitaan itse.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) lähtee juuri tästä ongelmatajusta. Miten maailma muuttuisi, jos jokainen voisi yhdistää omalla tietokoneellaan suorittamansa palvelun maailmaan? Portal yhdistää paikallisen ympäristön suoraan verkkoon, ja se mahdollistaa yksittäisille henkilöille oman palvelunsa helpon julkaisemisen. Tätä varten Portalilla on seuraavat ominaisuudet.

1. Portal erottaa verkon isännöinnin ja sisällöntuotannon toisistaan. Tässä mallissa isäntä ei enää ole alustan operaattori, vaan se toimii ainoastaan yksittäisen henkilön sisällön välittäjänä. Sisällön omistaja on aina yksilö, ja Portal välittää päästä päähän salattuja yhteyksiä, mutta ei tallenna eikä hallitse yksilön dataa. Tämä tarkoittaa käytännössä, että palvelun omistusoikeus ja ansaintarakenne kuuluvat täysin sisällön tuottajalle.​

2. Portalia on helppo käyttää kaikille. Sovelluskehittäjän ei tarvitse julkaistakseen sovelluksen Portaliin erillistä monimutkaista pilvikonfiguraatiota tai palvelininfrastruktuurin osaamista. Kun SDK tuodaan projektiin ja lisätään muutama koodirivi, oma paikallinen palvelin laajenee käytännössä julkiseksi palveluksi, johon pääsee käsiksi mistä päin maailmaa tahansa.

3. Portal on täysin avoimen lähdekoodin projekti, jota ei hallitse mikään tietty keskuspalvelin tai ylläpitäjä. Kuka tahansa, jolla on julkinen IP-osoite, voi ottaa käyttöön oman Portal-instanssin ja sallia sen välittää muiden tekijöiden sisältöä. Tekijä voi vapaasti valita luottamansa Portalin tai ylläpitää omaa Portal-solmua.

## YouTube ja verkko

Tarkasteltaessa nykyisen verkon keskittymistä YouTube antaa tärkeän opetuksen. Aiemmin mediateollisuus oli keskittynyt malli, joka monopolisoi sekä sisällöntuotannon että jakelun. YouTube avasi kuitenkin sisällöntuotannon alueen yksityishenkilöille, ja se synnytti ennennäkemättömän laajuisen ekosysteemin, jossa osallistuu miljoonia tekijöitä. Kuka tahansa voi nyt olla oma lähetysasemansa yhden kameran avulla, ja sisällön monipuolisuudessa, nopeudessa ja laajuudessa perinteinen lähetysjärjestelmä ei enää pysty kilpailemaan YouTubea vastaan.

Portal laajentaa tämän vallankumouksen verkkoisännöinnin alueelle. Palauttamalla julkaisuvallan yksilöille maailmassa, jota hallitsivat suuret pilvi- ja alustayritykset, Portal tekee verkon luomisesta ja jakelusta täysin vapaata.
