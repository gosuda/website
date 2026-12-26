---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: En grundlæggende forståelse af MCP host
description: En artikel, der hjælper med at opnå en forståelse af Anthropics MCP-protokol og en MCP host (mcphost) implementeret i Go.
language: da
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Hvad er MCP

[MCP](https://modelcontextprotocol.io/introduction) er en protokol udviklet af Anthropic til claude. MCP er en forkortelse for Model Context Protocol og er en protokol, der gør det muligt for en LLM aktivt at anmode om eksterne handlinger eller ressourcer. Da MCP bogstaveligt talt blot er en protokol til udveksling af forespørgsler og svar, skal selve processen og eksekveringen implementeres af udvikleren.

### Om den interne virkemåde

Før den interne virkemåde forklares, vil vi kort gennemgå [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Gemini Function Calling gør det ligeledes, på samme måde som MCP, muligt for en LLM aktivt at kalde eksterne handlinger. Man kan naturligvis spørge, hvorfor Function Calling inddrages her. Årsagen hertil er, at Function Calling udkom før MCP, og at det på samme måde anvender et OpenAPI schema, hvilket medfører kompatibilitet og en formodning om, at deres indbyrdes virkemåde er lignende. Derfor vurderes det, at beskrivelsen af Gemini Function Calling, som er relativt mere detaljeret, vil være nyttig som reference.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Det overordnede forløb er som følger.

1. Man definerer funktionen.
2. Funktionsdefinitionen sendes til Gemini sammen med en prompt.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Hvis det er nødvendigt, anmoder Gemini om et funktionskald.
   1. Når Gemini finder det påkrævet, modtager den kaldende part navnet og parametrene til funktionskaldet.
   2. Den kaldende part kan beslutte, om kaldet skal eksekveres eller ej.
      1. Om funktionen skal kaldes for at returnere en legitim værdi
      2. Om der uden at kalde funktionen skal returneres data, som om den var blevet kaldt
      3. Om anmodningen blot skal ignoreres
4. Under ovenstående proces kan Gemini udføre og anmode om handlinger såsom at kalde flere funktioner på én gang eller at foretage yderligere kald efter at have vurderet resultatet af et tidligere funktionskald.
5. Afslutningsvis ophører processen, når et velordnet svar er fremkommet.

Dette forløb er generelt i overensstemmelse med MCP. Dette beskrives på lignende vis i [MCP's tutorial](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Det samme gør sig ligeledes gældende for ollama tools.

Og heldigvis deler disse tre værktøjer, ollama tools, MCP og Gemini Function Calling, stort set samme schema-struktur, hvilket indebærer, at man ved blot at implementere MCP kan anvende implementeringen alle tre steder.

Der findes dog også en ulempe, som de alle har til fælles. Da det i sidste ende er modellen, der forestår eksekveringen, kan den model, man anvender, hvis den befinder sig i en uhensigtsmæssig tilstand, udvise fejlbehæftet adfærd såsom at undlade at kalde funktioner, foretage ukorrekte kald eller udsætte MCP-serveren for DOS.

## MCP host i Go

### mark3lab's mcphost

I Go findes [mcphost](https://github.com/mark3labs/mcphost), som udvikles af organisationen mark3lab.

Anvendelsen er særdeles enkel.

```sh
go install github.com/mark3labs/mcphost@latest
```

Efter installationen oprettes filen `$HOME/.mcp.json` med følgende indhold.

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

Derefter eksekveres den med en ollama-model på følgende måde.  
Om nødvendigt hentes modellen naturligvis først med `ollama pull mistral-small`.

> Som udgangspunkt anbefales claude eller qwen2.5, men på nuværende tidspunkt anbefaler jeg mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Hvis den imidlertid køres på denne måde, kan den kun anvendes i et spørgsmål-og-svar-format i et CLI-miljø.  
Derfor vil vi modificere koden i denne `mcphost`, så den kan fungere på en mere programmerbar måde.

### En fork af mcphost

Som det allerede er konstateret, indeholder `mcphost` funktionalitet til at udtrække metadata og kalde funktioner ved hjælp af MCP. Følgelig er der behov for den del, der kalder en LLM, den del, der håndterer MCP-servere, samt den del, der administrerer message history.

Den `Runner`, der fremgår af følgende package, er udtrukket fra de pågældende dele.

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

De interne deklarationer for de pågældende dele vil ikke blive gennemgået særskilt. De svarer dog næsten ordret til deres navne.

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

For nærmere oplysninger om `mcpClients` og `tools`, der anvendes her, henvises til [den pågældende fil](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Da `provider` anvender ollama's implementering, henvises til [den pågældende fil](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

Hovedelementet er metoden `Run`.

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

Selve koden er sammensat af udvalgte dele fra [den pågældende fil](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Indholdet er i grove træk som følger.

1. En liste over tools sendes sammen med prompten for at anmode om enten eksekvering eller generering af et svar.
2. Når et svar er genereret, standses rekursionen, og svaret returneres.
3. Hvis en LLM efterlader en anmodning om eksekvering af et tool, kalder hosten den pågældende MCP Server.
4. Svaret tilføjes til history, hvorefter der vendes tilbage til punkt 1.

## Afslutningsvis

> Er vi allerede færdige?

Faktisk er der ikke så meget mere at tilføje. Denne artikel er skrevet for i grove træk at bidrage til en forståelse af, hvordan en MCP Server fungerer. Det er mit håb, at denne artikel i det små har kunnet hjælpe jer med at forstå virkemåden af en MCP host.