---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Using MLDSA and MLKEM in the Go Language
description: This article examines the usage of the post-quantum cryptography algorithms MLDSA and MLKEM in the Go language, providing the characteristics of each algorithm and code examples.
language: en
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Overview

### Background

For a considerable period, the rapid computational capability of quantum computers has been recognized as a threat to conventional cryptographic systems. This is because existing algorithms such as RSA and ECC may potentially be compromised by such computational power. However, as the concept of quantum computing began to materialize several years ago, alternative approaches commenced research and development, and NIST has been advancing the standardization of PQC (Post-Quantum Cryptography).

### MLDSA and MLKEM

Ultimately, in August 2024, NIST adopted MLKEM and MLDSA, which are based on CRYSTALS-Kyber and CRYSTALS-Dilithium, as standards. Both algorithms operate on the basis of a mathematical problem known as MLWE (Module Learning with Errors). We refer to this class of schemes as lattice-based cryptography.

As its name implies, lattice-based cryptography is a cryptographic system grounded in the computational hardness of mathematical problems defined on lattices. Although I do not possess profound mathematical expertise in this area, summarized in a single sentence it is described as `the problem of solving linear equations with noise in a module lattice`. While it is difficult to gauge precisely how intractable this problem is, it is stated to be sufficiently difficult that even quantum computers cannot solve it.

## MLDSA

First, let us examine MLDSA.

### Structure

As its name indicates, MLDSA is an asymmetric signature algorithm that proceeds through the following two stages in total.

1. Signature generation: Generating a signature for a message using a private key.
2. Signature verification: Confirming the validity of the generated signature using a public key.

Furthermore, MLDSA possesses the following three properties.

1. strong existential unforgeability: It is not possible to generate another valid signature from a given signature and public key.
2. chosen message attack: It is not possible to generate a new valid signature with the public key from a signature for any message.
3. side-channel attack: Security is enhanced by continuously employing fresh random values and pseudorandom values derived from the message during signing.
4. domain separation: Recurring security vulnerabilities are prevented by ensuring that distinct seeds are utilized for distinct parameters.

### Code

I will now present a concise example code in the Go language.  
This example utilizes mldsa from [cloudflare/circl](github.com/cloudflare/circl).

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
    // Generate keys according to the mldsa44 specification.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Generate the signature.
    // One point to note is that as of the current version on December 22, 2024, an error occurs if the value is not crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Verify by invoking the scheme of the public key.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> The signature value has been omitted because it is excessively long. If you wish to view the full output, please execute it in the [playground](https://go.dev/play/p/nqbUnKpFW3j).

Even accounting for base64 encoding, obtaining a length of 3228 bytes may be somewhat burdensome.  
Considering that in the near future we may have to exchange signatures of this size to defend against quantum computers, it is indeed somewhat burdensome.

## MLKEM

### Structure

MLKEM is a Key Encapsulation Mechanism. A KEM is an algorithm that enables two parties to generate a shared key by employing public-key cryptography. The key exchange mechanism of MLKEM proceeds through the following steps.

1. Key encapsulation: The sender uses the recipient's public key to generate an encrypted message (cipher text) and a shared key. This encrypted message is initially transmitted to the recipient for subsequent use.
2. Key decapsulation: The recipient uses their own private key to extract the shared key from the encrypted message.

MLKEM defines three parameter sets in total: MLKEM-512, MLKEM-768, and MLKEM-1024. Smaller parameter values yield smaller keys and ciphertexts, whereas larger values yield longer keys and ciphertexts alongside a higher level of security.

### Code

Because MLKEM is scheduled to be introduced in go 1.24, go 1.24rc1, which is available at the present time, was utilized.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Generate the recipient's PrivateKey.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // In MLKEM, the term EncapsulationKey is used rather than PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // This was cloned simply to demonstrate that a key can be extracted and reused via EncapsulationKey's Bytes() and NewEncapsulationKeyX.
    // Naturally, in practical usage, this process may be viewed as the sender reconstructing the recipient's publicly distributed textual EncapsulationKey into an object.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // The sender generates the ciphertext and shared key via Encapsulate.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // This was intentionally cloned to demonstrate storing and retrieving the recipient's private key.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // The recipient uses the private key to Decapsulate the ciphertext and derive another shared key.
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

Consequently, it can be confirmed that shared keys of identical size are generated.

This code can also be examined in the [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Conclusion

The specification, security level, private key size, public key size, and signature or ciphertext size of each algorithm can be summarized as follows. Befitting the designation PQC, each exhibits substantial sizes.

| Algorithm   | NIST Security Level | Private Key Size | Public Key Size | Signature/Ciphertext Size |
| ----------- | ------------------- | ---------------- | --------------- | ------------------------- |
| ML-DSA-44   | 2                   | 2,560            | 1,312           | 2,420                     |
| ML-DSA-65   | 3                   | 4,032            | 1,952           | 3,309                     |
| ML-DSA-87   | 5                   | 4,896            | 2,592           | 4,627                     |
| ML-KEM-512  | 1                   | 1,632            | 800             | 768                       |
| ML-KEM-768  | 3                   | 2,400            | 1,184           | 1,088                     |
| ML-KEM-1024 | 5                   | 3,168            | 1,568           | 1,568                     |

Through these algorithms, we anticipate being able to maintain a sufficiently secure internet even in the era of quantum computers; however, an increase in computational overhead due to the relatively larger key and signature/ciphertext sizes appears inevitable.

Nevertheless, because each algorithm is effectively implemented in the Go language, it is hoped that they will be actively employed in appropriate contexts to safeguard your security.