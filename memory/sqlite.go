package memory

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/jigarvarma2k20/neoclaw/llm"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	db *sql.DB
}

func NewStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite db: %w", err)
	}

	if err := initSchema(db); err != nil {
		return nil, fmt.Errorf("failed to init schema: %w", err)
	}

	return &Store{db: db}, nil
}

func initSchema(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS conversations (
			id TEXT PRIMARY KEY,
			title TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			conversation_id TEXT,
			role TEXT,
			content TEXT,
			tool_calls TEXT,
			tool_call_id TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(conversation_id) REFERENCES conversations(id)
		);`,
		`CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			conversation_id TEXT,
			platform TEXT,
			description TEXT,
			status TEXT DEFAULT 'pending',
			due_at DATETIME,
			is_reminded BOOLEAN DEFAULT 0,
			recurrence TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(conversation_id) REFERENCES conversations(id)
		);`,
		`ALTER TABLE tasks ADD COLUMN recurrence TEXT;`,
	}

	for _, q := range queries {
		// We purposefully ignore errors on ALTER TABLE as it may already exist
		db.Exec(q)
	}
	return nil
}

func (s *Store) SaveMessage(conversationID string, msg llm.Message) error {
	// Ensure conversation exists
	var exists bool
	err := s.db.QueryRow(`SELECT 1 FROM conversations WHERE id = ?`, conversationID).Scan(&exists)
	if err == sql.ErrNoRows {
		_, err = s.db.Exec(`INSERT INTO conversations (id, title) VALUES (?, ?)`, conversationID, "New Conversation")
		if err != nil {
			return fmt.Errorf("failed to create conversation: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("error checking conversation: %w", err)
	}

	var toolCallsJSON string
	if len(msg.ToolCalls) > 0 {
		b, err := json.Marshal(msg.ToolCalls)
		if err != nil {
			return fmt.Errorf("failed to marshal tool calls: %w", err)
		}
		toolCallsJSON = string(b)
	}

	_, err = s.db.Exec(`INSERT INTO messages (conversation_id, role, content, tool_calls, tool_call_id) VALUES (?, ?, ?, ?, ?)`,
		conversationID, string(msg.Role), msg.Content, toolCallsJSON, msg.ToolCallID)
	return err
}

func (s *Store) GetMessages(conversationID string) ([]llm.Message, error) {
	rows, err := s.db.Query(`SELECT role, content, tool_calls, tool_call_id FROM messages WHERE conversation_id = ? ORDER BY id ASC`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []llm.Message
	for rows.Next() {
		var role, content, toolCallsJSON, toolCallID sql.NullString
		if err := rows.Scan(&role, &content, &toolCallsJSON, &toolCallID); err != nil {
			return nil, err
		}

		msg := llm.Message{
			Role:       llm.Role(role.String),
			Content:    content.String,
			ToolCallID: toolCallID.String,
		}

		if toolCallsJSON.Valid && toolCallsJSON.String != "" {
			var tc []llm.ToolCall
			if err := json.Unmarshal([]byte(toolCallsJSON.String), &tc); err == nil {
				msg.ToolCalls = tc
			}
		}

		messages = append(messages, msg)
	}
	return messages, nil
}

func (s *Store) ClearMessages(conversationID string) error {
	_, err := s.db.Exec(`DELETE FROM messages WHERE conversation_id = ?`, conversationID)
	return err
}

func (s *Store) ClearTasks(conversationID string) error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE conversation_id = ?`, conversationID)
	return err
}

func (s *Store) ClearAllTasks() error {
	_, err := s.db.Exec(`DELETE FROM tasks`)
	return err
}

// --- Task Management ---

type Task struct {
	ID             int64
	ConversationID string
	Platform       string
	Description    string
	Status         string
	DueAt          *string // ISO8601 string, or nil if just a todo
	IsReminded     bool
	Recurrence     *string
}

func (s *Store) AddTask(conversationID, platform, description string, dueAt *string, recurrence *string) (int64, error) {
	// Ensure conversation exists
	var exists bool
	err := s.db.QueryRow(`SELECT 1 FROM conversations WHERE id = ?`, conversationID).Scan(&exists)
	if err == sql.ErrNoRows {
		_, err = s.db.Exec(`INSERT INTO conversations (id, title) VALUES (?, ?)`, conversationID, "New Conversation")
		if err != nil {
			return 0, err
		}
	}

	res, err := s.db.Exec(`INSERT INTO tasks (conversation_id, platform, description, due_at, recurrence) VALUES (?, ?, ?, ?, ?)`,
		conversationID, platform, description, dueAt, recurrence)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListPendingTasks(conversationID string) ([]Task, error) {
	rows, err := s.db.Query(`SELECT id, platform, description, due_at, is_reminded, recurrence FROM tasks WHERE conversation_id = ? AND status = 'pending' ORDER BY created_at ASC`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var due, rec sql.NullString
		if err := rows.Scan(&t.ID, &t.Platform, &t.Description, &due, &t.IsReminded, &rec); err != nil {
			return nil, err
		}
		if due.Valid {
			t.DueAt = &due.String
		}
		if rec.Valid && rec.String != "" {
			t.Recurrence = &rec.String
		}
		t.ConversationID = conversationID
		t.Status = "pending"
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (s *Store) CompleteTask(taskID int64) error {
	_, err := s.db.Exec(`UPDATE tasks SET status = 'completed' WHERE id = ?`, taskID)
	return err
}

func (s *Store) GetDueReminders() ([]Task, error) {
	// Fetch all pending tasks that have a DueAt which is in the past (<= current UTC time), and haven't been reminded yet
	rows, err := s.db.Query(`SELECT id, conversation_id, platform, description, due_at, recurrence 
		FROM tasks 
		WHERE status = 'pending' AND is_reminded = 0 AND due_at IS NOT NULL AND datetime(due_at) <= datetime('now')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var due string
		var rec sql.NullString
		if err := rows.Scan(&t.ID, &t.ConversationID, &t.Platform, &t.Description, &due, &rec); err != nil {
			return nil, err
		}
		t.DueAt = &due
		if rec.Valid && rec.String != "" {
			t.Recurrence = &rec.String
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (s *Store) MarkTaskReminded(taskID int64) error {
	_, err := s.db.Exec(`UPDATE tasks SET is_reminded = 1 WHERE id = ?`, taskID)
	return err
}

func (s *Store) BumpTaskDueAt(taskID int64, newDue string) error {
	_, err := s.db.Exec(`UPDATE tasks SET due_at = ?, is_reminded = 0 WHERE id = ?`, newDue, taskID)
	return err
}

func (s *Store) UpdateTask(taskID int64, description string, dueAt *string, recurrence *string) error {
	_, err := s.db.Exec(`UPDATE tasks SET description = ?, due_at = ?, recurrence = ? WHERE id = ?`, description, dueAt, recurrence, taskID)
	return err
}

func (s *Store) DeleteTask(taskID int64) error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE id = ?`, taskID)
	return err
}

func (s *Store) Close() error {
	return s.db.Close()
}
