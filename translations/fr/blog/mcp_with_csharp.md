---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Comprendre sommairement le fonctionnement d'un MCP host
description: Cet article vise à faciliter la compréhension du protocole MCP d'Anthropic ainsi que du MCP host (mcphost) implémenté en Go.
language: fr
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Qu'est-ce que le MCP

Le [MCP](https://modelcontextprotocol.io/introduction) est un protocole développé par Anthropic pour Claude. Acronyme de Model Context Protocol, le MCP désigne un protocole permettant à un LLM de solliciter de manière proactive des actions ou des ressources externes. Puisque le MCP ne constitue littéralement qu'un protocole d'échange de requêtes et de réponses, la prise en charge du processus et de son exécution incombe au développeur.

### À propos du fonctionnement interne

Avant d'aborder le fonctionnement interne, il convient de s'attarder brièvement sur [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). À l'instar du MCP, Gemini Function Calling permet à un LLM d'invoquer de sa propre initiative des actions externes. L'on pourrait toutefois s'interroger sur la pertinence d'introduire ici la notion de Function Calling. Ce choix s'explique par le fait que Function Calling est antérieur au MCP et que, reposant pareillement sur le schéma OpenAPI, les deux mécanismes s'avèrent compatibles, ce qui laisse présumer une similitude dans leur fonctionnement respectif. La documentation de Gemini Function Calling étant comparativement plus détaillée, sa présentation s'avère dès lors particulièrement instructive.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Le déroulement général s'articule comme suit :

1. Les fonctions sont définies.
2. Les définitions de fonctions sont transmises à Gemini conjointement au prompt.
   1. « Transmettez le user prompt accompagné des function declarations au modèle. Celui-ci analyse la requête et détermine si un function call s'avérerait utile. Le cas échéant, il répond au moyen d'un objet JSON structuré. »
3. Lorsque cela s'avère nécessaire, Gemini sollicite un appel de fonction.
   1. L'appelant reçoit alors le nom ainsi que les paramètres requis pour l'appel de la fonction demandée par Gemini.
   2. L'appelant conserve la latitude de décider s'il procède ou non à l'exécution :
      1. Exécuter l'appel et retourner la valeur légitime obtenue ;
      2. Ne pas exécuter l'appel tout en retournant des données simulées comme si celui-ci avait eu lieu ;
      3. Ignorer purement et simplement la demande.
4. Au cours de ce processus, Gemini peut exécuter et solliciter plusieurs fonctions simultanément, ou encore effectuer un nouvel appel à la lumière des résultats d'une invocation précédente.
5. En définitive, le processus prend fin dès lors qu'une réponse structurée est produite.

Ce flux correspond globalement à la logique du MCP. Un fonctionnement similaire est d'ailleurs exposé dans le [tutoriel du MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms), et il en va de même pour les ollama tools.

Par ailleurs, un avantage notable réside dans le fait que ces trois outils, à savoir ollama tools, le MCP et Gemini Function Calling, partagent pour ainsi dire une structure de schéma identique, de sorte qu'une unique implémentation du MCP peut être réutilisée au sein de ces trois environnements.

Il convient toutefois de souligner un inconvénient commun à l'ensemble de ces solutions. Dans la mesure où l'exécution demeure tributaire du modèle, un dysfonctionnement de ce dernier peut entraîner une absence d'appel de fonction, des invocations aberrantes, voire des requêtes de type DOS à l'encontre du MCP server.

## Un MCP host en Go

### Le projet mcphost de mark3lab

Au sein de l'écosystème Go, l'organisation mark3lab développe le projet [mcphost](https://github.com/mark3labs/mcphost).

Son utilisation se révèle particulièrement simple.

```sh
go install github.com/mark3labs/mcphost@latest
```

Une fois l'installation achevée, créez le fichier `$HOME/.mcp.json` et renseignez-y le contenu suivant :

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

Exécutez ensuite l'outil avec un modèle ollama comme indiqué ci-dessous.  
Bien entendu, si nécessaire, téléchargez préalablement le modèle au moyen de la commande `ollama pull mistral-small`.

> En règle générale, Claude ou qwen2.5 sont recommandés, bien que je préconise actuellement mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Toutefois, cette méthode d'exécution restreint l'usage à un mode interactif de questions-réponses au sein de l'environnement CLI.  
Par conséquent, nous allons modifier le code source de `mcphost` afin de lui conférer un fonctionnement davantage programmable.

### Fork de mcphost

Comme nous l'avons déjà constaté, `mcphost` intègre des fonctionnalités permettant d'extraire les métadonnées via le MCP et d'invoquer des fonctions. Ainsi, trois composants s'avèrent indispensables : la logique d'appel au LLM, la gestion des MCP servers et le suivi de l'historique des messages.

Le type `Runner` du package suivant regroupe les éléments correspondants :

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

Nous n'examinerons pas en détail les déclarations internes de ces composants, celles-ci étant particulièrement explicites de par leur dénomination.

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

Concernant les paramètres `mcpClients` et `tools` employés ici, veuillez consulter [ce fichier](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Étant donné que nous utiliserons le `provider` d'ollama, veuillez vous référer à [ce fichier](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

L'élément central réside dans la méthode `Run`.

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

Le code proprement dit a été assemblé à partir d'extraits issus de [ce fichier](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Son fonctionnement se résume essentiellement aux étapes suivantes :

1. La liste des outils est transmise avec le prompt afin de solliciter soit une exécution d'outil, soit la génération d'une réponse.
2. Dès lors qu'une réponse est générée, la récursion s'interrompt et le résultat est retourné.
3. Si le LLM formule une demande d'exécution d'outil, l'hôte procède à l'appel du MCP Server.
4. La réponse est ajoutée à l'historique, puis le processus reprend à l'étape 1.

## Pour conclure

> Déjà terminé ?

À vrai dire, il n'y a pas davantage à développer. Cet article a été rédigé afin d'offrir un aperçu général du mode de fonctionnement d'un MCP Server. J'espère que ces explications vous auront modestement aidé à appréhender le mécanisme d'un MCP host.
