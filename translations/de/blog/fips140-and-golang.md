---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Die Implementierungsarchitektur von FIPS 140-2 und FIPS 140-3 in der Go-Standard-Kryptografiebibliothek
description: Eine Analyse der Grenzen der Anbindung externer C-OpenSSL-Provider sowie ein Überblick über BoringCrypto (FIPS 140-2), den FIPS-140-3-Modus des nativen Go-Standardpakets crypto, Fail-Fast-Prüfungen, Hedged ECDSA und den DRBG.
language: de
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 (Federal Information Processing Standard Publication 140)

**FIPS 140** ist ein vom US-amerikanischen NIST festgelegter Sicherheitszertifizierungsstandard für kryptografische Module. Dieser Standard bewertet, ob ein bestimmtes kryptografisches Modul oder eine Bibliothek die vom NIST definierten Sicherheitsanforderungen erfüllt. Das Bestehen der FIPS-140-Zertifizierung bedeutet daher, dass das betreffende Modul eine **offiziell vertrauenswürdige Sicherheitsstufe** aufweist und in sicherheitskritischen Bereichen wie dem Finanzwesen, dem Gesundheitswesen oder der Verteidigung eingesetzt werden darf.

Seit der Erstverabschiedung von FIPS 140 im Jahr 1994 wurde der Standard 2001 auf FIPS 140-2 und 2019 auf FIPS 140-3 überarbeitet. Auch heute noch verlangen zahlreiche Systeme und Anwendungen eine Zertifizierung nach FIPS 140-2 oder FIPS 140-3.

## FIPS 140 und Programmiersprachen

Aus diesem Grund werden FIPS-140-zertifizierte kryptografische Module in zahlreichen Programmiersprachen und Umgebungen als De-facto-Standard eingesetzt. Zu den bekanntesten Vertretern zählen OpenSSL, BoringSSL, LibreSSL und NSS, die in sicherheitskritischen Anwendungen am weitesten verbreitet sind.

Die meisten FIPS-140-zertifizierten Module sind in C oder C++ verfasst. Daher nutzen Sprachen wie PHP, Python oder JavaScript diese Module in der Regel nicht direkt, sondern binden sie über externe Provider-Module ein, um eine FIPS-konforme Umgebung bereitzustellen. Dieser Ansatz bringt jedoch mehrere Einschränkungen mit sich.

- **Versionsinkonsistenzen**

  Eine FIPS-140-Zertifizierung wird ausschließlich für eine spezifische Version erteilt. Um eine neuere Modulversion zu verwenden, muss der Zertifizierungsprozess erneut durchlaufen werden; in diesem Zusammenhang kann es zu Versionsabweichungen zwischen dem von der Anwendung genutzten Modul und dem FIPS-zertifizierten Modul kommen. Wird eine nicht freigegebene Version eingesetzt, gilt die Umgebung nicht mehr als FIPS-zertifiziert.

- **Dynamisches Laden und Leistungseinbußen**

  Die meisten Sprachen laden FIPS-140-zertifizierte Module zur Laufzeit als dynamische Bibliotheken. Dieses Verfahren kann während der Initialisierung und Ausführung zu Leistungseinbußen führen; zudem bergen Probleme zur Laufzeit das Risiko, die Stabilität der gesamten Anwendung unmittelbar zu beeinträchtigen.

- **Sicherheitslücken**

  Wie bereits erwähnt, besteht bei einer Architektur mit externen Modulen wie einem OpenSSL-Provider die Gefahr, dass Sicherheitslücken des jeweiligen Moduls direkt auf die Anwendung übergehen. Darüber hinaus bildet die Kommunikationsschicht zwischen der Anwendung und dem externen Modul selbst eine zusätzliche Angriffsfläche, zu deren Absicherung eine separate Sicherheitsschicht erforderlich wird. Dies erhöht die Komplexität und kann unerwartete Schwachstellen verursachen.

## FIPS 140 und Golang

Aus diesen Gründen hat Golang eine andere Strategie verfolgt. Go verzichtet bei der FIPS-140-Zertifizierung auf externe Werkzeuge und unterstützt sie direkt in der offiziellen Kryptografiebibliothek. Entwickler müssen daher keinen separaten Provider installieren oder konfigurieren; es genügt, das Standardpaket `crypto` unverändert zu nutzen und den FIPS-Zertifizierungsmodus (`GOFIPS=1`) zu aktivieren. Dadurch entfällt die Kommunikationsgrenze zu externen Modulen, was die Sicherheit erhöht, und da lediglich eine statisch kompilierte Einzel-Binary bereitgestellt werden muss, wird auch der Betrieb erheblich vereinfacht.

### FIPS 140-2 und Golang

Zu diesem Zweck hat Golang das von BoringSSL abgeleitete BoringCrypto-Modul in die Go-Runtime integriert und die FIPS-140-2-Zertifizierung erhalten. BoringCrypto kann ab Go 1.19 in bestimmten Distributionen aktiviert werden, sodass Go-Anwendungen eine FIPS-140-2-zertifizierte Umgebung ohne separate externe Module aufbauen können.

Da BoringCrypto jedoch auf OpenSSL basiert, besteht weiterhin eine Abhängigkeit zur Programmiersprache C. Folglich können Go-Anwendungen damit nicht als vollständig eigenständige Binaries erstellt werden, und die erforderlichen C-Bibliotheken müssen weiterhin mit ausgeliefert werden.

### FIPS 140-3 und Golang

Um diese Einschränkung zu überwinden, hat das Go-Team die bestehende Go-Standardbibliothek `crypto` gemäß den Vorgaben von FIPS 140-3 überarbeitet. Dieses verbesserte Modul wurde ab Go 1.21 experimentell bereitgestellt und durchläuft derzeit das FIPS-140-3-Zertifizierungsverfahren des NIST.
[NIST-Liste der Module im laufenden FIPS-140-3-Zertifizierungsverfahren](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Dies verdeutlicht den Reifegrad der Go-Kryptografiebibliothek und ermöglicht es Go, eine FIPS-140-3-zertifizierte Umgebung in Form einer vollständig eigenständigen Einzel-Binary bereitzustellen.

Zudem begnügte sich das Go-Team nicht damit, lediglich die Anforderungen des FIPS-140-3-Standards zu erfüllen, sondern verstärkte die Sicherheit gezielt durch eigene Maßnahmen.

- **Fail Fast**

  Der FIPS-Modus von Go wendet ein Fail-Fast-Sicherheitsmodell an und bricht die Ausführung bei Aufruf eines nicht zertifizierten Algorithmus sofort mit einem `panic` ab. Im Gegensatz zu Provider-basierten Modellen anderer Sprachen, die Raum für Fallbacks lassen, bietet dies im Hinblick auf Sicherheit und Compliance eine striktere und eindeutigere Garantie.

- **Hedged Signature**

  Der FIPS-140-3-Standard empfiehlt für ECDSA-Signaturen das Verfahren nach RFC 6979. Go geht jedoch darüber hinaus und setzt ein Hedged-Verfahren ein, um Side-Channel-Angriffen während des Signaturvorgangs noch wirksamer zu begegnen.

- **Verstärkter Zufallszahlengenerator**

  Der Zufallszahlengenerator von Go nutzt einen DRBG (Deterministic Random Bit Generator) im User Space und führt zusätzlich Entropy aus dem Betriebssystem-Kernel zu, sodass nicht nur im User Space, sondern auch im Kernel Space Zufallszahlen hoher Qualität erzeugt werden. Auf diese Weise wird die Sicherheit des Zufallszahlengenerators weiter erhöht.
