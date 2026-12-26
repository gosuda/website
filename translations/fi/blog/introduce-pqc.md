---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Kokemuksia MLDSA:n ja MLKEM:n käytöstä Go-kielessä
description: Tässä selostetaan, miten Go-kielessä käytetään kvanttikestävää salausta MLDSA ja MLKEM, ja esitellään kunkin algoritmin ominaisuudet sekä koodiesimerkit.
language: fi
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Yleiskatsaus

### Tausta

Kvanttitietokoneiden nopea laskenta on jo pitkään nähty uhkana nykyisille salausjärjestelmille. Perinteiset menetelmät, kuten RSA ja ECC, saattavat murtua tämänkaltaisen laskentakyvyn avulla. Kun kvanttitietokoneen käsite alkoi kuitenkin konkretisoitua muutama vuosi sitten, alettiin tutkia ja kehittää vaihtoehtoisia ratkaisuja, ja NIST on edistänyt PQC (kvanttikestävä salaus) -standardointia.

### MLDSA ja MLKEM

Lopulta NIST hyväksyi elokuussa 2024 standardeiksi CRYSTALS-Kyberiin ja CRYSTALS-Dilithiumiin perustuvat MLKEM:n ja MLDSA:n. Molemmat algoritmit perustuvat MLWE (Module Learning with Errors) -ongelmaan. Tällaista muotoa kutsumme hilapohjaiseksi salaukseksi.

Hilapohjainen salaus on, kuten nimensäkin perusteella voi päätellä, salausjärjestelmä, joka perustuu hilalla esiintyvien matemaattisten ongelmien vaikeuteen. Minulla ei ole syvällistä matemaattista osaamista tästä aiheesta, mutta yhdellä lauseella tiivistettynä se on `ongelma, jossa ratkaistaan kohinaa sisältäviä lineaarisia yhtälöitä modulihilalla`. Vaikeusastetta on vaikea hahmottaa, mutta tämänkaltaisten ongelmien sanotaan olevan niin vaikeita, etteivät ne ratkea kvanttitietokoneillakaan.

## MLDSA

Tarkastellaan ensin MLDSA:ta.

### Rakenne

MLDSA on nimestäkin ilmenevä epäsymmetrinen allekirjoitusalgoritmi, ja se etenee seuraavien kahden vaiheen kautta:

1. Allekirjoituksen luonti: viestille luodaan allekirjoitus yksityistä avainta käyttäen
2. Allekirjoituksen varmennus: luodun allekirjoituksen voimassaolo tarkistetaan julkisen avaimen avulla

Lisäksi MLDSA:lla on seuraavat kolme ominaisuutta:

1. Vahva olemassaolon väärennettävyyden kestävyys (strong existential unforgeability): yhdestä allekirjoituksesta ja julkisesta avaimesta ei voida luoda toista pätevää allekirjoitusta.
2. Valitun viestin hyökkäys (chosen message attack): minkään viestin allekirjoituksen perusteella ei voida julkisen avaimen avulla luoda uutta pätevää allekirjoitusta.
3. Sivukanavahyökkäys (side-channel attack): allekirjoituksen yhteydessä käytetään jatkuvasti uusia satunnaisarvoja ja viestistä johdettuja pseudosatunnaisarvoja, minkä vuoksi turvallisuus on korkea.
4. Toimialueen erottelu (domain separation): eri parametreille käytetään eri siemeniä, mikä ehkäisee toistuvia turvallisuusongelmia.

### Koodi

