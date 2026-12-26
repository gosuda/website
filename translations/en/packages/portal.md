---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: An End-to-End Encrypted Open Relay for Routing Local Services to External Networks'
description: Explains the Portal architecture, which exposes local servers to the external internet through an end-to-end encrypted (E2EE) open relay network without requiring a public IP or cloud infrastructure configuration.
language: en
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI and Websites

The emergence of AI code assistants such as Codex, Gemini, and Claude Code is fundamentally transforming the paradigm of website creation. Websites that previously required the division of labor among several to dozens of individuals can now be completed by a single creator. This signifies that the web is no longer the exclusive domain of large organizations, but is evolving into a realm for creative individuals.

AI has lowered the barrier to programming and ushered in an era in which anyone with an idea can build their own service directly. Nevertheless, a substantial gap remains between building a website and publishing it to the world. This is attributable not to technical limitations, but to artificial barriers created by the structure of the modern web.

## The Centralized Web Environment

Contrary to its name, the World Wide Web, the modern web environment is extremely centralized. Major platforms monopolize public IP addresses and domain systems, restricting free individual hosting under the pretext of accessibility and convenience.

Within such a structure, most creators are halted by the barriers of domains and infrastructure. They may be able to build websites, yet they cannot present them to the world. Consequently, individuals are confined to consuming content within the frameworks of major platforms, without being guaranteed the right to host and operate their own ideas directly.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) originates directly from this critical awareness. How would the world change if anyone could connect a service running on their own computer to the world? Portal connects local environments directly to the web, enabling individuals to deploy their own services with ease. To achieve this, Portal incorporates the following characteristics.

1. Portal separates web hosting from content creation. Here, the host no longer functions as a platform operator, but solely as a transmitter relaying individual content. The subject of the content is always the individual, and Portal merely relays end-to-end encrypted connections without storing or controlling personal data. This implies that the ownership and reward structure of a service belong entirely to the creator.

2. Portal is accessible and straightforward for anyone to use. Application developers do not require separate, complex cloud configurations or server infrastructure expertise to deploy to Portal. By importing the SDK and adding only a few lines of code, a local server is immediately extended into a public service accessible from anywhere in the world.

3. Portal is a fully open-source project and is not controlled by any specific central server or administrator. Anyone with a public IP can directly deploy a Portal instance and permit the relaying of content from other creators. Creators are free to select a Portal they trust or to operate their own Portal node directly.

## YouTube and the Web

When examining the centralization of the modern web, YouTube offers an important lesson. In the past, the broadcasting industry operated on a centralized model that monopolized both the production and distribution of content. However, by opening content creation to individuals, YouTube established an ecosystem of unprecedented scale in which millions of creators participate. Anyone with a single camera could become a broadcasting station, and the conventional broadcasting system could no longer match YouTube in terms of content diversity, speed, and scale.

Portal extends this revolution into the domain of web hosting. By returning the authority to publish to the world, previously monopolized by major clouds and platforms, back to individuals, it seeks to render web creation and distribution completely free.
