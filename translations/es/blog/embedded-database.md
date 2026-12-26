---
id: 2bc35fc657eb35eb5dbcb7286c1033ba
author: gosunuts
title: 'Servidores de bases de datos y bases de datos embebidas: comparación de arquitectura y características de I/O'
description: Se comparan los RDBMS basados en procesos independientes con las bases de datos embebidas in-process, como SQLite, RocksDB, BadgerDB y PebbleDB, desde las perspectivas de la latencia de I/O en NVMe SSD, el aislamiento de datos en MSA y la estructura de despliegue.
language: es
date: 2025-08-21T12:11:23.268337247Z
path: /blog/posts/database-servers-and-embedded-databases-zd4cb799f
category: database
---

## Servidores de bases de datos

Un servidor de bases de datos hace referencia a una base de datos que se ejecuta como un proceso de servidor independiente y procesa las solicitudes de las aplicaciones a través de la red. La mayoría de los RDBMS con los que estamos familiarizados, tales como MySQL, PostgreSQL y Oracle DB, corresponden a este modelo. Los servidores de bases de datos presentan las siguientes ventajas:

- **Gestión centralizada**: los datos se administran de manera integrada en un único lugar, lo que facilita la consistencia, la seguridad, las copias de seguridad y la recuperación.
- **Independencia de recursos**: al tener asignados su propia CPU, memoria y almacenamiento, garantizan un rendimiento estable independientemente del estado de la aplicación.
- **Alta concurrencia y escalabilidad**: están optimizados para el acceso concurrente de numerosos usuarios y permiten un escalado horizontal relativamente sencillo mediante clustering o replicación.

Gracias a estas características, los servidores de bases de datos se han consolidado durante las últimas décadas como el estándar de la infraestructura de software. Sin embargo, debido al avance tecnológico y a la transformación de los entornos operativos, en determinados contextos han comenzado a evidenciarse sus desventajas, y las bases de datos embebidas están recobrando atención como alternativa.

## Una nueva tendencia: las bases de datos embebidas

Una base de datos embebida es un motor de base de datos que, sin requerir un proceso de servidor independiente, se incorpora en forma de biblioteca dentro de la aplicación y se ejecuta en el mismo proceso. SQLite, LevelDB y RocksDB son ejemplos representativos de bases de datos embebidas. Los factores que han impulsado el surgimiento de estas bases de datos embebidas como una alternativa sólida en los entornos tecnológicos contemporáneos son los siguientes:

- **La aparición de los SSD**

  En los sistemas del pasado basados principalmente en HDD, el rendimiento de acceso aleatorio era considerablemente inferior en comparación con el rendimiento de lectura y escritura secuencial de datos. Por consiguiente, la clave para la optimización del rendimiento consistía en minimizar la I/O de disco y maximizar el caching en memoria. En consonancia con ello, los servidores de bases de datos superaron las limitaciones físicas de los HDD gestionando cachés de gran escala y agrupando las operaciones de escritura para procesarlas por lotes.

  No obstante, la aparición de los SSD transformó por completo esta premisa. Los SSD ofrecen un rendimiento de random I/O miles de veces superior al de los HDD y una latencia drásticamente menor. Como resultado, se desvaneció la concepción tradicional de que "la I/O de disco constituye el principal cuello de botella" y, en su lugar, la latencia derivada del acceso remoto a servidores de bases de datos a través de la red comenzó a emerger como el nuevo cuello de botella.

