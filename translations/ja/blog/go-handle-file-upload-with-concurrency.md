---
id: 8wel7k12347894gsdjkfnru23kl78989
author: Yunjin Lee
title: 'Go HTTP file upload の応答遅延短縮: channel ベースの非同期 worker queue の実装'
description: net/http の file upload handler において、一時 file の受信と Incus container への転送処理を buffered channel および goroutine worker pool によって分離し、endpoint の応答遅延を短縮する構成である。
language: ja
date: 2025-07-14T11:51:27.614782351Z
path: /blog/posts/go-handle-file-upload-with-concurrency-s844ce238
category: concurrency
---

# 概要

Go を初めて学ぶ際には、backend server を実装しながら習得する場合が多い。ここで、RestAPI 等において file stream を受信し server へ upload する例題を作成する場合を想定する。
Go 言語の net/http server は基本的に複数の request を同時に処理するため、同時多発的な upload 自体には問題が生じない。
しかしながら、stream 受信以降の動作をすべて同期的に処理した場合、endpoint の応答が遅延する。
本稿では、このような状況を防止するための手法について考察する。

# 原因

stream の受信自体にも概して長時間を要し、大容量の file の場合には単一の request の処理に数分を要することがある。
このような状況においては、受信以降の動作を少しでも迅速に処理することが重要である。
本例題のシナリオは、stream を受信した後に一時 file として保存し、container へ push するものである。
この際、container へ一時 file を push する処理を worker pool によって実行すれば、応答遅延を短縮することが可能である。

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

const uploadTempDir = "/tmp/incus_uploads" // host 上の一時 directory

// UploadTask は非同期 file push のためのデータを保持する。
type UploadTask struct {
	HostTempFilePath         string
	ContainerName            string
    HostFilename             string
	ContainerDestinationPath string
}

// UploadHandler は file upload を処理する。一時 file に保存した後、Incus push のための queue に投入する。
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

	// host 上に一意の一時 file path を作成する
	tempFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(originalFilePath))
	hostTempFilePath := filepath.Join(uploadTempDir, tempFileName)

	if err := os.MkdirAll(uploadTempDir, 0755); err != nil {
		log.Printf("ERROR: Failed to create temp upload directory: %v", err)
		http.Error(wr, "Server error.", http.StatusInternalServerError)
		return
	}

	// 一時 file を作成し、request body をコピーする（同期的）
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

	// 非同期 Incus push のために task を queue に投入する
	task := UploadTask{
		HostTempFilePath:         hostTempFilePath,
		ContainerName:            containerName,
        HostFilename :            originalFilename,
		ContainerDestinationPath: cleanContainerDestPath,
	}
	EnqueueTask(task) //この部分
	log.Printf("Upload Info: Task enqueued for %s to %s.", originalFilePath, containerName)

	// 即時に 202 Accepted response を送信する
	wr.WriteHeader(http.StatusAccepted)
	fmt.Fprintf(wr, "File '%s' queued for processing on container '%s'.\n", originalFilename, containerName)
}
```

ここで THIS PART と記載された箇所を参照すれば、処理が queue に挿入されていることが理解できるであろう。

次に、task queue がどのように動作するかを確認する。

```go
package file_upload

import (
	"log"
	"sync"
)

var taskQueue chan UploadTask
var once sync.Once

// InitWorkQueue は in-memory task queue を初期化する。
func InitWorkQueue() {
	once.Do(func() {
		taskQueue = make(chan UploadTask, 100)
		log.Println("Upload Info: Work queue initialized.")
	})
}

// EnqueueTask は UploadTask を queue に追加する。
func EnqueueTask(task UploadTask) {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	taskQueue <- task
	log.Printf("Upload Info: Queue: Task enqueued. Size: %d", len(taskQueue))
}

// DequeueTask は queue から UploadTask を取得し、空の場合は block する。
func DequeueTask() UploadTask {
	if taskQueue == nil {
		log.Fatal("ERROR: Task queue not initialized.")
	}
	task := <-taskQueue
	log.Printf("Upload Info: Queue: Task dequeued. Size: %d", len(taskQueue))
	return task
}

// GetQueueLength は現在の queue サイズを返す。
func GetQueueLength() int {
	if taskQueue == nil {
		return 0
	}
	return len(taskQueue)
}
```

例示として提供された task queue は単純に実装されている。この task queue は、queue に格納された task を channel から取り出すという簡潔な構造を有している。

以下は、file upload 後に container へ push するための worker method である。
現在の method は良好な応答性と実装の容易さを確保するため無限 loop となっているが、用途に応じて適切な algorithm を追加しても問題ない。

```go
func StartFilePushWorker() {
	for {
		task := DequeueTask()
		log.Printf("Upload Info: Worker processing task for %s from %s.", task.ContainerName, task.HostFilename)

		// 一時 file の cleanup を遅延実行する
		defer func(filePath string) {
			if err := os.Remove(filePath); err != nil {
				log.Printf("ERROR: Worker: Failed to remove temp file '%s': %v", filePath, err)
			} else {
				log.Printf("Upload Info: Worker: Cleaned up temp file: %s", filePath)
			}
		}(task.HostTempFilePath)

		// 一時的な Incus error に対する retry を伴って task を処理する
		for i := 0; i <= MaxRetries; i++ {
			err := processUploadTask(task) //upload task を分離
			if err == nil {
				log.Printf("SUCCESS: Worker: Task completed for %s.", task.ContainerName)
				break
			}

			isTransient := true
			if err.Error() == "incus: container not found" { // 恒久的な error の例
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

まず、この function は継続的に loop を実行しながら queue から task を取得しようと試みる。その後、retry の範囲内において、stream から一時 file への処理ではなく、一時 file から container への upload 段階を試行する。

# 利点

このような処理方式の利点は、**stream upload 自体が正常である限り**その後に処理される task の遅延時間を短縮できる点、ならびに同時多発的な container 操作に起因する資源枯渇を予防できる点にある。現在の code に示されているとおり、同時に進行可能な container 操作は channel の容量によって制限される。以上のとおり、Go における並列処理を実用的に活用可能な例題を考察した。より多くの事例を参照する場合は、以下の link を参照されたい。
[例題を含む module](https://github.com/gg582/linux_virt_unit)
[例題を活用した project](https://github.com/gg582/incuspeed)
project 自体には付随的な構成要素が多く含まれているため、worker 自体の学習に際しては、main.go において worker の init function がどのように呼び出されているかを簡潔に確認するのみで十分である。なお、module には他形式の worker も含まれているため、併せて参照されたい。