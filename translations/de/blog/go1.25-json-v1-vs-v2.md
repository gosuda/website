---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Analyse der Verhaltensänderungen in Go 1.25 encoding/json/v2 und des v1-Compatibility-Layers
description: Vergleich des Case-Sensitive-Matchings, der Bedeutungsänderungen von omitempty/omitzero, der Serialization von nil-Slices/Maps sowie der Optionen von encoding/json/v2, das als experimentelles Feature (goexperiment.jsonv2) in Go 1.25 eingeführt wurde.
language: de
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

Version v2 des Go-Packages `encoding/json` ist eine neue Implementierung, die darauf abzielt, mehrere Schwachstellen der bisherigen Version v1 (mangelnde Konsistenz, überraschendes Verhalten und Performance-Probleme) zu beheben. Hierbei handelt es sich um ein experimentelles Feature, das über den Build-Tag `goexperiment.jsonv2` aktiviert wird.

Der wichtigste Aspekt besteht darin, dass **sobald v2 aktiviert ist, v1 als Compatibility Layer fungiert, der das Verhalten von v1 auf Grundlage der v2-Implementierung emuliert**. Dies erfolgt über die Funktion `DefaultOptionsV1()` in der Datei `v2_v1.go`. Folglich stellt v2 Optionen bereit, mit denen sich das Verhalten von v1 vollständig reproduzieren lässt, und präsentiert zugleich ein strengeres sowie vorhersehbareres neues Standardverhalten.

Die wesentlichen Ziele von v2 sind wie folgt:

1. **Verbesserung der Korrektheit und Vorhersehbarkeit**: Durch die standardmäßige Anwendung strengerer Regeln (z. B. Case-Sensitivity und Verbot doppelter Keys) wird unerwartetes Verhalten reduziert.
2. **Steigerung der Performance**: Die Parsing- und Encoding-Engines wurden neu konzipiert, um die Effizienz zu erhöhen.
3. **Erweiterung von Flexibilität und Kontrolle**: Durch die Einführung eines detaillierten Optionssystems wird Entwicklern eine präzise Steuerung der JSON-Verarbeitung ermöglicht.

---

## Wesentliche semantische und verhaltensbezogene Unterschiede

Nachfolgend werden die Verhaltensunterschiede zwischen v1 und v2 anhand der Datei `v2_test.go` punktweise gegenübergestellt.

### 1. Field-Name-Matching (Case-Sensitivity)

- **v1-Verhalten**: Beim Unmarshaling von Members eines JSON-Objekts in Felder einer Go-Struct erfolgt das Matching **case-insensitive**. Sowohl `"FirstName"` als auch `"firstname"` werden dem Feld `FirstName` zugeordnet.
- **v2-Verhalten**: Standardmäßig erfolgt das Matching **case-sensitive**, sodass ausschließlich exakt übereinstimmende Felder zugeordnet werden.
- **Grund für die Änderung**: Case-insensitive Matching kann unerwartetes Verhalten verursachen und bei der Verarbeitung nicht übereinstimmender Felder zu Performance-Einbußen führen. Version v2 wählt daher ein eindeutigeres und vorhersehbareres Verhalten als Standard.
- **Zugehörige Optionen**: In v2 lässt sich die Groß- und Kleinschreibungsunabhängigkeit entweder pro Feld explizit über die Tag-Option `json:"...,case:ignore"` aktivieren oder global mithilfe der Option `json.MatchCaseInsensitiveNames(true)` anwenden.

### 2. Bedeutungsänderung der Tag-Option `omitempty`

- **v1-Verhalten**: Felder werden auf Grundlage des "leeren Zustands" (empty) des Go-Werts ausgelassen. Ein solcher "leerer Zustand" bezeichnet `false`, `0`, `nil`-Pointer/Interfaces sowie Arrays/Slices/Maps/Strings der Länge 0.
- **v2-Verhalten**: Felder werden auf Grundlage des "leeren Zustands" des enkodierten JSON-Werts ausgelassen. Das heißt, eine Auslassung erfolgt, wenn die Kodierung `null`, `""`, `{}` oder `[]` ergibt.
- **Grund für die Änderung**: Die Definition in v1 ist vom Go-Typsystem abhängig. Version v2 orientiert sich hingegen am JSON-Typsystem und gewährleistet damit ein konsistenteres Verhalten. Beispielsweise wird in v1 der Wert `false` des Typs `bool` ausgelassen, wohingegen `false` in v2 einen nicht-leeren JSON-Wert darstellt und folglich nicht ausgelassen wird. Zudem wurde in v2 die Option `omitzero` ergänzt, um das bisherige Verhalten von `omitempty` bei `0` oder `false` in v1 zu ersetzen.
- **Zugehörige Optionen**: Sofern in v2 das identische Verhalten wie in v1 erwünscht ist, kommt die Option `json.OmitEmptyWithLegacyDefinition(true)` zum Einsatz.

