package llm

import (
	"context"
)

// Role defines the author of a message
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
	RoleTool      Role = "tool"
)

// Message represents a single message in the conversation history
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"` // For RoleTool: ID of the call this responds to
}

// ToolCall represents a tool invocation from the LLM
type ToolCall struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Args             string `json:"args"` // JSON encoded arguments
	ThoughtSignature string `json:"thought_signature,omitempty"`
}

// ToolDef defines a tool/function that the LLM can call
type ToolDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"` // JSON Schema of parameters
}

// GenerateRequest contains all required context for an LLM generation
type GenerateRequest struct {
	Messages    []Message
	System      string
	Tools       []ToolDef
	Model       string
	Temperature float32
}

// GenerateResponse is the output from an LLM generation
type GenerateResponse struct {
	Message Message
}

// Provider represents a generic LLM client (OpenAI, Gemini, Claude)
type Provider interface {
	// Generate prompts the LLM and returns its completion, which may include tool calls
	Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
}
