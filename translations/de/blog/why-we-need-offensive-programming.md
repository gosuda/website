---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Warum wir offensive Programmierung brauchen
description: Wie vorzeitige defensive Programmierung fehlerhafte Systemstrukturen festschreibt, warum KI die Kosten für den Bau defensiver Mauern senkt, die den Fortschritt ausbremsen, und wie sich Exploration von echten lebenswichtigen Invarianten trennen lässt.
language: de
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Defensive Programming

Die Softwareentwicklung hat sich seit Jahrzehnten defensiv weiterentwickelt. Wir schreiben Tests, definieren Schnittstellen, trennen Verantwortlichkeiten, wahren die Abwärtskompatibilität und sichern uns gegen Fehler ab. Die meisten Ingenieurinnen und Ingenieure betrachten diese Gewohnheiten als grundlegende berufliche Disziplin, und ein großer Teil dieser Erfahrung stammt aus realen Ausfällen. In letzter Zeit frage ich mich jedoch immer wieder, ob diese Gewohnheit unsere Probleme noch löst oder ob sie unauffällig zu unserem größten Hindernis geworden ist.

## Defensive Programming und Verantwortung

Warum setzt sich defensive Programmierung innerhalb von Organisationen immer durch? Ich glaube, dass der Schuldzuweisung ein großer Teil der Antwort zukommt.

Organisationen scheuen sich davor, wichtige Urteilsentscheidungen in die Hände einer einzelnen Person zu legen. Wenn eine Einzelperson eine Entscheidung trifft und diese scheitert, sind sowohl diese Ingenieurin bzw. dieser Ingenieur als auch die Führungskraft, die die Entscheidung delegiert hat, angreifbar. Verfahren erscheinen sicherer als Personen. Werden genügend Regeln geschrieben, genügend Freigaben eingeholt und der Spielraum für Ermessensentscheidungen eingeengt, erhält man ein vorhersagbares Ergebnis, unabhängig davon, wer auf dem Posten sitzt.

Auch für die Ingenieurin bzw. den Ingenieur ist das Umgehen von Urteilsvermögen rational. Wer sagt: „Diese Regel brauchen wir hier nicht“, trägt jeden Fehlschlag allein. Wer dem Handbuch folgt, dem wird selbst ein schlechtes Ergebnis vom Prozess abgefangen.

Bis zu einem gewissen Punkt ist diese Reaktion nachvollziehbar. Nach einem Ausfall, der durch eine fehlerhafte Ausnahmebehandlung verursacht wurde, verhindert die Kodifizierung einer Regel genau denselben Fehler. Problematisch wird es, wenn wir vergessen, dass Risiko auf einem breiten Spektrum liegt. Wenden wir nach einem einzigen Vorfall einheitliche defensive Regeln auf jede Änderung an, so werden geringfügige Reibungen genauso behandelt wie katastrophale Ausfälle. Verteidigung hört dann auf, Risiken zu steuern, und beginnt, Denken zu ersetzen. Jede Regel macht einzelne Personen vor Schuldzuweisungen sicherer, während sie das System schwerer beweglich macht.

## Defensive Programming und Systemform

Vorzeitige Absicherung hat eine weitere Kostenseite, die seltener diskutiert wird. Wenn wir ein System zu bauen beginnen, kennen wir seine richtige Form noch nicht. Jede Modulgrenze, jede Schnittstelle und jede Aufteilung von Verantwortlichkeiten ist eine Vermutung. Baut man von Anfang an defensiv, so legen sich Tests, Abstraktionen und betriebliche Gewohnheiten um diese anfängliche Vermutung wie Beton. Bis man erkennt, dass eine Grenze falsch gezogen wurde, setzt bereits zu viel Code auf sie. Defensive Schichten schützen eine schlechte Form genauso treu wie eine gute.

## KI und defensive Mauern

Verteidigung war früher teuer. Das Schreiben umfassender Absicherungen kostete echte Entwicklungsstunden, was Teams zwang, ihre Kämpfe sorgfältig auszuwählen, und Codebasen vergleichsweise schlank hielt. Da man nicht alles absichern konnte, sicherte man das ab, was am wichtigsten war.

