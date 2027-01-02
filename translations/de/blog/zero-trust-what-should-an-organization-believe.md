---
id: c8521a94e7b04d3ca6189f4e2d53c728
author: gosunuts
title: 'Zero Trust: Woran soll eine Organisation ohne implizites Vertrauen glauben?'
description: Warum die Ausweitung von Zero Trust auf die Sicherheits-Governance Misstrauen gegenüber fachlicher Expertise häufig mit Sicherheit verwechselt und wie Verifikation stattdessen an Vertrauensgrenzen, Invarianten, ausführbaren Nachweisen und begrenztem Blast Radius verankert werden kann.
language: de
date: 2026-11-10T06:40:00Z
path: /blog/posts/zero-trust-what-should-an-organization-believe-zc8521a94
category: members
---

## Zero Trust und Sicherheitsgovernance

In der Sicherheitsarchitektur ist Zero Trust unkompliziert: Man verzichtet auf implizites Vertrauen, das sich aus dem Netzwerkstandort oder dem Eigentum an einem Asset ableitet, und überprüft jede Zugriffsanfrage explizit.

Probleme entstehen, wenn Organisationen dieses Netzwerkprinzip auf die Sicherheitsgovernance und auf Entwicklungsprozesse (SSDLC) ausdehnen. Vermischt mit Compliance-Druck und dem Bestreben, Schuldzuweisungen zu vermeiden, wird „die Einschränkung impliziten Zugriffs“ unmerklich zu „dem Misstrauen gegenüber dem technischen Urteilsvermögen der Ingenieurinnen und Ingenieure“.

Dies sind zwei sehr unterschiedliche Konzepte. Zero Trust beseitigt ungeprüfte Privilegien; es war nie dafür gedacht, fachliche Expertise zu verwerfen. Werden beide verwechselt, beginnt eine Organisation, Prüfgremien und Freigabeschritte anzuhäufen, während sie den Überblick darüber verliert, ob die Software tatsächlich sicher ist.

## Asymmetrie der Expertise

Produktionssoftware ist so spezialisiert, dass Prüfende selten denselben Gesamtkontext wie die Autorinnen und Autoren besitzen. In Bereichen wie der Blockchain, in denen Konsensprotokolle, Kryptografie und verteilte Systeme aufeinander aufbauen, ist die fachliche Kluft zwischen der Person, die den Code schreibt, und dem Team, das ihn prüft, groß.

Jede technische Organisation steht hier vor demselben Dilemma. Vertraut man der Entscheidung der Autorin oder des Autors direkt, lässt man Raum für menschliche Fehler oder böswillige Änderungen. Überprüft man jede Entscheidung auf niedriger Ebene unabhängig, muss man ein paralleles Team mit exakt derselben Spezialisierungstiefe wie die Entwickelnden aufbauen. Verifikation hat einen realen Preis.

Das schlechteste Ergebnis tritt ein, wenn eine Organisation die Freigabebefugnisse verschärft, während sie die Expertise-Kluft ignoriert. Die Entwicklerin oder der Entwickler, die oder der den Code geschrieben hat, kennt die tatsächlichen Gefahrenstellen, während die Freigabebefugnis bei einer Organisation liegt, die diese Mechanismen nicht unmittelbar prüfen kann.

Von dort aus rutschen Sicherheitsprüfungen meist in eine von zwei Gewohnheiten ab. Prüfende winken entweder die Schlussfolgerung der Autorin oder des Autors routinemäßig durch, um festzuhalten, dass eine Prüfung stattgefunden hat, oder sie greifen auf generische Compliance-Checklisten zurück und fordern lange Begründungsdokumente an, weil sie den Code nicht direkt bewerten können.

