---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementacja GUI w Go przy użyciu Tcl/Tk (modernc.org/tk9.0) bez CGo: pakowanie widgetów i renderowanie obrazów'
description: Implementacja tworzenia okien, pakowania widgetów przycisków i paska menu oraz renderowania obrazów SVG/PNG/ICO w języku Go z wykorzystaniem wieloplatformowej biblioteki modernc.org/tk9.0 pozbawionej zależności od CGo.
language: pl
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Język Python posiada domyślnie wbudowaną bibliotekę GUI, taką jak Tkinter.
Niedawno opracowano [wieloplatformową bibliotekę Tk bez CGo](https://pkg.go.dev/modernc.org/tk9.0), która umożliwia korzystanie z Tcl/Tk również w języku Go. W niniejszym artykule przedstawiono jej podstawowe zastosowanie.

## Tworzenie przykładu Hello, Tk

Na początek rozważmy prosty przykład 'Hello, TK!'.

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

![Wynik wykonania hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Przeanalizujmy szczegółowo powyższy przykładowy kod oraz wynik jego wykonania.

Osoby mające doświadczenie z biblioteką Tk w języku Python z pewnością rozumieją strukturę, w której widgety są pakowane wewnątrz okna lub bezpośrednio jako jego elementy podrzędne. W zależności od rodzaju widgetu wewnątrz niego mogą znajdować się na przykład etykiety.

_Ipadx oraz Ipady stanowią skrót od Internal padding i regulują wewnętrzne marginesy widgetów. W niniejszym przykładzie dostosowywany jest margines wewnętrzny przycisku._

Biblioteka ta zawiera strukturę Window, a zmienna App zarządza oknem najwyższego poziomu. Jest ona predefiniowana wewnątrz biblioteki. W związku z tym funkcja tk.App.Destroy(), która kończy działanie funkcji tk.App.Wait(), odpowiada za zamknięcie okna najwyższego poziomu.

Następnie przyjrzyjmy się kilku przykładom znajdującym się w katalogu \_examples w repozytorium GitLab.

## Przetwarzanie plików SVG

Poniżej przedstawiono przykład wyświetlania pliku SVG w widgecie Label.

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

![Wynik wykonania go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Sposób przetwarzania plików SVG w tej bibliotece jest następujący:

1. Zawartość pliku SVG jest wczytywana jako łańcuch znaków (lub osadzana bezpośrednio, jak w powyższym przykładzie).
2. Zawartość ta jest przekazywana do funkcji Data i przekształcana w łańcuch znaków zawierający opcję (opcja -data).
3. Przekonwertowana wartość bajtowa trafia do funkcji NewPhoto, która zwraca wskaźnik do struktury Img reprezentującej obraz Tcl/Tk.
4. Podczas przejścia przez funkcję Image wskaźnik do struktury Img jest konwertowany na łańcuch znaków z dodaną opcją -Image.
5. Konwersja do łańcucha znaków zawierającego wartość RAW struktury jest wykonywana w celu utworzenia widgetu Label.

Pliki ICO oraz PNG są przetwarzane w analogiczny sposób.

## Przetwarzanie plików PNG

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

![Wynik wykonania go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Proces przetwarzania pliku PNG przebiega następująco:

1. Osadzony plik gopher.png jest konwertowany na typ łańcucha znaków zawierający opcję.
2. Za pośrednictwem funkcji NewPhoto następuje konwersja do typu \*Img.
3. Po przetworzeniu przez funkcję Image na łańcuch znaków RAW obraz zostaje utworzony jako widget Label.

Pliki ICO są przetwarzane w identyczny sposób, a jedyną różnicą względem formatu SVG jest sposób ich wewnętrznej obsługi w funkcji Data.

W tym miejscu przyjrzyjmy się dokładniej, czym jest "łańcuch znaków zawierający opcję":

```go
type rawOption string
```

Wspomniany wcześniej łańcuch znaków zawierający opcję jest w istocie jedynie sformatowanym łańcuchem znaków.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Metoda optionString jest metodą zdefiniowaną dla wskaźnika Window i zwraca łańcuch znaków.

Na zakończenie przeanalizujmy pokrótce wewnętrzną strukturę funkcji Data:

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

Z kodu wynika, że w przypadku plików ICO oraz PNG wymagany jest proces kodowania i dekodowania.
W pozostałych przypadkach, bez żadnych specjalnych transformacji, do łańcucha znaków przekształconego do postaci bajtowej dodawana jest jedynie opcja -data w celu oznaczenia wyniku działania funkcji Data.

### Wczytywanie obrazów za pomocą widgetu Menu

Dodanie widgetu menu do przećwiczonych wcześniej przykładów wczytywania plików PNG i ICO pozwala zbudować aplikację wyświetlającą wybrane obrazy.

Najpierw rozważmy prosty przykład widgetu menu.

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

![Wynik wykonania paska menu go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

W niniejszym przykładzie skonfigurowano pasek menu oraz samo menu, podkreślenie znaku, opcję Command, powiązanie skrótów klawiaturowych, a także początkowy rozmiar okna aplikacji.

Następnie zmodyfikujemy funkcję Command określoną za pomocą GetOpenFile, aby utworzyć program wczytujący i wyświetlający obrazy.

Plan implementacji programu przedstawia się następująco:

1. Ograniczenie możliwości otwierania wyłącznie do plików PNG i ICO
2. Obsługa pliku wybranego w oknie dialogowym wyboru pliku
3. Implementacja widgetu służącego do wyświetlania obrazu

Poniżej znajduje się kod odzwierciedlający ten plan:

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

![Wynik wykonania wczytywania obrazu go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Powyższy kod działa w następujący sposób:

1. Rozszerzenie pliku jest weryfikowane za pomocą funkcji porównywania łańcuchów znaków z pakietu strings
2. Przy użyciu pakietu os plik jest otwierany, odczytywany, a następnie zamykany
3. Wczytany obraz zostaje wyświetlony w widgecie Label

## Podsumowanie

W niniejszym artykule, wykorzystując bibliotekę Tcl/Tk dla języka Go, omówiono następujące zagadnienia:

1. Podstawowa struktura aplikacji GUI
2. Przetwarzanie różnych formatów obrazów, takich jak SVG, PNG i ICO
3. Pakowanie widgetów i zarządzanie układem (layout)
4. Struktura przetwarzania danych obrazu
5. Powiązania skrótów klawiaturowych i polecenia (Command) widgetów

Połączenie języka Go z biblioteką Tcl/Tk umożliwia tworzenie prostych, a zarazem praktycznych programów GUI. Na podstawie przedstawionych zagadnień można podjąć się opracowania bardziej złożonych aplikacji graficznych.