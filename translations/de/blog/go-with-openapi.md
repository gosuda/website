---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go und das OpenAPI-Ökosystem
description: Eine Einführung in Bibliotheken und Strategien für die OpenAPI-basierte API-Entwicklung in der Programmiersprache Go.
language: de
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Einleitung

Bei der Entwicklung eines Production-Backend-Servers in der Programmiersprache Go gehört folgende Fragestellung zu den ersten Herausforderungen, denen nahezu sämtliche Entwickler begegnen:

> Wie soll die API-Dokumentation umgesetzt werden...?

Bereits nach kurzer Recherche wird ersichtlich, dass die Erstellung einer der OpenAPI-Spezifikation entsprechenden Dokumentation vorteilhaft ist, woraufhin naturgemäß nach Bibliotheken gesucht wird, die eine Anbindung an OpenAPI ermöglichen. Doch selbst nach dieser Entscheidung stellt sich unmittelbar das nächste Problem:

> Es existieren zahlreiche Bibliotheken im Zusammenhang mit OpenAPI... welche sollte man verwenden...?

Dieses Dokument ist eine prägnante Einführung in verfügbare Bibliotheken, die sich an Go-Einsteiger richtet, die sich in ebendieser Situation befinden. Es wurde auf dem Stand von Ende 2024 verfasst; da sich das Ökosystem der Sprache fortwährend dynamisch wandelt, wird empfohlen, bei der Bezugnahme auf diese Darstellung stets auch die aktuellen Entwicklungen zu berücksichtigen.

### Strategien der Bibliotheken im Umgang mit OpenAPI

Wie Ihnen vermutlich bereits bekannt ist, handelt es sich bei OpenAPI um eine Spezifikation zur eindeutigen Definition und Dokumentation von REST APIs. Indem Endpoint, Request- und Response-Formate einer API im YAML- oder JSON-Format definiert werden, leistet sie nicht nur für Entwickler, sondern auch durch die Automatisierung der Codegenerierung im Frontend und Backend einen wesentlichen Beitrag zur Reduzierung unnötiger Redundanzen sowie geringfügiger menschlicher Fehler.

Um OpenAPI auf natürliche Weise in ein Projekt zu integrieren, verfolgen die Bibliotheken des Go-Ökosystems im Wesentlichen die folgenden drei Strategien.

#### 1. Zusammenführung von Go-Kommentaren zu einem OpenAPI-Spezifikationsdokument

Eine der Schwierigkeiten bei der Entwicklung von APIs gemäß OpenAPI besteht darin, dass die eigentliche Dokumentation und der diese Dokumentation implementierende Code in getrennten Dateien an völlig unterschiedlichen Stellen liegen, sodass es erstaunlich häufig vorkommt, dass der Code aktualisiert wird, ohne die Dokumentation anzupassen, oder dass die Dokumentation aktualisiert wird, ohne den Code entsprechend zu ändern.

Ein einfaches Beispiel hierfür:

1. In der Datei `./internal/server/user.go` wurde die Logik einer API geändert,
2. die eigentliche Dokumentation befindet sich jedoch in `./openapi3.yaml`, und die entsprechende Aktualisierung kann versehentlich vergessen werden.
3. Wenn dieser Mangel nicht bemerkt wird, ein Pull Request erstellt und den Kollegen zum Review vorgelegt wird,
4. ist für die Reviewer ebenfalls keine Änderung an `./openapi3.yaml` erkennbar, sodass der unerwünschte Fall eintreten kann,
   dass die API-Spezifikation unverändert bleibt, während die tatsächliche API-Implementierung bereits geändert wurde.

Durch die Abfassung der API-Dokumentation in Form von Go-Kommentaren lässt sich dieses Problem bis zu einem gewissen Grad beheben. Da Code und Dokumentation an einem Ort zusammengeführt sind, können die Kommentare zeitgleich mit der Änderung des Codes aktualisiert werden. Es existieren Werkzeuge, die auf Grundlage solcher Kommentare automatisch OpenAPI-Spezifikationsdokumente generieren.

