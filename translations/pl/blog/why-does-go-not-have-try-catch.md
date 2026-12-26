---
id: 448c02f1efb1042bc9e1d256fcd2acad
author: Rabbit Princess
title: Dlaczego Go wybrał jawne zwracanie errorów i panic-recover zamiast rzucania wyjątków try-catch
description: Analiza ograniczeń struktury try-catch, która przerzuca odpowiedzialność za obsługę wyjątków wzdłuż stosu wywołań, oraz omówienie projektu Go opartego na jawnej obsłudze error w miejscu wywołania i mechanizmie panic-recover ograniczonym do stanów nieodwracalnych.
language: pl
date: 2024-10-16T07:06:25.186989697Z
path: /blog/posts/why-doesn-t-go-have-try-catch-zeb312147
category: language
lang_canonical:
    ko: https://blog.naver.com/sjc02183/222927597790
---

Język go celowo nie wspiera konstrukcji try-catch, udostępniając jedynie składnię panic-recover. Wywołuje to niezadowolenie licznych programistów przyzwyczajonych do obsługi błędów przy użyciu try-catch. Jaki jest zatem powód rezygnacji z try-catch? Wynika to z faktu, że try-catch wiąże się z wieloma problemami.

## try-catch-finally

Konstrukcja try-catch służy do obsługi sytuacji błędnych oraz wyjątkowych, które mogą wystąpić w trakcie wykonywania programu (w runtime). Ponadto blok finally zawiera kod, który musi zostać bezwarunkowo wykonany niezależnie od tego, czy wystąpił wyjątek.

## Obsługa błędów a odpowiedzialność

W latach 80. i 90. obsługa błędów była niezwykle prosta. Komunikaty o błędach ograniczały się do „dyskietka pełna”, „brak dyskietki w stacji” czy „brak uprawnień do zapisu na dyskietce”, a programiści tamtego okresu w razie wystąpienia błędu rzucali go (throw) aż do punktu obsługi błędów i przetwarzali go w sposób ujednolicony. W takich okolicznościach konstrukcja try-catch działała efektywnie.

Jednakże wraz z upływem czasu sytuacja uległa zmianie. Logika biznesowa stała się złożona, pojawiły się bazy danych i transakcje, należało wywoływać liczne API poprzez sieć i interpretować ogromną liczbę komunikatów request, a w wyniku rozwoju programowania współbieżnego błędy trzeba było obsługiwać w innych wątkach niż główny.

Błędy stały się zbyt złożone, aby można je było obsługiwać w jednym miejscu, i żadne pojedyncze miejsce nie było w stanie ponosić odpowiedzialności za wszystkie z nich. W tym właśnie punkcie pojawia się poważny problem związany z try-catch.

## Przerzucanie odpowiedzialności w try-catch

Mówiąc wprost, try-catch jest metodą polegającą na tym, że podmiot wywołujący błąd przerzuca odpowiedzialność za jego wystąpienie (oraz posprzątanie po nim) na kogoś innego. Tym odbiorcą może być blok catch, metoda nadrzędna, metoda nadrzędna metody nadrzędnej i tak dalej. Innymi słowy, w świecie, w którym obsługa błędów staje się coraz liczniejsza i bardziej złożona, podejściem wybranym przez try-catch jest po prostu „ktoś inny się tym zajmie”. Przyjrzyjmy się poniższemu kodowi.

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

Problem w powyższym kodzie polega na tym, że nie jest jasne, kto odpowiada za obsługę printStackTrace, ani nie można ustalić, w którym fragmencie kodu wystąpił błąd. Co więcej, im więcej logiki umieszcza się wewnątrz bloku try, tym bardziej dotkliwy staje się ten problem. Paradoksalnie jednak, im bardziej złożone stawało się tworzenie oprogramowania, tym bardziej programiści uzależniali się od przerzucającej odpowiedzialność konstrukcji try-catch, przestawali zastanawiać się nad obsługą błędów, ich poczucie odpowiedzialności słabło, aż w końcu zapomnieli o istocie obsługi błędów i wyjątków. W jaki zatem sposób golang rozwiązał ten problem?

## panic, recover

Jedną z zalet języka go jest obecność szeregu mechanizmów mających na celu zapobieganie złym praktykom i kształtowanie dobrych nawyków u programistów. Przykładem tego jest również panic-recover.
​
Na pierwszy rzut oka panic i recover nie różnią się od try-catch, lecz odmienność polega na tym, że w razie wystąpienia problemu odpowiedzialność nie jest przerzucana na zewnątrz. W go, gdy dojdzie do panic, zamiast przekazywać tę wartość dalej, należy rozwiązać problem w miejscu jego wystąpienia. Nakłada to na programistę odpowiedzialność za obsługę błędu, skłaniając go do głębszego namysłu nad tym, gdzie, kto i w jaki sposób powinien dany błąd obsłużyć. W ten sposób zapewnia się użytkownikowi autonomię, pozostawiając jednocześnie przestrzeń do refleksji.

Również wybór samego słowa panic należy uznać za wyjątkowo trafny, ponieważ w przeciwieństwie do try-recover, określenie panic-recover już samą swoją nazwą wywiera na programiście presję, aby stosować je wyłącznie w sytuacjach ewidentnego błędu, a nie w zwykłych sytuacjach wyjątkowych. W sposób naturalny programista unika nadużywania recover i korzysta z niego wyłącznie tam, gdzie jest to konieczne. Stanowi to znaczną pomoc w pisaniu zwięzłego i przejrzystego kodu w go.