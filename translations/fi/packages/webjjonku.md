---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Paikallinen MCP Hub Web AI Clients -asiakkaille'
description: Go-pohjainen MCP-palvelin (gosuda.org/webjjonku), joka liittää paikalliset tietovarastot ja shell-ympäristöt Gemini Web-, ChatGPT Web- ja HTTP MCP -asiakkaisiin yhden pysyvän päätepisteen kautta.
language: fi
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web ja ChatGPT Web odottavat yhtä vakaata HTTPS-päätepistettä. Paikallinen ohjelmistotyö on harvoin paikallaan: insinöörit liikkuvat jatkuvasti repositorioiden, haarojen ja shell-ympäristöjen välillä. Useimmat paikalliset Model Context Protocol (MCP) -työkalut vaativat erillisen palvelimen jokaiselle koodikannalle tai toistuvaa liittimen uudelleenkonfigurointia aina, kun työn kohde vaihtuu. `gosuda.org/webjjonku` poistaa tämän haitan yhdellä Go-binäärillä, joka erottaa pysyvän palvelimen yksittäisistä projektihakemistoista. Se ei vaadi selainautomaatiota.

Jokainen profiili (`work`, `personal` tai `default`) käyttää yhtä taustalla toimivaa Hubia, joka rekisteröidään MCP-asiakasohjelmaan kerran. Mistä tahansa pääteikkunasta `webjjonku up` liittää nykyisen hakemiston paikallisen IPC:n kautta ja lähettää muistissa olevan tilannekuvan sen ympäröivästä shell-ympäristöstä (`direnv`, `mise`, `AWS_PROFILE` ja vastaava paikallinen määritys). Useat repositoriot voivat jakaa yhden päätepisteen hakemistoaliasten, kuten `api/` ja `web/`, kautta. Erilliset keskustelut säilyttävät itsenäiset projektivalinnat ja valinnaiset irrotetut Git-worktreet. `Ctrl-C`-painikkeen painaminen irrottaa kyseisen kansion ja hylkää sen ympäristötilannekuvan välittömästi, kun viereiset liitokset jäävät koskemattomiksi.

```bash
# Pääte 1: liitä API-repositorio work-profiiliin
cd ~/work/api && webjjonku up --profile work --name api

# Pääte 2: liitä web-repositorio samaan Hubiin
cd ~/work/web && webjjonku up --profile work --name web
```

## Etäkäyttö ja eristäminen

Loopback-socketit jäävät isännöityjen verkkoasiakkaiden ulottumattomiin, joten `webjjonku` tarjoaa Hubin HTTPS-yhteyden kautta kolmen siirtotilan avulla. Portal-tilassa (`--tunnel portal`) jokainen profiili saa oman HTTPS-lähteen, jota suojaa OAuth 2.1- tai Bearer-todennus, ja määritetty isäntänimi säilyy uudelleenkäynnistysten yli ilman ulkoista palvelinta. Omaa verkkotunnusta käyttävät tiimit voivat isännöidä `webjjonku relay` -palvelua Caddyn, Nginxin, Fly.io:n tai Cloud Runin takana; relay-tila tarjoaa tavalliset OAuth- tai Bearer-päätepisteet sekä Magic Link -URL-osoitteet ilman todennusta vaativille mukautetuille liittimille. Jos Caddy, Nginx tai Tailscale Serve päättää jo TLS-yhteyden paikallisille palveluille, riittää alipolun välittäminen suoraan Hubiin.

Profiilit erottavat toisistaan portit, tunnistetiedot, pysyvät muistiinpanot, tarkastuslokit ja sallitut Git-commit-sähköpostiosoitteet. Kun `.webjjonku-profile`-tiedosto sijoitetaan ylemmän tason hakemistoon, jokainen sisäkkäinen repositorio perii oikean profiilin automaattisesti. Ennen kuin mikään työkalu suoritetaan, Hub valvoo vain luku -, shell- ja Git push -käytäntöjä ja rajoittaa tiedostojen käytön liitettyihin hakemistoihin. Arkaluonteiset tunnisteet peitetään ennen kuin vastaukset poistuvat isännältä, ja tiiviit toimintalokit striimataan suoraan alkuperäiseen pääteikkunaan. Tulosteen peittäminen ei koskaan korvaa pääsynhallintaa, joten liitä vain ne hakemistot ja ympäristöt, jotka aiot paljastaa.

## Työkalut ja asennus

Hub tarjoaa 32 insinöörityökalua: repositorioiden välisen haun, rivitunnisteilla varustetut atomiset muokkaukset, jotka validoidaan ennen kirjoittamista, upotetut kielipalvelindiagnostiikat, Git diff -tarkistuspisteet sekä artefaktien ulosvienti, joka estää runsassanaisen komentotulosteen täyttämästä mallin kontekstia. Valmiit paketit Linuxille, macOS:lle ja Windowsille ovat saatavilla [GitHub Releases](https://github.com/gosuda/webjjonku/releases) -sivulla. Lähdekoodista kääntämiseksi asenna Go 1.27.5 tai uudempi ja käynnistä rajoitettu vain luku -istunto:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentaatio

- **GitHub-repositorio**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Aloitus**: [englanti](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **System Prompt -opas**: [englanti](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arkkitehtuuri ja tietoturva**: [englanti](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Työkalut ja Hashline v2**: [englanti](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI- ja relay-viiteopas**: [englanti](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
