---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: 初步理解 MCP host
description: 本文旨在帮助读者理解 Anthropic 的 MCP 协议以及使用 Go 实现的 MCP host（mcphost）。
language: zh
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## 什么是 MCP

[MCP](https://modelcontextprotocol.io/introduction) 是 Anthropic 为 claude 开发的协议。MCP 是 Model Context Protocol 的缩写，它是一种使 LLM 能够主动向外部请求操作或资源的协议。由于 MCP 从字面上讲仅仅是一个传递请求与响应的协议，因此具体的流程与执行必须由开发者自行实现。

### 关于内部运行机制

在阐述内部运行机制之前，我们首先回顾一下 [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling)。与 MCP 相同，Gemini Function Calling 也使 LLM 能够主导调用外部操作。或许读者会质疑为何特意引入 Function Calling。之所以引入它，是因为 Function Calling 的出现早于 MCP，且二者同样使用 OpenAPI schema，因而在兼容性上相通，可以推测其运行机制彼此相似。此外，相对而言 Gemini Function Calling 的说明更为详尽，有助于理解，因此特此引入。

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

整体流程如下。

1. 定义函数。
2. 将函数定义与 prompt 一并发送至 Gemini。
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. 若有必要，Gemini 会请求调用函数。
   1. 若有必要，Gemini 会向调用方传递函数调用所需的名称与参数。
   2. 调用方可以决定是否执行该调用。
      1. 实际调用并返回合法结果
      2. 不进行实际调用，但返回模拟调用结果的数据
      3. 直接忽略
4. 在上述过程中，Gemini 可以一次性调用多个函数，或在获取函数调用结果后据此再次请求调用，从而执行及请求相应操作。
5. 最终，当生成整理完毕的答复时，流程结束。

这一流程在总体上与 MCP 一脉相承。[MCP 教程](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms)中也作出了类似说明。ollama tools 的机制亦与之相似。

尤为幸运的是，ollama tools、MCP 与 Gemini Function Calling 这三种工具几乎共享相同的 schema 结构，因此只需实现一套 MCP，便可在三处通用。

此外，它们也存在一个共同的局限性。由于最终是由模型决定并触发执行，若所使用的模型状态不佳，则可能出现不调用函数、异常调用，甚至对 MCP Server 发起 DOS 攻击等误操作。

## 基于 Go 的 MCP host

### mark3lab 的 mcphost

在 Go 生态中，存在由 mark3lab 组织开发的 [mcphost](https://github.com/mark3labs/mcphost)。

其使用方法极为简便。

```sh
go install github.com/mark3labs/mcphost@latest
```

安装完成后，创建 `$HOME/.mcp.json` 文件并写入如下内容。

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

随后，使用如下命令通过 ollama 模型运行。  
当然，在此之前如有需要，可先执行 `ollama pull mistral-small` 拉取模型。

> 默认情况下通常推荐 claude 或 qwen2.5，但就目前而言，本人推荐 mistral-small。

```sh
mcphost -m ollama:mistral-small
```

然而，若按上述方式运行，则仅能在 CLI 环境中以问答形式使用。  
因此，我们将对 `mcphost` 的代码进行修改，使其能够以更具可编程性的方式运行。

### mcphost fork

如前所述，`mcphost` 已包含利用 MCP 提取 metadata 并调用函数的功能。因此，我们需要涉及调用 LLM 的部分、处理 MCP Server 的部分以及管理 message history 的部分。

将上述相应部分提取出来的即是以下 package 中的 `Runner`。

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

此处不再逐一检视其内部声明。不过其含义基本如名称所示。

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

关于此处所使用的 `mcpClients` 与 `tools`，请参阅[该文件](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go)。  
由于 `provider` 将使用 ollama 的实现，请参阅[该文件](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go)。

核心部分在于 `Run` 方法。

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

代码本身是从[该文件](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go)中摘录并拼合了部分逻辑。

其内容大致如下。

1. 将 tool 列表与 prompt 一并发送，请求判断是否执行 tool 或直接生成响应。
2. 若已生成响应，则终止递归并返回结果。
3. 若 LLM 留下了 tool 执行请求，则 host 调用 MCP Server。
4. 将响应追加至 history，并返回第 1 步。

## 结语

> 这就结束了吗？

实际上并无太多可补充的内容。本文旨在帮助读者大致理解 MCP Server 的运行机制。希望本文能为各位理解 MCP host 的工作原理提供微薄助益。