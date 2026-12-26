---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'La historia de Cilium: cómo una pequeña modificación de código produjo una notable mejora en la estabilidad de la red'
description: Analizamos en detalle cómo un único cambio reducido en el código del proyecto Cilium mejoró drásticamente la estabilidad de la gestión de conexiones NAT basada en LRU.
language: es
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Introducción

Hace algún tiempo, examiné una PR en el proyecto Cilium presentada por un antiguo colega de trabajo.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

(Excluyendo el código de pruebas) la magnitud de la modificación se reduce prácticamente a la incorporación de un único bloque de sentencia `if`. Sin embargo, el impacto que generó este cambio resulta extraordinario, y el hecho de que una idea sencilla pueda contribuir de forma tan sustancial a la estabilidad del sistema me pareció particularmente interesante; por ello, me propongo exponer este caso de manera que incluso quienes no posean conocimientos especializados en redes puedan comprenderlo con facilidad.

## Conocimientos previos

Si existe un dispositivo esencial en la vida moderna de importancia comparable a la de un teléfono inteligente, probablemente sea el enrutador Wi-Fi. Un enrutador Wi-Fi establece comunicación con los dispositivos mediante el estándar de comunicación Wi-Fi y desempeña la función de compartir la dirección IP pública que posee para que múltiples dispositivos puedan utilizarla. La singularidad técnica que surge aquí es: ¿cómo se realiza exactamente esa "compartición"?

La tecnología empleada para ello es precisamente Network Address Translation (NAT). Dado que las comunicaciones TCP o UDP se estructuran mediante la combinación de una dirección IP y un puerto, NAT es una tecnología que permite realizar comunicaciones con el exterior asignando la comunicación interna, compuesta por `IP privada:Port`, a una `IP pública:Port` que no se encuentre actualmente en uso.

### NAT

Cuando un dispositivo interno intenta acceder a Internet externo, el equipo NAT transforma la combinación de dirección IP privada y número de puerto de dicho dispositivo en su propia dirección IP pública y un número de puerto arbitrario que no esté en uso. Esta información de traducción se registra en una estructura denominada tabla NAT dentro del equipo NAT.

Por ejemplo, supongamos que un teléfono inteligente dentro del hogar (IP privada: `a.a.a.a`, puerto: 50000) intenta conectarse a un servidor web (IP pública: `c.c.c.c`, puerto: 80).

```
스마트폰 (a.a.a.a:50000) ==> 공유기 (b.b.b.b) ==> 웹 서버 (c.c.c.c:80)
```

Al recibir la solicitud del teléfono inteligente, el enrutador observará el siguiente TCP Packet.

```
# Paquete TCP recibido por el enrutador, teléfono inteligente => enrutador
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Si este paquete se enviara tal cual al servidor web (`c.c.c.c`), la respuesta no podría retornar al teléfono inteligente que posee una dirección IP privada (`a.a.a.a`); por consiguiente, el enrutador busca primero un port arbitrario que no intervenga actualmente en ninguna comunicación (por ejemplo: 60000) y lo registra en su tabla NAT interna.

```
# Tabla NAT interna del enrutador
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Tras registrar la nueva entrada en la tabla NAT, el enrutador sustituye la dirección IP y el número de puerto de origen del paquete TCP recibido del teléfono inteligente por su propia dirección IP pública (`b.b.b.b`) y el número de puerto recién asignado (60000), y lo transmite al servidor web.

```
# Paquete TCP enviado por el enrutador, enrutador => servidor web
# Ejecución de SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Ahora el servidor web (`c.c.c.c`) reconoce la solicitud como procedente del puerto 60000 del enrutador (`b.b.b.b`) y remite el paquete de respuesta al enrutador de la siguiente manera.

```
# Paquete TCP recibido por el enrutador, servidor web => enrutador
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

Al recibir este paquete de respuesta, el enrutador busca en la tabla NAT la dirección IP privada original (`a.a.a.a`) y el número de puerto (50000) correspondientes a la dirección IP de destino (`b.b.b.b`) y al número de puerto (60000), y modifica el destino del paquete para dirigirlo al teléfono inteligente.

