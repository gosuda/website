---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Utilização de MLDSA e MLKEM na Linguagem Go
description: Apresentamos a forma de utilização da criptografia pós-quântica MLDSA e MLKEM na linguagem Go, oferecendo as características de cada algoritmo e exemplos de código.
language: pt
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## Visão Geral

### Contexto

Há bastante tempo, a elevada capacidade computacional dos computadores quânticos tem sido reconhecida como uma ameaça aos sistemas criptográficos convencionais. Isso ocorre porque algoritmos tradicionais, tais como RSA ou ECC, correm o risco de serem decifrados devido ao poder de processamento desses computadores quânticos. Contudo, à medida que o conceito de computação quântica começou a se concretizar há vários anos, alternativas passaram a ser pesquisadas e desenvolvidas, e o NIST tem conduzido a padronização de PQC (criptografia pós-quântica).

### MLDSA e MLKEM

Finalmente, em agosto de 2024, o NIST adotou como padrões os algoritmos MLKEM e MLDSA, baseados em CRYSTALS-Kyber e CRYSTALS-Dilithium, respectivamente. Ambos os algoritmos operam com fundamento no problema denominado MLWE (Module Learning with Errors). Essa abordagem é denominada criptografia baseada em reticulados.

A criptografia baseada em reticulados é, como o próprio nome indica, um sistema criptográfico fundamentado na dificuldade de problemas matemáticos definidos sobre reticulados. Embora eu não possua um conhecimento matemático aprofundado sobre o tema, resumindo em uma única frase, trata-se do `problema de resolver equações lineares com ruído sobre um reticulado modular`. Não é simples dimensionar o grau exato de complexidade, mas afirma-se que tais problemas são suficientemente difíceis a ponto de não poderem ser resolvidos nem mesmo por computadores quânticos.

## MLDSA

Primeiramente, examinemos o algoritmo MLDSA.

### Estrutura

Como o próprio nome sugere, o MLDSA é um algoritmo de assinatura assimétrica que compreende as duas etapas a seguir:

1. Geração de assinatura: utilização da chave privada para gerar a assinatura referente a uma mensagem.
2. Verificação de assinatura: utilização da chave pública para confirmar a validade da assinatura gerada.

Além disso, o MLDSA apresenta as seguintes 3 características:

1. strong existential unforgeability: não é possível gerar outra assinatura válida a partir de uma assinatura e de uma chave pública existentes.
2. chosen message attack: não é possível gerar uma nova assinatura válida utilizando a chave pública a partir da assinatura de qualquer mensagem.
3. side-channel attack: oferece elevada segurança ao empregar continuamente novos valores aleatórios e valores pseudoaleatórios derivados da mensagem durante a assinatura.
4. domain separation: previne problemas recorrentes de segurança ao assegurar o uso de uma seed distinta para cada conjunto distinto de parâmetros.

### Código

A seguir, apresento um código de exemplo simples na linguagem Go.  
Neste exemplo, foi utilizado o mldsa da biblioteca [cloudflare/circl](github.com/cloudflare/circl).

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
    // Gera as chaves de acordo com a especificação mldsa44.
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // Gera a assinatura.
    // Um ponto de atenção é que, na versão atual de 22 de dezembro de 2024, ocorrerá um erro caso não seja utilizado crypto.Hash(0).
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // Invoca o scheme da chave pública para realizar a verificação.
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> O valor da assinatura foi omitido por ser excessivamente extenso. Caso deseje visualizar o conteúdo integral, execute o código no [playground](https://go.dev/play/p/nqbUnKpFW3j).

Embora tenha sido codificado em base64, um tamanho de 3228 bytes pode mostrar-se consideravelmente oneroso.  
Considerando que, em breve, talvez precisemos transmitir assinaturas desse porte para resistir aos computadores quânticos, tal dimensão revela-se de fato um tanto pesada.

## MLKEM

### Estrutura

O MLKEM é um mecanismo de encapsulamento de chaves (Key Encapsulation Mechanism). Um KEM é um algoritmo que utiliza criptografia de chave pública para permitir a geração de uma chave compartilhada entre duas partes. O mecanismo de troca de chaves do MLKEM percorre as etapas a seguir:

1. Encapsulamento de chave: o remetente utiliza a chave pública do destinatário para gerar uma mensagem criptografada (cipher text) e uma chave compartilhada (shared key). Essa mensagem criptografada é inicialmente enviada ao destinatário para sua utilização.
2. Desencapsulamento de chave: o destinatário utiliza sua chave privada para extrair a chave compartilhada a partir da mensagem criptografada.

O MLKEM possui, ao todo, 3 conjuntos de parâmetros: MLKEM-512, MLKEM-768 e MLKEM-1024. Quanto menor o parâmetro, menores serão a chave e o texto cifrado gerados; quanto maior o parâmetro, mais extensos serão a chave e o texto cifrado, proporcionando também um nível de segurança superior.

### Código

Como o MLKEM está previsto para ser adicionado no go 1.24, foi utilizada a versão go 1.24rc1, disponível no momento presente.

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // Gera a PrivateKey do destinatário.
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // No MLKEM, utiliza-se o termo EncapsulationKey em vez de PublicKey.
	receiverPubKey := receiverKey.EncapsulationKey()

    // A chave foi duplicada de forma simples para demonstrar que é possível extraí-la e reutilizá-la por meio de Bytes() e NewEncapsulationKeyX da EncapsulationKey.
    // Naturalmente, em um cenário real, esse processo corresponde à etapa em que o remetente converte em objeto a EncapsulationKey pública do destinatário.
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // Por meio de Encapsulate, o remetente gera o texto cifrado e a chave compartilhada.
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // A chave privada do destinatário foi intencionalmente duplicada para demonstrar seu armazenamento e posterior recuperação.
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // O destinatário utiliza sua chave privada para aplicar Decapsulate ao texto cifrado, gerando a chave compartilhada correspondente.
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

Como resultado, pode-se confirmar que são geradas chaves compartilhadas de mesmo tamanho!

Este código também pode ser verificado no [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip).

## Conclusão

As especificações, o nível de segurança e os tamanhos da chave privada, da chave pública e da assinatura ou texto cifrado de cada algoritmo podem ser resumidos conforme a tabela a seguir. Cada um deles apresenta dimensões expressivas, compatíveis com a designação de PQC.

| Algoritmo   | Nível de Segurança NIST | Tamanho da Chave Privada | Tamanho da Chave Pública | Tamanho da Assinatura/Texto Cifrado |
| ----------- | ----------------------- | ------------------------ | ------------------------ | ----------------------------------- |
| ML-DSA-44   | 2                       | 2,560                    | 1,312                    | 2,420                               |
| ML-DSA-65   | 3                       | 4,032                    | 1,952                    | 3,309                               |
| ML-DSA-87   | 5                       | 4,896                    | 2,592                    | 4,627                               |
| ML-KEM-512  | 1                       | 1,632                    | 800                      | 768                                 |
| ML-KEM-768  | 3                       | 2,400                    | 1,184                    | 1,088                               |
| ML-KEM-1024 | 5                       | 3,168                    | 1,568                    | 1,568                               |

Espera-se que esses algoritmos nos permitam utilizar uma internet suficientemente segura mesmo diante da existência de computadores quânticos; contudo, em razão do aumento relativo nos tamanhos das chaves e das assinaturas ou textos cifrados, parece inevitável que haja uma maior carga computacional.

Ainda assim, considerando que cada algoritmo está implementado de maneira eficaz na linguagem Go, espera-se que sejam ativamente empregados nos contextos apropriados para proteger a sua segurança.
