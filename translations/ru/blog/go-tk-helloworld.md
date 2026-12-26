---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Реализация GUI на Go с Tcl/Tk (modernc.org/tk9.0) без CGo: widget packing и image rendering'
description: Реализация создания окон, packing виджетов кнопок и строк меню, а также rendering изображений SVG/PNG/ICO в Go с использованием кроссплатформенной библиотеки modernc.org/tk9.0 без зависимости от CGo.
language: ru
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

В языке Python по умолчанию встроена библиотека GUI, такая как Tkinter.
Недавно для обеспечения возможности использования Tcl/Tk в языке Go была разработана [библиотека CGo-Free, Cross Platform Tk](https://pkg.go.dev/modernc.org/tk9.0). В данной статье рассматриваются основы её применения.

## Создание Hello, Tk

Для начала рассмотрим простой пример 'Hello, TK!'.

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

![Результат выполнения hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Рассмотрим более подробно приведённый выше пример кода и результат его выполнения.

Читателям, имеющим опыт работы с Tk в Python, будет понятна структура, при которой widget упаковывается внутри окна либо непосредственно как его дочерний элемент. В зависимости от типа widget внутри него могут размещаться такие элементы, как label и другие.

_Ipadx и Ipady являются сокращениями от Internal padding и регулируют внутренние отступы вложенных widget. В данном примере настраиваются отступы кнопки._

В данной библиотеке определена структура Window, а переменная с именем App управляет окном верхнего уровня. Она предварительно объявлена внутри самой библиотеки. Следовательно, функция tk.App.Destroy(), завершающая вызов tk.App.Wait(), отвечает за закрытие окна верхнего уровня.

Далее рассмотрим несколько примеров, расположенных в каталоге \_examples на GitLab.

## Обработка файлов SVG

Ниже приведён пример отображения файла SVG в widget типа Label.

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

![Результат выполнения go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Порядок обработки SVG в данной библиотеке состоит из следующих этапов:

1. Содержимое файла SVG считывается в виде строки (либо включается непосредственно в код, как в приведённом выше примере).
2. Данное содержимое передаётся в функцию Data для преобразования в строку с опцией (опция -data).
3. Преобразованное байтовое значение передаётся в функцию NewPhoto, которая возвращает указатель на структуру Img, представляющую изображение Tcl/Tk.
4. При прохождении через функцию Image указатель на структуру Img преобразуется в строку с добавленной опцией -Image.
5. Преобразование в строку, содержащую значение RAW структуры, необходимо для создания widget типа Label.

Файлы ICO и PNG обрабатываются аналогичным образом.

## Обработка файлов PNG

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

![Результат выполнения go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Процесс обработки файла PNG включает следующие этапы:

1. Встроенный файл gopher.png преобразуется в строковый тип, содержащий опцию.
2. С помощью функции NewPhoto выполняется преобразование к типу \*Img.
3. После преобразования через функцию Image в строку RAW создаётся widget типа Label.

Файлы ICO обрабатываются тем же способом; единственное отличие от формата SVG заключается во внутренней логике обработки функции Data.

Рассмотрим подробнее, что представляет собой «строка с опцией»:

```go
type rawOption string
```

Упомянутая выше строка с опцией является не более чем отформатированной строкой.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Метод optionString определён для указателя на Window и возвращает строку.

В завершение кратко рассмотрим внутреннюю структуру функции Data:

```go
func Data(val any) Opt {
    switch x := val.(type) {
    case []byte:
        switch {
        case bytes.HasPrefix(x, pngSig):
            // корректно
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

Как следует из кода, для файлов ICO и PNG требуется процедура encoding/decoding.
В остальных случаях к строке, преобразованной в байтовый тип, без каких-либо специальных преобразований добавляется только опция -data, указывающая на то, что данное значение является результатом работы функции Data.

### Загрузка изображений с помощью widget меню

Добавив widget меню к рассмотренным ранее примерам загрузки PNG и ICO, можно создать приложение для отображения требуемых изображений.

Сначала рассмотрим простой пример widget меню.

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

![Результат выполнения go-tk-menu-bar](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

В данном примере продемонстрировано создание menu bar и меню, подчёркивание символов, использование опции Command, привязка сочетаний клавиш (shortcut binding), а также задание начальных размеров окна приложения.

Теперь изменим функцию Command, заданную через GetOpenFile, чтобы создать программу, загружающую и отображающую изображения.

План разработки программы включает следующие пункты:

1. Ограничение выбора исключительно файлами PNG и ICO
2. Обработка файла, выбранного в диалоговом окне (file dialog)
3. Реализация widget для отображения изображения

Ниже приведён код, реализующий данный план:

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

![Результат выполнения go-tk-image-open](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Приведённый выше код работает следующим образом:

1. Расширение файла проверяется с помощью функции сравнения строк из пакета strings
2. С использованием пакета os файл открывается, считывается и затем закрывается
3. Считанное изображение отображается посредством widget типа Label

## Заключение

В настоящей статье с применением библиотеки Tcl/Tk для языка Go были рассмотрены следующие темы:

1. Базовая структура приложений GUI
2. Обработка различных форматов изображений, включая SVG, PNG и ICO
3. Packing виджетов и управление layout
4. Структура обработки данных изображений
5. Привязка сочетаний клавиш (shortcut binding) и команды widget

Совместное использование языка Go и Tcl/Tk позволяет создавать простые и вместе с тем практичные программы с GUI. На основе рассмотренного материала можно переходить к разработке более сложных приложений с GUI.