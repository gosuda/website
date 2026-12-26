---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Why Go Chose Explicit Error Returns and panic-recover Over try-catch Exception Throwing
description: Examines the limitations of try-catch structures that shift exception-handling responsibility up the call stack, and explains Go's design of explicit error handling at the call site and panic-recover restricted to unrecoverable states.
language: en
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go intentionally does not support try-catch and instead supports only the panic-recover syntax. This has drawn criticism from numerous developers who are accustomed to error handling with try-catch. What, then, is the reason for omitting try-catch? It is because try-catch possesses several inherent problems.

## try-catch-finally

The try-catch construct is a statement designed to handle error conditions and exceptional situations that may arise during program execution (runtime). Furthermore, the finally clause contains code that must be executed unconditionally, regardless of whether an exception occurs.

## Error Handling and Responsibility

In the 1980s and 1990s, error handling was exceedingly simple. Error messages consisted entirely of statements such as 'floppy disk full', 'no floppy disk in drive', and 'no write permission on floppy disk', and developers of that era handled errors collectively by throwing them to a designated error-handling point. Under such circumstances, the try-catch construct operated efficiently.

However, over time, circumstances changed. Business logic grew complex, databases and transactions emerged, countless APIs had to be invoked over networks while parsing numerous request messages, and with the advent of concurrent programming, errors even had to be handled on threads other than the main thread.

Errors became too complex to be handled in a single location, and no single site could take responsibility for all errors. It is at this juncture that a serious problem arises with try-catch.

## The Shifting of Responsibility in try-catch

In a word, try-catch is a mechanism by which the entity that triggers an error defers responsibility for handling (cleaning up after) the error to someone else. That target may be a catch clause, a parent method, or a parent's parent's parent's parent's... someone. In other words, in a world where error handling is proliferating and growing increasingly complex, the approach chosen by try-catch is essentially 'someone else will take care of it'. Consider the following code.

```java
try {
    data = readFile("hello.txt");
    structuredData = parseData(data);
    insertDBStatus(structuredData[1]);
    startHTTPServer(structuredData[2]);
} catch (Exception e) {
    e.printStackTrace();
}
```

The problem with the code above is that it is unclear what entity is responsible for handling printStackTrace, and it becomes impossible to discern which line of code raised the error. Indeed, the more logic is placed inside the try block, the more severe this problem becomes. Paradoxically, however, as software development grew more complex, developers became addicted to the responsibility-shifting try-catch construct, ceased to deliberate over error handling, saw their sense of accountability diminish, and ultimately forgot the fundamental nature of error and exception handling. How, then, did Golang resolve this issue?

## panic, recover

One of the merits of Go is that it provides several systems designed to prevent developers from falling into bad habits and to guide them toward becoming better developers. panic-recover can be cited as one such example.
​
At first glance, panic and recover may appear no different from try-catch, yet they differ in that when a problem occurs, responsibility is not shifted externally. In Go, when a panic occurs, rather than passing the value outward, it ought to be resolved at the location where the panic originated. This assigns the responsibility of error handling to the developer and encourages more rigorous deliberation over where, by whom, and how the error should be handled. It preserves user autonomy while leaving room for thoughtful design.

Moreover, the choice of the word panic is notably astute; unlike try-recover, panic-recover exerts pressure on the developer through its terminology alone to use it only in unambiguous error conditions rather than routine exceptional situations. Naturally, developers avoid overusing recover and employ it only where genuinely necessary. This greatly contributes to writing concise code in Go.