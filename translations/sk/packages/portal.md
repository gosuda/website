---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: otvorené end-to-end šifrované reléové riešenie, ktoré sprostredkúva lokálne služby do externej siete'
description: Tento článok opisuje architektúru Portal, ktorá sprístupňuje lokálny server vonkajšiemu internetu prostredníctvom otvorenej reléovej siete s koncovým šifrovaním (E2EE), a to bez verejnej IP adresy alebo nastavenia cloudovej infraštruktúry.
language: sk
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI a webové stránky

Nástup AI asistentov na programovanie, ako sú Codex, Gemini a Claude Code, zásadne mení paradigmu tvorby webových stránok. Kedysi bolo potrebné, aby webovú stránku, ktorá dnes môže existovať, vytvárali a poskytovali niekoľkí až desiatky ľudí v rámci rozdelenej práce, dnes ju však dokáže dokončiť jediný tvorca sám. To znamená, že web sa už nestáva výsadou veľkých organizácií, ale vyvíja sa do sféry kreatívnych jednotlivcov.

AI znižuje bariéry programovania a otvorila éru, v ktorej môže každý, kto má nápad, vytvoriť vlastnú službu. Medzi tvorbou webu a jeho sprístupnením svetu však stále existuje výrazná medzera. Nejde pritom o technické obmedzenie, ale o umelú bariéru, ktorú vytvorila štruktúra súčasného webu.

## Centralizované webové prostredie

Súčasné webové prostredie je napriek názvu World Wide Web extrémne centralizované. Veľké platformy monopolizujú verejné IP adresy a systém domén a pod zámienkou prístupnosti a pohodlia obmedzujú slobodný hosting pre jednotlivcov.

V takejto štruktúre sa väčšina tvorcov zastaví pred bariérami domén a infraštruktúry. Webovú stránku síce môžu vytvoriť, no nemôžu ju ukázať svetu. Výsledkom je, že jednotlivec sa obmedzuje na konzumáciu obsahu v rámci veľkých platforiem a nemá zaručené právo hostiť a prevádzkovať vlastné myšlienky priamo.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) vychádza práve z tohto problému. Čo sa zmení vo svete, ak môže každý pripojiť službu spustenú na svojom počítači k svetu? Portal pripája lokálne prostredie priamo k webu a umožňuje jednotlivcom jednoducho nasadiť vlastné služby. Na tento účel má Portal nasledujúce vlastnosti.

1. Portal oddeľuje hosting webu od tvorby obsahu. Hostiteľ tu už nie je poskytovateľ platformy, ale funguje len ako prostredník, ktorý prenáša obsah jednotlivca. Subjektom obsahu je vždy jednotlivec a Portal iba sprostredkúva end-to-end šifrované spojenie, pričom neukladá ani nekontroluje údaje jednotlivca. To zároveň znamená, že vlastníctvo služby a štruktúra odmeňovania plne patria tvorcovi.​

2. Portal môže ľahko používať každý. Vývojári aplikácií nepotrebujú na nasadenie do Portalu žiadne zložité konfigurácie cloudu ani znalosti serverovej infraštruktúry. Stačí importovať SDK a pridať niekoľko riadkov kódu a ich lokálny server sa stane verejnou službou dostupnou odkiaľkoľvek na svete.

3. Portal je úplne open-source projekt, ktorý nekontroluje žiadny centrálny server ani správca. Ktokoľvek s verejnou IP adresou môže sám nasadiť inštanciu Portalu a povoliť jej sprostredkovanie obsahu iných tvorcov. Tvorca si môže slobodne vybrať Portal, ktorému dôveruje, alebo môže prevádzkovať vlastný uzol Portalu.

## YouTube a web

Pri skúmaní centralizácie súčasného webu nám YouTube poskytuje dôležité ponaučenie. Tradičný mediálny priemysel bol centralizovaným modelom, ktorý monopolizoval tvorbu aj distribúciu obsahu. YouTube však otvoril oblasť tvorby obsahu jednotlivcom, čím vytvoril ekosystém bez precedensu, v ktorom sa zúčastňujú milióny tvorcov. Každý sa s jednou kamerou môže stať vysielateľom a v rozmanitosti, rýchlosti a rozsahu obsahu už tradičný televízny systém nedokáže YouTube dobehnúť.

Portal rozširuje túto revolúciu do oblasti webového hostingu. Vrátením práva zverejňovať obsah svetu jednotlivcom, ktoré dovtedy ovládali veľké cloudy a platformy, prinesie úplnú slobodu tvorby a distribúcie webu.
