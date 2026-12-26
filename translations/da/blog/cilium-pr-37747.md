---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'Cilium-fortællingen: En bemærkelsesværdig forbedring af netværksstabiliteten gennem en lille kodeændring'
description: En nærmere gennemgang af, hvordan en enkelt lille kodeændring i Cilium-projektet markant forbedrede stabiliteten af LRU-baseret NAT-forbindelseshåndtering.
language: da
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Indledning

For nylig gennemgik jeg en PR til Cilium-projektet fra en tidligere kollega.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Selve ændringen (fraregnet testkoden) er beskeden og består blot i tilføjelsen af en enkelt `if`-sætning. Ikke desto mindre har denne ændring haft en overordentlig stor indvirkning, og fordi det forekommer mig personligt fascinerende, at en enkel idé kan yde et så væsentligt bidrag til systemstabiliteten, ønsker jeg at fremstille dette tilfælde på en måde, der også er letforståelig for læsere uden specialistviden inden for netværksteknologi.

## Baggrundsviden

Hvis der findes et moderne hverdagsredskab, der er lige så vigtigt som smartphonen, er det formodentlig en Wi-Fi-router. En Wi-Fi-router kommunikerer med enheder via kommunikationsstandarden Wi-Fi og fungerer ved at dele sin offentlige IP-adresse, således at flere enheder kan anvende den. Det teknisk bemærkelsesværdige spørgsmål i denne sammenhæng er: hvorledes sker denne "deling"?

Den teknologi, der anvendes hertil, er netop Network Address Translation (NAT). Eftersom TCP- eller UDP-kommunikation udgøres af en kombination af IP-adresse og portoplysninger, er NAT en teknologi, der muliggør kommunikation med det eksterne netværk ved at mappe intern kommunikation bestående af `privat IP:Port` til en aktuelt ubenyttet `offentlig IP:Port`.

### NAT

Når en intern enhed forsøger at oprette forbindelse til det eksterne internet, omsætter en NAT-enhed kombinationen af enhedens private IP-adresse og portnummer til sin egen offentlige IP-adresse og et vilkårligt, ubenyttet portnummer. Disse omsætningsoplysninger registreres i det, der kaldes en NAT-tabel inde i NAT-enheden.

Lad os eksempelvis antage, at en smartphone i et hjem (privat IP: `a.a.a.a`, port: 50000) forsøger at oprette forbindelse til en webserver (offentlig IP: `c.c.c.c`, port: 80).

```
Smartphone (a.a.a.a:50000) ==> Router (b.b.b.b) ==> Webserver (c.c.c.c:80)
```

Når routeren modtager forespørgslen fra smartphonen, vil den se følgende TCP packet.

```
# TCP-pakke modtaget af routeren, smartphone => router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Hvis denne pakke blev videresendt uændret til webserveren (`c.c.c.c`), ville svaret ikke kunne finde tilbage til smartphonen (`a.a.a.a`), som anvender en privat IP-adresse; derfor finder routeren først en vilkårlig port, som ikke indgår i aktuel kommunikation (eksempelvis 60000), og registrerer den i sin interne NAT-tabel.

```
# Routerens interne NAT-tabel
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Efter at have registreret den nye post i NAT-tabellen ændrer routeren afsender-IP-adressen og portnummeret på den TCP-pakke, der er modtaget fra smartphonen, til sin egen offentlige IP-adresse (`b.b.b.b`) og det nyallokerede portnummer (60000), hvorefter den videresendes til webserveren.

```
# TCP-pakke sendt af routeren, router => webserver
# Udfører SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Webserveren (`c.c.c.c`) opfatter nu forespørgslen som kommende fra port 60000 på routeren (`b.b.b.b`) og sender en svarpakke tilbage til routeren som følger.

```
# TCP-pakke modtaget af routeren, webserver => router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

Når routeren modtager denne svarpakke, slår den op i NAT-tabellen for at finde den oprindelige private IP-adresse (`a.a.a.a`) og det oprindelige portnummer (50000), der svarer til destinations-IP-adressen (`b.b.b.b`) og portnummeret (60000), og ændrer pakkens destination til smartphonen.

