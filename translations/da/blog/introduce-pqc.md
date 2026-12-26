---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Erfaringer med anvendelsen af MLDSA og MLKEM i Go-sproget
description: En gennemgang af anvendelsen af den post-kvantekryptografiske MLDSA og MLKEM i Go-sproget samt en præsentation af de enkelte algoritmers egenskaber og kodeeksempler.
language: da
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Oversigt

### Baggrund

I ganske lang tid er kvantecomputeres hurtige beregningsevne blevet betragtet som en trussel mod eksisterende kryptografiske systemer. Dette skyldes, at traditionelle algoritmer såsom RSA og ECC potentielt kan brydes som følge af denne beregningskapacitet i kvantecomputere. I takt med at konceptet om kvantecomputere for flere år siden begyndte at blive konkretiseret, blev alternativer imidlertid udforsket og udviklet, og NIST har siden arbejdet på standardiseringen af PQC (post-kvantekryptografi).

### MLDSA og MLKEM

I august 2024 vedtog NIST endeligt MLKEM og MLDSA, som er baseret på henholdsvis CRYSTALS-Kyber og CRYSTALS-Dilithium, som standarder. Begge algoritmer fungerer på grundlag af et problem benævnt MLWE (Module Learning with Errors). Denne form for kryptografi betegnes som gitterbaseret kryptografi (lattice-based cryptography).

Gitterbaseret kryptografi er, som navnet antyder, et kryptografisk system baseret på sværhedsgraden af matematiske problemer i et gitter. Jeg besidder ikke selv indgående matematisk viden om emnet, men sammenfattet i én sætning beskrives det som `problemet med at løse lineære ligninger med støj i et modulgitter`. Det er vanskeligt at vurdere præcis, hvor svært dette er, men det anses for at være så komplekst, at selv en kvantecomputer ikke vil kunne løse det.

## MLDSA

Lad os først se nærmere på MLDSA.

### Opbygning

Som navnet indikerer, er MLDSA en asymmetrisk signaturalgoritme, der samlet set gennemløber følgende to faser:

1. Signaturgenerering: Anvendelse af den private nøgle til at generere en signatur for en meddelelse
2. Signaturverifikation: Anvendelse af den offentlige nøgle til at bekræfte gyldigheden af den genererede signatur

Desuden besidder MLDSA følgende tre egenskaber:

1. strong existential unforgeability: Det er ikke muligt at generere en anden gyldig signatur ud fra én signatur og den offentlige nøgle.
2. chosen message attack: Selv med en signatur for en hvilken som helst meddelelse og den offentlige nøgle er det ikke muligt at generere en ny gyldig signatur.
3. side-channel attack: Sikkerheden er høj, idet der ved hver signering anvendes en ny tilfældig værdi samt en pseudorandom værdi afledt af meddelelsen.
4. domain separation: Gentagne sikkerhedsproblemer forebygges ved at sikre, at forskellige seed-værdier anvendes til forskellige parametre.

### Kode

Her præsenteres et enkelt kodeeksempel i Go-sproget.  
I dette eksempel anvendes mldsa fra [cloudflare/circl](github.com/cloudflare/circl).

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
    // Genererer nøgler i henhold til mldsa44-specifikationen.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Genererer signaturen.
    // Et vigtigt opmærksomhedspunkt er, at per den 22. december 2024 opstår der en fejl i den aktuelle version, hvis der ikke anvendes crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Verificerer signaturen ved at kalde den offentlige nøgles scheme.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> Signaturværdien er udeladt, da den er for lang. Hvis De ønsker at se hele værdien, kan koden afvikles i [playground](https://go.dev/play/p/nqbUnKpFW3j).

Selvom signaturen er kodet i base64, kan en størrelse på 3228 bytes forekomme noget belastende.  
Tanken om, at vi inden længe måske skal udveksle denne datamængde som signaturer for at modstå kvantecomputere, virker unægteligt en smule tyngende.

## MLKEM

### Opbygning

MLKEM er en Key Encapsulation Mechanism. En KEM er en algoritme, der gør det muligt for to parter at etablere en delt nøgle (shared key) ved hjælp af offentlig-nøglekryptografi. Nøgleudvekslingsmekanismen i MLKEM gennemløber følgende proces:

1. Nøgleindkapsling (key encapsulation): Afsenderen anvender modtagerens offentlige nøgle til at generere en krypteret meddelelse (cipher text) og en delt nøgle (shared key). Denne krypterede meddelelse overføres indledningsvis til modtageren til videre anvendelse.
2. Nøgleudpakning (key decapsulation): Modtageren anvender sin private nøgle til at udtrække den delte nøgle fra den krypterede meddelelse.

MLKEM omfatter i alt tre parametersæt: MLKEM-512, MLKEM-768 og MLKEM-1024. Jo lavere parameterværdi, desto mindre nøgler og ciphertext frembringes, mens en højere værdi medfører længere nøgler og ciphertext samt et højere sikkerhedsniveau.

### Kode

Da MLKEM er planlagt til at blive tilføjet i Go 1.24, blev Go 1.24rc1, som er tilgængelig på nuværende tidspunkt, anvendt.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Genererer modtagerens PrivateKey.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // I MLKEM anvendes betegnelsen EncapsulationKey i stedet for PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Nøglen er klonet for enkelt at demonstrere, hvordan den kan udtrækkes med EncapsulationKeys Bytes() og genanvendes via NewEncapsulationKeyX.
    // I praksis svarer denne proces til, at afsenderen omdanner modtagerens offentligt tilgængelige EncapsulationKey i tekstformat til et objekt.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Afsenderen genererer ciphertext og en delt nøgle ved hjælp af Encapsulate.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Modtagerens private nøgle er bevidst klonet for at illustrere lagring og indlæsning heraf.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Modtageren anvender den private nøgle til at udføre Decapsulate på ciphertext og genererer derved den tilsvarende delte nøgle.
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

Det kan således konstateres, at der i sidste ende genereres en delt nøgle af samme størrelse.

Denne kode kan ligeledes afprøves i [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Konklusion

Specifikationerne, sikkerhedsniveauerne samt størrelserne på de private nøgler, offentlige nøgler og signaturer eller ciphertext for hver algoritme kan sammenfattes som følger. De udviser alle betydelige størrelser, der lever fuldt op til betegnelsen PQC.

| Algoritme   | NIST sikkerhedsniveau | Privat nøglestørrelse | Offentlig nøglestørrelse | Signatur-/ciphertext-størrelse |
| ----------- | --------------------- | --------------------- | ------------------------ | ------------------------------ |
| ML-DSA-44   | 2                     | 2,560                 | 1,312                    | 2,420                          |
| ML-DSA-65   | 3                     | 4,032                 | 1,952                    | 3,309                          |
| ML-DSA-87   | 5                     | 4,896                 | 2,592                    | 4,627                          |
| ML-KEM-512  | 1                     | 1,632                 | 800                      | 768                            |
| ML-KEM-768  | 3                     | 2,400                 | 1,184                    | 1,088                          |
| ML-KEM-1024 | 5                     | 3,168                 | 1,568                    | 1,568                          |

Det forventes, at disse algoritmer vil muliggøre et tilstrækkeligt sikkert internet selv i en æra med kvantecomputere, men det synes uundgåeligt, at de relativt større nøgler og signaturer eller ciphertext vil medføre en øget beregningsmæssig belastning.

Da de enkelte algoritmer imidlertid er effektivt implementeret i Go-sproget, er det forventningen, at de vil blive aktivt anvendt på de rette steder til at beskytte Deres sikkerhed.
