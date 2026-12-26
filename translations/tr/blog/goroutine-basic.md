---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Go Goroutine''in Çalışma Prensibi: 2KB Değişken Yığın (Stack) ve M:N GMP Zamanlayıcısı (Scheduler)'
description: Eşzamanlılık (concurrency) ile paralellik (parallelism) arasındaki farktan başlayarak; goroutine'in 2KB başlangıç boyutlu dinamik olarak büyüyen yığını (stack), kullanıcı düzeyinde bağlam değiştirme (context switching), GOMAXPROCS ile GMP (Goroutine-Machine-Processor) çalışma zamanı zamanlama modelini açıklamaktadır.
language: tr
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Gopher'lara Golang'ın avantajlarını anlatmaları istendiğinde sıkça karşımıza çıkan bir konu **eşzamanlılık (Concurrency)** ile ilgilidir. Bu konunun temelinde hafif ve basit bir şekilde işlenebilen **goroutine (goroutine)** yer almaktadır. Bu nedenle goroutine hakkında kısaca bir yazı hazırladık.

### **Eşzamanlılık (Concurrency) ve Paralellik (Parallelism)**

Goroutine'i anlamadan önce, sıkça karıştırılan iki kavramı gözden geçirmek istiyoruz.

- Eşzamanlılık: Eşzamanlılık, çok sayıda işin aynı anda ele alınmasıyla ilgilidir. Bunun gerçekten aynı anda yürütüldüğü anlamına gelmediğini, birden fazla görevin küçük birimlere ayrılıp dönüşümlü olarak çalıştırılmasıyla kullanıcıya birden fazla görevin aynı anda işleniyormuş gibi görünmesini sağlayan yapısal ve mantıksal bir kavram olduğunu belirtmek gerekir. Tek çekirdekli işlemcilerde de eşzamanlılık mümkündür.
- Paralellik: Paralellik, "birden fazla çekirdekte birden fazla işin aynı anda işlenmesi"dir. Kelimenin tam anlamıyla işlerin paralel olarak ilerletilmesidir ve diğer görevler aynı anda yürütülür.

Goroutine, Go çalışma zamanı zamanlayıcısı (scheduler) aracılığıyla eşzamanlılığı kolayca gerçekleştirmeyi sağlar ve `GOMAXPROCS` ayarı ile paralelliği de doğal olarak kullanır.

Yaygın olarak kullanılan Java'nın çoklu iş parçacığı (Multi thread) yapısı ise paralelliğin temsili bir kavramıdır.

# Goroutine neden iyidir?

### Hafiftir (lightweight)

Oluşturma maliyeti diğer dillere kıyasla oldukça düşüktür. Burada akla şu soru gelebilir: Golang neden daha az kullanır? Bunun nedeni, goroutine'lerin oluşturulmasının ve yönetiminin Go çalışma zamanı içinde gerçekleşmesidir. Çünkü goroutine, yukarıda bahsedilen hafif mantıksal bir iş parçacığıdır; OS iş parçacığı birimine göre daha küçüktür, başlangıç yığını (stack) yaklaşık 2KB boyutundadır ve kullanıcının uygulamasına bağlı olarak yığın eklenerek dinamik biçimde büyüyebilir.

Yığın bazında yönetildiği için oluşturulması ve sonlandırılması çok hızlı ve düşük maliyetlidir; bu sayede milyonlarca goroutine çalıştırılsa bile sistem üzerinde ağır bir yük oluşturmaz. Bunun sonucunda Goroutine, çalışma zamanı zamanlayıcısı sayesinde OS çekirdeğinin müdahalesini en aza indirebilir.

### Performansı yüksektir (performance)

Öncelikle, yukarıda açıklandığı gibi Goroutine'in OS çekirdeği müdahalesi azdır; bu nedenle kullanıcı seviyesinde (User-Level) bağlam değiştirme (context switching) yapılırken OS iş parçacığı birimine göre maliyeti düşüktür ve görevler hızlı bir şekilde değiştirilebilir.

Bunun yanında M:N modeli kullanılarak goroutine'ler OS iş parçacıklarına atanarak yönetilir. OS iş parçacığı havuzu oluşturularak çok sayıda iş parçacığına ihtiyaç duyulmadan, az sayıda iş parçacığıyla işlem yapılabilir. Örneğin sistem çağrısı gibi bir bekleme durumuna girildiğinde Go çalışma zamanı, aynı OS iş parçacığında başka bir goroutine'i çalıştırır; böylece OS iş parçacığı durmadan ve verimli bir şekilde CPU'yu kullanarak hızlı işlem yapabilir.

Bu sayede Golang, özellikle I/O işlemlerinde diğer dillere kıyasla yüksek performans gösterebilir.

### Sadedir (concise)

Eşzamanlılık gerektiğinde tek bir `go` anahtar kelimesiyle bir fonksiyonu kolayca çalıştırabilmek de büyük bir avantajdır.

`Mutex`, `Semaphore` gibi karmaşık kilitleri kullanmak gerekir; kilit kullanıldığında mutlaka göz önünde bulundurulması gereken kilitlenme (DeadLock) durumu da dikkate alınmak zorunda kalınır ve bu da geliştirmeden önceki tasarım aşamasından itibaren karmaşık bir süreç gerektirir.

