---
id: 974f36e12dfcece861bfda1af9303980
author: Yunjin Lee
title: 'CGo Olmadan Go ile Tcl/Tk (modernc.org/tk9.0) GUI Uygulaması: Widget Yerleştirme ve Görüntü Oluşturma'
description: CGo bağımlılığı olmayan, çapraz platform bir kütüphane olan modernc.org/tk9.0 kullanılarak Go ortamında pencere oluşturma, düğme ve menü çubuğu bileşenlerinin yerleştirilmesi ve SVG/PNG/ICO görsellerinin işlenmesi gerçekleştirilmektedir.
language: tr
date: 2024-10-22T11:51:27.614782351Z
path: /blog/posts/creating-a-gui-with-tk-in-go-z004dd008
category: gui
lang_canonical:
    ko: https://blog.naver.com/bugaku/223629101405
---

Python'da Tkinter gibi bir GUI kütüphanesi varsayılan olarak yerleşik gelir.
Son zamanlarda Go dilinde de Tcl/Tk kullanılmasını sağlayan [CGo-Free, Cross Platform Tk Kütüphanesi](https://pkg.go.dev/modernc.org/tk9.0) geliştirilmiştir. Bugün bu kütüphanenin temel kullanımını inceleyeceğiz.

## Hello, Tk Oluşturma

Öncelikle basit bir 'Hello, TK!' örneğiyle başlayalım.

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

![hello-tk çalışma sonucu](/assets/images/go-tk-helloworld-svg-etc/go-tk-hello.png)

---

Yukarıdaki örnek kodu ve çalışma sonucunu ayrıntılı olarak inceleyelim.

Python'da Tk kullanma deneyimi olan okuyucular, pencere içine widget'ların paketlendiği veya doğrudan pencere altına widget'ların paketlendiği yapıyı anlayacaktır. Widget türüne bağlı olarak etiketler gibi öğeler bunun içine dahil edilir.

_Ipadx ve Ipady, Internal padding (iç dolgu) kelimelerinin kısaltmasıdır ve iç widget'ların boşluklarını ayarlar. Bu örnekte düğmenin boşlukları ayarlanmaktadır._

Bu kütüphanede bir Window yapısı bulunur ve App adlı değişken en üst düzey pencereyi yönetir. Bu değişken kütüphane içinde önceden tanımlanmıştır. Dolayısıyla tk.App.Wait()'i sonlandıran tk.App.Destroy() fonksiyonu en üst düzey pencereyi kapatma görevini üstlenir.

Şimdi GitLab'deki \_examples klasöründe bulunan birkaç örneğe bakalım.

## SVG Dosyalarını İşleme

Aşağıda, bir SVG dosyasının bir etiket (label) widget'ında gösterilmesine ilişkin bir örnek yer almaktadır.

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

![go-tk-svg çalışma sonucu](/assets/images/go-tk-helloworld-svg-etc/go-tk-svg.png)

Bu kütüphanede SVG'nin işlenme yöntemi şu şekildedir:

1. SVG dosyasının içeriği bir dize olarak okunur (veya yukarıdaki örnekte olduğu gibi doğrudan eklenir).
2. Bu içerik Data fonksiyonuna iletilerek seçenekleri içeren bir dizeye dönüştürülür (-data seçeneği).
3. Dönüştürülen bayt değerleri NewPhoto fonksiyonuna aktarılır ve Tcl/Tk görüntüsünü temsil eden Img yapısının işaretçisi döndürülür.
4. Image fonksiyonundan geçerken Img yapısının işaretçisi, -Image seçeneği eklenmiş bir dizeye dönüştürülür.
5. Yapının RAW değerini içeren bir dizeye dönüştürülmesinin nedeni, Label widget'ının oluşturulmasıdır.

ICO ve PNG dosyaları da benzer bir yöntemle işlenir.

## PNG Dosyalarını İşleme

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

![go-tk-png çalışma sonucu](/assets/images/go-tk-helloworld-svg-etc/go-tk-png.png)

PNG dosyasının işlenme süreci şu şekildedir:

1. Gömülü gopher.png, seçenekleri içeren dize türüne dönüştürülür.
2. NewPhoto fonksiyonu aracılığıyla *Img türüne dönüştürülür.
3. Image fonksiyonundan geçirildikten sonra RAW dizesine dönüştürülür ve ardından etiket widget'ı olarak oluşturulur.

ICO dosyası da aynı yöntemle işlenir; SVG formatıyla farkı yalnızca Data fonksiyonunun iç işleme yöntemindedir.

Burada "seçenekleri içeren dize"nin ne olduğunu inceleyelim:

```go
type rawOption string
```

Yukarıda sözü edilen seçenekleri içeren dize, basitçe biçimlendirilmiş bir dizedir.

```go
func (w *Window) optionString(_ *Window) string {
    return w.String()
}
```

optionString metodu, Window işaretçisi üzerindeki bir metottur ve bir dize döndürür.

Son olarak Data fonksiyonunun iç yapısına kısaca bakalım:

```go
func Data(val any) Opt {
    switch x := val.(type) {
    case []byte:
        switch {
        case bytes.HasPrefix(x, pngSig):
            // tamam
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

Koda bakıldığında, ICO veya PNG dosyaları için kodlama/çözme sürecinin gerekli olduğu görülmektedir.
Diğer durumlarda ise özel bir dönüşüm yapılmadan, bayt türüne dönüştürülmüş dizeye yalnızca -data seçeneği eklenerek bunun Data fonksiyonunun çıktısı olduğu belirtilir.

### Menü Widget'ı ile Görüntü Yükleme

Daha önce denediğimiz PNG ve ICO yükleme örneğine bir menü widget'ı eklenirse, istenen görüntüleri gösteren bir uygulama oluşturulabilir.

Öncelikle basit bir menü widget'ı örneğini inceleyelim.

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

![go-tk-menu-bar çalışma sonucu](/assets/images/go-tk-helloworld-svg-etc/go-tk-menu-bar.png)

Bu örnekte menü çubuğu ve menü oluşturma, harf vurgulama, Command seçeneği, kısayol tuşu bağlama ve uygulama penceresinin başlangıç boyutunun ayarlanması denenmiştir.

Şimdi GetOpenFile ile belirtilen Command fonksiyonunu değiştirerek, görüntüleri yükleyip gösteren bir program oluşturalım.

Program yazma planı şu şekildedir:

1. Yalnızca PNG ve ICO dosyalarının açılmasına izin verilmesi
2. Dosya iletişim kutusunda seçilen dosyanın işlenmesi
3. Görüntünün gösterilmesi için widget'ın uygulanması

Bu planı yansıtan kod aşağıdadır:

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

![go-tk-image-open çalışma sonucu](/assets/images/go-tk-helloworld-svg-etc/go-tk-image-open.png)

Yukarıdaki kod şu şekilde çalışır:

1. strings paketinin dize karşılaştırma fonksiyonuyla dosya uzantısı kontrol edilir
2. os paketi kullanılarak dosya açılır, okunur ve kapatılır
3. Okunan görüntü etiket widget'ı ile gösterilir

## Sonuç

Bu yazıda Go dilinin Tcl/Tk kütüphanesinden yararlanarak şu konuları ele aldık:

1. GUI uygulamasının temel yapısı
2. SVG, PNG, ICO gibi çeşitli görüntü formatlarının işlenmesi
3. Widget paketleme ve yerleşim yönetimi
4. Görüntü verisi işleme yapısı
5. Kısayol tuşu bağlama ve widget komutları

Go dili ile Tcl/Tk birlikte kullanıldığında basit ama kullanışlı GUI programları geliştirmek mümkündür. Bunun üzerine kurarak daha karmaşık GUI uygulamaları geliştirmeyi denemenizi öneririm.
