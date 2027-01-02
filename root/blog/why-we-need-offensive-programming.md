---
id: b37e62f14c894a2d95017e3c6f28a419
author: gosunuts
title: Why We Need Offensive Programming
description: How premature defensive programming locks in broken system shapes, why AI lowers the cost of building defensive walls that stall progress, and how to separate exploration from real life-or-death invariants.
language: en
date: 2026-08-08T07:15:00Z
path: /blog/posts/why-we-need-offensive-programming-zb37e62f1
category: members
---

## Defensive programming

Software engineering has evolved defensively for decades. We add tests, define interfaces, separate responsibilities, preserve backward compatibility, and guard against failure. Most engineers treat these habits as basic professional responsibility, and much of that wisdom was earned through real outages and painful mistakes. Lately, though, I keep asking myself a different question: is this habit actually solving our problems, or has it become one of our biggest obstacles?

## Defensive programming and responsibility

Why does defensive programming keep winning inside organizations? One major reason is responsibility.

Organizations are afraid to hand large decisions and accountability to individuals. If a system relies on one person's judgment and fails, both that person and the leadership that granted the authority take the blame. Organizations therefore prefer to trust procedures over people. They write rules so anyone produces roughly the same output, add approval gates, and shrink the scope in which an individual engineer is allowed to exercise judgment.

Avoiding judgment pays off for the individual too. If you decide, "We do not need this rule here," you own the outcome. Following the manual is safe. Even when the result is bad, "I followed the standard process" distributes the blame across the institution.

Up to a point, that reaction makes sense. When someone abuses an exception or makes a bad call that causes an outage, an organization learns by removing exceptions, codifying rules, and eliminating future judgment calls. The problem is that real engineering risk is a spectrum, not a binary switch. Once you apply the same defensive rules everywhere to prevent a repeat failure, the distinction between minor friction and catastrophic failure disappears. Defense stops being a tool for managing risk and turns into a habit that replaces judgment. As those choices pile up, the system becomes harder to move by the exact degree that each individual becomes safer from blame.

## Defensive programming and system shape

Premature defense carries a quieter side effect. When we first build a system, we do not know the right answer. Module boundaries, interfaces, and splits of responsibility are hypotheses. If you design defensively from day one, tests, abstractions, and operational rules pour concrete around your initial structure. When you later discover that a boundary sits in the wrong place, too much of the codebase already depends on it. Defensive layers protect a bad shape just as faithfully as they protect a good one. Your effort to guard against failure traps you inside a failed design.

## AI and defensive walls

In the past, defense was expensive. Writing exhaustive guards took human time, which forced teams to stay selective and kept systems relatively thin. Because you could not defend everything, you defended what mattered most.

AI is dropping the cost of defensive code fast. Once a shape exists, expanding test suites, hunting edge cases, adding validation, writing property tests or fuzzers, and wiring observability are far cheaper than they used to be.

At the same time, AI-generated code is powerful yet full of subtle gaps. Engineers naturally suspect it: "Did the model handle this case properly?" That suspicion immediately produces more validation, more fallbacks, and more defensive checks. Every line of AI-written logic arrives surrounded by a perimeter wall.

Those walls stall forward motion. Trying to block every hypothetical failure upfront pushes the code that actually advances the product further out of reach. You end up with a pile of heavily fortified fragments inside a whole that grows heavier, harder to change, and scarier to touch.

Eventually, engineers lock themselves inside the walls they built, stop moving forward, and call that paralysis "safety." That is the exact opposite of earlier engineers who had to choose and move ahead under tight resource limits. Trying to protect the code ends up stopping people from writing working software.

## Offensive programming

That is why I talk about offensive programming. It is not the opposite of defensive programming; the two belong to different phases of work.

While you still do not know what the right design looks like, you have to explore offensively. Move boundaries, rip out unnecessary abstractions, and break existing structures when needed until you find a better shape. Once you find a shape worth keeping, stop breaking things. Identify what genuinely must not fail, and build your defensive layers around that proven shape.

The core skill is separating the timing of offense from the timing of defense.

## Life-or-death problems

Programming offensively increases personal responsibility because you judge instead of following a preset checklist.

Can we break this API? Do we really need backward compatibility here? Can we replace this data layout? How does this failure actually affect a user?

Keep asking those questions and they converge on one test: is this a life-or-death problem?

We need to ask that question far more often in software. Risks do not carry equal weight. Losing user funds is not the same as changing an internal API. Losing durable data forever is not the same as rewriting a test suite. Breaching a security boundary is not the same as deleting an internal wrapper interface.

As organizations grow and defensive culture hardens, those differences blur. Everything becomes critical, and everything demands protection. When every event is critical, nothing is critical. Put alerts on everything and nobody reads alerts. Put an interface in front of every concrete type and nobody builds real shared abstractions. Guard every internal seam and nobody can tell which boundary actually protects the system.

Someone has to judge what must never fail and what can break and be fixed tomorrow. That judgment carries responsibility. If we protect everything to avoid owning that decision, we lose the focus needed to defend what truly matters.

Good engineering is not eliminating all risk. It is telling heavy risks apart from light ones, and taking responsibility for the difference. Without that responsibility, real defense does not exist either.
