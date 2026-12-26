---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: a helyi szolgáltatásokat külső hálózatra továbbító, végpontok közötti titkosítású nyílt átjátszó'
description: Ez a szakasz a Portal architektúrát ismerteti, amely a helyi szervert nyilvános IP-cím vagy felhőinfrastruktúra-beállítás nélkül, végpontok közötti titkosítással (E2EE) védett nyílt relé-hálózaton keresztül teszi elérhetővé a külső internet számára.
language: hu
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## MI és a weboldalak

A Codex, a Gemini, a Claude Code és más AI-alapú kódasszisztensek megjelenése teljesen megváltoztatja a weboldal-készítés paradigmáját. Korábban néhány embertől akár tucatnyi emberig terjedő munkamegosztás volt szükséges ahhoz, hogy egy weboldal szolgáltatást nyújthasson, ma viszont egyetlen alkotó is képes teljes egészében egyedül elkészíteni azt. Ez azt jelzi, hogy a web már nem a nagy szervezetek kizárólagos birtoka, hanem egyre inkább a kreatív egyének területévé fejlődik.

Az AI csökkenti a programozás akadályait, és olyan korszakot nyitott meg, amelyben bárki, akinek van egy ötlete, közvetlenül elkészítheti saját szolgáltatását. Mindazonáltal a webes alkalmazás elkészítése és a nyilvánosságra hozatala között továbbra is jelentős szakadék húzódik. Ez nem technikai korlát, hanem a mai webes struktúra által létrehozott mesterséges akadály.

## A központosított webes környezet

A mai webes környezet a World Wide Web elnevezéssel ellentétben rendkívül központosított. A nagy platformok monopolizálják a nyilvános IP- és domain-rendszert, és a hozzáférhetőségre és kényelemre hivatkozva korlátozzák az egyének szabad tárhelyezését.

Ebben a struktúrában a legtöbb alkotó a domainek és az infrastruktúra akadályainál megtorpan. Weboldalt készíthet, de nem tudja megmutatni a világnak. Ennek eredményeképpen az egyén csupán a nagy platformok keretein belül fogyaszt tartalmat, és nem részesül abban a jogban, hogy saját ötleteit közvetlenül tárhelyezze és üzemeltesse.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

A [Portal](https://github.com/gosuda/portal) éppen ebből a problémafelismerésből indul ki. Mi változna meg a világban, ha bárki össze tudná kapcsolni a saját számítógépén futtatott szolgáltatást a külvilággal? A Portal a helyi környezetet közvetlenül a webhez kapcsolja, így az egyének könnyedén telepíthetik saját szolgáltatásaikat. E célból a Portal a következő jellemzőkkel rendelkezik.

1. A Portal szétválasztja a webes tárhelyezést és a tartalomkészítést. Ebben a szerepkörben a házigazda már nem platformszolgáltató, hanem kizárólag az egyéni tartalmakat közvetítő továbbító. A tartalom főszereplője mindig az egyén, a Portal pedig csupán végpontok közötti titkosított kapcsolatot közvetít, nem tárolja és nem kontrollálja az egyén adatait. Ez egyúttal azt jelenti, hogy a szolgáltatás tulajdonjoga és a bevételi szerkezet teljes egészében az alkotót illeti meg.

2. A Portal mindenki számára könnyen használható. Az alkalmazásfejlesztőknek a Portalra történő telepítéshez nincs szükségük bonyolult felhőbeállításra vagy szerverinfrastruktúra-ismeretre. Elegendő importálniuk egy SDK-t és néhány sor kódot hozzáadniuk, és a saját helyi szerverük máris a világ bármely pontjáról elérhető nyilvános szolgáltatássá bővül.

3. A Portal teljes mértékben nyílt forráskódú projekt, amelyet nem irányít sem egyetlen központi szerver, sem valamely adminisztrátor. Bármely nyilvános IP-címmel rendelkező személy közvetlenül telepíthet Portal-példányt, és engedélyezheti, hogy az továbbítsa más alkotók tartalmait. Az alkotó szabadon választhatja ki a megbízható Portalt, vagy saját Portal-csomópontot is üzemeltethet.

## YouTube és a web

A mai web központosodásának vizsgálatakor a YouTube fontos tanulságot kínál. A korábbi médiaipar a tartalomgyártást és a terjesztést egyaránt monopolizáló, központosított modell volt. A YouTube azonban az tartalomkészítés területét megnyitotta az egyének előtt, és ezzel több millió alkotó részvételével működő, korábban nem látott méretű ökoszisztémát hozott létre. Bárki egyetlen kamerával műsorszolgáltatóvá válhat, és a tartalmak sokszínűségében, sebességében és méretében a hagyományos médiarendszer már nem tudott lépést tartani a YouTube-bal.

A Portal ezt a forradalmat a webes tárhelyezés területére terjeszti ki. Azáltal, hogy a nagy felhőszolgáltatók és platformok monopóliumában lévő nyilvánosságra hozatali jogot visszaadja az egyéneknek, a webes alkotást és terjesztést teljes mértékben szabaddá teszi.
