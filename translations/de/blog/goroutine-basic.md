---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Funktionsweise der Go-Goroutine: 2KB variabler Stack und M:N-GMP-Scheduler'
description: Erklärt den Unterschied zwischen Concurrency und Parallelism sowie den anfänglichen variablen 2KB-Stack von Goroutines, User-Level Context Switching, GOMAXPROCS und das GMP-(Goroutine-Machine-Processor)-Laufzeit-Scheduling-Modell.
language: de
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Wenn Gopher gebeten werden, die Vorzüge von Golang zu erläutern, wird häufig der Bereich der **Concurrency** thematisiert. Die Grundlage dafür bildet die **Goroutine**, die sich leichtgewichtig und unkompliziert handhaben lässt. Im Folgenden wird dieses Konzept prägnant dargelegt.

### **Concurrency vs Parallelism**

Vor dem Verständnis der Goroutine sollen zunächst zwei Begriffe geklärt werden, die häufig miteinander verwechselt werden.

- Concurrency: Concurrency betrifft die Bewältigung zahlreicher Aufgaben auf einmal. Dies bedeutet nicht zwingend eine tatsächlich zeitgleiche Ausführung, sondern bezeichnet ein strukturelles und logisches Konzept, bei dem mehrere Aufgaben in kleinere Einheiten zerlegt und abwechselnd ausgeführt werden, sodass es aus Sicht der Benutzer wirkt, als würden mehrere Aufgaben gleichzeitig bearbeitet. Concurrency ist auch auf einem einzelnen Kern möglich.
- Parallelism: Parallelism bezeichnet „die gleichzeitige Verarbeitung mehrerer Aufgaben auf mehreren Kernen“. Aufgaben werden im wörtlichen Sinne parallel bearbeitet, wobei unterschiedliche Arbeiten zeitgleich ausgeführt werden.

Goroutines ermöglichen durch den Go Runtime Scheduler eine einfache Implementierung von Concurrency und nutzen mithilfe der Einstellung `GOMAXPROCS` auf natürliche Weise auch Parallelism.

Das weit verbreitete Multi-Threading in Java stellt ein repräsentatives Konzept für Parallelism dar.

# Warum sind Goroutines vorteilhaft?

### Leichtgewichtig (lightweight)

Die Erzeugungskosten sind im Vergleich zu anderen Sprachen äußerst gering. Dabei stellt sich die Frage, warum Golang so wenig Ressourcen beansprucht; die Ursache liegt darin, dass die Erzeugung innerhalb der Go Runtime verwaltet wird. Da es sich um den oben genannten leichtgewichtigen logischen Thread handelt, ist er kleiner als ein OS-Thread, benötigt einen anfänglichen Stack von lediglich etwa 2KB und passt den Stack je nach Implementierung durch das Hinzufügen weiterer Bereiche dynamisch an.

Durch die Verwaltung auf Stack-Ebene erfolgen Erzeugung und Entfernung äußerst schnell und kostengünstig, sodass auch Millionen von Goroutines ohne übermäßige Belastung betrieben werden können. Dadurch kann die Goroutine dank des Runtime Schedulers den Eingriff des OS-Kernels auf ein Minimum reduzieren.

### Hohe Leistungsfähigkeit (performance)

Zunächst weist die Goroutine, wie oben erläutert, nur geringe Eingriffe des OS-Kernels auf, sodass das Context Switching auf User-Level kostengünstiger ist als bei OS-Threads und Aufgabenwechsel schnell vollzogen werden können.

Darüber hinaus erfolgt die Zuweisung und Verwaltung über OS-Threads mithilfe des M:N-Modells. Durch die Bereitstellung eines OS-Thread-Pools genügt bereits eine geringe Anzahl an Threads, ohne dass viele Threads benötigt werden. Gerät beispielsweise eine Goroutine durch einen Systemaufruf in einen Wartezustand, führt die Go Runtime eine andere Goroutine auf demselben OS-Thread aus, sodass der OS-Thread ohne Stillstand arbeitet und die CPU effizient für eine zügige Verarbeitung nutzt.

Infolgedessen erzielt Golang insbesondere bei I/O-Operationen eine höhere Leistung als andere Sprachen.

### Prägnant (concise)

Ein wesentlicher Vorteil besteht zudem darin, dass bei Bedarf an Concurrency eine Funktion mit dem einzigen Schlüsselwort `go` mühelos nebenläufig ausgeführt werden kann.

Andernfalls müssen komplexe Locks wie `Mutex` oder `Semaphore` verwendet werden; bei deren Einsatz ist der zwangsläufig zu berücksichtigende Zustand eines DeadLocks unvermeidbar, was bereits in der Entwurfsphase vor der eigentlichen Entwicklung komplexe Planungsschritte erfordert.

Gemäß der Philosophie „Teilen Sie keinen Speicher, um zu kommunizieren; kommunizieren Sie, um Speicher zu teilen“ empfiehlt die Goroutine den Datenaustausch über `Channel`, und `SELECT` unterstützt in Kombination mit `Channel` die vorrangige Verarbeitung jener Channels, deren Daten bereits vorliegen. Darüber hinaus lässt sich mit `sync.WaitGroup` auf einfache Weise abwarten, bis mehrere Goroutines vollständig abgeschlossen sind, wodurch der Arbeitsablauf übersichtlich verwaltet werden kann. Dank dieser Werkzeuge werden Data Races zwischen Threads verhindert und eine sicherere Verarbeitung von Concurrency ermöglicht.

