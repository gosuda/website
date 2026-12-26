---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Generación distribuida de identificadores únicos de 64 bits con el Sparx64 Block Cipher'
description: Generador distribuido de identificadores únicos de 64 bits que combina un timestamp de 30 bits, un node ID de 17 bits, un local counter de 17 bits y el Sparx64 ARX block cipher para obtener identificadores impredecibles.
language: es
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Considérese una situación en la que es necesario generar números aleatorios únicos de 64 bits y las partes externas no deben poder predecir el número siguiente ni el anterior.

En este escenario, se puede generar un valor aleatorio de 8 bytes, comprobar si ya existe en la database y almacenarlo posteriormente si es único.

Sin embargo, este método presenta diversos inconvenientes. Resulta necesario almacenar cada número generado en una database para garantizar la unicidad. El requisito de realizar al menos un round trip hacia la database genera problemas de latency, en particular en un entorno distribuido donde la scalability resulta crucial.

Para resolver estos problemas, presentamos Randflake ID: un generador distribuido, uniforme, impredecible y único de identificadores aleatorios.

## ¿Cómo funciona Randflake ID?

Randflake ID está inspirado en Snowflake ID, el mecanismo de generación de identificadores k-sorted ampliamente utilizado y desarrollado por X (anteriormente Twitter).

Snowflake ID utiliza el timestamp actual, un node ID y un local counter para generar un identificador.

Ampliamos este enfoque para la generación de identificadores aleatorios únicos e incorporamos un nuevo elemento de secret key.

La idea fundamental consiste en añadir una capa de block cipher al generador de identificadores únicos existente para lograr la inviabilidad de predecir la relación entre los números.

Un block cipher es una función criptográfica fundamental que transforma un bloque de plaintext de longitud fija en un bloque de ciphertext de la misma longitud. Esta transformación se rige por una clave criptográfica. La característica distintiva de un block cipher es su reversibilidad: debe ser una función uno a uno (bijective), lo que garantiza que cada entrada única corresponda a una salida única y viceversa. Esta propiedad es crucial para la decryption, ya que permite recuperar el plaintext original a partir del ciphertext cuando se aplica la clave correcta.

Mediante el empleo de un block cipher como una función uno a uno, podemos garantizar que cada entrada única produzca una salida única correspondiente dentro del rango definido.

## La estructura y las consideraciones de diseño

Partiendo de estos conceptos fundamentales, examinemos cómo Randflake ID implementa estas ideas en la práctica.

La estructura de Randflake ID incluye un unix timestamp de 30 bits con precisión de segundos, un node identifier de 17 bits, un local counter de 17 bits y un block cipher de 64 bits basado en el algoritmo sparx64.

A continuación se exponen algunas decisiones de diseño:

- Algunas instancias de VM en Google Cloud Platform pueden sincronizar el reloj con una precisión de 0.2ms, pero dicho nivel de exactitud no está disponible en la red pública de Internet ni en otros cloud providers.

- Seleccionamos una precisión de segundos porque solo podemos sincronizar de manera eficaz el reloj entre nodos dentro de resoluciones de unos pocos milisegundos.

- El node identifier de 17 bits permite 131072 generadores individuales en el mismo instante, los cuales pueden asignarse de manera per-process, per-core o per-thread.

- En sistemas de alto throughput, el local counter de 17 bits puede resultar insuficiente. Para igualar el throughput requerido, es posible asignar múltiples generadores, cada uno con un node ID distinto, para operar en un solo process o thread.

- Adoptamos sparx64 como block cipher de 64 bits, un block cipher moderno y ligero basado en ARX.

- Los Randflake IDs ofrecen trazabilidad interna, revelando su node ID de origen y su timestamp únicamente a quienes poseen la secret key.

- El throughput máximo teórico es de 17,179,869,184 ID/s, lo cual resulta suficiente para la mayoría de las aplicaciones a escala global.

## Pseudocódigo de la generación de Randflake ID

Para ilustrar en mayor medida el proceso de generación de Randflake ID, el siguiente pseudocódigo en Python proporciona una implementación simplificada:

```python
import time
import struct
from .sparx64 import Sparx64

# Constantes
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Domingo, 27 de octubre de 2024 3:33:20 AM UTC

# Asignación de bits
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bits para timestamp (vida útil de 34 años)
RANDFLAKE_NODE_BITS = 17  # 17 bits para node id (máximo 131072 nodos)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bits para sequence (máximo 131072 secuencias)

# Constantes derivadas
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

Una implementación lista para producción de Randflake, que incorpora un mecanismo de node ID lease, se encuentra disponible en [GitHub](https://github.com/gosuda/randflake).

## Otras consideraciones

En esta sección, analizaremos algunas consideraciones adicionales para implementar Randflake ID.

### Coordinación de node ID

Proponemos una coordinación de node ID basada en lease.

En este enfoque, un servicio central de coordinación asigna un node ID único a cada generador.

Este node ID no se reasigna durante el período del lease para garantizar la unicidad, lo que reduce la necesidad de comunicación frecuente con el servicio de coordinación.

El generador que mantiene el lease puede solicitar una renovación del lease al servicio de coordinación si se cumple la condición de renovación.

La condición de renovación se refiere a un conjunto de criterios que deben satisfacerse para que el lease sea renovado, tales como que el generador permanezca activo y requiera el node ID.

El leaseholder es el titular actual del rango de node ID.

El lease se considera activo y no expirado si se encuentra dentro de su período de validez.

De este modo, podemos reducir los round trips a uno por período de renovación de lease, minimizando la latency y mejorando la eficiencia en los sistemas distribuidos.

### Mitigación contra reloj defectuoso

El servicio de lease debe verificar la consistencia del timestamp al asignar un lease. El tiempo de inicio del lease asignado debe ser mayor o igual que el tiempo de inicio del último lease.

El generador debe rechazar la solicitud si el timestamp actual es menor que el tiempo de inicio del lease o mayor que el tiempo de finalización del lease.

Este procedimiento es fundamental para proteger la unicidad de los identificadores generados cuando el reloj retrocede. Por ejemplo, si un reloj retrocede, podría asignarse un nuevo lease con un tiempo de inicio anterior al de un lease asignado previamente, lo que podría derivar en la generación de identificadores duplicados. Al rechazar las solicitudes con timestamps comprendidos dentro de un período de lease existente, prevenimos este escenario y preservamos la unicidad de los identificadores.

### Uniformidad de la distribución de identificadores

![Histograma de distribución de identificadores](/assets/images/randflake/histogram.png)

A partir del histograma anterior, podemos observar que la distribución de los Randflake IDs generados es sumamente uniforme. Esto indica que la distribución de identificadores puede utilizarse directamente como sharding key.

## Conclusión

En este artículo, presentamos Randflake, un novedoso algoritmo de generación de identificadores que combina las ventajas de Snowflake y Sparx64.

Esperamos que este artículo le haya proporcionado una comprensión integral de Randflake y de su implementación.

Puede encontrar el código fuente completo de Randflake en [GitHub](https://github.com/gosuda/randflake).

Si tiene alguna pregunta o sugerencia, no dude en ponerse en contacto. Asimismo, buscamos colaboradores para contribuir a la mejora de Randflake y a su implementación en otros lenguajes de programación.

Tenemos previsto lanzar un servicio de coordinación listo para producción para Randflake y Snowflake, el cual será publicado como open-source en GitHub. Permanezca atento a las próximas actualizaciones.
