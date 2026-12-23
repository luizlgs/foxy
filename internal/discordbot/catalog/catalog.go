package catalog

import (
	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

type catalogEntry struct {
	action agent.Action
	music  music.Action
}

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

func Actions() []agent.Action {
	out := make([]agent.Action, len(musicCatalog))
	for i, e := range musicCatalog {
		out[i] = e.action
	}
	return out
}

func MusicAction(name string) (music.Action, bool) {
	for _, e := range musicCatalog {
		if e.action.Name == name {
			return e.music, true
		}
	}
	return music.ActionNone, false
}

func TrustedLink(fromAI string, texts ...string) string {
	want, err := music.NormalizeURL(fromAI)
	if err != nil {
		return ""
	}
	for _, text := range texts {
		for _, found := range music.FindURLs(text) {
			if got, err := music.NormalizeURL(found); err == nil && got == want {
				return got
			}
		}
	}
	return ""
}
