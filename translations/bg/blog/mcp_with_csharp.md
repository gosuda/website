---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Кратко запознаване с MCP host
description: Този текст е предназначен да помогне за разбирането на протокола MCP на Anthropic и на MCP хоста (mcphost), реализиран на Go.
language: bg
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Какво е MCP

[MCP](https://modelcontextprotocol.io/introduction) е протокол, разработен от Anthropic за claude. MCP е съкращение от Model Context Protocol и е протокол, който позволява на LLM активно да изисква действия или ресурси от външния свят. Тъй като MCP буквално е протокол, който само изпраща заявки и отговори, процесът по обработка и изпълнение трябва да бъде реализиран от разработчика.

### За вътрешната работа

Преди да обясня вътрешната работа, ще отбележа [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Gemini Function Calling също позволява на LLM самостоятелно да извиква външни действия, по същия начин като MCP. Вероятно възниква въпросът защо изобщо е необходимо да разглеждаме Function Calling. Причината е, че Function Calling се появява по-рано от MCP и тъй като и двата използват OpenAPI схема, те са съвместими, поради което предполагам, че поведението им е сходно. Освен това описанието на Gemini Function Calling е по-подробно, което смятам, че ще бъде полезно, затова го включих.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Общият процес изглежда така.

1. Дефинира се функция.
2. Дефиницията на функцията се изпраща към Gemini заедно с промпта.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Gemini изисква извикване на функция, ако е необходимо.
   1. Ако Gemini прецени, че е необходимо извикване на функция, извикващата страна получава името и параметрите за извикването.
   2. Извикващата страна може да реши дали да изпълни извикването или не.
      1. Да извика функцията и да върне валидна стойност
      2. Да не извиква функцията, но да върне данни, сякаш е извикана
      3. Просто да я игнорира
4. Gemini може в рамките на този процес да извика няколко функции едновременно или да извика функция, да прегледа резултата и след това да извика отново, като изпълнява и изисква подобни действия.
5. Процесът завършва, когато се получи структуриран окончателен отговор.

Този процес по принцип съвпада с MCP. Подобно описание се съдържа и в [урока за MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Също така ollama tools работи по подобен начин.

И, за щастие, тези три инструмента, ollama tools, MCP и Gemini Function Calling, споделят почти една и съща структура на схемата, така че чрез реализиране само на MCP може да се използва във всеки от трите.

Освен това има недостатък, общ за всички тях. Тъй като изпълнението се извършва от самия модел, ако използваният от вас модел е с лошо качество, той може да не извика функция, да я извика неправилно или да претовари MCP сървъра (DOS), което води до неправилно поведение.

## MCP хост на Go

### mark3lab's mcphost

В Go съществува [mcphost](https://github.com/mark3labs/mcphost), който се разработва от организацията mark3lab.

Употребата е много проста.

```sh
go install github.com/mark3labs/mcphost@latest
```

След инсталацията създайте файл `$HOME/.mcp.json` и го попълнете по следния начин.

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

След това стартирайте със следния ollama модел.  
Разбира се, преди това, ако е необходимо, изтеглете модела с `ollama pull mistral-small`.

> По принцип препоръчвам claude или qwen2.5, но в момента лично препоръчвам mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Въпреки това, при такова стартиране може да се използва само в CLI среда под формата на въпроси и отговори.  
Затова ще модифицираме кода на `mcphost`, за да може да работи по-програмируемо.

### Fork на mcphost

Както вече видяхме, `mcphost` включва функционалност за извличане на метаданни и извикване на функции чрез MCP. Следователно са необходими част за извикване на LLM, част за работа с MCP сървъра и част за управление на историята на съобщенията.

Частта, която съответства на това, е `Runner` от следния пакет.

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

Вътрешните декларации на тази част няма да разглеждаме подробно. Названията им са почти същите като самите полета.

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

За `mcpClients` и `tools`, които се използват тук, моля вижте [този файл](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
За `provider` ще използваме този на ollama, затова моля вижте [този файл](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

Основното съдържание е методът `Run`.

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

Кодът е съставен чрез комбиниране на части от [този файл](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Като цяло логиката е следната.

1. Заедно с промпта се изпраща списъкът с инструменти, за да се поиска решение дали да се изпълни извикване или да се генерира отговор.
2. Когато бъде генериран отговор, рекурсията спира и той се връща.
3. Ако LLM остави заявка за изпълнение на инструмент, хостът извиква MCP сървъра.
4. Резултатът се добавя към историята и процесът се връща към стъпка 1.

## Накрая

> Вече край?

Всъщност не е имало кой знае колко да се каже. Тази статия е написана, за да помогне за общо разбиране на начина, по който работи MCP сървърът. Надявам се този текст да е допринесъл поне малко за разбирането на работата на MCP хоста.
