---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Una aproximación al concepto de MCP host
description: Este artículo tiene como objetivo facilitar la comprensión del protocolo MCP de Anthropic y de un host MCP (mcphost) implementado en Go.
language: es
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Qué es MCP

[MCP](https://modelcontextprotocol.io/introduction) es un protocolo desarrollado por Anthropic para claude. MCP es la sigla de Model Context Protocol, un protocolo que permite que un LLM solicite activamente acciones o recursos externos. Dado que MCP es, en sentido estricto, únicamente un protocolo para el intercambio de solicitudes y respuestas, corresponde al desarrollador implementar tanto el proceso como la ejecución.

### Acerca del funcionamiento interno

Antes de describir el funcionamiento interno, conviene abordar [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Al igual que MCP, Gemini Function Calling permite que un LLM invoque proactivamente acciones externas. Podría surgir la interrogante de por qué se ha recurrido específicamente a Function Calling. La razón radica en que Function Calling precedió a MCP y, dado que ambos emplean de igual modo el esquema OpenAPI, resultan compatibles, lo cual permite inferir que su comportamiento mutuo es análogo. En consecuencia, dado que la documentación de Gemini Function Calling ofrece un mayor grado de detalle, se ha considerado pertinente incorporarla como referencia.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

El flujo general es el siguiente:

1. Se definen las funciones.
2. Se envían las definiciones de las funciones a Gemini junto con el prompt.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Si Gemini lo considera necesario, solicita la invocación de la función.
   1. Cuando Gemini lo requiere, el invocador recibe el nombre y los parámetros necesarios para ejecutar la llamada a la función.
   2. El invocador puede determinar si ejecuta o no dicha llamada:
      1. Invocarla y devolver el valor legítimo correspondiente.
      2. No invocarla y devolver datos simulando haber realizado la llamada.
      3. Simplemente ignorarla.
4. Durante este proceso, Gemini ejecuta y solicita acciones tales como invocar múltiples funciones de manera simultánea o volver a invocar otra función tras examinar el resultado obtenido.
5. Finalmente, el proceso concluye cuando se produce una respuesta estructurada y definitiva.

Este flujo guarda una estrecha correspondencia con MCP en términos generales. De manera análoga, así se explica también en el [tutorial de MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Lo propio ocurre con ollama tools.

Afortunadamente, estas tres herramientas (ollama tools, MCP y Gemini Function Calling) comparten prácticamente la misma estructura de esquema, de modo que basta con implementar MCP una sola vez para poder utilizarlo en los tres entornos.

Asimismo, cabe señalar una desventaja común a todas ellas. Puesto que en última instancia es el modelo quien determina la ejecución, si el modelo utilizado no se encuentra en un estado óptimo, pueden producirse comportamientos anómalos, tales como omitir la llamada a la función, invocarla de manera errónea o incluso provocar un DOS contra el servidor MCP.

## MCP host implementado en Go

### mcphost de mark3lab

En Go existe [mcphost](https://github.com/mark3labs/mcphost), un proyecto desarrollado por la organización mark3lab.

Su modo de empleo es sumamente sencillo.

```sh
go install github.com/mark3labs/mcphost@latest
```

Tras la instalación, se debe crear el archivo `$HOME/.mcp.json` con el siguiente contenido:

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

A continuación, se ejecuta con un modelo de ollama del siguiente modo.  
Naturalmente, si resulta necesario, se debe descargar previamente el modelo mediante `ollama pull mistral-small`.

> Por defecto se recomiendan claude o qwen2.5; sin embargo, por el momento recomiendo mistral-small.

```sh
mcphost -m ollama:mistral-small
```

No obstante, al ejecutarlo de esta manera, únicamente es posible utilizarlo en un entorno CLI mediante una dinámica de preguntas y respuestas.  
Por consiguiente, procederemos a modificar el código de `mcphost` a fin de dotarlo de un comportamiento más programable.

### Fork de mcphost

Como ya se ha constatado, `mcphost` incorpora la funcionalidad de extraer metadata y ejecutar llamadas a funciones haciendo uso de MCP. Por lo tanto, se requieren los componentes encargados de invocar al LLM, gestionar el servidor MCP y administrar el historial de mensajes.

El resultado de extraer dichos componentes es la estructura `Runner` del siguiente paquete:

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

No se examinarán por separado las declaraciones internas de estos componentes, dado que sus nombres describen fielmente su cometido.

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

Con respecto a `mcpClients` y `tools` que se utilizan aquí, sírvase consultar [este archivo](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Dado que `provider` empleará el de ollama, sírvase consultar [este archivo](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

El componente principal es el método `Run`.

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

El código en sí ha sido compuesto reuniendo fragmentos de [este archivo](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Su contenido puede resumirse del siguiente modo:

1. Se envía la lista de herramientas junto con el prompt para solicitar su ejecución o la generación de una respuesta.
2. Si se genera una respuesta, se detiene la recursión y se retorna dicha respuesta.
3. Si el LLM emite una solicitud para ejecutar una herramienta, el host invoca al MCP Server.
4. Se añade la respuesta al historial y se retorna nuevamente al paso 1.

## Conclusión

> ¿Ya ha concluido?

En realidad, no hay mucho más que añadir. Este artículo fue redactado con el propósito de ofrecer una comprensión general del funcionamiento de un MCP Server. Espero que este texto haya resultado, aunque sea en pequeña medida, de utilidad para comprender la operación de un MCP host.
