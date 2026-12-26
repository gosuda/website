---
id: 2ceff210f0c200f8a3416690cac45bb5
author: Rabbit Princess
title: 'Porównanie projektowania języków w środowisku generowania kodu przez LLM: koszt abstrakcji a jawność języka Go'
description: Analizuje przyczyny, dla których polimorfizm obiektowy, syntactic sugar oraz złożone drzewa modułów zwiększają koszt wnioskowania kontekstowego modeli LLM, a także wyjaśnia, dlaczego język Go z jawnym przepływem sterowania i prostą składnią jest korzystny dla generowania kodu przez AI.
language: pl
date: 2025-05-18T04:44:19.742674221Z
path: /blog/posts/modern-language-of-the-ai-era-z2d7204f1
category: ai
lang_canonical:
    ko: https://blog.naver.com/sjc02183/223844938175
---

## Języki nowoczesne

Język nowoczesny oznacza język, który w porównaniu z językami przeszłości zapewnia wyższą produktywność, stabilność, bezpieczeństwo oraz łatwość utrzymania. Języki te aktywnie wprowadzają najnowsze techniki i koncepcje, udostępniając programistom bardziej wydajne i bezpieczne narzędzia programistyczne. Do reprezentatywnych języków nowoczesnych należą Java, Rust, Python, TypeScript i inne, które charakteryzują się następującymi cechami.

### 1. Projektowanie obiektowe ( OOP )

Większość języków nowoczesnych została zaprojektowana w oparciu o koncepcje programowania obiektowego. Programowanie obiektowe wspiera zasady takie jak encapsulation, inheritance oraz polymorphism, a dzieląc złożony system na małe jednostki obiektów i zarządzając nimi, czyni strukturę programu przejrzystą i elastyczną. Jest to szczególnie skuteczne w kontrolowaniu kosztów i nakładu pracy podczas tworzenia oprogramowania na dużą skalę oraz w ograniczaniu problemów mogących wystąpić w trakcie utrzymania.

### 2. Syntactic sugar i wyrażenia

Aby zwiększyć czytelność kodu i produktywność programistów, języki nowoczesne oferują różnorodne elementy syntactic sugar oraz składnię opartą na wyrażeniach. Funkcjonalności takie jak ternary operator, lambda expression czy pattern matching ograniczają kod boilerplate, czynią kod przewidywalnym oraz podnoszą produktywność programistów.

### 3. System modułów

Języki nowoczesne umożliwiają poprzez system modułów rozdzielenie programu na wiele jednostek i zarządzanie nimi. Ułatwia to ponowne wykorzystanie kodu oraz zarządzanie zależnościami, a także usprawnia utrzymanie projektu nawet wraz ze wzrostem jego skali. Reprezentatywnymi przykładami są Maven/Gradle w języku Java, Cargo w języku Rust oraz npm/yarn w języku TypeScript.

### 4. Język pośredni i maszyna wirtualna

Języki nowoczesne wprowadzają język pośredni oraz virtual machine w celu zapewnienia niezależności od platformy, optymalizacji wydajności oraz bezpieczeństwa. Reprezentatywnymi przykładami są JVM, LLVM, WASM, GraalVM i inne.

## Programowanie w erze AI i ograniczenia języków nowoczesnych

Języki nowoczesne powstały przy założeniu, że większość kodu jest pisana przez ludzi. W naturalny sposób celem języków nowoczesnych jest ograniczanie powtarzalnych zadań, zwiększanie produktywności oraz efektywna implementacja dużych systemów oprogramowania poprzez strukturę umożliwiającą współpracę programistów. Jednakże w erze AI założenie to coraz bardziej upada. Narzędzia oparte na AI, takie jak Copilot czy Cody, automatyzują znaczną część pisania kodu, a ilość kodu, jaką może wytworzyć jeden programista, rośnie w sposób wykładniczy. W rezultacie cechy języków nowoczesnych, które w przeszłości były postrzegane jako zalety, stopniowo przekształcają się w przestarzałe wady.

### Projektowanie obiektowe

AI potrafi szybko i dokładnie analizować strukturę, w której wszystkie informacje są jawnie określone w obrębie jednej funkcji lub jednego modułu. Z drugiej strony, wraz ze wzrostem kontekstu zwiększa się zakres wymagający wnioskowania, wskutek czego produktywność i dokładność AI maleją. Kod napisany w paradygmacie OOP rozprasza logikę pomiędzy wiele obiektów, zamiast zarządzać nią w jednym miejscu, co w konsekwencji wymaga od AI większego kontekstu. Rozważmy poniższy kod.

