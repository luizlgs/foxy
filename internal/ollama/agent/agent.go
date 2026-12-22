// Package agent monta as conversas enviadas ao modelo de IA e controla
// quantas rodam ao mesmo tempo. Não depende do Discord.
package agent

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"foxy/internal/ollama/client"
)

// MaxMessageLen é o limite de caracteres de uma mensagem do Discord.
const MaxMessageLen = 2000

// Chatter é o que o assistente precisa do modelo (implementado por *client.Client).
// format é um JSON Schema para a resposta (nil = texto livre).
type Chatter interface {
	Chat(ctx context.Context, msgs []client.Message, format any) (string, error)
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
// mais recente). A resposta já cabe numa mensagem do Discord.
//
// Com catalog, o modelo também diz se a mensagem pede uma das ações
// (Result.Action); sem catálogo, só conversa.
func (a *Assistant) Answer(ctx context.Context, history []Turn, question Turn, catalog []Action) (Result, error) {
	// Espera um slot livre, respeitando o timeout do ctx.
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}

	var format any
	if len(catalog) > 0 {
		format = catalogSchema(catalog)
	}
	raw, err := a.llm.Chat(ctx, a.buildMessages(history, question, catalog), format)
	if err != nil {
		return Result{}, err
	}

	res := Result{Reply: strings.TrimSpace(raw)}
	if len(catalog) > 0 {
		if res, err = parseActionResponse(raw, catalog); err != nil {
			return Result{}, err
		}
	}
	if res.Reply == "" && res.Action == nil {
		return Result{}, errors.New("modelo devolveu resposta vazia")
	}
	res.Reply = Truncate(res.Reply, MaxMessageLen)
	return res, nil
}

func (a *Assistant) buildMessages(history []Turn, question Turn, catalog []Action) []client.Message {
	msgs := make([]client.Message, 0, len(history)+3)
	if a.skillsPrompt != "" {
		msgs = append(msgs, client.Message{Role: client.RoleSystem, Content: a.skillsPrompt})
	}
	if len(catalog) > 0 {
		msgs = append(msgs, client.Message{Role: client.RoleSystem, Content: catalogPrompt(catalog)})
	}
	for _, t := range history {
		msgs = append(msgs, toMessage(t))
	}
	return append(msgs, toMessage(question))
}

func toMessage(t Turn) client.Message {
	if t.FromBot {
		return client.Message{Role: client.RoleAssistant, Content: t.Content}
	}
	// O nome vai no texto para o modelo saber quem disse o quê.
	content := t.Content
	if t.Author != "" {
		content = t.Author + ": " + content
	}
	return client.Message{Role: client.RoleUser, Content: content}
}

// Truncate corta s em no máximo n caracteres (runas), terminando com "…".
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
