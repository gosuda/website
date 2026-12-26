---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'CGo不要のGo Tcl/Tk (modernc.org/tk9.0) GUI実装: widgetのpackingと画像rendering'
description: CGo依存関係を持たないcross-platform libraryであるmodernc.org/tk9.0を使用し、Goにおいてwindowの生成、buttonおよびmenu bar widgetのpacking、ならびにSVG/PNG/ICO画像のrenderingを実装します。
language: ja
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

PythonにはTkinterのようなGUI libraryが標準で内蔵されています。
近年、Go言語においてもTcl/Tkを利用できるよう、[CGo-Free, Cross Platform Tk library](https://pkg.go.dev/modernc.org/tk9.0)が開発されました。本稿では、その基礎的な使用法について考察します。

## Hello, Tkの作成

まず、簡潔な「Hello, TK!」の例から始めます。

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

![hello-tk 実行結果](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

上記の例示codeと実行結果を詳細に確認します。

PythonのTkを使用した経験のある読者であれば、windowの内部にwidgetがpackingされるか、あるいはwindowの直下にwidgetがpackingされる構造をご理解いただけるでしょう。widgetの種別に応じて、labelなどがその内部に包含されます。

_IpadxおよびIpadyはInternal paddingの略称であり、内部widgetの余白を調整します。この例においてはbuttonの余白が調整されます。_

本libraryにはWindow structが定義されており、Appという変数が最上位のwindowを管理します。これはlibrary内部にあらかじめ定義されています。したがって、tk.App.Wait()を終了させるtk.App.Destroy() functionが最上位のwindowを閉じる役割を果たします。

次に、GitLabの\_examples folderに収録されているいくつかの例を確認します。

## SVG fileの処理

以下は、SVG fileをlabel widgetに表示する例です。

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

![go-tk-svg 実行結果](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

本libraryにおいてSVGを処理する手順は次のとおりです:

1. SVG fileの内容をstringとして読み込みます(あるいは上記の例のように直接埋め込みます)。
2. この内容をData functionに渡し、optionを含むstringへ変換します(-data option)。
3. 変換されたbyte値はNewPhoto functionへ渡され、Tcl/Tk画像を表現するImg struct pointerが返却されます。
4. Image functionを通過する過程で、Img struct pointerは-Image optionが付加されたstringへ変換されます。
5. structのRAW値を格納したstringへ変換する理由は、Label widgetを生成するためです。

ICO fileおよびPNG fileも同様の方式で処理されます。

## PNG fileの処理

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

![go-tk-png 実行結果](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

PNG fileの処理過程は次のとおりです:

1. embeddingされたgopher.pngを、optionを含むstring typeへ変換します。
2. NewPhoto functionを通じて\*Img typeへ変換します。
3. Image functionを経てRAW stringへ変換された後、label widgetとして生成されます。

ICO fileも同一の方式で処理され、SVG formatとの相違点はData function内部における処理方式のみです。

ここで、「optionを含むstring」の正体を確認します:

```go
type rawOption string
```

前述のoptionを含むstringは、単にformattingされたstringにすぎません。

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

optionString methodはWindow pointerに対するmethodであり、stringを返却します。

最後に、Data functionの内部構造を簡潔に確認します:

```go
func Data(val any) Opt {
    switch x := val.(type) {
    case []byte:
        switch {
        case bytes.HasPrefix(x, pngSig):
            // 問題なし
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

codeを参照すると、ICOまたはPNG fileの場合にはencoding/decodingの過程が必要となります。
それ以外の場合には、特別な変換を行わずにbyte型へ変換されたstringに-data optionのみを付加し、Data functionの結果物であることを明示します。

### menu widgetによる画像の読み込み

先ほど演習したPNGおよびICOの読み込み例にmenu widgetを追加することで、必要な画像を表示するapplicationを構築することができます。

まず、簡潔なmenu widgetの例を確認します。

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

![go-tk-menu-bar-実行結果](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

この例においては、menu barおよびmenuの生成、文字の強調、Command option、shortcut keyのbinding、ならびにapplication windowの初期サイズの設定を行いました。

次に、GetOpenFileとして指定されたCommand functionを修正し、画像を読み込んで表示するprogramを作成します。

programの作成計画は次のとおりです:

1. PNG fileおよびICO fileのみを開けるよう制限すること
2. file dialogで選択されたfileを処理すること
3. 画像表示のためのwidgetを実装すること

以下は、この計画を反映したcodeです:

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

![go-tk-画像読み込み-実行結果](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

上記のcodeは、次の方式で動作します:

1. strings packageのstring比較functionにより、fileの拡張子を確認します
2. os packageを使用してfileを開き、読み込んだ後に閉じます
3. 読み込まれた画像はlabel widgetとして表示されます

## まとめ

本稿では、Go言語のTcl/Tk libraryを活用し、以下の内容を扱いました:

1. GUI applicationの基本構造
2. SVG、PNG、ICOなど多様な画像formatの処理
3. widgetのpackingとlayout管理
4. 画像dataの処理構造
5. shortcut keyのbindingとwidget command

Go言語とTcl/Tkを併用することで、簡潔でありながら実用的なGUI programを作成することが可能です。本稿の内容を基盤として、より複雑なGUI applicationの開発に取り組まれることを推奨します。
