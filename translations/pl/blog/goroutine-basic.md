---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Zasada działania goroutine w Go: dynamiczny stos 2KB oraz scheduler M:N GMP'
description: Omówienie różnicy między Concurrency a Parallelism, początkowego dynamicznego stosu 2KB goroutine, context switchingu na poziomie User-Level, GOMAXPROCS oraz modelu schedulingu runtime GMP (Goroutine-Machine-Processor).
language: pl
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Gdy prosi się developerów Gopher o wskazanie zalet języka Golang, często pojawia się kwestia **Concurrency**. Jej fundamentem jest lekka i prosta w obsłudze **goroutine**. Poniżej przedstawiono zwięzłe omówienie tego zagadnienia.

### **Concurrency vs Parallelism**

Przed zrozumieniem goroutine należy najpierw omówić dwa pojęcia, które są często ze sobą mylone.

- Concurrency: Concurrency dotyczy obsługi wielu zadań jednocześnie w ujęciu logicznym. Nie oznacza to koniecznie rzeczywistego jednoczesnego wykonywania, lecz jest to pojęcie strukturalne i logiczne polegające na dzieleniu wielu zadań na mniejsze jednostki i ich naprzemiennym wykonywaniu, dzięki czemu z perspektywy użytkownika wydaje się, że wiele zadań jest przetwarzanych równocześnie. Concurrency jest możliwe również na pojedynczym rdzeniu.
- Parallelism: Parallelism oznacza „jednoczesne przetwarzanie wielu zadań na wielu rdzeniach”. Polega on dosłownie na równoległym wykonywaniu pracy i uruchamianiu różnych zadań w tym samym czasie.

Goroutine umożliwia łatwą implementację Concurrency za pośrednictwem schedulera runtime Go oraz naturalne wykorzystanie Parallelism poprzez konfigurację `GOMAXPROCS`.

Powszechnie stosowany w języku Java Multi thread stanowi reprezentatywny przykład koncepcji Parallelism.

# Dlaczego goroutine jest korzystna?

### Lekkość (lightweight)

Koszt tworzenia jest znacznie niższy w porównaniu z innymi językami. W tym miejscu nasuwa się pytanie, dlaczego język Golang zużywa tak mało zasobów; wynika to z faktu, że miejsce tworzenia jest zarządzane wewnątrz runtime Go. Dzieje się tak, ponieważ jest to wspomniany lekki wątek logiczny, mniejszy od jednostki wątku OS, który wymaga początkowego stosu o rozmiarze około 2KB i dynamicznie go powiększa w zależności od implementacji użytkownika.

Zarządzanie na poziomie stosu pozwala na niezwykle szybkie i tanie tworzenie oraz usuwanie, co umożliwia bezproblemowe uruchamianie milionów goroutine. Dzięki temu, za sprawą schedulera runtime, goroutine pozwala zminimalizować ingerencję jądra OS.

### Wydajność (performance)

Przede wszystkim, jak wyjaśniono powyżej, goroutine charakteryzuje się ograniczoną ingerencją jądra OS, dzięki czemu podczas context switchingu na poziomie User-Level koszt jest niższy niż w przypadku wątków OS, co umożliwia szybkie przełączanie zadań.

Ponadto wykorzystuje ona model M:N, przydzielając zadania do wątków OS i zarządzając nimi. Utworzenie puli wątków OS pozwala na przetwarzanie zadań przy użyciu niewielkiej liczby wątków, bez konieczności tworzenia ich w nadmiarze. Przykładowo, gdy wystąpi stan oczekiwania, taki jak wywołanie systemowe, runtime Go uruchamia inną goroutine na tym samym wątku OS, dzięki czemu wątek OS nie pozostaje bezczynny i efektywnie wykorzystuje CPU, zapewniając szybkie przetwarzanie.

Z tego powodu język Golang osiąga wysoką wydajność, zwłaszcza w operacjach I/O, w porównaniu z innymi językami.

### Zwięzłość (concise)

Istotną zaletą jest również możliwość łatwego uruchamiania funkcji za pomocą pojedynczego słowa kluczowego `go` w sytuacjach wymagających Concurrency.

Konieczne jest stosowanie złożonych mechanizmów Lock, takich jak `Mutex` czy `Semaphore`, a ich użycie nieuchronnie wiąże się z koniecznością uwzględnienia stanu DeadLock, co wymaga przeprowadzenia skomplikowanych etapów już na poziomie projektowania przed rozpoczęciem implementacji.

Zgodnie z filozofią „nie komunikuj się poprzez współdzielenie pamięci; współdziel pamięć poprzez komunikację”, goroutine zaleca przekazywanie danych za pomocą `Channel`, a ponadto oferuje mechanizm `SELECT`, który w połączeniu z `Channel` umożliwia przetwarzanie w pierwszej kolejności tego kanału, w którym dane są już gotowe. Co więcej, użycie `sync.WaitGroup` pozwala w prosty sposób oczekiwać na zakończenie wszystkich goroutine, ułatwiając zarządzanie przepływem pracy. Dzięki tym narzędziom można zapobiegać problemom związanym z data race między wątkami i bezpieczniej realizować przetwarzanie współbieżne.

