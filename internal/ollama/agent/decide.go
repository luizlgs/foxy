package agent

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"foxy/internal/ollama/client"
)

//go:embed decide.md
var decidePrompt string

var decideSchema = orderedObject{
	{"type", "object"},
	{"properties", orderedObject{{"responder", orderedObject{{"type", "boolean"}}}}},
	{"required", []string{"responder"}},
}

func decideMessages(recent []Turn, last Turn) []client.Message {
	var sb strings.Builder
	sb.WriteString("Mensagens anteriores:\n")
	if len(recent) == 0 {
		sb.WriteString("(nenhuma)\n")
	}
	for _, t := range recent {
		sb.WriteString(decideLine(t) + "\n")
	}
	sb.WriteString("\nÚltima mensagem:\n" + decideLine(last))
	return []client.Message{
		{Role: client.RoleSystem, Content: strings.TrimSpace(decidePrompt)},
		{Role: client.RoleUser, Content: sb.String()},
	}
}

func decideLine(t Turn) string {
	if t.FromBot {
		return "Foxy (o bot): " + t.Content
	}
	return t.Author + ": " + t.Content
}

func (a *Assistant) ShouldAnswer(ctx context.Context, recent []Turn, last Turn) (bool, error) {
	raw, err := a.llm.Chat(ctx, decideMessages(recent, last), decideSchema)
	if err != nil {
		return false, err
	}
	var resp struct {
		Responder *bool `json:"responder"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return false, fmt.Errorf("decisão do modelo não é o JSON esperado: %w", err)
	}
	if resp.Responder == nil {
		return false, errors.New("modelo não disse se deve responder")
	}
	return *resp.Responder, nil
}
