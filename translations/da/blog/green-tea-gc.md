---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: GreenTea GC, en kop grøn te som Go-runtime vil fratage dig
description: Go's nye GreenTea GC forbedrer ydeevnen ved at øge effektiviteten af GC for små objekter baseret på memory spans. Denne artikel undersøger udfordringerne ved den eksisterende GC og fordelene ved GreenTea GC.
language: da
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Hvorfor introduceres der endnu en ny GC

### Hvorfor den eksisterende GC

Den nuværende GC i Go kan beskrives med følgende termer.

- concurrent tri-color mark and sweep
  - Anvender i alt tre farver (hvid, grå og sort) til at spore objekternes tilstand.
    - Hvid: Objekter, der endnu ikke er blevet besøgt
    - Grå: Objekter, der er blevet besøgt, men hvis child-objekter ikke alle er blevet besøgt
    - Sort: Objekter, hvis child-objekter alle er blevet besøgt
    - Når traverseringen er afsluttet, opsamles alle hvide objekter.
  - Anvender en Write Barrier til at beskytte nyallokeret hukommelse under GC.
    - Den tid, der bruges på at slå Write Barrier til og fra, udgør en væsentlig del af det, der almindeligvis betegnes som Stop-The-World (herefter STW).
  - Udfører denne proces concurrent.
- No Compaction
  - Go's GC udfører ikke compaction.
  - Der kan opstå memory fragmentation.
    - For objekter på 32kb eller derunder minimeres fragmenteringen dog ved at udnytte per-P-cachen i Go-sprogets memory allocator (Allocator).
- Non-Generational
  - Go's GC håndterer ikke objekter i generationer.
  - Alle objekter tilhører den samme generation.
- Escape Analysis
  - Go afgør gennem Escape Analysis, om et objekt skal allokeres på heapen eller på stacken.
  - Som en tommelfingerregel kan det antages, at hvis en dangling pointer eller et interface anvendes, allokeres objektet på heapen.

### Det væsentlige

Det afgørende er, at Go's GC traverserer alle objekter fra roden og udfører tri-color marking. Sammenfattes denne proces i én sætning, kan den betegnes som en `samtidig graftraverseringsalgoritme baseret på topologisk sortering`. Der er dog stor sandsynlighed for, at de enkelte objekter befinder sig i forskellige hukommelsesregioner. Helt konkret,

1. Lad os antage, at der findes hukommelsesregioner, som ligger cirka 32MB fra hinanden.
2. I disse to hukommelsesregioner er der allokeret 5 objekter hver.
   1. Objekterne A, B og C er i region 1
   2. Objekterne D og E er i region 2
3. Objekternes referencerækkefølge er `A -> D -> B -> E -> C`.
4. Når GC nu starter, besøger den A, derefter D, derefter B, derefter E og til sidst C.
5. Da A og D befinder sig i forskellige hukommelsesregioner, er det nødvendigt at skifte hukommelsesregion i forbindelse med besøget af A og derefter D.
6. Denne proces medfører såkaldte memory jump-omkostninger, herunder skift af hukommelsesregion og udfyldning af nye cache lines. En betydelig del af den CPU-tid, som applikationen forbruger, kan blive allokeret til sådant GC-arbejde.
7. Disse omkostninger fortsætter med at opstå, så længe GC pågår.

### Så hvad er problemet?

Denne GC-adfærd er særligt ufordelagtig i følgende tilfælde.

- Når der er et stort antal cores og meget hukommelse
  - Go's GC udføres som udgangspunkt concurrent.
  - Hvis hukommelsesområdet imidlertid er stort, og objekterne er spredt, vil flere cores samtidig traversere objekter i forskellige hukommelsesområder.
  - Hvis bussen mellem CPU og hukommelse i denne proces ikke er tilstrækkeligt bred, kan memory bandwidth blive en flaskehals.
  - Desuden vil der på grund af den faktiske fysiske afstand opstå en relativt stor forsinkelse ved hver enkelt traversering.
- Når der er mange små objekter
  - Hvis man i Go driver trees eller graphs med stor dybde eller mange children, skal GC traversere samtlige disse objekter.
  - Hvis objekterne i denne proces er spredt ud over forskellige hukommelsesregioner, vil der opstå forsinkelser som følge af den første årsag.
  - Endvidere vil CPU-cores, når der er mange små objekter, skulle allokere en betydelig mængde kapacitet til GC og udføre dette arbejde, mens GC kører, da alle objekterne skal traverseres.

For at løse disse problemer har Golang-teamet annonceret GreenTea GC.

## Du har ikke længere tid til at drikke grøn te

