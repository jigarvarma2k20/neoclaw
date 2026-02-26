package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/tools"
)

type BrowseTool struct{}

func init() {
	tools.Register(&BrowseTool{})
}

func (t *BrowseTool) Definition() llm.ToolDef {
	return llm.ToolDef{
		Name:        "browse_tool",
		Description: "Perform a basic HTTP GET request to scrape a webpage or API.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]string{
					"type":        "string",
					"description": "The URL to fetch, e.g. 'https://example.com'",
				},
			},
			"required": []string{"url"},
		},
	}
}

func (t *BrowseTool) Execute(ctx context.Context, args string) (string, error) {
	var params struct {
		URL string `json:"url"`
	}

	if err := json.Unmarshal([]byte(args), &params); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, "GET", params.URL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "NeoClaw-Modular-Assistant/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	var result strings.Builder
	result.WriteString(fmt.Sprintf("HTTP Status: %s\n", resp.Status))

	result.WriteString("Headers:\n")
	for k, v := range resp.Header {
		result.WriteString(fmt.Sprintf("  %s: %s\n", k, strings.Join(v, ", ")))
	}
	result.WriteString("\nBody:\n")

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil && err != io.EOF {
		result.WriteString(fmt.Sprintf("[Error reading body: %v]\n", err))
	} else if len(bodyBytes) > 0 {
		text := string(bodyBytes)

		// Truncate if too long to prevent overflowing LLM context
		maxLen := 15000
		if len(text) > maxLen {
			text = text[:maxLen] + "\n...[truncated for length]..."
		}

		if strings.Contains(text, "<html") || strings.Contains(text, "<body") {
			result.WriteString(fmt.Sprintf("Note: returning raw HTML/Text. Contains %d bytes.\n\n", len(text)))
		}

		result.WriteString(text)
	} else {
		result.WriteString("[Empty Response Body]")
	}

	// Even if it's a 400+ status, return the string payload as "success" so the LLM gets to read the body and headers.
	// If we return it as a Go error, the Agent loop abstracts it as "Error executing tool...", and the LLM loses the rich context.
	return result.String(), nil
}
