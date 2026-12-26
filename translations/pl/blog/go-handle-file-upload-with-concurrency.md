---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Skrócenie opóźnienia odpowiedzi przesyłania plików HTTP w Go: implementacja asynchronicznej kolejki workerów opartej na kanałach'
description: Architektura oddzielająca odbiór pliku tymczasowego od przesyłania do kontenera Incus w handlerze przesyłania plików net/http za pomocą buforowanego kanału oraz puli workerów opartej na goroutines w celu redukcji opóźnienia odpowiedzi endpointu.
language: pl
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Przegląd

Podczas początkowej nauki języka Go często realizuje się ją poprzez implementację serwera backend. Rozważmy jako przykład przypadek, w którym tworzony jest przykład odbierający stream pliku, na przykład w ramach RestAPI, i przesyłający go na serwer.
Serwer net/http w języku Go domyślnie obsługuje wiele żądań równocześnie, w związku z czym samo współbieżne przesyłanie plików nie stanowi problemu.
Jednakże, jeżeli wszystkie operacje następujące po odebraniu streamu są przetwarzane synchronicznie, odpowiedź endpointu ulega opóźnieniu.
Przyjrzyjmy się technice pozwalającej zapobiec takiej sytuacji.

# Przyczyna

Już samo odbieranie streamu zajmuje zazwyczaj dużo czasu, a w przypadku dużych plików pojedyncze żądanie może być przetwarzane przez kilka minut.
W takiej sytuacji kluczowe znaczenie ma jak najszybsze przetworzenie operacji następujących po zakończeniu odbioru.
Niniejszy przykładowy scenariusz zakłada odebranie streamu, zapisanie go jako pliku tymczasowego, a następnie wysłanie (push) do kontenera.
Wówczas, jeśli etap wysyłania pliku tymczasowego do kontenera zostanie obsłużony przez pulę workerów (worker pool), możliwe jest skrócenie opóźnienia odpowiedzi.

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

const uploadTempDir = "/tmp/incus_uploads" // Katalog tymczasowy hosta

// UploadTask przechowuje dane do asynchronicznego wysyłania pliku.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler obsługuje przesyłanie plików. Zapisuje do pliku tymczasowego, a następnie kolejkuje do wysłania do Incus.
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

	// Utworzenie unikalnej ścieżki pliku tymczasowego na hoście
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Utworzenie i skopiowanie treści żądania do pliku tymczasowego (synchronicznie)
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

	// Umieszczenie zadania w kolejce do asynchronicznego wysłania do Incus
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //TA CZĘŚĆ
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Wysłanie natychmiastowej odpowiedzi 202 Accepted
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

Spoglądając na fragment oznaczony powyżej jako THIS PART, można zauważyć, że zadanie jest wstawiane do kolejki (queue).

Przejdźmy teraz do analizy sposobu działania kolejki zadań.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue inicjalizuje kolejkę zadań w pamięci.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask dodaje obiekt UploadTask do kolejki.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask pobiera obiekt UploadTask z kolejki, blokując działanie, gdy jest ona pusta.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength zwraca bieżący rozmiar kolejki.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

Przedstawiona jako przykład kolejka zadań została zaimplementowana w prosty sposób. Posiada ona nieskomplikowaną strukturę, polegającą na pobieraniu z kanału (channel) zadań umieszczonych w kolejce.

Poniżej zaprezentowano metodę workera służącą do wysyłania (push) pliku do kontenera po jego przesłaniu.
Obecna metoda wykorzystuje pętlę nieskończoną w celu zapewnienia wysokiej responsywności oraz prostoty implementacji, niemniej w zależności od przeznaczenia można ją rozbudować o dodatkowe algorytmy.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Odroczenie usunięcia pliku tymczasowego
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Przetwarzanie zadania z ponownymi próbami w przypadku przejściowych błędów Incus
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //oddzielne zadanie przesyłania
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Przykładowy błąd trwały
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

W pierwszej kolejności funkcja ta w sposób ciągły wykonuje pętlę, podejmując próby pobrania zadania (task) z kolejki. Następnie, w ramach określonego limitu ponownych prób, realizuje etap przesyłania z pliku tymczasowego do kontenera, nie zaś ze streamu do pliku tymczasowego.

# Korzyści

Zaletą takiego podejścia jest możliwość ograniczenia opóźnienia operacji wykonywanych po zakończeniu przesyłania, **pod warunkiem że samo przesyłanie streamu przebiegnie prawidłowo**, a także zapobieganie wyczerpaniu zasobów spowodowanemu równoczesnym wykonywaniem wielu operacji na kontenerach. Jak wynika z zaprezentowanego kodu, liczba jednocześnie realizowanych operacji na kontenerach jest ograniczona pojemnością kanałów (channel). W ten sposób przedstawiono przykład praktycznego wykorzystania przetwarzania równoległego w języku Go. W celu zapoznania się z większą liczbą przykładów prosimy odwiedzić poniższe odnośniki.
[Moduł zawierający przykłady](https://github.com/gg582/linux_virt_unit)
[Projekt wykorzystujący przykłady](https://github.com/gg582/incuspeed)
Sam projekt zawiera liczne elementy poboczne, dlatego w celu zapoznania się z działaniem samego workera wystarczy pobieżnie sprawdzić, w jaki sposób w pliku main.go wywoływana jest funkcja init workera. Prosimy również zwrócić uwagę, że moduł zawiera także inne rodzaje workerów.