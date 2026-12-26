---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Shannons grænser for channel capacity og arkitekturen bag AI-baseret Semantic Communication
description: En gennemgang af de fysiske grænser for channel capacity i Shannon-Hartley-sætningen samt Semantic Communication, hvor transmitterede data komprimeres på betydningsniveau frem for bitniveau ved hjælp af en delt knowledge base og semantic encoder/decoder.
language: da
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## Shannons lov

Dagens kommunikation har udviklet sig på grundlag af Shannons lov (Shannon's Law). Det er en teori, som fastlægger grænserne for netværkskommunikation, og de efterfølgende teknologiske bestræbelser har sigtet mod at hæve den maksimale channel capacity i nedenstående ligning. Eksempler herpå er teknologier som MIMO (Multiple Input Multiple Output). Disse teknologier udgør bestræbelser baseret på Shannons teori på at opnå en højere channel capacity.

Shannons lov udtrykkes ved følgende ligning til beregning af channel capacity.

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Disse størrelser betegner henholdsvis **Channel Capacity**, **Bandwidth** og **Signal-to-Noise Ratio**.
Udtrykt i letforståelige termer fås den **maksimale kommunikationshastighed (C)** ved at multiplicere den samlede mængde fysiske frekvensressourcer, som systemet kan anvende (B), med **effektiviteten (log₂(1 + S/N))**, der angiver, hvor mange bits information der kan overføres pr. 1 Hz af ressourcen afhængigt af signalkvaliteten (S/N).

Efter fremkomsten af denne lov for beregning af channel capacity rettede telekommunikationsindustrien sine kræfter mod at forøge channel capacity. Gennem omkring 70 år fandt størstedelen af innovationen inden for kommunikation således sted i form af forbedringer af channel capacity.

I nutiden har processeringsressourcerne imidlertid udviklet sig enormt. Kommunikationen har bevæget sig fra en tid, hvor man sendte tekst, til nu at overføre rumlige vektorer. Der er begyndt at opstå grænser for, hvor pålideligt alle disse data kan opdeles og transmitteres. Eksempelvis kan de data, som en selvkørende bil genererer, nå op på adskillige terabytes om dagen, og det er næsten umuligt for nuværende kommunikationsnetværk at håndtere dette. At søge en løsning udelukkende ved at nedlægge flere kabler og opstille flere antenner rammer økonomiske og fysiske grænser.

Således er man begyndt at forske i et paradigme, som bevæger sig væk fra det traditionelle mål om præcis transmission af samtlige bits og i stedet indfører intelligens i kommunikationen med henblik på udelukkende at overføre kontekst. (*Selve konceptet har eksisteret i flere årtier.) Denne udvikling er en følge af de seneste markante fremskridt inden for intelligente modeller samt behovet for at kommunikere stadigt større datamængder.

Dette kaldes Semantic Communication, da det drejer sig om kommunikation, hvor betydning udveksles.

## Semantic Communication

Hvor man tidligere transmitterede samtlige data, har Semantic Communication som mål udelukkende at overføre den centrale betydning deri, dvs. **konteksten**.

Dette spørgsmål blev allerede rejst i Shannon og Weavers kommunikationsmodel, hvor de inddelte kommunikationens modenhed i tre niveauer:

1. Det tekniske problem: Hvor præcist kan et symbol transmitteres? (Dette er kernen i teorien.)
2. Det semantiske problem: Hvor præcist formidler det transmitterede symbol den ønskede 'betydning'?
3. Effektivitetsproblemet: Hvor effektivt påvirker den formidlede betydning modtagerens adfærd?

Indtil nu har udviklingen inden for kommunikation i det væsentlige løst det tekniske problem, og nu påtager man sig opgaven med at adressere det semantiske problem og effektivitetsproblemet.

Forskellen mellem modenhedsniveau 1 og niveau 2 og 3 (Semantic Communication) illustreres typisk med eksemplet om et brændende hus.

Et hus står i brand.

Under det nuværende kommunikationsparadigme omdannes denne scene møjsommeligt til data og sendes som et fotografi.

I Semantic Communication sender man ikke alle data såsom "der stiger sort røg op fra vinduet, og der ses flammer", men overfører i stedet kun den centrale 'betydning': "brand opstået, øjeblikkelig udrykning påkrævet". Dette udelader bevidst unødvendig information og har til formål at få modtageren til at udføre en bestemt handling (udrykning).

Hvis der er tale om kommunikation mellem endepunkter, der besidder den samme knowledge base inden for kategorien brandvæsen, kan dette reducere den nødvendige datamængde til situationsvurdering drastisk.

Selvom den centrale encoding/decoding-logik i denne form for Semantic Communication udgør et kommunikationsparadigme, opererer den oven på application layer. På afsendersiden omdanner en semantic encoder de givne data til semantiske data, og på modtagersiden bearbejder en semantic decoder disse til et format, som den bagvedliggende kilde kan anvende. De to parter vil antage form af inferensmodeller eller lignende, som deler den samme knowledge base, hvilket muliggør kommunikation med udveksling af semantik uden overførsel af enorme datamængder.

Naturligvis hviler dette på færdigudviklingen af det eksisterende kommunikationsparadigme. Først skal det teknisk være muligt at transmittere symboler nøjagtigt, og dette modenhedsniveau er allerede opnået. Nu er den primære udfordring, hvor godt de transmitterede symboler formidler og fortolker informationens semantik, og forskningen heri er først lige begyndt.

Et kommunikationssystem baseret på semantisk kontekst afhænger dog i modsætning til det traditionelle syntaktiske kommunikationssystem af AI og lignende for sin **reliability**, hvilket indebærer en betydelig risiko for problemer. Selv med en identisk knowledge base kan der opstå forskellige fortolkninger fra modellens black box-område.

## Efterskrift

Det hævdes, at 6G (6. generations) mobilkommunikation vil anvende en sådan Semantic Communication og udvikle sig til et intelligent internetsystem, men der knytter sig spørgsmålstegn ved, hvorfor et paradigme, der opererer oven på application layer, gøres til et forskningsemne for teleoperatører. Efter min intuition består teleoperatørernes rolle i at garantere modenhedsniveau 1, hvor symboler og bits transmitteres teknisk nøjagtigt, mens selve anvendelsen af Semantic Communication allerede befinder sig inden for applikationernes domæne.

Samtidig eksisterer der også tvivl om, hvorvidt dette overhovedet kan udgøre et nyt paradigme inden for kommunikationsteknologi, som grundlæggende må bygge på reliability som kerneværdi. Jeg nærer selv denne tvivl og indtager personligt en noget skeptisk holdning.

Ikke desto mindre skriver jeg dette indlæg, fordi mobilkommunikationens næste paradigme udfolder sig i en ganske interessant form. Indførelsen af satellitinternet for at udvide channel capacity er med fremkomsten af Project Kuiper, Starlink og lignende i praksis allerede en kendsgerning, og forsøget på at overvinde de grænser, som Shannons lov sætter, på en ny måde forekom mig bemærkelsesværdigt interessant.