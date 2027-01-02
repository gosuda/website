---
id: c8521a94e7b04d3ca6189f4e2d53c728
author: gosunuts
title: 'Zero Trust: ¿En qué debería creer una organización sin confianza implícita?'
description: Por qué extender Zero Trust hacia la gobernanza de la seguridad a menudo confunde la desconfianza hacia la experiencia del dominio con seguridad, y cómo anclar la verificación en los límites de confianza, los invariantes, la evidencia ejecutable y un radio de impacto acotado.
language: es
date: 2026-11-10T06:40:00Z
path: /blog/posts/zero-trust-what-should-an-organization-believe-zc8521a94
category: members
---

## Zero Trust y gobernanza de la seguridad

En la arquitectura de seguridad, Zero Trust es sencillo: eliminar la confianza implícita basada en la ubicación de la red o en la propiedad de los activos, y verificar explícitamente cada solicitud de acceso.

Los problemas comienzan cuando las organizaciones extienden ese principio de red a la gobernanza de la seguridad y a los procesos de desarrollo (SSDLC). Mezclado con la presión del cumplimiento normativo y la evitación de responsabilidades, "restringir el acceso implícito" se convierte silenciosamente en "desconfiar del criterio técnico de los ingenieros".

Se trata de dos ideas muy diferentes. Zero Trust elimina el privilegio no verificado; nunca pretendió descartar la experiencia en el dominio. Si se confunden ambas, la organización empieza a acumular comités de revisión y pasos de aprobación mientras pierde el control sobre si el software es realmente seguro.

## Asimetría de la experiencia

El software de producción es lo bastante especializado como para que quienes lo revisan rara vez compartan todo el contexto de quien lo escribió. En áreas como la cadena de bloques, donde los protocolos de consenso, la criptografía y los sistemas distribuidos se superponen, la brecha de dominio entre el ingeniero que escribe el código y el equipo que lo revisa es amplia.

Toda organización técnica se enfrenta al mismo dilema. Si se confía directamente en el juicio del autor, se deja margen para errores humanos o cambios malintencionados. Si se verifica de forma independiente cada decisión de bajo nivel, es necesario dotar un equipo paralelo con la misma profundidad de especialización que los desarrolladores. La verificación tiene un coste real.

El peor resultado se produce cuando una organización endurece la autoridad de aprobación sin tener en cuenta esa brecha de experiencia. El desarrollador que escribió el código conoce dónde se encuentran los riesgos reales, mientras que el poder de aprobación recae en una organización que no puede auditar directamente esos mecanismos.

A partir de ahí, las revisiones de seguridad suelen deslizarse hacia una de dos prácticas. Los revisores o bien aprueban sin examen la conclusión del autor para dejar constancia de que se realizó una comprobación, o bien recurren a listas genéricas de cumplimiento y exigen extensos documentos justificativos porque no pueden evaluar el código directamente.

La aprobación sin examen no aporta ninguna verificación independiente. Las maratones de papeleo ralentizan las entregas sin encontrar errores. Mientras tanto, la dirección asume que la confianza ha sido eliminada, cuando en realidad solo se ha trasladado del ingeniero al flujo de aprobación. Tener un procedimiento documentado no dice nada sobre si ese procedimiento puede detectar un fallo. La autoridad de un aprobador no puede sustituir a la competencia en el dominio.

## Cerrar la brecha

Nada de esto justifica conceder a los ingenieros permisos operativos sin control. Escribir código y tener autoridad sobre producción son funciones separadas. La cuestión práctica es cómo mantener la verificación independiente sin que su coste y la brecha de experiencia se vuelvan inmanejables.

1. Centrar la revisión en los límites de confianza y en los invariantes.
   Revisar cada módulo con la misma profundidad desperdicia el escaso tiempo de los especialistas. Los ingenieros deberían diseñar límites de confianza explícitos y estrechos, y los revisores de seguridad deberían comprobar si los invariantes que atraviesan esos límites se mantienen y qué modelos de amenazas se omitieron. Cuando la propia implementación constituye el límite de seguridad, como ocurre en el código criptográfico o de consenso, la auditoría especializada línea por línea es inevitable.

2. Exigir evidencia ejecutable en lugar de justificaciones en prosa.
   Las pruebas deterministas, los fuzzers y las simulaciones dejan pruebas repetibles como parte del desarrollo habitual. Los cambios rutinarios pueden superar los conjuntos de pruebas automatizados y la revisión por pares, mientras que los cambios de alto riesgo requieren un modelado de amenazas independiente junto con pruebas diferenciales y adversarias.

3. Limitar el radio de impacto cuando la verificación falle.
   La revisión previa a la publicación acabará por pasar algo por alto. Los límites de retirada, los cortocircuitos y los permisos de ejecución restringidos evitan que un error no detectado se convierta en una pérdida total, y las mitigaciones de emergencia deberían poder desplegarse con rapidez, seguidas de inmediato por una revisión en profundidad.

4. Auditar el propio proceso de seguridad.
   Medir qué detectan realmente las revisiones de seguridad, qué llega a producción sin ser detectado y cuánto retraso añaden los controles a la entrega normal y a la respuesta ante incidentes. Cuando el código de los desarrolladores se audita mientras el propio proceso de revisión nunca se mide, la gobernanza se convierte en burocracia.

## Lo que queda

Una organización de ingeniería seria no intenta eliminar la confianza por completo. Decide de forma explícita en qué puntos se confía en el juicio humano y en cuáles se exige una prueba independiente, y después trabaja para reducir la brecha entre el conocimiento del dominio, la evidencia registrada y la seguridad en tiempo de ejecución.

Los ingenieros deben a sus pares diseños y pruebas ejecutables que hagan verificables sus afirmaciones. Los equipos de seguridad deben a la organización límites y herramientas de verificación que se sostengan incluso cuando un revisor conoce menos los detalles internos de un subsistema que su autor.

Ningún flujo de aprobación piensa en nuestro nombre. Zero Trust se concibió para eliminar el privilegio no verificado y la certeza infundada, dejando espacio para un juicio técnico que pueda ponerse realmente a prueba.
