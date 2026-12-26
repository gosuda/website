---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Comparing Language Design in LLM Code Generation Environments: Abstraction Costs and the Explicitness of Go'
description: Analyzes why object-oriented polymorphism, syntactic sugar, and complex module trees increase the context inference cost of LLMs, and examines why Go, with its explicit control flow and simple syntax, is advantageous for AI code generation.
language: en
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Modern Languages

A modern language refers to a programming language that provides higher productivity, reliability, security, and maintainability compared to earlier languages. Such languages actively adopt contemporary techniques and concepts, offering developers more efficient and secure development tools. Representative modern languages include Java, Rust, Python, and TypeScript, and they possess the following characteristics.

### 1. Object-Oriented Design ( OOP )

Most modern languages are designed based on object-oriented concepts. Object-oriented programming supports principles such as encapsulation, inheritance, and polymorphism, and renders program structures clear and flexible by dividing complex systems into smaller units of objects for management. This is particularly effective in controlling development costs and labor during large-scale software development, as well as reducing problems that may arise during maintenance.

### 2. Syntactic Sugar and Expressions

Modern languages provide various forms of syntactic sugar and expression-based syntax to enhance code readability and development productivity. Features such as ternary operators, lambda expressions, and pattern matching reduce boilerplate code, make code predictable, and improve developer productivity.

### 3. Module Systems

Modern languages allow programs to be partitioned into multiple units and managed through module systems. This facilitates code reusability and dependency management, and simplifies maintenance even as the scale of a project expands. Representative examples include Maven/Gradle for Java, Cargo for Rust, and npm/yarn for TypeScript.

### 4. Intermediate Languages and Virtual Machines

Modern languages introduce intermediate languages and virtual machines for platform independence, performance optimization, and security. Representative examples include JVM, LLVM, WASM, and GraalVM.

## Development in the AI Era and the Limitations of Modern Languages

Modern languages emerged under the premise that humans write the majority of code. Naturally, the objective of modern languages is to reduce repetitive tasks, increase productivity, and effectively implement large-scale software through structures that enable developers to collaborate. However, in the AI era, this premise is increasingly collapsing. AI-based tools such as Copilot and Cody automate a substantial portion of code writing, and the volume of code that a single developer can produce is increasing dramatically. Consequently, the characteristics of modern languages that were once perceived as advantages are gradually turning into outdated disadvantages.

### Object-Oriented Design

AI can rapidly and accurately analyze structures in which all information is explicitly stated within a single function or module. Conversely, as context expands, the segments requiring inference increase, which reduces the productivity and accuracy of AI. Code written in OOP distributes logic across multiple objects rather than managing it in a single location, which consequently demands more context from AI. Consider the following code.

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

In the code above, AI must repeatedly perform the following inferences to determine what behavior the speak() method actually executes:

1. Which concrete class is animal an instance of?
2. Where is the overridden speak() method defined in that class?
3. Where are the definitions of the Dog and Cat classes located, and what is their internal behavior?
4. Is there a possibility that the Dog and Cat classes are overridden by another class?

This information is not consolidated within a single file or function; it can only be understood by tracing the relationships and inheritance hierarchies among class files. Furthermore, elements determined at runtime, such as reflection or dynamic loading, act as a black box from the perspective of AI and are practically impossible to analyze.

### Syntactic Sugar and Expressions

AI prefers explicit behavior over implicit behavior, and prefers combining simple structures to arrive at a single correct solution rather than adopting complex structures. In contrast, syntactic sugar permits diverse expressions while its internal behavior is often identical or similar. AI must individually learn the meanings of these varied expressions, and may find it difficult to determine priority regarding which syntax to recommend in a given situation.

### Intermediate Languages and Virtual Machines

AI is primarily trained on source code. On the other hand, in intermediate languages (bytecode), semantic details such as variable names are stripped during the compilation process, and the virtual machine must reinterpret them at execution time. This constitutes an exceedingly difficult task for AI to comprehend or convert. For instance, while converting from TypeScript to Go is feasible for AI, converting bytecode from the V8 engine into JVM bytecode or machine code is practically close to impossible.

## The True Modern Language of the AI Era

Through the discussion above, we can observe that the characteristics of modern languages are actually outdated elements ill-suited to the AI era. What language, then, can become the most suitable modern language for the AI era? Hints can be derived from the elements that earlier modern languages rejected. A modern language for the AI era:

1. Must possess explicit syntax and a natural flow.
2. Must move away from excessive OOP structures and adopt a flat, simple structure.
3. Must construct diverse functionalities solely through a limited set of fundamental keywords, rather than unnecessary syntactic sugar or implicit patterns.
4. Must possess a simple and predictable build system, rather than a complex one.

The language that best satisfies these criteria is Golang. The Go language is designed so that most practical functionalities can be implemented using only a minimal set of core keywords and simple syntactic combinations, thoroughly eliminating unnecessary abstractions and implicit behavior. This structure is advantageous not only for developers, but also for AI when interpreting and generating code.

Thus, the characteristics of Go, which pursue a predictable and flat structure, explicit flow, and consistent syntax, are better suited to development environments in which AI actively participates, unlike conventional modern languages designed around human developers. The conservative design philosophy of Go, once regarded as outdated, instead becomes the most forward-looking choice in the AI era.