### 3. Verhaltensänderung der Tag-Option `string`

- **v1-Verhalten**: Sie wird auf Felder der Typen Number, Boolean und String angewendet. Der entsprechende Wert wird erneut innerhalb eines JSON-Strings enkodiert (z. B. `int(42)` -> `"42"`). Auf Werte innerhalb zusammengesetzter Typen (Slices, Maps usw.) wird sie nicht rekursiv angewendet.
- **v2-Verhalten**: Sie wird **ausschließlich auf numerische Typen** und zudem rekursiv angewendet. Folglich werden auch alle Zahlen innerhalb eines Slices wie `[]int` als JSON-Strings enkodiert.
- **Grund für die Änderung**: Der primäre Verwendungszweck der Option `string` besteht darin, Zahlen als Strings darzustellen, um Präzisionsverluste bei 64-Bit-Integers zu verhindern. Das Verhalten von v1 war diesbezüglich eingeschränkt und inkonsistent. Version v2 konzentriert sich auf diesen Kernzweck und erweitert das Verhalten rekursiv, wodurch dessen Nützlichkeit gesteigert wird.
- **Zugehörige Optionen**: Mit der Option `json.StringifyWithLegacySemantics(true)` lässt sich das Verhalten von v1 emulieren.

### 4. Marshaling von `nil`-Slices und -Maps

- **v1-Verhalten**: `nil`-Slices und `nil`-Maps werden als `null` gemarshalt.
- **v2-Verhalten**: Standardmäßig werden `nil`-Slices als `[]` (leeres Array) und `nil`-Maps als `{}` (leeres Objekt) gemarshalt.
- **Grund für die Änderung**: `nil` stellt ein Implementierungsdetail der Programmiersprache Go dar, dessen Offenlegung im sprachunabhängigen JSON-Format nicht erstrebenswert ist. Die Darstellung leerer Collections durch `[]` oder `{}` ist universeller.
- **Zugehörige Optionen**: In v2 kann über die Optionen `json.FormatNilSliceAsNull(true)` oder `json.FormatNilMapAsNull(true)` wie in v1 ein Marshaling als `null` erfolgen.

### 5. Unmarshaling von Arrays

- **v1-Verhalten**: Beim Unmarshaling in ein Go-Array (`[N]T`) wird kein Fehler ausgelöst, selbst wenn die Länge des JSON-Arrays von der Länge des Go-Arrays abweicht. Ist das JSON-Array kürzer, werden die verbleibenden Elemente mit dem Zero-Value aufgefüllt; ist es länger, werden überschüssige Elemente verworfen.
- **v2-Verhalten**: Die Länge des JSON-Arrays muss **exakt mit der Länge des Go-Arrays übereinstimmen**. Andernfalls tritt ein Fehler auf.
- **Grund für die Änderung**: Bei Go-Arrays fester Größe besitzt die Länge häufig eine wesentliche Bedeutung. Das Verhalten von v1 kann zu stillschweigendem Datenverlust führen. Version v2 erhöht die Korrektheit durch eine strengere Regel.
- **Zugehörige Optionen**: Mithilfe der Option `json.UnmarshalArrayFromAnyLength(true)` lässt sich das Verhalten von v1 nachbilden.

### 6. Behandlung von `time.Duration`

- **v1-Verhalten**: `time.Duration` wird intern als `int64` behandelt und als JSON-Zahl in Nanosekunden enkodiert.
- **v2-Verhalten**: Unter Verwendung der Methode `time.Duration.String()` erfolgt die Kodierung als JSON-String in einem Format wie `"1h2m3s"`.
- **Grund für die Änderung**: Numerische Nanosekunden sind schlecht lesbar, sodass die standardmäßige String-Darstellung von `time.Duration` zweckmäßiger ist.
- **Zugehörige Optionen**: Über die Tag-Option `json:",format:nano"` oder die Option `json.FormatTimeWithLegacySemantics(true)` kann das Verhalten von v1 genutzt werden.

### 7. Behandlung von ungültigem UTF-8

