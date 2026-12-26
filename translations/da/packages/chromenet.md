---
id: 6e0bce9e22a4bf7d9672c59e67bcf5ec
author: Lemon Mint
title: At lære dit Go-program at tale som Chrome
description: Hvordan chromenet lader standard HTTP-klienter i Go kommunikere med internettet gennem den ægte Chromium-netværksmotor uden cgo eller en C-compiler.
language: da
date: 2026-11-09T00:00:00Z
path: /chromenet
go_package: gosuda.org/chromenet
go_repourl: https://github.com/gosuda/chromenet.git
category: network
---

Hvis man nogensinde har rejst i udlandet og bestilt kaffe med en lærebogskorrekt sætning, kender man det blik, baristaen sender en. Grammatikken er upåklagelig. Hvert eneste ord findes i ordbogen. Alligevel ved alle i caféen inden for et halvt sekund, at man kommer udefra.

Go's standard HTTP-klient lider i nogen grad af samme problem. Den udgør et fremragende udgangspunkt: pålidelig, ren og klar til seriøst arbejde umiddelbart fra begyndelsen. Når programmet kontakter en server, fremstår det imidlertid umiskendeligt som et Go-program. I de fleste tilfælde har dette ingen betydning. Ikke desto mindre er visse websteder, CDNs og testmiljøer meget opmærksomme på, hvem der henvender sig, og de reagerer ganske forskelligt afhængigt af, hvilken type klient de mener at kommunikere med.

Dette er årsagen til, at vi udviklede `gosuda.org/chromenet`. I stedet for at tilpasse Go's standardklient til at levere en acceptabel efterligning af en browser lader `chromenet` et Go-program kommunikere med nettet ved hjælp af den samme netværksmotor, som Google Chrome anvender, nemlig Chromiums egen netværkskode. Uanset om man undersøger, hvordan egne testmiljøer håndterer browsertrafik, eller kommunikerer med et websted bag et restriktivt CDN, fjerner kommunikationen gennem Chromes motor et helt lag af usikkerhed.

Det er ikke nødvendigt at omskrive applikationen for at anvende den. I koden fungerer den som en direkte drop-in replacement for `http.Transport`. Man fortsætter med at anvende `http.Client`, som man altid har gjort, mens `chromenet` håndterer den underliggende kommunikation.

For at afprøve den seneste udgivelse installeres den med `go get`:

```sh
go get gosuda.org/chromenet@v0.2.10157081033800
```

Derefter overdrages dens transport til klienten:

```go
client := http.Client{
	Transport: chromenet.NewTransport(chromenet.Options{}),
}
```

Med denne udgivelse passerer hele spektret af moderne webtrafik gennem Chromes motor. Den omfatter nu almindelige webforespørgsler, WebSocket og WebTransport. Tidligere versioner håndterede kun almindelige forespørgsler korrekt, mens WebSocket og WebTransport var erstatningsløsninger. Dette indebar, at den indledende henvendelse ved indgangen lød som Chrome, men ved skift til en anden kommunikationsform kunne identiteten blive afsløret. Denne udgivelse erstatter disse erstatningsløsninger med den ægte implementering.

Men dersom Chromiums egen netværkskode anvendes, betyder det så, at en enkel Go-build udvikler sig til et omfattende problem med en C-compiler? Heldigvis ikke. Go-koden forbliver ren Go uden behov for cgo og uden en C-compiler.

I stedet for at integrere browserkoden direkte i den binære fil afvikler `chromenet` motoren som et lille, separat program ved siden af Go-programmet. Det kan sammenlignes med at engagere en flydende lokal tolk, som følger ved ens side, frem for at forsøge at omforme sine egne stemmebånd. Eftersom motoren kører i dette separate program, kan et nedbrud i den ikke bringe tjenesten til ophør.

![Hvordan chromenet fungerer: dit Go-program retter henvendelse til et lille ledsageprogram, som afvikler Chromiums netværksmotor og kommunikerer med internettet](/assets/images/chromenet/chromenet-overview.png)

