---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Hub MCP Lokal untuk Klien AI Web'
description: Sebuah server MCP berbasis Go (gosuda.org/webjjonku) yang menghubungkan repositori lokal dan lingkungan shell ke Gemini Web, ChatGPT Web, dan klien HTTP MCP melalui satu endpoint persisten.
language: id
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web dan ChatGPT Web mengharapkan satu endpoint HTTPS yang stabil dan tetap. Pekerjaan perangkat lunak lokal jarang statis; engineer terus berpindah antar repositori, branch, dan lingkungan shell. Sebagian besar alat Model Context Protocol (MCP) lokal memaksa penggunaan server terpisah untuk setiap codebase atau konfigurasi ulang konektor yang berulang setiap kali fokus berpindah. `gosuda.org/webjjonku` menghilangkan hambatan tersebut dengan satu binary Go yang memisahkan server persisten dari direktori proyek individual. Alat ini tidak memerlukan otomatisasi browser.

Setiap profil (`work`, `personal`, atau `default`) menjalankan satu Hub latar belakang yang didaftarkan sekali di klien MCP Anda. Di tab terminal mana pun, `webjjonku up` melampirkan direktori saat ini melalui IPC lokal dan mengirimkan snapshot dalam memori dari lingkungan shell ambient-nya (`direnv`, `mise`, `AWS_PROFILE`, dan konfigurasi lokal serupa). Beberapa repositori dapat berbagi satu endpoint melalui alias direktori seperti `api/` dan `web/`. Chat yang terpisah mempertahankan pilihan proyek yang independen serta worktree Git terpisah (detached) yang bersifat opsional. Menekan `Ctrl-C` melepaskan folder tersebut dan langsung membuang snapshot lingkungannya, sementara mount yang berdampingan tetap tidak tersentuh.

```bash
# Terminal 1: lampirkan repositori API di bawah profil work
cd ~/work/api && webjjonku up --profile work --name api

# Terminal 2: lampirkan repositori web ke Hub yang sama
cd ~/work/web && webjjonku up --profile work --name web
```

## Akses Jarak Jauh dan Isolasi

Socket loopback tidak dapat dijangkau dari klien web hosted, sehingga `webjjonku` mengekspos Hub melalui HTTPS dengan tiga mode transport. Dengan Portal (`--tunnel portal`), setiap profil menerima origin HTTPS khusus yang diamankan dengan autentikasi OAuth 2.1 atau Bearer, dan hostname yang ditetapkan tetap bertahan setelah restart tanpa server eksternal apa pun. Tim yang mengoperasikan domain sendiri dapat menjalankan `webjjonku relay` di belakang Caddy, Nginx, Fly.io, atau Cloud Run; mode relay melayani endpoint OAuth atau Bearer standar serta URL Magic Link untuk konektor kustom tanpa autentikasi. Jika Caddy, Nginx, atau Tailscale Serve sudah melakukan terminasi TLS untuk layanan lokal, meneruskan subpath secara langsung ke Hub sudah memadai.

Profil memisahkan port, kredensial, catatan persisten, log audit, dan email commit Git yang diizinkan. Dengan menempatkan file `.webjjonku-profile` di direktori induk, setiap repositori bertingkat dapat mewarisi profil yang tepat secara otomatis. Sebelum alat apa pun dijalankan, Hub menerapkan kebijakan read-only, shell, dan Git push sekaligus membatasi akses file hanya pada direktori yang dilampirkan. Token sensitif mengalami redaksi sebelum respons meninggalkan host, dan log aktivitas ringkas dialirkan langsung ke tab terminal asal. Redaksi output tidak pernah menjadi pengganti kontrol akses, jadi lampirkan hanya direktori dan lingkungan yang memang ingin Anda ekspos.

## Alat dan Instalasi

Hub mengekspos 32 alat engineering: pencarian lintas repositori, edit atomik ber-tag baris yang divalidasi sebelum penulisan, diagnostik language-server inline, checkpoint diff Git, dan artifact spilling yang mencegah output perintah yang verbose menjenuhkan konteks model. Arsip prebuilt untuk Linux, macOS, dan Windows tersedia di [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Untuk mengompilasi dari source, instal Go 1.27.5 atau yang lebih baru dan jalankan sesi read-only terbatas:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Dokumentasi

- **Repositori GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Panduan Memulai**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Panduan System Prompt**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Arsitektur dan Keamanan**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Alat dan Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Referensi CLI dan Relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