```
# Paquete TCP enviado por el enrutador, enrutador => teléfono inteligente
# Ejecución de DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Mediante este proceso, el teléfono inteligente percibe la comunicación con el servidor web como si poseyera directamente una dirección IP pública. Gracias a NAT, múltiples dispositivos internos pueden acceder simultáneamente a Internet empleando una única dirección IP pública.

### Kubernetes

Kubernetes presenta una de las arquitecturas de red más sofisticadas y complejas entre las tecnologías desarrolladas en años recientes. Y, por supuesto, el mecanismo NAT mencionado anteriormente se emplea también en diversos ámbitos. Los dos casos más representativos son los siguientes.

#### Cuando un Pod se comunica con el exterior del clúster

Por lo general, a los Pods ubicados dentro de un clúster de Kubernetes se les asignan direcciones IP privadas que únicamente permiten la comunicación en el interior de la red del clúster. En consecuencia, para que un Pod se comunique con Internet externo, resulta necesario aplicar NAT al tráfico saliente del clúster. En este escenario, NAT se ejecuta principalmente en el nodo de Kubernetes (cada servidor del clúster) en el que se ejecuta dicho Pod. Cuando el Pod envía un paquete dirigido al exterior, este se entrega en primer lugar al nodo al que pertenece el Pod. El nodo sustituye la dirección IP de origen de dicho paquete (la IP privada del Pod) por su propia dirección IP pública, ajusta apropiadamente el puerto de origen y lo reenvía hacia el exterior. Este procedimiento guarda estrecha similitud con el proceso NAT descrito anteriormente en el caso del enrutador Wi-Fi.

Por ejemplo, si suponemos que un Pod dentro del clúster de Kubernetes (`10.0.1.10`, puerto: 40000) se conecta a un servidor API externo (`203.0.113.45`, puerto: 443), el nodo de Kubernetes recibirá del Pod el siguiente paquete,

```
# Paquete TCP recibido por el nodo, Pod => nodo
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

el nodo registrará la siguiente información,

```
# Tabla NAT interna del nodo (ejemplo)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

y, tras ejecutar SNAT de la siguiente manera, transmitirá el paquete hacia el exterior.

```
# Paquete TCP enviado por el nodo, nodo => servidor API
# Ejecución de SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

A partir de ese momento, el proceso sigue exactamente las mismas etapas que en el caso previo del teléfono inteligente y el enrutador.

#### Cuando se comunica con un Pod desde el exterior del clúster mediante NodePort

Uno de los métodos para exponer un servicio hacia el exterior en Kubernetes consiste en utilizar un servicio NodePort. Un servicio NodePort mantiene abierto un puerto específico (NodePort) en todos los nodos del clúster y reenvía el tráfico entrante a través de dicho puerto hacia los Pods que conforman el servicio. Los usuarios externos pueden acceder al servicio mediante la dirección IP de un nodo del clúster y el NodePort correspondiente.

En este contexto, NAT desempeña una función fundamental y, en particular, **DNAT (Destination NAT)** y **SNAT (Source NAT)** se producen de manera **simultánea**. Cuando el tráfico ingresa desde el exterior hacia el NodePort de un nodo determinado, la red de Kubernetes debe entregar finalmente dicho tráfico a un Pod que preste el servicio correspondiente. Durante este proceso se produce primero DNAT, mediante el cual la dirección IP de destino y el número de puerto del paquete se sustituyen por la dirección IP y el número de puerto del Pod.

Por ejemplo, supongamos que un usuario externo al clúster (`203.0.113.10`, puerto: 30000) accede a un servicio a través del NodePort (`30001`) de un nodo de un clúster de Kubernetes (`192.168.1.5`). Supongamos asimismo que dicho servicio apunta internamente a un Pod cuya dirección IP es `10.0.2.15` y cuyo puerto es `8080`.

```
외부 사용자 (203.0.113.10:30000) ==> 쿠버네티스 노드 (외부:192.168.1.5:30001 / 내부: 10.0.1.1:42132) ==> 쿠버네티스 파드 (10.0.2.15:8080)
```

En este caso, el nodo de Kubernetes posee tanto la dirección IP accesible externamente 192.168.1.5 como la dirección IP válida dentro de la red interna de Kubernetes 10.0.1.1. (Aunque las políticas relativas a este comportamiento varían según el tipo de CNI utilizado, en el presente artículo la explicación se fundamenta en Cilium.)

Cuando la solicitud del usuario externo arriba al nodo, este debe reenviarla al Pod encargado de procesarla. En ese instante, el nodo aplica la siguiente regla DNAT para modificar la dirección IP de destino y el número de puerto del paquete.

