---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Por qué Go eligió el retorno explícito de errores y panic-recover en lugar del lanzamiento de excepciones con try-catch
description: Se analizan las limitaciones de la estructura try-catch que delega la responsabilidad del manejo de excepciones a lo largo del call stack, y se explica el diseño de Go basado en el manejo explícito de error en el punto de llamada y en panic-recover restringido únicamente a estados irrecuperables.
language: es
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go deliberadamente no admite try-catch y únicamente proporciona la sintaxis panic-recover. Esta decisión genera el descontento de numerosos desarrolladores acostumbrados al manejo de errores mediante try-catch. Entonces, ¿cuál es el motivo por el cual no se incluye try-catch? Ello se debe a que try-catch presenta diversos problemas.

## try-catch-finally

La construcción try-catch es una estructura sintáctica destinada a gestionar situaciones de error y excepciones que pueden ocurrir durante la ejecución de un programa (runtime). Asimismo, en la cláusula finally se escribe el código que debe ejecutarse incondicionalmente, con independencia de si se ha producido o no una excepción.

## Manejo de errores y responsabilidad

En las décadas de 1980 y 1990, el manejo de errores era sumamente sencillo. Los mensajes de error se limitaban a «disquete lleno», «no hay disquete en la unidad» o «sin permiso de escritura en el disquete», y los desarrolladores de aquella época, cuando ocurría un error, lanzaban (throw) dicho error hasta un punto de gestión para tratarlo de manera centralizada. En aquel contexto, la construcción try-catch operaba con eficiencia.

Sin embargo, con el paso del tiempo, las circunstancias cambiaron. La lógica de negocio se volvió compleja, surgieron las bases de datos y las transacciones, fue necesario invocar numerosas API a través de la red interpretando múltiples mensajes de request e incluso, debido a la aparición de la programación concurrente (concurrency), hubo que gestionar errores en otros threads distintos del principal.

Los errores se volvieron demasiado complejos para ser tratados en un único lugar, y ningún punto aislado podía asumir la responsabilidad de todos ellos. Es aquí donde emerge un grave problema en try-catch.

## La delegación de responsabilidad en try-catch

En resumen, try-catch constituye un mecanismo mediante el cual la entidad que origina el error delega en otra la responsabilidad (y la resolución posterior) derivada de dicho error. El destinatario de esa delegación puede ser una cláusula catch, el método padre, o el padre del padre del padre del padre... alguien más. En otras palabras, en un mundo donde el manejo de errores es cada vez más abundante y complejo, la estrategia adoptada por try-catch consiste en asumir que «alguien se encargará de ello». Observe el siguiente código.

```java
try {
    data = readFile("hello.txt");
    structuredData = parseData(data);
    insertDBStatus(structuredData[1]);
    startHTTPServer(structuredData[2]);
} catch (Exception e) {
    e.printStackTrace();
}
```

El problema del código anterior radica en que no resulta claro qué entidad se encarga de procesar printStackTrace, ni tampoco es posible determinar en qué línea de código se produjo el error. Además, a medida que se añade mayor lógica dentro de la sentencia try, el problema se agrava aún más. No obstante, paradójicamente, cuanto más complejo se tornaba el desarrollo, más dependientes se volvían los desarrolladores de la construcción try-catch que transfiere responsabilidades; dejaron de reflexionar sobre el manejo de errores, se debilitó su sentido de la responsabilidad y, finalmente, olvidaron la esencia del manejo de errores y excepciones. Entonces, ¿cómo resolvió Golang este problema?

## panic, recover

Una de las ventajas de Go consiste en disponer de diversos mecanismos diseñados para evitar que los desarrolladores incurran en malas prácticas y para orientarlos a ser mejores profesionales. El par panic y recover constituye un ejemplo de ello.
​
A primera vista, panic y recover podrían parecer indistinguibles de try-catch; sin embargo, difieren en que, cuando surge un problema, no transfieren la responsabilidad al exterior. Cuando ocurre un panic en Go, en lugar de propagar dicho valor hacia afuera, debe resolverse en el mismo lugar donde se produjo. Esto asigna al desarrollador la responsabilidad del manejo de errores, induciéndolo a reflexionar con mayor profundidad sobre dónde, quién y cómo debe tratar dicho error. De este modo, se garantiza la autonomía del usuario al tiempo que se preserva el espacio para el discernimiento.

Asimismo, la elección del término panic resulta sumamente acertada, dado que, a diferencia de try-recover, la expresión panic-recover impone por sí sola al desarrollador la exigencia de emplearla únicamente en situaciones de error manifiesto y no en casos excepcionales ordinarios. De manera natural, el desarrollador evita el uso abusivo de recover y lo emplea solo donde resulta imprescindible. Esto contribuye considerablemente a escribir código conciso en Go.