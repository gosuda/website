---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Go Dilinde MLDSA ve MLKEM Kullanımı Üzerine Bir Deneyim
description: Go dilinde kuantum sonrası kriptografi MLDSA ve MLKEM kullanımını inceler, her algoritmanın özelliklerini ve kod örneklerini sunar.
language: tr
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Genel Bakış

### Arka Plan

Kuantum bilgisayarların hızlı hesaplama yetenekleri, uzun süredir mevcut kriptografik sistemler için bir tehdit olarak görülmektedir. Mevcut RSA ve ECC gibi algoritmalar, kuantum bilgisayarların bu hesaplama gücü sayesinde çözülebilme olasılığına sahiptir. Ancak birkaç yıl öncesinden itibaren kuantum bilgisayar kavramı somutlaşmaya başlayınca, bunlara yönelik alternatifler araştırılmaya ve geliştirilmeye başlanmış; NIST, PQC (Kuantum Sonrası Kriptografi) standardizasyonunu yürütmüştür.

### MLDSA ve MLKEM

Sonunda NIST, Ağustos 2024'te CRYSTALS-Kyber ve CRYSTALS-Dilithium temelli MLKEM ve MLDSA'yı standart olarak kabul etmiştir. Her iki algoritma da MLWE (Module Learning with Errors) adı verilen bir probleme dayanarak çalışmaktadır. Bu tür yapılara biz kafes tabanlı kriptografi diyoruz.

Kafes tabanlı kriptografi, adından da anlaşılacağı üzere kafes üzerindeki matematik problemlerinin zorluğuna dayanan bir kriptografi sistemidir. Ben de bu konuda derin bir matematik bilgisine sahip değilim; ancak tek satırda özetlemek gerekirse, `modül kafes üzerinde gürültülü doğrusal denklemleri çözme problemi` olarak tanımlanmaktadır. Ne kadar zor olduğuna dair net bir fikrim yok, ancak bu tür problemlerin kuantum bilgisayarlarla bile çözülemeyecek kadar zor olduğu söylenmektedir.

## MLDSA

Öncelikle MLDSA'yı inceleyelim.

### Yapı

MLDSA, adından da görüldüğü üzere asimetrik bir imza algoritmasıdır ve toplam olarak şu 2 aşamadan geçer:

1. İmza üretimi: Özel anahtar kullanılarak mesaj için bir imza üretilir
2. İmza doğrulama: Genel anahtar kullanılarak üretilen imzanın geçerliliği kontrol edilir

Ayrıca MLDSA'nın şu 3 özelliği vardır:

1. Güçlü varoluşsal sahtecilik direnci (strong existential unforgeability): Bir imza ve genel anahtar ile başka bir geçerli imza üretilemez.
2. Seçilmiş mesaj saldırısı (chosen message attack): Herhangi bir mesajın imzasıyla bile genel anahtarı kullanarak yeni bir geçerli imza üretilemez.
3. Yan kanal saldırısı (side-channel attack): İmza sırasında sürekli yeni rastgele değerler ve mesajdan türetilmiş sözde rastgele değerler kullanıldığı için güvenlik yüksektir.
4. Alan ayrımı (domain separation): Farklı parametreler için farklı seed değerleri kullanılarak tekrarlayan güvenlik sorunları önlenir.

### Kod

Şimdi basit bir Go dili örnek kodunu göstereceğim.  
Bu örnekte [cloudflare/circl](github.com/cloudflare/circl) paketindeki mldsa kullanılmıştır.

