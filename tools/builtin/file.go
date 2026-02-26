package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/tools"
)

type FileTool struct{}

// Ensure the tool is registered during startup when imported
func init() {
	tools.Register(&FileTool{})
}

func (t *FileTool) Definition() llm.ToolDef {
	return llm.ToolDef{
		Name:        "file_tool",
		Description: "Read from or write to a local file. Action must be either 'read' or 'write'.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{"read", "write"},
				},
				"path": map[string]string{
					"type":        "string",
					"description": "Absolute or relative file path.",
				},
				"content": map[string]string{
					"type":        "string",
					"description": "Content to write (only required for 'write' action).",
				},
			},
			"required": []string{"action", "path"},
		},
	}
}

func (t *FileTool) Execute(ctx context.Context, args string) (string, error) {
	var params struct {
		Action  string `json:"action"`
		Path    string `json:"path"`
		Content string `json:"content"`
	}

	if err := json.Unmarshal([]byte(args), &params); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}

	switch params.Action {
	case "read":
		b, err := os.ReadFile(params.Path)
		if err != nil {
			return "", err
		}
		return string(b), nil
	case "write":
		err := os.WriteFile(params.Path, []byte(params.Content), 0644)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Successfully wrote %d bytes to %s", len(params.Content), params.Path), nil
	default:
		return "", fmt.Errorf("unknown action '%s', must be read or write", params.Action)
	}
}
