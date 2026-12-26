---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Go 标准加密库的 FIPS 140-2 与 FIPS 140-3 实现结构
description: 分析集成外部 C OpenSSL Provider 的局限性，并探讨从 BoringCrypto（FIPS 140-2）到原生 Go 标准 crypto package 的 FIPS 140-3 模式、Fail-Fast 验证、Hedged ECDSA 及 DRBG 结构。
language: zh
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 ( Federal Information Processing Standard Publication 140 )

**FIPS 140** 是由美国 NIST 制定的加密模块安全认证标准。该标准用于评估特定加密模块或库是否符合 NIST 定义的安全要求。因此，通过 FIPS 140 认证意味着该模块具备**官方认可的可信安全性**，能够应用于金融、医疗、国防等对安全性要求严苛的领域。

FIPS 140 自 1994 年首次颁布以来，已分别于 2001 年修订为 FIPS 140-2，并于 2019 年修订为 FIPS 140-3。时至今日，仍有大量系统与应用程序要求满足 FIPS 140-2 或 FIPS 140-3 认证。

## FIPS 140 与编程语言

正因如此，通过 FIPS 140 认证的加密模块在众多编程语言与运行环境中被视作事实上的标准。代表性模块包括 OpenSSL、BoringSSL、LibreSSL 和 NSS 等，它们在安全关键型应用中得到了最为广泛的应用。

大多数 FIPS 140 认证模块均由 C 或 C++ 编写。因此，PHP、Python、JavaScript 等语言并非直接使用这些模块，而是通过集成外部 Provider 模块的方式构建 FIPS 环境。然而，这种做法存在若干局限性：

- **版本不匹配问题**

  FIPS 140 认证仅针对特定版本授予。因此，若要使用最新版本的模块，必须重新经过认证流程；在此期间，应用程序所使用的模块与已获 FIPS 认证的模块之间可能出现版本不一致。一旦使用了未经授权的版本，该环境便不再被视作符合 FIPS 认证的环境。

- **动态加载与性能损耗**

  多数语言以动态库的形式加载并使用 FIPS 140 认证模块。这种方式可能在初始化与运行过程中引发性能下降，且若在运行时出现问题，将直接危及整个应用程序的稳定性。

- **安全漏洞**

  如前所述，在类似 OpenSSL Provider 这样的外部模块集成架构中，该模块的安全漏洞存在直接波及应用程序的风险。此外，应用程序与外部模块之间的通信层本身亦构成了额外的攻击面，需要引入专门的安全层加以防护。这无疑增加了系统复杂度，从而可能诱发难以预料的漏洞。

## FIPS 140 与 Golang

出于上述原因，Golang 采取了截然不同的策略。Go 选择不依赖外部工具，而是直接在官方加密库中原生支持 FIPS 140 认证。因此，开发者无需安装或配置额外的 Provider，只需继续使用标准的 `crypto` package，并启用 FIPS 认证模式（`GOFIPS=1`）即可。在此过程中，与外部模块之间的通信边界被彻底消除，安全性得以增强；同时，仅需部署静态编译的单一二进制文件，运维工作也大幅简化。

### FIPS 140-2 与 Golang

为此，Golang 将源自 BoringSSL 的 BoringCrypto 模块嵌入 Go 运行时，从而取得了 FIPS 140-2 认证。自 Go 1.19 版本起，BoringCrypto 可在特定发行版中启用，使 Go 应用程序无需依赖外部模块即可构建 FIPS 140-2 认证环境。

然而，由于 BoringCrypto 基于 OpenSSL 构建，依然存在对 C 语言的依赖。因此，Go 应用程序无法编译为完全独立的二进制文件，仍受限于必须一并分发所需 C 库的约束。

### FIPS 140-3 与 Golang

为克服这一局限，Go 团队依据 FIPS 140-3 规范对现有的 Go 标准 `crypto` 库进行了重构与改进。该改进模块自 Go 1.21 版本起作为实验性特性提供，目前正处于 NIST 的 FIPS 140-3 认证审查阶段。
[NIST FIPS 140-3 审查中模块列表](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

这充分体现了 Go 加密库的成熟度，也使 Go 得以通过完全独立的单一二进制文件提供 FIPS 140-3 认证环境。

此外，Go 团队并未止步于仅仅满足 FIPS 140-3 标准，而是进一步强化了其内建的安全性：

- **Fail Fast**

  Go 的 FIPS 模式采用 Fail Fast 安全模型：一旦调用未经认证的算法，便会通过 `panic` 立即中止执行。与其他语言的 Provider 模式仍保留 fallback 可能性不同，这一设计在安全性与合规性方面提供了更为严格且明确的保障。

- **Hedged Signature**

  FIPS 140-3 标准推荐在 ECDSA 签名时采用 RFC6979 方式。而 Go 在此基础上进一步引入了 Hedged 机制，以更有效地抵御签名过程中可能出现的 side-channel attack。

- **增强的随机数生成器**

  Go 的随机数生成器在采用用户空间 DRBG（Deterministic Random Bit Generator）的同时，还额外注入了来自操作系统内核的 entropy，从而确保在用户空间与内核空间均能生成高质量的随机数。这一机制进一步巩固了随机数生成器的安全性。
