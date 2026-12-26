---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'Implementasi GUI Tcl/Tk tanpa CGo di Go (modernc.org/tk9.0): Pengemasan Widget dan Rendering Gambar'
description: Implementasi pembuatan jendela, penataan widget tombol/menu bar (packing), serta rendering citra SVG/PNG/ICO di Go dengan menggunakan pustaka lintas platform modernc.org/tk9.0 yang tidak memiliki ketergantungan CGo.
language: id
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python memiliki pustaka GUI bawaan seperti Tkinter.
Baru-baru ini, untuk bahasa Go juga telah dikembangkan [CGo-Free, Cross Platform Tk 라이브러리](https://pkg.go.dev/modernc.org/tk9.0) yang memungkinkan penggunaan Tcl/Tk. Hari ini kita akan meninjau penggunaan dasarnya.

## Membuat Hello, Tk

Pertama, mari mulai dengan contoh sederhana 'Hello, TK!'.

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

![hello-tk 실행 결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Mari kita tinjau secara rinci kode contoh di atas dan hasil eksekusinya.

Bagi Anda yang pernah menggunakan Tk di Python, tentu Anda memahami struktur di mana widget dikemas (packed) di dalam jendela atau langsung di bawah jendela. Bergantung pada jenis widget, label dan elemen lain dapat termasuk di dalamnya.

_Ipadx dan Ipady merupakan singkatan dari Internal padding, yang mengatur ruang kosong pada bagian dalam widget. Dalam contoh ini, ruang kosong pada tombol yang disesuaikan._

Pustaka ini memiliki struktur Window, dan variabel App mengelola jendela tingkat teratas. Variabel ini telah didefinisikan sebelumnya di dalam pustaka. Oleh karena itu, fungsi tk.App.Destroy() yang mengakhiri tk.App.Wait() berperan untuk menutup jendela tingkat teratas.

Sekarang mari kita tinjau beberapa contoh yang terdapat di folder \_examples pada GitLab.

## Memproses File SVG

Berikut adalah contoh yang menampilkan file SVG pada widget label.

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

![go-tk-svg 실행 결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Cara pustaka ini memproses SVG adalah sebagai berikut:

1. Isi file SVG dibaca sebagai string (atau disertakan langsung seperti pada contoh di atas).
2. Isi tersebut diteruskan ke fungsi Data untuk diubah menjadi string yang berisi opsi (opsi -data).
3. Byte yang telah diubah diteruskan ke fungsi NewPhoto, yang mengembalikan pointer struktur Img yang merepresentasikan gambar Tcl/Tk.
4. Saat melewati fungsi Image, pointer struktur Img diubah menjadi string dengan opsi -Image yang ditambahkan.
5. Alasan struktur diubah menjadi string yang berisi nilai RAW adalah untuk pembuatan widget Label.

File ICO dan PNG juga diproses dengan cara yang serupa.

## Memproses File PNG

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

![go-tk-png 실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

Proses pengolahan file PNG adalah sebagai berikut:

1. Mengubah gopher.png yang di-embed menjadi tipe string yang berisi opsi.
2. Mengubahnya menjadi tipe \*Img melalui fungsi NewPhoto.
3. Setelah melewati fungsi Image dan diubah menjadi string RAW, widget label dibuat.

File ICO diproses dengan cara yang sama, dan perbedaannya dengan format SVG hanya terletak pada cara pemrosesan di dalam fungsi Data.

Di sini kita akan meninjau hakikat "string yang berisi opsi":

```go
type rawOption string
```

String yang berisi opsi seperti yang disebutkan sebelumnya hanyalah string yang telah diformat.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

Metode optionString adalah metode untuk pointer Window, dan mengembalikan sebuah string.

Terakhir, mari kita tinjau secara singkat struktur internal fungsi Data:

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

Dari kode tersebut terlihat bahwa untuk file ICO atau PNG diperlukan proses encoding/decoding.
Untuk kasus lainnya, tanpa konversi khusus, hanya opsi -data yang ditambahkan pada string yang telah diubah menjadi tipe byte, untuk menandai bahwa itu adalah hasil dari fungsi Data.

### Memuat Gambar dengan Widget Menu

Dengan menambahkan widget menu pada contoh pemuatan PNG dan ICO yang telah kita latih sebelumnya, kita dapat membuat aplikasi yang menampilkan gambar yang diperlukan.

Pertama, mari kita tinjau contoh widget menu sederhana.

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

![go-tk-메뉴바-실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

Dalam contoh ini, kita telah mencoba membuat menu bar dan menu, penekanan huruf, opsi Command, pengikatan pintasan keyboard, serta pengaturan ukuran awal jendela aplikasi.

Selanjutnya, mari kita ubah fungsi Command yang ditentukan pada GetOpenFile agar membuat program yang memuat dan menampilkan gambar.

Rencana penulisan program adalah sebagai berikut:

1. Membatasi agar hanya file PNG dan ICO yang dapat dibuka
2. Memproses file yang dipilih pada dialog file
3. Mengimplementasikan widget untuk menampilkan gambar

Berikut adalah kode yang mencerminkan rencana tersebut:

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

![go-tk-이미지-불러오기-실행결과](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Kode di atas bekerja dengan cara berikut:

1. Memeriksa ekstensi file menggunakan fungsi perbandingan string dari paket strings
2. Membuka, membaca, lalu menutup file menggunakan paket os
3. Gambar yang dibaca ditampilkan dengan widget label

## Ringkasan

Dalam tulisan ini, kita telah membahas hal-hal berikut dengan memanfaatkan pustaka Tcl/Tk pada bahasa Go:

1. Struktur dasar aplikasi GUI
2. Pemrosesan berbagai format gambar seperti SVG, PNG, dan ICO
3. Pengemasan widget dan pengelolaan tata letak
4. Struktur pemrosesan data gambar
5. Pengikatan pintasan keyboard dan perintah widget

Dengan menggunakan Go bersama Tcl/Tk, Anda dapat membuat program GUI yang sederhana namun praktis. Berdasarkan hal tersebut, silakan mencoba mengembangkan aplikasi GUI yang lebih kompleks.