- **v1-Verhalten**: Treten beim Marshaling/Unmarshaling ungültige UTF-8-Bytes innerhalb eines Strings auf, werden diese **stillschweigend** durch das Unicode-Ersatzzeichen (`\uFFFD`) ersetzt.
- **v2-Verhalten**: Standardmäßig wird beim Auftreten von ungültigem UTF-8 **ein Fehler zurückgegeben**.
- **Grund für die Änderung**: Dies dient der Vermeidung stillschweigender Datenkorruption sowie der Einhaltung eines strengeren JSON-Standards (RFC 7493).
- **Zugehörige Optionen**: Mithilfe der Option `jsontext.AllowInvalidUTF8(true)` lässt sich das Verhalten von v1 emulieren.

### 8. Behandlung doppelter Object-Member-Names

- **v1-Verhalten**: Das mehrfache Auftreten von Members mit identischem Namen innerhalb eines JSON-Objekts ist zulässig. Der zuletzt auftretende Wert überschreibt die vorherigen.
- **v2-Verhalten**: Standardmäßig wird bei doppelten Member-Names **ein Fehler zurückgegeben**.
- **Grund für die Änderung**: Der Standard RFC 8259 definiert das Verhalten bei doppelten Namen nicht, weshalb sich Implementierungen unterschiedlich verhalten können. Dies kann Sicherheitslücken begünstigen. Version v2 weist solche Fälle explizit zurück und erhöht dadurch Korrektheit und Sicherheit.
- **Zugehörige Optionen**: Mit der Option `jsontext.AllowDuplicateNames(true)` kann das Verhalten von v1 nachgebildet werden.

---

## Unterschiede in Implementierung und Architektur

- **v1**: Stützt sich maßgeblich auf `decodeState` in `decode.go` sowie auf eine manuell erstellte State Machine in `scanner.go`. Hierbei handelt es sich um eine monolithische Struktur, in der Parsing-Logik und semantische Analyse stark gekoppelt sind.
- **v2**: Die Architektur ist stärker modularisiert.
  - **`encoding/json/jsontext`**: Stellt einen performanten Low-Level-JSON-Tokenizer (`Decoder`) und Encoder (`Encoder`) bereit. Dieses Package konzentriert sich ausschließlich auf die syntaktischen Aspekte von JSON.
  - **`encoding/json/v2`**: Verarbeitet auf Basis von `jsontext` die semantische Konvertierung zwischen Go-Typen und JSON-Werten.
  - Durch diese Trennung werden Syntaxanalyse und semantische Analyse voneinander entkoppelt, was sowohl die Klarheit des Codes als auch die Performance verbessert.

---

## Neue APIs und Features in v2

Version v2 bietet über das `json.Options`-System äußerst flexible Steuerungsmöglichkeiten.

- **`json.Options`**: Eine Sammlung von Optionen zur Modifikation des Marshaling- und Unmarshaling-Verhaltens.
- **`json.JoinOptions(...)`**: Führt mehrere Optionen zu einer einzigen zusammen.
- **`WithMarshalers` / `WithUnmarshalers`**: Ein leistungsstarkes Feature, das es ermöglicht, Serialization-/Deserialization-Logik für spezifische Typen bereitzustellen, ohne die Interfaces `Marshaler`/`Unmarshaler` direkt implementieren zu müssen. Dies ist insbesondere bei der Verarbeitung von Typen aus externen Packages hilfreich.
- **Neue Optionen**: Zahlreiche Verhaltenssteuerungen, die in v1 nicht möglich waren, stehen nun zur Verfügung, darunter `RejectUnknownMembers`, `Deterministic(false)` und `FormatNilSliceAsNull`.

---

## Fazit

`encoding/json` v2 ist eine moderne Implementierung, die auf den Erfahrungen mit v1 aufbaut und **Korrektheit, Performance und Flexibilität** maßgeblich verbessert. Obgleich das Standardverhalten strenger geworden ist, unterstützt das ausgefeilte `Options`-System sämtliche Verhaltensweisen von v1 vollständig, sodass die Vorteile von v2 schrittweise unter Wahrung der Kompatibilität mit bestehendem Code eingeführt werden können.

- Für **neue Projekte** empfiehlt es sich, standardmäßig v2 zu verwenden.
- **Bestehende Projekte** können entweder weiterhin `jsonv1` unverändert nutzen oder im Rahmen einer Migration zu `jsonv2` mithilfe von `DefaultOptionsV1()` schrittweise das strengere Verhalten von v2 einführen.