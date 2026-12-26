---
id: 9c37eb84639db83d3a69282adfcbbc84
author: Rabbit Princess
title: Fem designegenskaber ved sproget Go set ud fra et system- og backend engineering-perspektiv
description: En sammenfatning af designfilosofien bag Go med fokus på hurtig native-kompilering og eksekveringsydelse, et standardbibliotek (net/http, database/sql) der fungerer uden frameworks, M:N goroutine-scheduleren og garanti for bagudkompatibilitet.
language: da
date: 2025-07-17T03:02:30.365542012Z
path: /blog/posts/why-the-go-language-zdb70b280
category: language
---

## Indledning

Et programmeringssprog er et værktøj til at skabe produkter. Det afgør ikke i sig selv en udviklers kompetenceniveau, hvilket sprog der anvendes. Ikke desto mindre kan valget af sprog og måden, hvorpå det håndteres, have en direkte indflydelse på udviklerens tankegang og faglige udviklingsretning. Navnlig er det særdeles gavnligt at bevæge sig ud over sit nuværende sprog og sammenligne det med andre, da dette udvider den tekniske horisont og styrker forståelsen for det væsentlige. I denne artikel vil jeg gennem fem aspekter redegøre for, hvorfor jeg valgte Go, og på hvilke måder sproget understøtter en udviklers faglige vækst.

## 1. Go er et sprog, der balancerer ydeevne og produktivitet.

Der eksisterer et utal af programmeringssprog i verden, og ethvert sprog rummer fordele og ulemper afhængigt af dets egenskaber.

- C tilbyder fremragende ydeevne og low-level-kontrol, men udvikleren skal selv varetage hukommelsesstyringen, og manglen på high-level-funktioner medfører lav produktivitet og vanskelig vedligeholdelse.
- C++ og Rust understøtter en bred vifte af avancerede funktioner såsom objektorientering, templates og metaprogrammering, men syntaksen er kompleks, indlæringskurven er stejl, og de langsomme kompileringstider gør dem uegnede til iterative udrulninger.
- Java og C# tilvejebringer platformsuafhængighed og stabilitet og anvendes bredt i storskalatjenester, men da de afvikles i en tung virtual machine, er udrulnings- og eksekveringsmiljøet komplekst, og ressourcekravene er høje.
- Python og Javascript er velegnede til hurtig udvikling takket være en kortfattet syntaks og et rigt økosystem, men eksekveringsydelsen er lavere, og økosystemets pålidelighed er begrænset, hvilket blotlægger strukturelle begrænsninger i storskalasystemer.

Derimod er Golang et sprog, der besidder en fremragende balance mellem ydeevne og produktivitet. Eftersom Go i lighed med C er et kompileret sprog, garanterer det en høj eksekveringsydelse, samtidig med at den hurtige kompileringshastighed muliggør en udrulningsfleksibilitet på niveau med fortolkede sprog. Med andre ord er Go et velafbalanceret sprog, der uden markante ulemper kan anvendes stabilt i de fleste miljøer.

## 2. Go forebygger cargo cult programming.

> Under anden verdenskrig anlagde de allierede en flyveplads på en ø i Stillehavet for at støtte krigsførelsen. De store mængder forsyninger og militært udstyr ændrede i væsentlig grad tilværelsen for både soldaterne og øens oprindelige befolkning. Beboerne så for første gang flyvemaskiner ankomme med fabriksfremstillet tøj, konserves og andre varer. Da krigen sluttede, blev basen forladt, og lasten ophørte med at ankomme. For at efterligne soldaterne klædte øboerne sig derfor ud som flyveledere, soldater og matroser, anlagde noget, der lignede en landingsbane, og viftede med pinde for at sende landingssignaler til flyvemaskiner. De fortsatte deres marcher i håb om, at flyene ville nedkaste last med faldskærm. Men det fly, de ventede på, kom aldrig.

Cargo cult programming betegner en udviklingspraksis, hvor man blot efterligner det ydre uden at forstå de bagvedliggende principper i koden eller teknologien. Blandt moderne udviklere, navnlig inden for webudvikling, opstår denne vane med at kopiere uden forståelse for betydningen hyppigt. Takket være frameworks såsom React, Next, Spring og Django er det blevet muligt at udvikle uden kendskab til den indre struktur, men resultatet er ofte, at selv en mindre fejl ikke kan håndteres tilstrækkeligt. Med den seneste udbredelse af AI-kodegenereringsværktøjer er en udviklingsmetode, hvor resultater blot kopieres og indsættes i stedet for selv at skrive koden eller forstå principperne, blevet endnu mere udbredt.

