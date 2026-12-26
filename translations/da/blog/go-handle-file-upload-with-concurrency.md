---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Reduktion af svarforsinkelse ved Go HTTP-filupload: Implementering af en kanalbaseret asynkron worker-kø'
description: En arkitektur, der reducerer endpoint-svarforsinkelse ved at adskille modtagelse af midlertidige filer og Incus-containeroverførselsopgaver i en net/http-filupload-handler ved hjælp af en bufferkanal og en goroutine-worker-pool.
language: da
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Oversigt

Når man først lærer Go, sker det ofte gennem implementering af en backend-server. Lad os tage et eksempel, hvor man udarbejder en løsning, der modtager en filstrøm i et RestAPI eller lignende og uploader den til en server.
Go-sprogets net/http-server behandler som standard flere forespørgsler samtidigt, så samtidige uploads i sig selv udgør intet problem.
Hvis alle handlinger efter modtagelsen af strømmen derimod behandles synkront, vil svaret fra endpointet blive forsinket.
Lad os undersøge teknikker til at forhindre en sådan situation.

# Årsag

Selve modtagelsen af en strøm tager generelt lang tid, og for store filers vedkommende kan en enkelt forespørgsel tage flere minutter at behandle.
I sådanne tilfælde er det afgørende at afvikle de efterfølgende handlinger så hurtigt som muligt.
Dette eksempelscenarie omfatter modtagelse af en strøm, lagring som en midlertidig fil og efterfølgende push til en container.
Hvis delen, hvor den midlertidige fil pushes til containeren, behandles ved hjælp af en worker-pool, kan svarforsinkelsen reduceres.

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

const uploadTempDir = "/tmp/incus_uploads" // Midlertidig mappe på hosten

// UploadTask indeholder data til asynkron fil-push.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler behandler filuploads. Gemmer i en midlertidig fil og sætter den derefter i kø til Incus-push.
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

	// Opret en unik midlertidig filsti på hosten
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Opret og kopiér request body til midlertidig fil (synkront)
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

	// Sæt opgaven i kø til asynkron Incus-push
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //DENNE DEL
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Send øjeblikkeligt et 202 Accepted-svar
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

Ved at betragte delen markeret med DENNE DEL herover har man formentlig bemærket, at opgaven indsættes i en kø.

Lad os nu undersøge, hvordan opgavekøen fungerer.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue initialiserer den hukommelsesbaserede opgavekø.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask tilføjer en UploadTask til køen.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask henter en UploadTask fra køen og blokerer, hvis den er tom.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength returnerer den aktuelle køstørrelse.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

Den opgavekø, der er angivet som eksempel, er implementeret på en enkel måde. Denne opgavekø har en simpel struktur, hvor opgaverne, der er placeret i køen, udtages fra kanalen.

Nedenfor vises en worker-metode til at pushe filen til containeren efter upload.
Den nuværende metode er en uendelig løkke af hensyn til god responsivitet og enkel implementering, men man kan frit tilføje yderligere algoritmer efter behov.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Udskyd oprydningen af den midlertidige fil
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Behandl opgaven med genforsøg ved midlertidige Incus-fejl
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //separat uploadopgave
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Eksempel på permanent fejl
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

Først kører denne funktion kontinuerligt i en løkke og forsøger at hente en opgave fra køen. Derefter forsøger den inden for det fastsatte antal genforsøg at udføre uploadtrinnet fra den midlertidige fil til containeren frem for fra strømmen til den midlertidige fil.

# Fordele

Fordelen ved denne behandlingsmetode er, at **såfremt selve uploadet af strømmen forløber normalt**, kan forsinkelsen for de efterfølgende opgaver reduceres, og ressourceudtømning som følge af samtidige containeroperationer kan forebygges. Som det fremgår af den nuværende kode, begrænses antallet af containeroperationer, der kan udføres samtidigt, af antallet af kanaler. Vi har således gennemgået et praktisk eksempel på anvendelsen af parallel behandling i Go. Hvis man ønsker at se flere eksempler, bedes man besøge nedenstående links.
[Modul indeholdende eksemplet](https://github.com/gg582/linux_virt_unit)
[Projekt, der anvender eksemplet](https://github.com/gg582/incuspeed)
Da selve projektet indeholder mange supplerende komponenter, kan man med henblik på at lære selve worker-mekanismen nøjes med kort at se på, hvordan worker init-funktionen kaldes i main.go. Bemærk venligst, at modulet også indeholder andre former for workers.
