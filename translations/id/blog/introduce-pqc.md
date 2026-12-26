---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Pengalaman Menggunakan MLDSA dan MLKEM di Bahasa Go
description: Panduan ini membahas cara menggunakan MLDSA dan MLKEM, algoritma kriptografi pasca-kuantum, dalam bahasa pemrograman Go, serta menjelaskan karakteristik masing-masing algoritma dan menyediakan contoh kode.
language: id
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Ikhtisar

### Latar Belakang

Sejak cukup lama, kemampuan komputasi cepat dari komputer kuantum telah dipandang sebagai ancaman bagi sistem kriptografi yang ada. Hal ini karena RSA dan ECC yang digunakan saat ini berpotensi dapat dipecahkan oleh kemampuan komputasi tersebut. Namun, sejak beberapa tahun lalu, konsep komputer kuantum mulai menjadi nyata, sehingga alternatifnya mulai diteliti dan dikembangkan, dan NIST telah melakukan standardisasi PQC (Post-Quantum Cryptography, atau kriptografi tahan kuantum).

### MLDSA dan MLKEM

Pada Agustus 2024, NIST akhirnya mengadopsi MLKEM dan MLDSA, yang didasarkan pada CRYSTALS-Kyber dan CRYSTALS-Dilithium, sebagai standar. Kedua algoritma ini beroperasi berdasarkan masalah yang disebut MLWE (Module Learning with Errors). Bentuk kriptografi seperti ini kami sebut sebagai kriptografi berbasis lattice.

Kriptografi berbasis lattice, sesuai namanya, adalah sistem kriptografi yang didasarkan pada tingkat kesulitan masalah matematika pada lattice. Saya sendiri tidak memiliki pengetahuan matematika yang mendalam mengenai hal ini, tetapi jika diringkas dalam satu baris, hal ini disebut `masalah menyelesaikan persamaan linear dengan noise pada module lattice`. Seberapa sulit masalah ini masih belum terbayangkan dengan jelas, tetapi konon masalah semacam ini begitu sulit sehingga tidak dapat diselesaikan bahkan dengan komputer kuantum.

## MLDSA

Pertama-tama, mari kita pelajari MLDSA.

### Konfigurasi

MLDSA, seperti yang terlihat dari namanya, adalah algoritma tanda tangan asimetris dan melalui dua tahap berikut.

1. Pembuatan tanda tangan: Membuat tanda tangan untuk sebuah pesan menggunakan kunci privat
2. Verifikasi tanda tangan: Memeriksa keabsahan tanda tangan yang dibuat menggunakan kunci publik

Selain itu, MLDSA memiliki tiga karakteristik berikut.

1. strong existential unforgeability: Dari satu tanda tangan dan kunci publik, tidak dapat dibuat tanda tangan valid lain.
2. chosen message attack: Bahkan dengan tanda tangan untuk pesan apa pun, tidak dapat dibuat tanda tangan valid yang baru menggunakan kunci publik.
3. side-channel attack: Keamanannya tinggi karena selama penandatanganan selalu digunakan nilai acak baru serta nilai pseudo-acak yang diturunkan dari pesan.
4. domain separation: Dengan menggunakan seed yang berbeda untuk parameter yang berbeda, masalah keamanan yang berulang dapat dicegah.

### Kode

Berikut ini saya tunjukkan contoh kode sederhana dalam bahasa Go.
Pada contoh ini, mldsa dari [cloudflare/circl](github.com/cloudflare/circl) digunakan.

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
    // Membuat kunci dengan spesifikasi mldsa44.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Membuat tanda tangan.
    // Yang perlu diperhatikan adalah bahwa pada versi saat ini, per 22 Desember 2024, akan terjadi error jika nilainya bukan crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Memanggil scheme dari kunci publik untuk melakukan verifikasi.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> Nilai tanda tangan terlalu panjang sehingga saya hilangkan. Jika ingin melihat keseluruhannya, silakan jalankan di [playground](https://go.dev/play/p/nqbUnKpFW3j).

Meskipun sudah di-encode dengan base64, ukuran 3228 byte tentu cukup memberatkan.  
Kami berpikir bahwa suatu saat kita mungkin harus saling bertukar tanda tangan berukuran ini sebagai tanda tangan yang melawan komputer kuantum, dan hal itu membuat kami sedikit khawatir..

