---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: '缩短 Go HTTP 文件上传响应延迟：基于 channel 的异步 worker queue 实现'
description: 在 net/http 文件上传 handler 中，通过 buffered channel 与 goroutine worker pool 将临时文件接收操作与 Incus container 传输任务分离，从而降低 endpoint 响应延迟的架构。
language: zh
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# 概述

初学者在学习 Go 时，通常通过实现 backend server 来掌握该语言。此处以在 RestAPI 等场景中接收 file stream 并将其上传至 server 的示例为例。
Go 语言的 net/http server 默认能够并发处理多个请求，因此并发上传本身并不存在问题。
然而，若在接收 stream 之后的各项操作均以同步方式处理，endpoint 的响应便会出现延迟。
本文将探讨用于避免此类情形的技术手段。

# 原因

接收 stream 本身通常需要较长时间，对于大型文件而言，单一请求的处理时间可能长达数分钟。
在此情形下，尽可能缩短接收完成后的后续处理耗时显得尤为重要。
本示例的场景为：在接收 stream 后将其保存为临时文件，再推送至 container。
此时，若将临时文件推送至 container 的环节交由 worker pool 处理，即可有效缩短响应延迟。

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

const uploadTempDir = "/tmp/incus_uploads" // 主机临时目录

// UploadTask 保存用于异步文件推送的数据。
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler 处理文件上传。将其保存至临时文件，随后入队以供 Incus 推送。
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

	// 在主机上创建唯一的临时文件路径
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// 创建并将请求体复制至临时文件（同步）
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

	// 将任务入队以进行异步 Incus 推送
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //此部分
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// 立即发送 202 Accepted 响应
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

观察此处标注为 THIS PART 的部分，读者不难发现该处将任务插入了队列之中。

接下来，我们进一步考察工作队列的运行机制。

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue 初始化内存任务队列。
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask 将 UploadTask 添加至队列。
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask 从队列中获取 UploadTask；若队列为空则阻塞。
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength 返回当前队列大小。
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

示例中所提供的工作队列实现较为简洁，其结构仅是将置于队列中的任务从 channel 中取出。

以下为文件上传后用于向 container 执行推送的 worker method。
为确保良好的响应性并简化实现，当前 method 采用无限循环结构；开发者亦可根据具体用途引入相应算法。

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// 延迟清理临时文件
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// 针对瞬态 Incus 错误执行带重试机制的任务处理
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //独立的上传任务
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // 永久性错误示例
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

首先，该函数持续循环，尝试从队列中获取任务。随后，在设定的重试次数范围内，执行从临时文件至 container 的上传步骤，而非从 stream 至临时文件的传输步骤。

# 优势

此种处理方式的优势在于，**只要 stream 上传本身正常完成**，即可降低后续处理任务的延迟时间，并预防因并发 container 操作引发的资源耗尽问题。如当前代码所示，可同时执行的 container 操作数量受限于 channel 的容量。至此，我们探讨了一个在实际场景中运用 Go 并发处理的示例。若欲查阅更多示例，请访问以下链接。
[包含示例的 module](https://github.com/gg582/linux_virt_unit)
[应用该示例的项目](https://github.com/gg582/incuspeed)
由于项目本身包含较多辅助组件，若仅以学习 worker 本身为目的，只需简要查阅 main.go 中调用 worker init 函数的方式即可。此外，该 module 中亦包含其他形式的 worker，可供参考。