package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/memory"
)

type TaskTool struct {
	Store *memory.Store
}

func (t *TaskTool) Definition() llm.ToolDef {
	return llm.ToolDef{
		Name:        "task_tool",
		Description: "Manage user tasks and reminders. 'action' can be 'add', 'list', or 'complete'. 'due_at' must be an ISO8601 string (UTC) if scheduling a reminder.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"add", "list", "complete", "delete", "update"},
					"description": "What to do: add, list, complete, delete, or update a task.",
				},
				"description": map[string]string{
					"type":        "string",
					"description": "The task text (required for 'add')",
				},
				"due_at": map[string]string{
					"type":        "string",
					"description": "Optional ISO8601 timestamp (UTC) for when to remind the user (e.g. '2026-02-25T11:45:00Z')",
				},
				"recurrence": map[string]string{
					"type":        "string",
					"description": "Optional duration string (e.g. '30s', '5m', '1h', '24h') if this task should repeat after triggering",
				},
				"task_id": map[string]string{
					"type":        "string",
					"description": "The numeric ID of the task (required for 'complete', 'delete', 'update')",
				},
			},
			"required": []string{"action"},
		},
	}
}

func (t *TaskTool) Execute(ctx context.Context, args string) (string, error) {
	if t.Store == nil {
		return "", fmt.Errorf("task_tool is missing database store reference")
	}

	var params struct {
		Action      string  `json:"action"`
		Description string  `json:"description"`
		DueAt       *string `json:"due_at"`
		Recurrence  *string `json:"recurrence"`
		TaskID      string  `json:"task_id"`
	}

	if err := json.Unmarshal([]byte(args), &params); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}

	convID, ok1 := ctx.Value("conversation_id").(string)
	plat, ok2 := ctx.Value("platform").(string)
	if !ok1 || !ok2 {
		return "", fmt.Errorf("missing conversation context")
	}

	switch params.Action {
	case "add":
		if params.Description == "" {
			return "", fmt.Errorf("description is required for 'add'")
		}

		// If they set recurrence but not a starting due date, compute it based on Now()
		if params.DueAt == nil && params.Recurrence != nil {
			dur, err := time.ParseDuration(*params.Recurrence)
			if err != nil {
				return "", fmt.Errorf("invalid recurrence duration map '%s': %w", *params.Recurrence, err)
			}
			now := time.Now().UTC().Add(dur).Format(time.RFC3339)
			params.DueAt = &now
		}

		id, err := t.Store.AddTask(convID, plat, params.Description, params.DueAt, params.Recurrence)
		if err != nil {
			return "", fmt.Errorf("db error: %w", err)
		}
		res := fmt.Sprintf("Added task ID %d: '%s'", id, params.Description)
		if params.DueAt != nil {
			res += fmt.Sprintf(" (Reminder set for %s)", *params.DueAt)
		}
		if params.Recurrence != nil {
			res += fmt.Sprintf(" (Repeats every %s)", *params.Recurrence)
		}
		return res, nil

	case "list":
		tasks, err := t.Store.ListPendingTasks(convID)
		if err != nil {
			return "", fmt.Errorf("db error: %w", err)
		}
		if len(tasks) == 0 {
			return "No pending tasks found.", nil
		}
		var sb strings.Builder
		sb.WriteString("Pending tasks:\n")
		for _, task := range tasks {
			due := "No due date"
			if task.DueAt != nil {
				due = *task.DueAt
			}
			rec := ""
			if task.Recurrence != nil {
				rec = fmt.Sprintf(" [Repeats: %s]", *task.Recurrence)
			}
			sb.WriteString(fmt.Sprintf("[%d] %s (Due: %s)%s\n", task.ID, task.Description, due, rec))
		}
		return sb.String(), nil

	case "complete":
		if params.TaskID == "" {
			return "", fmt.Errorf("task_id is required for 'complete'")
		}
		id, err := strconv.ParseInt(params.TaskID, 10, 64)
		if err != nil {
			return "", fmt.Errorf("invalid task_id: %w", err)
		}
		err = t.Store.CompleteTask(id)
		if err != nil {
			return "", fmt.Errorf("db error: %w", err)
		}
		return fmt.Sprintf("Successfully marked task ID %d as completed.", id), nil

	case "delete":
		if params.TaskID == "" {
			return "", fmt.Errorf("task_id is required for 'delete'")
		}
		id, err := strconv.ParseInt(params.TaskID, 10, 64)
		if err != nil {
			return "", fmt.Errorf("invalid task_id: %w", err)
		}
		err = t.Store.DeleteTask(id)
		if err != nil {
			return "", fmt.Errorf("db error: %w", err)
		}
		return fmt.Sprintf("Successfully deleted task ID %d.", id), nil

	case "update":
		if params.TaskID == "" || params.Description == "" {
			return "", fmt.Errorf("task_id and description are required for 'update'")
		}
		id, err := strconv.ParseInt(params.TaskID, 10, 64)
		if err != nil {
			return "", fmt.Errorf("invalid task_id: %w", err)
		}
		err = t.Store.UpdateTask(id, params.Description, params.DueAt, params.Recurrence)
		if err != nil {
			return "", fmt.Errorf("db error: %w", err)
		}
		res := fmt.Sprintf("Successfully updated task ID %d.", id)
		if params.DueAt != nil {
			res += fmt.Sprintf(" (Reminder set for %s)", *params.DueAt)
		}
		if params.Recurrence != nil {
			res += fmt.Sprintf(" (Repeats every %s)", *params.Recurrence)
		}
		return res, nil

	default:
		return "", fmt.Errorf("unknown action '%s'", params.Action)
	}
}

// Ensure it implements the tool interface, but we won't auto-register it
// via init() because it needs the `*memory.Store` injected into it at startup.
