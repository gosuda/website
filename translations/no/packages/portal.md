---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: en ende-til-ende-kryptert åpen relé som videreformidler lokale tjenester til eksterne nettverk'
description: Dette dokumentet beskriver Portal-arkitekturen, som gjør det mulig å eksponere en lokal server for det åpne internett via et ende-til-ende-kryptert (E2EE) åpent relénettverk, uten behov for offentlig IP-adresse eller oppsett av skyinfrastruktur.
language: "no"
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI og nettsteder

Fremveksten av AI-kodeassistenter som Codex, Gemini og Claude Code endrer fullstendig paradigmet for nettstedsutvikling. Tidligere måtte et nettsted som krevde alt fra noen få til flere titalls personer med arbeidsdeling, mens det nå er blitt mulig for én enkelt skaper å fullføre det alene. Dette innebærer at nettet ikke lenger er forbeholdt store organisasjoner, men utvikler seg til et domene for kreative enkeltpersoner.

AI har senket terskelen for programmering og åpnet en tid der enhver med en idé kan prøve å bygge sin egen tjeneste. Likevel finnes det fortsatt et betydelig gap mellom det å bygge nettet og det å gjøre det tilgjengelig for verden. Dette skyldes ikke en teknisk begrensning, men en kunstig barriere skapt av den moderne nettstrukturen.

## Det sentraliserte nettmiljøet

Det moderne nettmiljøet er, til tross for navnet World Wide Web, svært sentralisert. Store plattformer har monopol på offentlige IP-adresser og domenesystemet, og begrenser enkeltpersoners frie hosting under påskudd av tilgjengelighet og bekvemmelighet.

I en slik struktur stopper de fleste skapere opp foran barrierene for domener og infrastruktur. De kan lage et nettsted, men ikke vise det til verden. Som en konsekvens begrenser enkeltpersoner seg til å konsumere innhold innenfor store plattformers rammer, og de får ikke garantert retten til å være vert for og drive sine egne idéer.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) tar utgangspunkt i nettopp denne problemstillingen. Hva ville skje med verden om alle kunne koble tjenester som kjører på egen datamaskin til omverdenen? Portal kobler det lokale miljøet direkte til nettet, slik at enkeltpersoner enkelt kan distribuere sine egne tjenester. For å oppnå dette har Portal følgende egenskaper.

1. Portal skiller nettets hosting fra innholdsproduksjonen. Verten fungerer her ikke lenger som en plattformoperatør, men kun som en formidler som videresender enkeltpersoners innhold. Ansvaret for innholdet ligger alltid hos enkeltpersonen, og Portal videreformidler kun en ende-til-ende-kryptert forbindelse uten å lagre eller kontrollere personens data. Dette innebærer at eierskapet til tjenesten og strukturen for avkastning tilfaller skaperen fullt ut.

2. Portal er enkel for alle å bruke. Apputviklere trenger ikke særskilt kunnskap om komplekse skytjenester eller serverinfrastruktur for å distribuere til Portal. Ved å importere en SDK og legge til noen få linjer med kode, utvides den lokale serveren umiddelbart til en offentlig tjeneste som kan nås fra hvor som helst i verden.

3. Portal er et fullstendig åpen kildekode-prosjekt som ikke kontrolleres av en sentral server eller administrator. Enhver med en offentlig IP-adresse kan distribuere en egen Portal-instans og tillate den å videreformidle andre skaperes innhold. Skaperen kan fritt velge en Portal som vedkommende har tillit til, eller drive sin egen Portal-node.

## YouTube og nettet

Når man ser på sentraliseringen av det moderne nettet, gir YouTube en viktig lærdom. Tidligere var mediebransjen en sentralisert modell der både produksjon og distribusjon av innhold var monopolisert. YouTube åpnet imidlertid for at enkeltpersoner kunne produsere innhold, og skapte dermed et økosystem uten sidestykke, med millioner av skapere. Enhver kan nå bli en kringkaster med bare ett kamera, og når det gjelder mangfold, hastighet og omfang, kan det tradisjonelle kringkastingssystemet ikke lenger måle seg med YouTube.

Portal utvider denne revolusjonen til området for webhosting. Ved å gi enkeltpersoner tilbake retten til å publisere i en verden som tidligere var dominert av store skyer og plattformer, vil Portal gjøre skaping og distribusjon på nettet fullstendig fritt.