### Hvad fratager dig den grønne te

Det område, hvor man synes at have set den hurtigste løsning på den eksisterende GC, er memory locality. Det vil sige at placere objekter tæt på hinanden for at minimere memory jumps. Det er imidlertid ikke muligt at gennemtvinge bestemte kodningsmønstre hos programmørerne, og objektallokering er desuden uforudsigelig afhængigt af workflowet.

Derfor har Golang-teamet sandsynligvis valgt tilgangen med **memory span (Memory Span)**.

### Hvad er en memory span?

En memory span er et område, hvor man allokerer en relativt stor hukommelsesregion og derefter allokerer små objekter inden i den. Den nye GC, som har fået navnet GreenTea GC, udfører garbage collection på denne memory span. Den detaljerede funktionsmåde er næsten identisk med den eksisterende Tri-Color Mark and Sweep.

### GreenTea GC's virkemåde

Først allokerer GreenTea GC en memory span. Størrelsen er, som tidligere nævnt, en vis størrelse på 8KiB. Inden i denne kan der allokeres objekter med en størrelse på op til 512 bytes. Det svarer omtrent til størrelsen på noder i de tidligere nævnte trees eller graphs, eller størrelsen på structs, der typisk escaper til heapen, idet det er sjældent, at disse overstiger denne grænse. Hver gang et objekt på 512 bytes eller derunder escaper til heapen, placeres det i denne memory span, og når denne memory span er fuld, allokeres en ny memory span.

Når en GC derefter udløses, placerer GreenTea GC disse memory spans i en kø og inspicerer dem sekventielt. I denne proces anvender GreenTea GC en scheduling, der ligger meget tæt op ad den eksisterende GMP-model. Mekanismer som work stealing er ligeledes implementeret. En worker, der henter en memory span ud af køen, inspicerer de interne objekter i den memory span, som er blevet tildelt den. I denne proces anvendes Tri-Color Mark and Sweep på præcis samme måde.

### Hvilke fordele giver dette?

Overordnet set er der kun én væsentlig forskel fra den eksisterende GC i denne proces. Det er, at enheden, hvorpå GC udføres ad gangen, er ændret fra **objekt** til **memory span**. Som følge heraf opnår GC følgende fordele.

- Memory locality: Da objekterne er samlet i memory spans, minimeres memory jumps under traverseringen af objekter. Med andre ord kan CPU-cachen udnyttes optimalt.
- Forbedret GC-ydeevne: Ved at udføre GC på basis af memory spans fungerer GC mere effektivt i multi-core-miljøer.
- Optimering af memory allocation: Da memory spans allokeres i en fast størrelse, reduceres allokerings-overheadet ved allokering af små objekter, og sandsynligheden for fragmentering mindskes. Dette øger effektiviteten ved frigivelse af hukommelse.

Kort sagt betyder det, at vi fremover kan allokere objekter på 512 bytes eller derunder hyppigere og med større ro i sindet.

Der er dog visse scenarier, som er særligt gunstige i denne sammenhæng.

- Tree/graph-strukturer: Hvor fan-out er høj, og ændringer forekommer sjældent
  - B+ tree, Trie, AST (Abstract Syntax Tree)
  - Cache-venlige datastrukturer
- Batch processing: Workflows med masseallokering af små datamængder
  - Mange små objekter genereret ved JSON-parsing
  - DAO-objekter fra database result sets

I disse tilfælde kan GreenTea GC levere en bedre ydeevne end den eksisterende GC. Dette gælder imidlertid ikke for samtlige tilfælde, og særligt når objekter er spredt over forskellige hukommelsesregioner, er det fortsat vanskeligt at forvente en dramatisk forbedring i ydeevnen.

## Afslutningsvis

Golang-teamet ser ud til at have intentioner om løbende at forbedre GC på lang sigt. Denne GreenTea GC kan betragtes som en mindre ændring inden for et afgrænset område og erstatter ikke den eksisterende GC. GreenTea GC fremstår dog som et interessant eksempel, der giver et indblik i de problemer, som Golang-teamet står over for eller forudser. Selvom der er tale om et overraskende komplekst problem, var forsøget på at løse det gennem tilføjelsen af et forholdsvis simpelt koncept også bemærkelsesværdigt. Personligt finder jeg, at dette er et spændende tilfælde.

GreenTea GC er en eksperimentel funktion, der introduceres fra og med Go 1.25. Den kan aktiveres og anvendes ved hjælp af miljøvariablen `GOEXPERIMENT=greenteagc`. Da denne funktion stadig er eksperimentel, er grundig testning påkrævet, før den tages i brug i et produktionsmiljø.

## Referencer

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)