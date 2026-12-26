---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'Histoire de Cilium : une modification mineure du code à l''origine d''une amélioration remarquable de la stabilité réseau'
description: Cet article examine en détail la manière dont une modification mineure du code au sein du projet Cilium a permis d'améliorer considérablement la stabilité de la gestion des connexions NAT fondée sur LRU.
language: fr
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Introduction

Il y a quelque temps, j'ai examiné une PR soumise par un ancien collègue au projet Cilium.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

L'ampleur de la modification elle-même (à l'exclusion du code de test) se limite à l'ajout d'un seul bloc d'instruction `if`. Toutefois, l'incidence qu'a eue ce changement est considérable, et le fait qu'une idée simple puisse contribuer de manière aussi substantielle à la stabilité d'un système m'a paru particulièrement intéressant. C'est pourquoi je souhaite exposer cette étude de cas de façon accessible, y compris pour les lecteurs dépourvus de connaissances spécialisées dans le domaine des réseaux.

## Connaissances préalables

S'il existe un objet contemporain tout aussi indispensable qu'un smartphone, il s'agit vraisemblablement du routeur Wi-Fi. Le routeur Wi-Fi communique avec les appareils au moyen du protocole de communication Wi-Fi et remplit la fonction de partager l'adresse IP publique qu'il détient afin que plusieurs dispositifs puissent l'utiliser simultanément. La singularité technique qui en découle est la suivante : comment ce « partage » est-il réalisé ?

La technologie employée à cette fin est précisément le Network Address Translation (NAT). Le NAT repose sur le fait que les communications TCP ou UDP sont identifiées par la combinaison d'une adresse IP et d'un port ; il permet ainsi de mettre en correspondance des communications internes reposant sur une paire `IP privée:Port` avec une paire `IP publique:Port` actuellement inutilisée afin d'assurer la communication avec l'extérieur.

### NAT

Lorsqu'un appareil interne tente d'accéder à l'Internet externe, un équipement NAT convertit la combinaison de son adresse IP privée et de son numéro de port en sa propre adresse IP publique associée à un numéro de port arbitraire inutilisé. Ces informations de conversion sont consignées dans une structure interne à l'équipement NAT appelée table NAT.

Supposons, par exemple, qu'un smartphone situé dans un domicile (IP privée : `a.a.a.a`, port : 50000) tente d'établir une connexion avec un serveur web (IP publique : `c.c.c.c`, port : 80).

```
Smartphone (a.a.a.a:50000) ==> Routeur (b.b.b.b) ==> Serveur web (c.c.c.c:80)
```

Lorsque le routeur reçoit la requête du smartphone, il observe le TCP Packet suivant.

```
# Paquet TCP reçu par le routeur, Smartphone => Routeur
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

Si ce paquet était transmis tel quel au serveur web (`c.c.c.c`), la réponse ne pourrait pas revenir au smartphone (`a.a.a.a`), qui possède une adresse IP privée ; le routeur recherche donc au préalable un port arbitraire qui n'est actuellement impliqué dans aucune communication (par exemple : 60000) et l'enregistre dans sa table NAT interne.

```
# Table NAT interne du routeur
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

Après avoir inscrit cette nouvelle entrée dans la table NAT, le routeur remplace l'adresse IP source et le numéro de port source du paquet TCP reçu du smartphone par sa propre adresse IP publique (`b.b.b.b`) et le numéro de port nouvellement attribué (60000), puis transmet le paquet au serveur web.

```
# Paquet TCP envoyé par le routeur, Routeur => Serveur web
# Exécution du SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Désormais, le serveur web (`c.c.c.c`) interprète la requête comme provenant du port 60000 du routeur (`b.b.b.b`) et renvoie le paquet de réponse au routeur comme suit.

```
# Paquet TCP reçu par le routeur, Serveur web => Routeur
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

À la réception de ce paquet de réponse, le routeur recherche dans la table NAT l'adresse IP privée d'origine (`a.a.a.a`) et le numéro de port d'origine (50000) correspondant à l'adresse IP de destination (`b.b.b.b`) et au numéro de port (60000), puis modifie la destination du paquet afin de le rediriger vers le smartphone.

