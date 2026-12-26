---
id: 208cfd8127284f07337b5f5002f3351d
author: hamori
title: 'Princípios de funcionamento das Goroutines em Go: pilha variável de 2KB e escalonador M:N GMP'
description: Explica desde a diferença entre Concurrency e Parallelism até a pilha inicial variável de 2KB das goroutines, User-Level context switching, GOMAXPROCS e o modelo de escalonamento de runtime GMP (Goroutine-Machine-Processor).
language: pt
date: 2025-08-22T13:28:15.766056383Z
path: /blog/posts/goroutine-basics-z3fbe209e
category: concurrency
---

# Goroutine

Quando se solicita aos Gophers que descrevam as vantagens da linguagem Go, frequentemente surgem textos relacionados à **Concurrency**. A base desse conteúdo reside na **goroutine**, que pode ser processada de maneira leve e simples. Elaborou-se este artigo de forma concisa a respeito desse tema.

### **Concurrency vs Parallelism**

Antes de compreender as goroutines, convém esclarecer primeiramente dois conceitos que são frequentemente confundidos.

- Concurrency: A Concurrency diz respeito ao tratamento de múltiplas tarefas simultaneamente em termos de estrutura. Não significa necessariamente que elas sejam executadas de fato ao mesmo tempo, mas sim trata-se de um conceito estrutural e lógico que divide diversas tarefas em pequenas unidades e as executa de modo alternado, fazendo com que, sob a perspectiva do utilizador, pareça que várias tarefas estão sendo processadas em simultâneo. A Concurrency é possível mesmo em um único núcleo (single core).
- Parallelism: O Parallelism consiste em "processar múltiplas tarefas simultaneamente em múltiplos núcleos". Trata-se, literalmente, de conduzir o trabalho em paralelo, executando diferentes tarefas ao mesmo tempo.

As goroutines permitem implementar a Concurrency com facilidade por meio do escalonador do Go runtime e, mediante a configuração de `GOMAXPROCS`, aproveitam naturalmente também o Parallelism.

O amplamente utilizado Multi thread de Java constitui um conceito representativo de Parallelism.

# Por que as Goroutines são vantajosas?

### Leveza (lightweight)

O custo de criação é extremamente baixo em comparação com outras linguagens. Surge aqui o questionamento sobre o motivo pelo qual Go consome tão poucos recursos: isso ocorre porque o local de criação é gerido internamente pelo Go runtime. Por tratar-se da supracitada thread lógica leve, ela é menor do que uma unidade de OS thread, requerendo uma pilha inicial de aproximadamente 2KB e variando dinamicamente mediante a adição de pilha conforme a implementação do utilizador.

Ao gerenciar por unidade de pilha, a criação e a remoção podem ser processadas de maneira extremamente rápida e econômica, possibilitando a execução de milhões de goroutines sem sobrecarga excessiva. Em virtude disso, graças ao escalonador de runtime, a Goroutine consegue minimizar a intervenção do kernel do sistema operativo (OS).

### Alto desempenho (performance)

Em primeiro lugar, conforme descrito anteriormente, a Goroutine apresenta baixa intervenção do kernel do OS; assim, ao realizar o context switching em nível de utilizador (User-Level), o custo é inferior ao de uma unidade de OS thread, permitindo alternar tarefas rapidamente.

Além disso, utiliza-se o modelo M:N para alocar e gerenciar as goroutines em OS threads. Ao criar um pool de OS threads, não há necessidade de um grande número de threads, sendo possível processar as tarefas com poucas threads. Por exemplo, ao entrar em um estado de espera, tal como em uma system call, o Go runtime executa outra goroutine na OS thread, de modo que esta não permanece ociosa e utiliza a CPU de maneira eficiente para proporcionar um processamento rápido.

Por conseguinte, a linguagem Go consegue atingir um desempenho superior em comparação com outras linguagens, especialmente em operações de I/O.

### Concisão (concise)

O fato de que, quando a Concurrency é necessária, uma função pode ser facilmente tratada com apenas a palavra-chave `go` constitui igualmente uma grande vantagem.

Outras abordagens exigem a utilização de locks complexos, tais como `Mutex` e `Semaphore`; ao empregar locks, torna-se inevitável considerar o estado de DeadLock, o que impõe etapas complexas desde a fase de concepção prévia ao desenvolvimento.

Seguindo a filosofia de "não se comunique compartilhando memória; compartilhe memória comunicando-se", a Goroutine recomenda a transmissão de dados por meio de `Channel`, e o `SELECT` oferece suporte à funcionalidade que, combinada com Channel, permite processar primeiramente o canal cujos dados estiverem prontos. Adicionalmente, ao utilizar `sync.WaitGroup`, pode-se aguardar de maneira simples até que todas as diversas goroutines sejam concluídas, facilitando o gerenciamento do fluxo de trabalho. Graças a essas ferramentas, previnem-se problemas de data race entre threads e viabiliza-se o tratamento da Concurrency de forma mais segura.

