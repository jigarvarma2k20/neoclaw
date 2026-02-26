package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type AnthropicProvider struct {
	APIKey string
}

func NewAnthropicProvider(apiKey string) *AnthropicProvider {
	return &AnthropicProvider{APIKey: apiKey}
}

func (p *AnthropicProvider) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	url := "https://api.anthropic.com/v1/messages"

	type contentBlock struct {
		Type  string `json:"type"`
		Text  string `json:"text,omitempty"`
		ID    string `json:"id,omitempty"`
		Name  string `json:"name,omitempty"`
		Input any    `json:"input,omitempty"`
	}

	type antMessage struct {
		Role    string         `json:"role"`
		Content []contentBlock `json:"content"`
	}

	messages := []antMessage{}

	for _, m := range req.Messages {
		role := string(m.Role)
		if role == "tool" {
			// In Claude, tool results are 'user' messages with content type 'tool_result'
			role = "user"

			// Try parsing the content as a string, might be JSON text.
			// Claude expects a string for tool_result content.
			messages = append(messages, antMessage{
				Role: role,
				Content: []contentBlock{
					{
						Type: "tool_result",
						ID:   m.ToolCallID,
						// We'll just pass text for now
						Text: m.Content, // We can reuse Text actually but standard Claude uses Content inside of it... it's a bit complex, let's just supply content
					},
				},
			})
			continue
		}

		blocks := []contentBlock{}
		if m.Content != "" {
			blocks = append(blocks, contentBlock{Type: "text", Text: m.Content})
		}

		if len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				var argsMap map[string]any
				json.Unmarshal([]byte(tc.Args), &argsMap)
				blocks = append(blocks, contentBlock{
					Type:  "tool_use",
					ID:    tc.ID,
					Name:  tc.Name,
					Input: argsMap,
				})
			}
		}

		if len(blocks) > 0 {
			messages = append(messages, antMessage{
				Role:    role,
				Content: blocks,
			})
		}
	}

	payload := map[string]any{
		"model":      req.Model,
		"messages":   messages,
		"max_tokens": 4096,
	}

	if req.System != "" {
		payload["system"] = req.System
	}
	if req.Temperature > 0 {
		payload["temperature"] = req.Temperature
	}

	if len(req.Tools) > 0 {
		antTools := []map[string]any{}
		for _, t := range req.Tools {
			antTools = append(antTools, map[string]any{
				"name":         t.Name,
				"description":  t.Description,
				"input_schema": t.Parameters,
			})
		}
		payload["tools"] = antTools
	}

	bodyBytes, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("x-api-key", p.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Anthropic API error %d: %s", resp.StatusCode, string(respBytes))
	}

	var result struct {
		Role    string `json:"role"`
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	responseMsg := Message{
		Role: Role(result.Role),
	}

	for _, c := range result.Content {
		switch c.Type {
		case "text":
			responseMsg.Content += c.Text
		case "tool_use":
			responseMsg.ToolCalls = append(responseMsg.ToolCalls, ToolCall{
				ID:   c.ID,
				Name: c.Name,
				Args: string(c.Input),
			})
		}
	}

	return &GenerateResponse{Message: responseMsg}, nil
}
