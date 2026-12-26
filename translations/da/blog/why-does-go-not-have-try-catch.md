---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Hvorfor Go valgte eksplicit error-returnering og panic-recover frem for try-catch exception throwing
description: En gennemgang af begrænsningerne i try-catch-strukturen, der overdrager ansvaret for exception handling op gennem call stacken, samt en forklaring af Gos design med eksplicit error-håndtering på kaldestedet og panic-recover forbeholdt uoprettelige tilstande.
language: da
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go understøtter bevidst ikke try-catch, men understøtter udelukkende syntaksen panic-recover. Dette har fremkaldt kritik fra talrige udviklere, som er vant til error handling via try-catch. Hvad er da årsagen til, at try-catch ikke er inkluderet? Det skyldes, at try-catch er behæftet med flere grundlæggende problemer.

## try-catch-finally

Try-catch-konstruktionen er en syntaks til håndtering af fejlsituationer og exception-situationer, som kan opstå under programmets udførelse (runtime). Endvidere anvendes finally-blokken til at angive kode, som ubetinget skal udføres, uanset om der opstår en exception eller ej.

## Error handling og ansvar

I 1980'erne og 1990'erne var error handling særdeles enkel. Fejlmeddelelserne var udelukkende af typen 'floppydisken er fuld', 'ingen floppydisk i drevet' eller 'ingen skriverettigheder til floppydisken', og tidens udviklere håndterede sådanne fejl ved at kaste (throw) dem videre til et centralt fejlhåndteringssted for fælles behandling. Under disse omstændigheder fungerede try-catch-konstruktionen effektivt.

Med tiden ændrede forholdene sig imidlertid. Forretningslogikken blev mere kompleks, databaser og transactions opstod, man blev nødt til at kalde talrige API'er over netværket og fortolke utallige request-meddelelser, og med fremkomsten af concurrency programming måtte fejl endda håndteres i andre threads end main thread.

Fejl blev så komplekse, at de ikke længere kunne håndteres ét enkelt sted, og intet enkelt sted kunne bære ansvaret for alle fejl. Netop her opstår der et alvorligt problem ved try-catch.

## Ansvarsforskydning i try-catch

Try-catch er, kort fortalt, en metode hvormed den instans, der udløser fejlen, skubber ansvaret (efterbehandlingen) for fejlens opståen over på en anden. Modtageren af dette ansvar kan være catch-blokken, den overordnede method, eller en forælder til forælderen til forælderen i hierarkiet. Med andre ord har try-catch i en verden med stadig mere omfattende og kompleks error handling valgt tilgangen: 'nogen må tage sig af det'. Betragt nedenstående kode.

```java
try {
    data = readFile("hello.txt");
    structuredData = parseData(data);
    insertDBStatus(structuredData[1]);
    startHTTPServer(structuredData[2]);
} catch (Exception e) {
    e.printStackTrace();
}
```

Problemet i ovenstående kode er, at det hverken fremgår tydeligt, hvem der er ansvarlig for at håndtere printStackTrace, eller hvilken kodelinje der har forårsaget fejlen. Jo mere logik der tilføjes i try-blokken, desto mere alvorligt bliver problemet. Paradoksalt nok blev udviklere i takt med den stigende udviklingskompleksitet afhængige af den ansvarsforskydende try-catch-konstruktion; de undlod at overveje error handling grundigt, ansvarsbevidstheden blev udvandet, og i sidste ende glemte man selve essensen af fejl- og exception handling. Hvordan har Golang da løst dette problem?

## panic, recover

En af styrkerne ved Go er tilstedeværelsen af adskillige mekanismer, der har til formål at lede udviklere bort fra uhensigtsmæssige mønstre og fremme god udviklingspraksis. panic-recover er et sådant eksempel.
​
Ved første øjekast kan panic og recover forekomme at være uden forskel fra try-catch, men de adskiller sig ved, at ansvaret ikke skubbes udad, når der opstår et problem. Når der opstår en panic i Go, bør værdien håndteres på det sted, hvor panic opstod, frem for at blive sendt videre udad. Dette pålægger udvikleren ansvaret for error handling og tilskynder til en mere indgående overvejelse af, hvor, hvem og hvordan fejlen skal håndteres. På denne måde bevares brugerens autonomi, samtidig med at der gives rum til omtanke.

Desuden kan valget af ordet panic betragtes som særligt velvalgt: i modsætning til try-recover lægger panic-recover alene gennem ordvalget et pres på udvikleren om kun at anvende det i åbenlyse fejlsituationer og ikke til almindelige exception-tilstande. Følgelig undgår udviklere naturligt at misbruge recover og anvender det kun, hvor det er nødvendigt. Dette bidrager i væsentlig grad til at skrive koncis kode i Go.