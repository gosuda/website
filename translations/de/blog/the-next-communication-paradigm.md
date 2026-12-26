---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Shannons Grenze der Kanalkapazität und die Architektur AI-basierter Semantic Communication
description: Eine Betrachtung der physikalischen Grenzen der Kanalkapazität nach dem Shannon-Hartley-Theorem sowie eine Darstellung von Semantic Communication, bei der Daten über eine gemeinsame Knowledge Base und semantische Encoder/Decoder statt bitweise auf Bedeutungsebene komprimiert und übertragen werden.
language: de
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## Das Shannon-Gesetz

Die heutige Kommunikation hat sich auf Grundlage des Shannon-Gesetzes (Shannon's Law) entwickelt. Es handelt sich um eine Theorie zur Bestimmung der Grenzen der Netzwerkkommunikation, und bisherige Bemühungen zielten darauf ab, den Maximalwert der Kanalkapazität in der nachfolgenden Formel zu steigern. Ein Beispiel hierfür sind Technologien wie MIMO (Multiple Input Multiple Output). Solche Verfahren sind Teil des Bestrebens, auf Basis von Shannons Theorie eine höhere Kanalkapazität zu erreichen.

Das Shannon-Gesetz drückt die Berechnung der Kanalkapazität durch die folgende Formel aus:

![equation](/assets/images/the-next-communication-paradigm/equation.png)

Die Variablen stehen jeweils für die **Kanalkapazität (Channel Capacity)**, die **Bandbreite (Bandwidth)** und das **Signal-Rausch-Verhältnis (Signal-to-Noise Ratio)**.
Verständlich formuliert ergibt sich die **maximale Übertragungsrate (C)**, indem die dem System zur Verfügung stehende Gesamtmenge an physikalischen Frequenzressourcen (B) mit der von der Signalqualität (S/N) abhängigen **Effizienz (log₂(1 + S/N))** multipliziert wird, welche angibt, wie viele Bits Information pro 1 Hz dieser Ressource übertragen werden können.

Mit dem Aufkommen dieser Gesetzmäßigkeit zur Berechnung der Kanalkapazität konzentrierte sich die Telekommunikationsbranche darauf, die Kanalkapazität zu vergrößern. So beruhte ein Großteil der Innovationen in der Kommunikationstechnik während der letzten rund 70 Jahre auf der Verbesserung der Kanalkapazität.

In der Gegenwart sind die Verarbeitungsressourcen jedoch enorm fortgeschritten. Während früher Text übertragen wurde, ist die Kommunikation heute an einem Punkt angelangt, an dem räumliche Vektoren übertragen werden. All diese Daten zuverlässig zu zerlegen und zu übertragen, stößt zunehmend an Grenzen. So kann beispielsweise ein autonomes Fahrzeug pro Tag mehrere Terabyte an Daten erzeugen, was mit heutigen Kommunikationsnetzen kaum noch zu bewältigen ist. Das Problem einfach durch das Verlegen zusätzlicher Leitungen und das Aufstellen weiterer Antennen zu lösen, erreicht wirtschaftliche und physikalische Grenzen.

Infolgedessen begann die Forschung an einem neuen Paradigma, das sich von der exakten Übertragung sämtlicher Bits löst und durch die Einbindung von Intelligenz in die Kommunikation lediglich die Übertragung von Kontext anstrebt. (*Das Konzept selbst existiert bereits seit Jahrzehnten.) Dies ist eine Folge der enormen Fortschritte bei intelligenten Modellen und des wachsenden Bedarfs an der Übertragung immer größerer Datenmengen.

Dieser Ansatz, bei dem Bedeutungen ausgetauscht werden, wird als Semantic Communication bezeichnet.

## Semantic Communication

Während bisher die gesamten Daten übertragen wurden, zielt Semantic Communication darauf ab, nur noch die darin enthaltene Kernbedeutung, also den **Kontext**, zu übermitteln.

Diese Fragestellung wurde bereits im Kommunikationsmodell von Shannon und Weaver aufgeworfen, die den Reifegrad der Kommunikation in drei Ebenen unterteilten:

1. Technisches Problem: Wie präzise können Symbole (Symbols) übertragen werden? (Dies ist der Kernbereich meiner Theorie.)
2. Semantisches Problem: Wie präzise vermitteln die übertragenen Symbole die beabsichtigte „Bedeutung“?
3. Effektivitätsproblem: Wie wirksam beeinflusst die vermittelte Bedeutung das Verhalten des Empfängers?

Bisher hat die Entwicklung der Kommunikationstechnik das technische Problem weitgehend gelöst und widmet sich nun der Aufgabe, das semantische Problem sowie das Effektivitätsproblem zu adressieren.

Zur Veranschaulichung des Unterschieds zwischen der ersten Reifegradstufe und der zweiten bzw. dritten Stufe (Semantic Communication) wird häufig das Beispiel eines brennenden Hauses herangezogen.

Ein Haus steht in Flammen.

Im gegenwärtigen Kommunikationsparadigma wird diese Szene detailgetreu digitalisiert und als Bild übertragen.

In der Semantic Communication wird anstelle sämtlicher Daten wie „Aus dem Fenster steigen schwarzer Rauch und Flammen“ lediglich die zentrale „Bedeutung“ übermittelt: „Brand ausgebrochen, sofortiger Einsatz erforderlich“. Dabei werden entbehrliche Informationen konsequent weggelassen, um den Empfänger zu einer spezifischen Handlung (dem Ausrücken) zu veranlassen.

Handelt es sich um eine Ende-zu-Ende-Kommunikation zwischen Partnern, die über dieselbe Knowledge Base im Bereich des Feuerwehrwesens verfügen, lässt sich die für die Lageerfassung erforderliche Datenmenge auf diese Weise drastisch reduzieren.

Obwohl es sich um ein Kommunikationsparadigma handelt, arbeitet die zentrale Encoding- und Decoding-Logik der Semantic Communication oberhalb der Anwendungsschicht (Application Layer). Auf Senderseite wandelt ein semantischer Encoder die gegebenen Daten in semantische Daten um, während auf Empfängerseite ein semantischer Decoder diese in ein Format überführt, das von den nachgelagerten Systemen genutzt werden kann. Beide Seiten stützen sich dabei auf Inferenzmodelle oder ähnliche Komponenten mit derselben Knowledge Base, wodurch eine semantische Kommunikation ohne die Übertragung riesiger Datenmengen ermöglicht wird.

Selbstverständlich baut dies auf der Reife des bestehenden Kommunikationsparadigmas auf. Zunächst muss technisch gewährleistet sein, dass Symbole korrekt übertragen werden; dieser Reifegrad ist bereits erreicht. Nun rückt die Frage in den Mittelpunkt, wie gut die übertragenen Symbole die Semantik der Information vermitteln und interpretieren lassen, und die Forschung hierzu steht erst am Anfang.

Allerdings birgt ein auf semantischem Kontext basierendes Kommunikationssystem ein hohes Fehlerpotenzial, da es sich im Gegensatz zu syntaktischen Kommunikationssystemen in Bezug auf die **Zuverlässigkeit (Reliability)** auf AI und ähnliche Verfahren stützt. Selbst bei identischer Knowledge Base können im Blackbox-Bereich des Modells voneinander abweichende Interpretationen entstehen.

## Nachwort

Im Zusammenhang mit der sechsten Mobilfunkgeneration (6G) wird angekündigt, dass Semantic Communication zum Einsatz kommen und ein intelligentes Internetsystem entstehen soll. Es bleibt jedoch fraglich, weshalb ein Paradigma, das auf der Anwendungsschicht operiert, zu einem Forschungsthema von Mobilfunknetzbetreibern wird. Meiner Intuition nach besteht die Aufgabe der Netzbetreiber darin, auf technischer Ebene den ersten Reifegrad zu gewährleisten, also die präzise Übertragung von Symbolen und Bits; der Moment, in dem semantische Kommunikation stattfindet, liegt bereits im Bereich der Anwendungen.

Zudem stellt sich die Frage, ob ein solches Verfahren in einer Kommunikationstechnologie, die Zuverlässigkeit als Grundwert voraussetzt, tatsächlich ein neues Paradigma begründen kann. Auch ich hege diese Zweifel und stehe der Entwicklung persönlich eher skeptisch gegenüber.

Dennoch habe ich diesen Beitrag verfasst, weil sich das nächste Paradigma der Mobilkommunikation auf durchaus interessante Weise entwickelt. Die Einführung von Satelliteninternet zur Erweiterung der Kanalkapazität ist durch Initiativen wie Project Kuiper oder Starlink faktisch beschlossene Sache, und der Versuch, die bislang durch das Shannon-Gesetz gesetzten Grenzen auf eine völlig neue Weise zu überwinden, erschien mir bemerkenswert.
