package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type GeminiProvider struct {
	APIKey string
}

func NewGeminiProvider(apiKey string) *GeminiProvider {
	return &GeminiProvider{APIKey: apiKey}
}

func (p *GeminiProvider) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", req.Model, p.APIKey)

	type part struct {
		Text             string `json:"text,omitempty"`
		FunctionCall     any    `json:"functionCall,omitempty"`
		FunctionResponse any    `json:"functionResponse,omitempty"`
		ThoughtSignature string `json:"thoughtSignature,omitempty"`
	}

	type content struct {
		Role  string `json:"role"`
		Parts []part `json:"parts"`
	}

	contents := []content{}

	for _, m := range req.Messages {
		role := string(m.Role)
		if role == "assistant" {
			role = "model"
		}
		if role == "tool" {
			role = "function"
		}

		c := content{Role: role}

		if role == "function" {
			var respMap map[string]any
			err := json.Unmarshal([]byte(m.Content), &respMap)
			if err != nil {
				// Fallback to simple map if content isn't a map
				respMap = map[string]any{"result": m.Content}
			}
			c.Parts = append(c.Parts, part{
				FunctionResponse: map[string]any{
					"name":     m.ToolCallID,
					"response": respMap,
				},
			})
		} else {
			if m.Content != "" {
				c.Parts = append(c.Parts, part{Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				var argsMap map[string]any
				json.Unmarshal([]byte(tc.Args), &argsMap)
				c.Parts = append(c.Parts, part{
					FunctionCall: map[string]any{
						"name": tc.Name,
						"args": argsMap,
					},
					ThoughtSignature: tc.ThoughtSignature,
				})
			}
		}

		contents = append(contents, c)
	}

	payload := map[string]any{
		"contents": contents,
	}

	if req.System != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": req.System}},
		}
	}

	if len(req.Tools) > 0 {
		funcs := []map[string]any{}
		for _, t := range req.Tools {
			funcs = append(funcs, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.Parameters,
			})
		}
		payload["tools"] = []map[string]any{
			{"functionDeclarations": funcs},
		}
	}

	bodyBytes, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Gemini API error %d: %s", resp.StatusCode, string(respBytes))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Role  string `json:"role"`
				Parts []struct {
					Text         string `json:"text"`
					FunctionCall struct {
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
					ThoughtSignature string `json:"thoughtSignature"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if len(result.Candidates) == 0 {
		return nil, fmt.Errorf("no candidates returned")
	}

	outPart := result.Candidates[0].Content
	responseMsg := Message{
		Role: RoleAssistant,
	}

	for _, pt := range outPart.Parts {
		if pt.Text != "" {
			responseMsg.Content += pt.Text
		}
		if pt.FunctionCall.Name != "" {
			responseMsg.ToolCalls = append(responseMsg.ToolCalls, ToolCall{
				ID:               pt.FunctionCall.Name, // Gemini uses name as ID effectively for mapping back, though it's loose
				Name:             pt.FunctionCall.Name,
				Args:             string(pt.FunctionCall.Args),
				ThoughtSignature: pt.ThoughtSignature,
			})
		}
	}

	return &GenerateResponse{Message: responseMsg}, nil
}