_Dit Go-program forbliver ren Go, mens et lille ledsageprogram videresender trafikken gennem Chromiums netværksmotor._

Der er heller intet ekstra at installere på arbejdsstationen eller på serverne. Motoren som binaries til Linux, macOS og Windows, på både Intel/AMD og ARM, leveres direkte i Go-modulet og verificeres før afvikling.

Levering af binaries i et modul rejser forståeligt nok spørgsmål for enhver, der lægger vægt på tillid, og vi ønskede at give et ligefremt svar. Disse binaries bygges på en reproducerbar måde ud fra en specifik Chromium-udgivelse, i øjeblikket Chromium 157, så enhver kan genopbygge dem og opnå nøjagtigt de samme bytes, og hver udgivelse attesteres af GitHub. For at holde trit med browserudviklingen uden manuelt arbejde følger et planlagt job Chromiums stable channel og opdaterer versionen automatisk, når en ny version af Chrome udgives.

## Hvad med uTLS?

Hvis man tidligere har forsøgt at få en Go-klient til at fremstå som en browser, er man sandsynligvis stødt på [uTLS](https://github.com/refraction-networking/utls). Det er et beundringsværdigt stykke arbejde: et Go-bibliotek, der gør det muligt at udforme den allertidligste besked i en sikker forbindelse, så den ligner Chrome, Firefox eller en hvilken som helst anden ønsket klient. Det er kompakt, det er skrevet i ren Go, og intet ekstra program afvikles ved siden af ens eget.

Begrænsningen ligger i, hvor langt efterligningen rækker. uTLS dækker et handshake, hvilket svarer til de første få ord i samtalen. Alt efterfølgende må man selv opbygge: HTTP/2-laget skal forbindes og justeres manuelt, HTTP/3 udgør en særskilt opgave, og WebSocket eller WebTransport kræver endnu mere integrationskode. Chrome-forudindstillingerne er desuden kopier, hvorfor nogen løbende må holde dem opdaterede, hver gang Chrome ændrer adfærd. Det kan sammenlignes med at efterligne en persons accent, mens resten af kropssproget fortsat afslører en.

`chromenet` vælger den modsatte tilgang. Den efterligner ikke Chrome; den anmoder Chromes egen motor om at varetage kommunikationen, så handshake, genbrug af forbindelser, protokolopgraderinger og transportlag alle stammer fra ét sted og udvikler sig samlet, når Chromium opdateres.

Afvejningen er redelig. uTLS er lettere og gør det muligt at udforme enhver tænkelig indledende besked, hvorimod `chromenet` medfører et hjælpeprogram på 25 MB og giver Chromes faktiske adfærd frem for en brugertilpasset variant. Såfremt man ønsker en minimal afhængighed og fuld kontrol over sit handshake, er uTLS fortsat et udmærket valg.

Ethvert design indebærer kompromiser, og vi ønsker at være åbne omkring begrænsningerne her. Det er ikke pladsbesparende at medbringe en ægte browsernetværksmotor: hver motor-binary fylder omtrent 25 MB. På macOS er de pågældende binaries ikke notarized. Og på Linux kræver systemet glibc 2.31 eller nyere. Hvis disse rammer passer til opsætningen, opnår man ægte Chrome-netværkskommunikation ved at udskifte et enkelt transportfelt.

Projektet findes på [github.com/gosuda/chromenet](https://github.com/gosuda/chromenet). Hvis man kender dets søsterprojekter i gosuda's open source-familie, `gosuda.org/hqq` og `gosuda.org/sqlite3`, vil tilgangen føles bekendt: at tage kraftfulde og omfattende komponenter fra den bredere softwareverden og gøre dem naturligt integrerbare i ren Go.

Dersom man derfor vælger uTLS, fordi ens Go-program skal fremstå som en browser, bør man afprøve `chromenet`. Den kan udgøre et velegnet alternativ til uTLS, især når behovet rækker ud over almindelige HTTPS-forespørgsler: HTTP/2, HTTP/3, WebSocket og WebTransport passerer alle gennem den samme Chrome-motor uden behov for ekstra integrationskode fra brugerens side.
