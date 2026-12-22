package mentions

import (
	"regexp"
	"strings"

	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

// catalogEntry liga uma ação do catálogo (o que a IA vê) ao comando de
// música que a executa.
type catalogEntry struct {
	action agent.Action
	music  music.Action
}

// musicCatalog são as ações que a IA pode pedir. A descrição é o que a IA
// usa para decidir: escreva quando usar, não como funciona.
var musicCatalog = []catalogEntry{
	{
		action: agent.Action{
			Name:        "tocar_musica",
			Description: "Tocar uma música no canal de voz de quem pediu (ex.: \"toca essa\", \"coloca pra gente ouvir\", \"bota um som\").",
			Params: []agent.Param{{
				Name:        "link",
				Description: "o link do YouTube ou YouTube Music que aparece nas mensagens; null se não houver link",
			}},
		},
		music: music.ActionPlay,
	},
	{
		action: agent.Action{
			Name:        "pular_musica",
			Description: "Pular a música que está tocando agora (ex.: \"passa essa\", \"próxima\").",
		},
		music: music.ActionSkip,
	},
	{
		action: agent.Action{
			Name:        "parar_musica",
			Description: "Parar a música, limpar a fila e sair do canal de voz (ex.: \"chega de música\", \"desliga o som\"). Não use para \"para de falar\".",
		},
		music: music.ActionStop,
	},
	{
		action: agent.Action{
			Name:        "mostrar_fila",
			Description: "Mostrar a música atual e as próximas da fila (ex.: \"o que tá tocando?\", \"qual a fila?\").",
		},
		music: music.ActionQueue,
	},
}

// catalog devolve as ações para enviar à IA.
func catalog() []agent.Action {
	out := make([]agent.Action, len(musicCatalog))
	for i, e := range musicCatalog {
		out[i] = e.action
	}
	return out
}

// musicActionFor devolve o comando de música da ação pedida pela IA.
func musicActionFor(name string) (music.Action, bool) {
	for _, e := range musicCatalog {
		if e.action.Name == name {
			return e.music, true
		}
	}
	return music.ActionNone, false
}

// urlPattern acha links no texto (com ou sem os <> que o Discord usa para
// esconder a prévia).
var urlPattern = regexp.MustCompile(`https?://[^\s<>]+`)

// trustedLink confere se o link que a IA devolveu aparece de verdade nas
// mensagens: a IA nunca pode inventar um link para o bot baixar. Devolve o
// link encontrado nas mensagens (não o texto da IA), ou "" se não bater.
func trustedLink(fromAI string, texts ...string) string {
	want, err := music.NormalizeURL(fromAI)
	if err != nil {
		return ""
	}
	for _, text := range texts {
		for _, found := range urlPattern.FindAllString(text, -1) {
			found = strings.TrimRight(found, ".,!?)")
			if got, err := music.NormalizeURL(found); err == nil && got == want {
				return got
			}
		}
	}
	return ""
}
