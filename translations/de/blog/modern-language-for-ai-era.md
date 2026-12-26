---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Sprachdesign-Vergleich in Umgebungen zur LLM-Codegenerierung: Abstraktionskosten und die Explizitheit von Go'
description: Dieser Artikel analysiert, warum objektorientierter Polymorphismus, Syntactic Sugar und komplexe Modulbäume die Kosten für das Context-Reasoning von LLMs erhöhen, und erläutert, warum Go mit seinem expliziten Kontrollfluss und seiner einfachen Syntax für die AI-Codegenerierung vorteilhaft ist.
language: de
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Moderne Sprachen

Als moderne Sprachen werden Sprachen bezeichnet, die im Vergleich zu früheren Sprachen eine höhere Produktivität, Stabilität, Sicherheit und Wartbarkeit bieten. Diese Sprachen integrieren aktiv aktuelle Techniken und Konzepte und stellen Entwicklern effizientere und sicherere Entwicklungswerkzeuge zur Verfügung. Repräsentative moderne Sprachen sind Java, Rust, Python, TypeScript und weitere, die die folgenden Merkmale aufweisen.

### 1. Objektorientiertes Design ( OOP )

Die meisten modernen Sprachen sind auf Grundlage objektorientierter Konzepte entworfen. Die Objektorientierung unterstützt Prinzipien wie Encapsulation, Inheritance und Polymorphism und macht die Programmstruktur klar und flexibel, indem komplexe Systeme in kleinere Objekteinheiten zerlegt und verwaltet werden. Dies ist insbesondere bei der Entwicklung großangelegter Software wirksam, um Entwicklungskosten und Arbeitsaufwand zu kontrollieren sowie Probleme zu reduzieren, die bei der Wartung auftreten können.

### 2. Syntactic Sugar und Ausdrücke

Moderne Sprachen bieten vielfältigen Syntactic Sugar und ausdrucksbasierte Syntax, um die Lesbarkeit des Codes und die Entwicklungsproduktivität zu erhöhen. Funktionen wie ternäre Operatoren, Lambda-Ausdrücke und Pattern Matching reduzieren Boilerplate-Code, machen den Code vorhersagbarer und steigern die Produktivität der Entwickler.

### 3. Modulsystem

Moderne Sprachen ermöglichen es durch ein Modulsystem, Programme in mehrere Einheiten aufzuteilen und zu verwalten. Dies erleichtert die Wiederverwendbarkeit von Code sowie das Dependency Management und vereinfacht die Wartung auch bei zunehmender Projektgröße. Repräsentative Beispiele hierfür sind Maven/Gradle in Java, Cargo in Rust sowie npm/yarn in TypeScript.

### 4. Intermediate Language und Virtual Machine

Moderne Sprachen führen Intermediate Languages und Virtual Machines ein, um Plattformunabhängigkeit, Leistungsoptimierung und Sicherheit zu gewährleisten. Repräsentative Beispiele sind JVM, LLVM, WASM und GraalVM.

## Entwicklung im AI-Zeitalter und Grenzen moderner Sprachen

Moderne Sprachen entstanden unter der Annahme, dass Menschen den Großteil des Codes schreiben. Folglich besteht das Ziel moderner Sprachen darin, repetitive Aufgaben zu reduzieren, die Produktivität zu steigern und durch Strukturen, die eine Zusammenarbeit zwischen Entwicklern ermöglichen, große Software effektiv zu implementieren. Im AI-Zeitalter bricht diese Annahme jedoch zunehmend zusammen. AI-basierte Werkzeuge wie Copilot und Cody automatisieren große Teile der Codeerstellung, wodurch die Codemenge, die ein einzelner Entwickler produzieren kann, sprunghaft ansteigt. Infolgedessen wandeln sich die Merkmale moderner Sprachen, die früher als Vorteile empfunden wurden, allmählich in überholte Nachteile.

### Objektorientiertes Design

AI kann Strukturen, in denen sämtliche Informationen innerhalb einer einzigen Funktion oder eines einzigen Moduls explizit angegeben sind, schnell und präzise analysieren. Im Gegensatz dazu sinken Produktivität und Genauigkeit der AI mit zunehmendem Context, da sich die zu inferierenden Abschnitte ausweiten. In OOP geschriebener Code verteilt die Logik auf mehrere Objekte, anstatt sie an einer zentralen Stelle zu verwalten, was letztlich dazu führt, dass die AI mehr Context benötigt. Betrachten wir den folgenden Code.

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

