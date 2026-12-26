---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Ein grundlegendes Verständnis des MCP host
description: Dieser Beitrag dient dem Verständnis des MCP-Protokolls von Anthropic sowie eines in Go implementierten MCP host (mcphost).
language: de
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Was ist MCP?

[MCP](https://modelcontextprotocol.io/introduction) ist ein Protokoll, das von Anthropic für Claude entwickelt wurde. MCP ist die Abkürzung für Model Context Protocol und bezeichnet ein Protokoll, das es einem LLM ermöglicht, aktiv externe Aktionen oder Ressourcen anzufordern. Da MCP im buchstäblichen Sinne lediglich ein Protokoll für Anfragen und Antworten darstellt, müssen der zugrunde liegende Ablauf und die Ausführung durch den Entwickler implementiert werden.

### Zur internen Funktionsweise

Bevor die interne Funktionsweise erläutert wird, soll zunächst auf [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling) eingegangen werden. Auch Gemini Function Calling erlaubt es einem LLM, ebenso wie MCP, eigenständig externe Aktionen aufzurufen. Es mag sich die Frage stellen, warum Function Calling hier überhaupt herangezogen wird. Der Grund dafür liegt zum einen darin, dass Function Calling bereits vor MCP erschienen ist, und zum anderen darin, dass beide das OpenAPI-Schema nutzen, wodurch sie kompatibel sind und eine ähnliche Funktionsweise vermuten lassen. Vor diesem Hintergrund erscheint die vergleichsweise ausführlichere Darstellung von Gemini Function Calling hilfreich, weshalb sie hier einbezogen wird.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Der Gesamtablauf gestaltet sich wie folgt:

1. Eine Funktion wird definiert.
2. Die Funktionsdefinition wird zusammen mit dem Prompt an Gemini übermittelt.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Bei Bedarf fordert Gemini den Aufruf einer Funktion an.
   1. Sofern Gemini dies als erforderlich erachtet, erhält der Aufrufer den Namen und die Parameter für den Funktionsaufruf.
   2. Der Aufrufer kann entscheiden, ob die Ausführung erfolgen soll oder nicht:
      1. Die Funktion aufrufen und den regulären Rückgabewert liefern.
      2. Ohne tatsächlichen Aufruf Daten zurückgeben, als wäre der Aufruf erfolgt.
      3. Die Anfrage schlicht ignorieren.
4. Während dieses Prozesses führt Gemini mehrere Funktionen gleichzeitig aus oder fordert auf Grundlage des Ergebnisses eines vorangegangenen Funktionsaufrufs weitere Aufrufe an.
5. Sobald abschließend eine geordnete Antwort vorliegt, wird der Vorgang beendet.

Dieser Ablauf entspricht im Allgemeinen dem Prinzip von MCP. Eine vergleichbare Darstellung findet sich auch im [MCP-Tutorial](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Ebenso verhält es sich bei ollama tools.

Erfreulicherweise teilen sich diese drei Werkzeuge, nämlich ollama tools, MCP und Gemini Function Calling, weitgehend dieselbe Schemastruktur, sodass durch eine einzige MCP-Implementierung potenziell alle drei Umgebungen bedient werden können.

Es existiert jedoch auch ein gemeinsamer Nachteil. Da letztlich das Modell die Ausführung veranlasst, kann es bei unzureichender Leistungsfähigkeit des verwendeten Modells zu Fehlfunktionen kommen: Funktionen werden möglicherweise gar nicht aufgerufen, fehlerhaft aufgerufen oder es wird im Extremfall eine DOS-Überlastung gegen den MCP Server verursacht.

## MCP host in Go

### mcphost von mark3lab

Im Go-Ökosystem existiert das von der Organisation mark3lab entwickelte Projekt [mcphost](https://github.com/mark3labs/mcphost).

Die Installation gestaltet sich äußerst einfach:

```sh
go install github.com/mark3labs/mcphost@latest
```

Nach der Installation wird die Datei `$HOME/.mcp.json` erstellt und mit folgendem Inhalt versehen:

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

Anschließend erfolgt die Ausführung mit einem ollama-Modell wie folgt.  
Selbstverständlich ist das Modell zuvor bei Bedarf über `ollama pull mistral-small` herunterzuladen.

> Grundsätzlich werden Claude oder qwen2.5 empfohlen; zum gegenwärtigen Zeitpunkt wird jedoch mistral-small bevorzugt.

```sh
mcphost -m ollama:mistral-small
```

Bei dieser Art der Ausführung lässt sich das Programm jedoch ausschließlich dialogorientiert in einer CLI-Umgebung nutzen.  
Aus diesem Grund wird der Quellcode von `mcphost` im Folgenden so angepasst, dass eine stärkere programmatische Steuerbarkeit ermöglicht wird.

### Fork von mcphost

Wie bereits ersichtlich wurde, enthält `mcphost` die Funktionalität, mithilfe von MCP Metadaten zu extrahieren und Funktionen aufzurufen. Folglich werden Komponenten für den Aufruf des LLM, die Verwaltung der MCP Server sowie die Pflege der Nachrichtenhistorie benötigt.

Die entsprechenden Bestandteile sind im folgenden Paket in der Struktur `Runner` zusammengeführt:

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

Auf die internen Deklarationen der einzelnen Komponenten wird an dieser Stelle nicht weiter eingegangen; ihre Bedeutung ergibt sich im Wesentlichen unmittelbar aus den Bezeichnern.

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

Hinsichtlich der hier verwendeten Parameter `mcpClients` und `tools` sei auf die [entsprechende Datei](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go) verwiesen.  
Da als `provider` die Implementierung für ollama eingesetzt wird, ist die [entsprechende Datei](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go) einzusehen.

Den Kernbestandteil bildet die Methode `Run`:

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

Der Quellcode selbst wurde aus Teilen der [entsprechenden Datei](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go) zusammengestellt.

Der Ablauf lässt sich im Wesentlichen wie folgt zusammenfassen:

1. Der Prompt wird zusammen mit der Liste der verfügbaren Tools übermittelt, um entweder deren Ausführung oder die Generierung einer Antwort anzufordern.
2. Sobald eine Antwort generiert wird, endet die Rekursion und das Ergebnis wird zurückgegeben.
3. Hinterlässt das LLM eine Anforderung zur Ausführung eines Tools, ruft der Host den entsprechenden MCP Server auf.
4. Die Antwort wird der Historie hinzugefügt, und der Vorgang kehrt zu Schritt 1 zurück.

## Abschließende Bemerkungen

> Bereits am Ende?

Tatsächlich gibt es an dieser Stelle nicht viel Weiteres hinzuzufügen. Dieser Beitrag wurde verfasst, um ein grundlegendes Verständnis dafür zu vermitteln, wie ein MCP Server in seinen Grundzügen arbeitet. Es ist zu hoffen, dass diese Ausführungen Ihnen zumindest einen kleinen Einblick in die Funktionsweise eines MCP host vermitteln konnten.
