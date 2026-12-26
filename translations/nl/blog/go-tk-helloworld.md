---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementatie van een Tcl/Tk-GUI in Go zonder CGo (modernc.org/tk9.0): widgetpacking en beeldweergave'
description: Implementatie van venstercreatie, het plaatsen van knop- en menubalkwidgets, en het renderen van SVG-, PNG- en ICO-afbeeldingen in Go, met behulp van de cross-platform bibliotheek modernc.org/tk9.0, die geen CGo-afhankelijkheden heeft.
language: nl
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python bevat standaard een GUI-bibliotheek zoals Tkinter.
Onlangs is ook de [CGo-Free, Cross Platform Tk-bibliotheek](https://pkg.go.dev/modernc.org/tk9.0) ontwikkeld, waarmee Tcl/Tk in de Go-taal kan worden gebruikt. Vandaag bekijken we het basisgebruik ervan.

## Hello, Tk maken

Laten we beginnen met een eenvoudig 'Hello, TK!'-voorbeeld.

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

![hello-tk uitvoerresultaat](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Laten we de bovenstaande voorbeeldcode en het uitvoerresultaat nader bekijken.

Wie ervaring heeft met Tk in Python, zal de structuur herkennen waarin widgets in een venster worden geplaatst of rechtstreeks in een venster worden ingepakt. Afhankelijk van het type widget worden labels en dergelijke daarin opgenomen.

_Ipadx en Ipady zijn afkortingen van Internal padding en regelen de binnenruimte van interne widgets. In dit voorbeeld wordt de binnenruimte van de knop aangepast._

Deze bibliotheek bevat een Window-structuur, en de variabele App beheert het hoogste venster. Deze is al vooraf gedefinieerd binnen de bibliotheek. Daarom sluit de functie tk.App.Destroy(), die tk.App.Wait() beëindigt, het hoogste venster.

Laten we nu enkele voorbeelden bekijken in de map \_examples op GitLab.

## SVG-bestanden verwerken

Hieronder volgt een voorbeeld waarin een SVG-bestand in een Label-widget wordt weergegeven.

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

![go-tk-svg uitvoerresultaat](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Zo verwerkt deze bibliotheek SVG's:

1. Lees de inhoud van het SVG-bestand in als een string (of neem deze direct op, zoals in het bovenstaande voorbeeld).
2. Geef deze inhoud door aan de functie Data, die deze omzet naar een string met opties (-data-optie).
3. De omgezette bytewaarden worden doorgegeven aan de functie NewPhoto, die een pointer naar de Img-structuur retourneert die een Tcl/Tk-afbeelding voorstelt.
4. Bij doorgave via de functie Image wordt de Img-structuurpointer omgezet naar een string met de toegevoegde -Image-optie.
5. De omzetting naar een string met de RAW-waarde van de structuur gebeurt om de Label-widget te kunnen aanmaken.

ICO- en PNG-bestanden worden op vergelijkbare wijze verwerkt.

## PNG-bestanden verwerken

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

![go-tk-png uitvoerresultaat](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Het verwerkingsproces van PNG-bestanden verloopt als volgt:

1. Zet het ingesloten gopher.png om naar een string-type met opties.
2. Zet dit via de functie NewPhoto om naar het type *Img.
3. Na de functie Image wordt het omgezet naar een RAW-string, waarna het als Label-widget wordt aangemaakt.

ICO-bestanden worden op dezelfde manier verwerkt; het enige verschil met het SVG-formaat zit in de interne verwerking van de functie Data.

Laten we hier de aard van de "string met opties" bekijken:

```go
type rawOption string
```

De eerder genoemde string met opties is eenvoudigweg een geformatteerde string.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

De methode optionString is een methode van de Window-pointer en retourneert een string.

Tot slot bekijken we kort de interne structuur van de functie Data:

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

Uit de code blijkt dat bij ICO- en PNG-bestanden een codeer- en decodeerproces nodig is.
In andere gevallen wordt er geen speciale conversie uitgevoerd; er wordt alleen de -data-optie toegevoegd aan de naar bytes omgezette string, om aan te geven dat het resultaat van de functie Data is.

### Afbeeldingen laden met een menuwidget

Door het menuwidget toe te voegen aan het eerder geoefende voorbeeld voor het laden van PNG- en ICO-bestanden, kunt u een applicatie maken die de gewenste afbeelding weergeeft.

Laten we eerst een eenvoudig voorbeeld van een menuwidget bekijken.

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

![go-tk-menubalk uitvoerresultaat](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

In dit voorbeeld hebben we een menubalk en menu's gemaakt, tekst gemarkeerd, de Command-optie gebruikt, een sneltoets gekoppeld en de initiële grootte van het applicatievenster ingesteld.

Nu gaan we de Command-functie die aan GetOpenFile is gekoppeld aanpassen, zodat er een programma ontstaat dat afbeeldingen laadt en weergeeft.

Het plan voor het programma is als volgt:

1. Beperk het openen tot alleen PNG- en ICO-bestanden
2. Verwerk het bestand dat in het bestandsdialoogvenster is geselecteerd
3. Implementeer een widget voor het weergeven van de afbeelding

Hieronder volgt de code die dit plan weerspiegelt:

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

![go-tk-afbeelding-openen uitvoerresultaat](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

De bovenstaande code werkt als volgt:

1. Controleer de bestandsextensie met de stringvergelijkingsfunctie van het pakket strings
2. Open, lees en sluit het bestand met het pakket os
3. De ingelezen afbeelding wordt weergegeven in een Label-widget

## Samenvatting

In dit artikel hebben we de Tcl/Tk-bibliotheek van de Go-taal gebruikt om de volgende onderwerpen te behandelen:

1. De basisstructuur van een GUI-applicatie
2. Verwerking van verschillende afbeeldingsformaten zoals SVG, PNG en ICO
3. Het inpakken van widgets en het beheren van de lay-out
4. De structuur voor het verwerken van afbeeldingsdata
5. Sneltoetsbinding en widgetcommando's

Door Go en Tcl/Tk samen te gebruiken, kunt u eenvoudige maar praktische GUI-programma's maken. Op basis hiervan kunt u zich wagen aan de ontwikkeling van complexere GUI-applicaties.
