package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/tools"
)

type ExecTool struct{}

func init() {
	tools.Register(&ExecTool{})
}

func (t *ExecTool) Definition() llm.ToolDef {
	return llm.ToolDef{
		Name:        "exec_tool",
		Description: "Execute a shell command. Use this carefully as it has full system access.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]string{
					"type":        "string",
					"description": "The shell command to execute. CAUTION: Destructive commands, disk formatting, and encoded payloads are blocked.",
				},
			},
			"required": []string{"command"},
		},
	}
}

func (t *ExecTool) Execute(ctx context.Context, args string) (string, error) {
	var params struct {
		Command string `json:"command"`
	}

	if err := json.Unmarshal([]byte(args), &params); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}

	// Basic security check: prevent obviously dangerous commands
	dangerousPatterns := []string{
		`rm\s+-r?[fF]?\s+(/|/\*|\*)`, // Block rm -rf / and rm -rf *
		`mkfs`,                       // Block formatting
		`dd\s+if=`,                   // Block raw disk cloning
		`>\s*/dev/[s|h]d[a-z]`,       // Block writing directly to disks
		`\bbase64\b.*\bdecode\b`,     // Block base64 decoding pipelines to prevent obfuscation
		`\beval\b`,                   // Block eval (often used with encoded strings)
		`\bcurl\b.*\b\|\s*bash`,      // Block curl | bash scripts
		`\bwget\b.*\b\|\s*bash`,      // Block wget | bash scripts
	}

	cmdStr := strings.ToLower(params.Command)
	for _, pattern := range dangerousPatterns {
		matched, _ := regexp.MatchString(pattern, cmdStr)
		if matched {
			return "", fmt.Errorf("security violation: command matches blocked pattern '%s'", pattern)
		}
	}

	// 1-minute timeout to avoid infinite hangs
	timeoutCtx, cancel := context.WithTimeout(ctx, 1*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(timeoutCtx, "sh", "-c", params.Command)
	out, err := cmd.CombinedOutput()

	result := string(out)
	if err != nil {
		result += fmt.Sprintf("\nError: %v", err)
	}

	if result == "" {
		result = "Command executed successfully without output."
	}

	return result, nil
}
