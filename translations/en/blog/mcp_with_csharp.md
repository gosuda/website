---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Gaining a Modest Understanding of the MCP Host
description: An article intended to facilitate understanding of Anthropic's MCP protocol and the MCP host (mcphost) implemented in Go.
language: en
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## What Is MCP

[MCP](https://modelcontextprotocol.io/introduction) is a protocol developed by Anthropic for Claude. MCP is an abbreviation for Model Context Protocol, which enables an LLM to proactively request external actions or resources. Because MCP is literally nothing more than a protocol for exchanging requests and responses, the developer must implement the underlying process and execution.

### Regarding Internal Operations

Before explaining its internal operations, let us briefly examine [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Similar to MCP, Gemini Function Calling enables an LLM to proactively invoke external operations. One may wonder why Function Calling is introduced here. The rationale is that Function Calling preceded MCP and shares compatibility through the use of the OpenAPI schema, leading to the inference that their mutual operations are comparable. Consequently, because the documentation for Gemini Function Calling is comparatively more detailed, it has been included here as a helpful reference.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

The overall flow proceeds as follows.

1. Define the functions.
2. Transmit the function definitions to Gemini together with the prompt.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Gemini requests a function invocation when necessary.
   1. When Gemini requires it, the caller receives the name and parameters for the function invocation.
   2. The caller may determine whether or not to execute it:
      1. whether to invoke it and return a legitimate result;
      2. whether to return data as though it had been invoked without actually calling it;
      3. or whether simply to ignore it.
4. During the preceding process, Gemini performs and requests operations such as invoking multiple functions simultaneously or issuing subsequent invocations after inspecting the results of prior calls.
5. Ultimately, the process terminates once a coherent response is produced.

This flow generally aligns with MCP. It is similarly described in the [MCP tutorial](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Ollama tools operate in a comparable manner.

Fortunately, these three mechanisms, namely Ollama tools, MCP, and Gemini Function Calling, effectively share a common schema structure, making it possible to implement MCP alone and utilize it across all three.

Furthermore, they all share a common limitation. Because execution is ultimately driven by the model, if the model in use performs poorly, it may exhibit malfunctions such as failing to invoke a function, invoking it improperly, or launching a DoS against the MCP server.

## An MCP Host Implemented in Go

### mark3lab's mcphost

In Go, there is [mcphost](https://github.com/mark3labs/mcphost), which is developed by an organization called mark3lab.

Its usage is remarkably straightforward.

```sh
go install github.com/mark3labs/mcphost@latest
```

After installation, create the `$HOME/.mcp.json` file with the following contents.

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

Then execute it with an Ollama model as follows.  
Of course, if necessary beforehand, download the model using `ollama pull mistral-small`.

> By default, Claude or qwen2.5 is recommended, though at present I recommend mistral-small.

```sh
mcphost -m ollama:mistral-small
```

However, when executed in this manner, it can only be used in a question-and-answer fashion within a CLI environment.  
Accordingly, we shall modify the source code of `mcphost` so that it can operate in a more programmable manner.

### Forking mcphost

As already observed, `mcphost` includes functionality for extracting metadata and invoking functions using MCP. Therefore, components are required for invoking the LLM, interacting with the MCP server, and managing message history.

The `Runner` in the following package extracts these corresponding components.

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

We shall not examine the internal declarations of the corresponding components separately. Suffice it to note that they are largely self-explanatory from their names.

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

Regarding the `mcpClients` and `tools` used here, please consult [this file](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Since the Ollama `provider` will be used, please consult [this file](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

The principal component is the `Run` method.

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

The code itself is assembled from excerpts of [this file](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Its logic may be summarized approximately as follows.

1. Transmit the tool list together with the prompt to request either tool execution or response generation.
2. Once a response is generated, terminate the recursion and return it.
3. If the LLM leaves a tool execution request, the host invokes the MCP Server.
4. Append the response to the history and return to step 1.

## In Conclusion

> Already finished?

In truth, there is not much more to add. This article was written to assist in gaining a general understanding of how an MCP Server operates. It is hoped that this article has contributed, even in a small way, to your understanding of how an MCP host functions.