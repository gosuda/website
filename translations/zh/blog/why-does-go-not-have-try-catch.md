---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Go 选择显式错误返回与 panic-recover 而非 try-catch 异常抛出的原因
description: 探讨沿调用栈转移异常处理责任的 try-catch 结构的局限性，并阐释 Go 在调用点进行显式 error 处理以及仅将 panic-recover 限定于不可恢复状态的设计理念。
language: zh
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go 有意不支持 `try-catch`，仅支持 `panic-recover` 语法。此举招致了众多习惯于使用 `try-catch` 进行错误处理的开发者的不满。那么，Go 未引入 `try-catch` 的原因何在？这是因为 `try-catch` 本身存在诸多问题。

## try-catch-finally

`try-catch` 语句用于处理程序运行期间（runtime）可能出现的错误状况与异常情况。此外，`finally` 语句用于编写无论是否发生异常均须无条件执行的代码。

## 错误处理与责任

在 20 世纪 80 年代与 90 年代，错误处理极为简单。错误消息无非是“软盘已满”、“驱动器中无软盘”、“无软盘写入权限”之类。彼时的开发者在错误发生时，只需将该错误 `throw` 至统一的处理点进行集中处理即可。在这种情境下，`try-catch` 语句能够高效运作。

然而，随着时间推移，情况发生了变化。业务逻辑日益复杂，数据库与事务相继出现，开发者需要通过网络调用海量 API 并解析大量请求消息；甚至随着并发编程的兴起，还必须在非主线程的其他线程中处理错误。

错误已经复杂到无法再于单一位置统一处理，亦无法由单一位置对所有错误承担责任。正是在此背景下，`try-catch` 暴露出了严重的问题。

## try-catch 的责任转嫁

一言以蔽之，`try-catch` 是引发错误的主体将错误处理的责任（善后工作）推诿给他者的方式。这一推诿的对象可能是 `catch` 语句，可能是其父方法，也可能是父方法的父方法的父方法的……某个上层调用者。换言之，在错误处理日益繁多且复杂的环境中，`try-catch` 所采取的策略正是“总会有人来处理的”。请看以下代码：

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

上述代码的问题在于，不仅难以明确负责处理 `printStackTrace` 的主体究竟是谁，亦无法判断错误源自哪一行代码。更为严重的是，随着 `try` 代码块中逻辑的不断增加，问题将愈发棘手。然而具有讽刺意味的是，开发过程越复杂，开发者越容易沉溺于这种转嫁责任的 `try-catch` 语句之中，不再深思错误处理之道，责任意识逐渐淡薄，最终忘却了错误与异常处理的本质。那么，Golang 是如何解决这一问题的呢？

## panic, recover

Go 的优势之一，在于其内建了多种旨在防止开发者误入歧途、促使其成为更优秀开发者的机制。`panic-recover` 便是其中的典范。

乍看之下，`panic` 与 `recover` 似乎与 `try-catch` 并无二致，但其本质区别在于，当问题发生时，前者不会将责任推向外部。在 Go 中发生 `panic` 时，与其将该值抛向外部，不如在引发 `panic` 的位置就地加以解决。这赋予了开发者处理错误的责任，促使其更深入地思考应当由谁、在何处、以何种方式处理该错误。这既保障了使用者的自主性，也为审慎权衡留出了空间。

此外，`panic` 一词的选用亦可谓恰当至极。与 `try-recover` 不同，`panic-recover` 仅凭字面含义便向开发者施加了明确的约束：它只应被用于无可置疑的严重错误状态，而非一般的异常情况。开发者自然不会滥用 `recover`，而仅在确有必要之处使用它。这对在 Go 中编写简洁明了的代码大有裨益。