```
# Paquet TCP envoyé par le routeur, Routeur => Smartphone
# Exécution du DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Grâce à ce processus, le smartphone perçoit la communication comme s'il détenait directement une adresse IP publique pour dialoguer avec le serveur web. C'est ainsi que le NAT permet à plusieurs appareils internes d'accéder simultanément à Internet à partir d'une seule adresse IP publique.

### Kubernetes

Parmi les technologies récentes, Kubernetes présente l'architecture réseau à la fois la plus élaborée et la plus complexe. Naturellement, le mécanisme NAT décrit précédemment y est exploité à divers endroits. Les deux cas de figure les plus représentatifs sont les suivants.

#### Lorsqu'un Pod communique avec l'extérieur du cluster

Les Pods à l'intérieur d'un cluster Kubernetes reçoivent généralement une adresse IP privée qui ne permet de communiquer qu'au sein du réseau du cluster. Par conséquent, lorsqu'un Pod doit communiquer avec l'Internet externe, une traduction NAT est nécessaire pour le trafic sortant du cluster. Dans ce cas, le NAT est principalement exécuté sur le nœud Kubernetes (chacun des serveurs du cluster) sur lequel s'exécute le Pod concerné. Lorsqu'un Pod émet un paquet à destination de l'extérieur, celui-ci est d'abord transmis au nœud auquel le Pod appartient. Le nœud remplace alors l'adresse IP source du paquet (l'adresse IP privée du Pod) par sa propre adresse IP publique, ajuste le port source de manière appropriée, puis achemine le paquet vers l'extérieur. Ce processus est analogue au fonctionnement du NAT décrit précédemment pour le routeur Wi-Fi.

Par exemple, si l'on suppose qu'un Pod au sein du cluster Kubernetes (`10.0.1.10`, port : 40000) se connecte à un serveur API externe (`203.0.113.45`, port : 443), le nœud Kubernetes reçoit du Pod le paquet suivant

```
# Paquet TCP reçu par le nœud, Pod => Nœud
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

après quoi le nœud enregistre l'entrée suivante

```
# Table NAT interne du nœud (exemple)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

et transmet le paquet vers l'extérieur après avoir effectué le SNAT comme suit.

```
# Paquet TCP envoyé par le nœud, Nœud => Serveur API
# Exécution du SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

Les étapes ultérieures suivent exactement le même déroulement que celui illustré précédemment avec le routeur et le smartphone.

#### Lorsque l'extérieur du cluster communique avec un Pod via NodePort

L'une des méthodes permettant d'exposer un service vers l'extérieur dans Kubernetes consiste à recourir à un service NodePort. Ce mécanisme ouvre un port spécifique (NodePort) sur l'ensemble des nœuds du cluster et transmet le trafic entrant sur ce port aux Pods associés au service. Un utilisateur externe peut ainsi accéder au service au moyen de l'adresse IP d'un nœud du cluster et du NodePort correspondant.

Dans ce contexte, le NAT joue un rôle essentiel, et en particulier le **DNAT (Destination NAT)** et le **SNAT (Source NAT)** interviennent **simultanément**. Lorsque du trafic provenant de l'extérieur atteint le NodePort d'un nœud donné, le réseau Kubernetes doit ultimement acheminer ce trafic jusqu'au Pod fournissant le service. Au cours de cette opération, un DNAT est d'abord appliqué afin de modifier l'adresse IP et le numéro de port de destination du paquet pour les remplacer par ceux du Pod.

Supposons, par exemple, qu'un utilisateur externe au cluster (`203.0.113.10`, port : 30000) accède à un service par l'intermédiaire du NodePort (`30001`) d'un nœud du cluster Kubernetes (`192.168.1.5`). Supposons également que ce service renvoie, en interne, vers un Pod dont l'adresse IP est `10.0.2.15` et le port est `8080`.

```
Utilisateur externe (203.0.113.10:30000) ==> Nœud Kubernetes (externe:192.168.1.5:30001 / interne: 10.0.1.1:42132) ==> Pod Kubernetes (10.0.2.15:8080)
```

Ici, le nœud Kubernetes dispose à la fois de l'adresse IP 192.168.1.5 accessible depuis l'extérieur et de l'adresse IP 10.0.1.1 valide au sein du réseau interne Kubernetes. (Les politiques relatives à cette gestion varient selon le CNI utilisé, mais le présent article s'appuie sur le comportement de Cilium.)

Lorsque la requête de l'utilisateur externe parvient au nœud, celui-ci doit la transmettre au Pod chargé de la traiter. À cet effet, le nœud applique la règle DNAT suivante afin de modifier l'adresse IP et le numéro de port de destination du paquet.

