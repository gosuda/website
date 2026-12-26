---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Sammenligning af sprogdesign i LLM-kodegenereringsmiljøer: Abstraktionsomkostninger og Gos eksplicitet'
description: Analyserer hvorfor objektorienteret polymorfi, syntaktisk sukker og komplekse modultræer øger LLM'ers kontekstuelle inferensomkostninger, og behandler grundene til at Go, med sin eksplicitte kontrolstrøm og enkle syntaks, er fordelagtig til AI-kodegenerering.
language: da
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Moderne sprog

Moderne sprog betegner programmeringssprog, der sammenlignet med tidligere sprog tilbyder højere produktivitet, stabilitet, sikkerhed og vedligeholdelsesvenlighed. Disse sprog indfører aktivt nyere teknikker og koncepter og stiller mere effektive og sikre udviklingsværktøjer til rådighed for udviklere. Repræsentative moderne sprog omfatter blandt andet Java, Rust, Python og TypeScript, og disse kendetegnes ved følgende egenskaber.

### 1. Objektorienteret design ( OOP )

Moderne sprog er overvejende designet på grundlag af objektorienterede koncepter. Objektorientering understøtter principper såsom encapsulation, inheritance og polymorphism, og ved at opdele komplekse systemer i mindre objekt-enheder og administrere dem, gøres programmets struktur klar og fleksibel. Dette er navnlig effektivt til at kontrollere udviklingsomkostninger og arbejdsindsats ved storstilet softwareudvikling samt til at reducere problemer, der kan opstå under vedligeholdelse.

### 2. Syntactic sugar og udtryk

Moderne sprog tilbyder en række former for syntactic sugar og udtryksbaseret syntaks for at øge kodens læsbarhed og udviklingsproduktiviteten. Funktioner såsom ternary operators, lambda expressions og pattern matching reducerer boilerplate code, gør koden forudsigelig og forbedrer udviklerens produktivitet.

### 3. Modulsystem

Moderne sprog gør det muligt via modulsystemer at adskille programmer i flere enheder og administrere dem. Dette letter genbrug af kode og håndtering af afhængigheder samt gør vedligeholdelsen mere overkommelig, selv når projektets omfang vokser. Repræsentative eksempler omfatter Maven/Gradle i Java, Cargo i Rust samt npm/yarn i TypeScript.

### 4. Mellemliggende sprog og virtuelle maskiner

Moderne sprog indfører mellemliggende sprog og virtuelle maskiner med henblik på platformsuafhængighed, ydeevneoptimering og sikkerhed. Repræsentative eksempler omfatter JVM, LLVM, WASM og GraalVM.

## Udvikling i AI-æraen og moderne sprogs begrænsninger

Moderne sprog opstod under den forudsætning, at mennesker skriver størstedelen af koden. Naturligt nok er formålet med moderne sprog at reducere gentaget arbejde, øge produktiviteten og effektivt implementere storstilet software gennem strukturer, der muliggør samarbejde mellem udviklere. I AI-æraen er denne forudsætning imidlertid i stigende grad ved at bryde sammen. AI-baserede værktøjer såsom Copilot og Cody automatiserer en stor del af kodeskrivningen, og den mængde kode, som en enkelt udvikler kan producere, øges drastisk. Som følge heraf er de egenskaber ved moderne sprog, der tidligere blev betragtet som fordele, gradvist ved at forvandle sig til forældede ulemper.

### Objektorienteret design

AI kan hurtigt og nøjagtigt analysere strukturer, hvor al information er eksplicit angivet inden for én enkelt funktion eller ét enkelt modul. Omvendt øges antallet af sektioner, der skal infereres, i takt med at konteksten vokser, hvilket reducerer AI'ens produktivitet og nøjagtighed. Kode skrevet med OOP fordeler logikken på tværs af flere objekter i stedet for at administrere den ét sted, og dette medfører i sidste ende, at AI kræver en større kontekst. Betragt nedenstående kode.

