---
id: b512d90615e48e4767b79aba30ad4089
author: snowmerak
title: Politics and Computers
description: An examination of how politics and computer science, two fields that appear distinct yet resemble each other, resolve societal problems and how developers become new legislators.
language: en
date: 2025-08-29T16:17:11.199526621Z
path: /blog/posts/politics-and-computers-zc4a4a358
category: ai
---

## What Is Philosophy

What do you consider philosophy to be? According to its dictionary definition, it is `the activity of reflecting upon life and fundamental questions of the world and seeking answers`. One may also propose an operational definition: rather than solving problems with predetermined answers, it is the act of expanding thought through a succession of recurring or cascading questions and sharing the resulting answers.

In the past, while completing my undergraduate studies, I enrolled in a course related to political philosophy. I recall that during my self-introduction, the professor remarked something to the effect that `political philosophy and computer science are disciplines situated at the pinnacles of different philosophies`. Although those may not have been the exact words and phrasing, that appears to have been the general import of the statement.

### Computer Science

I regard computer science as `a fundamental inquiry aimed at resolving logical problems`. Consequently, any given problem may yield multiple answers depending on the thinker. The most representative example is sorting. Even within the inquiry into how to arrange sequential data in order, numerous approaches exist, such as bubble, insertion, selection, merge, quick, heap, and Tim sort. Moreover, by decomposing and analyzing these methods, superior algorithms may emerge.

Viewed locally, it may also be characterized as `constructing and proving`. In the sorting example immediately above, one continuously constructs mechanisms for ordering data and proves the resulting outcomes. For developers, a more familiar illustration is receiving a project specification, implementing it, and proving that it operates properly.

### Political Philosophy

I regard political philosophy as `a fundamental inquiry aimed at resolving societal problems`. It repeatedly interrogates pre-existing problems that differ across eras, generates answers, and shares them with the present and the future. It primarily addresses abstract values such as justice, liberty, equality, and power, which are interpreted differently across periods and cultures, and it is characterized by the absence of fixed boundaries between absolute good and evil or between definitively right and wrong answers.

Furthermore, when viewed locally like computer science, it may be seen as `questioning and reflecting`. It incessantly questions issues as they arise, reflects upon why they occurred and what better direction might exist, and produces answers. Here too, numerous answers emerge in proportion to the number of individuals engaged in thought.

## Why Must We Also Understand Politics and Computing?

### A Relationship of Mutual Invocation

Although the two domains appear to investigate entirely separate territories, they in fact share considerable similarities and frequently serve as each other's cause and effect.

Allow me to provide a single example.

1. If personal health data are stored securely in the cloud, individual hospitals will be able to access them rapidly when required ⇒ One implements this through programming, utilizing the capabilities of each domain in a secure and accessible manner.
2. Then to whom do those data belong? To me? To the registrar who entered them? Or to the governing organization? The software vendor? The state? To what extent may they inspect my data? To what extent and by what means can I be assured that my personal information is protected? ⇒ Political discourse concerning the differing stances and conflicting interests of various communities and individuals will ensue.
3. Thereafter, political discourse and programmatic design and implementation will recur iteratively in a continuous chain.

In this manner, computer science is employed to resolve existing societal problems, and political philosophy is subsequently invoked to recognize, question, and resolve the new problems arising therefrom. In the contemporary information society, this is a natural phenomenon.

## Are Politics and Computing Analogous?

### Aspects That Appear Dissimilar

The two domains have also evolved in comparable forms. Nevertheless, at their foundation lies a distinction between ambiguous expression and explicit expression, analogous to the relationship between social philosophy and natural philosophy. Whereas political philosophy rests upon mutable and ambiguous definitions formulated in natural language, computer science is grounded in immutable and unambiguous propositions expressed through mathematical formulas rather than natural language.

Their directional orientations are likewise articulated in subtly different terms. Computer science posits that an optimal solution may exist. Political philosophy, by contrast, speaks in terms of more ambiguous concepts such as more persuasive arguments, better-substantiated arguments, or more ethical arguments. Yet from my perspective, the trajectories of the two fields are nearly identical. Ultimately, both appear to pursue `a better next state`. Indeed, even within computer science, which encompasses diverse subfields, media compression (commonly known as codecs) strives to achieve superior compression ratios, compression performance, and licensing costs.

### Aspects That Appear Similar

A representative parallel is that programming languages and ideologies of governance appear to apply to human beings in similar ways. Although each language cannot be strictly mapped onto an ideology, I shall list them below for amusement.

- C (`The developer knows what they are doing`): I would liken it to republicanism. Historically, it resembles the republican form of government that formed the bedrock of Western political systems, and it also shares traits with communitarianism, which emphasizes individual civic consciousness and personal effort toward higher ideals. Furthermore, the principle that rights entail corresponding responsibilities feels analogous.
- Java (`Write once, run anywhere`): I am uncertain. Strong laws exist, and although one leads a standardized life in adherence to them, that environment provides stability and freedom within its bounds. Moreover, once one enters Spring, various welfare benefits await. Shall we call it liberalism?
- C# (`Harmony between developer productivity and software engineering principles`): Under the patronage of a strong government, everything is meticulously architected, and within what has been planned thereupon, productivity and performance can be driven to their utmost limits. A planned economy suits it well. What distinguishes it from communism is that it releases the means of production and places no restrictions upon producers.
- Go (`Discard complexity, embrace pragmatism and efficiency`): There is no exact equivalent. Since it provides everything so generously, let us designate it a welfare state.
- Rust (`Safety without sacrificing performance`): Rust's ownership and lifetimes are governed by a strict ruler: the compiler. Because this mirrors a community managing and planning the means of production to guarantee stability and prevent the inequalities and hazards arising from unconstrained individual economic activity, thereby curtailing certain individual freedoms to pursue the safety and equality of the entire system, I consider it socialism.
- JavaScript (`Flexibility, permissiveness, and ubiquity`): I would liken it to capitalism. In this language, individuals come to possess the means of production, and indeed possess abundant infrastructure as well. Consequently, diverse manufactured goods emerge, and anyone may pursue profit through free competition. However, an unregulated market soon descended into chaos.
- TypeScript (`Extended JavaScript`): Naturally, it is modified capitalism. When faith in pure capitalism falters, the government intervenes to some degree to overcome market instability. Although the previous absolute liberty has receded comparatively, anyone remains free to enter the market and compete.

