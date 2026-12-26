---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Reduzierung der Antwortlatenz beim Go HTTP-Datei-Upload: Implementierung einer Channel-basierten asynchronen Worker Queue'
description: Architektur zur Reduzierung der Endpoint-Antwortlatenz in einem net/http-Datei-Upload-Handler durch Entkopplung des Empfangs temporärer Dateien und des Transfers in Incus Container mittels eines gepufferten Channel und eines Goroutine Worker Pool.
language: de
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Überblick

Wenn man Go erstmals erlernt, geschieht dies häufig im Rahmen der Implementierung eines Backend-Servers. Betrachten wir als Beispiel den Fall, in dem ein File Stream über eine RestAPI oder Ähnliches empfangen und auf den Server hochgeladen wird.
Da der net/http-Server der Sprache Go standardmäßig mehrere Requests gleichzeitig verarbeitet, stellt das parallele Hochladen selbst kein Problem dar.
Werden jedoch sämtliche auf den Stream-Empfang folgenden Vorgänge synchron verarbeitet, verzögert sich die Antwort des Endpoints.
Im Folgenden soll ein Verfahren zur Vermeidung einer solchen Situation untersucht werden.

# Ursache

Bereits der Empfang eines Streams nimmt in der Regel viel Zeit in Anspruch, und bei großen Dateien kann die Verarbeitung eines einzelnen Requests mehrere Minuten dauern.
In solchen Fällen ist es entscheidend, die nach dem Empfang auszuführenden Vorgänge so zügig wie möglich abzuwickeln.
Dieses Beispielszenario beschreibt den Empfang eines Streams, dessen Speicherung als temporäre Datei sowie den anschließenden Push in einen Container.
Wird dabei der Schritt des Pushs der temporären Datei in den Container durch einen Worker Pool übernommen, lässt sich die Antwortlatenz verkürzen.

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

const uploadTempDir = "/tmp/incus_uploads" // Temporäres Verzeichnis auf dem Host

// UploadTask enthält die Daten für den asynchronen Datei-Push.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler verarbeitet Datei-Uploads. Speichert in einer temporären Datei und reiht anschließend für den Incus-Push in die Queue ein.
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

	// Eindeutigen temporären Dateipfad auf dem Host erstellen
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Temporäre Datei erstellen und Request Body in diese kopieren (synchron)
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

	// Task für den asynchronen Incus-Push in die Queue einreihen
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //DIESER TEIL
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Unmittelbare 202 Accepted-Antwort senden
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

An der hier mit DIESER TEIL markierten Stelle werden Sie bemerkt haben, dass die Aufgabe in eine Queue eingefügt wird.

Betrachten wir nun die Funktionsweise der Work Queue.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue initialisiert die In-Memory Task Queue.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask fügt der Queue eine UploadTask hinzu.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask entnimmt eine UploadTask aus der Queue und blockiert, falls diese leer ist.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength gibt die aktuelle Größe der Queue zurück.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

Die als Beispiel bereitgestellte Work Queue ist einfach implementiert. Sie weist eine schlichte Struktur auf, bei der die in der Queue befindlichen Aufgaben aus einem Channel entnommen werden.

Nachfolgend findet sich die Worker-Methode zum Push in den Container nach dem Datei-Upload.
Die vorliegende Methode verwendet zugunsten einer hohen Reaktionsfähigkeit und einer einfachen Implementierung eine Endlosschleife; je nach Einsatzzweck können jedoch problemlos zusätzliche Algorithmen integriert werden.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Bereinigung der temporären Datei zurückstellen
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Task mit Wiederholungsversuchen für vorübergehende Incus-Fehler verarbeiten
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //separate Upload-Aufgabe
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Beispiel für einen dauerhaften Fehler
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

Zunächst versucht diese Funktion in einer fortlaufenden Schleife, Tasks aus der Queue abzurufen. Anschließend wird innerhalb des festgelegten Wiederholungsbereichs nicht der Schritt Stream-zu-temporärer-Datei, sondern der Upload-Schritt von der temporären Datei in den Container ausgeführt.

# Vorteile

Der Vorteil dieser Verarbeitungsweise liegt darin, dass **sofern der Stream-Upload ordnungsgemäß abgeschlossen wird**, die Latenz der nachgelagerten Verarbeitungsschritte reduziert und eine Ressourcenerschöpfung durch gleichzeitige Container-Operationen verhindert werden kann. Wie im vorliegenden Code ersichtlich ist, wird die Anzahl der gleichzeitig ausführbaren Container-Operationen durch die Kapazität des Channels begrenzt. Damit wurde ein Beispiel betrachtet, in dem die Nebenläufigkeit von Go praxisnah eingesetzt werden kann. Wenn Sie weitere Beispiele einsehen möchten, besuchen Sie bitte die untenstehenden Links.
[Modul einschließlich des Beispiels](https://github.com/gg582/linux_virt_unit)
[Projekt unter Verwendung des Beispiels](https://github.com/gg582/incuspeed)
Da das Projekt selbst zahlreiche ergänzende Komponenten umfasst, genügt es für das Verständnis des Workers selbst, kurz zu betrachten, wie in main.go die init-Funktion des Workers aufgerufen wird. Bitte beachten Sie, dass das Modul auch weitere Formen von Workern enthält.
