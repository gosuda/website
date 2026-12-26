---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: Próba zrozumienia MCP host
description: Artykuł ułatwiający zrozumienie protokołu MCP opracowanego przez Anthropic oraz implementacji MCP host (mcphost) w języku Go.
language: pl
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## Czym jest MCP

[MCP](https://modelcontextprotocol.io/introduction) jest protokołem opracowanym przez firmę Anthropic na potrzeby modelu Claude. MCP stanowi akronim od Model Context Protocol i jest protokołem umożliwiającym modelom LLM aktywne żądanie wykonania zewnętrznych operacji lub dostępu do zasobów. Ponieważ MCP jest w sensie ścisłym jedynie protokołem służącym do wymiany żądań i odpowiedzi, odpowiedzialność za obsługę tego procesu oraz realizację samych operacji spoczywa na programiście.

### Mechanizm działania wewnętrznego

Przed przystąpieniem do opisu mechanizmu działania wewnętrznego należy krótko omówić [Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling). Podobnie jak MCP, Gemini Function Calling umożliwia modelowi LLM inicjowanie wywołań zewnętrznych operacji. Może pojawić się pytanie, dlaczego przywołano właśnie mechanizm Function Calling. Został on przytoczony ze względu na to, iż powstał wcześniej niż MCP oraz charakteryzuje się kompatybilnością poprzez wykorzystanie tego samego schematu OpenAPI, co pozwala domniemywać podobieństwo ich działania. Z tego względu bardziej szczegółowa dokumentacja Gemini Function Calling może okazać się pomocna w niniejszym omówieniu.

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

Ogólny przebieg procesu przedstawia się następująco:

1. Definiuje się funkcję.
2. Definicję funkcji przesyła się do Gemini wraz z promptem.
   1. „Należy przesłać prompt użytkownika wraz z deklaracją lub deklaracjami funkcji do modelu. Analizuje on żądanie i określa, czy wywołanie funkcji będzie pomocne. Jeśli tak, zwraca odpowiedź w postaci ustrukturyzowanego obiektu JSON”.
3. W razie potrzeby Gemini żąda wywołania funkcji.
   1. W razie potrzeby strona wywołująca otrzymuje od Gemini nazwę oraz parametry niezbędne do wywołania funkcji.
   2. Strona wywołująca może zdecydować, czy wykonać wywołanie, czy też nie:
      1. wywołać funkcję i zwrócić rzeczywistą wartość,
      2. nie wywoływać funkcji i zwrócić dane symulujące wynik jej wywołania,
      3. zignorować żądanie.
4. W ramach powyższego procesu Gemini wykonuje oraz zleca takie działania, jak jednoczesne wywołanie wielu funkcji lub ponowne wywołanie funkcji na podstawie wyników poprzedniego wywołania.
5. W rezultacie proces kończy się po wygenerowaniu uporządkowanej odpowiedzi.

Powyższy przepływ jest zasadniczo spójny z architekturą MCP. W podobny sposób zagadnienie to zostało przedstawione w [samouczku MCP](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms). Analogiczne założenia obowiązują również w przypadku ollama tools.

Co szczególnie korzystne, te trzy rozwiązania (ollama tools, MCP oraz Gemini Function Calling) w praktyce współdzielą strukturę schematu, dzięki czemu pojedyncza implementacja MCP może być wykorzystywana we wszystkich trzech środowiskach.

Należy jednak zwrócić uwagę na wspólną wadę wszystkich tych rozwiązań. Ponieważ procesem steruje ostatecznie sam model, w przypadku gdy wykorzystywany model funkcjonuje nieprawidłowo, może dochodzić do błędnego zachowania, takiego jak zaniechanie wywołania funkcji, generowanie nieprawidłowych wywołań, a nawet wywołanie ataku typu DOS na serwer MCP.

## MCP host w języku Go

### mark3lab's mcphost

W ekosystemie języka Go dostępne jest narzędzie [mcphost](https://github.com/mark3labs/mcphost), rozwijane przez organizację mark3lab.

Sposób użycia jest niezwykle prosty.

```sh
go install github.com/mark3labs/mcphost@latest
```

Po instalacji należy utworzyć plik `$HOME/.mcp.json` i umieścić w nim następującą zawartość.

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

Następnie narzędzie uruchamia się z wykorzystaniem modelu ollama w następujący sposób.  
Oczywiście, jeżeli zachodzi taka potrzeba, należy uprzednio pobrać model za pomocą polecenia `ollama pull mistral-small`.

> Zasadniczo zaleca się modele Claude lub qwen2.5, jednak obecnie rekomenduję model mistral-small.

```sh
mcphost -m ollama:mistral-small
```

Uruchomienie w tej postaci pozwala jednak wyłącznie na korzystanie z narzędzia w trybie pytań i odpowiedzi w środowisku CLI.  
Z tego względu dokonamy modyfikacji kodu `mcphost`, aby umożliwić jego bardziej programowalne działanie.

### Fork repozytorium mcphost

Jak już stwierdzono, `mcphost` zawiera funkcjonalność wykorzystującą MCP do ekstrakcji metadanych oraz wywoływania funkcji. W związku z tym niezbędne są komponenty odpowiedzialne za wywoływanie modelu LLM, obsługę serwera MCP oraz zarządzanie historią wiadomości.

Poniższa struktura `Runner` z następującego pakietu stanowi wyodrębnienie właśnie tych komponentów.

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

Szczegółowa analiza wewnętrznych deklaracji tych elementów zostanie pominięta, ponieważ ich nazwy są w dużym stopniu samoopisujące.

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

W odniesieniu do wykorzystywanych tutaj obiektów `mcpClients` oraz `tools` należy zapoznać się z [tym plikiem](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go).  
Ponieważ jako `provider` zostanie użyta implementacja dla ollama, należy zapoznać się z [tym plikiem](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go).

Najważniejszym elementem jest metoda `Run`.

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

Sam kod został skomponowany na podstawie fragmentów pochodzących z [tego pliku](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go).

Logika działania przedstawia się w ogólnym zarysie następująco:

1. Przesyła się listę narzędzi wraz z promptem, żądając decyzji o ich uruchomieniu lub wygenerowania odpowiedzi.
2. Po wygenerowaniu odpowiedzi rekurencja zostaje zatrzymana, a wynik jest zwracany.
3. Jeżeli model LLM zgłosi żądanie wykonania narzędzia, host wywołuje odpowiedni MCP Server.
4. Odpowiedź zostaje dodana do historii, po czym następuje powrót do kroku 1.

## Podsumowanie

> Czy to już koniec?

W istocie nie ma tu wiele więcej do dodania. Niniejszy artykuł został napisany w celu ułatwienia ogólnego zrozumienia sposobu działania serwera MCP. Wyrażam nadzieję, że tekst ten okaże się choć w niewielkim stopniu pomocny w zrozumieniu funkcjonowania MCP host.