```
# TCP-pakke sendt af routeren, router => smartphone
# Udfører DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Gennem denne proces opleves det fra smartphonens perspektiv, som om den kommunikerer direkte med webserveren ved hjælp af en offentlig IP-adresse. Takket være NAT kan flere interne enheder anvende internettet samtidigt via én enkelt offentlig IP-adresse.

### Kubernetes

Kubernetes besidder en af de mest sofistikerede og komplekse netværksstrukturer blandt nyere teknologier. Og naturligvis anvendes den tidligere nævnte NAT også i en lang række sammenhænge her. De to mest repræsentative eksempler er følgende.

#### Når en Pod kommunikerer med eksterne ressourcer uden for clusteret

Pods inde i et Kubernetes-cluster tildeles som udgangspunkt private IP-adresser, der kun kan kommunikere inden for cluster-netværket. For at en Pod kan kommunikere med det eksterne internet, er NAT derfor nødvendig for trafik, der forlader clusteret. I dette tilfælde udføres NAT primært på den Kubernetes-node (hver enkelt server i clusteret), hvor den pågældende Pod kører. Når en Pod sender en pakke rettet mod et eksternt mål, videresendes pakken først til den node, som Pod'en tilhører. Noden udskifter pakkens afsender-IP-adresse (Pod'ens private IP) med sin egen offentlige IP-adresse og ændrer afsenderporten tilsvarende, før pakken videresendes eksternt. Denne proces ligner den NAT-proces, der tidligere blev beskrevet for Wi-Fi-routeren.

Hvis vi eksempelvis antager, at en Pod i et Kubernetes-cluster (`10.0.1.10`, port: 40000) opretter forbindelse til en ekstern API-server (`203.0.113.45`, port: 443), modtager Kubernetes-noden følgende pakke fra Pod'en,

```
# TCP-pakke modtaget af noden, Pod => node
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

hvorefter noden registrerer følgende oplysninger

```
# Nodens interne NAT-tabel (eksempel)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

og efter at have udført SNAT som følger videresender pakken eksternt.

```
# TCP-pakke sendt af noden, node => API-server
# Udfører SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

Den efterfølgende proces følger nøjagtigt det samme forløb som i det tidligere eksempel med smartphonen og routeren.

#### Når der kommunikeres med en Pod udefra clusteret via NodePort

En af metoderne til at eksponere en service eksternt i Kubernetes er anvendelsen af en NodePort-service. En NodePort-service åbner en bestemt port (NodePort) på samtlige noder i clusteret og videresender trafik, der ankommer til denne port, til de Pods, der tilhører servicen. Eksterne brugere kan tilgå servicen via IP-adressen på en cluster-node og den tilhørende NodePort.

I denne situation spiller NAT en afgørende rolle, og i særdeleshed finder **DNAT (Destination NAT)** og **SNAT (Source NAT)** sted **samtidigt**. Når trafik ankommer udefra til en bestemt nodes NodePort, skal Kubernetes-netværket ultimativt levere denne trafik til den Pod, der udbyder den pågældende service. I denne proces udføres først DNAT, således at pakkens destinations-IP-adresse og portnummer ændres til Pod'ens IP-adresse og portnummer.

Lad os eksempelvis antage, at en bruger uden for clusteret (`203.0.113.10`, port: 30000) tilgår en service via NodePort (`30001`) på en node i Kubernetes-clusteret (`192.168.1.5`). Det antages, at denne service internt peger på en Pod med IP-adressen `10.0.2.15` og porten `8080`.

```
Ekstern bruger (203.0.113.10:30000) ==> Kubernetes-node (ekstern:192.168.1.5:30001 / intern: 10.0.1.1:42132) ==> Kubernetes-Pod (10.0.2.15:8080)
```

I dette tilfælde besidder Kubernetes-noden både den eksternt tilgængelige node-IP-adresse `192.168.1.5` og den internt gyldige IP-adresse i Kubernetes-netværket `10.0.1.1`. (Afhængigt af hvilken type CNI der anvendes, varierer politikkerne på dette område, men i denne artikel tages der udgangspunkt i Cilium.)

Når den eksterne brugers forespørgsel ankommer til noden, skal noden videresende denne forespørgsel til den Pod, der skal behandle den. Hertil anvender noden følgende DNAT-regel til at ændre pakkens destinations-IP-adresse og portnummer.