Im obigen Code muss die AI die folgenden Schlussfolgerungen wiederholen, um zu erfahren, welches Verhalten die Methode speak() tatsächlich ausführt

1. Von welcher konkreten Klasse ist animal eine Instanz?
2. Wo ist die in dieser Klasse überschriebene Methode speak() definiert?
3. Wo befinden sich die Definitionen der Klassen Dog und Cat, und wie lautet ihr internes Verhalten?
4. Besteht die Möglichkeit, dass die Klassen Dog und Cat in einer anderen Klasse überschrieben werden?

Diese Informationen sind nicht in einer Datei oder einer Funktion gebündelt, sondern können nur verstanden werden, indem man den Beziehungen zwischen Klassendateien und Vererbungshierarchien folgt. Darüber hinaus stellen Elemente, die erst zur Runtime bestimmt werden, wie Reflection oder Dynamic Loading, aus Sicht der AI eine Blackbox dar und sind faktisch nicht analysierbar.

### Syntactic Sugar und Ausdrücke

AI bevorzugt explizites Verhalten gegenüber implizitem Verhalten und zieht es vor, einfache Strukturen zu einer einzigen korrekten Lösung zu kombinieren, anstatt komplexe Strukturen zu übernehmen. Im Gegensatz dazu lässt Syntactic Sugar vielfältige Ausdrucksformen zu, während das interne Verhalten oft identisch oder ähnlich ist. Die AI muss die Bedeutung dieser unterschiedlichen Ausdrucksformen einzeln erlernen, und es kann schwierig werden zu priorisieren, welche Syntax in einer bestimmten Situation empfohlen werden sollte.

### Intermediate Language und Virtual Machine

AI wird größtenteils auf Basis von Sourcecode trainiert. Im Gegensatz dazu werden bei einer Intermediate Language (Bytecode) im Kompilierungsprozess Bedeutungen wie Variablennamen entfernt, und die Virtual Machine muss sie zur Ausführungszeit neu interpretieren. Dies ist für eine AI eine äußerst schwierige Aufgabe zum Verstehen oder Transformieren. Beispielsweise ist eine Transformation von TypeScript zu Go für eine AI möglich, doch die Umwandlung von Bytecode der V8 engine in Bytecode der JVM oder in Maschinencode ist faktisch nahezu unmöglich.

## Die wahrhaft moderne Sprache im AI-Zeitalter

Aus dem Obigen lässt sich erkennen, dass die Merkmale moderner Sprachen in Wirklichkeit überholte Elemente sind, die für das AI-Zeitalter nicht geeignet sind. Welche Sprache kann dann die am besten geeignete moderne Sprache für das AI-Zeitalter sein? Hinweise darauf finden sich in den Elementen, die frühere moderne Sprachen abgelehnt haben. Eine moderne Sprache des AI-Zeitalters muss

1. eine explizite Syntax und einen natürlichen Fluss aufweisen.
2. übermäßige OOP-Strukturen hinter sich lassen und eine flache, einfache Struktur besitzen.
3. anstelle von unnötigem Syntactic Sugar oder impliziten Patterns mehrere Funktionen allein mit einer begrenzten Anzahl grundlegender Keywords erstellen.
4. kein komplexes Build-System, sondern ein einfaches und vorhersagbares Build-System besitzen.

Die Sprache, die diesen Kriterien am besten entspricht, ist Golang. Die Sprache Go wurde so entworfen, dass sich die meisten praktischen Funktionen allein mit minimalen Kern-Keywords und einfachen Syntaxkombinationen implementieren lassen, und schließt unnötige Abstraktionen sowie implizites Verhalten konsequent aus. Dies ist eine Struktur, die nicht nur für Entwickler, sondern auch für die AI beim Interpretieren und Generieren von Code vorteilhaft ist.

Diese auf eine vorhersagbare und flache Struktur, expliziten Fluss und konsistente Syntax ausgerichteten Eigenschaften von Go passen, im Gegensatz zu bisherigen modernen Sprachen, die auf menschliche Entwickler zugeschnitten waren, besser zu einer Entwicklungsumgebung, an der AI aktiv beteiligt ist. Die konservative Designphilosophie von Go, die einst als überholt galt, erweist sich im AI-Zeitalter somit vielmehr als die fortschrittlichste Wahl.
