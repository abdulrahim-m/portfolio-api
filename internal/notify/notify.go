// Package notify pings you when someone uses the contact form.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"portfolio-api/internal/model"
)

// Notifier is told about each new connection. Implementations must not block.
type Notifier interface {
	NewConnection(c model.Connection)
}

// Nop does nothing; it is used when no webhook is configured.
type Nop struct{}

func (Nop) NewConnection(model.Connection) {}

// Webhook POSTs a JSON message to any Slack/Discord/ntfy-style incoming webhook.
// The body carries both "text" (Slack) and "content" (Discord) keys.
type Webhook struct {
	url    string
	client *http.Client
}

func NewWebhook(url string) *Webhook {
	return &Webhook{url: url, client: &http.Client{Timeout: 5 * time.Second}}
}

func (w *Webhook) NewConnection(c model.Connection) {
	go w.send(c) // fire and forget: a slow webhook must never slow the visitor down
}

func (w *Webhook) send(c model.Connection) {
	line := strings.Join(strings.Fields(c.Subject+" — "+c.Message), " ") // collapse newlines
	if r := []rune(line); len(r) > 280 {
		line = string(r[:280]) + "…"
	}
	text := fmt.Sprintf("New message from %s <%s>: %s", clean(c.Name), clean(c.Email), line)

	body, _ := json.Marshal(map[string]any{
		"text":             text,
		"content":          text,
		"allowed_mentions": map[string]any{"parse": []string{}}, // stop visitors pinging @everyone
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		slog.Error("notify: bad webhook request", "error", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		slog.Warn("notify: webhook failed", "error", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Warn("notify: webhook returned an error status", "status", resp.StatusCode)
	}
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
