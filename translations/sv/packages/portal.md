---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: en end-to-end krypterad öppen relä som vidarebefordrar lokala tjänster till externa nätverk'
description: Denna text beskriver Portal-arkitekturen, som exponerar en lokal server för det externa internet utan statisk offentlig IP-adress eller molninfrastrukturkonfiguration, via ett öppet relänätverk med ände-till-ände-kryptering (E2EE).
language: sv
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI och webbplatser

Framväxten av AI-kodassistenter som Codex, Gemini och Claude Code förändrar helt paradigmet för webbplatsutveckling. Tidigare krävdes att några till tiotals personer arbetade i arbetsfördelning för att kunna driva en webbplats, medan en enskild skapare nu kan slutföra den på egen hand. Detta innebär att webben inte längre är förbehållen stora organisationer, utan håller på att utvecklas till ett område för kreativa individer.

AI har sänkt trösklarna för programmering och öppnat en era där vem som helst, så länge man har en idé, kan skapa sin egen tjänst. Men det finns fortfarande ett stort gap mellan att skapa en webbplats och att göra den offentlig för världen. Detta beror inte på någon teknisk begränsning, utan på en konstgjord barriär som den moderna webbstrukturen har skapat.

## Den centraliserade webbmiljön

Den moderna webbmiljön är, trots sitt namn World Wide Web, extremt centraliserad. Stora plattformar monopoliserar offentliga IP-adresser och domänsystem och begränsar individers fria hosting under förevändning av tillgänglighet och bekvämlighet.

I en sådan struktur stannar de flesta skapare upp inför barriärerna för domäner och infrastruktur. De kan skapa en webbplats, men inte visa den för världen. Som följd är individen begränsad till att enbart konsumera innehåll inom ramen för de stora plattformarna, utan att ha garanterad rätt att själv hosta och driva sina idéer.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) utgår från just denna problemmedvetenhet. Hur skulle världen förändras om vem som helst kunde ansluta en tjänst som körs på sin egen dator till världen? Portal kopplar lokala miljöer direkt till webben och gör det möjligt för individer att enkelt distribuera sina egna tjänster. För detta ändamål har Portal följande egenskaper.

1. Portal separerar webbens hosting från innehållsproduktion. Här fungerar värden inte längre som en plattformsoperatör, utan enbart som en förmedlare som vidarebefordrar individens innehåll. Innehållets huvudsakliga ansvariga är alltid individen, och Portal förmedlar endast ende-till-ände-krypterade anslutningar utan att lagra eller kontrollera individens data. Detta innebär i praktiken att äganderätten till tjänsten och ersättningsstrukturen helt tillfaller skaparen.

2. Portal är enkel för vem som helst att använda. App-utvecklare behöver inga separata, komplexa molninställningar eller kunskaper om serverinfrastruktur för att distribuera via Portal. Genom att importera en SDK och lägga till några rader kod expanderas den lokala servern omedelbart till en publik tjänst som kan nås från var som helst i världen.

3. Portal är ett helt öppet källkodsprojekt som inte kontrolleras av någon central server eller administratör. Vem som helst med en offentlig IP-adress kan distribuera en egen Portal-instans och tillåta den att vidarebefordra andra skapares innehåll. Skaparen kan fritt välja en Portal som den litar på, eller driva sin egen Portal-nod.

## YouTube och webben

När man undersöker den moderna webbens centralisering ger YouTube en viktig lärdom. Den traditionella mediebranschen var en centraliserad modell som monopoliserade både produktion och distribution av innehåll. YouTube öppnade dock produktionen av innehåll för enskilda individer, vilket skapade ett ekosystem i en oöverträffad skala där miljontals skapare deltar. Var och en kan bli en egen TV-kanal med en enda kamera, och i fråga om innehållets mångfald, hastighet och omfattning kan det traditionella TV-systemet inte längre hålla jämna steg med YouTube.

Portal utvidgar denna revolution till webbhosting. Genom att återlämna rätten att publicera till individer från en värld som tidigare dominerades av stora molntjänster och plattformar kommer Portal att göra skapandet och distributionen av webben fullständigt fri.
