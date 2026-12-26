---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Erfahrungsbericht zur Verwendung von MLDSA und MLKEM in der Programmiersprache Go
description: Erläuterung der Verwendung der Post-Quantum-Kryptographie-Algorithmen MLDSA und MLKEM in Go sowie Darstellung der Merkmale und Codebeispiele der jeweiligen Algorithmen.
language: de
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Überblick

### Hintergrund

Bereits seit geraumer Zeit werden die schnellen Berechnungen von Quantencomputern als Bedrohung für bestehende Kryptosysteme betrachtet. Der Grund hierfür liegt darin, dass etablierte Verfahren wie RSA oder ECC durch die Rechenleistung von Quantencomputern potenziell gebrochen werden können. Da das Konzept des Quantencomputers jedoch bereits vor einigen Jahren zunehmend greifbare Formen annahm, wurden Forschung und Entwicklung entsprechender Alternativen eingeleitet, wobei das NIST die Standardisierung der PQC (Post-Quantum-Kryptographie) vorangetrieben hat.

### MLDSA und MLKEM

Schließlich verabschiedete das NIST im August 2024 MLKEM und MLDSA, die auf CRYSTALS-Kyber und CRYSTALS-Dilithium basieren, als Standards. Beide Algorithmen operieren auf der Grundlage eines Problems namens MLWE (Module Learning with Errors). Ein derartiges Verfahren wird als gitterbasierte Kryptographie bezeichnet.

Die gitterbasierte Kryptographie ist, wie die Bezeichnung nahelegt, ein kryptographisches System, das auf der Schwierigkeit mathematischer Probleme auf Gittern beruht. Auch wenn ich selbst über keine vertieften mathematischen Kenntnisse auf diesem Gebiet verfüge, lässt sich das zugrunde liegende Prinzip in einem Satz als `das Problem der Lösung linearer Gleichungssysteme mit Rauschen über Modulgittern` zusammenfassen. Wie hoch der genaue Schwierigkeitsgrad ist, lässt sich kaum intuitiv erfassen; es wird jedoch berichtet, dass derartige Probleme so schwer sind, dass sie selbst mit Quantencomputern nicht gelöst werden können.

## MLDSA

Betrachten wir zunächst MLDSA.

### Aufbau

MLDSA ist, wie der Name bereits andeutet, ein asymmetrischer Signaturalgorithmus, der insgesamt die folgenden zwei Schritte durchläuft:

1. Signaturerzeugung: Erzeugung einer Signatur für eine Nachricht mithilfe des privaten Schlüssels
2. Signaturverifikation: Überprüfung der Gültigkeit der erzeugten Signatur mithilfe des öffentlichen Schlüssels

Darüber hinaus weist MLDSA die folgenden drei Eigenschaften auf:

1. strong existential unforgeability: Aus einer bestehenden Signatur und dem öffentlichen Schlüssel kann keine weitere gültige Signatur erzeugt werden.
2. chosen message attack: Selbst mithilfe einer Signatur für eine beliebige Nachricht und des öffentlichen Schlüssels lässt sich keine neue gültige Signatur generieren.
3. side-channel attack: Durch die fortlaufende Verwendung neuer Zufallswerte sowie aus der Nachricht abgeleiteter Pseudozufallswerte während der Signierung wird ein hohes Sicherheitsniveau gewährleistet.
4. domain separation: Durch die Nutzung unterschiedlicher seeds für unterschiedliche Parameter werden wiederkehrende Sicherheitsprobleme vermieden.

### Code