Ein repräsentatives Projekt hierfür ist [Swag](https://github.com/swaggo/swag). Swag parst die Kommentare im Go-Code und erzeugt daraus ein Dokument im OpenAPI-2-Format. Die Anwendung ist unkompliziert: Über der Handler-Funktion werden Kommentare in dem von der jeweiligen Bibliothek vorgegebenen Format verfasst.

```go
// @Summary Benutzererstellung
// @Description Erstellt einen neuen Benutzer.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "유저 정보"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Werden die Kommentare auf diese Weise verfasst, parst die CLI namens Swag diese Kommentare und generiert daraus ein OpenAPI-2-Dokument. Üblicherweise erfolgt dieser Vorgang im Rahmen des CI-Prozesses; das generierte OpenAPI-Spezifikationsdokument wird anschließend im Git Repository, im finalen Build-Artefakt oder in einem separaten externen System zur Verwaltung von API-Dokumentationen bereitgestellt und bei der Zusammenarbeit mit anderen Projekten verwendet.

**Vorteile:**

- Da sich die Kommentare unmittelbar beim Code befinden, **sinkt die Wahrscheinlichkeit, dass der tatsächliche Code und die Dokumentation voneinander abweichen.**
- Ohne zusätzliche Werkzeuge oder komplexe Konfiguration ist eine **unkomplizierte und flexible Dokumentation** allein mithilfe von Kommentaren möglich.
- Da die Kommentare die eigentliche API-Logik nicht beeinflussen, eignet sich dieses Verfahren gut, um **vorläufige Funktionen hinzuzufügen, deren öffentliche Dokumentation unerwünscht wäre.**

**Nachteile:**

- Mit zunehmender Zeilenanzahl der Kommentare kann die **Lesbarkeit einer einzelnen Codedatei abnehmen.**
- Es kann **schwierig sein, sämtliche API-Spezifikationen in Form von Kommentaren auszudrücken.**
- Da die Dokumentation den Code nicht erzwingt, lässt sich **nicht garantieren, dass das OpenAPI-Dokument mit der tatsächlichen Logik übereinstimmt.**

## 2. Generierung von Go-Code aus einem OpenAPI-Spezifikationsdokument

Es besteht zudem die Möglichkeit, die Single source of Truth (SSOT) nicht im Go-Code, sondern auf Seiten der Dokumentation anzusiedeln. Dabei wird zunächst die OpenAPI-Spezifikation definiert und auf Grundlage des definierten Inhalts der Go-Code generiert. Da die API-Spezifikation unmittelbar den Code erzeugt, lässt sich in der Entwicklungskultur ein API-First-Design erzwingen; weil die Definition der API-Spezifikation den chronologischen Ausgangspunkt der Entwicklung bildet, bietet dieses Verfahren die Stärke, dass Fehlerfälle frühzeitig verhindert werden können, bei denen erst nach Abschluss der Entwicklung Lücken erkannt und neben der API-Spezifikation der gesamte Code geändert werden muss.

Repräsentative Projekte, die diesen Ansatz verfolgen, sind [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) und [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Die Anwendung gestaltet sich einfach:

1. Es wird ein YAML- oder JSON-Dokument gemäß der OpenAPI-Spezifikation verfasst,
2. die CLI wird ausgeführt,
3. der korrespondierende Go-Stub-Code wird generiert,
4. und abschließend muss lediglich die detaillierte Logik der einzelnen APIs implementiert werden, damit dieser Stub genutzt werden kann.

Nachfolgend ein Beispiel für den von oapi-codegen generierten Code:

```go
// StrictServerInterface repräsentiert sämtliche Server-Handler.
type StrictServerInterface interface {
	// ...
	// Gibt alle Haustiere zurück
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Über das obige Interface führt der von oapi-codegen generierte Code die Logik für das Parsing sowie die Validation von query parameters, header und body aus und ruft anschließend die entsprechende im Interface deklarierte method auf. Der Entwickler muss lediglich eine Implementierung dieses Interface bereitstellen, um die für die API-Implementierung erforderlichen Arbeiten abzuschließen.

**Vorteile:**

- Da **die Spezifikation zuerst erstellt wird und die Entwicklung darauf aufbaut**, ist es bei der Zusammenarbeit mehrerer Teams vorteilhaft, **Aufgaben parallel zu bearbeiten.**
- Da der Code für **repetitive Routinearbeiten automatisch generiert** wird, **steigt die Arbeitseffizienz**, während die **Eignung für das Debugging weiterhin gewahrt bleibt.**
- Es lässt sich leicht gewährleisten, dass **Dokumentation und Code stets übereinstimmen.**

**Nachteile:**

- Sofern keine Kenntnisse der OpenAPI-Spezifikation selbst vorhanden sind, besteht **anfangs eine gewisse Lernkurve.**
- Da die Struktur des Codes für das API-Handling automatisch vom Projekt generiert wird, kann die **Umsetzung im Falle eines Bedarfs an Customizing schwierig sein.**

> Anmerkung des Autors.
> Stand Oktober 2024 erzwingt der von OpenAPI Generator erzeugte Go-Code nicht nur die API-Logik, sondern die gesamte Projektstruktur, welche starr aufgebaut ist und daher Code hervorbringt, der sich für die Ergänzung vielfältiger in einer realen Production-Umgebung erforderlicher Funktionen nicht eignet. Wer diesen Ansatz wählt, dem wird ausdrücklich die Verwendung von oapi-codegen empfohlen. Der Autor verwendet oapi-codegen + echo + StrictServerInterface.

## 3. Generierung eines OpenAPI-Spezifikationsdokuments aus Go-Code

Wenn Dutzende oder Hunderte von Personen an demselben Server entwickeln, tritt zwangsläufig das Problem auf, dass die Einheitlichkeit zwischen den einzelnen APIs verloren gehen kann. Als anschauliches Beispiel entsteht bei der Deklaration der Spezifikation von über 100 API-Endpoints in einer einzigen OpenAPI-YAML-Datei ein unübersichtliches Dokument von mehr als 10.000 Zeilen, in dem beim Hinzufügen neuer API-Endpoints unweigerlich dieselben Modelle doppelt deklariert, einzelne Felder ausgelassen oder nicht konventionskonforme Path-Bezeichnungen eingeführt werden, sodass die allgemeine Einheitlichkeit der API zu zerfallen beginnt.

Zur Lösung dieses Problems ließe sich zwar ein eigener Owner zur Verwaltung der OpenAPI-YAML-Datei einsetzen oder ein Linter entwickeln, der Abweichungen automatisch im CI-Prozess erkennt; alternativ kann jedoch in Go eine Domain-specific language (DSL) definiert werden, um eine konsistente Einheitlichkeit sämtlicher APIs zu erzwingen.

Ein repräsentatives Projekt, das diese Technik anwendet, ist Kubernetes (eigenständig ohne separate Bibliothek umgesetzt); zudem kann man diesen Ansatz mithilfe von Projekten wie [go-restful](https://github.com/emicklei/go-restful) oder [goa](https://goa.design/) erproben. Nachfolgend ein Anwendungsbeispiel für `goa`:

```go
var _ = Service("user", func() {
    Method("create", func() {
        Payload(UserPayload)
        Result(User)
        HTTP(func() {
            POST("/users")
            Response(StatusOK)
        })
    })
})
```

Durch das Verfassen kompilierbaren Go-Codes in der obigen Form ergibt sich der Vorteil, dass Implementierung und Dokumentationsdefinition der API `POST /users` gleichzeitig abgeschlossen werden.

**Vorteile:**

- Da alles aus dem Code hervorgeht, ist es **leicht, eine projektweite API-Konsistenz aufrechtzuerhalten**.
- Durch die Nutzung des strengen Typsystems von Go lässt sich eine **präzisere und eindeutigere Spezifikation** erzielen, als es bei der Ausschöpfung sämtlicher Funktionen von OpenAPI 3 der Fall wäre.

**Nachteile:**

- Es muss **die vom jeweiligen Framework definierte DSL erlernt werden**, und die **Anwendung auf bestehenden Code kann sich schwierig gestalten.**
- Da die vom Framework vorgegebenen Regeln zwingend eingehalten werden müssen, können **Freiheitsgrad und Flexibilität eingeschränkt sein.**

**Abschließende Bemerkungen**

Jeder Ansatz weist Vor- und Nachteile auf, sodass es entscheidend ist, die geeignete Methode entsprechend den Anforderungen des Projekts und den Präferenzen des Teams auszuwählen. Am wichtigsten ist dabei stets nicht die Frage, welcher Ansatz grundsätzlich besser ist, sondern die fundierte Abwägung, welche Lösung für die eigene aktuelle Situation am geeignetsten ist, um eine hohe Entwicklungsproduktivität zu erzielen und einen **frühen Feierabend** sowie eine **zufriedenstellende Work-Life-Balance** genießen zu können.

Obwohl dieser Beitrag auf dem Stand von Oktober 2024 verfasst wurde, entwickeln sich Go und das OpenAPI-Ökosystem kontinuierlich weiter; daher empfiehlt es sich, unter Berücksichtigung der seit der Veröffentlichung verstrichenen Zeit den aktuellen Stand der einzelnen Bibliotheken und Projekte sowie deren veränderte Vor- und Nachteile laufend zu verfolgen.

Ich wünsche Ihnen viel Freude mit Go~ 😘
