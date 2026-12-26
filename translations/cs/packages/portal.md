---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: otevřený relé s end-to-end šifrováním pro předávání lokálních služeb do externí sítě'
description: Tento dokument popisuje architekturu Portal, která zpřístupňuje lokální server v externím internetu prostřednictvím otevřené relé sítě s end-to-end šifrováním (E2EE), a to bez nutnosti veřejné IP adresy nebo nastavení cloudové infrastruktury.
language: cs
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI a webové stránky

Příchod AI Code assistentů, jako jsou Codex, Gemini nebo Claude code, zcela mění paradigma tvorby webových stránek. Webové stránky, které dříve mohly vzniknout pouze tehdy, když se na jejich tvorbě podílelo několik až desítky lidí, dnes může sám dokončit jediný tvůrce. To znamená, že web již není výsadou velkých organizací, ale vyvíjí se v oblast kreativních jednotlivců.

AI snížila bariéry programování a otevřela éru, v níž každý, kdo má nápad, může sám vytvořit vlastní službu. Mezi vytvořením webu a jeho zpřístupněním světu však stále existuje velká propast. Nejde přitom o technické omezení, nýbrž o umělou bariéru, kterou vytvořila struktura moderního webu.

## Centralizované webové prostředí

Moderní webové prostředí je navzdory názvu World Wide Web extrémně centralizované. Velké platformy ovládají systém veřejných IP adres a doménových jmen a pod záminkou dostupnosti a pohodlí omezují svobodné hostování jednotlivců.

V tomto uspořádání se většina tvůrců zastaví před bariérou domén a infrastruktury. Webové stránky sice dokážou vytvořit, ale nemohou je ukázat světu. Výsledkem je, že jednotlivci se omezují na konzumaci obsahu v rámci velkých platforem a nemají zaručeno právo hostovat a provozovat vlastní nápady.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) vychází přesně z tohoto problémového pohledu. Jak by se svět změnil, kdyby každý mohl spojit se světem službu spuštěnou na svém vlastním počítači? Portal propojuje lokální prostředí přímo s webem a umožňuje jednotlivcům snadno nasadit vlastní služby. Za tímto účelem Portal disponuje následujícími vlastnostmi.

1. Portal odděluje hostování webu od tvorby obsahu. Hostitel zde již nefunguje jako provozovatel platformy, nýbrž pouze jako prostředník, který předává obsah jednotlivce. Subjektem obsahu je vždy jednotlivec a Portal pouze předává end-to-end šifrované spojení; neukládá ani nekontroluje osobní data. To znamená, že vlastnictví služby a struktura odměn náleží výhradně tvůrci.

2. Portal je snadno použitelný pro každého. Vývojář aplikace nepotřebuje pro nasazení na Portal žádnou zvláštní složitou konfiguraci cloudu ani znalosti serverové infrastruktury. Stačí importovat SDK a přidat několik řádků kódu a váš lokální server se rozšíří na veřejnou službu dostupnou odkudkoli na světě.

3. Portal je zcela open source projekt, který nekontroluje žádný konkrétní centrální server ani správce. Kdokoli s veřejnou IP adresou může sám nasadit instanci Portalu a povolit jí předávat obsah jiných tvůrců. Tvůrce si může svobodně vybrat Portal, kterému důvěřuje, nebo může sám provozovat vlastní uzel Portalu.

## YouTube a web

Při zkoumání centralizace moderního webu nám YouTube nabízí důležité poučení. Dřívější mediální průmysl byl centralizovaný model, který monopolizoval jak tvorbu, tak distribuci obsahu. YouTube však otevřelo oblast tvorby obsahu jednotlivcům a vytvořilo tak ekosystém bezprecedentního rozsahu, do něhož se zapojují miliony tvůrců. Každý se může s jednou kamerou stát vysílatelem a v rozmanitosti, rychlosti a rozsahu obsahu již tradiční vysílací systémy nedokážou YouTube stíhat.

Portal tuto revoluci rozšiřuje do oblasti webového hostingu. Vrácením práva zpřístupňovat svět jednotlivcům, které dříve monopolizovaly velké cloudy a platformy, učiní tvorbu a distribuci webu zcela svobodnými.
