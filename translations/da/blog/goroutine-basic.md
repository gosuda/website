---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Virkemåden for Go Goroutine: 2KB variabel stack og M:N GMP scheduler'
description: Denne artikel forklarer forskellen mellem Concurrency og Parallelism samt 2KB initial variabel stack for Goroutine, User-Level context switching, GOMAXPROCS og runtime scheduling-modellen GMP (Goroutine-Machine-Processor).
language: da
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Når man beder Gophers om at beskrive fordelene ved Golang, fremhæves emnet **Concurrency** hyppigt i faglitteratur og artikler. Grundlaget herfor udgøres af **Goroutine**, som kan håndteres på en letvægts- og enkel måde. Nedenfor følger en kortfattet redegørelse herfor.

### **Concurrency vs Parallelism**

Før en forståelse af Goroutine kan etableres, bør man først afklare to begreber, som ofte forveksles.

- Concurrency: Concurrency handler om at håndtere mange opgaver på én gang. Det indebærer ikke nødvendigvis, at de faktisk eksekveres samtidigt, men er et strukturelt og logisk koncept, hvor flere opgaver opdeles i mindre enheder og udføres skiftevis, således at det for brugeren fremstår, som om flere opgaver behandles samtidigt. Concurrency er også muligt på en single core.
- Parallelism: Parallelism indebærer at "behandle flere opgaver samtidigt på flere cores". Opgaverne udføres bogstaveligt talt parallelt, og forskellige opgaver eksekveres på samme tidspunkt.

Goroutine muliggør en enkel implementering af Concurrency gennem Go runtime scheduler og udnytter tillige Parallelism naturligt via konfigurationen af `GOMAXPROCS`.

Javas udbredte Multi thread udgør et repræsentativt eksempel på begrebet Parallelism.

# Hvorfor er Goroutine fordelagtigt?

### lightweight

Oprettelsesomkostningerne er betydeligt lavere sammenlignet med andre programmeringssprog. Man kunne i den forbindelse rejse spørgsmålet om, hvorfor Golang forbruger så få ressourcer, hvilket skyldes, at oprettelsesstedet administreres internt i Go runtime. Dette beror på, at det ovennævnte er en letvægts logisk thread, som er mindre end en OS thread-enhed, kræver en initial stack af en størrelse på cirka 2KB og dynamisk udvides ved at tilføje stack i overensstemmelse med brugerens implementering.

Ved at administrere på stack-niveau kan oprettelse og nedlæggelse håndteres særdeles hurtigt og omkostningseffektivt, således at det selv ved eksekvering af millioner af Goroutines er muligt at opnå en ubesværet behandling. Som følge heraf kan Goroutine takket være runtime scheduler minimere interventionen fra OS kernel.

### performance

For det første medfører Goroutine, som forklaret ovenfor, mindre intervention fra OS kernel, hvorved omkostningerne ved context switching på User-Level er lavere end på OS thread-niveau, hvilket muliggør hurtige skift mellem opgaver.

Derudover tildeles og administreres de til OS threads ved hjælp af en M:N-model. Ved at oprette en OS thread pool er der ikke behov for mange threads, og behandlingen kan udføres med få threads. Hvis en Goroutine eksempelvis havner i en ventetilstand som et system call, eksekverer Go runtime en anden Goroutine på OS thread, således at OS thread ikke forbliver inaktiv, men udnytter CPU effektivt og muliggør hurtig behandling.

Dette gør, at Golang i særdeleshed inden for I/O-opgaver kan opnå en højere performance end andre programmeringssprog.

### concise

Når der er behov for Concurrency, udgør det ligeledes en væsentlig fordel, at en funktion kan håndteres ubesværet med blot ét `go`-keyword.

Man er nødt til at anvende komplekse Locks såsom `Mutex` og `Semaphore`, og ved anvendelse af Lock er man uundgåeligt tvunget til at tage højde for DeadLock-tilstande, hvilket nødvendiggør komplekse trin allerede i designfasen forud for selve udviklingen.

I overensstemmelse med filosofien "kommuniker ikke ved at dele memory, men del memory ved at kommunikere" anbefaler Goroutine dataoverførsel gennem `Channel`, og `SELECT` understøtter endog funktionalitet, der i kombination med `Channel` gør det muligt først at behandle den Channel, hvori data er klar. Ved anvendelse af `sync.WaitGroup` kan man desuden nemt afvente, at flere Goroutines alle afsluttes, hvorved arbejdsgangen kan administreres ubesværet. Takket være disse værktøjer kan data race-problemer mellem threads forhindres, og Concurrency kan håndteres på en sikrere måde.

