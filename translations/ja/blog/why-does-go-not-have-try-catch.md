---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Go が try-catch による例外送出の代わりに明示的な error 返却と panic-recover を選択した理由
description: call stack に沿って例外処理の責任を転嫁する try-catch 構造の限界を考察し、呼び出し地点での明示的な error 処理と、回復不可能な状態にのみ限定された Go の panic-recover 設計を解説します。
language: ja
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Go は意図的に try-catch をサポートしておらず、panic-recover 構文のみをサポートしている。これは try-catch を用いた error 処理に慣れ親しんだ数多くの開発者から不満を買っている。それでは、try-catch を導入しない理由は何であろうか。それは try-catch が複数の問題点を抱えているためである。

## try-catch-finally

try-catch 構文は、プログラムの実行中(runtime)に発生し得る error 状況および例外状況を処理するための構文である。さらに、finally 構文には例外発生の有無にかかわらず必ず実行されるべきコードを記述する。

## error 処理と責任

80年代と90年代においては、error 処理は極めて単純であった。error メッセージは「フロッピーディスクが満杯である」、「ドライブにフロッピーディスクが存在しない」、「フロッピーディスクへの書き込み権限がない」といったものがすべてであり、この時代の開発者は error が発生すると該当の error を error 処理地点まで throw して共通化し処理していた。このような状況下では、try-catch 構文は効率的に機能していた。

しかしながら、時間の経過とともに状況は変化した。ビジネスロジックは複雑化し、database と transaction が登場し、network を通じて数多くの API を呼び出しながら多数の request メッセージを解析しなければならなくなり、さらには concurrency programming の登場によって、main ではない別の thread で error を処理しなければならなくなった。

error はもはや一箇所では処理しきれないほど複雑化し、どこか一箇所ですべての error の責任を負うことはできなくなった。ここで try-catch に深刻な問題が生じる。

## try-catch における責任転嫁

try-catch とは、一言で言えば、error を発生させた主体が error 発生に対する責任(後処理)を誰かに先送りする手法である。その先送りの対象は catch 構文であるかもしれず、自身の親 method であるかもしれず、あるいは自身の親の親の親の親の...誰かであるかもしれない。言い換えれば、error 処理が増加し複雑化する世界において、try-catch が選択した手法は、まさに「誰かがやってくれるだろう」というものなのである。以下のコードを参照されたい。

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

上記コードの問題点は、printStackTrace を処理する主体が何であるかも明確でなく、どのコードで error が発生したのかも把握できなくなるという点である。さらには try 命令文の内部により多くのロジックが追加されるほど、問題は一層深刻化する。しかし逆説的なことに、開発が複雑化すればするほど、開発者は責任を転嫁する try-catch 構文に依存するようになり、error 処理に対する考察を行わず、責任感も希薄になり、最終的には error と例外処理の本質を見失うに至った。それでは、Golang はどのようにしてこの問題を解決したのか。

## panic, recover

Go の利点の一つは、開発者を誤った道に陥らせず、優れた開発者へと導くための多様な仕組みが備わっている点であると言える。panic - recover もまたその一例として挙げられる。
​
panic と recover は一見すると try-catch と相違ないように見えるが、問題を引き起こした際に責任を外部へ転嫁しないという点で異なっている。Go において panic が発生した際には、該当の値を外部へ回すのではなく、panic が発生した位置で解決を図らなければならない。これは開発者に error 処理に対する責任を付与し、該当の error をどこで、誰が、どのように処理すべきかをより深く熟考するよう促すものである。ユーザーに自律性を保証しつつも、思考する余地を残しているわけである。

また、panic という用語の選定も極めて卓越していると言え、try-recover とは異なり、panic-recover は用語それ自体によって、例外状況ではなく明白な error 状況においてのみ使用しなければならないという圧力を開発者に与える。自然と開発者は recover を濫用することなく、必要な箇所でのみ使用するようになる。これは Go において簡潔なコードを書く上で大きな助けとなる。
