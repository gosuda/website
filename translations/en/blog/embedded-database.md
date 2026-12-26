---
id: 2bc35fc657eb35eb5dbcb7286c1033ba
author: gosunuts
title: 'Database Servers and Embedded Databases: A Comparison of Architecture and I/O Characteristics'
description: A comparison of independent process-based RDBMSs and in-process embedded databases such as SQLite, RocksDB, BadgerDB, and PebbleDB from the perspectives of NVMe SSD I/O latency, MSA data isolation, and deployment architecture.
language: en
date: 2025-08-21T12:11:23.268337247Z
path: /blog/posts/database-servers-and-embedded-databases-zd4cb799f
category: database
---

## Database Servers

A database server refers to a database that executes as an independent server process and processes application requests over a network. Most familiar RDBMSs, such as MySQL, PostgreSQL, and Oracle DB, correspond to this model. Database servers possess the following advantages:

- **Centralized Management**: Data is integrated and managed in a single location, which facilitates consistency, security, backup, and recovery.
- **Resource Independence**: They are allocated their own CPU, memory, and storage, ensuring stable performance regardless of the state of the application.
- **High Concurrency and Scalability**: They are optimized for concurrent access by numerous users, and horizontal scaling through clustering or replication is relatively straightforward.

Owing to these characteristics, database servers have established themselves as the standard of software infrastructure over the past several decades. However, due to technological advancements and shifting environments, the drawbacks of database servers have begun to surface in certain contexts, and embedded databases are regaining attention as an alternative.

## A New Trend: Embedded Databases

An embedded database is a database engine that, without a separate server process, is incorporated into an application in the form of a library and executes within the same process. Representative embedded databases include SQLite, LevelDB, and RocksDB. The background behind the emergence of such embedded databases as a compelling alternative in contemporary technological environments is as follows:

- **The Advent of SSDs**

  In historical HDD-centric system environments, random access performance was markedly inferior compared to sequential data read/write performance. Consequently, minimizing disk I/O and maximizing memory caching constituted the core of performance optimization. Database servers overcame the physical limitations of HDDs by operating large-scale caches and batching write operations accordingly.

  However, the advent of SSDs has fundamentally altered this premise. SSDs deliver random I/O performance thousands of times faster than HDDs, with dramatically reduced latency. As a result, the conventional perception that "disk I/O is the primary bottleneck" has dissipated; instead, latency arising from remote DB server access over a network has begun to emerge as the new bottleneck phenomenon.

- **MSA and Data Independence**

  In the past, an architecture in which a single massive monolithic application relied on a single centralized database was commonplace. Although this approach is simple, as the scale of the service grew, modifying the data schema became difficult, and coupling became excessively tight as all services shared the same DB.

  In modern microservices architectures, the "Database per Service" principle is emphasized to resolve these issues. By allowing each service to own and encapsulate its own dedicated data store, independence among services is guaranteed, and fault isolation and scaling become easier. In this process, an embedded DB serves as an ideal choice for a per-service data store. Being lightweight, fast, and deployable alongside service code, it aligns remarkably well with MSA environments.

  Representatively, in Kubernetes environments, a pattern of deploying an embedded DB alongside an application container via the sidecar pattern to optimize local data processing is widely adopted. This yields the effect of reducing network bottlenecks and minimizing data access latency.

- **Simplification of Operational Environments**

  Database servers necessitate complex operational procedures, including installation, patching, backup, failure recovery, replication, and performance monitoring, which require dedicated DBAs and specialized operational personnel. Particularly in large-scale environments, this administrative burden is substantial.

  Embedded DBs substantially alleviate these issues. When a database is integrated within an application, unit testing, builds, version management, and deployment are conducted concurrently, eliminating the need to operate a separate server. Furthermore, when an application scales out, the embedded DB scales alongside it, enabling automated management through DevOps culture and CI/CD pipelines. Particularly in startups, small-scale services, and prototyping environments, embedded databases drastically reduce operational complexity and markedly accelerate development and deployment velocity.

- **Advancement of High-Performance System Languages and Ecosystems**

  Previously, it was common for databases and applications to be written in distinct languages. For instance, database engines requiring high performance were predominantly written in C or C++, whereas applications were developed in languages such as Java, Python, or PHP. Although this approach was effective for performance optimization, it carried limitations such as memory safety issues, complex concurrency handling, latency, and difficulties in library integration and deployment.

  However, with the recent rise of modern system programming languages such as Go and Rust, these limitations have been significantly mitigated. In particular, Go is well suited not only for high-performance applications but also for writing low-level programs such as database engines, making it possible to handle both the database and the application within a single language ecosystem.

  In practice, high-performance embedded databases such as [BadgerDB](https://github.com/hypermodeinc/badger) and [PebbleDB](https://github.com/cockroachdb/pebble) are actively utilized in Golang. This signifies that embedded databases have moved beyond merely serving as lightweight alternatives to database servers and have established themselves as significant contenders with intrinsic competitiveness.

## Conclusion

Under conditions requiring centralized management of large-scale data, complex transactions, and high concurrency, database servers remain the most robust solution. Nevertheless, in individual services within MSA environments, IoT edge devices, rapid prototyping, and projects where operational efficiency is paramount, embedded databases can serve as a more efficient and rational choice. Ultimately, what matters is selecting the optimal tool best suited to the given circumstances and requirements, and the evolution of embedded databases provides us with a broader and more diverse array of options.