- **MSA e independencia de datos**

  En el pasado, era habitual una arquitectura en la que una única aplicación monolítica de gran tamaño dependía de una sola base de datos centralizada. Aunque este enfoque resulta sencillo, a medida que crece la escala del servicio se dificulta la modificación del esquema de datos y surge el problema de un acoplamiento excesivo debido a que todos los servicios comparten la misma base de datos.

  En las arquitecturas de microservicios modernas, se otorga gran importancia al principio de "Database per Service" con el fin de resolver este problema. Al poseer y encapsular cada servicio su propio almacén de datos dedicado, se garantiza la independencia entre servicios y se facilitan tanto el aislamiento de fallos como el escalado. En este proceso, las bases de datos embebidas se convierten en una opción idónea como almacén de datos a nivel de servicio. Al ser ligeras, rápidas y desplegables junto con el código del servicio, se integran de manera sumamente eficaz en entornos de MSA.

  De forma representativa, en entornos de Kubernetes se emplea ampliamente el enfoque de desplegar una base de datos embebida junto al contenedor de la aplicación mediante el patrón sidecar para optimizar el procesamiento local de datos. Esto produce el efecto de reducir los cuellos de botella de la red y minimizar la latencia en el acceso a los datos.

- **Simplificación del entorno operativo**

  Los servidores de bases de datos exigen procedimientos operativos complejos, tales como instalación, aplicación de parches, copias de seguridad, recuperación ante fallos, replicación y monitorización del rendimiento, para los cuales se requiere un DBA dedicado y personal operativo especializado. En particular, en entornos de gran escala, esta carga administrativa resulta sumamente considerable.

  Las bases de datos embebidas mitigan en gran medida esta problemática. Cuando la base de datos se integra en el interior de la aplicación, las pruebas unitarias, la compilación, el control de versiones y el despliegue se realizan de forma conjunta, por lo que no se requiere la operación de un servidor independiente. Asimismo, cuando la aplicación realiza scale-out, la base de datos embebida escala de forma simultánea, lo que posibilita una gestión automatizada mediante la cultura DevOps y pipelines de CI/CD. Especialmente en startups, servicios de pequeña escala y entornos de desarrollo de prototipos, las bases de datos embebidas reducen drásticamente la complejidad operativa e incrementan notablemente la velocidad de desarrollo y despliegue.

- **Evolución de los lenguajes de sistemas de alto rendimiento y sus ecosistemas**

  Anteriormente, era común que la base de datos y la aplicación estuvieran escritas en lenguajes diferentes. Por ejemplo, los motores de bases de datos que requerían alto rendimiento se escribían principalmente en C y C++, mientras que las aplicaciones se desarrollaban en lenguajes como Java, Python o PHP. Si bien este enfoque resultaba eficaz para la optimización del rendimiento, presentaba limitaciones relacionadas con la seguridad de memoria, la gestión compleja de la concurrencia, la latencia y las dificultades en la integración y el despliegue de bibliotecas.

  Sin embargo, con el reciente auge de lenguajes modernos de programación de sistemas como Go y Rust, dichas limitaciones se han atenuado sustancialmente. En particular, Go resulta adecuado tanto para aplicaciones de alto rendimiento como para el desarrollo de programas de bajo nivel, tales como motores de bases de datos, lo que permite abordar la base de datos y la aplicación dentro de un mismo ecosistema de lenguaje.

  De hecho, en Golang se utilizan activamente bases de datos embebidas de alto rendimiento como [BadgerDB](https://github.com/hypermodeinc/badger) y [PebbleDB](https://github.com/cockroachdb/pebble). Esto implica que las bases de datos embebidas han trascendido su papel como meras alternativas ligeras a los servidores de bases de datos, consolidándose como una opción relevante dotada de competitividad propia.

## Conclusión

En condiciones que requieren gestión centralizada de datos a gran escala, transacciones complejas y alta concurrencia, los servidores de bases de datos continúan siendo la solución más robusta. Sin embargo, en servicios individuales dentro de entornos de MSA, dispositivos edge de IoT, prototipado rápido y proyectos en los que la eficiencia operativa resulta primordial, las bases de datos embebidas pueden constituir una alternativa más eficiente y racional. En última instancia, lo fundamental reside en seleccionar la herramienta óptima que mejor se adapte a la situación y a los requisitos dados, y el avance de las bases de datos embebidas nos ofrece un abanico de opciones más amplio y diverso.