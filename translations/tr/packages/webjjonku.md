---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Web AI İstemcileri için Yerel MCP Hub'
description: Yerel depoları ve kabuk ortamlarını tek bir kalıcı uç nokta üzerinden Gemini Web, ChatGPT Web ve HTTP MCP istemcilerine bağlayan bir Go MCP sunucusu (gosuda.org/webjjonku).
language: tr
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web ve ChatGPT Web, tek ve kararlı bir HTTPS uç noktası bekler. Yerel yazılım çalışmaları nadiren durağandır; mühendisler sürekli olarak depolar, dallar ve kabuk ortamları arasında geçiş yapar. Çoğu yerel Model Context Protocol (MCP) aracı, odak değiştiğinde her kod tabanı için ayrı bir sunucu veya tekrarlayan bağlayıcı yeniden yapılandırması gerektirir. `gosuda.org/webjjonku`, kalıcı sunucuyu bireysel proje dizinlerinden ayıran tek bir Go ikili dosyasıyla bu sürtünmeyi ortadan kaldırır. Tarayıcı otomasyonu gerektirmez.

Her profil (`work`, `personal` veya `default`) MCP istemcinizde bir kez kaydedilen tek bir arka plan Hub'ı çalıştırır. Herhangi bir terminal sekmesinde `webjjonku up` komutu, geçerli dizini yerel IPC üzerinden bağlar ve ortam kabuğunun bellek içi bir anlık görüntüsünü (`direnv`, `mise`, `AWS_PROFILE` ve benzeri yerel yapılandırmalar) iletir. Birkaç depo, `api/` ve `web/` gibi dizin takma adları aracılığıyla tek bir uç noktayı paylaşabilir. Ayrı sohbetler, bağımsız proje seçimlerini ve isteğe bağlı ayrılmış Git worktree'lerini korur. `Ctrl-C` tuşlarına basmak, o klasörü ayırır ve ortam anlık görüntüsünü hemen siler; bitişik bağlantılar ise etkilenmez.

```bash
# Terminal 1: API deposunu work profili altında bağlayın
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: web deposunu aynı Hub'a bağlayın
cd ~/work/web && webjjonku up --profile work --name web
```

## Uzaktan Erişim ve Yalıtım

Loopback soketleri barındırılan web istemcileri tarafından erişilemez durumda kaldığından, `webjjonku` Hub'ı üç taşıma modu aracılığıyla HTTPS üzerinden sunar. Portal (`--tunnel portal`) ile her profil, OAuth 2.1 veya Bearer kimlik doğrulamasıyla korunan özel bir HTTPS kaynağı alır ve atanan ana bilgisayar adı, harici bir sunucuya ihtiyaç duymadan yeniden başlatmalar boyunca korunur. Kendi alan adını işleten ekipler, `webjjonku relay` komutunu Caddy, Nginx, Fly.io veya Cloud Run arkasında çalıştırabilir; relay modu, kimlik doğrulamasız özel bağlayıcılar için Magic Link URL'lerinin yanı sıra standart OAuth veya Bearer uç noktalarını da sunar. Caddy, Nginx veya Tailscale Serve yerel hizmetler için zaten TLS sonlandırması yapıyorsa, bir alt yolu doğrudan Hub'a yönlendirmek yeterlidir.

Profiller; bağlantı noktalarını, kimlik bilgilerini, kalıcı notları, denetim günlüklerini ve izin verilen Git commit e-posta adreslerini birbirinden ayırır. Üst dizine bir `.webjjonku-profile` dosyası yerleştirmek, iç içe geçmiş her deponun doğru profili otomatik olarak devralmasını sağlar. Herhangi bir araç çalışmadan önce Hub; salt okunur, kabuk ve Git push politikalarını uygular ve dosya erişimini bağlı dizinlerle sınırlar. Hassas belirteçler, yanıtlar ana bilgisayardan ayrılmadan önce gizlenir ve kompakt etkinlik günlükleri doğrudan kaynak terminal sekmesine akıtılır. Çıktı gizleme, erişim kontrolünün yerini asla tutmaz; bu nedenle yalnızca açığa çıkarmayı amaçladığınız dizinleri ve ortamları bağlayın.

## Araçlar ve Kurulum

Hub, 32 mühendislik aracı sunar: depolar arası arama, yazmadan önce doğrulanan satır etiketli atomik düzenlemeler, satır içi dil sunucusu tanılamaları, Git diff kontrol noktaları ve ayrıntılı komut çıktılarının model bağlamını doldurmasını önleyen artefakt taşırma. Linux, macOS ve Windows için hazır arşivlere [GitHub Releases](https://github.com/gosuda/webjjonku/releases) adresinden ulaşılabilir. Kaynaktan derlemek için Go 1.27.5 veya daha yeni bir sürümü kurun ve kısıtlı salt okunur bir oturum başlatın:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokümantasyon

- **GitHub Deposu**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Başlangıç**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Sistem İstemi Kılavuzu**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Mimari ve Güvenlik**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Araçlar ve Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **CLI ve Relay Referansı**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
