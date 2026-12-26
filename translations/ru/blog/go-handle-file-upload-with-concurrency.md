---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Сокращение задержки ответа при загрузке файлов в Go HTTP: реализация асинхронной очереди на основе channel'
description: Архитектура, снижающая задержку ответа endpoint в обработчике загрузки файлов net/http за счёт разделения приёма временных файлов и их передачи в контейнер Incus с помощью buffered channel и worker pool из goroutine.
language: ru
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Обзор

При первоначальном изучении языка Go разработчики нередко осваивают его в процессе реализации backend-серверов. В качестве примера рассмотрим ситуацию, в которой в рамках RestAPI или аналогичного интерфейса создаётся пример приёма file stream и его загрузки на сервер.
Поскольку сервер net/http языка Go по умолчанию обрабатывает множество запросов одновременно, сама по себе параллельная загрузка файлов не вызывает затруднений.
Однако если все операции, следующие за приёмом stream, выполняются синхронно, ответ endpoint будет задерживаться.
Рассмотрим метод, позволяющий предотвратить подобную ситуацию.

# Причина

Приём stream сам по себе, как правило, занимает продолжительное время, и в случае крупных файлов обработка одного запроса может длиться несколько минут.
В подобных обстоятельствах крайне важно максимально ускорить выполнение операций, следующих после приёма данных.
В данном примере рассматривается сценарий, при котором после приёма stream данные сохраняются во временный файл, а затем отправляются в контейнер.
Если этап передачи временного файла в контейнер переложить на worker pool, можно сократить задержку ответа.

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

const uploadTempDir = "/tmp/incus_uploads" // Временный каталог на host

// UploadTask содержит данные для асинхронной отправки файла.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler обрабатывает загрузку файлов. Сохраняет во временный файл, затем ставит в очередь для отправки в Incus.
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

	// Создание уникального пути к временному файлу на host
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Создание временного файла и копирование тела запроса (синхронно)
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

	// Постановка задачи в очередь для асинхронной отправки в Incus
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //ЭТА ЧАСТЬ
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Немедленная отправка ответа 202 Accepted
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

Из фрагмента, отмеченного здесь комментарием THIS PART, становится очевидно, что задача помещается в очередь.

Теперь рассмотрим, каким образом функционирует очередь задач.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue инициализирует очередь задач в оперативной памяти.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask добавляет UploadTask в очередь.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask извлекает UploadTask из очереди, блокируя выполнение, если очередь пуста.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength возвращает текущий размер очереди.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

Представленная в примере очередь задач имеет упрощённую реализацию. Данная очередь задач обладает простой структурой, в которой помещённые в очередь задачи извлекаются из channel.

Ниже приведён метод worker, предназначенный для отправки файла в контейнер после его загрузки.
В текущей реализации ради высокой отзывчивости и простоты используется бесконечный цикл, однако в зависимости от назначения допускается добавление дополнительного алгоритма.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Отложенная очистка временного файла
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Обработка задачи с повторными попытками при временных ошибках Incus
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //отдельная задача загрузки
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Пример постоянной ошибки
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

Сначала данная функция в непрерывном цикле пытается извлечь задачу из очереди. Затем в пределах допустимого числа повторных попыток выполняется не этап передачи данных из stream во временный файл, а этап загрузки из временного файла в контейнер.

# Преимущества

Преимущество такого подхода заключается в том, что **при условии успешного выполнения самой загрузки stream** можно сократить задержку для последующих операций обработки и предотвратить исчерпание ресурсов вследствие одновременного выполнения множества операций с контейнерами. Как видно из приведённого кода, количество одновременно выполняемых операций с контейнерами ограничено ёмкостью channel. Таким образом, мы рассмотрели практический пример применения параллельной обработки в Go. Для ознакомления с дополнительными примерами, пожалуйста, перейдите по ссылкам ниже.
[Модуль с примером](https://github.com/gg582/linux_virt_unit)
[Проект, использующий пример](https://github.com/gg582/incuspeed)
Поскольку сам проект содержит множество вспомогательных компонентов, для изучения собственно worker достаточно кратко ознакомиться с тем, как функция init для worker вызывается в файле main.go. Пожалуйста, обратите внимание, что модуль также включает и другие разновидности worker.
