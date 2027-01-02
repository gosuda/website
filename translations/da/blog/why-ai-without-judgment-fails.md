---
id: 9a41d8c27e354b6fa1902c4d8e71b305
author: gosunuts
title: Hvorfor AI uden dømmekraft fejler
description: Hvorfor stærkere kodningsmodeller forstærker defensiv overdimensionering og redundant validering, og hvorfor automatiserede arbejdsgange ikke kan erstatte menneskelig arkitektonisk vurdering af, hvad der skal fjernes.
language: da
date: 2026-04-13T11:25:00Z
path: /blog/posts/why-ai-without-judgment-fails-z9a41d8c2
category: members
---

## Oversigt

De fleste udviklere, der programmerer med AI, gennemgår den samme cyklus. Til at begynde med stiger produktiviteten markant. Funktioner falder hurtigt på plads, og gentagne opgaver forsvinder. Efter nogle uger ændrer stemningen sig dog. Kodebasen udvikler sig til et labyrintisk system, og jeg indser, at AI ikke længere hjælper mig med at bygge noget. Jeg arbejder på fuld tid med at rydde op efter den kode, som modellen har genereret.

Det mærkelige er, at AI skriver kode, der er lokalt korrekt. Dens inputvalidering er grundig, hver undtagelsessti er håndteret, og kanttilfælde er dækket i detaljer. Alligevel driver et system, der er samlet af alle disse lokalt korrekte dele, stadig af kurs.

## Paradokset med stærkere modeller

Læg mærke til, hvad der ophobes i en kodebase bygget med AI. Hvert lag tilføjer sine egne defensive kontroller, og identisk validering gentages ved hver kaldgrænse. Data konverteres fra én form til en anden uden nogen tydelig grund. Før længe består størstedelen af koden blot af indpakning og udpakning, forbehandling og efterbehandling. På det tidspunkt holder systemet ikke blot op med at være komplekst, men bliver til et uvedligeholdeligt rod.

Stærkere modeller gør dette værre. En mere kapabel model husker flere kanttilfælde, opfinder flere usandsynlige fejltilstande og skriver mere kode for at beskytte mod alle disse.

Man går ofte ud fra, at ekstra defensiv logik gør software sikrere. I praksis er placeringen langt vigtigere end mængden. Når den samme kontrol findes i fire forskellige lag, begynder hvert lag at gøre sig lidt forskellige antagelser om, hvad der allerede er valideret. Hver komponent kontrollerer sine naboer, og når noget endelig går i stykker i produktion, er der ingen, der ejer invarianten.

## Kontrollens illusion

Over for dette rod forsøger mange ingeniører at løse problemet med strammere automatisering: orkestreringslag, multiagent-opsætninger, prompt-kæder og testdrevne verifikationsløkker.

Udefra ser det rigoristisk ud. Der findes en defineret arbejdsgang og en automatiseret kontrolport. Inde i koden er intet grundlæggende ændret. En automatiseret procedure har taget en designbeslutnings plads. Ingen spørger længere, om selve strukturen giver mening; man kontrollerer blot, om ændringen bestod pipelinen.

Man kan ikke rette en defekt struktur ved at tilføje mere proces omkring den. Tests fortæller, om et output stemmer overens med en specifikation, men siger intet om, hvorvidt kodebasen er sund. Agenter håndhæver overfladisk konsistens uden at forstå, hvorfor dataene flyder, som de gør.

Værre er det, at en grøn pipeline skjuler forfaldet. Beståede tests og pæne indpakningsgrænseflader giver alle følelsen af, at kompleksiteten er under kontrol, mens opblæsningen under overfladen fortsat vokser.

## Hvor den menneskelige dømmekraft befinder sig

Det afgørende er at trække en klar grænse mellem, hvad der hører til værktøjet, og hvad der hører til menneskelig dømmekraft. At vurdere et design betyder at spore, hvordan data faktisk bevæger sig gennem systemet, og at estimere, hvad dagens genvej vil koste at vedligeholde om seks måneder.

Det spørgsmål, der er værd at stille, er sjældent "Hvorfor bør vi tilføje dette?" Det er derimod "Hvorfor bør vi slette dette?" og "Har vi overhovedet brug for dette?" Disse spørgsmål har ingen ren tjekliste som svar, og det er udmattende at foretage sådanne nedskæringer. Proces og metodologi bliver ofte en måde at undgå dette ubehag på.

Strukturel kvalitet kan ikke outsources. At fange den subtile fornemmelse af, at et modul får den forkerte form, og at skære kode væk, selv når testene allerede består, er stadig en persons opgave. Jo mere vi automatiserer kodegenerering, desto mere afhænger en kodebases overlevelse af, hvem der stadig er villig til at træffe disse beslutninger.