Esitellään seuraavaksi yksinkertainen Go-kielinen esimerkkikoodi.
Tässä esimerkissä on käytetty [cloudflare/circl](github.com/cloudflare/circl):n mldsa-pakettia.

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
    // Luodaan avaimet mldsa44-määrittelyn mukaisesti.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Luodaan allekirjoitus.
    // Yksi huomioitava seikka: 22.12.2024 vallitsevan version mukaan virhe syntyy, jos crypto.Hash(0) ei ole käytössä.
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Varmennetaan allekirjoitus julkisen avaimen scheme-kutsulla.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> Allekirjoitusarvo on liian pitkä, joten jätin sen pois. Jos haluat nähdä koko tuloksen, voit suorittaa koodin [playground](https://go.dev/play/p/nqbUnKpFW3j)-ympäristössä.

Vaikka allekirjoitus on koodattu base64-muotoon, 3228 tavun koko on varmasti hieman raskas.
Kun ajattelee, että pian meidän saattaa olla vaihdettava tämän kokoisia kvanttitietokoneen uhkaa vastaan suunniteltuja allekirjoituksia, tuntuu se hieman raskaalta...

## MLKEM

### Rakenne

MLKEM on avainkapselointimekanismi (Key Encapsulation Mechanism). KEM on algoritmi, jonka avulla kahden osapuolen välinen jaettu avain voidaan luoda julkisen avaimen salausmenetelmää käyttäen. MLKEM:n avainvaihtomekanismi etenee seuraavasti:

1. Avaimen kapselointi: lähettäjä luo vastaanottajan julkista avainta käyttäen salatun viestin (cipher text) ja jaetun avaimen (shared key). Salattu viesti toimitetaan ensin vastaanottajalle, jotta tämä voi käyttää sitä.
2. Avaimen kapseloinnin purku: vastaanottaja erottaa jaetun avaimen salatusta viestistä omaa yksityistä avaintaan käyttäen.

MLKEM:llä on yhteensä kolme parametria: MLKEM-512, MLKEM-768 ja MLKEM-1024. Mitä pienempi luku on, sitä pienempiä ovat avaimet ja salatut tekstit, ja mitä suurempi luku on, sitä pidempiä ovat avaimet ja salatut tekstit ja sitä korkeampi on turvallisuustaso.

### Koodi

MLKEM on tarkoitus lisätä Go 1.24:ään, joten tämän hetkisessä tilanteessa käytin Go 1.24rc1-versiota.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Luodaan vastaanottajan PrivateKey.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // MLKEM:ssä käytetään termiä EncapsulationKey eikä PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Kopioitiin EncapsulationKey, jotta näkyisi yksinkertaisesti, miten avain voidaan purkaa Bytes()-metodilla ja luoda uudelleen NewEncapsulationKeyX-funktiolla.
    // Todellisuudessa tämä vaihe vastaa sitä, että lähettäjä muodostaa objektin vastaanottajan EncapsulationKey-avaimesta, joka on julkaistu tekstimuodossa.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Encapsulate-metodilla lähettäjä luo salatun tekstin ja jaetun avaimen.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Kopioitiin vastaanottajan yksityinen avain, jotta näkyisi, miten se tallennetaan ja haetaan.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Vastaanottaja purkaa salatun tekstin Decapsulate-metodilla omaa yksityistä avainta käyttäen ja luo siitä toisen jaetun avaimen.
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

Tuloksena voidaan todeta, että syntyy samankokoinen jaettu avain!

Tämän koodin voi tarkistaa myös [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip)-ympäristössä.

## Johtopäätökset

Kunkin algoritmin määrittelyt, turvallisuustasot sekä yksityisen avaimen, julkisen avaimen, allekirjoituksen ja salatekstin koot voidaan koota seuraavaan taulukkoon. Kaikki ne ovat PQC-nimen veroisia ja tarjoavat reilun kokoisia avaimia ja allekirjoituksia.

| Algoritmi   | NIST-turvallisuustaso | Yksityisen avaimen koko | Julkisen avaimen koko | Allekirjoituksen/salatekstin koko |
| ----------- | --------------------- | ----------------------- | --------------------- | --------------------------------- |
| ML-DSA-44   | 2                     | 2,560                   | 1,312                 | 2,420                             |
| ML-DSA-65   | 3                     | 4,032                   | 1,952                 | 3,309                             |
| ML-DSA-87   | 5                     | 4,896                   | 2,592                 | 4,627                             |
| ML-KEM-512  | 1                     | 1,632                   | 800                   | 768                               |
| ML-KEM-768  | 3                     | 2,400                   | 1,184                 | 1,088                             |
| ML-KEM-1024 | 5                     | 3,168                   | 1,568                 | 1,568                             |

Näiden algoritmien avulla toivomme voivamme käyttää internetiä, joka on turvallinen myös kvanttitietokoneiden aikakaudella. Suhteellisen suurten avainten sekä allekirjoitusten ja salatekstien koon vuoksi lisälaskentaa on kuitenkin ilmeisesti vältettävissä vain vaikeasti.

Kuitenkin Go-kieli on toteuttanut kunkin algoritmin tehokkaasti, joten toivon, että niitä hyödynnetään aktiivisesti oikeissa kohdissa ja että ne auttavat suojaamaan turvallisuuttanne!
