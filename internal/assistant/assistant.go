// Package assistant monta as conversas enviadas ao modelo de IA e controla
// quantas rodam ao mesmo tempo. Não depende do Discord.
package assistant

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"foxy/internal/llm"
)

// MaxMessageLen é o limite de caracteres de uma mensagem do Discord.
const MaxMessageLen = 2000

// Chatter é o que o assistente precisa do modelo (implementado por *llm.Client).
type Chatter interface {
	Chat(ctx context.Context, msgs []llm.Message) (string, error)
}

// Turn é uma mensagem da conversa no canal.
type Turn struct {
	Author  string // nome de quem escreveu
	FromBot bool   // true se foi o próprio bot
	Content string
}

// Assistant gera respostas usando o modelo.
type Assistant struct {
	llm          Chatter
	skillsPrompt string
	slots        chan struct{}
}

// New cria o assistente. skillsPrompt são as instruções fixas do modelo
// (as skills, incluindo a personalidade); maxConcurrent limita quantas
// chamadas ao modelo rodam juntas.
func New(c Chatter, skillsPrompt string, maxConcurrent int) *Assistant {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	return &Assistant{llm: c, skillsPrompt: skillsPrompt, slots: make(chan struct{}, maxConcurrent)}
}

// Answer responde a question considerando o histórico (do mais antigo ao
// mais recente). O resultado já cabe numa mensagem do Discord.
func (a *Assistant) Answer(ctx context.Context, history []Turn, question Turn) (string, error) {
	// Espera um slot livre, respeitando o timeout do ctx.
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}

	reply, err := a.llm.Chat(ctx, a.buildMessages(history, question))
	if err != nil {
		return "", err
	}
	if reply == "" {
		return "", errors.New("modelo devolveu resposta vazia")
	}
	return Truncate(reply, MaxMessageLen), nil
}

func (a *Assistant) buildMessages(history []Turn, question Turn) []llm.Message {
	msgs := make([]llm.Message, 0, len(history)+2)
	if a.skillsPrompt != "" {
		msgs = append(msgs, llm.Message{Role: llm.RoleSystem, Content: a.skillsPrompt})
	}
	for _, t := range history {
		msgs = append(msgs, toMessage(t))
	}
	return append(msgs, toMessage(question))
}

func toMessage(t Turn) llm.Message {
	if t.FromBot {
		return llm.Message{Role: llm.RoleAssistant, Content: t.Content}
	}
	// O nome vai no texto para o modelo saber quem disse o quê.
	content := t.Content
	if t.Author != "" {
		content = t.Author + ": " + content
	}
	return llm.Message{Role: llm.RoleUser, Content: content}
}

// Truncate corta s em no máximo n caracteres (runas), terminando com "…".
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
