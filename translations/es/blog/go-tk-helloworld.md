---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementación de una GUI en Go Tcl/Tk sin CGo (modernc.org/tk9.0): empaquetado de widgets y renderizado de imágenes'
description: Implementación de creación de ventanas, empaquetado de widgets de botones y barra de menú, y renderizado de imágenes SVG/PNG/ICO en Go mediante la biblioteca multiplataforma sin dependencias de CGo modernc.org/tk9.0.
language: es
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python incluye de manera predeterminada bibliotecas GUI como Tkinter.
Recientemente, se ha desarrollado una [biblioteca Tk multiplataforma y libre de CGo (CGo-Free, Cross Platform)](https://pkg.go.dev/modernc.org/tk9.0) con el fin de posibilitar el uso de Tcl/Tk también en el lenguaje Go. En esta ocasión, examinaremos su utilización básica.

## Creación de Hello, Tk

En primer lugar, comenzaremos con un sencillo ejemplo de 'Hello, TK!'.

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

![Resultado de ejecución de hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Examinemos en detalle el código de ejemplo anterior y su resultado de ejecución.

Quienes posean experiencia previa en el uso de Tk en Python comprenderán la estructura mediante la cual los widgets se empaquetan dentro de una ventana o directamente debajo de esta. Dependiendo del tipo de widget, se incluyen en su interior elementos tales como etiquetas (Label).

_Ipadx e Ipady son abreviaturas de Internal padding, y regulan el margen interno de los widgets interiores. En este ejemplo, se ajusta el margen interno del botón._

Esta biblioteca dispone de una estructura Window, y una variable denominada App gestiona la ventana de nivel superior. Esta se encuentra predefinida en el interior de la biblioteca. Por consiguiente, la función tk.App.Destroy(), la cual finaliza tk.App.Wait(), cumple la función de cerrar la ventana de nivel superior.

A continuación, analizaremos algunos ejemplos ubicados en la carpeta \_examples de GitLab.

## Procesamiento de archivos SVG

El siguiente es un ejemplo que muestra un archivo SVG en un widget Label.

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

![Resultado de ejecución de go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

El método mediante el cual esta biblioteca procesa archivos SVG es el siguiente:

1. Se lee el contenido del archivo SVG como una cadena de texto (o se incluye directamente como en el ejemplo anterior).
2. Dicho contenido se pasa a la función Data para convertirlo en una cadena de texto que incluye opciones (opción -data).
3. El valor en bytes convertido se pasa a la función NewPhoto, la cual devuelve un puntero a la estructura Img que representa una imagen de Tcl/Tk.
4. Al pasar por la función Image, el puntero a la estructura Img se convierte en una cadena de texto con la opción -Image agregada.
5. La razón por la cual se convierte en una cadena de texto que contiene el valor RAW de la estructura es la creación del widget Label.

Los archivos ICO y PNG se procesan de manera análoga.

## Procesamiento de archivos PNG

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

![Resultado de ejecución de go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

El proceso de tratamiento de archivos PNG es el siguiente:

1. El archivo incrustado gopher.png se convierte en un tipo de cadena de texto que incluye opciones.
2. Mediante la función NewPhoto, se convierte al tipo \*Img.
3. Tras pasar por la función Image y convertirse en una cadena de texto RAW, se genera como un widget Label.

Los archivos ICO se procesan exactamente de la misma manera, y la única diferencia respecto al formato SVG reside en el mecanismo de procesamiento interno de la función Data.

Examinemos ahora la naturaleza exacta de lo que hemos denominado "cadena de texto que incluye opciones":

```go
type rawOption string
```

La cadena de texto con opciones mencionada anteriormente no es más que una simple cadena formateada.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

El método optionString corresponde a un puntero de Window y devuelve una cadena de texto.

Por último, observemos brevemente la estructura interna de la función Data:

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

Al observar el código, en el caso de los archivos ICO o PNG se requiere un proceso de codificación y decodificación.
En los demás casos, sin realizar ninguna transformación especial, únicamente se añade la opción -data a la cadena convertida al tipo byte para indicar que constituye el resultado de la función Data.

### Carga de imágenes mediante un widget de menú

Al agregar un widget de menú a los ejemplos de carga de PNG e ICO practicados anteriormente, es posible construir una aplicación que muestre las imágenes requeridas.

En primer lugar, examinemos un ejemplo sencillo de widget de menú.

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

![Resultado de ejecución de la barra de menú de go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

En este ejemplo, hemos configurado la creación de una barra de menú y un menú, el resaltado de caracteres, la opción Command, el enlace de atajos de teclado (shortcut binding) y el tamaño inicial de la ventana de la aplicación.

A continuación, modificaremos la función Command designada como GetOpenFile con el propósito de crear un programa que cargue y muestre imágenes.

El plan de implementación del programa es el siguiente:

1. Restringir la apertura únicamente a archivos PNG e ICO
2. Procesar el archivo seleccionado en el cuadro de diálogo de archivos
3. Implementar el widget destinado a la visualización de la imagen

El siguiente código refleja dicho plan:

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

![Resultado de ejecución de la carga de imágenes en go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

El código anterior funciona de la siguiente manera:

1. Verifica la extensión del archivo mediante la función de comparación de cadenas del paquete strings
2. Abre, lee y posteriormente cierra el archivo utilizando el paquete os
3. La imagen leída se visualiza mediante un widget Label

## Conclusión

En el presente artículo, hemos abordado los siguientes temas utilizando la biblioteca Tcl/Tk para el lenguaje Go:

1. Estructura básica de una aplicación GUI
2. Procesamiento de diversos formatos de imagen tales como SVG, PNG e ICO
3. Empaquetado de widgets y gestión del diseño (layout)
4. Estructura de procesamiento de datos de imagen
5. Enlace de atajos de teclado y comandos de widgets

El uso conjunto del lenguaje Go y Tcl/Tk permite desarrollar programas GUI sencillos y, a la vez, prácticos. Sobre esta base, les invitamos a emprender el desarrollo de aplicaciones GUI de mayor complejidad.