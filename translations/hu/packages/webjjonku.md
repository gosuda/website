---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Helyi MCP Hub webes AI-kliensek számára'
description: Egy Go nyelven írt MCP-szerver (gosuda.org/webjjonku), amely egyetlen, állandó végponton keresztül csatolja a helyi tárolókat és shell-környezeteket a Gemini Web, a ChatGPT Web és a HTTP MCP kliensekhez.
language: hu
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web és ChatGPT Web egyetlen, stabil HTTPS-végpontot igényel. A helyi szoftverfejlesztési munka ritkán statikus; a mérnökök folyamatosan mozognak tárolók, ágak és shell-környezetek között. A legtöbb helyi Model Context Protocol (MCP) eszköz minden kódbázishoz külön szervert követel meg, vagy a fókusz váltásakor ismételt összekötő-újrakonfigurálást. A `gosuda.org/webjjonku` egyetlen Go bináris állománnyal szünteti meg ezt a súrlódást, amely szétválasztja a tartós szervert az egyes projektkönyvtáraktól. Nem igényel böngészőautomatizálást.

Minden profil (`work`, `personal` vagy `default`) egyetlen háttérben futó Hub-ot indít, amelyet egyszer regisztrálnak az MCP-kliensben. Bármely terminálfülön a `webjjonku up` parancs helyi IPC-n keresztül csatolja az aktuális könyvtárat, és továbbítja annak környezeti shell-környezetének memóriabeli pillanatfelvételét (`direnv`, `mise`, `AWS_PROFILE` és hasonló helyi konfiguráció). Több tároló is megoszthat egy végpontot könyvtáraliasokon keresztül, például `api/` és `web/` néven. Az egyes csevegések önállóan őrzik meg projektkiválasztásaikat és az opcionális, leválasztott Git-munkafáikat. A `Ctrl-C` lenyomása azonnal leválasztja az adott mappát, és elveti annak környezeti pillanatfelvételét, miközben a szomszédos csatolások érintetlenek maradnak.

```bash
# Terminal 1: az API-tároló csatolása a work profilhoz
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: a webes tároló csatolása ugyanehhez a Hub-hoz
cd ~/work/web && webjjonku up --profile work --name web
```

## Távoli hozzáférés és elkülönítés

A loopback socketek hosztolt webes kliensekről nem érhetők el, ezért a `webjjonku` a Hub-ot három szállítási móddal teszi elérhetővé HTTPS-en keresztül. A Portal (`--tunnel portal`) használatakor minden profil dedikált HTTPS-eredetet kap, amelyet OAuth 2.1 vagy Bearer hitelesítés véd, és a kiosztott hosztnév külső szerver nélkül is megmarad az újraindítások között. Az saját domainnel rendelkező csapatok a `webjjonku relay` szolgáltatást Caddy, Nginx, Fly.io vagy Cloud Run mögött üzemeltethetik; a relay mód szabványos OAuth- vagy Bearer-végpontokat, valamint hitelesítés nélküli egyéni összekötőkhöz szánt Magic Link URL-eket szolgáltat. Ha a Caddy, az Nginx vagy a Tailscale Serve már lezárja a TLS-t a helyi szolgáltatásoknál, elegendő egy alútvonalat közvetlenül a Hub-hoz továbbítani.

A profilok szétválasztják a portokat, hitelesítő adatokat, tartós jegyzeteket, auditnaplókat és az engedélyezett Git-commit e-mail-címeket. Ha egy `.webjjonku-profile` fájlt helyezünk el egy szülőkönyvtárban, minden beágyazott tároló automatikusan megörökli a megfelelő profilt. Mielőtt bármely eszköz végrehajtódik, a Hub érvényesíti az írásvédett, shell- és Git push szabályokat, a fájlhozzáférést pedig a csatolt könyvtárakra korlátozza. Az érzékeny tokenek redakción esnek át, mielőtt a válaszok elhagynák a gazdagépet, a tömör tevékenységnaplók pedig közvetlenül a származási terminálfülre streamelődnek. A kimenet redakciója soha nem helyettesíti a hozzáférés-vezérlést, ezért csak azokat a könyvtárakat és környezeteket csatolja, amelyeket szándékosan kívánja megosztani.

## Eszközök és telepítés

A Hub 32 mérnöki eszközt biztosít: keresztbe tartó tárolókeresést, íráskor validált, sorcímkézett atomi szerkesztéseket, soron belüli nyelvi szerver diagnosztikát, Git-diff ellenőrzőpontokat, valamint artefaktum-kiszervezést, amely megakadályozza, hogy a részletes parancskimenetek telítsék a modell kontextusát. Előre fordított csomagok Linuxra, macOS-re és Windowsra elérhetők a [GitHub Releases](https://github.com/gosuda/webjjonku/releases) oldalon. Forrásból történő fordításhoz telepítsen Go 1.27.5 vagy újabb verziót, majd indítson korlátozott, csak olvasható munkamenetet:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentáció

- **GitHub-tároló**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Első lépések**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Rendszerprompt-útmutató**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Architektúra és biztonság**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Eszközök és Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI- és relay-referencia**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
