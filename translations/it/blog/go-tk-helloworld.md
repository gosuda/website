---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementazione di una GUI Tcl/Tk in Go senza CGo (modernc.org/tk9.0): packing dei widget e rendering delle immagini'
description: Implementazione in Go della creazione di finestre, del posizionamento dei widget pulsante e barra dei menu e della resa di immagini SVG/PNG/ICO, utilizzando la libreria multipiattaforma modernc.org/tk9.0, priva di dipendenze da CGo.
language: it
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python include di default librerie GUI come Tkinter.
Di recente è stata sviluppata anche per il linguaggio Go una libreria Tk CGo-Free e multipiattaforma [CGo-Free, Cross Platform Tk 라이브러리](https://pkg.go.dev/modernc.org/tk9.0) che permette di utilizzare Tcl/Tk. Oggi esamineremo il suo utilizzo di base.

## Creare un Hello, Tk

Iniziamo con un semplice esempio 'Hello, TK!'.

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

![hello-tk 실행 결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Esaminiamo in dettaglio il codice di esempio precedente e il suo risultato.

Chi ha esperienza con Tk in Python comprenderà la struttura in cui i widget vengono impacchettati all'interno di una finestra o direttamente nella finestra principale. A seconda del tipo di widget, etichette e altri elementi vi sono inclusi.

_Ipadx e Ipady sono l'abbreviazione di Internal padding e regolano lo spazio interno dei widget. In questo esempio viene regolato il margine del pulsante._

In questa libreria è presente la struttura Window, e la variabile App gestisce la finestra di primo livello. Essa è predefinita all'interno della libreria. Pertanto, la funzione tk.App.Destroy(), che termina tk.App.Wait(), svolge il ruolo di chiudere la finestra di primo livello.

Ora esaminiamo alcuni esempi presenti nella cartella \_examples di GitLab.

## Gestire file SVG

Di seguito è riportato un esempio che visualizza un file SVG in un widget Label.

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

![go-tk-svg 실행 결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Il modo in cui questa libreria gestisce gli SVG è il seguente:

1. Si legge il contenuto del file SVG come stringa (oppure lo si include direttamente, come nell'esempio sopra).
2. Questo contenuto viene passato alla funzione Data per essere convertito in una stringa contenente le opzioni (opzione -data).
3. I byte convertiti vengono passati alla funzione NewPhoto, che restituisce un puntatore alla struttura Img che rappresenta un'immagine Tcl/Tk.
4. Attraverso la funzione Image, il puntatore alla struttura Img viene convertito in una stringa a cui viene aggiunta l'opzione -Image.
5. La conversione in una stringa contenente il valore RAW della struttura serve alla creazione del widget Label.

I file ICO e PNG vengono gestiti in modo analogo.

## Gestire file PNG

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

![go-tk-png 실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Il processo di gestione dei file PNG è il seguente:

1. Il file gopher.png incorporato viene convertito in un tipo stringa contenente le opzioni.
2. Tramite la funzione NewPhoto viene convertito in un tipo *Img.
3. Dopo essere passato attraverso la funzione Image, viene convertito in una stringa RAW e poi creato come widget Label.

I file ICO vengono elaborati con lo stesso metodo, e l'unica differenza rispetto al formato SVG riguarda il modo in cui la funzione Data elabora il contenuto.

Esaminiamo ora la natura della "stringa contenente le opzioni":

```go
type rawOption string
```

La stringa contenente le opzioni menzionata in precedenza è semplicemente una stringa formattata.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Il metodo optionString è un metodo del puntatore Window e restituisce una stringa.

Infine, esaminiamo brevemente la struttura interna della funzione Data:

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

Dal codice si evince che per i file ICO e PNG sono necessari i processi di codifica e decodifica.
Negli altri casi, senza alcuna conversione particolare, si aggiunge soltanto l'opzione -data alla stringa convertita in byte, per indicare che si tratta del risultato della funzione Data.

### Caricare immagini con un widget di menu

Aggiungendo un widget di menu agli esempi di caricamento di PNG e ICO appena esercitati, si può creare un'applicazione che visualizza l'immagine desiderata.

Iniziamo con un semplice esempio di widget di menu.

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

![go-tk-메뉴바-실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

In questo esempio abbiamo sperimentato la barra dei menu e la creazione dei menu, l'evidenziazione dei caratteri, l'opzione Command, l'associazione delle scorciatoie da tastiera e l'impostazione della dimensione iniziale della finestra dell'applicazione.

Ora modificheremo la funzione Command assegnata a GetOpenFile per creare un programma che carica e visualizza un'immagine.

Il piano di sviluppo del programma è il seguente:

1. Limitare l'apertura ai soli file PNG e ICO
2. Elaborare il file selezionato nella finestra di dialogo del file
3. Implementare un widget per la visualizzazione dell'immagine

Di seguito il codice che riflette questo piano:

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

![go-tk-이미지-불러오기-실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Il codice sopra funziona nel modo seguente:

1. Si verifica l'estensione del file tramite le funzioni di confronto di stringhe del pacchetto strings
2. Si apre, legge e chiude il file utilizzando il pacchetto os
3. L'immagine letta viene visualizzata in un widget Label

## Riepilogo

In questo articolo abbiamo trattato, utilizzando la libreria Tcl/Tk per Go, i seguenti contenuti:

1. Struttura di base di un'applicazione GUI
2. Gestione di diversi formati di immagine come SVG, PNG e ICO
3. Impacchettamento dei widget e gestione del layout
4. Struttura di elaborazione dei dati delle immagini
5. Associazione di scorciatoie da tastiera e comandi dei widget

Utilizzando insieme Go e Tcl/Tk è possibile creare programmi GUI semplici ma pratici. Vi invitiamo a cimentarvi con applicazioni GUI più complesse partendo da queste basi.