Zudem kann mithilfe von `context` auf User-Level der Lebenszyklus, der Abbruch, das Timeout, die Deadline sowie der Anfragebereich gesteuert werden, was ein gewisses Maß an Stabilität gewährleistet.

# Parallele Ausführung von Goroutines (GOMAXPROCS)

Obwohl die Vorzüge von Goroutines im Bereich der Concurrency hervorgehoben wurden, könnte die Frage aufkommen, ob kein Parallelism unterstützt wird. Schließlich übersteigt die Anzahl der CPU-Kerne heutzutage im Gegensatz zu früher häufig den zweistelligen Bereich, und auch Heimcomputer verfügen über eine beträchtliche Anzahl an Kernen.

Goroutines übernehmen jedoch auch parallele Aufgaben; dies wird über `GOMAXPROCS` gesteuert.

Wird `GOMAXPROCS` nicht explizit konfiguriert, erfolgt die Voreinstellung je nach Version unterschiedlich.

1. Vor 1.5: Standardwert 1; bei Bedarf an mehr als 1 ist eine Konfiguration wie `runtime.GOMAXPOCS(runtime.NumCPU())` zwingend erforderlich
2. 1.5 bis 1.24: Geändert auf die Anzahl aller verfügbaren logischen Kerne. Seitdem müssen Entwickler diese Einstellung nicht mehr vornehmen, sofern keine besondere Einschränkung erforderlich ist
3. 1.25: Entsprechend der starken Verbreitung in Container-Umgebungen wird unter Linux die cGroup ausgelesen, um das für den Container festgelegte `CPU-Limit` zu ermitteln.

   Beträgt die Anzahl der logischen Kerne somit 10 und der Grenzwert für die CPU 5, so wird `GOMAXPROCS` auf den niedrigeren Wert 5 festgelegt.

Die Änderung in 1.25 besitzt eine ausgesprochen große Bedeutung, da sie die Einsetzbarkeit der Sprache in Container-Umgebungen erheblich steigert. Dadurch lassen sich unnötige Thread-Erzeugungen und Context Switching reduzieren, sodass CPU-Throttling vermieden werden kann.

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
	time.Sleep(10 * time.Millisecond) // Verzögerung zur Simulation der Arbeit
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Nur 2 CPU-Kerne verwenden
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

# Der Scheduler von Goroutine (M:N-Modell)

Geht man bei der vorangegangenen Aussage, dass die Verwaltung über die Zuweisung an OS-Threads mithilfe des M:N-Modells erfolgt, etwas weiter ins Detail, stößt man auf das GMP-Modell der Goroutine.

- G (Goroutine): Die kleinste in Go ausgeführte Arbeitseinheit
- M (Machine): OS-Thread (tatsächlicher Ausführungsort)
- P (Processor): Ein von der Go Runtime verwalteter logischer Prozessor

P verfügt zusätzlich über eine Local Run Queue und übernimmt die Rolle eines Schedulers, der zugewiesene G einem M zuteilt. Kurz gesagt arbeitet die Goroutine folgendermaßen:

Der Ablauf des GMP-Modells gestaltet sich wie folgt:

1. Wird G (Goroutine) erzeugt, erfolgt die Zuweisung in die Local Run Queue von P (Processor).
2. P (Processor) weist das in der Local Run Queue befindliche G (Goroutine) einem M (Machine) zu.
3. M (Machine) gibt den Status von G (Goroutine) zurück: block, complete oder preempted.
4. Work-Stealing: Sollte die Local Run Queue eines P leer werden, überprüft ein anderes P die globale Queue. Befindet sich dort ebenfalls kein G (Goroutine), übernimmt es die Aufgabe eines anderen lokalen P (Processor), um zu gewährleisten, dass alle M ununterbrochen arbeiten.
5. Behandlung von Systemaufrufen (Blocking): Tritt während der Ausführung eines G (Goroutine) ein Block auf, gerät M (Machine) in den Wartezustand; dabei trennt sich P (Processor) von dem blockierten M (Machine), verbindet sich mit einem anderen M (Machine) und führt das nächste G (Goroutine) aus. Auf diese Weise entsteht selbst während der Wartezeit bei I/O-Operationen keine CPU-Verschwendung.
6. Wird ein einzelnes G (Goroutine) über einen längeren Zeitraum hinweg beansprucht (preempted), erhält ein anderes G (Goroutine) die Gelegenheit zur Ausführung.

In Golang wird auch der GC (Garbage Collector) auf Goroutines ausgeführt, wodurch der Speicher parallel bereinigt werden kann, während die Ausführung der Anwendung nur minimal unterbrochen wird (STW), was eine effiziente Nutzung der Systemressourcen ermöglicht.

Abschließend lässt sich festhalten, dass dies eine der ausgeprägtesten Stärken von Golang darstellt; da die Sprache noch zahlreiche weitere Vorzüge bietet, ist zu wünschen, dass viele Entwickler Freude an der Arbeit mit Golang finden.

Vielen Dank.