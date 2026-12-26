---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'LLM 代码生成环境下的语言设计比较：抽象成本与 Go 的显式性'
description: 分析面向对象 polymorphism、syntactic sugar 及复杂 module tree 提高 LLM context 推理成本的原因，并探讨具备显式控制流与简洁语法的 Go 为何在 AI 代码生成中更具优势。
language: zh
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## 现代语言

现代语言是指相较于过去的语言，能够提供更高生产力、稳定性、安全性与可维护性的语言。这类语言积极引入最新技术与概念，为开发者提供更加高效且安全的开发工具。具有代表性的现代语言包括 Java、Rust、Python、TypeScript 等，它们具有以下特征。

### 1. 面向对象设计 ( OOP )

现代语言大多基于 OOP 概念进行设计。OOP 支持 encapsulation、inheritance、polymorphism 等原则，通过将复杂系统拆分为较小单元的 object 进行管理，使程序结构更加清晰且富有灵活性。这在大型软件开发中对于控制开发成本与工时，以及减少维护过程中可能出现的问题尤其有效。

### 2. Syntactic Sugar 与表达式

现代语言为提高代码可读性与开发生产力，提供了多种 syntactic sugar 与基于表达式的语法。ternary operator、lambda expression、pattern matching 等特性能够减少 boilerplate code，使代码更具可预测性，并提升开发者的生产力。

### 3. Module 系统

现代语言通过 module system 将程序划分为多个单元进行管理。这有助于提升代码复用性与 dependency 管理效率，即使在项目规模不断扩大的情况下也能使维护更加便捷。具有代表性的例子包括 Java 的 Maven/Gradle、Rust 的 Cargo、TypeScript 的 npm/yarn 等。

### 4. 中间语言与虚拟机

现代语言为了实现平台独立性、性能优化与安全性，引入了中间语言与 virtual machine。具有代表性的例子包括 JVM、LLVM、WASM、GraalVM 等。

## AI 时代的开发与现代语言的局限性

现代语言是在人类编写绝大多数代码这一前提下诞生的。自然地，现代语言的目标是减少重复性工作、提高生产力，并通过便于开发者协作的结构高效实现大型软件。然而，在 AI 时代，这一前提正在逐渐瓦解。Copilot、Cody 等基于 AI 的工具正在自动化大量代码编写工作，单个开发者所能产出的代码量呈飞跃式增长。由此，过去被视为优势的现代语言特征，正逐步演变为过时的劣势。

### 面向对象设计

AI 能够快速且准确地分析所有信息均在单个函数或 module 内显式呈现的结构。相反，随着 context 的增加，需要推理的区间随之扩大，AI 的生产力与准确率也会随之下降。采用 OOP 编写的代码并非将逻辑集中在一处管理，而是分散在多个 object 之中，这最终会要求 AI 处理更多的 context。请看以下代码。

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

在上述代码中，AI 为了确定 speak() method 的实际执行行为，必须反复进行如下推理

1. animal 是哪一个具体 class 的 instance？
2. 该 class 中被 override 的 speak() method 定义在何处？
3. Dog 与 Cat class 的定义位于何处，其内部行为是什么？
4. Dog 与 Cat class 是否可能在其他 class 中被 override？

这些信息并未集中在单个文件或单个函数中，而是必须追踪 class 文件之间的关系与 inheritance 结构才能理解。此外，诸如 reflection 或 dynamic loading 等在 runtime 才得以确定的要素，在 AI 看来宛如黑箱，实际上几乎无法进行分析。

### Syntactic Sugar 与表达式

AI 相较于隐式行为更偏好显式行为，相较于直接复用复杂结构更偏好通过组合简单结构来构建单一确定的答案。与之相反，syntactic sugar 允许各种不同的表达方式，而其内部行为却往往相同或相似。AI 必须逐一学习这些多样化表达的含义，并在特定情境下难以判断应当优先推荐哪一种语法。

### 中间语言与虚拟机

AI 大多基于源代码进行训练。相比之下，中间语言（bytecode）在编译过程中会剥离变量名等语义信息，且须在执行时由 virtual machine 重新解释。这对 AI 而言是一项极难理解或转换的任务。例如，要求 AI 将 TypeScript 转换为 Go 是可行的，但将 V8 engine 的 bytecode 转换为 JVM 的 bytecode 或机器码，在现实中几乎是不可能的。

## AI 时代真正的现代语言

通过上述内容，我们可以认识到，现代语言的某些特征实际上是在 AI 时代并不适用的过时要素。那么，什么样的语言才能成为最适合 AI 时代的现代语言呢？我们可以从过去现代语言所排斥的要素中获得启示。AI 时代的现代语言应当

1. 具备显式语法与自然的控制流。
2. 摆脱过度复杂的 OOP 结构，采用扁平且简洁的结构。
3. 摒弃不必要的 syntactic sugar 或隐式模式，仅凭借有限的基础关键字构建多种功能。
4. 拥有简单且可预测的 build system，而非复杂的 build system。

最符合上述标准的语言是 Golang。Go 语言被设计为仅通过最少的核心关键字与简单的语法组合，即可实现绝大多数实用功能，并彻底摒弃了不必要的抽象与隐式行为。这种结构不仅有利于开发者，也有利于 AI 对代码的解析与生成。

这种追求可预测且扁平的结构、显式流程与一致语法的 Go 语言特性，与以人类开发者为基准设计的既有现代语言不同，更加契合 AI 深度参与的开发环境。曾经被视为过时的 Go 的保守设计哲学，反而将在 AI 时代成为最具前瞻性的选择。
