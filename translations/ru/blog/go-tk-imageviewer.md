---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Реализация просмотрщика изображений на основе Listbox для множественных файлов с использованием Go и Tcl/Tk 9.0
description: Добавление привязок команд Tcl listbox и обработчиков виртуальных событий в modernc.org/tk9.0 для реализации графического просмотрщика изображений (GUI) с поддержкой открытия нескольких файлов изображений, переключения выбора и удаления элементов из списка.
language: ru
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

В предыдущей публикации был представлен краткий обзор библиотеки CGo-Free Tcl/Tk.
В данной статье на основе предыдущего примера будет разработан просмотрщик изображений.

## План разработки просмотрщика изображений

1. В предыдущем средстве отображения изображений отсутствовала функция удаления изображений, вследствие чего при загрузке большого количества файлов
   размер окна оказывался недостаточным.
   Следует удалить неиспользуемые метки (label).
2. Для формирования перечня нескольких изображений в просмотрщике необходимо создать список.
3. Целесообразно предусмотреть возможность одновременной загрузки нескольких изображений.
4. Необходимо реализовать функцию удаления нежелательных изображений из списка.
5. Следует добавить возможность выбора и просмотра конкретного изображения из множества загруженных.

## Модифицированная библиотека Tcl/Tk 9.0

В исходной библиотеке реализация виджета Listbox недостаточна для удобного отображения списка изображений.
Необходимо загрузить модифицированную версию библиотеки.
Если Git CLI не установлен, допускается загрузка архива в формате tarball или zip.

```bash
git clone https://github.com/gg582/tk9.0
```

Прежде всего рассмотрим некоторые из добавленных возможностей.

Перед изучением новых функций кратко проанализируем структуру существующих функций на примере
функции Destroy в строке 1017 файла tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Данная функция реализована посредством передачи команды в формате скрипта Tcl в функцию evalErr.
Это означает, что для реализации требуемой функциональности достаточно передать соответствующую команду в формате скрипта Tcl.

В качестве примера реализуем метод добавления элементов в Listbox.
Для написания скрипта Tcl сначала ознакомимся с командой insert, доступной для listbox в официальном руководстве.

[Команда insert](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Согласно странице описания команды insert, она вставляет перечисленные элементы по указанному индексу.
Следовательно, для её реализации

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

можно написать приведённый выше код.

После выяснения общего принципа реализации перейдём к описанию дополнительных функций для виджета Listbox.

### Список: вставка и удаление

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

В приведённой программе метод AddItem последовательно добавляет различные элементы, разделённые пробелами, начиная с индекса 0.
Элементам item1-item3 последовательно присваиваются индексы 0, 1 и 2.
Выполните данный пример, чтобы пронаблюдать механизм удаления элементов.

### Список: получение выбранных элементов

Теперь извлечём и проверим элементы, выбранные в виджете Listbox.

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

Метод Selected возвращает индексы всех элементов, выбранных в настоящий момент в виджете Listbox.
Метод GetOne возвращает значение элемента, соответствующего указанному индексу.
В этом можно убедиться по результату, выводимому в консоль.
Для справки: аналогичный метод Get принимает начальный и конечный индексы и возвращает значения всех элементов в указанном диапазоне.

Далее рассмотрим изменение цветовой схемы виджета Listbox.

Обратимся к следующему примеру.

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

![Результат применения цветов](/assets/images/go-tk-imageviewer/listbox_color.png)

Как задано в приведённом выше коде, высота виджета увеличилась.
Кроме того, можно наблюдать корректное применение цветов.
Поскольку указаны параметры переопределения цвета для конкретного элемента,
можно заметить, что только первая строка окрашена иначе.

Также, хотя различие и невелико, использование метода Relief позволяет изменить стиль рамки виджета, выбрав одно из значений: flat, groove, raise, ridge, solid или sunken.

## Пример просмотрщика изображений

Теперь создадим просмотрщик изображений с использованием изученного ранее виджета.
Ниже приведён текст программы-примера.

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) // Включает множественный выбор и активирует фильтр.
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
    // При необходимости использования темы укажите её название и путь.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    // Добавляет форматы png и ico в фильтр.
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

![Результат работы просмотрщика изображений](/assets/images/go-tk-imageviewer/imageviewer.png)

В данном примере для упрощения реализации все виджеты изображений создаются заранее при загрузке,
а проверка на дубликаты файлов не выполняется.
Описанные недостатки могут быть устранены, а также
имеется возможность изменить тему оформления с помощью закомментированного метода DefaultTheme.
Рекомендуется попрактиковаться, создав новую версию программы с улучшением указанных аспектов.

## Заключение

В данной статье был рассмотрен принцип вызова команд библиотеки Tcl/Tk для языка Go,
а также создан просмотрщик изображений с добавленным виджетом Listbox.

1. Способ вызова команд библиотеки Tcl/Tk
2. Порядок использования виджета Listbox
3. Изменение свойств виджета Listbox
4. Разработка просмотрщика изображений

Аналогичным образом рекомендуется попробовать внести изменения в другие библиотеки и создать полноценные программы с использованием добавленной функциональности.