KI senkt die Kosten defensiven Codes rapide. Sobald eine grundlegende Struktur besteht, sind das Generieren von Unit-Tests, das Auflisten von Randfällen, das Hinzufügen von Eingabeprüfungen, das Schreiben von Fuzzern und das Anbinden von Telemetrie allesamt günstig.

Gleichzeitig hinterlässt KI-generierter Code zahlreiche subtile Lücken. Man betrachtet eine generierte Funktion und fragt sich, ob sie wirklich jeden Fall abdeckt, also verlangt man mehr Validierung, mehr Fallbacks und mehr Absicherungen. Jede neue Zeile Logik kommt in ihrer eigenen defensiven Mauer an.

Der Fortschritt wird innerhalb dieser Mauern zermahlen. Das Blockieren jedes hypothetischen Fehlers im Voraus drängt den Code, der das Produkt tatsächlich voranbringt, immer weiter nach hinten. Am Ende entstehen gut gepanzerte Fragmente innerhalb eines Programms, das schwerfällig wird, sich schwer bearbeiten lässt und Änderungen einschüchternd macht. Ingenieurinnen und Ingenieure verschanzen sich hinter ihren eigenen Absicherungen, hören auf auszuliefern und nennen diesen Stillstand Sicherheit.

## Offensive Programmierung

Deshalb spreche ich von offensiver Programmierung. Angriff und Verteidigung sind keine Gegenspieler; sie gehören zu verschiedenen Phasen des Softwareaufbaus.

Solange das richtige Design noch unklar ist, muss man offensiv arbeiten. Grenzen neu ziehen, spekulative Abstraktionen entfernen und die eigene Struktur aufbrechen, sobald eine sauberere Form erkennbar wird. Sobald man eine Form gefunden hat, die unter realer Nutzung standhält, hört man auf, sie zu zerlegen. Man entscheidet, was wirklich nicht ausfallen darf, und legt dort seine defensiven Schichten an.

Entscheidend ist, den richtigen Zeitpunkt zwischen beiden Ansätzen zu treffen.

## Überlebenswichtige Probleme

Offensives Arbeiten legt das Gewicht wieder auf persönliches Urteilsvermögen, denn kein Regelwerk sagt einem, wann ein bestehender Vertrag gebrochen werden darf.

Darf ich diese API brechen? Braucht hier überhaupt jemand Abwärtskompatibilität? Sollte dieses Datenlayout ersetzt werden? Was passiert mit dem Nutzer, wenn dieser Pfad fehlschlägt?

Treibt man diese Fragen weit genug, laufen sie auf eine einzige hinaus: Handelt es sich um ein überlebenswichtiges Problem?

Ich denke, Ingenieurinnen und Ingenieure sollten diese Frage deutlich direkter stellen. Der Verlust von Kundengeldern und die Änderung einer internen Funktionssignatur gehören nicht in dieselbe Diskussion. Die Beschädigung dauerhafter Zustände ist etwas völlig anderes als das Umschreiben eines fehlerhaften Tests. Die Verletzung einer Sicherheitsgrenze ist etwas völlig anderes als das Löschen einer internen Wrapper-Schnittstelle.

In großen, defensiven Organisationen verwischen diese Unterschiede. Jedes Ticket ist dringend und jede Schnittstelle ist heilig. Wenn alles kritisch ist, ist nichts kritisch. Wer jede Anomalie meldet, bringt die Menschen dazu, den Kanal stummzuschalten. Wer jede Struktur in eine Schnittstelle hüllt, extrahiert niemand mehr eine echte Abstraktion. Wer jede interne Naht befestigt, erinnert sich niemand mehr daran, welche Grenze das System tatsächlich schützt.

Wir müssen entscheiden, was niemals ausfallen darf und was brechen und anschließend behoben werden darf. Sich dieser Entscheidung zu verweigern, um schuldlos zu bleiben, macht uns unfähig, die wenigen Dinge zu schützen, auf die es wirklich ankommt. Gute Ingenieurarbeit besteht darin, große von kleinen Risiken zu unterscheiden und die Verantwortung für das Ziehen dieser Linie zu übernehmen.
