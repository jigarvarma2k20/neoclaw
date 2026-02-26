package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/jigarvarma2k20/neoclaw/llm"
	"github.com/jigarvarma2k20/neoclaw/tools"

	"gopkg.in/mail.v2"
)

type EmailTool struct{}

func init() {
	tools.Register(&EmailTool{})
}

func (t *EmailTool) Definition() llm.ToolDef {
	return llm.ToolDef{
		Name:        "email_tool",
		Description: "Send an email via SMTP. Requires SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD, and SMTP_FROM environment variables to be set.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"to": map[string]string{
					"type":        "string",
					"description": "Recipient email address",
				},
				"subject": map[string]string{
					"type":        "string",
					"description": "Email subject",
				},
				"body": map[string]string{
					"type":        "string",
					"description": "Email body content",
				},
				"is_html": map[string]string{
					"type":        "boolean",
					"description": "Whether the body is HTML (true) or plain text (false)",
				},
			},
			"required": []string{"to", "subject", "body"},
		},
	}
}

func (t *EmailTool) Execute(ctx context.Context, args string) (string, error) {
	var params struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
		IsHTML  bool   `json:"is_html"`
	}

	if err := json.Unmarshal([]byte(args), &params); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}

	smtpHost := os.Getenv("SMTP_HOST")
	smtpPortStr := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USERNAME")
	smtpPass := os.Getenv("SMTP_PASSWORD")
	smtpFrom := os.Getenv("SMTP_FROM")

	if smtpHost == "" || smtpPortStr == "" || smtpUser == "" || smtpPass == "" || smtpFrom == "" {
		return "", fmt.Errorf("missing one or more required SMTP environment variables (SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM)")
	}

	smtpPort, err := strconv.Atoi(smtpPortStr)
	if err != nil {
		return "", fmt.Errorf("invalid SMTP_PORT: %w", err)
	}

	m := mail.NewMessage()
	m.SetHeader("From", smtpFrom)
	m.SetHeader("To", params.To)
	m.SetHeader("Subject", params.Subject)

	contentType := "text/plain"
	if params.IsHTML {
		contentType = "text/html"
	}
	m.SetBody(contentType, params.Body)

	d := mail.NewDialer(smtpHost, smtpPort, smtpUser, smtpPass)

	log.Printf("[EmailTool] Sending email to: %s (HTML: %v)\n", params.To, params.IsHTML)

	if err := d.DialAndSend(m); err != nil {
		log.Printf("[EmailTool] Failed to send email: %v\n", err)
		return "", fmt.Errorf("failed to send email: %w", err)
	}

	return fmt.Sprintf("Successfully sent email to %s with subject '%s'", params.To, params.Subject), nil
}
