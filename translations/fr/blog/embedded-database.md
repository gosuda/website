---
id: 2bc35fc657eb35eb5dbcb7286c1033ba
author: gosunuts
title: 'Database server et embedded database : comparaison de l''architecture et des caractéristiques I/O'
description: Comparaison entre les RDBMS exécutés en processus indépendant et les embedded databases in-process telles que SQLite, RocksDB, BadgerDB et PebbleDB sous l'angle de la latence I/O sur NVMe SSD, de l'isolation des données en MSA et de la structure de déploiement.
language: fr
date: 2025-08-21T12:11:23.268337247Z
path: /blog/posts/database-servers-and-embedded-databases-zd4cb799f
category: database
---

## Database server

Un database server désigne une base de données qui s'exécute en tant que server process indépendant et traite les requêtes d'une application via le réseau. La plupart des RDBMS qui nous sont familiers, tels que MySQL, PostgreSQL ou Oracle DB, relèvent de ce modèle. Un database server présente les avantages suivants.

- **Gestion centralisée** : les données sont administrées de manière intégrée en un point unique, ce qui facilite la cohérence, la sécurité, les backups et la recovery.
- **Indépendance des ressources** : il dispose de ses propres ressources CPU, mémoire et stockage dédiées, garantissant des performances stables indépendamment de l'état de l'application.
- **Haute concurrency et scalability** : il est optimisé pour les accès concurrents d'un grand nombre d'utilisateurs et permet une horizontal scalability relativement aisée via le clustering ou la replication.

Grâce à ces caractéristiques, le database server s'est imposé au cours des dernières décennies comme la norme en matière d'infrastructure logicielle. Toutefois, en raison des évolutions technologiques et des changements d'environnement, certaines limites du database server ont commencé à apparaître dans des contextes spécifiques, ramenant l'embedded database sur le devant de la scène en tant qu'alternative.

## Une nouvelle tendance : l'embedded database

Une embedded database est un database engine qui, sans server process distinct, est intégré à l'application sous forme de library et s'exécute au sein du même processus. SQLite, LevelDB et RocksDB constituent des exemples représentatifs d'embedded databases. Les facteurs ayant conduit ces embedded databases à émerger comme une alternative solide dans l'environnement technologique moderne sont les suivants.

- **L'avènement du SSD**

  Par le passé, les environnements systèmes centrés sur le HDD se caractérisaient par des performances d'accès aléatoire nettement inférieures aux performances de lecture et d'écriture séquentielles. Par conséquent, minimiser le disk I/O et maximiser le memory caching constituaient les principes fondamentaux de l'optimisation des performances. Les database servers ont surmonté les limitations physiques du HDD en exploitant des caches de grande capacité et en regroupant les opérations d'écriture pour les traiter par lots.

  Cependant, l'apparition du SSD a fondamentalement remis en cause ce postulat. Le SSD offre des performances de random I/O plusieurs milliers de fois supérieures à celles du HDD, ainsi qu'une latency considérablement réduite. En conséquence, l'idée reçue selon laquelle le disk I/O représenterait le principal bottleneck a disparu, et c'est désormais la latency engendrée par l'accès à un DB server distant via le réseau qui s'impose comme le nouveau bottleneck.

- **MSA et indépendance des données**

  Autrefois, une architecture dans laquelle une vaste application monolithique dépendait d'une unique base de données centralisée était courante. Bien que simple, cette approche engendrait, à mesure que l'envergure du service croissait, des difficultés pour modifier le data schema ainsi qu'un couplage excessif résultant du partage de la même base de données par l'ensemble des services.

  Dans une microservice architecture moderne, le principe « Database per Service » revêt une importance primordiale afin de résoudre ces problèmes. En permettant à chaque service de posséder et d'encapsuler son propre data store dédié, l'indépendance entre les services est garantie, facilitant ainsi le fault isolation et la scalability. Dans ce contexte, l'embedded DB devient un choix idéal comme data store à l'échelle du service. Légère et rapide, elle peut être déployée conjointement avec le code du service, s'intégrant remarquablement bien à un environnement MSA.

  De manière représentative, dans un environnement Kubernetes, il est fréquent d'adopter le sidecar pattern afin de placer une embedded DB à côté du container applicatif et d'optimiser ainsi le traitement local des données. Cela a pour effet de réduire les network bottlenecks et de minimiser la latency d'accès aux données.

- **Simplification de l'environnement opérationnel**

  Un database server exige des procédures opérationnelles complexes telles que l'installation, le patching, les backups, la disaster recovery, la replication et le performance monitoring, ce qui nécessite des DBA dédiés et du personnel d'exploitation spécialisé. Cette charge de gestion s'avère particulièrement importante dans les environnements à grande échelle.

  L'embedded DB atténue considérablement ces contraintes. Lorsque la base de données est intégrée au sein de l'application, les unit tests, les builds, le version control et le deployment sont effectués conjointement, éliminant ainsi le besoin d'exploiter un serveur distinct. En outre, lorsque l'application subit un scale-out, l'embedded DB s'étend simultanément, et une gestion automatisée via la culture DevOps et les pipelines CI/CD devient réalisable. En particulier pour les startups, les services de petite envergure et le développement de prototypes, l'embedded database réduit drastiquement la complexité opérationnelle et accélère sensiblement les cycles de développement et de déploiement.

- **Langages systèmes à hautes performances et évolution de l'écosystème**

  Par le passé, il était courant que la base de données et l'application soient rédigées dans des langages différents. Par exemple, les database engines exigeant de hautes performances étaient principalement développés en C ou en C++, tandis que les applications étaient conçues dans des langages tels que Java, Python ou PHP. Bien que cette approche fût efficace pour optimiser les performances, elle présentait des limites liées aux problèmes de memory safety, à la complexité du traitement concurrent, à la latency, ainsi qu'aux difficultés d'intégration de libraries et de déploiement.

  Toutefois, avec l'essor récent de langages de programmation système modernes tels que Go et Rust, ces limitations ont été largement atténuées. Go, en particulier, convient aussi bien aux applications à hautes performances qu'aux programmes de bas niveau tels que les database engines, ce qui permet de gérer la base de données et l'application au sein d'un même écosystème linguistique.

  En pratique, dans l'écosystème Golang, des embedded databases à hautes performances telles que [BadgerDB](https://github.com/hypermodeinc/badger) et [PebbleDB](https://github.com/cockroachdb/pebble) sont activement utilisées. Cela démontre que l'embedded database ne se limite plus à une simple alternative légère au database server, mais qu'elle s'affirme comme une option majeure dotée d'une réelle compétitivité propre.

## Conclusion

Dans des conditions nécessitant la gestion centralisée de volumes massifs de données, des transactions complexes et une haute concurrency, le database server demeure la solution la plus robuste. Néanmoins, pour les services individuels en environnement MSA, les IoT edge devices, le prototypage rapide et les projets où l'efficacité opérationnelle prime, l'embedded database peut constituer un choix plus efficient et plus rationnel. En définitive, l'essentiel consiste à sélectionner l'outil optimal le mieux adapté au contexte et aux exigences donnés, et les progrès des embedded databases nous offrent aujourd'hui un éventail d'options plus large et plus diversifié.