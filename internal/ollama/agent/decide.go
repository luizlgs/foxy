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

func decideMessages(text string) []client.Message {
	return []client.Message{
		{Role: client.RoleSystem, Content: strings.TrimSpace(decidePrompt)},
		{Role: client.RoleUser, Content: text},
	}
}

func (a *Assistant) ShouldAnswer(ctx context.Context, text string) (bool, error) {
	raw, err := a.llm.Chat(ctx, decideMessages(text), decideSchema)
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