```
# Paquet TCP que le nœud prépare pour l'envoi au Pod
# Après application du DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

Un point crucial est que, lorsque le Pod émet une réponse à cette requête, l'adresse IP source est sa propre adresse IP (`10.0.2.15`) et l'adresse IP de destination est celle de l'utilisateur externe à l'origine de la requête (`203.0.113.10`). Dans une telle situation, l'utilisateur externe recevrait une réponse provenant d'une adresse IP inexistante qu'il n'a jamais sollicitée et procéderait simplement à l'opération DROP sur ce paquet. Par conséquent, le nœud Kubernetes exécute également un **SNAT** supplémentaire afin de remplacer l'adresse IP source du paquet par l'adresse IP du nœud (192.168.1.5 ou l'adresse IP du réseau interne 10.0.1.1 ; dans le cas présent, 10.0.1.1).

```
# Paquet TCP que le nœud prépare pour l'envoi au Pod
# Après application du DNAT et du SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Le Pod qui reçoit ce paquet adresse alors sa réponse au nœud ayant initialement reçu la requête sur le NodePort, et le nœud applique les mêmes opérations DNAT et SNAT en sens inverse pour restituer les données à l'utilisateur externe. Au cours de ce processus, chaque nœud enregistre les informations suivantes.

```
# Table DNAT interne du nœud
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Table SNAT interne du nœud
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Développement

De manière générale, sous Linux, ces opérations NAT sont gérées et exécutées par un sous-système appelé conntrack, par l'intermédiaire de iptables. De fait, d'autres projets CNI tels que flannel ou calico s'appuient sur ce mécanisme pour résoudre le problème décrit ci-dessus. La particularité est toutefois que Cilium exploite la technologie eBPF et contourne ainsi intégralement cette pile réseau Linux traditionnelle. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

En conséquence, Cilium a choisi d'implémenter directement uniquement les fonctionnalités nécessaires dans un contexte Kubernetes parmi les tâches précédemment assurées par la pile réseau Linux classique illustrée dans le schéma ci-dessus. Ainsi, concernant le processus SNAT évoqué précédemment, Cilium gère directement la table SNAT sous la forme d'une LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Table SNAT de Cilium
# !Exemple destiné à faciliter la compréhension. Définition réelle : https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack et autres métadonnées
----------------------------------------------
|            |          |         |          |
```

En outre, s'agissant d'une Hash Table, une clé est requise afin d'assurer des recherches rapides : Cilium utilise la [combinaison](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922) de `src ip`, `src port`, `dst ip` et `dst port` comme clé.

### Identification du problème

#### Phénomène 1 : recherche

Cette conception engendre un premier problème : afin de vérifier si un paquet traversant eBPF nécessite une opération SNAT ou DNAT, il convient d'effectuer une recherche dans la Hash Table susmentionnée ; or, comme nous l'avons constaté précédemment, le processus SNAT implique deux types de paquets. 1. les paquets sortants de l'intérieur vers l'extérieur, et 2. les paquets de réponse entrants de l'extérieur vers l'intérieur. Ces deux paquets requièrent tous deux une conversion NAT, tout en présentant la caractéristique d'avoir leurs valeurs `src ip, port` et `dst ip, port` inversées.

