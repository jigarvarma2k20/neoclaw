package platform

import "context"

// MessageType indicates what kind of payload this message is
type MessageType string

const (
	MsgText  MessageType = "text"
	MsgAudio MessageType = "audio"
	MsgImage MessageType = "image"
)

// Message is a standardized incoming event from any chat platform
type Message struct {
	Platform       string // e.g. "telegram", "whatsapp", "cli"
	ConversationID string // Unique ID for the chat/thread
	Type           MessageType
	Text           string // Populated if MsgText
	MediaBytes     []byte // Downloaded bytes of audio/image
	MediaFilename  string // Original filename/extension
}

// Handler is a callback function the platform adapter triggers when it receives a message
type Handler func(ctx context.Context, msg Message) error

// Provider defines the interface that any Chat platform (Telegram, WhatsApp) must implement
type Provider interface {
	// Start begins listening to the platform (usually blocks, so run in a goroutine)
	Start(ctx context.Context, handler Handler) error

	// SendMessage sends a text reply back to the given conversation ID
	SendMessage(ctx context.Context, conversationID string, text string) error
}