```java
public class AnimalHandler {
    public void handle(Animal animal) {
        animal.speak();
    }
}

public class Main {
    public static void main(String[] args) {
        AnimalHandler handler = new AnimalHandler();

        Animal a1 = new Dog();
        Animal a2 = new Cat();
        Animal a3 = new Horse();

        handler.handle(a1);
        handler.handle(a2);
        handler.handle(a3);
    }
}
```

I ovenstående kode skal AI gentage følgende inferenser for at fastslå, hvilken adfærd metoden speak() rent faktisk vil udvise

1. Hvilken konkret klasses instans er animal?
2. Hvor er den overridden speak()-metode defineret i denne klasse?
3. Hvor findes definitionerne af klasserne Dog og Cat, og hvad er deres interne adfærd?
4. Er der en mulighed for, at klasserne Dog og Cat bliver overridden i en anden klasse?

Denne information er ikke samlet i én enkelt fil eller én enkelt funktion, men kan kun forstås ved at følge relationerne og arvehierarkiet mellem klassefilerne. Desuden fremstår elementer, der afgøres ved runtime, såsom reflection eller dynamic loading, som en sort boks fra AI'ens perspektiv og er reelt umulige at analysere.

### Syntactic sugar og udtryk

AI foretrækker eksplicit adfærd frem for implicit adfærd, og foretrækker at kombinere enkle strukturer for at nå frem til ét enkelt korrekt svar frem for at anvende komplekse strukturer. Omvendt tillader syntactic sugar mangfoldige udtryksformer, mens den interne adfærd ofte er identisk eller lignende. AI skal indlære betydningen af hver enkelt af disse varierede udtryksformer separat, og det kan blive vanskeligt at vurdere prioriteringen af, hvilken syntaks der bør anbefales i en given situation.

### Mellemliggende sprog og virtuelle maskiner

AI trænes overvejende på grundlag af source code. Omvendt fjernes betydningsbærende elementer såsom variabelnavne under kompilering i mellemliggende sprog (bytecode), som derpå skal genfortolkes af en virtuel maskine under udførelse. Dette udgør en overordentlig vanskelig opgave for AI at forstå eller konvertere. Eksempelvis er en konvertering fra TypeScript til Go mulig for AI, men at konvertere bytecode fra V8 engine til JVM bytecode eller maskinkode er reelt tæt på umuligt.

## Det ægte moderne sprog i AI-æraen

Gennem ovenstående indhold kan vi konstatere, at egenskaberne ved moderne sprog i realiteten er forældede elementer, der ikke er egnede til AI-æraen. Hvilket sprog kan da blive det mest egnede moderne sprog for AI-æraen? Et fingerpeg herom kan findes i de elementer, som tidligere moderne sprog afviste. Et moderne sprog for AI-æraen

1. bør have eksplicit syntaks og en naturlig kontrolstrøm.
2. bør bevæge sig væk fra overdreven OOP-struktur og have en flad og enkel struktur.
3. bør fremstille flere funktioner udelukkende ved hjælp af et begrænset sæt grundlæggende keywords frem for unødvendigt syntactic sugar eller implicitte mønstre.
4. bør have et enkelt og forudsigeligt build system frem for et komplekst build system.

Det sprog, der bedst opfylder disse kriterier, er Golang. Go-sproget er designet således, at størstedelen af praktiske funktioner kan implementeres alene med et minimum af centrale keywords og enkle syntaktiske kombinationer, og det udelukker konsekvent unødvendig abstraktion og implicit adfærd. Dette udgør en struktur, der ikke blot er fordelagtig for udviklere, men også for AI ved fortolkning og generering af kode.

Gos egenskaber, som således tilstræber en forudsigelig og flad struktur, eksplicit kontrolstrøm og konsistent syntaks, passer, i modsætning til eksisterende moderne sprog designet med menneskelige udviklere som udgangspunkt, bedre til udviklingsmiljøer, hvor AI deltager aktivt. Gos konservative designfilosofi, som engang blev anset for forældet, viser sig således snarere at være det mest fremsynede valg i AI-æraen.