---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Redução da Latência de Resposta no Upload de Arquivos HTTP em Go: Implementação de uma Fila de Workers Assíncrona Baseada em Channels'
description: Arquitetura que reduz a latência de resposta do endpoint no handler de upload de arquivos net/http ao separar o recebimento do arquivo temporário e a transferência para o container Incus por meio de um buffered channel e de um worker pool de goroutines.
language: pt
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Visão Geral

Ao iniciar o aprendizado de Go, é frequente fazê-lo mediante a implementação de um servidor backend. Considere-se, como exemplo, a construção de uma rotina em uma RestAPI que recebe um stream de arquivo e realiza o upload para o servidor.
Como o servidor net/http da linguagem Go processa múltiplas requisições de forma concorrente por padrão, os uploads simultâneos, por si sós, não constituem um problema.
Contudo, caso todas as operações subsequentes ao recebimento do stream sejam processadas de maneira síncrona, a resposta do endpoint sofrerá latência.
Examinemos, portanto, uma técnica destinada a prevenir essa situação.

# Causa

O próprio recebimento do stream costuma demandar um tempo considerável e, no caso de arquivos volumosos, uma única requisição pode permanecer em processamento durante vários minutos.
Em tais circunstâncias, é fundamental executar as operações posteriores ao recebimento com a maior celeridade possível.
O cenário apresentado neste exemplo consiste em receber o stream, armazená-lo como um arquivo temporário e efetuar o push para o container.
Nessa etapa, caso o push do arquivo temporário para o container seja delegado a um worker pool, torna-se possível reduzir a latência de resposta.

```go
package file_upload

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const uploadTempDir = "/tmp/incus_uploads" // Diretório temporário do host

// UploadTask armazena os dados para o push assíncrono de arquivos.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler processa uploads de arquivos. Salva em um arquivo temporário e, em seguida, enfileira para o push do Incus.
func UploadHandler(wr http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(wr, "POST method required.", http.StatusMethodNotAllowed)
		return
	}
	originalFilePath := req.Header.Get("X-File-Path")
    originalFilename := filepath.Base(req.Header.Get("X-Host-Path"))
	containerName := req.Header.Get("X-Container-Name")
	if originalFilePath == "" || containerName == "" {
		http.Error(wr, "Missing X-File-Path or X-Container-Name header.", http.StatusBadRequest)
		return
	}

	cleanContainerDestPath := filepath.Clean(originalFilePath)
	if !filepath.IsAbs(cleanContainerDestPath) {
		http.Error(wr, "File path must be absolute.", http.StatusBadRequest)
		return
	}

	// Cria um caminho de arquivo temporário exclusivo no host
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Cria o arquivo temporário e copia o corpo da requisição para ele (síncrono)
	outFile, err := os.Create(hostTempFilePath)
	if err != nil {
		log.Printf("ERROR: Failed to create temporary file: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}
	defer outFile.Close()

	bytesWritten, err := io.Copy(outFile, req.Body)
	if err != nil {
		outFile.Close()
		os.Remove(hostTempFilePath)
		log.Printf("ERROR: Failed to copy request body to temp file: %v", err)
		http.Error(wr, "File transfer failed.", http.StatusInternalServerError)
		return
	}
	log.Printf("Upload Info: Received %d bytes, saved to %s.", bytesWritten, hostTempFilePath)

	// Enfileira a tarefa para o push assíncrono do Incus
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //ESTA PARTE
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Envia resposta imediata 202 Accepted
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

Observando o trecho assinalado como ESTA PARTE, é possível notar que a tarefa é inserida na fila.

Analisemos agora o funcionamento da fila de tarefas.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue inicializa a fila de tarefas em memória.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask adiciona uma UploadTask à fila.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask recupera uma UploadTask da fila, bloqueando caso esteja vazia.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength retorna o tamanho atual da fila.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

A fila de tarefas fornecida como exemplo possui uma implementação simples. Ela apresenta uma estrutura elementar que extrai do channel as tarefas previamente inseridas na fila.

A seguir, apresenta-se o método worker responsável por efetuar o push para o container após o upload do arquivo.
O método atual utiliza um loop infinito para assegurar elevada responsividade e simplicidade de implementação; todavia, é admissível incorporar algoritmos adicionais conforme a finalidade pretendida.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Adia a limpeza do arquivo temporário
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Processa a tarefa com novas tentativas para erros transitórios do Incus
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //tarefa de upload separada
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Exemplo de erro permanente
				isTransient = false
			}

			if isTransient && i < MaxRetries {
				log.Printf("WARNING: Worker: Task failed for %s (attempt %d/%d): %v. Retrying.",
					task.ContainerName, i+1, MaxRetries, err)
				time.Sleep(RetryDelay)
			} else {
				log.Printf("ERROR: Worker: Task permanently failed for %s after %d attempts: %v.",
					task.ContainerName, i+1, err)
				break
			}
		}
	}
}
```

Primeiramente, esta função executa um loop contínuo tentando obter uma task da fila. Em seguida, dentro do limite de novas tentativas, executa a etapa de upload do arquivo temporário para o container, e não do stream para o arquivo temporário.

# Vantagens

A vantagem dessa abordagem de processamento reside no fato de que, **desde que o upload do stream ocorra normalmente**, é possível reduzir a latência das operações subsequentes e prevenir o esgotamento de recursos decorrente de operações simultâneas em containers. Conforme se observa no código atual, o número de operações de container que podem ser executadas simultaneamente é limitado pela capacidade do channel. Desse modo, examinou-se um exemplo prático de utilização do processamento paralelo em Go. Para consultar mais exemplos, acesse os links abaixo.
[Módulo contendo o exemplo](https://github.com/gg582/linux_virt_unit)
[Projeto que utiliza o exemplo](https://github.com/gg582/incuspeed)
Visto que o projeto em si contém numerosos componentes acessórios, para o estudo específico do worker basta observar brevemente, em main.go, como a função init do worker é invocada. Note-se que o módulo também inclui outras modalidades de worker para referência.