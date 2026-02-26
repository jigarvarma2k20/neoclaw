package platform

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v3"
)

type TelegramProvider struct {
	bot        *tele.Bot
	allowedIDs map[int64]bool
}

func NewTelegramProvider(token string) (*TelegramProvider, error) {
	pref := tele.Settings{
		Token:  token,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		return nil, fmt.Errorf("failed to create telegram bot: %w", err)
	}

	allowedMap := make(map[int64]bool)
	if allowedStr := os.Getenv("TELEGRAM_AUTHORIZED_USERS"); allowedStr != "" {
		for idStr := range strings.SplitSeq(allowedStr, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
			if err == nil {
				allowedMap[id] = true
			} else {
				log.Printf("[Telegram] Invalid authorized user ID: %s", idStr)
			}
		}
	}

	return &TelegramProvider{bot: b, allowedIDs: allowedMap}, nil
}

func (p *TelegramProvider) isAuthorized(c tele.Context) bool {
	if len(p.allowedIDs) == 0 {
		return true // Allow all if no authorized users are defined
	}
	sender := c.Sender()
	if sender == nil {
		return false
	}
	return p.allowedIDs[sender.ID]
}

func (p *TelegramProvider) shouldRespond(c tele.Context) bool {
	if c.Chat().Type == tele.ChatPrivate {
		return true
	}
	msg := c.Message()
	if msg != nil && msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		if msg.ReplyTo.Sender.ID == p.bot.Me.ID {
			return true
		}
	}
	return false
}

func (p *TelegramProvider) Start(ctx context.Context, handler Handler) error {
	// Text Messages
	p.bot.Handle(tele.OnText, func(c tele.Context) error {
		if !p.isAuthorized(c) {
			log.Printf("[Telegram] Unauthorized text message from %d", c.Sender().ID)
			return nil
		}
		if !p.shouldRespond(c) {
			return nil
		}

		msg := Message{
			Platform:       "telegram",
			ConversationID: strconv.FormatInt(c.Chat().ID, 10),
			Type:           MsgText,
			Text:           c.Text(),
		}

		err := handler(ctx, msg)
		if err != nil {
			log.Printf("[Telegram] Handler error: %v", err)
		}
		return nil
	})

	log.Println("[Telegram] Starting poller...")

	// Start bot in a goroutine so we can gracefully shut down using the Context
	go func() {
		p.bot.Start()
	}()

	<-ctx.Done()
	log.Println("[Telegram] Context cancelled, stopping poller...")
	p.bot.Stop()
	return nil
}

func (p *TelegramProvider) SendMessage(ctx context.Context, conversationID string, text string) error {
	chatID, err := strconv.ParseInt(conversationID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chat ID format: %w", err)
	}

	recipient := &tele.Chat{ID: chatID}

	// Telegram has a max message length of ~4096.
	const limit = 4000
	if len(text) > limit {
		// Basic chunking if message is too long
		for i := 0; i < len(text); i += limit {
			end := i + limit
			if end > len(text) {
				end = len(text)
			}
			_, err = p.bot.Send(recipient, text[i:end])
			if err != nil {
				return err
			}
		}
		return nil
	}

	_, err = p.bot.Send(recipient, text)
	return err
}
