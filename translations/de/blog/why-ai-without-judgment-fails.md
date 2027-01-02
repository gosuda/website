---
id: 9a41d8c27e354b6fa1902c4d8e71b305
author: gosunuts
title: Warum KI ohne Urteilsvermögen scheitert
description: Warum stärkere Coding-Modelle defensiven Ballast und redundante Validierung verstärken und warum automatisierte Workflows das menschliche architektonische Urteilsvermögen darüber, was entfernt werden sollte, nicht ersetzen können.
language: de
date: 2026-04-13T11:25:00Z
path: /blog/posts/why-ai-without-judgment-fails-z9a41d8c2
category: members
---

## Überblick

Die meisten Entwickler, die mit KI programmieren, durchlaufen denselben Zyklus. Anfangs steigt die Produktivität sprunghaft an. Funktionen entstehen schnell, und repetitive Arbeit entfällt. Nach einigen Wochen jedoch ändert sich die Stimmung. Die Codebasis wird zu einem Labyrinth, und mir wird bewusst, dass die KI mir nicht mehr beim Aufbau hilft. Ich arbeite Vollzeit daran, den Code zu bereinigen, den sie erzeugt hat.

Das Seltsame daran ist, dass KI Code schreibt, der lokal korrekt ist. Ihre Eingabevalidierung ist gründlich, jeder Ausnahmepfad wird behandelt, und Randfälle werden im Detail abgedeckt. Dennoch driftet ein System, das aus all diesen lokal korrekten Teilen zusammengesetzt ist, vom Kurs ab.

## Das Paradoxon stärkerer Modelle

Betrachten Sie, was sich in einer mit KI erstellten Codebasis anhäuft. Jede Schicht fügt ihre eigenen defensiven Prüfungen hinzu, und identische Validierungen wiederholen sich an jeder Aufrufgrenze. Daten werden ohne erkennbaren Grund von einer Form in eine andere überführt. Bald besteht der größte Teil des Codes lediglich aus Einhüllen und Auspacken, aus Vorverarbeitung und Nachverarbeitung. Spätestens dann ist das System nicht mehr bloß komplex, sondern wird zu einem nicht wartbaren Durcheinander.

Stärkere Modelle verschärfen dieses Problem. Ein leistungsfähigeres Modell erinnert sich an mehr Randfälle, erfindet mehr unwahrscheinliche Fehlerszenarien und schreibt mehr Code, um gegen all diese zu schützen.

Man neigt zu der Annahme, zusätzliche defensive Logik mache Software sicherer. In der Praxis ist die Platzierung weitaus wichtiger als die Menge. Wenn dieselbe Prüfung in vier verschiedenen Schichten liegt, geht jede Schicht leicht unterschiedliche Annahmen darüber ein, was bereits validiert wurde. Jede Komponente prüft ihre Nachbarn, und wenn schließlich etwas in der Produktion fehlschlägt, fühlt sich niemand für die Invariante verantwortlich.

## Die Illusion der Kontrolle

Angesichts dieses Durcheinanders versuchen viele Ingenieure, es mit strengerer Automatisierung zu lösen: Orchestrierungsschichten, Multi-Agenten-Setups, Prompt-Ketten und testgetriebene Verifikationsschleifen.

Von außen wirkt das rigoros. Es gibt einen definierten Arbeitsablauf und ein automatisiertes Kontrolltor. Im Inneren des Codes hat sich jedoch nichts Grundlegendes verändert. Ein automatisiertes Verfahren hat die Stelle einer Designentscheidung eingenommen. Niemand fragt mehr, ob die Struktur selbst noch Sinn ergibt; man prüft lediglich, ob die Änderung die Pipeline bestanden hat.

Eine defekte Struktur lässt sich nicht beheben, indem man mehr Prozess um sie herum aufbaut. Tests sagen aus, ob eine Ausgabe einer Spezifikation entspricht, sagen jedoch nichts darüber, ob die Codebasis gesund ist. Agenten erzwingen oberflächliche Konsistenz, ohne zu verstehen, warum die Daten so fließen, wie sie fließen.

Schlimmer noch: Eine grüne Pipeline verbirgt den Verfall. Bestandene Tests und saubere Wrapper-Schnittstellen vermitteln allen das Gefühl, die Komplexität sei unter Kontrolle, während der Wildwuchs darunter weiter anwächst.

## Wo das menschliche Urteilsvermögen ansetzt

Entscheidend ist, eine klare Grenze zu ziehen zwischen dem, was zum Werkzeug gehört, und dem, was dem menschlichen Urteilsvermögen vorbehalten ist. Ein Design zu bewerten bedeutet, nachzuvollziehen, wie sich Daten tatsächlich durch das System bewegen, und abzuschätzen, was die heutige Abkürzung in sechs Monaten an Wartungsaufwand verursachen wird.

Die Frage, die es zu stellen lohnt, lautet selten „Warum sollten wir das hinzufügen?“. Sie lautet vielmehr „Warum sollten wir das löschen?“ und „Brauchen wir das überhaupt?“. Auf diese Fragen gibt es keine saubere Antwort aus einer Checkliste, und solche Streichungen sind ermüdend. Prozess und Methodik werden häufig zu einem Mittel, um diesem Unbehagen auszuweichen.

Strukturelle Qualität lässt sich nicht auslagern. Das unterschwellige Gefühl zu erkennen, dass ein Modul die falsche Form annimmt, und Code zu entfernen, selbst wenn die Tests bereits bestehen, ist nach wie vor Aufgabe eines Menschen. Je stärker wir die Codeerzeugung automatisieren, desto mehr hängt das Überleben einer Codebasis davon ab, wer noch bereit ist, diese Entscheidungen zu treffen.