```
# TCP-pakke som noden forbereder at sende til Pod'en
# Efter anvendelse af DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

Det væsentlige punkt her er, at når Pod'en sender et svar på denne forespørgsel, vil afsender-IP-adressen være dens egen IP-adresse (`10.0.2.15`), og destinations-IP-adressen vil være den eksterne brugers IP-adresse (`203.0.113.10`). I så fald vil den eksterne bruger modtage et svar fra en ikke-eksisterende IP-adresse, som brugeren aldrig har sendt en forespørgsel til, og blot udføre DROP på pakken. Derfor udfører Kubernetes-noden yderligere **SNAT**, når pakken sendes mod Pod'en, og ændrer pakkens afsender-IP-adresse til nodens IP-adresse (`192.168.1.5` eller den interne netværks-IP `10.0.1.1`; i dette tilfælde anvendes `10.0.1.1`).

```
# TCP-pakke som noden forbereder at sende til Pod'en
# Efter anvendelse af DNAT og SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Den Pod, der modtager pakken, svarer nu den node, som oprindeligt modtog forespørgslen via NodePort, og noden anvender den samme DNAT- og SNAT-proces omvendt for at returnere oplysningerne til den eksterne bruger. Under denne proces gemmer hver node følgende oplysninger.

```
# Nodens interne DNAT-tabel
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Nodens interne SNAT-tabel
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Hovedafsnit

I Linux håndteres sådanne NAT-processer sædvanligvis gennem iptables af et subsystem kaldet conntrack. Faktisk anvender andre CNI-projekter såsom flannel og calico dette til at løse ovenstående problemstilling. Problemet er imidlertid, at Cilium benytter teknologien eBPF og dermed fuldstændigt omgår denne traditionelle Linux-netværksstak. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

Som følge heraf har Cilium valgt den tilgang selv at implementere udelukkende de funktioner, der er nødvendige i en Kubernetes-kontekst, ud af de opgaver som den eksisterende Linux-netværksstak i figuren ovenfor normalt varetager. Derfor administrerer Cilium for den tidligere beskrevne SNAT-proces selv sin SNAT-tabel i form af et LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Cilium SNAT-tabel
# !Eksempel til forenklet forklaring. Den faktiske definition findes her: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack og øvrige metadata
----------------------------------------------
|            |          |         |          |
```

Og eftersom der er tale om et Hash Table, findes der en nøgleværdi for at muliggøre hurtige opslag, hvor [kombinationen af `src ip`, `src port`, `dst ip` og `dst port`](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) anvendes som nøgle.

### Identifikation af problemet

#### Fænomen 1: Opslag

Heraf opstår et problem: for at verificere, om en pakke, der passerer gennem eBPF, kræver en SNAT- eller DNAT-operation, må ovenstående Hash Table konsulteres; som tidligere vist findes der i SNAT-processen to typer pakker: 1. pakker, der sendes fra det interne netværk mod det eksterne, og 2. pakker, der ankommer som svar fra det eksterne netværk til det interne. Disse to pakker kræver begge NAT-omsætning, men kendetegnes ved, at værdierne for src ip/port og dst ip/port er byttet om.

