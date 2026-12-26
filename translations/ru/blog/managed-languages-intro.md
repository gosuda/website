---
id: 191ebec04cf97317ba418a120521d30b
author: Lee Yunjin
title: Структура runtime в managed-языках и анализ AMD64 assembly бинарного файла Go
description: Сравнение моделей выполнения managed- и unmanaged-языков, а также анализ проверки stack и структуры вызовов функций runtime в бинарных файлах Go с помощью AMD64 assembly, извлечённого посредством go tool objdump.
language: ru
date: 2026-05-17T12:00:00Z
path: /blog/posts/managed-languages-intro-656b7470
category: lowlevel
---

## Что такое managed language?

В отличие от unmanaged-языков, которые в основном лишь выполняют логику, написанную программистом, без существенных отклонений, managed-язык выполняет GC, оптимизацию runtime, green threads, обработку concurrency и другие задачи непосредственно в runtime, освобождая пользователя от необходимости опасного низкоуровневого управления.
Преимущество таких языков заключается в возможности сосредоточиться исключительно на бизнес-логике в процессе разработки; однако ввиду того, что фактическое поведение программы может отличаться от интуитивного представления программиста, порой возникает необходимость в тонкой настройке runtime.
Прежде всего рассмотрим язык Go, который среди managed-языков наиболее последовательно придерживается минималистичной философии и генерирует наиболее прозрачный assembly.

### Структура бинарного файла языка Go

| .text              | .data         | .gopclntab, .typelink и др. |
| ------------------ | ------------- | --------------------------- |
| Машинный код для выполнения | Сохраняемые данные | Секции language runtime     |

Поскольку язык Go не транслирует введённый пользователем код в машинные инструкции в соотношении 1:1, логика секции .text тесно связана с секциями language runtime.
Кроме того, в assembly секции .text добавляются такие функции, как runtime.printnl(), которые пользователь не писал явно.
Посредством подобного автоматического внедрения кода язык Go помогает разработчику освободиться от ручного управления.

### Просмотр только функции main в Go

Сначала создадим простой исходный файл main.go и рассмотрим функцию main **на машине AMD64**.

```go
package main

func sayHello(msg string) {
    println(msg)
}

func main() {
    sayHello("Hello World")
}

```

Затем выполним сборку следующим образом.

```bash
go build main.go

```

Go поддерживает go tool для удобной низкоуровневой отладки.
Чтобы просмотреть в go tool только assembly функции main в пакете main, введём следующую команду.

```bash
go tool objdump -s "main\.main" ./main

```

### Assembly

```go
TEXT main.main(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:7             0x468f60                493b6610                CMPQ SP, 0x10(R14)
  main.go:7             0x468f64                762f                    JBE 0x468f95
  main.go:7             0x468f66                55                      PUSHQ BP
  main.go:7             0x468f67                4889e5                  MOVQ SP, BP
  main.go:7             0x468f6a                4883ec10                SUBQ $0x10, SP
  main.go:8             0x468f6e                90                      NOPL
  main.go:4             0x468f6f                e8cca3fcff              CALL runtime.printlock(SB)
  main.go:4             0x468f74                488d05da290100          LEAQ 0x129da(IP), AX
  main.go:4             0x468f7b                bb0b000000              MOVL $0xb, BX
  main.go:4             0x468f80                e83bacfcff              CALL runtime.printstring(SB)
  main.go:4             0x468f85                e8f6a5fcff              CALL runtime.printnl(SB)
  main.go:4             0x468f8a                e811a4fcff              CALL runtime.printunlock(SB)
  main.go:9             0x468f8f                4883c410                ADDQ $0x10, SP
  main.go:9             0x468f93                5d                      POPQ BP
  main.go:9             0x468f94                c3                      RET
  main.go:7             0x468f95                e8e6afffff              CALL runtime.morestack_noctxt.abi0(SB)
  main.go:7             0x468f9a                ebc4                    JMP main.main(SB)

```

