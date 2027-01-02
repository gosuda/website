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

Software engineering has evolved defensively for decades. We add tests, define interfaces, separate responsibilities, preserve backward compatibility, and guard against failure. Most engineers treat these habits as basic professional discipline, and much of that wisdom came from real outages. Lately, though, I keep asking myself whether this habit is still solving our problems, or whether it has quietly become our biggest obstacle.

## Defensive programming and responsibility

Why does defensive programming always win inside organizations? I think a large part of the answer is blame.

Organizations dislike putting major judgment calls in one person's hands. If an individual makes a call and it fails, both that engineer and the manager who delegated the decision are exposed. Procedures feel safer than people. Write enough rules, add enough sign-offs, and narrow the room for discretion, and you get predictable output regardless of who sits in the chair.

Skipping judgment is rational for the engineer too. Say "We do not need this rule here," and any failure lands squarely on you. Follow the manual, and even a bad outcome gets absorbed by the process.

Up to a point, that reaction is understandable. After an outage caused by a bad exception, codifying a rule prevents the exact same mistake. The trouble starts when we forget that risk sits on a wide spectrum. Apply uniform defensive rules to every change after one incident, and minor friction gets treated identically to catastrophic failure. Defense stops managing risk and starts replacing thought. Each rule makes individuals safer from blame while making the system harder to move.

## Defensive programming and system shape

Premature defense has another cost that gets discussed less often. When we start building a system, we do not know its right shape yet. Every module boundary, interface, and split of responsibility is a guess. Build defensively from day one, and your tests, abstractions, and operational habits set around that initial guess like concrete. By the time you realize a boundary is wrong, too much code already assumes it. Defensive layers protect a bad shape just as faithfully as they protect a good one.

## AI and defensive walls

Defense used to be expensive. Writing exhaustive guards took real engineering hours, which forced teams to pick their battles and kept codebases comparatively thin. Because you could not defend everything, you defended what mattered most.

AI is rapidly driving down the cost of defensive code. Once a basic structure exists, generating unit tests, enumerating edge cases, adding input checks, writing fuzzers, and wiring telemetry are all cheap.

Meanwhile, AI-generated code leaves plenty of subtle holes. You look at a generated function and wonder whether it actually handled every case, so you ask for more validation, more fallbacks, and more guards. Every new line of logic arrives wrapped in its own defensive wall.

Progress grinds down inside those walls. Blocking every hypothetical failure upfront pushes the code that actually moves the product forward further and further back. You end up with well-armored fragments inside a program that grows heavy, brittle to edit, and intimidating to change. Engineers trap themselves behind their own guards, stop shipping, and call that standstill safety.

## Offensive programming

That is why I talk about offensive programming. Offense and defense are not rivals; they belong to different stages of building software.

While the right design is still unclear, you have to work offensively. Redraw boundaries, delete speculative abstractions, and break your own structure when a cleaner shape appears. Once you land on a shape that holds up under real use, stop breaking it. Decide what genuinely cannot be allowed to fail, and put your defensive layers there.

What matters is getting the timing right between the two.

## Life-or-death problems

Working offensively puts weight back on personal judgment, because no rulebook tells you when to break an existing contract.

Can I break this API? Does anyone actually need backward compatibility here? Should this data layout be replaced? If this path fails, what happens to the user?

Push those questions far enough and they reduce to one: is this a life-or-death problem?

I think engineers should ask that far more bluntly. Losing customer funds and changing an internal function signature do not belong in the same conversation. Corrupting durable state is nothing like rewriting a broken test. Violating a security boundary is nothing like deleting an internal wrapper interface.

Inside large, defensive organizations, those distinctions flatten out. Every ticket is urgent and every interface is sacred. When everything is critical, nothing is. Alert on every anomaly and people mute the channel. Wrap every struct in an interface and nobody extracts a real abstraction. Fortify every internal seam and nobody remembers which boundary actually keeps the system safe.

We have to decide what must never fail and what is allowed to break and get fixed. Refusing to make that call in order to stay blameless leaves us unable to protect the few things that actually matter. Good engineering comes down to distinguishing major risks from minor ones, and accepting accountability for drawing that line.
