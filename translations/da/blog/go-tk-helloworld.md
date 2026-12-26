---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'CGo-fri Go Tcl/Tk(modernc.org/tk9.0) GUI-implementering: widget-packing og billedrendering'
description: Implementering af vinduesoprettelse, button/menubar widget-packing og rendering af SVG/PNG/ICO-billeder i Go ved anvendelse af det CGo-uafhængige cross-platform bibliotek modernc.org/tk9.0.
language: da
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python har et indbygget GUI-bibliotek såsom Tkinter som standard.
For nylig er der blevet udviklet et [CGo-Free, Cross Platform Tk-bibliotek](https://pkg.go.dev/modernc.org/tk9.0), der gør det muligt at anvende Tcl/Tk i Go-programmeringssproget. I det følgende vil den grundlæggende anvendelse heraf blive gennemgået.

## Oprettelse af Hello, Tk

Lad os indlede med et enkelt eksempel på 'Hello, TK!'.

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

![Udførelsesresultat for hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Lad os nærmere undersøge ovenstående eksempelkode samt dens udførelsesresultat.

Såfremt man har erfaring med Tk i Python, vil man være bekendt med den struktur, hvor widgets pakkes i et vindue eller direkte under vinduet. Afhængigt af widget-typen inkluderes elementer såsom labels deri.

_Ipadx og Ipady er forkortelser for Internal padding, og de regulerer margen for de interne widgets. I dette eksempel justeres knappens margen._

Dette bibliotek indeholder en Window-struct, og variablen App administrerer topniveauvinduet. Dette er foruddefineret internt i biblioteket. Følgelig varetager funktionen tk.App.Destroy(), som afslutter tk.App.Wait(), lukningen af topniveauvinduet.

Nu vil nogle eksempler fra mappen \_examples på GitLab blive gennemgået.

## Behandling af SVG-filer

Det følgende er et eksempel på visning af en SVG-fil i en label-widget.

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

![Udførelsesresultat for go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Fremgangsmåden for behandling af SVG i dette bibliotek er som følger:

1. SVG-filens indhold indlæses som en string (eller inkluderes direkte som i ovenstående eksempel).
2. Dette indhold overføres til Data-funktionen og konverteres til en string indeholdende en option (-data option).
3. Den konverterede byte-værdi overføres til NewPhoto-funktionen, som returnerer en Img-struct-pointer, der repræsenterer et Tcl/Tk-billede.
4. Under gennemløbet af Image-funktionen konverteres Img-struct-pointeren til en string, hvortil en -Image option er tilføjet.
5. Årsagen til konverteringen til en string indeholdende structens RAW-værdi er hensynet til oprettelsen af Label-widgeten.

ICO- og PNG-filer behandles på tilsvarende vis.

## Behandling af PNG-filer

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

![Udførelsesresultat for go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Behandlingsforløbet for PNG-filer er som følger:

1. Den indlejrede gopher.png konverteres til en string-type indeholdende en option.
2. Via NewPhoto-funktionen konverteres den til typen \*Img.
3. Efter konvertering til en RAW-string gennem Image-funktionen oprettes den som en label-widget.

ICO-filer behandles på samme måde, og den eneste forskel fra SVG-formatet er den interne behandlingsmetode i Data-funktionen.

Lad os her undersøge den nærmere karakter af "en string indeholdende en option":

```go
type rawOption string
```

Den tidligere omtalte string indeholdende en option er blot en formateret string.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

optionString-metoden er en metode på en Window-pointer, der returnerer en string.

Afslutningsvis vil den interne struktur af Data-funktionen blive kort gennemgået:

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

Af koden fremgår det, at der for ICO- eller PNG-filer kræves en encoding/decoding-proces.
I øvrige tilfælde tilføjes blot -data optionen uden særlig konvertering til den string, der er konverteret til byte-typen, for at markere den som resultatet af Data-funktionen.

### Indlæsning af billeder med en menu-widget

Ved at tilføje en menu-widget til det tidligere indøvede eksempel på indlæsning af PNG og ICO kan der fremstilles en applikation, som viser de ønskede billeder.

Lad os først gennemgå et enkelt eksempel på en menu-widget.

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

![Udførelsesresultat for go-tk-menubar](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

I dette eksempel blev oprettelsen af en menu bar og en menu, fremhævning af bogstaver, Command-optionen, binding af genvejstaster samt den oprindelige størrelse på applikationsvinduet konfigureret.

Nu vil den Command-funktion, der er angivet som GetOpenFile, blive modificeret for at skabe et program, der indlæser og viser billeder.

Planen for udarbejdelsen af programmet er som følger:

1. Begrænsning således, at kun PNG- og ICO-filer kan åbnes
2. Behandling af den fil, der er valgt i fildialogen
3. Implementering af en widget til visning af billedet

Det følgende er koden, der afspejler denne plan:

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

![Udførelsesresultat for go-tk-billedindlæsning](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Ovenstående kode fungerer på følgende måde:

1. Filtypenavnet kontrolleres ved hjælp af strings-pakkens funktion til sammenligning af strings
2. Filen åbnes, indlæses og lukkes derefter ved anvendelse af os-pakken
3. Det indlæste billede vises som en label-widget

## Sammenfatning

I denne artikel blev følgende emner behandlet under anvendelse af Tcl/Tk-biblioteket i Go-sproget:

1. Grundlæggende struktur for GUI-applikationer
2. Behandling af forskellige billedformater såsom SVG, PNG og ICO
3. Widget-packing og layout-styring
4. Struktur til behandling af billeddata
5. Binding af genvejstaster og widget-commands

Ved at kombinere Go-sproget med Tcl/Tk er det muligt at udarbejde enkle, men praktiske GUI-programmer. På dette grundlag opfordres man til at påbegynde udviklingen af mere komplekse GUI-applikationer.