```
# Paquete TCP que el nodo prepara para enviar al Pod
# Tras aplicar DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

El aspecto crucial aquí es que, cuando el Pod envía la respuesta a esta solicitud, la dirección IP de origen es su propia dirección IP (`10.0.2.15`) y la dirección IP de destino es la dirección IP del usuario externo que remitió la solicitud (`203.0.113.10`). En tal circunstancia, el usuario externo recibiría una respuesta proveniente de una dirección IP inexistente a la que jamás cursó solicitud alguna, por lo que simplemente ejecutaría DROP sobre dicho paquete. Por ello, el nodo de Kubernetes aplica adicionalmente **SNAT** cuando transmite el paquete hacia el Pod, cambiando la dirección IP de origen del paquete por la dirección IP del nodo (192.168.1.5 o la IP de la red interna 10.0.1.1; en este caso se procede con 10.0.1.1).

```
# Paquete TCP que el nodo prepara para enviar al Pod
# Tras aplicar DNAT y SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Una vez recibido dicho paquete, el Pod responde al nodo que originalmente recibió la solicitud mediante NodePort, y el nodo aplica de forma inversa el mismo procedimiento de DNAT y SNAT para devolver la información al usuario externo. Durante este proceso, cada nodo almacenará la siguiente información.

```
# Tabla DNAT interna del nodo
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Tabla SNAT interna del nodo
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Desarrollo principal

Por lo general, en Linux estos procesos NAT son gestionados y operados por un subsistema denominado conntrack a través de iptables. De hecho, otros proyectos CNI como flannel o calico aprovechan este mecanismo para resolver el problema descrito anteriormente. No obstante, la dificultad radica en que Cilium emplea una tecnología denominada eBPF, omitiendo por completo esta pila de red tradicional de Linux. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

Como resultado, de entre las tareas que desempeñaba la pila de red tradicional de Linux ilustrada en el diagrama anterior, Cilium optó por implementar directamente solo aquellas funcionalidades requeridas en escenarios de Kubernetes. Por consiguiente, respecto al proceso SNAT antes mencionado, Cilium gestiona directamente la tabla SNAT en forma de un LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Tabla SNAT de Cilium
# !Ejemplo para facilitar la explicación. Definición real en: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack y otros metadatos
----------------------------------------------
|            |          |         |          |
```

Asimismo, al tratarse de una Hash Table, dispone de una clave para efectuar consultas rápidas, utilizando como valor de clave la [combinación de](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) `src ip`, `src port`, `dst ip` y `dst port`.

### Identificación del problema

#### Fenómeno - 1: Consulta

Debido a ello surge un problema: para verificar si un paquete que atraviesa eBPF requiere ejecutar un proceso SNAT o DNAT, es necesario consultar la mencionada Hash Table; sin embargo, como se ha observado previamente, en el proceso SNAT intervienen dos tipos de paquetes: 1. el paquete saliente desde el interior hacia el exterior, y 2. el paquete entrante de respuesta desde el exterior hacia el interior. Ambos paquetes requieren la transformación correspondiente al proceso NAT, pero se caracterizan por tener intercambiados los valores de src ip, port y dst ip, port.

