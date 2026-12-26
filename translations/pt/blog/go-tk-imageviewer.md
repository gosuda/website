---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementação de um visualizador de imagens baseado em listbox de múltiplos arquivos com Go e Tcl/Tk 9.0
description: Adiciona bindings do comando Tcl listbox e manipuladores de eventos virtuais ao modernc.org/tk9.0 para implementar um visualizador de imagens GUI capaz de abrir múltiplos arquivos de imagem, alternar a seleção e excluir itens da lista.
language: pt
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

Na publicação anterior, examinamos brevemente a biblioteca CGo-Free Tcl/Tk.
Nesta oportunidade, aplicaremos o exemplo anterior para construir um visualizador de imagens.

## Planejamento do visualizador de imagens

1. O exibidor de imagens da publicação anterior não dispunha de uma funcionalidade de exclusão de imagens, de modo que, à medida que múltiplas imagens eram carregadas,
   o tamanho da janela tornava-se insuficiente.
   Vamos remover os labels não utilizados.
2. Uma vez que pretendemos listar diversas imagens no exibidor, vamos criar uma lista.
3. É conveniente carregar múltiplas imagens de uma só vez.
4. Implementaremos também a remoção da lista das imagens que não desejamos visualizar.
5. Criaremos uma funcionalidade para selecionar e visualizar uma imagem específica dentre as múltiplas imagens.

## Biblioteca Tcl/Tk 9.0 modificada

A biblioteca original apresenta uma implementação insuficiente do Listbox, o que dificulta a exibição de uma lista de imagens.
Vamos fazer o download da biblioteca modificada.
Caso o Git CLI não esteja instalado, também é possível baixá-la como um arquivo tarball ou zip.

```bash
git clone https://github.com/gg582/tk9.0
```

Primeiramente, examinemos algumas das funcionalidades adicionadas.

Antes de analisar as novas funções, compreendamos brevemente a estrutura das funções existentes
por meio da função Destroy na linha 1017 do arquivo tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Essa função é implementada repassando a operação em formato de script Tcl à função denominada evalErr.
Isso significa que, para implementar a funcionalidade desejada, basta enviar o comando no formato correspondente do script Tcl.

Como exemplo, implementemos um método para adicionar itens a um listbox.
Primeiro, para fins de scripting em Tcl, consultemos o comando insert dentre os comandos disponíveis para listbox no manual oficial.

[comando insert](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

De acordo com a página de documentação do comando insert, ele insere os itens especificados em um índice determinado.
Portanto, para implementá-lo, podemos escrever um código como o seguinte:

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

Agora que compreendemos o princípio geral de implementação, apresentaremos as funcionalidades adicionais voltadas para o Listbox.

### Lista: inserção/exclusão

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

No programa acima, o método AddItem insere sequencialmente, a partir do índice 0, os diferentes itens separados por espaço.
Os itens item1 a item3 recebem, respectivamente, os índices 0, 1 e 2.
Execute o exemplo para observar como funciona a exclusão de itens.

### Lista: obtenção dos itens selecionados

Agora, vamos obter e verificar os itens selecionados no Listbox.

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

O método Selected retorna os índices de todos os itens atualmente selecionados no Listbox.
O método GetOne retorna o valor do item correspondente ao índice especificado.
Isso pode ser constatado por meio do resultado impresso no console.
Como observação adicional, o método semelhante Get recebe um índice inicial e um índice final, retornando todos os valores dos itens compreendidos nesse intervalo.

A seguir, alteraremos as cores do listbox.

Inicialmente, observemos o exemplo abaixo.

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

![Resultado da aplicação de cores](/assets/images/go-tk-imageviewer/listbox_color.png)

Conforme definido no código acima, a altura foi aumentada.
Além disso, é possível observar que as cores foram aplicadas adequadamente.
Nota-se que, como foi especificada uma opção para atribuir cores distintas a um item específico,
apenas a primeira linha apresenta uma coloração diferente.

Ademais, embora não gere uma diferença drástica, o método Relief permite alterar o estilo da borda do widget
entre as opções flat, groove, raise, ridge, solid e sunken.

## Exemplo de visualizador de imagens

Agora, utilizaremos o widget apresentado anteriormente para construir um visualizador de imagens.
O programa de exemplo é o seguinte:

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //Ativa a seleção múltipla e habilita o filtro.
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
    //Quando desejar utilizar um tema, especifique o nome e o caminho do tema.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //Adiciona png e ico ao filtro.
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

![Resultado da execução do visualizador de imagens](/assets/images/go-tk-imageviewer/imageviewer.png)

Neste exemplo, a fim de simplificar a implementação, todos os widgets de imagem são criados antecipadamente durante o carregamento,
e não há verificação de arquivos duplicados.
É possível aprimorar as limitações mencionadas anteriormente, bem como
alterar o tema utilizando o método DefaultTheme presente no trecho comentado.
Recomenda-se praticar desenvolvendo um novo programa que incorpore tais melhorias.

## Conclusão

Neste artigo, examinamos como funciona a invocação de comandos da biblioteca Tcl/Tk para a linguagem Go
e construímos um visualizador de imagens com um listbox adicionado.

1. Mecanismo de invocação de comandos da biblioteca Tcl/Tk
2. Utilização do listbox
3. Alteração das propriedades do widget listbox
4. Implementação de um visualizador de imagens

Seguindo essa mesma abordagem, encorajamos você a experimentar modificar outras bibliotecas e desenvolver programas completos com as funcionalidades adicionadas.