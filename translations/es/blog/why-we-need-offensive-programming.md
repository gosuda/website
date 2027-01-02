---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Por qué necesitamos la programación ofensiva
description: Cómo la programación defensiva prematura consolida formas de sistema defectuosas, por qué la IA reduce el costo de construir muros defensivos que frenan el progreso, y cómo separar la exploración de los invariantes reales de vida o muerte.
language: es
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Programación defensiva

La ingeniería de software ha evolucionado de forma defensiva durante décadas. Añadimos pruebas, definimos interfaces, separamos responsabilidades, preservamos la compatibilidad con versiones anteriores y nos protegemos contra los fallos. La mayoría de los ingenieros considera estos hábitos como una disciplina profesional básica, y gran parte de esa sabiduría surgió de interrupciones reales del servicio. Últimamente, sin embargo, me sigo preguntando si este hábito todavía resuelve nuestros problemas o si se ha convertido silenciosamente en nuestro mayor obstáculo.

## Programación defensiva y responsabilidad

¿Por qué la programación defensiva siempre triunfa dentro de las organizaciones? Creo que una gran parte de la respuesta es la culpa.

Las organizaciones no quieren poner decisiones importantes en manos de una sola persona. Si un individuo toma una decisión y esta falla, tanto ese ingeniero como el gerente que delegó la decisión quedan expuestos. Los procedimientos parecen más seguros que las personas. Escribe suficientes reglas, añade suficientes aprobaciones y reduce el margen de discrecionalidad, y obtendrás resultados predecibles sin importar quién ocupe el puesto.

Omitir el juicio también es racional para el ingeniero. Si dice «No necesitamos esta regla aquí», cualquier fallo recaerá directamente sobre él. Si sigue el manual, incluso un mal resultado será absorbido por el proceso.

Hasta cierto punto, esa reacción es comprensible. Tras una interrupción causada por una excepción mal gestionada, codificar una regla evita que se repita exactamente el mismo error. El problema surge cuando olvidamos que el riesgo se sitúa en un amplio espectro. Aplicar reglas defensivas uniformes a cada cambio tras un solo incidente implica tratar una fricción menor de la misma forma que un fallo catastrófico. La defensa deja de gestionar el riesgo y empieza a reemplazar el pensamiento. Cada regla hace que las personas estén más protegidas frente a la culpa, mientras que hace que el sistema sea más difícil de modificar.

## Programación defensiva y forma del sistema

La defensa prematura tiene otro coste que se discute con menos frecuencia. Cuando empezamos a construir un sistema, aún no conocemos su forma correcta. Cada frontera de módulo, cada interfaz y cada división de responsabilidades es una suposición. Si construimos de forma defensiva desde el primer día, tus pruebas, abstracciones y hábitos operativos se fraguan alrededor de esa suposición inicial, como el hormigón. Cuando por fin te das cuenta de que una frontera es incorrecta, demasiado código ya da por sentada su existencia. Las capas defensivas protegen una forma incorrecta con la misma fidelidad con la que protegen una forma correcta.

## IA y muros defensivos

La defensa solía ser cara. Escribir guardas exhaustivas requería horas reales de ingeniería, lo que obligaba a los equipos a elegir sus batallas y mantenía las bases de código relativamente delgadas. Como no se podía defender todo, se defendía lo que más importaba.

La IA está reduciendo rápidamente el coste del código defensivo. Una vez que existe una estructura básica, generar pruebas unitarias, enumerar casos límite, añadir validaciones de entrada, escribir fuzzers y configurar la telemetría resultan tareas baratas.

Mientras tanto, el código generado por IA deja muchos fallos sutiles. Miras una función generada y te preguntas si realmente ha gestionado todos los casos, así que pides más validaciones, más alternativas de respaldo y más guardas. Cada nueva línea de lógica llega envuelta en su propio muro defensivo.

El progreso se desgasta dentro de esos muros. Bloquear de antemano cada fallo hipotético empuja cada vez más atrás el código que realmente hace avanzar el producto. Acabas con fragmentos muy blindados dentro de un programa que crece demasiado, es frágil de editar e intimidante de modificar. Los ingenieros se encierran tras sus propias guardas, dejan de entregar y llaman a ese estancamiento seguridad.

## Programación ofensiva

Por eso hablo de programación ofensiva. La ofensiva y la defensa no son rivales; pertenecen a etapas distintas de la construcción de software.

Mientras el diseño correcto siga sin estar claro, hay que trabajar de forma ofensiva. Redibuja las fronteras, elimina las abstracciones especulativas y rompe tu propia estructura cuando aparezca una forma más limpia. Una vez que llegues a una forma que se sostenga bajo el uso real, deja de romperla. Decide qué no puede fallar bajo ninguna circunstancia y coloca ahí tus capas defensivas.

Lo importante es acertar con el momento oportuno para cada una de las dos.

## Problemas de vida o muerte

Trabajar de forma ofensiva devuelve peso al juicio personal, porque ningún manual te dice cuándo romper un contrato existente.

¿Puedo romper esta API? ¿Realmente alguien necesita la compatibilidad con versiones anteriores aquí? ¿Debería reemplazarse esta disposición de datos? Si esta ruta falla, ¿qué le ocurre al usuario?

Si se llevan estas preguntas lo bastante lejos, se reducen a una sola: ¿es este un problema de vida o muerte?

Creo que los ingenieros deberían plantearse esa pregunta con mucha más franqueza. Perder fondos de clientes y cambiar la firma de una función interna no pertenecen a la misma conversación. Corromper el estado persistente no se parece en nada a reescribir una prueba rota. Violar un límite de seguridad no se parece en nada a eliminar una interfaz envolvente interna.

Dentro de las grandes organizaciones defensivas, esas distinciones se desdibujan. Cada ticket es urgente y cada interfaz es sagrada. Cuando todo es crítico, nada lo es. Si se alerta por cada anomalía, la gente silencia el canal. Si se envuelve cada estructura en una interfaz, nadie extrae una abstracción real. Si se fortifica cada costura interna, nadie recuerda qué frontera mantiene realmente a salvo el sistema.

Debemos decidir qué no puede fallar nunca y qué puede romperse y repararse. Negarnos a tomar esa decisión para permanecer libres de culpa nos deja incapaces de proteger las pocas cosas que realmente importan. La buena ingeniería consiste en distinguir los riesgos graves de los menores, y en asumir la responsabilidad de trazar esa línea.
