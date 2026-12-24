package agent

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"foxy/internal/ollama/client"
)

const MaxMessageLen = 2000

type Chatter interface {
	Chat(ctx context.Context, msgs []client.Message, format any) (string, error)
}

type Turn struct {
	Author  string
	FromBot bool
	Content string
}

type Assistant struct {
	llm          Chatter
	skillsPrompt string
	slots        chan struct{}
}

func New(c Chatter, skillsPrompt string, maxConcurrent int) *Assistant {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	return &Assistant{llm: c, skillsPrompt: skillsPrompt, slots: make(chan struct{}, maxConcurrent)}
}

func (a *Assistant) Answer(ctx context.Context, req Request) (Result, error) {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}

	msgs, err := a.buildMessages(req)
	if err != nil {
		return Result{}, err
	}
	raw, err := a.llm.Chat(ctx, msgs, responseSchema(req))
	if err != nil {
		return Result{}, err
	}
	res, err := parseResponse(raw, req)
	if err != nil {
		return Result{}, err
	}
	if res.WorthResponse && res.Reply == "" && res.Action == nil {
		return Result{}, errors.New("modelo devolveu resposta vazia")
	}
	res.Reply = Truncate(res.Reply, MaxMessageLen)
	return res, nil
}

func (a *Assistant) buildMessages(req Request) ([]client.Message, error) {
	prompt, err := responsePrompt(req)
	if err != nil {
		return nil, err
	}
	msgs := make([]client.Message, 0, len(req.History)+3)
	if a.skillsPrompt != "" {
		msgs = append(msgs, client.Message{Role: client.RoleSystem, Content: a.skillsPrompt})
	}
	msgs = append(msgs, client.Message{Role: client.RoleSystem, Content: prompt})
	for _, t := range req.History {
		msgs = append(msgs, toMessage(t))
	}
	return append(msgs, toMessage(req.Question)), nil
}

func toMessage(t Turn) client.Message {
	if t.FromBot {
		return client.Message{Role: client.RoleAssistant, Content: t.Content}
	}
	content := t.Content
	if t.Author != "" {
		content = t.Author + ": " + content
	}
	return client.Message{Role: client.RoleUser, Content: content}
}

func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