For at opnå hurtige opslag er man derfor nødt til enten at indsætte en ekstra post i Hash Table med de ombyttede src- og dst-værdier som nøgle eller at foretage to opslag i det samme Hash Table for samtlige pakker, selv for pakker uden relation til SNAT. Naturligvis har Cilium af hensyn til højere ydeevne valgt den fremgangsmåde at indsætte de samme data to gange under [betegnelsen RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Fænomen 2: LRU

Uafhængigt af ovenstående problem kan ingen hardware besidde ubegrænsede ressourcer, og i en hardwarenær logik med strenge krav til høj ydeevne, hvor dynamiske datastrukturer ikke kan anvendes, er det nødvendigt at udføre eviction på eksisterende data, når ressourcerne bliver knappe. I Cilium er dette løst ved at anvende en LRU Hash Map, som er en grundlæggende datastruktur leveret som standard af Linux.

#### Fænomen 1 + Fænomen 2 = Tab af connection

https://github.com/cilium/cilium/issues/31643

Det vil sige, at for én enkelt SNAT-omsat TCP- (eller UDP-)connection gælder følgende:

1. I ét enkelt Hash Table er de samme data registreret to gange for henholdsvis den udgående og den indgående pakke, og
2. i henhold til LRU-logikken kan den ene af de to dataposter når som helst gå tabt;

hvis blot én af de to NAT-oplysninger (herefter kaldet entry) for enten den udgående eller den indgående pakke fjernes af LRU, kan NAT ikke længere udføres korrekt, hvilket kan føre til tab af hele connectionen.

### Løsning

Her træder følgende tidligere nævnte PR'er ind i billedet.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Tidligere forsøgte man, når en pakke passerede gennem eBPF, at danne en nøgle ud fra kombinationen af src ip, src port, dst ip og dst port og foretage et opslag i SNAT-tabellen. Hvis nøglen ikke fandtes, blev der i overensstemmelse med SNAT-reglerne oprettet nye NAT-oplysninger og registreret i tabellen. Ved en ny connection vil dette føre til normal kommunikation; men hvis nøglen utilsigtet er blevet fjernet af LRU, udføres en ny NAT-omsætning med en anden port end den, der tidligere blev anvendt til kommunikationen, hvorved modtageren vil afvise pakken og afslutte connectionen med en RST-pakke.

Den tilgang, som ovenstående PR anlægger, er enkel.

> Når en pakke observeres i den ene retning, fornyes også entry for den modsatte retning.

Når kommunikation observeres i vilkårlig retning, opdateres begge entries på ny, hvorved de flyttes længere væk fra eviction-prioriteringen i LRU-logikken; herigennem reduceres sandsynligheden for det scenarie, hvor kun én af de to entries slettes, og hele kommunikationen bryder sammen.

Dette kan forekomme som en særdeles enkel fremgangsmåde og en simpel idé, men gennem denne tilgang løses problemet med, at NAT-oplysningerne for svarpakken udløber først og forårsager afbrudte forbindelser, effektivt, hvilket markant forbedrer systemets stabilitet. Endvidere kan dette betegnes som en vigtig forbedring, der har opnået følgende resultater med hensyn til netværksstabilitet.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Konklusion

Jeg anser denne PR for at være et særdeles godt eksempel på, hvorledes en enkelt idé kan medføre en markant forandring selv inde i komplekse systemer, helt fra den grundlæggende datalogiske viden om, hvordan NAT fungerer.

Jeg har naturligvis ikke præsenteret eksempler fra det komplekse system direkte i denne artikel. For fuldt ud at forstå denne PR tryglede jeg imidlertid `DeepSeek V3 0324` i næsten tre timer, endda med ordet `Please`, og som resultat opnåede jeg +1 i viden om Cilium samt nedenstående illustration. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

Og mens jeg læste disse issues og PR'er, fik jeg en ildevarslende fornemmelse af, at et eller andet, jeg tidligere selv har lavet, kunne have forårsaget et lignende problem; som en art kompenserende handling har jeg valgt at skrive denne artikel.

## Efterskrift - 1

Det skal i øvrigt bemærkes, at der findes en yderst effektiv måde at omgå dette issue på. Eftersom den grundlæggende årsag til problemet er pladsmangel i NAT-tabellen, kan man blot øge størrelsen på NAT-tabellen. :-D

I en situation, hvor en anden ved mødet med det samme issue blot ville have øget NAT-tabellens størrelse og være gået videre uden så meget som at oprette et issue, nærer jeg dyb beundring og respekt for [gyutaeb](https://github.com/gyutaeb) og vedkommendes engagement i grundigt at analysere, forstå og endda bidrage til Cilium-økosystemet med objektive underbyggende data, selvom det ikke var et issue, der direkte vedrørte vedkommende selv.

Det var dette, der bevægede mig til at skrive denne artikel.

## Efterskrift - 2

Denne fortælling er strengt taget ikke direkte et emne, der passer til Gosuda, som specialiserer sig i sproget Go. Eftersom Go og cloud-økosystemet imidlertid er tæt forbundne, og bidragydere til Cilium besidder et vist kendskab til Go, har jeg bragt et indhold, der ellers kunne have været udgivet på en personlig blog, ind i Gosuda.

Eftersom jeg havde tilladelse fra en af administratorerne (mig selv), antager jeg, at det nok skal gå.

Hvis du ikke mener, det er i orden, ved man aldrig, hvornår artiklen kan blive slettet, så skynd dig at gemme den som PDF. ;)

## Efterskrift - 3

Ved udarbejdelsen af denne artikel modtog jeg stor hjælp fra Cline og Llama 4 Maveric. Selvom jeg påbegyndte analysen med Gemini og tryglede DeepSeek, var det i sidste ende Llama 4, der ydede den afgørende hjælp. Llama 4 er glimrende. Prøv det endelig.
