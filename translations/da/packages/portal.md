---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: Et end-to-end-krypteret open relay, der formidler lokale services til eksterne netværk'
description: Forklarer Portal-arkitekturen, som eksponerer en lokal server mod det eksterne internet via et end-to-end-krypteret (E2EE) open relay-netværk uden behov for offentlig IP eller konfiguration af cloud-infrastruktur.
language: da
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI og websites

Fremkomsten af AI Code assistants som Codex, Gemini og Claude code er ved fuldstændigt at ændre paradigmet for website-udvikling. Websites, som tidligere krævede arbejdsdeling mellem adskillige eller endda snesevis af personer for at kunne drives, kan nu færdiggøres af en enkelt skaber alene. Dette indebærer, at internettet ikke længere udelukkende er forbeholdt store organisationer, men er ved at udvikle sig til et domæne for kreative enkeltpersoner.

AI har sænket tærsklen for programmering og åbnet en æra, hvor enhver med en idé selv kan udvikle sin egen service. Der eksisterer dog fortsat en betydelig kløft mellem det at skabe en webtjeneste og at gøre den offentligt tilgængelig for verden. Dette skyldes ikke tekniske begrænsninger, men kunstige barrierer skabt af den moderne webstruktur.

## Det centraliserede webmiljø

Det moderne webmiljø er, i modsætning til navnet World Wide Web, ekstremt centraliseret. Store platforme monopoliserer offentlige IP-adresser og domænesystemer og begrænser individets frie hosting under dække af tilgængelighed og bekvemmelighed.

Inden for en sådan struktur standses de fleste skabere af barriererne omkring domæner og infrastruktur. De er i stand til at skabe et website, men kan ikke vise det til verden. Som følge heraf er den enkelte begrænset til at forbruge indhold inden for de store platformes rammer og er ikke sikret retten til selv at hoste og drive sine idéer.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) tager sit udgangspunkt i netop denne problemstilling. Hvordan ville verden ændre sig, hvis enhver kunne forbinde en service, der kører på egen computer, direkte med resten af verden? Portal forbinder det lokale miljø direkte til internettet, så enkeltpersoner ubesværet kan udrulle deres egne services. Med henblik herpå besidder Portal følgende egenskaber:

1. Portal adskiller webhosting fra indholdsproduktion. Her fungerer værten ikke længere som en platformsoperatør, men udelukkende som en formidler, der videresender den enkeltes indhold. Indholdets ejer er altid individet selv, og Portal formidler blot en end-to-end-krypteret forbindelse uden at lagre eller kontrollere personlige data. Dette betyder, at ejerskabet og aflønningsstrukturen for servicen fuldt ud tilfalder skaberen.

2. Portal er let at anvende for alle. App-udviklere behøver ikke særskilte, komplekse cloud-konfigurationer eller kendskab til serverinfrastruktur for at udrulle på Portal. Ved blot at importere SDK'et og tilføje få linjers kode udvides den lokale server straks til en offentlig service, der er tilgængelig overalt i verden.

3. Portal er et fuldstændigt open source-projekt, som ikke kontrolleres af en bestemt central server eller administrator. Enhver med en offentlig IP-adresse kan selv udrulle en Portal-instans og tillade formidling af andre skaberes indhold. Skabere kan frit vælge en Portal, som de har tillid til, eller selv drive deres egen Portal-node.

## YouTube og internettet

Når man betragter centraliseringen af det moderne internet, giver YouTube en vigtig lektion. Historisk set var tv-branchen en centraliseret model, der monopoliserede både produktion og distribution af indhold. Men ved at åbne indholdsproduktion for enkeltpersoner skabte YouTube et økosystem af hidtil uset omfang med millioner af deltagende skabere. Enhver med blot et kamera kunne blive en tv-station, og den traditionelle tv-struktur kunne ikke længere følge med YouTube i forhold til indholdets mangfoldighed, hastighed og skala.

Portal udvider denne revolution til webhosting-domænet. Ved at tilbagelevere retten til at offentliggøre indhold til verden, som de store cloud-udbydere og platforme har monopoliseret, til enkeltpersoner, vil Portal gøre skabelsen og distributionen af webtjenester fuldstændig fri.