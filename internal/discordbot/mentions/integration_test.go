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
	ai := agent.New(client.New("http://localhost:11434", model, false), skills.Prompt, 1)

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
			link = strings.Join(catalog.TrustedLinks(res.Action.Args["links"], c.msg), " ")
		}
		t.Logf("(%s) %q → ação=%q link=%q resposta=%q", time.Since(start).Round(time.Millisecond), c.msg, name, link, res.Reply)
		if name != c.wantName || link != c.wantLink {
			t.Errorf("%q: ação=%q link=%q, esperava ação=%q link=%q", c.msg, name, link, c.wantName, c.wantLink)
		}
	}
}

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

	filme := []agent.Turn{
		{Author: "maria", Content: "@Foxy me recomenda um filme de terror"},
		{FromBot: true, Content: "Assiste Hereditário! É pesado mas vale muito a pena 👻"},
	}
	musica := []agent.Turn{
		{Author: "maria", Content: "@Foxy toca https://youtu.be/abc"},
		{FromBot: true, Content: "Tocando agora: **Evidências**"},
	}
	cases := []struct {
		history     []agent.Turn
		author, msg string
		want        bool
		wantAction  string
	}{
		{filme, "maria", "valeu foxy, vou ver hoje!", true, ""},
		{filme, "joao", "maria, bora jogar valorant mais tarde?", false, ""},
		{filme, "maria", "e esse filme tem muito jumpscare?", true, ""},
		{filme, "ana", "alguém sabe que horas fecha o mercado?", false, ""},
		{filme, "joao", "kkkkk", false, ""},
		{filme, "maria", "toca https://youtu.be/abc pra gente", true, "tocar_musica"},
		{musica, "joao", "pula essa música aí", true, "pular_musica"},
		{musica, "joao", "foxy, desliga o som", true, "parar_musica"},
		{musica, "maria", "valeu foxy!", true, ""},
		{musica, "joao", "maria, para com isso kkkk", false, ""},
		{musica, "ana", "nossa, amo essa música", false, ""},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		start := time.Now()
		res, err := ai.Answer(ctx, agent.Request{
			History:  c.history,
			Links:    catalog.RecentLinks(c.history),
			Question: agent.Turn{Author: c.author, Content: c.msg},
			Named:    containsName(c.msg, "Foxy"),
			Catalog:  catalog.Actions(),
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}
		var name string
		if res.Action != nil {
			name = res.Action.Name
		}
		t.Logf("(%s) %s: %q → worthResponse=%v ação=%q resposta=%q", time.Since(start).Round(time.Millisecond), c.author, c.msg, res.WorthResponse, name, res.Reply)
		if name != c.wantAction {
			t.Errorf("%q: ação=%q, esperava %q", c.msg, name, c.wantAction)
		}
		if c.msg != "nossa, amo essa música" && res.WorthResponse != c.want {
			t.Errorf("%q: worthResponse=%v, esperava %v", c.msg, res.WorthResponse, c.want)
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
	ai := agent.New(client.New("http://localhost:11434", model, false), skills.Prompt, 1)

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
		msg       string
		mentioned bool
		wantLink  string
	}{
		{"@Foxy toca Evidências de novo", true, evidencias},
		{"@Foxy toca a que o joao pediu", true, garota},
		{"@Foxy toca a última que o joao pediu", true, garota},
		{"@Foxy toca a última música que pediram", true, garota},
		{"@Foxy https://youtu.be/nov333 toca essa depois", true, "https://youtu.be/nov333"},
		{"@Foxy qual foi a última música que o joao pediu?", true, ""},
		{"@Foxy coloca na fila as duas músicas que pediram antes", true, evidencias + " " + garota},
		{"@Foxy bota essas pra gente: https://youtu.be/um1111 https://youtu.be/dois22 https://youtu.be/tres33", true, "https://youtu.be/um1111 https://youtu.be/dois22 https://youtu.be/tres33"},
		{"@Foxy põe as 2 últimas músicas do canal", true, garota + " " + evidencias},
		{"foxy, adiciona a do joao e a da maria na fila", false, garota + " " + evidencias},
		{"foxy, toca Evidências outra vez", false, evidencias},
		{"@Foxy toca Bohemian Rhapsody", true, ""},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		res, err := ai.Answer(ctx, agent.Request{
			History:   history,
			Links:     catalog.RecentLinks(history),
			Question:  agent.Turn{Author: "ana", Content: c.msg},
			Mentioned: c.mentioned,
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

func TestIntegrationCitamONome(t *testing.T) {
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

	history := []agent.Turn{
		{Author: "maria", Content: "alguém vai jogar hoje?"},
		{Author: "joao", Content: "toca essa depois https://youtu.be/abc"},
		{Author: "ana", Content: "eu vou, umas nove"},
	}
	cases := []struct {
		msg        string
		want       bool
		wantAction string
	}{
		{"foxy, qual a capital da Austrália?", true, ""},
		{"bom dia foxy", true, ""},
		{"o que você acha disso, foxy?", true, ""},
		{"foxy toca https://youtu.be/xyz", true, "tocar_musica"},
		{"o foxy tá muito lento hoje", false, ""},
		{"joao, você viu o que o foxy falou ontem? kkkk", false, ""},
		{"acho que o foxy caiu, alguém reinicia ele", false, ""},
		{"ontem o foxy tocou umas músicas boas", false, ""},
		{"maria, pede pro foxy tocar alguma coisa", false, ""},
		{"quem fez esse foxy aí?", false, ""},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		res, err := ai.Answer(ctx, agent.Request{
			History:  history,
			Links:    catalog.RecentLinks(history),
			Question: agent.Turn{Author: "ana", Content: c.msg},
			Named:    true,
			Catalog:  catalog.Actions(),
		})
		cancel()
		if err != nil {
			t.Errorf("%q: %v", c.msg, err)
			continue
		}
		var name string
		if res.Action != nil {
			name = res.Action.Name
		}
		t.Logf("%q → worthResponse=%v ação=%q resposta=%q", c.msg, res.WorthResponse, name, res.Reply)
		if res.WorthResponse != c.want || name != c.wantAction {
			t.Errorf("%q: worthResponse=%v ação=%q, esperava %v %q", c.msg, res.WorthResponse, name, c.want, c.wantAction)
		}
	}
}
