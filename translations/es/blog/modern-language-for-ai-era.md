---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Comparación del diseño de lenguajes en entornos de generación de código mediante LLM: costo de abstracción y explicitud de Go'
description: Analiza las causas por las cuales el polymorphism orientado a objetos, el syntactic sugar y los árboles de módulos complejos elevan el costo de inferencia de context en los LLM, y aborda por qué Go, dotado de un control flow explícito y una sintaxis simple, resulta ventajoso para la generación de código mediante IA.
language: es
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Lenguajes modernos

Por lenguaje moderno se entiende aquel lenguaje que ofrece mayor productividad, estabilidad, seguridad y mantenibilidad en comparación con los lenguajes del pasado. Estos lenguajes adoptan activamente técnicas y conceptos contemporáneos, proporcionando a los desarrolladores herramientas de desarrollo más eficientes y seguras. Entre los lenguajes modernos representativos figuran Java, Rust, Python y TypeScript, los cuales poseen las siguientes características.

### 1. Diseño orientado a objetos ( OOP )

La mayoría de los lenguajes modernos han sido diseñados tomando como base los conceptos orientados a objetos. El paradigma orientado a objetos admite principios tales como encapsulation, inheritance y polymorphism, y hace que la estructura del programa sea clara y flexible al dividir los sistemas complejos en pequeñas unidades de objetos para su gestión. Esto resulta especialmente eficaz para controlar los costos y el esfuerzo de desarrollo en proyectos de software a gran escala, así como para disminuir los problemas susceptibles de surgir durante el mantenimiento.

### 2. Syntactic sugar y expresiones

Los lenguajes modernos ofrecen diversas formas de syntactic sugar y sintaxis basadas en expresiones con el fin de mejorar la legibilidad del código y la productividad del desarrollo. Funcionalidades como el ternary operator, las lambda expressions y el pattern matching reducen el boilerplate code, hacen que el código sea predecible y mejoran la productividad de los desarrolladores.

### 3. Sistema de módulos

Los lenguajes modernos permiten dividir y gestionar un programa en múltiples unidades mediante un sistema de módulos. Esto facilita la reutilización del código y la gestión de dependencias, y simplifica el mantenimiento incluso cuando el proyecto aumenta de escala. Entre los ejemplos representativos se incluyen Maven/Gradle en Java, Cargo en Rust y npm/yarn en TypeScript.

### 4. Intermediate language y virtual machine

Los lenguajes modernos incorporan un intermediate language y una virtual machine con el objetivo de alcanzar independencia de plataforma, optimización del rendimiento y seguridad. Ejemplos representativos son JVM, LLVM, WASM y GraalVM.

## El desarrollo en la era de la IA y las limitaciones de los lenguajes modernos

Los lenguajes modernos surgieron bajo la premisa de que los seres humanos escriben la mayor parte del código. Naturalmente, el propósito de los lenguajes modernos consiste en reducir las tareas repetitivas, aumentar la productividad e implementar de manera eficaz software de gran escala mediante estructuras que permitan la colaboración entre desarrolladores. Sin embargo, en la era de la IA, dicha premisa se está derrumbando progresivamente. Herramientas basadas en IA como Copilot y Cody están automatizando gran parte de la escritura de código, y la cantidad de código que un solo desarrollador puede producir está aumentando de forma exponencial. Como consecuencia de ello, las características de los lenguajes modernos que antaño se percibían como ventajas se están transformando paulatinamente en desventajas obsoletas.

### Diseño orientado a objetos

La IA puede analizar de manera rápida y precisa una estructura en la que toda la información está explícitamente contenida dentro de una sola función o módulo. Por el contrario, a medida que aumenta el context, se amplía el intervalo que debe inferirse, por lo cual disminuyen la productividad y la precisión de la IA. El código escrito con OOP distribuye la lógica entre múltiples objetos en lugar de gestionarla en un único lugar, lo que en última instancia exige más context a la IA. Considérese el siguiente código.