```go
package main

import (
	"crypto"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
)

func main() {
    // mldsa44 spesifikasyonu ile anahtar üretiyoruz.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // İmzayı üretiyoruz.
    // Dikkat edilmesi gereken bir nokta, 22 Aralık 2024 itibarıyla mevcut sürüme göre crypto.Hash(0) dışındaki değerlerde hata oluşmasıdır.
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Genel anahtarın scheme'i çağrılarak doğrulama yapılıyor.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> İmza değeri çok uzun olduğu için kısaltılmıştır. Tamamını görmek isterseniz, [playground](https://go.dev/play/p/nqbUnKpFW3j) üzerinde çalıştırabilirsiniz.

Base64 ile kodlanmış olmasına rağmen 3228 bayt çıkması biraz yük gibi görünebilir.  
Yakın zamanda kuantum bilgisayarlara karşı bir imzayla bu boyutta verileri gönderip almamız gerekebileceğini düşününce bu durum biraz endişe verici geliyor..

## MLKEM

### Yapı

MLKEM, bir anahtar kapsülleme mekanizmasıdır (Key Encapsulation Mechanism). KEM, genel anahtar şifreleme yöntemini kullanarak iki taraf arasında paylaşılan bir anahtar oluşturmaya olanak tanıyan bir algoritmadır. MLKEM'in anahtar değişim mekanizması şu süreçlerden geçer:

1. Anahtar kapsülleme: Gönderen, alıcının genel anahtarını kullanarak şifrelenmiş bir mesaj (cipher text) ve paylaşılan anahtar (shared key) üretir. Bu şifrelenmiş mesaj, alıcının kullanabilmesi için ilk aşamada alıcıya iletilir.
2. Anahtar kapsül açma: Alıcı, kendi özel anahtarını kullanarak şifrelenmiş mesajdan paylaşılan anahtarı çıkarır.

MLKEM'de toplam 3 parametre bulunmaktadır. MLKEM-512, MLKEM-768 ve MLKEM-1024 mevcuttur; sayı küçüldükçe anahtar ve şifreli metin boyutu küçülür, sayı büyüdükçe anahtar ve şifreli metin uzar ve güvenlik seviyesi yükselir.

### Kod

MLKEM'in go 1.24 sürümüne eklenmesi planlandığından, bu an itibarıyla kullanılabilir olan go 1.24rc1 sürümü kullanılmıştır.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Alıcının PrivateKey'ini üretiyoruz.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // MLKEM'de PublicKey yerine EncapsulationKey terimi kullanılır.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Basitçe EncapsulationKey'in Bytes() ve NewEncapsulationKeyX ile anahtarı çıkarıp yeniden kullanılabileceğini göstermek için kopyaladım.
    // Tabii ki gerçek kullanımda bu süreç, metin olarak herkese açık olan alıcının EncapsulationKey anahtarının gönderen tarafından nesneye dönüştürülmesi sürecidir diyebilirsiniz.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Encapsulate ile gönderen şifreli metni ve paylaşılan anahtarı üretiyor.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Alıcının özel anahtarını saklayıp geri çağırmayı göstermek için bilerek kopyaladım.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Alıcı, özel anahtarını kullanarak şifreli metni Decapsulate eder ve başka bir paylaşılan anahtar üretir.
	sharedKeyReceiver, err := clonedReceiverKey.Decapsulate(cipherText)
	if err != nil {
		panic(err)
	}

	fmt.Println(base64.StdEncoding.EncodeToString(SenderSharedKey))
	fmt.Println(base64.StdEncoding.EncodeToString(sharedKeyReceiver))
}
```

```sh
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
Q1ciS818WFHTK7D4MTvsQvciMTGF+dSGqMllOxW80ew=
```

Sonuç olarak aynı boyutta paylaşılan anahtarların üretildiğini görebilirsiniz!

Bu kod [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip) üzerinde de incelenebilir.

## Sonuç

Her algoritmanın spesifikasyonu, güvenlik seviyesi ile özel anahtar, genel anahtar, imza ya da şifreli metin boyutları aşağıdaki gibi özetlenebilir. Hepsi PQC adına yakışır şekilde büyük boyutlara sahiptir.

| Algoritma   | NIST güvenlik seviyesi | Özel anahtar boyutu | Genel anahtar boyutu | İmza/şifreli metin boyutu |
| ----------- | ---------------------- | ------------------- | -------------------- | ------------------------- |
| ML-DSA-44   | 2                      | 2,560               | 1,312                | 2,420                     |
| ML-DSA-65   | 3                      | 4,032               | 1,952                | 3,309                     |
| ML-DSA-87   | 5                      | 4,896               | 2,592                | 4,627                     |
| ML-KEM-512  | 1                      | 1,632               | 800                  | 768                       |
| ML-KEM-768  | 3                      | 2,400               | 1,184                | 1,088                     |
| ML-KEM-1024 | 5                      | 3,168               | 1,568                | 1,568                     |

Bu algoritmalar sayesinde kuantum bilgisayarlar üzerinde bile yeterince güvenli bir internet kullanabilmeyi umuyoruz; ancak göreli olarak büyüyen anahtar ve imza/şifreli metin boyutları nedeniyle daha fazla hesaplama yapılması kaçınılmaz görünmektedir.

Yine de Go dili, her algoritmayı etkin biçimde uyguladığı için, uygun yerlerde sizin güvenliğinizi sağlamak amacıyla bunların aktif olarak kullanılmasını umuyoruz!
