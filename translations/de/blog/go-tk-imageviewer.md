---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementierung eines auf einer Multi-File-Listbox basierenden Bildbetrachters mit Go und Tcl/Tk 9.0
description: Durch das Hinzufügen von Tcl-listbox-Befehlsbindungen und virtuellen Event-Handlern zu modernc.org/tk9.0 wird ein GUI-Bildbetrachter implementiert, der das Öffnen mehrerer Bilddateien, das Wechseln der Auswahl sowie das Löschen von Listeneinträgen unterstützt.
language: de
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

Im vorherigen Beitrag wurde die CGo-Free-Bibliothek für Tcl/Tk kurz betrachtet.
In diesem Beitrag wird das vorangegangene Beispiel erweitert, um einen Bildbetrachter zu erstellen.

## Konzeption des Bildbetrachters

1. Die Bildanzeige aus dem vorherigen Beitrag verfügte über keine Funktion zum Löschen von Bildern, sodass mit zunehmender Anzahl geladener Bilder
   die Fenstergröße nicht mehr ausreichte.
   Nicht mehr verwendete Labels sollen entfernt werden.
2. Wenn mehrere Bilder in der Bildanzeige aufgelistet werden sollen, ist eine Liste zu erstellen.
3. Es ist zweckmäßig, mehrere Bilder gleichzeitig zu laden.
4. Es soll außerdem implementiert werden, dass nicht mehr benötigte Bilder aus der Liste entfernt werden können.
5. Es soll eine Funktion bereitgestellt werden, mit der ein bestimmtes Bild aus mehreren Bildern ausgewählt und angezeigt werden kann.

## Modifizierte Tcl/Tk-9.0-Bibliothek

In der bestehenden Bibliothek ist die Listbox-Implementierung unzureichend, sodass sich eine Bildliste nur schwer darstellen lässt.
Laden Sie die modifizierte Bibliothek herunter.
Falls die Git CLI nicht installiert ist, kann die Bibliothek auch als tarball- oder zip-Datei heruntergeladen werden.

```bash
git clone https://github.com/gg582/tk9.0
```

Zunächst werden einige der hinzugefügten Funktionen betrachtet.

Bevor die neuen Funktionen untersucht werden, soll anhand der Funktion Destroy in Zeile 1017 von tk.go
der grundlegende Aufbau bestehender Funktionen kurz nachvollzogen werden.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Diese Funktion ist so implementiert, dass sie eine Anweisung im Format eines Tcl-Skripts an die Funktion evalErr übergibt.
Dies bedeutet, dass zur Implementierung einer gewünschten Funktionalität lediglich der entsprechende Befehl im Format eines Tcl-Skripts übergeben werden muss.

Beispielhaft wird eine Methode zum Hinzufügen von Einträgen zu einer Listbox implementiert.
Dazu wird zunächst im offiziellen Handbuch für Tcl-Skripting der für listbox verfügbare Befehl insert betrachtet.

[insert-Befehl](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Auf der Beschreibungsseite des Befehls insert ist zu entnehmen, dass insert die aufgeführten Einträge an einem bestimmten Index einfügt.
Zur Implementierung dieses Verhaltens kann daher

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

als entsprechender Code verfasst werden.

Da das grundlegende Implementierungsprinzip nun bekannt ist, werden zunächst die zusätzlichen Funktionen für Listbox erläutert.

### Liste: Einfügen und Löschen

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

Im obigen Programm fügt AddItem durch Leerzeichen getrennte Einträge der Reihe nach ab Index 0 ein.
item1 bis item3 erhalten der Reihe nach die Indizes 0, 1 und 2.
Durch Ausführen des Beispiels lässt sich überprüfen, wie das Löschen von Einträgen funktioniert.

### Liste: Ausgewählte Einträge abrufen

Nun werden die in der Listbox ausgewählten Einträge abgerufen und überprüft.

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

Die Methode Selected gibt die Indizes aller derzeit in der Listbox ausgewählten Einträge zurück.
Die Methode GetOne ruft den Wert des dem jeweiligen Index entsprechenden Eintrags ab.
Dies lässt sich anhand der Ausgabe in der Konsole nachvollziehen.
Hinweis: Die ähnliche Methode Get nimmt einen Start- und einen Endindex entgegen und gibt alle Werte der Einträge innerhalb dieses Bereichs zurück.

Im nächsten Schritt wird die Farbe der Listbox geändert.

Betrachten wir zunächst das folgende Beispiel.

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

![Ergebnis der Farbanwendung](/assets/images/go-tk-imageviewer/listbox_color.png)

Wie im obigen Code festgelegt, wurde die Höhe vergrößert.
Zudem ist ersichtlich, dass die Farben korrekt angewendet wurden.
Da hier eine Option gesetzt wurde, um die Farbe eines einzelnen Eintrags abweichend festzulegen,
weist ausschließlich die erste Zeile eine andere Farbgebung auf.

Darüber hinaus lässt sich mit der Methode Relief, auch wenn die Unterschiede gering sind, der Rahmenstil des Widgets aus flat, groove, raise, ridge, solid und sunken
auswählen.

## Beispiel eines Bildbetrachters

Nun wird unter Verwendung des zuvor behandelten Widgets ein Bildbetrachter erstellt.
Das Beispielprogramm lautet wie folgt.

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) // Mehrfachauswahl aktivieren und Filter einschalten.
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
    // Wenn ein Theme verwendet werden soll, werden der Theme-Name und der Pfad angegeben.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    // png und ico in den Filter aufnehmen.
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

![Ausführungsergebnis des Bildbetrachters](/assets/images/go-tk-imageviewer/imageviewer.png)

In diesem Beispiel werden zur Vereinfachung der Implementierung sämtliche Bild-Widgets bereits beim Laden erstellt,
und es erfolgt keine Prüfung auf doppelte Dateien.
Die zuvor genannten Einschränkungen können behoben werden, und
mithilfe des auskommentierten Aufrufs der Methode DefaultTheme lässt sich auch das Theme ändern.
Es wird empfohlen, zur Übung ein neues Programm zu erstellen, in dem diese Punkte verbessert sind.

## Zusammenfassung

In diesem Beitrag wurde untersucht, wie Befehlsaufrufe in der Tcl/Tk-Bibliothek für Go funktionieren,
und ein um eine Listbox erweiterter Bildbetrachter erstellt.

1. Funktionsweise der Befehlsaufrufe in der Tcl/Tk-Bibliothek
2. Verwendung der Listbox
3. Ändern von Eigenschaften des Listbox-Widgets
4. Erstellung des Bildbetrachters

Auf ähnliche Weise können auch andere Bibliotheken angepasst und mithilfe der ergänzten Funktionen vollständige Programme entwickelt werden.