Dès lors, pour garantir des recherches rapides, il faut soit ajouter une seconde entrée dans la Hash Table avec les valeurs `src` et `dst` inversées en tant que clé, soit effectuer deux recherches dans cette même Hash Table pour chaque paquet, y compris pour ceux qui ne concernent pas le SNAT. Naturellement, afin d'optimiser les performances, Cilium a adopté l'approche consistant à insérer deux fois les mêmes données sous le nom de [RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Phénomène 2 : LRU

Indépendamment de ce premier point, aucun matériel ne dispose de ressources illimitées. En particulier dans le cadre d'une logique proche du matériel exigeant des performances élevées où le recours à des structures de données dynamiques est exclu, il est nécessaire d'évincer (evict) des données existantes lorsque les ressources viennent à manquer. Cilium répond à cette contrainte en utilisant la structure de données LRU Hash Map fournie nativement par Linux.

#### Phénomène 1 + Phénomène 2 = perte de connexion

https://github.com/cilium/cilium/issues/31643

Autrement dit, pour une même connexion TCP (ou UDP) soumise au SNAT,

1. les mêmes données sont inscrites deux fois dans une seule Hash Table, pour le paquet sortant et pour le paquet entrant, et
2. selon la logique LRU, l'une des deux entrées peut être perdue à tout moment ;

ainsi, si l'une quelconque des informations NAT (ci-après dénommées entry) relatives au paquet sortant ou au paquet entrant est supprimée par le mécanisme LRU, l'opération NAT ne peut plus s'effectuer correctement, ce qui peut entraîner la perte complète de la connexion.

### Résolution

C'est ici qu'interviennent les PR mentionnées précédemment.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Auparavant, lorsqu'un paquet traversait eBPF, le système tentait une recherche dans la table SNAT à l'aide d'une clé construite à partir de la combinaison `src ip`, `src port`, `dst ip` et `dst port`. Si la clé n'existait pas, de nouvelles informations NAT étaient créées conformément aux règles SNAT et inscrites dans la table. Dans le cas d'une nouvelle connexion, cela conduit à une communication normale ; en revanche, si la clé a été supprimée involontairement par le mécanisme LRU, une nouvelle traduction NAT est réalisée avec un port différent de celui utilisé précédemment pour cette communication, si bien que le destinataire rejette le paquet et met fin à la connexion au moyen d'un paquet RST.

L'approche adoptée par les PR susmentionnées est simple.

> Dès lors qu'un paquet est observé dans un sens quelconque, l'entry correspondant au sens inverse doit également être renouvelée.

Ainsi, dès qu'une communication est observée dans une direction donnée, les deux entrées sont renouvelées et s'éloignent de la priorité d'éviction de la logique LRU, ce qui réduit la probabilité d'un scénario dans lequel une seule des deux entrées est supprimée et entraîne l'effondrement de l'ensemble de la communication.

Bien que cette démarche puisse paraître extrêmement simple et relever d'une idée élémentaire, elle a permis de résoudre efficacement le problème de déconnexion causé par l'expiration prématurée des informations NAT relatives aux paquets de réponse et d'accroître considérablement la stabilité du système. Elle constitue également une amélioration majeure en matière de stabilité réseau, comme en témoignent les résultats suivants.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Conclusion

J'estime que cette PR constitue un excellent exemple illustrant comment, à partir de connaissances fondamentales en informatique sur le fonctionnement du NAT, une idée simple peut produire un changement considérable, même au sein d'un système complexe.

Bien entendu, je n'ai pas présenté directement les détails internes de ce système complexe dans le présent article. Toutefois, afin de comprendre correctement cette PR, j'ai sollicité `DeepSeek V3 0324` pendant près de trois heures en allant jusqu'à ajouter le mot `Please`, ce qui m'a permis d'acquérir un point supplémentaire en connaissance de Cilium et d'obtenir le schéma ci-dessous. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

Par ailleurs, la lecture des issues et des PR ayant éveillé en moi le sombre pressentiment que le problème pourrait avoir été provoqué par quelque chose que j'avais moi-même réalisé par le passé, j'ai rédigé cet article en guise de compensation morale.

## Postface - 1

À titre informatif, il existe une méthode de contournement très efficace pour ce problème. Comme la cause profonde réside dans l'insuffisance d'espace de la table NAT, il suffit d'augmenter la taille de celle-ci. :-D

Alors que d'autres, confrontés à ce même problème, se seraient contentés d'agrandir la table NAT sans même ouvrir d'issue, j'admire et je respecte profondément la rigueur de [gyutaeb](https://github.com/gyutaeb), qui, bien que ce problème ne le concerne pas directement, l'a analysé et compris de manière approfondie et a contribué à l'écosystème Cilium avec des données objectives à l'appui.

C'est précisément ce qui m'a décidé à rédiger cet article.

## Postface - 2

À vrai dire, ce récit ne correspond pas directement au domaine de spécialisation de Gosuda, consacré au langage Go. Néanmoins, le langage Go étant étroitement lié à l'écosystème cloud et les contributeurs de Cilium possédant une certaine maîtrise du langage Go, j'ai choisi de publier sur Gosuda un contenu qui aurait tout aussi bien pu figurer sur mon blog personnel.

Ayant obtenu l'autorisation de l'un des administrateurs (moi-même), je pense que cela devrait convenir.

Si vous estimez que ce n'est pas le cas, je vous recommande de l'enregistrer rapidement au format PDF, car nul ne sait quand il pourrait être supprimé. ;)

## Postface - 3

La rédaction de cet article a largement bénéficié de l'aide de Cline et de Llama 4 Maveric. Bien que j'aie commencé l'analyse avec Gemini et sollicité avec insistance DeepSeek, c'est en définitive Llama 4 qui m'a apporté l'aide décisive. Llama 4 est remarquable. Je vous recommande vivement de l'essayer.