Ponadto wykorzystanie `context` umożliwia kontrolowanie cyklu życia, anulowania, timeoutu, deadline'u oraz zakresu żądania na poziomie User-Level, co pozwala zapewnić odpowiedni poziom stabilności.

# Przetwarzanie równoległe w goroutine (GOMAXPROCS)

Mimo omówienia zalet Concurrency w goroutine może pojawić się pytanie, czy nie obsługuje ona również przetwarzania równoległego. Współczesne CPU, w przeciwieństwie do starszych konstrukcji, posiadają dwucyfrową liczbę rdzeni, a także komputery domowe wyposażone są w niemałą ich liczbę.

Jednak goroutine realizuje również zadania równolegle, a odpowiada za to `GOMAXPROCS`.

Jeśli `GOMAXPROCS` nie zostanie skonfigurowane, jego wartość domyślna różni się w zależności od wersji:

1. Przed 1.5: wartość domyślna wynosi 1; gdy wymagana jest wartość większa niż 1, konieczne jest jej ustawienie w sposób taki jak `runtime.GOMAXPOCS(runtime.NumCPU())`.
2. 1.5 ~ 1.24: zmieniono ją na liczbę wszystkich dostępnych rdzeni logicznych. Od tego momentu programista nie musi jej konfigurować, o ile nie wymaga wprowadzenia istotnych ograniczeń.
3. 1.25: jako język szeroko stosowany w środowiskach kontenerowych, sprawdza on `cGroup` w systemie Linux w celu odczytania limitu `CPU` ustawionego dla kontenera.

   W rezultacie, jeśli liczba rdzeni logicznych wynosi 10, a wartość limitu CPU wynosi 5, `GOMAXPROCS` zostanie ustawione na niższą wartość, czyli 5.

Zmiana wprowadzona w wersji 1.25 ma niezwykle istotne znaczenie, ponieważ zwiększa użyteczność języka w środowiskach kontenerowych. Pozwala to ograniczyć zbędne tworzenie wątków oraz context switching, zapobiegając zjawisku CPU throttling.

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
	time.Sleep(10 * time.Millisecond) // opóźnienie na potrzeby symulacji zadania
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // użycie wyłącznie 2 rdzeni CPU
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

# Scheduler goroutine (model M:N)

Przechodząc nieco bardziej szczegółowo do omówionej wcześniej kwestii modelu M:N, który przydziela zadania do wątków OS i nimi zarządza, otrzymujemy model GMP dla goroutine.

- G (Goroutine): najmniejsza jednostka pracy wykonywana w języku Go
- M (Machine): wątek OS (faktyczne miejsce wykonywania pracy)
- P (Processor): logiczny procesor zarządzany przez runtime Go

P posiada dodatkowo Local Run Queue i pełni rolę schedulera przydzielającego przypisane G do M. W skrócie, goroutine

Przebieg działania modelu GMP przedstawia się następująco:

1. Po utworzeniu G (Goroutine) zostaje ono przypisane do Local Run Queue odpowiedniego P (Processor).
2. P (Processor) przydziela G (Goroutine) z Local Run Queue do M (Machine).
3. M (Machine) zwraca stan G (Goroutine): block, complete lub preempted.
4. Work-Stealing: jeśli Local Run Queue danego P zostanie opróżniona, inne P sprawdza kolejkę globalną. Jeśli tam również nie ma G (Goroutine), przejmuje zadania z lokalnej kolejki innego P (Processor), aby wszystkie M działały bez przestojów.
5. Obsługa wywołań systemowych (Blocking): jeśli w trakcie wykonywania G (Goroutine) wystąpi Block, M (Machine) przechodzi w stan oczekiwania, a wówczas P (Processor) odłącza się od zablokowanego M (Machine), łączy z innym M (Machine) i wykonuje kolejne G (Goroutine). Dzięki temu podczas oczekiwania w trakcie operacji I/O nie dochodzi do marnowania zasobów CPU.
6. Jeśli jedno G (Goroutine) pozostaje przez długi czas w stanie preempted, szansa na wykonanie zostaje przekazana innemu G (Goroutine).

W języku Golang również GC (Garbage Collector) działa na bazie goroutine, co pozwala na równoległe porządkowanie pamięci przy minimalnym zatrzymaniu wykonywania aplikacji (STW), zapewniając efektywne wykorzystanie zasobów systemowych.

Podsumowując, jest to jedna z najsilniejszych zalet języka Golang, a ponieważ istnieje ich znacznie więcej, należy żywić nadzieję, że wielu programistów będzie czerpać satysfakcję z pracy z językiem Go.

Dziękuję.