---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Implementeringsstrukturen for FIPS 140-2 og FIPS 140-3 i Gos standardkryptografibibliotek
description: En analyse af begrænsningerne ved ekstern C OpenSSL Provider-integration samt en gennemgang af overgangen fra BoringCrypto (FIPS 140-2) til FIPS 140-3-tilstanden i Gos native standard crypto-pakke, herunder Fail-Fast-verifikation, Hedged ECDSA og DRBG-strukturen.
language: da
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 ( Federal Information Processing Standard Publication 140 )

**FIPS 140** er en sikkerhedscertificeringsstandard for kryptografiske moduler udarbejdet af det amerikanske NIST. Standarden evaluerer, hvorvidt et specifikt kryptografisk modul eller bibliotek opfylder de sikkerhedskrav, som NIST har defineret. At have bestået FIPS 140-certificeringen indebærer derfor, at det pågældende modul besidder **officielt anerkendt og pålidelig sikkerhed**, og at det kan anvendes inden for sikkerhedskritiske sektorer såsom finans, sundhedsvæsen og forsvar.

Siden FIPS 140 første gang blev vedtaget i 1994, er den blevet revideret til FIPS 140-2 i 2001 og til FIPS 140-3 i 2019. Den dag i dag kræver talrige systemer og applikationer fortsat FIPS 140-2- eller FIPS 140-3-certificering.

## FIPS 140 og programmeringssprog

Af denne grund anvendes FIPS 140-certificerede kryptografiske moduler som en de facto-standard på tværs af adskillige programmeringssprog og miljøer. Blandt de mest fremtrædende eksempler findes OpenSSL, BoringSSL, LibreSSL og NSS, som er de mest udbredte moduler i sikkerhedskritiske applikationer.

Størstedelen af de FIPS 140-certificerede moduler er skrevet i C eller C++. Derfor konfigurerer sprog som PHP, Python og JavaScript typisk deres FIPS-miljøer ved at integrere disse moduler via eksterne Provider-moduler i stedet for at anvende dem direkte. Denne tilgang er imidlertid forbundet med flere begrænsninger.

- **Problemer med versionsuoverensstemmelse**

  FIPS 140-certificering udstedes udelukkende til specifikke versioner. For at anvende en nyere version af et modul skal det derfor gennemgå en fornyet certificeringsproces, hvilket kan føre til versionsuoverensstemmelse mellem det modul, som applikationen benytter, og det FIPS-certificerede modul. Hvis en ikke-godkendt version anvendes, betragtes miljøet ikke længere som FIPS-certificeret.

- **Dynamisk indlæsning og ydeevnetab**

  De fleste sprog indlæser FIPS 140-certificerede moduler i form af dynamiske biblioteker. Denne metode kan forårsage ydeevnetab under initialisering og udførelse, og hvis der opstår en fejl under runtime, risikerer det at påvirke stabiliteten af hele applikationen direkte.

- **Sikkerhedssårbarheder**

  Som nævnt ovenfor indebærer en arkitektur, der integrerer eksterne moduler såsom OpenSSL Provider, en risiko for, at sikkerhedssårbarheder i modulet propageres direkte til applikationen. Desuden udgør selve kommunikationslaget mellem applikationen og det eksterne modul en yderligere attack surface, som kræver et særskilt sikkerhedslag til beskyttelse. Dette øger kompleksiteten og kan give anledning til uforudsete sårbarheder.

## FIPS 140 og Golang

Af disse årsager har Golang valgt en anderledes strategi. Go har besluttet at understøtte FIPS 140-certificering direkte i det officielle kryptografibibliotek uden afhængighed af eksterne værktøjer. Udviklere behøver derfor ikke at installere eller konfigurere en separat Provider, men kan anvende standardpakken `crypto` uændret og blot aktivere FIPS-certificeringstilstanden (`GOFIPS=1`). Herved elimineres kommunikationsgrænsen til eksterne moduler, hvilket styrker sikkerheden, og driften forenkles, eftersom kun en enkelt statisk kompileret binær fil skal distribueres.

### FIPS 140-2 og Golang

Til dette formål indlejrede Golang BoringCrypto-modulet, som er afledt af BoringSSL, i Go-runtimen for at opnå FIPS 140-2-certificering. BoringCrypto kan aktiveres i specifikke distributioner fra og med Go version 1.19, hvilket gør det muligt for Go-applikationer at etablere et FIPS 140-2-certificeret miljø uden separate eksterne moduler.

Da BoringCrypto er baseret på OpenSSL, eksisterer der dog fortsat en C-afhængighed. Go-applikationer kunne derfor ikke bygges som fuldstændig uafhængige binære filer, men havde den begrænsning, at de nødvendige C-biblioteker skulle distribueres sammen med dem.

### FIPS 140-3 og Golang

For at overvinde disse begrænsninger har Go-teamet forbedret det eksisterende Go standard `crypto`-bibliotek i overensstemmelse med FIPS 140-3-specifikationen. Dette forbedrede modul har været tilgængeligt eksperimentelt siden Go version 1.21 og gennemgår i øjeblikket NIST's FIPS 140-3-certificeringsproces.
[Liste over moduler under NIST FIPS 140-3-evaluering](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Dette demonstrerer modenheden af Gos kryptografibibliotek og gør det muligt for Go at tilbyde et FIPS 140-3-certificeret miljø som en fuldstændig uafhængig enkelt binær fil.

Desuden nøjes Go-teamet ikke blot med at opfylde FIPS 140-3-standarden, men har selvstændigt styrket sikkerheden yderligere.

- **Fail Fast**

  Gos FIPS-tilstand anvender en Fail Fast-sikkerhedsmodel, som øjeblikkeligt afbryder udførelsen med en panic, hvis en ikke-certificeret algoritme kaldes. I modsætning til andre sprogs Provider-baserede modeller, der efterlader mulighed for fallback, yder dette en strengere og mere entydig garanti med hensyn til sikkerhed og regulatory compliance.

- **Hedged Signature**

  FIPS 140-3-standarden anbefaler RFC6979-metoden til ECDSA-signering. Go har imidlertid derudover introduceret Hedged-tilgangen, som yder stærkere beskyttelse mod side-channel attacks, der kan opstå under signeringsprocessen.

- **Forstærket tilfældighedsgenerator**

  Gos tilfældighedsgenerator anvender en user space DRBG (Deterministic Random Bit Generator), samtidig med at den tilfører yderligere entropy fra operativsystemets kernel, så der genereres tilfældige tal af høj kvalitet i både user space og kernel space. Dette styrker tilfældighedsgeneratorens sikkerhed yderligere.