Endvidere kan man ved hjælp af `context` på User-Level styre lifecycle, cancellation, timeout, deadline og request scope, hvilket sikrer en vis grad af stabilitet.

# Parallel eksekvering af Goroutine (GOMAXPROCS)

Selvom fordelene ved Goroutine i relation til Concurrency er blevet belyst, kan man stille sig selv spørgsmålet, om Parallelism ikke understøttes. Dette er relevant, eftersom antallet af cores i moderne CPUer i modsætning til tidligere overstiger et tocifret antal, og selv almindelige computere til hjemmebrug rummer et betragteligt antal cores.

Imidlertid udfører Goroutine også parallelle opgaver, hvilket sker via `GOMAXPROCS`.

Hvis `GOMAXPROCS` ikke konfigureres eksplicit, fastsættes den forskelligt afhængigt af versionen.

1. Før 1.5: Standardværdien er 1; hvis mere end 1 er påkrævet, er konfiguration via eksempelvis `runtime.GOMAXPOCS(runtime.NumCPU())` obligatorisk.
2. 1.5 ~ 1.24: Ændret til antallet af samtlige tilgængelige logical cores. Fra dette tidspunkt behøver udviklere ikke at konfigurere den, medmindre særlige begrænsninger er påkrævet.
3. 1.25: I tråd med sin status som et udbredt sprog i container-miljøer kontrolleres cGroup på Linux for at aflæse den `CPU`-begrænsning, der er fastsat for containeren.

   Hvis antallet af logical cores således er 10, og CPU-begrænsningen er 5, sættes `GOMAXPROCS` til den lavere værdi 5.

Ændringen i 1.25 repræsenterer en særdeles væsentlig forbedring. Dette skyldes, at sprogets anvendelighed i container-miljøer er øget betydeligt. Som følge heraf reduceres unødvendig thread-oprettelse samt context switching, hvorved CPU throttling kan forhindres.

```go
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"time"
)

func exe(name int, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("Goroutine %d: 시작\n", name)
	time.Sleep(10 * time.Millisecond) // Forsinkelse til simulering af arbejde
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Anvender kun 2 CPU-kerner
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("모든 goroutine이 끝날 때까지 대기합니다...")
	wg.Wait()
	fmt.Println("모든 작업이 완료되었습니다.")

}

```

# Scheduler i Goroutine (M:N-model)

Hvis man går en smule mere i dybden med den tidligere nævnte M:N-model, hvor opgaver tildeles og administreres på OS threads, findes GMP-modellen for Goroutine.

- G (Goroutine): Den mindste arbejdsenhed, der eksekveres i Go
- M (Machine): OS thread (det faktiske eksekveringssted)
- P (Processor): En logisk processor, der administreres af Go runtime

Således er strukturen opbygget. P besidder desuden en Local Run Queue og fungerer som den scheduler, der tildeler den allokerede G til M. Kort sagt fungerer Goroutine

GMP-modellen arbejder efter følgende procedure

1. Når G (Goroutine) oprettes, tildeles den til Local Run Queue i P (Processor).
2. P (Processor) tildeler G (Goroutine) fra Local Run Queue til M (Machine).
3. M (Machine) returnerer tilstanden for G (Goroutine), nemlig block, complete eller preempted.
4. Work-Stealing: Hvis Local Run Queue for en P tømmes, kontrollerer P global queue. Hvis der heller ikke findes en G (Goroutine) dér, overtager den opgaver fra Local Run Queue hos en anden P (Processor), således at alle M forbliver aktive uden stilstand.
5. Håndtering af system call (Blocking): Hvis der opstår en block under eksekveringen af en G (Goroutine), overgår M (Machine) til en ventetilstand, hvorefter P (Processor) adskilles fra den blokerede M (Machine) og kobles til en anden M (Machine) for at eksekvere den næste G (Goroutine). Derved opstår der intet CPU-spild under ventetid i forbindelse med I/O-operationer.
6. Hvis én G (Goroutine) lægger beslag på ressourcerne i lang tid (preempted), gives en anden G (Goroutine) mulighed for at blive eksekveret.

I Golang eksekveres GC (Garbage Collector) ligeledes oven på Goroutine, hvilket muliggør parallel oprydning af memory med minimal afbrydelse af applikationens eksekvering (STW) og således sikrer en effektiv udnyttelse af systemressourcerne.

Afslutningsvis udgør dette en af Golangs stærkeste fordele, og da sproget besidder mange andre kvaliteter, er det mit håb, at talrige udviklere vil få glæde af at arbejde med Golang.

Tak.