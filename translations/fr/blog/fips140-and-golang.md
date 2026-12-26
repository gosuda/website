---
id: 8131aee9df950f7eb198a94dbf02fd7f
author: Gosunuts
title: Architecture d'implémentation de FIPS 140-2 et FIPS 140-3 dans la bibliothèque cryptographique standard de Go
description: Analyse des limites de l'intégration de providers C OpenSSL externes, et présentation de BoringCrypto (FIPS 140-2) jusqu'au mode FIPS 140-3 du package standard crypto natif de Go, de la vérification Fail-Fast, de Hedged ECDSA et de l'architecture DRBG.
language: fr
date: 2025-09-11T05:33:18.23816735Z
path: /blog/posts/fips-140-certification-and-golang-z0a59330a
category: security
---

## FIPS 140 (Federal Information Processing Standard Publication 140)

**FIPS 140** est une norme de certification de sécurité des modules cryptographiques établie par le NIST américain. Cette norme évalue si un module ou une bibliothèque cryptographique satisfait aux exigences de sécurité définies par le NIST. Par conséquent, l'obtention de la certification FIPS 140 signifie que le module concerné offre un niveau de **sécurité officiellement fiable** et qu'il peut être utilisé dans des secteurs critiques tels que la finance, la santé et la défense.

Depuis sa création initiale en 1994, la norme FIPS 140 a été révisée en FIPS 140-2 en 2001, puis en FIPS 140-3 en 2019. Aujourd'hui encore, de nombreux systèmes et applications exigent une certification FIPS 140-2 ou FIPS 140-3.

## FIPS 140 et langages de programmation

Pour cette raison, les modules cryptographiques certifiés FIPS 140 sont utilisés comme des normes de facto dans de nombreux langages de programmation et environnements. Parmi les plus représentatifs figurent OpenSSL, BoringSSL, LibreSSL et NSS, qui sont les modules les plus largement déployés dans les applications critiques en matière de sécurité.

La majorité des modules certifiés FIPS 140 sont écrits en C ou en C++. De ce fait, des langages tels que PHP, Python et JavaScript configurent leur environnement FIPS en s'interfaçant avec ces modules par l'intermédiaire de modules Provider externes plutôt qu'en les utilisant directement. Cependant, cette approche présente plusieurs limites.

- **Problème de divergence de versions**

  La certification FIPS 140 n'est accordée que pour une version spécifique. Par conséquent, l'utilisation d'une version plus récente du module exige de repasser par le processus de certification, ce qui peut entraîner une divergence entre la version utilisée par l'application et celle certifiée FIPS. Si une version non autorisée est employée, l'environnement n'est plus considéré comme certifié FIPS.

- **Chargement dynamique et dégradation des performances**

  La plupart des langages chargent les modules certifiés FIPS 140 sous forme de bibliothèques dynamiques. Cette méthode peut entraîner une dégradation des performances lors de l'initialisation et de l'exécution, et tout problème survenant au runtime risque d'affecter directement la stabilité globale de l'application.

- **Vulnérabilités de sécurité**

  Comme mentionné précédemment, dans une architecture intégrant un module externe tel qu'un Provider OpenSSL, les vulnérabilités de sécurité de ce module risquent de se propager directement à l'application. De plus, la couche de communication entre l'application et le module externe constitue elle-même une surface d'attaque supplémentaire, nécessitant une couche de sécurité dédiée pour la protéger. Cela accroît la complexité et peut introduire des vulnérabilités imprévues.

## FIPS 140 et Golang

Pour ces raisons, Golang a adopté une stratégie différente. Go a choisi de prendre directement en charge la certification FIPS 140 au sein de sa bibliothèque cryptographique officielle, sans dépendre d'outils externes. Ainsi, les développeurs n'ont pas besoin d'installer ou de configurer un Provider distinct : il leur suffit d'utiliser le package standard `crypto` tel quel tout en activant le mode certifié FIPS (`GOFIPS=1`). Ce processus élimine la frontière de communication avec des modules externes, renforçant ainsi la sécurité, et simplifie l'exploitation puisqu'il suffit de déployer un binaire unique compilé statiquement.

### FIPS 140-2 et Golang

À cette fin, Golang a intégré le module BoringCrypto, dérivé de BoringSSL, au runtime Go afin d'obtenir la certification FIPS 140-2. BoringCrypto peut être activé dans certaines distributions à partir de Go 1.19, permettant ainsi aux applications Go de constituer un environnement certifié FIPS 140-2 sans module externe supplémentaire.

Toutefois, comme BoringCrypto repose sur OpenSSL, une dépendance au langage C demeure. Par conséquent, les applications Go ne pouvaient pas être compilées sous forme de binaires totalement autonomes et devaient être distribuées avec les bibliothèques C nécessaires.

### FIPS 140-3 et Golang

Pour surmonter ces limites, l'équipe Go a adapté la bibliothèque standard `crypto` existante aux spécifications FIPS 140-3. Ce module amélioré est disponible à titre expérimental depuis Go 1.21 et fait actuellement l'objet d'un examen de certification FIPS 140-3 auprès du NIST.
[Liste des modules en cours d'examen FIPS 140-3 auprès du NIST](https://csrc.nist.gov/projects/cryptographic-module-validation-program/modules-in-process/modules-in-process-list)

Cela témoigne de la maturité de la bibliothèque cryptographique de Go et permet à Go de fournir un environnement certifié FIPS 140-3 au sein d'un binaire unique totalement indépendant.

En outre, l'équipe Go ne s'est pas contentée de satisfaire à la norme FIPS 140-3 ; elle a également renforcé la sécurité de sa propre initiative.

- **Fail Fast**

  Le mode FIPS de Go applique un modèle de sécurité Fail Fast, interrompant immédiatement l'exécution par une `panic` lorsqu'un algorithme non certifié est appelé. Contrairement aux modèles basés sur des Providers d'autres langages qui laissent subsister la possibilité d'un `fallback`, cela offre des garanties plus strictes et plus explicites en matière de sécurité et de conformité réglementaire.

- **Hedged Signature**

  La norme FIPS 140-3 recommande la méthode RFC6979 pour les signatures ECDSA. Cependant, Go y associe une approche Hedged afin d'offrir une résistance accrue aux attaques par canal auxiliaire (side-channel attacks) susceptibles de se produire lors du processus de signature.

- **Générateur de nombres aléatoires renforcé**

  Le générateur de nombres aléatoires de Go utilise un DRBG (Deterministic Random Bit Generator) en espace utilisateur tout en injectant de l'entropie supplémentaire provenant du noyau du système d'exploitation, produisant ainsi des nombres aléatoires de haute qualité aussi bien en espace utilisateur qu'en espace noyau. Cela renforce encore davantage la sécurité du générateur de nombres aléatoires.