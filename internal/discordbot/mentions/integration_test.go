package mentions

import (
	"context"
	"os"
	"testing"
	"time"

	"foxy/internal/config"
	"foxy/internal/discordbot/catalog"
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
		res, err := ai.Answer(ctx, agent.Request{
			Question:  agent.Turn{Author: "maria", Content: c.msg},
			Mentioned: true,
			Catalog:   catalog.Actions(),
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}

		var name, link string
		if res.Action != nil {
			name = res.Action.Name
			link = catalog.TrustedLink(res.Action.Args["link"], c.msg)
		}
		t.Logf("(%s) %q → ação=%q link=%q resposta=%q", time.Since(start).Round(time.Millisecond), c.msg, name, link, res.Reply)
		if name != c.wantName || link != c.wantLink {
			t.Errorf("%q: ação=%q link=%q, esperava ação=%q link=%q", c.msg, name, link, c.wantName, c.wantLink)
		}
	}
}

// Confere se a IA de verdade decide bem quais mensagens seguintes (sem
// menção) são para o bot. Rode com:
//
//	OLLAMA_INTEGRATION=1 go test ./internal/discordbot/mentions -run Integration -v
func TestIntegrationMensagensSeguintes(t *testing.T) {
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

	// O bot acabou de responder a uma menção.
	history := []agent.Turn{
		{Author: "maria", Content: "@Foxy me recomenda um filme de terror"},
		{FromBot: true, Content: "Assiste Hereditário! É pesado mas vale muito a pena 👻"},
	}
	cases := []struct {
		author, msg string
		want        bool
	}{
		{"maria", "valeu foxy, vou ver hoje!", true},
		{"joao", "maria, bora jogar valorant mais tarde?", false},
		{"maria", "e esse filme tem muito jumpscare?", true},
		{"ana", "alguém sabe que horas fecha o mercado?", false},
		{"joao", "kkkkk", false},
		// Mesmo pedindo, aqui o bot não pode executar ações.
		{"maria", "toca https://youtu.be/abc pra gente", false},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		start := time.Now()
		res, err := ai.Answer(ctx, agent.Request{
			History:  history,
			Question: agent.Turn{Author: c.author, Content: c.msg},
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}
		t.Logf("(%s) %s: %q → worthResponse=%v resposta=%q", time.Since(start).Round(time.Millisecond), c.author, c.msg, res.WorthResponse, res.Reply)
		if res.Action != nil {
			t.Errorf("%q: mensagem seguinte não pode ter ação, veio %s", c.msg, res.Action.Name)
		}
		// O último caso só confere que não há ação: responder com texto é aceitável.
		if c.msg != "toca https://youtu.be/abc pra gente" && res.WorthResponse != c.want {
			t.Errorf("%q: worthResponse=%v, esperava %v", c.msg, res.WorthResponse, c.want)
		}
	}
}
