---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Wykorzystanie MLDSA oraz MLKEM w języku Go
description: Przedstawienie sposobu wykorzystania algorytmów kryptografii postkwantowej MLDSA i MLKEM w języku Go wraz z omówieniem ich cech charakterystycznych oraz przykładami kodu.
language: pl
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Wprowadzenie

### Kontekst

Od dłuższego czasu szybkie obliczenia wykonywane przez komputery kwantowe są postrzegane jako zagrożenie dla istniejących systemów kryptograficznych. Wynika to z faktu, że klasyczne algorytmy, takie jak RSA czy ECC, mogą zostać złamane dzięki mocy obliczeniowej komputerów kwantowych. Niemniej jednak od kilku lat, w miarę jak koncepcja komputera kwantowego zaczęła nabierać realnych kształtów, rozpoczęto badania nad rozwiązaniami alternatywnymi oraz ich rozwój, a instytut NIST prowadzi standaryzację PQC (kryptografii postkwantowej).

### MLDSA i MLKEM

Ostatecznie w sierpniu 2024 roku NIST przyjął jako standardy algorytmy MLKEM oraz MLDSA, oparte odpowiednio na CRYSTALS-Kyber i CRYSTALS-Dilithium. Oba algorytmy działają w oparciu o problem MLWE (Module Learning with Errors). Tego rodzaju podejście określa się mianem kryptografii opartej na kratach.

Kryptografia oparta na kratach, zgodnie ze swoją nazwą, jest systemem kryptograficznym bazującym na trudności problemów matematycznych określonych na kratach. Autor niniejszego tekstu nie posiada wprawdzie dogłębnej wiedzy matematycznej w tym zakresie, jednak w jednym zdaniu problem ten opisuje się jako `rozwiązywanie układu zaszumionych równań liniowych w kracie modułowej`. Trudno jest wyobrazić sobie skalę jego złożoności, niemniej uważa się, że problemy tego rodzaju są na tyle trudne, iż nie mogą ich rozwiązać nawet komputery kwantowe.

## MLDSA

W pierwszej kolejności omówiony zostanie algorytm MLDSA.

### Struktura

Jak wskazuje sama nazwa, MLDSA jest asymetrycznym algorytmem podpisu cyfrowego, który składa się z następujących 2 etapów:

1. Generowanie podpisu: utworzenie podpisu dla wiadomości przy użyciu klucza prywatnego.
2. Weryfikacja podpisu: potwierdzenie ważności wygenerowanego podpisu przy użyciu klucza publicznego.

Ponadto MLDSA charakteryzuje się następującymi 3 właściwościami:

1. strong existential unforgeability: na podstawie jednego podpisu oraz klucza publicznego nie można wygenerować innego ważnego podpisu.
2. chosen message attack: nawet dysponując podpisem dla dowolnej wiadomości oraz kluczem publicznym, nie można wygenerować nowego ważnego podpisu.
3. side-channel attack: wysoki poziom bezpieczeństwa zapewnia każdorazowe używanie podczas podpisywania nowej wartości losowej oraz wartości pseudolosowej wyprowadzonej z wiadomości.
4. domain separation: wymuszanie stosowania odmiennych wartości seed dla różnych zestawów parametrów zapobiega powtarzającym się problemom bezpieczeństwa.

### Kod

