package core

import (
	"context"
	"fmt"
	"time"

	"github.com/jigarvarma2k20/neoclaw/memory"
	"github.com/jigarvarma2k20/neoclaw/platform"
)

// StartHeartbeat runs an infinite loop checking the database for due reminders.
func StartHeartbeat(ctx context.Context, store *memory.Store, msgHandler platform.Handler) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("\n[SYS] Heartbeat subsystem shutting down.")
			return
		case <-ticker.C:
			checkReminders(ctx, store, msgHandler)
		}
	}
}

func checkReminders(ctx context.Context, store *memory.Store, msgHandler platform.Handler) {
	dueTasks, err := store.GetDueReminders()
	if err != nil {
		fmt.Printf("[ERR] Heartbeat DB fetch error: %v\n", err)
		return
	}

	for _, task := range dueTasks {
		// 1. Handle recurrence or mark as reminded
		var bumpErr error
		if task.Recurrence != nil {
			dur, err := time.ParseDuration(*task.Recurrence)
			if err == nil {
				newDue := time.Now().UTC().Add(dur).Format(time.RFC3339)
				bumpErr = store.BumpTaskDueAt(task.ID, newDue)
			} else {
				fmt.Printf("[ERR] Invalid recurrence format '%s' for task %d: %v\n", *task.Recurrence, task.ID, err)
				bumpErr = store.MarkTaskReminded(task.ID)
			}
		} else {
			bumpErr = store.MarkTaskReminded(task.ID)
		}

		if bumpErr != nil {
			fmt.Printf("[ERR] Failed to process status for task %d: %v\n", task.ID, bumpErr)
			continue
		}

		// 2. Formulate a system trigger message for the LLM
		systemPrompt := fmt.Sprintf(`[SYSTEM_TRIGGER] A scheduled reminder has just triggered for the user.
Task ID: %d
Description: "%s"

You MUST reply to the user immediately to remind them about this. Be friendly and helpful. 
Do not mention this [SYSTEM_TRIGGER] text. Just tell them what they need to be reminded of.`, task.ID, task.Description)

		// Create a synthetic platform message
		triggerMsg := platform.Message{
			Platform:       task.Platform,
			ConversationID: task.ConversationID,
			Type:           platform.MsgText,
			Text:           systemPrompt,
		}

		fmt.Printf("[<3] Heartbeat triggered task %d for %s/%s\n", task.ID, task.Platform, task.ConversationID)

		// 3. Fire it into the main event loop
		// We run this in a goroutine so slow LLM calls don't block the next reminder checking
		go func(m platform.Message) {
			if err := msgHandler(ctx, m); err != nil {
				fmt.Printf("[ERR] Heartbeat handler error for task %d: %v\n", task.ID, err)
			}
		}(triggerMsg)
	}
}
