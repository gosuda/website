---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Go-goroutinien (Goroutine) toimintaperiaate: 2 KB:n muuttuva pino ja M:N GMP-ajoitin'
description: Käsittelemme aluksi samanaikaisuuden (concurrency) ja rinnakkaisuuden (parallelism) eron, minkä jälkeen tarkastelemme goroutinen 2 KB:n alkuperäistä muuttuvakokoista pinoa, käyttäjätason kontekstinvaihtoa, GOMAXPROCS-asetusta sekä GMP-mallia (Goroutine-Machine-Processor), eli Go-ajonaikaisen ajoituksen (runtime scheduling) mallia.
language: fi
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Kun Gopher-yhteisön jäseniltä kysytään golangin etuja, usein esiin nouseva aihe on **samanaikaisuus (Concurrency)**. Sen perustana on kevyt ja yksinkertainen käsiteltävä **goroutine**. Tästä on laadittu lyhyt yleiskatsaus.

### **Samanaikaisuus (Concurrency) vs rinnakkaisuus (Parallelism)**

Ennen goroutinen ymmärtämistä käsitellään kahta usein sekoitettua käsitettä.

- Samanaikaisuus: Samanaikaisuus koskee monen asian käsittelemistä kerralla. Se ei tarkoita todellista samanaikaista suorittamista, vaan rakenteellista ja loogista käsitettä, jossa useat tehtävät jaetaan pieniin osiin ja suoritetaan vuorotellen, jolloin käyttäjän silmin useat tehtävät näyttävät etenevän samanaikaisesti. Samanaikaisuus on mahdollista myös yhdessä suoritusytimessä (single core).
- Rinnakkaisuus: Rinnakkaisuus on "useiden asioiden käsittelyä samanaikaisesti useissa ytimissä". Sanan mukaisesti työt etenevät rinnakkain, ja muita tehtäviä suoritetaan samanaikaisesti.

Goroutine mahdollistaa samanaikaisuuden helpon toteuttamisen Go-ajonaikaisen ympäristön ajastimen (scheduler) avulla, ja `GOMAXPROCS`-asetuksen kautta se hyödyntää luontevasti myös rinnakkaisuutta.

Javan usein käytetty monisäikeisyys (Multi thread) on tyypillinen rinnakkaisuuden edustaja.

# Miksi goroutinet ovat hyviä?

### Kevyt (lightweight)

Luontikustannus on huomattavasti alhaisempi kuin muilla kielillä. Herää kysymys, miksi golang käyttää niitä niin vähän? Syy on, että luonti hallitaan Go-ajonaikaisen ympäristön sisällä. Koska kyseessä on kevyt looginen säie, joka on pienempi kuin OS-säikeen yksikkö, alkupinon koko on noin 2 KB, ja pinoa voidaan kasvattaa dynaamisesti käyttäjän toteutuksesta riippuen.

Hallinta tapahtuu pinoyksiköittäin, joten luonti ja poisto ovat erittäin nopeita ja edullisia, ja satojen tuhansien tai miljoonien goroutinien käyttö on mahdollista ilman merkittävää kuormitusta. Ajonaikaisen ajastimen ansiosta Goroutine voi minimoida OS-ytimen väliintulon.

### Suorituskyky (performance)

Ensinnäkin Goroutine, kuten yllä selitettiin, vaatii vain vähän OS-ytimen väliintuloa, joten kontekstinvaihto käyttäjätasolla (User-Level) on halvempaa kuin OS-säikeillä, ja tehtävien vaihtaminen on nopeaa.

Lisäksi M:N-mallia käytetään goroutinien sijoittamiseen OS-säikeille ja niiden hallintaan. OS-säiepoolin avulla pärjätään vähemmillä säikeillä ilman tarvetta suurelle määrälle säikeitä. Esimerkiksi järjestelmäkutsun kaltaisessa odotustilassa Go-ajonaikainen ympäristö suorittaa toisen goroutinen samalla OS-säikeellä, jolloin OS-säie ei jää joutilaaksi ja suoritinta hyödynnetään tehokkaasti, mikä mahdollistaa nopean käsittelyn.

Tämän ansiosta Golang voi saavuttaa erityisesti I/O-työssä korkeamman suorituskyvyn kuin muut kielet.

### Tiivis (concise)

Kun tarvitaan samanaikaisuutta, yksi `go`-avainsana riittää funktion suorittamiseen, mikä on myös suuri etu.

Mutex, Semaphore ja muut monimutkaiset Lock-mekanismit vaativat työtä, ja lukkojen käyttö pakottaa huomioimaan väistämättä DeadLock-tilanteen, mikä tekee suunnittelusta monimutkaisemman jo ennen varsinaista kehitystä.