```java
public class AnimalHandler {
    public void handle(Animal animal) {
        animal.speak();
    }
}

public class Main {
    public static void main(String[] args) {
        AnimalHandler handler = new AnimalHandler();

        Animal a1 = new Dog();
        Animal a2 = new Cat();
        Animal a3 = new Horse();

        handler.handle(a1);
        handler.handle(a2);
        handler.handle(a3);
    }
}
```

En el código anterior, la IA debe repetir las siguientes inferencias para determinar qué comportamiento ejecutará realmente el método speak()

1. ¿De qué clase concreta es instancia animal?
2. ¿Dónde se encuentra definido el método speak() con override en dicha clase?
3. ¿Dónde están las definiciones de las clases Dog y Cat, y cuál es su comportamiento interno?
4. ¿No existe la posibilidad de que las clases Dog y Cat tengan un override en otras clases?

Esta información no se encuentra reunida en un solo archivo o en una sola función, y solo es posible comprenderla siguiendo las relaciones entre archivos de clase y la estructura de inheritance. Más aún, los elementos que se determinan en runtime, tales como reflection o dynamic loading, equivalen a una caja negra desde la perspectiva de la IA, resultando prácticamente imposibles de analizar.

### Syntactic sugar y expresiones

La IA prefiere el comportamiento explícito al implícito, y prefiere combinar estructuras simples para construir una única respuesta correcta en lugar de recurrir a estructuras complejas. En contraste, el syntactic sugar permite diversas expresiones aunque, en muchos casos, su comportamiento interno sea idéntico o similar. La IA debe aprender uno por uno el significado de estas diversas expresiones y puede resultar difícil determinar la prioridad sobre qué sintaxis recomendar en una situación específica.

### Intermediate language y virtual machine

La IA se entrena en su mayor parte a partir de source code. En cambio, en el intermediate language (bytecode) se eliminan significados como los nombres de variables durante el proceso de compilación, y una virtual machine debe reinterpretarlo en tiempo de ejecución. Esta constituye una tarea sumamente difícil de comprender o convertir para la IA. Por ejemplo, aunque a la IA le resulta posible convertir de TypeScript a Go, convertir bytecode del V8 engine a bytecode de la JVM o a código máquina resulta prácticamente imposible.

## El verdadero lenguaje moderno en la era de la IA

A través de lo expuesto anteriormente, podemos advertir que las características de los lenguajes modernos constituyen en realidad elementos obsoletos que no se adecuan a la era de la IA. En tal caso, ¿qué lenguaje podría convertirse en el lenguaje moderno más adecuado para la era de la IA? Esto puede deducirse a partir de los elementos que los lenguajes modernos del pasado rechazaban. El lenguaje moderno de la era de la IA

1. Debe poseer una sintaxis explícita y un flujo natural.
2. Debe apartarse de las estructuras OOP excesivas y adoptar una estructura plana y simple.
3. En lugar de syntactic sugar innecesario o patrones implícitos, debe construir múltiples funcionalidades empleando únicamente un conjunto limitado de keywords básicas.
4. Debe contar con un build system simple y predecible, en lugar de un build system complejo.

El lenguaje que mejor se ajusta a estos criterios es Golang. El lenguaje Go fue diseñado para que sea posible implementar la mayoría de las funcionalidades prácticas únicamente mediante un número mínimo de keywords fundamentales y combinaciones sintácticas simples, excluyendo rigurosamente las abstracciones innecesarias y los comportamientos implícitos. Esta constituye una estructura ventajosa no solo para los desarrolladores, sino también para que la IA interprete y genere código.

De este modo, las características de Go orientadas hacia una estructura predecible y plana, un flujo explícito y una sintaxis coherente se adaptan mejor a un entorno de desarrollo en el que la IA participa activamente, a diferencia de los lenguajes modernos existentes concebidos tomando como referencia al desarrollador humano. La filosofía de diseño conservadora de Go, que otrora fuera considerada obsoleta, termina convirtiéndose, por el contrario, en la elección más avanzada en la era de la IA.
