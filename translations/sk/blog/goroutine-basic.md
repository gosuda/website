---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Princíp fungovania goroutín v jazyku Go: 2KB dynamický zásobník a plánovač M:N GMP'
description: Vysvetľuje rozdiel medzi konkurentnosťou a paralelizmom, počiatočný dynamicky rastúci zásobník goroutine s veľkosťou 2 KB, prepínanie kontextu na používateľskej úrovni, GOMAXPROCS a model plánovania runtime GMP (Goroutine-Machine-Processor).
language: sk
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Keď Gopherov požiadate, aby hovorili o výhodách jazyka Golang, často sa objaví článok o **súbežnosti (Concurrency)**. Jeho základom je **goroutine (goroutine)**, ktorú je možné spracovať ľahko a jednoducho. Stručne sme o nej vypracovali tento článok.

### **Súbežnosť (Concurrency) vs. paralelizmus (Parallelism)**

Pred pochopením goroutine si najprv objasníme dva pojmy, ktoré sa často zamieňajú.

- Súbežnosť: Súbežnosť sa týka spracovania mnohých úloh naraz. Nejde o to, že by sa skutočne vykonávali súčasne, ale ide o štrukturálny a logický koncept, pri ktorom sa viaceré úlohy rozdelia na menšie časti a striedavo vykonávajú, takže sa pre používateľa javí, akoby sa spracovávalo viac úloh súčasne. Súbežnosť je možná aj na jednojadrovom procesore.
- Paralelizmus: Paralelizmus je „spracovanie viacerých úloh súčasne na viacerých jadrách“. Doslova ide o paralelný postup prác, pri ktorom sa iné úlohy vykonávajú súčasne.

Goroutine umožňuje jednoducho implementovať súbežnosť prostredníctvom plánovača runtime jazyka Go a prirodzene využíva aj paralelizmus prostredníctvom nastavenia `GOMAXPROCS`.

Multithreading (Multi thread) v Jave, ktorý má vysoké využitie, je reprezentatívnym pojmom paralelizmu.

# Prečo sú goroutine výhodné?

### Ľahkosť (lightweight)

Náklady na vytvorenie sú oproti iným jazykom veľmi nízke. Vzniká otázka, prečo Golang používa menej prostriedkov? Dôvodom je, že miesto vytvorenia spravuje runtime jazyka Go. Je to preto, lebo ide o ľahké logické vlákno, ktoré je menšie než jednotka OS vlákna, počiatočný zásobník potrebuje približne 2 KB a podľa implementácie používateľa sa zásobník pridáva a dynamicky mení svoju veľkosť.

Keďže sa správa na úrovni zásobníka, vytváranie a odstraňovanie je veľmi rýchle a lacné, a preto je možné spúšťať aj milióny goroutine bez zbytočnej záťaže. Vďaka plánovaču runtime je tak možné minimalizovať zásah jadra OS.

### Výkon (performance)

Goroutine má, ako bolo vysvetlené vyššie, malý zásah jadra OS, a preto je pri prepínaní kontextu na úrovni používateľa (User-Level) náklad nižší než na úrovni OS vlákna, vďaka čomu sa dá práca rýchlo prepínať.

Okrem toho sa využíva model M:N, ktorým sa goroutine priraďujú k OS vláknam a spravujú. Vytvorením fondu OS vlákien je možné spracovávať úlohy aj s malým počtom vlákien bez potreby mnohých vlákien. Napríklad pri čakacom stave, ako je systémové volanie, runtime Go spustí na tomto OS vlákne inú goroutine, takže OS vlákno nezostáva nečinné a efektívne využíva CPU, čo umožňuje rýchle spracovanie.

Vďaka tomu môže Golang dosahovať vysoký výkon najmä pri I/O operáciách v porovnaní s inými jazykmi.

### Stručnosť (concise)

Veľkou výhodou je aj to, že pri potrebe súbežnosti možno jednoducho spracovať funkciu jediným kľúčovým slovom `go`.

Je však potrebné používať zložité zámky ako `Mutex` a `Semaphore`, a pri použití zámkov nevyhnutne vzniká potreba zohľadniť stav uviaznutia (DeadLock), čo si vyžaduje zložitejšiu fázu návrhu ešte pred samotným vývojom.

