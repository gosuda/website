---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Compreendendo Brevemente o MCP host
description: Este artigo visa auxiliar na compreensão do protocolo MCP da Anthropic e do MCP host (mcphost) implementado em Go.
language: pt
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## O que é o MCP

O [MCP](https://modelcontextprotocol.io/introduction) é um protocolo desenvolvido pela Anthropic para o claude. MCP é a sigla para Model Context Protocol e constitui um protocolo que permite a um LLM solicitar ativamente ações ou recursos externos. Como o MCP é literalmente apenas um protocolo que troca requisições e respostas, o processo e a execução correspondentes devem ser implementados pelo desenvolvedor.

### Sobre o funcionamento interno

Antes de explicar o funcionamento interno, faremos uma breve abordagem ao [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Assim como o MCP, o Gemini Function Calling permite que o LLM invoque ativamente ações externas. Pode-se questionar por que o Function Calling foi trazido a esta discussão. A razão para incluí-lo reside no fato de que o Function Calling surgiu antes do MCP e, por ambos utilizarem o esquema OpenAPI, tornam-se compatíveis, o que permite inferir que seus funcionamentos são análogos. Dessa forma, como a documentação do Gemini Function Calling é relativamente mais detalhada, julgou-se pertinente apresentá-la para auxiliar na compreensão.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

O fluxo geral é o seguinte.

1. Definem-se as funções.
2. Envia-se a definição das funções ao Gemini juntamente com o prompt.
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Caso seja necessário, o Gemini solicita a invocação da função.
   1. Se o Gemini julgar necessário, o chamador recebe o nome e os parâmetros para a invocação da função.
   2. O chamador pode decidir se executará ou não a função.
      1. Invocá-la e retornar o valor legítimo
      2. Não invocá-la e retornar dados simulando que foi invocada
      3. Simplesmente ignorá-la
4. No decorrer do processo acima, o Gemini executa e solicita ações como invocar múltiplas funções simultaneamente ou realizar novas invocações após analisar o resultado de uma chamada anterior.
5. Como resultado, o fluxo é encerrado quando uma resposta estruturada é produzida.

Esse fluxo, de modo geral, converge com o do MCP. Isso também é descrito de forma semelhante no [tutorial do MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). O mesmo se aplica às ollama tools.

E, muito afortunadamente, essas três ferramentas (ollama tools, MCP e Gemini Function Calling) praticamente compartilham a mesma estrutura de esquema, de modo que, implementando apenas o MCP, é possível utilizá-lo em todas as três.

Ademais, existe uma desvantagem compartilhada por todas elas. Como, em última instância, é o modelo quem realiza a execução, caso o modelo utilizado esteja em condições inadequadas, podem ocorrer falhas de funcionamento, tais como não invocar a função, invocá-la de maneira anômala ou até mesmo desferir um ataque DOS contra o servidor MCP.

## MCP host em Go

### mcphost da mark3lab

Em Go, existe o [mcphost](https://github.com/mark3labs/mcphost), desenvolvido pela organização mark3lab.

Sua utilização é extremamente simples.

```sh
go install github.com/mark3labs/mcphost@latest
```

Após a instalação, cria-se o arquivo `$HOME/.mcp.json` com o seguinte conteúdo.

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

Em seguida, executa-se com um modelo do ollama conforme abaixo.  
Naturalmente, antes disso, caso necessário, deve-se obter o modelo mediante `ollama pull mistral-small`.

> Por padrão, recomenda-se claude ou qwen2.5, porém, no momento, recomendo mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Entretanto, ao executá-lo dessa forma, sua utilização restringe-se ao formato de perguntas e respostas no ambiente CLI.  
Por essa razão, modificaremos o código deste `mcphost` para que ele possa operar de maneira mais programável.

### Fork do mcphost

Conforme já verificado, o `mcphost` inclui funcionalidades que utilizam o MCP para extrair metadados e invocar funções. Portanto, são necessários os componentes responsáveis por invocar o LLM, gerenciar os servidores MCP e administrar o histórico de mensagens.

O resultado da extração dessas partes é o `Runner` do pacote a seguir.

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

Não analisaremos separadamente as declarações internas dessas partes. Contudo, elas são praticamente autoexplicativas pelos próprios nomes.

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

Quanto aos parâmetros `mcpClients` e `tools` que serão utilizados aqui, consulte [o referido arquivo](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Como será utilizado o `provider` do ollama, consulte [o referido arquivo](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

O elemento principal é o método `Run`.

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

O código em si foi recomposto a partir de trechos do [referido arquivo](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

O conteúdo resume-se aproximadamente ao seguinte.

1. Envia-se a lista de ferramentas juntamente com o prompt, solicitando a execução ou a geração de uma resposta.
2. Caso a resposta seja gerada, interrompe-se a recursão e realiza-se o retorno.
3. Caso o LLM registre uma solicitação de execução de ferramenta, o host invoca o MCP Server.
4. Adiciona-se a resposta ao histórico e retorna-se novamente ao passo 1.

## Considerações finais

> Já terminou?

Na verdade, não há muito mais a acrescentar. Este artigo foi escrito com o intuito de oferecer uma compreensão aproximada de como o MCP Server opera. Espera-se que este texto tenha contribuído, ainda que modestamente, para a compreensão do funcionamento do MCP host.