Routinemäßiges Durchwinken bietet keinerlei unabhängige Verifikation. Papiermarathons verlangsamen die Auslieferung, ohne Fehler zu finden. Unterdessen geht die Führungsebene davon aus, dass Vertrauen eliminiert wurde, obwohl es lediglich von der Ingenieurin oder dem Ingenieur in den Freigabeprozess verlagert wurde. Ein dokumentiertes Verfahren sagt nichts darüber aus, ob dieses Verfahren einen Fehler erkennen kann. Die Befugnis einer freigebenden Person kann fachliche Kompetenz nicht ersetzen.

## Die Kluft schließen

Nichts davon spricht dafür, Ingenieurinnen und Ingenieuren ungeprüfte operative Berechtigungen zu gewähren. Das Schreiben von Code und die Verantwortung für Produktionsfreigaben sind getrennte Rollen. Die praktische Frage lautet, wie sich Verifikation unabhängig halten lässt, während ihr Aufwand und die Expertise-Kluft beherrschbar bleiben.

1. Die Prüfung auf Vertrauensgrenzen und Invarianten fokussieren.
   Jedes Modul mit derselben Tiefe zu prüfen, verschwendet knappe Spezialistenzeit. Ingenieurinnen und Ingenieure sollten explizite, eng gefasste Vertrauensgrenzen entwerfen, und Sicherheitsprüfende sollten testen, ob die Invarianten über diese Grenzen hinweg gelten und welche Bedrohungsmodelle ausgelassen wurden. Dort, wo die Implementierung selbst die Sicherheitsgrenze bildet, etwa bei kryptografischem oder konsensbezogenem Code, ist eine zeilenweise Prüfung durch Spezialistinnen und Spezialisten unvermeidbar.

2. Ausführbare Nachweise statt Begründungen in Prosa verlangen.
   Deterministische Tests, Fuzzer und Simulationen liefern im Rahmen der normalen Entwicklung wiederholbare Belege. Routinemäßige Änderungen können automatisierte Testsuiten und Peer-Review passieren, während Änderungen mit hohem Risiko unabhängiges Bedrohungsmodellieren in Verbindung mit differenziellen und adversariellen Tests rechtfertigen.

3. Den Wirkungsradius begrenzen, wenn die Verifikation versagt.
   Die Prüfung vor der Veröffentlichung wird irgendwann etwas übersehen. Rücknahmegrenzen, Circuit Breaker und eng gefasste Laufzeitberechtigungen verhindern, dass ein übersehener Fehler zu einem Totalschaden wird. Notfallmaßnahmen sollten schnell ausgerollt werden dürfen, wobei eine gründliche Prüfung unmittelbar darauf folgt.

4. Den Sicherheitsprozess selbst prüfen.
   Gemessen werden sollte, was Sicherheitsprüfungen tatsächlich finden, was an ihnen vorbei in die Produktion gelangt und wie viel Verzögerung die Freigabeschranken zur regulären Auslieferung und zur Incident-Response hinzufügen. Wird der Code von Entwicklerinnen und Entwicklern geprüft, während der Prüfprozess selbst nie gemessen wird, wird Governance zur Bürokratie.

## Was bleibt

Eine ernsthafte Engineering-Organisation versucht nicht, Vertrauen vollständig zu eliminieren. Sie legt ausdrücklich fest, wo menschliches Urteilsvermögen vertraut wird und wo unabhängiger Nachweis erforderlich ist, und arbeitet anschließend daran, die Kluft zwischen Fachwissen, dokumentierten Nachweisen und Laufzeitsicherheit zu verkleinern.

Ingenieurinnen und Ingenieure schulden ihren Kolleginnen und Kollegen Entwürfe und ausführbare Nachweise, die ihre Aussagen überprüfbar machen. Sicherheitsteams schulden der Organisation Grenzen und Verifikationswerkzeuge, die auch dann Bestand haben, wenn eine prüfende Person weniger über die inneren Abläufe eines Teilsystems weiß als dessen Autorin oder Autor.

Kein Freigabeprozess denkt an unserer Stelle. Zero Trust sollte ungeprüfte Privilegien und unbegründete Gewissheit beseitigen und Raum für technisches Urteilsvermögen schaffen, das sich tatsächlich überprüfen lässt.
