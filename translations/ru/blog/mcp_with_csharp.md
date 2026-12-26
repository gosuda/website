---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Краткое введение в понимание MCP host
description: Статья, призванная помочь понять протокол MCP от Anthropic и реализацию MCP host (mcphost) на языке Go.
language: ru
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Что такое MCP

[MCP](https://modelcontextprotocol.io/introduction) представляет собой протокол, разработанный компанией Anthropic для claude. MCP является аббревиатурой от Model Context Protocol и служит протоколом, позволяющим LLM активно запрашивать внешние действия или ресурсы. Поскольку MCP буквально является не более чем протоколом для обмена запросами и ответами, реализацию самого процесса и исполнения должен обеспечивать разработчик.

### О внутреннем устройстве

Прежде чем приступить к описанию внутреннего устройства, кратко рассмотрим [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Gemini Function Calling, аналогично MCP, позволяет LLM по собственной инициативе вызывать внешние действия. Может возникнуть вопрос, зачем именно здесь приводится Function Calling. Причина заключается в том, что Function Calling появился раньше MCP, а также в том, что оба механизма используют схему OpenAPI, что обеспечивает совместимость и позволяет предположить сходство их принципов работы. Поскольку документация Gemini Function Calling содержит относительно более подробное описание, оно представлено здесь в качестве полезного ориентира.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Общий поток выполнения выглядит следующим образом.

1. Определяется функция.
2. Определение функции вместе с prompt передается в Gemini.
   1. «Отправьте пользовательский prompt вместе с объявлением (объявлениями) функций модели. Она анализирует запрос и определяет, будет ли полезен вызов функции. Если да, она отвечает структурированным объектом JSON.»
3. При необходимости Gemini запрашивает вызов функции.
   1. Если это необходимо Gemini, вызывающая сторона получает имя и параметры для вызова функции.
   2. Вызывающая сторона может самостоятельно решить, выполнять ли вызов.
      1. Выполнить вызов и вернуть корректное значение.
      2. Не выполнять вызов, а вернуть данные так, будто вызов был произведен.
      3. Просто проигнорировать запрос.
4. В ходе описанного выше процесса Gemini выполняет и запрашивает такие действия, как одновременный вызов нескольких функций или повторный вызов на основе результата предыдущего вызова функции.
5. В конечном итоге процесс завершается, когда формируется структурированный ответ.

Этот поток в общих чертах полностью согласуется с MCP. Аналогичным образом он описан и в [руководстве по MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Схожим принципом руководствуются и ollama tools.

К счастью, эти три инструмента (ollama tools, MCP и Gemini Function Calling) фактически разделяют общую структуру схем, благодаря чему, реализовав один только MCP, его можно использовать во всех трех системах.

Кроме того, существует недостаток, общий для всех этих решений. Поскольку выполнение инициируется самой моделью, если используемая модель работает нестабильно, возможны такие сбои, как отказ от вызова функции, некорректный вызов или даже осуществление DOS-атаки на MCP server.

## MCP host на Go

### mcphost от mark3lab

В экосистеме Go существует проект [mcphost](https://github.com/mark3labs/mcphost), разрабатываемый организацией mark3lab.

Способ использования предельно прост.

```sh
go install github.com/mark3labs/mcphost@latest
```

После установки необходимо создать файл `$HOME/.mcp.json` со следующим содержимым.

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "uvx",
      "args": [
        "mcp-server-sqlite",
        "--db-path",
        "/tmp/foo.db"
      ]
    },
    "filesystem": {
      "command": "npx",
      "args": [
        "-y",
        "@modelcontextprotocol/server-filesystem",
        "/tmp"
      ]
    }
  }
}
```

Затем приложение запускается с моделью ollama следующим образом.  
Разумеется, при необходимости модель предварительно загружается с помощью команды `ollama pull mistral-small`.

> По умолчанию рекомендуются claude или qwen2.5, однако на данный момент автор рекомендует mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Однако при таком запуске взаимодействие возможно исключительно в режиме вопросов и ответов в среде CLI.  
Поэтому мы модифицируем код `mcphost` таким образом, чтобы сделать его работу более программно управляемой.

### Fork проекта mcphost

Как уже было отмечено, `mcphost` включает функциональность для извлечения метаданных с использованием MCP и вызова функций. Следовательно, необходимы компоненты для обращения к LLM, взаимодействия с MCP server и управления историей сообщений.

Соответствующие части были выделены в структуру `Runner` следующего пакета.

```go
package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/mark3labs/mcphost/pkg/history"
	"github.com/mark3labs/mcphost/pkg/llm"
)

