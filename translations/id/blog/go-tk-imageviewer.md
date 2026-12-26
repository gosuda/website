---
id: e55cbf5b5116abf3a5fc62c1af99e19b
author: Yunjin Lee
title: Implementasi Penampil Gambar Berbasis Daftar Multi-File dengan Go dan Tcl/Tk 9.0
description: Implementasi penampil gambar GUI yang mendukung pembukaan beberapa berkas gambar, pergantian pilihan, dan penghapusan item daftar dilakukan dengan menambahkan pengikatan perintah listbox Tcl dan penangan peristiwa virtual ke modernc.org/tk9.0.
language: id
date: 2024-11-19T11:51:05.279238471Z
path: /blog/posts/creating-a-image-viewer-with-tk-in-go-z279238471Z
category: gui
---

Pada postingan sebelumnya, kita telah secara singkat meninjau pustaka CGo-Free Tcl/Tk.
Kali ini, kita akan menerapkan contoh sebelumnya untuk membuat penampil gambar.

## Rencana Penampil Gambar

1. Penampil gambar pada pembahasan sebelumnya tidak memiliki fitur penghapusan gambar, sehingga semakin banyak gambar yang dimuat, ukuran jendela menjadi tidak cukup.
   Mari kita hapus label yang tidak digunakan.
2. Jika gambar-gambar akan didaftarkan dalam bentuk daftar pada penampil gambar, mari kita buat sebuah list.
3. Sebaiknya kita dapat memuat beberapa gambar sekaligus.
4. Kita juga akan mengimplementasikan fitur untuk mengeluarkan gambar yang tidak ingin dilihat dari daftar.
5. Mari kita buat fitur untuk memilih dan menampilkan gambar tertentu dari beberapa gambar.

## Pustaka Tcl/Tk 9.0 yang Telah Dimodifikasi

Pustaka yang ada sebelumnya kurang lengkap dalam implementasi Listbox, sehingga sulit untuk menampilkan daftar gambar.
Mari kita unduh pustaka yang telah dimodifikasi.
Jika Git CLI belum terpasang, Anda juga dapat mengunduhnya dalam bentuk tarball atau file zip.

```bash
git clone https://github.com/gg582/tk9.0
```

Pertama, mari kita lihat beberapa fitur yang telah ditambahkan.

Sebelum melihat fungsi-fungsi baru, mari kita pahami secara singkat struktur fungsi yang sudah ada melalui fungsi Destroy pada baris 1017 di tk.go.

```go
func Destroy(options ...Opt) {
	evalErr(fmt.Sprintf("destroy %s", collect(options...)))
}
```

Fungsi ini diimplementasikan dengan meneruskan aksi dalam bentuk skrip Tcl ke fungsi evalErr.
Artinya, untuk mengimplementasikan fitur yang diinginkan, cukup dengan meneruskan perintah dalam format skrip Tcl yang sesuai.

Sebagai contoh, mari kita implementasikan metode untuk menambahkan item ke Listbox.
Pertama, untuk scripting Tcl, mari kita lihat insert, salah satu perintah yang tersedia untuk listbox dalam manual resmi.

[insert 명령어](https://www.tcl.tk/man/tcl8.6/TkCmd/listbox.htm#M29)

Pada halaman penjelasan perintah insert, insert menyisipkan item-item yang terdaftar pada indeks tertentu.
Dengan demikian, untuk mengimplementasikannya, kita dapat menulis kode seperti berikut:

```go
func (l *ListboxWidget) AddItem(index int, items string) {
	evalErr(fmt.Sprintf("%s insert %d %s", l.fpath, index, items))
}
```

Sekarang kita sudah memahami prinsip implementasi secara umum, mari kita jelaskan fitur tambahan untuk Listbox.

### Daftar: Penyisipan/Penghapusan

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

Dalam program di atas, AddItem memasukkan item-item yang dipisahkan oleh spasi secara berurutan mulai dari indeks 0.
item1 sampai item3 masing-masing memiliki indeks 0, 1, dan 2.
Mari kita jalankan contoh ini untuk melihat cara kerja penghapusan item.

### Daftar: Mengambil Item yang Dipilih

Sekarang, mari kita ambil item-item yang dipilih pada Listbox dan periksa hasilnya.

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

Metode Selected mengambil indeks dari semua item yang dipilih pada Listbox saat ini.
Metode GetOne mengambil nilai item yang sesuai dengan indeks tersebut.
Hasilnya dapat dilihat pada keluaran di konsol.
Sebagai catatan, metode Get yang serupa menerima indeks awal dan akhir, lalu mengambil seluruh nilai item dalam rentang tersebut.

Berikutnya, mari kita ubah warna Listbox.

Pertama, mari kita lihat contoh berikut.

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

![색상 적용 결과](/assets/images/go-tk-imageviewer/listbox_color.png)

Seperti yang ditulis pada kode di atas, tinggi Listbox bertambah.
Selain itu, warna juga telah diterapkan dengan baik.
Di sini terdapat opsi yang mengatur warna khusus untuk item tertentu,
sehingga hanya baris pertama yang memiliki warna berbeda.

Selain itu, meskipun tidak terlalu besar perbedaannya, dengan metode Relief kita dapat mengubah gaya tepi widget di antara flat, groove, raise, ridge, solid, dan sunken.

## Contoh Penampil Gambar

Sekarang, mari kita buat penampil gambar dengan menggunakan widget yang telah dipelajari.
Contoh program adalah sebagai berikut.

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
    res := GetOpenFile(Multiple(true),Filetypes(extensions)) //다중 선택을 활성화하고 필터를 켭니다.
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
    //테마를 사용하고 싶을 때에는 테마 명과 경로를 지정해 줍니다.
    fileMenu := menubar.Menu()
    extensions = make([]FileType,0,1)
    extensions = append(extensions, FileType{ "Supported Images", []string {".png",".ico"}, "" } )
    //필터에 png와 ico를 넣어 줍니다.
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

![이미지 뷰어 실행 결과](/assets/images/go-tk-imageviewer/imageviewer.png)

Pada contoh ini, untuk menyederhanakan implementasi, semua widget gambar dibuat terlebih dahulu saat gambar dimuat,
dan pemeriksaan file duplikat tidak dilakukan.
Masalah yang disebutkan di atas dapat diperbaiki, dan Anda juga dapat mencoba mengubah tema dengan menggunakan metode DefaultTheme yang berada dalam komentar.
Silakan berlatih dengan membuat program yang telah memperbaiki bagian-bagian tersebut.

## Ringkasan

Pada artikel ini, kita telah mempelajari cara kerja pemanggilan perintah pada pustaka Tcl/Tk untuk bahasa Go,
dan membuat penampil gambar yang dilengkapi dengan Listbox.

1. Cara pemanggilan perintah pada pustaka Tcl/Tk
2. Cara menggunakan Listbox
3. Mengubah atribut widget Listbox
4. Membuat penampil gambar

Dengan cara yang sama, silakan mencoba memodifikasi pustaka lain, dan menulis program lengkap dengan fitur-fitur yang telah Anda tambahkan.