Goroutine noudattaa periaatetta "älä kommunikoi jakamalla muistia, vaan jaa muisti kommunikoimalla", ja se suosittelee `Channel`-kanavan kautta tapahtuvaa tiedonsiirtoa. `SELECT` yhdistyy kanaviin ja mahdollistaa sen, että käsittely aloitetaan siitä kanavasta, jossa data on valmiina. Lisäksi `sync.WaitGroup`-rakenteella voidaan odottaa helposti, kunnes kaikki goroutinet ovat päättyneet, mikä helpottaa työnkulun hallintaa. Näiden työkalujen ansiosta säikeiden välinen data race -ongelma voidaan estää ja samanaikaisuuden käsittely on turvallisempaa.

Lisäksi context-paketin avulla voidaan hallita käyttäjätasolla (User-Level) elinkaarta, peruutuksia, aikakatkaisuja, deadlineja ja pyyntöjen laajuutta, mikä takaa tietyn tason vakauden.

# Goroutinen rinnakkaistyö (GOMAXPROCS)

Olemme puhuneet goroutinen samanaikaisuuden eduista, mutta eikö se tue rinnakkaisuutta? Tämä kysymys varmasti nousee mieleen. Nykyisten CPU:iden ytimien määrä on kaksinumeroinen, ja kotikoneissakin on usein paljon ytimiä.

Goroutine kuitenkin tekee rinnakkaistyötä myös, ja siihen käytetään `GOMAXPROCS`-asetusta.

Jos `GOMAXPROCS`-asetusta ei määritetä, sen oletusarvo vaihtelee version mukaan.

1. Ennen versiota 1.5: oletusarvo on 1. Jos tarvitaan enemmän, asetus on tehtävä manuaalisesti esimerkiksi tyyliin `runtime.GOMAXPOCS(runtime.NumCPU())`
2. 1.5 ~ 1.24: Arvoksi asetettiin kaikki käytettävissä olevat loogiset ytimet. Tästä alkaen kehittäjän ei yleensä tarvitse asettaa arvoa, ellei tilanne vaadi erityisiä rajoituksia.
3. 1.25: Konttiympäristössä toimivana, kuten maineikkaalle kielelle sopii, Linuxin cGroup tarkistetaan ja konttiin asetettu `CPU-rajoitus` tunnistetaan.

   Jos loogisia ytimiä on 10 ja CPU-rajoitus on 5, `GOMAXPROCS` asetetaan alemmaksi arvoksi eli 5:ksi.

Version 1.25 muutos on hyvin merkittävä, koska kielen hyödyntäminen konttiympäristöissä on parantunut. Tämän ansiosta tarpeettomien säikeiden luontia ja kontekstinvaihtoja voidaan vähentää, ja CPU-throttlingia voidaan estää.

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
	time.Sleep(10 * time.Millisecond) // Viive työn simuloimiseksi
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Käytetään vain 2 CPU-ydintä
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

# Goroutinen ajastin (M:N-malli)

Edellä mainittu kohta, jossa M:N-mallia käytetään goroutinien sijoittamiseen OS-säikeille, voidaan avata tarkemmin goroutinen GMP-mallilla.

- G (Goroutine): Go-ympäristössä suoritettava pienin työyksikkö
- M (Machine): OS-säie (todellinen suorituspaikka)
- P (Processor): Go-ajonaikaisen ympäristön hallinnoima looginen prosessori

P:llä on lisäksi paikallinen suoritusjono (Local Run Queue), ja se toimii ajastimen roolissa, joka määrää M:lle G:n. Lyhyesti sanottuna goroutine on

GMP:n toimintavaihe on seuraava:

1. G (Goroutine) luodaan, ja se sijoitetaan P:n (Processor) paikalliseen suoritusjonoon.
2. P (Processor) määrää paikallisessa suoritusjonossa olevan G:n M:lle (Machine).
3. M (Machine) palauttaa G:n tilan: block, complete tai preempted.
4. Work-Stealing (työn varastaminen): Jos P:n paikallinen suoritusjono tyhjenee, toinen P tarkistaa globaalin jonon. Jos sielläkään ei ole G:tä, se varastaa työn toisen paikallisen P:n jonosta, jotta kaikki M:t toimivat jatkuvasti.
5. Järjestelmäkutsun käsittely (Blocking): Jos G estyy suorituksen aikana, M joutuu odotustilaan, jolloin P irrotetaan estyneestä M:stä ja liitetään toiseen M:ään suorittamaan seuraava G. Tällöin I/O-odotuksen aikanakaan ei synny CPU:n hukkaa.
6. Jos yksi G varaa suorittimen (preempted) pitkäksi aikaa, annetaan mahdollisuus suorittaa toinen G.

Golang suorittaa myös GC:n (Garbage Collector) goroutinen päällä, mikä mahdollistaa muistin siivoamisen rinnakkain niin, että sovelluksen suoritus keskeytyy mahdollisimman vähän (STW), ja näin järjestelmäresursseja käytetään tehokkaasti.

Lopuksi Golang on yksi kielen vahvoista puolista, ja siinä on paljon muutakin. Toivon, että monet kehittäjät nauttivat Go-kielen käytöstä.

Kiitos.
