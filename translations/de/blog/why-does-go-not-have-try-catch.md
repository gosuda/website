---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Warum Go sich für explizite Error-Rückgaben und panic-recover anstelle von try-catch-Exceptions entschieden hat
description: Eine Analyse der Grenzen der try-catch-Struktur, die die Verantwortung für die Fehlerbehandlung entlang des Call Stacks weitergibt, sowie eine Erläuterung von Gos Design mit expliziter Error-Behandlung am Aufrufort und panic-recover ausschließlich für nicht wiederherstellbare Zustände.
language: de
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go verzichtet bewusst auf die Unterstützung von `try-catch` und bietet stattdessen ausschließlich die `panic-recover`-Syntax an. Dies ruft bei zahlreichen Entwicklern, die mit der Fehlerbehandlung mittels `try-catch` vertraut sind, Unmut hervor. Was ist also der Grund dafür, dass `try-catch` nicht integriert wurde? Der Grund liegt darin, dass `try-catch` mehrere grundlegende Probleme aufweist.

## try-catch-finally

Die `try-catch`-Anweisung dient der Behandlung von Fehlersituationen und Ausnahmesituationen (Exceptions), die während der Programmausführung (Runtime) auftreten können. Darüber hinaus enthält der `finally`-Block Code, der unabhängig davon, ob eine Exception aufgetreten ist oder nicht, bedingungslos ausgeführt werden muss.

## Fehlerbehandlung und Verantwortung

In den 1980er- und 1990er-Jahren war die Fehlerbehandlung sehr einfach. Fehlermeldungen beschränkten sich auf Fälle wie „Diskette voll“, „Keine Diskette im Laufwerk“ oder „Keine Schreibberechtigung für Diskette“, und die Entwickler jener Zeit warfen (throw) einen aufgetretenen Fehler bis zu einer zentralen Fehlerbehandlungsstelle, um ihn dort einheitlich zu verarbeiten. Unter diesen Bedingungen funktionierte die `try-catch`-Anweisung effizient.

Im Laufe der Zeit änderten sich die Verhältnisse jedoch grundlegend. Die Business-Logik wurde komplexer, Datenbanken und Transaktionen kamen hinzu, über das Netzwerk mussten zahlreiche APIs aufgerufen und unzählige Request-Nachrichten interpretiert werden, und mit dem Aufkommen von Concurrency-Programmierung mussten Fehler sogar in anderen Threads als dem Main-Thread behandelt werden.

Fehler wurden derart komplex, dass sie sich nicht mehr an einer einzigen Stelle behandeln ließen, und keine einzelne Komponente konnte mehr die Verantwortung für sämtliche Fehler übernehmen. Genau hier tritt ein gravierendes Problem von `try-catch` zutage.

## Die Verantwortungsabwälzung von try-catch

Kurz gesagt ist `try-catch` eine Methode, bei der die Instanz, die einen Fehler auslöst, die Verantwortung (die Nachbereitung) für dessen Auftreten auf jemand anderen abwälzt. Der Adressat dieser Abwälzung kann ein `catch`-Block sein, die übergeordnete Methode oder die übergeordnete Methode der übergeordneten Methode ... also irgendeine beliebige Instanz. Mit anderen Worten: In einer Welt, in der die Fehlerbehandlung immer umfangreicher und komplexer wird, lautet der Ansatz von `try-catch` schlicht „Irgendjemand wird sich schon darum kümmern“. Betrachten wir den folgenden Code.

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

Das Problem des obigen Codes besteht darin, dass weder klar ersichtlich ist, welche Instanz für `printStackTrace` zuständig ist, noch nachvollzogen werden kann, in welchem Codeabschnitt der Fehler tatsächlich aufgetreten ist. Je mehr Logik in den `try`-Block aufgenommen wird, desto gravierender wird dieses Problem. Paradoxerweise wurden Entwickler jedoch mit zunehmender Komplexität der Softwareentwicklung immer abhängiger von der `try-catch`-Anweisung, die Verantwortung abwälzt; sie machten sich weniger Gedanken über die Fehlerbehandlung, ihr Verantwortungsbewusstsein schwand, und letztlich geriet das Wesen der Fehler- und Ausnahmebehandlung in Vergessenheit. Wie hat Golang dieses Problem also gelöst?

## panic, recover

Einer der Vorzüge von Go besteht darin, dass es mehrere Mechanismen bereitstellt, die Entwickler nicht auf Abwege führen, sondern sie dazu anhalten, bessere Entwickler zu werden. `panic` und `recover` sind ein Beispiel dafür.
​
Auf den ersten Blick scheinen sich `panic` und `recover` nicht von `try-catch` zu unterscheiden; sie unterscheiden sich jedoch darin, dass die Verantwortung im Problemfall nicht nach außen abgewälzt wird. Wenn in Go ein `panic` auftritt, soll der entsprechende Zustand nicht nach außen weitergereicht, sondern am Ort des Auftretens gelöst werden. Dies überträgt dem Entwickler die Verantwortung für die Fehlerbehandlung und veranlasst ihn dazu, gründlicher darüber nachzudenken, wo, von wem und wie der jeweilige Fehler behandelt werden soll. Dem Benutzer wird somit Autonomie gewährt, während ihm zugleich Raum für bewusste Abwägungen bleibt.

Darüber hinaus ist auch die Wahl des Begriffs `panic` überaus treffend: Anders als `try-recover` übt `panic-recover` allein durch seine Bezeichnung einen gewissen Druck auf Entwickler aus, diesen Mechanismus nicht für gewöhnliche Ausnahmesituationen, sondern ausschließlich für eindeutige Fehlersituationen einzusetzen. Dadurch vermeiden Entwickler auf natürliche Weise einen Missbrauch von `recover` und wenden es nur dort an, wo es tatsächlich erforderlich ist. Dies trägt erheblich dazu bei, in Go prägnanten und klaren Code zu verfassen.
