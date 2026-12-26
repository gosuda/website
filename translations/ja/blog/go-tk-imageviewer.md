---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: GoとTcl/Tk 9.0による複数ファイルListboxベースの画像ビューアの実装
description: modernc.org/tk9.0にTcl listboxコマンドのバインディングと仮想イベントハンドラを追加し、複数画像ファイルの展開、選択の切り替え、および一覧項目の削除が可能なGUI画像ビューアを実装します。
language: ja
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

前回の記事では、CGo-FreeなTcl/Tkライブラリについて簡潔に考察しました。
今回は、前回の例を応用して画像ビューアを作成します。

## 画像ビューアの計画

1. 前回の画像表示プログラムには画像削除機能がなかったため、複数の画像を読み込むにつれて
   ウィンドウの領域が不足していました。
   使用しないラベルを削除します。
2. 画像表示プログラムで複数の画像を一覧表示するのであれば、リストを作成します。
3. 一度に複数の画像を読み込めることが望ましいです。
4. 閲覧しない画像を一覧から除外する機能も実装します。
5. 複数画像の中から特定の画像を選択して表示する機能を作成します。

## 修正版Tcl/Tk 9.0ライブラリ

既存のライブラリはListboxの実装が不十分であり、画像一覧の表示が困難です。
修正版のライブラリをダウンロードします。
Git CLIがインストールされていない場合は、tarballまたはzipファイルとしてダウンロードしても構いません。

```bash
git clone https://github.com/gg582/tk9.0
```

まず、追加された機能のうちいくつかを概観します。

新しい関数を検討するに先立ち、既存の関数がどのように構成されているかを、
tk.goの1017行目にあるDestroy関数を通じて簡潔に把握します。

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

この関数は、evalErrという関数にTclスクリプト形式で動作を渡すことにより実装されています。
すなわち、所望の機能を実装するためには、対応するTclスクリプトの形式でコマンドを渡すだけで十分であることを意味します。

例として、listboxに項目を追加するメソッドを実装します。
まずTclスクリプティングのために、公式マニュアルにおいてlistboxで利用可能なコマンドのうちinsertを確認します。

[insert コマンド](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

insertコマンドの説明ページを参照すると、insertは特定のインデックスに列挙された項目を挿入します。
したがって、これを実装するために、

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

のようなコードを記述することができます。

以上で概略的な実装原理を理解したため、Listboxのための追加機能から順次説明します。

### リスト: 挿入/削除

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

上記のプログラムにおいて、AddItemはスペースで区切られた個々の項目をインデックス0から順次挿入します。
item1からitem3は、順に0、1、2のインデックスを持つことになります。
項目の削除がどのように動作するかは、例を実行して確認します。

### リスト: 選択された項目の取得

次に、Listboxから選択された項目を取得し、確認します。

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

Selectedメソッドは、現在Listboxで選択されているすべての項目のインデックスを取得します。
GetOneメソッドは、該当インデックスに対応する項目の値を取得します。
コンソールに出力される結果からこれを確認できます。
なお、類似のメソッドであるGetメソッドは、開始および終了インデックスを受け取り、範囲内の項目の値をすべて取得します。

続いて、listboxの色を変更します。

まず、以下の例を確認します。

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

![色適用結果](/assets/images/go-tk-imageviewer/listbox_color.png)

上記のコードに記述した通り、高さが増加しています。
また、色が適切に適用されていることを確認できます。
ここでは特定の項目のみ色を変更するオプションが指定されているため、
1行目のみ異なる色が適用されていることが分かります。

また、大きな差異はありませんが、Reliefメソッドを利用すれば、flat、groove、raise、ridge、solid、sunkenの中から
widgetの枠線スタイルを変更することができます。

## 画像ビューアの例

それでは、前述のwidgetを用いて画像ビューアを作成します。
プログラムの例は以下の通りです。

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //複数選択を有効にし、フィルタをオンにします。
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
    //テーマを使用する場合は、テーマ名とパスを指定します。
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //フィルタにpngとicoを追加します。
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

![画像ビューア実行結果](/assets/images/go-tk-imageviewer/imageviewer.png)

この例では実装を簡略化するため、すべての画像widgetを読み込み時にあらかじめ生成しており、
重複ファイルの確認は行っていません。
前述の問題点を改善することも、
コメントアウトされているDefaultThemeメソッドを用いてテーマを変更することも可能です。
これらの点を改善したプログラムを新たに作成し、練習してみてください。

## まとめ

本記事では、Go言語のTcl/Tkライブラリにおけるコマンド呼び出しの動作原理を確認し、
listboxを追加した画像ビューアを作成しました。

1. Tcl/Tkライブラリのコマンド呼び出し方式
2. listboxの使用方法
3. listbox widgetのプロパティ変更
4. 画像ビューアの作成

同様の方法で他のライブラリの修正にも挑戦し、追加した機能を備えた完成度の高いプログラムを作成してみてください。
