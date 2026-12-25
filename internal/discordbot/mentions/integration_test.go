package mentions

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"foxy/internal/config"
	"foxy/internal/discordbot/catalog"
	"foxy/internal/ollama/agent"
	"foxy/internal/ollama/client"
)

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
	ai := agent.New(client.New("http://localhost:11434", model, false), skills.Prompt)

	cases := []struct {
		msg      string
		wantName string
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
			Question: agent.Turn{Author: "maria", Content: c.msg},
			Catalog:  catalog.Actions(),
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}

		var name, link string
		if res.Action != nil {
			name = res.Action.Name
			link = strings.Join(catalog.TrustedLinks(res.Action.Args["links"], c.msg), " ")
		}
		t.Logf("(%s) %q → ação=%q link=%q resposta=%q", time.Since(start).Round(time.Millisecond), c.msg, name, link, res.Reply)
		if name != c.wantName || link != c.wantLink {
			t.Errorf("%q: ação=%q link=%q, esperava ação=%q link=%q", c.msg, name, link, c.wantName, c.wantLink)
		}
	}
}

func TestIntegrationLinkDoHistorico(t *testing.T) {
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
	ai := agent.New(client.New("http://localhost:11434", model, false), skills.Prompt)

	const evidencias, garota = "https://youtu.be/evd111", "https://youtu.be/grt222"
	history := []agent.Turn{
		{Author: "maria", Content: "@Foxy toca " + evidencias},
		{FromBot: true, Content: "🎶 Tocando agora: **Evidências**"},
		{Author: "joao", Content: "@Foxy toca " + garota},
		{FromBot: true, Content: "➕ Na fila (#1): **Garota de Ipanema**"},
		{Author: "ana", Content: "boa demais"},
		{Author: "ana", Content: "@Foxy toca aquela de antes"},
		{FromBot: true, Content: "Não tenho memória de qual foi, manda o link aí!"},
	}
	cases := []struct {
		msg      string
		wantLink string
	}{
		{"@Foxy toca Evidências de novo", evidencias},
		{"@Foxy toca a que o joao pediu", garota},
		{"@Foxy toca a última que o joao pediu", garota},
		{"@Foxy toca a última música que pediram", garota},
		{"@Foxy https://youtu.be/nov333 toca essa depois", "https://youtu.be/nov333"},
		{"@Foxy qual foi a última música que o joao pediu?", ""},
		{"@Foxy coloca na fila as duas músicas que pediram antes", evidencias + " " + garota},
		{"@Foxy bota essas pra gente: https://youtu.be/um1111 https://youtu.be/dois22 https://youtu.be/tres33", "https://youtu.be/um1111 https://youtu.be/dois22 https://youtu.be/tres33"},
		{"@Foxy põe as 2 últimas músicas do canal", garota + " " + evidencias},
		{"@Foxy adiciona a do joao e a da maria na fila", garota + " " + evidencias},
		{"@Foxy toca Evidências outra vez", evidencias},
		{"@Foxy toca Bohemian Rhapsody", ""},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		res, err := ai.Answer(ctx, agent.Request{
			History:  history,
			Links:    catalog.RecentLinks(history),
			Question: agent.Turn{Author: "ana", Content: c.msg},
			Catalog:  catalog.Actions(),
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}
		var name, link string
		if res.Action != nil {
			name = res.Action.Name
			link = strings.Join(catalog.TrustedLinks(res.Action.Args["links"], append(userTexts(history), c.msg)...), " ")
		}
		t.Logf("%q → ação=%q link=%q resposta=%q", c.msg, name, link, res.Reply)
		if strings.Contains(c.msg, "as duas músicas") || strings.Contains(c.msg, "as 2 últimas") {
			got, want := strings.Fields(link), strings.Fields(c.wantLink)
			slices.Sort(got)
			slices.Sort(want)
			if slices.Equal(got, want) {
				link = c.wantLink
			}
		}
		if link != c.wantLink || (c.wantLink != "" && name != "tocar_musica") {
			t.Errorf("%q: ação=%q link=%q, esperava link=%q", c.msg, name, link, c.wantLink)
		}
	}
}
