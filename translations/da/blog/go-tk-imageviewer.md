---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementering af en listbox-baseret billedfremviser til flere filer med Go og Tcl/Tk 9.0
description: Implementerer en GUI-billedfremviser, som understøtter åbning af flere billedfiler, skift af valg og sletning af listepunkter ved at tilføje Tcl listbox-kommandobindinger og virtuelle event-handlere til modernc.org/tk9.0.
language: da
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

I det foregående indlæg blev der givet en kort introduktion til et CGo-Free Tcl/Tk-bibliotek.
I denne gennemgang vil eksemplet fra forrige gang blive anvendt til at udvikle en billedfremviser.

## Plan for billedfremviseren

1. Billedfremviseren fra forrige gang havde ingen funktion til sletning af billeder, hvilket medførte,
   at vinduets størrelse blev utilstrækkelig, efterhånden som flere billeder blev indlæst.
   Ubrugte labels bør fjernes.
2. Såfremt flere billeder skal listes i billedfremviseren, bør der oprettes en liste.
3. Det er hensigtsmæssigt at kunne indlæse flere billeder på én gang.
4. En funktion til at fjerne uønskede billeder fra listen bør ligeledes implementeres.
5. Der bør implementeres en funktion til at vælge og vise et specifikt billede blandt flere billeder.

## Modificeret Tcl/Tk 9.0-bibliotek

Det eksisterende bibliotek har en utilstrækkelig implementering af Listbox, hvilket gør det vanskeligt at vise en billedliste.
Download det modificerede bibliotek.
Hvis Git CLI ikke er installeret, kan det alternativt downloades som en tarball- eller zip-fil.

```bash
git clone https://github.com/gg582/tk9.0
```

Lad os først gennemgå nogle af de tilføjede funktioner.

Inden de nye funktioner undersøges, vil strukturen i de eksisterende funktioner blive kort belyst
gennem Destroy-funktionen på linje 1017 i tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Denne funktion er implementeret ved at videregive en handling i form af et Tcl-script til funktionen evalErr.
Dette indebærer, at man for at implementere en ønsket funktion blot behøver at videregive kommandoen i det tilsvarende Tcl-script-format.

Som eksempel vil en metode til at tilføje elementer til en listbox blive implementeret.
For at anvende Tcl-scripting undersøges først kommandoen insert blandt de tilgængelige kommandoer til listbox i den officielle manual.