Go modvirker dette problem grundlæggende på sprogfilosofisk niveau. Go er ikke designet omkring frameworks, men omkring sit standardbibliotek. Udviklere kan udelukkende ved hjælp af grundlæggende biblioteker som net/http og database/sql opbygge webservere på produktionsniveau og opnår derigennem naturligt en intuition og forståelse for low-level-strukturer såsom netværk, databaser og I/O. En sådan struktur, der gør det muligt at tilegne sig et solidt fundament uden afhængighed af frameworks, danner grundlag for, at udviklere kan fortsætte med at vokse uden at miste grebet om teknologiens kerne.

## 3. Go tilbyder en stærk concurrency-model.

Moderne CPU'er udvikler sig i retning af at forøge ydeevnen ved at udnytte flere kerner parallelt snarere end ved at øge hastigheden på en enkelt kerne. Som følge heraf er concurrency, hvor et enkelt program kan behandle flere opgaver samtidigt, blevet en nødvendighed, og betydningen af sprog, der effektivt kan designe og implementere dette, vokser støt.
Go er et sprog, der er optimeret til netop dette miljø. En goroutine er en letvægtstråd stillet til rådighed af Go, som kan oprettes med en stack på blot nogle få KB, og selv tusindvis af samtidigt kørende goroutines forbruger næsten ingen systemressourcer. Go runtime fordeler effektivt utallige goroutines på tværs af OS-tråde via sin egen M:N-scheduler, og denne proces optimeres automatisk uden manuel indgriben fra udvikleren. Dermed kan udvikleren designe concurrency-logik på en sikker og konsistent måde uden kompleks synkroniseringslogik eller brugerdefineret scheduling.

Derudover understøtter Go aktivt moderne concurrency-design ved hjælp af synkroniseringsværktøjer som mutex og waitGroup samt channel og context. Takket være denne arkitektur kan udviklere uden at blive bundet af kompleks teori naturligt tilegne sig en praktisk forståelse for concurrency og parallelisme og opnå en høj grad af abstraktions- og designkompetence, der kan anvendes fra bunden.

## 4. Go er et sprog skabt og ledet af fremragende udviklere.

Go er et sprog, der blev til under ledelse af Google samt de legendariske udviklere Robert Griesemer, Rob Pike og Ken Thompson. Navnlig er disse personer ophavsmænd til Unix og sproget C samt mestre inden for compilere og systemsoftware, hvilket i sig selv bevidner Go's tekniske troværdighed.
Idet talrige Google-ingeniørers praktiske erfaringer og driftserfaring fra storskalatjenester desuden er blevet indarbejdet, har Go lige fra begyndelsen sigtet mod praktisk problemløsning og udviklet sig med en konsistent filosofi og retning.

Andre sprog skaber undertiden forvirring for deres communities og brugere som følge af brud på kompatibilitet, designændringer, ustabile licenser og uensartede økosystemer. Eksempelvis blev Python-økosystemet splittet i flere år på grund af manglende kompatibilitet mellem version 2 og 3, og efter Oracles opkøb af Java har en ustabil licenspolitik fået flere virksomheder til at tøve med at tage sproget i brug. Endvidere formår Node.js fortsat ikke at tilbyde et ensartet modulsystem, da CJS og ESM eksisterer side om side.

Derimod sætter Go konsistens og stabilitet som sine højeste værdier.
Go-teamet opretholder bagudkompatibilitet strengt og fastholder ved introduktion af nye funktioner en gradvis integrationsmetode, der sikrer, at eksisterende kode ikke kommer i konflikt hermed. Syntaksen undgår ligeledes unødvendige keywords og begrænser overdreven abstraktion, hvilket forhindrer sproget i at blive unødigt komplekst.
Desuden fremmer en ensartet officiel toolchain såsom go fmt, go mod, go build og go test, at alle Go-projekter deler samme udviklingsmiljø og struktur, mens det stærke og praktiske standardbibliotek pålideligt understøtter størstedelen af de funktioner, der kræves i praktisk udvikling, såsom webservere, filhåndtering og databaseintegration, helt uden særskilte frameworks.

## 5. Gopher er sød.

![Gopher1](/assets/images/why-golang/gopher1.png)

![Gopher2](/assets/images/why-golang/gopher2.png)

![Gopher3](/assets/images/why-golang/gopher3.webp)