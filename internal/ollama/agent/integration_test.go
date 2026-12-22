package agent

import (
	"context"
	"os"
	"testing"
	"time"

	"foxy/internal/config"
	"foxy/internal/ollama/client"
)

// Testes contra um Ollama de verdade. Rode com:
//
//	OLLAMA_INTEGRATION=1 go test ./internal/ollama/agent -run Integration -v

func integrationAssistant(t *testing.T) *Assistant {
	t.Helper()
	if os.Getenv("OLLAMA_INTEGRATION") == "" {
		t.Skip("defina OLLAMA_INTEGRATION=1 para rodar")
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "gemma4:12b"
	}
	skills, err := config.LoadSkills("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	return New(client.New("http://localhost:11434", model, false), skills.Prompt, 1)
}

func ask(t *testing.T, a *Assistant, history []Turn, q Turn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start := time.Now()
	got, err := a.Answer(ctx, Request{History: history, Question: q, Mentioned: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s → (%s) %s", q.Content, time.Since(start).Round(time.Millisecond), got.Reply)
	return got.Reply
}

func TestIntegrationChat(t *testing.T) {
	a := integrationAssistant(t)
	ask(t, a,
		[]Turn{
			{Author: "joao", Content: "@foxy qual o melhor time do Brasil?"},
			{FromBot: true, Content: "Aí é polêmica, hein! 😄"},
		},
		Turn{Author: "maria", Content: "@foxy me recomenda um filme de terror"},
	)
}
