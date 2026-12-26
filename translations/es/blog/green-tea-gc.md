---
id: a5d668f7af98fc92ee33094885d591a3
author: snowmerak
title: El respiro de una taza de té verde que el runtime de Go arrebatará, GreenTea GC
description: El nuevo GreenTea GC de Go mejora el rendimiento al incrementar la eficiencia del GC para objetos pequeños basándose en memory spans. Se analizan las deficiencias del GC existente y las ventajas de GreenTea GC.
language: es
date: 2025-07-16T11:02:04.831022221Z
path: /blog/posts/greentea-gc:-the-respite-of-a-cup-of-green-tea-seized-by-the-go-compiler-z72acc3f7
category: lowlevel
---

## Por qué surge nuevamente un nuevo GC

### Por qué el GC existente

El GC actual de Go puede describirse en los siguientes términos.

- concurrent tri-color mark and sweep
  - Utiliza un total de tres colores (blanco, gris y negro) para rastrear el estado de los objetos.
    - Blanco: objetos que aún no han sido visitados.
    - Gris: objetos que han sido visitados, pero cuyos objetos hijos no han sido visitados en su totalidad.
    - Negro: objetos cuyos objetos hijos han sido visitados en su totalidad.
    - Una vez finalizado el recorrido, todos los objetos de color blanco son recolectados.
  - Utiliza un Write Barrier para proteger la memoria recién creada durante la ejecución del GC.
    - El tiempo requerido para activar y desactivar el Write Barrier constituye una parte considerable de lo que comúnmente se denomina Stop-The-World (en adelante, STW).
  - Realiza este proceso de manera concurrente.
- No Compaction
  - El GC de Go no realiza compactación.
  - Puede producirse fragmentación de memoria.
    - No obstante, para los objetos de tamaño igual o inferior a 32kb, se minimiza la fragmentación aprovechando la caché per-P del Allocator de memoria del lenguaje Go.
- Non-Generational
  - El GC de Go no gestiona los objetos por generaciones.
  - Todos los objetos pertenecen a una misma generación.
- Escape Analysis
  - Go determina mediante Escape Analysis si un objeto se asigna en el heap o en el stack.
  - A grandes rasgos, puede considerarse que un objeto se asigna en el heap cuando se utilizan punteros colgantes o interfaces.

### Lo fundamental

El aspecto fundamental radica en que el GC de Go recorre todos los objetos desde la raíz para ejecutar el marcado tricolor. Si este proceso se expresa en una sola línea, puede definirse como un `algoritmo de exploración concurrente de grafos con ordenamiento topológico`. Sin embargo, existe una alta probabilidad de que cada objeto resida en una región de memoria distinta. Dicho de manera concisa:

1. Supóngase que existen dos regiones de memoria separadas por una distancia aproximada de 32MB.
2. En estas dos regiones de memoria se encuentran asignados 5 objetos en total.
   1. Los objetos A, B y C en la región 1.
   2. Los objetos D y E en la región 2.
3. El orden de referencia entre los objetos es `A -> D -> B -> E -> C`.
4. Al iniciarse el GC, este visita A, luego D, luego B, luego E y finalmente C.
5. En ese momento, dado que A y D se encuentran en regiones de memoria diferentes, es necesario desplazarse de una región de memoria a otra durante la transición de A hacia D.
6. En este proceso se genera lo que se conoce como el costo de salto de memoria, que implica cambiar de región de memoria y cargar nuevas cache lines. Una proporción considerable del tiempo de CPU consumido por la aplicación puede destinarse a estas tareas del GC.
7. Este costo continúa generándose mientras el GC permanece en ejecución.

### Entonces, ¿cuál es el problema?

Este comportamiento del GC resulta sumamente desfavorable en los siguientes escenarios.

- Cuando el número de núcleos es elevado y la memoria es extensa
  - El GC de Go se ejecuta de manera concurrente por defecto.
  - No obstante, si el espacio de memoria es amplio y los objetos están dispersos, múltiples núcleos explorarán concurrentemente objetos distribuidos en diversas áreas de memoria.
  - Durante este proceso, si el bus entre la CPU y la memoria no posee suficiente capacidad, el ancho de banda de memoria puede convertirse en un cuello de botella.
  - Asimismo, debido a la distancia física real, cada exploración individual conlleva una latencia relativamente elevada.
- Cuando existe una gran cantidad de objetos pequeños
  - Si se opera en Go un árbol o grafo de gran profundidad o con numerosos hijos, el GC debe explorar la totalidad de dichos objetos.
  - Si durante este proceso los objetos se encuentran dispersos en diferentes regiones de memoria, se produce una latencia por la primera razón expuesta.
  - Además, ante una abundancia de objetos pequeños, el GC debe recorrerlos todos, por lo que los núcleos de CPU dedicarán una parte considerable de su capacidad al GC durante su ejecución.

Con el propósito de resolver estos problemas, el equipo de Golang presentó GreenTea GC.