Goroutine, "belleği paylaşarak iletişim kurmayın, iletişim kurarak belleği paylaşın" felsefesine uygun olarak `kanal (Channel)` üzerinden veri aktarımını önerir; `SELECT` ise kanallarla birlikte kullanılarak veri hazır olan kanaldan işlem yapılmasını sağlayan bir özelliği de destekler. Ayrıca `sync.WaitGroup` kullanılarak birden fazla goroutine'in tamamının bitmesi basitçe beklenebilir ve iş akışı kolayca yönetilebilir. Bu araçlar sayesinde iş parçacıkları arasındaki veri yarışı (data race) sorunları önlenir ve eşzamanlılık işlemleri daha güvenli bir şekilde gerçekleştirilebilir.

Ayrıca bağlam (context) kullanılarak yaşam döngüsü, iptal, zaman aşımı, son tarih ve istek kapsamı kullanıcı seviyesinde (User-Level) kontrol edilebilir; bu da belirli bir düzeyde kararlılığın sağlanmasına olanak tanır.

# Goroutine'de paralel çalışma (GOMAXPROCS)

Goroutine'in eşzamanlılık açısından sağladığı avantajlardan bahsedildi, ancak paralelliği desteklemiyor mu? sorusu akla gelmiş olabilir. Son dönemde CPU çekirdek sayıları geçmişten farklı olarak iki haneli sayılara ulaşmış durumda ve ev tipi bilgisayarlar da çok sayıda çekirdeğe sahip olabiliyor.

Ancak Goroutine paralel işlemleri de gerçekleştirir; bunu sağlayan şey `GOMAXPROCS`tir.

`GOMAXPROCS` ayarlanmazsa, sürüme göre farklı biçimde belirlenir.

1. 1.5 öncesi: Varsayılan değer 1'dir; 1'den fazla kullanmak gerektiğinde `runtime.GOMAXPOCS(runtime.NumCPU())` gibi bir yöntemle ayarlanması zorunludur.
2. 1.5 ~ 1.24: Kullanılabilir tüm mantıksal çekirdek sayısına değiştirilmiştir. Bu tarihten itibaren, belirli kısıtlamaların gerekli olduğu durumlar dışında geliştiricinin bunu ayarlaması gerekmez.
3. 1.25: Konteyner ortamlarında adını duyurmuş bir dil olarak, Linux üzerindeki cGroup değerlerini kontrol ederek konteynere tanımlanmış `CPU sınırı` değerini belirler.

   Örneğin mantıksal çekirdek sayısı 10 ve CPU sınırı değeri 5 ise `GOMAXPROCS` daha düşük olan 5 değerine ayarlanır.

1.25 sürümündeki değişiklik çok büyük bir güncellemedir. Bunun nedeni, dilin konteyner ortamlarındaki kullanım alanının artmasıdır. Bu sayede gereksiz iş parçacığı oluşturma ve bağlam değiştirme azaltılarak CPU kısıtlaması (throttling) önlenebilir hale gelmiştir.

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
	time.Sleep(10 * time.Millisecond) // 작업 시뮬레이션을 위한 지연
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // CPU 코어 2개만 사용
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

# Goroutine'in zamanlayıcısı (M:N modeli)

Önceki bölümde bahsedilen, M:N modeli kullanılarak OS iş parçacıklarına atanarak yönetim konusu, goroutine GMP modeli ile daha ayrıntılı açıklanabilir.

- G (Goroutine): Go'da çalıştırılan en küçük iş birimi
- M (Machine): OS iş parçacığı (gerçek işin yürütüldüğü yer)
- P (Processor): Go çalışma zamanının yönettiği mantıksal işlemci

şeklindedir. P ayrıca yerel çalıştırma kuyruğuna (Local Run Queue) sahiptir ve atanan G'yi bir M'ye yerleştiren zamanlayıcı görevini üstlenir. Kısaca goroutine'in GMP işleyişi aşağıdaki gibidir:

1. G (Goroutine) oluşturulduğunda P (Processor)'nin yerel çalıştırma kuyruğuna atanır.
2. P (Processor), yerel çalıştırma kuyruğundaki G (Goroutine)'yi bir M (Machine)'ye atar.
3. M (Machine), G (Goroutine)'nin durumunu, yani block, complete veya preempted durumlarını geri döndürür.
4. İş çalma (Work-Stealing): Bir P'nin yerel çalıştırma kuyruğu boşalırsa, diğer P'ler önce global kuyruğu kontrol eder. Orada da G (Goroutine) yoksa diğer yerel P (Processor)'lerin işlerini çalarak tüm M'lerin durmadan çalışmasını sağlar.
5. Sistem çağrısı işleme (Blocking): G (Goroutine) çalışırken bloke olursa M (Machine) bekleme durumuna geçer; bu durumda P (Processor), bloke olan M (Machine)'den ayrılarak başka bir M (Machine) ile birleşir ve bir sonraki G (Goroutine)'yi çalıştırır. Bu sayede I/O işlemi sırasındaki bekleme süresinde bile CPU israf edilmez.
6. Bir G (Goroutine) uzun süre çalışıp önleme (preempted) yapılırsa, diğer G (Goroutine)'lere çalışma fırsatı verilir.

Golang'ın çöp toplayıcısı (GC, Garbage Collector) de Goroutine'ler üzerinde çalışır; böylece uygulamanın yürütülmesini en az düzeyde durdurarak (STW) belleği paralel biçimde temizleyebilir ve sistem kaynaklarını verimli kullanabilir.

Son olarak, Golang dilin güçlü avantajlarından biridir ve bunun yanında daha birçok özelliği vardır; birçok geliştiricinin Go ile keyifli vakit geçirmesini dileriz.

Teşekkür ederim.
