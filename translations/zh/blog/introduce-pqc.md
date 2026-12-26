---
id: df2ea4cfe0d5ec72a92e1b3cfd4156f2
author: snowmerak
title: Go 语言中的 MLDSA 与 MLKEM 应用
description: 探讨在 Go 语言中使用后量子密码学算法 MLDSA 与 MLKEM 的方法，并阐述各算法的特性及代码示例。
language: zh
date: 2024-12-22T08:17:58.797764292Z
path: /blog/posts/usage-of-mldsa-and-mlkem-in-the-go-language-zb0442110
category: security
---

## 概述

### 背景

长期以来，量子计算机的高速运算能力一直被视为对现有密码学体系的威胁。这是因为在量子计算机如此强大的算力面前，现有的 RSA 或 ECC 等算法均存在被破解的可能性。然而，随着量子计算机这一概念在数年前逐渐显现出可行性，针对其替代方案的研究与开发亦随之展开，NIST 也一直在推进 PQC（后量子密码学）的标准化工作。

### MLDSA 与 MLKEM

最终，NIST 于 2024 年 8 月正式采纳基于 CRYSTALS-Kyber 与 CRYSTALS-Dilithium 的 MLKEM 与 MLDSA 作为标准。这两种算法均基于名为 MLWE（Module Learning with Errors）的数学难题运行。我们将此类形式称为基于格的密码学。

顾名思义，基于格的密码学是一种建立在格上数学问题求解难度之上的密码系统。尽管笔者对此并不具备深厚的数学知识，但若用一句话概括，据称其本质为`在模格上求解含噪声线性方程组的问题`。虽然难以直观感受其求解难度究竟有多大，但据称这类问题困难到即便使用量子计算机也无法求解。

## MLDSA

首先，我们来探讨 MLDSA。

### 结构

正如其名称所示，MLDSA 是一种非对称签名算法，总共包含以下两个步骤。

1. 生成签名：使用私钥为消息生成签名
2. 验证签名：使用公钥确认所生成签名的有效性

此外，MLDSA 具有以下 3 项特性。

1. strong existential unforgeability：无法通过单个签名和公钥生成另一个有效签名。
2. chosen message attack：即便拥有任意消息的签名，也无法仅凭公钥生成新的有效签名。
3. side-channel attack：在签名过程中持续使用新的随机值以及从消息派生的伪随机值，从而具备更高的安全性。
4. domain separation：确保对不同参数使用不同的 seed，从而预防重复性的安全问题。

### 代码

下面展示一段简明的 Go 语言示例代码。  
本示例使用了 [cloudflare/circl](github.com/cloudflare/circl) 中的 mldsa。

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
    // 按照 mldsa44 规范生成密钥。
	pub, priv, err := mldsa44.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}

	message := []byte("Hello, World!")

    // 生成签名。
    // 需注意，以 24 年 12 月 22 日当前版本为准，若非 crypto.Hash(0) 将会引发错误。
	signature, err := priv.Sign(rand.Reader, message, crypto.Hash(0))
	if err != nil {
		panic(err)
	}

	encodedSignature := base64.URLEncoding.EncodeToString(signature)
	fmt.Println(len(encodedSignature), encodedSignature)

    // 调用公钥的 scheme 以执行验证。
	ok := pub.Scheme().Verify(pub, message, signature, nil)
	fmt.Println(ok)
}
```

```
3228 oaSaOA-...
true
```

> 由于签名值过长，此处予以省略。如需查看完整内容，请在 [playground](https://go.dev/play/p/nqbUnKpFW3j) 中运行。

尽管经过了 base64 编码，但产生 3228 字节的数据量仍令人略感沉重。  
想到不久之后我们或许需要以如此规模的签名来抵御量子计算机，确实令人感到些许负担。

## MLKEM

### 结构

MLKEM 是一种密钥封装机制（Key Encapsulation Mechanism）。KEM 是指利用公钥密码体制在通信双方之间生成共享密钥的算法。MLKEM 的密钥交换机制经历以下过程。

1. 密钥封装：发送方使用接收方的公钥生成加密消息（cipher text）与共享密钥（shared key）。随后，该加密消息会被初步传输给接收方以供使用。
2. 密钥解封装：接收方使用自身私钥从加密消息中提取共享密钥。

MLKEM 共有 3 组参数，分别为 MLKEM-512、MLKEM-768 与 MLKEM-1024；参数越小，生成的密钥和密文越短；参数越大，生成的密钥和密文越长，同时安全级别也越高。

### 代码

由于 MLKEM 预计将在 go 1.24 中新增，故本示例使用了当前可用的 go 1.24rc1。

```go
package main

import (
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
)

func main() {
    // 生成接收方的 PrivateKey。
	receiverKey, err := mlkem.GenerateKey1024()
	if err != nil {
		panic(err)
	}

    // 在 MLKEM 中，使用的是 EncapsulationKey 而非 PublicKey 这一术语。
	receiverPubKey := receiverKey.EncapsulationKey()

    // 此处进行复制仅为了简要展示可通过 EncapsulationKey 的 Bytes() 与 NewEncapsulationKeyX 提取并重新使用密钥。
    // 当然，在实际应用中，该过程可视为发送方将以文本形式公开的接收方 EncapsulationKey 还原为对象的过程。
	clonedReceiverPubKey, err := mlkem.NewEncapsulationKey1024(receiverPubKey.Bytes())
	if err != nil {
		panic(err)
	}

    // 发送方通过 Encapsulate 生成密文与共享密钥。
	cipherText, SenderSharedKey := clonedReceiverPubKey.Encapsulate()

    // 此处特意进行复制，以展示如何保存并读取接收方的私钥。
	clonedReceiverKey, err := mlkem.NewDecapsulationKey1024(receiverKey.Bytes())
	if err != nil {
		panic(err)
	}

    // 接收方使用私钥对密文执行 Decapsulate，从而生成另一份共享密钥。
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

最终可以确认，双方生成了长度与内容均完全相同的共享密钥！

该代码亦可在 [playground](https://go.dev/play/p/n_cxNp435Qn?v=gotip) 中查阅。

## 结论

各算法的规范、安全级别，以及私钥、公钥、签名或密文的大小可汇总如下。各参数规模之庞大，可谓名副其实地无愧于 PQC 之名。

| 算法 | NIST 安全级别 | 私钥大小 | 公钥大小 | 签名/密文大小 |
| ----------- | -------------- | ------------ | ------------ | ---------------- |
| ML-DSA-44   | 2              | 2,560        | 1,312        | 2,420            |
| ML-DSA-65   | 3              | 4,032        | 1,952        | 3,309            |
| ML-DSA-87   | 5              | 4,896        | 2,592        | 4,627            |
| ML-KEM-512  | 1              | 1,632        | 800          | 768              |
| ML-KEM-768  | 3              | 2,400        | 1,184        | 1,088            |
| ML-KEM-1024 | 5              | 3,168        | 1,568        | 1,568            |

我们期待凭借这些算法，即使在量子计算环境下也能享有足够安全的互联网；但与此同时，相对庞大的密钥及签名/密文尺寸势必导致更高的计算开销，这一点似乎难以避免。

即便如此，由于 Go 语言对各项算法均提供了高效的实现，期待其能够在恰当的场景中被积极用于保障各位的系统安全。