---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Réduction de la latence de réponse pour l''upload de fichiers HTTP en Go : implémentation d''une worker queue asynchrone basée sur les channels'
description: Architecture visant à réduire la latence de réponse d'un endpoint en séparant la réception de fichiers temporaires et le transfert vers un container Incus au moyen d'un buffered channel et d'un goroutine worker pool dans un handler d'upload de fichiers net/http.
language: fr
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Vue d'ensemble

Lors de l'apprentissage initial de Go, il est fréquent d'aborder le langage par l'implémentation d'un backend server. Considérons à titre d'exemple la conception d'un programme qui reçoit un file stream depuis une RestAPI ou une interface analogue afin de le téléverser sur le serveur.
Le serveur net/http du langage Go traitant par défaut plusieurs requêtes de manière concurrente, l'upload simultané en lui-même ne pose aucune difficulté.
Toutefois, si l'ensemble des opérations consécutives à la réception du stream sont exécutées de façon synchrone, la réponse de l'endpoint subit une latence.
Examinons les techniques permettant de prévenir une telle situation.

# Cause

La réception d'un stream exige généralement un temps considérable et, dans le cas de fichiers volumineux, le traitement d'une seule requête peut s'étendre sur plusieurs minutes.
Dans de telles circonstances, il importe d'exécuter les opérations postérieures à la réception avec la plus grande célérité possible.
Le scénario illustré dans cet exemple consiste à recevoir un stream, à l'enregistrer en tant que fichier temporaire, puis à effectuer un push vers un container.
À ce stade, confier le push du fichier temporaire vers le container à un worker pool permet de réduire la latence de réponse.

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

const uploadTempDir = "/tmp/incus_uploads" // Répertoire temporaire de l'hôte

// UploadTask contient les données nécessaires au push asynchrone de fichiers.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler traite les uploads de fichiers. Enregistre dans un fichier temporaire, puis met en queue pour le push Incus.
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

	// Créer un chemin de fichier temporaire unique sur l'hôte
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Créer le fichier temporaire et y copier le corps de la requête (synchrone)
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

	// Mettre la task en queue pour le push asynchrone vers Incus
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //CETTE PARTIE
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Envoyer immédiatement une réponse 202 Accepted
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

En observant la section annotée CETTE PARTIE ci-dessus, vous aurez remarqué que la task est insérée dans une queue.

Examinons à présent le fonctionnement de la work queue.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue initialise la task queue en mémoire.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask ajoute une UploadTask à la queue.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask récupère une UploadTask depuis la queue, en bloquant si elle est vide.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength renvoie la taille actuelle de la queue.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

La work queue présentée à titre d'exemple fait l'objet d'une implémentation élémentaire. Elle repose sur une structure simple consistant à extraire du channel les tasks placées dans la queue.

Ci-dessous figure la méthode worker destinée à effectuer le push vers le container après l'upload du fichier.
La méthode actuelle emploie une boucle infinie afin d'assurer une réactivité élevée et une mise en œuvre aisée, mais il est loisible d'y adjoindre un algorithme supplémentaire selon l'usage envisagé.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Différer le nettoyage du fichier temporaire
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Traiter la task avec des retries pour les erreurs Incus transitoires
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //upload task distincte
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Exemple d'erreur permanente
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

En premier lieu, cette fonction exécute une boucle continue afin de tenter de récupérer une task depuis la queue. Ensuite, dans la limite du nombre de retries défini, elle tente d'exécuter l'étape d'upload du fichier temporaire vers le container, et non celle du stream vers le fichier temporaire.

# Avantages

L'avantage d'un tel mode de traitement réside dans le fait que, **pourvu que l'upload du stream s'effectue normalement**, il est possible de réduire la latence des opérations ultérieures et de prévenir l'épuisement des ressources engendré par des opérations simultanées sur les containers. Comme le démontre le code actuel, le nombre d'opérations sur les containers pouvant être exécutées simultanément est limité par la capacité des channels. Nous avons ainsi examiné un exemple pratique illustrant l'exploitation du traitement concurrent en Go. Pour consulter davantage d'exemples, veuillez visiter les liens ci-dessous.
[Module comprenant les exemples](https://github.com/gg582/linux_virt_unit)
[Projet exploitant les exemples](https://github.com/gg582/incuspeed)
Le projet lui-même comportant de nombreux composants annexes, l'étude du worker proprement dit peut se limiter à un examen succinct de la manière dont la fonction worker init est invoquée dans main.go. Veuillez noter que le module comprend également d'autres formes de workers.