Nachfolgend wird ein einfaches Codebeispiel in der Programmiersprache Go vorgestellt.  
In diesem Beispiel wurde mldsa aus [cloudflare/circl](github.com/cloudflare/circl) verwendet.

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
    // Erzeugt Schlüssel gemäß der mldsa44-Spezifikation.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Erzeugt die Signatur.
    // Zu beachten ist, dass nach aktuellem Versionsstand vom 22. Dezember 2024 ein Fehler auftritt, sofern nicht crypto.Hash(0) übergeben wird.
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Ruft das scheme des öffentlichen Schlüssels auf, um die Verifikation durchzuführen.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> Der Signaturwert wurde aufgrund seiner Länge gekürzt. Sofern Sie die vollständige Ausgabe einsehen möchten, führen Sie das Beispiel bitte im [playground](https://go.dev/play/p/nqbUnKpFW3j) aus.

Auch wenn die Darstellung in base64 kodiert wurde, erscheint eine Größe von 3228 Bytes durchaus als gewisse Belastung.  
Die Vorstellung, dass wir künftig Signaturen dieser Größenordnung zur Abwehr von Quantencomputern austauschen müssen, wirkt ein wenig anspruchsvoll.

## MLKEM

### Aufbau

MLKEM ist ein Key Encapsulation Mechanism. Ein KEM ist ein Algorithmus, der es zwei Parteien ermöglicht, mithilfe von Public-Key-Kryptographie einen gemeinsamen Schlüssel zu erzeugen. Der Schlüsselaustauschmechanismus von MLKEM durchläuft den folgenden Prozess:

1. Schlüsselkapselung: Der Sender erzeugt mithilfe des öffentlichen Schlüssels des Empfängers eine verschlüsselte Nachricht (cipher text) sowie einen gemeinsamen Schlüssel (shared key). Diese verschlüsselte Nachricht wird dem Empfänger zunächst zur weiteren Verwendung übermittelt.
2. Schlüsselentkapselung: Der Empfänger extrahiert mithilfe seines privaten Schlüssels den gemeinsamen Schlüssel aus der verschlüsselten Nachricht.

Für MLKEM existieren insgesamt drei Parametersätze: MLKEM-512, MLKEM-768 und MLKEM-1024. Je kleiner der Wert ist, desto kürzer fallen Schlüssel und Geheimtext aus; je größer der Wert ist, desto länger sind Schlüssel und Geheimtext und desto höher ist das erreichte Sicherheitsniveau.

### Code

Da MLKEM in go 1.24 eingeführt werden soll, wurde die zum aktuellen Zeitpunkt verfügbare Version go 1.24rc1 verwendet.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Erzeugt den PrivateKey des Empfängers.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // In MLKEM wird nicht der Begriff PublicKey, sondern EncapsulationKey verwendet.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Der Schlüssel wurde dupliziert, um anschaulich zu demonstrieren, dass er über Bytes() von EncapsulationKey und NewEncapsulationKeyX extrahiert und erneut verwendet werden kann.
    // In der Praxis entspricht dieser Vorgang der Umwandlung des in Textform veröffentlichten EncapsulationKey des Empfängers in ein Objekt durch den Sender.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Mittels Encapsulate erzeugt der Sender den Geheimtext und den gemeinsamen Schlüssel.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Der private Schlüssel des Empfängers wurde bewusst dupliziert, um das Speichern und Wiedereinlesen zu veranschaulichen.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Der Empfänger wendet Decapsulate mit seinem privaten Schlüssel auf den Geheimtext an, um einen weiteren gemeinsamen Schlüssel zu erzeugen.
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

Im Ergebnis lässt sich bestätigen, dass identische gemeinsame Schlüssel derselben Größe erzeugt werden!

Dieser Code kann auch im [Playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip) eingesehen werden.

## Fazit

Die Spezifikationen, Sicherheitsniveaus sowie die Größen der privaten Schlüssel, öffentlichen Schlüssel und Signaturen bzw. Geheimtexte der einzelnen Algorithmen lassen sich wie folgt zusammenfassen. Sämtliche Verfahren weisen, ganz ihrem Status als PQC entsprechend, beachtliche Größen auf.

| Algorithmus | NIST-Sicherheitsstufe | Größe des privaten Schlüssels | Größe des öffentlichen Schlüssels | Größe der Signatur/des Geheimtextes |
| ----------- | --------------------- | ----------------------------- | --------------------------------- | ----------------------------------- |
| ML-DSA-44   | 2                     | 2,560                         | 1,312                             | 2,420                               |
| ML-DSA-65   | 3                     | 4,032                         | 1,952                             | 3,309                               |
| ML-DSA-87   | 5                     | 4,896                         | 2,592                             | 4,627                               |
| ML-KEM-512  | 1                     | 1,632                         | 800                               | 768                                 |
| ML-KEM-768  | 3                     | 2,400                         | 1,184                             | 1,088                               |
| ML-KEM-1024 | 5                     | 3,168                         | 1,568                             | 1,568                               |

Es ist zu erwarten, dass diese Algorithmen eine hinreichend sichere Nutzung des Internets selbst im Zeitalter von Quantencomputern ermöglichen; aufgrund der vergleichsweise großen Schlüssel sowie Signatur- und Geheimtextlängen dürfte jedoch ein erhöhter Rechenaufwand unvermeidlich sein.

Dennoch sind die einzelnen Algorithmen in der Programmiersprache Go effizient implementiert, sodass zu hoffen ist, dass sie an geeigneten Stellen aktiv zum Schutz Ihrer Sicherheit eingesetzt werden!
