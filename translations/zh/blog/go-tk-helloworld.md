---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: '无 CGo 的 Go Tcl/Tk（modernc.org/tk9.0）GUI 实现：Widget Packing 与图像渲染'
description: 使用无 CGo 依赖的跨平台库 modernc.org/tk9.0，在 Go 中实现窗口创建、按钮与菜单栏 Widget Packing 以及 SVG/PNG/ICO 图像渲染。
language: zh
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python 默认内置了如 Tkinter 之类的 GUI 库。
近期，为了使 Go 语言也能够使用 Tcl/Tk，开发者构建了[无 CGo 的跨平台 Tk 库](https://pkg.go.dev/modernc.org/tk9.0)。本文将探讨该库的基础使用方法。

## 创建 Hello, Tk

首先，我们从一个简单的 'Hello, TK!' 示例开始。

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

![hello-tk 运行结果](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

下面对上述示例代码及其运行结果进行详细分析。

凡是具有 Python Tk 使用经验的读者，应当理解 Widget 被打包（packing）至窗口内部，或直接打包于窗口之下的结构。根据 Widget 类型的不同，其中会包含标签（Label）等元素。

_Ipadx 与 Ipady 是 Internal padding 的缩写，用于调节内部 Widget 的边距。在本示例中，被调整的是按钮的边距。_

该库中包含一个 Window 结构体，并由名为 App 的变量管理顶级窗口。该变量在库内部预先定义。因此，用于终止 tk.App.Wait() 的 tk.App.Destroy() 函数承担了关闭顶级窗口的职责。

接下来，我们将研究 GitLab 上 \_examples 目录中的若干示例。

## 处理 SVG 文件

以下是在 Label Widget 中显示 SVG 文件的示例。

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

![go-tk-svg 运行结果](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

该库处理 SVG 的流程如下：

1. 将 SVG 文件的内容作为字符串读取（或如上例所示直接内联）。
2. 将该内容传递至 Data 函数，转换为包含选项的字符串（-data 选项）。
3. 转换后的字节值被传递至 NewPhoto 函数，返回一个表示 Tcl/Tk 图像的 Img 结构体指针。
4. 经由 Image 函数处理后，Img 结构体指针被转换为附加了 -Image 选项的字符串。
5. 将其转换为包含结构体 RAW 值的字符串，是为了用于创建 Label Widget。

ICO 与 PNG 文件亦采用相似的方式进行处理。

## 处理 PNG 文件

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

![go-tk-png 运行结果](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

PNG 文件的处理过程如下：

1. 将嵌入的 gopher.png 转换为包含选项的字符串类型。
2. 通过 NewPhoto 函数将其转换为 \*Img 类型。
3. 经由 Image 函数转换为 RAW 字符串后，生成 Label Widget。

ICO 文件采用相同的处理方式，其与 SVG 格式的唯一差异在于 Data 函数内部的处理机制。

下面考察所谓“包含选项的字符串”的实质：

```go
type rawOption string
```

前文提及的包含选项的字符串，本质上仅为一个经过格式化的字符串。

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

optionString 方法是针对 Window 指针定义的方法，用于返回一个字符串。

最后，简要审视 Data 函数的内部结构：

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

从代码中可以看出，对于 ICO 或 PNG 文件，需要执行编码/解码过程。
除此之外的情况则无需特殊转换，仅需在转换为字节类型的字符串上附加 -data 选项，以表明其为 Data 函数的输出结果。

### 通过 Menu Widget 加载图像

在前述练习过的 PNG、ICO 加载示例中添加 Menu Widget，即可构建一个能够显示所需图像的应用程序。

首先，考察一个简单的 Menu Widget 示例。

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

![go-tk-菜单栏-运行结果](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

在本示例中，演示了菜单栏与菜单的创建、字符强调、Command 选项、快捷键绑定，以及应用程序窗口初始尺寸的设置。

接下来，通过修改指定为 GetOpenFile 的 Command 函数，构建一个能够加载并显示图像的程序。

程序编写计划如下：

1. 限制仅允许打开 PNG 与 ICO 文件
2. 处理在文件对话框中选定的文件
3. 实现用于显示图像的 Widget

以下为体现上述计划的代码：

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

![go-tk-图像-加载-运行结果](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

上述代码以如下方式运行：

1. 使用 strings 包的字符串比较函数检查文件扩展名
2. 使用 os 包打开、读取并关闭文件
3. 将读取的图像以 Label Widget 的形式显示

## 总结

本文利用 Go 语言的 Tcl/Tk 库探讨了以下内容：

1. GUI 应用程序的基本结构
2. SVG、PNG、ICO 等多种图像格式的处理
3. Widget Packing 与布局管理
4. 图像数据的处理结构
5. 快捷键绑定与 Widget Command

结合使用 Go 语言与 Tcl/Tk，可以构建简洁且实用的 GUI 程序。建议读者以此为基础，进一步尝试开发更为复杂的 GUI 应用程序。