Goroutine sa riadi filozofiou „nezdieľaj pamäť komunikáciou, ale komunikuj zdieľaním pamäte“ („Don't communicate by sharing memory, share memory by communicating“), preto odporúča prenos dát prostredníctvom `kanála (Channel)`, a `SELECT` spolu s kanálmi podporuje aj funkciu, ktorá umožňuje spracovať kanál, na ktorom sú dáta pripravené. Ďalej, pomocou `sync.WaitGroup` možno jednoducho čakať, kým skončia všetky goroutine, čo umožňuje jednoducho riadiť pracovný tok. Vďaka týmto nástrojom je možné predchádzať problémom pretekania dát medzi vláknami a bezpečnejšie spracovávať súbežnosť.

Okrem toho možno pomocou kontextu (context) na úrovni používateľa (User-Level) riadiť životný cyklus, zrušenie, časové limity, termíny a rozsah požiadaviek, čo do určitej miery zaručuje stabilitu.

# Paralelné spracovanie v Goroutine (GOMAXPROCS)

Hovorili sme o výhodách súbežnosti goroutine, no mnohí sa určite opýtajú, či nepodporuje aj paralelizmus. Počet jadier moderných CPU presahuje dvojciferné čísla a aj domáce počítače obsahujú značný počet jadier.

Goroutine však vykonáva aj paralelnú prácu, a to prostredníctvom `GOMAXPROCS`.

Ak nenastavíte `GOMAXPROCS`, nastaví sa podľa verzie rôzne.

1. Pred verziou 1.5: predvolená hodnota je 1; ak je potrebná hodnota vyššia ako 1, nastavenie je nevyhnutné spôsobom ako `runtime.GOMAXPOCS(runtime.NumCPU())`
2. 1.5 až 1.24: zmenilo sa na počet všetkých dostupných logických jadier. Od tohto obdobia vývojár nemusí nastavovať hodnotu, pokiaľ nemá výrazné obmedzenia.
3. 1.25: Ako jazyk známy práci v kontajnerových prostrediach kontroluje cGroup v Linuxe a zisťuje limit `CPU`, ktorý je nastavený pre kontajner.

   Ak je počet logických jadier 10 a limit CPU je 5, `GOMAXPROCS` sa nastaví na nižšiu hodnotu, t. j. na 5.

Zmena vo verzii 1.25 má veľmi významný dosah, pretože sa zlepšila využiteľnosť jazyka v kontajnerových prostrediach. Vďaka tomu sa dá zabrániť zbytočnému vytváraniu vlákien a prepínaniu kontextu a predchádzať obmedzovaniu CPU (CPU throttling).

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

	fmt.Printf("Goroutine %d: 시작\n", name) // Goroutine %d: začiatok
	time.Sleep(10 * time.Millisecond) // oneskorenie na simuláciu úlohy
	fmt.Printf("Goroutine %d: 시작\n", name) // Goroutine %d: začiatok
}

func main() {
	runtime.GOMAXPROCS(2) // použitie iba 2 jadier CPU
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("Čakám, kým sa skončia všetky goroutine...")
	wg.Wait()
	fmt.Println("Všetky úlohy boli dokončené.")

}

```

# Plánovač Goroutine (model M:N)

Ďalej, v časti o priraďovaní k OS vláknam pomocou modelu M:N, ak ideme podrobnejšie, existuje model GMP goroutine.

- G (Goroutine): najmenšia jednotka práce vykonávaná v Go
- M (Machine): OS vlákno (skutočné miesto vykonávania práce)
- P (Processor): logický procesor spravovaný runtime jazyka Go

P má navyše lokálny frontu spúšťania (Local Run Queue) a plní úlohu plánovača, ktorý priraďuje G k M. Stručne povedané, goroutine

Postup činnosti GMP je nasledovný:

1. Keď sa vytvorí G (Goroutine), priradí sa do lokálnej fronty spúšťania P (Processor).
2. P (Processor) priraďuje G (Goroutine) z lokálnej fronty spúšťania k M (Machine).
3. M (Machine) vracia stav G (Goroutine), ktorým môže byť block, complete alebo preempted.
4. Work-Stealing (krádež práce): Ak sa lokálna fronta spúšťania P vyprázdni, iné P najprv skontrolujú globálnu frontu. Ak ani tam nie je žiadna G (Goroutine), ukradnú prácu z lokálnej fronty iného P (Processor), aby všetky M neustále pracovali.
5. Spracovanie systémového volania (Blocking): Ak dôjde k blokovaniu počas vykonávania G (Goroutine), M (Machine) prejde do stavu čakania, pričom P (Processor) sa oddelí od blokovaného M (Machine) a spojí sa s iným M (Machine), aby vykonal ďalšiu G (Goroutine). Ani počas čakania na I/O operáciu tak nedochádza k plytvaniu CPU.
6. Ak jedna G (Goroutine) dlhodobo zaberá výpočtový čas (preempted), dá šancu vykonať sa aj iným G (Goroutine).

Golang vykonáva aj GC (Garbage Collector) nad goroutine, čo umožňuje paralelne uvoľňovať pamäť pri minimálnom prerušení aplikácie (STW), a tak efektívne využívať systémové zdroje.

Na záver, Golang je jedným z výrazných silných stránok jazyka a má ich aj veľa ďalších, preto si želám, aby si mnohí vývojári Go užívali.

Ďakujem.
