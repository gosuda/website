---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implémentation d'une visionneuse d'images fondée sur une Listbox multi-fichiers avec Go et Tcl/Tk 9.0
description: Implémentation d'une visionneuse d'images GUI permettant l'ouverture de multiples fichiers image, le changement de sélection et la suppression d'entrées de liste par l'ajout de bindings pour la commande Tcl listbox et de gestionnaires d'événements virtuels à modernc.org/tk9.0.
language: fr
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

Dans la publication précédente, nous avons brièvement examiné la bibliothèque Tcl/Tk CGo-Free.
Dans le présent article, nous allons adapter l'exemple précédent afin de concevoir une visionneuse d'images.

## Planification de la visionneuse d'images

1. L'afficheur d'images présenté précédemment ne disposait d'aucune fonction de suppression, si bien que la taille de la fenêtre devenait insuffisante à mesure que plusieurs images étaient chargées.
   Il convient donc de supprimer les labels inutilisés.
2. Si l'afficheur d'images doit répertorier plusieurs images, il convient de créer une liste.
3. Il est préférable de permettre le chargement simultané de plusieurs images.
4. Il convient également d'implémenter le retrait de la liste des images que l'on ne souhaite plus consulter.
5. Il convient enfin de concevoir une fonctionnalité permettant de sélectionner et d'afficher une image particulière parmi plusieurs images.

## Bibliothèque Tcl/Tk 9.0 modifiée

Dans la bibliothèque d'origine, l'implémentation de Listbox est insuffisante pour permettre l'affichage d'une liste d'images.
Veuillez télécharger la bibliothèque modifiée.
Si Git CLI n'est pas installé, vous pouvez également la télécharger sous forme d'archive tarball ou de fichier zip.

```bash
git clone https://github.com/gg582/tk9.0
```

Examinons tout d'abord quelques-unes des fonctionnalités ajoutées.

Avant d'étudier les nouvelles fonctions, analysons brièvement la structure des fonctions existantes à travers la fonction Destroy située à la ligne 1017 du fichier tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Cette fonction est implémentée en transmettant une action au format de script Tcl à la fonction evalErr.
Cela signifie que, pour implémenter une fonctionnalité souhaitée, il suffit de transmettre la commande dans le format de script Tcl correspondant.

À titre d'exemple, implémentons une méthode permettant d'ajouter des éléments à une listbox.
Pour l'écriture du script Tcl, consultons d'abord dans le manuel officiel la commande insert, qui compte parmi les commandes utilisables avec listbox.

[commande insert](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Selon la page de description de la commande insert, celle-ci insère les éléments énumérés à un index déterminé.
Par conséquent, pour implémenter cette fonctionnalité,

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

un code tel que celui-ci peut être rédigé.

Maintenant que le principe général d'implémentation est compris, présentons les fonctionnalités supplémentaires destinées à Listbox.

### Liste : insertion et suppression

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

Dans le programme ci-dessus, AddItem insère successivement, à partir de l'index 0, différents éléments séparés par des espaces.
item1 à item3 reçoivent respectivement les index 0, 1 et 2.
Exécutez l'exemple pour observer le fonctionnement de la suppression d'éléments.

### Liste : récupération des éléments sélectionnés

Récupérons à présent les éléments sélectionnés dans la Listbox afin de les vérifier.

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

La méthode Selected récupère les index de tous les éléments actuellement sélectionnés dans la Listbox.
La méthode GetOne récupère la valeur de l'élément correspondant à l'index spécifié.
Le résultat affiché dans la console permet de le constater.
À titre informatif, la méthode similaire Get accepte un index de début et un index de fin afin de récupérer les valeurs de l'ensemble des éléments compris dans cet intervalle.

Modifions ensuite la couleur de la listbox.

Examinons d'abord l'exemple ci-dessous.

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

![Résultat de l'application des couleurs](/assets/images/go-tk-imageviewer/listbox_color.png)

Conformément au code rédigé ci-dessus, la hauteur a augmenté.
On constate également que les couleurs ont été appliquées correctement.
Dans la mesure où une option permettant d'attribuer une couleur différente à un élément spécifique a été définie, on observe que seule la première ligne présente une coloration distincte.

En outre, bien que la différence soit mineure, l'utilisation de la méthode Relief permet de modifier le style de bordure du widget parmi flat, groove, raise, ridge, solid et sunken.

## Exemple de visionneuse d'images

Concevoir une visionneuse d'images à l'aide du widget étudié précédemment constitue l'étape suivante.
Le programme d'exemple est le suivant.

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) // Active la sélection multiple et active le filtre.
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
    // Lorsque vous souhaitez utiliser un thème, indiquez le nom et le chemin du thème.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    // Ajoute png et ico au filtre.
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

![Résultat de l'exécution de la visionneuse d'images](/assets/images/go-tk-imageviewer/imageviewer.png)

Dans cet exemple, afin de simplifier l'implémentation, l'ensemble des widgets image sont créés à l'avance lors du chargement, et les fichiers en double ne sont pas vérifiés.
Il est possible de corriger les limitations mentionnées précédemment, ainsi que de modifier le thème en utilisant la méthode DefaultTheme qui figure en commentaire.
Nous vous invitons à vous exercer en développant un nouveau programme qui améliore ces différents aspects.

## Conclusion

Dans le présent article, nous avons étudié le fonctionnement des appels de commandes de la bibliothèque Tcl/Tk pour le langage Go et conçu une visionneuse d'images dotée d'une listbox.

1. Méthode d'appel des commandes de la bibliothèque Tcl/Tk
2. Utilisation de la listbox
3. Modification des propriétés du widget listbox
4. Écriture d'une visionneuse d'images

Nous vous encourageons à tenter de modifier d'autres bibliothèques selon la même démarche et à élaborer un programme complet tirant parti des fonctionnalités ajoutées.
