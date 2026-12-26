---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: Un open relay con cifrado de extremo a extremo para retransmitir servicios locales a redes externas'
description: Se explica la arquitectura de Portal, que expone servidores locales a la internet externa a través de una red de open relay con cifrado de extremo a extremo (E2EE) sin necesidad de IP pública ni configuración de infraestructura en la nube.
language: es
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## La AI y los sitios web

La aparición de asistentes de código de AI como Codex, Gemini y Claude Code está transformando por completo el paradigma de creación de sitios web. Sitios web que en el pasado requerían la división del trabajo entre varias o decenas de personas para poder prestar servicio ahora pueden ser completados por un único creador de forma independiente. Esto significa que la web está dejando de ser un monopolio de las grandes organizaciones para evolucionar hacia un dominio propio de los individuos creativos.

La AI ha reducido las barreras de la programación y ha inaugurado una era en la que cualquier persona con una idea puede crear directamente su propio servicio. Sin embargo, todavía persiste una brecha considerable entre crear un sitio web y publicarlo al mundo. Esto no se debe a una limitación técnica, sino a barreras artificiales impuestas por la estructura de la web moderna.

## El entorno web centralizado

El entorno web moderno, contrariamente a lo que sugiere el nombre World Wide Web, se encuentra extremadamente centralizado. Las grandes plataformas monopolizan las direcciones IP públicas y el sistema de dominios, restringiendo el alojamiento libre por parte de los individuos bajo el pretexto de la accesibilidad y la conveniencia.

Dentro de esta estructura, la mayoría de los creadores se ven detenidos ante las barreras de los dominios y la infraestructura. Aunque pueden crear sitios web, se ven imposibilitados de mostrarlos al mundo. En consecuencia, el individuo queda relegado a consumir contenido dentro del marco de las grandes plataformas, sin que se le garantice el derecho a alojar y operar directamente sus propias ideas.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) parte precisamente de esta conciencia del problema. ¿Cómo cambiaría el mundo si cualquier persona pudiese conectar al resto del mundo un servicio ejecutado en su propio ordenador? Portal conecta el entorno local directamente a la web, permitiendo que los individuos desplieguen con facilidad sus propios servicios. Para lograr este objetivo, Portal presenta las siguientes características:

1. Portal separa el alojamiento web de la creación de contenido. En este modelo, el host ya no actúa como un operador de plataforma, sino únicamente como un transmisor que retransmite el contenido del individuo. El titular del contenido es siempre el individuo, y Portal se limita a retransmitir conexiones con cifrado de extremo a extremo (E2EE), sin almacenar ni controlar los datos personales. Esto implica que la propiedad del servicio y la estructura de compensación pertenecen íntegramente al creador.

2. Portal es fácil de utilizar para cualquier persona. Los desarrolladores de aplicaciones no requieren configuraciones complejas en la nube ni conocimientos de infraestructura de servidores para desplegar en Portal. Basta con importar el SDK y añadir unas pocas líneas de código para que el propio servidor local se expanda y se convierta en un servicio público accesible desde cualquier parte del mundo.

3. Portal es un proyecto íntegramente de código abierto que no está controlado por ningún servidor central ni administrador específico. Cualquier persona con una dirección IP pública puede desplegar directamente una instancia de Portal y permitir que esta retransmita el contenido de otros creadores. Los creadores pueden elegir libremente un Portal de su confianza u operar directamente su propio nodo Portal.

## YouTube y la web

Al examinar la centralización de la web moderna, YouTube ofrece una lección fundamental. En el pasado, la industria de la radiodifusión constituía un modelo centralizado que monopolizaba tanto la producción como la distribución de contenidos. No obstante, al abrir el ámbito de la creación de contenidos a los individuos, YouTube dio origen a un ecosistema de escala sin precedentes en el que participan millones de creadores. Cualquier persona con una sola cámara pudo convertirse en una emisora, y el sistema de radiodifusión tradicional quedó incapaz de igualar a YouTube en diversidad, velocidad y escala de contenido.

Portal extiende esta revolución al ámbito del alojamiento web. Al devolver a los individuos el derecho a publicar al mundo, monopolizado anteriormente por las grandes nubes y plataformas, hará que la creación y el despliegue en la web sean completamente libres.