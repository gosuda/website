---
id: 6e0bce9e22a4bf7d9672c59e67bcf5ec
author: Lemon Mint
title: Wie Sie Ihrem Go-Programm beibringen, wie Chrome zu kommunizieren
description: Wie chromenet es standardmäßigen Go HTTP Clients ermöglicht, ohne cgo oder einen C-Compiler über die tatsächliche Chromium Network Engine mit dem Web zu kommunizieren.
language: de
date: 2026-11-09T00:00:00Z
path: /chromenet
go_package: gosuda.org/chromenet
go_repourl: https://github.com/gosuda/chromenet.git
category: network
---

Wenn Sie jemals ins Ausland gereist sind und einen Kaffee mit einer lehrbuchmäßigen Formulierung bestellt haben, kennen Sie den Blick, den der Barista Ihnen zuwirft. Ihre Grammatik ist einwandfrei. Jedes Wort steht im Wörterbuch. Und dennoch weiß innerhalb einer halben Sekunde jeder im Café, dass Sie von außerhalb kommen.

Der standardmäßige HTTP Client von Go weist ein ähnliches Problem auf. Er stellt eine ausgezeichnete Standardlösung dar: zuverlässig, sauber und unmittelbar für anspruchsvolle Aufgaben einsatzbereit. Sobald Ihr Programm jedoch eine Verbindung zu einem Server herstellt, ist es unverkennbar als Go-Programm zu identifizieren. In den meisten Fällen ist dies unerheblich. Dennoch achten einige Websites, CDNs und Testumgebungen sehr genau darauf, wer an ihre Tür klopft, und sie verhalten sich je nachdem, mit welcher Art von Client sie zu kommunizieren glauben, ausgesprochen unterschiedlich.

Aus diesem Grund haben wir `gosuda.org/chromenet` entwickelt. Anstatt den Standard-Client von Go zu einer halbwegs überzeugenden Browser-Nachahmung zu veranlassen, ermöglicht es `chromenet` einem Go-Programm, mit dem Web über dieselbe Network Engine zu kommunizieren, die auch Google Chrome verwendet, nämlich den eigenen Netzwerkcode von Chromium. Unabhängig davon, ob Sie überprüfen möchten, wie Ihre eigenen Testumgebungen Browser-Datenverkehr behandeln, oder ob Sie mit einer Website hinter einem wählerischen CDN kommunizieren: Die Kommunikation über die Engine von Chrome beseitigt eine ganze Reihe von Mutmaßungen.

Sie müssen Ihre Anwendung dafür nicht umschreiben. In Ihrem Code fungiert die Bibliothek als Drop-in-Ersatz für `http.Transport`. Sie verwenden `http.Client` weiterhin auf die gewohnte Weise, während `chromenet` den Kommunikationsvorgang im Hintergrund abwickelt.

Um das aktuelle Release zu testen, installieren Sie es mittels `go get`:

```sh
go get gosuda.org/chromenet@v0.2.10157081033800
```

Anschließend übergeben Sie dessen Transport an Ihren Client:

```go
client := http.Client{
	Transport: chromenet.NewTransport(chromenet.Options{}),
}
```

Mit diesem Release wird das gesamte Spektrum modernen Web-Datenverkehrs über die Engine von Chrome geleitet. Es deckt nun reguläre Web-Anfragen, WebSocket sowie WebTransport ab. Frühere Versionen behandelten lediglich reguläre Anfragen ordnungsgemäß, während WebSocket und WebTransport lediglich als Platzhalter implementiert waren. Dies bedeutete, dass Ihre anfängliche Begrüßung an der Eingangstür wie Chrome klang, Ihre Tarnung jedoch auffliegen konnte, sobald Sie zu einer anderen Kommunikationsart wechselten. Dieses Release ersetzt jene Platzhalter durch die tatsächliche Implementierung.

Bedeutet die Verwendung von Chromiums eigenem Netzwerkcode nun, dass Ihr unkomplizierter Go-Build zu einem ausufernden C-Compiler-Problem wird? Erfreulicherweise nicht. Ihr Go-Code bleibt reines Go, gänzlich ohne cgo und ohne dass ein C-Compiler erforderlich wäre.

Anstatt Browser-Code unmittelbar in Ihr Binary zu integrieren, führt `chromenet` die Engine als kleines, separates Programm neben Ihrem Go-Programm aus. Betrachten Sie dies als die Beauftragung eines fließend sprechenden lokalen Dolmetschers, der Sie begleitet, anstatt zu versuchen, Ihre eigenen Stimmbänder umzubauen. Da die Engine in diesem separaten Programm läuft, kann ein Absturz innerhalb der Engine Ihren Dienst nicht zum Erliegen bringen.

![Wie chromenet funktioniert: Ihr Go-Programm wendet sich an ein kleines Begleitprogramm, das die Chromium Network Engine ausführt und mit dem Web kommuniziert](/assets/images/chromenet/chromenet-overview.png)

_Ihr Go-Programm bleibt reines Go, während ein kleines Begleitprogramm den Datenverkehr über die Chromium Network Engine abwickelt._

