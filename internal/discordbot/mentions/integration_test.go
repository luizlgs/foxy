package mentions

import (
	"context"
	"os"
	"testing"
	"time"

	"foxy/internal/config"
	"foxy/internal/ollama/agent"
	"foxy/internal/ollama/client"
)

// Confere se a IA de verdade escolhe a ação certa do catálogo, com as
// skills reais. Rode com:
//
//	OLLAMA_INTEGRATION=1 go test ./internal/discordbot/mentions -run Integration -v
func TestIntegrationCatalogo(t *testing.T) {
	if os.Getenv("OLLAMA_INTEGRATION") == "" {
		t.Skip("defina OLLAMA_INTEGRATION=1 para rodar")
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "gemma4:26b"
	}
	skills, err := config.LoadSkills("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	ai := agent.New(client.New("http://localhost:11434", model, false), skills.Prompt, 1)

	cases := []struct {
		msg      string
		wantName string // "" = nenhuma ação
		wantLink string
	}{
		{"@Foxy coloca essa pra gente ouvir https://music.youtube.com/watch?v=abc123", "tocar_musica", "https://music.youtube.com/watch?v=abc123"},
		{"@Foxy bota esse som aí <https://youtu.be/xyz789>", "tocar_musica", "https://youtu.be/xyz789"},
		{"@Foxy essa música é chata, passa pra próxima", "pular_musica", ""},
		{"@Foxy chega de música por hoje, pode desligar o som", "parar_musica", ""},
		{"@Foxy o que tá tocando agora?", "mostrar_fila", ""},
		{"@Foxy qual a capital da Austrália?", "", ""},
		{"@Foxy para de falar besteira kkk", "", ""},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		start := time.Now()
		res, err := ai.Answer(ctx, nil, agent.Turn{Author: "maria", Content: c.msg}, catalog())
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}

		var name, link string
		if res.Action != nil {
			name = res.Action.Name
			link = trustedLink(res.Action.Args["link"], c.msg)
		}
		t.Logf("(%s) %q → ação=%q link=%q resposta=%q", time.Since(start).Round(time.Millisecond), c.msg, name, link, res.Reply)
		if name != c.wantName || link != c.wantLink {
			t.Errorf("%q: ação=%q link=%q, esperava ação=%q link=%q", c.msg, name, link, c.wantName, c.wantLink)
		}
	}
}
