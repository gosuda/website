---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: Локален MCP Hub за Web AI клиенти'
description: Go MCP сървър (gosuda.org/webjjonku), който прикачва локални хранилища и shell среди към Gemini Web, ChatGPT Web и HTTP MCP клиенти чрез една постоянна крайна точка.
language: bg
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web и ChatGPT Web изискват единна, стабилна HTTPS крайна точка. Локалната софтуерна работа рядко е статична; инженерите непрекъснато се движат между хранилища, клонове и shell среди. Повечето локални инструменти за Model Context Protocol (MCP) изискват отделен сървър за всяка кодова база или повторно конфигуриране на конектора при всяка смяна на фокуса. `gosuda.org/webjjonku` премахва това триене с един Go бинарен файл, който отделя постоянния сървър от отделните директории на проекти. Не изисква автоматизация на браузър.

Всеки профил (`work`, `personal` или `default`) стартира един фонов Hub, регистриран веднъж във вашия MCP клиент. В който и да е терминален таб `webjjonku up` прикача текущата директория през локална IPC връзка и предава моментна (in-memory) снимка на околната shell среда (`direnv`, `mise`, `AWS_PROFILE` и подобна локална конфигурация). Няколко хранилища могат да споделят една крайна точка чрез псевдоними на директории, като `api/` и `web/`. Отделните чатове запазват независими избори на проекти и незадължителни отделени Git worktrees. Натискането на `Ctrl-C` отделя тази папка и незабавно изхвърля нейната снимка на средата, докато съседните монтирания остават непроменени.

```bash
# Терминал 1: прикачване на API хранилището към профила work
cd ~/work/api && webjjonku up --profile work --name api

# Терминал 2: прикачване на web хранилището към същия Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Отдалечен достъп и изолация

Loopback сокетите остават недостъпни за уеб клиентите, работещи в облака, затова `webjjonku` излага Hub през HTTPS чрез три транспортни режима. С Portal (`--tunnel portal`) всеки профил получава отделен HTTPS източник, защитен чрез OAuth 2.1 или Bearer удостоверяване, а присвоеното име на хост се запазва при рестартиране без никакъв външен сървър. Екипи, които управляват собствен домейн, могат да хостват `webjjonku relay` зад Caddy, Nginx, Fly.io или Cloud Run; relay режимът предоставя стандартни OAuth или Bearer крайни точки, както и Magic Link URL адреси за конектори без удостоверяване. Когато Caddy, Nginx или Tailscale Serve вече терминират TLS за локални услуги, е достатъчно пренасочването на поддиректория директно към Hub.

Профилите разделят портовете, идентификационните данни, постоянните бележки, одитните журнали и разрешените имейли за Git ангажименти. Поставянето на файл `.webjjonku-profile` в родителска директория позволява на всяко вложено хранилище автоматично да наследи правилния профил. Преди да се изпълни който и да е инструмент, Hub налага политики за четене само, shell и Git push, като ограничава достъпа до файлове до прикачените директории. Чувствителните токени се редактират преди отговорите да напуснат хоста, а компактните журнали за активност се изпращат директно към терминалния таб, от който е започнала операцията. Редактирането на изхода никога не замества контрола на достъпа, затова прикачвайте само директории и среди, които възнамерявате да излагате.

## Инструменти и инсталация

Hub предоставя 32 инженерни инструмента: търсене между хранилища, атомарни редакции с маркировка по редове, които се валидират преди запис, вградени диагностики от language server, контролни точки чрез Git diff и изнасяне на артефакти, което предотвратява запълването на контекста на модела с многословен изход от команди. Готови архиви за Linux, macOS и Windows са налични в [GitHub Releases](https://github.com/gosuda/webjjonku/releases). За компилиране от сорс кода инсталирайте Go 1.27.5 или по-нова версия и стартирайте ограничена сесия само за четене:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Документация

- **GitHub хранилище**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Начало на работата**: [английски](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Ръководство за системния промпт**: [английски](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Архитектура и сигурност**: [английски](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Инструменти и Hashline v2**: [английски](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Справочник за CLI и relay**: [английски](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
