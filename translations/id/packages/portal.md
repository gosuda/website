---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: Relai Terbuka Terenkripsi Ujung-ke-Ujung yang Meneruskan Layanan Lokal ke Jaringan Eksternal'
description: Dokumen ini menjelaskan arsitektur Portal yang memaparkan server lokal ke internet publik melalui jaringan relay terbuka yang terenkripsi secara end-to-end (E2EE), tanpa memerlukan IP publik atau konfigurasi infrastruktur cloud.
language: id
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI dan Situs Web

Kemunculan asisten kode AI seperti Codex, Gemini, Claude Code, dan lainnya sedang mengubah paradigma pembuatan situs web secara menyeluruh. Dahulu, situs web yang untuk dapat dilayani membutuhkan pembagian kerja di antara beberapa hingga puluhan orang, tetapi kini satu orang kreator dapat menyelesaikannya sendiri. Hal ini berarti bahwa web tidak lagi menjadi milik eksklusif organisasi besar, melainkan berkembang menjadi ranah individu yang kreatif.

AI menurunkan hambatan dalam pemrograman dan membuka era ketika siapa pun yang memiliki ide dapat langsung membuat layanannya sendiri. Namun, masih terdapat jurang yang besar antara membangun web dan mempublikasikannya kepada dunia. Hal ini bukan disebabkan oleh keterbatasan teknologi, melainkan oleh hambatan buatan yang diciptakan oleh struktur web modern.

## Lingkungan Web yang Tersentralisasi

Lingkungan web modern, berbeda dengan namanya World Wide Web, sangat tersentralisasi. Platform-platform raksasa memonopoli sistem IP publik dan domain, serta membatasi hosting bebas oleh individu dengan dalih kemudahan akses dan kenyamanan.

Dalam struktur seperti ini, sebagian besar kreator terhenti di hadapan hambatan domain dan infrastruktur. Mereka dapat membuat situs web, tetapi tidak dapat menunjukkannya kepada dunia. Akibatnya, individu hanya sebatas mengonsumsi konten di dalam kerangka platform raksasa, dan tidak memperoleh jaminan atas hak untuk menghosting serta mengoperasikan ide mereka sendiri secara langsung.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) berangkat tepat dari kesadaran akan permasalahan ini. Bagaimana jadinya dunia jika setiap orang dapat menghubungkan layanan yang dijalankan di komputernya sendiri dengan dunia? Portal menghubungkan lingkungan lokal langsung ke web, sehingga individu dapat dengan mudah menerapkan layanan mereka sendiri. Untuk tujuan ini, Portal memiliki karakteristik sebagai berikut.

1. Portal memisahkan hosting web dari pembuatan konten. Di sini, host tidak lagi berfungsi sebagai operator platform, melainkan hanya sebagai perantara yang menyalurkan konten individu. Subjek konten selalu individu, dan Portal hanya meneruskan koneksi terenkripsi secara end-to-end, tanpa menyimpan atau mengendalikan data individu. Hal ini berarti bahwa kepemilikan layanan dan struktur imbalan sepenuhnya menjadi milik kreator.

2. Portal dapat digunakan dengan mudah oleh siapa pun. Pengembang aplikasi tidak memerlukan pengetahuan konfigurasi cloud yang rumit atau infrastruktur server untuk menerapkan aplikasi ke Portal. Cukup dengan mengimpor SDK dan menambahkan beberapa baris kode, server lokal mereka akan langsung diperluas menjadi layanan publik yang dapat diakses dari mana saja di dunia.

3. Portal adalah proyek open source sepenuhnya yang tidak dikendalikan oleh server pusat atau administrator tertentu. Siapa pun yang memiliki IP publik dapat menerapkan instance Portal sendiri dan mengizinkannya meneruskan konten kreator lain. Kreator dapat memilih Portal yang mereka percaya secara bebas, atau mengoperasikan node Portal mereka sendiri.

## YouTube dan Web

Dalam mengkaji sentralisasi web modern, YouTube memberikan pelajaran penting. Dahulu, industri penyiaran merupakan model tersentralisasi yang memonopoli produksi sekaligus distribusi konten. Namun, YouTube membuka ranah produksi konten kepada individu, sehingga menciptakan ekosistem berskala tanpa preseden yang melibatkan jutaan kreator. Setiap orang dapat menjadi stasiun penyiaran hanya dengan satu kamera, dan dalam hal keberagaman, kecepatan, serta skala konten, sistem penyiaran konvensional tidak mampu lagi menandingi YouTube.

Portal memperluas revolusi ini ke ranah hosting web. Dengan mengembalikan hak untuk mempublikasikan kepada dunia, yang sebelumnya dikuasai oleh raksasa cloud dan platform, kepada individu, Portal akan membuat penciptaan dan distribusi web sepenuhnya bebas.