- Чтобы проверить, достаточно ли пространства в текущем stack frame для goroutine, значение stack guard внутри регистра блока управления goroutine (R14) сравнивается с текущим stack pointer (SP) инструкцией CMPQ, после чего при нехватке места выполняется переход (JBE) по адресу 0x468f95, который служит Entrypoint для расширения stack.
- Чтобы сохранить предыдущий base pointer, выполняется его помещение в stack инструкцией PUSHQ BP.
- Текущий stack pointer (SP) копируется в регистр base pointer (BP) для фиксации опорной точки stack в начале функции.
- Затем выделяется 16 байт пространства в stack для локальных переменных (SUBQ $0x10, SP), а инструкция NOPL заполняет код пустой операцией для выравнивания CPU cache.
- Для синхронизации внутреннего стандартного вывода строк в Go runtime вызывается runtime.printlock(SB), устанавливающий lock.
- С помощью инструкции LEAQ начальный адрес строки, выделенной как константа ("Hello World"), сохраняется в регистре общего назначения AX, используемом в соответствии со спецификацией Go ABI в качестве первого параметра.
- Затем значение, представляющее длину строки, сохраняется во втором регистре параметров BX (MOVL $0xb, BX, то есть 11 в десятичной системе счисления).
- Вызывается runtime.printstring(SB), которая выполняет вывод в консоль на основе переданной информации в AX (адрес данных) и BX (длина).
- Для обработки перевода строки вызывается runtime.printnl(SB).
- Поскольку вывод завершён, lock снимается посредством runtime.printunlock(SB).
- Инструкция ADDQ $0x10, SP восстанавливает 16 байт памяти stack, выделенные ранее.
- Инструкция POPQ BP восстанавливает прежний base pointer.
- Инструкция RET возвращает управление в точку вызова функции.
- Если при первоначальной проверке stack места оказалось недостаточно, вызывается runtime.morestack_noctxt.abi0(SB) по адресу 0x468f95, чтобы динамически расширить stack runtime, как и подобает managed-языку.
- По завершении расширения stack выполняется возврат (JMP) к точке входа main.main(SB).
  Как видно, assembly бизнес-логики достаточно прозрачен и дополнен лишь тонким слоем управления runtime.

### Без оптимизации

Приведённая выше форма является результатом автоматической оптимизации Go compiler, выполнившего inlining двух раздельных функций. Однако в учебных целях в данном случае мы отключим inlining для sayHello.
Для этого выполним компиляцию исходного файла со следующим флагом.

```bash
go build -gcflags="-l" main.go

```

При выводе результата в shell обнаруживается дублирующийся assembly.

```bash
yjlee@elegant:~/compare-assembly/go$ go build -gcflags="-l" main.go

go tool objdump -s "main\.sayHello" ./main
TEXT main.sayHello(SB) /home/yjlee/compare-assembly/go/main.go
  main.go:3             0x468f60                493b6610               CMPQ SP, 0x10(R14)
  main.go:3             0x468f64                7636                   JBE 0x468f9c
  main.go:3             0x468f66                55                     PUSHQ BP
  main.go:3             0x468f67                4889e5                 MOVQ SP, BP
  main.go:3             0x468f6a                4883ec10               SUBQ $0x10, SP
  main.go:5             0x468f6e                4889442420             MOVQ AX, 0x20(SP)
  main.go:5             0x468f73                48895c2428             MOVQ BX, 0x28(SP)
  main.go:4             0x468f78                e8c3a3fcff             CALL runtime.printlock(SB)
  main.go:4             0x468f7d                488b442420             MOVQ 0x20(SP), AX
  main.go:4             0x468f82                488b5c2428             MOVQ 0x28(SP), BX
  main.go:4             0x468f87                e834acfcff             CALL runtime.printstring(SB)
  main.go:4             0x468f8c                e8efa5fcff             CALL runtime.printnl(SB)
  main.go:4             0x468f91                e80aa4fcff             CALL runtime.printunlock(SB)
  main.go:5             0x468f96                4883c410               ADDQ $0x10, SP
  main.go:5             0x468f9a                5d                     POPQ BP
  main.go:5             0x468f9b                c3                     RET
  main.go:3             0x468f9c                4889442408             MOVQ AX, 0x8(SP)
  main.go:3             0x468fa1                48895c2410             MOVQ BX, 0x10(SP)
  main.go:3             0x468fa6                e8d5afffff             CALL runtime.morestack_noctxt.abi0(SB)
  main.go:3             0x468fab                488b442408             MOVQ 0x8(SP), AX
  main.go:3             0x468fb0                488b5c2410             MOVQ 0x10(SP), BX
  main.go:3             0x468fb5                eba9                   JMP main.sayHello(SB)

```

При отключении inlining для сохранения параметров (AX, BX) в соответствии со спецификацией вызова функций вставляются операции MOVQ, повторно загружающие значения по смещениям от stack pointer, таким как 0x20(SP).
Таким образом, подтверждается, что оптимизация компилятора направлена именно на устранение этих избыточных операций перемещения памяти и накладных расходов на вызовы.

### В следующий раз

В следующий раз мы рассмотрим операторы if и switch в языке Go. В дальнейшем, при наличии времени, планируется также проанализировать секции Go runtime.