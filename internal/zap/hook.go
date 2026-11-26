// Package zap sends prpost's requests to a Zapier Catch Hook, which posts and
// edits Slack messages through Brodie's own Slack connection.
package zap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Post asks the Zap to send Text to Channel, in the thread ThreadTS if set.
type Post struct {
	Channel  string `json:"channel"`
	ThreadTS string `json:"thread_ts,omitempty"`
	Text     string `json:"text"`
}

// Update asks the Zap to find Brodie's message linking PRURL and set the
// emoji on that PR's line to Emoji.
type Update struct {
	PRURL string `json:"pr_url"`
	Emoji string `json:"emoji"`
}

type Client struct {
	URL  string
	HTTP *http.Client
}

func (c Client) Post(ctx context.Context, post Post) error {
	return c.send(ctx, struct {
		Action string `json:"action"`
		Post
	}{Action: "post", Post: post})
}

func (c Client) Update(ctx context.Context, update Update) error {
	return c.send(ctx, struct {
		Action string `json:"action"`
		Update
	}{Action: "update", Update: update})
}

func (c Client) send(ctx context.Context, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build hook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call hook: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("hook returned %s: %s", resp.Status, bytes.TrimSpace(detail))
	}
	return nil
}
