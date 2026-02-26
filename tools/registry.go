package tools

import (
	"context"
	"fmt"
	"sync"

	"github.com/jigarvarma2k20/neoclaw/llm"
)

// Tool defines the interface a modular tool must implement
type Tool interface {
	Definition() llm.ToolDef
	Execute(ctx context.Context, args string) (string, error)
}

var (
	mu       sync.RWMutex
	registry = make(map[string]Tool)
)

// Register should be called in an init() function of the tool's package
func Register(t Tool) {
	mu.Lock()
	defer mu.Unlock()
	def := t.Definition()
	if _, exists := registry[def.Name]; exists {
		panic(fmt.Sprintf("tool already registered: %s", def.Name))
	}
	registry[def.Name] = t
}

// GetTool returns a registered tool by name
func GetTool(name string) (Tool, bool) {
	mu.RLock()
	defer mu.RUnlock()
	t, ok := registry[name]
	return t, ok
}

// GetAllDefinitions returns llm.ToolDef for all registered tools
func GetAllDefinitions() []llm.ToolDef {
	mu.RLock()
	defer mu.RUnlock()
	var defs []llm.ToolDef
	for _, t := range registry {
		defs = append(defs, t.Definition())
	}
	return defs
}
