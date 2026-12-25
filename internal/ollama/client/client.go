package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Client struct {
	baseURL string
	model   string
	think   bool
	http    *http.Client
}

func New(baseURL, model string, think bool) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		think:   think,
		http:    &http.Client{},
	}
}

func (c *Client) Model() string { return c.model }

type chatRequest struct {
	Model     string       `json:"model"`
	Messages  []Message    `json:"messages"`
	Stream    bool         `json:"stream"`
	Think     bool         `json:"think"`
	KeepAlive string       `json:"keep_alive"`
	Format    any          `json:"format,omitempty"`
	Options   *chatOptions `json:"options,omitempty"`
}

type chatOptions struct {
	NumPredict int `json:"num_predict"`
}

const maxTokens = 1024

type chatResponse struct {
	Message Message `json:"message"`
	Error   string  `json:"error"`
}

func (c *Client) Chat(ctx context.Context, msgs []Message, format any) (string, error) {
	return c.chat(ctx, msgs, format, maxTokens)
}

func (c *Client) Preload(ctx context.Context, msgs []Message) error {
	_, err := c.chat(ctx, msgs, nil, 1)
	return err
}

func (c *Client) chat(ctx context.Context, msgs []Message, format any, numPredict int) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model:     c.model,
		Messages:  msgs,
		Stream:    false,
		Think:     c.think,
		Format:    format,
		Options:   &chatOptions{NumPredict: numPredict},
		KeepAlive: "-1m",
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("chamando ollama: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("lendo resposta do ollama: %w", err)
	}

	var out chatResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("ollama respondeu %s: %s", resp.Status, truncate(string(data), 200))
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" {
		return "", fmt.Errorf("ollama respondeu %s: %s", resp.Status, out.Error)
	}
	return strings.TrimSpace(out.Message.Content), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
