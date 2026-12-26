---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Go 1.24 Release Overview: Swiss Table Maps, ML-KEM, os.Root og testing/synctest'
description: 'Teknisk oversigt over Go 1.24: Swiss Table built-in maps, crypto/mlkem (FIPS 203), TLS Encrypted Client Hello, runtime.AddCleanup, os.Root og testing/synctest.'
language: da
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24 tegner til at blive en betydningsfuld udgivelse, der introducerer en række forbedringer med fokus på ydeevne, sikkerhed og udvikleroplevelse. Disse ændringer har til formål at gøre Go endnu mere kraftfuldt og effektivt til udvikling af moderne applikationer.

## Ydeevneforbedring

En generel ydeevneforbedring med en reduktion på 2-3% i CPU overhead på tværs af en række repræsentative benchmarks. Disse forbedringer omfatter en ny built-in map-implementering, mere effektiv memory allocation af små objekter samt en ny runtime-internal mutex-implementering. Resultaterne kan variere afhængigt af applikationen.

## Post-Quantum Crypto

Introduktion af pakken `crypto/mlkem`, som implementerer ML-KEM-768 og ML-KEM-1024. ML-KEM er en post-quantum key exchange mechanism, der tidligere var kendt som Kyber, og som er specificeret i FIPS 203. Denne tilføjelse forbereder Go på fremtidens kryptografiske sikkerhed.

## TLS-forbedring

Understøttelse af Encrypted Client Hello (ECH) i TLS. Denne funktion kan aktiveres ved at udfylde feltet `Config.EncryptedClientHelloKeys`, hvilket forbedrer privatlivets fred og sikkerheden for TLS-forbindelser.

## Nyt Swiss Table Map

En forbedret map-implementering med henblik på bedre ydeevne. Denne nye implementering er baseret på Swiss Tables og kan deaktiveres med build-flaget `GOEXPERIMENT=noswissmap`.

## Opdatering af Sync Map

Forbedret ydeevne ved modifikationer af maps i `sync.Map`. Modifikationer af disjunkte mængder af keys er langt mindre tilbøjelige til at skabe contention på større maps, og der kræves ikke længere nogen ramp-up time for at opnå loads med lav contention fra mappet. Hvis der opstår problemer, kan man vende tilbage til den tidligere implementering ved hjælp af `GOEXPERIMENT=nosynchashtriemap`.

## Forbedret JSON Marshaling

En ny `omitempty` tag option til smartere udeladelse af struct fields under JSON marshaling. Ved marshaling vil et struct field med `omitempty`-optionen blive udeladt, hvis dets værdi er nul. Hvis feltets type har en `IsZero() bool`-metode, anvendes denne til at afgøre, hvorvidt værdien er nul.

## Runtime Cleanup

Introduktion af funktionen `AddCleanup` til erstatning for `SetFinalizer` med henblik på bedre ressourcestyring. I modsætning til `SetFinalizer` genopliver den ikke det objekt, den er knyttet til, i forbindelse med finalization, og flere cleanups kan knyttes til et enkelt objekt. Ny kode bør foretrække `AddCleanup` frem for `SetFinalizer`.

## Tool Directives i go.mod

Forbedret sporing af eksekverbare afhængigheder ved hjælp af tool directives i `go.mod`. Dette fjerner behovet for den tidligere workaround med at tilføje tools som blank imports i en fil, der konventionelt kaldes “tools.go”.

## Mappebegrænset adgang

Ny `os.Root`-type til kontrollerede filesystem operations. Typen `os.Root` giver mulighed for at udføre filesystem operations inden for en bestemt mappe og forhindrer adgang uden for den angivne sti.

## Forbedringer til testing

Ny `testing/synctest`-pakke til testing af concurrent kode. Funktionen `synctest.Run` starter en gruppe af goroutines i en isoleret “bubble”, og funktionen `synctest.Wait` venter på, at alle goroutines i den aktuelle bubble blokerer. Denne pakke er eksperimentel og skal aktiveres ved at sætte `GOEXPERIMENT=synctest` ved build time.

## Build Cache

`go run`-executables caches nu for hurtigere eksekvering. Dette gør gentagne eksekveringer hurtigere på bekostning af en større cache.

## Cgo-ydeevne

Nye `#cgo noescape`- og `#cgo nocallback`-annotationer til bedre Cgo-ydeevne. `#cgo noescape cFunctionName` fortæller compileren, at hukommelse, der overføres til C-funktionen, ikke escapes. `#cgo nocallback cFunctionName` fortæller compileren, at C-funktionen ikke kalder tilbage til nogen Go-funktioner.

## Weak Pointers

Understøttelse af weak pointers til sikker referering af hukommelse uden at forhindre reclamation. Weak pointers er en low-level primitive, der stilles til rådighed for at muliggøre oprettelse af hukommelseseffektive strukturer såsom weak maps til association af værdier, canonicalization maps og forskellige former for caches.

## Benchmark-forbedring

Ny `testing.B.Loop`-metode til hurtigere og mindre fejlbehæftede benchmarks. Benchmark-funktionen eksekveres nøjagtig én gang pr. `-count`, så ressourcekrævende setup- og cleanup-trin kun udføres én gang. Parametre og resultater fra funktionskald holdes i live, hvilket forhindrer compileren i at bortoptimere loop body fuldstændigt.

Go 1.24 tegner til at blive en betydningsfuld udgivelse, der tilbyder væsentlige forbedringer inden for forskellige aspekter af sproget og dets økosystem.

![Oversigt over Go 1.24](/assets/images/whats-new-in-go1.24/overview.webp)