---
id: 7d4e9a2c81f53b60e3a7c4190f28b5d1
author: Lemon Mint
title: 'webjjonku: локальный MCP Hub для веб-клиентов ИИ'
description: Go MCP-сервер (gosuda.org/webjjonku), который подключает локальные репозитории и shell-окружения к Gemini Web, ChatGPT Web и HTTP MCP-клиентам через единый постоянный endpoint.
language: ru
date: 2026-11-28T02:15:00Z
path: /webjjonku
go_package: gosuda.org/webjjonku
go_repourl: https://github.com/gosuda/webjjonku.git
category: ai
---

Gemini Web и ChatGPT Web ожидают единый стабильный HTTPS endpoint. Локальная разработка программного обеспечения редко бывает статичной; инженеры постоянно переключаются между репозиториями, ветками и shell-окружениями. Большинство локальных инструментов Model Context Protocol (MCP) вынуждают запускать отдельный сервер для каждой кодовой базы либо повторно настраивать коннектор при каждом изменении контекста работы. `gosuda.org/webjjonku` устраняет эти затруднения с помощью единого бинарного файла на языке Go, который отделяет постоянный сервер от отдельных каталогов проектов. Для его работы не требуется автоматизация браузера.

Каждый профиль (`work`, `personal` или `default`) запускает единый фоновый Hub, однократно регистрируемый в вашем MCP-клиенте. В любой вкладке терминала команда `webjjonku up` подключает текущий каталог через локальный IPC и передаёт хранящийся в оперативной памяти снимок (snapshot) его текущего shell-окружения (`direnv`, `mise`, `AWS_PROFILE` и аналогичных локальных конфигураций). Несколько репозиториев могут совместно использовать один endpoint с помощью псевдонимов каталогов, таких как `api/` и `web/`. Отдельные чаты сохраняют независимый выбор проектов и опциональные изолированные (detached) Git worktree. Нажатие `Ctrl-C` отключает соответствующий каталог и немедленно удаляет снимок его окружения, в то время как соседние точки монтирования остаются нетронутыми.

```bash
# Терминал 1: подключение репозитория API в рамках профиля work
cd ~/work/api && webjjonku up --profile work --name api

# Терминал 2: подключение веб-репозитория к тому же Hub
cd ~/work/web && webjjonku up --profile work --name web
```

## Удалённый доступ и изоляция

Loopback-сокеты остаются недоступными для размещённых на внешних серверах веб-клиентов, поэтому `webjjonku` предоставляет доступ к Hub по протоколу HTTPS в трёх транспортных режимах. В режиме Portal (`--tunnel portal`) каждый профиль получает выделенный HTTPS origin, защищённый аутентификацией OAuth 2.1 или Bearer, а назначенное имя хоста сохраняется между перезапусками без необходимости во внешнем сервере. Команды, использующие собственный домен, могут разместить `webjjonku relay` за Caddy, Nginx, Fly.io или Cloud Run; режим relay обслуживает стандартные endpoint с аутентификацией OAuth или Bearer, а также URL-адреса Magic Link для пользовательских коннекторов без аутентификации. В средах, где Caddy, Nginx или Tailscale Serve уже выполняют терминацию TLS для локальных сервисов, достаточно напрямую перенаправлять подпуть (subpath) на Hub.

Профили изолируют порты, учётные данные, постоянные заметки, журналы аудита и разрешённые адреса электронной почты для коммитов Git. Размещение файла `.webjjonku-profile` в родительском каталоге позволяет каждому вложенному репозиторию автоматически наследовать соответствующий профиль. Перед выполнением любого инструмента Hub применяет политики read-only, доступа к shell и Git push, одновременно ограничивая доступ к файлам исключительно подключёнными каталогами. Конфиденциальные токены подвергаются маскированию (redaction) до того, как ответы покидают хост, а компактные журналы активности передаются непосредственно во вкладку терминала, инициировавшую подключение. Маскирование вывода ни при каких обстоятельствах не заменяет контроль доступа, поэтому подключайте только те каталоги и окружения, к которым вы намерены предоставить доступ.

## Инструменты и установка

Hub предоставляет 32 инженерных инструмента: межрепозиторный поиск, атомарное редактирование с построчной разметкой и предварительной валидацией перед записью, встроенную диагностику language-server, контрольные точки (checkpoints) Git diff и выгрузку артефактов (artifact spilling), предотвращающую переполнение контекста модели избыточным выводом команд. Предварительно собранные архивы для Linux, macOS и Windows доступны на странице [GitHub Releases](https://github.com/gosuda/webjjonku/releases). Для компиляции из исходного кода установите Go 1.27.5 или более новую версию и запустите ограниченную сессию в режиме read-only:

```bash
webjjonku up --profile demo --name api --port 0 --read-only --no-shell --no-push
```

## Документация

- **Репозиторий GitHub**: [https://github.com/gosuda/webjjonku](https://github.com/gosuda/webjjonku)
- **Начало работы**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/getting-started.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/getting-started.md)
- **Руководство по системным промптам**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/system-prompt.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/system-prompt.md)
- **Архитектура и безопасность**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/architecture-and-security.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/architecture-and-security.md)
- **Инструменты и Hashline v2**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/tools-and-hashline.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/tools-and-hashline.md)
- **Справочник по CLI и Relay**: [English](https://github.com/gosuda/webjjonku/blob/main/docs/en/cli-and-relay.md) / [한국어](https://github.com/gosuda/webjjonku/blob/main/docs/ko/cli-and-relay.md)