Por lo tanto, para garantizar consultas rápidas, es necesario añadir una entrada adicional en la Hash Table utilizando como clave los valores de src y dst invertidos, o bien consultar dos veces la misma Hash Table para todos los paquetes, incluso para aquellos ajenos a SNAT. Naturalmente, en aras de un mayor rendimiento, Cilium adoptó la estrategia de insertar dos veces los mismos datos bajo el [nombre RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Fenómeno - 2: LRU

Por otro lado, con independencia del problema anterior, ningún hardware dispone de recursos ilimitados; máxime tratándose de lógica a nivel de hardware que exige un elevado rendimiento, donde tampoco es posible utilizar estructuras de datos dinámicas, resulta imprescindible aplicar un mecanismo de evict sobre los datos existentes cuando los recursos escasean. Cilium resolvió esta necesidad empleando el LRU Hash Map, una estructura de datos fundamental provista de forma nativa por Linux.

#### Fenómeno 1 + Fenómeno 2 = Pérdida de conexión

https://github.com/cilium/cilium/issues/31643

Es decir, para una única conexión TCP (o UDP) sometida a SNAT:

1. en una misma Hash Table se registran dos veces los mismos datos, correspondientes al paquete saliente y al paquete entrante, y
2. conforme a la lógica LRU, cualquiera de los dos registros puede perderse en cualquier momento.

Bajo estas condiciones, si cualquiera de las dos informaciones NAT (en adelante, entry) correspondientes al paquete saliente o al paquete entrante desaparece debido a LRU, no será posible ejecutar NAT correctamente, lo que puede derivar en la pérdida total de la conexión.

### Solución

Es aquí donde intervienen las PR mencionadas anteriormente.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Anteriormente, cuando un paquete atravesaba eBPF, se construía una clave con la combinación de src ip, src port, dst ip y dst port y se intentaba realizar una consulta en la tabla SNAT. Si la clave no existía, se generaba una nueva información NAT conforme a las reglas SNAT y se registraba en la tabla. En el caso de una conexión nueva, esto conducía a una comunicación normal; sin embargo, si la clave había sido eliminada inadvertidamente por LRU, se ejecutaba NAT con un puerto distinto al utilizado en la comunicación previa, por lo que el receptor rechazaba el paquete y la conexión se daba por finalizada mediante un paquete RST.

El enfoque adoptado por las PR citadas resulta sumamente sencillo.

> Siempre que se observe un paquete en cualquiera de las dos direcciones, renuévese también la entry correspondiente a la dirección inversa.

Al observarse comunicación en cualquier dirección, ambas entries se renuevan simultáneamente, alejándose de la prioridad de Eviction de la lógica LRU; de este modo, se reduce la probabilidad de que se produzca el escenario en el que solo una de las dos entries es eliminada y se colapsa toda la comunicación.

Aunque pueda parecer una aproximación elemental y una idea simple, mediante este enfoque se logró resolver eficazmente el problema de la desconexión provocada por la expiración anticipada de la información NAT del paquete de respuesta, mejorando sustancialmente la estabilidad del sistema. Asimismo, cabe señalar que constituye una mejora de gran relevancia que alcanzó los siguientes resultados en términos de estabilidad de red.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Conclusión

Considero que esta PR constituye un excelente ejemplo de cómo, partiendo de conocimientos fundamentales de CS acerca del funcionamiento de NAT, una idea simple puede producir una transformación considerable incluso dentro de un sistema complejo.

Por supuesto, no he expuesto directamente en este artículo los detalles internos más intrincados del sistema. Sin embargo, para comprender cabalmente esta PR, pasé cerca de tres horas suplicándole a `DeepSeek V3 0324`, anteponiendo incluso la palabra `Please`, y gracias a ello obtuve +1 de conocimiento sobre Cilium y el siguiente diagrama. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

Asimismo, al leer las issues y las PR, redacto este texto a modo de compensación frente al ominoso presentimiento de que el incidente pudiera haber sido provocado por algo que yo mismo construí en el pasado.

## Epílogo - 1

Cabe señalar que existe un método de elusión sumamente eficaz para este incidente. Dado que la causa raíz del problema radica en la insuficiencia de espacio en la tabla NAT, basta con incrementar el tamaño de la tabla NAT. :-D

En una situación en la que otra persona, al toparse con el mismo inconveniente, habría ampliado el tamaño de la tabla NAT y se habría retirado sin siquiera registrar una issue, admiro y respeto profundamente la dedicación de [gyutaeb](https://github.com/gyutaeb), quien, a pesar de no tratarse de un problema directamente relacionado con él, analizó y comprendió el fenómeno de manera exhaustiva e incluso contribuyó al ecosistema de Cilium aportando datos objetivos de respaldo.

Ese fue el motivo que me llevó a decidir escribir este artículo.

## Epílogo - 2

En rigor, esta historia no constituye un tema directamente afín a Gosuda, que se especializa en el lenguaje Go. No obstante, dado que el lenguaje Go y el ecosistema cloud guardan una estrecha relación y que los contribuidores de Cilium suelen poseer cierto dominio de Go, he trasladado a Gosuda un contenido que perfectamente podría haberse publicado en un blog personal.

Puesto que conté con la autorización de uno de los administradores (yo mismo), supongo que no habrá ningún inconveniente.

Si consideran que no es apropiado, les recomiendo guardarlo cuanto antes en formato PDF, pues nunca se sabe cuándo podría ser eliminado. ;)

## Epílogo - 3

En la redacción del presente artículo conté con una valiosa asistencia de Cline y Llama 4 Maveric. Aunque inicié el análisis con Gemini y le supliqué ayuda a DeepSeek, en definitiva recibí la mayor ayuda de Llama 4. Llama 4 es excelente. Les recomiendo encarecidamente probarlo.
