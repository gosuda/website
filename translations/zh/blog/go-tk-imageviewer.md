---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: 使用 Go 与 Tcl/Tk 9.0 实现基于多文件 Listbox 的图像查看器
description: 通过向 modernc.org/tk9.0 添加 Tcl listbox 命令绑定与虚拟事件处理器，实现支持多图像文件打开、选择切换及列表项删除的 GUI 图像查看器。
language: zh
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

在上一篇文章中，我们简要探讨了 CGo-Free Tcl/Tk 库。
本次我们将基于上一次的示例进行拓展，构建一个图像查看器。

## 图像查看器规划

1. 上一次的图像显示程序不具备图像删除功能，随着加载的图像增多，
   窗口空间逐渐不足。
   请删除未使用的 Label。
2. 若需在图像显示程序中列出多张图像，应创建一个列表。
3. 一次性加载多张图像会更加便捷。
4. 实现将不再查看的图像从列表中移除的功能。
5. 实现从多张图像中选择特定图像进行查看的功能。

## 修改后的 Tcl/Tk 9.0 库

现有库中的 Listbox 实现尚不完善，难以用于显示图像列表。
请下载修改后的库。
如果未安装 Git CLI，也可以下载 tarball 或 zip 文件。

```bash
git clone https://github.com/gg582/tk9.0
```

首先，我们来查看其中新增的部分功能。

在探讨新函数之前，我们先通过 tk.go 第 1017 行的 Destroy 函数
来简要了解现有函数的结构。

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

该函数通过向名为 evalErr 的函数传递 Tcl 脚本形式的操作来实现。
这意味着，若要实现所需功能，只需以相应的 Tcl 脚本格式传递命令即可。

例如，我们来为 Listbox 实现一个添加项的方法。
首先，为了编写 Tcl 脚本，请查阅官方手册中 listbox 可用命令里的 insert。

[insert 命令](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

查阅 insert 命令的说明页面可知，insert 会将列出的项插入到指定索引处。
因此，为了实现该功能，

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

可以编写如上代码。

至此，我们已掌握了大致的实现原理，下面将从针对 Listbox 的附加功能开始进行说明。

### 列表：插入/删除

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

在上述程序中，AddItem 会将用空格分隔的不同项从索引 0 开始依次插入。
item1 至 item3 将依次具有索引 0、1、2。
请运行该示例，以了解项目删除是如何工作的。

### 列表：获取所选项

接下来，我们从 Listbox 中获取所选项并进行确认。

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

Selected 方法用于获取当前 Listbox 中所有所选项的索引。
GetOne 方法用于获取对应索引处项的值。
这一点可以通过控制台输出的结果加以确认。
顺带一提，与之类似的 Get 方法接收起始索引与结束索引，并返回该范围内所有项的值。

接下来，我们来更改 Listbox 的颜色。

首先，请查看以下示例。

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

![颜色应用结果](/assets/images/go-tk-imageviewer/listbox_color.png)

正如上述代码所编写的那样，高度有所增加。
此外，可以看到颜色已正确应用。
在此，由于为特定项指定了不同颜色的选项，
因此可以看到仅第一行应用了不同的颜色。

此外，虽然差异不大，但使用 Relief 方法可在 flat、groove、raise、ridge、solid、sunken 之中
更改 widget 边框的样式。

## 图像查看器示例

那么，下面我们使用前面学到的 widget 来制作一个图像查看器。
示例程序如下。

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //启用多选并开启过滤器。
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
    //若需使用主题，请指定主题名称与路径。
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //在过滤器中添加 png 与 ico。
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

![图像查看器运行结果](/assets/images/go-tk-imageviewer/imageviewer.png)

在本示例中，为简化实现，所有图像 widget 均在加载时预先创建，
且不检查重复文件。
您可以改进前文所述的问题，
也可以利用被注释掉的 DefaultTheme 方法来更改主题。
建议您尝试重新编写一个改进了这些部分的程序以作练习。

## 总结

本文探讨了 Go 语言的 Tcl/Tk 库中命令调用的工作方式，
并制作了一个添加了 Listbox 的图像查看器。

1. Tcl/Tk 库的命令调用方式
2. Listbox 的使用方法
3. Listbox widget 的属性更改
4. 图像查看器的编写

希望您也能以同样的方式尝试修改其他库，并利用新增的功能编写出完整的程序。
