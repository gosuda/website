---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'CGo-fri Go Tcl/Tk-GUI-implementation (modernc.org/tk9.0): widgetpackning och bildrendering'
description: Implementerar fönsterskapande, placering av knapp- och menyradswidgetar samt rendering av SVG-, PNG- och ICO-bilder i Go med hjälp av det plattformsoberoende biblioteket modernc.org/tk9.0, som saknar beroenden till CGo.
language: sv
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python har ett GUI-bibliotek såsom Tkinter inbyggt som standard.
Nyligen har även [CGo-Free, Cross Platform Tk-biblioteket](https://pkg.go.dev/modernc.org/tk9.0) utvecklats, som gör det möjligt att använda Tcl/Tk i språket Go. I dag ska vi titta på de grundläggande användningssätten.

## Skapa Hello, Tk

Vi börjar med ett enkelt exempel med 'Hello, TK!'.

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

![hello-tk körningsresultat](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Låt oss närmare granska exemplets kod och körningsresultat.

Om du har erfarenhet av Tk i Python känner du igen strukturen där widgets packas inuti ett fönster eller direkt under fönstret. Beroende på widgetens typ inkluderas exempelvis etiketter i den.

_Ipadx och Ipady är förkortningar av Internal padding och styr de inre utfyllnaderna i underordnade widgets. I detta exempel justeras knappens utfyllnad._

Biblioteket innehåller en struktur vid namn Window, och variabeln App hanterar det översta fönstret. Den är fördefinierad inuti biblioteket. Därför fungerar funktionen tk.App.Destroy(), som avslutar tk.App.Wait(), till att stänga det översta fönstret.

Låt oss nu titta på några exempel i mappen _examples i GitLab.

## Hantera SVG-filer

Följande är ett exempel som visar en SVG-fil i en etikettwidget.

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

![go-tk-svg körningsresultat](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Så här hanterar detta bibliotek SVG:

1. Läs in innehållet i SVG-filen som en sträng (eller inkludera det direkt, som i exemplet ovan).
2. Skicka innehållet till funktionen Data för att omvandla det till en sträng med alternativ (-data-alternativet).
3. De omvandlade bytevärdena skickas till funktionen NewPhoto, som returnerar en pekare till strukturen Img som representerar en Tcl/Tk-bild.
4. När pekaren till strukturen Img passerar funktionen Image omvandlas den till en sträng med tillägget -Image-alternativet.
5. Anledningen till att den omvandlas till en sträng som innehåller det råa värdet av strukturen är att skapa en Label-widget.

ICO- och PNG-filer hanteras på ett liknande sätt.

## Hantera PNG-filer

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

![go-tk-png körningsresultat](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Processen för att hantera PNG-filer är följande:

1. Omvandla den inbäddade gopher.png till en strängtyp som innehåller alternativ.
2. Omvandla den till typen \*Img med hjälp av funktionen NewPhoto.
3. Efter att ha passerat funktionen Image omvandlas den till en RAW-sträng, varefter en Label-widget skapas.

ICO-filer hanteras på samma sätt, och den enda skillnaden mot SVG-formatet ligger i hur funktionen Data bearbetar dem internt.

Låt oss här undersöka vad "strängen som innehåller alternativ" egentligen är:

```go
type rawOption string
```

Den tidigare nämnda strängen som innehåller alternativ är helt enkelt en formaterad sträng.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Metoden optionString är en metod för pekaren till Window och returnerar en sträng.

Slutligen ska vi kort titta på den interna strukturen i funktionen Data:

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

Av koden framgår att ICO- och PNG-filer kräver kodning och avkodning.
I övriga fall läggs endast alternativet -data till den sträng som omvandlats till bytetyp, för att markera att resultatet är utdata från funktionen Data, utan någon särskild omvandling.

### Läsa in bilder med en menywidget

Genom att lägga till en menywidget till exemplen för inläsning av PNG- och ICO-filer kan man skapa ett program som visar önskade bilder.

Låt oss först titta på ett enkelt exempel med en menywidget.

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

![go-tk-menyrad körningsresultat](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

I detta exempel har vi prövat en menyrad och menyer, textmarkering, alternativet Command, bindning av kortkommandon samt inställning av programfönstrets initiala storlek.

Nu ska vi ändra funktionen Command som angetts för GetOpenFile, så att vi får ett program som läser in och visar bilder.

Planen för programmet är följande:

1. Tillåt endast öppning av PNG- och ICO-filer
2. Hantera filen som valts i fildialogrutan
3. Implementera en widget för visning av bilden

Följande är kod som återspeglar denna plan:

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

![go-tk-bilduppladdning körningsresultat](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Ovanstående kod fungerar på följande sätt:

1. Kontrollerar filändelsen med strängjämförelsefunktionerna i paketet strings
2. Öppnar, läser och stänger filen med hjälp av paketet os
3. Den inlästa bilden visas i en Label-widget

## Sammanfattning

I denna artikel har vi, med hjälp av Tcl/Tk-biblioteket för språket Go, behandlat följande områden:

1. Grundstrukturen för GUI-applikationer
2. Hantering av olika bildformat såsom SVG, PNG och ICO
3. Packning av widgets och layouthantering
4. Strukturen för bearbetning av bilddata
5. Bindning av kortkommandon och widgetkommandon

Genom att använda Go och Tcl/Tk tillsammans kan man skapa enkla men praktiska GUI-program. Utgå från detta och ta dig an utvecklingen av mer komplexa GUI-applikationer.
