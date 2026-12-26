---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: Yerel hizmetleri dış ağlara aktaran uçtan uca şifreli açık röle'
description: Bu metin, kamuya açık bir IP adresi veya bulut altyapısı yapılandırması gerektirmeden, yerel bir sunucuyu uçtan uca şifrelenmiş (E2EE) açık bir aktarma ağı üzerinden dış internete açan Portal mimarisini açıklamaktadır.
language: tr
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## Yapay Zekâ ve Web Siteleri

Codex, Gemini, Claude Code gibi yapay zekâ kodlama asistanlarının ortaya çıkışı, web sitesi geliştirmenin paradigmasını tamamen değiştirmektedir. Geçmişte birkaç kişiden onlarca kişiye kadar uzanan bir ekibin iş bölümü yaparak hizmet verebildiği web siteleri, artık tek bir yaratıcı tarafından tek başına tamamlanabilir hale gelmiştir. Bu durum, webin artık büyük kuruluşların tekeli olmaktan çıkıp yaratıcı bireylerin alanına doğru evrildiğini göstermektedir.

Yapay zekâ, programlamanın önündeki engelleri alçaltmış ve fikri olan herkesin kendi hizmetini doğrudan geliştirebileceği bir dönemi açmıştır. Ancak web geliştirmek ile bunu dünyaya açmak arasında hâlâ büyük bir uçurum bulunmaktadır. Bu, teknik bir sınırlılıktan değil, günümüz web yapısının yarattığı yapay bir engelden kaynaklanmaktadır.

## Merkezileşmiş Web Ortamı

Günümüz web ortamı, World Wide Web adından farklı olarak aşırı derecede merkezileşmiştir. Büyük platformlar, genel erişimli IP ve alan adı sistemlerini tekelleştirmekte; erişilebilirlik ve kolaylık gerekçesiyle bireylerin özgürce barındırma yapmasını kısıtlamaktadır.

Bu yapı içinde yaratıcıların çoğu, alan adı ve altyapı engelleri karşısında durmak zorunda kalmaktadır. Web sitesi oluşturabilirler, ancak onu dünyaya gösteremezler. Sonuç olarak birey, büyük platform çerçevesinde yalnızca içerik tüketmekle yetinmekte ve kendi fikrini doğrudan barındırıp işletebilme hakkını güvence altına alamamaktadır.

## Portal: Localhost'a Erişim İçin Herkese Açık Açık Aktarıcı (Public Open Relay To Access Localhost)

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) tam olarak bu sorun bilincinden yola çıkmaktadır. Herkes kendi bilgisayarında çalıştırdığı bir hizmeti dünyayla bağlayabilseydi, dünya nasıl değişirdi? Portal, yerel ortamı doğrudan webe bağlayarak bireylerin kendi hizmetlerini kolayca yayımlayabilmesini sağlar. Bu amaçla Portal aşağıdaki özelliklere sahiptir:

1. Portal, webde barındırma ile içerik üretimini birbirinden ayırır. Burada ana sunucu (host) artık bir platform işletmecisi değil, bireyin içeriğini aktaran bir iletici olarak işlev görür. İçeriğin öznesi her zaman bireydir; Portal yalnızca uçtan uca şifrelenmiş bağlantıyı aktarır, bireyin verilerini saklamaz veya denetlemez. Bu, hizmetin sahipliği ile gelir paylaşım yapısının tamamen yaratıcıya ait olduğu anlamına gelmektedir.

2. Portal herkes tarafından kolayca kullanılabilir. Uygulama geliştiricilerinin Portal üzerinden yayımlama yapabilmek için ayrı ve karmaşık bulut yapılandırmalarına ya da sunucu altyapısı bilgisine ihtiyacı yoktur. SDK'yı içe aktarıp birkaç satır kod eklemek yeterlidir; böylece yerel sunucunuz, dünyanın her yerinden erişilebilen genel bir hizmete dönüşür.

3. Portal, belirli bir merkezi sunucu veya yönetici tarafından denetlenmeyen, tamamen açık kaynaklı bir projedir. Genel IP adresine sahip herkes, Portal örneğini kendisi dağıtarak diğer yaratıcıların içeriklerini aktarmasına izin verebilir. Yaratıcılar, güvendikleri bir Portal'ı serbestçe seçebilir ya da kendi Portal düğümlerini doğrudan işletebilirler.

## YouTube ve Web

Günümüz webinin merkezileşmesi incelendiğinde YouTube önemli bir ders sunmaktadır. Geçmişte yayıncılık sektörü, içerik üretimini ve dağıtımını birlikte tekelinde tutan merkezi bir modeldi. Ancak YouTube, içerik üretimi alanını bireylere açarak milyonlarca yaratıcının katıldığı, benzeri görülmemiş ölçekte bir ekosistem oluşturmuştur. Artık herkes tek bir kamerayla bir yayın kuruluşuna dönüşebilmekte; içeriğin çeşitliliği, hızı ve ölçeği bakımından geleneksel yayın sistemi YouTube'a ayak uyduramaz hale gelmiştir.

Portal, bu devrimi web barındırma alanına genişletmektedir. Büyük bulut ve platformların tekelinde olan dünyada, dünyaya açılma yetkisini bireylere geri vererek webin üretimini ve dağıtımını tamamen özgür kılacaktır.
