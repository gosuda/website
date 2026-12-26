---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implémentation d''une GUI Go Tcl/Tk sans CGo (modernc.org/tk9.0) : packing de widgets et rendu d''images'
description: Implémentation de la création de fenêtres, du packing de widgets de boutons et de barres de menu, ainsi que du rendu d'images SVG/PNG/ICO en Go à l'aide de la bibliothèque multiplateforme modernc.org/tk9.0 sans dépendance CGo.
language: fr
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python intègre nativement une bibliothèque GUI telle que Tkinter.
Récemment, une [bibliothèque Tk multiplateforme sans CGo](https://pkg.go.dev/modernc.org/tk9.0) a été développée afin de permettre l'utilisation de Tcl/Tk avec le langage Go. Nous examinerons aujourd'hui son utilisation fondamentale.

## Création de Hello, Tk

Commençons tout d'abord par un exemple simple intitulé 'Hello, TK!'.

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

![Résultat d'exécution de hello-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Examinons en détail le code d'exemple ci-dessus ainsi que son résultat d'exécution.

Toute personne ayant déjà utilisé Tk en Python comprendra l'architecture selon laquelle un widget est intégré par packing à l'intérieur d'une fenêtre ou directement sous celle-ci. Selon le type de widget, des éléments tels que des labels y sont inclus.

_Ipadx et Ipady sont les abréviations de Internal padding et permettent de régler les marges internes des widgets. Dans cet exemple, les marges du bouton sont ajustées._

Cette bibliothèque dispose d'une struct Window, et une variable nommée App gère la fenêtre de niveau supérieur. Celle-ci est prédéfinie au sein de la bibliothèque. Par conséquent, la fonction tk.App.Destroy(), qui met fin à tk.App.Wait(), a pour rôle de fermer la fenêtre de niveau supérieur.

Examinons à présent quelques exemples présents dans le répertoire \_examples sur GitLab.

## Traitement des fichiers SVG

Voici un exemple permettant d'afficher un fichier SVG dans un widget label.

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

![Résultat d'exécution de go-tk-svg](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

La méthode de traitement des fichiers SVG dans cette bibliothèque est la suivante :

1. Les données du fichier SVG sont lues sous forme de chaîne de caractères (ou intégrées directement comme dans l'exemple ci-dessus).
2. Ce contenu est transmis à la fonction Data afin d'être converti en une chaîne contenant des options (option -data).
3. Les octets convertis sont transmis à la fonction NewPhoto, qui renvoie un pointer vers une struct Img représentant l'image Tcl/Tk.
4. En passant par la fonction Image, le pointer de la struct Img est converti en une chaîne à laquelle l'option -Image est ajoutée.
5. La conversion en une chaîne contenant la valeur RAW de la struct vise à permettre la création du widget Label.

Les fichiers ICO et PNG sont traités de manière similaire.

## Traitement des fichiers PNG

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

![Résultat d'exécution de go-tk-png](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Le processus de traitement d'un fichier PNG est le suivant :

1. Le fichier gopher.png intégré est converti en un type de chaîne contenant des options.
2. Il est converti en type \*Img par le biais de la fonction NewPhoto.
3. Après avoir été converti en chaîne RAW via la fonction Image, il est instancié en tant que widget label.

Les fichiers ICO sont traités de la même manière, la seule différence par rapport au format SVG résidant dans le traitement interne effectué par la fonction Data.

Examinons à présent la nature exacte de cette « chaîne contenant des options » :

```go
type rawOption string
```

La chaîne contenant des options mentionnée précédemment n'est en réalité qu'une simple chaîne formatée.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

La méthode optionString est une méthode définie sur un pointer Window qui renvoie une chaîne de caractères.

Enfin, examinons brièvement la structure interne de la fonction Data :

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

À la lecture du code, on constate que les fichiers ICO et PNG nécessitent un processus d'encodage et de décodage.
Dans les autres cas, aucune conversion particulière n'est effectuée : seule l'option -data est ajoutée à la chaîne convertie en octets afin d'indiquer qu'il s'agit du résultat de la fonction Data.

### Chargement d'images à l'aide du widget de menu

En ajoutant un widget de menu aux exemples de chargement PNG et ICO étudiés précédemment, il est possible de créer une application capable d'afficher les images requises.

Examinons d'abord un exemple simple de widget de menu.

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

![Résultat d'exécution de la barre de menu go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

Dans cet exemple, nous avons procédé à la création d'une barre de menu et d'un menu, à la mise en évidence de caractères, à la configuration de l'option Command, à l'association de raccourcis clavier ainsi qu'à la définition de la taille initiale de la fenêtre de l'application.

Modifions à présent la fonction Command assignée à GetOpenFile afin de créer un programme permettant de charger et d'afficher une image.

Le plan de conception du programme est le suivant :

1. Restreindre l'ouverture aux seuls fichiers PNG et ICO
2. Traiter le fichier sélectionné dans la boîte de dialogue de fichiers
3. Implémenter le widget destiné à l'affichage de l'image

Voici le code reflétant ce plan :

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

![Résultat d'exécution du chargement d'image go-tk](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Le code ci-dessus fonctionne de la manière suivante :

1. Il vérifie l'extension du fichier à l'aide de la fonction de comparaison de chaînes du package strings
2. Il ouvre, lit, puis ferme le fichier en utilisant le package os
3. L'image lue est affichée au moyen d'un widget label

## Synthèse

Dans cet article, nous avons abordé les points suivants à l'aide de la bibliothèque Tcl/Tk pour le langage Go :

1. Architecture fondamentale d'une application GUI
2. Traitement de divers formats d'image tels que SVG, PNG et ICO
3. Packing de widgets et gestion de la mise en page
4. Structure de traitement des données d'image
5. Association de raccourcis clavier et commandes de widgets

L'association du langage Go et de Tcl/Tk permet de concevoir des programmes GUI à la fois simples et fonctionnels. Nous vous invitons à vous appuyer sur ces bases pour entreprendre le développement d'applications GUI plus complexes.