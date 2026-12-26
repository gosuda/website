---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Reducción de la latencia de respuesta en cargas de archivos HTTP en Go: implementación de una queue de workers asíncrona basada en channels'
description: Una arquitectura para reducir la latencia de respuesta de los endpoints en un handler de carga de archivos net/http mediante la separación de la recepción de archivos temporales y la transferencia a contenedores Incus a través de un buffered channel y un goroutine worker pool.
language: es
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# Introducción

Al comenzar a estudiar Go, es frecuente aprender implementando un servidor backend. Consideremos, como ejemplo, el desarrollo de un ejercicio en el que se recibe un file stream a través de una RestAPI u otra interfaz similar para cargarlo en el servidor.
Dado que el servidor net/http de Go procesa por defecto múltiples solicitudes de manera concurrente, las cargas simultáneas no representan en sí mismas un problema.
Sin embargo, si todas las operaciones posteriores a la recepción del stream se ejecutan de forma síncrona, la respuesta del endpoint se verá retrasada.
Examinemos una técnica para prevenir dicha situación.

# Causa

La recepción de un stream suele requerir una cantidad considerable de tiempo y, en el caso de archivos de gran tamaño, una única solicitud puede tardar varios minutos en procesarse.
En tales circunstancias, resulta fundamental agilizar en la mayor medida posible las operaciones posteriores a la recepción.
El escenario de este ejemplo consiste en recibir el stream, almacenarlo como un archivo temporal y realizar un push hacia el contenedor.
Si la fase en la que se realiza el push del archivo temporal hacia el contenedor se procesa mediante un worker pool, es posible reducir la latencia de respuesta.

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

const uploadTempDir = "/tmp/incus_uploads" // Directorio temporal del host

// UploadTask almacena los datos para el push asíncrono de archivos.
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler procesa las cargas de archivos. Guarda en un archivo temporal y luego encola para el push a Incus.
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

	// Crear una ruta única para el archivo temporal en el host
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// Crear y copiar el cuerpo de la solicitud al archivo temporal (síncrono)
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

	// Encolar la tarea para el push asíncrono a Incus
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //ESTA PARTE
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// Enviar respuesta inmediata 202 Accepted
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

Si se observa la sección marcada como ESTA PARTE, se advertirá que la tarea se inserta en la queue.

Examinemos ahora cómo opera la task queue.

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue inicializa la queue de tareas en memoria.
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask agrega una UploadTask a la queue.
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask recupera una UploadTask de la queue, bloqueando si está vacía.
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength devuelve el tamaño actual de la queue.
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

La task queue proporcionada a modo de ejemplo presenta una implementación sencilla. Esta task queue posee una estructura elemental que extrae de un channel las tareas previamente encoladas.

A continuación se presenta el método del worker encargado de realizar el push al contenedor tras la carga del archivo.
El método actual emplea un bucle infinito a fin de ofrecer una buena capacidad de respuesta y facilidad de implementación, aunque resulta admisible incorporar algoritmos adicionales según el caso de uso.

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// Diferir la limpieza del archivo temporal
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// Procesar la tarea con reintentos para errores transitorios de Incus
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //tarea de carga separada
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // Ejemplo de error permanente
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

En primer lugar, esta función itera continuamente en un bucle intentando obtener una tarea desde la queue. Posteriormente, dentro del límite de reintentos, ejecuta la etapa de carga desde el archivo temporal hacia el contenedor, y no desde el stream hacia el archivo temporal.

# Ventajas

La ventaja de este enfoque de procesamiento radica en que, **siempre que la carga del stream sea correcta,** es posible reducir la latencia de las operaciones posteriores y prevenir el agotamiento de recursos derivado de tareas concurrentes sobre los contenedores. Como se observa en el código actual, las operaciones de contenedor que pueden ejecutarse de manera simultánea se encuentran limitadas por la capacidad del channel. De este modo, hemos analizado un ejemplo práctico de aplicación del procesamiento paralelo en Go. Si desea consultar más ejemplos, visite los enlaces que figuran a continuación.
[Módulo que incluye los ejemplos](https://github.com/gg582/linux_virt_unit)
[Proyecto que utiliza los ejemplos](https://github.com/gg582/incuspeed)
El proyecto en sí contiene numerosos componentes auxiliares, por lo que para estudiar el worker propiamente dicho basta con observar brevemente en main.go cómo se invoca la función init del worker. Tenga en cuenta que el módulo también incluye otras variantes de workers.
