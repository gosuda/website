---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Go Tcl/Tk (modernc.org/tk9.0) GUI-Implementierung ohne CGo: Widget-Packing und Image-Rendering'
description: Mithilfe der plattformübergreifenden Bibliothek modernc.org/tk9.0 ohne CGo-Abhängigkeit werden in Go die Erstellung von Fenstern, das Packing von Button- und Menübar-Widgets sowie das Rendering von SVG-, PNG- und ICO-Bildern implementiert.
language: de
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

In Python ist eine GUI-Bibliothek wie Tkinter standardmäßig integriert.
Vor Kurzem wurde eine [CGo-Free, Cross Platform Tk-Bibliothek](https://pkg.go.dev/modernc.org/tk9.0) entwickelt, die die Verwendung von Tcl/Tk auch in der Programmiersprache Go ermöglicht. Im Folgenden wird deren grundlegende Verwendung untersucht.

## Erstellung von Hello, Tk

Zunächst beginnen wir mit einem einfachen Beispiel für „Hello, TK!“.

```go
package main

import tk "modernc.org/tk9.0"

func main() {
    tk.Pack(
        tk.TButton(
            tk.Txt("Hello, TK!"),
            tk.Command(func() {
                tk.Destroy(tk.App)
            })),
        tk.Ipadx(10), tk.Ipady(5), tk.Padx(15), tk.Pady(10),
    )
    tk.App.Wait()
}
```

![Ergebnis der Ausführung von hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Betrachten wir den obigen Beispielcode und das Ausführungsergebnis im Detail.

Wer bereits Erfahrung mit Tk in Python gesammelt hat, wird die Struktur verstehen, bei der Widgets innerhalb eines Fensters oder direkt unterhalb eines Fensters gepackt werden. Je nach Art des Widgets sind Elemente wie Labels darin enthalten.

_Ipadx und Ipady sind Abkürzungen für Internal padding und regeln den Innenabstand der internen Widgets. In diesem Beispiel wird der Innenabstand des Buttons angepasst._

In dieser Bibliothek existiert ein Window-Struct, und eine Variable namens App verwaltet das oberste Fenster. Diese ist innerhalb der Bibliothek vordefiniert. Folglich übernimmt die Funktion tk.App.Destroy(), welche tk.App.Wait() beendet, die Aufgabe, das oberste Fenster zu schließen.

Nun betrachten wir einige Beispiele aus dem Ordner \_examples auf GitLab.

## Verarbeitung von SVG-Dateien

Das folgende Beispiel zeigt die Darstellung einer SVG-Datei in einem Label-Widget.

```go
package main

import . "modernc.org/tk9.0"

// https://en.wikipedia.org/wiki/SVG
const svg = `<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<svg width="391" height="391" viewBox="-70.5 -70.5 391 391" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
<rect fill="#fff" stroke="#000" x="-70" y="-70" width="390" height="390"/>
<g opacity="0.8">
    <rect x="25" y="25" width="200" height="200" fill="lime" stroke-width="4" stroke="pink" />
    <circle cx="125" cy="125" r="75" fill="orange" />
    <polyline points="50,150 50,200 200,200 200,100" stroke="red" stroke-width="4" fill="none" />
    <line x1="50" y1="50" x2="200" y2="200" stroke="blue" stroke-width="4" />
</g>
</svg>`

func main() {
    Pack(Label(Image(NewPhoto(Data(svg)))),
        TExit(),
        Padx("1m"), Pady("2m"), Ipadx("1m"), Ipady("1m"))
    App.Center().Wait()
}
```

![Ergebnis der Ausführung von go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Die Verarbeitung von SVG in dieser Bibliothek erfolgt folgendermaßen:

1. Der Inhalt der SVG-Datei wird als String eingelesen (oder wie im obigen Beispiel direkt eingebettet).
2. Dieser Inhalt wird an die Funktion Data übergeben und in einen String mit Optionen umgewandelt (-data-Option).
3. Der umgewandelte Byte-Wert wird an die Funktion NewPhoto übergeben, die einen Pointer auf ein Img-Struct zurückgibt, welches ein Tcl/Tk-Bild repräsentiert.
4. Beim Durchlaufen der Funktion Image wird der Img-Struct-Pointer in einen String umgewandelt, dem die Option -Image hinzugefügt wurde.
5. Der Grund für die Umwandlung in einen String, der den RAW-Wert des Structs enthält, liegt in der Erstellung des Label-Widgets.

ICO- und PNG-Dateien werden auf ähnliche Weise verarbeitet.

## Verarbeitung von PNG-Dateien

```go
package main

import _ "embed"
import . "modernc.org/tk9.0"

//go:embed gopher.png
var gopher []byte

func main() {
    Pack(Label(Image(NewPhoto(Data(gopher)))),
        TExit(),
        Padx("1m"), Pady("2m"), Ipadx("1m"), Ipady("1m"))
    App.Center().Wait()
}
```

![Ergebnis der Ausführung von go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Der Verarbeitungsprozess von PNG-Dateien gestaltet sich wie folgt:

1. Die eingebettete Datei gopher.png wird in einen String-Typ mit Optionen umgewandelt.
2. Über die Funktion NewPhoto erfolgt die Umwandlung in den Typ \*Img.
3. Nach der Konvertierung in einen RAW-String über die Funktion Image wird ein Label-Widget erstellt.

ICO-Dateien werden auf dieselbe Weise verarbeitet; der einzige Unterschied zum SVG-Format besteht in der internen Verarbeitungsweise innerhalb der Funktion Data.

Hierbei betrachten wir die genaue Beschaffenheit des „Strings mit Optionen“:

```go
type rawOption string
```

Der zuvor erwähnte String mit Optionen ist lediglich ein formatierter String.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Die Methode optionString ist eine Methode auf einem Window-Pointer und gibt einen String zurück.

Abschließend werfen wir einen kurzen Blick auf die interne Struktur der Funktion Data:

```go
func Data(val any) Opt {
    switch x := val.(type) {
    case []byte:
        switch {
        case bytes.HasPrefix(x, pngSig):
            // ok
        case bytes.HasPrefix(x, icoSig):
            b := bytes.NewBuffer(x)
            img, err := ico.Decode(bytes.NewReader(x))
            if err != nil {
                fail(err)
                return rawOption("")
            }

            b.Reset()
            if err := png.Encode(b, img); err != nil {
                fail(err)
                return rawOption("")
            }

            val = b.Bytes()
        }
    }
    return rawOption(fmt.Sprintf(`-data %s`, optionString(val)))
}
```

Betrachtet man den Code, so ist bei ICO- oder PNG-Dateien ein Encoding-/Decoding-Prozess erforderlich.
In allen anderen Fällen wird dem in einen Byte-Typ umgewandelten String ohne spezielle Konvertierung lediglich die Option -data hinzugefügt, um ihn als Ergebnis der Funktion Data zu kennzeichnen.

### Bilder mit einem Menü-Widget laden

Wenn man den zuvor geübten Beispielen zum Laden von PNG- und ICO-Dateien ein Menü-Widget hinzufügt, lässt sich eine Anwendung erstellen, die die benötigten Bilder anzeigt.

Zunächst betrachten wir ein einfaches Beispiel eines Menü-Widgets.

```go
package main

import (
    "fmt"
    . "modernc.org/tk9.0"
    "runtime"
)

func main() {
    menubar := Menu()

    fileMenu := menubar.Menu()
    fileMenu.AddCommand(Lbl("New"), Underline(0), Accelerator("Ctrl+N"))
    fileMenu.AddCommand(Lbl("Open..."), Underline(0), Accelerator("Ctrl+O"), Command(func() { GetOpenFile() }))
    Bind(App, "<Control-o>", Command(func() { fileMenu.Invoke(1) }))
    fileMenu.AddCommand(Lbl("Save As..."), Underline(5))
    fileMenu.AddSeparator()
    fileMenu.AddCommand(Lbl("Exit"), Underline(1), Accelerator("Ctrl+Q"), ExitHandler())
    Bind(App, "<Control-q>", Command(func() { fileMenu.Invoke(4) }))
    menubar.AddCascade(Lbl("File"), Underline(0), Mnu(fileMenu))

    App.WmTitle(fmt.Sprintf("%s on %s", App.WmTitle(""), runtime.GOOS))
    App.Configure(Mnu(menubar), Width("8c"), Height("6c")).Wait()
}
```

![Ergebnis der Ausführung der Menüleiste in go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

In diesem Beispiel wurden die Erstellung einer Menüleiste und eines Menüs, die Zeichenhervorhebung, die Command-Option, das Binding von Tastenkombinationen sowie die anfängliche Größe des Anwendungsfensters konfiguriert.

Nun modifizieren wir die als Command festgelegte Funktion GetOpenFile, um ein Programm zu erstellen, das Bilder lädt und anzeigt.

Der Plan für die Erstellung des Programms lautet wie folgt:

1. Einschränkung, sodass nur PNG- und ICO-Dateien geöffnet werden können
2. Verarbeitung der im Dateidialog ausgewählten Datei
3. Implementierung eines Widgets zur Anzeige des Bildes

Nachfolgend ist der Code aufgeführt, der diesen Plan umsetzt:

```go
package main

import (
    "fmt"
    "log"
    "os"
    "runtime"
    "strings"

    . "modernc.org/tk9.0"
)

func handleFileOpen() {
    s := GetOpenFile()
    for _, photo := range s {
        formatCheck := strings.Split(photo, ".")
        format := formatCheck[len(formatCheck)-1]

        if (strings.Compare(format, "png") == 0) || (strings.Compare(format, "ico") == 0) {
            picFile, err := os.Open(photo)
            if err != nil {
                log.Println("Error while opening photo, error is: ", err)
            }

            pictureRawData := make([]byte, 10000*10000)
            picFile.Read(pictureRawData)

            imageLabel := Label(Image(NewPhoto(Data(pictureRawData))))
            Pack(imageLabel,
                TExit(),
                Padx("1m"), Pady("2m"), Ipadx("1m"), Ipady("1m"))
        }
        picFile.Close()
    }
}

func main() {
    menubar := Menu()

    fileMenu := menubar.Menu()
    fileMenu.AddCommand(Lbl("Open..."), Underline(0), Accelerator("Ctrl+O"), Command(handleFileOpen))
    Bind(App, "<Control-o>", Command(func() { fileMenu.Invoke(0) }))
    fileMenu.AddCommand(Lbl("Exit"), Underline(1), Accelerator("Ctrl+Q"), ExitHandler())
    Bind(App, "<Control-q>", Command(func() { fileMenu.Invoke(1) }))
    menubar.AddCascade(Lbl("File"), Underline(0), Mnu(fileMenu))

    App.WmTitle(fmt.Sprintf("%s on %s", App.WmTitle(""), runtime.GOOS))
    App.Configure(Mnu(menubar), Width("10c"), Height("10c")).Wait()
}
```

![Ergebnis der Ausführung des Bildladens in go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Der obige Code funktioniert auf folgende Weise:

1. Mit der String-Vergleichsfunktion des Packages strings wird die Dateiendung überprüft
2. Mithilfe des Packages os wird die Datei geöffnet, gelesen und anschließend geschlossen
3. Das eingelesene Bild wird in einem Label-Widget angezeigt

## Zusammenfassung

In diesem Beitrag wurden unter Verwendung der Tcl/Tk-Bibliothek für die Sprache Go die folgenden Inhalte behandelt:

1. Grundstruktur einer GUI-Anwendung
2. Verarbeitung verschiedener Bildformate wie SVG, PNG und ICO
3. Widget-Packing und Layout-Verwaltung
4. Struktur der Bilddatenverarbeitung
5. Binding von Tastenkombinationen und Widget-Commands

Durch die gemeinsame Verwendung der Sprache Go und Tcl/Tk lassen sich einfache und zugleich praxisorientierte GUI-Programme erstellen. Auf dieser Grundlage können Sie sich der Entwicklung komplexerer GUI-Anwendungen widmen.
