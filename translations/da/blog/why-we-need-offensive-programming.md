---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Hvorfor vi har brug for offensiv programmering
description: Hvordan for tidlig defensive programming fastlåser ødelagte systemformer, hvorfor AI reducerer omkostningerne ved at bygge defensive vægge, der hæmmer fremskridt, og hvordan man adskiller udforskning fra reelle liv-eller-død-invarianter.
language: da
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Defensiv programmering

Softwareudvikling har udviklet sig defensivt i årtier. Vi tilføjer tests, definerer grænseflader, adskiller ansvarsområder, bevarer bagudkompatibilitet og beskytter os mod fejl. De fleste ingeniører betragter disse vaner som grundlæggende professionel disciplin, og en stor del af denne visdom stammer fra reelle nedbrud. På det seneste spørger jeg mig dog selv, om denne vane stadig løser vores problemer, eller om den stille og roligt er blevet vores største hindring.

## Defensiv programmering og ansvar

Hvorfor vinder defensiv programmering altid inden for organisationer? Jeg mener, at en stor del af svaret er skyld.

Organisationer bryder sig ikke om at lægge væsentlige skønsmæssige beslutninger i hænderne på én person. Hvis en enkelt person træffer en beslutning, og den fejler, bliver både den pågældende ingeniør og den leder, der uddelegerede beslutningen, udsat for risiko. Procedurer føles tryggere end mennesker. Skriv nok regler, tilføj nok godkendelsestrin, og indsnævr rummet for skøn, og du får et forudsigeligt resultat, uanset hvem der sidder i stolen.

Også for ingeniøren er det rationelt at springe over vurderingen. Sig "Vi har ikke brug for denne regel her", og enhver fejl falder direkte tilbage på dig. Følg manualen, og selv et dårligt resultat bliver absorberet af processen.

Op til et vist punkt er denne reaktion forståelig. Efter et nedbrud forårsaget af en dårlig undtagelse forhindrer det at kodificere en regel, at præcis den samme fejl gentages. Problemet opstår, når vi glemmer, at risiko findes på et bredt spektrum. Hvis man anvender ensartede defensive regler på alle ændringer efter én hændelse, behandles mindre gnidninger på samme måde som katastrofale fejl. Forsvar holder op med at styre risiko og begynder at erstatte eftertanke. Hver regel gør enkeltpersoner mere beskyttet mod bebrejdelser, samtidig med at systemet bliver sværere at ændre.

## Defensiv programmering og systemets form

For tidlig forsvarsopbygning har en anden omkostning, som diskuteres sjældnere. Når vi begynder at bygge et system, kender vi ikke dets rette form endnu. Hver modulgrænse, grænseflade og opdeling af ansvar er et gæt. Hvis man bygger defensivt fra dag ét, stivner tests, abstraktioner og driftsvaner omkring det indledende gæt som beton. Når du indser, at en grænse er forkert, antager allerede for meget kode, at den er korrekt. Defensive lag beskytter en forkert form lige så loyalt, som de beskytter en rigtig.

## AI og defensive mure

Forsvar var engang dyrt. At skrive udtømmende beskyttelseskode krævede reelle ingeniørtimer, hvilket tvang teams til at vælge deres kampe og holdt kodebaserne forholdsvis slanke. Fordi man ikke kunne forsvare alt, forsvarede man det, der betød mest.

AI sænker hastigt omkostningerne ved defensiv kode. Når en grundlæggende struktur er på plads, er generering af enhedstests, opremsning af kantetilfælde, tilføjelse af inputkontroller, skrivning af fuzzere og opsætning af telemetri alle billige.

Samtidig efterlader AI-genereret kode mange subtile huller. Du kigger på en genereret funktion og undrer dig over, om den virkelig håndterede hvert tilfælde, så du beder om mere validering, flere reserveløsninger og flere beskyttelser. Hver ny logiklinje kommer indpakket i sin egen defensive mur.

Fremskridt går i stå inde i disse mure. Hvis man blokerer hver hypotetisk fejl på forhånd, bliver den kode, der faktisk driver produktet fremad, skubbet længere og længere tilbage. Man ender med velbeskyttede fragmenter inde i et program, der vokser sig tungt, er skrøbeligt at redigere og skræmmende at ændre. Ingeniører fanger sig selv bag deres egne beskyttelser, holder op med at levere og kalder den stagnation for sikkerhed.

## Offensiv programmering

Derfor taler jeg om offensiv programmering. Offensiv og defensiv er ikke rivaler; de hører til forskellige stadier i udviklingen af software.

Mens det rette design stadig er uklart, må man arbejde offensivt. Tegn grænser om, slet spekulative abstraktioner, og bryd din egen struktur, når en renere form dukker op. Når du lander på en form, der holder under reel brug, så stop med at bryde den. Beslut, hvad der virkelig ikke må få lov at fejle, og placer dine defensive lag der.

Det, der betyder noget, er at få timingen rigtig mellem de to.

## Livsvigtige problemer

At arbejde offensivt lægger igen vægt på personlig vurdering, for ingen regelbog fortæller dig, hvornår en eksisterende kontrakt må brydes.

Må jeg bryde denne API? Har nogen egentlig brug for bagudkompatibilitet her? Bør denne datalayout erstattes? Hvis denne sti fejler, hvad sker der så med brugeren?

Hvis man presser disse spørgsmål langt nok, koger de ned til ét: Er dette et livsvigtigt problem?

Jeg mener, at ingeniører bør stille det spørgsmål langt mere direkte. At miste kundemidler og ændre en intern funktionssignatur hører ikke hjemme i samme samtale. Korruption af varig tilstand er intet som at omskrive en ødelagt test. At overtræde en sikkerhedsgrænse er intet som at slette en intern wrapper-grænseflade.

Inden for store, defensive organisationer udviskes disse forskelle. Hver opgave er hastesag, og hver grænseflade er hellig. Når alt er kritisk, er intet kritisk. Hvis man alarmerer ved hver anomali, slår folk kanalen fra. Hvis man pakker hver struct ind i en grænseflade, udtrækker ingen en reel abstraktion. Hvis man befæster hver intern søm, husker ingen, hvilken grænse der faktisk beskytter systemet.

Vi må beslutte, hvad der aldrig må fejle, og hvad der må gå i stykker og blive rettet. At undgå at træffe denne beslutning for at forblive fri for bebrejdelser efterlader os ude af stand til at beskytte de få ting, der virkelig betyder noget. God ingeniørkunst handler om at skelne større risici fra mindre og om at acceptere ansvaret for at trække den grænse.
