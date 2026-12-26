---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Los límites de la capacidad de canal de Shannon y la arquitectura de Semantic Communication basada en IA
description: Examina las limitaciones físicas de capacidad de canal del teorema de Shannon-Hartley y aborda la comunicación semántica, la cual comprime los datos transmitidos en unidades de significado en lugar de bits mediante una base de conocimiento compartida y codificadores/decodificadores semánticos.
language: es
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## La ley de Shannon

Las telecomunicaciones contemporáneas han evolucionado sobre la base de la ley de Shannon (Shannon's Law). Esta teoría permite determinar los límites de la comunicación en red y ha impulsado múltiples iniciativas orientadas a incrementar el valor máximo de capacidad de canal de la ecuación que se presenta a continuación. Entre ellas figuran tecnologías como MIMO (Multiple Input Multiple Output), concebidas como esfuerzos fundamentados en la teoría de Shannon para alcanzar una mayor capacidad de canal.

La ley de Shannon se expresa mediante la siguiente fórmula que calcula la capacidad de canal.

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Estos términos representan, respectivamente, la **capacidad de canal (Channel Capacity)**, el **ancho de banda (Bandwidth)** y la **relación señal a ruido (Signal-to-Noise Ratio)**.
Expresado en términos comprensibles, la **velocidad máxima de comunicación (C)** resulta de multiplicar la cantidad total de recursos físicos de frecuencia disponibles para el sistema (B) por la **eficiencia (log₂(1 + S/N))**, que indica cuántos bits de información pueden transportarse por cada 1 Hz de dicho recurso en función de la calidad de la señal (S/N).

Tras la aparición de esta ley para calcular la capacidad de canal, la industria de las telecomunicaciones comenzó a concentrar sus esfuerzos en aumentarla. De este modo, durante aproximadamente 70 años, la mayoría de las innovaciones en comunicación han girado en torno a la mejora de la capacidad de canal.

Sin embargo, en la época actual, los recursos de procesamiento han experimentado un avance extraordinario. Las comunicaciones han pasado de la era del envío de texto al punto de transmitir vectores espaciales. Han comenzado a surgir limitaciones para fragmentar y transmitir de forma fiable todo este volumen de datos. Por ejemplo, los datos generados por un vehículo autónomo pueden alcanzar varios terabytes al día, y resulta casi imposible sostener dicho flujo con las redes de telecomunicaciones actuales. Pretender resolverlo simplemente instalando más cables y desplegando más antenas conduce a límites económicos y físicos.

Así, apartándose del paradigma tradicional orientado a transmitir con exactitud la totalidad de los bits, ha comenzado a investigarse un nuevo paradigma que introduce inteligencia en la comunicación con el propósito de transmitir únicamente el contexto (*el concepto en sí existe desde hace varias décadas). Este cambio responde tanto al sólido avance reciente de los modelos de inteligencia como a la necesidad de comunicar volúmenes de datos cada vez mayores.

A este enfoque, por consistir en un intercambio de significados, se le denomina Semantic Communication.

## Comunicación semántica (Semantic communication)

Mientras que las comunicaciones tradicionales transmitían la totalidad de los datos, la comunicación semántica tiene como objetivo transmitir únicamente el significado esencial contenido en ellos, es decir, el **contexto**.

Esta cuestión ya fue planteada en el modelo de comunicación de Shannon y Weaver, quienes dividieron la madurez de la comunicación en tres niveles.

1. Problema técnico: ¿con qué exactitud pueden transmitirse los símbolos (Symbol)? (Este constituye el ámbito central de mi teoría).
2. Problema semántico: ¿con qué exactitud transmiten los símbolos enviados el «significado» deseado?
3. Problema de efectividad: ¿con qué eficacia influye el significado transmitido en el comportamiento del receptor?

Hasta la fecha, el desarrollo de las telecomunicaciones ha resuelto prácticamente el problema técnico, y ahora se aborda la tarea de resolver los problemas semántico y de efectividad.

Para ilustrar la diferencia entre el nivel 1 de madurez y los niveles 2 y 3 (comunicación semántica), suele emplearse el ejemplo de la casa en llamas.

Hay una casa incendiándose.

En el paradigma actual de comunicación, esta escena se digitaliza minuciosamente y se transmite en forma de fotografía.

En la comunicación semántica, en lugar de enviar todos los datos como «sale humo negro de la ventana y se ven llamas», se transmite únicamente el «significado» esencial: «incendio detectado, se requiere despacho inmediato». De este modo, se omite decididamente la información innecesaria y se persigue que el receptor ejecute una acción específica (el despacho).

Si se trata de una comunicación entre extremos que comparten una misma base de conocimiento en la categoría de bomberos, ello permite reducir drásticamente el volumen de datos transmitidos necesario para comprender la situación.

Aunque constituye un paradigma de comunicación, la lógica central de codificación y decodificación de esta comunicación semántica opera sobre la capa de aplicación. En el lado emisor, los datos suministrados se convierten en datos semánticos mediante un codificador semántico, mientras que en el lado receptor se procesan mediante un decodificador semántico para adoptarse en una forma utilizable por el sistema subyacente. Ambos podrían adoptar la forma de modelos de inferencia que compartan una misma base de conocimiento, posibilitando así el intercambio de dicha semántica sin necesidad de transmitir grandes volúmenes de datos.

Naturalmente, esto se sustenta en la madurez del paradigma de comunicación preexistente. En primer lugar, debe ser posible transmitir los símbolos con exactitud desde el punto de vista técnico, un nivel de madurez que ya se ha alcanzado. Ahora el reto principal radica en cuán eficazmente transmiten e interpretan los símbolos enviados la semántica de la información, ámbito cuya investigación apenas comienza.

Sin embargo, este sistema de comunicación basado en el contexto semántico, a diferencia del sistema sintáctico convencional, depende de la IA y tecnologías similares para garantizar la **fiabilidad (reliability)**, lo que conlleva una elevada probabilidad de que surjan problemas. Incluso contando con la misma Knowledge Base, del dominio de caja negra (black box) del modelo pueden derivarse interpretaciones divergentes.

## Epílogo

Se afirma que en las comunicaciones móviles 6G (sexta generación) se incorporará esta comunicación semántica para configurar una arquitectura de Internet inteligente; sin embargo, existen interrogantes sobre por qué un paradigma que opera sobre la capa de aplicación se convierte en objeto de investigación para los operadores de telecomunicaciones móviles. Según mi intuición, el cometido de los operadores consiste en garantizar técnicamente el nivel 1 de madurez, donde los símbolos y bits se transmiten con precisión, mientras que el momento en que opera la comunicación semántica pertenece ya al dominio de las aplicaciones.

Por otro lado, también existe la duda de si esto constituye verdaderamente un nuevo paradigma en una tecnología de comunicaciones que debe basarse en la fiabilidad como valor fundamental. Yo mismo comparto dicha inquietud y, personalmente, mantengo una postura un tanto escéptica.

No obstante, el motivo por el cual escribo este artículo es que considero que el próximo paradigma de las comunicaciones móviles está evolucionando de una forma bastante fascinante. La adopción de Internet satelital para ampliar la capacidad de canal es prácticamente un hecho consumado con la aparición de proyectos como Project Kuiper y Starlink, y los intentos por superar de una manera novedosa los límites impuestos por la ley de Shannon me resultan sumamente curiosos.