Moreover, a surprisingly substantial number of developers quarrel over languages as though waging ideological warfare in the physical world. The language itself becomes both a familiar ideology for the developer and an ideal to be pursued.

#### States and Architectures

- Monolithic Architecture and the Centralized State: Everything is contained within a single vast codebase and a single binary. This possesses a structure analogous to a unitary state or an absolute monarchy governed by a potent central authority. All functions of the state are controlled by a singular regime of power.
  - Its advantages lie in being the easiest form of state to establish and enabling rapid decision-making. This aligns with the advantage of delivering complete software quickly. Because all resources and information are concentrated in a single locus, management is straightforward.
  - However, as the state grows larger, adapting to change becomes difficult, and even altering a minor law or institution requires reviewing and applying changes across the entirety. There is also the risk that a failure in one sector may paralyze the entire nation. Similarly, a monolithic system struggles to adapt to change due to its massive codebase and tightly coupled code; modifying even a single line necessitates assessing the blast radius, and a defect originating in one module easily propagates across the entire system.
- MSA and the Federal State: Each function of the system is decoupled into an independent service. This resembles a federal state composed of multiple autonomous constituent states. Each service and state likewise maintains independent infrastructure. The interference of the central government is relatively loose, and the uncertainty regarding when secession or accession might occur is similarly analogous.
  - Fundamentally, each autonomous state and service may independently amend its laws or write its code. Consequently, they need not synchronize their pace with one another. Moreover, even if a problem arises in one location, the entire federation is unlikely to be paralyzed. Each region or domain may also select the institution (or technology) best suited to its circumstances.
  - Nevertheless, reaching mutual consensus or establishing communication channels is challenging. Enforcing consistent policy is difficult and may induce confusion.
- EDA (Event-Driven Architecture) and Civil Society: Rather than a central government or representative issuing direct commands, individuals proactively and autonomously pick up and resolve societal problems as they arise. This mirrors the defining characteristic of EDA, wherein upon the occurrence of an event, one of the subscribers autonomously retrieves and processes it.
  - Anyone can participate with ease. In EDA likewise, a new service can readily become a new subscriber and join the process.
  - However, its drawback is the inability to grasp the overall flow. It is difficult to trace who processed what and in what manner, and impossible to foresee what chain reactions a single event may trigger.
- Layered Architecture and Feudalism: Feudalism is a structure in which each tier fulfills its assigned roles and responsibilities, thereby discharging obligations toward the superior tier. Because these tiers are bound by a form of contractual relationship and constitute a strict vertical hierarchy of governance, one can discern a parallel with Layered Architecture.

Although many additional analogies could be drawn, the crux of this essay lies not in the structures themselves, but in the process by which those structures are constructed.

## Might Problem-Solving in Development and Politics Be Identical?

If software architectures resemble state regimes, then the processes by which both are constructed likewise trace remarkably parallel lines. The process of developing software is, in essence, no different from a political act that establishes and advances a new order within digital space.

1. Public Articulation of Societal Problems and Requirements Analysis**:** Everything commences with the question, "What is the problem?" Just as the hardships and grievances of civil society are brought into public discourse to become political agendas, user inconveniences and demands undergo analysis to become the first milestone of development: the 'requirements specification'.
2. Constitutional Design and Architectural Design**:** What kind of nation shall we build? What kind of system shall we construct? Just as politicians erect the framework of constitutions and statutes upon ideology and philosophy, architects draft the blueprint of the architecture that will form the bedrock of the system based upon technical conviction. The decisions made at this stage govern the fate of the system.
3. Policy Execution and Software Implementation**:** Once the blueprint is finalized, developers write actual code, and administrative bureaucrats execute policies in accordance with the law. This is the process whereby an abstract plan is born as a concrete entity operating in the real world.
4. Judgment Through Elections and Software Testing**:** Policies are judged for their legitimacy through elections and public opinion. Software is verified for its value through QA team testing and user feedback. Both can survive only by securing the consent of the sovereign (citizens, users).
5. Institutional Reform and System Maintenance**:** Laws and systems, once established, are not eternal. Just as outdated laws are amended and institutions are reformed to keep pace with changing eras, software likewise becomes dead code the moment it ceases 'refactoring' to adapt to evolving environments and ameliorate internal inefficiencies.

Thus, the entire continuum from problem definition through design, implementation, verification, and ceaseless improvement demonstrates that the two domains share the same cadence of problem-solving.

## The Day of the New Legislators

The information society has rendered the distance between the pinnacles of those two philosophies meaningless. Code is no longer a mere logical circuit; it has become 'law (Code is Law)' that governs human relationships, distributes power, and realizes societal values. If the architectures we design resemble the governance structures of states, and the development processes we follow mirror political consensus-building, then who indeed are we developers? And what must politicians do?
Therefore, developers must now reflect not only upon the logic of code, but also upon the society that their code will construct, while politicians must comprehend not only the logic of votes, but also the logic of the technology that moves the world. For the formidable power we wield within our respective domains carries a commensurate ethical responsibility.
