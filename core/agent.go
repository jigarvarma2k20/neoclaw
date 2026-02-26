package core

import (
	"context"
	"fmt"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/memory"
	"github.com/jigarvarma2k20/neoclaw/platform"
	"github.com/jigarvarma2k20/neoclaw/tools"
)

type Agent struct {
	llm   llm.Provider
	store *memory.Store
	model string
}

func NewAgent(provider llm.Provider, store *memory.Store, model string) *Agent {
	return &Agent{
		llm:   provider,
		store: store,
		model: model,
	}
}

// Run executes a chat turn for the given conversationID and input message
func (a *Agent) Run(ctx context.Context, msg platform.Message) (*platform.Message, error) {
	conversationID := msg.ConversationID
	inputText := msg.Text

	// 1. Save user input
	userMsg := llm.Message{Role: llm.RoleUser, Content: inputText}
	if err := a.store.SaveMessage(conversationID, userMsg); err != nil {
		return nil, fmt.Errorf("failed to save user message: %w", err)
	}

	// 2. Main loop for agent reasoning and tool usage
	for {
		// Fetch full conversation context
		messages, err := a.store.GetMessages(conversationID)
		if err != nil {
			return nil, fmt.Errorf("failed to get messages: %w", err)
		}

		req := llm.GenerateRequest{
			Messages: messages,
			Model:    a.model,
			Tools:    tools.GetAllDefinitions(),
			System:   "You are NeoClaw, a highly capable, efficient, and modular AI assistant. Your primary goal is to provide **direct, concise, and highly optimized answers**. Do NOT use filler phrases (like 'I apologize', 'Here is the response', or 'As an AI'). Just give the data, the code, or the direct answer to the user's query immediately. Format structured data cleanly using markdown.",
		}

		// 3. Call LLM
		fmt.Printf("[~] querying core...\n")
		resp, err := a.llm.Generate(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("llm generate error: %w", err)
		}

		// Save the assistant's message (which might contain tool calls or direct text)
		a.store.SaveMessage(conversationID, resp.Message)

		if len(resp.Message.ToolCalls) == 0 {
			// Final answer reached
			finalText := resp.Message.Content
			replyMsg := &platform.Message{
				ConversationID: conversationID,
				Type:           platform.MsgText,
				Text:           finalText,
			}

			return replyMsg, nil
		}

		// 4. Execute tool calls
		for _, tc := range resp.Message.ToolCalls {
			fmt.Printf("[>] sys.exec_tool(%s)\n      args: %s\n", tc.Name, tc.Args)
			toolResult := ""

			t, exists := tools.GetTool(tc.Name)
			if !exists {
				toolResult = fmt.Sprintf("Error: tool %s not found in registry", tc.Name)
			} else {
				toolCtx := context.WithValue(ctx, "conversation_id", conversationID)
				toolCtx = context.WithValue(toolCtx, "platform", msg.Platform)
				res, err := t.Execute(toolCtx, tc.Args)
				if err != nil {
					toolResult = fmt.Sprintf("Error executing tool %s: %s", tc.Name, err.Error())
				} else {
					toolResult = res
				}
			}

			// Add tool result to memory
			toolMsg := llm.Message{
				Role:       llm.RoleTool,
				Content:    toolResult,
				ToolCallID: tc.ID,
			}
			a.store.SaveMessage(conversationID, toolMsg)
			fmt.Printf("[<] sys.return(%s)\n", tc.Name)
		}
	}
}