[insert-kommandoen](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Ifølge beskrivelsen af insert-kommandoen indsætter insert de angivne elementer på et specifikt indeks.
For at implementere dette kan man således

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

udarbejde kode som ovenstående.

Da det overordnede implementeringsprincip nu er belyst, følger en gennemgang af de tilføjede funktioner til Listbox.

### Liste: Indsættelse/sletning

```go
package main
import . "modernc.org/tk9.0"

func main() {
    length := 3
    l := Listbox()
    l.AddItem(0, "item1 item2 item3")
    b1 := TButton(Txt("Delete Multiple Items, index (0-1)"), Command( func(){
        if length >= 2 {
            l.DeleteItems(0,1)
            length-=2
        }
    }))
    b2 := TButton(Txt("Delete One Item, index (0)"), Command( func () {
        if length > 0 {
            l.DeleteOne(0)
            length-=1
        }
    }))
    Pack(TExit(),l,b1,b2)
    App.Wait()
}

```

I ovenstående program indsætter AddItem forskellige elementer adskilt af mellemrum sekventielt fra indeks 0.
item1 til item3 tildeles dermed henholdsvis indeks 0, 1 og 2.
Kør eksemplet for at konstatere, hvordan sletning af elementer fungerer.

### Liste: Hentning af valgte elementer

Dernæst hentes og kontrolleres de valgte elementer fra Listbox.

```go
package main

import . "modernc.org/tk9.0"

func main() {
    l := Listbox()
    l.SelectMode("multiple")
    l.AddItem(0, "item1 item2 item3")
    btn := TButton(Txt("Print Selected"), Command( func() {
        sel := l.Selected()
        for _, i := range sel {
            println(l.GetOne(i))
        }
    }))

    Pack(TExit(), l, btn)
    App.Wait()
}
```

Selected-metoden henter indekserne på samtlige elementer, der aktuelt er valgt i Listbox.
GetOne-metoden henter værdien for det element, der svarer til det angivne indeks.
Dette fremgår af det resultat, der udskrives i konsollen.
Til orientering modtager den beslægtede metode Get et start- og slutindeks og henter værdierne for alle elementer inden for dette interval.

Dernæst ændres farverne på listboxen.

Betragt først nedenstående eksempel.

```go
package main

import . "modernc.org/tk9.0"

func main() {
    l := Listbox()
    l.Background("blue")
    l.Foreground("yellow")
    l.SelectBackground("black")
    l.SelectForeground("white")
    l.Height(20)
    l.Width(6)
    l.AddItem(0, "item1 item2 item3")
    l.ItemForeground(0,"red")
    l.ItemBackground(0,"green")
    l.ItemSelectBackground(0,"white")
    l.ItemSelectForeground(0,"black")
    l.Relief("ridged")
    Pack(TExit(),l)
    App.Wait()
}
```

![Resultat af farveanvendelse](/assets/images/go-tk-imageviewer/listbox_color.png)

Som angivet i ovenstående kode er højden blevet forøget.
Desuden fremgår det, at farverne er blevet anvendt korrekt.
Da der her er angivet en indstilling, som tildeler et specifikt element andre farver,
kan man se, at kun den første linje har fået en afvigende farvesætning.

Endvidere kan man, selvom forskellen er beskeden, anvende Relief-metoden til at ændre stilen på widget-rammen blandt flat, groove, raise, ridge, solid og sunken.

## Eksempel på billedfremviser

Med udgangspunkt i de gennemgåede widgets vil der nu blive konstrueret en billedfremviser.
Eksempelprogrammet ser ud som følger.

```go
package main

import (
    "fmt"
    "log"
    "os"
    "runtime"
    "strings"
    "path"

    . "modernc.org/tk9.0"
)

var pbuttons []*TButtonWidget
var extensions []FileType
var pbutton *TButtonWidget = nil
var listbox, listbox2 *ListboxWidget
var cur *LabelWidget = nil
var imagesLoaded []*LabelWidget
func PhotoName(fileName string) string {
        fileName = path.Base(fileName)
        return fileName[:len(fileName)-len(path.Ext(fileName))]
}

func handleFileOpen() {
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //Aktiverer flervalg og slår filteret til.
    s := make([]string,0,1000)
    for _, itm := range res {
        if itm != "" {
            tmp := strings.Split(itm," ")
            s = append(s,tmp...)
        }
    }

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
                        imagesLoaded = append(imagesLoaded,imageLabel)
            var deleteTestButton *TButtonWidget
            deleteTestButton = TButton(
                Txt("Unshow Image"),
            Command(func() {
                GridForget(imageLabel.Window)
                GridForget(deleteTestButton.Window)
            }))

            pbuttons = append(pbuttons,deleteTestButton)

                        listbox.AddItem(len(imagesLoaded)-1,PhotoName(photo))
                        listbox2.AddItem(len(imagesLoaded)-1,PhotoName(photo))
            picFile.Close()
        }
    }
}

func DeleteSelected () {
    s:=listbox.Selected()
    if len(s) == 0 {
        return
        }
    for _, i := range s {
        listbox.DeleteOne(i)
        listbox2.DeleteOne(i)
        if len(imagesLoaded)-1>i {
            continue
        }
        if cur == imagesLoaded[i] {
            pbutton = nil
            cur = nil
        }
        Destroy(imagesLoaded[i])
        Destroy(pbuttons[i])
                imagesLoaded = append(imagesLoaded[:i],imagesLoaded[i+1:]...)
        pbuttons = append(pbuttons[:i], pbuttons[i+1:]...)
    }
}

func SelectImage() {
        s:=listbox2.Selected()
        if len(s) == 0 {
                return
        }

    if len(imagesLoaded) -1 < s[0] {
        return
    }
    if imagesLoaded[s[0]] == nil {
        return
    }
    if cur != nil {
            GridForget(cur.Window)
    }
    if pbutton != nil {
        GridForget(pbutton.Window)
    }

        Grid(imagesLoaded[s[0]], Row(0), Column(2))
    Grid(pbuttons[s[0]], Row(0), Column(3))
    cur = imagesLoaded[s[0]]
    pbutton = pbuttons[s[0]]
}

func SelectIndex(index int) {

    if len(imagesLoaded) -1 <index {
        return
    }
    if imagesLoaded[index] == nil {
        return
    }
    if cur != nil {
            GridForget(cur.Window)
    }
    if pbutton != nil {
        GridForget(pbutton.Window)
    }

        Grid(imagesLoaded[index], Row(0), Column(2))
    Grid(pbuttons[index], Row(0), Column(3))
    cur = imagesLoaded[index]
    pbutton = pbuttons[index]
}

func main() {
    menubar := Menu()
    //DefaultTheme("awdark","themes/awthemes-10.4.0")
    //Hvis man ønsker at anvende et tema, angives temaets navn og sti.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //Tilføjer png og ico til filteret.
    fileMenu.AddCommand(Lbl("Open..."), Underline(0), Accelerator("Ctrl+O"), Command(func () {
        handleFileOpen()
        SelectIndex(len(imagesLoaded)-1)
    } ))
    Bind(App, "<Control-o>", Command(func() { fileMenu.Invoke(0) }))
    fileMenu.AddCommand(Lbl("Exit"), Underline(1), Accelerator("Ctrl+Q"), ExitHandler())
    Bind(App, "<Control-q>", Command(func() { fileMenu.Invoke(1) }))
    menubar.AddCascade(Lbl("File"), Underline(0), Mnu(fileMenu))
        imagesLoaded = make([]*LabelWidget, 0, 10000)
    pbuttons = make([]*TButtonWidget,0,10000)
    var scrollx, scroll, scroll2, scrollx2 *TScrollbarWidget
        listbox = Listbox(Yscrollcommand(func(e *Event) { e.ScrollSet(scroll)}) , Xscrollcommand( func(e *Event) { e.ScrollSet(scrollx)}))
        listbox2 = Listbox(Yscrollcommand(func(e *Event) { e.ScrollSet(scroll2)}), Xscrollcommand(func(e *Event) { e.ScrollSet(scrollx2)}))
        listbox.SelectMode("multiple")
        listbox2 = Listbox()
        listbox.Background("white")
        listbox.SelectBackground("blue")
        listbox.SelectForeground("yellow")
        listbox2.Background("grey")
        listbox2.SelectBackground("green")
    listbox2.SelectForeground("blue")
    listbox2.SelectBackground("brown")
        listbox.Height(5)
        listbox.Width(4)
        listbox2.Height(5)
        listbox2.Width(4)
        delBtn := Button(Txt("Delete"), Command(func () { DeleteSelected() }))
        selBtn := Button(Txt("Select"), Command(func () { SelectImage() }))
        scroll = TScrollbar(Command(func(e *Event) { e.Yview(listbox) }))
        scrollx = TScrollbar(Orient("horizontal"),Command(func(e *Event) { e.Xview(listbox) }))
    scroll2 = TScrollbar(Command(func(e *Event) { e.Yview(listbox2) }))
        scrollx2 = TScrollbar(Orient("horizontal"),Command(func(e *Event) { e.Xview(listbox2) }))
        Grid(listbox,Row(1),Column(0), Sticky("nes"))
        Grid(scroll,Row(1),Column(1), Sticky("nes"))
    Grid(scrollx,Row(2),Column(0),  Sticky("nes"))
        Grid(delBtn,Row(3),Column(0), Sticky("nes"))
        Grid(listbox2,Row(1),Column(2), Sticky("nes"))
        Grid(scroll2,Row(1),Column(3), Sticky("nes"))
    Grid(scrollx2,Row(2),Column(2), Sticky("nes"))
        Grid(selBtn,Row(3),Column(2), Sticky("nes"))
    App.WmTitle(fmt.Sprintf("%s on %s", App.WmTitle(""), runtime.GOOS))
    App.Configure(Mnu(menubar), Width("80c"), Height("60c")).Wait()
}

```

![Resultat af billedfremviser](/assets/images/go-tk-imageviewer/imageviewer.png)

I dette eksempel oprettes samtlige billed-widgets på forhånd ved indlæsning for at holde implementeringen enkel,
og der foretages ingen kontrol af duplikerede filer.
De tidligere nævnte begrænsninger kan udbedres,
og man kan ligeledes afprøve at ændre temaet ved hjælp af den udkommenterede DefaultTheme-metode.
Det anbefales at øve sig ved at udarbejde en ny version af programmet, hvor disse forhold er forbedret.

## Sammenfatning

I denne artikel er det blevet belyst, hvordan kommandokald i Go-sprogets Tcl/Tk-bibliotek fungerer,
og der er blevet implementeret en billedfremviser udvidet med listboxe.

1. Måden, hvorpå Tcl/Tk-biblioteket udfører kommandokald
2. Anvendelse af listboxe
3. Ændring af egenskaber for listbox-widgets
4. Udarbejdelse af en billedfremviser

Med udgangspunkt i denne fremgangsmåde opfordres læseren til også at forsøge sig med at modificere andre biblioteker og udarbejde færdige programmer med den tilføjede funktionalitet.