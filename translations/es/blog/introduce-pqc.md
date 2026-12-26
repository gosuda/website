---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Uso de MLDSA y MLKEM en el lenguaje Go
description: Se examina la utilización de los algoritmos de criptografía poscuántica MLDSA y MLKEM en el lenguaje Go, y se presentan las características de cada algoritmo junto con ejemplos de código.
language: es
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Resumen

### Antecedentes

Desde hace considerable tiempo, el rápido poder de cómputo de las computadoras cuánticas se ha reconocido como una amenaza para los esquemas criptográficos existentes. Esto se debe a que los algoritmos tradicionales como RSA o ECC podrían ser descifrados mediante dicha capacidad computacional de las computadoras cuánticas. Sin embargo, desde hace varios años, a medida que el concepto de la computación cuántica comenzó a materializarse, se inició la investigación y el desarrollo de alternativas, y el NIST ha venido llevando a cabo la estandarización de la PQC (criptografía poscuántica).

### MLDSA y MLKEM

Finalmente, en agosto de 2024, el NIST adoptó como estándares a MLKEM y MLDSA, basados en CRYSTALS-Kyber y CRYSTALS-Dilithium, respectivamente. Ambos algoritmos operan sobre un problema denominado MLWE (Module Learning with Errors). A este tipo de esquema se le denomina criptografía basada en retículas (lattice-based cryptography).

La criptografía basada en retículas, como su nombre indica, es un sistema criptográfico fundamentado en la dificultad de problemas matemáticos sobre retículas. Aunque no se posea un conocimiento matemático exhaustivo al respecto, resumido en una sola línea, se describe como `el problema de resolver ecuaciones lineales con ruido en una retícula modular`. Resulta difícil dimensionar cuán complejo es, pero se afirma que tales problemas son tan arduos que ni siquiera una computadora cuántica podría resolverlos.

## MLDSA

En primer lugar, se examinará MLDSA.

### Estructura

Como su nombre sugiere, MLDSA es un algoritmo de firma asimétrica que consta de un total de 2 etapas:

1. Generación de firma: se genera una firma para el mensaje utilizando la clave privada.
2. Verificación de firma: se comprueba la validez de la firma generada utilizando la clave pública.

Además, MLDSA presenta las siguientes 3 características:

1. strong existential unforgeability: no es posible generar otra firma válida a partir de una firma y una clave pública.
2. chosen message attack: tampoco es posible generar una nueva firma válida con la clave pública a partir de la firma de cualquier mensaje.
3. side-channel attack: se logra una alta seguridad mediante el uso continuo de un nuevo valor aleatorio y un valor pseudoaleatorio derivado del mensaje durante la firma.
4. domain separation: se previenen problemas de seguridad recurrentes al garantizar el uso de un seed distinto para diferentes parámetros.

### Código

A continuación, se presenta un breve código de ejemplo en el lenguaje Go.  
En este ejemplo se ha utilizado mldsa de [cloudflare/circl](github.com/cloudflare/circl).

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
    // Genera las claves según la especificación mldsa44.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Genera la firma.
    // Una precaución a tener en cuenta es que, según la versión actual al 22 de diciembre de 2024, se produce un error si no se utiliza crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Realiza la verificación invocando el scheme de la clave pública.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> El valor de la firma se ha omitido por ser excesivamente extenso. Si se desea observar el texto completo, se puede ejecutar en el [playground](https://go.dev/play/p/nqbUnKpFW3j).

Aunque esté codificado en base64, obtener 3228 bytes resultará un tanto gravoso.  
Pensar que próximamente podría ser necesario intercambiar este tamaño como firma para hacer frente a las computadoras cuánticas resulta ciertamente oneroso.

## MLKEM

### Estructura

MLKEM es un Key Encapsulation Mechanism (mecanismo de encapsulación de claves). Un KEM es un algoritmo que permite generar una clave compartida entre dos partes utilizando criptografía de clave pública. El mecanismo de intercambio de claves de MLKEM sigue el siguiente proceso:

1. Encapsulación de clave: el emisor utiliza la clave pública del receptor para generar un mensaje cifrado (cipher text) y una clave compartida (shared key). Este mensaje cifrado se envía inicialmente al receptor para su uso.
2. Desencapsulación de clave: el receptor utiliza su propia clave privada para extraer la clave compartida del mensaje cifrado.

Existen un total de 3 parámetros en MLKEM: MLKEM-512, MLKEM-768 y MLKEM-1024; cuanto menor es el valor, más pequeñas son la clave y el texto cifrado, y cuanto mayor es el valor, más extensos son la clave y el texto cifrado, ofreciendo además un nivel de seguridad superior.

### Código

Dado que MLKEM está previsto para incorporarse en Go 1.24, se ha utilizado go 1.24rc1, la versión disponible en este momento.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Genera la PrivateKey del receptor.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // En MLKEM se utiliza el término EncapsulationKey en lugar de PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // Se ha clonado de forma sencilla para demostrar que la clave puede extraerse y reutilizarse mediante Bytes() de EncapsulationKey y NewEncapsulationKeyX.
    // Por supuesto, en un uso real, este proceso puede interpretarse como la instancia en que el emisor convierte en un objeto la EncapsulationKey del receptor que se encontraba publicada en formato de texto.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // El emisor genera el texto cifrado y la clave compartida mediante Encapsulate.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // Se ha clonado deliberadamente para mostrar cómo se almacena y recupera la clave privada del receptor.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // El receptor utiliza la clave privada para aplicar Decapsulate al texto cifrado y generar otra clave compartida.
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

Como resultado, se puede verificar que se generan claves compartidas del mismo tamaño.

Este código también puede verificarse en el [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Conclusión

Las especificaciones, el nivel de seguridad y los tamaños de clave privada, clave pública, firma o texto cifrado de cada algoritmo pueden resumirse de la siguiente manera. Cada uno ostenta un tamaño considerable, haciendo honor al nombre PQC.

| Algoritmo   | Nivel de seguridad NIST | Tamaño de clave privada | Tamaño de clave pública | Tamaño de firma/texto cifrado |
| ----------- | ----------------------- | ----------------------- | ----------------------- | ----------------------------- |
| ML-DSA-44   | 2                       | 2,560                   | 1,312                   | 2,420                         |
| ML-DSA-65   | 3                       | 4,032                   | 1,952                   | 3,309                         |
| ML-DSA-87   | 5                       | 4,896                   | 2,592                   | 4,627                         |
| ML-KEM-512  | 1                       | 1,632                   | 800                     | 768                           |
| ML-KEM-768  | 3                       | 2,400                   | 1,184                   | 1,088                         |
| ML-KEM-1024 | 5                       | 3,168                   | 1,568                   | 1,568                         |

Se espera que mediante estos algoritmos sea posible utilizar una Internet suficientemente segura incluso ante las computadoras cuánticas; no obstante, parece inevitable que se requiera un mayor volumen de cómputo debido al tamaño relativamente superior de las claves y de las firmas o textos cifrados.

Aun así, dado que cada algoritmo está implementado de manera eficiente en el lenguaje Go, se espera que sean empleados activamente en los contextos adecuados para resguardar la seguridad.