Ademais, mediante a utilização de `context`, é possível controlar, em User-Level, o ciclo de vida, o cancelamento, o timeout, o deadline e o escopo de requisição, garantindo assim certo grau de estabilidade.

# Trabalho em paralelo da Goroutine (GOMAXPROCS)

Embora se tenham exposto os pontos positivos da Concurrency das goroutines, pode surgir a dúvida quanto a se elas não oferecem suporte ao Parallelism. Afinal, diferentemente do passado, a quantidade de núcleos das CPUs atuais ultrapassa dois dígitos, e mesmo os computadores pessoais domésticos dispõem de um número considerável de núcleos.

Contudo, a Goroutine realiza igualmente processamento em paralelo; esse mecanismo é o `GOMAXPROCS`.

Quando `GOMAXPROCS` não é configurado, seu valor padrão varia conforme a versão.

1. Anterior a 1.5: valor padrão 1; caso seja necessário um valor superior a 1, é obrigatório configurá-lo de maneira análoga a `runtime.GOMAXPOCS(runtime.NumCPU())`
2. 1.5 ~ 1.24: alterado para o número de todos os núcleos lógicos disponíveis. A partir desse ponto, não é necessário que o desenvolvedor o configure, exceto em casos que exijam restrições específicas
3. 1.25: fazendo jus à sua reputação como linguagem amplamente utilizada em ambientes de contêineres, verifica-se o cGroup no Linux para consultar o `CPU limit` configurado no contêiner.

   Consequentemente, se o número de núcleos lógicos for 10 e o valor do limite de CPU for 5, `GOMAXPROCS` é definido como o menor número, isto é, 5.

A modificação na versão 1.25 possui uma relevância considerável, pois elevou o grau de aproveitamento da linguagem em ambientes de contêineres. Dessa forma, tornou-se possível reduzir a criação desnecessária de threads e o context switching, prevenindo o CPU throttling.

```go
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"time"
)

func exe(name int, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("Goroutine %d: 시작\n", name)
	time.Sleep(10 * time.Millisecond) // Atraso para simulação de trabalho
	fmt.Printf("Goroutine %d: 시작\n", name)
}

func main() {
	runtime.GOMAXPROCS(2) // Utiliza apenas 2 núcleos de CPU
	wg := sync.WaitGroup();
  goroutineCount := 10
	wg.Add(goroutineCount)

	for i := 0; i < goroutineCount; i++ {
		go exe(i, &wg)
	}

	fmt.Println("모든 goroutine이 끝날 때까지 대기합니다...")
	wg.Wait()
	fmt.Println("모든 작업이 완료되었습니다.")

}

```

# Escalonador da Goroutine (modelo M:N)

Aprofundando-se um pouco mais na seção anterior sobre a alocação e o gerenciamento em OS threads por meio do modelo M:N, encontra-se o modelo GMP das goroutines.

- G (Goroutine): a menor unidade de trabalho executada em Go
- M (Machine): OS thread (local real de execução do trabalho)
- P (Processor): processo lógico gerido pelo Go runtime

Adicionalmente, P possui uma Local Run Queue e desempenha o papel de escalonador que atribui a G alocada a M. De maneira sucinta,

o processo de funcionamento do GMP é o seguinte:

1. Quando uma G (Goroutine) é criada, realiza-se a sua alocação na Local Run Queue de P (Processor).
2. P (Processor) atribui a G (Goroutine) presente na Local Run Queue a M (Machine).
3. M (Machine) retorna os estados de G (Goroutine): block, complete e preempted.
4. Work-Stealing: caso a Local Run Queue de P fique vazia, outro P verifica a fila global (global queue). Se tampouco houver G (Goroutine) nesse local, ele subtrai tarefas de outro P (Processor) local, fazendo com que todas as M permaneçam em operação sem ociosidade.
5. Tratamento de system calls (Blocking): caso ocorra um Block durante a execução de G (Goroutine), M (Machine) entra em estado de espera; nesse momento, P (Processor) desvincula-se da M (Machine) bloqueada, associa-se a outra M (Machine) e executa a próxima G (Goroutine). Dessa maneira, não há desperdício de CPU mesmo durante o tempo de espera em operações de I/O.
6. Caso uma única G (Goroutine) ocupe a execução por tempo prolongado (preempted), concede-se oportunidade de execução a outra G (Goroutine).

Em Go, o GC (Garbage Collector) também é executado sobre Goroutines, permitindo liberar memória em paralelo enquanto interrompe ao mínimo a execução da aplicação (STW), o que resulta na utilização eficiente dos recursos do sistema.

Por fim, este recurso constitui um dos maiores pontos fortes de Go, e, como há muitos outros, espera-se que numerosos desenvolvedores apreciem a utilização da linguagem.

Obrigado.