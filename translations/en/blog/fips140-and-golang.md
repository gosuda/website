---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Architecture of FIPS 140-2 and FIPS 140-3 Implementations in the Go Standard Cryptographic Library
description: Analyzes the limitations of external C OpenSSL Provider integration and examines BoringCrypto (FIPS 140-2) through the native Go standard crypto package's FIPS 140-3 mode, Fail-Fast verification, Hedged ECDSA, and DRBG architecture.
language: en
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 (Federal Information Processing Standard Publication 140)

**FIPS 140** is a cryptographic module security certification standard established by the U.S. NIST. This standard evaluates whether a given cryptographic module or library satisfies the security requirements defined by NIST. Consequently, passing FIPS 140 certification signifies that the module possesses **officially trustworthy security** and may be utilized in security-critical domains such as finance, healthcare, and national defense.

Since its initial establishment in 1994, FIPS 140 was revised to FIPS 140-2 in 2001 and to FIPS 140-3 in 2019. Even today, numerous systems and applications continue to require FIPS 140-2 or FIPS 140-3 certification.

## FIPS 140 and Programming Languages

For this reason, cryptographic modules certified under FIPS 140 are used as de facto standards across various programming languages and environments. Notable examples include OpenSSL, BoringSSL, LibreSSL, and NSS, which are the most widely adopted modules in security-sensitive applications.

Most FIPS 140 certified modules are written in C or C++. Consequently, languages such as PHP, Python, and JavaScript configure FIPS environments by integrating these modules through external Provider modules rather than using them directly. However, this approach exhibits several limitations.

- **Version Mismatch Issues**

  FIPS 140 certification is granted only for specific versions. Therefore, using a newer version of a module requires undergoing the certification process anew, during which a version mismatch may occur between the module used by the application and the FIPS-certified module. If an unapproved version is used, the environment is no longer regarded as FIPS-certified.

- **Dynamic Loading and Performance Degradation**

  Most languages load FIPS 140 certified modules in the form of dynamic libraries. This approach can induce performance degradation during initialization and execution, and any runtime failure poses a risk of directly impacting the overall stability of the application.

- **Security Vulnerabilities**

  As noted above, in an architecture that integrates external modules such as an OpenSSL Provider, security vulnerabilities in that module risk propagating directly to the application. Furthermore, the communication layer between the application and the external module itself becomes an additional attack surface, necessitating a separate security layer to protect it. This increases complexity and can introduce unforeseen vulnerabilities.

## FIPS 140 and Golang

For these reasons, Golang adopted a different strategy. Go chose to support FIPS 140 certification directly within its official cryptographic library rather than relying on external tools. As a result, developers do not need to install or configure a separate Provider; they simply continue using the standard crypto package while enabling FIPS-certified mode (GOFIPS=1). In this process, the communication boundary with external modules is eliminated, strengthening security, and operations are simplified since only a single statically compiled binary needs to be deployed.

### FIPS 140-2 and Golang

To achieve this, Golang embedded the BoringCrypto module derived from BoringSSL into the Go runtime to obtain FIPS 140-2 certification. BoringCrypto can be enabled in specific distributions starting from Go 1.19, allowing Go applications to establish a FIPS 140-2 certified environment without separate external modules.

However, because BoringCrypto is based on OpenSSL, a C language dependency still remained. Consequently, Go applications could not be built as completely standalone binaries, and there was a constraint requiring the necessary C libraries to be distributed alongside them.

### FIPS 140-3 and Golang

To overcome these limitations, the Go team improved the existing Go standard crypto library to conform to FIPS 140-3 specifications. This enhanced module began to be provided experimentally starting with Go 1.21 and is currently undergoing NIST FIPS 140-3 certification review.
[NIST FIPS 140-3 Modules In Process List](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

This demonstrates the maturity of the Go cryptographic library and enables Go to provide a FIPS 140-3 certified environment as a completely standalone single binary.

Furthermore, the Go team did not stop at merely satisfying the FIPS 140-3 standard, but also independently reinforced its security.

- **Fail Fast**

  Go's FIPS mode applies a Fail Fast security model, immediately halting execution with a panic whenever an uncertified algorithm is invoked. Unlike the Provider-based models of other languages that leave open the possibility of fallback, this provides stricter and clearer guarantees in terms of security and regulatory compliance.

- **Hedged Signature**

  The FIPS 140-3 standard recommends the RFC6979 scheme for ECDSA signatures. In addition to this, Go introduces a Hedged scheme to provide stronger resistance against side-channel attacks that may occur during the signing process.

- **Hardened Random Number Generator**

  Go's random number generator utilizes a user-space DRBG (Deterministic Random Bit Generator) while additionally injecting entropy from the operating system kernel, thereby generating high-quality random numbers not only in user space but also in kernel space. Through this mechanism, the security of the random number generator is further strengthened.