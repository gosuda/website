---
id: a1fad13de24c90924cfa9e25e9f986cb
author: snowmerak
title: MCP hostを少し理解してみる
description: AnthropicのMCPプロトコルとGoで実装されたMCPホスト（mcphost）の理解を助ける記事です。
language: ja
date: 2025-04-08T00:59:42.416582136Z
path: /blog/posts/a-little-understanding-of-mcp-host-zb952aae0
category: ai
---

## MCPとは何ですか

[MCP](https://modelcontextprotocol.io/introduction)とは、Anthropicにおいてclaudeのために開発されたプロトコルです。MCPはModel Context Protocolの略称であり、LLMが能動的に外部へ動作やリソースを要求できるようにするプロトコルです。MCPは文字通り要求と応答をやり取りするプロトコルに過ぎないため、その過程および実行は開発者が実装する必要があります。

### 内部動作について

内部動作について説明する前に、[Gemini Function Calling](https://ai.google.dev/gemini-api/docs/function-calling)について確認しておきます。Gemini Function CallingもMCPと同様に、LLMが主導的に外部の動作を呼び出せるようにします。では、なぜあえてFunction Callingを取り上げたのか疑問に思われるかもしれません。あえて取り上げた理由は、Function CallingがMCPよりも先に登場しており、同様にOpenAPIスキーマを利用するという点で互換性があるため、相互の動作が類似していると推測したからです。そのため、比較的Gemini Function Callingの説明のほうがより詳細であり、参考になると考えて取り上げました。

![FunctionCalling](/assets/images/mcp_with_csharp/function-calling-overview.png)

全体的な流れは以下のとおりです。

1. 関数を定義します。
2. プロンプトと共に関数定義をGeminiへ送信します。
   1. "Send user prompt along with the function declaration(s) to the model. It analyzes the request and determines if a function call would be helpful. If so, it responds with a structured JSON object."
3. Geminiが必要と判断した場合、関数呼び出しを要求します。
   1. Geminiが必要とした場合、関数呼び出しのための名前とパラメーターが呼び出し元に渡されます。
   2. 呼び出し元は実行するか否かを決定できます。
      1. 呼び出して正当な値を返すか
      2. 呼び出さずに呼び出したかのようにデータを返すか
      3. そのまま無視するか
4. Geminiは上記の過程において、一度に複数の関数を呼び出したり、関数呼び出し後の結果を見て再度呼び出したりするなどの動作を実行および要求します。
5. 結果として整えられた回答が出力されると終了します。

この流れは一般的にMCPと軌を一にします。これは[MCPのチュートリアル](https://modelcontextprotocol.io/tutorials/building-mcp-with-llms)においても同様に説明されています。これはollama toolsも同様です。

そして非常に幸いなことに、これら3つのツール、すなわちollama tools、MCP、Gemini Function Callingはスキーマ構造が共有されているに等しいため、MCPを1つ実装するだけで3箇所すべてで利用できる可能性があります。

また、すべてに共通する欠点も存在します。結局のところモデルが実行を行うため、使用しているモデルの状態が良くない場合、関数を呼び出さない、不適切に呼び出す、あるいはMCPサーバーへDOSを発生させるなどの誤動作を起こす可能性があります。

## GoによるMCPホスト

### mark3lab's mcphost

Goにはmark3labという組織が開発中の[mcphost](https://github.com/mark3labs/mcphost)があります。

使用方法は非常に簡単です。

```sh
go install github.com/mark3labs/mcphost@latest
```

インストール後、`$HOME/.mcp.json`ファイルを作成し、以下のように記述します。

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

そして以下のようにollamaモデルで実行します。  
もちろん、その前に必要であれば`ollama pull mistral-small`でモデルを取得します。

> 基本的にはclaudeやqwen2.5を推奨しますが、現時点ではmistral-smallを推奨します。

```sh
mcphost -m ollama:mistral-small
```

ただし、このように実行すると、CLI環境で質疑応答形式でのみ使用できます。  
そのため、本稿ではこの`mcphost`のコードを修正し、よりプログラマブルに動作するように変更してみます。

### mcphostのフォーク

すでに確認したとおり、`mcphost`にはMCPを活用してメタデータを抽出し、関数を呼び出す機能が含まれています。したがって、llmを呼び出す部分、mcpサーバーを扱う部分、メッセージ履歴を管理する部分が必要です。

該当する部分を抽出したものが、次のパッケージの`Runner`です。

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

該当部分の内部宣言については別途確認しません。ただし、ほぼ名称のとおりです。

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

ここで使用される`mcpClients`と`tools`については、[該当ファイル](https://github.com/snowmerak/mcphost/blob/main/internal/runner/from.go)をご確認ください。  
`provider`はollamaのものを使用するため、[該当ファイル](https://github.com/snowmerak/mcphost/blob/main/pkg/llm/ollama/provider.go)をご確認ください。

中核となるのは`Run`メソッドです。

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

コード自体は[該当ファイル](https://github.com/snowmerak/mcphost/blob/main/cmd/mcp.go)の一部のコードを組み合わせたものです。

内容はおおむね以下のとおりです。

1. プロンプトと共にツール一覧を送信し、実行の可否、あるいは応答の生成を要求します。
2. 応答が生成されると再帰を停止して返却します。
3. LLMがツール実行要求を残した場合、ホスト側ではMCP Serverを呼び出します。
4. 応答を履歴に追加して再び1番に戻ります。

## 終わりに

> もう終わりですか。

実のところ、語るべき内容はそれほど多くありません。おおまかにMCP Serverがどのように動作するのかについての理解を助けるために執筆された記事です。本記事が皆様にとって、少しでもMCP hostの動作を理解する一助となれば幸いです。
