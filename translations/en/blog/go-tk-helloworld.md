---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'CGo-Free Go Tcl/Tk (modernc.org/tk9.0) GUI Implementation: Widget Packing and Image Rendering'
description: Implement window creation, button and menu bar widget packing, and SVG/PNG/ICO image rendering in Go using the CGo-free, cross-platform library modernc.org/tk9.0.
language: en
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python includes a GUI library such as Tkinter built in by default.
Recently, a [CGo-Free, Cross Platform Tk library](https://pkg.go.dev/modernc.org/tk9.0) has been developed to enable the use of Tcl/Tk in the Go language as well. Today, we will examine its fundamental usage.

## Creating Hello, Tk

First, let us begin with a simple 'Hello, TK!' example.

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

![hello-tk execution result](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Let us examine the example code above and its execution result in detail.

Those who have experience using Tk in Python will understand the structure in which widgets are packed inside a window or directly beneath it. Depending on the type of widget, elements such as labels are contained within it.

_Ipadx and Ipady are abbreviations for Internal padding, which adjust the margins of internal widgets. In this example, the padding of the button is adjusted._

This library contains a Window struct, and a variable named App manages the top-level window. This is predefined inside the library. Therefore, the tk.App.Destroy() function, which terminates tk.App.Wait(), serves to close the top-level window.

Now, let us examine several examples located in the \_examples folder on GitLab.

## Handling SVG Files

The following is an example that displays an SVG file in a label widget.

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

![go-tk-svg execution result](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

The method for processing SVG in this library is as follows:

1. Read the contents of the SVG file as a string (or include it directly, as in the example above).
2. Pass these contents to the Data function to convert them into a string containing an option (the -data option).
3. The converted byte value is passed to the NewPhoto function, which returns an Img struct pointer representing a Tcl/Tk image.
4. Upon passing through the Image function, the Img struct pointer is converted into a string with the -Image option added.
5. The reason for converting it into a string containing the struct's RAW value is for the creation of the Label widget.

ICO and PNG files are processed in a similar manner.

## Handling PNG Files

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

![go-tk-png execution result](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

The PNG file processing procedure is as follows:

1. Convert the embedded gopher.png into a string type containing an option.
2. Convert it to the \*Img type through the NewPhoto function.
3. After being converted into a RAW string via the Image function, it is created as a label widget.

ICO files are processed in the same manner; the only difference from the SVG format is the internal processing method of the Data function.

Here, let us examine the true nature of the "string containing an option":

```go
type rawOption string
```

The previously mentioned string containing an option is simply a formatted string.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

The optionString method is a method on a Window pointer that returns a string.

Finally, let us briefly examine the internal structure of the Data function:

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

Looking at the code, ICO and PNG files require an encoding/decoding process.
In other cases, without any special conversion, only the -data option is appended to the string converted to a byte type to indicate that it is the output of the Data function.

### Loading Images with a Menu Widget

By adding a menu widget to the PNG and ICO loading example practiced earlier, one can create an application that displays the required images.

First, let us examine a simple menu widget example.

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

![go-tk-menu-bar execution result](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

In this example, we configured the menu bar and menu creation, character underlining, the Command option, shortcut key binding, and the initial size of the application window.

Now, let us modify the Command function assigned to GetOpenFile to create a program that loads and displays images.

The plan for writing the program is as follows:

1. Restrict opening to only PNG and ICO files
2. Process the file selected in the file dialog
3. Implement a widget for displaying the image

The following is the code reflecting this plan:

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

![go-tk-image-open execution result](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

The code above operates in the following manner:

1. It checks the file extension using the string comparison function from the strings package
2. It opens, reads, and then closes the file using the os package
3. The loaded image is displayed in a label widget

## Summary

In this article, we covered the following topics utilizing the Tcl/Tk library for the Go language:

1. Basic structure of a GUI application
2. Processing various image formats such as SVG, PNG, and ICO
3. Widget packing and layout management
4. Image data processing structure
5. Shortcut key binding and widget commands

Using the Go language together with Tcl/Tk enables the creation of simple yet practical GUI programs. Based on this, you are encouraged to take on the development of more complex GUI applications.