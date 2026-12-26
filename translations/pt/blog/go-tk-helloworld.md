---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementação de GUI em Go Tcl/Tk sem CGo (modernc.org/tk9.0): packing de widgets e renderização de imagens'
description: Utilizando a biblioteca multiplataforma sem dependências de CGo modernc.org/tk9.0, implementam-se em Go a criação de janelas, o packing de widgets de botão e menu bar e a renderização de imagens SVG, PNG e ICO.
language: pt
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Em Python, bibliotecas de GUI como Tkinter já vêm integradas por padrão.
Recentemente, foi desenvolvida uma [biblioteca Tk multiplataforma e CGo-Free](https://pkg.go.dev/modernc.org/tk9.0) para permitir o uso de Tcl/Tk também na linguagem Go. Neste texto, examinam-se os fundamentos de sua utilização.

## Construção de Hello, Tk

Inicia-se com um exemplo simples de 'Hello, TK!'.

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

![Resultado da execução de hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

A seguir, examinam-se detalhadamente o código do exemplo acima e o seu resultado de execução.

Quem já teve experiência com o Tk em Python compreenderá a estrutura na qual os widgets sofrem packing no interior de uma janela ou diretamente sob ela. Conforme o tipo de widget, elementos como labels são incluídos em seu interior.

_Ipadx e Ipady são abreviações de Internal padding e ajustam as margens internas dos widgets. Neste exemplo, ajustam-se as margens do botão._

Esta biblioteca dispõe da struct Window, e a variável denominada App gerencia a janela de nível superior. Isso é previamente definido no interior da biblioteca. Portanto, a função tk.App.Destroy(), que encerra tk.App.Wait(), desempenha o papel de fechar a janela de nível superior.

Agora, analisam-se alguns exemplos presentes na pasta \_examples do GitLab.

## Processamento de arquivos SVG

O exemplo a seguir exibe um arquivo SVG em um widget Label.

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

![Resultado da execução de go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

O método de processamento de SVG nesta biblioteca ocorre da seguinte maneira:

1. O conteúdo do arquivo SVG é lido como uma string (ou incluído diretamente, como no exemplo acima).
2. Esse conteúdo é passado à função Data para ser convertido em uma string contendo a opção correspondente (opção -data).
3. O valor em bytes convertido é passado à função NewPhoto, retornando um ponteiro para a struct Img que representa uma imagem Tcl/Tk.
4. Ao passar pela função Image, o ponteiro para a struct Img é convertido em uma string com a opção -Image adicionada.
5. A razão pela qual o valor RAW da struct é convertido em string é viabilizar a criação do widget Label.

Arquivos ICO e PNG também são processados de maneira semelhante.

## Processamento de arquivos PNG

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

![Resultado da execução de go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

O processo de tratamento de um arquivo PNG é o seguinte:

1. O arquivo gopher.png embutido (embedded) é convertido em um tipo string contendo a opção.
2. Por meio da função NewPhoto, é convertido para o tipo \*Img.
3. Após ser convertido em uma string RAW pela função Image, é criado como um widget Label.

Arquivos ICO são processados da mesma forma, e a única diferença em relação ao formato SVG reside no modo de processamento interno da função Data.

A seguir, examina-se a natureza da referida "string contendo opção":

```go
type rawOption string
```

A string contendo opção mencionada anteriormente nada mais é do que uma string formatada.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

O método optionString é um método associado ao ponteiro Window que retorna uma string.

Por fim, examina-se brevemente a estrutura interna da função Data:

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

Ao observar o código, nota-se que, no caso de arquivos ICO ou PNG, é necessário um processo de encoding e decoding.
Nos demais casos, sem conversão especial, adiciona-se apenas a opção -data à string convertida para o tipo byte, indicando que se trata do resultado da função Data.

### Carregamento de imagens com o widget de menu

Ao adicionar um widget de menu ao exemplo de carregamento de PNG e ICO praticado anteriormente, é possível criar uma aplicação capaz de exibir as imagens desejadas.

Primeiro, examina-se um exemplo simples de widget de menu.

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

![Resultado da execução da barra de menu go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

Neste exemplo, foram configurados a criação da barra de menu e do menu, o destaque de caracteres (underline), a opção Command, o binding de atalhos de teclado e o tamanho inicial da janela da aplicação.

Agora, modifica-se a função Command especificada como GetOpenFile para construir um programa que carregue e exiba imagens.

O plano de implementação do programa é o seguinte:

1. Restringir a abertura apenas a arquivos PNG e ICO
2. Processar o arquivo selecionado na caixa de diálogo de arquivos (file dialog)
3. Implementar o widget para exibição da imagem

O código a seguir reflete esse plano:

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

![Resultado da execução do carregamento de imagem go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

O código acima funciona da seguinte maneira:

1. Verifica a extensão do arquivo com a função de comparação de strings do pacote strings
2. Utiliza o pacote os para abrir, ler e fechar o arquivo
3. A imagem lida é exibida como um widget Label

## Conclusão

Neste artigo, utilizando a biblioteca Tcl/Tk para a linguagem Go, foram abordados os seguintes tópicos:

1. Estrutura básica de uma aplicação GUI
2. Processamento de diversos formatos de imagem, como SVG, PNG e ICO
3. Packing de widgets e gerenciamento de layout
4. Estrutura de processamento de dados de imagem
5. Binding de atalhos de teclado e comandos de widget

Ao utilizar a linguagem Go em conjunto com Tcl/Tk, é possível desenvolver programas de GUI simples e práticos. Com base nisso, recomenda-se avançar para o desenvolvimento de aplicações GUI mais complexas.