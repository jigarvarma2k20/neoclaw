package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type ZaiProvider struct {
	APIKey string
}

func NewZaiProvider(apiKey string) *ZaiProvider {
	return &ZaiProvider{APIKey: apiKey}
}

func (p *ZaiProvider) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	// Z.AI API is OpenAI compatible
	url := "https://api.z.ai/api/paas/v4/chat/completions"

	type oaMessage struct {
		Role       string `json:"role"`
		Content    string `json:"content"`
		ToolCalls  any    `json:"tool_calls,omitempty"`
		ToolCallID string `json:"tool_call_id,omitempty"`
	}

	messages := []oaMessage{}
	if req.System != "" {
		messages = append(messages, oaMessage{Role: "system", Content: req.System})
	}

	for _, m := range req.Messages {
		msg := oaMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		if len(m.ToolCalls) > 0 {
			type funcCall struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}
			type tCall struct {
				ID       string   `json:"id"`
				Type     string   `json:"type"`
				Function funcCall `json:"function"`
			}
			tCalls := []tCall{}
			for _, tc := range m.ToolCalls {
				tCalls = append(tCalls, tCall{
					ID:   tc.ID,
					Type: "function",
					Function: funcCall{
						Name:      tc.Name,
						Arguments: tc.Args,
					},
				})
			}
			msg.ToolCalls = tCalls
		}
		messages = append(messages, msg)
	}

	payload := map[string]any{
		"model":       req.Model,
		"messages":    messages,
		"temperature": req.Temperature,
		"thinking": map[string]any{
			"type": "enabled",
		},
	}

	if len(req.Tools) > 0 {
		oaTools := []map[string]any{}
		for _, t := range req.Tools {
			oaTools = append(oaTools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.Parameters,
				},
			})
		}
		payload["tools"] = oaTools
	}

	bodyBytes, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Z.AI API error %d: %s", resp.StatusCode, string(respBytes))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Role      string `json:"role"`
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("no choices returned")
	}

	m := result.Choices[0].Message
	responseMsg := Message{
		Role:    Role(m.Role),
		Content: m.Content,
	}

	for _, tc := range m.ToolCalls {
		responseMsg.ToolCalls = append(responseMsg.ToolCalls, ToolCall{
			ID:   tc.ID,
			Name: tc.Function.Name,
			Args: tc.Function.Arguments,
		})
	}

	return &GenerateResponse{Message: responseMsg}, nil
}
