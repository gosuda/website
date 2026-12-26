---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Arquitectura de implementación de FIPS 140-2 y FIPS 140-3 en la librería estándar criptográfica de Go
description: Analiza las limitaciones de la integración con un OpenSSL Provider externo en C y aborda desde BoringCrypto (FIPS 140-2) hasta el modo FIPS 140-3 del paquete estándar crypto nativo de Go, la validación Fail-Fast, Hedged ECDSA y la arquitectura DRBG.
language: es
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 ( Federal Information Processing Standard Publication 140 )

**FIPS 140** es un estándar de certificación de seguridad para módulos criptográficos establecido por el NIST de los Estados Unidos. Este estándar evalúa si un módulo o librería criptográfica específica cumple con los requisitos de seguridad definidos por el NIST. Por consiguiente, superar la certificación FIPS 140 implica que dicho módulo posee un nivel de **seguridad oficialmente fiable** y que puede emplearse en sectores donde la seguridad resulta crítica, como las finanzas, la sanidad y la defensa.

Desde su promulgación inicial en 1994, FIPS 140 fue revisado a FIPS 140-2 en 2001 y a FIPS 140-3 en 2019. Incluso en la actualidad, numerosos sistemas y aplicaciones exigen la certificación FIPS 140-2 o FIPS 140-3.

## FIPS 140 y los lenguajes de programación

Por este motivo, los módulos criptográficos certificados bajo FIPS 140 se emplean prácticamente como estándares de facto en diversos lenguajes de programación y entornos. Entre los más representativos se encuentran OpenSSL, BoringSSL, LibreSSL y NSS, que figuran entre los módulos más ampliamente utilizados en aplicaciones donde la seguridad es primordial.

La mayoría de los módulos certificados bajo FIPS 140 están escritos en C o C++. Debido a ello, en lenguajes como PHP, Python o JavaScript, en lugar de utilizar dichos módulos directamente, el entorno FIPS se configura mediante integración a través de un módulo Provider externo. Sin embargo, este enfoque presenta diversas limitaciones.

- **Problema de discordancia de versiones**

  La certificación FIPS 140 se otorga únicamente a una versión específica. Por lo tanto, para emplear una versión más reciente del módulo es preciso someterse nuevamente al proceso de certificación, y durante este intervalo puede producirse una discrepancia entre la versión del módulo que utiliza la aplicación y la versión certificada bajo FIPS. Si se emplea una versión no autorizada, dicho entorno deja de considerarse un entorno certificado FIPS.

- **Carga dinámica y degradación del rendimiento**

  La mayoría de los lenguajes cargan los módulos certificados bajo FIPS 140 en forma de librerías dinámicas. Este método puede provocar una degradación del rendimiento durante las fases de inicialización y ejecución y, si surge un problema en runtime, conlleva el riesgo de afectar directamente la estabilidad global de la aplicación.

- **Vulnerabilidades de seguridad**

  Como se ha mencionado anteriormente, en una arquitectura que integra módulos externos como OpenSSL Provider, existe el riesgo de que las vulnerabilidades de seguridad de dicho módulo se propaguen directamente a la aplicación. Asimismo, la propia capa de comunicación entre la aplicación y el módulo externo se convierte en una superficie de ataque adicional, lo que exige una capa de seguridad independiente para protegerla. Esto incrementa la complejidad y puede dar lugar a vulnerabilidades imprevistas.

## FIPS 140 y Golang

Por tales razones, Golang adoptó una estrategia distinta. Go optó por ofrecer soporte directo para la certificación FIPS 140 en su librería criptográfica oficial, sin depender de herramientas externas. En consecuencia, el desarrollador no necesita instalar ni configurar un Provider adicional; basta con utilizar el paquete estándar crypto y activar el modo certificado FIPS (GOFIPS=1). En este proceso se elimina la frontera de comunicación con módulos externos, reforzando la seguridad, y se simplifica la operación al requerir únicamente el despliegue de un único binario compilado estáticamente.

### FIPS 140-2 y Golang

Para lograrlo, Golang integró el módulo BoringCrypto, derivado de BoringSSL, en el runtime de Go para obtener la certificación FIPS 140-2. BoringCrypto puede habilitarse en determinadas distribuciones a partir de la versión Go 1.19, lo que permite que las aplicaciones Go configuren un entorno certificado FIPS 140-2 sin requerir módulos externos adicionales.

No obstante, dado que BoringCrypto está basado en OpenSSL, persistía una dependencia respecto al lenguaje C. Por consiguiente, las aplicaciones Go no se compilaban en un binario completamente independiente, y existía la restricción de tener que distribuir conjuntamente las librerías en C necesarias.

### FIPS 140-3 y Golang

Con el fin de superar estas limitaciones, el equipo de Go mejoró la librería estándar existente crypto para adecuarla a la especificación FIPS 140-3. Este módulo perfeccionado comenzó a ofrecerse de manera experimental a partir de la versión Go 1.21 y actualmente se encuentra en proceso de evaluación para la certificación FIPS 140-3 del NIST.
[Lista de módulos en proceso de evaluación FIPS 140-3 del NIST](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Esto demuestra la madurez de la librería criptográfica de Go y ha permitido que Go ofrezca un entorno certificado FIPS 140-3 mediante un único binario totalmente independiente.

Además, el equipo de Go no se limitó a cumplir con el estándar FIPS 140-3, sino que reforzó la seguridad por iniciativa propia.

- **Fail Fast**

  El modo FIPS de Go aplica el modelo de seguridad Fail Fast, de modo que si se invoca un algoritmo no certificado, la ejecución se interrumpe de inmediato mediante un panic. A diferencia de los modelos basados en Provider de otros lenguajes, que dejan abierta la posibilidad de un fallback, esto ofrece una garantía más estricta y clara en términos de seguridad y cumplimiento normativo.

- **Hedged Signature**

  El estándar FIPS 140-3 recomienda el método RFC6979 para la firma ECDSA. No obstante, Go incorpora adicionalmente el enfoque Hedged para responder con mayor robustez frente a ataques de canal lateral (side-channel attacks) que puedan producirse durante el proceso de firma.

- **Generador de números aleatorios reforzado**

  El generador de números aleatorios de Go emplea un DRBG (Deterministic Random Bit Generator) en espacio de usuario, al tiempo que inyecta entropía adicional proveniente del kernel del sistema operativo, generando así números aleatorios de alta calidad tanto en el espacio de usuario como en el espacio del kernel. Con ello se fortalece aún más la seguridad del generador de números aleatorios.