## Ya no queda tiempo para beber otra taza de té verde

### Qué arrebata el té verde

El ámbito donde se identificó la posibilidad de aplicar la solución más inmediata al GC existente parece ser la localidad de memoria. Es decir, procurar que los objetos se ubiquen próximos entre sí para minimizar los saltos de memoria. Sin embargo, no es posible imponer patrones estrictos a los programadores que escriben el código, y la asignación de objetos resulta impredecible según el flujo de trabajo.

Probablemente por esta razón, la solución elegida por el equipo de Golang es el **Memory Span**.

### ¿Qué es un Memory Span?

Un Memory Span es un espacio donde se reserva una región de memoria relativamente grande para asignar en ella objetos pequeños. A su vez, el nuevo GC denominado GreenTea GC ejecuta la recolección de basura sobre dicho Memory Span. Su funcionamiento detallado es prácticamente idéntico al Tri-Color Mark and Sweep tradicional.

### Funcionamiento de GreenTea GC

En primer lugar, GreenTea GC asigna un Memory Span. Como se indicó previamente, su tamaño es considerable: 8KiB. Dentro de este espacio pueden asignarse objetos de hasta 512 bytes. Se trata de una magnitud tal que difícilmente los nodos de un árbol o grafo mencionados como ejemplo, o una estructura típica que escapa al heap, superen dicho límite. Cada vez que un objeto de tamaño igual o inferior a 512 bytes escapa al heap, se acumula en este Memory Span, y cuando este se llena por completo, se asigna un nuevo Memory Span.

Posteriormente, cuando se activa el GC, GreenTea GC coloca estos Memory Spans en una cola y los inspecciona de manera secuencial. En este proceso, GreenTea GC emplea una planificación muy similar al modelo GMP existente. También se han implementado mecanismos como el robo de trabajo. En definitiva, el worker que extrae un Memory Span de la cola inspecciona los objetos contenidos dentro del Memory Span que le fue asignado. Durante esta operación se utiliza exactamente el mismo Tri-Color Mark and Sweep.

### ¿Cuáles son sus ventajas?

En términos generales, existe una única diferencia fundamental respecto al GC existente. La unidad sobre la que se ejecuta el GC en cada ciclo ha pasado de ser el **objeto** a ser el **Memory Span**. Como resultado, el GC obtiene las siguientes ventajas.

- Localidad de memoria: dado que los objetos se agrupan dentro del Memory Span, los saltos de memoria al explorarlos se reducen al mínimo. En consecuencia, es posible aprovechar al máximo la caché de la CPU.
- Mejora del rendimiento del GC: al ejecutar el GC por unidad de Memory Span, el recolector opera de forma más eficiente en entornos multinúcleo.
- Optimización de la asignación de memoria: dado que los Memory Spans se asignan con un tamaño fijo, se reduce la sobrecarga al asignar objetos pequeños y disminuye la probabilidad de fragmentación. Esto incrementa la eficiencia en la liberación de memoria.

En resumen, a partir de ahora es posible asignar objetos de 512 bytes o menos con mayor frecuencia y menor preocupación por su impacto.

No obstante, existen determinados escenarios particularmente favorables.

- Estructuras de árbol/grafo: cuando el fan-out es elevado y las modificaciones son infrecuentes
  - B+ tree, Trie, AST (Abstract Syntax Tree)
  - Estructuras de datos afines a la caché
- Procesamiento por lotes: flujos de trabajo con asignación masiva de datos pequeños
  - Numerosos objetos pequeños generados durante el análisis de JSON
  - Objetos DAO provenientes de conjuntos de resultados de bases de datos

En tales circunstancias, GreenTea GC puede ofrecer un rendimiento superior al del GC tradicional. Sin embargo, esto no resulta aplicable a todos los casos; en particular, cuando los objetos se encuentran dispersos en distintas regiones de memoria, sigue siendo difícil esperar una mejora de rendimiento drástica.

## En consecuencia

Parece probable que el equipo de Golang tenga la intención de continuar perfeccionando el GC a largo plazo. Este GreenTea GC puede considerarse un cambio menor en un ámbito acotado y no sustituye al GC existente. Sin embargo, representa un caso sumamente interesante que permite entrever los problemas que el equipo de Golang enfrenta o prevé. Aunque se trata de un problema inesperadamente complejo, el intento de abordarlo mediante la incorporación de un concepto relativamente sencillo resulta digno de admiración. Personalmente, considero que es un caso notable.

GreenTea GC es una funcionalidad experimental introducida a partir de Go 1.25. Puede habilitarse mediante el uso de la variable de entorno `GOEXPERIMENT=greenteagc`. Dado que esta funcionalidad aún es experimental, se requiere realizar pruebas exhaustivas antes de emplearla en entornos de producción.

## Referencias

- [github.com/golang/go - runtime: green tea garbage collector #73581](https://github.com/golang/go/issues/73581)