type Runner struct {
	provider   llm.Provider
	mcpClients map[string]*mcpclient.StdioMCPClient
	tools      []llm.Tool

	messages []history.HistoryMessage
}
```

Внутренние объявления соответствующих типов рассматриваться отдельно не будут. Впрочем, их назначение практически полностью соответствует их названиям.

```go
func NewRunner(systemPrompt string, provider llm.Provider, mcpClients map[string]*mcpclient.StdioMCPClient, tools []llm.Tool) *Runner {
	return &Runner{
		provider:   provider,
		mcpClients: mcpClients,
		tools:      tools,
		messages: []history.HistoryMessage{
			{
				Role: "system",
				Content: []history.ContentBlock{{
					Type: "text",
					Text: systemPrompt,
				}},
			},
		},
	}
}
```

Подробности об используемых здесь `mcpClients` и `tools` можно посмотреть в [соответствующем файле](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Поскольку в качестве `provider` используется реализация для ollama, ознакомьтесь с [этим файлом](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

Ключевым элементом является метод `Run`.

```go
func (r *Runner) Run(ctx context.Context, prompt string) (string, error) {
	if len(prompt) != 0 {
		r.messages = append(r.messages, history.HistoryMessage{
			Role: "user",
			Content: []history.ContentBlock{{
				Type: "text",
				Text: prompt,
			}},
		})
	}

	llmMessages := make([]llm.Message, len(r.messages))
	for i := range r.messages {
		llmMessages[i] = &r.messages[i]
	}

	const initialBackoff = 1 * time.Second
	const maxRetries int = 5
	const maxBackoff = 30 * time.Second

	var message llm.Message
	var err error
	backoff := initialBackoff
	retries := 0
	for {
		message, err = r.provider.CreateMessage(
			context.Background(),
			prompt,
			llmMessages,
			r.tools,
		)
		if err != nil {
			if strings.Contains(err.Error(), "overloaded_error") {
				if retries >= maxRetries {
					return "", fmt.Errorf(
						"claude is currently overloaded. please wait a few minutes and try again",
					)
				}

				time.Sleep(backoff)
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				retries++
				continue
			}

			return "", err
		}

		break
	}

	var messageContent []history.ContentBlock

	var toolResults []history.ContentBlock
	messageContent = []history.ContentBlock{}

	if message.GetContent() != "" {
		messageContent = append(messageContent, history.ContentBlock{
			Type: "text",
			Text: message.GetContent(),
		})
	}

	for _, toolCall := range message.GetToolCalls() {
		input, _ := json.Marshal(toolCall.GetArguments())
		messageContent = append(messageContent, history.ContentBlock{
			Type:  "tool_use",
			ID:    toolCall.GetID(),
			Name:  toolCall.GetName(),
			Input: input,
		})

		parts := strings.Split(toolCall.GetName(), "__")

		serverName, toolName := parts[0], parts[1]
		mcpClient, ok := r.mcpClients[serverName]
		if !ok {
			continue
		}

		var toolArgs map[string]interface{}
		if err := json.Unmarshal(input, &toolArgs); err != nil {
			continue
		}

		var toolResultPtr *mcp.CallToolResult
		req := mcp.CallToolRequest{}
		req.Params.Name = toolName
		req.Params.Arguments = toolArgs
		toolResultPtr, err = mcpClient.CallTool(
			context.Background(),
			req,
		)

		if err != nil {
			errMsg := fmt.Sprintf(
				"Error calling tool %s: %v",
				toolName,
				err,
			)
			log.Printf("Error calling tool %s: %v", toolName, err)

			toolResults = append(toolResults, history.ContentBlock{
				Type:      "tool_result",
				ToolUseID: toolCall.GetID(),
				Content: []history.ContentBlock{{
					Type: "text",
					Text: errMsg,
				}},
			})

			continue
		}

		toolResult := *toolResultPtr

		if toolResult.Content != nil {
			resultBlock := history.ContentBlock{
				Type:      "tool_result",
				ToolUseID: toolCall.GetID(),
				Content:   toolResult.Content,
			}

			var resultText string
			for _, item := range toolResult.Content {
				if contentMap, ok := item.(map[string]interface{}); ok {
					if text, ok := contentMap["text"]; ok {
						resultText += fmt.Sprintf("%v ", text)
					}
				}
			}

			resultBlock.Text = strings.TrimSpace(resultText)

			toolResults = append(toolResults, resultBlock)
		}
	}

	r.messages = append(r.messages, history.HistoryMessage{
		Role:    message.GetRole(),
		Content: messageContent,
	})

	if len(toolResults) > 0 {
		r.messages = append(r.messages, history.HistoryMessage{
			Role:    "user",
			Content: toolResults,
		})

		return r.Run(ctx, "")
	}

	return message.GetContent(), nil
}
```

Сам код был скомпилирован из фрагментов [данного файла](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Его логика приблизительно такова.

1. Список tools передается вместе с prompt с запросом на выполнение либо генерацию ответа.
2. После генерации ответа рекурсия прекращается, и ответ возвращается.
3. Если LLM оставляет запрос на выполнение tool, host обращается к MCP Server.
4. Ответ добавляется в историю, и процесс возвращается к шагу 1.

## В заключение

> Уже конец?

На самом деле, сказать можно не так уж много. Данная статья была написана для того, чтобы дать общее представление о том, как функционирует MCP Server. Надеемся, что этот материал хотя бы в небольшой степени помог вам разобраться в работе MCP host.
