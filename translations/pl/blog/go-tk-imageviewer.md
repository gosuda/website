---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementacja przeglądarki obrazów opartej na wieloplikowym Listbox w języku Go i Tcl/Tk 9.0
description: Rozszerzenie pakietu modernc.org/tk9.0 o powiązania poleceń listbox z Tcl oraz obsługę zdarzeń wirtualnych w celu utworzenia przeglądarki obrazów GUI umożliwiającej otwieranie wielu plików graficznych, przełączanie wyboru oraz usuwanie elementów z listy.
language: pl
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

W poprzednim wpisie dokonano zwięzłego omówienia biblioteki Tcl/Tk typu CGo-Free.
W niniejszym opracowaniu przedstawiona zostanie konstrukcja przeglądarki obrazów opartej na rozwinięciu wcześniejszego przykładu.

## Plan przeglądarki obrazów

1. Poprzedni program do wyświetlania obrazów nie posiadał funkcji ich usuwania, przez co wraz z wczytywaniem kolejnych plików
   brakowało miejsca w oknie.
   Należy zatem usuwać nieużywane etykiety.
2. Jeżeli aplikacja ma umożliwiać zestawienie wielu obrazów, należy utworzyć listę.
3. Pożądane jest jednoczesne wczytywanie wielu plików graficznych.
4. Należy również zaimplementować usuwanie z listy obrazów, które nie będą już przeglądane.
5. Konieczne jest zapewnienie funkcji wyboru i wyświetlania konkretnego obrazu spośród wielu załadowanych.

## Zmodyfikowana biblioteka Tcl/Tk 9.0

Oryginalna biblioteka posiada niewystarczającą implementację widżetu Listbox, co utrudnia prezentację listy obrazów.
Należy pobrać zmodyfikowaną wersję biblioteki.
W przypadku braku zainstalowanego narzędzia Git CLI możliwe jest pobranie repozytorium w postaci archiwum tarball lub pliku zip.

```bash
git clone https://github.com/gg582/tk9.0
```

W pierwszej kolejności należy zapoznać się z wybranymi dodanymi funkcjami.

Zanim jednak omówione zostaną nowe funkcje, warto zwięźle przeanalizować strukturę istniejących funkcji
na przykładzie funkcji Destroy znajdującej się w wierszu 1017 pliku tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Funkcja ta jest zaimplementowana poprzez przekazanie polecenia w formacie skryptu Tcl do funkcji evalErr.
Oznacza to, że w celu implementacji pożądanej funkcjonalności wystarczy przekazać odpowiednie polecenie zapisane jako skrypt Tcl.

Jako przykład zaimplementowana zostanie metoda dodająca elementy do Listbox.
Na początku, na potrzeby skryptowania w Tcl, należy zapoznać się w oficjalnym podręczniku z poleceniem insert dostępnym dla listbox.

[Polecenie insert](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Zgodnie z dokumentacją polecenia insert wstawia ono wymienione elementy pod określonym indeksem.
Aby zrealizować tę funkcjonalność,

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

można napisać powyższy kod.

Po zrozumieniu ogólnej zasady implementacji zostaną przedstawione dodatkowe funkcje przeznaczone dla Listbox.

### Lista: wstawianie/usuwanie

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

W powyższym programie metoda AddItem wstawia kolejno od indeksu 0 odrębne elementy rozdzielone spacją.
Elementy item1-item3 otrzymują kolejno indeksy 0, 1 oraz 2.
Działanie usuwania elementów można zaobserwować poprzez uruchomienie niniejszego przykładu.

### Lista: pobieranie zaznaczonych elementów

Następnie pobrane i sprawdzone zostaną elementy zaznaczone w Listbox.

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

Metoda Selected zwraca indeksy wszystkich elementów aktualnie zaznaczonych w Listbox.
Metoda GetOne zwraca wartość elementu odpowiadającego podanemu indeksowi.
Efekt działania można zweryfikować na podstawie wyniku wypisywanego w konsoli.
Dodatkowo zbliżona metoda Get przyjmuje indeks początkowy oraz końcowy i zwraca wartości wszystkich elementów z zadanego zakresu.

W kolejnym kroku zmieniona zostanie kolorystyka Listbox.

Należy przeanalizować poniższy przykład.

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

![Rezultat zastosowania kolorów](/assets/images/go-tk-imageviewer/listbox_color.png)

Zgodnie z powyższym kodem wysokość widżetu uległa zwiększeniu.
Ponadto widoczne jest poprawne zastosowanie zdefiniowanych kolorów.
Ze względu na określenie opcji nadających odrębną kolorystykę konkretnemu elementowi
jedynie pierwszy wiersz posiada inne barwy.

Dodatkowo, choć różnica nie jest znaczna, za pomocą metody Relief można zmienić styl obramowania widżetu, wybierając spośród wartości flat, groove, raise, ridge, solid oraz sunken.

## Przykład przeglądarki obrazów

W następnej kolejności zostanie utworzona przeglądarka obrazów z wykorzystaniem wcześniej omówionych widżetów.
Przykładowy program przedstawia się następująco.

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //Włącza wielokrotny wybór oraz filtr.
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
    //W przypadku chęci użycia motywu należy wskazać jego nazwę oraz ścieżkę.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //Dodaje rozszerzenia png oraz ico do filtra.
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

![Rezultat uruchomienia przeglądarki obrazów](/assets/images/go-tk-imageviewer/imageviewer.png)

W niniejszym przykładzie, w celu uproszczenia implementacji, wszystkie widżety obrazów są tworzone z góry podczas wczytywania
oraz nie przeprowadza się weryfikacji duplikatów plików.
Możliwe jest usunięcie wskazanych ograniczeń,
a także zmiana motywu graficznego za pomocą zakomentowanej metody DefaultTheme.
Zaleca się samodzielne przećwiczenie zagadnienia poprzez stworzenie ulepszonej wersji programu.

## Podsumowanie

W niniejszym artykule omówiono sposób działania wywołań poleceń w bibliotece Tcl/Tk dla języka Go
oraz przedstawiono implementację przeglądarki obrazów wzbogaconej o Listbox.

1. Sposób wywoływania poleceń w bibliotece Tcl/Tk
2. Sposób użycia Listbox
3. Modyfikacja właściwości widżetu Listbox
4. Implementacja przeglądarki obrazów

Zachęca się do podjęcia próby modyfikacji innych bibliotek w analogiczny sposób oraz tworzenia kompletnych programów wykorzystujących dodane funkcje.