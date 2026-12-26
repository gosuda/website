---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementación de un visor de imágenes basado en un Listbox de múltiples archivos con Go y Tcl/Tk 9.0
description: Se agregan enlaces de comandos listbox de Tcl y controladores de eventos virtuales a modernc.org/tk9.0 para implementar un visor de imágenes GUI capaz de abrir múltiples archivos de imagen, alternar la selección y eliminar elementos de la lista.
language: es
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

En la publicación anterior se examinó brevemente la biblioteca Tcl/Tk CGo-Free.
En esta ocasión, se aplicará el ejemplo previo para construir un visor de imágenes.

## Plan del visor de imágenes

1. El visualizador de imágenes de la sesión anterior carecía de una función para eliminar imágenes, por lo que a medida que se cargaban varias imágenes,
   el tamaño de la ventana resultaba insuficiente.
   Se procederá a eliminar las etiquetas que no estén en uso.
2. Si el visualizador de imágenes va a enumerar varias imágenes, se debe crear una lista.
3. Resulta conveniente cargar múltiples imágenes a la vez.
4. También se implementará la funcionalidad para retirar de la lista aquellas imágenes que no se deseen visualizar.
5. Se creará una función para seleccionar y visualizar una imagen específica entre múltiples imágenes.

## Biblioteca Tcl/Tk 9.0 modificada

La biblioteca original presenta una implementación deficiente de Listbox, lo cual dificulta mostrar una lista de imágenes.
Se procederá a descargar la biblioteca modificada.
Si no se tiene instalado Git CLI, también es posible descargarla como un archivo tarball o zip.

```bash
git clone https://github.com/gg582/tk9.0
```

En primer lugar, se examinarán algunas de las funcionalidades agregadas.

Antes de analizar las nuevas funciones, se comprenderá brevemente la estructura de las funciones existentes
a través de la función Destroy en la línea 1017 de tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Esta función está implementada mediante el envío de la operación en formato de script de Tcl a una función denominada evalErr.
Esto significa que, para implementar la funcionalidad deseada, basta con transmitir el comando en el formato del script de Tcl correspondiente.

A modo de ejemplo, se implementará un método para agregar elementos a un listbox.
En primer lugar, para realizar scripting en Tcl, se consultará en el manual oficial el comando insert disponible para listbox.

[Comando insert](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Al consultar la página de descripción del comando insert, se observa que este inserta los elementos enumerados en un índice específico.
Por lo tanto, para implementarlo, se puede redactar un código como el siguiente:

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

Una vez comprendido el principio general de implementación, se procederá a explicar las funcionalidades adicionales para Listbox.

### Lista: inserción/eliminación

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

En el programa anterior, AddItem inserta secuencialmente los distintos elementos separados por espacios a partir del índice 0.
item1-item3 reciben los índices 0, 1 y 2 respectivamente.
Se ejecutará el ejemplo para comprobar cómo funciona la eliminación de elementos.

### Lista: obtención de los elementos seleccionados

Ahora se obtendrán y verificarán los elementos seleccionados en el Listbox.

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

El método Selected recupera los índices de todos los elementos actualmente seleccionados en el Listbox.
El método GetOne obtiene el valor del elemento correspondiente a dicho índice.
Esto puede comprobarse a través del resultado impreso en la consola.
Cabe señalar que el método similar Get recibe un índice inicial y uno final para recuperar todos los valores de los elementos dentro de ese rango.

A continuación, se modificará el color del listbox.

Primero, obsérvese el siguiente ejemplo.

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

![Resultado de la aplicación de colores](/assets/images/go-tk-imageviewer/listbox_color.png)

Tal como se estableció en el código anterior, la altura ha aumentado.
Asimismo, se puede observar que los colores se han aplicado correctamente.
Dado que aquí se ha especificado una opción para asignar un color distinto a un elemento en particular,
se advierte que únicamente la primera línea presenta una coloración diferente.

Además, aunque la diferencia no es sustancial, mediante el método Relief es posible cambiar el estilo del borde del widget entre flat, groove, raise, ridge, solid y sunken.

## Ejemplo de visor de imágenes

Ahora se procederá a construir un visor de imágenes utilizando el widget estudiado anteriormente.
El programa de ejemplo es el siguiente:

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //Se activa la selección múltiple y se habilita el filtro.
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
    //Cuando se desee utilizar un tema, se especifican el nombre y la ruta del tema.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //Se agregan png e ico al filtro.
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

![Resultado de ejecución del visor de imágenes](/assets/images/go-tk-imageviewer/imageviewer.png)

En este ejemplo, para simplificar la implementación, todos los widgets de imagen se crean previamente al momento de cargarlos,
y no se verifica la existencia de archivos duplicados.
Es posible mejorar los aspectos señalados anteriormente,
o bien intentar cambiar el tema utilizando el método DefaultTheme que aparece comentado.
Se recomienda practicar desarrollando un nuevo programa que perfeccione dichos aspectos.

## Resumen

En el presente artículo se ha examinado cómo funciona la invocación de comandos de la biblioteca Tcl/Tk en el lenguaje Go,
y se ha elaborado un visor de imágenes con un listbox incorporado.

1. Mecanismo de invocación de comandos en la biblioteca Tcl/Tk
2. Uso de listbox
3. Modificación de las propiedades del widget listbox
4. Creación del visor de imágenes

Se invita a intentar la modificación de otras bibliotecas siguiendo este mismo enfoque y a desarrollar programas completos con las funcionalidades añadidas.