## MLKEM

### Konfigurasi

MLKEM adalah Key Encapsulation Mechanism. KEM adalah algoritma yang memungkinkan pembuatan kunci bersama antara dua pihak dengan menggunakan metode kriptografi kunci publik. Mekanisme pertukaran kunci MLKEM melalui proses berikut.

1. Enkapsulasi kunci: Pengirim menggunakan kunci publik penerima untuk menghasilkan pesan terenkripsi (cipher text) dan kunci bersama (shared key). Pesan terenkripsi ini pertama-tama dikirimkan kepada penerima agar dapat digunakan olehnya.
2. Dekapsulasi kunci: Penerima menggunakan kunci privatnya untuk mengekstrak kunci bersama dari pesan terenkripsi.

MLKEM memiliki tiga parameter: MLKEM-512, MLKEM-768, dan MLKEM-1024. Semakin kecil nilainya, semakin kecil kunci dan teks terenkripsi yang dihasilkan; semakin besar nilainya, semakin panjang kunci dan teks terenkripsi yang dihasilkan, serta tingkat keamanannya semakin tinggi.

### Kode

MLKEM akan ditambahkan di go 1.24, sehingga pada saat ini kami menggunakan go 1.24rc1 yang tersedia.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Membuat PrivateKey penerima.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // Pada MLKEM digunakan istilah EncapsulationKey, bukan PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Agar dapat menunjukkan bahwa kunci EncapsulationKey dapat diekstrak dengan Bytes() dan dipakai kembali melalui NewEncapsulationKeyX, objeknya disalin secara sederhana.
    // Tentu saja, dalam penggunaan nyata, proses ini dapat dipahami sebagai pengirim membuat objek dari kunci EncapsulationKey penerima yang telah dipublikasikan dalam bentuk teks.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Pengirim membuat teks terenkripsi dan kunci bersama dengan Encapsulate.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Objek disalin dengan sengaja untuk menunjukkan proses menyimpan dan mengambil kembali kunci privat penerima.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Penerima melakukan Decapsulate terhadap teks terenkripsi menggunakan kunci privat untuk menghasilkan kunci bersama yang lain.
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

Hasilnya dapat dipastikan bahwa kunci bersama dengan ukuran yang sama berhasil dibuat!

Kode ini juga dapat diperiksa di [Playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Kesimpulan

Spesifikasi setiap algoritma, tingkat keamanannya, serta ukuran kunci privat, kunci publik, tanda tangan, atau teks terenkripsi dapat dirangkum seperti tabel berikut. Masing-masing menunjukkan ukuran yang cukup besar, sesuai dengan namanya sebagai PQC.

| Algoritma   | Tingkat Keamanan NIST | Ukuran Kunci Privat | Ukuran Kunci Publik | Ukuran Tanda Tangan/Teks Terenkripsi |
| ----------- | --------------------- | ------------------- | ------------------- | ------------------------------------ |
| ML-DSA-44   | 2                     | 2,560               | 1,312               | 2,420                                |
| ML-DSA-65   | 3                     | 4,032               | 1,952               | 3,309                                |
| ML-DSA-87   | 5                     | 4,896               | 2,592               | 4,627                                |
| ML-KEM-512  | 1                     | 1,632               | 800                 | 768                                  |
| ML-KEM-768  | 3                     | 2,400               | 1,184               | 1,088                                |
| ML-KEM-1024 | 5                     | 3,168               | 1,568               | 1,568                                |

Dengan algoritma-algoritma ini, kami berharap dapat menggunakan internet yang cukup aman bahkan di era komputer kuantum, tetapi tampaknya tidak dapat dihindari bahwa komputasi yang lebih banyak akan diperlukan akibat ukuran kunci serta tanda tangan/teks terenkripsi yang relatif membesar.

Meski demikian, bahasa Go telah mengimplementasikan setiap algoritma dengan efektif, sehingga kami berharap bahasa ini dapat secara aktif dimanfaatkan di tempat yang tepat untuk menjaga keamanan Anda sekalian!