Zudem muss auf Ihrer Arbeitsstation oder Ihren Servern nichts zusätzlich installiert werden. Die Engine-Binaries für Linux, macOS und Windows, sowohl für Intel/AMD als auch für ARM, sind direkt im Go-Modul enthalten und werden vor ihrer Ausführung verifiziert.

Die Auslieferung von Binaries innerhalb eines Moduls wirft für jeden, der Wert auf Vertrauenswürdigkeit legt, verständlicherweise Fragen auf, auf die wir eine klare Antwort geben wollten. Die Binaries werden reproduzierbar aus einem spezifischen Chromium-Release (derzeit Chromium 157) erstellt, sodass jedermann sie neu erstellen und exakt dieselben Bytes erhalten kann; zudem wird jedes Release durch GitHub attestiert. Um ohne manuellen Aufwand mit der Browser-Welt Schritt zu halten, verfolgt ein geplanter Job den Stable Channel von Chromium und aktualisiert die Version automatisch, sobald ein neues Chrome-Release erscheint.

## Was ist mit uTLS?

Wenn Sie bereits zuvor versucht haben, einen Go-Client wie einen Browser erscheinen zu lassen, sind Sie vermutlich auf [uTLS](https://github.com/refraction-networking/utls) gestoßen. Es handelt sich um ein bemerkenswertes Werk: eine Go-Bibliothek, die es Ihnen ermöglicht, die allererste Nachricht einer gesicherten Verbindung so zu gestalten, dass sie Chrome, Firefox oder einem anderen gewünschten Browser ähnelt. Sie ist schlank, besteht aus reinem Go, und neben Ihrem Programm läuft kein zusätzlicher Prozess.

Die Einschränkung liegt darin, wie weit diese Nachahmung reicht. uTLS deckt lediglich den Handshake ab, also die ersten paar Worte der Konversation. Alles, was danach folgt, muss weiterhin selbst erstellt werden: Die HTTP/2-Schicht muss manuell angebunden und abgestimmt werden, HTTP/3 stellt ein separates Unterfangen dar, und WebSocket oder WebTransport erfordern noch mehr Integrationscode. Die Chrome-Voreinstellungen sind zudem lediglich Kopien, sodass jemand sie jedes Mal aktualisieren muss, wenn Chrome sein Verhalten ändert. Dies gleicht in gewisser Weise der Nachahmung des Akzents einer Person, während die übrige Körpersprache sie dennoch verrät.

`chromenet` verfolgt den entgegengesetzten Ansatz. Es imitiert Chrome nicht, sondern beauftragt die eigene Engine von Chrome mit der Kommunikation, sodass der Handshake, die Art und Weise der Wiederverwendung von Verbindungen, die Protocol Upgrades und die Transports allesamt aus einer einzigen Quelle stammen und sich gemeinsam weiterentwickeln, sobald Chromium sich verändert.

Der Kompromiss ist transparent. uTLS ist leichtgewichtiger und erlaubt es Ihnen, jede erdenkliche Begrüßung zu entwerfen, während `chromenet` ein 25 MB großes Hilfsprogramm mitbringt und Ihnen das tatsächliche Verhalten von Chrome anstelle eines benutzerdefinierten Verhaltens bietet. Wenn Sie eine minimale Dependency und die volle Kontrolle über den Handshake wünschen, bleibt uTLS weiterhin eine ausgezeichnete Wahl.

Jeder Entwurf birgt Kompromisse, und wir möchten hinsichtlich der hiesigen Einschränkungen offen sein. Die Paketierung einer echten Browser Network Engine ist nicht winzig: Jedes Engine-Binary ist etwa 25 MB groß. Unter macOS sind die Binaries nicht notarisiert. Und unter Linux erfordert Ihr System glibc 2.31 oder neuer. Wenn diese Rahmenbedingungen für Ihre Umgebung geeignet sind, erhalten Sie echtes Chrome-Networking durch den Austausch eines einzigen Transport-Feldes.

Das Projekt befindet sich unter [github.com/gosuda/chromenet](https://github.com/gosuda/chromenet). Falls Ihnen die Schwesterprojekte in der Open-Source-Familie von gosuda bekannt sind, namentlich `gosuda.org/hqq` und `gosuda.org/sqlite3`, wird Ihnen die zugrunde liegende Philosophie vertraut vorkommen: leistungsfähige, komplexe Komponenten aus der breiteren Softwarewelt aufzunehmen und sie in reinem Go vollkommen heimisch zu machen.

Wenn Sie also zu uTLS greifen, weil Ihr Go-Programm wie ein Browser kommunizieren soll, probieren Sie `chromenet` aus. Es kann eine gute Alternative zu uTLS darstellen, insbesondere dann, wenn Sie mehr als nur HTTPS-Anfragen benötigen: HTTP/2, HTTP/3, WebSocket und WebTransport werden allesamt über dieselbe Chrome-Engine geleitet, ganz ohne eigenen Integrationscode.
