---
id: 5f5f5498b44e9d7b4f3230a24c4e8958
author: gosunuts
title: 'Portal: un relay aperto con crittografia end-to-end che inoltra i servizi locali verso reti esterne'
description: Viene descritta l'architettura Portal, che espone un server locale su Internet pubblico attraverso una rete di relay aperta con crittografia end-to-end (E2EE), senza necessità di un IP pubblico o di una configurazione di infrastruttura cloud.
language: it
date: 2025-11-03T07:34:17.138071881Z
path: /portal
go_package: gosuda.org/portal
go_repourl: https://github.com/gosuda/portal.git
category: network
---

## AI e i siti web

L'avvento di assistenti di programmazione basati su AI come Codex, Gemini e Claude Code sta cambiando radicalmente il paradigma della realizzazione di siti web. In passato, un sito web che poteva essere erogato solo grazie alla suddivisione del lavoro tra alcune decine di persone è oggi in grado di essere completato da un singolo creatore. Ciò significa che il web non è più appannaggio di grandi organizzazioni, ma sta evolvendo verso uno spazio di dominio dei singoli individui creativi.

L'AI ha abbassato la barriera della programmazione e ha aperto un'epoca in cui chiunque, purché disponga di un'idea, può realizzare direttamente il proprio servizio. Tuttavia, rimane un grande divario tra la creazione del web e la sua pubblicazione nel mondo. Non si tratta di un limite tecnologico, bensì di una barriera artificiale generata dalla struttura del web contemporaneo.

## Un ambiente web centralizzato

L'ambiente web contemporaneo, contrariamente al nome di World Wide Web, è estremamente centralizzato. Le grandi piattaforme detengono in esclusiva il sistema di IP pubblici e di domini e, con il pretesto di accessibilità e comodità, limitano l'hosting libero da parte dei singoli individui.

In tale struttura, la maggior parte dei creatori si arresta di fronte alle barriere dei domini e dell'infrastruttura. È possibile creare un sito web, ma non mostrarlo al mondo. Di conseguenza, gli individui si limitano a fruire di contenuti all'interno della cornice delle grandi piattaforme e non hanno la garanzia del diritto di ospitare e gestire direttamente le proprie idee.

## Portal: Public Open Relay To Access Localhost

![portal](/assets/images/portal/portal.jpg)

[Portal](https://github.com/gosuda/portal) nasce proprio da questa consapevolezza del problema. Come cambierebbe il mondo se chiunque potesse collegare al mondo un servizio eseguito sul proprio computer? Portal collega direttamente l'ambiente locale al web, consentendo a ciascun individuo di distribuire facilmente il proprio servizio. A tal fine, Portal possiede le seguenti caratteristiche.

1. Portal separa l'hosting del web dalla produzione dei contenuti. In questo modello, l'host non funge più da operatore di piattaforma, ma unicamente da intermediario che trasmette i contenuti individuali. Il soggetto dei contenuti è sempre l'individuo, e Portal si limita a instradare connessioni cifrate end-to-end, senza memorizzare o controllare i dati personali. Ciò significa che la proprietà del servizio e la struttura di remunerazione spettano interamente al creatore.

2. Portal è accessibile a chiunque. Gli sviluppatori di applicazioni non necessitano di complesse configurazioni cloud separate né di conoscenze sull'infrastruttura server per effettuare la distribuzione su Portal. Importando un SDK e aggiungendo poche righe di codice, il proprio server locale si estende immediatamente a un servizio pubblico accessibile da qualsiasi parte del mondo.

3. Portal è un progetto interamente open source, non controllato da alcun server centrale o amministratore. Chiunque disponga di un IP pubblico può distribuire direttamente un'istanza di Portal e consentire che essa trasmetta i contenuti di altri creatori. Il creatore può scegliere liberamente il Portal di cui fidarsi oppure gestire direttamente un proprio nodo Portal.

## YouTube e il web

Nell'analizzare la centralizzazione del web contemporaneo, YouTube offre un insegnamento importante. In passato, l'industria radiotelevisiva era un modello centralizzato che monopolizzava sia la produzione sia la distribuzione dei contenuti. YouTube, tuttavia, aprendo al singolo individuo il campo della produzione di contenuti, ha generato un ecosistema di dimensioni senza precedenti, con la partecipazione di milioni di creatori. Chiunque può diventare un'emittente con una sola videocamera e, in termini di varietà, velocità e portata dei contenuti, il sistema televisivo tradizionale non è più in grado di competere con YouTube.

Portal estende questa rivoluzione al campo dell'hosting web. Restituendo agli individui il diritto di pubblicare in un mondo dominato da grandi cloud e piattaforme, renderà la creazione e la distribuzione sul web completamente libere.