```java
public class AnimalHandler {
    public void handle(Animal animal) {
        animal.speak();
    }
}

public class Main {
    public static void main(String[] args) {
        AnimalHandler handler = new AnimalHandler();

        Animal a1 = new Dog();
        Animal a2 = new Cat();
        Animal a3 = new Horse();

        handler.handle(a1);
        handler.handle(a2);
        handler.handle(a3);
    }
}
```

W powyższym kodzie AI musi powtarzać następujące kroki wnioskowania, aby ustalić, jakie działanie faktycznie wykona metoda speak()

1. Instancją jakiej konkretnej klasy jest animal?
2. Gdzie zdefiniowana jest przesłonięta (override) metoda speak() w tej klasie?
3. Gdzie znajdują się definicje klas Dog oraz Cat i jakie jest ich wewnętrzne działanie?
4. Czy nie istnieje możliwość, że klasy Dog oraz Cat zostaną przesłonięte w innej klasie?

Informacje te nie są zgromadzone w jednym pliku ani w jednej funkcji i można je zrozumieć wyłącznie poprzez prześledzenie relacji między plikami klas oraz struktury dziedziczenia. Co więcej, elementy rozstrzygane w czasie wykonania (runtime), takie jak reflection czy dynamic loading, stanowią z perspektywy AI swoisty black box, przez co ich analiza jest w praktyce niemożliwa.

### Syntactic sugar i wyrażenia

AI preferuje zachowanie jawne od niejawnego oraz przedkłada łączenie prostych struktur w celu uzyskania jednego poprawnego rozwiązania nad sięganie po złożone konstrukcje. Z kolei syntactic sugar dopuszcza różnorodne formy zapisu, podczas gdy ich wewnętrzne działanie jest często identyczne lub zbliżone. AI musi uczyć się znaczenia każdej z tych różnorodnych form z osobna, a w określonych sytuacjach może napotykać trudności z ustaleniem priorytetu, którą składnię należy zarekomendować.

### Język pośredni i maszyna wirtualna

AI uczy się przede wszystkim w oparciu o kod źródłowy. Natomiast w języku pośrednim (bytecode) w trakcie kompilacji usuwane są semantyczne informacje, takie jak nazwy zmiennych, a w czasie wykonania virtual machine musi je ponownie zinterpretować. Stanowi to dla AI zadanie niezwykle trudne do zrozumienia lub przekształcenia. Na przykład konwersja z języka TypeScript na język Go jest dla AI możliwa, jednak przekształcenie bytecode V8 engine na bytecode JVM lub kod maszynowy jest w praktyce niemal niemożliwe.

## Prawdziwie nowoczesny język ery AI

Na podstawie powyższych rozważań możemy stwierdzić, że cechy języków nowoczesnych stanowią w istocie przestarzałe elementy nieodpowiednie dla ery AI. Jaki zatem język może stać się najbardziej odpowiednim językiem nowoczesnym ery AI? Wskazówki można odnaleźć w elementach, które dawne języki nowoczesne odrzucały. Nowoczesny język ery AI

1. Powinien posiadać jawną składnię oraz naturalny przepływ.
2. Powinien odchodzić od nadmiernie rozbudowanej struktury OOP i przyjmować płaską oraz prostą strukturę.
3. Zamiast zbędnego syntactic sugar czy niejawnych wzorców, powinien realizować różnorodne funkcje wyłącznie za pomocą ograniczonego zestawu podstawowych słów kluczowych.
4. Powinien posiadać prosty i przewidywalny system budowania, a nie złożony system budowania.

Językiem najlepiej spełniającym te kryteria jest Golang. Język Go został zaprojektowany w taki sposób, aby umożliwiać implementację większości praktycznych funkcjonalności już przy użyciu minimalnej liczby kluczowych słów oraz prostych kombinacji składniowych, a jednocześnie rygorystycznie eliminuje zbędną abstrakcję i niejawne zachowania. Jest to struktura korzystna nie tylko dla programistów, lecz także dla AI w procesie interpretacji i generowania kodu.

Takie cechy języka Go, jak dążenie do przewidywalnej i płaskiej struktury, jawnego przepływu oraz spójnej składni, sprawiają, że w przeciwieństwie do dotychczasowych języków nowoczesnych projektowanych z myślą o programistach ludzkich, język ten lepiej odpowiada środowisku programistycznemu, w którym aktywnie uczestniczy AI. Konserwatywna filozofia projektowa języka Go, niegdyś uważana za przestarzałą, okazuje się w erze AI wyborem najbardziej zaawansowanym.
