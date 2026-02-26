package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"

	"github.com/jigarvarma2k20/neoclaw/core"
	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/memory"
	"github.com/jigarvarma2k20/neoclaw/platform"
	"github.com/jigarvarma2k20/neoclaw/tools"
	"github.com/jigarvarma2k20/neoclaw/tools/builtin"
	_ "github.com/jigarvarma2k20/neoclaw/tools/builtin" // Auto-registers built-in tools
)

func main() {
	// Load .env file if it exists
	_ = godotenv.Load()

	fmt.Println("[SYS] NeoClaw Core Protocol Initialized")
	fmt.Println("[SYS] Auto-registered internal tools")

	// Initialize DB
	dbPath := "neoclaw.db"
	store, err := memory.NewStore(dbPath)
	if err != nil {
		fmt.Printf("[FTL] database init failure: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	// Select Provider
	var provider llm.Provider
	var defaultModel string

	if key := os.Getenv("OPENAI_API_KEY"); key != "" {
		fmt.Println("[INF] LLM Provider -> OpenAI")
		provider = llm.NewOpenAIProvider(key)
		defaultModel = "gpt-4o"
	} else if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		fmt.Println("[INF] LLM Provider -> Anthropic")
		provider = llm.NewAnthropicProvider(key)
		defaultModel = "claude-3-5-sonnet-20241022"
	} else if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		fmt.Println("[INF] LLM Provider -> Google Gemini")
		provider = llm.NewGeminiProvider(key)
		defaultModel = "gemini-2.5-flash"
	} else if key := os.Getenv("ZAI_API_KEY"); key != "" {
		fmt.Println("[INF] LLM Provider -> Z.AI")
		provider = llm.NewZaiProvider(key)
		defaultModel = "GLM-4.7-Flash"
	} else {
		fmt.Println("[FTL] No API key detected in environment variables. Aborting.")
		os.Exit(1)
	}

	// You can allow model override via env config down the line
	if override := os.Getenv("NEOCLAW_MODEL"); override != "" {
		defaultModel = override
	}

	// Register stateful tools
	taskTool := &builtin.TaskTool{Store: store}
	tools.Register(taskTool)

	// Initialize Agent
	agent := core.NewAgent(provider, store, defaultModel)

	// Determine Session
	cliSessionID := "session_cli"
	if custom := os.Getenv("NEOCLAW_SESSION"); custom != "" {
		cliSessionID = custom
	}

	fmt.Printf("[INF] Core Model -> %s\n", defaultModel)
	fmt.Println("---------------------------------------------")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize Platforms
	var platforms []platform.Provider

	// Telegram
	if tgToken := os.Getenv("TELEGRAM_BOT_TOKEN"); tgToken != "" {
		fmt.Println("[INF] Hooking Telegram adapter...")
		tg, err := platform.NewTelegramProvider(tgToken)
		if err != nil {
			fmt.Printf("[ERR] Telegram bind failed: %v\n", err)
		} else {
			platforms = append(platforms, tg)
		}
	}

	// Unified Message Handler
	msgHandler := func(hCtx context.Context, msg platform.Message) error {
		// Run Agent
		reply, err := agent.Run(hCtx, msg)
		if err != nil {
			return err
		}

		// Reply on the correct platform
		switch msg.Platform {
		case "telegram":
			// Find the TG provider and reply
			for _, p := range platforms {
				if tg, ok := p.(*platform.TelegramProvider); ok {
					return tg.SendMessage(hCtx, msg.ConversationID, reply.Text)
				}
			}
		case "cli":
			// In CLI we primarily just print text
			if reply.Type == platform.MsgText {
				fmt.Printf("\n[sys] %s\n", reply.Text)
			}
		}

		return nil
	}

	// Start all platforms in background
	for _, p := range platforms {
		go func(prov platform.Provider) {
			if err := prov.Start(ctx, msgHandler); err != nil {
				fmt.Printf("[ERR] Platform adapter dropped: %v\n", err)
			}
		}(p)
	}

	// Start Heartbeat in background
	fmt.Println("[SYS] Heartbeat subsystem engaged. Monitoring for tasks...")
	go core.StartHeartbeat(ctx, store, msgHandler)

	// Start CLI loop in foreground
	fmt.Println("[SYS] CLI interface active. Execute 'exit' or 'quit' to terminate.")
	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Print("\n[~]> ")
		input, err := reader.ReadString('\n')
		if err != nil {
			break
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "exit" || input == "quit" {
			break
		}
		if input == "reset" || input == "clear" {
			err1 := store.ClearMessages(cliSessionID)
			err2 := store.ClearTasks(cliSessionID)

			if err1 != nil || err2 != nil {
				fmt.Printf("[ERR] memory flush failed: %v %v\n", err1, err2)
			} else {
				fmt.Println("[INF] memory buffer & tasks flushed.")
			}
			continue
		}
		if input == "clearall" {
			err := store.ClearAllTasks()
			if err != nil {
				fmt.Printf("[ERR] global task wipe failed: %v\n", err)
			} else {
				fmt.Println("[INF] GLOBAL TASK DATABANK WIPED.")
			}
			continue
		}

		cliMsg := platform.Message{
			Platform:       "cli",
			ConversationID: cliSessionID,
			Type:           platform.MsgText,
			Text:           input,
		}

		// Feed to handler synchronously
		err = msgHandler(ctx, cliMsg)
		if err != nil {
			fmt.Printf("[ERR] execution halted: %v\n", err)
		}
	}
}