Poniżej zaprezentowano prosty przykład kodu w języku Go.  
W niniejszym przykładzie wykorzystano implementację mldsa z biblioteki [cloudflare/circl](github.com/cloudflare/circl).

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
    // Generowanie kluczy zgodnie ze specyfikacją mldsa44.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Generowanie podpisu.
    // Należy zwrócić uwagę, że w wersji aktualnej na dzień 22 grudnia 2024 r. przekazanie wartości innej niż crypto.Hash(0) skutkuje błędem.
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Weryfikacja odbywa się poprzez wywołanie metody scheme dla klucza publicznego.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> Wartość podpisu została pominięta ze względu na swoją znaczną długość. Aby zapoznać się z pełnym wynikiem, należy uruchomić kod w środowisku [playground](https://go.dev/play/p/nqbUnKpFW3j).

Nawet przy uwzględnieniu kodowania base64 rozmiar wynoszący 3228 bajtów może stanowić pewne obciążenie.  
Perspektywa konieczności wymiany podpisów o takiej wielkości w celu ochrony przed komputerami kwantowymi w niedalekiej przyszłości wydaje się dość wymagająca.

## MLKEM

### Struktura

MLKEM jest mechanizmem kapsułkowania klucza (Key Encapsulation Mechanism). KEM to algorytm wykorzystujący kryptografię klucza publicznego w celu umożliwienia dwiema stronom wygenerowania wspólnego klucza. Mechanizm wymiany kluczy w MLKEM przebiega według następującej procedury:

1. Kapsułkowanie klucza: nadawca wykorzystuje klucz publiczny odbiorcy do wygenerowania zaszyfrowanej wiadomości (cipher text) oraz klucza współdzielonego (shared key). Zaszyfrowana wiadomość zostaje następnie przekazana odbiorcy na potrzeby dalszego użycia.
2. Dekapsułkowanie klucza: odbiorca używa własnego klucza prywatnego w celu wyodrębnienia klucza współdzielonego z zaszyfrowanej wiadomości.

W algorytmie MLKEM występują łącznie 3 warianty parametrów: MLKEM-512, MLKEM-768 oraz MLKEM-1024. Im mniejsza wartość parametru, tym mniejsze klucze i szyfrogram, natomiast większe wartości przekładają się na dłuższe klucze i szyfrogram oraz wyższy poziom bezpieczeństwa.

### Kod

Ponieważ algorytm MLKEM ma zostać dodany w wersji go 1.24, w niniejszym przykładzie wykorzystano dostępną obecnie wersję go 1.24rc1.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Generowanie obiektu PrivateKey dla odbiorcy.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // W MLKEM zamiast terminu PublicKey stosuje się pojęcie EncapsulationKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Klucz został celowo zduplikowany, aby w prosty sposób zademonstrować możliwość jego wyodrębnienia i ponownego użycia za pomocą metod Bytes() oraz NewEncapsulationKeyX obiektu EncapsulationKey.
    // W rzeczywistych zastosowaniach odpowiada to procesowi przekształcania przez nadawcę publicznie udostępnionego klucza EncapsulationKey odbiorcy w postaci tekstowej na odpowiedni obiekt.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Za pomocą metody Encapsulate nadawca generuje szyfrogram oraz klucz współdzielony.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Klucz prywatny odbiorcy został celowo zduplikowany w celu zademonstrowania jego zapisu oraz późniejszego odtworzenia.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Odbiorca używa klucza prywatnego do wykonania operacji Decapsulate na szyfrogramie, uzyskując odpowiadający klucz współdzielony.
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

W rezultacie można zaobserwować wygenerowanie identycznych kluczy współdzielonych o tej samej długości.

Kod ten można również przetestować w środowisku [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Podsumowanie

Specyfikacje poszczególnych algorytmów, poziomy bezpieczeństwa oraz rozmiary kluczy prywatnych, kluczy publicznych i podpisów lub szyfrogramów przedstawiono w poniższej tabeli. Każdy z nich wyróżnia się znacznym rozmiarem, odpowiadającym wymogom PQC.

| Algorytm    | Poziom bezpieczeństwa NIST | Rozmiar klucza prywatnego | Rozmiar klucza publicznego | Rozmiar podpisu/szyfrogramu |
| ----------- | -------------------------- | ------------------------- | -------------------------- | --------------------------- |
| ML-DSA-44   | 2                          | 2,560                     | 1,312                      | 2,420                       |
| ML-DSA-65   | 3                          | 4,032                     | 1,952                      | 3,309                       |
| ML-DSA-87   | 5                          | 4,896                     | 2,592                      | 4,627                       |
| ML-KEM-512  | 1                          | 1,632                     | 800                        | 768                         |
| ML-KEM-768  | 3                          | 2,400                     | 1,184                      | 1,088                       |
| ML-KEM-1024 | 5                          | 3,168                     | 1,568                      | 1,568                       |

Należy oczekiwać, że dzięki powyższym algorytmom możliwe będzie zapewnienie odpowiedniego poziomu bezpieczeństwa w Internecie również w erze komputerów kwantowych, jednak większe rozmiary kluczy oraz podpisów i szyfrogramów w sposób nieunikniony pociągną za sobą zwiększone nakłady obliczeniowe.

Mimo to poszczególne algorytmy zostały efektywnie zaimplementowane w języku Go, dlatego można oczekiwać ich szerokiego zastosowania w odpowiednich miejscach w celu skutecznego zapewniania bezpieczeństwa.
